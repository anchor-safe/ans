// Package api exposes the Anchor Safe HTTP contract.
package api

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/metrics"
	"github.com/anchor-safe/ans/internal/refresh"
	"github.com/anchor-safe/ans/internal/store"
)

// maxConcurrentDenyAudit bounds best-effort deny audit appends.
const maxConcurrentDenyAudit = 16

// Options configures a Server.
type Options struct {
	Store            store.Store
	References       store.ReferenceStore
	Refresh          refresh.ChangeSink
	ArgoAppNamespace string
	BasePath         string
	AuditLog         store.AuditStore
	AuditRetention   audit.Retention
	Keys             *crypto.KeyRing
	Identities       authz.Store
	Users            authn.Store
	PasswordAuth     bool
	SessionTTL       time.Duration
	LockoutThreshold int
	LockoutWindow    time.Duration
	Audit            *audit.Logger
	Token            string
	Logger           *slog.Logger
	Now              func() time.Time
	Leader           LeaderResolver
	Cluster          ClusterInfo
	HTTPClient       *http.Client
	UI               http.Handler
	Backup           BackupService
	KeyEscrow        KeyEscrowService
	Anchorage        AnchorageService
	ClusterAdmin     ClusterAdmin
	ClusterHealth    ClusterHealthSource
	Metrics          *metrics.Metrics
}

// Server implements http.Handler for the Anchor Safe API.
type Server struct {
	store            store.Store
	audited          store.AuditedStore
	references       store.ReferenceStore
	refresh          refresh.ChangeSink
	argoAppNamespace string
	basePath         string
	auditLog         store.AuditStore
	auditRet         audit.Retention
	auditSlots       chan struct{}
	keys             *crypto.KeyRing
	identities       authz.Store
	users            authn.Store
	passwordAuth     bool
	sessionTTL       time.Duration
	lockoutThreshold int
	lockoutWindow    time.Duration
	passwordSlots    chan struct{}
	loginLimiter     *loginLimiter
	authorizer       authz.Authorizer
	rootToken        string
	audit            *audit.Logger
	logger           *slog.Logger
	now              func() time.Time

	// projectLocks serializes writes per project; readers do not take it.
	projectLocks        *keyedLocks
	degraded            atomic.Value
	leader              LeaderResolver
	clusterInfo         ClusterInfo
	httpClient          *http.Client
	backup              BackupService
	keyEscrow           KeyEscrowService
	anchorage           AnchorageService
	clusterAdmin        ClusterAdmin
	clusterHealthSource ClusterHealthSource
	metrics             *metrics.Metrics

	maintenance atomic.Bool
	keyMu       sync.Mutex
	keyJob      keyRotationStatus

	handler http.Handler
}

// New validates options and builds the router.
func New(opts Options) (*Server, error) {
	if opts.Store == nil {
		return nil, errors.New("api: store is required")
	}
	if opts.Token == "" {
		return nil, errors.New("api: token is required")
	}
	auditLog := opts.AuditLog
	if auditLog == nil {
		if candidate, ok := opts.Store.(store.AuditStore); ok {
			auditLog = candidate
		}
	}
	references := opts.References
	if references == nil {
		if candidate, ok := opts.Store.(store.ReferenceStore); ok {
			references = candidate
		}
	}
	users := opts.Users
	if users == nil {
		if candidate, ok := opts.Store.(authn.Store); ok {
			users = candidate
		}
	}
	sessionTTL := opts.SessionTTL
	if sessionTTL <= 0 {
		sessionTTL = 12 * time.Hour
	}
	lockoutThreshold := opts.LockoutThreshold
	if lockoutThreshold <= 0 {
		lockoutThreshold = 5
	}
	lockoutWindow := opts.LockoutWindow
	if lockoutWindow <= 0 {
		lockoutWindow = 15 * time.Minute
	}
	audited, _ := opts.Store.(store.AuditedStore)
	s := &Server{
		store:               opts.Store,
		audited:             audited,
		references:          references,
		refresh:             opts.Refresh,
		argoAppNamespace:    opts.ArgoAppNamespace,
		basePath:            opts.BasePath,
		auditLog:            auditLog,
		auditRet:            opts.AuditRetention,
		auditSlots:          make(chan struct{}, maxConcurrentDenyAudit),
		keys:                opts.Keys,
		identities:          opts.Identities,
		users:               users,
		passwordAuth:        opts.PasswordAuth && users != nil,
		sessionTTL:          sessionTTL,
		lockoutThreshold:    lockoutThreshold,
		lockoutWindow:       lockoutWindow,
		passwordSlots:       make(chan struct{}, 2),
		loginLimiter:        newLoginLimiter(),
		rootToken:           opts.Token,
		audit:               opts.Audit,
		logger:              opts.Logger,
		now:                 opts.Now,
		leader:              opts.Leader,
		clusterInfo:         opts.Cluster,
		backup:              opts.Backup,
		keyEscrow:           opts.KeyEscrow,
		anchorage:           opts.Anchorage,
		clusterAdmin:        opts.ClusterAdmin,
		clusterHealthSource: opts.ClusterHealth,
		metrics:             opts.Metrics,
		projectLocks:        newKeyedLocks(),
	}
	if s.audit == nil {
		s.audit = audit.New(io.Discard)
	}
	if s.logger == nil {
		s.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if s.now == nil {
		s.now = time.Now
	}
	if opts.HTTPClient != nil {
		s.httpClient = opts.HTTPClient
	} else {
		s.httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	s.degraded.Store("")

	r := chi.NewRouter()
	r.Use(requestID)
	r.Use(recoverer(s.logger))
	r.Use(requestTimeout(30 * time.Second))
	r.Use(s.instrument)
	if s.metrics != nil {
		r.Handle("/metrics", s.metrics.Handler())
	}
	r.Get("/healthz", s.health)
	r.Get("/readyz", s.ready)
	if prefix := strings.TrimSuffix(s.basePath, "/"); prefix != "" {
		// Probe endpoints answer at the root for kubelet, and under the
		// prefix for deployments where only /<base>/ is exposed.
		r.Get(prefix+"/healthz", s.health)
		r.Get(prefix+"/readyz", s.ready)
	}
	r.Route(withBase(s.basePath, "/v1"), func(r chi.Router) {
		r.Use(noStore)
		r.Get("/auth/methods", s.authMethods)
		if s.passwordAuth {
			r.Group(func(r chi.Router) {
				r.Use(s.forward)
				r.Post("/auth/login", s.loginPassword)
			})
		}
		r.Group(func(r chi.Router) {
			r.Use(s.authenticate)
			r.Use(s.forward)
			r.Post("/auth/logout", s.logoutPassword)
			r.Post("/auth/password", s.changePassword)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.authenticate)
			r.Use(s.requireKey)
			r.Get("/cluster", s.cluster)
			r.Get("/cluster/node", s.clusterNode)
			r.Get("/me", s.me)
			r.Group(func(r chi.Router) {
				r.Use(s.forward)
				r.Get("/keys/status", s.keyStatus)
				r.Get("/cluster/health", s.clusterHealth)
				r.Post("/keys/reencrypt", s.reencryptKeys)
			})
			r.Group(func(r chi.Router) {
				r.Use(s.forward)
				r.Use(s.requireActive)
				r.Get("/projects", s.listProjects)
				r.Post("/projects", s.createProject)
				r.Get("/projects/{project}", s.getProject)
				r.Patch("/projects/{project}", s.updateProjectMetadata)
				r.Delete("/projects/{project}", s.deleteProject)
				r.Post("/projects/{project}/envs", s.createEnv)
				r.Patch("/projects/{project}/envs/{env}", s.updateEnvMetadata)
				r.Delete("/projects/{project}/envs/{env}", s.deleteEnv)
				r.Post("/projects/{project}/envs/{env}/secrets", s.createSecret)
				r.Get("/projects/{project}/envs/{env}/secrets/{secret}", s.getSecret)
				r.Get("/projects/{project}/envs/{env}/secrets/{secret}/refs", s.getSecretUsages)
				r.Put("/projects/{project}/envs/{env}/secrets/{secret}", s.putSecret)
				r.Patch("/projects/{project}/envs/{env}/secrets/{secret}", s.updateSecretMetadata)
				r.Post("/projects/{project}/envs/{env}/secrets/{secret}/copy", s.copySecret)
				r.Delete("/projects/{project}/envs/{env}/secrets/{secret}", s.deleteSecret)
				r.Put("/projects/{project}/envs/{env}/secrets/{secret}/fields/{field}", s.putField)
				r.Get("/projects/{project}/envs/{env}/secrets/{secret}/fields/{field}", s.getField)
				r.Delete("/projects/{project}/envs/{env}/secrets/{secret}/fields/{field}", s.deleteField)
				r.Post("/resolve", s.resolve)
				r.Post("/check", s.check)
				r.Post("/applications/refs", s.registerApplicationRefs)
				r.Post("/usages", s.registerUsage)
				r.Get("/identities", s.listIdentities)
				r.Post("/identities", s.createIdentity)
				r.Put("/identities/{id}", s.updateIdentity)
				r.Post("/identities/{id}/rotate", s.rotateIdentity)
				r.Delete("/identities/{id}", s.deleteIdentity)
				r.Get("/backups/status", s.backupStatus)
				r.Get("/backups", s.backupList)
				r.Post("/backups/run", s.backupRun)
				r.Get("/anchorage/status", s.anchorageStatus)
				r.Get("/anchorage/backups", s.anchorageBackups)
				r.Get("/key-escrow/status", s.keyEscrowStatus)
				r.Post("/key-escrow/run", s.keyEscrowRun)
				r.Get("/audit", s.listAudit)
				r.Post("/cluster/voters", s.clusterAddVoter)
				r.Post("/cluster/voters/{id}/remove", s.clusterRemoveVoter)
				r.Post("/cluster/leader-transfer", s.clusterTransferLeader)
				r.Get("/users", s.listUsers)
				r.Post("/users", s.createUser)
				r.Put("/users/{id}", s.updateUser)
				r.Post("/users/{id}/password", s.resetUserPassword)
				r.Post("/users/{id}/revoke", s.revokeUserSessions)
			})
		})
	})
	if opts.UI != nil {
		r.NotFound(opts.UI.ServeHTTP)
	}
	s.handler = r
	return s, nil
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func withBase(basePath, route string) string {
	if basePath == "" {
		return route
	}
	return strings.TrimSuffix(basePath, "/") + route
}

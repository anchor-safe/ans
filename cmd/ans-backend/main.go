// Command ans-backend serves the Anchor Safe API.
package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"

	hraft "github.com/hashicorp/raft"
	"github.com/spf13/pflag"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/config"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/keyescrow"
	"github.com/anchor-safe/ans/internal/metrics"
	"github.com/anchor-safe/ans/internal/refresh"
	"github.com/anchor-safe/ans/internal/restore"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/bbolt"
	raftstore "github.com/anchor-safe/ans/internal/store/raft"
	"github.com/anchor-safe/ans/ui"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		if err := runRestore(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "ans-backend restore:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "key" {
		if err := runKey(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "ans-backend key:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "anchorage" {
		if err := runAnchorage(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "ans-backend anchorage:", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ans-backend:", err)
		os.Exit(1)
	}
}

func runRestore(args []string) error {
	fs := pflag.NewFlagSet("ans-backend restore", pflag.ContinueOnError)
	from := fs.String("from", "", "snapshot path or s3://bucket/key")
	manifest := fs.String("manifest", "", "manifest path (optional for standard object names)")
	dataDir := fs.String("data-dir", "", "fresh data directory")
	keyFile := fs.String("key-file", "", "keyset file used to fingerprint the backup")
	useEscrow := fs.Bool("key-escrow", false, "fetch and unwrap the keyset from key escrow")
	ageIdentity := fs.String("age-identity-file", "", "private age identity for escrow unwrap")
	keyOut := fs.String("key-out", "", "new 0600 keyset file to write when using escrow")
	raftMode := fs.Bool("raft", false, "write a Raft FSM store.db for a fresh single-node bootstrap")
	maxBytes := fs.Int64("max-bytes", 1<<30, "maximum decompressed snapshot size in bytes")
	endpoint := fs.String("s3-endpoint", "", "S3-compatible endpoint as host[:port]")
	region := fs.String("s3-region", "us-east-1", "S3 region")
	secure := fs.Bool("s3-secure", true, "use TLS for the S3 endpoint")
	pathStyle := fs.Bool("s3-path-style", true, "use path-style S3 addressing")
	caFile := fs.String("s3-ca-file", "", "custom CA bundle for the S3 endpoint")
	insecureSkipVerify := fs.Bool("s3-insecure-skip-verify", false, "skip S3 TLS certificate verification (unsafe)")
	escrowEndpoint := fs.String("escrow-s3-endpoint", "", "escrow S3-compatible endpoint as host[:port]")
	escrowBucket := fs.String("escrow-s3-bucket", "", "escrow bucket")
	escrowPrefix := fs.String("escrow-s3-prefix", "ans-key-escrow", "escrow object key prefix")
	escrowRegion := fs.String("escrow-s3-region", "us-east-1", "escrow S3 region")
	escrowSecure := fs.Bool("escrow-s3-secure", true, "use TLS for the escrow endpoint")
	escrowPathStyle := fs.Bool("escrow-s3-path-style", true, "use path-style escrow S3 addressing")
	escrowCA := fs.String("escrow-s3-ca-file", "", "custom CA bundle for the escrow endpoint")
	escrowInsecure := fs.Bool("escrow-s3-insecure-skip-verify", false, "skip escrow TLS verification (unsafe)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *from == "" || *dataDir == "" {
		return errors.New("--from and --data-dir are required")
	}
	if !*useEscrow && *keyFile == "" {
		return errors.New("--key-file or --key-escrow is required")
	}
	var escrowOptions *keyescrow.FetchOptions
	if *useEscrow {
		if *ageIdentity == "" || *keyOut == "" || *escrowEndpoint == "" || *escrowBucket == "" {
			return errors.New("--key-escrow requires --age-identity-file, --key-out, --escrow-s3-endpoint and --escrow-s3-bucket")
		}
		client, err := backup.NewS3(backup.S3Options{
			Endpoint:           *escrowEndpoint,
			Bucket:             *escrowBucket,
			Region:             *escrowRegion,
			AccessKey:          strings.TrimSpace(os.Getenv("ANS_KEY_ESCROW_S3_ACCESS_KEY")),
			SecretKey:          strings.TrimSpace(os.Getenv("ANS_KEY_ESCROW_S3_SECRET_KEY")),
			Secure:             *escrowSecure,
			PathStyle:          *escrowPathStyle,
			CAFile:             *escrowCA,
			InsecureSkipVerify: *escrowInsecure,
		})
		if err != nil {
			return err
		}
		escrowOptions = &keyescrow.FetchOptions{
			Objects:      client,
			Prefix:       *escrowPrefix,
			IdentityPath: *ageIdentity,
			KeyOut:       *keyOut,
		}
	}
	result, err := restore.Run(context.Background(), restore.Options{
		From:      *from,
		Manifest:  *manifest,
		DataDir:   *dataDir,
		KeyFile:   *keyFile,
		KeyEscrow: escrowOptions,
		Raft:      *raftMode,
		MaxBytes:  *maxBytes,
		S3: backup.S3Options{
			Endpoint:           *endpoint,
			Region:             *region,
			AccessKey:          strings.TrimSpace(os.Getenv("ANS_BACKUP_S3_ACCESS_KEY")),
			SecretKey:          strings.TrimSpace(os.Getenv("ANS_BACKUP_S3_SECRET_KEY")),
			Secure:             *secure,
			PathStyle:          *pathStyle,
			CAFile:             *caFile,
			InsecureSkipVerify: *insecureSkipVerify,
		},
	})
	if err != nil {
		return err
	}
	fmt.Printf("restored store %s cluster %s (%d bytes, raft=%t)\n", result.StoreID, result.ClusterID, result.Size, result.Raft)
	return nil
}

func run() error {
	flags := config.NewFlagSet()
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	cfg, err := config.Load(flags)
	if err != nil {
		return err
	}
	if cfg.RaftID == "" {
		if hostname, err := os.Hostname(); err == nil {
			cfg.RaftID = hostname
		}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}

	if cfg.InitKey {
		if _, err := crypto.LoadOrCreate(cfg.KeyFile); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "key is ready at", cfg.KeyFile)
		return nil
	}

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel(cfg.LogLevel)}))
	logger.Info("starting anchor safe", "config", cfg.Redacted())

	var keyRing *crypto.KeyRing
	loaded, keyErr := loadKeyRing(context.Background(), cfg, logger)
	if keyErr != nil {
		return fmt.Errorf("load encryption key: %w", keyErr)
	}
	keyRing = loaded

	var anchorageService api.AnchorageService
	if cfg.KeySource == "anchorage" {
		anchorageService, err = newAnchorageAdminClient(cfg)
		if err != nil {
			return fmt.Errorf("configure anchorage admin client: %w", err)
		}
	}

	var (
		backendStore   store.Store
		auditStore     store.AuditStore
		identityStore  authz.Store
		leader         api.LeaderResolver
		cluster        api.ClusterInfo
		clusterAdmin   api.ClusterAdmin
		clusterHealth  api.ClusterHealthSource
		snapshotSource backup.SnapshotSource
		leaderCheck    = func() bool { return true }
		raftNode       *raftstore.Node
		raftPeers      []raftstore.BootstrapPeer
		raftProbe      raftstore.BootstrapProbe
	)

	if cfg.RaftEnabled {
		node, peers, probe, err := startRaft(cfg, logger)
		if err != nil {
			return err
		}
		raftNode, raftPeers, raftProbe = node, peers, probe
		replicated := raftstore.NewStore(node)
		backendStore = replicated
		auditStore = replicated
		identityStore = replicated
		leader = leaderAdapter{node: node, apiPort: listenPort(cfg.Listen)}
		cluster = clusterAdapter{node: node}
		clusterAdmin = node
		clusterHealth = clusterHealthAdapter{node: node, urls: memberAPIURLs(peers)}
		leaderCheck = node.IsLeader
		snapshotSource = raftSnapshotSource{fsm: node.FSM(), node: node}
	} else {
		local, err := bbolt.Open(cfg.DataDir)
		if err != nil {
			return err
		}
		backendStore = local
		auditStore = local
		identityStore = local
		snapshotSource = bboltSnapshotSource{store: local}
	}
	defer backendStore.Close()

	references, _ := backendStore.(store.ReferenceStore)
	var refreshSink refresh.ChangeSink
	var refreshCoordinator *refresh.Coordinator
	if cfg.Argo.RefreshEnabled {
		if references == nil {
			return errors.New("argo refresh requires a reference store")
		}
		argoHTTP, err := argoHTTPClient(cfg.Argo)
		if err != nil {
			return fmt.Errorf("configure argo client: %w", err)
		}
		refreshCoordinator = refresh.New(refresh.Options{
			Store:       references,
			Argo:        refresh.NewArgoClient(cfg.Argo.URL, cfg.Argo.Token, cfg.Argo.AppNamespace, argoHTTP),
			Audit:       auditStore,
			Retention:   audit.Retention{MaxEvents: cfg.Audit.MaxEvents, MaxAge: cfg.Audit.MaxAge},
			Debounce:    cfg.Argo.Debounce,
			Concurrency: cfg.Argo.Concurrency,
			Timeout:     cfg.Argo.Timeout,
			Retries:     cfg.Argo.Retries,
			Sync:        cfg.Argo.SyncEnabled,
			SyncTimeout: cfg.Argo.SyncTimeout,
			LeaderCheck: leaderCheck,
			Logger:      logger,
		})
		defer refreshCoordinator.Close()
		refreshSink = refreshCoordinator
	}

	var objects backup.ObjectStore
	if cfg.Backup.Enabled {
		objects, err = backup.NewS3(backup.S3Options{
			Endpoint:           cfg.Backup.Endpoint,
			Bucket:             cfg.Backup.Bucket,
			Region:             cfg.Backup.Region,
			AccessKey:          cfg.Backup.AccessKey,
			SecretKey:          cfg.Backup.SecretKey,
			Secure:             cfg.Backup.Secure,
			PathStyle:          cfg.Backup.PathStyle,
			CAFile:             cfg.Backup.CAFile,
			InsecureSkipVerify: cfg.Backup.InsecureSkipVerify,
			SSE:                cfg.Backup.SSE,
			KMSKey:             cfg.Backup.KMSKey,
			Timeout:            cfg.Backup.Timeout,
		})
		if err != nil {
			return fmt.Errorf("configure backups: %w", err)
		}
	}
	backupService := backup.NewService(backup.ServiceOptions{
		Enabled:    cfg.Backup.Enabled,
		Source:     snapshotSource,
		Objects:    objects,
		Bucket:     cfg.Backup.Bucket,
		Prefix:     cfg.Backup.Prefix,
		KeyFile:    cfg.KeyFile,
		KeyIDs:     keyRing.KeyIDs(),
		AppVersion: appVersion(),
		SSE:        cfg.Backup.SSE,
		Schedule:   cfg.Backup.Schedule,
		Timeout:    cfg.Backup.Timeout,
		Retention: backup.RetentionPolicy{
			MaxSnapshots: cfg.Backup.Retention.MaxSnapshots,
			MaxAge:       cfg.Backup.Retention.MaxAge,
			MinSnapshots: cfg.Backup.Retention.MinSnapshots,
		},
		TempDir: cfg.DataDir,
		Logger:  logger,
	})
	if cfg.Backup.Enabled {
		scheduler, err := backup.NewScheduler(backupService, leaderCheck, cfg.Backup.Schedule, logger)
		if err != nil {
			return fmt.Errorf("backup schedule: %w", err)
		}
		scheduler.Start()
		defer func() {
			backupService.Cancel()
			done := scheduler.Stop()
			select {
			case <-done.Done():
			case <-time.After(30 * time.Second):
				logger.Warn("backup did not stop within 30s")
			}
		}()
	}

	var keyEscrowObjects backup.ObjectStore
	if cfg.KeyEscrow.Enabled {
		keyEscrowObjects, err = backup.NewS3(backup.S3Options{
			Endpoint:           cfg.KeyEscrow.Endpoint,
			Bucket:             cfg.KeyEscrow.Bucket,
			Region:             cfg.KeyEscrow.Region,
			AccessKey:          cfg.KeyEscrow.AccessKey,
			SecretKey:          cfg.KeyEscrow.SecretKey,
			Secure:             cfg.KeyEscrow.Secure,
			PathStyle:          cfg.KeyEscrow.PathStyle,
			CAFile:             cfg.KeyEscrow.CAFile,
			InsecureSkipVerify: cfg.KeyEscrow.InsecureSkipVerify,
			SSE:                cfg.KeyEscrow.SSE,
			KMSKey:             cfg.KeyEscrow.KMSKey,
		})
		if err != nil {
			return fmt.Errorf("configure key escrow: %w", err)
		}
	}
	keyEscrowService := keyescrow.NewService(keyescrow.ServiceOptions{
		Enabled:   cfg.KeyEscrow.Enabled,
		Objects:   keyEscrowObjects,
		KeyFile:   cfg.KeyFile,
		Recipient: cfg.KeyEscrow.Recipient,
		Prefix:    cfg.KeyEscrow.Prefix,
		StoreID:   backendStore.StoreID,
		Logger:    logger,
	})
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := keyEscrowService.Close(ctx); err != nil {
			logger.Warn("key escrow did not stop within 30s", "error", err)
		}
	}()
	if cfg.KeyEscrow.Enabled {
		if err := keyEscrowService.Start(context.Background()); err != nil {
			logger.Warn("key escrow startup run was not started", "error", err)
		}
	}

	uiHandler, uiErr := ui.NewWithBase(cfg.BasePath)
	if uiErr != nil {
		logger.Error("ui assets are unavailable; serving the API only", "error", uiErr)
	}

	metricRegistry := metrics.New()
	server, err := api.New(api.Options{
		Store:            backendStore,
		References:       references,
		Refresh:          refreshSink,
		ArgoAppNamespace: cfg.Argo.AppNamespace,
		BasePath:         cfg.BasePath,
		PasswordAuth:     cfg.PasswordAuth.Enabled,
		SessionTTL:       cfg.PasswordAuth.SessionTTL,
		LockoutThreshold: cfg.PasswordAuth.LockoutThreshold,
		LockoutWindow:    cfg.PasswordAuth.LockoutWindow,
		AuditLog:         auditStore,
		AuditRetention:   audit.Retention{MaxEvents: cfg.Audit.MaxEvents, MaxAge: cfg.Audit.MaxAge},
		Keys:             keyRing,
		Identities:       identityStore,
		Audit:            audit.New(os.Stdout),
		Token:            cfg.Token,
		Logger:           logger,
		Leader:           leader,
		Cluster:          cluster,
		UI:               uiHandler,
		Backup:           backupService,
		KeyEscrow:        keyEscrowService,
		Anchorage:        anchorageService,
		ClusterAdmin:     clusterAdmin,
		ClusterHealth:    clusterHealth,
		Metrics:          metricRegistry,
	})
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           server,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- httpServer.ListenAndServe() }()
	logger.Info("listening", "addr", cfg.Listen)

	if refreshCoordinator != nil {
		refreshCoordinator.Start(context.Background())
	}

	if raftNode != nil {
		// Automatic bootstrap runs after the API is listening so every node can
		// answer the peer probe. Readiness stays raft_bootstrapping until the
		// replicated identity exists.
		go bootstrapRaft(raftNode, cfg, raftPeers, raftProbe, logger)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if auditStore != nil {
		go runAuditPrune(ctx, auditStore, cfg.Audit, leaderCheck, logger)
	}

	select {
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func appVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func startRaft(cfg config.Config, logger *slog.Logger) (*raftstore.Node, []raftstore.BootstrapPeer, raftstore.BootstrapProbe, error) {
	tlsConfig, err := peerTLS(cfg)
	if err != nil {
		return nil, nil, nil, err
	}
	peers, err := parsePeers(cfg.RaftPeers, splitList(cfg.RaftProbeURLs), listenPort(cfg.Listen))
	if err != nil {
		return nil, nil, nil, err
	}
	node, err := raftstore.New(raftstore.Options{
		ID:               cfg.RaftID,
		DataDir:          cfg.DataDir,
		BindAddress:      cfg.RaftBind,
		AdvertiseAddress: cfg.RaftAdvertise,
		TLSConfig:        tlsConfig,
		Timeouts:         raftstore.DefaultTimeouts(),
		Logger:           logger,
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return node, peers, peerProbe(cfg.Token), nil
}

// bootstrapRaft runs after the API is listening. Every voter must be reachable
// and none may already own a cluster; the lowest voter ID creates the
// configuration. --raft-bootstrap only forces the candidate for recovery.
// runAuditPrune applies age retention on the leader at most once an hour.
func runAuditPrune(ctx context.Context, auditLog store.AuditStore, cfg config.AuditConfig, isLeader func() bool, logger *slog.Logger) {
	retention := audit.Retention{MaxEvents: cfg.MaxEvents, MaxAge: cfg.MaxAge}
	prune := func() {
		if !isLeader() {
			return
		}
		if err := auditLog.PruneAudit(ctx, retention); err != nil && !errors.Is(err, store.ErrUnavailable) {
			logger.Warn("audit prune failed", "error", err)
		}
	}
	prune()
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			prune()
		}
	}
}

func bootstrapRaft(node *raftstore.Node, cfg config.Config, peers []raftstore.BootstrapPeer, probe raftstore.BootstrapProbe, logger *slog.Logger) {
	deadline := time.Now().Add(60 * time.Second)
	for {
		bootstrapped, err := node.BootstrapIfNeeded(context.Background(), raftstore.BootstrapOptions{
			Enabled: len(peers) > 0,
			Single:  cfg.RaftSingle,
			Peers:   peers,
			Probe:   probe,
			Force:   cfg.RaftBootstrap,
		})
		if err == nil {
			if bootstrapped {
				logger.Info("cluster bootstrapped")
			}
			break
		}
		if time.Now().After(deadline) {
			logger.Error("bootstrap did not complete; waiting for a leader", "error", err)
			break
		}
		logger.Warn("bootstrap deferred", "error", err)
		time.Sleep(time.Second)
	}
	ensureMeta(node, logger)
}

func ensureMeta(node *raftstore.Node, logger *slog.Logger) {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := node.FSM().Meta(); err == nil {
			return
		}
		if node.IsLeader() {
			if err := node.InitMeta(newID(), newID()); err != nil {
				logger.Warn("could not initialize the store identity", "error", err)
			} else {
				logger.Info("store identity initialized")
				return
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	logger.Error("store identity was not initialized; the node will stay not ready")
}

// peerProbe checks one peer API. A connection error means "not reachable yet"
// and lets the bootstrap loop retry; it is not a fatal error.
func peerProbe(token string) raftstore.BootstrapProbe {
	return func(ctx context.Context, base string) (bool, bool, error) {
		client := &http.Client{Timeout: 2 * time.Second}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+"/v1/cluster", nil)
		if err != nil {
			return false, false, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			return false, false, nil
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return false, false, nil
		}
		var body struct {
			ClusterID string `json:"cluster_id"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return false, false, nil
		}
		return true, body.ClusterID != "", nil
	}
}

// parsePeers turns "id@address" entries into bootstrap peers. API URLs come
// from --raft-probe-urls in the same order, or are derived from the peer host
// and the local API port.
func parsePeers(raw string, probeURLs []string, apiPort string) ([]raftstore.BootstrapPeer, error) {
	parts := splitList(raw)
	if len(probeURLs) > 0 && len(probeURLs) != len(parts) {
		return nil, fmt.Errorf("--raft-probe-urls must match --raft-peers (%d vs %d)", len(probeURLs), len(parts))
	}
	peers := make([]raftstore.BootstrapPeer, 0, len(parts))
	for i, part := range parts {
		id, address, ok := strings.Cut(part, "@")
		if !ok || id == "" || address == "" {
			return nil, fmt.Errorf("invalid peer %q, want id@address", part)
		}
		apiURL := ""
		if len(probeURLs) > 0 {
			apiURL = strings.TrimSpace(probeURLs[i])
		} else {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				host = address
			}
			apiURL = "http://" + net.JoinHostPort(host, apiPort)
		}
		peers = append(peers, raftstore.BootstrapPeer{
			Server: hraft.Server{
				ID:       hraft.ServerID(id),
				Address:  hraft.ServerAddress(address),
				Suffrage: hraft.Voter,
			},
			APIURL: apiURL,
		})
	}
	return peers, nil
}

func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func peerTLS(cfg config.Config) (*tls.Config, error) {
	if cfg.RaftTLSCert == "" {
		return nil, nil
	}
	certificate, err := tls.LoadX509KeyPair(cfg.RaftTLSCert, cfg.RaftTLSKey)
	if err != nil {
		return nil, fmt.Errorf("load peer certificate: %w", err)
	}
	caPEM, err := os.ReadFile(cfg.RaftTLSCA)
	if err != nil {
		return nil, fmt.Errorf("read peer CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("peer CA bundle is invalid")
	}
	return &tls.Config{
		Certificates: []tls.Certificate{certificate},
		RootCAs:      pool,
		ClientCAs:    pool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		MinVersion:   tls.VersionTLS12,
	}, nil
}

func listenPort(listen string) string {
	_, port, err := net.SplitHostPort(listen)
	if err == nil && port != "" {
		return port
	}
	return "8080"
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

type leaderAdapter struct {
	node    *raftstore.Node
	apiPort string
}

func (l leaderAdapter) Leader(context.Context) (api.LeaderInfo, error) {
	if l.node.IsLeader() {
		return api.LeaderInfo{IsLeader: true}, nil
	}
	address, id := l.node.Leader()
	if id == "" {
		return api.LeaderInfo{}, nil
	}
	host, _, err := net.SplitHostPort(string(address))
	if err != nil {
		host = string(address)
	}
	return api.LeaderInfo{URL: "http://" + net.JoinHostPort(host, l.apiPort)}, nil
}

type clusterAdapter struct {
	node *raftstore.Node
}

func (c clusterAdapter) Status(context.Context) (api.ClusterStatus, error) {
	status := c.node.Status()
	out := api.ClusterStatus{
		ClusterID:    status.ClusterID,
		StoreID:      status.StoreID,
		Term:         status.Term,
		AppliedIndex: status.AppliedIndex,
	}
	if status.Leader != "" {
		leader := status.Leader
		out.Leader = &leader
	}
	for _, member := range status.Members {
		out.Members = append(out.Members, api.ClusterMember{
			ID:      member.ID,
			Address: member.Address,
			Voter:   member.Voter,
			Leader:  member.Leader,
		})
	}
	return out, nil
}

// clusterHealthAdapter exposes the local Raft view and the configured member
// API URLs to the leader-side health probe.
type clusterHealthAdapter struct {
	node *raftstore.Node
	urls map[string]string
}

func (c clusterHealthAdapter) Local(context.Context) (api.NodeHealth, error) {
	stats := c.node.Stats()
	_, leaderID := c.node.Leader()
	return api.NodeHealth{
		ID:           c.node.ID(),
		State:        c.node.State().String(),
		Leader:       string(leaderID),
		Term:         statUint(stats, "term"),
		LastLogIndex: statUint(stats, "last_log_index"),
		AppliedIndex: c.node.AppliedIndex(),
		LastContact:  stats["last_contact"],
	}, nil
}

func (c clusterHealthAdapter) MemberURLs() map[string]string {
	out := make(map[string]string, len(c.urls))
	for id, address := range c.urls {
		out[id] = address
	}
	return out
}

func (c clusterHealthAdapter) ConfirmQuorum(context.Context) error {
	if !c.node.IsLeader() {
		return raftstore.ErrNotLeader
	}
	return c.node.VerifyLeader()
}

// memberAPIURLs maps configured voter IDs to the API URLs used for probing.
func memberAPIURLs(peers []raftstore.BootstrapPeer) map[string]string {
	urls := make(map[string]string, len(peers))
	for _, peer := range peers {
		if address := strings.TrimSpace(peer.APIURL); address != "" {
			urls[string(peer.Server.ID)] = address
		}
	}
	return urls
}

func statUint(stats map[string]string, key string) uint64 {
	value, _ := strconv.ParseUint(stats[key], 10, 64)
	return value
}

func argoHTTPClient(cfg config.ArgoConfig) (*http.Client, error) {
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, errors.New("default HTTP transport is unavailable")
	}
	cloned := transport.Clone()
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.InsecureSkipVerify {
		tlsConfig.InsecureSkipVerify = true
	}
	if cfg.CAFile != "" {
		raw, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("read argocd ca file: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(raw) {
			return nil, errors.New("argocd ca file contains no certificates")
		}
		tlsConfig.RootCAs = pool
	}
	cloned.TLSClientConfig = tlsConfig
	return &http.Client{Transport: cloned, Timeout: cfg.Timeout}, nil
}

type raftSnapshotSource struct {
	fsm  *raftstore.FSM
	node *raftstore.Node
}

func (s raftSnapshotSource) Snapshot(context.Context) (backup.Document, uint64, error) {
	doc, err := s.fsm.ExportDocument()
	return doc, s.node.AppliedIndex(), err
}

func (s raftSnapshotSource) Stream(ctx context.Context, w io.Writer) (backup.Meta, uint64, error) {
	meta, err := s.fsm.StreamDocument(ctx, w)
	return meta, s.node.AppliedIndex(), err
}

type bboltSnapshotSource struct {
	store *bbolt.Store
}

func (s bboltSnapshotSource) Snapshot(ctx context.Context) (backup.Document, uint64, error) {
	doc, err := s.store.ExportDocument(ctx)
	return doc, 0, err
}

func (s bboltSnapshotSource) Stream(ctx context.Context, w io.Writer) (backup.Meta, uint64, error) {
	meta, err := s.store.StreamDocument(ctx, w)
	return meta, 0, err
}

func logLevel(name string) slog.Level {
	switch name {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

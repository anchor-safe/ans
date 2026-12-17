package api

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/store"
)

type usageRequest struct {
	Kind           string   `json:"kind"`
	Namespace      string   `json:"namespace"`
	Name           string   `json:"name"`
	Project        string   `json:"project"`
	SourceRepo     string   `json:"source_repo"`
	SourcePath     string   `json:"source_path"`
	SourceRevision string   `json:"source_revision"`
	Owner          string   `json:"owner"`
	Refs           []string `json:"refs"`
}

// registerUsage records where and by whom a secret is used beyond Argo CD
// (Ansible, GitLab CI, scripts). It is idempotent, carries no values and keeps
// the legacy application refs endpoint compatible by storing all records in the
// same reference index.
func (s *Server) registerUsage(w http.ResponseWriter, r *http.Request) {
	if s.references == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "reference index is unavailable", nil)
		return
	}
	var req usageRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	name := strings.TrimSpace(req.Name)
	namespace := strings.TrimSpace(req.Namespace)
	if kind == "" || name == "" {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "kind and name are required", nil)
		return
	}
	refs, err := store.NormalizeRefs(req.Refs)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidReference, "invalid reference", nil)
		return
	}
	if len(refs) > maxResolveRefs {
		writeError(w, http.StatusBadRequest, codeTooManyRefs, "too many references in one request", map[string]any{"limit": maxResolveRefs})
		return
	}
	principal := principalFrom(r.Context())
	if !s.authorizer.RegisterApps(principal) {
		s.emit(r.Context(), audit.Event{
			Op:           "usage_register",
			Application:  name,
			AppNamespace: namespace,
			Fields:       refs,
			Decision:     "deny",
		})
		writeError(w, http.StatusForbidden, codeForbidden, "usage registration is denied", nil)
		return
	}
	forbidden := make([]string, 0)
	for _, ref := range refs {
		project, rest, _ := strings.Cut(ref, "/")
		env, rest, _ := strings.Cut(rest, "/")
		secret, _, _ := strings.Cut(rest, "#")
		if !principal.CanViewSecret(project, env, secret) {
			forbidden = append(forbidden, ref)
		}
	}
	if len(forbidden) > 0 {
		s.emit(r.Context(), audit.Event{
			Op:           "usage_register",
			Application:  name,
			AppNamespace: namespace,
			Fields:       forbidden,
			Decision:     "deny",
		})
		writeError(w, http.StatusForbidden, codeForbidden, "access to one or more referenced secrets is denied", map[string]any{"forbidden": forbidden})
		return
	}
	usage := store.AppRef{
		Kind:           kind,
		AppNamespace:   namespace,
		AppName:        name,
		Project:        strings.TrimSpace(req.Project),
		Owner:          strings.TrimSpace(req.Owner),
		RegisteredBy:   principal.Name,
		SourceRepo:     strings.TrimSpace(req.SourceRepo),
		SourcePath:     strings.TrimSpace(req.SourcePath),
		SourceRevision: strings.TrimSpace(req.SourceRevision),
		Refs:           refs,
		UpdatedAt:      s.now().UTC(),
	}
	if err := usage.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidReference, err.Error(), nil)
		return
	}
	if err := s.references.UpsertAppRefs(r.Context(), usage); err != nil {
		if errors.Is(err, store.ErrInvalidReference) {
			writeError(w, http.StatusBadRequest, codeInvalidReference, err.Error(), nil)
			return
		}
		s.fail(w, err)
		return
	}
	s.emit(r.Context(), audit.Event{
		Op:           "usage_register",
		Application:  name,
		AppNamespace: namespace,
		Fields:       refs,
		Decision:     "allow",
	})
	w.WriteHeader(http.StatusNoContent)
}

type usageView struct {
	Kind           string    `json:"kind"`
	Namespace      string    `json:"namespace,omitempty"`
	Name           string    `json:"name"`
	Project        string    `json:"project,omitempty"`
	SourceRepo     string    `json:"source_repo,omitempty"`
	SourcePath     string    `json:"source_path,omitempty"`
	SourceRevision string    `json:"source_revision,omitempty"`
	Owner          string    `json:"owner,omitempty"`
	RegisteredBy   string    `json:"registered_by,omitempty"`
	UpdatedAt      time.Time `json:"updated_at,omitempty"`
	Refs           []string  `json:"refs"`
}

type secretUsagesResponse struct {
	Usages []usageView `json:"usages"`
}

// getSecretUsages returns registered consumers of one secret without values.
// Each usage's refs are filtered to this secret so references to sibling
// secrets never leak to a caller who only has access to this one.
func (s *Server) getSecretUsages(w http.ResponseWriter, r *http.Request) {
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	secretName := chi.URLParam(r, "secret")
	if !requireProjectEnvSecret(w, project, env, secretName) {
		return
	}
	if !s.requireViewSecret(w, r, "usage_read", project, env, secretName) {
		return
	}
	if s.references == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "reference index is unavailable", nil)
		return
	}
	ctx := r.Context()
	index, _, err := s.readIndex(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	envMeta, ok := index.Envs[env]
	if !ok {
		writeError(w, http.StatusNotFound, codeNotFound, "environment not found", nil)
		return
	}
	if _, ok := envMeta.Secrets[secretName]; !ok {
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	apps, err := s.references.AppsForSecret(ctx, project, env, secretName)
	if err != nil {
		s.fail(w, err)
		return
	}
	prefix := project + "/" + env + "/" + secretName + "#"
	usages := make([]usageView, 0, len(apps))
	for _, app := range apps {
		refs := make([]string, 0, len(app.Refs))
		for _, ref := range app.Refs {
			if strings.HasPrefix(ref, prefix) {
				refs = append(refs, ref)
			}
		}
		if len(refs) == 0 {
			continue
		}
		sort.Strings(refs)
		usages = append(usages, usageView{
			Kind:           app.EffectiveKind(),
			Namespace:      app.AppNamespace,
			Name:           app.AppName,
			Project:        app.Project,
			SourceRepo:     app.SourceRepo,
			SourcePath:     app.SourcePath,
			SourceRevision: app.SourceRevision,
			Owner:          app.Owner,
			RegisteredBy:   app.RegisteredBy,
			UpdatedAt:      app.UpdatedAt,
			Refs:           refs,
		})
	}
	sort.Slice(usages, func(i, j int) bool {
		a, b := usages[i], usages[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Namespace != b.Namespace {
			return a.Namespace < b.Namespace
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.SourceRepo != b.SourceRepo {
			return a.SourceRepo < b.SourceRepo
		}
		return a.SourcePath < b.SourcePath
	})
	writeJSON(w, http.StatusOK, secretUsagesResponse{Usages: usages})
}

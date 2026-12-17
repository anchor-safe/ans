package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/store"
)

type applicationRefRequest struct {
	Application struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
		Project   string `json:"project"`
		Source    struct {
			Repo     string `json:"repo"`
			Path     string `json:"path"`
			Revision string `json:"revision"`
		} `json:"source"`
	} `json:"application"`
	Refs []string `json:"refs"`
}

// registerApplicationRefs records which fields one Argo application source
// rendered. It is idempotent and carries no secret values.
func (s *Server) registerApplicationRefs(w http.ResponseWriter, r *http.Request) {
	if s.references == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "reference index is unavailable", nil)
		return
	}
	var req applicationRefRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if strings.TrimSpace(req.Application.Name) == "" {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "application name is required", nil)
		return
	}
	refs, err := store.NormalizeRefs(req.Refs)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidReference, "invalid reference", nil)
		return
	}
	namespace := strings.TrimSpace(req.Application.Namespace)
	if namespace == "" {
		namespace = s.argoAppNamespace
		if namespace == "" {
			namespace = "argocd"
		}
	}
	principal := principalFrom(r.Context())
	if !s.authorizer.RegisterApps(principal) {
		s.emit(r.Context(), audit.Event{
			Op:           "applications_register",
			Application:  strings.TrimSpace(req.Application.Name),
			AppNamespace: namespace,
			Decision:     "deny",
		})
		writeError(w, http.StatusForbidden, codeForbidden, "application registration is denied", nil)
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
			Op:           "applications_register",
			Application:  strings.TrimSpace(req.Application.Name),
			AppNamespace: namespace,
			Fields:       forbidden,
			Decision:     "deny",
		})
		writeError(w, http.StatusForbidden, codeForbidden, "access to one or more referenced secrets is denied", map[string]any{"forbidden": forbidden})
		return
	}
	app := store.AppRef{
		Kind:           "argocd",
		AppNamespace:   namespace,
		AppName:        strings.TrimSpace(req.Application.Name),
		Project:        strings.TrimSpace(req.Application.Project),
		RegisteredBy:   principal.Name,
		SourceRepo:     strings.TrimSpace(req.Application.Source.Repo),
		SourcePath:     strings.TrimSpace(req.Application.Source.Path),
		SourceRevision: strings.TrimSpace(req.Application.Source.Revision),
		Refs:           refs,
		UpdatedAt:      s.now().UTC(),
	}
	if err := app.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidReference, err.Error(), nil)
		return
	}
	if err := s.references.UpsertAppRefs(r.Context(), app); err != nil {
		if errors.Is(err, store.ErrInvalidReference) {
			writeError(w, http.StatusBadRequest, codeInvalidReference, err.Error(), nil)
			return
		}
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

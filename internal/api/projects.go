package api

import (
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

type projectSummary struct {
	Name        string `json:"name"`
	Revision    uint64 `json:"revision"`
	SecretCount int    `json:"secret_count"`
}

type listProjectsResponse struct {
	Projects []projectSummary `json:"projects"`
}

type projectSecretView struct {
	Revision  uint64    `json:"revision"`
	UpdatedAt time.Time `json:"updated_at"`
	Fields    []string  `json:"fields"`
}

type projectResponse struct {
	Project  string                       `json:"project"`
	Revision uint64                       `json:"revision"`
	Secrets  map[string]projectSecretView `json:"secrets"`
}

type createProjectRequest struct {
	Name string `json:"name"`
}

type createProjectResponse struct {
	Name     string `json:"name"`
	Revision uint64 `json:"revision"`
}

// createProject allocates an empty project. Projects are an admin concern
// because the same request is where grants are normally prepared.
func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	if !s.requireAdmin(w, r, "project_create") {
		return
	}
	var req createProjectRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if !requireProject(w, req.Name) {
		return
	}

	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	doc := model.NewDocument(req.Name)
	rec, err := s.saveDocument(ctx, req.Name, doc, 0)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.emit(ctx, audit.Event{
		Op:         "project_create",
		Project:    req.Name,
		Decision:   "allow",
		Revision:   rec.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusCreated, createProjectResponse{Name: req.Name, Revision: rec.Revision})
}

// listProjects returns only projects the caller can open and a count of the
// secrets visible to them. The count requires decrypting each visible project.
func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	metas, err := s.store.ListProjects(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	principal := principalFrom(r.Context())
	out := make([]projectSummary, 0, len(metas))
	for _, meta := range metas {
		if !principal.CanView(meta.Name) {
			continue
		}
		doc, _, err := s.loadDocument(r.Context(), meta.Name)
		if err != nil {
			s.failDecrypt(w, err)
			return
		}
		count := 0
		for name := range doc.Secrets {
			if principal.CanViewSecret(meta.Name, name) {
				count++
			}
		}
		out = append(out, projectSummary{Name: meta.Name, Revision: meta.Revision, SecretCount: count})
	}
	s.emit(r.Context(), audit.Event{Op: "list_projects", Decision: "allow", DurationMS: time.Since(start).Milliseconds()})
	writeJSON(w, http.StatusOK, listProjectsResponse{Projects: out})
}

// getProject returns secret metadata only: names, revisions and field names.
// Values are available exclusively through a secret reveal.
func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	if !requireProject(w, project) {
		return
	}
	if !s.requireView(w, r, "list_secrets", project) {
		return
	}

	ctx := r.Context()
	doc, revision, err := s.loadDocument(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		s.emit(ctx, audit.Event{Op: "list_secrets", Project: project, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}

	principal := principalFrom(r.Context())
	projectWide := principal.IsAdmin() || principal.Identity.RoleFor(project) != ""
	secrets := make(map[string]projectSecretView)
	names := make([]string, 0, len(doc.Secrets))
	for name, secret := range doc.Secrets {
		if !principal.CanViewSecret(project, name) {
			continue
		}
		fields := make([]string, 0, len(secret.Fields))
		for field := range secret.Fields {
			fields = append(fields, field)
		}
		sort.Strings(fields)
		secrets[name] = projectSecretView{Revision: secret.Revision, UpdatedAt: secret.UpdatedAt, Fields: fields}
		names = append(names, name)
	}
	if !projectWide && len(secrets) == 0 {
		s.emit(ctx, audit.Event{Op: "list_secrets", Project: project, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusForbidden, codeForbidden, "no secret in this project is visible", nil)
		return
	}
	sort.Strings(names)

	s.emit(ctx, audit.Event{
		Op:         "list_secrets",
		Project:    project,
		Secrets:    names,
		Decision:   "allow",
		Revision:   revision,
		DurationMS: time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, projectResponse{Project: project, Revision: revision, Secrets: secrets})
}

// deleteProject removes the project record and every secret it owns.
func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	if !requireProject(w, project) {
		return
	}
	if !s.requireAdmin(w, r, "project_delete") {
		return
	}

	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.store.DeleteProject(ctx, project); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.emit(ctx, audit.Event{Op: "project_delete", Project: project, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
			writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
			return
		}
		s.fail(w, err)
		return
	}
	s.emit(ctx, audit.Event{
		Op:         "project_delete",
		Project:    project,
		Decision:   "allow",
		DurationMS: time.Since(start).Milliseconds(),
	})
	w.WriteHeader(http.StatusNoContent)
}

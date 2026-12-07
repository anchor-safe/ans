package api

import (
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/refresh"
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
	unlock := s.projectLocks.lock(req.Name)
	defer unlock()

	index := model.NewIndex(req.Name)
	rec, err := s.putProject(ctx, req.Name, index, 0, nil, nil, func(committed model.Record) audit.Event {
		return audit.Event{
			Op:         "project_create",
			Project:    req.Name,
			Decision:   "allow",
			Revision:   committed.Revision,
			DurationMS: time.Since(start).Milliseconds(),
		}
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, createProjectResponse{Name: req.Name, Revision: rec.Revision})
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	principal := principalFrom(r.Context())

	indexes, err := s.store.ListProjects(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	out := make([]projectSummary, 0, len(indexes))
	for _, item := range indexes {
		if !principal.CanView(item.Name) {
			continue
		}
		index, err := s.decryptIndex(r.Context(), item.Name, item.Record)
		if err != nil {
			s.failDecrypt(w, err)
			return
		}
		count := 0
		for name := range index.Secrets {
			if principal.CanViewSecret(item.Name, name) {
				count++
			}
		}
		out = append(out, projectSummary{Name: item.Name, Revision: index.Revision, SecretCount: count})
	}
	if err := s.emitCritical(r.Context(), audit.Event{Op: "list_projects", Decision: "allow", DurationMS: time.Since(start).Milliseconds()}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, listProjectsResponse{Projects: out})
}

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

	index, _, err := s.readIndex(ctx, project)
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
	names := make([]string, 0, len(index.Secrets))
	for name, meta := range index.Secrets {
		if !principal.CanViewSecret(project, name) {
			continue
		}
		fields := append([]string{}, meta.Fields...)
		sort.Strings(fields)
		secrets[name] = projectSecretView{Revision: meta.Revision, UpdatedAt: meta.UpdatedAt, Fields: fields}
		names = append(names, name)
	}
	if !projectWide && len(secrets) == 0 {
		s.emit(ctx, audit.Event{Op: "list_secrets", Project: project, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusForbidden, codeForbidden, "no secret in this project is visible", nil)
		return
	}
	sort.Strings(names)

	if err := s.emitCritical(ctx, audit.Event{
		Op:         "list_secrets",
		Project:    project,
		Secrets:    names,
		Decision:   "allow",
		Revision:   index.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, projectResponse{Project: project, Revision: index.Revision, Secrets: secrets})
}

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
	unlock := s.projectLocks.lock(project)
	defer unlock()

	event := s.fillAudit(ctx, audit.Event{Op: "project_delete", Project: project, Decision: "allow", DurationMS: time.Since(start).Milliseconds()})
	var err error
	if s.audited != nil {
		err = s.audited.DeleteProjectWithAudit(ctx, project, []audit.Event{event}, s.auditRet)
		if err == nil {
			s.writeAudit(event)
		}
	} else {
		if err = s.store.DeleteProject(ctx, project); err == nil {
			if auditErr := s.emitCritical(ctx, event); auditErr != nil {
				err = store.ErrAuditUnavailable
			}
		}
	}
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.emit(ctx, audit.Event{Op: "project_delete", Project: project, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
			writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
			return
		}
		s.fail(w, err)
		return
	}
	s.notifyChange(ctx, refresh.Change{Kind: refresh.KindProjectDelete, Project: project})
	w.WriteHeader(http.StatusNoContent)
}

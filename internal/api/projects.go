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

type projectEnvSummary struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	SecretCount int    `json:"secret_count"`
}

type projectSummary struct {
	Name        string              `json:"name"`
	Slug        string              `json:"slug"`
	DisplayName string              `json:"display_name"`
	Revision    uint64              `json:"revision"`
	EnvCount    int                 `json:"env_count"`
	SecretCount int                 `json:"secret_count"`
	Envs        []projectEnvSummary `json:"envs"`
	Description string              `json:"description,omitempty"`
	Owner       string              `json:"owner,omitempty"`
	Tags        []string            `json:"tags,omitempty"`
	CreatedAt   *time.Time          `json:"created_at,omitempty"`
	CreatedBy   string              `json:"created_by,omitempty"`
	UpdatedAt   *time.Time          `json:"updated_at,omitempty"`
	UpdatedBy   string              `json:"updated_by,omitempty"`
}

type listProjectsResponse struct {
	Projects []projectSummary `json:"projects"`
}

type projectSecretView struct {
	Revision    uint64     `json:"revision"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Fields      []string   `json:"fields"`
	Slug        string     `json:"slug"`
	DisplayName string     `json:"display_name"`
	Description string     `json:"description,omitempty"`
	Owner       string     `json:"owner,omitempty"`
	Tags        []string   `json:"tags,omitempty"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
	CreatedBy   string     `json:"created_by,omitempty"`
	UpdatedBy   string     `json:"updated_by,omitempty"`
}

type projectEnvView struct {
	Description string                       `json:"description,omitempty"`
	CreatedAt   time.Time                    `json:"created_at"`
	Secrets     map[string]projectSecretView `json:"secrets"`
	Slug        string                       `json:"slug"`
	DisplayName string                       `json:"display_name"`
	Owner       string                       `json:"owner,omitempty"`
	Tags        []string                     `json:"tags,omitempty"`
	CreatedBy   string                       `json:"created_by,omitempty"`
	UpdatedAt   *time.Time                   `json:"updated_at,omitempty"`
	UpdatedBy   string                       `json:"updated_by,omitempty"`
}

type projectResponse struct {
	Project     string                    `json:"project"`
	Slug        string                    `json:"slug"`
	DisplayName string                    `json:"display_name"`
	Description string                    `json:"description,omitempty"`
	Owner       string                    `json:"owner,omitempty"`
	Tags        []string                  `json:"tags,omitempty"`
	CreatedAt   *time.Time                `json:"created_at,omitempty"`
	CreatedBy   string                    `json:"created_by,omitempty"`
	UpdatedAt   *time.Time                `json:"updated_at,omitempty"`
	UpdatedBy   string                    `json:"updated_by,omitempty"`
	Revision    uint64                    `json:"revision"`
	Envs        map[string]projectEnvView `json:"envs"`
}

type createProjectRequest struct {
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	DisplayName string   `json:"display_name"`
	Description string   `json:"description,omitempty"`
	Owner       string   `json:"owner,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

type createProjectResponse struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	Revision    uint64 `json:"revision"`
}

type createEnvRequest struct {
	Name        string   `json:"name"`
	Slug        string   `json:"slug"`
	DisplayName string   `json:"display_name"`
	Description string   `json:"description,omitempty"`
	Owner       string   `json:"owner,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

type createEnvResponse struct {
	Project     string `json:"project"`
	Env         string `json:"env"`
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	Revision    uint64 `json:"revision"`
}

func timeOrNil(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	copied := value
	return &copied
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
	slug, displayName := resolveCreateIdentity(req.Slug, req.Name, req.DisplayName)
	if !requireProject(w, slug) {
		return
	}
	displayName, description, owner, tags, err := normalizeMetadata(displayName, req.Description, req.Owner, req.Tags)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}

	ctx := r.Context()
	unlock := s.projectLocks.lock(slug)
	defer unlock()

	existing, err := s.store.ListProjects(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	taken := make(map[string]struct{}, len(existing))
	for _, item := range existing {
		taken[item.Name] = struct{}{}
	}
	if _, exists := taken[slug]; exists {
		writeError(w, http.StatusConflict, codeConflict, "project already exists", map[string]any{
			"slug":           slug,
			"suggested_slug": suggestAvailableSlug(slug, taken, 63),
		})
		return
	}

	now := s.now().UTC()
	principal := principalFrom(r.Context())
	index := model.NewIndex(slug)
	index.DisplayName = displayName
	index.Description = description
	index.Owner = owner
	index.Tags = tags
	index.CreatedAt = now
	index.CreatedBy = principal.Name
	index.UpdatedAt = now
	index.UpdatedBy = principal.Name
	rec, err := s.putProject(ctx, slug, index, 0, nil, nil, func(committed model.Record) audit.Event {
		return audit.Event{
			Op:         "project_create",
			Project:    slug,
			Decision:   "allow",
			Revision:   committed.Revision,
			DurationMS: time.Since(start).Milliseconds(),
		}
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, createProjectResponse{Name: slug, Slug: slug, DisplayName: displayName, Revision: rec.Revision})
}

func (s *Server) createEnv(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	if !requireProject(w, project) {
		return
	}
	if !s.requireEditProject(w, r, "env_create", project) {
		return
	}
	var req createEnvRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	slug, displayName := resolveCreateIdentity(req.Slug, req.Name, req.DisplayName)
	if !requireEnv(w, slug) {
		return
	}
	displayName, description, owner, tags, err := normalizeMetadata(displayName, req.Description, req.Owner, req.Tags)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}

	ctx := r.Context()
	unlock := s.projectLocks.lock(project)
	defer unlock()

	index, indexRevision, err := s.readIndex(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	if _, ok := index.Envs[slug]; ok {
		writeError(w, http.StatusConflict, codeConflict, "environment already exists", map[string]any{
			"slug":           slug,
			"suggested_slug": suggestAvailableSlug(slug, takenSet(index.Envs), 63),
		})
		return
	}
	now := s.now().UTC()
	principal := principalFrom(r.Context())
	envMeta := model.NewEnvMeta(description, now)
	envMeta.DisplayName = displayName
	envMeta.Owner = owner
	envMeta.Tags = tags
	envMeta.CreatedBy = principal.Name
	envMeta.UpdatedAt = now
	envMeta.UpdatedBy = principal.Name
	index.Envs[slug] = envMeta
	index.Revision++
	rec, err := s.putProject(ctx, project, index, indexRevision, nil, nil, func(committed model.Record) audit.Event {
		return audit.Event{
			Op:         "env_create",
			Project:    project,
			Env:        slug,
			Decision:   "allow",
			Revision:   committed.Revision,
			DurationMS: time.Since(start).Milliseconds(),
		}
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, createEnvResponse{Project: project, Env: slug, Slug: slug, DisplayName: displayName, Revision: rec.Revision})
}

func (s *Server) deleteEnv(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	if !requireProjectEnv(w, project, env) {
		return
	}
	if !s.requireEditProject(w, r, "env_delete", project) {
		return
	}

	ctx := r.Context()
	unlock := s.projectLocks.lock(project)
	defer unlock()

	index, indexRevision, err := s.readIndex(ctx, project)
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
	if len(envMeta.Secrets) > 0 {
		writeError(w, http.StatusConflict, codeEnvNotEmpty, "environment is not empty", nil)
		return
	}
	delete(index.Envs, env)
	index.Revision++
	_, err = s.putProject(ctx, project, index, indexRevision, nil, nil, func(committed model.Record) audit.Event {
		return audit.Event{
			Op:         "env_delete",
			Project:    project,
			Env:        env,
			Decision:   "allow",
			Revision:   committed.Revision,
			DurationMS: time.Since(start).Milliseconds(),
		}
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.notifyChange(ctx, refresh.Change{Kind: refresh.KindEnvDelete, Project: project, Env: env})
	w.WriteHeader(http.StatusNoContent)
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
		envs := make([]projectEnvSummary, 0, len(index.Envs))
		secretCount := 0
		for env, envMeta := range index.Envs {
			envWide := principal.IsAdmin() || principal.Identity.RoleForEnv(item.Name, env) != ""
			visible := 0
			for name := range envMeta.Secrets {
				if envWide || principal.CanViewSecret(item.Name, env, name) {
					visible++
				}
			}
			if visible > 0 || envWide {
				envs = append(envs, projectEnvSummary{
					Name:        env,
					Slug:        env,
					DisplayName: model.DisplayNameOrSlug(envMeta.DisplayName, env),
					SecretCount: visible,
				})
				secretCount += visible
			}
		}
		sort.Slice(envs, func(i, j int) bool { return envs[i].Name < envs[j].Name })
		out = append(out, projectSummary{
			Name:        item.Name,
			Slug:        item.Name,
			DisplayName: model.DisplayNameOrSlug(index.DisplayName, item.Name),
			Revision:    index.Revision,
			EnvCount:    len(envs),
			SecretCount: secretCount,
			Envs:        envs,
			Description: index.Description,
			Owner:       index.Owner,
			Tags:        index.Tags,
			CreatedAt:   timeOrNil(index.CreatedAt),
			CreatedBy:   index.CreatedBy,
			UpdatedAt:   timeOrNil(index.UpdatedAt),
			UpdatedBy:   index.UpdatedBy,
		})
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
	envs := make(map[string]projectEnvView)
	names := make([]string, 0)
	for env, envMeta := range index.Envs {
		envWide := projectWide || principal.Identity.RoleForEnv(project, env) != ""
		secrets := make(map[string]projectSecretView)
		for name, meta := range envMeta.Secrets {
			if !envWide && !principal.CanViewSecret(project, env, name) {
				continue
			}
			fields := append([]string{}, meta.Fields...)
			sort.Strings(fields)
			secrets[name] = projectSecretView{
				Revision:    meta.Revision,
				UpdatedAt:   meta.UpdatedAt,
				Fields:      fields,
				Slug:        name,
				DisplayName: model.DisplayNameOrSlug(meta.DisplayName, name),
				Description: meta.Description,
				Owner:       meta.Owner,
				Tags:        meta.Tags,
				CreatedAt:   timeOrNil(meta.CreatedAt),
				CreatedBy:   meta.CreatedBy,
				UpdatedBy:   meta.UpdatedBy,
			}
			names = append(names, env+"/"+name)
		}
		if envWide || len(secrets) > 0 {
			envs[env] = projectEnvView{
				Description: envMeta.Description,
				CreatedAt:   envMeta.CreatedAt,
				Secrets:     secrets,
				Slug:        env,
				DisplayName: model.DisplayNameOrSlug(envMeta.DisplayName, env),
				Owner:       envMeta.Owner,
				Tags:        envMeta.Tags,
				CreatedBy:   envMeta.CreatedBy,
				UpdatedAt:   timeOrNil(envMeta.UpdatedAt),
				UpdatedBy:   envMeta.UpdatedBy,
			}
		}
	}
	if !projectWide && len(envs) == 0 {
		s.emit(ctx, audit.Event{Op: "list_secrets", Project: project, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusForbidden, codeForbidden, "no environment in this project is visible", nil)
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
	writeJSON(w, http.StatusOK, projectResponse{
		Project:     project,
		Slug:        project,
		DisplayName: model.DisplayNameOrSlug(index.DisplayName, project),
		Description: index.Description,
		Owner:       index.Owner,
		Tags:        index.Tags,
		CreatedAt:   timeOrNil(index.CreatedAt),
		CreatedBy:   index.CreatedBy,
		UpdatedAt:   timeOrNil(index.UpdatedAt),
		UpdatedBy:   index.UpdatedBy,
		Revision:    index.Revision,
		Envs:        envs,
	})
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

package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

type metadataPatchRequest struct {
	DisplayName *string   `json:"display_name"`
	Description *string   `json:"description"`
	Owner       *string   `json:"owner"`
	Tags        *[]string `json:"tags"`
}

type metadataResponse struct {
	Project     string     `json:"project,omitempty"`
	Env         string     `json:"env,omitempty"`
	Secret      string     `json:"secret,omitempty"`
	Slug        string     `json:"slug"`
	DisplayName string     `json:"display_name"`
	Description string     `json:"description,omitempty"`
	Owner       string     `json:"owner,omitempty"`
	Tags        []string   `json:"tags,omitempty"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
	CreatedBy   string     `json:"created_by,omitempty"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
	UpdatedBy   string     `json:"updated_by,omitempty"`
}

func applyMetadataPatch(patch metadataPatchRequest, displayName, description, owner *string, tags *[]string) (bool, error) {
	changed := false
	if patch.DisplayName != nil {
		value := strings.TrimSpace(*patch.DisplayName)
		if !model.ValidDisplayName(value) {
			return false, errors.New("invalid display name")
		}
		if value != *displayName {
			*displayName = value
			changed = true
		}
	}
	if patch.Description != nil {
		value := strings.TrimSpace(*patch.Description)
		if !model.ValidDescription(value) {
			return false, errors.New("description is too long")
		}
		if value != *description {
			*description = value
			changed = true
		}
	}
	if patch.Owner != nil {
		value := strings.TrimSpace(*patch.Owner)
		if !model.ValidOwner(value) {
			return false, errors.New("invalid owner")
		}
		if value != *owner {
			*owner = value
			changed = true
		}
	}
	if patch.Tags != nil {
		value, err := model.NormalizeTags(*patch.Tags)
		if err != nil {
			return false, err
		}
		if !slices.Equal(value, *tags) {
			*tags = value
			changed = true
		}
	}
	return changed, nil
}

func (s *Server) updateProjectMetadata(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	if !requireProject(w, project) {
		return
	}
	if !s.requireEditProject(w, r, "project_metadata", project) {
		return
	}
	var patch metadataPatchRequest
	if err := decodeJSON(w, r, &patch); err != nil {
		writeDecodeError(w, err)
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
	changed, err := applyMetadataPatch(patch, &index.DisplayName, &index.Description, &index.Owner, &index.Tags)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	if changed {
		now := s.now().UTC()
		index.UpdatedAt = now
		index.UpdatedBy = principalFrom(ctx).Name
		index.Revision++
		if _, err := s.putProject(ctx, project, index, indexRevision, nil, nil, func(committed model.Record) audit.Event {
			return audit.Event{Op: "project_metadata", Project: project, Decision: "allow", Revision: committed.Revision, DurationMS: time.Since(start).Milliseconds()}
		}); err != nil {
			s.fail(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, metadataResponse{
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
	})
}

func (s *Server) updateEnvMetadata(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	if !requireProjectEnv(w, project, env) {
		return
	}
	if !s.requireEditProject(w, r, "env_metadata", project) {
		return
	}
	var patch metadataPatchRequest
	if err := decodeJSON(w, r, &patch); err != nil {
		writeDecodeError(w, err)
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
	changed, err := applyMetadataPatch(patch, &envMeta.DisplayName, &envMeta.Description, &envMeta.Owner, &envMeta.Tags)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	if changed {
		now := s.now().UTC()
		envMeta.UpdatedAt = now
		envMeta.UpdatedBy = principalFrom(ctx).Name
		index.Envs[env] = envMeta
		index.Revision++
		if _, err := s.putProject(ctx, project, index, indexRevision, nil, nil, func(committed model.Record) audit.Event {
			return audit.Event{Op: "env_metadata", Project: project, Env: env, Decision: "allow", Revision: committed.Revision, DurationMS: time.Since(start).Milliseconds()}
		}); err != nil {
			s.fail(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, metadataResponse{
		Project:     project,
		Env:         env,
		Slug:        env,
		DisplayName: model.DisplayNameOrSlug(envMeta.DisplayName, env),
		Description: envMeta.Description,
		Owner:       envMeta.Owner,
		Tags:        envMeta.Tags,
		CreatedAt:   timeOrNil(envMeta.CreatedAt),
		CreatedBy:   envMeta.CreatedBy,
		UpdatedAt:   timeOrNil(envMeta.UpdatedAt),
		UpdatedBy:   envMeta.UpdatedBy,
	})
}

func (s *Server) updateSecretMetadata(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	secretName := chi.URLParam(r, "secret")
	if !requireProjectEnvSecret(w, project, env, secretName) {
		return
	}
	if !s.requireEditSecret(w, r, "secret_metadata", project, env, secretName) {
		return
	}
	var patch metadataPatchRequest
	if err := decodeJSON(w, r, &patch); err != nil {
		writeDecodeError(w, err)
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
	meta, ok := envMeta.Secrets[secretName]
	if !ok {
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	changed, err := applyMetadataPatch(patch, &meta.DisplayName, &meta.Description, &meta.Owner, &meta.Tags)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	if changed {
		now := s.now().UTC()
		meta.UpdatedAt = now
		meta.UpdatedBy = principalFrom(ctx).Name
		envMeta.Secrets[secretName] = meta
		index.Envs[env] = envMeta
		index.Revision++
		if _, err := s.putProject(ctx, project, index, indexRevision, nil, nil, func(committed model.Record) audit.Event {
			return audit.Event{Op: "secret_metadata", Project: project, Env: env, Secret: secretName, Decision: "allow", Revision: committed.Revision, DurationMS: time.Since(start).Milliseconds()}
		}); err != nil {
			s.fail(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, metadataResponse{
		Project:     project,
		Env:         env,
		Secret:      secretName,
		Slug:        secretName,
		DisplayName: model.DisplayNameOrSlug(meta.DisplayName, secretName),
		Description: meta.Description,
		Owner:       meta.Owner,
		Tags:        meta.Tags,
		CreatedAt:   timeOrNil(meta.CreatedAt),
		CreatedBy:   meta.CreatedBy,
		UpdatedAt:   timeOrNil(meta.UpdatedAt),
		UpdatedBy:   meta.UpdatedBy,
	})
}

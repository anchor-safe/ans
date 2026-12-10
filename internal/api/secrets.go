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

type createSecretRequest struct {
	Name   string            `json:"name"`
	Fields map[string]string `json:"fields,omitempty"`
}

type createSecretResponse struct {
	Project         string `json:"project"`
	Env             string `json:"env"`
	Secret          string `json:"secret"`
	Revision        uint64 `json:"revision"`
	ProjectRevision uint64 `json:"project_revision"`
}

type secretResponse struct {
	Project         string            `json:"project"`
	Env             string            `json:"env"`
	Secret          string            `json:"secret"`
	Revision        uint64            `json:"revision"`
	ProjectRevision uint64            `json:"project_revision"`
	Fields          map[string]string `json:"fields"`
}

type secretPutRequest struct {
	IfRevision uint64            `json:"if_revision"`
	Fields     map[string]string `json:"fields"`
}

type secretPutResponse struct {
	ProjectRevision uint64 `json:"project_revision"`
	SecretRevision  uint64 `json:"secret_revision"`
}

func (s *Server) createSecret(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	if !requireProjectEnv(w, project, env) {
		return
	}
	var req createSecretRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if !model.ValidSecret(req.Name) {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid secret name", nil)
		return
	}
	if !s.requireEditSecret(w, r, "secret_create", project, env, req.Name) {
		return
	}
	if req.Fields == nil {
		req.Fields = map[string]string{}
	}
	for name, value := range req.Fields {
		if !model.ValidField(name) {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid field name", nil)
			return
		}
		if !requireValue(w, value) {
			return
		}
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
	if _, ok := envMeta.Secrets[req.Name]; ok {
		writeError(w, http.StatusConflict, codeConflict, "secret already exists", nil)
		return
	}
	id, err := model.NewSecretID()
	if err != nil {
		s.fail(w, err)
		return
	}
	now := s.now().UTC()
	doc := model.NewSecretDocument(project, env, id, now)
	for name, value := range req.Fields {
		doc.Fields[name] = model.FieldEntry{Value: value, UpdatedAt: now}
	}
	envMeta.Secrets[req.Name] = secretMeta(doc)
	index.Envs[env] = envMeta
	index.Revision++
	rec, err := s.putProject(ctx, project, index, indexRevision, []model.SecretDocument{doc}, nil, func(model.Record) audit.Event {
		return audit.Event{
			Op:         "secret_create",
			Project:    project,
			Env:        env,
			Secret:     req.Name,
			Fields:     secretFieldNames(doc.Fields),
			Decision:   "allow",
			Revision:   doc.Revision,
			DurationMS: time.Since(start).Milliseconds(),
		}
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.notifyChange(ctx, refresh.Change{Kind: refresh.KindSecretChange, Project: project, Env: env, Secret: req.Name})
	writeJSON(w, http.StatusCreated, createSecretResponse{
		Project:         project,
		Env:             env,
		Secret:          req.Name,
		Revision:        doc.Revision,
		ProjectRevision: rec.Revision,
	})
}

func (s *Server) getSecret(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	secretName := chi.URLParam(r, "secret")
	if !requireProjectEnvSecret(w, project, env, secretName) {
		return
	}
	if !s.requireViewSecret(w, r, "reveal_secret", project, env, secretName) {
		return
	}

	ctx := r.Context()

	index, doc, _, err := s.readSecret(ctx, project, env, secretName)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	if doc == nil {
		s.emit(ctx, audit.Event{Op: "reveal_secret", Project: project, Env: env, Secret: secretName, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	fields := make(map[string]string, len(doc.Fields))
	for name, entry := range doc.Fields {
		fields[name] = entry.Value
	}
	names := secretFieldNames(doc.Fields)
	if err := s.emitCritical(ctx, audit.Event{
		Op:         "reveal_secret",
		Project:    project,
		Env:        env,
		Secret:     secretName,
		Fields:     names,
		Decision:   "allow",
		Revision:   doc.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, secretResponse{
		Project:         project,
		Env:             env,
		Secret:          secretName,
		Revision:        doc.Revision,
		ProjectRevision: index.Revision,
		Fields:          fields,
	})
}

func (s *Server) putSecret(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	secretName := chi.URLParam(r, "secret")
	if !requireProjectEnvSecret(w, project, env, secretName) {
		return
	}
	if !s.requireEditSecret(w, r, "write_secret", project, env, secretName) {
		return
	}
	var req secretPutRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if req.Fields == nil {
		req.Fields = map[string]string{}
	}
	for name, value := range req.Fields {
		if !model.ValidField(name) {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid field name", nil)
			return
		}
		if !requireValue(w, value) {
			return
		}
	}

	ctx := r.Context()
	unlock := s.projectLocks.lock(project)
	defer unlock()

	index, doc, indexRevision, err := s.readSecret(ctx, project, env, secretName)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	if _, ok := index.Envs[env]; !ok {
		writeError(w, http.StatusNotFound, codeNotFound, "environment not found", nil)
		return
	}

	changed := doc == nil || !sameFields(doc.Fields, req.Fields)
	now := s.now().UTC()
	if doc != nil {
		if req.IfRevision != doc.Revision {
			writeError(w, http.StatusConflict, codeConflict, "secret revision does not match", nil)
			return
		}
		doc.Revision++
	} else {
		if req.IfRevision != 0 {
			writeError(w, http.StatusConflict, codeConflict, "secret does not exist at that revision", nil)
			return
		}
		id, err := model.NewSecretID()
		if err != nil {
			s.fail(w, err)
			return
		}
		created := model.NewSecretDocument(project, env, id, now)
		doc = &created
	}
	doc.UpdatedAt = now
	doc.Fields = make(map[string]model.FieldEntry, len(req.Fields))
	for name, value := range req.Fields {
		doc.Fields[name] = model.FieldEntry{Value: value, UpdatedAt: now}
	}
	envMeta := index.Envs[env]
	envMeta.Secrets[secretName] = secretMeta(*doc)
	index.Envs[env] = envMeta
	index.Revision++
	rec, err := s.putProject(ctx, project, index, indexRevision, []model.SecretDocument{*doc}, nil, func(committed model.Record) audit.Event {
		return audit.Event{
			Op:               "write_secret",
			Project:          project,
			Env:              env,
			Secret:           secretName,
			Fields:           secretFieldNames(doc.Fields),
			Decision:         "allow",
			Revision:         doc.Revision,
			CiphertextSHA256: audit.Digest(committed.Ciphertext),
			DurationMS:       time.Since(start).Milliseconds(),
		}
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	if changed {
		s.notifyChange(ctx, refresh.Change{Kind: refresh.KindSecretChange, Project: project, Env: env, Secret: secretName})
	}
	writeJSON(w, http.StatusOK, secretPutResponse{ProjectRevision: rec.Revision, SecretRevision: doc.Revision})
}

func (s *Server) deleteSecret(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	secretName := chi.URLParam(r, "secret")
	if !requireProjectEnvSecret(w, project, env, secretName) {
		return
	}
	if !s.requireEditSecret(w, r, "secret_delete", project, env, secretName) {
		return
	}

	ctx := r.Context()
	unlock := s.projectLocks.lock(project)
	defer unlock()

	index, doc, indexRevision, err := s.readSecret(ctx, project, env, secretName)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	if _, ok := index.Envs[env]; !ok {
		writeError(w, http.StatusNotFound, codeNotFound, "environment not found", nil)
		return
	}
	if doc == nil {
		s.emit(ctx, audit.Event{Op: "secret_delete", Project: project, Env: env, Secret: secretName, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	envMeta := index.Envs[env]
	meta := envMeta.Secrets[secretName]
	delete(envMeta.Secrets, secretName)
	index.Envs[env] = envMeta
	index.Revision++
	_, err = s.putProject(ctx, project, index, indexRevision, nil, []string{meta.ID}, func(committed model.Record) audit.Event {
		return audit.Event{
			Op:               "secret_delete",
			Project:          project,
			Env:              env,
			Secret:           secretName,
			Decision:         "allow",
			Revision:         committed.Revision,
			CiphertextSHA256: audit.Digest(committed.Ciphertext),
			DurationMS:       time.Since(start).Milliseconds(),
		}
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.notifyChange(ctx, refresh.Change{Kind: refresh.KindSecretDelete, Project: project, Env: env, Secret: secretName})
	w.WriteHeader(http.StatusNoContent)
}

func secretMeta(doc model.SecretDocument) model.SecretMeta {
	fields := secretFieldNames(doc.Fields)
	sort.Strings(fields)
	return model.SecretMeta{
		ID:        doc.ID,
		Revision:  doc.Revision,
		UpdatedAt: doc.UpdatedAt,
		Fields:    fields,
	}
}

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

type createSecretRequest struct {
	Name string `json:"name"`
}

type createSecretResponse struct {
	Project         string `json:"project"`
	Secret          string `json:"secret"`
	Revision        uint64 `json:"revision"`
	ProjectRevision uint64 `json:"project_revision"`
}

type secretResponse struct {
	Project         string            `json:"project"`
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

func secretFieldNames(fields map[string]model.FieldEntry) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *Server) createSecret(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	if !requireProject(w, project) {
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
	if !s.requireEditSecret(w, r, "secret_create", project, req.Name) {
		return
	}

	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, revision, err := s.loadDocument(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	if _, ok := doc.Secrets[req.Name]; ok {
		writeError(w, http.StatusConflict, codeConflict, "secret already exists", nil)
		return
	}
	secret := model.NewSecret(s.now())
	doc.Secrets[req.Name] = secret
	rec, err := s.saveDocument(ctx, project, doc, revision)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.emit(ctx, audit.Event{
		Op:         "secret_create",
		Project:    project,
		Secret:     req.Name,
		Decision:   "allow",
		Revision:   secret.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusCreated, createSecretResponse{
		Project:         project,
		Secret:          req.Name,
		Revision:        secret.Revision,
		ProjectRevision: rec.Revision,
	})
}

// getSecret is the only value-bearing read: it returns every field of one
// secret in a single audited response.
func (s *Server) getSecret(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	secretName := chi.URLParam(r, "secret")
	if !requireProjectSecret(w, project, secretName) {
		return
	}
	if !s.requireViewSecret(w, r, "reveal_secret", project, secretName) {
		return
	}

	ctx := r.Context()
	doc, revision, err := s.loadDocument(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	secret, ok := doc.Secrets[secretName]
	if !ok {
		s.emit(ctx, audit.Event{Op: "reveal_secret", Project: project, Secret: secretName, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	fields := make(map[string]string, len(secret.Fields))
	for name, entry := range secret.Fields {
		fields[name] = entry.Value
	}
	names := secretFieldNames(secret.Fields)
	s.emit(ctx, audit.Event{
		Op:         "reveal_secret",
		Project:    project,
		Secret:     secretName,
		Fields:     names,
		Decision:   "allow",
		Revision:   secret.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, secretResponse{
		Project:         project,
		Secret:          secretName,
		Revision:        secret.Revision,
		ProjectRevision: revision,
		Fields:          fields,
	})
}

// putSecret atomically replaces every field of a secret, creating the secret
// when if_revision is zero. It is the JSON/fields editor save path.
func (s *Server) putSecret(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	secretName := chi.URLParam(r, "secret")
	if !requireProjectSecret(w, project, secretName) {
		return
	}
	if !s.requireEditSecret(w, r, "write_secret", project, secretName) {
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
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, revision, err := s.loadDocument(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}

	now := s.now().UTC()
	secret, exists := doc.Secrets[secretName]
	if exists {
		if req.IfRevision != secret.Revision {
			writeError(w, http.StatusConflict, codeConflict, "secret revision does not match", nil)
			return
		}
		secret.Revision++
	} else {
		if req.IfRevision != 0 {
			writeError(w, http.StatusConflict, codeConflict, "secret does not exist at that revision", nil)
			return
		}
		secret = model.NewSecret(now)
	}
	secret.UpdatedAt = now
	secret.Fields = make(map[string]model.FieldEntry, len(req.Fields))
	for name, value := range req.Fields {
		secret.Fields[name] = model.FieldEntry{Value: value, UpdatedAt: now}
	}
	doc.Secrets[secretName] = secret
	rec, err := s.saveDocument(ctx, project, doc, revision)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.emit(ctx, audit.Event{
		Op:               "write_secret",
		Project:          project,
		Secret:           secretName,
		Fields:           secretFieldNames(secret.Fields),
		Decision:         "allow",
		Revision:         secret.Revision,
		CiphertextSHA256: audit.Digest(rec.Ciphertext),
		DurationMS:       time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, secretPutResponse{ProjectRevision: rec.Revision, SecretRevision: secret.Revision})
}

func (s *Server) deleteSecret(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	secretName := chi.URLParam(r, "secret")
	if !requireProjectSecret(w, project, secretName) {
		return
	}
	if !s.requireEditSecret(w, r, "secret_delete", project, secretName) {
		return
	}

	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, revision, err := s.loadDocument(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	if _, ok := doc.Secrets[secretName]; !ok {
		s.emit(ctx, audit.Event{Op: "secret_delete", Project: project, Secret: secretName, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	delete(doc.Secrets, secretName)
	rec, err := s.saveDocument(ctx, project, doc, revision)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.emit(ctx, audit.Event{
		Op:               "secret_delete",
		Project:          project,
		Secret:           secretName,
		Decision:         "allow",
		Revision:         rec.Revision,
		CiphertextSHA256: audit.Digest(rec.Ciphertext),
		DurationMS:       time.Since(start).Milliseconds(),
	})
	w.WriteHeader(http.StatusNoContent)
}

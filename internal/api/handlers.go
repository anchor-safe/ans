package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

const maxResolveRefs = 256

type putRequest struct {
	Value string `json:"value"`
}

type fieldPutResponse struct {
	Project         string `json:"project"`
	Secret          string `json:"secret"`
	Field           string `json:"field"`
	ProjectRevision uint64 `json:"project_revision"`
	SecretRevision  uint64 `json:"secret_revision"`
}

type fieldResponse struct {
	Project         string `json:"project"`
	Secret          string `json:"secret"`
	Field           string `json:"field"`
	Value           string `json:"value"`
	Revision        uint64 `json:"revision"`
	ProjectRevision uint64 `json:"project_revision"`
}

type resolveRef struct {
	Project string `json:"project"`
	Secret  string `json:"secret"`
	Field   string `json:"field"`
}

type resolveRequest struct {
	Refs []resolveRef `json:"refs"`
}

type resolveResponse struct {
	Revisions map[string]uint64 `json:"revisions"`
	Values    map[string]string `json:"values"`
}

type statusResponse struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
}

func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	reason := ""
	if s.keys == nil {
		reason = "key_missing"
	} else if degraded, _ := s.degraded.Load().(string); degraded != "" {
		reason = degraded
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		switch _, err := s.store.StoreID(ctx); {
		case errors.Is(err, store.ErrNotInitialized):
			reason = "raft_bootstrapping"
		case errors.Is(err, store.ErrUnavailable):
			reason = "raft_unavailable"
		case err != nil:
			s.logger.Error("readiness check failed", "error", err)
			reason = "store_unavailable"
		}
	}
	if reason != "" {
		writeJSON(w, http.StatusServiceUnavailable, statusResponse{Status: "not_ready", Reason: reason})
		return
	}
	writeJSON(w, http.StatusOK, statusResponse{Status: "ready"})
}

// loadDocument decrypts a project and returns it with the stored revision.
func (s *Server) loadDocument(ctx context.Context, project string) (model.Document, uint64, error) {
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		return model.Document{}, 0, err
	}
	rec, err := s.store.GetProject(ctx, project)
	if err != nil {
		return model.Document{}, 0, err
	}
	doc, err := s.keys.Decrypt(storeID, project, rec)
	if err != nil {
		return model.Document{}, 0, err
	}
	return doc, rec.Revision, nil
}

// saveDocument encrypts doc as the next revision and applies it with CAS.
func (s *Server) saveDocument(ctx context.Context, project string, doc model.Document, ifRevision uint64) (model.Record, error) {
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		return model.Record{}, err
	}
	doc.Revision = ifRevision + 1
	rec, err := s.keys.Encrypt(storeID, project, doc)
	if err != nil {
		return model.Record{}, err
	}
	if err := s.store.PutProject(ctx, project, rec, ifRevision); err != nil {
		return model.Record{}, err
	}
	return rec, nil
}

func (s *Server) putField(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	secretName := chi.URLParam(r, "secret")
	field := chi.URLParam(r, "field")
	if !requireProjectSecretField(w, project, secretName, field) {
		return
	}
	if !s.requireEditSecret(w, r, "put", project, secretName) {
		return
	}

	var req putRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if !requireValue(w, req.Value) {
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

	now := s.now().UTC()
	secret, exists := doc.Secrets[secretName]
	if !exists {
		secret = model.NewSecret(now)
	} else {
		secret.Revision++
	}
	secret.UpdatedAt = now
	secret.Fields[field] = model.FieldEntry{Value: req.Value, UpdatedAt: now}
	doc.Secrets[secretName] = secret
	rec, err := s.saveDocument(ctx, project, doc, revision)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.emit(ctx, audit.Event{
		Op:               "put",
		Project:          project,
		Secret:           secretName,
		Field:            field,
		Decision:         "allow",
		Revision:         secret.Revision,
		CiphertextSHA256: audit.Digest(rec.Ciphertext),
		DurationMS:       time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, fieldPutResponse{
		Project:         project,
		Secret:          secretName,
		Field:           field,
		ProjectRevision: rec.Revision,
		SecretRevision:  secret.Revision,
	})
}

func (s *Server) getField(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	secretName := chi.URLParam(r, "secret")
	field := chi.URLParam(r, "field")
	if !requireProjectSecretField(w, project, secretName, field) {
		return
	}
	if !s.requireViewSecret(w, r, "reveal", project, secretName) {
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
		s.emit(ctx, audit.Event{Op: "reveal", Project: project, Secret: secretName, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	entry, ok := secret.Fields[field]
	if !ok {
		s.emit(ctx, audit.Event{Op: "reveal", Project: project, Secret: secretName, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "field not found", nil)
		return
	}
	s.emit(ctx, audit.Event{
		Op:         "reveal",
		Project:    project,
		Secret:     secretName,
		Field:      field,
		Decision:   "allow",
		Revision:   secret.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, fieldResponse{
		Project:         project,
		Secret:          secretName,
		Field:           field,
		Value:           entry.Value,
		Revision:        secret.Revision,
		ProjectRevision: revision,
	})
}

func (s *Server) deleteField(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	secretName := chi.URLParam(r, "secret")
	field := chi.URLParam(r, "field")
	if !requireProjectSecretField(w, project, secretName, field) {
		return
	}
	if !s.requireEditSecret(w, r, "delete", project, secretName) {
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
	secret, ok := doc.Secrets[secretName]
	if !ok {
		s.emit(ctx, audit.Event{Op: "delete", Project: project, Secret: secretName, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	if _, ok := secret.Fields[field]; !ok {
		s.emit(ctx, audit.Event{Op: "delete", Project: project, Secret: secretName, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "field not found", nil)
		return
	}
	delete(secret.Fields, field)
	secret.Revision++
	secret.UpdatedAt = s.now().UTC()
	doc.Secrets[secretName] = secret
	rec, err := s.saveDocument(ctx, project, doc, revision)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.emit(ctx, audit.Event{
		Op:               "delete",
		Project:          project,
		Secret:           secretName,
		Field:            field,
		Decision:         "allow",
		Revision:         secret.Revision,
		CiphertextSHA256: audit.Digest(rec.Ciphertext),
		DurationMS:       time.Since(start).Milliseconds(),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	var req resolveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if len(req.Refs) == 0 {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "at least one reference is required", nil)
		return
	}
	if len(req.Refs) > maxResolveRefs {
		writeError(w, http.StatusBadRequest, codeTooManyRefs, "too many references in one request", map[string]any{"limit": maxResolveRefs})
		return
	}

	seen := make(map[string]resolveRef, len(req.Refs))
	order := make([]string, 0, len(req.Refs))
	for _, ref := range req.Refs {
		if !model.ValidProject(ref.Project) || !model.ValidSecret(ref.Secret) || !model.ValidField(ref.Field) {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid reference", nil)
			return
		}
		key := resolveKey(ref.Project, ref.Secret, ref.Field)
		if _, ok := seen[key]; !ok {
			seen[key] = ref
			order = append(order, key)
		}
	}

	principal := principalFrom(r.Context())
	forbidden := make([]string, 0)
	for _, key := range order {
		ref := seen[key]
		if !principal.CanViewSecret(ref.Project, ref.Secret) {
			forbidden = append(forbidden, key)
		}
	}
	if len(forbidden) > 0 {
		sort.Strings(forbidden)
		s.emit(r.Context(), audit.Event{
			Op:         "resolve",
			Fields:     order,
			Decision:   "deny",
			DurationMS: time.Since(start).Milliseconds(),
		})
		writeError(w, http.StatusForbidden, codeForbidden, "access to one or more references is denied", map[string]any{"forbidden": forbidden})
		return
	}

	ctx := r.Context()
	groups := make(map[string][]resolveRef)
	projects := make([]string, 0)
	for _, key := range order {
		ref := seen[key]
		if _, ok := groups[ref.Project]; !ok {
			projects = append(projects, ref.Project)
		}
		groups[ref.Project] = append(groups[ref.Project], ref)
	}

	values := make(map[string]string, len(order))
	revisions := make(map[string]uint64, len(projects))
	missing := make([]string, 0)

	for _, project := range projects {
		doc, _, err := s.loadDocument(ctx, project)
		if errors.Is(err, store.ErrNotFound) {
			for _, ref := range groups[project] {
				missing = append(missing, resolveKey(ref.Project, ref.Secret, ref.Field))
			}
			continue
		}
		if err != nil {
			s.failDecrypt(w, err)
			return
		}
		for _, ref := range groups[project] {
			key := resolveKey(ref.Project, ref.Secret, ref.Field)
			secret, ok := doc.Secrets[ref.Secret]
			if !ok {
				missing = append(missing, key)
				continue
			}
			revisions[ref.Project+"/"+ref.Secret] = secret.Revision
			entry, ok := secret.Fields[ref.Field]
			if !ok {
				missing = append(missing, key)
				continue
			}
			values[key] = entry.Value
		}
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		s.emit(ctx, audit.Event{
			Op:         "resolve",
			Fields:     order,
			Decision:   "deny",
			DurationMS: time.Since(start).Milliseconds(),
		})
		writeError(w, http.StatusNotFound, codeNotFound, "one or more references were not found", map[string]any{"missing": missing})
		return
	}

	s.emit(ctx, audit.Event{
		Op:         "resolve",
		Fields:     order,
		Decision:   "allow",
		DurationMS: time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, resolveResponse{Revisions: revisions, Values: values})
}

func resolveKey(project, secret, field string) string {
	return project + "/" + secret + "#" + field
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxDocumentBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("unexpected trailing JSON")
	}
	return nil
}

func (s *Server) emit(ctx context.Context, event audit.Event) {
	event.RequestID = requestIDFrom(ctx)
	principal := principalFrom(ctx)
	if event.Caller == "" {
		event.Caller = principal.Name
	}
	if event.CallerID == "" {
		event.CallerID = principal.ID
	}
	if err := s.audit.Emit(event); err != nil {
		s.logger.Error("audit emit failed", "error", err)
	}
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrRevisionConflict):
		writeError(w, http.StatusConflict, codeConflict, "revision conflict; reload and retry", nil)
	case errors.Is(err, store.ErrUnavailable):
		s.logger.Warn("store cannot serve the request", "error", err)
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "the cluster cannot serve this request; retry", nil)
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "not found", nil)
	case errors.Is(err, model.ErrDocumentTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, codePayloadTooLarge, "project document exceeds the size limit", nil)
	default:
		s.logger.Error("request failed", "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "internal error", nil)
	}
}

func (s *Server) failDecrypt(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, model.ErrSchemaUnsupported):
		s.logger.Error("stored project uses an unsupported schema", "error", err)
		writeError(w, http.StatusUnprocessableEntity, codeSchemaUnsupported, "stored project uses an unsupported schema; start with a fresh store", nil)
	case errors.Is(err, crypto.ErrDecrypt):
		s.degraded.Store("key_mismatch")
		s.logger.Error("stored record cannot be decrypted with the loaded key")
		writeError(w, http.StatusInternalServerError, codeKeyMismatch, "stored data cannot be decrypted with the loaded key", nil)
	case errors.Is(err, model.ErrCorrupt):
		s.logger.Error("stored record failed consistency checks")
		writeError(w, http.StatusInternalServerError, codeCorrupt, "stored data failed consistency checks", nil)
	default:
		s.fail(w, err)
	}
}

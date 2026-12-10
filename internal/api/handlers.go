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
	"github.com/anchor-safe/ans/internal/refresh"
	"github.com/anchor-safe/ans/internal/store"
)

const maxResolveRefs = 256

type putRequest struct {
	Value string `json:"value"`
}

type fieldPutResponse struct {
	Project         string `json:"project"`
	Env             string `json:"env"`
	Secret          string `json:"secret"`
	Field           string `json:"field"`
	ProjectRevision uint64 `json:"project_revision"`
	SecretRevision  uint64 `json:"secret_revision"`
}

type fieldResponse struct {
	Project         string `json:"project"`
	Env             string `json:"env"`
	Secret          string `json:"secret"`
	Field           string `json:"field"`
	Value           string `json:"value"`
	Revision        uint64 `json:"revision"`
	ProjectRevision uint64 `json:"project_revision"`
}

type resolveRef struct {
	Project string `json:"project"`
	Env     string `json:"env"`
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
	reason := s.readinessReason(r.Context())
	if reason != "" {
		if s.metrics != nil {
			s.metrics.Ready.Set(0)
		}
		writeJSON(w, http.StatusServiceUnavailable, statusResponse{Status: "not_ready", Reason: reason})
		return
	}
	if s.metrics != nil {
		s.metrics.Ready.Set(1)
	}
	writeJSON(w, http.StatusOK, statusResponse{Status: "ready"})
}

// readinessReason returns an empty string when the node is ready.
func (s *Server) readinessReason(ctx context.Context) string {
	if s.keys == nil {
		return "key_missing"
	}
	if degraded, _ := s.degraded.Load().(string); degraded != "" {
		return degraded
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	switch _, err := s.store.StoreID(ctx); {
	case errors.Is(err, store.ErrNotInitialized):
		return "raft_bootstrapping"
	case errors.Is(err, store.ErrUnavailable):
		return "raft_unavailable"
	case err != nil:
		s.logger.Error("readiness check failed", "error", err)
		return "store_unavailable"
	}
	if s.leader != nil {
		info, leaderErr := s.leader.Leader(ctx)
		if leaderErr != nil || (!info.IsLeader && info.URL == "") {
			return "raft_unavailable"
		}
	}
	return ""
}

// readIndex returns the decrypted index and its stored revision.
func (s *Server) readIndex(ctx context.Context, project string) (model.Index, uint64, error) {
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		return model.Index{}, 0, err
	}
	var index model.Index
	var revision uint64
	err = s.store.ReadProject(ctx, project, func(reader store.ProjectReader) error {
		rec, err := reader.Index()
		if err != nil {
			return err
		}
		revision = rec.Revision
		index, err = s.keys.DecryptIndex(storeID, project, rec)
		return err
	})
	return index, revision, err
}

// readSecret returns the index, optional secret document and index revision.
func (s *Server) readSecret(ctx context.Context, project, env, name string) (model.Index, *model.SecretDocument, uint64, error) {
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		return model.Index{}, nil, 0, err
	}
	var index model.Index
	var doc *model.SecretDocument
	var revision uint64
	err = s.store.ReadProject(ctx, project, func(reader store.ProjectReader) error {
		rec, err := reader.Index()
		if err != nil {
			return err
		}
		revision = rec.Revision
		index, err = s.keys.DecryptIndex(storeID, project, rec)
		if err != nil {
			return err
		}
		envMeta, ok := index.Envs[env]
		if !ok {
			return nil
		}
		meta, ok := envMeta.Secrets[name]
		if !ok {
			return nil
		}
		secretRec, err := reader.Secret(meta.ID)
		if err != nil {
			return err
		}
		decoded, err := s.keys.DecryptSecret(storeID, project, env, meta.ID, secretRec)
		if err != nil {
			return err
		}
		if err := validateSecretMeta(index, env, name, decoded); err != nil {
			return err
		}
		doc = &decoded
		return nil
	})
	return index, doc, revision, err
}

func (s *Server) decryptIndex(ctx context.Context, project string, rec model.Record) (model.Index, error) {
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		return model.Index{}, err
	}
	return s.keys.DecryptIndex(storeID, project, rec)
}

func validateSecretMeta(index model.Index, env, name string, doc model.SecretDocument) error {
	envMeta, ok := index.Envs[env]
	if !ok {
		return model.ErrCorrupt
	}
	meta, ok := envMeta.Secrets[name]
	if !ok {
		return model.ErrCorrupt
	}
	if doc.Project != index.Project || doc.Env != env || doc.ID != meta.ID || doc.Revision != meta.Revision {
		return model.ErrCorrupt
	}
	fields := secretFieldNames(doc.Fields)
	sort.Strings(fields)
	if len(fields) != len(meta.Fields) {
		return model.ErrCorrupt
	}
	for i := range fields {
		if fields[i] != meta.Fields[i] {
			return model.ErrCorrupt
		}
	}
	return nil
}

// putProject encrypts the index and changed secrets and submits them with the
// audit event. The event builder receives the committed index record so it can
// include the ciphertext digest; when the store supports AuditedStore the data
// and audit are one transaction.
func (s *Server) putProject(ctx context.Context, project string, index model.Index, ifIndexRevision uint64, secrets []model.SecretDocument, deletes []string, event func(model.Record) audit.Event) (model.Record, error) {
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		return model.Record{}, err
	}
	indexRec, err := s.keys.EncryptIndex(storeID, project, index)
	if err != nil {
		return model.Record{}, err
	}
	puts := make([]store.SecretRecord, 0, len(secrets))
	for _, doc := range secrets {
		rec, err := s.keys.EncryptSecret(storeID, project, doc)
		if err != nil {
			return model.Record{}, err
		}
		puts = append(puts, store.SecretRecord{ID: doc.ID, Record: rec})
	}
	if s.audited != nil && event != nil {
		ev := s.fillAudit(ctx, event(indexRec))
		if err := s.audited.PutProjectWithAudit(ctx, project, indexRec, ifIndexRevision, puts, deletes, []audit.Event{ev}, s.auditRet); err != nil {
			return model.Record{}, err
		}
		s.writeAudit(ev)
		return indexRec, nil
	}
	if err := s.store.PutProject(ctx, project, indexRec, ifIndexRevision, puts, deletes); err != nil {
		return model.Record{}, err
	}
	if event != nil {
		if err := s.emitCritical(ctx, event(indexRec)); err != nil {
			return model.Record{}, store.ErrAuditUnavailable
		}
	}
	return indexRec, nil
}

func (s *Server) putField(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	secretName := chi.URLParam(r, "secret")
	field := chi.URLParam(r, "field")
	if !requireProjectEnvSecretField(w, project, env, secretName, field) {
		return
	}
	if !s.requireEditSecret(w, r, "put", project, env, secretName) {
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

	changed := true
	if doc != nil {
		if old, ok := doc.Fields[field]; ok && old.Value == req.Value {
			changed = false
		}
	}
	now := s.now().UTC()
	if doc == nil {
		id, err := model.NewSecretID()
		if err != nil {
			s.fail(w, err)
			return
		}
		created := model.NewSecretDocument(project, env, id, now)
		doc = &created
	} else {
		doc.Revision++
	}
	doc.UpdatedAt = now
	doc.Fields[field] = model.FieldEntry{Value: req.Value, UpdatedAt: now}
	envMeta := index.Envs[env]
	envMeta.Secrets[secretName] = secretMeta(*doc)
	index.Envs[env] = envMeta
	index.Revision++
	rec, err := s.putProject(ctx, project, index, indexRevision, []model.SecretDocument{*doc}, nil, func(committed model.Record) audit.Event {
		return audit.Event{
			Op:               "put",
			Project:          project,
			Env:              env,
			Secret:           secretName,
			Field:            field,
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
		s.notifyChange(ctx, refresh.Change{Kind: refresh.KindFieldSet, Project: project, Env: env, Secret: secretName, Field: field})
	}
	writeJSON(w, http.StatusOK, fieldPutResponse{
		Project:         project,
		Env:             env,
		Secret:          secretName,
		Field:           field,
		ProjectRevision: rec.Revision,
		SecretRevision:  doc.Revision,
	})
}

func (s *Server) getField(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	secretName := chi.URLParam(r, "secret")
	field := chi.URLParam(r, "field")
	if !requireProjectEnvSecretField(w, project, env, secretName, field) {
		return
	}
	if !s.requireViewSecret(w, r, "reveal", project, env, secretName) {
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
		s.emit(ctx, audit.Event{Op: "reveal", Project: project, Env: env, Secret: secretName, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	entry, ok := doc.Fields[field]
	if !ok {
		s.emit(ctx, audit.Event{Op: "reveal", Project: project, Env: env, Secret: secretName, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "field not found", nil)
		return
	}
	if err := s.emitCritical(ctx, audit.Event{
		Op:         "reveal",
		Project:    project,
		Env:        env,
		Secret:     secretName,
		Field:      field,
		Decision:   "allow",
		Revision:   doc.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, fieldResponse{
		Project:         project,
		Env:             env,
		Secret:          secretName,
		Field:           field,
		Value:           entry.Value,
		Revision:        doc.Revision,
		ProjectRevision: index.Revision,
	})
}

func (s *Server) deleteField(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	env := chi.URLParam(r, "env")
	secretName := chi.URLParam(r, "secret")
	field := chi.URLParam(r, "field")
	if !requireProjectEnvSecretField(w, project, env, secretName, field) {
		return
	}
	if !s.requireEditSecret(w, r, "delete", project, env, secretName) {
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
		s.emit(ctx, audit.Event{Op: "delete", Project: project, Env: env, Secret: secretName, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "secret not found", nil)
		return
	}
	if _, ok := doc.Fields[field]; !ok {
		s.emit(ctx, audit.Event{Op: "delete", Project: project, Env: env, Secret: secretName, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "field not found", nil)
		return
	}
	delete(doc.Fields, field)
	doc.Revision++
	doc.UpdatedAt = s.now().UTC()
	envMeta := index.Envs[env]
	envMeta.Secrets[secretName] = secretMeta(*doc)
	index.Envs[env] = envMeta
	index.Revision++
	_, err = s.putProject(ctx, project, index, indexRevision, []model.SecretDocument{*doc}, nil, func(committed model.Record) audit.Event {
		return audit.Event{
			Op:               "delete",
			Project:          project,
			Env:              env,
			Secret:           secretName,
			Field:            field,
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
	s.notifyChange(ctx, refresh.Change{Kind: refresh.KindFieldDelete, Project: project, Env: env, Secret: secretName, Field: field})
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
		if !model.ValidProject(ref.Project) || !model.ValidEnv(ref.Env) || !model.ValidSecret(ref.Secret) || !model.ValidField(ref.Field) {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid reference", nil)
			return
		}
		key := resolveKey(ref.Project, ref.Env, ref.Secret, ref.Field)
		if _, ok := seen[key]; !ok {
			seen[key] = ref
			order = append(order, key)
		}
	}

	principal := principalFrom(r.Context())
	forbidden := make([]string, 0)
	for _, key := range order {
		ref := seen[key]
		if !principal.CanViewSecret(ref.Project, ref.Env, ref.Secret) {
			forbidden = append(forbidden, key)
		}
	}
	if len(forbidden) > 0 {
		sort.Strings(forbidden)
		s.emit(r.Context(), audit.Event{Op: "resolve", Fields: order, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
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
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}

	for _, project := range projects {
		err := s.store.ReadProject(ctx, project, func(reader store.ProjectReader) error {
			indexRec, err := reader.Index()
			if err != nil {
				return err
			}
			index, err := s.keys.DecryptIndex(storeID, project, indexRec)
			if err != nil {
				return err
			}
			ids := make([]string, 0, len(groups[project]))
			metas := make(map[string]model.SecretMeta)
			for _, ref := range groups[project] {
				envMeta, ok := index.Envs[ref.Env]
				if !ok {
					missing = append(missing, resolveKey(ref.Project, ref.Env, ref.Secret, ref.Field))
					continue
				}
				meta, ok := envMeta.Secrets[ref.Secret]
				if !ok {
					missing = append(missing, resolveKey(ref.Project, ref.Env, ref.Secret, ref.Field))
					continue
				}
				metas[ref.Env+"/"+ref.Secret] = meta
				ids = append(ids, meta.ID)
			}
			records, err := reader.Secrets(ids)
			if err != nil {
				return err
			}
			for _, ref := range groups[project] {
				meta, ok := metas[ref.Env+"/"+ref.Secret]
				if !ok {
					continue
				}
				doc, err := s.keys.DecryptSecret(storeID, project, ref.Env, meta.ID, records[meta.ID])
				if err != nil {
					return err
				}
				if err := validateSecretMeta(index, ref.Env, ref.Secret, doc); err != nil {
					return err
				}
				revisions[project+"/"+ref.Env+"/"+ref.Secret] = meta.Revision
				entry, ok := doc.Fields[ref.Field]
				if !ok {
					missing = append(missing, resolveKey(ref.Project, ref.Env, ref.Secret, ref.Field))
					continue
				}
				values[resolveKey(ref.Project, ref.Env, ref.Secret, ref.Field)] = entry.Value
			}
			return nil
		})
		if errors.Is(err, store.ErrNotFound) {
			for _, ref := range groups[project] {
				missing = append(missing, resolveKey(ref.Project, ref.Env, ref.Secret, ref.Field))
			}
			continue
		}
		if err != nil {
			s.failDecrypt(w, err)
			return
		}
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		s.emit(ctx, audit.Event{Op: "resolve", Fields: order, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "one or more references were not found", map[string]any{"missing": missing})
		return
	}
	if err := s.emitCritical(ctx, audit.Event{Op: "resolve", Fields: order, Decision: "allow", DurationMS: time.Since(start).Milliseconds()}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, resolveResponse{Revisions: revisions, Values: values})
}

func resolveKey(project, env, secret, field string) string {
	return project + "/" + env + "/" + secret + "#" + field
}

func secretFieldNames(fields map[string]model.FieldEntry) []string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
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

func (s *Server) fillAudit(ctx context.Context, event audit.Event) audit.Event {
	event.RequestID = requestIDFrom(ctx)
	principal := principalFrom(ctx)
	if event.Caller == "" {
		event.Caller = principal.Name
	}
	if event.CallerID == "" {
		event.CallerID = principal.ID
	}
	if event.Time == "" {
		event.Time = s.now().UTC().Format(time.RFC3339Nano)
	}
	return event
}

func (s *Server) writeAudit(event audit.Event) {
	if err := s.audit.Emit(event); err != nil {
		s.logger.Error("audit emit failed", "error", err)
	}
}

// emit writes stdout and best-effort replicated audit. Use it for denials and
// events that must not change the operation outcome. The replicated append is
// bounded and asynchronous so a slow log cannot delay a deny response.
func (s *Server) emit(ctx context.Context, event audit.Event) {
	event = s.fillAudit(ctx, event)
	s.writeAudit(event)
	if s.auditLog == nil {
		return
	}
	select {
	case s.auditSlots <- struct{}{}:
		go func() {
			defer func() { <-s.auditSlots }()
			if err := s.auditLog.AppendAudit(context.WithoutCancel(ctx), []audit.Event{event}, s.auditRet); err != nil {
				s.logger.Error("audit append failed", "error", err)
			}
		}()
	default:
		if s.metrics != nil {
			s.metrics.AuditDropped.Inc()
		}
		s.logger.Warn("audit append dropped; deny audit queue is full", "op", event.Op)
	}
}

// emitCritical writes stdout and requires the replicated append to succeed.
// Successful allow paths use it so an unaudited success is never reported.
func (s *Server) emitCritical(ctx context.Context, event audit.Event) error {
	event = s.fillAudit(ctx, event)
	s.writeAudit(event)
	if s.auditLog == nil {
		return nil
	}
	if err := s.auditLog.AppendAudit(ctx, []audit.Event{event}, s.auditRet); err != nil {
		s.logger.Error("critical audit append failed", "error", err)
		return err
	}
	return nil
}

func (s *Server) auditUnavailable(w http.ResponseWriter) {
	writeError(w, http.StatusServiceUnavailable, codeNotReady, "audit log is unavailable; retry", nil)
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
	case errors.Is(err, store.ErrAuditUnavailable):
		s.auditUnavailable(w)
	case errors.Is(err, model.ErrDocumentTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, codePayloadTooLarge, "project or secret document exceeds the size limit", nil)
	default:
		s.logger.Error("request failed", "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal, "internal error", nil)
	}
}

func (s *Server) failDecrypt(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, model.ErrSchemaUnsupported):
		s.logger.Error("stored record uses an unsupported schema", "error", err)
		writeError(w, http.StatusUnprocessableEntity, codeSchemaUnsupported, "stored data uses an unsupported schema; start with a fresh store", nil)
	case errors.Is(err, crypto.ErrDecrypt):
		s.degraded.Store("key_mismatch")
		s.logger.Error("stored record cannot be decrypted with the loaded key")
		writeError(w, http.StatusInternalServerError, codeKeyMismatch, "stored data cannot be decrypted with the loaded key", nil)
	case errors.Is(err, model.ErrCorrupt):
		s.logger.Error("stored record failed consistency checks", "error", err)
		writeError(w, http.StatusInternalServerError, codeCorrupt, "stored data failed consistency checks", nil)
	default:
		s.fail(w, err)
	}
}

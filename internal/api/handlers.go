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

type putResponse struct {
	Project  string `json:"project"`
	Field    string `json:"field"`
	Revision uint64 `json:"revision"`
}

type getResponse struct {
	Project  string `json:"project"`
	Field    string `json:"field"`
	Value    string `json:"value"`
	Revision uint64 `json:"revision"`
}

type projectSummary struct {
	Name     string `json:"name"`
	Revision uint64 `json:"revision"`
}

type listProjectsResponse struct {
	Projects []projectSummary `json:"projects"`
}

type projectResponse struct {
	Project  string            `json:"project"`
	Revision uint64            `json:"revision"`
	Fields   map[string]string `json:"fields"`
}

type resolveRef struct {
	Project string `json:"project"`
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

func (s *Server) putField(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	field := chi.URLParam(r, "field")
	if !requireNames(w, project, field) {
		return
	}
	if !s.requireEdit(w, r, "put", project) {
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

	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}

	doc := model.NewDocument(project)
	var ifRevision uint64
	rec, err := s.store.GetProject(ctx, project)
	switch {
	case err == nil:
		doc, err = s.keys.Decrypt(storeID, project, rec)
		if err != nil {
			s.failDecrypt(w, err)
			return
		}
		ifRevision = rec.Revision
		doc.Revision = rec.Revision + 1
	case errors.Is(err, store.ErrNotFound):
		// A new project starts at revision 1 from NewDocument.
	default:
		s.fail(w, err)
		return
	}

	doc.Fields[field] = model.FieldEntry{Value: req.Value, UpdatedAt: s.now().UTC()}
	newRecord, err := s.keys.Encrypt(storeID, project, doc)
	if err != nil {
		s.writeStorageError(w, err)
		return
	}
	if err := s.store.PutProject(ctx, project, newRecord, ifRevision); err != nil {
		s.fail(w, err)
		return
	}

	s.emit(ctx, audit.Event{
		Op:               "put",
		Project:          project,
		Field:            field,
		Decision:         "allow",
		Revision:         doc.Revision,
		CiphertextSHA256: audit.Digest(newRecord.Ciphertext),
		DurationMS:       time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, putResponse{Project: project, Field: field, Revision: doc.Revision})
}

func (s *Server) getField(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	field := chi.URLParam(r, "field")
	if !requireNames(w, project, field) {
		return
	}
	if !s.requireView(w, r, "reveal", project) {
		return
	}

	ctx := r.Context()
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	rec, err := s.store.GetProject(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		s.emit(ctx, audit.Event{Op: "reveal", Project: project, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	doc, err := s.keys.Decrypt(storeID, project, rec)
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	entry, ok := doc.Fields[field]
	if !ok {
		s.emit(ctx, audit.Event{Op: "reveal", Project: project, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "field not found", nil)
		return
	}

	s.emit(ctx, audit.Event{
		Op:         "reveal",
		Project:    project,
		Field:      field,
		Decision:   "allow",
		Revision:   rec.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, getResponse{Project: project, Field: field, Value: entry.Value, Revision: rec.Revision})
}

func (s *Server) deleteField(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	field := chi.URLParam(r, "field")
	if !requireNames(w, project, field) {
		return
	}
	if !s.requireEdit(w, r, "delete", project) {
		return
	}

	ctx := r.Context()
	s.mu.Lock()
	defer s.mu.Unlock()

	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	rec, err := s.store.GetProject(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		s.emit(ctx, audit.Event{Op: "delete", Project: project, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	doc, err := s.keys.Decrypt(storeID, project, rec)
	if err != nil {
		s.failDecrypt(w, err)
		return
	}
	if _, ok := doc.Fields[field]; !ok {
		s.emit(ctx, audit.Event{Op: "delete", Project: project, Field: field, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "field not found", nil)
		return
	}

	delete(doc.Fields, field)
	doc.Revision = rec.Revision + 1
	newRecord, err := s.keys.Encrypt(storeID, project, doc)
	if err != nil {
		s.writeStorageError(w, err)
		return
	}
	if err := s.store.PutProject(ctx, project, newRecord, rec.Revision); err != nil {
		s.fail(w, err)
		return
	}

	s.emit(ctx, audit.Event{
		Op:               "delete",
		Project:          project,
		Field:            field,
		Decision:         "allow",
		Revision:         doc.Revision,
		CiphertextSHA256: audit.Digest(newRecord.Ciphertext),
		DurationMS:       time.Since(start).Milliseconds(),
	})
	w.WriteHeader(http.StatusNoContent)
}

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
		out = append(out, projectSummary{Name: meta.Name, Revision: meta.Revision})
	}
	s.emit(r.Context(), audit.Event{Op: "list_projects", Decision: "allow", DurationMS: time.Since(start).Milliseconds()})
	writeJSON(w, http.StatusOK, listProjectsResponse{Projects: out})
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	start := s.now()
	project := chi.URLParam(r, "project")
	if !requireNames(w, project, "") {
		return
	}
	if !s.requireView(w, r, "reveal_project", project) {
		return
	}

	ctx := r.Context()
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	rec, err := s.store.GetProject(ctx, project)
	if errors.Is(err, store.ErrNotFound) {
		s.emit(ctx, audit.Event{Op: "reveal_project", Project: project, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "project not found", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	doc, err := s.keys.Decrypt(storeID, project, rec)
	if err != nil {
		s.failDecrypt(w, err)
		return
	}

	fields := make(map[string]string, len(doc.Fields))
	names := make([]string, 0, len(doc.Fields))
	for name, entry := range doc.Fields {
		fields[name] = entry.Value
		names = append(names, name)
	}
	sort.Strings(names)

	s.emit(ctx, audit.Event{
		Op:         "reveal_project",
		Project:    project,
		Fields:     names,
		Decision:   "allow",
		Revision:   rec.Revision,
		DurationMS: time.Since(start).Milliseconds(),
	})
	writeJSON(w, http.StatusOK, projectResponse{Project: project, Revision: rec.Revision, Fields: fields})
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
		if !model.ValidProject(ref.Project) || !model.ValidField(ref.Field) {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid reference", nil)
			return
		}
		key := ref.Project + "#" + ref.Field
		if _, ok := seen[key]; !ok {
			seen[key] = ref
			order = append(order, key)
		}
	}

	principal := principalFrom(r.Context())
	var forbidden []string
	for _, key := range order {
		if !principal.CanView(seen[key].Project) {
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
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}

	var projects []string
	groups := make(map[string][]string)
	for _, key := range order {
		ref := seen[key]
		if _, ok := groups[ref.Project]; !ok {
			projects = append(projects, ref.Project)
		}
		groups[ref.Project] = append(groups[ref.Project], ref.Field)
	}

	values := make(map[string]string, len(order))
	revisions := make(map[string]uint64, len(projects))
	var missing []string

	for _, project := range projects {
		rec, err := s.store.GetProject(ctx, project)
		if errors.Is(err, store.ErrNotFound) {
			for _, field := range groups[project] {
				missing = append(missing, project+"#"+field)
			}
			continue
		}
		if err != nil {
			s.fail(w, err)
			return
		}
		doc, err := s.keys.Decrypt(storeID, project, rec)
		if err != nil {
			s.failDecrypt(w, err)
			return
		}
		revisions[project] = rec.Revision
		for _, field := range groups[project] {
			entry, ok := doc.Fields[field]
			if !ok {
				missing = append(missing, project+"#"+field)
				continue
			}
			values[project+"#"+field] = entry.Value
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
	if errors.Is(err, store.ErrUnavailable) {
		s.logger.Warn("store cannot serve the request", "error", err)
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "the cluster cannot serve this request; retry", nil)
		return
	}
	s.logger.Error("request failed", "error", err)
	writeError(w, http.StatusInternalServerError, codeInternal, "internal error", nil)
}

func (s *Server) failDecrypt(w http.ResponseWriter, err error) {
	switch {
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

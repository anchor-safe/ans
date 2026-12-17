package api

import (
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

type checkResponse struct {
	OK bool `json:"ok"`
}

// check validates references through the resolve read path without returning
// values. It lets CI and pull requests fail before deploy while keeping every
// access audited and value-free.
func (s *Server) check(w http.ResponseWriter, r *http.Request) {
	var req resolveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if _, _, ok := s.executeRefResolve(w, r, "check", req, false); !ok {
		return
	}
	writeJSON(w, http.StatusOK, checkResponse{OK: true})
}

// executeRefResolve is the shared validation, authorization, lookup and audit
// path for resolve and check. When withValues is false it discards decrypted
// values and only verifies that each field exists.
func (s *Server) executeRefResolve(w http.ResponseWriter, r *http.Request, op string, req resolveRequest, withValues bool) (map[string]string, map[string]uint64, bool) {
	start := s.now()
	if len(req.Refs) == 0 {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "at least one reference is required", nil)
		return nil, nil, false
	}
	if len(req.Refs) > maxResolveRefs {
		writeError(w, http.StatusBadRequest, codeTooManyRefs, "too many references in one request", map[string]any{"limit": maxResolveRefs})
		return nil, nil, false
	}

	seen := make(map[string]resolveRef, len(req.Refs))
	order := make([]string, 0, len(req.Refs))
	for _, ref := range req.Refs {
		if !model.ValidProject(ref.Project) || !model.ValidEnv(ref.Env) || !model.ValidSecret(ref.Secret) || !model.ValidField(ref.Field) {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "invalid reference", nil)
			return nil, nil, false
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
		s.emit(r.Context(), audit.Event{Op: op, Fields: order, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusForbidden, codeForbidden, "access to one or more references is denied", map[string]any{"forbidden": forbidden})
		return nil, nil, false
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

	var values map[string]string
	var revisions map[string]uint64
	if withValues {
		values = make(map[string]string, len(order))
		revisions = make(map[string]uint64, len(projects))
	}
	missing := make([]string, 0)
	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		s.fail(w, err)
		return nil, nil, false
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
				if withValues {
					revisions[project+"/"+ref.Env+"/"+ref.Secret] = meta.Revision
				}
				entry, ok := doc.Fields[ref.Field]
				if !ok {
					missing = append(missing, resolveKey(ref.Project, ref.Env, ref.Secret, ref.Field))
					continue
				}
				if withValues {
					values[resolveKey(ref.Project, ref.Env, ref.Secret, ref.Field)] = entry.Value
				}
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
			return nil, nil, false
		}
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		s.emit(ctx, audit.Event{Op: op, Fields: order, Decision: "deny", DurationMS: time.Since(start).Milliseconds()})
		writeError(w, http.StatusNotFound, codeNotFound, "one or more references were not found", map[string]any{"missing": missing})
		return nil, nil, false
	}
	if err := s.emitCritical(ctx, audit.Event{Op: op, Fields: order, Decision: "allow", DurationMS: time.Since(start).Milliseconds()}); err != nil {
		s.auditUnavailable(w)
		return nil, nil, false
	}
	return values, revisions, true
}

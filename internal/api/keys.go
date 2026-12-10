package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

type keyRotationStatus struct {
	Running     bool       `json:"running"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	Error       string     `json:"error,omitempty"`
	Projects    int        `json:"projects,omitempty"`
	Reencrypted int        `json:"reencrypted,omitempty"`
}

type keyStatusResponse struct {
	PrimaryKeyID uint32            `json:"primary_key_id"`
	KeyIDs       []uint32          `json:"key_ids"`
	Maintenance  bool              `json:"maintenance"`
	Rotation     keyRotationStatus `json:"rotation"`
}

func (s *Server) keyStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "key_status") {
		return
	}
	s.keyMu.Lock()
	rotation := s.keyJob
	s.keyMu.Unlock()
	out := keyStatusResponse{
		Maintenance: s.maintenance.Load(),
		Rotation:    rotation,
	}
	if s.keys != nil {
		out.PrimaryKeyID = s.keys.PrimaryKeyID()
		out.KeyIDs = s.keys.KeyIDs()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) reencryptKeys(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "key_reencrypt") {
		return
	}
	if s.keys == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "keyset is not available", nil)
		return
	}
	if len(s.keys.KeyIDs()) < 2 {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "rotate the keyset before re-encrypting", nil)
		return
	}

	s.keyMu.Lock()
	if s.keyJob.Running {
		s.keyMu.Unlock()
		writeError(w, http.StatusConflict, codeConflict, "key rotation is already running", nil)
		return
	}
	now := s.now().UTC()
	s.keyJob = keyRotationStatus{Running: true, StartedAt: &now}
	s.maintenance.Store(true)
	s.keyMu.Unlock()

	ctx := context.WithoutCancel(r.Context())
	go s.runKeyReencrypt(ctx)
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

func (s *Server) runKeyReencrypt(ctx context.Context) {
	started := s.now().UTC()
	projects := 0
	reencrypted := 0
	var runErr error
	defer func() {
		finished := s.now().UTC()
		s.maintenance.Store(false)
		s.keyMu.Lock()
		s.keyJob.Running = false
		s.keyJob.FinishedAt = &finished
		s.keyJob.Error = ""
		s.keyJob.Projects = projects
		s.keyJob.Reencrypted = reencrypted
		if runErr != nil {
			s.keyJob.Error = runErr.Error()
		}
		s.keyMu.Unlock()
		decision := "allow"
		if runErr != nil {
			decision = "error"
		}
		s.emit(ctx, audit.Event{
			Op:         "key_reencrypt",
			Decision:   decision,
			DurationMS: time.Since(started).Milliseconds(),
		})
	}()

	storeID, err := s.store.StoreID(ctx)
	if err != nil {
		runErr = err
		return
	}
	list, err := s.store.ListProjects(ctx)
	if err != nil {
		runErr = err
		return
	}
	for _, project := range list {
		count, err := s.reencryptProject(ctx, storeID, project)
		if err != nil {
			runErr = err
			return
		}
		projects++
		reencrypted += count
	}
}

func (s *Server) reencryptProject(ctx context.Context, storeID string, project store.ProjectIndex) (int, error) {
	unlock := s.projectLocks.lock(project.Name)
	defer unlock()

	var index model.Index
	var docs = map[string]model.SecretDocument{}
	err := s.store.ReadProject(ctx, project.Name, func(reader store.ProjectReader) error {
		rec, err := reader.Index()
		if err != nil {
			return err
		}
		index, err = s.keys.DecryptIndex(storeID, project.Name, rec)
		if err != nil {
			return err
		}
		for env, envMeta := range index.Envs {
			for _, meta := range envMeta.Secrets {
				raw, err := reader.Secret(meta.ID)
				if err != nil {
					return err
				}
				doc, err := s.keys.DecryptSecret(storeID, project.Name, env, meta.ID, raw)
				if err != nil {
					return err
				}
				docs[meta.ID] = doc
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	indexRecord, err := s.keys.EncryptIndex(storeID, project.Name, index)
	if err != nil {
		return 0, err
	}
	puts := make([]store.SecretRecord, 0, len(docs))
	for id, doc := range docs {
		rec, err := s.keys.EncryptSecret(storeID, project.Name, doc)
		if err != nil {
			return 0, err
		}
		puts = append(puts, store.SecretRecord{ID: id, Record: rec})
	}
	if err := s.store.PutProject(ctx, project.Name, indexRecord, project.Record.Revision, puts, nil); err != nil {
		if errors.Is(err, store.ErrRevisionConflict) {
			return 0, err
		}
		return 0, err
	}
	return len(puts), nil
}

func (s *Server) requireActive(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.maintenance.Load() {
			writeError(w, http.StatusServiceUnavailable, codeNotReady, "maintenance in progress", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/backup"
)

// BackupService is the admin surface over the backup service.
type BackupService interface {
	Status() backup.Status
	Start(ctx context.Context) error
	List(ctx context.Context) ([]backup.Object, error)
}

type backupObjectView struct {
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"last_modified"`
}

func (s *Server) backupStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "backup_status") {
		return
	}
	if s.backup == nil {
		writeJSON(w, http.StatusOK, backup.Status{Enabled: false})
		return
	}
	writeJSON(w, http.StatusOK, s.backup.Status())
}

func (s *Server) backupList(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "backup_list") {
		return
	}
	if s.backup == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "backup is disabled", nil)
		return
	}
	objects, err := s.backup.List(r.Context())
	if errors.Is(err, backup.ErrDisabled) {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "backup is disabled", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	views := make([]backupObjectView, 0, len(objects))
	for _, object := range objects {
		views = append(views, backupObjectView{Key: object.Key, Size: object.Size, LastModified: object.LastModified})
	}
	writeJSON(w, http.StatusOK, map[string]any{"objects": views})
}

func (s *Server) backupRun(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "backup_run") {
		return
	}
	if s.backup == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "backup is disabled", nil)
		return
	}
	err := s.backup.Start(context.WithoutCancel(r.Context()))
	switch {
	case errors.Is(err, backup.ErrBusy):
		writeError(w, http.StatusConflict, codeConflict, "backup is already running", nil)
		return
	case errors.Is(err, backup.ErrDisabled):
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "backup is disabled", nil)
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	if err := s.emitCritical(r.Context(), audit.Event{Op: "backup_run", Decision: "allow"}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

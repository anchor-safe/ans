package api

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// ErrAnchorageBackupDisabled marks an Anchorage service without an envelope
// backup sink; the HTTP client maps the service's backup_disabled error to it.
var ErrAnchorageBackupDisabled = errors.New("anchorage envelope backup is not configured")

// AnchorageBackupStatus is the value-free envelope backup state.
type AnchorageBackupStatus struct {
	Enabled   bool       `json:"enabled"`
	LastAt    *time.Time `json:"last_at,omitempty"`
	LastError string     `json:"last_error,omitempty"`
}

// AnchorageStatus is the admin-only Anchorage custody view.
type AnchorageStatus struct {
	Enabled     bool                   `json:"enabled"`
	State       string                 `json:"state,omitempty"`
	Initialized bool                   `json:"initialized,omitempty"`
	Version     uint64                 `json:"version,omitempty"`
	Backup      *AnchorageBackupStatus `json:"backup,omitempty"`
}

// AnchorageBackupObject is metadata for one encrypted envelope object.
type AnchorageBackupObject struct {
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"last_modified"`
}

// AnchorageService exposes Anchorage custody status and envelope backups.
type AnchorageService interface {
	Status(ctx context.Context) (AnchorageStatus, error)
	Backups(ctx context.Context) ([]AnchorageBackupObject, error)
}

func (s *Server) anchorageStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "anchorage_status") {
		return
	}
	if s.anchorage == nil {
		writeJSON(w, http.StatusOK, AnchorageStatus{Enabled: false})
		return
	}
	status, err := s.anchorage.Status(r.Context())
	if err != nil {
		s.logger.Warn("anchorage status is unavailable", "error", err)
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "anchorage status is unavailable; retry", nil)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) anchorageBackups(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "anchorage_backup_list") {
		return
	}
	if s.anchorage == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "anchorage is not configured", nil)
		return
	}
	objects, err := s.anchorage.Backups(r.Context())
	switch {
	case errors.Is(err, ErrAnchorageBackupDisabled):
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "anchorage envelope backup is not configured", nil)
		return
	case err != nil:
		s.logger.Warn("anchorage envelope backup list is unavailable", "error", err)
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "anchorage envelope backups are unavailable; retry", nil)
		return
	}
	if objects == nil {
		objects = []AnchorageBackupObject{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"objects": objects})
}

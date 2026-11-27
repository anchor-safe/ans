package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/keyescrow"
)

// KeyEscrowService is the admin surface over age-encrypted key escrow.
type KeyEscrowService interface {
	Status() keyescrow.Status
	Start(ctx context.Context) error
}

func (s *Server) keyEscrowStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "key_escrow_status") {
		return
	}
	if s.keyEscrow == nil {
		writeJSON(w, http.StatusOK, keyescrow.Status{Enabled: false})
		return
	}
	writeJSON(w, http.StatusOK, s.keyEscrow.Status())
}

func (s *Server) keyEscrowRun(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "key_escrow_run") {
		return
	}
	if s.keyEscrow == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "key escrow is disabled", nil)
		return
	}
	err := s.keyEscrow.Start(context.WithoutCancel(r.Context()))
	switch {
	case errors.Is(err, keyescrow.ErrBusy):
		writeError(w, http.StatusConflict, codeConflict, "key escrow is already running", nil)
		return
	case errors.Is(err, keyescrow.ErrDisabled):
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "key escrow is disabled", nil)
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	if err := s.emitCritical(r.Context(), audit.Event{Op: "key_escrow_run", Decision: "allow"}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"started": true})
}

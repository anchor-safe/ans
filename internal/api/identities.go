package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
)

type identityView struct {
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	Kind            authz.IdentityKind    `json:"kind,omitempty"`
	Admin           bool                  `json:"admin"`
	DefaultViewer   bool                  `json:"default_viewer"`
	CanRegisterApps bool                  `json:"can_register_apps"`
	Bindings        map[string]authz.Role `json:"bindings"`
	CreatedAt       time.Time             `json:"created_at"`
	ExpiresAt       *time.Time            `json:"expires_at"`
	Expired         bool                  `json:"expired"`
}

func viewOfIdentity(identity authz.Identity, now time.Time) identityView {
	bindings := identity.Bindings
	if bindings == nil {
		bindings = map[string]authz.Role{}
	}
	return identityView{
		ID:              identity.ID,
		Name:            identity.Name,
		Kind:            identity.Kind,
		Admin:           identity.Admin,
		DefaultViewer:   identity.DefaultViewer,
		CanRegisterApps: identity.CanRegisterApps,
		Bindings:        bindings,
		CreatedAt:       identity.CreatedAt,
		ExpiresAt:       identity.ExpiresAt,
		Expired:         identity.Expired(now),
	}
}

type identityRequest struct {
	Name            string                `json:"name"`
	Admin           bool                  `json:"admin"`
	DefaultViewer   bool                  `json:"default_viewer"`
	CanRegisterApps bool                  `json:"can_register_apps"`
	Bindings        map[string]authz.Role `json:"bindings"`
	ExpiresIn       *int64                `json:"expires_in"`
}

// expiryFromRequest converts expires_in seconds, using defaultSeconds when the
// field is omitted.
func (s *Server) expiryFromRequest(req *int64, defaultSeconds int64) (*time.Time, error) {
	seconds := defaultSeconds
	if req != nil {
		seconds = *req
	}
	return authz.ExpiryFromSeconds(s.now(), seconds)
}

func (s *Server) identityStore(w http.ResponseWriter) bool {
	if s.identities == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "identity store is unavailable", nil)
		return false
	}
	return true
}

func (s *Server) listIdentities(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "identity_list") {
		return
	}
	if !s.identityStore(w) {
		return
	}
	list, err := s.identities.ListIdentities(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	views := make([]identityView, 0, len(list))
	now := s.now()
	for _, identity := range list {
		views = append(views, viewOfIdentity(identity, now))
	}
	if err := s.emitCritical(r.Context(), audit.Event{Op: "identity_list", Decision: "allow"}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"identities": views})
}

func (s *Server) createIdentity(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "identity_create") {
		return
	}
	if !s.identityStore(w) {
		return
	}
	var req identityRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := authz.ValidateName(req.Name); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	if err := authz.ValidateBindings(req.Bindings); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	id, err := authz.NewID()
	if err != nil {
		s.fail(w, err)
		return
	}
	secret, hash, err := authz.NewToken()
	if err != nil {
		s.fail(w, err)
		return
	}
	expiresAt, err := s.expiryFromRequest(req.ExpiresIn, int64(authz.DefaultTokenTTL/time.Second))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "expires_in must be 0 (never) or between 1 second and 10 years", nil)
		return
	}
	identity := authz.Identity{
		ID:              id,
		Name:            strings.TrimSpace(req.Name),
		Admin:           req.Admin,
		DefaultViewer:   req.DefaultViewer && !req.Admin,
		CanRegisterApps: req.CanRegisterApps,
		Bindings:        req.Bindings,
		TokenHash:       hash,
		CreatedAt:       s.now().UTC(),
		ExpiresAt:       expiresAt,
	}
	audited, ok := s.auditLog.(authz.AuditedStore)
	if !ok {
		s.auditUnavailable(w)
		return
	}
	event := s.fillAudit(r.Context(), audit.Event{Op: "identity_create", Decision: "allow"})
	if err := audited.PutIdentityWithAudit(r.Context(), identity, event, s.auditRet); err != nil {
		if errors.Is(err, authz.ErrConflict) {
			writeError(w, http.StatusConflict, codeConflict, "token hash already exists", nil)
			return
		}
		s.auditUnavailable(w)
		return
	}
	s.writeAudit(event)
	writeJSON(w, http.StatusCreated, struct {
		identityView
		Token string `json:"token"`
	}{identityView: viewOfIdentity(identity, s.now()), Token: secret})
}

func (s *Server) updateIdentity(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "identity_update") {
		return
	}
	if !s.identityStore(w) {
		return
	}
	id := chi.URLParam(r, "id")
	existing, err := s.identities.GetIdentity(r.Context(), id)
	if errors.Is(err, authz.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "identity not found", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	var req identityRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := authz.ValidateName(req.Name); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	if err := authz.ValidateBindings(req.Bindings); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	existing.Name = strings.TrimSpace(req.Name)
	existing.Admin = req.Admin
	existing.DefaultViewer = req.DefaultViewer && !req.Admin
	existing.CanRegisterApps = req.CanRegisterApps
	existing.Bindings = req.Bindings
	if req.ExpiresIn != nil {
		expiresAt, err := authz.ExpiryFromSeconds(s.now(), *req.ExpiresIn)
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "expires_in must be 0 (never) or between 1 second and 10 years", nil)
			return
		}
		existing.ExpiresAt = expiresAt
	}
	event := s.fillAudit(r.Context(), audit.Event{Op: "identity_update", Decision: "allow"})
	if audited, ok := s.auditLog.(authz.AuditedStore); ok {
		if err := audited.PutIdentityWithAudit(r.Context(), existing, event, s.auditRet); err != nil {
			if errors.Is(err, authz.ErrConflict) {
				writeError(w, http.StatusConflict, codeConflict, "token hash already exists", nil)
				return
			}
			s.fail(w, err)
			return
		}
		s.writeAudit(event)
	} else {
		if err := s.identities.PutIdentity(r.Context(), existing); err != nil {
			s.fail(w, err)
			return
		}
		if err := s.emitCritical(r.Context(), event); err != nil {
			s.auditUnavailable(w)
			return
		}
	}
	writeJSON(w, http.StatusOK, viewOfIdentity(existing, s.now()))
}

func (s *Server) rotateIdentity(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "identity_rotate") {
		return
	}
	if !s.identityStore(w) {
		return
	}
	id := chi.URLParam(r, "id")
	if id == "root" {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "the root credential cannot be rotated", nil)
		return
	}
	existing, err := s.identities.GetIdentity(r.Context(), id)
	if errors.Is(err, authz.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "identity not found", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if existing.EffectiveKind() == authz.IdentityKindUser {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "user identities have no token to rotate", nil)
		return
	}
	var req struct {
		ExpiresIn *int64 `json:"expires_in"`
	}
	if err := decodeJSON(w, r, &req); err != nil && !errors.Is(err, io.EOF) {
		writeDecodeError(w, err)
		return
	}
	expiresAt := existing.ExpiresAt
	switch {
	case req.ExpiresIn != nil:
		expiresAt, err = authz.ExpiryFromSeconds(s.now(), *req.ExpiresIn)
		if err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "expires_in must be 0 (never) or between 1 second and 10 years", nil)
			return
		}
	case existing.ExpiresAt != nil:
		expiresAt, err = authz.ExpiryFromSeconds(s.now(), int64(authz.DefaultTokenTTL/time.Second))
		if err != nil {
			s.fail(w, err)
			return
		}
	}
	secret, hash, err := authz.NewToken()
	if err != nil {
		s.fail(w, err)
		return
	}
	existing.TokenHash = hash
	existing.ExpiresAt = expiresAt
	audited, ok := s.auditLog.(authz.AuditedStore)
	if !ok {
		s.auditUnavailable(w)
		return
	}
	event := s.fillAudit(r.Context(), audit.Event{Op: "identity_rotate", Decision: "allow"})
	if err := audited.PutIdentityWithAudit(r.Context(), existing, event, s.auditRet); err != nil {
		if errors.Is(err, authz.ErrConflict) {
			writeError(w, http.StatusConflict, codeConflict, "token hash already exists", nil)
			return
		}
		s.auditUnavailable(w)
		return
	}
	s.writeAudit(event)
	writeJSON(w, http.StatusOK, struct {
		identityView
		Token string `json:"token"`
	}{identityView: viewOfIdentity(existing, s.now()), Token: secret})
}

func (s *Server) deleteIdentity(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "identity_delete") {
		return
	}
	if !s.identityStore(w) {
		return
	}
	id := chi.URLParam(r, "id")
	if id == "root" {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "the root credential cannot be deleted", nil)
		return
	}
	if s.users != nil {
		if _, err := s.users.GetUserByIdentity(r.Context(), id); err == nil {
			writeError(w, http.StatusConflict, codeConflict, "identity is linked to a user; disable or delete the user first", nil)
			return
		} else if !errors.Is(err, authn.ErrNotFound) {
			s.fail(w, err)
			return
		}
	}
	event := s.fillAudit(r.Context(), audit.Event{Op: "identity_delete", Decision: "allow"})
	if audited, ok := s.auditLog.(authz.AuditedStore); ok {
		if err := audited.DeleteIdentityWithAudit(r.Context(), id, event, s.auditRet); err != nil {
			if errors.Is(err, authz.ErrNotFound) {
				writeError(w, http.StatusNotFound, codeNotFound, "identity not found", nil)
				return
			}
			s.fail(w, err)
			return
		}
		s.writeAudit(event)
	} else {
		if err := s.identities.DeleteIdentity(r.Context(), id); err != nil {
			if errors.Is(err, authz.ErrNotFound) {
				writeError(w, http.StatusNotFound, codeNotFound, "identity not found", nil)
				return
			}
			s.fail(w, err)
			return
		}
		if err := s.emitCritical(r.Context(), event); err != nil {
			s.auditUnavailable(w)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

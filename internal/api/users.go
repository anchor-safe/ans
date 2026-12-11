package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
)

type createUserRequest struct {
	Username   string           `json:"username"`
	IdentityID string           `json:"identity_id"`
	Identity   *identityRequest `json:"identity"`
}

type updateUserRequest struct {
	Username           *string `json:"username"`
	IdentityID         *string `json:"identity_id"`
	Disabled           *bool   `json:"disabled"`
	MustChangePassword *bool   `json:"must_change_password"`
}

func (s *Server) userStore(w http.ResponseWriter) bool {
	if s.users == nil || s.identities == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "user store is unavailable", nil)
		return false
	}
	return true
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "user_list") {
		return
	}
	if !s.userStore(w) {
		return
	}
	users, err := s.users.ListUsers(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	now := s.now()
	views := make([]authn.UserView, 0, len(users))
	for _, user := range users {
		views = append(views, user.View(now))
	}
	if err := s.emitCritical(r.Context(), audit.Event{Op: "user_list", Decision: "allow"}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": views})
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "user_create") {
		return
	}
	if !s.userStore(w) {
		return
	}
	var req createUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	username := authn.NormalizeUsername(req.Username)
	if err := authn.ValidateUsername(username); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	if req.IdentityID != "" && req.Identity != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "set identity_id or identity, not both", nil)
		return
	}
	if _, err := s.users.GetUserByUsername(r.Context(), username); err == nil {
		writeError(w, http.StatusConflict, codeConflict, "username already exists", nil)
		return
	} else if !errors.Is(err, authn.ErrNotFound) {
		s.fail(w, err)
		return
	}
	now := s.now().UTC()
	var identity authz.Identity
	createdIdentity := false
	switch {
	case req.IdentityID != "":
		existing, err := s.identities.GetIdentity(r.Context(), req.IdentityID)
		if errors.Is(err, authz.ErrNotFound) {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "identity does not exist", nil)
			return
		}
		if err != nil {
			s.fail(w, err)
			return
		}
		if _, err := s.users.GetUserByIdentity(r.Context(), req.IdentityID); err == nil {
			writeError(w, http.StatusConflict, codeConflict, "identity is already linked to a user", nil)
			return
		} else if !errors.Is(err, authn.ErrNotFound) {
			s.fail(w, err)
			return
		}
		identity = existing
	case req.Identity != nil:
		name := strings.TrimSpace(req.Identity.Name)
		if name == "" {
			name = username
		}
		if err := authz.ValidateName(name); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
			return
		}
		if err := authz.ValidateBindings(req.Identity.Bindings); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
			return
		}
		id, err := authz.NewID()
		if err != nil {
			s.fail(w, err)
			return
		}
		identity = authz.Identity{
			ID: id, Name: name, Kind: authz.IdentityKindUser,
			Admin:           req.Identity.Admin,
			DefaultViewer:   req.Identity.DefaultViewer && !req.Identity.Admin,
			CanRegisterApps: req.Identity.CanRegisterApps,
			Bindings:        req.Identity.Bindings,
			CreatedAt:       now,
		}
		if err := s.putIdentity(r, identity, "identity_create"); err != nil {
			if errors.Is(err, authz.ErrConflict) {
				writeError(w, http.StatusConflict, codeConflict, "identity already exists", nil)
				return
			}
			s.auditUnavailable(w)
			return
		}
		createdIdentity = true
	default:
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "identity_id or identity is required", nil)
		return
	}

	temporary, err := authn.GenerateTemporaryPassword()
	if err != nil {
		s.fail(w, err)
		return
	}
	hash, err := authn.HashPassword(temporary)
	if err != nil {
		s.fail(w, err)
		return
	}
	id, err := authn.NewID()
	if err != nil {
		s.fail(w, err)
		return
	}
	user := authn.User{
		ID: id, Username: username, IdentityID: identity.ID,
		PasswordHash: hash, MustChangePassword: true,
		PasswordChangedAt: now, SessionEpoch: 1,
		Source: authn.SourceLocal, CreatedAt: now, UpdatedAt: now,
	}
	event := s.fillAudit(r.Context(), audit.Event{Op: "user_create", Decision: "allow"})
	if audited, ok := s.users.(authn.AuditedStore); ok {
		err = audited.PutUserWithAudit(r.Context(), user, event, s.auditRet)
	} else {
		err = s.users.PutUser(r.Context(), user)
		if err == nil {
			err = s.emitCritical(r.Context(), event)
		}
	}
	if err != nil {
		if createdIdentity {
			_ = s.identities.DeleteIdentity(r.Context(), identity.ID)
		}
		if errors.Is(err, authn.ErrUsernameTaken) || errors.Is(err, authn.ErrIdentityLinked) {
			writeError(w, http.StatusConflict, codeConflict, err.Error(), nil)
			return
		}
		s.auditUnavailable(w)
		return
	}
	if audited, ok := s.users.(authn.AuditedStore); ok && audited != nil {
		s.writeAudit(event)
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":                 user.View(s.now()),
		"identity":             viewOfIdentity(identity, s.now()),
		"temporary_password":   temporary,
		"must_change_password": true,
	})
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "user_update") {
		return
	}
	if !s.userStore(w) {
		return
	}
	id := chi.URLParam(r, "id")
	user, err := s.users.GetUser(r.Context(), id)
	if errors.Is(err, authn.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "user not found", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	var req updateUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	now := s.now().UTC()
	if req.Username != nil {
		name := authn.NormalizeUsername(*req.Username)
		if err := authn.ValidateUsername(name); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
			return
		}
		user.Username = name
	}
	if req.IdentityID != nil && *req.IdentityID != user.IdentityID {
		if _, err := s.identities.GetIdentity(r.Context(), *req.IdentityID); errors.Is(err, authz.ErrNotFound) {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "identity does not exist", nil)
			return
		} else if err != nil {
			s.fail(w, err)
			return
		}
		if linked, err := s.users.GetUserByIdentity(r.Context(), *req.IdentityID); err == nil && linked.ID != user.ID {
			writeError(w, http.StatusConflict, codeConflict, "identity is already linked to a user", nil)
			return
		} else if err != nil && !errors.Is(err, authn.ErrNotFound) {
			s.fail(w, err)
			return
		}
		user.IdentityID = *req.IdentityID
		user.SessionEpoch++
		if err := s.users.DeleteUserSessions(r.Context(), user.ID); err != nil {
			s.fail(w, err)
			return
		}
	}
	if req.Disabled != nil {
		user.Disabled = *req.Disabled
		if user.Disabled {
			user.SessionEpoch++
			if err := s.users.DeleteUserSessions(r.Context(), user.ID); err != nil {
				s.fail(w, err)
				return
			}
		}
	}
	if req.MustChangePassword != nil {
		user.MustChangePassword = *req.MustChangePassword
	}
	user.UpdatedAt = now
	event := s.fillAudit(r.Context(), audit.Event{Op: "user_update", Decision: "allow"})
	if audited, ok := s.users.(authn.AuditedStore); ok {
		err = audited.PutUserWithAudit(r.Context(), user, event, s.auditRet)
		if err == nil {
			s.writeAudit(event)
		}
	} else {
		err = s.users.PutUser(r.Context(), user)
		if err == nil {
			err = s.emitCritical(r.Context(), event)
		}
	}
	if err != nil {
		if errors.Is(err, authn.ErrUsernameTaken) || errors.Is(err, authn.ErrIdentityLinked) {
			writeError(w, http.StatusConflict, codeConflict, err.Error(), nil)
			return
		}
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, user.View(s.now()))
}

func (s *Server) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "user_password_reset") {
		return
	}
	if !s.userStore(w) {
		return
	}
	id := chi.URLParam(r, "id")
	user, err := s.users.GetUser(r.Context(), id)
	if errors.Is(err, authn.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "user not found", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	temporary, err := authn.GenerateTemporaryPassword()
	if err != nil {
		s.fail(w, err)
		return
	}
	hash, err := authn.HashPassword(temporary)
	if err != nil {
		s.fail(w, err)
		return
	}
	now := s.now().UTC()
	user.PasswordHash = hash
	user.MustChangePassword = true
	user.FailedAttempts = 0
	user.LockedUntil = nil
	user.PasswordChangedAt = now
	user.UpdatedAt = now
	user.SessionEpoch++
	event := s.fillAudit(r.Context(), audit.Event{Op: "user_password_reset", Decision: "allow"})
	if audited, ok := s.users.(authn.AuditedStore); ok {
		err = audited.PutUserWithAudit(r.Context(), user, event, s.auditRet)
		if err == nil {
			s.writeAudit(event)
		}
	} else {
		err = s.users.PutUser(r.Context(), user)
		if err == nil {
			err = s.emitCritical(r.Context(), event)
		}
	}
	if err != nil {
		s.auditUnavailable(w)
		return
	}
	if err := s.users.DeleteUserSessions(r.Context(), user.ID); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":                 user.View(s.now()),
		"temporary_password":   temporary,
		"must_change_password": true,
	})
}

func (s *Server) revokeUserSessions(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "user_session_revoke") {
		return
	}
	if !s.userStore(w) {
		return
	}
	id := chi.URLParam(r, "id")
	if _, err := s.users.GetUser(r.Context(), id); errors.Is(err, authn.ErrNotFound) {
		writeError(w, http.StatusNotFound, codeNotFound, "user not found", nil)
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if err := s.users.DeleteUserSessions(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	s.emit(r.Context(), audit.Event{Op: "user_session_revoke", Decision: "allow"})
	w.WriteHeader(http.StatusNoContent)
}

// putIdentity stores an identity and its audit event atomically when possible.
func (s *Server) putIdentity(r *http.Request, identity authz.Identity, op string) error {
	event := s.fillAudit(r.Context(), audit.Event{Op: op, Decision: "allow"})
	if audited, ok := s.identities.(authz.AuditedStore); ok && s.auditLog != nil {
		if err := audited.PutIdentityWithAudit(r.Context(), identity, event, s.auditRet); err != nil {
			return err
		}
		s.writeAudit(event)
		return nil
	}
	if err := s.identities.PutIdentity(r.Context(), identity); err != nil {
		return err
	}
	return s.emitCritical(r.Context(), event)
}

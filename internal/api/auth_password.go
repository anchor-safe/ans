package api

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
)

type loginLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{hits: map[string][]time.Time{}}
}

// allow keeps a small per-key sliding window. It is per process; the
// replicated per-user lockout remains the cross-replica guard.
func (l *loginLimiter) allow(key string, limit int, window time.Duration, now time.Time) bool {
	if key == "" || limit <= 0 || window <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-window)
	kept := l.hits[key][:0]
	for _, at := range l.hits[key] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= limit {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	if len(l.hits) > 4096 {
		for k, values := range l.hits {
			if len(values) == 0 || values[len(values)-1].Before(cutoff) {
				delete(l.hits, k)
			}
		}
	}
	return true
}

func (s *Server) authMethods(w http.ResponseWriter, r *http.Request) {
	methods := []string{"token"}
	if s.passwordAuth {
		methods = append(methods, "password")
	}
	writeJSON(w, http.StatusOK, map[string]any{"methods": methods})
}

func (s *Server) loginPassword(w http.ResponseWriter, r *http.Request) {
	if !s.passwordAuth || s.users == nil || s.identities == nil {
		http.NotFound(w, r)
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	username := authn.NormalizeUsername(req.Username)
	now := s.now().UTC()
	ip := remoteIP(r)
	if !s.loginLimiter.allow("ip:"+ip, 20, time.Minute, now) ||
		!s.loginLimiter.allow("user:"+username, 10, 5*time.Minute, now) {
		s.emit(r.Context(), audit.Event{Op: "auth_login", Caller: username, Decision: "deny"})
		invalidLogin(w)
		return
	}
	if !s.acquirePasswordSlot() {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "login is busy; retry", nil)
		return
	}
	defer s.releasePasswordSlot()

	user, err := s.users.GetUserByUsername(r.Context(), username)
	if errors.Is(err, authn.ErrNotFound) {
		_, _ = authn.VerifyPassword(authn.DummyHash, req.Password)
		s.emit(r.Context(), audit.Event{Op: "auth_login", Caller: username, Decision: "deny"})
		invalidLogin(w)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if user.Disabled || user.Locked(now) {
		_, _ = authn.VerifyPassword(authn.DummyHash, req.Password)
		s.emit(r.Context(), audit.Event{Op: "auth_login", Caller: user.Username, Decision: "deny"})
		invalidLogin(w)
		return
	}
	ok, err := authn.VerifyPassword(user.PasswordHash, req.Password)
	if err != nil {
		s.logger.Error("stored password hash is invalid", "user", user.ID, "error", err)
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "credential state is unavailable", nil)
		return
	}
	if !ok {
		user.RegisterFailure(now, s.lockoutThreshold, s.lockoutWindow)
		event := s.fillAudit(r.Context(), audit.Event{Op: "auth_login", Caller: user.Username, Decision: "deny"})
		if audited, ok := s.users.(authn.AuditedStore); ok {
			if err := audited.PutUserWithAudit(r.Context(), user, event, s.auditRet); err != nil {
				s.logger.Error("failed-login state was not stored", "user", user.ID, "error", err)
			}
		} else if err := s.users.PutUser(r.Context(), user); err != nil {
			s.logger.Error("failed-login state was not stored", "user", user.ID, "error", err)
		}
		s.writeAudit(event)
		invalidLogin(w)
		return
	}
	identity, err := s.identities.GetIdentity(r.Context(), user.IdentityID)
	if errors.Is(err, authz.ErrNotFound) || (err == nil && identity.Expired(now)) {
		s.emit(r.Context(), audit.Event{Op: "auth_login", Caller: user.Username, Decision: "deny"})
		invalidLogin(w)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	user.RegisterSuccess(now)
	event := s.fillAudit(r.Context(), audit.Event{
		Op: "auth_login", Caller: identity.Name, CallerID: identity.ID, Decision: "allow",
	})
	if audited, ok := s.users.(authn.AuditedStore); ok {
		if err := audited.PutUserWithAudit(r.Context(), user, event, s.auditRet); err != nil {
			s.auditUnavailable(w)
			return
		}
	} else {
		if err := s.users.PutUser(r.Context(), user); err != nil {
			s.fail(w, err)
			return
		}
		if err := s.emitCritical(r.Context(), event); err != nil {
			s.auditUnavailable(w)
			return
		}
	}
	s.writeAudit(event)

	secret, hash, err := authz.NewToken()
	if err != nil {
		s.fail(w, err)
		return
	}
	expires := now.Add(s.sessionTTL)
	if identity.ExpiresAt != nil && identity.ExpiresAt.Before(expires) {
		expires = identity.ExpiresAt.UTC()
	}
	session := authn.Session{
		TokenHash: hash, UserID: user.ID, IdentityID: identity.ID,
		Epoch: user.SessionEpoch, Method: "password",
		CreatedAt: now, ExpiresAt: expires,
	}
	if err := s.users.PutSession(r.Context(), session); err != nil {
		s.fail(w, err)
		return
	}
	s.pruneExpiredSessions(r, user.ID, now)
	writeJSON(w, http.StatusOK, loginResponse(secret, expires, user, identity, s.now()))
}

func (s *Server) logoutPassword(w http.ResponseWriter, r *http.Request) {
	principal := principalFrom(r.Context())
	if principal.AuthMethod != "password" || s.users == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	token := bearerToken(r)
	if token != "" {
		if err := s.users.DeleteSession(r.Context(), authz.HashToken(token)); err != nil && !errors.Is(err, authn.ErrNotFound) {
			s.fail(w, err)
			return
		}
	}
	s.emit(r.Context(), audit.Event{Op: "auth_logout", Decision: "allow"})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	principal := principalFrom(r.Context())
	if principal.AuthMethod != "password" || s.users == nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "password login is not active for this principal", nil)
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := authn.ValidatePassword(req.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	if !s.acquirePasswordSlot() {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "login is busy; retry", nil)
		return
	}
	defer s.releasePasswordSlot()
	user, err := s.users.GetUser(r.Context(), principal.UserID)
	if errors.Is(err, authn.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, codeUnauthenticated, "user no longer exists", nil)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	ok, err := authn.VerifyPassword(user.PasswordHash, req.CurrentPassword)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		s.emit(r.Context(), audit.Event{Op: "auth_password_change", Caller: user.Username, Decision: "deny"})
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "current password is incorrect", nil)
		return
	}
	hash, err := authn.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, err.Error(), nil)
		return
	}
	now := s.now().UTC()
	user.PasswordHash = hash
	user.MustChangePassword = false
	user.PasswordChangedAt = now
	user.UpdatedAt = now
	user.SessionEpoch++
	event := s.fillAudit(r.Context(), audit.Event{Op: "auth_password_change", Caller: user.Username, Decision: "allow"})
	if audited, ok := s.users.(authn.AuditedStore); ok {
		if err := audited.PutUserWithAudit(r.Context(), user, event, s.auditRet); err != nil {
			s.auditUnavailable(w)
			return
		}
		s.writeAudit(event)
	} else {
		if err := s.users.PutUser(r.Context(), user); err != nil {
			s.fail(w, err)
			return
		}
		if err := s.emitCritical(r.Context(), event); err != nil {
			s.auditUnavailable(w)
			return
		}
	}
	if err := s.users.DeleteUserSessions(r.Context(), user.ID); err != nil {
		s.fail(w, err)
		return
	}
	secret, tokenHash, err := authz.NewToken()
	if err != nil {
		s.fail(w, err)
		return
	}
	expires := now.Add(s.sessionTTL)
	session := authn.Session{
		TokenHash: tokenHash, UserID: user.ID, IdentityID: user.IdentityID,
		Epoch: user.SessionEpoch, Method: "password",
		CreatedAt: now, ExpiresAt: expires,
	}
	if err := s.users.PutSession(r.Context(), session); err != nil {
		s.fail(w, err)
		return
	}
	identity, err := s.identities.GetIdentity(r.Context(), user.IdentityID)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, loginResponse(secret, expires, user, identity, s.now()))
}

func (s *Server) acquirePasswordSlot() bool {
	select {
	case s.passwordSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Server) releasePasswordSlot() { <-s.passwordSlots }

func (s *Server) pruneExpiredSessions(r *http.Request, userID string, now time.Time) {
	sessions, err := s.users.ListSessions(r.Context(), userID)
	if err != nil {
		return
	}
	for _, session := range sessions {
		if session.Expired(now) {
			_ = s.users.DeleteSession(r.Context(), session.TokenHash)
		}
	}
}

func loginResponse(token string, expires time.Time, user authn.User, identity authz.Identity, now time.Time) map[string]any {
	return map[string]any{
		"token":                token,
		"expires_at":           expires.UTC(),
		"must_change_password": user.MustChangePassword,
		"user":                 user.View(now),
		"identity":             viewOfIdentity(identity, now),
	}
}

func invalidLogin(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, codeUnauthenticated, "invalid username or password", nil)
}

func bearerToken(r *http.Request) string {
	const prefix = "Bearer "
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(header, prefix))
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

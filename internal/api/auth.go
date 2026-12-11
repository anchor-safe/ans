package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
)

var errUnauthenticated = errors.New("unauthenticated")

const (
	sessionReplicationWait = 300 * time.Millisecond
	sessionReplicationPoll = 10 * time.Millisecond
)

// getSessionWithRetry covers the short window between a leader committing a
// login session and a follower applying it. Invalid tokens still fail after
// the bounded window; single-node deployments do not wait.
func (s *Server) getSessionWithRetry(ctx context.Context, hash string) (authn.Session, error) {
	if s.leader == nil {
		return s.users.GetSession(ctx, hash)
	}
	deadline := time.Now().Add(sessionReplicationWait)
	for {
		session, err := s.users.GetSession(ctx, hash)
		if err == nil || !errors.Is(err, authn.ErrNotFound) {
			return session, err
		}
		if !time.Now().Before(deadline) {
			return session, err
		}
		timer := time.NewTimer(sessionReplicationPoll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return authn.Session{}, ctx.Err()
		case <-timer.C:
		}
	}
}

// authenticate resolves the caller to the root principal or a replicated identity.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(header, prefix) {
			unauthorized(w)
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
		if token == "" {
			unauthorized(w)
			return
		}

		principal, err := s.resolvePrincipal(r.Context(), token)
		switch {
		case errors.Is(err, errUnauthenticated):
			unauthorized(w)
			return
		case err != nil:
			s.logger.Error("identity lookup failed", "error", err)
			writeError(w, http.StatusServiceUnavailable, codeNotReady, "identity state is unavailable; retry", nil)
			return
		}

		if principal.MustChangePassword && !passwordChangePath(r.URL.Path, s.basePath) {
			writeError(w, http.StatusForbidden, "password_change_required", "change the temporary password before continuing", nil)
			return
		}
		ctx := context.WithValue(r.Context(), contextPrincipal, principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) resolvePrincipal(ctx context.Context, token string) (authz.Principal, error) {
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.rootToken)) == 1 {
		principal := authz.RootPrincipal()
		principal.AuthMethod = "root"
		return principal, nil
	}
	if s.identities == nil {
		return authz.Principal{}, errUnauthenticated
	}
	hash := authz.HashToken(token)
	identity, err := s.identities.GetIdentityByHash(ctx, hash)
	if err == nil {
		if identity.Expired(s.now()) {
			s.emit(ctx, audit.Event{Op: "auth_expired", Caller: identity.Name, CallerID: identity.ID, Decision: "deny"})
			return authz.Principal{}, errUnauthenticated
		}
		return authz.Principal{Identity: identity, AuthMethod: "token"}, nil
	}
	if !errors.Is(err, authz.ErrNotFound) {
		return authz.Principal{}, err
	}
	if s.users == nil {
		return authz.Principal{}, errUnauthenticated
	}
	session, err := s.getSessionWithRetry(ctx, hash)
	if errors.Is(err, authn.ErrNotFound) {
		return authz.Principal{}, errUnauthenticated
	}
	if err != nil {
		return authz.Principal{}, err
	}
	if session.Expired(s.now()) {
		return authz.Principal{}, errUnauthenticated
	}
	user, err := s.users.GetUser(ctx, session.UserID)
	if errors.Is(err, authn.ErrNotFound) {
		return authz.Principal{}, errUnauthenticated
	}
	if err != nil {
		return authz.Principal{}, err
	}
	if user.Disabled || user.SessionEpoch != session.Epoch || user.IdentityID != session.IdentityID {
		return authz.Principal{}, errUnauthenticated
	}
	identity, err = s.identities.GetIdentity(ctx, user.IdentityID)
	if errors.Is(err, authz.ErrNotFound) {
		return authz.Principal{}, errUnauthenticated
	}
	if err != nil {
		return authz.Principal{}, err
	}
	if identity.Expired(s.now()) {
		return authz.Principal{}, errUnauthenticated
	}
	return authz.Principal{
		Identity:           identity,
		AuthMethod:         "password",
		UserID:             user.ID,
		MustChangePassword: user.MustChangePassword,
	}, nil
}

// requireKey refuses value operations while no key is loaded.
func (s *Server) requireKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.keys == nil {
			writeError(w, http.StatusServiceUnavailable, codeKeyUnavailable, "encryption key is not loaded", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func passwordChangePath(path, basePath string) bool {
	path = strings.TrimPrefix(path, strings.TrimSuffix(basePath, "/"))
	return path == "/v1/auth/password" || path == "/v1/auth/logout" || path == "/v1/me"
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, codeUnauthenticated, "a valid bearer token is required", nil)
}

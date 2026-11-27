package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
)

var errUnauthenticated = errors.New("unauthenticated")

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

		ctx := context.WithValue(r.Context(), contextPrincipal, principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) resolvePrincipal(ctx context.Context, token string) (authz.Principal, error) {
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.rootToken)) == 1 {
		return authz.RootPrincipal(), nil
	}
	if s.identities == nil {
		return authz.Principal{}, errUnauthenticated
	}
	identity, err := s.identities.GetIdentityByHash(ctx, authz.HashToken(token))
	if errors.Is(err, authz.ErrNotFound) {
		return authz.Principal{}, errUnauthenticated
	}
	if err != nil {
		return authz.Principal{}, err
	}
	if identity.Expired(s.now()) {
		s.emit(ctx, audit.Event{Op: "auth_expired", Caller: identity.Name, CallerID: identity.ID, Decision: "deny"})
		return authz.Principal{}, errUnauthenticated
	}
	return authz.Principal{Identity: identity}, nil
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

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeError(w, http.StatusUnauthorized, codeUnauthenticated, "a valid bearer token is required", nil)
}

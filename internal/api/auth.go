package api

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
)

// authenticate enforces the shared bearer token with a constant-time compare.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(header, prefix) {
			unauthorized(w)
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
		if subtle.ConstantTimeCompare([]byte(token), s.token) != 1 {
			unauthorized(w)
			return
		}
		ctx := context.WithValue(r.Context(), contextCaller, s.caller)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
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

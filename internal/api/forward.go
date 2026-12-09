package api

import (
	"context"
	"io"
	"net/http"
	"strings"
)

const forwardHeader = "X-Ans-Forwarded"

// LeaderInfo tells the API where to send a request when this node is not the
// leader. URL is the base URL of the leader's API.
type LeaderInfo struct {
	IsLeader bool
	URL      string
}

// LeaderResolver discovers the current leader at request time.
type LeaderResolver interface {
	Leader(ctx context.Context) (LeaderInfo, error)
}

func (s *Server) forward(next http.Handler) http.Handler {
	if s.leader == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info, err := s.leader.Leader(r.Context())
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster leadership is unavailable; retry", nil)
			return
		}
		if info.IsLeader {
			next.ServeHTTP(w, r)
			return
		}
		if info.URL == "" || r.Header.Get(forwardHeader) != "" {
			writeError(w, http.StatusServiceUnavailable, codeNotReady, "no leader is known; retry", nil)
			return
		}
		s.forwardTo(w, r, info.URL)
	})
}

func (s *Server) forwardTo(w http.ResponseWriter, r *http.Request, base string) {
	target := strings.TrimSuffix(base, "/") + r.URL.RequestURI()
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, r.Body)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cannot build the forwarded request", nil)
		return
	}
	for _, header := range []string{"Authorization", "Content-Type", "Accept", "X-Request-ID"} {
		if value := r.Header.Get(header); value != "" {
			req.Header.Set(header, value)
		}
	}
	req.Header.Set(forwardHeader, "1")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		s.logger.Warn("forward to leader failed", "url", target, "error", err)
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "the leader is unreachable; retry", nil)
		return
	}
	defer resp.Body.Close()

	for _, header := range []string{"Content-Type", "Cache-Control", "X-Request-ID"} {
		if value := resp.Header.Get(header); value != "" {
			w.Header().Set(header, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

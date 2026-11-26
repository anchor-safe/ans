package ui

import (
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data:; connect-src 'self'; font-src 'self'; " +
	"object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

// NewHandler serves the SPA from content. It is exported for tests.
func NewHandler(content fs.FS) (http.Handler, error) {
	index, err := fs.ReadFile(content, "index.html")
	if err != nil {
		return nil, fmt.Errorf("ui: index.html is missing; run make ui: %w", err)
	}
	return &handler{
		content: content,
		index:   index,
		files:   http.FileServer(http.FS(content)),
	}, nil
}

type handler struct {
	content fs.FS
	index   []byte
	files   http.Handler
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cleaned := path.Clean(r.URL.Path)
	if isAPIPath(cleaned) {
		http.NotFound(w, r)
		return
	}
	setSecurityHeaders(w)
	if cleaned == "/" || cleaned == "." {
		h.serveIndex(w, r)
		return
	}
	if strings.HasPrefix(cleaned, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	name := strings.TrimPrefix(cleaned, "/")
	if _, err := fs.Stat(h.content, name); err == nil {
		h.files.ServeHTTP(w, r)
		return
	}
	// Client-side routes return the app shell.
	w.Header().Set("Cache-Control", "no-cache")
	h.serveIndex(w, r)
}

func (h *handler) serveIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(h.index)
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
}

func isAPIPath(cleaned string) bool {
	return cleaned == "/healthz" || cleaned == "/readyz" || cleaned == "/v1" || strings.HasPrefix(cleaned, "/v1/")
}

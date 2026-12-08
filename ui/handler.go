package ui

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data:; connect-src 'self'; font-src 'self'; " +
	"object-src 'none'; base-uri 'self'; frame-ancestors 'none'"

// NewHandler serves the SPA from content at the root. It is exported for tests.
func NewHandler(content fs.FS) (http.Handler, error) {
	return NewHandlerWithBase(content, "")
}

// NewHandlerWithBase serves the SPA under basePath (empty or a leading-slash
// prefix such as /ans). The index gets a matching <base> tag so relative
// assets resolve under the same prefix.
func NewHandlerWithBase(content fs.FS, basePath string) (http.Handler, error) {
	index, err := fs.ReadFile(content, "index.html")
	if err != nil {
		return nil, fmt.Errorf("ui: index.html is missing; run make ui: %w", err)
	}
	basePath = normalizeBasePath(basePath)
	return &handler{
		content:  content,
		index:    injectBase(index, basePath),
		files:    http.FileServer(http.FS(content)),
		basePath: basePath,
	}, nil
}

type handler struct {
	content  fs.FS
	index    []byte
	files    http.Handler
	basePath string
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cleaned := path.Clean(r.URL.Path)
	if h.basePath != "" {
		switch {
		case cleaned == h.basePath:
			cleaned = "/"
		case strings.HasPrefix(cleaned, h.basePath+"/"):
			cleaned = strings.TrimPrefix(cleaned, h.basePath)
		default:
			http.NotFound(w, r)
			return
		}
	}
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
		request := r.Clone(r.Context())
		request.URL.Path = cleaned
		h.files.ServeHTTP(w, request)
		return
	}
	// Client-side routes return the app shell.
	w.Header().Set("Cache-Control", "no-cache")
	h.serveIndex(w, r)
}

func normalizeBasePath(basePath string) string {
	basePath = strings.TrimSpace(basePath)
	if basePath == "" || basePath == "/" {
		return ""
	}
	if !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}
	return strings.TrimSuffix(path.Clean(basePath), "/")
}

func injectBase(index []byte, basePath string) []byte {
	href := "/"
	if basePath != "" {
		href = basePath + "/"
	}
	tag := []byte(`<base href="` + href + `">`)
	head := []byte("<head>")
	if position := bytes.Index(index, head); position >= 0 {
		position += len(head)
		out := make([]byte, 0, len(index)+len(tag)+1)
		out = append(out, index[:position]...)
		out = append(out, '\n')
		out = append(out, tag...)
		out = append(out, index[position:]...)
		return out
	}
	out := make([]byte, 0, len(tag)+len(index))
	out = append(out, tag...)
	return append(out, index...)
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

package ui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<!doctype html><title>app</title>")},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log(1)")},
		"favicon.svg":   &fstest.MapFile{Data: []byte("<svg></svg>")},
	}
}

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	handler, err := NewHandler(testFS())
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return handler
}

func TestServesIndexAtRoot(t *testing.T) {
	handler := newTestHandler(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Security-Policy"); got != contentSecurityPolicy {
		t.Fatalf("CSP = %q", got)
	}
	if got := recorder.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
	if body := recorder.Body.String(); body == "" || !strings.Contains(body, "app") {
		t.Fatalf("body = %q", body)
	}
}

func TestDeepLinkReturnsAppShell(t *testing.T) {
	handler := newTestHandler(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/projects/payments", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "app") {
		t.Fatalf("body = %q", recorder.Body.String())
	}
	if got := recorder.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Fatalf("content type = %q", got)
	}
}

func TestAssetsAreCached(t *testing.T) {
	handler := newTestHandler(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("cache control = %q", got)
	}
}

func TestAPIPathsAreNotServed(t *testing.T) {
	handler := newTestHandler(t)
	for _, path := range []string{"/v1", "/v1/projects", "/v1/anything", "/healthz", "/readyz"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d", path, recorder.Code)
		}
	}
}

func TestRejectsNonReadMethods(t *testing.T) {
	handler := newTestHandler(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/", nil))
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestHeadHasNoBody(t *testing.T) {
	handler := newTestHandler(t)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodHead, "/", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	body, _ := io.ReadAll(recorder.Body)
	if len(body) != 0 {
		t.Fatalf("body = %q", body)
	}
}

func TestBasePathServing(t *testing.T) {
	handler, err := NewHandlerWithBase(testFS(), "/ans")
	if err != nil {
		t.Fatalf("NewHandlerWithBase: %v", err)
	}
	for _, path := range []string{"/ans/", "/ans/projects/payments", "/ans/"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: status = %d", path, recorder.Code)
		}
		if !strings.Contains(recorder.Body.String(), `<base href="/ans/">`) {
			t.Fatalf("%s: base tag missing: %s", path, recorder.Body.String())
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ans/assets/app.js", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "console.log") {
		t.Fatalf("asset = %d %s", recorder.Code, recorder.Body.String())
	}
	for _, path := range []string{"/other", "/v1/projects", "/ans/v1/projects"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s: status = %d, want 404", path, recorder.Code)
		}
	}
}

func TestBasePathServesFavicon(t *testing.T) {
	handler, err := NewHandlerWithBase(testFS(), "/ans")
	if err != nil {
		t.Fatalf("NewHandlerWithBase: %v", err)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/ans/favicon.svg", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("favicon status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("Content-Type"); got != "image/svg+xml" {
		t.Fatalf("content type = %q", got)
	}
	if body := recorder.Body.String(); !strings.Contains(body, "<svg") {
		t.Fatalf("body = %q", body)
	}

	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/favicon.svg", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("root favicon with base path = %d, want 404", recorder.Code)
	}
}

func TestMissingIndexFails(t *testing.T) {
	if _, err := NewHandler(fstest.MapFS{}); err == nil {
		t.Fatal("expected an error when index.html is missing")
	}
}

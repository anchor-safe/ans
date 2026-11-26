package api_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/storetest"
	"github.com/anchor-safe/ans/ui"
)

func TestUIRouting(t *testing.T) {
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	uiHandler, err := ui.NewHandler(fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte(`<!doctype html><div id="root"></div>`)},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log(1)")},
	})
	if err != nil {
		t.Fatalf("ui.NewHandler: %v", err)
	}
	server, err := api.New(api.Options{
		Store: storetest.NewMemory(),
		Keys:  keys,
		Token: testToken,
		UI:    uiHandler,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	defer hs.Close()

	get := func(path, token string) (*http.Response, string) {
		req, err := http.NewRequest(http.MethodGet, hs.URL+path, nil)
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("do request: %v", err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		return resp, string(raw)
	}

	resp, body := get("/dashboard", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ui route: %d %s", resp.StatusCode, body)
	}
	if !strings.Contains(body, `id="root"`) {
		t.Fatalf("ui route did not return the app shell: %s", body)
	}
	if resp.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("UI response is missing the CSP header")
	}

	resp, body = get("/healthz", "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"status":"ok"`) {
		t.Fatalf("healthz: %d %s", resp.StatusCode, body)
	}

	resp, body = get("/v1/me", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("v1 me: %d %s", resp.StatusCode, body)
	}
	if strings.Contains(body, `id="root"`) {
		t.Fatal("the SPA shadowed an API route")
	}

	resp, body = get("/v1/unknown", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("v1 unknown: %d %s", resp.StatusCode, body)
	}
	if strings.Contains(body, `id="root"`) {
		t.Fatal("the SPA shadowed an unknown API route")
	}
}

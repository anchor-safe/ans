package api_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

func TestAPIBasePath(t *testing.T) {
	st, err := bbolt.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	server, err := api.New(api.Options{
		Store:      st,
		References: st,
		Keys:       keys,
		Token:      testToken,
		BasePath:   "/ans",
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	e := &env{server: hs, store: st}

	resp, raw := e.request(t, http.MethodPost, "/ans/v1/projects", `{"name":"payments"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("base path create = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodGet, "/ans/v1/projects", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("base path list = %d %s", resp.StatusCode, raw)
	}
	resp, _ = e.request(t, http.MethodGet, "/v1/projects", "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("root API = %d, want 404", resp.StatusCode)
	}
	for _, path := range []string{
		"/healthz", "/readyz", // probes and cluster health read the root
		"/ans/healthz", "/ans/readyz", // clients behind a prefix-only proxy
	} {
		resp, _ = e.request(t, http.MethodGet, path, "", "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s = %d, want 200", path, resp.StatusCode)
		}
	}
}

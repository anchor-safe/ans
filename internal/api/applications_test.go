package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

func TestRegisterApplicationRefs(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))
	body := `{
		"application": {
			"name": "blackbox",
			"project": "default",
			"source": {"repo": "https://git.example/apps.git", "path": "helm/blackbox", "revision": "HEAD"}
		},
		"refs": ["payments/database#password", "payments/database#host"]
	}`
	resp, raw := e.request(t, http.MethodPost, "/v1/applications/refs", body, testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("register status = %d, body = %s", resp.StatusCode, raw)
	}
	apps, err := e.store.AppsForField(context.Background(), "payments", "database", "password")
	if err != nil || len(apps) != 1 {
		t.Fatalf("apps = %+v, err = %v", apps, err)
	}
	if apps[0].AppName != "blackbox" || apps[0].AppNamespace != "argocd" || apps[0].SourcePath != "helm/blackbox" {
		t.Fatalf("app = %+v", apps[0])
	}
	if apps[0].UpdatedAt.IsZero() {
		t.Fatal("updated_at is zero")
	}

	resp, raw = e.request(t, http.MethodPost, "/v1/applications/refs", `{
		"application": {"name": "blackbox", "source": {"repo": "https://git.example/apps.git", "path": "helm/blackbox"}},
		"refs": []
	}`, testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("clear status = %d, body = %s", resp.StatusCode, raw)
	}
	apps, err = e.store.AppsForField(context.Background(), "payments", "database", "password")
	if err != nil || len(apps) != 0 {
		t.Fatalf("apps after clear = %+v, err = %v", apps, err)
	}
}

func TestRegisterApplicationRefsValidation(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))

	resp, raw := e.request(t, http.MethodPost, "/v1/applications/refs", `{"application":{"name":"x"},"refs":["not-a-ref"]}`, testToken)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "invalid_reference") {
		t.Fatalf("invalid ref = %d %s", resp.StatusCode, raw)
	}

	resp, raw = e.request(t, http.MethodPost, "/v1/applications/refs", `{"application":{"name":""},"refs":[]}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing name = %d %s", resp.StatusCode, raw)
	}

	resp, raw = e.request(t, http.MethodPost, "/v1/applications/refs", `{"application":{"name":"x"},"refs":[]}`, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated = %d %s", resp.StatusCode, raw)
	}
}

func TestRegisterApplicationRefsUsesConfiguredNamespace(t *testing.T) {
	st, err := bbolt.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	keys, err := crypto.LoadOrCreate(filepath.Join(t.TempDir(), "master.key"))
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	server, err := api.New(api.Options{
		Store:            st,
		References:       st,
		ArgoAppNamespace: "platform",
		Keys:             keys,
		Token:            testToken,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	e := &env{server: hs}
	resp, raw := e.request(t, http.MethodPost, "/v1/applications/refs", `{
		"application": {"name": "blackbox", "source": {"path": "helm/blackbox"}},
		"refs": ["payments/database#password"]
	}`, testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("register = %d %s", resp.StatusCode, raw)
	}
	apps, err := st.AppsForField(context.Background(), "payments", "database", "password")
	if err != nil || len(apps) != 1 || apps[0].AppNamespace != "platform" {
		t.Fatalf("apps = %+v, err = %v", apps, err)
	}
}

func TestRegisterApplicationRefsDisabled(t *testing.T) {
	st, err := bbolt.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	keys, err := crypto.LoadOrCreate(filepath.Join(t.TempDir(), "master.key"))
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	server, err := api.New(api.Options{
		Store: storeOnly{Store: st},
		Keys:  keys,
		Token: testToken,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	e := &env{server: hs}
	resp, raw := e.request(t, http.MethodPost, "/v1/applications/refs", `{"application":{"name":"x"},"refs":[]}`, testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("disabled = %d %s", resp.StatusCode, raw)
	}
}

type storeOnly struct {
	store.Store
}

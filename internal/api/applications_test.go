package api_test

import (
	"context"
	"encoding/json"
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
		"refs": ["payments/dev/database#password", "payments/dev/database#host"]
	}`
	resp, raw := e.request(t, http.MethodPost, "/v1/applications/refs", body, testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("register status = %d, body = %s", resp.StatusCode, raw)
	}
	apps, err := e.store.AppsForField(context.Background(), "payments", "dev", "database", "password")
	if err != nil || len(apps) != 1 {
		t.Fatalf("apps = %+v, err = %v", apps, err)
	}
	if apps[0].AppName != "blackbox" || apps[0].AppNamespace != "argocd" || apps[0].SourcePath != "helm/blackbox" || apps[0].Kind != "argocd" || apps[0].RegisteredBy != "root" {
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
	apps, err = e.store.AppsForField(context.Background(), "payments", "dev", "database", "password")
	if err != nil || len(apps) != 0 {
		t.Fatalf("apps after clear = %+v, err = %v", apps, err)
	}
}

func TestRegisterApplicationRefsAuthorization(t *testing.T) {
	e := newAuthEnv(t)
	viewerToken := createIdentityToken(t, e, `{"name":"viewer","bindings":{"payments":"viewer"}}`)
	registrarToken := createIdentityToken(t, e, `{"name":"registrar","can_register_apps":true,"bindings":{"payments":"viewer"}}`)
	body := `{
		"application": {"name": "blackbox", "source": {"repo": "https://git.example/apps.git", "path": "helm/blackbox"}},
		"refs": ["payments/dev/database#password"]
	}`
	refs := e.identities.(store.ReferenceStore)

	resp, raw := doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/applications/refs", body, viewerToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer register = %d %s", resp.StatusCode, raw)
	}
	if apps, err := refs.AppsForField(context.Background(), "payments", "dev", "database", "password"); err != nil || len(apps) != 0 {
		t.Fatalf("viewer changed index: %+v, %v", apps, err)
	}

	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/applications/refs", body, registrarToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("registrar register = %d %s", resp.StatusCode, raw)
	}
	if apps, err := refs.AppsForField(context.Background(), "payments", "dev", "database", "password"); err != nil || len(apps) != 1 {
		t.Fatalf("registrar index = %+v, %v", apps, err)
	}

	foreign := `{
		"application": {"name": "blackbox", "source": {"path": "helm/blackbox"}},
		"refs": ["billing/dev/database#password"]
	}`
	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/applications/refs", foreign, registrarToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign register = %d %s", resp.StatusCode, raw)
	}
	if apps, err := refs.AppsForField(context.Background(), "billing", "dev", "database", "password"); err != nil || len(apps) != 0 {
		t.Fatalf("foreign changed index: %+v, %v", apps, err)
	}

	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/applications/refs", body, testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("admin register = %d %s", resp.StatusCode, raw)
	}
	if !strings.Contains(e.audit.String(), `"op":"applications_register"`) || !strings.Contains(e.audit.String(), `"decision":"deny"`) {
		t.Fatalf("missing deny audit: %s", e.audit.String())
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

	resp, raw = e.request(t, http.MethodPost, "/v1/applications/refs",
		`{"application":{"name":"x","source":{"repo":"bad\u0000repo"}},"refs":["payments/dev/database#password"]}`, testToken)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "invalid_reference") {
		t.Fatalf("control character = %d %s", resp.StatusCode, raw)
	}

	longRepo := `{"application":{"name":"x","source":{"repo":"` + strings.Repeat("a", 2049) + `"}},"refs":["payments/dev/database#password"]}`
	resp, raw = e.request(t, http.MethodPost, "/v1/applications/refs", longRepo, testToken)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "invalid_reference") {
		t.Fatalf("long repo = %d %s", resp.StatusCode, raw)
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
		"refs": ["payments/dev/database#password"]
	}`, testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("register = %d %s", resp.StatusCode, raw)
	}
	apps, err := st.AppsForField(context.Background(), "payments", "dev", "database", "password")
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

func TestGetSecretUsages(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))
	e.createProject(t, "payments")
	for _, f := range []string{"password", "host"} {
		resp, raw := e.request(t, http.MethodPut, fieldPath("payments", "database", f), `{"value":"secret"}`, testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("seed field %s = %d %s", f, resp.StatusCode, raw)
		}
	}
	resp, raw := e.request(t, http.MethodPut, fieldPath("payments", "config", "token"), `{"value":"secret"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("seed config = %d %s", resp.StatusCode, raw)
	}
	usageBody := `{
		"kind":"ansible","name":"db-prod","namespace":"prod","owner":"dba-team",
		"source_repo":"infra/ansible","source_path":"playbooks/db.yml","source_revision":"main",
		"refs":["payments/dev/database#password","payments/dev/config#token"]
	}`
	resp, raw = e.request(t, http.MethodPost, "/v1/usages", usageBody, testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("register usage = %d %s", resp.StatusCode, raw)
	}
	legacy := store.AppRef{
		AppNamespace: "argocd",
		AppName:      "legacy-app",
		SourceRepo:   "https://git.example/apps.git",
		SourcePath:   "helm/legacy",
		Refs:         []string{"payments/dev/database#host"},
	}
	if err := e.store.UpsertAppRefs(context.Background(), legacy); err != nil {
		t.Fatalf("seed legacy usage: %v", err)
	}

	resp, raw = e.request(t, http.MethodGet, "/v1/projects/payments/envs/dev/secrets/database/refs", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get usages = %d %s", resp.StatusCode, raw)
	}
	var got struct {
		Usages []struct {
			Kind         string   `json:"kind"`
			Namespace    string   `json:"namespace"`
			Name         string   `json:"name"`
			Owner        string   `json:"owner"`
			RegisteredBy string   `json:"registered_by"`
			SourcePath   string   `json:"source_path"`
			Refs         []string `json:"refs"`
		} `json:"usages"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode usages: %v", err)
	}
	if len(got.Usages) != 2 {
		t.Fatalf("usages = %+v", got.Usages)
	}
	if got.Usages[0].Kind != "ansible" || got.Usages[0].Name != "db-prod" || got.Usages[0].Owner != "dba-team" ||
		got.Usages[0].RegisteredBy != "root" || got.Usages[0].SourcePath != "playbooks/db.yml" ||
		len(got.Usages[0].Refs) != 1 || got.Usages[0].Refs[0] != "payments/dev/database#password" {
		t.Fatalf("ansible usage = %+v", got.Usages[0])
	}
	if got.Usages[1].Kind != "argocd" || got.Usages[1].Name != "legacy-app" || len(got.Usages[1].Refs) != 1 || got.Usages[1].Refs[0] != "payments/dev/database#host" {
		t.Fatalf("legacy usage = %+v", got.Usages[1])
	}
	if strings.Contains(string(raw), "secret") && strings.Contains(string(raw), `"value"`) {
		t.Fatalf("usage response leaked value: %s", raw)
	}

	resp, raw = e.request(t, http.MethodGet, "/v1/projects/payments/envs/dev/secrets/missing/refs", "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing secret = %d %s", resp.StatusCode, raw)
	}
	if !strings.Contains(string(raw), `"code":"not_found"`) {
		t.Fatalf("missing secret body = %s", raw)
	}
}

func TestGetSecretUsagesAuthorization(t *testing.T) {
	e := newAuthEnv(t)
	outsideToken := createIdentityToken(t, e, `{"name":"outsider"}`)
	resp, raw := doAuthRequest(t, e.server.URL, http.MethodGet, "/v1/projects/payments/envs/dev/secrets/database/refs", "", outsideToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("outsider refs = %d %s", resp.StatusCode, raw)
	}
	if !strings.Contains(e.audit.String(), `"op":"usage_read"`) {
		t.Fatalf("missing deny audit: %s", e.audit.String())
	}
}

func TestGetSecretUsagesDisabled(t *testing.T) {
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
	resp, raw := e.request(t, http.MethodGet, "/v1/projects/payments/envs/dev/secrets/database/refs", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("disabled = %d %s", resp.StatusCode, raw)
	}
}

type storeOnly struct {
	store.Store
}

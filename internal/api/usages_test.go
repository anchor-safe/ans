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

func TestRegisterUsage(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))
	e.createProject(t, "payments")
	body := `{
		"kind": "ansible",
		"namespace": "prod",
		"name": "db-prod",
		"project": "infra",
		"source_repo": "infra/ansible",
		"source_path": "playbooks/db.yml",
		"source_revision": "main",
		"owner": "dba-team",
		"refs": ["payments/dev/database#password", "payments/dev/database#host", "payments/dev/database#password"]
	}`
	resp, raw := e.request(t, http.MethodPost, "/v1/usages", body, testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("register usage = %d %s", resp.StatusCode, raw)
	}
	apps, err := e.store.AppsForField(context.Background(), "payments", "dev", "database", "password")
	if err != nil || len(apps) != 1 {
		t.Fatalf("usages = %+v, err = %v", apps, err)
	}
	usage := apps[0]
	if usage.Kind != "ansible" || usage.AppName != "db-prod" || usage.AppNamespace != "prod" ||
		usage.Owner != "dba-team" || usage.RegisteredBy != "root" ||
		usage.SourcePath != "playbooks/db.yml" || usage.SourceRevision != "main" ||
		usage.Project != "infra" || usage.UpdatedAt.IsZero() {
		t.Fatalf("usage = %+v", usage)
	}
	if len(usage.Refs) != 2 {
		t.Fatalf("normalized refs = %v", usage.Refs)
	}
	if !strings.Contains(e.audit.String(), `"op":"usage_register"`) || !strings.Contains(e.audit.String(), `"decision":"allow"`) {
		t.Fatalf("missing allow audit: %s", e.audit.String())
	}

	clear := `{
		"kind": "ansible",
		"namespace": "prod",
		"name": "db-prod",
		"source_repo": "infra/ansible",
		"source_path": "playbooks/db.yml",
		"refs": []
	}`
	resp, raw = e.request(t, http.MethodPost, "/v1/usages", clear, testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("clear usage = %d %s", resp.StatusCode, raw)
	}
	apps, err = e.store.AppsForField(context.Background(), "payments", "dev", "database", "password")
	if err != nil || len(apps) != 0 {
		t.Fatalf("usages after clear = %+v, err = %v", apps, err)
	}
}

func TestRegisterUsageAuthorization(t *testing.T) {
	e := newAuthEnv(t)
	viewerToken := createIdentityToken(t, e, `{"name":"viewer","bindings":{"payments":"viewer"}}`)
	registrarToken := createIdentityToken(t, e, `{"name":"registrar","can_register_apps":true,"bindings":{"payments":"viewer"}}`)
	body := `{
		"kind": "gitlab",
		"name": "infra/db-config",
		"source_path": ".gitlab-ci.yml",
		"owner": "platform",
		"refs": ["payments/dev/database#password"]
	}`
	refs := e.identities.(store.ReferenceStore)

	resp, raw := doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/usages", body, viewerToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer register = %d %s", resp.StatusCode, raw)
	}
	if apps, err := refs.AppsForField(context.Background(), "payments", "dev", "database", "password"); err != nil || len(apps) != 0 {
		t.Fatalf("viewer changed index: %+v, %v", apps, err)
	}

	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/usages", body, registrarToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("registrar register = %d %s", resp.StatusCode, raw)
	}
	if apps, err := refs.AppsForField(context.Background(), "payments", "dev", "database", "password"); err != nil || len(apps) != 1 || apps[0].RegisteredBy != "registrar" || apps[0].Kind != "gitlab" {
		t.Fatalf("registrar index = %+v, %v", apps, err)
	}

	foreign := `{
		"kind": "gitlab",
		"name": "infra/db-config",
		"refs": ["billing/dev/database#password"]
	}`
	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/usages", foreign, registrarToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign register = %d %s", resp.StatusCode, raw)
	}
	if apps, err := refs.AppsForField(context.Background(), "billing", "dev", "database", "password"); err != nil || len(apps) != 0 {
		t.Fatalf("foreign changed index: %+v, %v", apps, err)
	}
	if !strings.Contains(e.audit.String(), `"op":"usage_register"`) || !strings.Contains(e.audit.String(), `"decision":"deny"`) {
		t.Fatalf("missing deny audit: %s", e.audit.String())
	}
}

func TestRegisterUsageValidation(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))

	for name, body := range map[string]string{
		"missing kind":         `{"name":"db","refs":["payments/dev/database#password"]}`,
		"missing name":         `{"kind":"ansible","refs":["payments/dev/database#password"]}`,
		"invalid reference":    `{"kind":"ansible","name":"db","refs":["not-a-ref"]}`,
		"invalid kind":         `{"kind":"Bad Kind","name":"db","refs":["payments/dev/database#password"]}`,
		"argocd no namespace":  `{"kind":"argocd","name":"db","refs":["payments/dev/database#password"]}`,
		"control char in repo": `{"kind":"ansible","name":"db","source_repo":"bad\u0000repo","refs":["payments/dev/database#password"]}`,
	} {
		resp, raw := e.request(t, http.MethodPost, "/v1/usages", body, testToken)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s = %d %s", name, resp.StatusCode, raw)
		}
	}

	resp, raw := e.request(t, http.MethodPost, "/v1/usages", `{"kind":"ansible","name":"db","refs":[]}`, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated = %d %s", resp.StatusCode, raw)
	}
}

func TestRegisterUsageDisabled(t *testing.T) {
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
	resp, raw := e.request(t, http.MethodPost, "/v1/usages", `{"kind":"ansible","name":"db","refs":[]}`, testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("disabled = %d %s", resp.StatusCode, raw)
	}
}

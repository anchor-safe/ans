package api_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/refresh"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

func secretFieldPathFor(project, env, secret, field string) string {
	return "/v1/projects/" + project + "/envs/" + env + "/secrets/" + secret + "/fields/" + field
}

func TestCopySecret(t *testing.T) {
	st, err := bbolt.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	keys, err := crypto.LoadOrCreate(filepath.Join(t.TempDir(), "master.key"))
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	sink := newRecordingSink()
	e := newEnvWithRefresh(t, st, keys, sink)
	e.createProject(t, "payments")
	e.createEnv(t, "payments", "prod")
	for field, value := range map[string]string{"password": "old-value", "host": "db.internal"} {
		resp, raw := e.request(t, http.MethodPut, fieldPath("payments", "main", field), `{"value":"`+value+`"}`, testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("seed %s = %d %s", field, resp.StatusCode, raw)
		}
	}
	for len(sink.changes) > 0 {
		<-sink.changes
	}

	body := `{"target_env":"prod","target_secret":"database","overwrite":false}`
	resp, raw := e.request(t, http.MethodPost, "/v1/projects/payments/envs/dev/secrets/main/copy", body, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("copy = %d %s", resp.StatusCode, raw)
	}
	var copied struct {
		Project         string `json:"project"`
		Env             string `json:"env"`
		Secret          string `json:"secret"`
		Revision        uint64 `json:"revision"`
		ProjectRevision uint64 `json:"project_revision"`
	}
	if err := json.Unmarshal(raw, &copied); err != nil {
		t.Fatalf("decode copy: %v", err)
	}
	if copied.Project != "payments" || copied.Env != "prod" || copied.Secret != "database" || copied.Revision != 1 || copied.ProjectRevision == 0 {
		t.Fatalf("copy response = %+v", copied)
	}
	change := nextChange(t, sink)
	if change.Kind != refresh.KindSecretChange || change.Project != "payments" || change.Env != "prod" || change.Secret != "database" {
		t.Fatalf("change = %+v", change)
	}
	for field, want := range map[string]string{"password": "old-value", "host": "db.internal"} {
		resp, raw := e.request(t, http.MethodGet, secretFieldPathFor("payments", "prod", "database", field), "", testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("read target %s = %d %s", field, resp.StatusCode, raw)
		}
		var got struct {
			Value string `json:"value"`
		}
		if err := json.Unmarshal(raw, &got); err != nil || got.Value != want {
			t.Fatalf("target %s = %+v, %v", field, got, err)
		}
	}
	auditText := e.audit.String()
	for _, want := range []string{
		`"op":"secret_copy"`,
		`"env":"prod"`,
		`"secret":"database"`,
		`"source_project":"payments"`,
		`"source_env":"dev"`,
		`"source_secret":"main"`,
	} {
		if !strings.Contains(auditText, want) {
			t.Fatalf("audit missing %s: %s", want, auditText)
		}
	}
	if strings.Contains(auditText, "old-value") {
		t.Fatalf("audit leaked value: %s", auditText)
	}

	resp, raw = e.request(t, http.MethodPost, "/v1/projects/payments/envs/dev/secrets/main/copy", body, testToken)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"code":"secret_exists"`) {
		t.Fatalf("conflict = %d %s", resp.StatusCode, raw)
	}

	resp, raw = e.request(t, http.MethodPut, fieldPath("payments", "main", "password"), `{"value":"new-value"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update source = %d %s", resp.StatusCode, raw)
	}
	for len(sink.changes) > 0 {
		<-sink.changes
	}
	resp, raw = e.request(t, http.MethodPost, "/v1/projects/payments/envs/dev/secrets/main/copy",
		`{"target_env":"prod","target_secret":"database","overwrite":true}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("overwrite = %d %s", resp.StatusCode, raw)
	}
	if err := json.Unmarshal(raw, &copied); err != nil || copied.Revision != 2 {
		t.Fatalf("overwrite response = %+v, %v", copied, err)
	}
	resp, raw = e.request(t, http.MethodGet, secretFieldPathFor("payments", "prod", "database", "password"), "", testToken)
	var got struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &got); resp.StatusCode != http.StatusOK || err != nil || got.Value != "new-value" {
		t.Fatalf("overwritten value = %d %s %+v %v", resp.StatusCode, raw, got, err)
	}
}

func TestCopySecretValidationAndAuthorization(t *testing.T) {
	e := newAuthEnv(t)
	e.createProject(t, "payments")
	resp, raw := doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/projects/payments/envs", `{"name":"prod"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create prod = %d %s", resp.StatusCode, raw)
	}
	e.putField(t, "payments", "main", "password", "secret", testToken)

	const viewerToken = "viewer-token-0123456789"
	e.identity(t, "viewer", viewerToken, false, map[string]authz.Role{
		"payments/dev":  authz.RoleViewer,
		"payments/prod": authz.RoleViewer,
	})
	copyPath := "/v1/projects/payments/envs/dev/secrets/main/copy"
	body := `{"target_env":"prod","target_secret":"database"}`
	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, copyPath, body, viewerToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer copy = %d %s", resp.StatusCode, raw)
	}
	if !strings.Contains(e.audit.String(), `"op":"secret_copy"`) || !strings.Contains(e.audit.String(), `"decision":"deny"`) {
		t.Fatalf("missing deny audit: %s", e.audit.String())
	}
	resp, raw = doAuthRequest(t, e.server.URL, http.MethodGet, "/v1/projects/payments/envs/prod/secrets/database", "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("viewer created target: %d %s", resp.StatusCode, raw)
	}

	const editorToken = "editor-token-0123456789"
	e.identity(t, "editor", editorToken, false, map[string]authz.Role{"payments": authz.RoleEditor})
	for name, tc := range map[string]struct {
		body string
		want int
	}{
		"same target":    {`{"target_env":"dev","target_secret":"main"}`, http.StatusBadRequest},
		"invalid env":    {`{"target_env":"Bad","target_secret":"database"}`, http.StatusBadRequest},
		"invalid secret": {`{"target_env":"prod","target_secret":"Bad"}`, http.StatusBadRequest},
		"missing env":    {`{"target_env":"missing","target_secret":"database"}`, http.StatusNotFound},
	} {
		resp, raw := doAuthRequest(t, e.server.URL, http.MethodPost, copyPath, tc.body, editorToken)
		if resp.StatusCode != tc.want {
			t.Fatalf("%s = %d %s", name, resp.StatusCode, raw)
		}
	}
	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, copyPath, body, editorToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("editor copy = %d %s", resp.StatusCode, raw)
	}
	missingSource := "/v1/projects/payments/envs/dev/secrets/missing/copy"
	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, missingSource, body, editorToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing source = %d %s", resp.StatusCode, raw)
	}
}

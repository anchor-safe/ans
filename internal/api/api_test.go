package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/refresh"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

const (
	testToken  = "test-token-0123456789"
	testSecret = "main"
	testEnv    = "dev"
)

type env struct {
	server *httptest.Server
	store  *bbolt.Store
	audit  *bytes.Buffer
	logs   *bytes.Buffer
}

func newEnv(t *testing.T, dir, keyPath string) *env {
	t.Helper()
	st, err := bbolt.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	keys, err := crypto.LoadOrCreate(keyPath)
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	return newEnvWith(t, st, keys)
}

func newEnvWith(t *testing.T, st *bbolt.Store, keys *crypto.KeyRing) *env {
	t.Helper()
	return newEnvWithRefresh(t, st, keys, nil)
}

func newEnvWithRefresh(t *testing.T, st *bbolt.Store, keys *crypto.KeyRing, sink refresh.ChangeSink) *env {
	t.Helper()
	var auditBuf, logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	server, err := api.New(api.Options{
		Store:   st,
		Keys:    keys,
		Audit:   audit.New(&auditBuf),
		Token:   testToken,
		Logger:  logger,
		Refresh: sink,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	return &env{server: hs, store: st, audit: &auditBuf, logs: &logBuf}
}

func (e *env) request(t *testing.T, method, path, body, token string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := e.server.Client().Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, raw
}

func (e *env) createProject(t *testing.T, name string) {
	t.Helper()
	resp, body := e.request(t, http.MethodPost, "/v1/projects", mustJSON(t, map[string]string{"name": name}), testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project %s: %d %s", name, resp.StatusCode, body)
	}
	e.createEnv(t, name, testEnv)
}

func (e *env) createEnv(t *testing.T, project, env string) {
	t.Helper()
	resp, body := e.request(t, http.MethodPost, "/v1/projects/"+project+"/envs", mustJSON(t, map[string]string{"name": env}), testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create env %s/%s: %d %s", project, env, resp.StatusCode, body)
	}
}

func secretPath(project, secret string) string {
	return "/v1/projects/" + project + "/envs/" + testEnv + "/secrets/" + secret
}

func fieldPath(project, secret, field string) string {
	return secretPath(project, secret) + "/fields/" + field
}

func TestPutGetAndAudit(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))
	e.createProject(t, "payments")

	resp, body := e.request(t, http.MethodPut, fieldPath("payments", testSecret, "db-password"), `{"value":"s3cr3t-value"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if resp.Header.Get("X-Request-ID") == "" {
		t.Fatal("X-Request-ID missing")
	}
	var put struct {
		SecretRevision uint64 `json:"secret_revision"`
	}
	if err := json.Unmarshal(body, &put); err != nil {
		t.Fatalf("decode PUT: %v", err)
	}
	if put.SecretRevision != 1 {
		t.Fatalf("secret revision = %d, want 1", put.SecretRevision)
	}

	resp, body = e.request(t, http.MethodGet, fieldPath("payments", testSecret, "db-password"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET status = %d, body = %s", resp.StatusCode, body)
	}
	var got struct {
		Value    string `json:"value"`
		Revision uint64 `json:"revision"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if got.Value != "s3cr3t-value" || got.Revision != 1 {
		t.Fatalf("unexpected value %q at revision %d", got.Value, got.Revision)
	}

	lines := strings.Split(strings.TrimSpace(e.audit.String()), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 audit events, got %d: %q", len(lines), e.audit.String())
	}
	for _, line := range lines {
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("invalid audit JSON: %v", err)
		}
		if _, ok := event["value"]; ok {
			t.Fatal("audit event carries a value")
		}
		if strings.Contains(line, "s3cr3t-value") {
			t.Fatal("audit event leaks the value")
		}
	}
	if strings.Contains(e.logs.String(), "s3cr3t-value") {
		t.Fatal("server logs leak the value")
	}
}

func TestValidation(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))
	e.createProject(t, "payments")

	cases := []struct {
		name string
		path string
		body string
		code string
	}{
		{"uppercase project", "/v1/projects/Payments/envs/dev/secrets/main/fields/x", `{"value":"x"}`, "invalid_argument"},
		{"bad secret", "/v1/projects/payments/envs/dev/secrets/DB/fields/x", `{"value":"x"}`, "invalid_argument"},
		{"bad field", "/v1/projects/payments/envs/dev/secrets/main/fields/-bad", `{"value":"x"}`, "invalid_argument"},
		{"empty value", fieldPath("payments", testSecret, "x"), `{"value":""}`, "invalid_argument"},
		{"unknown json field", fieldPath("payments", testSecret, "x"), `{"value":"x","extra":true}`, "invalid_argument"},
		{"broken json", fieldPath("payments", testSecret, "x"), `{`, "invalid_argument"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := e.request(t, http.MethodPut, tt.path, tt.body, testToken)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
			}
			assertCode(t, body, tt.code)
		})
	}
}

func TestAuthentication(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))

	for _, token := range []string{"", "wrong-token"} {
		resp, body := e.request(t, http.MethodGet, fieldPath("payments", testSecret, "db-password"), "", token)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("token %q: status = %d", token, resp.StatusCode)
		}
		assertCode(t, body, "unauthenticated")
	}

	resp, _ := e.request(t, http.MethodGet, "/healthz", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status = %d", resp.StatusCode)
	}
	resp, _ = e.request(t, http.MethodGet, "/readyz", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("readyz status = %d", resp.StatusCode)
	}
}

func TestResolveIsAllOrNothing(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))
	e.createProject(t, "payments")

	for field, value := range map[string]string{"a": "one", "b": "two"} {
		resp, body := e.request(t, http.MethodPut, fieldPath("payments", testSecret, field), fmt.Sprintf(`{"value":%q}`, value), testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT %s: %d %s", field, resp.StatusCode, body)
		}
	}

	resp, body := e.request(t, http.MethodPost, "/v1/resolve",
		`{"refs":[{"project":"payments","env":"dev","secret":"main","field":"a"},{"project":"payments","env":"dev","secret":"main","field":"b"},{"project":"payments","env":"dev","secret":"main","field":"missing"}]}`, testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), `"values"`) {
		t.Fatalf("error response must not contain values: %s", body)
	}
	var errBody struct {
		Error struct {
			Code    string         `json:"code"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &errBody); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if errBody.Error.Code != "not_found" {
		t.Fatalf("code = %q", errBody.Error.Code)
	}
	missing, _ := errBody.Error.Details["missing"].([]any)
	if len(missing) != 1 || missing[0] != "payments/dev/main#missing" {
		t.Fatalf("missing = %v", errBody.Error.Details["missing"])
	}

	resp, body = e.request(t, http.MethodPost, "/v1/resolve",
		`{"refs":[{"project":"payments","env":"dev","secret":"main","field":"a"},{"project":"payments","env":"dev","secret":"main","field":"b"},{"project":"payments","env":"dev","secret":"main","field":"a"}]}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	var ok struct {
		Values    map[string]string `json:"values"`
		Revisions map[string]uint64 `json:"revisions"`
	}
	if err := json.Unmarshal(body, &ok); err != nil {
		t.Fatalf("decode resolve: %v", err)
	}
	if ok.Values["payments/dev/main#a"] != "one" || ok.Values["payments/dev/main#b"] != "two" {
		t.Fatalf("values = %v", ok.Values)
	}
	if ok.Revisions["payments/dev/main"] != 2 {
		t.Fatalf("revisions = %v", ok.Revisions)
	}
}

func TestResolveRefLimit(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))
	refs := make([]string, 0, 257)
	for i := 0; i < 257; i++ {
		refs = append(refs, fmt.Sprintf(`{"project":"payments","env":"dev","secret":"main","field":"f%d"}`, i))
	}
	body := `{"refs":[` + strings.Join(refs, ",") + `]}`
	resp, raw := e.request(t, http.MethodPost, "/v1/resolve", body, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
	}
	assertCode(t, raw, "too_many_refs")
}

func TestWrongKeyFailsClosed(t *testing.T) {
	dir := t.TempDir()
	keyDir := t.TempDir()

	first := newEnv(t, dir, filepath.Join(keyDir, "key-a", "master.key"))
	first.createProject(t, "payments")
	resp, body := first.request(t, http.MethodPut, fieldPath("payments", testSecret, "db-password"), `{"value":"s3cr3t-value"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %s", resp.StatusCode, body)
	}
	if err := first.store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	first.server.Close()

	st, err := bbolt.Open(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer st.Close()
	keys, err := crypto.LoadOrCreate(filepath.Join(keyDir, "key-b", "master.key"))
	if err != nil {
		t.Fatalf("load second key: %v", err)
	}
	second := newEnvWith(t, st, keys)

	resp, body = second.request(t, http.MethodGet, fieldPath("payments", testSecret, "db-password"), "", testToken)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("GET status = %d, body = %s", resp.StatusCode, body)
	}
	assertCode(t, body, "key_mismatch")
	if strings.Contains(string(body), "s3cr3t-value") {
		t.Fatal("error response leaks a value")
	}

	resp, body = second.request(t, http.MethodGet, "/readyz", "", "")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("readyz status = %d, body = %s", resp.StatusCode, body)
	}
	var ready struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(body, &ready); err != nil {
		t.Fatalf("decode readyz: %v", err)
	}
	if ready.Reason != "key_mismatch" {
		t.Fatalf("reason = %q", ready.Reason)
	}
}

func TestMissingKeyKeepsProcessUp(t *testing.T) {
	st, err := bbolt.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	e := newEnvWith(t, st, nil)

	resp, body := e.request(t, http.MethodGet, "/readyz", "", "")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("readyz status = %d", resp.StatusCode)
	}
	var ready struct {
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal(body, &ready); err != nil {
		t.Fatalf("decode readyz: %v", err)
	}
	if ready.Reason != "key_missing" {
		t.Fatalf("reason = %q", ready.Reason)
	}

	resp, body = e.request(t, http.MethodPut, fieldPath("payments", testSecret, "db-password"), `{"value":"x"}`, testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	assertCode(t, body, "key_unavailable")
}

func TestArbitraryTextRoundTrip(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")
	value := "line1\nline2|quote\"end é🔐"

	resp, body := e.request(t, http.MethodPut, fieldPath("payments", testSecret, "note"),
		mustJSON(t, map[string]string{"value": value}), testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, fieldPath("payments", testSecret, "note"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET: %d %s", resp.StatusCode, body)
	}
	var got struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Value != value {
		t.Fatalf("round-trip mismatch: got %q, want %q", got.Value, value)
	}
}

func TestDeleteListAndRevealProject(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")
	for field, value := range map[string]string{"alpha": "one", "beta": "two"} {
		resp, body := e.request(t, http.MethodPut, fieldPath("payments", testSecret, field), mustJSON(t, map[string]string{"value": value}), testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT %s: %d %s", field, resp.StatusCode, body)
		}
	}

	resp, body := e.request(t, http.MethodGet, "/v1/projects", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list projects: %d %s", resp.StatusCode, body)
	}
	var list struct {
		Projects []struct {
			Name        string `json:"name"`
			Revision    uint64 `json:"revision"`
			SecretCount int    `json:"secret_count"`
			Envs        []struct {
				Name        string `json:"name"`
				SecretCount int    `json:"secret_count"`
			} `json:"envs"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Projects) != 1 || list.Projects[0].Name != "payments" || list.Projects[0].Revision != 4 || list.Projects[0].SecretCount != 1 {
		t.Fatalf("projects = %+v", list.Projects)
	}
	if len(list.Projects[0].Envs) != 1 || list.Projects[0].Envs[0].Name != "dev" || list.Projects[0].Envs[0].SecretCount != 1 {
		t.Fatalf("project envs = %+v", list.Projects[0].Envs)
	}

	resp, body = e.request(t, http.MethodGet, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("project metadata: %d %s", resp.StatusCode, body)
	}
	var project struct {
		Revision uint64 `json:"revision"`
		Envs     map[string]struct {
			Secrets map[string]struct {
				Revision uint64   `json:"revision"`
				Fields   []string `json:"fields"`
			} `json:"secrets"`
		} `json:"envs"`
	}
	if err := json.Unmarshal(body, &project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if project.Revision != 4 || project.Envs["dev"].Secrets[testSecret].Revision != 2 || strings.Join(project.Envs["dev"].Secrets[testSecret].Fields, ",") != "alpha,beta" {
		t.Fatalf("project = %+v", project)
	}
	if strings.Contains(string(body), `"one"`) || strings.Contains(string(body), `"two"`) {
		t.Fatalf("project metadata leaks values: %s", body)
	}

	resp, body = e.request(t, http.MethodGet, secretPath("payments", testSecret), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reveal secret: %d %s", resp.StatusCode, body)
	}
	var secret struct {
		Fields map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(body, &secret); err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	if secret.Fields["alpha"] != "one" || secret.Fields["beta"] != "two" {
		t.Fatalf("secret = %+v", secret)
	}

	resp, body = e.request(t, http.MethodDelete, fieldPath("payments", testSecret, "alpha"), "", testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, fieldPath("payments", testSecret, "alpha"), "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get deleted: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodDelete, fieldPath("payments", testSecret, "alpha"), "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete missing field: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metadata after delete: %d %s", resp.StatusCode, body)
	}
	var after struct {
		Revision uint64 `json:"revision"`
		Envs     map[string]struct {
			Secrets map[string]struct {
				Revision uint64   `json:"revision"`
				Fields   []string `json:"fields"`
			} `json:"secrets"`
		} `json:"envs"`
	}
	if err := json.Unmarshal(body, &after); err != nil {
		t.Fatalf("decode project after delete: %v", err)
	}
	if after.Revision != 5 || after.Envs["dev"].Secrets[testSecret].Revision != 3 || strings.Join(after.Envs["dev"].Secrets[testSecret].Fields, ",") != "beta" {
		t.Fatalf("project after delete = %+v", after)
	}
}

func TestProjectAndSecretLifecycle(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))

	resp, body := e.request(t, http.MethodPost, "/v1/projects", `{"name":"payments"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodPost, "/v1/projects", `{"name":"payments"}`, testToken)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate project: %d %s", resp.StatusCode, body)
	}

	resp, body = e.request(t, http.MethodPost, "/v1/projects/payments/envs", `{"name":"dev"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create env: %d %s", resp.StatusCode, body)
	}

	resp, body = e.request(t, http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"database"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create secret: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"database"}`, testToken)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate secret: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, secretPath("payments", "database"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("empty secret: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodDelete, secretPath("payments", "database"), "", testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete secret: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, secretPath("payments", "database"), "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted secret: %d %s", resp.StatusCode, body)
	}

	resp, body = e.request(t, http.MethodDelete, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete project: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted project: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodDelete, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete missing project: %d %s", resp.StatusCode, body)
	}
}

func TestSecretAtomicReplace(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")

	resp, body := e.request(t, http.MethodPut, secretPath("payments", "database"),
		`{"if_revision":0,"fields":{"user":"app","pass":"one"}}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create secret: %d %s", resp.StatusCode, body)
	}
	var created struct {
		ProjectRevision uint64 `json:"project_revision"`
		SecretRevision  uint64 `json:"secret_revision"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.ProjectRevision != 3 || created.SecretRevision != 1 {
		t.Fatalf("created revisions = %+v", created)
	}

	resp, body = e.request(t, http.MethodPut, secretPath("payments", "database"),
		`{"if_revision":1,"fields":{"user":"app2","pass":"two","host":"db"}}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("replace: %d %s", resp.StatusCode, body)
	}
	var replaced struct {
		ProjectRevision uint64 `json:"project_revision"`
		SecretRevision  uint64 `json:"secret_revision"`
	}
	if err := json.Unmarshal(body, &replaced); err != nil {
		t.Fatalf("decode replace: %v", err)
	}
	if replaced.ProjectRevision != 4 || replaced.SecretRevision != 2 {
		t.Fatalf("replace revisions = %+v", replaced)
	}

	resp, body = e.request(t, http.MethodPut, secretPath("payments", "database"),
		`{"if_revision":1,"fields":{"user":"stale"}}`, testToken)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("stale replace: %d %s", resp.StatusCode, body)
	}
	assertCode(t, body, "conflict")

	resp, body = e.request(t, http.MethodPut, secretPath("payments", "database"),
		`{"if_revision":2,"fields":{}}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("clear: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, secretPath("payments", "database"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reveal cleared: %d %s", resp.StatusCode, body)
	}
	var cleared struct {
		Fields map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(body, &cleared); err != nil {
		t.Fatalf("decode cleared: %v", err)
	}
	if len(cleared.Fields) != 0 {
		t.Fatalf("fields after clear = %+v", cleared.Fields)
	}

	resp, body = e.request(t, http.MethodPut, secretPath("payments", "database"),
		`{"if_revision":0,"fields":{"user":"again"}}`, testToken)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("zero revision on existing: %d %s", resp.StatusCode, body)
	}
}

func TestSchemaThreeIsRejected(t *testing.T) {
	dir := t.TempDir()
	keyPath := testKeyPath(t)
	keys, err := crypto.LoadOrCreate(keyPath)
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	st, err := bbolt.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	storeID, err := st.StoreID(context.Background())
	if err != nil {
		t.Fatalf("StoreID: %v", err)
	}
	legacy := model.Index{Schema: 3, Project: "legacy", Revision: 1, Envs: map[string]model.EnvMeta{}}
	rec, err := keys.EncryptIndex(storeID, "legacy", legacy)
	if err != nil {
		t.Fatalf("encrypt legacy: %v", err)
	}
	if err := st.PutProject(context.Background(), "legacy", rec, 0, nil, nil); err != nil {
		t.Fatalf("put legacy: %v", err)
	}

	e := newEnvWith(t, st, keys)
	resp, body := e.request(t, http.MethodGet, "/v1/projects/legacy", "", testToken)
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("schema 1 status = %d, body = %s", resp.StatusCode, body)
	}
	assertCode(t, body, "schema_unsupported")
}

func TestOldFieldRouteIsRemoved(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	resp, body := e.request(t, http.MethodGet, "/v1/projects/payments/fields/db-password", "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("old route status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestOldEnvlessSecretRouteIsRemoved(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/v1/projects/payments/secrets", `{"name":"main"}`},
		{http.MethodGet, "/v1/projects/payments/secrets/main", ""},
		{http.MethodPut, "/v1/projects/payments/secrets/main", `{"if_revision":0,"fields":{}}`},
	} {
		resp, body := e.request(t, tc.method, tc.path, tc.body, testToken)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, body = %s", tc.method, tc.path, resp.StatusCode, body)
		}
	}
}

func assertCode(t *testing.T, body []byte, want string) {
	t.Helper()
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode error body %s: %v", body, err)
	}
	if envelope.Error.Code != want {
		t.Fatalf("code = %q, want %q (body %s)", envelope.Error.Code, want, body)
	}
}

func TestMissingSecretRecordFailsClosed(t *testing.T) {
	dir := t.TempDir()
	keyPath := testKeyPath(t)
	keys, err := crypto.LoadOrCreate(keyPath)
	if err != nil {
		t.Fatalf("load key: %v", err)
	}
	st, err := bbolt.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	storeID, err := st.StoreID(context.Background())
	if err != nil {
		t.Fatalf("StoreID: %v", err)
	}
	id, err := model.NewSecretID()
	if err != nil {
		t.Fatalf("NewSecretID: %v", err)
	}
	index := model.NewIndex("payments")
	env := model.NewEnvMeta("", time.Now().UTC())
	env.Secrets["database"] = model.SecretMeta{ID: id, Revision: 1, Fields: []string{}}
	index.Envs["dev"] = env
	rec, err := keys.EncryptIndex(storeID, "payments", index)
	if err != nil {
		t.Fatalf("EncryptIndex: %v", err)
	}
	if err := st.PutProject(context.Background(), "payments", rec, 0, nil, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}

	e := newEnvWith(t, st, keys)
	resp, body := e.request(t, http.MethodGet, secretPath("payments", "database"), "", testToken)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	assertCode(t, body, "corrupt")
	if strings.Contains(string(body), "s3cr3t") {
		t.Fatalf("error body leaks a value: %s", body)
	}
}

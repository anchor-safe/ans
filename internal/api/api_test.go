package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

const testToken = "test-token-0123456789"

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
	var auditBuf, logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	server, err := api.New(api.Options{
		Store:  st,
		Keys:   keys,
		Audit:  audit.New(&auditBuf),
		Token:  testToken,
		Logger: logger,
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

func TestPutGetAndAudit(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))

	resp, body := e.request(t, http.MethodPut, "/v1/projects/payments/fields/db-password", `{"value":"s3cr3t-value"}`, testToken)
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
		Revision uint64 `json:"revision"`
	}
	if err := json.Unmarshal(body, &put); err != nil {
		t.Fatalf("decode PUT: %v", err)
	}
	if put.Revision != 1 {
		t.Fatalf("revision = %d, want 1", put.Revision)
	}

	resp, body = e.request(t, http.MethodGet, "/v1/projects/payments/fields/db-password", "", testToken)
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
	if len(lines) != 2 {
		t.Fatalf("expected 2 audit events, got %d: %q", len(lines), e.audit.String())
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

	cases := []struct {
		name string
		path string
		body string
		code string
	}{
		{"uppercase project", "/v1/projects/Payments/fields/db-password", `{"value":"x"}`, "invalid_argument"},
		{"bad field", "/v1/projects/payments/fields/DB", `{"value":"x"}`, "invalid_argument"},
		{"empty value", "/v1/projects/payments/fields/db-password", `{"value":""}`, "invalid_argument"},
		{"unknown json field", "/v1/projects/payments/fields/db-password", `{"value":"x","extra":true}`, "invalid_argument"},
		{"broken json", "/v1/projects/payments/fields/db-password", `{`, "invalid_argument"},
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
		resp, body := e.request(t, http.MethodGet, "/v1/projects/payments/fields/db-password", "", token)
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

	for field, value := range map[string]string{"a": "one", "b": "two"} {
		resp, body := e.request(t, http.MethodPut, "/v1/projects/payments/fields/"+field, fmt.Sprintf(`{"value":%q}`, value), testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT %s: %d %s", field, resp.StatusCode, body)
		}
	}

	resp, body := e.request(t, http.MethodPost, "/v1/resolve",
		`{"refs":[{"project":"payments","field":"a"},{"project":"payments","field":"b"},{"project":"payments","field":"missing"}]}`, testToken)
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
	if len(missing) != 1 || missing[0] != "payments#missing" {
		t.Fatalf("missing = %v", errBody.Error.Details["missing"])
	}

	resp, body = e.request(t, http.MethodPost, "/v1/resolve",
		`{"refs":[{"project":"payments","field":"a"},{"project":"payments","field":"b"},{"project":"payments","field":"a"}]}`, testToken)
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
	if ok.Values["payments#a"] != "one" || ok.Values["payments#b"] != "two" {
		t.Fatalf("values = %v", ok.Values)
	}
	if ok.Revisions["payments"] != 2 {
		t.Fatalf("revisions = %v", ok.Revisions)
	}
}

func TestResolveRefLimit(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))
	refs := make([]string, 0, 257)
	for i := 0; i < 257; i++ {
		refs = append(refs, fmt.Sprintf(`{"project":"payments","field":"f%d"}`, i))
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
	resp, body := first.request(t, http.MethodPut, "/v1/projects/payments/fields/db-password", `{"value":"s3cr3t-value"}`, testToken)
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

	resp, body = second.request(t, http.MethodGet, "/v1/projects/payments/fields/db-password", "", testToken)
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

	resp, body = e.request(t, http.MethodPut, "/v1/projects/payments/fields/db-password", `{"value":"x"}`, testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("PUT status = %d, body = %s", resp.StatusCode, body)
	}
	assertCode(t, body, "key_unavailable")
}

func TestArbitraryTextRoundTrip(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	value := "line1\nline2|quote\"end é🔐"

	resp, body := e.request(t, http.MethodPut, "/v1/projects/payments/fields/note",
		mustJSON(t, map[string]string{"value": value}), testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, "/v1/projects/payments/fields/note", "", testToken)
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
	for field, value := range map[string]string{"alpha": "one", "beta": "two"} {
		resp, body := e.request(t, http.MethodPut, "/v1/projects/payments/fields/"+field, mustJSON(t, map[string]string{"value": value}), testToken)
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
			Name     string `json:"name"`
			Revision uint64 `json:"revision"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Projects) != 1 || list.Projects[0].Name != "payments" || list.Projects[0].Revision != 2 {
		t.Fatalf("projects = %+v", list.Projects)
	}

	resp, body = e.request(t, http.MethodGet, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reveal project: %d %s", resp.StatusCode, body)
	}
	var project struct {
		Revision uint64            `json:"revision"`
		Fields   map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(body, &project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if project.Revision != 2 || project.Fields["alpha"] != "one" || project.Fields["beta"] != "two" {
		t.Fatalf("project = %+v", project)
	}

	resp, body = e.request(t, http.MethodDelete, "/v1/projects/payments/fields/alpha", "", testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, "/v1/projects/payments/fields/alpha", "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get deleted: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodDelete, "/v1/projects/payments/fields/alpha", "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("delete missing field: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reveal after delete: %d %s", resp.StatusCode, body)
	}
	var after struct {
		Revision uint64            `json:"revision"`
		Fields   map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(body, &after); err != nil {
		t.Fatalf("decode project after delete: %v", err)
	}
	if after.Revision != 3 || len(after.Fields) != 1 || after.Fields["beta"] != "two" {
		t.Fatalf("project after delete = %+v", after)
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

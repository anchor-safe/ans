package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
)

func TestCheckValueFree(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))
	e.createProject(t, "payments")
	for field, value := range map[string]string{"a": "one-secret", "b": "two-secret"} {
		resp, raw := e.request(t, http.MethodPut, fieldPath("payments", testSecret, field), fmt.Sprintf(`{"value":%q}`, value), testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("seed %s = %d %s", field, resp.StatusCode, raw)
		}
	}

	body := `{"refs":[{"project":"payments","env":"dev","secret":"main","field":"a"},{"project":"payments","env":"dev","secret":"main","field":"b"},{"project":"payments","env":"dev","secret":"main","field":"a"}]}`
	resp, raw := e.request(t, http.MethodPost, "/v1/check", body, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("check = %d %s", resp.StatusCode, raw)
	}
	if strings.TrimSpace(string(raw)) != `{"ok":true}` {
		t.Fatalf("check body = %s", raw)
	}
	for _, forbidden := range []string{"one-secret", "two-secret", `"values"`, `"revisions"`} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("check response contains %s: %s", forbidden, raw)
		}
	}
	if !strings.Contains(e.audit.String(), `"op":"check"`) || !strings.Contains(e.audit.String(), `"decision":"allow"`) {
		t.Fatalf("missing check allow audit: %s", e.audit.String())
	}
	if strings.Contains(e.audit.String(), "one-secret") || strings.Contains(e.audit.String(), "two-secret") {
		t.Fatalf("audit leaked value: %s", e.audit.String())
	}

	resp, raw = e.request(t, http.MethodPost, "/v1/check",
		`{"refs":[{"project":"payments","env":"dev","secret":"main","field":"a"},{"project":"payments","env":"dev","secret":"main","field":"missing"}]}`, testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing check = %d %s", resp.StatusCode, raw)
	}
	var envelope struct {
		Error struct {
			Code    string         `json:"code"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode missing: %v", err)
	}
	missing, _ := envelope.Error.Details["missing"].([]any)
	if envelope.Error.Code != "not_found" || len(missing) != 1 || missing[0] != "payments/dev/main#missing" {
		t.Fatalf("missing envelope = %+v", envelope)
	}
	if strings.Contains(string(raw), "one-secret") {
		t.Fatalf("missing response leaked value: %s", raw)
	}

	resp, raw = e.request(t, http.MethodPost, "/v1/check", `{"refs":[]}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty check = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPost, "/v1/check",
		`{"refs":[{"project":"Bad","env":"dev","secret":"main","field":"a"}]}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid check = %d %s", resp.StatusCode, raw)
	}
}

func TestCheckAuthorizationAndLimit(t *testing.T) {
	e := newAuthEnv(t)
	for _, project := range []string{"payments", "billing"} {
		e.createProject(t, project)
	}
	e.putField(t, "payments", testSecret, "a", "one", testToken)
	e.putField(t, "billing", testSecret, "c", "three", testToken)
	const token = "viewer-token-0123456789"
	e.identity(t, "viewer", token, false, map[string]authz.Role{"payments": authz.RoleViewer})

	resp, raw := doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/check",
		`{"refs":[{"project":"payments","env":"dev","secret":"main","field":"a"},{"project":"billing","env":"dev","secret":"main","field":"c"}]}`, token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("mixed check = %d %s", resp.StatusCode, raw)
	}
	if strings.Contains(string(raw), "three") || !strings.Contains(string(raw), "billing/dev/main#c") {
		t.Fatalf("forbidden check body = %s", raw)
	}
	if !strings.Contains(e.audit.String(), `"op":"check"`) || !strings.Contains(e.audit.String(), `"decision":"deny"`) {
		t.Fatalf("missing deny audit: %s", e.audit.String())
	}

	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/check",
		`{"refs":[{"project":"payments","env":"dev","secret":"main","field":"a"}]}`, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowed check = %d %s", resp.StatusCode, raw)
	}

	refs := make([]string, 0, 257)
	for i := 0; i < 257; i++ {
		refs = append(refs, fmt.Sprintf(`{"project":"payments","env":"dev","secret":"main","field":"f%d"}`, i))
	}
	resp, raw = doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/check", `{"refs":[`+strings.Join(refs, ",")+`]}`, testToken)
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "too_many_refs") {
		t.Fatalf("ref limit = %d %s", resp.StatusCode, raw)
	}
}

package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type auditEventView struct {
	ID       uint64 `json:"id"`
	Op       string `json:"op"`
	Decision string `json:"decision"`
	Project  string `json:"project"`
	Caller   string `json:"caller"`
}

type auditPage struct {
	Events     []auditEventView `json:"events"`
	NextCursor *string          `json:"next_cursor"`
	Retention  map[string]any   `json:"retention"`
}

func TestAuditReadFiltersAndCursor(t *testing.T) {
	env := newAuthEnv(t)
	if resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/projects", `{"name":"payments"}`, testToken); resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", resp.StatusCode, body)
	}
	if resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/projects/payments/envs", `{"name":"dev"}`, testToken); resp.StatusCode != http.StatusCreated {
		t.Fatalf("create env: %d %s", resp.StatusCode, body)
	}
	if resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"main"}`, testToken); resp.StatusCode != http.StatusCreated {
		t.Fatalf("create secret: %d %s", resp.StatusCode, body)
	}
	if resp, body := doAuthRequest(t, env.server.URL, http.MethodPut, fieldPath("payments", "main", "password"), `{"value":"secret-value"}`, testToken); resp.StatusCode != http.StatusOK {
		t.Fatalf("put field: %d %s", resp.StatusCode, body)
	}
	if resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, fieldPath("payments", "main", "password"), "", testToken); resp.StatusCode != http.StatusOK {
		t.Fatalf("reveal: %d %s", resp.StatusCode, body)
	}

	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/audit?limit=2", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("audit page: %d %s", resp.StatusCode, body)
	}
	var page auditPage
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatalf("decode page: %v", err)
	}
	if len(page.Events) != 2 || page.Events[0].Op != "reveal" || page.Events[1].Op != "put" {
		t.Fatalf("page = %+v", page)
	}
	if page.NextCursor == nil {
		t.Fatal("expected a next cursor")
	}
	if page.Retention["max_events"] == nil || page.Retention["max_age"] == nil {
		t.Fatalf("retention = %+v", page.Retention)
	}
	if strings.Contains(string(body), "secret-value") || strings.Contains(string(body), testToken) {
		t.Fatalf("audit response leaks a value or token: %s", body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/audit?limit=2&cursor="+*page.NextCursor, "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("next page: %d %s", resp.StatusCode, body)
	}
	var older auditPage
	if err := json.Unmarshal(body, &older); err != nil {
		t.Fatalf("decode next page: %v", err)
	}
	if len(older.Events) != 2 || older.Events[0].Op != "secret_create" || older.Events[1].Op != "env_create" {
		t.Fatalf("older page = %+v", older)
	}
	if older.NextCursor == nil {
		t.Fatal("expected a cursor for the project_create page")
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/audit?limit=2&cursor="+*older.NextCursor, "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("oldest page: %d %s", resp.StatusCode, body)
	}
	var oldest auditPage
	if err := json.Unmarshal(body, &oldest); err != nil {
		t.Fatalf("decode oldest page: %v", err)
	}
	if len(oldest.Events) != 1 || oldest.Events[0].Op != "project_create" || oldest.NextCursor != nil {
		t.Fatalf("oldest page = %+v", oldest)
	}

	for query, want := range map[string]string{
		"op=reveal":          "reveal",
		"decision=allow":     "reveal",
		"project=payments":   "reveal",
		"caller=root":        "reveal",
		"request_id=nothing": "",
	} {
		resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/audit?"+query, "", testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s", query, resp.StatusCode, body)
		}
		if want == "" {
			var empty auditPage
			if err := json.Unmarshal(body, &empty); err != nil || len(empty.Events) != 0 {
				t.Fatalf("%s = %+v, %v", query, empty, err)
			}
			continue
		}
		if !strings.Contains(string(body), `"op":"`+want+`"`) {
			t.Fatalf("%s response = %s", query, body)
		}
	}
}

func TestAuditReadAuthorizationAndValidation(t *testing.T) {
	env := newAuthEnv(t)
	const viewerToken = "viewer-token-0123456789"
	const editorToken = "editor-token-0123456789"
	const adminToken = "admin-token-0123456789"
	env.identity(t, "viewer", viewerToken, false, nil)
	env.identity(t, "editor", editorToken, false, nil)
	env.identity(t, "admin", adminToken, true, nil)

	for _, tc := range []struct {
		name  string
		token string
		want  int
	}{
		{"viewer", viewerToken, http.StatusForbidden},
		{"editor", editorToken, http.StatusForbidden},
		{"admin", adminToken, http.StatusOK},
		{"root", testToken, http.StatusOK},
	} {
		resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/audit", "", tc.token)
		if resp.StatusCode != tc.want {
			t.Fatalf("%s audit: %d %s", tc.name, resp.StatusCode, body)
		}
	}
	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/audit", "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated audit: %d %s", resp.StatusCode, body)
	}
	for _, query := range []string{
		"limit=0",
		"limit=501",
		"cursor=not-base64",
		"decision=maybe",
		"from=bad",
		"from=2026-02-01T00:00:00Z&to=2026-01-01T00:00:00Z",
	} {
		resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/audit?"+query, "", testToken)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", query, resp.StatusCode, body)
		}
	}
}

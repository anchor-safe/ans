package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
)

func TestViewerScope(t *testing.T) {
	env := newAuthEnv(t)
	for _, project := range []string{"payments", "billing"} {
		resp, body := doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/projects/"+project+"/fields/a", `{"value":"one"}`, testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("seed %s: %d %s", project, resp.StatusCode, body)
		}
	}
	const token = "viewer-token-0123456789"
	env.identity(t, "viewer", token, false, map[string]authz.Role{"payments": authz.RoleViewer})

	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/projects", "", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: %d %s", resp.StatusCode, body)
	}
	var list struct {
		Projects []struct {
			Name string `json:"name"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Projects) != 1 || list.Projects[0].Name != "payments" {
		t.Fatalf("projects = %+v", list.Projects)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/projects/payments", "", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("read payments: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/projects/billing", "", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("read billing: %d %s", resp.StatusCode, body)
	}
	assertCode(t, body, "forbidden")

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/projects/payments/fields/b", `{"value":"two"}`, token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("write payments: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodDelete, "/v1/projects/payments/fields/a", "", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("delete payments: %d %s", resp.StatusCode, body)
	}
}

func TestEditorScope(t *testing.T) {
	env := newAuthEnv(t)
	const token = "editor-token-0123456789"
	env.identity(t, "editor", token, false, map[string]authz.Role{"payments": authz.RoleEditor})

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/projects/payments/fields/a", `{"value":"one"}`, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodDelete, "/v1/projects/payments/fields/a", "", token)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/projects/billing/fields/a", `{"value":"one"}`, token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("write billing: %d %s", resp.StatusCode, body)
	}
}

func TestAdminIdentityScope(t *testing.T) {
	env := newAuthEnv(t)
	const token = "admin-token-0123456789"
	env.identity(t, "admin", token, true, nil)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/projects/billing/fields/a", `{"value":"one"}`, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("write: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/identities", "", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list identities: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities", `{"name":"x"}`, token)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create identity: %d %s", resp.StatusCode, body)
	}
}

func TestNonAdminCannotManageIdentities(t *testing.T) {
	env := newAuthEnv(t)
	const token = "viewer-token-0123456789"
	env.identity(t, "viewer", token, false, map[string]authz.Role{"payments": authz.RoleViewer})

	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/identities", "", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("list identities: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities", `{"name":"x"}`, token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("create identity: %d %s", resp.StatusCode, body)
	}
}

func TestDeniedRequestsAreAudited(t *testing.T) {
	env := newAuthEnv(t)
	const token = "viewer-token-0123456789"
	identity := env.identity(t, "viewer", token, false, map[string]authz.Role{"payments": authz.RoleViewer})

	doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/projects/billing", "", token)

	found := false
	for _, line := range bytes.Split(bytes.TrimSpace(env.audit.Bytes()), []byte("\n")) {
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid audit JSON: %v", err)
		}
		if event["decision"] == "deny" && event["caller"] == "viewer" && event["caller_id"] == identity.ID {
			found = true
			if _, ok := event["value"]; ok {
				t.Fatal("audit event carries a value")
			}
		}
	}
	if !found {
		t.Fatalf("no deny event with identity attribution: %s", env.audit.String())
	}
}

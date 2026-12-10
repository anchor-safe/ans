package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
)

func (e *authEnv) createProject(t *testing.T, name string) {
	t.Helper()
	resp, body := doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/projects", `{"name":"`+name+`"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project %s: %d %s", name, resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, e.server.URL, http.MethodPost, "/v1/projects/"+name+"/envs", `{"name":"dev"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create env %s/dev: %d %s", name, resp.StatusCode, body)
	}
}

func (e *authEnv) putField(t *testing.T, project, secret, field, value, token string) {
	t.Helper()
	resp, body := doAuthRequest(t, e.server.URL, http.MethodPut, fieldPath(project, secret, field), `{"value":"`+value+`"}`, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("seed %s/%s#%s: %d %s", project, secret, field, resp.StatusCode, body)
	}
}

func TestViewerScope(t *testing.T) {
	env := newAuthEnv(t)
	for _, project := range []string{"payments", "billing"} {
		env.createProject(t, project)
		env.putField(t, project, testSecret, "a", "one", testToken)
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

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, fieldPath("payments", testSecret, "b"), `{"value":"two"}`, token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("write payments: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodDelete, fieldPath("payments", testSecret, "a"), "", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("delete payments: %d %s", resp.StatusCode, body)
	}
}

func TestEditorScope(t *testing.T) {
	env := newAuthEnv(t)
	for _, project := range []string{"payments", "billing"} {
		env.createProject(t, project)
	}
	const token = "editor-token-0123456789"
	env.identity(t, "editor", token, false, map[string]authz.Role{"payments": authz.RoleEditor})

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPut, fieldPath("payments", testSecret, "a"), `{"value":"one"}`, token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodDelete, fieldPath("payments", testSecret, "a"), "", token)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, fieldPath("billing", testSecret, "a"), `{"value":"one"}`, token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("write billing: %d %s", resp.StatusCode, body)
	}
}

func TestListProjectsFiltersEnvironmentScope(t *testing.T) {
	env := newAuthEnv(t)
	env.createProject(t, "payments")

	if resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/projects/payments/envs", `{"name":"prod"}`, testToken); resp.StatusCode != http.StatusCreated {
		t.Fatalf("create prod env: %d %s", resp.StatusCode, body)
	}
	if resp, body := doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/projects/payments/envs/prod/secrets/main/fields/value", `{"value":"prod-value"}`, testToken); resp.StatusCode != http.StatusOK {
		t.Fatalf("seed prod: %d %s", resp.StatusCode, body)
	}

	const token = "env-viewer-token-0123456789"
	env.identity(t, "env-viewer", token, false, map[string]authz.Role{"payments/dev": authz.RoleViewer})

	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/projects", "", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: %d %s", resp.StatusCode, body)
	}
	var list struct {
		Projects []struct {
			Name string `json:"name"`
			Envs []struct {
				Name        string `json:"name"`
				SecretCount int    `json:"secret_count"`
			} `json:"envs"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Projects) != 1 || list.Projects[0].Name != "payments" {
		t.Fatalf("projects = %+v", list.Projects)
	}
	if len(list.Projects[0].Envs) != 1 || list.Projects[0].Envs[0].Name != "dev" {
		t.Fatalf("env-scoped list leaked environments: %+v", list.Projects[0].Envs)
	}
}

func TestSecretScopeFiltering(t *testing.T) {
	env := newAuthEnv(t)
	env.createProject(t, "payments")
	env.putField(t, "payments", "public", "value", "public-value", testToken)
	env.putField(t, "payments", "private", "value", "private-value", testToken)

	const token = "secret-viewer-token-0123456789"
	env.identity(t, "secret-viewer", token, false, map[string]authz.Role{
		"payments/dev/private": authz.RoleViewer,
	})

	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/projects", "", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: %d %s", resp.StatusCode, body)
	}
	var list struct {
		Projects []struct {
			Name        string `json:"name"`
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
	if len(list.Projects) != 1 || list.Projects[0].SecretCount != 1 {
		t.Fatalf("projects = %+v", list.Projects)
	}
	if len(list.Projects[0].Envs) != 1 || list.Projects[0].Envs[0].Name != "dev" || list.Projects[0].Envs[0].SecretCount != 1 {
		t.Fatalf("project envs = %+v", list.Projects[0].Envs)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/projects/payments", "", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("project: %d %s", resp.StatusCode, body)
	}
	var project struct {
		Envs map[string]struct {
			Secrets map[string]json.RawMessage `json:"secrets"`
		} `json:"envs"`
	}
	if err := json.Unmarshal(body, &project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	secrets := project.Envs["dev"].Secrets
	if len(secrets) != 1 || secrets["private"] == nil || secrets["public"] != nil {
		t.Fatalf("visible secrets = %v", secrets)
	}
	if strings.Contains(string(body), "private-value") || strings.Contains(string(body), "public-value") {
		t.Fatalf("project metadata leaks values: %s", body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, secretPath("payments", "private"), "", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reveal private: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, secretPath("payments", "public"), "", token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reveal public: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, fieldPath("payments", "private", "value"), `{"value":"x"}`, token)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("write private: %d %s", resp.StatusCode, body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", token)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"payments/dev/private":"viewer"`) {
		t.Fatalf("me = %s", body)
	}
}

func TestAdminIdentityScope(t *testing.T) {
	env := newAuthEnv(t)
	const token = "admin-token-0123456789"
	env.identity(t, "admin", token, true, nil)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/projects", `{"name":"billing"}`, token)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/projects/billing/envs", `{"name":"dev"}`, token)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create env: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, fieldPath("billing", testSecret, "a"), `{"value":"one"}`, token)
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

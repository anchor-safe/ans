package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
)

func TestEndpointRoleMatrix(t *testing.T) {
	env := newAuthEnv(t)
	for _, project := range []string{"payments", "billing"} {
		env.createProject(t, project)
	}
	env.putField(t, "payments", testSecret, "a", "one", testToken)
	env.putField(t, "payments", testSecret, "del", "two", testToken)
	env.putField(t, "billing", testSecret, "a", "three", testToken)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"other"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create sibling secret: %d %s", resp.StatusCode, body)
	}
	env.putField(t, "payments", "other", "a", "four", testToken)

	defaultViewerToken := createIdentityToken(t, env, `{"name":"default-viewer","default_viewer":true}`)
	defaultEditorToken := createIdentityToken(t, env,
		`{"name":"default-editor","default_viewer":true,"bindings":{"payments":"editor"}}`)
	defaultSecretEditorToken := createIdentityToken(t, env,
		`{"name":"default-secret-editor","default_viewer":true,"bindings":{"payments/dev/main":"editor"}}`)

	const viewerToken = "viewer-token-0123456789"
	const editorToken = "editor-token-0123456789"
	const secretViewerToken = "secret-viewer-token-0123456789"
	const adminToken = "admin-token-0123456789"
	env.identity(t, "viewer", viewerToken, false, map[string]authz.Role{"payments": authz.RoleViewer})
	env.identity(t, "editor", editorToken, false, map[string]authz.Role{"payments": authz.RoleEditor})
	env.identity(t, "secret-viewer", secretViewerToken, false, map[string]authz.Role{"payments/dev/main": authz.RoleViewer})
	env.identity(t, "admin", adminToken, true, nil)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		token  string
		want   int
	}{
		{"no token list", http.MethodGet, "/v1/projects", "", "", http.StatusUnauthorized},
		{"unknown token list", http.MethodGet, "/v1/projects", "", "unknown-token-0123456789", http.StatusUnauthorized},
		{"viewer list", http.MethodGet, "/v1/projects", "", viewerToken, http.StatusOK},
		{"editor list", http.MethodGet, "/v1/projects", "", editorToken, http.StatusOK},
		{"secret viewer list", http.MethodGet, "/v1/projects", "", secretViewerToken, http.StatusOK},
		{"admin list", http.MethodGet, "/v1/projects", "", adminToken, http.StatusOK},
		{"root list", http.MethodGet, "/v1/projects", "", testToken, http.StatusOK},
		{"viewer project", http.MethodGet, "/v1/projects/payments", "", viewerToken, http.StatusOK},
		{"viewer foreign project", http.MethodGet, "/v1/projects/billing", "", viewerToken, http.StatusForbidden},
		{"viewer read field", http.MethodGet, fieldPath("payments", testSecret, "a"), "", viewerToken, http.StatusOK},
		{"viewer reveal secret", http.MethodGet, secretPath("payments", testSecret), "", viewerToken, http.StatusOK},
		{"viewer write field", http.MethodPut, fieldPath("payments", testSecret, "x"), `{"value":"x"}`, viewerToken, http.StatusForbidden},
		{"viewer delete field", http.MethodDelete, fieldPath("payments", testSecret, "del"), "", viewerToken, http.StatusForbidden},
		{"editor write field", http.MethodPut, fieldPath("payments", testSecret, "x"), `{"value":"x"}`, editorToken, http.StatusOK},
		{"editor delete field", http.MethodDelete, fieldPath("payments", testSecret, "del"), "", editorToken, http.StatusNoContent},
		{"secret viewer own", http.MethodGet, secretPath("payments", testSecret), "", secretViewerToken, http.StatusOK},
		{"secret viewer sibling", http.MethodGet, secretPath("payments", "other"), "", secretViewerToken, http.StatusForbidden},
		{"secret viewer project", http.MethodGet, "/v1/projects/payments", "", secretViewerToken, http.StatusOK},
		{"secret viewer write", http.MethodPut, fieldPath("payments", testSecret, "x"), `{"value":"x"}`, secretViewerToken, http.StatusForbidden},
		{"default viewer list", http.MethodGet, "/v1/projects", "", defaultViewerToken, http.StatusOK},
		{"default viewer foreign project", http.MethodGet, "/v1/projects/billing", "", defaultViewerToken, http.StatusOK},
		{"default viewer reveal foreign", http.MethodGet, secretPath("billing", testSecret), "", defaultViewerToken, http.StatusOK},
		{"default viewer write foreign", http.MethodPut, fieldPath("billing", testSecret, "dv"), `{"value":"x"}`, defaultViewerToken, http.StatusForbidden},
		{"default viewer create secret", http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"dv-blocked"}`, defaultViewerToken, http.StatusForbidden},
		{"default viewer identities", http.MethodGet, "/v1/identities", "", defaultViewerToken, http.StatusForbidden},
		{"default viewer resolve foreign", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"billing","env":"dev","secret":"main","field":"a"}]}`, defaultViewerToken, http.StatusOK},
		{"default editor write own", http.MethodPut, fieldPath("payments", testSecret, "dvedit"), `{"value":"x"}`, defaultEditorToken, http.StatusOK},
		{"default editor write foreign", http.MethodPut, fieldPath("billing", testSecret, "dvedit"), `{"value":"x"}`, defaultEditorToken, http.StatusForbidden},
		{"default editor create secret", http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"dv-settings"}`, defaultEditorToken, http.StatusCreated},
		{"default secret editor write own", http.MethodPut, fieldPath("payments", testSecret, "dvsecret"), `{"value":"x"}`, defaultSecretEditorToken, http.StatusOK},
		{"default secret editor write sibling", http.MethodPut, fieldPath("payments", "other", "a"), `{"value":"x"}`, defaultSecretEditorToken, http.StatusForbidden},
		{"default secret editor reveal sibling", http.MethodGet, secretPath("payments", "other"), "", defaultSecretEditorToken, http.StatusOK},
		{"viewer create project", http.MethodPost, "/v1/projects", `{"name":"viewer-project"}`, viewerToken, http.StatusForbidden},
		{"editor create project", http.MethodPost, "/v1/projects", `{"name":"editor-project"}`, editorToken, http.StatusForbidden},
		{"admin create project", http.MethodPost, "/v1/projects", `{"name":"admin-project"}`, adminToken, http.StatusCreated},
		{"root create project", http.MethodPost, "/v1/projects", `{"name":"root-project"}`, testToken, http.StatusCreated},
		{"viewer create secret", http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"blocked"}`, viewerToken, http.StatusForbidden},
		{"editor create secret", http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"settings"}`, editorToken, http.StatusCreated},
		{"viewer put secret", http.MethodPut, secretPath("payments", "settings"), `{"if_revision":1,"fields":{"a":"b"}}`, viewerToken, http.StatusForbidden},
		{"editor put secret", http.MethodPut, secretPath("payments", "settings"), `{"if_revision":1,"fields":{"a":"b"}}`, editorToken, http.StatusOK},
		{"viewer delete secret", http.MethodDelete, secretPath("payments", "settings"), "", viewerToken, http.StatusForbidden},
		{"editor delete secret", http.MethodDelete, secretPath("payments", "settings"), "", editorToken, http.StatusNoContent},
		{"viewer delete project", http.MethodDelete, "/v1/projects/admin-project", "", viewerToken, http.StatusForbidden},
		{"admin delete project", http.MethodDelete, "/v1/projects/admin-project", "", adminToken, http.StatusNoContent},
		{"viewer resolve bound", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"payments","env":"dev","secret":"main","field":"a"}]}`, viewerToken, http.StatusOK},
		{"viewer resolve foreign", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"billing","env":"dev","secret":"main","field":"a"}]}`, viewerToken, http.StatusForbidden},
		{"secret viewer resolve own", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"payments","env":"dev","secret":"main","field":"a"}]}`, secretViewerToken, http.StatusOK},
		{"secret viewer resolve sibling", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"payments","env":"dev","secret":"other","field":"a"}]}`, secretViewerToken, http.StatusForbidden},
		{"viewer identities", http.MethodGet, "/v1/identities", "", viewerToken, http.StatusForbidden},
		{"admin identities", http.MethodGet, "/v1/identities", "", adminToken, http.StatusOK},
		{"admin create identity", http.MethodPost, "/v1/identities", `{"name":"new-admin"}`, adminToken, http.StatusCreated},
		{"root create identity", http.MethodPost, "/v1/identities", `{"name":"new-root-made"}`, testToken, http.StatusCreated},
		{"viewer me", http.MethodGet, "/v1/me", "", viewerToken, http.StatusOK},
		{"no token me", http.MethodGet, "/v1/me", "", "", http.StatusUnauthorized},
		{"viewer cluster", http.MethodGet, "/v1/cluster", "", viewerToken, http.StatusOK},
		{"admin cluster", http.MethodGet, "/v1/cluster", "", adminToken, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := doAuthRequest(t, env.server.URL, tc.method, tc.path, tc.body, tc.token)
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d, body = %s", resp.StatusCode, tc.want, body)
			}
		})
	}
}

func createIdentityToken(t *testing.T, env *authEnv, body string) string {
	t.Helper()
	resp, raw := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities", body, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create identity: %d %s", resp.StatusCode, raw)
	}
	var created identityResponse
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatalf("decode identity: %v", err)
	}
	if created.Token == "" {
		t.Fatal("created identity has no token")
	}
	return created.Token
}

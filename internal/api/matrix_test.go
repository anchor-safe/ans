package api_test

import (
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

	const viewerToken = "viewer-token-0123456789"
	const editorToken = "editor-token-0123456789"
	const secretViewerToken = "secret-viewer-token-0123456789"
	const adminToken = "admin-token-0123456789"
	env.identity(t, "viewer", viewerToken, false, map[string]authz.Role{"payments": authz.RoleViewer})
	env.identity(t, "editor", editorToken, false, map[string]authz.Role{"payments": authz.RoleEditor})
	env.identity(t, "secret-viewer", secretViewerToken, false, map[string]authz.Role{"payments/main": authz.RoleViewer})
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
		{"viewer create project", http.MethodPost, "/v1/projects", `{"name":"viewer-project"}`, viewerToken, http.StatusForbidden},
		{"editor create project", http.MethodPost, "/v1/projects", `{"name":"editor-project"}`, editorToken, http.StatusForbidden},
		{"admin create project", http.MethodPost, "/v1/projects", `{"name":"admin-project"}`, adminToken, http.StatusCreated},
		{"root create project", http.MethodPost, "/v1/projects", `{"name":"root-project"}`, testToken, http.StatusCreated},
		{"viewer create secret", http.MethodPost, "/v1/projects/payments/secrets", `{"name":"blocked"}`, viewerToken, http.StatusForbidden},
		{"editor create secret", http.MethodPost, "/v1/projects/payments/secrets", `{"name":"settings"}`, editorToken, http.StatusCreated},
		{"viewer put secret", http.MethodPut, secretPath("payments", "settings"), `{"if_revision":1,"fields":{"a":"b"}}`, viewerToken, http.StatusForbidden},
		{"editor put secret", http.MethodPut, secretPath("payments", "settings"), `{"if_revision":1,"fields":{"a":"b"}}`, editorToken, http.StatusOK},
		{"viewer delete secret", http.MethodDelete, secretPath("payments", "settings"), "", viewerToken, http.StatusForbidden},
		{"editor delete secret", http.MethodDelete, secretPath("payments", "settings"), "", editorToken, http.StatusNoContent},
		{"viewer delete project", http.MethodDelete, "/v1/projects/admin-project", "", viewerToken, http.StatusForbidden},
		{"admin delete project", http.MethodDelete, "/v1/projects/admin-project", "", adminToken, http.StatusNoContent},
		{"viewer resolve bound", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"payments","secret":"main","field":"a"}]}`, viewerToken, http.StatusOK},
		{"viewer resolve foreign", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"billing","secret":"main","field":"a"}]}`, viewerToken, http.StatusForbidden},
		{"secret viewer resolve own", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"payments","secret":"main","field":"a"}]}`, secretViewerToken, http.StatusOK},
		{"secret viewer resolve sibling", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"payments","secret":"other","field":"a"}]}`, secretViewerToken, http.StatusForbidden},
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

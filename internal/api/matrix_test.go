package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
)

func TestEndpointRoleMatrix(t *testing.T) {
	env := newAuthEnv(t)
	// Seed two projects with the root token.
	for _, ref := range []string{"payments/a", "payments/del", "billing/a"} {
		parts := strings.SplitN(ref, "/", 2)
		path := "/v1/projects/" + parts[0] + "/fields/" + parts[1]
		resp, body := doAuthRequest(t, env.server.URL, http.MethodPut, path, `{"value":"one"}`, testToken)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("seed %s: %d %s", ref, resp.StatusCode, body)
		}
	}
	const viewerToken = "viewer-token-0123456789"
	const editorToken = "editor-token-0123456789"
	const adminToken = "admin-token-0123456789"
	bindings := map[string]authz.Role{"payments": authz.RoleViewer}
	env.identity(t, "viewer", viewerToken, false, bindings)
	env.identity(t, "editor", editorToken, false, map[string]authz.Role{"payments": authz.RoleEditor})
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
		{"admin list", http.MethodGet, "/v1/projects", "", adminToken, http.StatusOK},
		{"root list", http.MethodGet, "/v1/projects", "", testToken, http.StatusOK},
		{"viewer read bound", http.MethodGet, "/v1/projects/payments/fields/a", "", viewerToken, http.StatusOK},
		{"viewer read foreign", http.MethodGet, "/v1/projects/billing", "", viewerToken, http.StatusForbidden},
		{"viewer write", http.MethodPut, "/v1/projects/payments/fields/x", `{"value":"x"}`, viewerToken, http.StatusForbidden},
		{"editor write", http.MethodPut, "/v1/projects/payments/fields/x", `{"value":"x"}`, editorToken, http.StatusOK},
		{"viewer delete", http.MethodDelete, "/v1/projects/payments/fields/del", "", viewerToken, http.StatusForbidden},
		{"editor delete", http.MethodDelete, "/v1/projects/payments/fields/del", "", editorToken, http.StatusNoContent},
		{"viewer resolve bound", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"payments","field":"a"}]}`, viewerToken, http.StatusOK},
		{"viewer resolve foreign", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"billing","field":"a"}]}`, viewerToken, http.StatusForbidden},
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

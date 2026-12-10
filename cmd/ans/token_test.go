package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func tokenServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/identities":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":         "id-1",
				"name":       body["name"],
				"admin":      false,
				"bindings":   map[string]string{"payments": "viewer"},
				"created_at": "2026-01-01T00:00:00Z",
				"token":      "ans_secret_token",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/identities":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"identities": []map[string]any{
					{"id": "id-1", "name": "alice", "admin": false, "bindings": map[string]string{"payments": "viewer", "payments/dev": "viewer", "payments/dev/database": "editor"}},
					{"id": "id-2", "name": "root2", "admin": true, "bindings": map[string]string{}},
				},
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/identities/id-1":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestTokenCreate(t *testing.T) {
	srv := tokenServer(t)
	out, errOut, err := execute(t, []string{"--backend", srv.URL, "--token", "admin-token", "token", "create",
		"--name", "alice", "--project", "payments:viewer", "--env", "payments/dev:viewer", "--secret", "payments/dev/database:editor"}, "")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out, "id: id-1") || !strings.Contains(out, "token: ans_secret_token") {
		t.Fatalf("output = %q", out)
	}
	if !strings.Contains(errOut, "will not be shown again") {
		t.Fatalf("stderr = %q", errOut)
	}
}

func TestTokenCreateRejectsBadBinding(t *testing.T) {
	srv := tokenServer(t)
	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "admin-token", "token", "create",
		"--name", "alice", "--project", "payments:owner"}, ""); err == nil {
		t.Fatal("expected an error for an invalid role")
	}
	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "admin-token", "token", "create",
		"--project", "payments:viewer"}, ""); err == nil {
		t.Fatal("expected an error for a missing name")
	}
	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "admin-token", "token", "create",
		"--name", "alice", "--secret", "payments/dev/db/extra:viewer"}, ""); err == nil {
		t.Fatal("expected an error for an invalid secret scope")
	}
}

func TestTokenList(t *testing.T) {
	srv := tokenServer(t)
	out, _, err := execute(t, []string{"--backend", srv.URL, "--token", "admin-token", "token", "list"}, "")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out, "id-1\talice\tfalse\tpayments/dev/database:editor,payments/dev:viewer,payments:viewer") {
		t.Fatalf("output = %q", out)
	}
	if !strings.Contains(out, "id-2\troot2\ttrue\t") {
		t.Fatalf("output = %q", out)
	}
}

func TestTokenRevoke(t *testing.T) {
	srv := tokenServer(t)
	out, _, err := execute(t, []string{"--backend", srv.URL, "--token", "admin-token", "token", "revoke", "id-1"}, "")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if strings.TrimSpace(out) != "revoked" {
		t.Fatalf("output = %q", out)
	}
}

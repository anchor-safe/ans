package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func cliServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "payments", "revision": 1})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/projects/payments":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/payments/secrets":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "secret": "main", "revision": 1, "project_revision": 2})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/projects/payments/secrets/main":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/v1/projects/payments/secrets/main/fields/db-password":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["value"] != "s3cr3t" {
				t.Errorf("value body = %v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"project_revision": 2, "secret_revision": 1})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments/secrets/main/fields/db-password":
			_ = json.NewEncoder(w).Encode(map[string]any{"value": "s3cr3t", "revision": 1})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/projects/payments/secrets/main/fields/db-password":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"project": "payments", "revision": 2,
				"secrets": map[string]any{"main": map[string]any{"revision": 1, "fields": []string{"a", "b"}}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCLISecretReferences(t *testing.T) {
	srv := cliServer(t)
	base := []string{"--backend", srv.URL, "--token", "token"}

	out, _, err := execute(t, append(base, "set", "payments/main#db-password", "--value", "s3cr3t"), "")
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if !strings.Contains(out, "secret 1") {
		t.Fatalf("set output = %q", out)
	}
	out, _, err = execute(t, append(base, "get", "payments/main#db-password"), "")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if out != "s3cr3t" {
		t.Fatalf("get output = %q", out)
	}
	out, _, err = execute(t, append(base, "delete", "payments/main#db-password"), "")
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if strings.TrimSpace(out) != "deleted" {
		t.Fatalf("delete output = %q", out)
	}
}

func TestCLIProjectAndSecretCommands(t *testing.T) {
	srv := cliServer(t)
	base := []string{"--backend", srv.URL, "--token", "token"}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"project", "create", "payments"}, "created payments"},
		{[]string{"secret", "create", "payments/main"}, "created payments/main"},
		{[]string{"secret", "delete", "payments/main"}, "deleted payments/main"},
		{[]string{"project", "delete", "payments"}, "deleted payments"},
	} {
		out, _, err := execute(t, append(base, tc.args...), "")
		if err != nil {
			t.Fatalf("%v: %v", tc.args, err)
		}
		if !strings.Contains(out, tc.want) {
			t.Fatalf("%v output = %q", tc.args, out)
		}
	}

	out, _, err := execute(t, append(base, "secrets", "payments"), "")
	if err != nil {
		t.Fatalf("secrets: %v", err)
	}
	if !strings.Contains(out, "main\t2\t1") {
		t.Fatalf("secrets output = %q", out)
	}
	out, _, err = execute(t, append(base, "fields", "payments/main"), "")
	if err != nil {
		t.Fatalf("fields: %v", err)
	}
	if out != "a\nb\n" {
		t.Fatalf("fields output = %q", out)
	}
}

func TestCLIRejectsOldReference(t *testing.T) {
	srv := cliServer(t)
	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "token", "set", "payments#db-password", "--value", "x"}, ""); err == nil {
		t.Fatal("expected an error for the old reference form")
	}
	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "token", "get", "payments"}, ""); err == nil {
		t.Fatal("expected an error for a missing field")
	}
}

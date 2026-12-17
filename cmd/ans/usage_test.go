package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUsageRegisterCommand(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/usages" || r.Method != http.MethodPost {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		bodies = append(bodies, body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	base := []string{"--backend", srv.URL, "--token", "test-token"}

	out, _, err := execute(t, append(base,
		"usage", "register",
		"--kind", "ansible", "--name", "db-prod", "--namespace", "prod",
		"--project", "infra", "--repo", "infra/ansible", "--path", "playbooks/db.yml",
		"--revision", "main", "--owner", "dba-team",
		"payments/dev/database#password",
	), "")
	if err != nil || out != "registered ansible db-prod\n" {
		t.Fatalf("register out=%q err=%v", out, err)
	}
	if len(bodies) != 1 {
		t.Fatalf("bodies = %+v", bodies)
	}
	body := bodies[0]
	if body["kind"] != "ansible" || body["name"] != "db-prod" || body["namespace"] != "prod" ||
		body["source_repo"] != "infra/ansible" || body["source_path"] != "playbooks/db.yml" ||
		body["source_revision"] != "main" || body["owner"] != "dba-team" || body["project"] != "infra" {
		t.Fatalf("body = %+v", body)
	}
	refs, _ := body["refs"].([]any)
	if len(refs) != 1 || refs[0] != "payments/dev/database#password" {
		t.Fatalf("refs = %+v", body["refs"])
	}

	out, _, err = execute(t, append(base,
		"usage", "register", "--kind", "ansible", "--name", "db-prod", "--namespace", "prod",
		"--repo", "infra/ansible", "--path", "playbooks/db.yml", "--clear",
	), "")
	if err != nil || out != "cleared ansible db-prod\n" {
		t.Fatalf("clear out=%q err=%v", out, err)
	}
	body = bodies[1]
	refs, _ = body["refs"].([]any)
	if len(refs) != 0 {
		t.Fatalf("clear refs = %+v", body["refs"])
	}
}

func TestUsageRegisterErrors(t *testing.T) {
	status := http.StatusBadRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "invalid_reference", "message": "bad usage"}})
	}))
	defer srv.Close()
	base := []string{"--backend", srv.URL, "--token", "test-token"}

	_, _, err := execute(t, append(base, "usage", "register", "--kind", "ansible", "--name", "db", "bad-ref"), "")
	var usage usageError
	if !errors.As(err, &usage) {
		t.Fatalf("invalid ref error = %v, want usageError", err)
	}
	_, _, err = execute(t, append(base, "usage", "register", "--kind", "ansible", "--name", "db", "--clear", "payments/dev/main#a"), "")
	if !errors.As(err, &usage) {
		t.Fatalf("clear with refs error = %v, want usageError", err)
	}
	_, _, err = execute(t, append(base, "usage", "register", "--kind", "ansible", "--name", "db"), "")
	if !errors.As(err, &usage) {
		t.Fatalf("missing refs error = %v, want usageError", err)
	}
	_, _, err = execute(t, append(base, "usage", "register", "--kind", "ansible", "payments/dev/main#a"), "")
	if !errors.As(err, &usage) {
		t.Fatalf("missing name error = %v, want usageError", err)
	}
	_, _, err = execute(t, append(base, "usage", "register", "--kind", "ansible", "--name", "db", "payments/dev/main#a"), "")
	if !errors.As(err, &usage) {
		t.Fatalf("server 400 error = %v, want usageError", err)
	}
}

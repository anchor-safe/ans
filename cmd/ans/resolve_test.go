package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/resolve"
)

func stubBackend(t *testing.T, values map[string]string, status int, missing []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/resolve" {
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization = %q", got)
		}
		if status != 0 && status != http.StatusOK {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"error": map[string]any{"code": "not_found", "details": map[string]any{"missing": missing}},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"revisions": map[string]uint64{"payments": 1},
			"values":    values,
		})
	}))
}

func execute(t *testing.T, args []string, stdin string) (string, string, error) {
	t.Helper()
	cmd := newRootCommand()
	cmd.SetArgs(args)
	cmd.SetIn(strings.NewReader(stdin))
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	err := cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestResolveCommandEndToEnd(t *testing.T) {
	srv := stubBackend(t, map[string]string{"payments/dev/main#db-password": "s3cr3t"}, http.StatusOK, nil)
	defer srv.Close()

	out, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "resolve"},
		"data:\n  password: ans:payments/dev/main#db-password\n")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if out != "data:\n  password: s3cr3t\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestResolveCommandFailureEmitsNothing(t *testing.T) {
	srv := stubBackend(t, nil, http.StatusNotFound, []string{"payments/dev/main#missing"})
	defer srv.Close()

	out, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "resolve"},
		"data:\n  a: ans:payments/dev/main#missing\n")
	if err == nil {
		t.Fatal("expected an error")
	}
	if out != "" {
		t.Fatalf("stdout must be empty on failure, got %q", out)
	}
	var typed *resolve.Error
	if !errors.As(err, &typed) || typed.Code != resolve.CodeReferenceNotFound {
		t.Fatalf("got %v", err)
	}
	if len(typed.Missing) != 1 || typed.Missing[0] != "payments/dev/main#missing" {
		t.Fatalf("missing = %v", typed.Missing)
	}
}

func TestResolveCommandRejectsUnauthenticated(t *testing.T) {
	srv := stubBackend(t, nil, http.StatusUnauthorized, nil)
	defer srv.Close()

	out, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "resolve"},
		"data:\n  a: ans:payments/dev/main#f\n")
	if err == nil || out != "" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	var typed *resolve.Error
	if !errors.As(err, &typed) || typed.Code != resolve.CodeUnauthenticated {
		t.Fatalf("got %v", err)
	}
}

func TestResolveCommandSendsEnvironment(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Refs []struct {
				Project string `json:"project"`
				Env     string `json:"env"`
				Secret  string `json:"secret"`
				Field   string `json:"field"`
			} `json:"refs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(body.Refs) != 1 || body.Refs[0].Env != "dev" {
			t.Errorf("refs = %+v", body.Refs)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"values": map[string]string{"payments/dev/main#password": "s3cr3t"}})
	}))
	defer srv.Close()

	_, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "resolve"},
		"data:\n  password: ans:payments/dev/main#password\n")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
}

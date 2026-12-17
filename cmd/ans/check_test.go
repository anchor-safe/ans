package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anchor-safe/ans/internal/client"
)

func TestCheckCommandArgsAndStdin(t *testing.T) {
	var seen []map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/check" {
			t.Errorf("path = %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body struct {
			Refs []map[string]string `json:"refs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
		}
		seen = append(seen, body.Refs...)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer srv.Close()
	base := []string{"--backend", srv.URL, "--token", "test-token"}

	out, _, err := execute(t, append(base, "check", "payments/dev/main#a"), "")
	if err != nil || out != "ok\n" {
		t.Fatalf("args check out=%q err=%v", out, err)
	}
	if len(seen) != 1 || seen[0]["field"] != "a" {
		t.Fatalf("seen = %+v", seen)
	}

	seen = nil
	out, _, err = execute(t, append(base, "check"), "data:\n  a: ans:payments/dev/main#a\n  b: ans:payments/dev/main#b\n")
	if err != nil || out != "ok\n" {
		t.Fatalf("stdin check out=%q err=%v", out, err)
	}
	if len(seen) != 2 || seen[0]["field"] != "a" || seen[1]["field"] != "b" {
		t.Fatalf("stdin refs = %+v", seen)
	}
}

func TestCheckCommandErrors(t *testing.T) {
	status := http.StatusNotFound
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found", "details": map[string]any{"missing": []string{"payments/dev/main#a"}}}})
	}))
	defer srv.Close()
	base := []string{"--backend", srv.URL, "--token", "test-token"}

	out, _, err := execute(t, append(base, "check", "payments/dev/main#a"), "")
	if err == nil || out != "" {
		t.Fatalf("missing out=%q err=%v", out, err)
	}
	var apiErr *client.Error
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		t.Fatalf("missing error = %v", err)
	}

	status = http.StatusForbidden
	out, _, err = execute(t, append(base, "check", "payments/dev/main#a"), "")
	if err == nil || out != "" {
		t.Fatalf("forbidden out=%q err=%v", out, err)
	}
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden {
		t.Fatalf("forbidden error = %v", err)
	}

	status = http.StatusBadRequest
	_, _, err = execute(t, append(base, "check", "payments/dev/main#a"), "")
	var usage usageError
	if !errors.As(err, &usage) {
		t.Fatalf("bad request error = %v, want usageError", err)
	}

	out, _, err = execute(t, append(base, "check", "bad-ref"), "")
	if err == nil || out != "" {
		t.Fatalf("invalid arg out=%q err=%v", out, err)
	}
	var usageArg usageError
	if !errors.As(err, &usageArg) {
		t.Fatalf("invalid arg error = %v, want usageError", err)
	}
}

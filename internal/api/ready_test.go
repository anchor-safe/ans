package api_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

// TestKeySurvivesBackendRestart proves AC-008 for the whole stack: a backend
// restarted against the same key file and data directory still reads data.
func TestKeySurvivesBackendRestart(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(t.TempDir(), "keys", "master.key")

	first := newEnv(t, dir, keyPath)
	resp, body := first.request(t, http.MethodPut, "/v1/projects/payments/fields/db-password", `{"value":"s3cr3t-value"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT: %d %s", resp.StatusCode, body)
	}
	if err := first.store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	first.server.Close()

	st, err := bbolt.Open(dir)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	keys, err := crypto.LoadOrCreate(keyPath)
	if err != nil {
		t.Fatalf("reload key: %v", err)
	}
	second := newEnvWith(t, st, keys)

	resp, body = second.request(t, http.MethodGet, "/v1/projects/payments/fields/db-password", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET after restart: %d %s", resp.StatusCode, body)
	}
	var got struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Value != "s3cr3t-value" {
		t.Fatalf("value after restart = %q", got.Value)
	}

	resp, _ = second.request(t, http.MethodGet, "/readyz", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("readyz after restart = %d", resp.StatusCode)
	}
}

// TestReadyIsUnauthenticatedAndValueFree proves that health endpoints expose no
// configuration and need no token.
func TestReadyIsUnauthenticatedAndValueFree(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(t.TempDir(), "keys", "master.key")
	e := newEnv(t, dir, keyPath)

	resp, body := e.request(t, http.MethodGet, "/readyz", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("readyz = %d", resp.StatusCode)
	}
	for _, forbidden := range []string{keyPath, dir, testToken} {
		if strings.Contains(string(body), forbidden) {
			t.Fatalf("readyz body exposes %q: %s", forbidden, body)
		}
	}
}

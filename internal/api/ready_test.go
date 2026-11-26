package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/bbolt"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

// TestKeySurvivesBackendRestart proves AC-008 for the whole stack: a backend
// restarted against the same key file and data directory still reads data.
func TestKeySurvivesBackendRestart(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(t.TempDir(), "keys", "master.key")

	first := newEnv(t, dir, keyPath)
	first.createProject(t, "payments")
	resp, body := first.request(t, http.MethodPut, fieldPath("payments", testSecret, "db-password"), `{"value":"s3cr3t-value"}`, testToken)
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

	resp, body = second.request(t, http.MethodGet, fieldPath("payments", testSecret, "db-password"), "", testToken)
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

type readyStore struct {
	store.Store
	err error
}

func (s readyStore) StoreID(context.Context) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	return "store-1", nil
}

func TestReadyReportsRaftStates(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		reason string
	}{
		{"bootstrapping", store.ErrNotInitialized, "raft_bootstrapping"},
		{"unavailable", store.ErrUnavailable, "raft_unavailable"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
			if err != nil {
				t.Fatalf("create key: %v", err)
			}
			server, err := api.New(api.Options{
				Store: readyStore{Store: storetest.NewMemory(), err: tt.err},
				Keys:  keys,
				Token: testToken,
			})
			if err != nil {
				t.Fatalf("api.New: %v", err)
			}
			hs := httptest.NewServer(server)
			defer hs.Close()

			resp, err := http.Get(hs.URL + "/readyz")
			if err != nil {
				t.Fatalf("GET readyz: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusServiceUnavailable {
				t.Fatalf("status = %d", resp.StatusCode)
			}
			var body struct {
				Reason string `json:"reason"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if body.Reason != tt.reason {
				t.Fatalf("reason = %q, want %q", body.Reason, tt.reason)
			}
		})
	}
}

package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/config"
	"github.com/anchor-safe/ans/internal/crypto"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestFetchAnchorageKeysetWritesKeyFile(t *testing.T) {
	keyset, err := crypto.GenerateKeyset()
	if err != nil {
		t.Fatalf("GenerateKeyset: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/anchorage/keyset" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer anchorage-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Ans-Anchorage-Version", "3")
		_, _ = w.Write(keyset)
	}))
	defer srv.Close()

	keyFile := filepath.Join(t.TempDir(), "keys", "master.key")
	cfg := config.Config{KeyFile: keyFile, KeySource: "anchorage", AnchorageURL: srv.URL, AnchorageToken: "anchorage-token"}
	if err := fetchAnchorageKeyset(context.Background(), cfg, testLogger()); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	raw, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatalf("read key: %v", err)
	}
	if string(raw) != string(keyset) {
		t.Fatal("fetched keyset differs")
	}
	info, err := os.Stat(keyFile)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("mode = %04o", mode)
	}
}

func TestFetchAnchorageKeysetRetriesWhileMoored(t *testing.T) {
	keyset, err := crypto.GenerateKeyset()
	if err != nil {
		t.Fatalf("GenerateKeyset: %v", err)
	}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusConflict)
			return
		}
		_, _ = w.Write(keyset)
	}))
	defer srv.Close()
	old := anchorageRetryInterval
	anchorageRetryInterval = 10 * time.Millisecond
	defer func() { anchorageRetryInterval = old }()

	keyFile := filepath.Join(t.TempDir(), "master.key")
	cfg := config.Config{KeyFile: keyFile, KeySource: "anchorage", AnchorageURL: srv.URL, AnchorageToken: "t"}
	if err := fetchAnchorageKeyset(context.Background(), cfg, testLogger()); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if calls.Load() < 2 {
		t.Fatalf("calls = %d, want a retry", calls.Load())
	}
}

func TestFetchAnchorageKeysetRejectsBadToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	cfg := config.Config{KeyFile: filepath.Join(t.TempDir(), "master.key"), KeySource: "anchorage", AnchorageURL: srv.URL, AnchorageToken: "bad"}
	if err := fetchAnchorageKeyset(context.Background(), cfg, testLogger()); err == nil {
		t.Fatal("bad token was accepted")
	}
}

func TestFetchAnchorageKeysetRejectsInvalidKeyset(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("not a tink keyset"))
	}))
	defer srv.Close()
	keyFile := filepath.Join(t.TempDir(), "master.key")
	cfg := config.Config{KeyFile: keyFile, KeySource: "anchorage", AnchorageURL: srv.URL, AnchorageToken: "t"}
	if err := fetchAnchorageKeyset(context.Background(), cfg, testLogger()); err == nil {
		t.Fatal("invalid keyset was accepted")
	}
	if _, err := os.Stat(keyFile); !os.IsNotExist(err) {
		t.Fatalf("key file was written: %v", err)
	}
}

func TestAnchorageTokenFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("file-token\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	token, err := anchorageToken(config.Config{AnchorageTokenFile: path})
	if err != nil || strings.TrimSpace(token) != "file-token" {
		t.Fatalf("token = %q, %v", token, err)
	}
}

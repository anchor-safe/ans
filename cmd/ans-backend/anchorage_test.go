package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/anchor-safe/ans/internal/anchorage"
)

func TestAnchorageStorePath(t *testing.T) {
	got := anchorageStorePath("/data")
	if got != "/data/anchorage-keyset.json" {
		t.Fatalf("path = %q", got)
	}
}

func TestResolveAnchorageToken(t *testing.T) {
	if got, err := resolveAnchorageToken("flag-token", ""); err != nil || got != "flag-token" {
		t.Fatalf("flag = %q, %v", got, err)
	}
	t.Setenv("ANS_ANCHORAGE_TOKEN", "env-token")
	if got, err := resolveAnchorageToken("", ""); err != nil || got != "env-token" {
		t.Fatalf("env = %q, %v", got, err)
	}
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("file-token\n"), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}
	t.Setenv("ANS_ANCHORAGE_TOKEN", "")
	if got, err := resolveAnchorageToken("", path); err != nil || got != "file-token" {
		t.Fatalf("file = %q, %v", got, err)
	}
	if _, err := resolveAnchorageToken("", ""); err == nil {
		t.Fatal("missing token was accepted")
	}
}

func TestReadPassphrase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "passphrase")
	if err := os.WriteFile(path, []byte("correct horse battery staple\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := readPassphrase(path)
	if err != nil || got != "correct horse battery staple" {
		t.Fatalf("passphrase = %q, %v", got, err)
	}
	if _, err := readPassphrase(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing passphrase file was accepted")
	}
}

func TestRestoreEnvelope(t *testing.T) {
	source := t.TempDir()
	sourceStore := anchorage.NewFileStore(anchorageStorePath(source))
	service, err := anchorage.New(anchorage.Options{Store: sourceStore, KDF: anchorage.DefaultKDF(), Logger: testLogger()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := service.Init(context.Background(), "correct horse battery staple"); err != nil {
		t.Fatalf("Init: %v", err)
	}
	raw, err := sourceStore.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	from := filepath.Join(t.TempDir(), "envelope.json")
	if err := os.WriteFile(from, raw, 0o600); err != nil {
		t.Fatalf("write envelope: %v", err)
	}

	target := t.TempDir()
	if err := runAnchorageRestoreEnvelope([]string{"--from", from, "--data-dir", target}); err != nil {
		t.Fatalf("restore: %v", err)
	}
	restored, err := anchorage.NewFileStore(anchorageStorePath(target)).Load()
	if err != nil {
		t.Fatalf("load restored: %v", err)
	}
	if string(restored) != string(raw) {
		t.Fatal("restored envelope differs")
	}
	if err := runAnchorageRestoreEnvelope([]string{"--from", from, "--data-dir", target}); err == nil {
		t.Fatal("second restore without --force was accepted")
	}
	if err := runAnchorageRestoreEnvelope([]string{"--from", from, "--data-dir", target, "--force"}); err != nil {
		t.Fatalf("forced restore: %v", err)
	}
}

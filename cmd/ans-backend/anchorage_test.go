package main

import (
	"os"
	"path/filepath"
	"testing"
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

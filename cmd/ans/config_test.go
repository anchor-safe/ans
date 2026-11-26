package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ans.yaml")
	content := "backend: http://from-file\ntoken: file-token-0123456789\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestResolveFromConfigFile(t *testing.T) {
	g := &globals{config: writeConfig(t)}
	resolved, err := g.resolve()
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Backend != "http://from-file" || resolved.Token != "file-token-0123456789" {
		t.Fatalf("settings = %+v", resolved)
	}
}

func TestEnvironmentBeatsConfigFile(t *testing.T) {
	t.Setenv("ANS_BACKEND", "http://from-env")
	t.Setenv("ANS_TOKEN", "env-token-0123456789")
	g := &globals{config: writeConfig(t)}
	resolved, err := g.resolve()
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Backend != "http://from-env" || resolved.Token != "env-token-0123456789" {
		t.Fatalf("settings = %+v", resolved)
	}
}

func TestFlagBeatsEnvironment(t *testing.T) {
	t.Setenv("ANS_BACKEND", "http://from-env")
	t.Setenv("ANS_TOKEN", "env-token-0123456789")
	g := &globals{config: writeConfig(t), backend: "http://from-flag", token: "flag-token-0123456789"}
	resolved, err := g.resolve()
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Backend != "http://from-flag" || resolved.Token != "flag-token-0123456789" {
		t.Fatalf("settings = %+v", resolved)
	}
}

func TestTokenFileFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("token-from-file-0123456789\n"), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}
	g := &globals{backend: "http://backend", tokenFile: path}
	resolved, err := g.resolve()
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolved.Token != "token-from-file-0123456789" {
		t.Fatalf("token = %q", resolved.Token)
	}
}

func TestMissingTokenFails(t *testing.T) {
	if _, err := (&globals{backend: "http://backend"}).resolve(); err == nil {
		t.Fatal("expected an error for a missing token")
	}
}

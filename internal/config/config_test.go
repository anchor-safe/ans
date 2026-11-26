package config

import (
	"os"
	"path/filepath"
	"testing"
)

func load(t *testing.T, args map[string]string) (Config, error) {
	t.Helper()
	fs := NewFlagSet()
	for name, value := range args {
		if err := fs.Set(name, value); err != nil {
			t.Fatalf("set %s: %v", name, err)
		}
	}
	return Load(fs)
}

func TestDefaults(t *testing.T) {
	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != "127.0.0.1:8080" {
		t.Fatalf("listen = %q", cfg.Listen)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("log level = %q", cfg.LogLevel)
	}
}

func TestEnvironmentOverridesDefault(t *testing.T) {
	t.Setenv("ANS_LISTEN", ":9999")
	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != ":9999" {
		t.Fatalf("listen = %q", cfg.Listen)
	}
}

func TestFileOverridesDefaultAndEnvironmentBeatsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("listen: \":7000\"\ndata_dir: \"/from/file\"\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := load(t, map[string]string{"config": path})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != ":7000" || cfg.DataDir != "/from/file" {
		t.Fatalf("file not applied: %+v", cfg)
	}

	t.Setenv("ANS_LISTEN", ":9999")
	cfg, err = load(t, map[string]string{"config": path})
	if err != nil {
		t.Fatalf("Load with env: %v", err)
	}
	if cfg.Listen != ":9999" {
		t.Fatalf("environment did not beat file: %q", cfg.Listen)
	}
}

func TestFlagBeatsEnvironment(t *testing.T) {
	t.Setenv("ANS_LISTEN", ":9999")
	cfg, err := load(t, map[string]string{"listen": ":9000"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != ":9000" {
		t.Fatalf("flag did not beat environment: %q", cfg.Listen)
	}
}

func TestTokenFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("token-from-file-0123456789\n"), 0o600); err != nil {
		t.Fatalf("write token: %v", err)
	}
	cfg, err := load(t, map[string]string{"token-file": path})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Token != "token-from-file-0123456789" {
		t.Fatalf("token = %q", cfg.Token)
	}
}

func TestValidate(t *testing.T) {
	if err := (Config{}).Validate(); err == nil {
		t.Fatal("expected validation errors for an empty config")
	}
	good := Config{
		Listen:  ":8080",
		DataDir: "/data",
		KeyFile: "/keys/master.key",
		Token:   "0123456789abcdef",
	}
	if err := good.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	short := good
	short.Token = "short"
	if err := short.Validate(); err == nil {
		t.Fatal("expected short token to be rejected")
	}
}

func TestRedactedHidesToken(t *testing.T) {
	cfg := Config{Token: "0123456789abcdef"}
	summary := cfg.Redacted()
	if summary["token"] != "set" {
		t.Fatalf("token summary = %q", summary["token"])
	}
	if summary := (Config{}).Redacted(); summary["token"] != "unset" {
		t.Fatalf("unset token summary = %q", summary["token"])
	}
}

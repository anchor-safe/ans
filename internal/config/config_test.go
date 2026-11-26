package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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

func TestRaftConfiguration(t *testing.T) {
	t.Setenv("ANS_RAFT_ENABLED", "true")
	t.Setenv("ANS_RAFT_ID", "n0")
	t.Setenv("ANS_RAFT_ADVERTISE", "n0.ans-headless:8300")
	cfg, err := load(t, map[string]string{"raft-peers": "n0@n0:8300,n1@n1:8300"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.RaftEnabled || cfg.RaftID != "n0" || cfg.RaftAdvertise != "n0.ans-headless:8300" {
		t.Fatalf("config = %+v", cfg)
	}
	if cfg.RaftPeers != "n0@n0:8300,n1@n1:8300" {
		t.Fatalf("peers = %q", cfg.RaftPeers)
	}
	if cfg.RaftBind != "0.0.0.0:8300" {
		t.Fatalf("raft bind = %q", cfg.RaftBind)
	}
}

func TestRaftValidation(t *testing.T) {
	cfg := Config{
		Listen:        ":8080",
		DataDir:       "/data",
		KeyFile:       "/keys/master.key",
		Token:         "0123456789abcdef",
		RaftEnabled:   true,
		RaftID:        "n0",
		RaftAdvertise: "",
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected advertise to be required")
	}
	cfg.RaftAdvertise = "n0:8300"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid raft config rejected: %v", err)
	}
	cfg.RaftTLSCert = "/cert"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected partial TLS to be rejected")
	}
	cfg.RaftTLSKey = "/key"
	cfg.RaftTLSCA = "/ca"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("complete TLS rejected: %v", err)
	}
}

func TestBackupDefaults(t *testing.T) {
	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Backup.Enabled || !cfg.Backup.PathStyle || !cfg.Backup.Secure {
		t.Fatalf("backup defaults = %+v", cfg.Backup)
	}
	if cfg.Backup.Region != "us-east-1" || cfg.Backup.Prefix != "ans-backups" || cfg.Backup.SSE != "AES256" {
		t.Fatalf("backup defaults = %+v", cfg.Backup)
	}
	if cfg.Backup.Schedule != "0 2 * * *" || cfg.Backup.Timeout != 15*time.Minute {
		t.Fatalf("backup schedule = %+v", cfg.Backup)
	}
}

func TestBackupEnvironment(t *testing.T) {
	t.Setenv("ANS_BACKUP_ENABLED", "true")
	t.Setenv("ANS_BACKUP_S3_ENDPOINT", "minio:9000")
	t.Setenv("ANS_BACKUP_S3_BUCKET", "ans-backups")
	t.Setenv("ANS_BACKUP_S3_PREFIX", "dev")
	t.Setenv("ANS_BACKUP_S3_SECURE", "false")
	t.Setenv("ANS_BACKUP_S3_PATH_STYLE", "true")
	t.Setenv("ANS_BACKUP_S3_SSE", "none")
	t.Setenv("ANS_BACKUP_S3_INSECURE_SKIP_VERIFY", "true")
	t.Setenv("ANS_BACKUP_TIMEOUT", "5m")
	t.Setenv("ANS_BACKUP_S3_ACCESS_KEY", "test-access")
	t.Setenv("ANS_BACKUP_S3_SECRET_KEY", "test-secret")

	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Backup.Enabled || cfg.Backup.Endpoint != "minio:9000" || cfg.Backup.Bucket != "ans-backups" {
		t.Fatalf("backup = %+v", cfg.Backup)
	}
	if cfg.Backup.Secure || !cfg.Backup.PathStyle || cfg.Backup.SSE != "none" || cfg.Backup.Timeout != 5*time.Minute {
		t.Fatalf("backup = %+v", cfg.Backup)
	}
	if !cfg.Backup.InsecureSkipVerify {
		t.Fatalf("backup = %+v", cfg.Backup)
	}
	if cfg.Backup.AccessKey != "test-access" || cfg.Backup.SecretKey != "test-secret" {
		t.Fatalf("backup credentials were not read from the environment")
	}
}

func TestBackupValidation(t *testing.T) {
	base := Config{
		Listen:  ":8080",
		DataDir: "/data",
		KeyFile: "/keys/master.key",
		Token:   "0123456789abcdef",
		Backup: BackupConfig{
			Enabled:   true,
			Endpoint:  "minio:9000",
			Bucket:    "ans-backups",
			Prefix:    "ans-backups",
			PathStyle: true,
			SSE:       "AES256",
			Schedule:  "0 2 * * *",
			Timeout:   15 * time.Minute,
			AccessKey: "access",
			SecretKey: "secret",
		},
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid backup config rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*BackupConfig)
	}{
		{"endpoint", func(b *BackupConfig) { b.Endpoint = "" }},
		{"scheme", func(b *BackupConfig) { b.Endpoint = "https://minio:9000" }},
		{"bucket", func(b *BackupConfig) { b.Bucket = "" }},
		{"credentials", func(b *BackupConfig) { b.SecretKey = "" }},
		{"prefix", func(b *BackupConfig) { b.Prefix = "/ans/" }},
		{"schedule", func(b *BackupConfig) { b.Schedule = "" }},
		{"timeout", func(b *BackupConfig) { b.Timeout = 0 }},
		{"sse", func(b *BackupConfig) { b.SSE = "zip" }},
		{"kms", func(b *BackupConfig) { b.SSE = "aws:kms" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			cfg.Backup = base.Backup
			tc.mutate(&cfg.Backup)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}

	disabled := base
	disabled.Backup = BackupConfig{}
	if err := disabled.Validate(); err != nil {
		t.Fatalf("disabled backup must not be validated: %v", err)
	}
}

func TestBackupRedaction(t *testing.T) {
	cfg := Config{Token: "0123456789abcdef", Backup: BackupConfig{AccessKey: "access", SecretKey: "secret", InsecureSkipVerify: true}}
	summary := cfg.Redacted()
	if summary["backup.access_key"] != "set" || summary["backup.secret_key"] != "set" {
		t.Fatalf("backup credentials summary = %+v", summary)
	}
	if summary["backup.insecure_skip_verify"] != "true" {
		t.Fatalf("insecure TLS summary = %+v", summary)
	}
	for key, value := range summary {
		if value == "access" || value == "secret" {
			t.Fatalf("redaction leaked %s", key)
		}
	}
	empty := (Config{}).Redacted()
	if empty["backup.access_key"] != "unset" || empty["backup.secret_key"] != "unset" {
		t.Fatalf("empty backup summary = %+v", empty)
	}
}

func TestInitKeyValidation(t *testing.T) {
	if err := (Config{InitKey: true}).Validate(); err == nil {
		t.Fatal("expected key-file to be required")
	}
	if err := (Config{InitKey: true, KeyFile: "/keys/master.key"}).Validate(); err != nil {
		t.Fatalf("init-key config rejected: %v", err)
	}
}

package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"filippo.io/age"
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

func TestBasePathNormalization(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
		err  bool
	}{
		{"", "", false},
		{"/", "", false},
		{"/ans", "/ans", false},
		{"/ans/", "/ans", false},
		{"ans", "", true},
		{"/ans?x", "", true},
		{"/a/../b", "", true},
		{"/a//b", "", true},
	} {
		cfg, err := load(t, map[string]string{"base-path": tc.raw})
		if tc.err {
			if err == nil {
				t.Fatalf("base path %q: expected error", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Fatalf("base path %q: %v", tc.raw, err)
		}
		if cfg.BasePath != tc.want {
			t.Fatalf("base path %q = %q, want %q", tc.raw, cfg.BasePath, tc.want)
		}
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
		Audit:   AuditConfig{MaxEvents: 10000, MaxAge: 2160 * time.Hour},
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
		Audit:         AuditConfig{MaxEvents: 10000, MaxAge: 2160 * time.Hour},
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
	if cfg.Backup.Retention.Enabled() {
		t.Fatalf("backup retention must default to disabled: %+v", cfg.Backup.Retention)
	}
	if cfg.Backup.Retention.MinSnapshots != 2 {
		t.Fatalf("backup retention floor = %+v", cfg.Backup.Retention)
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
	t.Setenv("ANS_BACKUP_RETENTION_MAX_SNAPSHOTS", "7")
	t.Setenv("ANS_BACKUP_RETENTION_MAX_AGE", "48h")
	t.Setenv("ANS_BACKUP_RETENTION_MIN_SNAPSHOTS", "3")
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
	if cfg.Backup.Retention.MaxSnapshots != 7 || cfg.Backup.Retention.MaxAge != 48*time.Hour || cfg.Backup.Retention.MinSnapshots != 3 {
		t.Fatalf("backup retention = %+v", cfg.Backup.Retention)
	}
}

func TestBackupValidation(t *testing.T) {
	base := Config{
		Listen:  ":8080",
		DataDir: "/data",
		KeyFile: "/keys/master.key",
		Token:   "0123456789abcdef",
		Audit:   AuditConfig{MaxEvents: 10000, MaxAge: 2160 * time.Hour},
		Backup: BackupConfig{
			Enabled:   true,
			Endpoint:  "minio:9000",
			Bucket:    "ans-backups",
			Prefix:    "ans-backups",
			PathStyle: true,
			SSE:       "AES256",
			Schedule:  "0 2 * * *",
			Timeout:   15 * time.Minute,
			Retention: BackupRetentionConfig{MinSnapshots: 2},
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
		{"retention min", func(b *BackupConfig) { b.Retention.MinSnapshots = 0 }},
		{"retention negative max", func(b *BackupConfig) { b.Retention.MaxSnapshots = -1 }},
		{"retention negative age", func(b *BackupConfig) { b.Retention.MaxAge = -time.Hour }},
		{"retention min over max", func(b *BackupConfig) { b.Retention.MaxSnapshots = 1; b.Retention.MinSnapshots = 2 }},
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

func testRecipient(t *testing.T) string {
	t.Helper()
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("GenerateX25519Identity: %v", err)
	}
	return identity.Recipient().String()
}

func TestKeyEscrowDefaults(t *testing.T) {
	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.KeyEscrow.Enabled || !cfg.KeyEscrow.PathStyle || !cfg.KeyEscrow.Secure {
		t.Fatalf("key escrow defaults = %+v", cfg.KeyEscrow)
	}
	if cfg.KeyEscrow.Region != "us-east-1" || cfg.KeyEscrow.Prefix != "ans-key-escrow" || cfg.KeyEscrow.SSE != "AES256" {
		t.Fatalf("key escrow defaults = %+v", cfg.KeyEscrow)
	}
}

func TestKeyEscrowEnvironment(t *testing.T) {
	recipient := testRecipient(t)
	t.Setenv("ANS_KEY_ESCROW_ENABLED", "true")
	t.Setenv("ANS_KEY_ESCROW_AGE_RECIPIENT", recipient)
	t.Setenv("ANS_KEY_ESCROW_S3_ENDPOINT", "minio:9000")
	t.Setenv("ANS_KEY_ESCROW_S3_BUCKET", "ans-key-escrow")
	t.Setenv("ANS_KEY_ESCROW_S3_PREFIX", "escrow")
	t.Setenv("ANS_KEY_ESCROW_S3_SECURE", "false")
	t.Setenv("ANS_KEY_ESCROW_S3_SSE", "none")
	t.Setenv("ANS_KEY_ESCROW_S3_ACCESS_KEY", "escrow-access")
	t.Setenv("ANS_KEY_ESCROW_S3_SECRET_KEY", "escrow-secret")

	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.KeyEscrow.Enabled || cfg.KeyEscrow.Recipient != recipient || cfg.KeyEscrow.Bucket != "ans-key-escrow" {
		t.Fatalf("key escrow = %+v", cfg.KeyEscrow)
	}
	if cfg.KeyEscrow.Secure || cfg.KeyEscrow.SSE != "none" {
		t.Fatalf("key escrow = %+v", cfg.KeyEscrow)
	}
	if cfg.KeyEscrow.AccessKey != "escrow-access" || cfg.KeyEscrow.SecretKey != "escrow-secret" {
		t.Fatal("escrow credentials were not read from the environment")
	}
}

func TestKeyEscrowValidation(t *testing.T) {
	base := Config{
		Listen:  ":8080",
		DataDir: "/data",
		KeyFile: "/keys/master.key",
		Token:   "0123456789abcdef",
		Audit:   AuditConfig{MaxEvents: 10000, MaxAge: 2160 * time.Hour},
		KeyEscrow: KeyEscrowConfig{
			Enabled:   true,
			Recipient: testRecipient(t),
			Endpoint:  "minio:9000",
			Bucket:    "ans-key-escrow",
			Prefix:    "escrow",
			PathStyle: true,
			SSE:       "AES256",
			AccessKey: "access",
			SecretKey: "secret",
		},
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid escrow config rejected: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*KeyEscrowConfig)
	}{
		{"recipient", func(k *KeyEscrowConfig) { k.Recipient = "" }},
		{"bad recipient", func(k *KeyEscrowConfig) { k.Recipient = "not-an-age-key" }},
		{"endpoint", func(k *KeyEscrowConfig) { k.Endpoint = "" }},
		{"scheme", func(k *KeyEscrowConfig) { k.Endpoint = "https://minio:9000" }},
		{"bucket", func(k *KeyEscrowConfig) { k.Bucket = "" }},
		{"credentials", func(k *KeyEscrowConfig) { k.SecretKey = "" }},
		{"prefix", func(k *KeyEscrowConfig) { k.Prefix = "/escrow/" }},
		{"sse", func(k *KeyEscrowConfig) { k.SSE = "zip" }},
		{"kms", func(k *KeyEscrowConfig) { k.SSE = "aws:kms" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			cfg.KeyEscrow = base.KeyEscrow
			tc.mutate(&cfg.KeyEscrow)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}

	sameBucket := base
	sameBucket.Backup = BackupConfig{
		Enabled:   true,
		Endpoint:  "minio:9000",
		Bucket:    "ans-key-escrow",
		Prefix:    "backups",
		PathStyle: true,
		SSE:       "AES256",
		Schedule:  "0 2 * * *",
		Timeout:   time.Minute,
		AccessKey: "a",
		SecretKey: "s",
	}
	if err := sameBucket.Validate(); err == nil {
		t.Fatal("escrow and data backups must use different buckets")
	}
}

func TestKeyEscrowRedaction(t *testing.T) {
	cfg := Config{KeyEscrow: KeyEscrowConfig{AccessKey: "escrow-access", SecretKey: "escrow-secret", Recipient: "age1public"}}
	summary := cfg.Redacted()
	if summary["key_escrow.access_key"] != "set" || summary["key_escrow.secret_key"] != "set" {
		t.Fatalf("summary = %+v", summary)
	}
	for key, value := range summary {
		if value == "escrow-access" || value == "escrow-secret" {
			t.Fatalf("redaction leaked %s", key)
		}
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

func TestAuditDefaults(t *testing.T) {
	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Audit.MaxEvents != 10000 || cfg.Audit.MaxAge != 2160*time.Hour {
		t.Fatalf("audit defaults = %+v", cfg.Audit)
	}
}

func TestAuditEnvironment(t *testing.T) {
	t.Setenv("ANS_AUDIT_MAX_EVENTS", "50")
	t.Setenv("ANS_AUDIT_MAX_AGE", "24h")
	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Audit.MaxEvents != 50 || cfg.Audit.MaxAge != 24*time.Hour {
		t.Fatalf("audit env = %+v", cfg.Audit)
	}
}

func TestAuditValidation(t *testing.T) {
	for name, args := range map[string]map[string]string{
		"events": {"audit-max-events": "0"},
		"age":    {"audit-max-age": "0s"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg, err := load(t, args)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected %s validation error", name)
			}
		})
	}
}

func TestArgoConfigSyncDefaultAndOverrides(t *testing.T) {
	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load defaults: %v", err)
	}
	if !cfg.Argo.SyncEnabled {
		t.Fatal("argocd.refresh.sync should default to true")
	}
	if cfg.Argo.SyncTimeout != 5*time.Minute {
		t.Fatalf("argocd.refresh.sync_timeout default = %s", cfg.Argo.SyncTimeout)
	}
	t.Setenv("ANS_ARGOCD_REFRESH_SYNC", "false")
	cfg, err = load(t, nil)
	if err != nil {
		t.Fatalf("Load env override: %v", err)
	}
	if cfg.Argo.SyncEnabled {
		t.Fatal("ANS_ARGOCD_REFRESH_SYNC=false was ignored")
	}
	t.Setenv("ANS_ARGOCD_REFRESH_SYNC", "true")
	cfg, err = load(t, map[string]string{"argocd-refresh-sync": "false"})
	if err != nil {
		t.Fatalf("Load flag override: %v", err)
	}
	if cfg.Argo.SyncEnabled {
		t.Fatal("--argocd-refresh-sync=false was ignored")
	}
}

func TestArgoConfigEnvironment(t *testing.T) {
	t.Setenv("ANS_ARGOCD_REFRESH_ENABLED", "true")
	t.Setenv("ANS_ARGOCD_URL", "https://argocd.example")
	t.Setenv("ANS_ARGOCD_TOKEN", "argo-token")
	t.Setenv("ANS_ARGOCD_APP_NAMESPACE", "argocd")
	t.Setenv("ANS_ARGOCD_REFRESH_DEBOUNCE", "3s")
	t.Setenv("ANS_ARGOCD_REFRESH_CONCURRENCY", "2")
	t.Setenv("ANS_ARGOCD_REFRESH_TIMEOUT", "5s")
	t.Setenv("ANS_ARGOCD_REFRESH_RETRIES", "1")
	cfg, err := load(t, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Argo.RefreshEnabled || cfg.Argo.URL != "https://argocd.example" || cfg.Argo.Token != "argo-token" {
		t.Fatalf("argo config = %+v", cfg.Argo)
	}
	if cfg.Argo.Debounce != 3*time.Second || cfg.Argo.Concurrency != 2 || cfg.Argo.Timeout != 5*time.Second || cfg.Argo.Retries != 1 {
		t.Fatalf("argo tuning = %+v", cfg.Argo)
	}
}

func TestArgoConfigValidation(t *testing.T) {
	base := ArgoConfig{RefreshEnabled: true, URL: "https://argocd.example", Token: "token", AppNamespace: "argocd", Debounce: time.Second, Concurrency: 1, Timeout: time.Second, SyncEnabled: true, SyncTimeout: time.Minute}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid argo config rejected: %v", err)
	}
	disabled := ArgoConfig{}
	if err := disabled.Validate(); err != nil {
		t.Fatalf("disabled argo config rejected: %v", err)
	}
	for _, mutate := range []func(*ArgoConfig){
		func(c *ArgoConfig) { c.URL = "" },
		func(c *ArgoConfig) { c.URL = "file:///tmp" },
		func(c *ArgoConfig) { c.Token = "" },
		func(c *ArgoConfig) { c.AppNamespace = "" },
		func(c *ArgoConfig) { c.Debounce = 0 },
		func(c *ArgoConfig) { c.Concurrency = 0 },
		func(c *ArgoConfig) { c.Timeout = 0 },
		func(c *ArgoConfig) { c.Retries = -1 },
		func(c *ArgoConfig) { c.SyncTimeout = 0 },
	} {
		cfg := base
		mutate(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Fatalf("invalid argo config accepted: %+v", cfg)
		}
	}
}

// Package config resolves backend configuration with the precedence
// flags > environment > file > defaults and produces a redacted summary safe to
// log at startup.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// MinTokenLength is the minimum accepted bearer token length.
const MinTokenLength = 16

// AuditConfig bounds the replicated audit log.
type AuditConfig struct {
	MaxEvents int
	MaxAge    time.Duration
}

// ArgoConfig configures automatic hard refreshes for affected applications.
type ArgoConfig struct {
	RefreshEnabled     bool
	URL                string
	Token              string
	TokenFile          string
	AppNamespace       string
	CAFile             string
	InsecureSkipVerify bool
	Debounce           time.Duration
	Concurrency        int
	Timeout            time.Duration
	Retries            int
	SyncEnabled        bool
	SyncTimeout        time.Duration
}

// BackupRetentionConfig controls opt-in pruning of old S3 backup objects.
// Zero limits disable pruning; MinSnapshots is always a hard floor.
type BackupRetentionConfig struct {
	MaxSnapshots int
	MaxAge       time.Duration
	MinSnapshots int
}

// Enabled reports whether either retention limit is configured.
func (r BackupRetentionConfig) Enabled() bool {
	return r.MaxSnapshots > 0 || r.MaxAge > 0
}

// BackupConfig configures logical snapshots to S3-compatible storage.
// AccessKey and SecretKey are populated from the environment only.
type BackupConfig struct {
	Enabled            bool
	Endpoint           string
	Bucket             string
	Region             string
	Prefix             string
	PathStyle          bool
	Secure             bool
	CAFile             string
	InsecureSkipVerify bool
	SSE                string
	KMSKey             string
	Schedule           string
	Timeout            time.Duration
	Retention          BackupRetentionConfig
	AccessKey          string
	SecretKey          string
}

// KeyEscrowConfig configures age-wrapped keyset uploads to a separate S3
// destination. AccessKey and SecretKey are populated from the environment only.
type KeyEscrowConfig struct {
	Enabled            bool
	Recipient          string
	Endpoint           string
	Bucket             string
	Region             string
	Prefix             string
	PathStyle          bool
	Secure             bool
	CAFile             string
	InsecureSkipVerify bool
	SSE                string
	KMSKey             string
	AccessKey          string
	SecretKey          string
}

// PasswordAuthConfig controls local username/password login.
type PasswordAuthConfig struct {
	Enabled          bool
	SessionTTL       time.Duration
	LockoutThreshold int
	LockoutWindow    time.Duration
}

// Config is the resolved backend configuration.
type Config struct {
	Listen             string
	BasePath           string
	DataDir            string
	KeyFile            string
	KeySource          string
	AnchorageURL       string
	AnchorageToken     string
	AnchorageTokenFile string
	AnchorageCA        string
	Token              string
	TokenFile          string
	LogLevel           string
	Audit              AuditConfig
	Backup             BackupConfig
	KeyEscrow          KeyEscrowConfig
	Argo               ArgoConfig
	PasswordAuth       PasswordAuthConfig

	RaftEnabled   bool
	RaftID        string
	RaftBind      string
	RaftAdvertise string
	RaftPeers     string
	RaftProbeURLs string
	RaftBootstrap bool
	RaftSingle    bool
	RaftTLSCert   string
	RaftTLSKey    string
	RaftTLSCA     string
	InitKey       bool
}

// NewFlagSet declares the backend flags. Unset flags do not override
// environment, file or defaults.
func NewFlagSet() *pflag.FlagSet {
	fs := pflag.NewFlagSet("ans-backend", pflag.ContinueOnError)
	fs.String("config", "", "path to a YAML configuration file")
	fs.String("listen", "", "listen address")
	fs.String("base-path", "", "base path for the UI and API, for example /ans")
	fs.String("data-dir", "", "directory holding the data store")
	fs.String("key-file", "", "path to the Tink keyset file")
	fs.String("key-source", "file", "keyset source: file or anchorage")
	fs.String("anchorage-url", "", "Anchorage service base URL")
	fs.String("anchorage-token", "", "Anchorage bearer token")
	fs.String("anchorage-token-file", "", "file containing the Anchorage bearer token")
	fs.String("anchorage-ca", "", "CA bundle for the Anchorage service")
	fs.String("token", "", "bearer token accepted from API clients")
	fs.String("token-file", "", "file containing the bearer token")
	fs.String("log-level", "", "log level: debug, info, warn or error")
	fs.Int("audit-max-events", 0, "maximum retained audit events")
	fs.Duration("audit-max-age", 0, "maximum retained audit age")
	fs.Bool("argocd-refresh-enabled", false, "hard-refresh affected Argo CD applications after secret changes")
	fs.String("argocd-url", "", "Argo CD API base URL")
	fs.String("argocd-token", "", "Argo CD API token")
	fs.String("argocd-token-file", "", "file containing the Argo CD API token")
	fs.String("argocd-app-namespace", "", "namespace holding Argo CD Applications")
	fs.String("argocd-ca-file", "", "custom CA bundle for the Argo CD API")
	fs.Bool("argocd-insecure-skip-tls-verify", false, "skip Argo CD TLS certificate verification (unsafe)")
	fs.Duration("argocd-refresh-debounce", 0, "per-application refresh debounce")
	fs.Int("argocd-refresh-concurrency", 0, "maximum concurrent Argo CD refreshes")
	fs.Duration("argocd-refresh-timeout", 0, "timeout for one Argo CD refresh")
	fs.Int("argocd-refresh-retries", 0, "retries for transient Argo CD failures")
	fs.Bool("argocd-refresh-sync", false, "sync affected Argo CD applications after a successful hard refresh")
	fs.Duration("argocd-refresh-sync-timeout", 0, "maximum wait for one Argo CD sync operation to finish")
	fs.Bool("raft-enabled", false, "replicate the store with Raft")
	fs.String("raft-id", "", "Raft server id (defaults to the hostname)")
	fs.String("raft-bind", "", "Raft listen address")
	fs.String("raft-advertise", "", "Raft address advertised to peers")
	fs.String("raft-peers", "", "comma-separated peer list as id@address (enables automatic bootstrap)")
	fs.String("raft-probe-urls", "", "peer API URLs in raft-peers order; derived from the peer host and API port when empty")
	fs.Bool("raft-bootstrap", false, "force this node to be the bootstrap candidate (recovery only)")
	fs.Bool("raft-single", false, "bootstrap a single-node cluster for development")
	fs.String("raft-tls-cert", "", "peer TLS certificate")
	fs.String("raft-tls-key", "", "peer TLS private key")
	fs.String("raft-tls-ca", "", "peer TLS CA bundle")
	fs.Bool("auth-password-enabled", false, "enable local username/password login")
	fs.Duration("auth-password-session-ttl", 0, "password login session lifetime")
	fs.Int("auth-password-lockout-threshold", 0, "failed logins before lockout")
	fs.Duration("auth-password-lockout-window", 0, "lockout duration")
	fs.Bool("init-key", false, "generate the keyset and exit")
	fs.Bool("backup-enabled", false, "enable S3-compatible backups")
	fs.String("backup-s3-endpoint", "", "S3-compatible endpoint as host[:port]")
	fs.String("backup-s3-bucket", "", "backup bucket")
	fs.String("backup-s3-region", "", "S3 region")
	fs.String("backup-s3-prefix", "", "object key prefix")
	fs.Bool("backup-s3-path-style", false, "use path-style S3 addressing")
	fs.Bool("backup-s3-secure", false, "use TLS for the S3 endpoint")
	fs.String("backup-s3-ca-file", "", "custom CA bundle for the S3 endpoint")
	fs.Bool("backup-s3-insecure-skip-verify", false, "skip S3 TLS certificate verification (unsafe)")
	fs.String("backup-s3-sse", "", "SSE mode: AES256, aws:kms or none")
	fs.String("backup-s3-kms-key", "", "KMS key id for SSE-KMS")
	fs.String("backup-schedule", "", "cron schedule in UTC")
	fs.Duration("backup-timeout", 0, "backup run timeout")
	fs.Int("backup-retention-max-snapshots", 0, "maximum snapshots to keep; 0 disables the count limit")
	fs.Duration("backup-retention-max-age", 0, "maximum snapshot age; 0 disables the age limit")
	fs.Int("backup-retention-min-snapshots", 0, "snapshots always kept (minimum 1)")
	fs.Bool("key-escrow-enabled", false, "enable age-encrypted key escrow")
	fs.String("key-escrow-age-recipient", "", "age X25519 recipient for key escrow")
	fs.String("key-escrow-s3-endpoint", "", "escrow S3-compatible endpoint as host[:port]")
	fs.String("key-escrow-s3-bucket", "", "escrow bucket")
	fs.String("key-escrow-s3-region", "", "escrow S3 region")
	fs.String("key-escrow-s3-prefix", "", "escrow object key prefix")
	fs.Bool("key-escrow-s3-path-style", false, "use path-style escrow S3 addressing")
	fs.Bool("key-escrow-s3-secure", false, "use TLS for the escrow S3 endpoint")
	fs.String("key-escrow-s3-ca-file", "", "custom CA bundle for the escrow S3 endpoint")
	fs.Bool("key-escrow-s3-insecure-skip-verify", false, "skip escrow S3 TLS certificate verification (unsafe)")
	fs.String("key-escrow-s3-sse", "", "escrow SSE mode: AES256, aws:kms or none")
	fs.String("key-escrow-s3-kms-key", "", "escrow KMS key id for SSE-KMS")
	return fs
}

// Load resolves configuration from fs, the environment and an optional file.
func Load(fs *pflag.FlagSet) (Config, error) {
	v := viper.New()
	v.SetDefault("listen", "127.0.0.1:8080")
	v.SetDefault("base_path", "")
	v.SetDefault("data_dir", "")
	v.SetDefault("key_file", "")
	v.SetDefault("key_source", "file")
	v.SetDefault("anchorage_url", "")
	v.SetDefault("anchorage_token", "")
	v.SetDefault("anchorage_token_file", "")
	v.SetDefault("anchorage_ca", "")
	v.SetDefault("token", "")
	v.SetDefault("token_file", "")
	v.SetDefault("log_level", "info")
	v.SetDefault("audit.max_events", 10000)
	v.SetDefault("audit.max_age", "2160h")
	v.SetDefault("argocd.refresh_enabled", false)
	v.SetDefault("argocd.url", "")
	v.SetDefault("argocd.token", "")
	v.SetDefault("argocd.token_file", "")
	v.SetDefault("argocd.app_namespace", "argocd")
	v.SetDefault("argocd.ca_file", "")
	v.SetDefault("argocd.insecure_skip_tls_verify", false)
	v.SetDefault("argocd.refresh.debounce", "10s")
	v.SetDefault("argocd.refresh.concurrency", 4)
	v.SetDefault("argocd.refresh.timeout", "30s")
	v.SetDefault("argocd.refresh.retries", 5)
	v.SetDefault("argocd.refresh.sync", true)
	v.SetDefault("argocd.refresh.sync_timeout", "5m")
	v.SetDefault("raft_enabled", false)
	v.SetDefault("raft_id", "")
	v.SetDefault("raft_bind", "0.0.0.0:8300")
	v.SetDefault("raft_advertise", "")
	v.SetDefault("raft_peers", "")
	v.SetDefault("raft_probe_urls", "")
	v.SetDefault("raft_bootstrap", false)
	v.SetDefault("raft_single", false)
	v.SetDefault("raft_tls_cert", "")
	v.SetDefault("raft_tls_key", "")
	v.SetDefault("raft_tls_ca", "")
	v.SetDefault("auth.password.enabled", false)
	v.SetDefault("auth.password.session_ttl", "12h")
	v.SetDefault("auth.password.lockout_threshold", 5)
	v.SetDefault("auth.password.lockout_window", "15m")
	v.SetDefault("init_key", false)
	v.SetDefault("backup.enabled", false)
	v.SetDefault("backup.s3.endpoint", "")
	v.SetDefault("backup.s3.bucket", "")
	v.SetDefault("backup.s3.region", "us-east-1")
	v.SetDefault("backup.s3.prefix", "ans-backups")
	v.SetDefault("backup.s3.path_style", true)
	v.SetDefault("backup.s3.secure", true)
	v.SetDefault("backup.s3.ca_file", "")
	v.SetDefault("backup.s3.insecure_skip_verify", false)
	v.SetDefault("backup.s3.sse", "AES256")
	v.SetDefault("backup.s3.kms_key", "")
	v.SetDefault("backup.schedule", "0 2 * * *")
	v.SetDefault("backup.timeout", "15m")
	v.SetDefault("backup.retention.max_snapshots", 0)
	v.SetDefault("backup.retention.max_age", "0s")
	v.SetDefault("backup.retention.min_snapshots", 2)
	v.SetDefault("key_escrow.enabled", false)
	v.SetDefault("key_escrow.recipient", "")
	v.SetDefault("key_escrow.s3.endpoint", "")
	v.SetDefault("key_escrow.s3.bucket", "")
	v.SetDefault("key_escrow.s3.region", "us-east-1")
	v.SetDefault("key_escrow.s3.prefix", "ans-key-escrow")
	v.SetDefault("key_escrow.s3.path_style", true)
	v.SetDefault("key_escrow.s3.secure", true)
	v.SetDefault("key_escrow.s3.ca_file", "")
	v.SetDefault("key_escrow.s3.insecure_skip_verify", false)
	v.SetDefault("key_escrow.s3.sse", "AES256")
	v.SetDefault("key_escrow.s3.kms_key", "")

	v.SetEnvPrefix("ANS")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_", ".", "_"))
	v.AutomaticEnv()
	if err := v.BindEnv("key_escrow.recipient", "ANS_KEY_ESCROW_AGE_RECIPIENT", "ANS_KEY_ESCROW_RECIPIENT"); err != nil {
		return Config{}, fmt.Errorf("bind key escrow recipient env: %w", err)
	}

	if path, err := fs.GetString("config"); err == nil && path != "" {
		v.SetConfigFile(path)
		if err := v.ReadInConfig(); err != nil {
			return Config{}, fmt.Errorf("read config %s: %w", path, err)
		}
	}

	bindings := []struct{ flag, key string }{
		{"listen", "listen"},
		{"base-path", "base_path"},
		{"data-dir", "data_dir"},
		{"key-file", "key_file"},
		{"key-source", "key_source"},
		{"anchorage-url", "anchorage_url"},
		{"anchorage-token", "anchorage_token"},
		{"anchorage-token-file", "anchorage_token_file"},
		{"anchorage-ca", "anchorage_ca"},
		{"token", "token"},
		{"token-file", "token_file"},
		{"log-level", "log_level"},
		{"audit-max-events", "audit.max_events"},
		{"audit-max-age", "audit.max_age"},
		{"argocd-refresh-enabled", "argocd.refresh_enabled"},
		{"argocd-url", "argocd.url"},
		{"argocd-token", "argocd.token"},
		{"argocd-token-file", "argocd.token_file"},
		{"argocd-app-namespace", "argocd.app_namespace"},
		{"argocd-ca-file", "argocd.ca_file"},
		{"argocd-insecure-skip-tls-verify", "argocd.insecure_skip_tls_verify"},
		{"argocd-refresh-debounce", "argocd.refresh.debounce"},
		{"argocd-refresh-concurrency", "argocd.refresh.concurrency"},
		{"argocd-refresh-timeout", "argocd.refresh.timeout"},
		{"argocd-refresh-retries", "argocd.refresh.retries"},
		{"argocd-refresh-sync", "argocd.refresh.sync"},
		{"argocd-refresh-sync-timeout", "argocd.refresh.sync_timeout"},
		{"raft-enabled", "raft_enabled"},
		{"raft-id", "raft_id"},
		{"raft-bind", "raft_bind"},
		{"raft-advertise", "raft_advertise"},
		{"raft-peers", "raft_peers"},
		{"raft-probe-urls", "raft_probe_urls"},
		{"raft-bootstrap", "raft_bootstrap"},
		{"raft-single", "raft_single"},
		{"raft-tls-cert", "raft_tls_cert"},
		{"raft-tls-key", "raft_tls_key"},
		{"raft-tls-ca", "raft_tls_ca"},
		{"auth-password-enabled", "auth.password.enabled"},
		{"auth-password-session-ttl", "auth.password.session_ttl"},
		{"auth-password-lockout-threshold", "auth.password.lockout_threshold"},
		{"auth-password-lockout-window", "auth.password.lockout_window"},
		{"init-key", "init_key"},
		{"backup-enabled", "backup.enabled"},
		{"backup-s3-endpoint", "backup.s3.endpoint"},
		{"backup-s3-bucket", "backup.s3.bucket"},
		{"backup-s3-region", "backup.s3.region"},
		{"backup-s3-prefix", "backup.s3.prefix"},
		{"backup-s3-path-style", "backup.s3.path_style"},
		{"backup-s3-secure", "backup.s3.secure"},
		{"backup-s3-ca-file", "backup.s3.ca_file"},
		{"backup-s3-insecure-skip-verify", "backup.s3.insecure_skip_verify"},
		{"backup-s3-sse", "backup.s3.sse"},
		{"backup-s3-kms-key", "backup.s3.kms_key"},
		{"backup-schedule", "backup.schedule"},
		{"backup-timeout", "backup.timeout"},
		{"backup-retention-max-snapshots", "backup.retention.max_snapshots"},
		{"backup-retention-max-age", "backup.retention.max_age"},
		{"backup-retention-min-snapshots", "backup.retention.min_snapshots"},
		{"key-escrow-enabled", "key_escrow.enabled"},
		{"key-escrow-age-recipient", "key_escrow.recipient"},
		{"key-escrow-s3-endpoint", "key_escrow.s3.endpoint"},
		{"key-escrow-s3-bucket", "key_escrow.s3.bucket"},
		{"key-escrow-s3-region", "key_escrow.s3.region"},
		{"key-escrow-s3-prefix", "key_escrow.s3.prefix"},
		{"key-escrow-s3-path-style", "key_escrow.s3.path_style"},
		{"key-escrow-s3-secure", "key_escrow.s3.secure"},
		{"key-escrow-s3-ca-file", "key_escrow.s3.ca_file"},
		{"key-escrow-s3-insecure-skip-verify", "key_escrow.s3.insecure_skip_verify"},
		{"key-escrow-s3-sse", "key_escrow.s3.sse"},
		{"key-escrow-s3-kms-key", "key_escrow.s3.kms_key"},
	}
	for _, b := range bindings {
		if err := v.BindPFlag(b.key, fs.Lookup(b.flag)); err != nil {
			return Config{}, fmt.Errorf("bind %s: %w", b.key, err)
		}
	}

	cfg := Config{
		Listen:             v.GetString("listen"),
		BasePath:           v.GetString("base_path"),
		DataDir:            v.GetString("data_dir"),
		KeyFile:            v.GetString("key_file"),
		KeySource:          v.GetString("key_source"),
		AnchorageURL:       v.GetString("anchorage_url"),
		AnchorageToken:     v.GetString("anchorage_token"),
		AnchorageTokenFile: v.GetString("anchorage_token_file"),
		AnchorageCA:        v.GetString("anchorage_ca"),
		Token:              v.GetString("token"),
		TokenFile:          v.GetString("token_file"),
		LogLevel:           v.GetString("log_level"),
		Audit: AuditConfig{
			MaxEvents: v.GetInt("audit.max_events"),
			MaxAge:    v.GetDuration("audit.max_age"),
		},
		Argo: ArgoConfig{
			RefreshEnabled:     v.GetBool("argocd.refresh_enabled"),
			URL:                v.GetString("argocd.url"),
			Token:              v.GetString("argocd.token"),
			TokenFile:          v.GetString("argocd.token_file"),
			AppNamespace:       v.GetString("argocd.app_namespace"),
			CAFile:             v.GetString("argocd.ca_file"),
			InsecureSkipVerify: v.GetBool("argocd.insecure_skip_tls_verify"),
			Debounce:           v.GetDuration("argocd.refresh.debounce"),
			Concurrency:        v.GetInt("argocd.refresh.concurrency"),
			Timeout:            v.GetDuration("argocd.refresh.timeout"),
			Retries:            v.GetInt("argocd.refresh.retries"),
			SyncEnabled:        v.GetBool("argocd.refresh.sync"),
			SyncTimeout:        v.GetDuration("argocd.refresh.sync_timeout"),
		},
		Backup: BackupConfig{
			Enabled:            v.GetBool("backup.enabled"),
			Endpoint:           v.GetString("backup.s3.endpoint"),
			Bucket:             v.GetString("backup.s3.bucket"),
			Region:             v.GetString("backup.s3.region"),
			Prefix:             v.GetString("backup.s3.prefix"),
			PathStyle:          v.GetBool("backup.s3.path_style"),
			Secure:             v.GetBool("backup.s3.secure"),
			CAFile:             v.GetString("backup.s3.ca_file"),
			InsecureSkipVerify: v.GetBool("backup.s3.insecure_skip_verify"),
			SSE:                v.GetString("backup.s3.sse"),
			KMSKey:             v.GetString("backup.s3.kms_key"),
			Schedule:           v.GetString("backup.schedule"),
			Timeout:            v.GetDuration("backup.timeout"),
			Retention: BackupRetentionConfig{
				MaxSnapshots: v.GetInt("backup.retention.max_snapshots"),
				MaxAge:       v.GetDuration("backup.retention.max_age"),
				MinSnapshots: v.GetInt("backup.retention.min_snapshots"),
			},
			AccessKey: strings.TrimSpace(os.Getenv("ANS_BACKUP_S3_ACCESS_KEY")),
			SecretKey: strings.TrimSpace(os.Getenv("ANS_BACKUP_S3_SECRET_KEY")),
		},
		PasswordAuth: PasswordAuthConfig{
			Enabled:          v.GetBool("auth.password.enabled"),
			SessionTTL:       v.GetDuration("auth.password.session_ttl"),
			LockoutThreshold: v.GetInt("auth.password.lockout_threshold"),
			LockoutWindow:    v.GetDuration("auth.password.lockout_window"),
		},
		KeyEscrow: KeyEscrowConfig{
			Enabled:            v.GetBool("key_escrow.enabled"),
			Recipient:          v.GetString("key_escrow.recipient"),
			Endpoint:           v.GetString("key_escrow.s3.endpoint"),
			Bucket:             v.GetString("key_escrow.s3.bucket"),
			Region:             v.GetString("key_escrow.s3.region"),
			Prefix:             v.GetString("key_escrow.s3.prefix"),
			PathStyle:          v.GetBool("key_escrow.s3.path_style"),
			Secure:             v.GetBool("key_escrow.s3.secure"),
			CAFile:             v.GetString("key_escrow.s3.ca_file"),
			InsecureSkipVerify: v.GetBool("key_escrow.s3.insecure_skip_verify"),
			SSE:                v.GetString("key_escrow.s3.sse"),
			KMSKey:             v.GetString("key_escrow.s3.kms_key"),
			AccessKey:          strings.TrimSpace(os.Getenv("ANS_KEY_ESCROW_S3_ACCESS_KEY")),
			SecretKey:          strings.TrimSpace(os.Getenv("ANS_KEY_ESCROW_S3_SECRET_KEY")),
		},

		RaftEnabled:   v.GetBool("raft_enabled"),
		RaftID:        v.GetString("raft_id"),
		RaftBind:      v.GetString("raft_bind"),
		RaftAdvertise: v.GetString("raft_advertise"),
		RaftPeers:     v.GetString("raft_peers"),
		RaftProbeURLs: v.GetString("raft_probe_urls"),
		RaftBootstrap: v.GetBool("raft_bootstrap"),
		RaftSingle:    v.GetBool("raft_single"),
		RaftTLSCert:   v.GetString("raft_tls_cert"),
		RaftTLSKey:    v.GetString("raft_tls_key"),
		RaftTLSCA:     v.GetString("raft_tls_ca"),
		InitKey:       v.GetBool("init_key"),
	}
	if cfg.Token == "" && cfg.TokenFile != "" {
		b, err := os.ReadFile(cfg.TokenFile)
		if err != nil {
			return Config{}, fmt.Errorf("read token file: %w", err)
		}
		cfg.Token = strings.TrimSpace(string(b))
	}
	if cfg.Argo.Token == "" && cfg.Argo.TokenFile != "" {
		b, err := os.ReadFile(cfg.Argo.TokenFile)
		if err != nil {
			return Config{}, fmt.Errorf("read argocd token file: %w", err)
		}
		cfg.Argo.Token = strings.TrimSpace(string(b))
	}
	basePath, err := normalizeBasePath(cfg.BasePath)
	if err != nil {
		return Config{}, err
	}
	cfg.BasePath = basePath
	return cfg, nil
}

func normalizeBasePath(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || value == "/" {
		return "", nil
	}
	if !strings.HasPrefix(value, "/") {
		return "", errors.New("base path must start with /")
	}
	if strings.ContainsAny(value, "?# \t\r\n") || strings.Contains(value, "..") || strings.Contains(value, "//") {
		return "", fmt.Errorf("invalid base path %q", raw)
	}
	cleaned := path.Clean(value)
	if cleaned == "/" {
		return "", nil
	}
	return cleaned, nil
}

// Validate checks the key-escrow settings when the feature is enabled.
func (k KeyEscrowConfig) Validate() error {
	if !k.Enabled {
		return nil
	}
	var errs []error
	if strings.TrimSpace(k.Recipient) == "" {
		errs = append(errs, errors.New("key escrow age recipient is required"))
	} else if _, err := age.ParseX25519Recipient(strings.TrimSpace(k.Recipient)); err != nil {
		errs = append(errs, fmt.Errorf("key escrow age recipient: %w", err))
	}
	if strings.TrimSpace(k.Endpoint) == "" {
		errs = append(errs, errors.New("key escrow s3 endpoint is required"))
	} else if strings.Contains(k.Endpoint, "://") || strings.HasSuffix(k.Endpoint, "/") {
		errs = append(errs, errors.New("key escrow s3 endpoint must be host[:port] without a scheme"))
	}
	if strings.TrimSpace(k.Bucket) == "" {
		errs = append(errs, errors.New("key escrow s3 bucket is required"))
	}
	if strings.TrimSpace(k.AccessKey) == "" || strings.TrimSpace(k.SecretKey) == "" {
		errs = append(errs, errors.New("key escrow s3 credentials are required"))
	}
	if k.Prefix != strings.Trim(k.Prefix, "/") || strings.Contains(k.Prefix, "//") {
		errs = append(errs, errors.New("key escrow prefix must not contain leading, trailing or repeated slashes"))
	}
	switch k.SSE {
	case "", "none", "AES256":
	case "aws:kms":
		if strings.TrimSpace(k.KMSKey) == "" {
			errs = append(errs, errors.New("key escrow kms key is required for aws:kms"))
		}
	default:
		errs = append(errs, fmt.Errorf("unsupported key escrow sse %q", k.SSE))
	}
	if k.CAFile != "" {
		if _, err := os.Stat(k.CAFile); err != nil {
			errs = append(errs, fmt.Errorf("key escrow ca file: %w", err))
		}
	}
	return errors.Join(errs...)
}

// Validate checks the backup settings when the feature is enabled.
func (b BackupConfig) Validate() error {
	if !b.Enabled {
		return nil
	}
	var errs []error
	if strings.TrimSpace(b.Endpoint) == "" {
		errs = append(errs, errors.New("backup s3 endpoint is required"))
	} else if strings.Contains(b.Endpoint, "://") || strings.HasSuffix(b.Endpoint, "/") {
		errs = append(errs, errors.New("backup s3 endpoint must be host[:port] without a scheme"))
	}
	if strings.TrimSpace(b.Bucket) == "" {
		errs = append(errs, errors.New("backup s3 bucket is required"))
	}
	if strings.TrimSpace(b.AccessKey) == "" || strings.TrimSpace(b.SecretKey) == "" {
		errs = append(errs, errors.New("backup s3 credentials are required"))
	}
	if b.Prefix != strings.Trim(b.Prefix, "/") || strings.Contains(b.Prefix, "//") {
		errs = append(errs, errors.New("backup s3 prefix must not contain leading, trailing or repeated slashes"))
	}
	if strings.TrimSpace(b.Schedule) == "" {
		errs = append(errs, errors.New("backup schedule is required"))
	}
	if b.Timeout <= 0 {
		errs = append(errs, errors.New("backup timeout must be positive"))
	}
	if b.Retention.MaxSnapshots < 0 {
		errs = append(errs, errors.New("backup retention max snapshots must not be negative"))
	}
	if b.Retention.MaxAge < 0 {
		errs = append(errs, errors.New("backup retention max age must not be negative"))
	}
	if b.Retention.MinSnapshots < 1 {
		errs = append(errs, errors.New("backup retention min snapshots must be at least 1"))
	}
	if b.Retention.MaxSnapshots > 0 && b.Retention.MinSnapshots > b.Retention.MaxSnapshots {
		errs = append(errs, errors.New("backup retention min snapshots must not exceed max snapshots"))
	}
	switch b.SSE {
	case "", "none", "AES256":
	case "aws:kms":
		if strings.TrimSpace(b.KMSKey) == "" {
			errs = append(errs, errors.New("backup s3 kms key is required for aws:kms"))
		}
	default:
		errs = append(errs, fmt.Errorf("unsupported backup sse %q", b.SSE))
	}
	if b.CAFile != "" {
		if _, err := os.Stat(b.CAFile); err != nil {
			errs = append(errs, fmt.Errorf("backup s3 ca file: %w", err))
		}
	}
	return errors.Join(errs...)
}

// Validate checks the Argo refresh settings when the feature is enabled.
func (a ArgoConfig) Validate() error {
	if !a.RefreshEnabled {
		return nil
	}
	var errs []error
	u, err := url.Parse(strings.TrimSpace(a.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, errors.New("argocd url must be an absolute http(s) URL"))
	}
	if strings.TrimSpace(a.Token) == "" {
		errs = append(errs, errors.New("argocd token is required when refresh is enabled"))
	}
	if strings.TrimSpace(a.AppNamespace) == "" {
		errs = append(errs, errors.New("argocd app namespace is required"))
	}
	if a.Debounce <= 0 {
		errs = append(errs, errors.New("argocd refresh debounce must be positive"))
	}
	if a.Concurrency <= 0 {
		errs = append(errs, errors.New("argocd refresh concurrency must be positive"))
	}
	if a.Timeout <= 0 {
		errs = append(errs, errors.New("argocd refresh timeout must be positive"))
	}
	if a.Retries < 0 {
		errs = append(errs, errors.New("argocd refresh retries must not be negative"))
	}
	if a.SyncEnabled && a.SyncTimeout <= 0 {
		errs = append(errs, errors.New("argocd refresh sync timeout must be positive"))
	}
	if a.CAFile != "" {
		if _, err := os.Stat(a.CAFile); err != nil {
			errs = append(errs, fmt.Errorf("argocd ca file: %w", err))
		}
	}
	return errors.Join(errs...)
}

// Validate reports every missing or invalid required setting at once.
func (c Config) Validate() error {
	if c.InitKey {
		if c.KeyFile == "" {
			return errors.New("key-file is required for --init-key")
		}
		return nil
	}
	var errs []error
	if c.Listen == "" {
		errs = append(errs, errors.New("listen is required"))
	}
	if normalized, err := normalizeBasePath(c.BasePath); err != nil {
		errs = append(errs, err)
	} else if normalized != c.BasePath {
		errs = append(errs, errors.New("base path must be normalized (no trailing slash or root slash)"))
	}
	if c.DataDir == "" {
		errs = append(errs, errors.New("data-dir is required"))
	}
	if c.KeyFile == "" {
		errs = append(errs, errors.New("key-file is required"))
	}
	switch c.KeySource {
	case "", "file":
	case "anchorage":
		if c.AnchorageURL == "" {
			errs = append(errs, errors.New("anchorage-url is required for key-source=anchorage"))
		}
		if c.AnchorageToken == "" && c.AnchorageTokenFile == "" {
			errs = append(errs, errors.New("anchorage-token or anchorage-token-file is required for key-source=anchorage"))
		}
	default:
		errs = append(errs, fmt.Errorf("unknown key source %q", c.KeySource))
	}
	if len(c.Token) < MinTokenLength {
		errs = append(errs, fmt.Errorf("token is required and must be at least %d bytes", MinTokenLength))
	}
	if c.Audit.MaxEvents <= 0 {
		errs = append(errs, errors.New("audit max events must be positive"))
	}
	if c.Audit.MaxAge <= 0 {
		errs = append(errs, errors.New("audit max age must be positive"))
	}
	if c.RaftEnabled {
		if c.RaftID == "" {
			errs = append(errs, errors.New("raft-id is required when Raft is enabled"))
		}
		if c.RaftAdvertise == "" {
			errs = append(errs, errors.New("raft-advertise is required when Raft is enabled"))
		}
		tlsSet := 0
		for _, value := range []string{c.RaftTLSCert, c.RaftTLSKey, c.RaftTLSCA} {
			if value != "" {
				tlsSet++
			}
		}
		if tlsSet != 0 && tlsSet != 3 {
			errs = append(errs, errors.New("raft TLS requires certificate, key and CA together"))
		}
	} else if c.RaftSingle || c.RaftBootstrap {
		errs = append(errs, errors.New("raft flags require raft-enabled"))
	}
	if c.PasswordAuth.Enabled {
		if c.PasswordAuth.SessionTTL <= 0 {
			errs = append(errs, errors.New("auth password session ttl must be positive"))
		}
		if c.PasswordAuth.LockoutThreshold <= 0 {
			errs = append(errs, errors.New("auth password lockout threshold must be positive"))
		}
		if c.PasswordAuth.LockoutWindow <= 0 {
			errs = append(errs, errors.New("auth password lockout window must be positive"))
		}
	}
	if err := c.Argo.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Backup.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.KeyEscrow.Validate(); err != nil {
		errs = append(errs, err)
	}
	if c.Backup.Enabled && c.KeyEscrow.Enabled && c.Backup.Bucket == c.KeyEscrow.Bucket && c.Backup.Endpoint == c.KeyEscrow.Endpoint {
		errs = append(errs, errors.New("key escrow must use a different bucket from data backups"))
	}
	return errors.Join(errs...)
}

// Redacted returns the effective configuration without the token value.
func (c Config) Redacted() map[string]string {
	token := "unset"
	if c.Token != "" {
		token = "set"
	}
	accessKey := "unset"
	if c.Backup.AccessKey != "" {
		accessKey = "set"
	}
	secretKey := "unset"
	if c.Backup.SecretKey != "" {
		secretKey = "set"
	}
	keyEscrowAccess := "unset"
	if c.KeyEscrow.AccessKey != "" {
		keyEscrowAccess = "set"
	}
	keyEscrowSecret := "unset"
	if c.KeyEscrow.SecretKey != "" {
		keyEscrowSecret = "set"
	}
	argoToken := "unset"
	if c.Argo.Token != "" {
		argoToken = "set"
	}
	anchorageToken := "unset"
	if c.AnchorageToken != "" || c.AnchorageTokenFile != "" {
		anchorageToken = "set"
	}
	return map[string]string{
		"listen":                          c.Listen,
		"base_path":                       c.BasePath,
		"data_dir":                        c.DataDir,
		"key_file":                        c.KeyFile,
		"key_source":                      c.KeySource,
		"anchorage_url":                   c.AnchorageURL,
		"token":                           token,
		"log_level":                       c.LogLevel,
		"audit.max_events":                fmt.Sprintf("%d", c.Audit.MaxEvents),
		"audit.max_age":                   c.Audit.MaxAge.String(),
		"argocd.refresh_enabled":          fmt.Sprintf("%t", c.Argo.RefreshEnabled),
		"argocd.url":                      c.Argo.URL,
		"argocd.app_namespace":            c.Argo.AppNamespace,
		"argocd.ca_file":                  c.Argo.CAFile,
		"argocd.insecure_skip_tls_verify": fmt.Sprintf("%t", c.Argo.InsecureSkipVerify),
		"argocd.debounce":                 c.Argo.Debounce.String(),
		"argocd.concurrency":              fmt.Sprintf("%d", c.Argo.Concurrency),
		"argocd.timeout":                  c.Argo.Timeout.String(),
		"argocd.retries":                  fmt.Sprintf("%d", c.Argo.Retries),
		"argocd.refresh.sync":             fmt.Sprintf("%t", c.Argo.SyncEnabled),
		"argocd.refresh.sync_timeout":     c.Argo.SyncTimeout.String(),
		"argocd.token":                    argoToken,
		"anchorage_token":                 anchorageToken,
		"raft_enabled":                    fmt.Sprintf("%t", c.RaftEnabled),
		"raft_id":                         c.RaftID,
		"raft_bind":                       c.RaftBind,
		"raft_bootstrap":                  fmt.Sprintf("%t", c.RaftBootstrap),
		"raft_single":                     fmt.Sprintf("%t", c.RaftSingle),
		"backup.enabled":                  fmt.Sprintf("%t", c.Backup.Enabled),
		"backup.endpoint":                 c.Backup.Endpoint,
		"backup.bucket":                   c.Backup.Bucket,
		"backup.region":                   c.Backup.Region,
		"backup.prefix":                   c.Backup.Prefix,
		"backup.path_style":               fmt.Sprintf("%t", c.Backup.PathStyle),
		"backup.secure":                   fmt.Sprintf("%t", c.Backup.Secure),
		"backup.ca_file":                  c.Backup.CAFile,
		"backup.insecure_skip_verify":     fmt.Sprintf("%t", c.Backup.InsecureSkipVerify),
		"backup.sse":                      c.Backup.SSE,
		"backup.schedule":                 c.Backup.Schedule,
		"backup.timeout":                  c.Backup.Timeout.String(),
		"backup.retention.max_snapshots":  fmt.Sprintf("%d", c.Backup.Retention.MaxSnapshots),
		"backup.retention.max_age":        c.Backup.Retention.MaxAge.String(),
		"backup.retention.min_snapshots":  fmt.Sprintf("%d", c.Backup.Retention.MinSnapshots),
		"backup.access_key":               accessKey,
		"backup.secret_key":               secretKey,
		"key_escrow.enabled":              fmt.Sprintf("%t", c.KeyEscrow.Enabled),
		"key_escrow.recipient":            c.KeyEscrow.Recipient,
		"key_escrow.endpoint":             c.KeyEscrow.Endpoint,
		"key_escrow.bucket":               c.KeyEscrow.Bucket,
		"key_escrow.region":               c.KeyEscrow.Region,
		"key_escrow.prefix":               c.KeyEscrow.Prefix,
		"key_escrow.path_style":           fmt.Sprintf("%t", c.KeyEscrow.PathStyle),
		"key_escrow.secure":               fmt.Sprintf("%t", c.KeyEscrow.Secure),
		"key_escrow.ca_file":              c.KeyEscrow.CAFile,
		"key_escrow.insecure_skip_verify": fmt.Sprintf("%t", c.KeyEscrow.InsecureSkipVerify),
		"key_escrow.sse":                  c.KeyEscrow.SSE,
		"key_escrow.access_key":           keyEscrowAccess,
		"key_escrow.secret_key":           keyEscrowSecret,
	}
}

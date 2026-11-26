// Package config resolves backend configuration with the precedence
// flags > environment > file > defaults and produces a redacted summary safe to
// log at startup.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// MinTokenLength is the minimum accepted bearer token length.
const MinTokenLength = 16

// Config is the resolved backend configuration.
type Config struct {
	Listen    string
	DataDir   string
	KeyFile   string
	Token     string
	TokenFile string
	LogLevel  string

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
	fs.String("data-dir", "", "directory holding the data store")
	fs.String("key-file", "", "path to the Tink keyset file")
	fs.String("token", "", "bearer token accepted from API clients")
	fs.String("token-file", "", "file containing the bearer token")
	fs.String("log-level", "", "log level: debug, info, warn or error")
	fs.Bool("raft-enabled", false, "replicate the store with Raft")
	fs.String("raft-id", "", "Raft server id (defaults to the hostname)")
	fs.String("raft-bind", "", "Raft listen address")
	fs.String("raft-advertise", "", "Raft address advertised to peers")
	fs.String("raft-peers", "", "comma-separated peer list as id@address")
	fs.String("raft-probe-urls", "", "comma-separated peer API URLs used before bootstrap")
	fs.Bool("raft-bootstrap", false, "allow this node to bootstrap the cluster")
	fs.Bool("raft-single", false, "bootstrap a single-node cluster for development")
	fs.String("raft-tls-cert", "", "peer TLS certificate")
	fs.String("raft-tls-key", "", "peer TLS private key")
	fs.String("raft-tls-ca", "", "peer TLS CA bundle")
	fs.Bool("init-key", false, "generate the keyset and exit")
	return fs
}

// Load resolves configuration from fs, the environment and an optional file.
func Load(fs *pflag.FlagSet) (Config, error) {
	v := viper.New()
	v.SetDefault("listen", "127.0.0.1:8080")
	v.SetDefault("data_dir", "")
	v.SetDefault("key_file", "")
	v.SetDefault("token", "")
	v.SetDefault("token_file", "")
	v.SetDefault("log_level", "info")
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
	v.SetDefault("init_key", false)

	v.SetEnvPrefix("ANS")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	v.AutomaticEnv()

	if path, err := fs.GetString("config"); err == nil && path != "" {
		v.SetConfigFile(path)
		if err := v.ReadInConfig(); err != nil {
			return Config{}, fmt.Errorf("read config %s: %w", path, err)
		}
	}

	bindings := []struct{ flag, key string }{
		{"listen", "listen"},
		{"data-dir", "data_dir"},
		{"key-file", "key_file"},
		{"token", "token"},
		{"token-file", "token_file"},
		{"log-level", "log_level"},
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
		{"init-key", "init_key"},
	}
	for _, b := range bindings {
		if err := v.BindPFlag(b.key, fs.Lookup(b.flag)); err != nil {
			return Config{}, fmt.Errorf("bind %s: %w", b.key, err)
		}
	}

	cfg := Config{
		Listen:    v.GetString("listen"),
		DataDir:   v.GetString("data_dir"),
		KeyFile:   v.GetString("key_file"),
		Token:     v.GetString("token"),
		TokenFile: v.GetString("token_file"),
		LogLevel:  v.GetString("log_level"),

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
	return cfg, nil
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
	if c.DataDir == "" {
		errs = append(errs, errors.New("data-dir is required"))
	}
	if c.KeyFile == "" {
		errs = append(errs, errors.New("key-file is required"))
	}
	if len(c.Token) < MinTokenLength {
		errs = append(errs, fmt.Errorf("token is required and must be at least %d bytes", MinTokenLength))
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
	return errors.Join(errs...)
}

// Redacted returns the effective configuration without the token value.
func (c Config) Redacted() map[string]string {
	token := "unset"
	if c.Token != "" {
		token = "set"
	}
	return map[string]string{
		"listen":         c.Listen,
		"data_dir":       c.DataDir,
		"key_file":       c.KeyFile,
		"token":          token,
		"log_level":      c.LogLevel,
		"raft_enabled":   fmt.Sprintf("%t", c.RaftEnabled),
		"raft_id":        c.RaftID,
		"raft_bind":      c.RaftBind,
		"raft_bootstrap": fmt.Sprintf("%t", c.RaftBootstrap),
		"raft_single":    fmt.Sprintf("%t", c.RaftSingle),
	}
}

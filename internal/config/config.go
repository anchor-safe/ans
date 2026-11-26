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
	return errors.Join(errs...)
}

// Redacted returns the effective configuration without the token value.
func (c Config) Redacted() map[string]string {
	token := "unset"
	if c.Token != "" {
		token = "set"
	}
	return map[string]string{
		"listen":    c.Listen,
		"data_dir":  c.DataDir,
		"key_file":  c.KeyFile,
		"token":     token,
		"log_level": c.LogLevel,
	}
}

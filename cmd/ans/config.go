package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"

	"github.com/anchor-safe/ans/internal/client"
)

type globals struct {
	backend   string
	token     string
	tokenFile string
	config    string
}

type settings struct {
	Backend string
	Token   string
}

// resolve applies flags > ANS_* environment > config file > defaults.
func (g *globals) resolve() (settings, error) {
	v := viper.New()
	v.SetDefault("backend", "http://127.0.0.1:8080")
	v.SetDefault("token", "")
	v.SetDefault("token_file", "")
	v.SetEnvPrefix("ANS")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	v.AutomaticEnv()

	if g.config != "" {
		v.SetConfigFile(g.config)
		if err := v.ReadInConfig(); err != nil {
			return settings{}, fmt.Errorf("read config %s: %w", g.config, err)
		}
	}

	backend := firstNonEmpty(g.backend, v.GetString("backend"))
	token := firstNonEmpty(g.token, v.GetString("token"))
	tokenFile := firstNonEmpty(g.tokenFile, v.GetString("token_file"))
	if token == "" && tokenFile != "" {
		raw, err := os.ReadFile(tokenFile)
		if err != nil {
			return settings{}, fmt.Errorf("read token file: %w", err)
		}
		token = strings.TrimSpace(string(raw))
	}
	if token == "" {
		return settings{}, errors.New("a token is required: use --token, --token-file, ANS_TOKEN or a config file")
	}
	if backend == "" {
		return settings{}, errors.New("a backend URL is required")
	}
	return settings{Backend: backend, Token: token}, nil
}

func (g *globals) client() (*client.Client, error) {
	resolved, err := g.resolve()
	if err != nil {
		return nil, err
	}
	return client.New(resolved.Backend, resolved.Token)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/anchor-safe/ans/internal/config"
	"github.com/anchor-safe/ans/internal/crypto"
)

const (
	anchorageFetchTimeout = 10 * time.Minute
	anchorageBodyLimit    = 1 << 20
)

var anchorageRetryInterval = 2 * time.Second

// loadKeyRing loads the keyset from the configured source. With Anchorage the
// fetched keyset is written to a 0600 file under --key-file first, so backups,
// escrow and the existing rotation tooling keep one path. In Kubernetes that
// path must be a memory-backed volume.
func loadKeyRing(ctx context.Context, cfg config.Config, logger *slog.Logger) (*crypto.KeyRing, error) {
	if cfg.KeySource == "anchorage" {
		if err := fetchAnchorageKeyset(ctx, cfg, logger); err != nil {
			return nil, err
		}
	}
	return crypto.Load(cfg.KeyFile)
}

func fetchAnchorageKeyset(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	token, err := anchorageToken(cfg)
	if err != nil {
		return err
	}
	client, err := anchorageClient(cfg.AnchorageCA)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, anchorageFetchTimeout)
	defer cancel()
	deadline := time.Now().Add(anchorageFetchTimeout)
	var lastErr error
	for {
		raw, version, err := fetchKeysetOnce(ctx, client, cfg.AnchorageURL, token)
		if err == nil {
			primary, ids, inspectErr := crypto.InspectKeyset(raw)
			if inspectErr != nil {
				return fmt.Errorf("anchorage returned an invalid keyset: %w", inspectErr)
			}
			if err := writeKeysetFile(cfg.KeyFile, raw); err != nil {
				return err
			}
			logger.Info("keyset fetched from anchorage", "version", version, "primary_key_id", primary, "key_ids", len(ids))
			return nil
		}
		lastErr = err
		if errors.Is(err, errAnchorageAuth) {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("fetch keyset from anchorage: %w", lastErr)
		}
		logger.Warn("anchorage is not serving the keyset yet; retrying", "error", err)
		select {
		case <-ctx.Done():
			return fmt.Errorf("fetch keyset from anchorage: %w", lastErr)
		case <-time.After(anchorageRetryInterval):
		}
	}
}

var errAnchorageAuth = errors.New("anchorage rejected the token")

func fetchKeysetOnce(ctx context.Context, client *http.Client, baseURL, token string) ([]byte, string, error) {
	endpoint := strings.TrimSuffix(baseURL, "/") + "/v1/anchorage/keyset"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("anchorage request: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, "", errAnchorageAuth
	case http.StatusConflict:
		return nil, "", errors.New("anchorage is moored")
	default:
		return nil, "", fmt.Errorf("anchorage returned HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, anchorageBodyLimit))
	if err != nil {
		return nil, "", fmt.Errorf("read keyset: %w", err)
	}
	if len(raw) == 0 {
		return nil, "", errors.New("anchorage returned an empty keyset")
	}
	return raw, resp.Header.Get("X-Ans-Anchorage-Version"), nil
}

func anchorageToken(cfg config.Config) (string, error) {
	token := strings.TrimSpace(cfg.AnchorageToken)
	if token == "" && cfg.AnchorageTokenFile != "" {
		raw, err := os.ReadFile(cfg.AnchorageTokenFile)
		if err != nil {
			return "", fmt.Errorf("read anchorage token: %w", err)
		}
		token = strings.TrimSpace(string(raw))
	}
	if token == "" {
		return "", errors.New("anchorage token is required")
	}
	return token, nil
}

func anchorageClient(caFile string) (*http.Client, error) {
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile != "" {
		raw, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read anchorage CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(raw) {
			return nil, errors.New("anchorage CA bundle contains no certificates")
		}
		tlsConfig.RootCAs = pool
	}
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{TLSClientConfig: tlsConfig},
	}, nil
}

func writeKeysetFile(path string, raw []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create keyset directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".master-key-*")
	if err != nil {
		return fmt.Errorf("create keyset file: %w", err)
	}
	tempPath := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("set keyset permissions: %w", err)
	}
	if _, err := temp.Write(raw); err != nil {
		cleanup()
		return fmt.Errorf("write keyset: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync keyset: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("close keyset: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("install keyset: %w", err)
	}
	return nil
}

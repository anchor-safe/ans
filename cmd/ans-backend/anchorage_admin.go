package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/config"
)

// anchorageAdminClient reads Anchorage custody status and envelope backup
// metadata through the Anchorage service's bearer-authenticated API.
type anchorageAdminClient struct {
	baseURL string
	token   string
	client  *http.Client
}

func newAnchorageAdminClient(cfg config.Config) (*anchorageAdminClient, error) {
	token, err := anchorageToken(cfg)
	if err != nil {
		return nil, err
	}
	client, err := anchorageClient(cfg.AnchorageCA)
	if err != nil {
		return nil, err
	}
	return &anchorageAdminClient{
		baseURL: strings.TrimSuffix(cfg.AnchorageURL, "/"),
		token:   token,
		client:  client,
	}, nil
}

func (c *anchorageAdminClient) Status(ctx context.Context) (api.AnchorageStatus, error) {
	var raw struct {
		State       string `json:"state"`
		Initialized bool   `json:"initialized"`
		Version     uint64 `json:"version"`
		Backup      *struct {
			LastAt    time.Time `json:"last_at"`
			LastError string    `json:"last_error"`
		} `json:"backup"`
	}
	if err := c.get(ctx, "/v1/anchorage/status", &raw); err != nil {
		return api.AnchorageStatus{}, err
	}
	out := api.AnchorageStatus{
		Enabled:     true,
		State:       raw.State,
		Initialized: raw.Initialized,
		Version:     raw.Version,
		Backup:      &api.AnchorageBackupStatus{Enabled: false},
	}
	if raw.Backup != nil {
		out.Backup.Enabled = true
		out.Backup.LastError = raw.Backup.LastError
		if !raw.Backup.LastAt.IsZero() {
			lastAt := raw.Backup.LastAt.UTC()
			out.Backup.LastAt = &lastAt
		}
	}
	return out, nil
}

func (c *anchorageAdminClient) Backups(ctx context.Context) ([]api.AnchorageBackupObject, error) {
	var raw struct {
		Objects []api.AnchorageBackupObject `json:"objects"`
	}
	if err := c.get(ctx, "/v1/anchorage/backups", &raw); err != nil {
		return nil, err
	}
	if raw.Objects == nil {
		raw.Objects = []api.AnchorageBackupObject{}
	}
	return raw.Objects, nil
}

func (c *anchorageAdminClient) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("build anchorage request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("anchorage request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var envelope struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = json.Unmarshal(raw, &envelope)
		if resp.StatusCode == http.StatusServiceUnavailable && envelope.Error.Code == "backup_disabled" {
			return api.ErrAnchorageBackupDisabled
		}
		message := strings.TrimSpace(envelope.Error.Message)
		if message == "" {
			message = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("anchorage %s: %s", path, message)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out); err != nil {
		return fmt.Errorf("decode anchorage response: %w", err)
	}
	return nil
}

var _ api.AnchorageService = (*anchorageAdminClient)(nil)

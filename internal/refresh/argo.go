package refresh

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anchor-safe/ans/internal/store"
)

// ArgoClient calls the Argo CD application API.
type ArgoClient struct {
	BaseURL      string
	Token        string
	AppNamespace string
	HTTP         *http.Client
}

// NewArgoClient returns a client with a bounded HTTP timeout.
func NewArgoClient(baseURL, token, appNamespace string, httpClient *http.Client) *ArgoClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &ArgoClient{
		BaseURL:      strings.TrimRight(baseURL, "/"),
		Token:        token,
		AppNamespace: appNamespace,
		HTTP:         httpClient,
	}
}

// Sync requests an apply-only sync for one application. It never sends a
// secret value and leaves prune/force/replace disabled so existing resources
// are updated in place.
func (c *ArgoClient) Sync(ctx context.Context, app store.AppRef) error {
	if c == nil || c.BaseURL == "" {
		return fmt.Errorf("argo client is not configured")
	}
	u, err := url.Parse(c.BaseURL + "/api/v1/applications/" + url.PathEscape(app.AppName) + "/sync")
	if err != nil {
		return fmt.Errorf("build argo URL: %w", err)
	}
	query := u.Query()
	namespace := app.AppNamespace
	if namespace == "" {
		namespace = c.AppNamespace
	}
	if namespace != "" {
		query.Set("appNamespace", namespace)
	}
	u.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewBufferString(`{"prune":false,"dryRun":false}`))
	if err != nil {
		return fmt.Errorf("build argo request: %w", err)
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call argo: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &StatusError{Status: resp.StatusCode, Message: strings.TrimSpace(resp.Status)}
	}
	return nil
}

// Refresh requests a hard refresh for one application. It never sends a secret
// value.
func (c *ArgoClient) Refresh(ctx context.Context, app store.AppRef) error {
	if c == nil || c.BaseURL == "" {
		return fmt.Errorf("argo client is not configured")
	}
	u, err := url.Parse(c.BaseURL + "/api/v1/applications/" + url.PathEscape(app.AppName))
	if err != nil {
		return fmt.Errorf("build argo URL: %w", err)
	}
	query := u.Query()
	query.Set("refresh", "hard")
	namespace := app.AppNamespace
	if namespace == "" {
		namespace = c.AppNamespace
	}
	if namespace != "" {
		query.Set("appNamespace", namespace)
	}
	u.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf("build argo request: %w", err)
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Accept", "application/json")
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call argo: %w", err)
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if readErr != nil {
		return fmt.Errorf("read argo response: %w", readErr)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &StatusError{Status: resp.StatusCode, Message: strings.TrimSpace(resp.Status)}
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	var appResponse struct {
		Status struct {
			Conditions []struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"conditions"`
		} `json:"status"`
	}
	if err := json.Unmarshal(body, &appResponse); err != nil {
		return fmt.Errorf("decode argo response: %w", err)
	}
	for _, condition := range appResponse.Status.Conditions {
		switch condition.Type {
		case "ComparisonError", "InvalidSpecError":
			return &RefreshError{Message: condition.Message}
		}
	}
	return nil
}

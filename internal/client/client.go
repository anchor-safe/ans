// Package client is the typed HTTP client used by the CLI and, later, by the
// Argo CD config management plugin.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Error is an API error response.
type Error struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
}

func (e *Error) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("%s (%s, HTTP %d)", e.Message, e.Code, e.Status)
	}
	return fmt.Sprintf("%s (HTTP %d)", e.Code, e.Status)
}

// IsNotFound reports whether err is a 404 API error.
func IsNotFound(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

// IsUnauthenticated reports whether err is a 401 API error.
func IsUnauthenticated(err error) bool {
	var apiErr *Error
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized
}

// Ref is one project/field reference.
type Ref struct {
	Project string
	Field   string
}

// ProjectSummary is a value-free project listing entry.
type ProjectSummary struct {
	Name     string `json:"name"`
	Revision uint64 `json:"revision"`
}

// Project is a project with all field values revealed.
type Project struct {
	Name     string
	Revision uint64
	Fields   map[string]string
}

// Client talks to an Anchor Safe backend.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// New validates the backend URL and returns a client.
func New(base, token string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("invalid backend URL %q", base)
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	return &Client{
		base:  u.String(),
		token: token,
		http:  &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// PutField stores a value and returns the new project revision.
func (c *Client) PutField(ctx context.Context, project, field, value string) (uint64, error) {
	var out struct {
		Revision uint64 `json:"revision"`
	}
	path := "/v1/projects/" + url.PathEscape(project) + "/fields/" + url.PathEscape(field)
	if err := c.do(ctx, http.MethodPut, path, map[string]string{"value": value}, &out); err != nil {
		return 0, err
	}
	return out.Revision, nil
}

// GetField reveals one value.
func (c *Client) GetField(ctx context.Context, project, field string) (string, uint64, error) {
	var out struct {
		Value    string `json:"value"`
		Revision uint64 `json:"revision"`
	}
	path := "/v1/projects/" + url.PathEscape(project) + "/fields/" + url.PathEscape(field)
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return "", 0, err
	}
	return out.Value, out.Revision, nil
}

// DeleteField removes a field.
func (c *Client) DeleteField(ctx context.Context, project, field string) error {
	path := "/v1/projects/" + url.PathEscape(project) + "/fields/" + url.PathEscape(field)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// ListProjects returns project summaries without values.
func (c *Client) ListProjects(ctx context.Context) ([]ProjectSummary, error) {
	var out struct {
		Projects []ProjectSummary `json:"projects"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/projects", nil, &out); err != nil {
		return nil, err
	}
	return out.Projects, nil
}

// GetProject reveals a whole project.
func (c *Client) GetProject(ctx context.Context, project string) (Project, error) {
	var out struct {
		Project  string            `json:"project"`
		Revision uint64            `json:"revision"`
		Fields   map[string]string `json:"fields"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/projects/"+url.PathEscape(project), nil, &out); err != nil {
		return Project{}, err
	}
	return Project{Name: out.Project, Revision: out.Revision, Fields: out.Fields}, nil
}

// Resolve returns all requested values or an error listing the missing ones.
func (c *Client) Resolve(ctx context.Context, refs []Ref) (map[string]string, error) {
	type wireRef struct {
		Project string `json:"project"`
		Field   string `json:"field"`
	}
	body := struct {
		Refs []wireRef `json:"refs"`
	}{Refs: make([]wireRef, 0, len(refs))}
	for _, ref := range refs {
		body.Refs = append(body.Refs, wireRef{Project: ref.Project, Field: ref.Field})
	}
	var out struct {
		Values map[string]string `json:"values"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/resolve", body, &out); err != nil {
		return nil, err
	}
	return out.Values, nil
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("call backend: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return decodeError(resp)
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

func decodeError(resp *http.Response) error {
	var envelope struct {
		Error struct {
			Code    string         `json:"code"`
			Message string         `json:"message"`
			Details map[string]any `json:"details"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil || envelope.Error.Code == "" {
		return &Error{Status: resp.StatusCode, Code: "internal", Message: http.StatusText(resp.StatusCode)}
	}
	return &Error{
		Status:  resp.StatusCode,
		Code:    envelope.Error.Code,
		Message: envelope.Error.Message,
		Details: envelope.Error.Details,
	}
}

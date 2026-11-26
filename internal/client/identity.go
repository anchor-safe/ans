package client

import (
	"context"
	"net/http"
	"net/url"
	"time"
)

// Me is the caller's effective access.
type Me struct {
	Name     string            `json:"name"`
	Root     bool              `json:"root"`
	Admin    bool              `json:"admin"`
	Bindings map[string]string `json:"bindings"`
}

// Identity is identity metadata without any token material.
type Identity struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Admin     bool              `json:"admin"`
	Bindings  map[string]string `json:"bindings"`
	CreatedAt time.Time         `json:"created_at"`
}

// CreatedIdentity is returned once, including the token secret.
type CreatedIdentity struct {
	Identity
	Token string `json:"token"`
}

// Me returns the caller's permissions.
func (c *Client) Me(ctx context.Context) (Me, error) {
	var out Me
	if err := c.do(ctx, http.MethodGet, "/v1/me", nil, &out); err != nil {
		return Me{}, err
	}
	return out, nil
}

// ListIdentities returns identity metadata. Admin only.
func (c *Client) ListIdentities(ctx context.Context) ([]Identity, error) {
	var out struct {
		Identities []Identity `json:"identities"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/identities", nil, &out); err != nil {
		return nil, err
	}
	return out.Identities, nil
}

// CreateIdentity creates an identity and returns its token once. Admin only.
func (c *Client) CreateIdentity(ctx context.Context, name string, admin bool, bindings map[string]string) (CreatedIdentity, error) {
	body := map[string]any{"name": name, "admin": admin, "bindings": bindings}
	var out CreatedIdentity
	if err := c.do(ctx, http.MethodPost, "/v1/identities", body, &out); err != nil {
		return CreatedIdentity{}, err
	}
	return out, nil
}

// UpdateIdentity changes name, admin flag or bindings. Admin only.
func (c *Client) UpdateIdentity(ctx context.Context, id, name string, admin bool, bindings map[string]string) (Identity, error) {
	body := map[string]any{"name": name, "admin": admin, "bindings": bindings}
	var out Identity
	if err := c.do(ctx, http.MethodPut, "/v1/identities/"+url.PathEscape(id), body, &out); err != nil {
		return Identity{}, err
	}
	return out, nil
}

// DeleteIdentity revokes an identity. Admin only.
func (c *Client) DeleteIdentity(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/identities/"+url.PathEscape(id), nil, nil)
}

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
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Admin           bool              `json:"admin"`
	CanRegisterApps bool              `json:"can_register_apps"`
	Bindings        map[string]string `json:"bindings"`
	CreatedAt       time.Time         `json:"created_at"`
	ExpiresAt       *time.Time        `json:"expires_at"`
	Expired         bool              `json:"expired"`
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

// CreateIdentity creates an identity and returns its token once. expiresIn is
// in seconds; nil uses the server default and zero means never expires.
func (c *Client) CreateIdentity(ctx context.Context, name string, admin bool, bindings map[string]string, expiresIn *int64) (CreatedIdentity, error) {
	return c.CreateIdentityWithCapabilities(ctx, name, admin, false, bindings, expiresIn)
}

// CreateIdentityWithCapabilities additionally grants the refresh-registration
// capability. It is additive to CreateIdentity for callers that need it.
func (c *Client) CreateIdentityWithCapabilities(ctx context.Context, name string, admin, canRegisterApps bool, bindings map[string]string, expiresIn *int64) (CreatedIdentity, error) {
	body := map[string]any{"name": name, "admin": admin, "can_register_apps": canRegisterApps, "bindings": bindings}
	if expiresIn != nil {
		body["expires_in"] = *expiresIn
	}
	var out CreatedIdentity
	if err := c.do(ctx, http.MethodPost, "/v1/identities", body, &out); err != nil {
		return CreatedIdentity{}, err
	}
	return out, nil
}

// UpdateIdentity changes name, admin flag or bindings. Admin only. The expiry
// is preserved because expires_in is omitted.
func (c *Client) UpdateIdentity(ctx context.Context, id, name string, admin bool, bindings map[string]string) (Identity, error) {
	body := map[string]any{"name": name, "admin": admin, "bindings": bindings}
	var out Identity
	if err := c.do(ctx, http.MethodPut, "/v1/identities/"+url.PathEscape(id), body, &out); err != nil {
		return Identity{}, err
	}
	return out, nil
}

// RotateIdentity replaces an identity token and returns the new one once.
// expiresIn is in seconds; nil preserves the current expiry mode.
func (c *Client) RotateIdentity(ctx context.Context, id string, expiresIn *int64) (CreatedIdentity, error) {
	body := map[string]any{}
	if expiresIn != nil {
		body["expires_in"] = *expiresIn
	}
	var out CreatedIdentity
	if err := c.do(ctx, http.MethodPost, "/v1/identities/"+url.PathEscape(id)+"/rotate", body, &out); err != nil {
		return CreatedIdentity{}, err
	}
	return out, nil
}

// DeleteIdentity revokes an identity. Admin only.
func (c *Client) DeleteIdentity(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/v1/identities/"+url.PathEscape(id), nil, nil)
}

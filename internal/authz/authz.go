// Package authz defines identities, roles and the authorization decisions used
// by the API. It owns no persistence: stores implement its interfaces.
package authz

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anchor-safe/ans/internal/model"
)

// Role is a role granted on a project or on one secret.
type Role string

const (
	// RoleViewer may list, read and reveal values in bound projects or secrets.
	RoleViewer Role = "viewer"
	// RoleEditor may also create, replace and delete secrets and fields.
	RoleEditor Role = "editor"

	scopeSeparator = "/"
)

// Valid reports whether r is a supported role.
func (r Role) Valid() bool { return r == RoleViewer || r == RoleEditor }

func (r Role) rank() int {
	switch r {
	case RoleEditor:
		return 2
	case RoleViewer:
		return 1
	default:
		return 0
	}
}

func strongest(a, b Role) Role {
	if b.rank() > a.rank() {
		return b
	}
	return a
}

// SecretScope returns the binding key for one secret.
func SecretScope(project, secret string) string {
	return project + scopeSeparator + secret
}

// ParseScope splits a binding scope into a project or a project/secret pair.
// It rejects extra separators, empty segments and invalid names.
func ParseScope(scope string) (project, secret string, ok bool) {
	if strings.Count(scope, scopeSeparator) > 1 {
		return "", "", false
	}
	if index := strings.Index(scope, scopeSeparator); index >= 0 {
		project, secret = scope[:index], scope[index+1:]
		if !model.ValidProject(project) || !model.ValidSecret(secret) {
			return "", "", false
		}
		return project, secret, true
	}
	if !model.ValidProject(scope) {
		return "", "", false
	}
	return scope, "", true
}

// Identity is a replicated caller record. Only a token hash is stored.
type Identity struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Admin           bool            `json:"admin"`
	DefaultViewer   bool            `json:"default_viewer,omitempty"`
	CanRegisterApps bool            `json:"can_register_apps,omitempty"`
	Bindings        map[string]Role `json:"bindings,omitempty"`
	TokenHash       string          `json:"token_hash,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	ExpiresAt       *time.Time      `json:"expires_at,omitempty"`
}

const (
	// DefaultTokenTTL is the lifetime of a new finite token.
	DefaultTokenTTL = 90 * 24 * time.Hour
	// MaxTokenTTL is the longest accepted finite lifetime.
	MaxTokenTTL = 10 * 365 * 24 * time.Hour
)

// ErrInvalidTokenTTL is returned for a negative or overly long token lifetime.
var ErrInvalidTokenTTL = errors.New("invalid token ttl")

// Expired reports whether the identity's token is no longer valid at now.
// A nil ExpiresAt means the token never expires.
func (i Identity) Expired(now time.Time) bool {
	return i.ExpiresAt != nil && !now.Before(*i.ExpiresAt)
}

// ExpiryFromSeconds converts a token lifetime in seconds into an optional
// expiry. Zero means never; negative and over-MaxTokenTTL values are rejected.
func ExpiryFromSeconds(now time.Time, seconds int64) (*time.Time, error) {
	if seconds < 0 || seconds > int64(MaxTokenTTL/time.Second) {
		return nil, ErrInvalidTokenTTL
	}
	if seconds == 0 {
		return nil, nil
	}
	expiry := now.Add(time.Duration(seconds) * time.Second).UTC()
	return &expiry, nil
}

// baselineRole is the role granted without a scope binding. DefaultViewer is
// an explicit read-only baseline; everything else stays deny-by-default.
func (i Identity) baselineRole() Role {
	if i.DefaultViewer {
		return RoleViewer
	}
	return ""
}

// RoleFor returns the strongest baseline or project binding.
func (i Identity) RoleFor(project string) Role {
	return strongest(i.baselineRole(), i.Bindings[project])
}

// RoleForSecret returns the strongest project or secret binding.
func (i Identity) RoleForSecret(project, secret string) Role {
	return strongest(i.RoleFor(project), i.Bindings[SecretScope(project, secret)])
}

// CanView reports whether the identity may see a project, including a project
// that is visible only through a secret binding or the viewer baseline.
func (i Identity) CanView(project string) bool {
	if i.RoleFor(project) != "" {
		return true
	}
	prefix := project + scopeSeparator
	for scope := range i.Bindings {
		if strings.HasPrefix(scope, prefix) {
			return true
		}
	}
	return false
}

// CanEdit reports whether the identity may edit the whole project.
func (i Identity) CanEdit(project string) bool { return i.RoleFor(project) == RoleEditor }

// CanViewSecret reports whether the identity may read one secret.
func (i Identity) CanViewSecret(project, secret string) bool {
	return i.RoleForSecret(project, secret) != ""
}

// CanEditSecret reports whether the identity may edit one secret.
func (i Identity) CanEditSecret(project, secret string) bool {
	return i.RoleForSecret(project, secret) == RoleEditor
}

// Principal is an authenticated caller: the root credential or an identity.
type Principal struct {
	Identity
	Root bool
}

// IsAdmin reports whether the principal may do anything.
func (p Principal) IsAdmin() bool { return p.Root || p.Admin }

// CanRegisterApps reports whether the principal may mutate the application
// reference index. It is an explicit capability, not implied by editor access.
func (p Principal) CanRegisterApps() bool {
	return p.IsAdmin() || p.Identity.CanRegisterApps
}

// CanView reports whether the principal may read project.
func (p Principal) CanView(project string) bool {
	return p.IsAdmin() || p.Identity.CanView(project)
}

// CanEdit reports whether the principal may write project.
func (p Principal) CanEdit(project string) bool {
	return p.IsAdmin() || p.Identity.CanEdit(project)
}

// CanViewSecret reports whether the principal may read one secret.
func (p Principal) CanViewSecret(project, secret string) bool {
	return p.IsAdmin() || p.Identity.CanViewSecret(project, secret)
}

// CanEditSecret reports whether the principal may write one secret.
func (p Principal) CanEditSecret(project, secret string) bool {
	return p.IsAdmin() || p.Identity.CanEditSecret(project, secret)
}

// Authorizer centralizes the decisions. Deny by default.
type Authorizer struct{}

// View reports whether the principal may read project.
func (Authorizer) View(principal Principal, project string) bool {
	return project != "" && principal.CanView(project)
}

// Edit reports whether the principal may write project.
func (Authorizer) Edit(principal Principal, project string) bool {
	return project != "" && principal.CanEdit(project)
}

// ViewSecret reports whether the principal may read one secret.
func (Authorizer) ViewSecret(principal Principal, project, secret string) bool {
	return project != "" && secret != "" && principal.CanViewSecret(project, secret)
}

// EditSecret reports whether the principal may write one secret.
func (Authorizer) EditSecret(principal Principal, project, secret string) bool {
	return project != "" && secret != "" && principal.CanEditSecret(project, secret)
}

// Admin reports whether the principal may manage identities.
func (Authorizer) Admin(principal Principal) bool { return principal.IsAdmin() }

// RegisterApps reports whether the principal may mutate the refresh index.
func (Authorizer) RegisterApps(principal Principal) bool { return principal.CanRegisterApps() }

// RootPrincipal returns the principal for the configured root credential.
func RootPrincipal() Principal {
	return Principal{
		Identity: Identity{ID: "root", Name: "root", Admin: true},
		Root:     true,
	}
}

const tokenPrefix = "ans_"

// NewToken creates a token and its hash. The secret is shown once.
func NewToken() (secret, hash string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate token: %w", err)
	}
	secret = tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	return secret, HashToken(secret), nil
}

// HashToken returns the hex SHA-256 of a token after trimming whitespace.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(sum[:])
}

// NewID returns a random identity id.
func NewID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// ValidateName checks an operator-provided label.
func ValidateName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("name is required")
	}
	if len(trimmed) > 64 {
		return errors.New("name must be at most 64 characters")
	}
	return nil
}

// ValidateBindings checks project and project/secret scopes and roles.
func ValidateBindings(bindings map[string]Role) error {
	for scope, role := range bindings {
		if _, _, ok := ParseScope(scope); !ok {
			return fmt.Errorf("invalid binding scope %q", scope)
		}
		if !role.Valid() {
			return fmt.Errorf("invalid role %q for scope %q", role, scope)
		}
	}
	return nil
}

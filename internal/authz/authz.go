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

// EnvScope returns the binding key for one environment.
func EnvScope(project, env string) string {
	return project + scopeSeparator + env
}

// SecretScope returns the binding key for one secret.
func SecretScope(project, env, secret string) string {
	return project + scopeSeparator + env + scopeSeparator + secret
}

// ParseScope splits a binding scope into project, project/env or
// project/env/secret. It rejects empty segments and invalid names.
func ParseScope(scope string) (project, env, secret string, ok bool) {
	switch strings.Count(scope, scopeSeparator) {
	case 0:
		if !model.ValidProject(scope) {
			return "", "", "", false
		}
		return scope, "", "", true
	case 1:
		project, env = strings.SplitN(scope, scopeSeparator, 2)[0], strings.SplitN(scope, scopeSeparator, 2)[1]
		if !model.ValidProject(project) || !model.ValidEnv(env) {
			return "", "", "", false
		}
		return project, env, "", true
	case 2:
		parts := strings.SplitN(scope, scopeSeparator, 3)
		project, env, secret = parts[0], parts[1], parts[2]
		if !model.ValidProject(project) || !model.ValidEnv(env) || !model.ValidSecret(secret) {
			return "", "", "", false
		}
		return project, env, secret, true
	default:
		return "", "", "", false
	}
}

// IdentityKind distinguishes machine tokens from user-backed identities.
// An empty kind is the historical token identity.
type IdentityKind string

const (
	// IdentityKindToken authenticates with a bearer token hash.
	IdentityKindToken IdentityKind = "token"
	// IdentityKindUser is linked to a local user and has no token hash.
	IdentityKindUser IdentityKind = "user"
)

// EffectiveKind returns the normalized identity kind.
func (i Identity) EffectiveKind() IdentityKind {
	if i.Kind == IdentityKindUser {
		return IdentityKindUser
	}
	return IdentityKindToken
}

// Identity is a replicated caller record. Token identities store only a token
// hash; user identities store none and are reached through authn sessions.
type Identity struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	Kind            IdentityKind    `json:"kind,omitempty"`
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

// baselineRole is the role granted without a scope binding.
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

// RoleForEnv returns the strongest baseline, project or environment binding.
func (i Identity) RoleForEnv(project, env string) Role {
	return strongest(i.RoleFor(project), i.Bindings[EnvScope(project, env)])
}

// RoleForSecret returns the strongest baseline, project, env or secret binding.
func (i Identity) RoleForSecret(project, env, secret string) Role {
	return strongest(i.RoleForEnv(project, env), i.Bindings[SecretScope(project, env, secret)])
}

// CanView reports whether the identity may see a project, including a project
// that is visible only through an env or secret binding or the viewer baseline.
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

// CanViewEnv reports whether the identity may see an environment.
func (i Identity) CanViewEnv(project, env string) bool {
	if i.RoleForEnv(project, env) != "" {
		return true
	}
	prefix := EnvScope(project, env) + scopeSeparator
	for scope := range i.Bindings {
		if strings.HasPrefix(scope, prefix) {
			return true
		}
	}
	return false
}

// CanEditEnv reports whether the identity may edit the whole environment.
func (i Identity) CanEditEnv(project, env string) bool {
	return i.RoleForEnv(project, env) == RoleEditor
}

// CanViewSecret reports whether the identity may read one secret.
func (i Identity) CanViewSecret(project, env, secret string) bool {
	return i.RoleForSecret(project, env, secret) != ""
}

// CanEditSecret reports whether the identity may edit one secret.
func (i Identity) CanEditSecret(project, env, secret string) bool {
	return i.RoleForSecret(project, env, secret) == RoleEditor
}

// Principal is an authenticated caller: the root credential or an identity.
type Principal struct {
	Identity
	Root               bool
	AuthMethod         string
	UserID             string
	MustChangePassword bool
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

// CanViewEnv reports whether the principal may read one environment.
func (p Principal) CanViewEnv(project, env string) bool {
	return p.IsAdmin() || p.Identity.CanViewEnv(project, env)
}

// CanEditEnv reports whether the principal may write one environment.
func (p Principal) CanEditEnv(project, env string) bool {
	return p.IsAdmin() || p.Identity.CanEditEnv(project, env)
}

// CanViewSecret reports whether the principal may read one secret.
func (p Principal) CanViewSecret(project, env, secret string) bool {
	return p.IsAdmin() || p.Identity.CanViewSecret(project, env, secret)
}

// CanEditSecret reports whether the principal may write one secret.
func (p Principal) CanEditSecret(project, env, secret string) bool {
	return p.IsAdmin() || p.Identity.CanEditSecret(project, env, secret)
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

// ViewEnv reports whether the principal may read one environment.
func (Authorizer) ViewEnv(principal Principal, project, env string) bool {
	return project != "" && env != "" && principal.CanViewEnv(project, env)
}

// EditEnv reports whether the principal may write one environment.
func (Authorizer) EditEnv(principal Principal, project, env string) bool {
	return project != "" && env != "" && principal.CanEditEnv(project, env)
}

// ViewSecret reports whether the principal may read one secret.
func (Authorizer) ViewSecret(principal Principal, project, env, secret string) bool {
	return project != "" && env != "" && secret != "" && principal.CanViewSecret(project, env, secret)
}

// EditSecret reports whether the principal may write one secret.
func (Authorizer) EditSecret(principal Principal, project, env, secret string) bool {
	return project != "" && env != "" && secret != "" && principal.CanEditSecret(project, env, secret)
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

// ValidateBindings checks project, project/env and project/env/secret scopes and roles.
func ValidateBindings(bindings map[string]Role) error {
	for scope, role := range bindings {
		if _, _, _, ok := ParseScope(scope); !ok {
			return fmt.Errorf("invalid binding scope %q", scope)
		}
		if !role.Valid() {
			return fmt.Errorf("invalid role %q for scope %q", role, scope)
		}
	}
	return nil
}

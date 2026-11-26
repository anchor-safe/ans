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

// Role is a project-scoped role.
type Role string

const (
	// RoleViewer may list, read and reveal values in bound projects.
	RoleViewer Role = "viewer"
	// RoleEditor may also create, replace and delete fields.
	RoleEditor Role = "editor"
)

// Valid reports whether r is a supported role.
func (r Role) Valid() bool { return r == RoleViewer || r == RoleEditor }

// Identity is a replicated caller record. Only a token hash is stored.
type Identity struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Admin     bool            `json:"admin"`
	Bindings  map[string]Role `json:"bindings,omitempty"`
	TokenHash string          `json:"token_hash,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

// RoleFor returns the binding for project, or the empty role.
func (i Identity) RoleFor(project string) Role { return i.Bindings[project] }

// Version reports whether the identity may read project.
func (i Identity) CanView(project string) bool { return i.RoleFor(project) != "" }

// CanEdit reports whether the identity may write project.
func (i Identity) CanEdit(project string) bool { return i.RoleFor(project) == RoleEditor }

// Principal is an authenticated caller: the root credential or an identity.
type Principal struct {
	Identity
	Root bool
}

// IsAdmin reports whether the principal may do anything.
func (p Principal) IsAdmin() bool { return p.Root || p.Admin }

// CanView reports whether the principal may read project.
func (p Principal) CanView(project string) bool {
	return p.IsAdmin() || p.Identity.CanView(project)
}

// CanEdit reports whether the principal may write project.
func (p Principal) CanEdit(project string) bool {
	return p.IsAdmin() || p.Identity.CanEdit(project)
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

// Admin reports whether the principal may manage identities.
func (Authorizer) Admin(principal Principal) bool { return principal.IsAdmin() }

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

// ValidateBindings checks project names and roles.
func ValidateBindings(bindings map[string]Role) error {
	for project, role := range bindings {
		if !model.ValidProject(project) {
			return fmt.Errorf("invalid project name %q", project)
		}
		if !role.Valid() {
			return fmt.Errorf("invalid role %q for project %q", role, project)
		}
	}
	return nil
}

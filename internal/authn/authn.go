// Package authn owns local user credentials and login sessions. It is
// authentication only: authorization stays in authz, and every session still
// authenticates with a bearer token.
package authn

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
)

// Source identifies where a user record came from. Only SourceLocal is used in
// this release; the external values reserve the OIDC/LDAP mapping.
type Source string

const (
	SourceLocal Source = "local"
)

// Errors returned by stores.
var (
	ErrNotFound       = errors.New("authn: not found")
	ErrUsernameTaken  = errors.New("authn: username already exists")
	ErrIdentityLinked = errors.New("authn: identity is already linked to a user")
)

// User is a local login record linked one-to-one to an identity. Only the
// Argon2id hash is stored; the password itself is never persisted.
type User struct {
	ID                 string     `json:"id"`
	Username           string     `json:"username"`
	IdentityID         string     `json:"identity_id"`
	PasswordHash       string     `json:"password_hash"`
	Disabled           bool       `json:"disabled,omitempty"`
	MustChangePassword bool       `json:"must_change_password,omitempty"`
	FailedAttempts     int        `json:"failed_attempts,omitempty"`
	LockedUntil        *time.Time `json:"locked_until,omitempty"`
	LastLoginAt        *time.Time `json:"last_login_at,omitempty"`
	PasswordChangedAt  time.Time  `json:"password_changed_at"`
	SessionEpoch       uint64     `json:"session_epoch"`
	Source             Source     `json:"source,omitempty"`
	ExternalIssuer     string     `json:"external_issuer,omitempty"`
	ExternalSubject    string     `json:"external_subject,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// Session is a password-login token. Only the token hash is stored and the
// token never enters a backup document.
type Session struct {
	TokenHash  string    `json:"token_hash"`
	UserID     string    `json:"user_id"`
	IdentityID string    `json:"identity_id"`
	Epoch      uint64    `json:"epoch"`
	Method     string    `json:"method"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// Expired reports whether the session is past its expiry at now.
func (s Session) Expired(now time.Time) bool {
	return !s.ExpiresAt.After(now)
}

// Locked reports whether the user is inside a lockout window.
func (u User) Locked(now time.Time) bool {
	return u.LockedUntil != nil && u.LockedUntil.After(now)
}

// RegisterFailure increments the failure counter and starts a lockout window
// once threshold is reached.
func (u *User) RegisterFailure(now time.Time, threshold int, window time.Duration) {
	if threshold <= 0 {
		threshold = 1
	}
	u.FailedAttempts++
	u.UpdatedAt = now.UTC()
	if u.FailedAttempts >= threshold {
		until := now.Add(window).UTC()
		u.LockedUntil = &until
	}
}

// RegisterSuccess clears failure state and records the login time.
func (u *User) RegisterSuccess(now time.Time) {
	u.FailedAttempts = 0
	u.LockedUntil = nil
	login := now.UTC()
	u.LastLoginAt = &login
	u.UpdatedAt = login
}

// Store persists local users and login sessions.
type Store interface {
	ListUsers(ctx context.Context) ([]User, error)
	GetUser(ctx context.Context, id string) (User, error)
	GetUserByUsername(ctx context.Context, username string) (User, error)
	GetUserByIdentity(ctx context.Context, identityID string) (User, error)
	PutUser(ctx context.Context, user User) error
	DeleteUser(ctx context.Context, id string) error

	ListSessions(ctx context.Context, userID string) ([]Session, error)
	GetSession(ctx context.Context, tokenHash string) (Session, error)
	PutSession(ctx context.Context, session Session) error
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteUserSessions(ctx context.Context, userID string) error
}

// AuditedStore persists user changes and their audit events atomically.
type AuditedStore interface {
	PutUserWithAudit(ctx context.Context, user User, event audit.Event, retention audit.Retention) error
	DeleteUserWithAudit(ctx context.Context, id string, event audit.Event, retention audit.Retention) error
}

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._@+-]{2,127}$`)

// NormalizeUsername trims and lower-cases a username, which makes uniqueness
// case-insensitive.
func NormalizeUsername(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ValidateUsername checks the normalized local username shape.
func ValidateUsername(raw string) error {
	name := NormalizeUsername(raw)
	if name == "" {
		return errors.New("username is required")
	}
	if !usernamePattern.MatchString(name) {
		return errors.New("username must be 3-128 characters: lower-case letters, digits, . _ @ + -")
	}
	return nil
}

// NewID returns a random user id.
func NewID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate user id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// UserView is the JSON shape safe to return to clients.
type UserView struct {
	ID                 string     `json:"id"`
	Username           string     `json:"username"`
	IdentityID         string     `json:"identity_id"`
	Disabled           bool       `json:"disabled"`
	MustChangePassword bool       `json:"must_change_password"`
	Locked             bool       `json:"locked"`
	LockedUntil        *time.Time `json:"locked_until,omitempty"`
	LastLoginAt        *time.Time `json:"last_login_at,omitempty"`
	Source             Source     `json:"source"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// View builds the client-facing representation.
func (u User) View(now time.Time) UserView {
	source := u.Source
	if source == "" {
		source = SourceLocal
	}
	return UserView{
		ID:                 u.ID,
		Username:           u.Username,
		IdentityID:         u.IdentityID,
		Disabled:           u.Disabled,
		MustChangePassword: u.MustChangePassword,
		Locked:             u.Locked(now),
		LockedUntil:        u.LockedUntil,
		LastLoginAt:        u.LastLoginAt,
		Source:             source,
		CreatedAt:          u.CreatedAt,
		UpdatedAt:          u.UpdatedAt,
	}
}

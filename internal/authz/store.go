package authz

import (
	"context"
	"errors"

	"github.com/anchor-safe/ans/internal/audit"
)

var (
	// ErrNotFound is returned when an identity does not exist.
	ErrNotFound = errors.New("identity not found")
	// ErrConflict is returned when a token hash already belongs to another identity.
	ErrConflict = errors.New("identity conflict")
)

// Store persists identities. Implementations must store only token hashes.
type Store interface {
	ListIdentities(ctx context.Context) ([]Identity, error)
	GetIdentity(ctx context.Context, id string) (Identity, error)
	GetIdentityByHash(ctx context.Context, hash string) (Identity, error)
	PutIdentity(ctx context.Context, identity Identity) error
	DeleteIdentity(ctx context.Context, id string) error
}

// AuditedStore persists identity changes and their audit events atomically.
type AuditedStore interface {
	PutIdentityWithAudit(ctx context.Context, identity Identity, event audit.Event, retention audit.Retention) error
	DeleteIdentityWithAudit(ctx context.Context, id string, event audit.Event, retention audit.Retention) error
}

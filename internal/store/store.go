// Package store defines the persistence contract for project indexes and
// per-secret encrypted records. The bbolt and Raft adapters implement it.
package store

import (
	"context"
	"errors"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/model"
)

var (
	// ErrNotFound is returned when a project/index does not exist.
	ErrNotFound = errors.New("not found")
	// ErrRevisionConflict is returned when the caller's expected index revision
	// does not match the stored one.
	ErrRevisionConflict = errors.New("revision conflict")
	// ErrUnavailable is returned when the store cannot serve a linearizable
	// request, for example without quorum or on a non-leader.
	ErrUnavailable = errors.New("store unavailable")
	// ErrNotInitialized is returned before the store identity exists.
	ErrNotInitialized = errors.New("store not initialized")
)

// ProjectIndex is one project's encrypted index record.
type ProjectIndex struct {
	Name   string
	Record model.Record
}

// SecretRecord is one encrypted secret document and its opaque id.
type SecretRecord struct {
	ID     string
	Record model.Record
}

// ProjectReader exposes the index and requested secrets of one project after a
// single leadership check. It is valid only inside ReadProject's callback.
type ProjectReader interface {
	Index() (model.Record, error)
	Secret(id string) (model.Record, error)
	Secrets(ids []string) (map[string]model.Record, error)
}

// Store persists project indexes and secret records.
type Store interface {
	// StoreID returns the immutable identifier of this store instance.
	StoreID(ctx context.Context) (string, error)
	// ListProjects returns encrypted indexes sorted by project name.
	ListProjects(ctx context.Context) ([]ProjectIndex, error)
	// ReadProject verifies leadership once and invokes fn with local readers.
	ReadProject(ctx context.Context, project string, fn func(ProjectReader) error) error
	// PutProject atomically applies an index CAS plus secret puts/deletes.
	PutProject(ctx context.Context, project string, index model.Record, ifIndexRevision uint64, puts []SecretRecord, deletes []string) error
	// DeleteProject removes the index and every secret record of the project.
	DeleteProject(ctx context.Context, project string) error
	// Close releases resources held by the store.
	Close() error
}

// AuditStore persists the replicated, value-free audit log.
type AuditStore interface {
	// AppendAudit assigns sequence IDs and appends events, enforcing retention.
	AppendAudit(ctx context.Context, events []audit.Event, retention audit.Retention) error
	// ListAudit returns newest-first records matching opts.
	ListAudit(ctx context.Context, opts audit.ListOptions) (audit.ListResult, error)
	// PruneAudit removes events outside retention.
	PruneAudit(ctx context.Context, retention audit.Retention) error
}

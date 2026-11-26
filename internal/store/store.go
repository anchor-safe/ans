// Package store defines the persistence contract for project records. The
// bbolt adapter implements it today; the Raft adapter will implement the same
// contract without changing the API layer.
package store

import (
	"context"
	"errors"

	"github.com/anchor-safe/ans/internal/model"
)

var (
	// ErrNotFound is returned when a project does not exist.
	ErrNotFound = errors.New("not found")
	// ErrRevisionConflict is returned when the caller's expected revision does
	// not match the stored one.
	ErrRevisionConflict = errors.New("revision conflict")
	// ErrUnavailable is returned when the store cannot serve a linearizable
	// request, for example without quorum or on a non-leader.
	ErrUnavailable = errors.New("store unavailable")
	// ErrNotInitialized is returned before the store identity exists.
	ErrNotInitialized = errors.New("store not initialized")
)

// ProjectMeta is the value-free summary of a stored project.
type ProjectMeta struct {
	Name     string
	Revision uint64
}

// Store persists project records.
//
// PutProject is compare-and-swap: ifRevision must equal the currently stored
// revision, or be zero when the project must not exist yet. This keeps the
// contract deterministic for the future Raft state machine.
type Store interface {
	// StoreID returns the immutable identifier of this store instance.
	StoreID(ctx context.Context) (string, error)
	// ListProjects returns all project summaries sorted by name.
	ListProjects(ctx context.Context) ([]ProjectMeta, error)
	// GetProject returns the stored record for a project.
	GetProject(ctx context.Context, project string) (model.Record, error)
	// PutProject stores rec if the stored revision matches ifRevision.
	PutProject(ctx context.Context, project string, rec model.Record, ifRevision uint64) error
	// DeleteProject removes a project and its record.
	DeleteProject(ctx context.Context, project string) error
	// Close releases resources held by the store.
	Close() error
}

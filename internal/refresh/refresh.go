// Package refresh maps committed secret changes to Argo CD applications and
// requests hard refreshes with bounded concurrency and retries.
package refresh

import (
	"context"
	"fmt"
	"time"

	"github.com/anchor-safe/ans/internal/store"
)

// Kind identifies the write that triggered a refresh lookup.
type Kind string

const (
	KindFieldSet      Kind = "field_set"
	KindFieldDelete   Kind = "field_delete"
	KindSecretChange  Kind = "secret_change"
	KindSecretDelete  Kind = "secret_delete"
	KindEnvDelete     Kind = "env_delete"
	KindProjectDelete Kind = "project_delete"
	KindReconcile     Kind = "reconcile"
)

// Change is a value-free secret write event.
type Change struct {
	Kind      Kind
	Project   string
	Env       string
	Secret    string
	Field     string
	Actor     string
	CallerID  string
	RequestID string
	At        time.Time
}

// ChangeSink accepts committed secret changes. Implementations must be
// non-blocking or bounded so a secret write is never held by Argo.
type ChangeSink interface {
	Enqueue(Change)
}

// Refresher performs one hard refresh for an application.
type Refresher interface {
	Refresh(ctx context.Context, app store.AppRef) error
}

// Syncer performs one sync for an application after a successful refresh.
type Syncer interface {
	Sync(ctx context.Context, app store.AppRef) error
}

// StatusError reports one non-2xx Argo response.
type StatusError struct {
	Status    int
	Message   string
	Operation string
}

func (e *StatusError) Error() string {
	operation := e.Operation
	if operation == "" {
		operation = "refresh"
	}
	if e.Message != "" {
		return fmt.Sprintf("argo %s HTTP %d: %s", operation, e.Status, e.Message)
	}
	return fmt.Sprintf("argo %s HTTP %d", operation, e.Status)
}

// RefreshError reports a 2xx Argo response whose application condition shows a
// comparison or render failure.
type RefreshError struct {
	Message string
}

func (e *RefreshError) Error() string {
	if e.Message == "" {
		return "argo reported a refresh failure"
	}
	return "argo reported a refresh failure: " + e.Message
}

// SyncError reports a sync operation that reached a failed/error phase.
type SyncError struct {
	Phase   string
	Message string
}

func (e *SyncError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("argo sync %s", e.Phase)
	}
	return fmt.Sprintf("argo sync %s: %s", e.Phase, e.Message)
}

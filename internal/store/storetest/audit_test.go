package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/store"
)

var _ store.AuditStore = NewMemory()

func auditEvent(op, caller string, at time.Time) audit.Event {
	return audit.Event{Time: at.UTC().Format(time.RFC3339Nano), Op: op, Caller: caller, Decision: "allow"}
}

func TestMemoryAudit(t *testing.T) {
	ctx := context.Background()
	store := NewMemory()
	now := time.Now().UTC()
	for i, event := range []audit.Event{
		auditEvent("reveal", "alice", now),
		auditEvent("delete", "bob", now),
		auditEvent("reveal", "alice", now),
	} {
		if err := store.AppendAudit(ctx, []audit.Event{event}, audit.Retention{}); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}

	page, err := store.ListAudit(ctx, audit.ListOptions{Limit: 2})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	if len(page.Records) != 2 || page.Records[0].ID != 3 || page.Records[1].ID != 2 {
		t.Fatalf("first page = %+v", page)
	}
	if page.NextBeforeID != 2 {
		t.Fatalf("next = %d, want 2", page.NextBeforeID)
	}
	next, err := store.ListAudit(ctx, audit.ListOptions{Limit: 2, BeforeID: page.NextBeforeID})
	if err != nil || len(next.Records) != 1 || next.Records[0].ID != 1 {
		t.Fatalf("second page = %+v, %v", next, err)
	}

	filtered, err := store.ListAudit(ctx, audit.ListOptions{Caller: "alice", Op: "reveal"})
	if err != nil || len(filtered.Records) != 2 {
		t.Fatalf("filtered = %+v, %v", filtered, err)
	}
}

func TestMemoryAuditRetention(t *testing.T) {
	ctx := context.Background()
	store := NewMemory()
	now := time.Now().UTC()
	if err := store.AppendAudit(ctx, []audit.Event{
		auditEvent("reveal", "old", now.Add(-2*time.Hour)),
		auditEvent("reveal", "new", now),
	}, audit.Retention{MaxAge: time.Hour}); err != nil {
		t.Fatalf("append: %v", err)
	}
	page, err := store.ListAudit(ctx, audit.ListOptions{})
	if err != nil || len(page.Records) != 1 || page.Records[0].Caller != "new" {
		t.Fatalf("age retention = %+v, %v", page, err)
	}

	if err := store.AppendAudit(ctx, []audit.Event{auditEvent("reveal", "newer", now)}, audit.Retention{MaxEvents: 1}); err != nil {
		t.Fatalf("append count: %v", err)
	}
	page, err = store.ListAudit(ctx, audit.ListOptions{})
	if err != nil || len(page.Records) != 1 || page.Records[0].Caller != "newer" {
		t.Fatalf("count retention = %+v, %v", page, err)
	}
}

func TestMemoryAtomicIdentityAudit(t *testing.T) {
	ctx := context.Background()
	store := NewMemory()
	identity := authz.Identity{ID: "id-1", Name: "alice", TokenHash: authz.HashToken("token-1"), CreatedAt: time.Unix(1, 0).UTC()}
	event := auditEvent("identity_create", "root", time.Now().UTC())
	if err := store.PutIdentityWithAudit(ctx, identity, event, audit.Retention{}); err != nil {
		t.Fatalf("PutIdentityWithAudit: %v", err)
	}
	if got, err := store.GetIdentityByHash(ctx, identity.TokenHash); err != nil || got.ID != identity.ID {
		t.Fatalf("identity = %+v, %v", got, err)
	}
	page, err := store.ListAudit(ctx, audit.ListOptions{})
	if err != nil || len(page.Records) != 1 || page.Records[0].Op != "identity_create" {
		t.Fatalf("audit = %+v, %v", page, err)
	}

	conflict := authz.Identity{ID: "id-2", Name: "bob", TokenHash: identity.TokenHash, CreatedAt: time.Unix(1, 0).UTC()}
	if err := store.PutIdentityWithAudit(ctx, conflict, auditEvent("identity_create", "root", time.Now().UTC()), audit.Retention{}); err != authz.ErrConflict {
		t.Fatalf("conflict = %v", err)
	}
	if _, err := store.GetIdentity(ctx, conflict.ID); err != authz.ErrNotFound {
		t.Fatalf("conflict identity exists: %v", err)
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 1 {
		t.Fatalf("conflict wrote audit: %+v", page)
	}

	rotated := identity
	rotated.TokenHash = authz.HashToken("token-2")
	if err := store.PutIdentityWithAudit(ctx, rotated, auditEvent("identity_rotate", "root", time.Now().UTC()), audit.Retention{}); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if _, err := store.GetIdentityByHash(ctx, identity.TokenHash); err != authz.ErrNotFound {
		t.Fatalf("old hash still resolves: %v", err)
	}
	if got, err := store.GetIdentityByHash(ctx, rotated.TokenHash); err != nil || got.ID != identity.ID {
		t.Fatalf("new hash = %+v, %v", got, err)
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 2 {
		t.Fatalf("rotation audit = %+v", page)
	}
}

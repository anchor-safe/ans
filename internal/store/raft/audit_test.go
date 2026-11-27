package raft

import (
	"context"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
)

func auditEvent(op, caller string, at time.Time) audit.Event {
	return audit.Event{Time: at.UTC().Format(time.RFC3339Nano), Op: op, Caller: caller, Decision: "allow"}
}

func TestAuditAppendListPrune(t *testing.T) {
	fsm := newTestFSM(t)
	now := time.Now().UTC()
	for i, event := range []audit.Event{
		auditEvent("reveal", "alice", now),
		auditEvent("delete", "bob", now),
		auditEvent("reveal", "alice", now),
	} {
		result := applyRaw(t, fsm, command{Op: opAppendAudit, Audit: []audit.Event{event}})
		if result.Code != "" {
			t.Fatalf("append %d: %+v", i, result)
		}
	}

	page, err := fsm.ListAudit(audit.ListOptions{Limit: 2})
	if err != nil {
		t.Fatalf("ListAudit: %v", err)
	}
	if len(page.Records) != 2 || page.Records[0].ID != 3 || page.Records[1].ID != 2 {
		t.Fatalf("page = %+v", page)
	}
	if page.NextBeforeID != 2 {
		t.Fatalf("next = %d", page.NextBeforeID)
	}
	filtered, err := fsm.ListAudit(audit.ListOptions{Caller: "alice", Op: "reveal"})
	if err != nil || len(filtered.Records) != 2 {
		t.Fatalf("filtered = %+v, %v", filtered, err)
	}

	result := applyRaw(t, fsm, command{Op: opAppendAudit, Audit: []audit.Event{auditEvent("reveal", "carol", now)}, AuditMax: 2})
	if result.Code != "" {
		t.Fatalf("count append: %+v", result)
	}
	page, _ = fsm.ListAudit(audit.ListOptions{})
	if len(page.Records) != 2 || page.Records[0].ID != 4 || page.Records[1].ID != 3 {
		t.Fatalf("count retention = %+v", page)
	}

	old := auditEvent("reveal", "old", now.Add(-2*time.Hour))
	if result := applyRaw(t, fsm, command{Op: opAppendAudit, Audit: []audit.Event{old}}); result.Code != "" {
		t.Fatalf("old append: %+v", result)
	}
	if result := applyRaw(t, fsm, command{Op: opPruneAudit, AuditBefore: now.Add(-time.Hour).Format(time.RFC3339Nano)}); result.Code != "" {
		t.Fatalf("prune: %+v", result)
	}
	page, _ = fsm.ListAudit(audit.ListOptions{})
	for _, record := range page.Records {
		if record.Caller == "old" {
			t.Fatalf("old record survived prune: %+v", page)
		}
	}
}

func TestAuditRejectsInvalidEvent(t *testing.T) {
	fsm := newTestFSM(t)
	result := applyRaw(t, fsm, command{Op: opAppendAudit, Audit: []audit.Event{{Op: "reveal", Decision: "allow"}}})
	if result.Code != codeInvalid {
		t.Fatalf("missing time result = %+v", result)
	}
}

func TestRaftAuditStore(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 1)
	store := NewStore(cluster.leader(t))
	now := time.Now().UTC()
	if err := store.AppendAudit(ctx, []audit.Event{
		auditEvent("reveal", "alice", now),
		auditEvent("delete", "bob", now),
	}, audit.Retention{}); err != nil {
		t.Fatalf("AppendAudit: %v", err)
	}
	page, err := store.ListAudit(ctx, audit.ListOptions{Limit: 1})
	if err != nil || len(page.Records) != 1 || page.Records[0].ID != 2 || page.NextBeforeID != 2 {
		t.Fatalf("ListAudit = %+v, %v", page, err)
	}
	if err := store.AppendAudit(ctx, []audit.Event{auditEvent("reveal", "carol", now)}, audit.Retention{MaxEvents: 2}); err != nil {
		t.Fatalf("retention append: %v", err)
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 2 || page.Records[0].Caller != "carol" {
		t.Fatalf("retention = %+v", page)
	}
	if err := store.AppendAudit(ctx, []audit.Event{auditEvent("reveal", "old", now.Add(-2*time.Hour))}, audit.Retention{}); err != nil {
		t.Fatalf("old append: %v", err)
	}
	if err := store.PruneAudit(ctx, audit.Retention{MaxAge: time.Hour}); err != nil {
		t.Fatalf("PruneAudit: %v", err)
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	for _, record := range page.Records {
		if record.Caller == "old" {
			t.Fatalf("old record survived: %+v", page)
		}
	}
}

func TestRaftAtomicIdentityAudit(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 1)
	store := NewStore(cluster.leader(t))
	identity := authz.Identity{ID: "id-1", Name: "alice", TokenHash: authz.HashToken("token-1"), CreatedAt: time.Unix(1, 0).UTC()}
	if err := store.PutIdentityWithAudit(ctx, identity, auditEvent("identity_create", "root", time.Now().UTC()), audit.Retention{}); err != nil {
		t.Fatalf("create: %v", err)
	}
	if got, err := store.GetIdentityByHash(ctx, identity.TokenHash); err != nil || got.ID != identity.ID {
		t.Fatalf("identity = %+v, %v", got, err)
	}
	page, err := store.ListAudit(ctx, audit.ListOptions{})
	if err != nil || len(page.Records) != 1 || page.Records[0].Op != "identity_create" {
		t.Fatalf("audit = %+v, %v", page, err)
	}

	invalid := authz.Identity{ID: "id-2", Name: "bob", TokenHash: authz.HashToken("token-2"), CreatedAt: time.Unix(1, 0).UTC()}
	if err := store.PutIdentityWithAudit(ctx, invalid, audit.Event{Op: "identity_create", Decision: "allow"}, audit.Retention{}); err == nil {
		t.Fatal("invalid audit event must fail")
	}
	if _, err := store.GetIdentity(ctx, invalid.ID); err != authz.ErrNotFound {
		t.Fatalf("invalid event created identity: %v", err)
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 1 {
		t.Fatalf("invalid event wrote audit: %+v", page)
	}

	rotated := identity
	rotated.TokenHash = authz.HashToken("token-3")
	if err := store.PutIdentityWithAudit(ctx, rotated, audit.Event{Time: "bad", Op: "identity_rotate", Decision: "allow"}, audit.Retention{}); err == nil {
		t.Fatal("invalid rotation audit must fail")
	}
	if _, err := store.GetIdentityByHash(ctx, identity.TokenHash); err != nil {
		t.Fatalf("old token lost after failed rotation: %v", err)
	}
	if _, err := store.GetIdentityByHash(ctx, rotated.TokenHash); err != authz.ErrNotFound {
		t.Fatalf("failed rotation installed the new hash: %v", err)
	}

	conflict := authz.Identity{ID: "id-3", Name: "carol", TokenHash: identity.TokenHash, CreatedAt: time.Unix(1, 0).UTC()}
	if err := store.PutIdentityWithAudit(ctx, conflict, auditEvent("identity_create", "root", time.Now().UTC()), audit.Retention{}); err != authz.ErrConflict {
		t.Fatalf("conflict = %v", err)
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 1 {
		t.Fatalf("conflict wrote audit: %+v", page)
	}
}

package bbolt

import (
	"context"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/model"
)

func bboltAuditEvent(op, caller string, at time.Time) audit.Event {
	return audit.Event{Time: at.UTC().Format(time.RFC3339Nano), Op: op, Caller: caller, Decision: "allow"}
}

func TestAuditStore(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	now := time.Now().UTC()

	if page, err := store.ListAudit(ctx, audit.ListOptions{}); err != nil || len(page.Records) != 0 {
		t.Fatalf("empty audit = %+v, %v", page, err)
	}
	for _, event := range []audit.Event{
		bboltAuditEvent("reveal", "alice", now),
		bboltAuditEvent("delete", "bob", now),
		bboltAuditEvent("reveal", "alice", now),
	} {
		if err := store.AppendAudit(ctx, []audit.Event{event}, audit.Retention{}); err != nil {
			t.Fatalf("append: %v", err)
		}
	}
	page, err := store.ListAudit(ctx, audit.ListOptions{Limit: 2})
	if err != nil || len(page.Records) != 2 || page.Records[0].ID != 3 || page.NextBeforeID != 2 {
		t.Fatalf("page = %+v, %v", page, err)
	}
	filtered, err := store.ListAudit(ctx, audit.ListOptions{Caller: "alice", Op: "reveal"})
	if err != nil || len(filtered.Records) != 2 {
		t.Fatalf("filtered = %+v, %v", filtered, err)
	}

	if err := store.AppendAudit(ctx, []audit.Event{bboltAuditEvent("reveal", "carol", now)}, audit.Retention{MaxEvents: 2}); err != nil {
		t.Fatalf("count append: %v", err)
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 2 || page.Records[0].ID != 4 || page.Records[1].ID != 3 {
		t.Fatalf("count retention = %+v", page)
	}

	if err := store.AppendAudit(ctx, []audit.Event{bboltAuditEvent("reveal", "old", now.Add(-2*time.Hour))}, audit.Retention{}); err != nil {
		t.Fatalf("old append: %v", err)
	}
	if err := store.PruneAudit(ctx, audit.Retention{MaxAge: time.Hour}); err != nil {
		t.Fatalf("prune: %v", err)
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	for _, record := range page.Records {
		if record.Caller == "old" {
			t.Fatalf("old record survived prune: %+v", page)
		}
	}
}

func TestAtomicIdentityDeleteAudit(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	identity := authz.Identity{ID: "id-2", Name: "bob", TokenHash: authz.HashToken("token-2"), CreatedAt: time.Unix(1, 0).UTC()}
	if err := store.PutIdentity(ctx, identity); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	if err := store.DeleteIdentityWithAudit(ctx, identity.ID, bboltAuditEvent("identity_delete", "root", time.Now().UTC()), audit.Retention{}); err != nil {
		t.Fatalf("DeleteIdentityWithAudit: %v", err)
	}
	if _, err := store.GetIdentityByHash(ctx, identity.TokenHash); err != authz.ErrNotFound {
		t.Fatalf("identity survived delete: %v", err)
	}
	page, _ := store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 1 || page.Records[0].Op != "identity_delete" {
		t.Fatalf("audit after delete = %+v", page)
	}
}

func TestAtomicProjectAudit(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	event := bboltAuditEvent("project_create", "root", time.Now().UTC())
	record := model.Record{Revision: 1, Ciphertext: []byte("index-one")}

	if err := store.PutProjectWithAudit(ctx, "payments", record, 0, nil, nil, []audit.Event{event}, audit.Retention{}); err != nil {
		t.Fatalf("PutProjectWithAudit: %v", err)
	}
	if !hasProject(t, store, "payments") {
		t.Fatal("project missing after atomic put")
	}
	page, err := store.ListAudit(ctx, audit.ListOptions{})
	if err != nil || len(page.Records) != 1 || page.Records[0].Op != "project_create" {
		t.Fatalf("audit after atomic put = %+v, %v", page, err)
	}

	invalid := audit.Event{Op: "project_create", Decision: "allow"}
	if err := store.PutProjectWithAudit(ctx, "bad", model.Record{Revision: 1, Ciphertext: []byte("index-bad")}, 0, nil, nil, []audit.Event{invalid}, audit.Retention{}); err == nil {
		t.Fatal("expected invalid audit error")
	}
	if hasProject(t, store, "bad") {
		t.Fatal("invalid audit left a project behind")
	}

	if err := store.DeleteProjectWithAudit(ctx, "payments", []audit.Event{bboltAuditEvent("project_delete", "root", time.Now().UTC())}, audit.Retention{}); err != nil {
		t.Fatalf("DeleteProjectWithAudit: %v", err)
	}
	if hasProject(t, store, "payments") {
		t.Fatal("project survived atomic delete")
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 2 || page.Records[0].Op != "project_delete" {
		t.Fatalf("audit after atomic delete = %+v", page)
	}
}

func hasProject(t *testing.T, store *Store, name string) bool {
	t.Helper()
	list, err := store.ListProjects(context.Background())
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	for _, item := range list {
		if item.Name == name {
			return true
		}
	}
	return false
}
func TestAtomicIdentityPutAudit(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()
	ctx := context.Background()
	identity := authz.Identity{ID: "id-1", Name: "alice", TokenHash: authz.HashToken("token-1"), CreatedAt: time.Unix(1, 0).UTC()}
	event := bboltAuditEvent("identity_create", "root", time.Now().UTC())
	if err := store.PutIdentityWithAudit(ctx, identity, event, audit.Retention{}); err != nil {
		t.Fatalf("PutIdentityWithAudit: %v", err)
	}
	if got, err := store.GetIdentityByHash(ctx, identity.TokenHash); err != nil || got.ID != identity.ID {
		t.Fatalf("identity = %+v, %v", got, err)
	}
	page, _ := store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 1 || page.Records[0].Op != "identity_create" {
		t.Fatalf("audit = %+v", page)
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
	if err := store.PutIdentityWithAudit(ctx, conflict, bboltAuditEvent("identity_create", "root", time.Now().UTC()), audit.Retention{}); err != authz.ErrConflict {
		t.Fatalf("conflict = %v", err)
	}
	page, _ = store.ListAudit(ctx, audit.ListOptions{})
	if len(page.Records) != 1 {
		t.Fatalf("conflict wrote audit: %+v", page)
	}
}

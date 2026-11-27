package bbolt

import (
	"context"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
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

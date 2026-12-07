package raft

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

func TestStoreCRUD(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 1)
	st := NewStore(cluster.leader(t))

	id, err := st.StoreID(ctx)
	if err != nil {
		t.Fatalf("StoreID: %v", err)
	}
	if id != "store-test" {
		t.Fatalf("StoreID = %q", id)
	}

	if err := st.PutProject(ctx, "payments", testRecord(1, "one"), 0, nil, nil); err != nil {
		t.Fatalf("create: %v", err)
	}
	var record model.Record
	err = st.ReadProject(ctx, "payments", func(reader store.ProjectReader) error {
		record, err = reader.Index()
		return err
	})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(record.Ciphertext) != "one" {
		t.Fatalf("record = %+v", record)
	}

	if err := st.PutProject(ctx, "payments", testRecord(2, "two"), 1, nil, nil); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := st.PutProject(ctx, "payments", testRecord(3, "three"), 1, nil, nil); !errors.Is(err, store.ErrRevisionConflict) {
		t.Fatalf("stale update: %v", err)
	}
	list, err := st.ListProjects(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].Record.Revision != 2 {
		t.Fatalf("list = %+v", list)
	}
	if err := st.ReadProject(ctx, "missing", func(store.ProjectReader) error { return nil }); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing project: %v", err)
	}
}

func TestStoreProjectAudit(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 1)
	st := NewStore(cluster.leader(t))
	event := audit.Event{Time: time.Now().UTC().Format(time.RFC3339Nano), Op: "project_create", Decision: "allow"}

	if err := st.PutProjectWithAudit(ctx, "payments", testRecord(1, "one"), 0, nil, nil, []audit.Event{event}, audit.Retention{}); err != nil {
		t.Fatalf("PutProjectWithAudit: %v", err)
	}
	page, err := st.ListAudit(ctx, audit.ListOptions{})
	if err != nil || len(page.Records) != 1 || page.Records[0].Op != "project_create" {
		t.Fatalf("audit after put = %+v, %v", page, err)
	}
	invalid := audit.Event{Op: "project_create", Decision: "allow"}
	if err := st.PutProjectWithAudit(ctx, "bad", testRecord(1, "bad"), 0, nil, nil, []audit.Event{invalid}, audit.Retention{}); err == nil {
		t.Fatal("expected invalid audit error")
	}
	if err := st.ReadProject(ctx, "bad", func(store.ProjectReader) error { return nil }); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("invalid audit left project: %v", err)
	}
	deleteEvent := audit.Event{Time: time.Now().UTC().Format(time.RFC3339Nano), Op: "project_delete", Decision: "allow"}
	if err := st.DeleteProjectWithAudit(ctx, "payments", []audit.Event{deleteEvent}, audit.Retention{}); err != nil {
		t.Fatalf("DeleteProjectWithAudit: %v", err)
	}
	if err := st.ReadProject(ctx, "payments", func(store.ProjectReader) error { return nil }); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("project survived delete: %v", err)
	}
}

func TestStoreIDBeforeInit(t *testing.T) {
	db, err := bolt.Open(filepath.Join(t.TempDir(), "store.db"), 0o600, nil)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	fsm, err := NewFSM(db)
	if err != nil {
		t.Fatalf("NewFSM: %v", err)
	}
	addr, transport := hraft.NewInmemTransport(hraft.ServerAddress("solo"))
	inmem := hraft.NewInmemStore()
	node, err := New(Options{
		ID:            "solo",
		FSM:           fsm,
		Transport:     transport,
		LogStore:      inmem,
		StableStore:   inmem,
		SnapshotStore: hraft.NewInmemSnapshotStore(),
		Timeouts:      fastTimeouts(),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = node.Shutdown() })
	if err := node.Bootstrap([]hraft.Server{{ID: "solo", Address: addr, Suffrage: hraft.Voter}}); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	waitLeader(t, []*Node{node}, 5*time.Second)

	if _, err := NewStore(node).StoreID(context.Background()); !errors.Is(err, store.ErrNotInitialized) {
		t.Fatalf("got %v, want store.ErrNotInitialized", err)
	}
}

func TestReadProjectUsesOneLeaderCheck(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 1)
	leader := cluster.leader(t)
	st := NewStore(leader)

	firstID := "11111111111111111111111111111111"
	secondID := "22222222222222222222222222222222"
	if err := st.PutProject(ctx, "payments", testRecord(2, "index"), 0, []store.SecretRecord{
		{ID: firstID, Record: testRecord(1, "first")},
		{ID: secondID, Record: testRecord(1, "second")},
	}, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}

	before := leader.VerifyCalls()
	if err := st.ReadProject(ctx, "payments", func(reader store.ProjectReader) error {
		if _, err := reader.Index(); err != nil {
			return err
		}
		secrets, err := reader.Secrets([]string{firstID, secondID})
		if err != nil {
			return err
		}
		if len(secrets) != 2 {
			return fmt.Errorf("secrets = %d", len(secrets))
		}
		if _, err := reader.Secret(firstID); err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatalf("ReadProject: %v", err)
	}
	if calls := leader.VerifyCalls() - before; calls != 1 {
		t.Fatalf("VerifyLeader calls = %d, want 1", calls)
	}
}

package raft

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"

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

	if err := st.PutProject(ctx, "payments", testRecord(1, "one"), 0); err != nil {
		t.Fatalf("create: %v", err)
	}
	record, err := st.GetProject(ctx, "payments")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(record.Ciphertext) != "one" {
		t.Fatalf("record = %+v", record)
	}

	if err := st.PutProject(ctx, "payments", testRecord(2, "two"), 1); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := st.PutProject(ctx, "payments", testRecord(3, "three"), 1); !errors.Is(err, store.ErrRevisionConflict) {
		t.Fatalf("stale update: %v", err)
	}
	list, err := st.ListProjects(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].Revision != 2 {
		t.Fatalf("list = %+v", list)
	}
	if _, err := st.GetProject(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("missing project: %v", err)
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

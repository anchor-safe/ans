package raft

import (
	"context"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"

	"github.com/anchor-safe/ans/internal/store"
)

// TestRestoreSeedThreeNodesToQuorum seeds three fresh FSM directories from one
// logical snapshot, bootstraps a three-voter cluster with empty Raft logs, and
// proves the restored data is readable and new writes replicate.
func TestRestoreSeedThreeNodesToQuorum(t *testing.T) {
	ctx := context.Background()
	source := newCluster(t, 3)
	sourceLeader := source.leader(t)
	firstID := "11111111111111111111111111111111"
	secondID := "22222222222222222222222222222222"
	if err := NewStore(sourceLeader).PutProject(ctx, "payments", testRecord(2, "index-value"), 0, []store.SecretRecord{
		{ID: firstID, Record: testRecord(1, "secret-one")},
		{ID: secondID, Record: testRecord(1, "secret-two")},
	}, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}
	doc, err := sourceLeader.FSM().ExportDocument()
	if err != nil {
		t.Fatalf("ExportDocument: %v", err)
	}
	if doc.Meta.StoreID != "store-test" {
		t.Fatalf("store id = %q", doc.Meta.StoreID)
	}

	dirs := []string{t.TempDir(), t.TempDir(), t.TempDir()}
	for _, dir := range dirs {
		if err := ImportDocument(dir, doc); err != nil {
			t.Fatalf("ImportDocument %s: %v", dir, err)
		}
	}
	if err := ImportDocument(dirs[0], doc); err == nil {
		t.Fatal("a second import into the same directory must be refused")
	}

	ids := []string{"n0", "n1", "n2"}
	transports := make([]*hraft.InmemTransport, len(ids))
	addrs := make([]hraft.ServerAddress, len(ids))
	for i, id := range ids {
		addr, transport := hraft.NewInmemTransport(hraft.ServerAddress(id))
		addrs[i], transports[i] = addr, transport
	}
	for i := range ids {
		for j := range ids {
			if i != j {
				transports[i].Connect(addrs[j], transports[j])
			}
		}
	}

	servers := make([]hraft.Server, 0, len(ids))
	for i, id := range ids {
		servers = append(servers, hraft.Server{ID: hraft.ServerID(id), Address: addrs[i], Suffrage: hraft.Voter})
	}
	nodes := make([]*Node, 0, len(ids))
	for i, id := range ids {
		inmem := hraft.NewInmemStore()
		node, err := New(Options{
			ID:            id,
			DataDir:       dirs[i],
			Transport:     transports[i],
			LogStore:      inmem,
			StableStore:   inmem,
			SnapshotStore: hraft.NewInmemSnapshotStore(),
			Timeouts:      fastTimeouts(),
		})
		if err != nil {
			t.Fatalf("New %s: %v", id, err)
		}
		nodes = append(nodes, node)
	}
	t.Cleanup(func() {
		for _, node := range nodes {
			_ = node.Shutdown()
		}
		for _, transport := range transports {
			_ = transport.Close()
		}
	})

	if err := nodes[0].Bootstrap(servers); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	leader := waitLeader(t, nodes, 5*time.Second)

	for _, node := range nodes {
		meta, err := node.FSM().Meta()
		if err != nil {
			t.Fatalf("Meta on %s: %v", node.ID(), err)
		}
		if meta.StoreID != "store-test" {
			t.Fatalf("store id on %s = %q", node.ID(), meta.StoreID)
		}
		index, err := node.FSM().GetProjectIndex("payments")
		if err != nil {
			t.Fatalf("GetProjectIndex on %s: %v", node.ID(), err)
		}
		if string(index.Ciphertext) != "index-value" {
			t.Fatalf("index on %s = %+v", node.ID(), index)
		}
		for id, want := range map[string]string{firstID: "secret-one", secondID: "secret-two"} {
			record, err := node.FSM().GetSecret("payments", id)
			if err != nil {
				t.Fatalf("GetSecret %s on %s: %v", id, node.ID(), err)
			}
			if string(record.Ciphertext) != want {
				t.Fatalf("secret %s on %s = %+v", id, node.ID(), record)
			}
		}
	}

	if err := NewStore(leader).PutProject(ctx, "billing", testRecord(1, "after-restore"), 0, nil, nil); err != nil {
		t.Fatalf("post-restore PutProject: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for _, node := range nodes {
		for {
			record, err := node.FSM().GetProjectIndex("billing")
			if err == nil && string(record.Ciphertext) == "after-restore" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("post-restore write did not reach %s: %v", node.ID(), err)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

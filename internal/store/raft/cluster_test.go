package raft

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

type testCluster struct {
	nodes      []*Node
	dbs        []*bolt.DB
	transports []*hraft.InmemTransport
}

func newCluster(t *testing.T, size int) *testCluster {
	t.Helper()
	ids := []string{"n0", "n1", "n2"}[:size]
	addrs := make([]hraft.ServerAddress, size)
	transports := make([]*hraft.InmemTransport, size)
	for i := range ids {
		addr, transport := hraft.NewInmemTransport(hraft.ServerAddress(ids[i]))
		addrs[i], transports[i] = addr, transport
	}
	for i := range ids {
		for j := range ids {
			if i != j {
				transports[i].Connect(addrs[j], transports[j])
			}
		}
	}

	cluster := &testCluster{}
	servers := make([]hraft.Server, 0, size)
	for i := range ids {
		db, err := bolt.Open(filepath.Join(t.TempDir(), "store.db"), 0o600, nil)
		if err != nil {
			t.Fatalf("open db: %v", err)
		}
		fsm, err := NewFSM(db)
		if err != nil {
			t.Fatalf("NewFSM: %v", err)
		}
		inmem := hraft.NewInmemStore()
		node, err := New(Options{
			ID:            ids[i],
			FSM:           fsm,
			Transport:     transports[i],
			LogStore:      inmem,
			StableStore:   inmem,
			SnapshotStore: hraft.NewInmemSnapshotStore(),
			Timeouts:      fastTimeouts(),
		})
		if err != nil {
			t.Fatalf("New node: %v", err)
		}
		cluster.nodes = append(cluster.nodes, node)
		cluster.dbs = append(cluster.dbs, db)
		cluster.transports = append(cluster.transports, transports[i])
		servers = append(servers, hraft.Server{ID: hraft.ServerID(ids[i]), Address: addrs[i], Suffrage: hraft.Voter})
	}
	t.Cleanup(func() {
		for _, node := range cluster.nodes {
			_ = node.Shutdown()
		}
		for _, transport := range cluster.transports {
			_ = transport.Close()
		}
		for _, db := range cluster.dbs {
			_ = db.Close()
		}
	})

	if err := cluster.nodes[0].Bootstrap(servers); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	leader := waitLeader(t, cluster.nodes, 5*time.Second)
	if _, err := leader.ApplyCommand(command{Op: opInitMeta, StoreID: "store-test", ClusterID: "cluster-test"}); err != nil {
		t.Fatalf("init meta: %v", err)
	}
	return cluster
}

func (c *testCluster) leader(t *testing.T) *Node {
	t.Helper()
	for _, node := range c.nodes {
		if node.IsLeader() {
			return node
		}
	}
	t.Fatal("no leader")
	return nil
}

func (c *testCluster) stop(t *testing.T, node *Node) {
	t.Helper()
	for i, candidate := range c.nodes {
		if candidate == node {
			_ = node.Shutdown()
			_ = c.transports[i].Close()
			return
		}
	}
	t.Fatal("node not in cluster")
}

func (c *testCluster) others(node *Node) []*Node {
	var out []*Node
	for _, candidate := range c.nodes {
		if candidate != node {
			out = append(out, candidate)
		}
	}
	return out
}

func TestThreeNodeReplicationAndFailover(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 3)
	leader := cluster.leader(t)

	st := NewStore(leader)
	firstID := "11111111111111111111111111111111"
	secondID := "22222222222222222222222222222222"
	if err := st.PutProject(ctx, "payments", testRecord(2, "index-value"), 0, []store.SecretRecord{
		{ID: firstID, Record: testRecord(1, "secret-one")},
		{ID: secondID, Record: testRecord(1, "secret-two")},
	}, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}

	cluster.stop(t, leader)
	newLeader := waitLeader(t, cluster.others(leader), 10*time.Second)

	var record model.Record
	var secrets map[string]model.Record
	var readErr error
	if err := NewStore(newLeader).ReadProject(ctx, "payments", func(reader store.ProjectReader) error {
		record, readErr = reader.Index()
		if readErr != nil {
			return readErr
		}
		secrets, readErr = reader.Secrets([]string{firstID, secondID})
		return readErr
	}); err != nil {
		t.Fatalf("ReadProject after failover: %v", err)
	}
	if string(record.Ciphertext) != "index-value" {
		t.Fatalf("index = %+v", record)
	}
	if len(secrets) != 2 || string(secrets[firstID].Ciphertext) != "secret-one" || string(secrets[secondID].Ciphertext) != "secret-two" {
		t.Fatalf("secrets = %+v", secrets)
	}
}

func TestQuorumLossFailsClosed(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 3)
	leader := cluster.leader(t)
	st := NewStore(leader)

	for _, node := range cluster.others(leader) {
		cluster.stop(t, node)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err := st.ReadProject(ctx, "payments", func(store.ProjectReader) error { return nil }); err != nil {
			if err := st.PutProject(ctx, "payments", testRecord(1, "x"), 0, nil, nil); err == nil {
				t.Fatal("write succeeded without quorum")
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the leader kept serving without quorum")
}

func TestStoreIdentityIsReplicated(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 3)
	for _, node := range cluster.nodes {
		deadline := time.Now().Add(5 * time.Second)
		var lastErr error
		for time.Now().Before(deadline) {
			id, err := NewStore(node).StoreID(ctx)
			if err == nil && id == "store-test" {
				lastErr = nil
				break
			}
			lastErr = err
			time.Sleep(20 * time.Millisecond)
		}
		if lastErr != nil {
			t.Fatalf("StoreID on %s never replicated: %v", node.ID(), lastErr)
		}
	}
}

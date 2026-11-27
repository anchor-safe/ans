package audit_test

import (
	"context"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/store/bbolt"
	raftstore "github.com/anchor-safe/ans/internal/store/raft"
)

func fastTimeouts() raftstore.Timeouts {
	return raftstore.Timeouts{
		Heartbeat:         100 * time.Millisecond,
		Election:          100 * time.Millisecond,
		LeaderLease:       50 * time.Millisecond,
		Commit:            10 * time.Millisecond,
		Apply:             3 * time.Second,
		SnapshotInterval:  10 * time.Second,
		SnapshotThreshold: 1 << 20,
		TrailingLogs:      1024,
	}
}

func waitLeader(t *testing.T, nodes []*raftstore.Node) *raftstore.Node {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, node := range nodes {
			if node.IsLeader() {
				return node
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no leader was elected")
	return nil
}

func event(op, caller string, at time.Time) audit.Event {
	return audit.Event{Time: at.UTC().Format(time.RFC3339Nano), Op: op, Caller: caller, Decision: "allow"}
}

func TestAuditFailoverAndRestore(t *testing.T) {
	ctx := context.Background()
	ids := []string{"n0", "n1", "n2"}
	transports := make([]*hraft.InmemTransport, len(ids))
	addrs := make([]hraft.ServerAddress, len(ids))
	peers := make([]raftstore.BootstrapPeer, 0, len(ids))
	for i, id := range ids {
		addr, transport := hraft.NewInmemTransport(hraft.ServerAddress(id))
		addrs[i], transports[i] = addr, transport
		peers = append(peers, raftstore.BootstrapPeer{
			Server: hraft.Server{ID: hraft.ServerID(id), Address: addr, Suffrage: hraft.Voter},
			APIURL: "http://" + id,
		})
	}
	for i := range ids {
		for j := range ids {
			if i != j {
				transports[i].Connect(addrs[j], transports[j])
			}
		}
	}

	nodes := make([]*raftstore.Node, 0, len(ids))
	for i, id := range ids {
		node, err := raftstore.New(raftstore.Options{
			ID: id, DataDir: t.TempDir(), Transport: transports[i], Timeouts: fastTimeouts(),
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
	if _, err := nodes[0].BootstrapIfNeeded(ctx, raftstore.BootstrapOptions{
		Enabled: true,
		Peers:   peers,
		Probe:   func(context.Context, string) (bool, bool, error) { return true, false, nil },
	}); err != nil {
		t.Fatalf("BootstrapIfNeeded: %v", err)
	}
	leader := waitLeader(t, nodes)
	if err := leader.InitMeta("store-audit", "cluster-audit"); err != nil {
		t.Fatalf("InitMeta: %v", err)
	}
	store := raftstore.NewStore(leader)
	now := time.Now().UTC()
	if err := store.AppendAudit(ctx, []audit.Event{
		event("reveal", "alice", now),
		event("delete", "bob", now),
	}, audit.Retention{}); err != nil {
		t.Fatalf("AppendAudit: %v", err)
	}

	for i, node := range nodes {
		if node == leader {
			_ = transports[i].Close()
		}
	}
	_ = leader.Shutdown()
	remaining := make([]*raftstore.Node, 0, 2)
	for _, node := range nodes {
		if node != leader {
			remaining = append(remaining, node)
		}
	}
	newLeader := waitLeader(t, remaining)
	page, err := raftstore.NewStore(newLeader).ListAudit(ctx, audit.ListOptions{})
	if err != nil || len(page.Records) != 2 || page.Records[0].Caller != "bob" {
		t.Fatalf("audit after failover = %+v, %v", page, err)
	}
	if err := raftstore.NewStore(newLeader).AppendAudit(ctx, []audit.Event{event("reveal", "carol", now)}, audit.Retention{}); err != nil {
		t.Fatalf("append after failover: %v", err)
	}
	doc, err := newLeader.FSM().ExportDocument()
	if err != nil {
		t.Fatalf("ExportDocument: %v", err)
	}
	if len(doc.Audit) != 3 {
		t.Fatalf("exported audit = %+v", doc.Audit)
	}

	dir := t.TempDir()
	if err := bbolt.ImportDocument(dir, doc); err != nil {
		t.Fatalf("ImportDocument: %v", err)
	}
	restored, err := bbolt.Open(dir)
	if err != nil {
		t.Fatalf("Open restored: %v", err)
	}
	defer restored.Close()
	page, err = restored.ListAudit(ctx, audit.ListOptions{})
	if err != nil || len(page.Records) != 3 || page.Records[0].Caller != "carol" {
		t.Fatalf("restored audit = %+v, %v", page, err)
	}
}

package raft

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"
)

func newBareNode(t *testing.T, id string) *Node {
	t.Helper()
	db, err := bolt.Open(filepath.Join(t.TempDir(), "store.db"), 0o600, nil)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	fsm, err := NewFSM(db)
	if err != nil {
		t.Fatalf("NewFSM: %v", err)
	}
	addr, transport := hraft.NewInmemTransport(hraft.ServerAddress(id))
	inmem := hraft.NewInmemStore()
	node, err := New(Options{
		ID:            id,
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
	_ = addr
	t.Cleanup(func() {
		_ = node.Shutdown()
		_ = db.Close()
	})
	return node
}

func bootstrapPeer(id string, address hraft.ServerAddress) BootstrapPeer {
	return BootstrapPeer{
		Server: hraft.Server{ID: hraft.ServerID(id), Address: address, Suffrage: hraft.Voter},
		APIURL: "http://" + id,
	}
}

func TestBootstrapIfNeededBootstrapsOnce(t *testing.T) {
	node := newBareNode(t, "n0")
	peers := []BootstrapPeer{
		bootstrapPeer("n0", node.transport.LocalAddr()),
		bootstrapPeer("n1", "n1"),
	}
	probes := 0
	opts := BootstrapOptions{
		Enabled: true,
		Peers:   peers,
		Probe: func(context.Context, string) (bool, bool, error) {
			probes++
			return true, false, nil
		},
	}

	bootstrapped, err := node.BootstrapIfNeeded(context.Background(), opts)
	if err != nil {
		t.Fatalf("first bootstrap: %v", err)
	}
	if !bootstrapped {
		t.Fatal("expected the lowest ID to bootstrap")
	}
	bootstrapped, err = node.BootstrapIfNeeded(context.Background(), opts)
	if err != nil {
		t.Fatalf("second bootstrap: %v", err)
	}
	if bootstrapped {
		t.Fatal("second call must be skipped")
	}
	if probes != 1 {
		t.Fatalf("probe called %d times", probes)
	}
}

func TestBootstrapSkippedWhenPeerHasCluster(t *testing.T) {
	node := newBareNode(t, "n0")
	bootstrapped, err := node.BootstrapIfNeeded(context.Background(), BootstrapOptions{
		Enabled: true,
		Peers: []BootstrapPeer{
			bootstrapPeer("n0", node.transport.LocalAddr()),
			bootstrapPeer("n1", "n1"),
		},
		Probe: func(context.Context, string) (bool, bool, error) { return true, true, nil },
	})
	if err != nil {
		t.Fatalf("BootstrapIfNeeded: %v", err)
	}
	if bootstrapped {
		t.Fatal("must not bootstrap when a peer already has a cluster")
	}
	if existing, err := node.HasExistingState(); err != nil || existing {
		t.Fatalf("existing=%v err=%v", existing, err)
	}
}

func TestBootstrapWaitsForPeers(t *testing.T) {
	node := newBareNode(t, "n0")
	bootstrapped, err := node.BootstrapIfNeeded(context.Background(), BootstrapOptions{
		Enabled: true,
		Peers: []BootstrapPeer{
			bootstrapPeer("n0", node.transport.LocalAddr()),
			bootstrapPeer("n1", "n1"),
		},
		Probe: func(context.Context, string) (bool, bool, error) { return false, false, nil },
	})
	if err == nil {
		t.Fatal("an unreachable peer must defer bootstrap")
	}
	if bootstrapped {
		t.Fatal("must not bootstrap before every peer is reachable")
	}
}

func TestBootstrapOnlyLowestID(t *testing.T) {
	node := newBareNode(t, "n1")
	bootstrapped, err := node.BootstrapIfNeeded(context.Background(), BootstrapOptions{
		Enabled: true,
		Peers: []BootstrapPeer{
			bootstrapPeer("n0", "n0"),
			bootstrapPeer("n1", node.transport.LocalAddr()),
		},
		Probe: func(context.Context, string) (bool, bool, error) { return true, false, nil },
	})
	if err != nil {
		t.Fatalf("BootstrapIfNeeded: %v", err)
	}
	if bootstrapped {
		t.Fatal("only the lowest voter ID may bootstrap")
	}
}

func TestBootstrapForceCandidate(t *testing.T) {
	node := newBareNode(t, "n1")
	bootstrapped, err := node.BootstrapIfNeeded(context.Background(), BootstrapOptions{
		Enabled: true,
		Force:   true,
		Peers: []BootstrapPeer{
			bootstrapPeer("n0", "n0"),
			bootstrapPeer("n1", node.transport.LocalAddr()),
		},
		Probe: func(context.Context, string) (bool, bool, error) { return true, false, nil },
	})
	if err != nil {
		t.Fatalf("BootstrapIfNeeded: %v", err)
	}
	if !bootstrapped {
		t.Fatal("a forced candidate must bootstrap")
	}
}

func TestBootstrapIfNeededDisabled(t *testing.T) {
	node := newBareNode(t, "n1")
	bootstrapped, err := node.BootstrapIfNeeded(context.Background(), BootstrapOptions{Enabled: false})
	if err != nil {
		t.Fatalf("BootstrapIfNeeded: %v", err)
	}
	if bootstrapped {
		t.Fatal("a disabled node must not create a cluster")
	}
}

func TestSingleNodeBootstrap(t *testing.T) {
	node := newBareNode(t, "solo")
	bootstrapped, err := node.BootstrapIfNeeded(context.Background(), BootstrapOptions{Single: true})
	if err != nil {
		t.Fatalf("BootstrapIfNeeded: %v", err)
	}
	if !bootstrapped {
		t.Fatal("expected a single-node bootstrap")
	}
	waitLeader(t, []*Node{node}, 5*time.Second)
	if err := node.VerifyLeader(); err != nil {
		t.Fatalf("VerifyLeader: %v", err)
	}
}

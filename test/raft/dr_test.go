package raft_test

import (
	"context"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
	raftstore "github.com/anchor-safe/ans/internal/store/raft"
)

// TestReplaceLostVoter stops one voter, removes it as dead, starts a fresh
// replacement with the same ID and adds it back. The replacement must catch up
// from the leader's log and serve the restored data.
func TestReplaceLostVoter(t *testing.T) {
	ctx := context.Background()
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

	nodes := make([]*raftstore.Node, 0, len(ids))
	for i, id := range ids {
		dataDir := t.TempDir()
		node, err := raftstore.New(raftstore.Options{
			ID:        id,
			DataDir:   dataDir,
			Transport: transports[i],
			Timeouts:  fastTimeouts(),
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

	peers := make([]raftstore.BootstrapPeer, 0, len(ids))
	for i, id := range ids {
		server := hraft.Server{ID: hraft.ServerID(id), Address: addrs[i], Suffrage: hraft.Voter}
		peers = append(peers, raftstore.BootstrapPeer{Server: server, APIURL: "http://" + id})
	}
	if _, err := nodes[0].BootstrapIfNeeded(ctx, raftstore.BootstrapOptions{
		Enabled: true,
		Peers:   peers,
		Probe:   func(context.Context, string) (bool, bool, error) { return true, false, nil },
	}); err != nil {
		t.Fatalf("BootstrapIfNeeded: %v", err)
	}
	leader := waitDRLeader(t, nodes, 10*time.Second)
	if err := leader.InitMeta("store-dr", "cluster-dr"); err != nil {
		t.Fatalf("InitMeta: %v", err)
	}

	secretID := "11111111111111111111111111111111"
	if err := raftstore.NewStore(leader).PutProject(ctx, "payments", drRecord("index-value"), 0, []store.SecretRecord{
		{ID: secretID, Record: drRecord("secret-value")},
	}, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}

	var lost *raftstore.Node
	lostIndex := -1
	for i, node := range nodes {
		if node != leader {
			lost, lostIndex = node, i
			break
		}
	}
	if lost == nil {
		t.Fatal("no follower to replace")
	}
	lostID := lost.ID()
	_ = lost.Shutdown()
	_ = transports[lostIndex].Close()
	if err := leader.RemoveVoter(ctx, lostID, true, 3*time.Second); err != nil {
		t.Fatalf("RemoveVoter: %v", err)
	}
	status := leader.Status()
	if len(status.Members) != 2 {
		t.Fatalf("members after removal = %+v", status.Members)
	}

	replacementDir := t.TempDir()
	replacementAddr, replacementTransport := hraft.NewInmemTransport(hraft.ServerAddress(lostID))
	for i, transport := range transports {
		if i == lostIndex {
			continue
		}
		transport.Connect(hraft.ServerAddress(lostID), replacementTransport)
		replacementTransport.Connect(addrs[i], transport)
	}
	replacement, err := raftstore.New(raftstore.Options{
		ID:        lostID,
		DataDir:   replacementDir,
		Transport: replacementTransport,
		Timeouts:  fastTimeouts(),
	})
	if err != nil {
		t.Fatalf("New replacement: %v", err)
	}
	nodes[lostIndex] = replacement
	transports[lostIndex] = replacementTransport

	if err := leader.AddVoter(ctx, lostID, string(replacementAddr), 3*time.Second); err != nil {
		t.Fatalf("AddVoter: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		record, err := replacement.FSM().GetProjectIndex("payments")
		if err == nil && string(record.Ciphertext) == "index-value" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("replacement did not catch up: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	secret, err := replacement.FSM().GetSecret("payments", secretID)
	if err != nil || string(secret.Ciphertext) != "secret-value" {
		t.Fatalf("replacement secret = %+v, err = %v", secret, err)
	}
	if members := leader.Status().Members; len(members) != 3 {
		t.Fatalf("members after replacement = %+v", members)
	}
	meta, err := replacement.FSM().Meta()
	if err != nil || meta.StoreID != "store-dr" {
		t.Fatalf("replacement store id = %+v, err = %v", meta, err)
	}
}

func waitDRLeader(t *testing.T, nodes []*raftstore.Node, timeout time.Duration) *raftstore.Node {
	t.Helper()
	deadline := time.Now().Add(timeout)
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

func drRecord(ciphertext string) model.Record {
	return model.Record{V: model.RecordVersion, Alg: model.AlgTinkAES256GCM, Revision: 1, Ciphertext: []byte(ciphertext)}
}

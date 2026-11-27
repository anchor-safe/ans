package raft

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"
)

func TestMembershipSafety(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 3)
	leader := cluster.leader(t)

	if err := leader.AddVoter(ctx, "n3", "n3", time.Second); err != ErrVoterLimit {
		t.Fatalf("voter limit = %v", err)
	}
	if err := leader.AddVoter(ctx, "n0", "n0", time.Second); err == nil {
		t.Fatal("duplicate voter must fail")
	}
	if err := leader.RemoveVoter(ctx, "n1", false, time.Second); err == nil {
		t.Fatal("removal without dead confirmation must fail")
	}
	if err := leader.RemoveVoter(ctx, "n0", true, time.Second); err != ErrLeaderRemoval {
		t.Fatalf("leader removal = %v", err)
	}
	for _, node := range cluster.nodes {
		if node != leader {
			if err := node.AddVoter(ctx, "n3", "n3", time.Second); err != ErrNotLeader {
				t.Fatalf("follower add = %v", err)
			}
			break
		}
	}

	if err := leader.RemoveVoter(ctx, "n1", true, time.Second); err != nil {
		t.Fatalf("remove follower: %v", err)
	}
	config, err := leader.configuration()
	if err != nil {
		t.Fatalf("configuration: %v", err)
	}
	voters := 0
	for _, server := range config.Servers {
		if server.Suffrage == hraft.Voter {
			voters++
		}
	}
	if voters != 2 {
		t.Fatalf("voters = %d", voters)
	}
	if err := leader.RemoveVoter(ctx, "n2", true, time.Second); err != ErrUnsafeRemoval {
		t.Fatalf("below-two removal = %v", err)
	}
	if err := leader.TransferLeader(ctx, "missing", time.Second); err != ErrVoterNotFound {
		t.Fatalf("unknown transfer = %v", err)
	}
	if err := leader.TransferLeader(ctx, "n2", 2*time.Second); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	waitLeader(t, []*Node{leader, cluster.nodes[2]}, 5*time.Second)
}

func TestWaitForVoter(t *testing.T) {
	cluster := newCluster(t, 3)
	leader := cluster.leader(t)
	var status = struct {
		AppliedIndex uint64 `json:"applied_index"`
		Members      []struct {
			ID    string `json:"id"`
			Voter bool   `json:"voter"`
		} `json:"members"`
	}{AppliedIndex: 10, Members: []struct {
		ID    string `json:"id"`
		Voter bool   `json:"voter"`
	}{{ID: "n3", Voter: true}}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(status)
	}))
	defer server.Close()

	if err := leader.WaitForVoter(context.Background(), server.URL, "", "n3", 10, time.Second); err != nil {
		t.Fatalf("WaitForVoter: %v", err)
	}
	if err := leader.WaitForVoter(context.Background(), server.URL, "", "n3", 11, 200*time.Millisecond); err == nil {
		t.Fatal("target ahead of member must time out")
	}
	if err := leader.WaitForVoter(context.Background(), server.URL, "", "other", 1, 200*time.Millisecond); err == nil {
		t.Fatal("wrong member must time out")
	}
}

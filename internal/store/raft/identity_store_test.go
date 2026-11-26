package raft

import (
	"context"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/authz/authztest"
)

func TestRaftIdentityStoreContract(t *testing.T) {
	authztest.Run(t, func(t *testing.T) authz.Store {
		return NewStore(newCluster(t, 1).leader(t))
	})
}

func TestIdentityReplicatesToFollowers(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 3)
	leader := cluster.leader(t)
	stored := identity("id-1", "alice", authz.HashToken("token-1"), map[string]authz.Role{"payments": authz.RoleViewer})
	if err := NewStore(leader).PutIdentity(ctx, stored); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}

	for _, node := range cluster.others(leader) {
		deadline := time.Now().Add(10 * time.Second)
		var lastErr error
		for time.Now().Before(deadline) {
			got, err := NewStore(node).GetIdentityByHash(ctx, stored.TokenHash)
			if err == nil && got.ID == stored.ID {
				lastErr = nil
				break
			}
			lastErr = err
			time.Sleep(20 * time.Millisecond)
		}
		if lastErr != nil {
			t.Fatalf("identity did not replicate to %s: %v", node.ID(), lastErr)
		}
	}
}

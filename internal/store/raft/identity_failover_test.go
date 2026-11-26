package raft

import (
	"context"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authz"
)

func waitIdentity(t *testing.T, nodes []*Node, hash string, want bool) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		consistent := true
		for _, node := range nodes {
			_, err := NewStore(node).GetIdentityByHash(ctx, hash)
			present := err == nil
			if present != want {
				consistent = false
				break
			}
		}
		if consistent {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	if want {
		t.Fatal("identity did not replicate")
	}
	t.Fatal("revocation did not replicate")
}

func TestIdentitySurvivesFailover(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 3)
	leader := cluster.leader(t)
	store := NewStore(leader)

	stored := identity("id-1", "alice", authz.HashToken("token-1"), map[string]authz.Role{"payments": authz.RoleViewer})
	revoked := identity("id-2", "bob", authz.HashToken("token-2"), nil)
	if err := store.PutIdentity(ctx, stored); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	if err := store.PutIdentity(ctx, revoked); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	waitIdentity(t, cluster.others(leader), stored.TokenHash, true)

	if err := store.DeleteIdentity(ctx, revoked.ID); err != nil {
		t.Fatalf("DeleteIdentity: %v", err)
	}
	waitIdentity(t, cluster.others(leader), revoked.TokenHash, false)

	cluster.stop(t, leader)
	newLeader := waitLeader(t, cluster.others(leader), 10*time.Second)

	if _, err := NewStore(newLeader).GetIdentityByHash(ctx, stored.TokenHash); err != nil {
		t.Fatalf("created identity lost after failover: %v", err)
	}
	if _, err := NewStore(newLeader).GetIdentityByHash(ctx, revoked.TokenHash); err != authz.ErrNotFound {
		t.Fatalf("revoked identity still resolves after failover: %v", err)
	}
}

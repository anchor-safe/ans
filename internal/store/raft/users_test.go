package raft

import (
	"context"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authn"
	authnstoretest "github.com/anchor-safe/ans/internal/authn/storetest"
)

func TestUserStoreContract(t *testing.T) {
	authnstoretest.Run(t, func(t *testing.T) authn.Store {
		return NewStore(newCluster(t, 1).leader(t))
	})
}

func TestUserReplicatesToFollowers(t *testing.T) {
	ctx := context.Background()
	cluster := newCluster(t, 3)
	leader := cluster.leader(t)
	now := time.Unix(1000, 0).UTC()
	user := authn.User{
		ID: "u1", Username: "alice", IdentityID: "id-1",
		PasswordHash: "hash", Source: authn.SourceLocal,
		CreatedAt: now, UpdatedAt: now, PasswordChangedAt: now,
	}
	if err := NewStore(leader).PutUser(ctx, user); err != nil {
		t.Fatalf("PutUser: %v", err)
	}
	if err := NewStore(leader).PutSession(ctx, authn.Session{
		TokenHash: "h1", UserID: "u1", IdentityID: "id-1", ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("PutSession: %v", err)
	}

	for _, node := range cluster.others(leader) {
		deadline := time.Now().Add(10 * time.Second)
		var lastErr error
		for time.Now().Before(deadline) {
			got, err := NewStore(node).GetUserByUsername(ctx, "alice")
			if err == nil && got.ID == "u1" {
				lastErr = nil
				break
			}
			lastErr = err
			time.Sleep(20 * time.Millisecond)
		}
		if lastErr != nil {
			t.Fatalf("user did not replicate to %s: %v", node.ID(), lastErr)
		}
	}
}

package bbolt

import (
	"context"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/authz/authztest"
)

func TestIdentityStoreContract(t *testing.T) {
	authztest.Run(t, func(t *testing.T) authz.Store {
		store, err := Open(t.TempDir())
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = store.Close() })
		return store
	})
}

func TestIdentityPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	identity := authz.Identity{ID: "id-1", Name: "alice", TokenHash: authz.HashToken("token-1"), CreatedAt: time.Unix(1, 0).UTC()}
	if err := store.PutIdentity(context.Background(), identity); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	got, err := reopened.GetIdentityByHash(context.Background(), identity.TokenHash)
	if err != nil {
		t.Fatalf("GetIdentityByHash: %v", err)
	}
	if got.ID != identity.ID {
		t.Fatalf("identity = %+v", got)
	}
}

func TestUserIdentityHasNoToken(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()
	identity := authz.Identity{ID: "id-1", Name: "alice", Kind: authz.IdentityKindUser, CreatedAt: time.Unix(1, 0).UTC()}
	if err := store.PutIdentity(context.Background(), identity); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	if _, err := store.GetIdentityByHash(context.Background(), ""); err == nil {
		t.Fatal("user identity resolved by empty hash")
	}
	if err := store.DeleteIdentity(context.Background(), identity.ID); err != nil {
		t.Fatalf("DeleteIdentity: %v", err)
	}
}

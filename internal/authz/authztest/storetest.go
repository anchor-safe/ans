// Package authztest provides the identity Store contract suite and an
// in-memory reference store for tests.
package authztest

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authz"
)

// Run exercises the identity Store contract.
func Run(t *testing.T, open func(t *testing.T) authz.Store) {
	t.Helper()
	ctx := context.Background()

	t.Run("empty", func(t *testing.T) {
		store := open(t)
		list, err := store.ListIdentities(ctx)
		if err != nil {
			t.Fatalf("ListIdentities: %v", err)
		}
		if len(list) != 0 {
			t.Fatalf("expected no identities, got %d", len(list))
		}
	})

	t.Run("create and get", func(t *testing.T) {
		store := open(t)
		identity := testIdentity(t, "alice", map[string]authz.Role{"payments": authz.RoleViewer})
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("PutIdentity: %v", err)
		}
		got, err := store.GetIdentity(ctx, identity.ID)
		if err != nil {
			t.Fatalf("GetIdentity: %v", err)
		}
		assertIdentity(t, got, identity)
		byHash, err := store.GetIdentityByHash(ctx, identity.TokenHash)
		if err != nil {
			t.Fatalf("GetIdentityByHash: %v", err)
		}
		if byHash.ID != identity.ID {
			t.Fatalf("hash lookup returned %q", byHash.ID)
		}
	})

	t.Run("duplicate hash", func(t *testing.T) {
		store := open(t)
		first := testIdentity(t, "alice", nil)
		if err := store.PutIdentity(ctx, first); err != nil {
			t.Fatalf("first put: %v", err)
		}
		second := testIdentity(t, "bob", nil)
		second.TokenHash = first.TokenHash
		if err := store.PutIdentity(ctx, second); err != authz.ErrConflict {
			t.Fatalf("expected authz.ErrConflict, got %v", err)
		}
	})

	t.Run("update bindings", func(t *testing.T) {
		store := open(t)
		identity := testIdentity(t, "alice", nil)
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("create: %v", err)
		}
		identity.Bindings = map[string]authz.Role{"payments": authz.RoleEditor}
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("update: %v", err)
		}
		got, err := store.GetIdentity(ctx, identity.ID)
		if err != nil {
			t.Fatalf("GetIdentity: %v", err)
		}
		if got.RoleFor("payments") != authz.RoleEditor {
			t.Fatalf("bindings = %+v", got.Bindings)
		}
	})

	t.Run("secret scope bindings", func(t *testing.T) {
		store := open(t)
		bindings := map[string]authz.Role{
			"payments":              authz.RoleViewer,
			"payments/dev/database": authz.RoleEditor,
		}
		identity := testIdentity(t, "alice", bindings)
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("PutIdentity: %v", err)
		}
		got, err := store.GetIdentity(ctx, identity.ID)
		if err != nil {
			t.Fatalf("GetIdentity: %v", err)
		}
		if got.RoleForSecret("payments", "dev", "database") != authz.RoleEditor {
			t.Fatalf("secret binding lost: %+v", got.Bindings)
		}
	})

	t.Run("default viewer flag", func(t *testing.T) {
		store := open(t)
		identity := testIdentity(t, "alice", nil)
		identity.DefaultViewer = true
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("create: %v", err)
		}
		got, err := store.GetIdentity(ctx, identity.ID)
		if err != nil {
			t.Fatalf("GetIdentity: %v", err)
		}
		assertIdentity(t, got, identity)

		identity.DefaultViewer = false
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("update: %v", err)
		}
		got, err = store.GetIdentity(ctx, identity.ID)
		if err != nil {
			t.Fatalf("GetIdentity after update: %v", err)
		}
		assertIdentity(t, got, identity)
	})

	t.Run("expiry", func(t *testing.T) {
		store := open(t)
		identity := testIdentity(t, "alice", nil)
		expiry := time.Unix(2_000_000_000, 0).UTC()
		identity.ExpiresAt = &expiry
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("create with expiry: %v", err)
		}
		got, err := store.GetIdentity(ctx, identity.ID)
		if err != nil {
			t.Fatalf("GetIdentity: %v", err)
		}
		assertIdentity(t, got, identity)

		identity.ExpiresAt = nil
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("make perpetual: %v", err)
		}
		got, err = store.GetIdentity(ctx, identity.ID)
		if err != nil {
			t.Fatalf("GetIdentity after perpetual update: %v", err)
		}
		assertIdentity(t, got, identity)
	})

	t.Run("rotate token hash", func(t *testing.T) {
		store := open(t)
		identity := testIdentity(t, "alice", nil)
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("create: %v", err)
		}
		oldHash := identity.TokenHash
		_, newHash, err := authz.NewToken()
		if err != nil {
			t.Fatalf("NewToken: %v", err)
		}
		identity.TokenHash = newHash
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("rotate: %v", err)
		}
		if _, err := store.GetIdentityByHash(ctx, oldHash); err != authz.ErrNotFound {
			t.Fatalf("old hash lookup = %v; want ErrNotFound", err)
		}
		got, err := store.GetIdentityByHash(ctx, newHash)
		if err != nil || got.ID != identity.ID {
			t.Fatalf("new hash lookup = %+v, %v", got, err)
		}
	})

	t.Run("delete", func(t *testing.T) {
		store := open(t)
		identity := testIdentity(t, "alice", nil)
		if err := store.PutIdentity(ctx, identity); err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := store.DeleteIdentity(ctx, identity.ID); err != nil {
			t.Fatalf("DeleteIdentity: %v", err)
		}
		if _, err := store.GetIdentity(ctx, identity.ID); err != authz.ErrNotFound {
			t.Fatalf("expected authz.ErrNotFound, got %v", err)
		}
		if _, err := store.GetIdentityByHash(ctx, identity.TokenHash); err != authz.ErrNotFound {
			t.Fatalf("hash lookup after delete: %v", err)
		}
	})

	t.Run("delete missing", func(t *testing.T) {
		store := open(t)
		if err := store.DeleteIdentity(ctx, "missing"); err != authz.ErrNotFound {
			t.Fatalf("expected authz.ErrNotFound, got %v", err)
		}
	})

	t.Run("list sorted by name", func(t *testing.T) {
		store := open(t)
		for _, name := range []string{"carol", "alice", "bob"} {
			if err := store.PutIdentity(ctx, testIdentity(t, name, nil)); err != nil {
				t.Fatalf("create %s: %v", name, err)
			}
		}
		list, err := store.ListIdentities(ctx)
		if err != nil {
			t.Fatalf("ListIdentities: %v", err)
		}
		if len(list) != 3 || list[0].Name != "alice" || list[1].Name != "bob" || list[2].Name != "carol" {
			t.Fatalf("list = %+v", list)
		}
	})
}

func testIdentity(t *testing.T, name string, bindings map[string]authz.Role) authz.Identity {
	t.Helper()
	id, err := authz.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	_, hash, err := authz.NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	return authz.Identity{
		ID:        id,
		Name:      name,
		Bindings:  bindings,
		TokenHash: hash,
		CreatedAt: time.Unix(1, 0).UTC(),
	}
}

func assertIdentity(t *testing.T, got, want authz.Identity) {
	t.Helper()
	if got.ID != want.ID || got.Name != want.Name || got.Admin != want.Admin || got.DefaultViewer != want.DefaultViewer || got.CanRegisterApps != want.CanRegisterApps || got.TokenHash != want.TokenHash {
		t.Fatalf("identity mismatch: got %+v want %+v", got, want)
	}
	switch {
	case got.ExpiresAt == nil && want.ExpiresAt == nil:
	case got.ExpiresAt == nil || want.ExpiresAt == nil || !got.ExpiresAt.Equal(*want.ExpiresAt):
		t.Fatalf("expiry mismatch: got %v want %v", got.ExpiresAt, want.ExpiresAt)
	}
	if len(got.Bindings) != len(want.Bindings) {
		t.Fatalf("bindings mismatch: got %+v want %+v", got.Bindings, want.Bindings)
	}
	for project, role := range want.Bindings {
		if got.Bindings[project] != role {
			t.Fatalf("binding %s = %q, want %q", project, got.Bindings[project], role)
		}
	}
}

type memoryStore struct {
	mu     sync.RWMutex
	byID   map[string]authz.Identity
	byHash map[string]string
}

// NewMemory returns an in-memory Store for tests.
func NewMemory() authz.Store {
	return &memoryStore{byID: map[string]authz.Identity{}, byHash: map[string]string{}}
}

func (m *memoryStore) ListIdentities(context.Context) ([]authz.Identity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]authz.Identity, 0, len(m.byID))
	for _, identity := range m.byID {
		out = append(out, identity)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].ID < out[j].ID
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *memoryStore) GetIdentity(_ context.Context, id string) (authz.Identity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	identity, ok := m.byID[id]
	if !ok {
		return authz.Identity{}, authz.ErrNotFound
	}
	return identity, nil
}

func (m *memoryStore) GetIdentityByHash(_ context.Context, hash string) (authz.Identity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.byHash[hash]
	if !ok {
		return authz.Identity{}, authz.ErrNotFound
	}
	identity, ok := m.byID[id]
	if !ok {
		return authz.Identity{}, authz.ErrNotFound
	}
	return identity, nil
}

func (m *memoryStore) PutIdentity(_ context.Context, identity authz.Identity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if existingID, ok := m.byHash[identity.TokenHash]; ok && existingID != identity.ID {
		return authz.ErrConflict
	}
	if current, ok := m.byID[identity.ID]; ok && current.TokenHash != identity.TokenHash {
		delete(m.byHash, current.TokenHash)
	}
	m.byID[identity.ID] = identity
	m.byHash[identity.TokenHash] = identity.ID
	return nil
}

func (m *memoryStore) DeleteIdentity(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	identity, ok := m.byID[id]
	if !ok {
		return authz.ErrNotFound
	}
	delete(m.byID, id)
	delete(m.byHash, identity.TokenHash)
	return nil
}

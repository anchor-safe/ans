package bbolt

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/store"
)

const (
	identitiesBucket     = "identities"
	identityHashesBucket = "identity_hashes"
)

var _ authz.Store = (*Store)(nil)
var _ authz.AuditedStore = (*Store)(nil)

// ListIdentities returns identities sorted by name and id.
func (s *Store) ListIdentities(context.Context) ([]authz.Identity, error) {
	var out []authz.Identity
	err := s.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(identitiesBucket))
		if bucket == nil {
			return nil
		}
		return bucket.ForEach(func(_, value []byte) error {
			var identity authz.Identity
			if err := json.Unmarshal(value, &identity); err != nil {
				return err
			}
			out = append(out, identity)
			return nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("list identities: %w", err)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].ID < out[j].ID
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// GetIdentity returns an identity by id.
func (s *Store) GetIdentity(_ context.Context, id string) (authz.Identity, error) {
	var identity authz.Identity
	err := s.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(identitiesBucket))
		if bucket == nil {
			return authz.ErrNotFound
		}
		raw := bucket.Get([]byte(id))
		if raw == nil {
			return authz.ErrNotFound
		}
		return json.Unmarshal(raw, &identity)
	})
	if err != nil {
		return authz.Identity{}, err
	}
	return identity, nil
}

// GetIdentityByHash resolves a token hash to its identity.
func (s *Store) GetIdentityByHash(_ context.Context, hash string) (authz.Identity, error) {
	var identity authz.Identity
	err := s.db.View(func(tx *bolt.Tx) error {
		identities := tx.Bucket([]byte(identitiesBucket))
		hashes := tx.Bucket([]byte(identityHashesBucket))
		if identities == nil || hashes == nil {
			return authz.ErrNotFound
		}
		id := hashes.Get([]byte(hash))
		if id == nil {
			return authz.ErrNotFound
		}
		raw := identities.Get(id)
		if raw == nil {
			return authz.ErrNotFound
		}
		return json.Unmarshal(raw, &identity)
	})
	if err != nil {
		return authz.Identity{}, err
	}
	return identity, nil
}

// PutIdentity inserts or updates an identity and keeps the hash index in sync.
func (s *Store) PutIdentity(_ context.Context, identity authz.Identity) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return putIdentityTx(tx, identity)
	})
}

// PutIdentityWithAudit writes the identity and its audit event in one transaction.
func (s *Store) PutIdentityWithAudit(_ context.Context, identity authz.Identity, event audit.Event, retention audit.Retention) error {
	if err := validateAuditEvent(event); err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := putIdentityTx(tx, identity); err != nil {
			return err
		}
		return appendAuditTx(tx, []audit.Event{event}, retention)
	})
}

func putIdentityTx(tx *bolt.Tx, identity authz.Identity) error {
	if identity.ID == "" {
		return fmt.Errorf("identity id is required")
	}
	kind := identity.EffectiveKind()
	if kind == authz.IdentityKindUser && identity.TokenHash != "" {
		return fmt.Errorf("user identity must not have a token hash")
	}
	if kind == authz.IdentityKindToken && identity.TokenHash == "" {
		return fmt.Errorf("token identity requires a token hash")
	}
	raw, err := json.Marshal(identity)
	if err != nil {
		return fmt.Errorf("encode identity: %w", err)
	}
	identities, err := tx.CreateBucketIfNotExists([]byte(identitiesBucket))
	if err != nil {
		return err
	}
	hashes, err := tx.CreateBucketIfNotExists([]byte(identityHashesBucket))
	if err != nil {
		return err
	}
	if kind == authz.IdentityKindToken {
		if existing := hashes.Get([]byte(identity.TokenHash)); existing != nil && string(existing) != identity.ID {
			return authz.ErrConflict
		}
	}
	if current := identities.Get([]byte(identity.ID)); current != nil {
		var old authz.Identity
		if err := json.Unmarshal(current, &old); err == nil && old.TokenHash != "" && old.TokenHash != identity.TokenHash {
			if err := hashes.Delete([]byte(old.TokenHash)); err != nil {
				return err
			}
		}
	}
	if err := identities.Put([]byte(identity.ID), raw); err != nil {
		return err
	}
	if kind == authz.IdentityKindUser {
		return nil
	}
	return hashes.Put([]byte(identity.TokenHash), []byte(identity.ID))
}

// DeleteIdentity removes an identity and its hash index entry.
func (s *Store) DeleteIdentity(_ context.Context, id string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return deleteIdentityTx(tx, id)
	})
}

// DeleteIdentityWithAudit removes the identity and appends its audit event in
// one transaction.
func (s *Store) DeleteIdentityWithAudit(_ context.Context, id string, event audit.Event, retention audit.Retention) error {
	if err := validateAuditEvent(event); err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := deleteIdentityTx(tx, id); err != nil {
			return err
		}
		if err := appendAuditTx(tx, []audit.Event{event}, retention); err != nil {
			return fmt.Errorf("%w: %v", store.ErrAuditUnavailable, err)
		}
		return nil
	})
}

func deleteIdentityTx(tx *bolt.Tx, id string) error {
	identities := tx.Bucket([]byte(identitiesBucket))
	hashes := tx.Bucket([]byte(identityHashesBucket))
	if identities == nil {
		return authz.ErrNotFound
	}
	raw := identities.Get([]byte(id))
	if raw == nil {
		return authz.ErrNotFound
	}
	var identity authz.Identity
	if err := json.Unmarshal(raw, &identity); err != nil {
		return err
	}
	if err := identities.Delete([]byte(id)); err != nil {
		return err
	}
	if hashes != nil && identity.TokenHash != "" {
		if err := hashes.Delete([]byte(identity.TokenHash)); err != nil {
			return err
		}
	}
	return nil
}

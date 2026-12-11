package raft

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/authz"
)

const (
	identitiesBucket     = "identities"
	identityHashesBucket = "identity_hashes"
)

var (
	errIdentityConflict = errors.New("token hash already exists")
	errIdentityNotFound = errors.New("identity does not exist")
)

func (f *FSM) applyPutIdentity(cmd command) ApplyResult {
	identity := cmd.Identity
	if identity == nil || identity.ID == "" || identity.Name == "" {
		return ApplyResult{Code: codeInvalid, Message: "identity id and name are required"}
	}
	kind := identity.EffectiveKind()
	if kind == authz.IdentityKindUser && identity.TokenHash != "" {
		return ApplyResult{Code: codeInvalid, Message: "user identity must not have a token hash"}
	}
	if kind == authz.IdentityKindToken && identity.TokenHash == "" {
		return ApplyResult{Code: codeInvalid, Message: "token identity requires a token hash"}
	}
	if err := authz.ValidateBindings(identity.Bindings); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	if err := validateAuditEvents(cmd.Audit); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	raw, err := json.Marshal(identity)
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	err = f.db.Update(func(tx *bolt.Tx) error {
		identities := tx.Bucket([]byte(identitiesBucket))
		hashes := tx.Bucket([]byte(identityHashesBucket))
		if kind == authz.IdentityKindToken {
			if existing := hashes.Get([]byte(identity.TokenHash)); existing != nil && string(existing) != identity.ID {
				return errIdentityConflict
			}
		}
		if current := identities.Get([]byte(identity.ID)); current != nil {
			var previous authz.Identity
			if err := json.Unmarshal(current, &previous); err == nil && previous.TokenHash != "" && previous.TokenHash != identity.TokenHash {
				if err := hashes.Delete([]byte(previous.TokenHash)); err != nil {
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
		if err := hashes.Put([]byte(identity.TokenHash), []byte(identity.ID)); err != nil {
			return err
		}
		return appendAuditTx(tx, cmd.Audit, cmd.AuditMax)
	})
	if errors.Is(err, errIdentityConflict) {
		return ApplyResult{Code: codeConflict, Message: "token hash already exists"}
	}
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) applyDeleteIdentity(cmd command) ApplyResult {
	if cmd.IdentityID == "" {
		return ApplyResult{Code: codeInvalid, Message: "identity id is required"}
	}
	if err := validateAuditEvents(cmd.Audit); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	err := f.db.Update(func(tx *bolt.Tx) error {
		identities := tx.Bucket([]byte(identitiesBucket))
		hashes := tx.Bucket([]byte(identityHashesBucket))
		raw := identities.Get([]byte(cmd.IdentityID))
		if raw == nil {
			return errIdentityNotFound
		}
		var identity authz.Identity
		if err := json.Unmarshal(raw, &identity); err != nil {
			return err
		}
		if err := identities.Delete([]byte(cmd.IdentityID)); err != nil {
			return err
		}
		if identity.TokenHash != "" {
			if err := hashes.Delete([]byte(identity.TokenHash)); err != nil {
				return err
			}
		}
		if err := appendAuditTx(tx, cmd.Audit, cmd.AuditMax); err != nil {
			return fmt.Errorf("%w: %v", errAuditUnavailable, err)
		}
		return nil
	})
	if errors.Is(err, errIdentityNotFound) {
		return ApplyResult{Code: codeNotFound, Message: "identity does not exist"}
	}
	if errors.Is(err, errAuditUnavailable) {
		return ApplyResult{Code: codeAuditUnavailable, Message: err.Error()}
	}
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

// ListIdentities returns identities sorted by name and id.
func (f *FSM) ListIdentities() ([]authz.Identity, error) {
	var out []authz.Identity
	err := f.db.View(func(tx *bolt.Tx) error {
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
func (f *FSM) GetIdentity(id string) (authz.Identity, error) {
	var identity authz.Identity
	err := f.db.View(func(tx *bolt.Tx) error {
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
func (f *FSM) GetIdentityByHash(hash string) (authz.Identity, error) {
	var identity authz.Identity
	err := f.db.View(func(tx *bolt.Tx) error {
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

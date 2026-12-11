// Package backup defines the logical snapshot format, manifest, archive and
// restore primitives used by S3 backups. It owns no storage or network code.
package backup

import (
	"errors"
	"fmt"
	"strings"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

// Schema is the logical snapshot schema. It matches the store schema and the
// existing Raft FSM snapshot.
const Schema = 4

// Meta identifies the store and cluster that produced a snapshot.
type Meta struct {
	StoreID       string `json:"store_id"`
	ClusterID     string `json:"cluster_id,omitempty"`
	SchemaVersion int    `json:"schema_version"`
}

// Document is the portable, encrypted representation of a store. It contains
// no plaintext values and no encryption key.
type Document struct {
	Schema     int                       `json:"schema"`
	Meta       Meta                      `json:"meta"`
	Projects   map[string]model.Record   `json:"projects"`
	Secrets    map[string]model.Record   `json:"secrets,omitempty"`
	Identities map[string]authz.Identity `json:"identities,omitempty"`
	Users      map[string]authn.User     `json:"users,omitempty"`
	// Sessions are written only in Raft FSM snapshots. S3 backups never
	// include them, so a restore cannot resurrect a live login token.
	Sessions map[string]authn.Session `json:"sessions,omitempty"`
	Audit    []audit.Record           `json:"audit,omitempty"`
	Refs     []store.AppRef           `json:"app_refs,omitempty"`
}

// Validate checks the envelope and identity references without decrypting any
// record. Ciphertext is opaque to this package.
func (d Document) Validate() error {
	if d.Schema != Schema {
		return fmt.Errorf("backup: unsupported schema %d; want %d", d.Schema, Schema)
	}
	if d.Meta.SchemaVersion != Schema {
		return fmt.Errorf("backup: meta schema %d; want %d", d.Meta.SchemaVersion, Schema)
	}
	if strings.TrimSpace(d.Meta.StoreID) == "" {
		return errors.New("backup: store id is required")
	}
	if d.Projects == nil || d.Secrets == nil {
		return errors.New("backup: project and secret maps are required")
	}
	for name := range d.Projects {
		if strings.TrimSpace(name) == "" {
			return errors.New("backup: empty project name")
		}
	}
	for key := range d.Secrets {
		slash := strings.Index(key, "/")
		if slash <= 0 || slash == len(key)-1 {
			return fmt.Errorf("backup: invalid secret key %q", key)
		}
	}
	for id, identity := range d.Identities {
		if strings.TrimSpace(id) == "" || identity.ID != id {
			return fmt.Errorf("backup: identity key %q does not match id %q", id, identity.ID)
		}
		if identity.EffectiveKind() == authz.IdentityKindToken && strings.TrimSpace(identity.TokenHash) == "" {
			return fmt.Errorf("backup: identity %q has no token hash", id)
		}
		if identity.EffectiveKind() == authz.IdentityKindUser && identity.TokenHash != "" {
			return fmt.Errorf("backup: user identity %q has a token hash", id)
		}
	}
	for id, user := range d.Users {
		if strings.TrimSpace(id) == "" || user.ID != id {
			return fmt.Errorf("backup: user key %q does not match id %q", id, user.ID)
		}
		if strings.TrimSpace(user.Username) == "" || strings.TrimSpace(user.IdentityID) == "" || strings.TrimSpace(user.PasswordHash) == "" {
			return fmt.Errorf("backup: user %q is incomplete", id)
		}
	}
	for hash, session := range d.Sessions {
		if strings.TrimSpace(hash) == "" || session.TokenHash != hash || session.UserID == "" || session.IdentityID == "" || session.ExpiresAt.IsZero() {
			return fmt.Errorf("backup: invalid session %q", hash)
		}
	}
	for i, record := range d.Audit {
		if record.ID == 0 {
			return errors.New("backup: audit id must be positive")
		}
		if i > 0 && record.ID <= d.Audit[i-1].ID {
			return errors.New("backup: audit ids must be strictly increasing")
		}
		if record.Time == "" || record.Op == "" || record.Decision == "" {
			return fmt.Errorf("backup: audit record %d is incomplete", record.ID)
		}
	}
	seenRefs := make(map[string]struct{}, len(d.Refs))
	for i, app := range d.Refs {
		if err := app.Validate(); err != nil {
			return fmt.Errorf("backup: app ref %d: %w", i, err)
		}
		if len(app.Refs) == 0 {
			return fmt.Errorf("backup: app ref %d has no references", i)
		}
		if _, exists := seenRefs[app.Key()]; exists {
			return fmt.Errorf("backup: duplicate app ref %q", app.Key())
		}
		seenRefs[app.Key()] = struct{}{}
	}
	return nil
}

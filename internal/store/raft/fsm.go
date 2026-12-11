// Package raft implements the replicated store: a deterministic FSM on bbolt, a
// Raft node wrapper and the Store adapter behind the shared contract.
package raft

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/refindex"
)

const (
	metaBucket           = "meta"
	projectsBucket       = "projects"
	secretsBucket        = "secrets"
	auditBucket          = "audit"
	auditMetaBucket      = "audit_meta"
	usersBucket          = "users"
	usernamesBucket      = "usernames"
	userIdentitiesBucket = "user_identities"
	sessionsBucket       = "sessions"
	userSessionsBucket   = "user_sessions"
	identityKey          = "identity"
	schemaVersion        = 1

	opInitMeta           = "init_meta"
	opPutProject         = "put_project"
	opDeleteProject      = "delete_project"
	opPutIdentity        = "put_identity"
	opDeleteIdentity     = "delete_identity"
	opPutUser            = "put_user"
	opDeleteUser         = "delete_user"
	opPutSession         = "put_session"
	opDeleteSession      = "delete_session"
	opDeleteUserSessions = "delete_user_sessions"
	opAppendAudit        = "append_audit"
	opPruneAudit         = "prune_audit"
	opPutAppRefs         = "put_app_refs"
	opDeleteAppRefs      = "delete_app_refs"

	codeConflict         = "revision_conflict"
	codeInvalid          = "invalid"
	codeNotFound         = "not_found"
	codeAuditUnavailable = "audit_unavailable"
)

var (
	errConflict         = errors.New("revision conflict")
	errIdentityMismatch = errors.New("identity mismatch")
	errAuditUnavailable = errors.New("audit unavailable")
)

// Meta is the replicated identity of the cluster and store.
type Meta struct {
	StoreID       string `json:"store_id"`
	ClusterID     string `json:"cluster_id"`
	SchemaVersion int    `json:"schema_version"`
}

// ApplyResult is the deterministic outcome of one command.
type ApplyResult struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

type secretPut struct {
	ID     string       `json:"id"`
	Record model.Record `json:"record"`
}

type command struct {
	Op            string          `json:"op"`
	StoreID       string          `json:"store_id,omitempty"`
	ClusterID     string          `json:"cluster_id,omitempty"`
	SchemaVersion int             `json:"schema_version,omitempty"`
	Project       string          `json:"project,omitempty"`
	Index         *model.Record   `json:"index,omitempty"`
	IfRevision    uint64          `json:"if_revision,omitempty"`
	PutSecrets    []secretPut     `json:"put_secrets,omitempty"`
	DeleteSecrets []string        `json:"delete_secrets,omitempty"`
	Identity      *authz.Identity `json:"identity,omitempty"`
	IdentityID    string          `json:"identity_id,omitempty"`
	User          *authn.User     `json:"user,omitempty"`
	UserID        string          `json:"user_id,omitempty"`
	Session       *authn.Session  `json:"session,omitempty"`
	TokenHash     string          `json:"token_hash,omitempty"`
	Audit         []audit.Event   `json:"audit,omitempty"`
	AuditMax      int             `json:"audit_max,omitempty"`
	AuditBefore   string          `json:"audit_before,omitempty"`
	AppRef        *store.AppRef   `json:"app_ref,omitempty"`
	AppKey        string          `json:"app_key,omitempty"`
}

// FSM applies replicated commands into a bbolt database.
type FSM struct {
	db *bolt.DB
}

// NewFSM initializes the buckets in db.
func NewFSM(db *bolt.DB) (*FSM, error) {
	if db == nil {
		return nil, errors.New("raft: fsm database is required")
	}
	if err := db.Update(func(tx *bolt.Tx) error {
		if _, err := tx.CreateBucketIfNotExists([]byte(metaBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(projectsBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(secretsBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(identitiesBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(identityHashesBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(usersBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(usernamesBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(userIdentitiesBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(sessionsBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(userSessionsBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(auditBucket)); err != nil {
			return err
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(auditMetaBucket)); err != nil {
			return err
		}
		return refindex.EnsureBuckets(tx)
	}); err != nil {
		return nil, fmt.Errorf("init fsm buckets: %w", err)
	}
	return &FSM{db: db}, nil
}

// Apply implements raft.FSM. It never uses the clock or randomness.
func (f *FSM) Apply(log *hraft.Log) any {
	var cmd command
	if err := json.Unmarshal(log.Data, &cmd); err != nil {
		return ApplyResult{Code: codeInvalid, Message: "malformed command"}
	}
	switch cmd.Op {
	case opInitMeta:
		return f.applyInitMeta(cmd)
	case opPutProject:
		return f.applyPutProject(cmd)
	case opDeleteProject:
		return f.applyDeleteProject(cmd)
	case opPutIdentity:
		return f.applyPutIdentity(cmd)
	case opDeleteIdentity:
		return f.applyDeleteIdentity(cmd)
	case opPutUser:
		return f.applyPutUser(cmd)
	case opDeleteUser:
		return f.applyDeleteUser(cmd)
	case opPutSession:
		return f.applyPutSession(cmd)
	case opDeleteSession:
		return f.applyDeleteSession(cmd)
	case opDeleteUserSessions:
		return f.applyDeleteUserSessions(cmd)
	case opAppendAudit:
		return f.applyAppendAudit(cmd)
	case opPruneAudit:
		return f.applyPruneAudit(cmd)
	case opPutAppRefs:
		return f.applyPutAppRefs(cmd)
	case opDeleteAppRefs:
		return f.applyDeleteAppRefs(cmd)
	default:
		return ApplyResult{Code: codeInvalid, Message: "unknown command " + cmd.Op}
	}
}

func (f *FSM) applyInitMeta(cmd command) ApplyResult {
	if cmd.StoreID == "" || cmd.ClusterID == "" {
		return ApplyResult{Code: codeInvalid, Message: "store_id and cluster_id are required"}
	}
	err := f.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(metaBucket))
		existing := bucket.Get([]byte(identityKey))
		if existing != nil {
			var current Meta
			if err := json.Unmarshal(existing, &current); err != nil {
				return err
			}
			if current.StoreID != cmd.StoreID || current.ClusterID != cmd.ClusterID {
				return errIdentityMismatch
			}
			return nil
		}
		raw, err := json.Marshal(Meta{StoreID: cmd.StoreID, ClusterID: cmd.ClusterID, SchemaVersion: schemaVersion})
		if err != nil {
			return err
		}
		return bucket.Put([]byte(identityKey), raw)
	})
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) applyPutProject(cmd command) ApplyResult {
	if cmd.Project == "" || cmd.Index == nil {
		return ApplyResult{Code: codeInvalid, Message: "project and index are required"}
	}
	if err := validateAuditEvents(cmd.Audit); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	raw, err := json.Marshal(cmd.Index)
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	err = f.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(projectsBucket))
		current := bucket.Get([]byte(cmd.Project))
		switch {
		case cmd.IfRevision == 0:
			if current != nil {
				return errConflict
			}
		case current == nil:
			return errConflict
		default:
			var record model.Record
			if err := json.Unmarshal(current, &record); err != nil {
				return err
			}
			if record.Revision != cmd.IfRevision {
				return errConflict
			}
		}
		secrets := tx.Bucket([]byte(secretsBucket))
		for _, id := range cmd.DeleteSecrets {
			if err := secrets.Delete(secretKey(cmd.Project, id)); err != nil {
				return err
			}
		}
		for _, put := range cmd.PutSecrets {
			rawSecret, err := json.Marshal(put.Record)
			if err != nil {
				return err
			}
			if err := secrets.Put(secretKey(cmd.Project, put.ID), rawSecret); err != nil {
				return err
			}
		}
		if err := bucket.Put([]byte(cmd.Project), raw); err != nil {
			return err
		}
		if err := appendAuditTx(tx, cmd.Audit, cmd.AuditMax); err != nil {
			return fmt.Errorf("%w: %v", errAuditUnavailable, err)
		}
		return nil
	})
	if errors.Is(err, errConflict) {
		return ApplyResult{Code: codeConflict}
	}
	if errors.Is(err, errAuditUnavailable) {
		return ApplyResult{Code: codeAuditUnavailable, Message: err.Error()}
	}
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) applyDeleteProject(cmd command) ApplyResult {
	if cmd.Project == "" {
		return ApplyResult{Code: codeInvalid, Message: "project is required"}
	}
	if err := validateAuditEvents(cmd.Audit); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	err := f.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(projectsBucket))
		if bucket.Get([]byte(cmd.Project)) == nil {
			return store.ErrNotFound
		}
		if err := bucket.Delete([]byte(cmd.Project)); err != nil {
			return err
		}
		secrets := tx.Bucket([]byte(secretsBucket))
		prefix := []byte(cmd.Project + "/")
		cursor := secrets.Cursor()
		for k, _ := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = cursor.Seek(prefix) {
			if err := cursor.Delete(); err != nil {
				return err
			}
		}
		if err := appendAuditTx(tx, cmd.Audit, cmd.AuditMax); err != nil {
			return fmt.Errorf("%w: %v", errAuditUnavailable, err)
		}
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return ApplyResult{Code: codeNotFound}
	}
	if errors.Is(err, errAuditUnavailable) {
		return ApplyResult{Code: codeAuditUnavailable, Message: err.Error()}
	}
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

// Meta returns the replicated identity.
func (f *FSM) Meta() (Meta, error) {
	var meta Meta
	err := f.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket([]byte(metaBucket)).Get([]byte(identityKey))
		if raw == nil {
			return store.ErrNotFound
		}
		return json.Unmarshal(raw, &meta)
	})
	return meta, err
}

// GetProjectIndex reads an index from local FSM state.
func (f *FSM) GetProjectIndex(project string) (model.Record, error) {
	var record model.Record
	err := f.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket([]byte(projectsBucket)).Get([]byte(project))
		if raw == nil {
			return store.ErrNotFound
		}
		return json.Unmarshal(raw, &record)
	})
	return record, err
}

// GetSecret reads one secret record from local FSM state.
func (f *FSM) GetSecret(project, id string) (model.Record, error) {
	var record model.Record
	err := f.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket([]byte(secretsBucket)).Get(secretKey(project, id))
		if raw == nil {
			return fmt.Errorf("%w: secret %q is missing", model.ErrCorrupt, id)
		}
		return json.Unmarshal(raw, &record)
	})
	return record, err
}

// GetSecrets reads several secret records from local FSM state.
func (f *FSM) GetSecrets(project string, ids []string) (map[string]model.Record, error) {
	out := make(map[string]model.Record, len(ids))
	err := f.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(secretsBucket))
		for _, id := range ids {
			raw := bucket.Get(secretKey(project, id))
			if raw == nil {
				return fmt.Errorf("%w: secret %q is missing", model.ErrCorrupt, id)
			}
			var record model.Record
			if err := json.Unmarshal(raw, &record); err != nil {
				return err
			}
			out[id] = record
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListProjects returns encrypted indexes sorted by name.
func (f *FSM) ListProjects() ([]store.ProjectIndex, error) {
	var out []store.ProjectIndex
	err := f.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte(projectsBucket)).ForEach(func(k, v []byte) error {
			var record model.Record
			if err := json.Unmarshal(v, &record); err != nil {
				return err
			}
			out = append(out, store.ProjectIndex{Name: string(k), Record: record})
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func secretKey(project, id string) []byte { return []byte(project + "/" + id) }

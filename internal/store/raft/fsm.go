// Package raft implements the replicated store: a deterministic FSM on bbolt, a
// Raft node wrapper and the Store adapter behind the shared contract.
package raft

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

const (
	metaBucket     = "meta"
	projectsBucket = "projects"
	identityKey    = "identity"
	schemaVersion  = 1
	snapshotSchema = 2

	opInitMeta       = "init_meta"
	opPutProject     = "put_project"
	opDeleteProject  = "delete_project"
	opPutIdentity    = "put_identity"
	opDeleteIdentity = "delete_identity"

	codeConflict = "revision_conflict"
	codeInvalid  = "invalid"
	codeNotFound = "not_found"
)

var (
	errConflict         = errors.New("revision conflict")
	errIdentityMismatch = errors.New("identity mismatch")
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

type command struct {
	Op            string          `json:"op"`
	StoreID       string          `json:"store_id,omitempty"`
	ClusterID     string          `json:"cluster_id,omitempty"`
	SchemaVersion int             `json:"schema_version,omitempty"`
	Project       string          `json:"project,omitempty"`
	Record        *model.Record   `json:"record,omitempty"`
	IfRevision    uint64          `json:"if_revision,omitempty"`
	Identity      *authz.Identity `json:"identity,omitempty"`
	IdentityID    string          `json:"identity_id,omitempty"`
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
		if _, err := tx.CreateBucketIfNotExists([]byte(identitiesBucket)); err != nil {
			return err
		}
		_, err := tx.CreateBucketIfNotExists([]byte(identityHashesBucket))
		return err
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
	if cmd.Project == "" || cmd.Record == nil {
		return ApplyResult{Code: codeInvalid, Message: "project and record are required"}
	}
	raw, err := json.Marshal(cmd.Record)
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
		return bucket.Put([]byte(cmd.Project), raw)
	})
	if errors.Is(err, errConflict) {
		return ApplyResult{Code: codeConflict}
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
	err := f.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(projectsBucket))
		if bucket.Get([]byte(cmd.Project)) == nil {
			return store.ErrNotFound
		}
		return bucket.Delete([]byte(cmd.Project))
	})
	if errors.Is(err, store.ErrNotFound) {
		return ApplyResult{Code: codeNotFound}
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

// GetProject reads a record from local FSM state.
func (f *FSM) GetProject(project string) (model.Record, error) {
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

// ListProjects returns project summaries sorted by name.
func (f *FSM) ListProjects() ([]store.ProjectMeta, error) {
	var out []store.ProjectMeta
	err := f.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte(projectsBucket)).ForEach(func(k, v []byte) error {
			var record model.Record
			if err := json.Unmarshal(v, &record); err != nil {
				return err
			}
			out = append(out, store.ProjectMeta{Name: string(k), Revision: record.Revision})
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

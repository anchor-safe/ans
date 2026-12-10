// Package bbolt implements the Store contract on top of a single bbolt file.
// The file lock guarantees that only one process opens a data directory.
package bbolt

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
	berrors "go.etcd.io/bbolt/errors"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/refindex"
)

const (
	metaBucket     = "meta"
	projectsBucket = "projects"
	secretsBucket  = "secrets"
	storeIDKey     = "store_id"
	schemaKey      = "schema_version"
	schemaVersion  = "3"
	fileName       = "store.db"
)

// Store is a bbolt-backed implementation of store.Store.
type Store struct {
	db   *bolt.DB
	path string
}

// Open opens or creates the store in dir. It waits up to two seconds for the
// file lock before reporting that another process holds it.
func Open(dir string) (*Store, error) {
	return OpenWithTimeout(dir, 2*time.Second)
}

// OpenWithTimeout is Open with an explicit lock timeout, used by tests.
func OpenWithTimeout(dir string, timeout time.Duration) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	path := filepath.Join(dir, fileName)
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: timeout})
	if err != nil {
		if errors.Is(err, berrors.ErrTimeout) {
			return nil, fmt.Errorf("store %s is locked by another process: %w", path, err)
		}
		return nil, fmt.Errorf("open store %s: %w", path, err)
	}
	s := &Store{db: db, path: path}
	if err := s.initialize(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) initialize() error {
	return s.db.Update(func(tx *bolt.Tx) error {
		meta, err := tx.CreateBucketIfNotExists([]byte(metaBucket))
		if err != nil {
			return fmt.Errorf("create meta bucket: %w", err)
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(projectsBucket)); err != nil {
			return fmt.Errorf("create projects bucket: %w", err)
		}
		if _, err := tx.CreateBucketIfNotExists([]byte(secretsBucket)); err != nil {
			return fmt.Errorf("create secrets bucket: %w", err)
		}
		if err := refindex.EnsureBuckets(tx); err != nil {
			return err
		}
		if raw := meta.Get([]byte(schemaKey)); raw != nil && string(raw) != schemaVersion {
			return fmt.Errorf("store schema %q is unsupported; use a fresh schema-4 store", raw)
		}
		if err := meta.Put([]byte(schemaKey), []byte(schemaVersion)); err != nil {
			return err
		}
		if meta.Get([]byte(storeIDKey)) == nil {
			id, err := newStoreID()
			if err != nil {
				return err
			}
			if err := meta.Put([]byte(storeIDKey), []byte(id)); err != nil {
				return err
			}
		}
		return nil
	})
}

func newStoreID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate store id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// Path reports the data file location.
func (s *Store) Path() string { return s.path }

// StoreID returns the immutable identifier created on first open.
func (s *Store) StoreID(context.Context) (string, error) {
	var id string
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket([]byte(metaBucket)).Get([]byte(storeIDKey))
		if raw == nil {
			return errors.New("store id missing")
		}
		id = string(raw)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("read store id: %w", err)
	}
	return id, nil
}

// ListProjects returns encrypted indexes sorted by name.
func (s *Store) ListProjects(context.Context) ([]store.ProjectIndex, error) {
	var out []store.ProjectIndex
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte(projectsBucket)).ForEach(func(k, v []byte) error {
			var rec model.Record
			if err := json.Unmarshal(v, &rec); err != nil {
				return fmt.Errorf("decode index %q: %w", k, err)
			}
			out = append(out, store.ProjectIndex{Name: string(k), Record: rec})
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ReadProject returns the index and requested secrets under one bbolt read
// transaction.
func (s *Store) ReadProject(_ context.Context, project string, fn func(store.ProjectReader) error) error {
	return s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket([]byte(projectsBucket)).Get([]byte(project))
		if raw == nil {
			return store.ErrNotFound
		}
		var index model.Record
		if err := json.Unmarshal(raw, &index); err != nil {
			return fmt.Errorf("decode index %q: %w", project, err)
		}
		return fn(boltReader{tx: tx, project: project, index: index})
	})
}

// PutProject applies an index CAS plus secret puts/deletes in one transaction.
func (s *Store) PutProject(_ context.Context, project string, index model.Record, ifRevision uint64, puts []store.SecretRecord, deletes []string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return putProjectTx(tx, project, index, ifRevision, puts, deletes)
	})
}

// PutProjectWithAudit applies the project mutation and appends audit events in
// one transaction.
func (s *Store) PutProjectWithAudit(_ context.Context, project string, index model.Record, ifRevision uint64, puts []store.SecretRecord, deletes []string, events []audit.Event, retention audit.Retention) error {
	for _, event := range events {
		if err := validateAuditEvent(event); err != nil {
			return err
		}
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := putProjectTx(tx, project, index, ifRevision, puts, deletes); err != nil {
			return err
		}
		if err := appendAuditTx(tx, events, retention); err != nil {
			return fmt.Errorf("%w: %v", store.ErrAuditUnavailable, err)
		}
		return nil
	})
}

func putProjectTx(tx *bolt.Tx, project string, index model.Record, ifRevision uint64, puts []store.SecretRecord, deletes []string) error {
	rawIndex, err := json.Marshal(index)
	if err != nil {
		return fmt.Errorf("encode index %q: %w", project, err)
	}
	projects := tx.Bucket([]byte(projectsBucket))
	current := projects.Get([]byte(project))
	switch {
	case ifRevision == 0:
		if current != nil {
			return store.ErrRevisionConflict
		}
	case current == nil:
		return store.ErrRevisionConflict
	default:
		var cur model.Record
		if err := json.Unmarshal(current, &cur); err != nil {
			return fmt.Errorf("decode index %q: %w", project, err)
		}
		if cur.Revision != ifRevision {
			return store.ErrRevisionConflict
		}
	}
	secrets := tx.Bucket([]byte(secretsBucket))
	for _, id := range deletes {
		if err := secrets.Delete(secretKey(project, id)); err != nil {
			return err
		}
	}
	for _, put := range puts {
		raw, err := json.Marshal(put.Record)
		if err != nil {
			return fmt.Errorf("encode secret %q: %w", put.ID, err)
		}
		if err := secrets.Put(secretKey(project, put.ID), raw); err != nil {
			return err
		}
	}
	return projects.Put([]byte(project), rawIndex)
}

// DeleteProject removes the index and every secret record for project.
func (s *Store) DeleteProject(_ context.Context, project string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return deleteProjectTx(tx, project)
	})
}

// DeleteProjectWithAudit removes the project and appends audit events in one
// transaction.
func (s *Store) DeleteProjectWithAudit(_ context.Context, project string, events []audit.Event, retention audit.Retention) error {
	for _, event := range events {
		if err := validateAuditEvent(event); err != nil {
			return err
		}
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := deleteProjectTx(tx, project); err != nil {
			return err
		}
		if err := appendAuditTx(tx, events, retention); err != nil {
			return fmt.Errorf("%w: %v", store.ErrAuditUnavailable, err)
		}
		return nil
	})
}

func deleteProjectTx(tx *bolt.Tx, project string) error {
	projects := tx.Bucket([]byte(projectsBucket))
	if projects.Get([]byte(project)) == nil {
		return store.ErrNotFound
	}
	if err := projects.Delete([]byte(project)); err != nil {
		return err
	}
	secrets := tx.Bucket([]byte(secretsBucket))
	prefix := []byte(project + "/")
	cursor := secrets.Cursor()
	for k, _ := cursor.Seek(prefix); k != nil && strings.HasPrefix(string(k), string(prefix)); k, _ = cursor.Seek(prefix) {
		if err := cursor.Delete(); err != nil {
			return err
		}
	}
	return nil
}

// Close releases the file lock.
func (s *Store) Close() error { return s.db.Close() }

func secretKey(project, id string) []byte { return []byte(project + "/" + id) }

type boltReader struct {
	tx      *bolt.Tx
	project string
	index   model.Record
}

func (r boltReader) Index() (model.Record, error) { return r.index, nil }

func (r boltReader) Secret(id string) (model.Record, error) {
	raw := r.tx.Bucket([]byte(secretsBucket)).Get(secretKey(r.project, id))
	if raw == nil {
		return model.Record{}, fmt.Errorf("%w: secret %q is missing", model.ErrCorrupt, id)
	}
	var rec model.Record
	if err := json.Unmarshal(raw, &rec); err != nil {
		return model.Record{}, fmt.Errorf("%w: decode secret %q: %v", model.ErrCorrupt, id, err)
	}
	return rec, nil
}

func (r boltReader) Secrets(ids []string) (map[string]model.Record, error) {
	out := make(map[string]model.Record, len(ids))
	for _, id := range ids {
		rec, err := r.Secret(id)
		if err != nil {
			return nil, err
		}
		out[id] = rec
	}
	return out, nil
}

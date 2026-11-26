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
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

const (
	metaBucket     = "meta"
	projectsBucket = "projects"
	storeIDKey     = "store_id"
	schemaKey      = "schema_version"
	schemaVersion  = "1"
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
		if errors.Is(err, bolt.ErrTimeout) {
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
		if meta.Get([]byte(schemaKey)) == nil {
			if err := meta.Put([]byte(schemaKey), []byte(schemaVersion)); err != nil {
				return err
			}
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

// ListProjects returns project summaries sorted by name.
func (s *Store) ListProjects(context.Context) ([]store.ProjectMeta, error) {
	var out []store.ProjectMeta
	err := s.db.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte(projectsBucket)).ForEach(func(k, v []byte) error {
			var rec model.Record
			if err := json.Unmarshal(v, &rec); err != nil {
				return fmt.Errorf("decode project %q: %w", k, err)
			}
			out = append(out, store.ProjectMeta{Name: string(k), Revision: rec.Revision})
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// GetProject returns the stored record.
func (s *Store) GetProject(_ context.Context, project string) (model.Record, error) {
	var rec model.Record
	err := s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket([]byte(projectsBucket)).Get([]byte(project))
		if raw == nil {
			return store.ErrNotFound
		}
		if err := json.Unmarshal(raw, &rec); err != nil {
			return fmt.Errorf("decode project %q: %w", project, err)
		}
		return nil
	})
	if errors.Is(err, store.ErrNotFound) {
		return model.Record{}, store.ErrNotFound
	}
	if err != nil {
		return model.Record{}, err
	}
	return rec, nil
}

// DeleteProject removes a project record.
func (s *Store) DeleteProject(_ context.Context, project string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(projectsBucket))
		if b.Get([]byte(project)) == nil {
			return store.ErrNotFound
		}
		return b.Delete([]byte(project))
	})
}

// PutProject stores rec when the stored revision matches ifRevision.
func (s *Store) PutProject(_ context.Context, project string, rec model.Record, ifRevision uint64) error {
	raw, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("encode project %q: %w", project, err)
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(projectsBucket))
		current := b.Get([]byte(project))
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
				return fmt.Errorf("decode project %q: %w", project, err)
			}
			if cur.Revision != ifRevision {
				return store.ErrRevisionConflict
			}
		}
		return b.Put([]byte(project), raw)
	})
}

// Close releases the file lock.
func (s *Store) Close() error { return s.db.Close() }

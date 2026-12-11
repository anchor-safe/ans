package bbolt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store/refindex"
)

// ExportDocument returns a consistent, encrypted logical snapshot of the store.
// It holds one bbolt read transaction and never copies the live database file.
func (s *Store) ExportDocument(context.Context) (backup.Document, error) {
	doc := backup.Document{
		Schema:     backup.Schema,
		Projects:   map[string]model.Record{},
		Secrets:    map[string]model.Record{},
		Identities: map[string]authz.Identity{},
		Users:      map[string]authn.User{},
	}
	err := s.db.View(func(tx *bolt.Tx) error {
		meta := tx.Bucket([]byte(metaBucket))
		doc.Meta = backup.Meta{
			StoreID:       string(meta.Get([]byte(storeIDKey))),
			SchemaVersion: backup.Schema,
		}
		if doc.Meta.StoreID == "" {
			return errors.New("store id is missing")
		}
		if err := tx.Bucket([]byte(projectsBucket)).ForEach(func(k, v []byte) error {
			var record model.Record
			if err := json.Unmarshal(v, &record); err != nil {
				return fmt.Errorf("decode project %q: %w", k, err)
			}
			doc.Projects[string(k)] = record
			return nil
		}); err != nil {
			return err
		}
		if err := tx.Bucket([]byte(secretsBucket)).ForEach(func(k, v []byte) error {
			var record model.Record
			if err := json.Unmarshal(v, &record); err != nil {
				return fmt.Errorf("decode secret %q: %w", k, err)
			}
			doc.Secrets[string(k)] = record
			return nil
		}); err != nil {
			return err
		}
		identities := tx.Bucket([]byte(identitiesBucket))
		if identities != nil {
			if err := identities.ForEach(func(_, v []byte) error {
				var identity authz.Identity
				if err := json.Unmarshal(v, &identity); err != nil {
					return fmt.Errorf("decode identity: %w", err)
				}
				doc.Identities[identity.ID] = identity
				return nil
			}); err != nil {
				return err
			}
		}
		users := tx.Bucket([]byte(usersBucket))
		if users != nil {
			if err := users.ForEach(func(_, v []byte) error {
				var user authn.User
				if err := json.Unmarshal(v, &user); err != nil {
					return fmt.Errorf("decode user: %w", err)
				}
				doc.Users[user.ID] = user
				return nil
			}); err != nil {
				return err
			}
		}
		refs, err := refindex.List(tx)
		if err != nil {
			return err
		}
		doc.Refs = refs
		auditRecords := tx.Bucket([]byte(auditBucket))
		if auditRecords == nil {
			return nil
		}
		return auditRecords.ForEach(func(_, v []byte) error {
			var record audit.Record
			if err := json.Unmarshal(v, &record); err != nil {
				return fmt.Errorf("decode audit record: %w", err)
			}
			doc.Audit = append(doc.Audit, record)
			return nil
		})
	})
	if err != nil {
		return backup.Document{}, fmt.Errorf("export document: %w", err)
	}
	if err := doc.Validate(); err != nil {
		return backup.Document{}, err
	}
	return doc, nil
}

// ImportDocument writes a document into a fresh data directory as store.db.
// It refuses to overwrite an existing store and commits the file atomically.
func ImportDocument(dir string, doc backup.Document) error {
	if err := doc.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	target := filepath.Join(dir, fileName)
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("store %s already exists; restore into a fresh directory", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect store target: %w", err)
	}

	temp, err := os.CreateTemp(dir, "store.db.restore-*")
	if err != nil {
		return fmt.Errorf("create temporary store: %w", err)
	}
	tempPath := temp.Name()
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("close temporary store: %w", err)
	}
	cleanup := func() { _ = os.Remove(tempPath) }

	db, err := bolt.Open(tempPath, 0o600, nil)
	if err != nil {
		cleanup()
		return fmt.Errorf("open temporary store: %w", err)
	}
	err = db.Update(func(tx *bolt.Tx) error {
		meta, err := tx.CreateBucketIfNotExists([]byte(metaBucket))
		if err != nil {
			return err
		}
		projects, err := tx.CreateBucketIfNotExists([]byte(projectsBucket))
		if err != nil {
			return err
		}
		secrets, err := tx.CreateBucketIfNotExists([]byte(secretsBucket))
		if err != nil {
			return err
		}
		identities, err := tx.CreateBucketIfNotExists([]byte(identitiesBucket))
		if err != nil {
			return err
		}
		hashes, err := tx.CreateBucketIfNotExists([]byte(identityHashesBucket))
		if err != nil {
			return err
		}
		if err := meta.Put([]byte(storeIDKey), []byte(doc.Meta.StoreID)); err != nil {
			return err
		}
		if err := meta.Put([]byte(schemaKey), []byte(schemaVersion)); err != nil {
			return err
		}
		for name, record := range doc.Projects {
			raw, err := json.Marshal(record)
			if err != nil {
				return err
			}
			if err := projects.Put([]byte(name), raw); err != nil {
				return err
			}
		}
		for key, record := range doc.Secrets {
			raw, err := json.Marshal(record)
			if err != nil {
				return err
			}
			if err := secrets.Put([]byte(key), raw); err != nil {
				return err
			}
		}
		for _, identity := range doc.Identities {
			raw, err := json.Marshal(identity)
			if err != nil {
				return err
			}
			if err := identities.Put([]byte(identity.ID), raw); err != nil {
				return err
			}
			if identity.TokenHash != "" {
				if err := hashes.Put([]byte(identity.TokenHash), []byte(identity.ID)); err != nil {
					return err
				}
			}
		}
		users, err := tx.CreateBucketIfNotExists([]byte(usersBucket))
		if err != nil {
			return err
		}
		names, err := tx.CreateBucketIfNotExists([]byte(usernamesBucket))
		if err != nil {
			return err
		}
		links, err := tx.CreateBucketIfNotExists([]byte(userIdentitiesBucket))
		if err != nil {
			return err
		}
		for _, user := range doc.Users {
			raw, err := json.Marshal(user)
			if err != nil {
				return err
			}
			if err := users.Put([]byte(user.ID), raw); err != nil {
				return err
			}
			if err := names.Put([]byte(user.Username), []byte(user.ID)); err != nil {
				return err
			}
			if err := links.Put([]byte(user.IdentityID), []byte(user.ID)); err != nil {
				return err
			}
		}
		if err := refindex.Import(tx, doc.Refs); err != nil {
			return err
		}
		auditRecords, auditMeta, err := ensureAuditBuckets(tx)
		if err != nil {
			return err
		}
		next := uint64(0)
		for _, record := range doc.Audit {
			raw, err := json.Marshal(record)
			if err != nil {
				return err
			}
			if err := auditRecords.Put(auditKey(record.ID), raw); err != nil {
				return err
			}
			if record.ID > next {
				next = record.ID
			}
		}
		if err := writeAuditMeta(auditMeta, next, uint64(len(doc.Audit))); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		_ = db.Close()
		cleanup()
		return fmt.Errorf("write restored store: %w", err)
	}
	if err := db.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close restored store: %w", err)
	}
	if err := os.Rename(tempPath, target); err != nil {
		cleanup()
		return fmt.Errorf("publish restored store: %w", err)
	}
	if directory, err := os.Open(dir); err == nil {
		_ = directory.Sync()
		_ = directory.Close()
	}
	return nil
}

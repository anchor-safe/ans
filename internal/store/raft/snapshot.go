package raft

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store/backupdoc"
	"github.com/anchor-safe/ans/internal/store/refindex"
)

type fsmSnapshot struct {
	tx   *bolt.Tx
	meta backup.Meta
}

// Snapshot implements raft.FSM. It captures one consistent read transaction;
// Persist streams it so the full document never lives in memory.
func (f *FSM) Snapshot() (hraft.FSMSnapshot, error) {
	meta, err := f.Meta()
	if err != nil {
		return nil, err
	}
	tx, err := f.db.Begin(false)
	if err != nil {
		return nil, fmt.Errorf("open snapshot transaction: %w", err)
	}
	return &fsmSnapshot{
		tx: tx,
		meta: backup.Meta{
			StoreID:       meta.StoreID,
			ClusterID:     meta.ClusterID,
			SchemaVersion: backup.Schema,
		},
	}, nil
}

// ExportDocument returns the consistent logical document used by both Raft
// snapshots and S3 backups.
func (f *FSM) ExportDocument() (backup.Document, error) {
	return f.export(false)
}

func (f *FSM) export(includeSessions bool) (backup.Document, error) {
	doc := backup.Document{
		Schema:     backup.Schema,
		Projects:   map[string]model.Record{},
		Secrets:    map[string]model.Record{},
		Identities: map[string]authz.Identity{},
		Users:      map[string]authn.User{},
	}
	err := f.db.View(func(tx *bolt.Tx) error {
		var meta Meta
		if rawMeta := tx.Bucket([]byte(metaBucket)).Get([]byte(identityKey)); rawMeta != nil {
			if err := json.Unmarshal(rawMeta, &meta); err != nil {
				return err
			}
		}
		doc.Meta = backup.Meta{StoreID: meta.StoreID, ClusterID: meta.ClusterID, SchemaVersion: backup.Schema}
		if err := tx.Bucket([]byte(projectsBucket)).ForEach(func(k, v []byte) error {
			var record model.Record
			if err := json.Unmarshal(v, &record); err != nil {
				return err
			}
			doc.Projects[string(k)] = record
			return nil
		}); err != nil {
			return err
		}
		if err := tx.Bucket([]byte(secretsBucket)).ForEach(func(k, v []byte) error {
			var record model.Record
			if err := json.Unmarshal(v, &record); err != nil {
				return err
			}
			doc.Secrets[string(k)] = record
			return nil
		}); err != nil {
			return err
		}
		identities := tx.Bucket([]byte(identitiesBucket))
		if identities != nil {
			if err := identities.ForEach(func(k, v []byte) error {
				var identity authz.Identity
				if err := json.Unmarshal(v, &identity); err != nil {
					return err
				}
				doc.Identities[string(k)] = identity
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
					return err
				}
				doc.Users[user.ID] = user
				return nil
			}); err != nil {
				return err
			}
		}
		if includeSessions {
			sessions := tx.Bucket([]byte(sessionsBucket))
			if sessions != nil {
				doc.Sessions = map[string]authn.Session{}
				if err := sessions.ForEach(func(_, v []byte) error {
					var session authn.Session
					if err := json.Unmarshal(v, &session); err != nil {
						return err
					}
					doc.Sessions[session.TokenHash] = session
					return nil
				}); err != nil {
					return err
				}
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
				return err
			}
			doc.Audit = append(doc.Audit, record)
			return nil
		})
	})
	if err != nil {
		return backup.Document{}, fmt.Errorf("export snapshot: %w", err)
	}
	return doc, nil
}

// Persist implements raft.FSMSnapshot.
func (s *fsmSnapshot) Persist(sink hraft.SnapshotSink) error {
	if s.tx == nil {
		return errors.New("snapshot transaction is closed")
	}
	defer s.Release()
	if err := backupdoc.Write(context.Background(), sink, s.tx, s.meta, backupdoc.Buckets{
		Projects:   projectsBucket,
		Secrets:    secretsBucket,
		Identities: identitiesBucket,
		Users:      usersBucket,
		Sessions:   sessionsBucket,
		Audit:      auditBucket,
		AppRefs:    refindex.AppBucket,
	}); err != nil {
		_ = sink.Cancel()
		return err
	}
	return sink.Close()
}

// Release implements raft.FSMSnapshot.
func (s *fsmSnapshot) Release() {
	if s.tx != nil {
		_ = s.tx.Rollback()
		s.tx = nil
	}
}

// Restore implements raft.FSM.
func (f *FSM) Restore(rc io.ReadCloser) error {
	defer rc.Close()
	var doc backup.Document
	if err := json.NewDecoder(rc).Decode(&doc); err != nil {
		return fmt.Errorf("decode snapshot: %w", err)
	}
	if doc.Schema != backup.Schema {
		return fmt.Errorf("unsupported snapshot schema %d; want %d", doc.Schema, backup.Schema)
	}
	if doc.Projects == nil {
		doc.Projects = map[string]model.Record{}
	}
	if doc.Secrets == nil {
		doc.Secrets = map[string]model.Record{}
	}
	if err := doc.Validate(); err != nil {
		return fmt.Errorf("validate snapshot: %w", err)
	}
	return f.db.Update(func(tx *bolt.Tx) error {
		meta := tx.Bucket([]byte(metaBucket))
		projects := tx.Bucket([]byte(projectsBucket))
		secrets := tx.Bucket([]byte(secretsBucket))
		if err := meta.Delete([]byte(identityKey)); err != nil {
			return err
		}
		cursor := projects.Cursor()
		for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
			if err := cursor.Delete(); err != nil {
				return err
			}
		}
		rawMeta, err := json.Marshal(Meta{StoreID: doc.Meta.StoreID, ClusterID: doc.Meta.ClusterID, SchemaVersion: schemaVersion})
		if err != nil {
			return err
		}
		if err := meta.Put([]byte(identityKey), rawMeta); err != nil {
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
		cursor = secrets.Cursor()
		for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
			if err := cursor.Delete(); err != nil {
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
		identities := tx.Bucket([]byte(identitiesBucket))
		hashes := tx.Bucket([]byte(identityHashesBucket))
		for _, bucket := range []*bolt.Bucket{identities, hashes} {
			cursor := bucket.Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				if err := cursor.Delete(); err != nil {
					return err
				}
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
		users := tx.Bucket([]byte(usersBucket))
		names := tx.Bucket([]byte(usernamesBucket))
		links := tx.Bucket([]byte(userIdentitiesBucket))
		sessions := tx.Bucket([]byte(sessionsBucket))
		sessionIndex := tx.Bucket([]byte(userSessionsBucket))
		for _, bucket := range []*bolt.Bucket{users, names, links, sessions, sessionIndex} {
			cursor := bucket.Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				if err := cursor.Delete(); err != nil {
					return err
				}
			}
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
		for _, session := range doc.Sessions {
			raw, err := json.Marshal(session)
			if err != nil {
				return err
			}
			if err := sessions.Put([]byte(session.TokenHash), raw); err != nil {
				return err
			}
			if err := sessionIndex.Put([]byte(session.UserID+"/"+session.TokenHash), []byte{1}); err != nil {
				return err
			}
		}
		if err := refindex.Clear(tx); err != nil {
			return err
		}
		if err := refindex.Import(tx, doc.Refs); err != nil {
			return err
		}
		auditRecords, err := tx.CreateBucketIfNotExists([]byte(auditBucket))
		if err != nil {
			return err
		}
		auditMeta, err := tx.CreateBucketIfNotExists([]byte(auditMetaBucket))
		if err != nil {
			return err
		}
		cursor = auditRecords.Cursor()
		for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
			if err := cursor.Delete(); err != nil {
				return err
			}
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
}

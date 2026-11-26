package raft

import (
	"encoding/json"
	"fmt"
	"io"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/model"
)

type snapshotDoc struct {
	Schema     int                       `json:"schema"`
	Meta       Meta                      `json:"meta"`
	Projects   map[string]model.Record   `json:"projects"`
	Secrets    map[string]model.Record   `json:"secrets,omitempty"`
	Identities map[string]authz.Identity `json:"identities,omitempty"`
}

type fsmSnapshot struct {
	doc snapshotDoc
}

// Snapshot implements raft.FSM.
func (f *FSM) Snapshot() (hraft.FSMSnapshot, error) {
	doc, err := f.export()
	if err != nil {
		return nil, err
	}
	return &fsmSnapshot{doc: doc}, nil
}

func (f *FSM) export() (snapshotDoc, error) {
	doc := snapshotDoc{Schema: snapshotSchema, Projects: map[string]model.Record{}, Secrets: map[string]model.Record{}, Identities: map[string]authz.Identity{}}
	err := f.db.View(func(tx *bolt.Tx) error {
		rawMeta := tx.Bucket([]byte(metaBucket)).Get([]byte(identityKey))
		if rawMeta != nil {
			if err := json.Unmarshal(rawMeta, &doc.Meta); err != nil {
				return err
			}
		}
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
		if identities == nil {
			return nil
		}
		return identities.ForEach(func(k, v []byte) error {
			var identity authz.Identity
			if err := json.Unmarshal(v, &identity); err != nil {
				return err
			}
			doc.Identities[string(k)] = identity
			return nil
		})
	})
	if err != nil {
		return snapshotDoc{}, fmt.Errorf("export snapshot: %w", err)
	}
	return doc, nil
}

// Persist implements raft.FSMSnapshot.
func (s *fsmSnapshot) Persist(sink hraft.SnapshotSink) error {
	if err := json.NewEncoder(sink).Encode(s.doc); err != nil {
		_ = sink.Cancel()
		return err
	}
	return sink.Close()
}

// Release implements raft.FSMSnapshot.
func (s *fsmSnapshot) Release() {}

// Restore implements raft.FSM.
func (f *FSM) Restore(rc io.ReadCloser) error {
	defer rc.Close()
	var doc snapshotDoc
	if err := json.NewDecoder(rc).Decode(&doc); err != nil {
		return fmt.Errorf("decode snapshot: %w", err)
	}
	if doc.Schema != snapshotSchema {
		return fmt.Errorf("unsupported snapshot schema %d; want %d", doc.Schema, snapshotSchema)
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
		rawMeta, err := json.Marshal(doc.Meta)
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
			if err := hashes.Put([]byte(identity.TokenHash), []byte(identity.ID)); err != nil {
				return err
			}
		}
		return nil
	})
}

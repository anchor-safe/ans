package bbolt

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/store"
)

const (
	auditBucket     = "audit"
	auditMetaBucket = "audit_meta"
	auditNextIDKey  = "next_id"
	auditCountKey   = "count"
	// maxAuditPruneBatch keeps one prune transaction bounded.
	maxAuditPruneBatch = 1000
)

var _ store.AuditStore = (*Store)(nil)

func auditKey(id uint64) []byte {
	key := make([]byte, 8)
	binary.BigEndian.PutUint64(key, id)
	return key
}

func ensureAuditBuckets(tx *bolt.Tx) (*bolt.Bucket, *bolt.Bucket, error) {
	bucket, err := tx.CreateBucketIfNotExists([]byte(auditBucket))
	if err != nil {
		return nil, nil, err
	}
	meta, err := tx.CreateBucketIfNotExists([]byte(auditMetaBucket))
	if err != nil {
		return nil, nil, err
	}
	return bucket, meta, nil
}

func readAuditMeta(bucket *bolt.Bucket, key string) uint64 {
	raw := bucket.Get([]byte(key))
	if len(raw) != 8 {
		return 0
	}
	return binary.BigEndian.Uint64(raw)
}

func writeAuditMeta(bucket *bolt.Bucket, next, count uint64) error {
	nextRaw := make([]byte, 8)
	binary.BigEndian.PutUint64(nextRaw, next)
	if err := bucket.Put([]byte(auditNextIDKey), nextRaw); err != nil {
		return err
	}
	countRaw := make([]byte, 8)
	binary.BigEndian.PutUint64(countRaw, count)
	return bucket.Put([]byte(auditCountKey), countRaw)
}

func validateAuditEvent(event audit.Event) error {
	if event.Time == "" || event.Op == "" || event.Decision == "" {
		return fmt.Errorf("audit time, op and decision are required")
	}
	if _, err := time.Parse(time.RFC3339Nano, event.Time); err != nil {
		return fmt.Errorf("audit time must be RFC3339: %w", err)
	}
	return nil
}

// AppendAudit assigns sequence IDs and appends value-free events.
func (s *Store) AppendAudit(_ context.Context, events []audit.Event, retention audit.Retention) error {
	if len(events) == 0 {
		return nil
	}
	for _, event := range events {
		if err := validateAuditEvent(event); err != nil {
			return err
		}
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		return appendAuditTx(tx, events, retention)
	})
}

func appendAuditTx(tx *bolt.Tx, events []audit.Event, retention audit.Retention) error {
	bucket, meta, err := ensureAuditBuckets(tx)
	if err != nil {
		return err
	}
	next := readAuditMeta(meta, auditNextIDKey)
	count := readAuditMeta(meta, auditCountKey)
	for _, event := range events {
		next++
		raw, err := json.Marshal(audit.Record{ID: next, Event: event})
		if err != nil {
			return err
		}
		if err := bucket.Put(auditKey(next), raw); err != nil {
			return err
		}
		count++
	}
	if retention.MaxEvents > 0 {
		for count > uint64(retention.MaxEvents) {
			cursor := bucket.Cursor()
			key, _ := cursor.First()
			if key == nil {
				break
			}
			if err := cursor.Delete(); err != nil {
				return err
			}
			count--
		}
	}
	return writeAuditMeta(meta, next, count)
}

// ListAudit returns a newest-first page from the local store.
func (s *Store) ListAudit(_ context.Context, opts audit.ListOptions) (audit.ListResult, error) {
	opts = opts.Normalize()
	records := make([]audit.Record, 0, opts.Limit)
	var next uint64
	err := s.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(auditBucket))
		if bucket == nil {
			return nil
		}
		cursor := bucket.Cursor()
		for key, raw := cursor.Last(); key != nil; key, raw = cursor.Prev() {
			var record audit.Record
			if err := json.Unmarshal(raw, &record); err != nil {
				return fmt.Errorf("decode audit record: %w", err)
			}
			if !opts.Match(record) {
				continue
			}
			if len(records) == opts.Limit {
				next = records[len(records)-1].ID
				break
			}
			records = append(records, record)
		}
		return nil
	})
	if err != nil {
		return audit.ListResult{}, err
	}
	return audit.ListResult{Records: records, NextBeforeID: next}, nil
}

// PruneAudit applies age and count retention in bounded batches.
func (s *Store) PruneAudit(_ context.Context, retention audit.Retention) error {
	if retention.MaxAge <= 0 && retention.MaxEvents <= 0 {
		return nil
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		bucket, meta, err := ensureAuditBuckets(tx)
		if err != nil {
			return err
		}
		next := readAuditMeta(meta, auditNextIDKey)
		count := readAuditMeta(meta, auditCountKey)
		if retention.MaxAge > 0 {
			cutoff := time.Now().Add(-retention.MaxAge)
			deleted := 0
			cursor := bucket.Cursor()
			for key, raw := cursor.First(); key != nil && deleted < maxAuditPruneBatch; key, raw = cursor.Next() {
				var record audit.Record
				if err := json.Unmarshal(raw, &record); err != nil {
					return err
				}
				ts, err := time.Parse(time.RFC3339Nano, record.Time)
				if err != nil || !ts.Before(cutoff) {
					continue
				}
				if err := cursor.Delete(); err != nil {
					return err
				}
				if count > 0 {
					count--
				}
				deleted++
			}
		}
		if retention.MaxEvents > 0 {
			for count > uint64(retention.MaxEvents) {
				cursor := bucket.Cursor()
				key, _ := cursor.First()
				if key == nil {
					break
				}
				if err := cursor.Delete(); err != nil {
					return err
				}
				count--
			}
		}
		return writeAuditMeta(meta, next, count)
	})
}

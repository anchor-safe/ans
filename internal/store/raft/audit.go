package raft

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
)

const (
	auditNextIDKey = "next_id"
	auditCountKey  = "count"
	// maxAuditPruneBatch keeps one Raft apply transaction bounded.
	maxAuditPruneBatch = 1000
)

func auditKey(id uint64) []byte {
	key := make([]byte, 8)
	binary.BigEndian.PutUint64(key, id)
	return key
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

func validateAuditEvents(events []audit.Event) error {
	for _, event := range events {
		if event.Time == "" || event.Op == "" || event.Decision == "" {
			return fmt.Errorf("audit time, op and decision are required")
		}
		if _, err := time.Parse(time.RFC3339Nano, event.Time); err != nil {
			return fmt.Errorf("audit time must be RFC3339")
		}
	}
	return nil
}

func appendAuditTx(tx *bolt.Tx, events []audit.Event, maxEvents int) error {
	if len(events) == 0 {
		return nil
	}
	bucket := tx.Bucket([]byte(auditBucket))
	meta := tx.Bucket([]byte(auditMetaBucket))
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
	if maxEvents > 0 {
		for count > uint64(maxEvents) {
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

func (f *FSM) applyAppendAudit(cmd command) ApplyResult {
	if len(cmd.Audit) == 0 {
		return ApplyResult{}
	}
	if err := validateAuditEvents(cmd.Audit); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	if err := f.db.Update(func(tx *bolt.Tx) error {
		return appendAuditTx(tx, cmd.Audit, cmd.AuditMax)
	}); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) applyPruneAudit(cmd command) ApplyResult {
	before, err := time.Parse(time.RFC3339Nano, cmd.AuditBefore)
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: "audit_before must be RFC3339"}
	}
	err = f.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(auditBucket))
		if bucket == nil {
			return nil
		}
		meta := tx.Bucket([]byte(auditMetaBucket))
		count := readAuditMeta(meta, auditCountKey)
		deleted := 0
		cursor := bucket.Cursor()
		for key, raw := cursor.First(); key != nil && deleted < maxAuditPruneBatch; key, raw = cursor.Next() {
			var record audit.Record
			if err := json.Unmarshal(raw, &record); err != nil {
				return err
			}
			ts, err := time.Parse(time.RFC3339Nano, record.Time)
			if err != nil || !ts.Before(before) {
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
		return writeAuditMeta(meta, readAuditMeta(meta, auditNextIDKey), count)
	})
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

// ListAudit returns a newest-first page from the local FSM.
func (f *FSM) ListAudit(opts audit.ListOptions) (audit.ListResult, error) {
	opts = opts.Normalize()
	records := make([]audit.Record, 0, opts.Limit)
	var next uint64
	err := f.db.View(func(tx *bolt.Tx) error {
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

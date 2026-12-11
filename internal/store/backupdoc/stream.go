// Package backupdoc streams the schema-4 backup document directly from bbolt
// without materializing the whole store in memory.
package backupdoc

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/backup"
)

// Buckets names the bbolt buckets that make up one logical document.
type Buckets struct {
	Projects   string
	Secrets    string
	Identities string
	Users      string
	Sessions   string // optional: only Raft snapshots include sessions
	Audit      string
	AppRefs    string
}

// Write emits the schema-4 document JSON for tx. The caller holds a read
// transaction open for the duration; map entries are copied record by record,
// so memory is bounded by one record plus the bbolt page cache.
func Write(ctx context.Context, w io.Writer, tx *bolt.Tx, meta backup.Meta, buckets Buckets) error {
	if tx == nil {
		return fmt.Errorf("backupdoc: transaction is required")
	}
	if meta.SchemaVersion == 0 {
		meta.SchemaVersion = backup.Schema
	}
	if _, err := fmt.Fprintf(w, `{"schema":%d,"meta":`, backup.Schema); err != nil {
		return err
	}
	if err := writeJSON(w, meta); err != nil {
		return err
	}
	if _, err := io.WriteString(w, ","); err != nil {
		return err
	}
	if err := writeMap(ctx, w, "projects", tx.Bucket([]byte(buckets.Projects))); err != nil {
		return err
	}
	if _, err := io.WriteString(w, ","); err != nil {
		return err
	}
	if err := writeMap(ctx, w, "secrets", tx.Bucket([]byte(buckets.Secrets))); err != nil {
		return err
	}
	if _, err := io.WriteString(w, ","); err != nil {
		return err
	}
	if err := writeMap(ctx, w, "identities", tx.Bucket([]byte(buckets.Identities))); err != nil {
		return err
	}
	if _, err := io.WriteString(w, ","); err != nil {
		return err
	}
	if err := writeMap(ctx, w, "users", tx.Bucket([]byte(buckets.Users))); err != nil {
		return err
	}
	if _, err := io.WriteString(w, ","); err != nil {
		return err
	}
	if buckets.Sessions != "" {
		if err := writeMap(ctx, w, "sessions", tx.Bucket([]byte(buckets.Sessions))); err != nil {
			return err
		}
		if _, err := io.WriteString(w, ","); err != nil {
			return err
		}
	}
	if err := writeArray(ctx, w, "audit", tx.Bucket([]byte(buckets.Audit))); err != nil {
		return err
	}
	if _, err := io.WriteString(w, ","); err != nil {
		return err
	}
	if err := writeArray(ctx, w, "app_refs", tx.Bucket([]byte(buckets.AppRefs))); err != nil {
		return err
	}
	_, err := io.WriteString(w, "}")
	return err
}

func writeMap(ctx context.Context, w io.Writer, name string, bucket *bolt.Bucket) error {
	if _, err := fmt.Fprintf(w, `"%s":{`, name); err != nil {
		return err
	}
	if bucket != nil {
		first := true
		if err := bucket.ForEach(func(key, value []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !first {
				if _, err := io.WriteString(w, ","); err != nil {
					return err
				}
			}
			first = false
			rawKey, err := json.Marshal(string(key))
			if err != nil {
				return err
			}
			if _, err := w.Write(rawKey); err != nil {
				return err
			}
			if _, err := io.WriteString(w, ":"); err != nil {
				return err
			}
			_, err = w.Write(value)
			return err
		}); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "}")
	return err
}

func writeArray(ctx context.Context, w io.Writer, name string, bucket *bolt.Bucket) error {
	if _, err := fmt.Fprintf(w, `"%s":[`, name); err != nil {
		return err
	}
	if bucket != nil {
		first := true
		if err := bucket.ForEach(func(_, value []byte) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !first {
				if _, err := io.WriteString(w, ","); err != nil {
					return err
				}
			}
			first = false
			_, err := w.Write(value)
			return err
		}); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "]")
	return err
}

func writeJSON(w io.Writer, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

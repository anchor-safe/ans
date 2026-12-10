package bbolt

import (
	"context"
	"io"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/store/backupdoc"
	"github.com/anchor-safe/ans/internal/store/refindex"
)

// StreamDocument writes the schema-4 backup document from one consistent read
// transaction without materializing the whole store.
func (s *Store) StreamDocument(ctx context.Context, w io.Writer) (backup.Meta, error) {
	meta := backup.Meta{SchemaVersion: backup.Schema}
	err := s.db.View(func(tx *bolt.Tx) error {
		if raw := tx.Bucket([]byte(metaBucket)).Get([]byte(storeIDKey)); raw != nil {
			meta.StoreID = string(raw)
		}
		return backupdoc.Write(ctx, w, tx, meta, backupdoc.Buckets{
			Projects:   projectsBucket,
			Secrets:    secretsBucket,
			Identities: identitiesBucket,
			Audit:      auditBucket,
			AppRefs:    refindex.AppBucket,
		})
	})
	return meta, err
}

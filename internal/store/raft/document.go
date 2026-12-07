package raft

import (
	"context"
	"errors"
	"io"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/backupdoc"
	"github.com/anchor-safe/ans/internal/store/refindex"
)

// StreamDocument writes the schema-3 backup document from one consistent read
// transaction without materializing the whole FSM.
func (f *FSM) StreamDocument(ctx context.Context, w io.Writer) (backup.Meta, error) {
	meta, err := f.Meta()
	if errors.Is(err, store.ErrNotFound) {
		return backup.Meta{}, store.ErrNotInitialized
	}
	if err != nil {
		return backup.Meta{}, err
	}
	out := backup.Meta{StoreID: meta.StoreID, ClusterID: meta.ClusterID, SchemaVersion: backup.Schema}
	err = f.db.View(func(tx *bolt.Tx) error {
		return backupdoc.Write(ctx, w, tx, out, backupdoc.Buckets{
			Projects:   projectsBucket,
			Secrets:    secretsBucket,
			Identities: identitiesBucket,
			Audit:      auditBucket,
			AppRefs:    refindex.AppBucket,
		})
	})
	return out, err
}

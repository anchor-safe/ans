package anchorage

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	backupstore "github.com/anchor-safe/ans/internal/backup"
)

// BackupObject is one envelope backup object listed in S3.
type BackupObject struct {
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"last_modified"`
}

// BackupLister is implemented by backup sinks that can list their objects.
type BackupLister interface {
	List(ctx context.Context) ([]BackupObject, error)
}

// S3Backup uploads the encrypted envelope to the data backup bucket. The
// envelope is already ciphertext; the passphrase is never uploaded.
type S3Backup struct {
	store  backupstore.ObjectStore
	prefix string
	now    func() time.Time
}

// NewS3Backup returns a sink that writes <prefix>/latest.json and a timestamped
// copy for history.
func NewS3Backup(store backupstore.ObjectStore, prefix string) *S3Backup {
	return &S3Backup{store: store, prefix: strings.Trim(strings.TrimSpace(prefix), "/"), now: time.Now}
}

// Save writes the envelope. latest.json is the easy restore target; the
// timestamped object preserves rotation history.
func (b *S3Backup) Save(ctx context.Context, envelope []byte) error {
	prefix := b.prefix
	if prefix == "" {
		prefix = "ans-anchorage"
	}
	stamp := b.now().UTC().Format("20060102T150405Z")
	keys := []string{
		prefix + "/latest.json",
		fmt.Sprintf("%s/anchorage-%s.json", prefix, stamp),
	}
	for _, key := range keys {
		if err := b.store.Put(ctx, key, bytes.NewReader(envelope), int64(len(envelope)), "application/json"); err != nil {
			return fmt.Errorf("upload %s: %w", key, err)
		}
	}
	return nil
}

// List returns envelope backup objects under the configured prefix, newest
// first. Only key, size and modification time are exposed; object contents are
// never read.
func (b *S3Backup) List(ctx context.Context) ([]BackupObject, error) {
	prefix := b.prefix
	if prefix == "" {
		prefix = "ans-anchorage"
	}
	items, err := b.store.List(ctx, prefix)
	if err != nil {
		return nil, fmt.Errorf("list anchorage backups: %w", err)
	}
	out := make([]BackupObject, 0, len(items))
	for _, item := range items {
		out = append(out, BackupObject{
			Key:          item.Key,
			Size:         item.Size,
			LastModified: item.LastModified,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].LastModified.Equal(out[j].LastModified) {
			return out[i].LastModified.After(out[j].LastModified)
		}
		return out[i].Key < out[j].Key
	})
	return out, nil
}

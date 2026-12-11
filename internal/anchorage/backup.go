package anchorage

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	backupstore "github.com/anchor-safe/ans/internal/backup"
)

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

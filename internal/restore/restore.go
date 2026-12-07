// Package restore verifies a backup object and imports it into a fresh data
// directory. It is used by the offline `ans-backend restore` command.
package restore

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/keyescrow"
	"github.com/anchor-safe/ans/internal/store/bbolt"
	"github.com/anchor-safe/ans/internal/store/raft"
)

// Options describes one offline restore.
type Options struct {
	From      string // local path or s3://bucket/key
	Manifest  string // optional local manifest path; derived for S3/standard names
	DataDir   string
	KeyFile   string
	KeyEscrow *keyescrow.FetchOptions
	Raft      bool
	MaxBytes  int64
	S3        backup.S3Options
}

// Result is the verified snapshot metadata.
type Result struct {
	StoreID   string
	ClusterID string
	Size      int64
	Raft      bool
}

// Run downloads (when needed), verifies and imports a backup into a fresh data
// directory. It never starts the server.
func Run(ctx context.Context, opts Options) (Result, error) {
	if strings.TrimSpace(opts.From) == "" || strings.TrimSpace(opts.DataDir) == "" {
		return Result{}, fmt.Errorf("from and data-dir are required")
	}
	if opts.KeyEscrow == nil && strings.TrimSpace(opts.KeyFile) == "" {
		return Result{}, fmt.Errorf("key-file or key-escrow is required")
	}
	if opts.KeyEscrow != nil {
		if opts.KeyEscrow.Objects == nil || opts.KeyEscrow.IdentityPath == "" || opts.KeyEscrow.KeyOut == "" {
			return Result{}, fmt.Errorf("key-escrow requires objects, identity and key-out")
		}
	}
	snapshotPath := opts.From
	manifestPath := opts.Manifest
	cleanup := func() {}
	if strings.HasPrefix(opts.From, "s3://") {
		bucket, key, err := parseS3(opts.From)
		if err != nil {
			return Result{}, err
		}
		s3opts := opts.S3
		s3opts.Bucket = bucket
		client, err := backup.NewS3(s3opts)
		if err != nil {
			return Result{}, err
		}
		tempDir, err := os.MkdirTemp("", "ans-restore-*")
		if err != nil {
			return Result{}, fmt.Errorf("create restore temp dir: %w", err)
		}
		cleanup = func() { _ = os.RemoveAll(tempDir) }
		snapshotPath = filepath.Join(tempDir, "snapshot.json.gz")
		if err := download(ctx, client, key, snapshotPath); err != nil {
			cleanup()
			return Result{}, err
		}
		if manifestPath == "" {
			manifestKey, err := manifestKeyFor(key)
			if err != nil {
				cleanup()
				return Result{}, err
			}
			manifestPath = filepath.Join(tempDir, "manifest.json")
			if err := download(ctx, client, manifestKey, manifestPath); err != nil {
				cleanup()
				return Result{}, err
			}
		}
	}
	defer cleanup()

	if manifestPath == "" {
		derived, err := manifestKeyFor(snapshotPath)
		if err != nil {
			return Result{}, err
		}
		manifestPath = derived
	}
	manifest, err := backup.ReadManifest(manifestPath)
	if err != nil {
		return Result{}, err
	}
	keyFile := opts.KeyFile
	if opts.KeyEscrow != nil {
		if _, err := keyescrow.Fetch(ctx, manifest.StoreID, *opts.KeyEscrow); err != nil {
			return Result{}, err
		}
		keyFile = opts.KeyEscrow.KeyOut
	}
	doc, err := backup.VerifyLimit(manifest, snapshotPath, keyFile, restoreLimit(opts.MaxBytes))
	if err != nil {
		return Result{}, err
	}
	if opts.Raft {
		err = raft.ImportDocument(opts.DataDir, doc)
	} else {
		err = bbolt.ImportDocument(opts.DataDir, doc)
	}
	if err != nil {
		return Result{}, err
	}
	return Result{StoreID: doc.Meta.StoreID, ClusterID: doc.Meta.ClusterID, Size: manifest.Size, Raft: opts.Raft}, nil
}

const defaultMaxBytes = 1 << 30

func restoreLimit(v int64) int64 {
	if v <= 0 {
		return defaultMaxBytes
	}
	return v
}

func parseS3(raw string) (string, string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "s3" || parsed.Host == "" || strings.Trim(parsed.Path, "/") == "" {
		return "", "", fmt.Errorf("invalid s3 URL %q; want s3://bucket/key", raw)
	}
	return parsed.Host, strings.TrimPrefix(parsed.Path, "/"), nil
}

func manifestKeyFor(key string) (string, error) {
	switch {
	case strings.HasSuffix(key, ".snapshot.json.gz"):
		return strings.TrimSuffix(key, ".snapshot.json.gz") + ".manifest.json", nil
	case strings.HasSuffix(key, ".manifest.json"):
		return key, nil
	default:
		return "", fmt.Errorf("cannot derive manifest name from %q; pass --manifest", key)
	}
}

func download(ctx context.Context, client *backup.S3, key, path string) error {
	reader, err := client.Get(ctx, key)
	if err != nil {
		return err
	}
	defer reader.Close()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	_, copyErr := io.Copy(file, reader)
	closeErr := file.Close()
	if copyErr != nil {
		return fmt.Errorf("download %s: %w", key, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

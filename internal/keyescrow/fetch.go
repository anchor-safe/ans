package keyescrow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/anchor-safe/ans/internal/backup"
)

// FetchOptions describes one escrow unlock for restore.
type FetchOptions struct {
	Objects      backup.ObjectStore
	Prefix       string
	IdentityPath string
	KeyOut       string
}

// Fetch downloads the escrow object and manifest for storeID, verifies the
// ciphertext, unwraps it with the age identity and writes a new 0600 key file.
func Fetch(ctx context.Context, storeID string, opts FetchOptions) (Manifest, error) {
	if opts.Objects == nil || storeID == "" || opts.IdentityPath == "" || opts.KeyOut == "" {
		return Manifest{}, errors.New("store id, object store, identity and key-out are required")
	}
	manifestKey := ManifestKey(opts.Prefix, storeID)
	reader, err := opts.Objects.Get(ctx, manifestKey)
	if err != nil {
		return Manifest{}, fmt.Errorf("get escrow manifest: %w", err)
	}
	raw, err := io.ReadAll(io.LimitReader(reader, 1<<20))
	_ = reader.Close()
	if err != nil {
		return Manifest{}, fmt.Errorf("read escrow manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode escrow manifest: %w", err)
	}
	if err := manifest.Validate(); err != nil {
		return Manifest{}, err
	}
	if manifest.StoreID != storeID {
		return Manifest{}, fmt.Errorf("escrow manifest store id does not match the backup")
	}
	objectKey := ObjectKey(opts.Prefix, storeID)
	object, err := opts.Objects.Get(ctx, objectKey)
	if err != nil {
		return Manifest{}, fmt.Errorf("get escrow object: %w", err)
	}
	ciphertext, err := io.ReadAll(io.LimitReader(object, manifest.Size+1))
	_ = object.Close()
	if err != nil {
		return Manifest{}, fmt.Errorf("read escrow object: %w", err)
	}
	if int64(len(ciphertext)) != manifest.Size {
		return Manifest{}, fmt.Errorf("escrow object size does not match manifest")
	}
	if fingerprint(ciphertext) != manifest.SHA256 {
		return Manifest{}, fmt.Errorf("escrow object checksum mismatch")
	}
	if err := UnwrapFileFromBytes(ciphertext, opts.IdentityPath, opts.KeyOut, manifest.KeySHA256); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// UnwrapFileFromBytes is the fetch-side variant of UnwrapFile.
func UnwrapFileFromBytes(ciphertext []byte, identityPath, outPath, expectedFingerprint string) error {
	plain, err := UnwrapBytes(ciphertext, identityPath, expectedFingerprint)
	if err != nil {
		return err
	}
	return writeNew(outPath, plain)
}

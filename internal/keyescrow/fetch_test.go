package keyescrow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFetchUnlock(t *testing.T) {
	identity, identityPath := testIdentity(t)
	keyset := []byte("keyset-data")
	ciphertext, keyFingerprint, err := WrapBytes(keyset, identity.Recipient().String())
	if err != nil {
		t.Fatalf("WrapBytes: %v", err)
	}
	manifest := Manifest{
		FormatVersion: FormatVersion,
		AgeFormat:     AgeFormat,
		CreatedAt:     time.Unix(1, 0).UTC(),
		StoreID:       "store-1",
		Recipient:     identity.Recipient().String(),
		ObjectKey:     ObjectKey("escrow", "store-1"),
		Size:          int64(len(ciphertext)),
		SHA256:        fingerprint(ciphertext),
		KeySHA256:     keyFingerprint,
	}
	manifestRaw, err := manifest.Bytes()
	if err != nil {
		t.Fatalf("manifest: %v", err)
	}
	objects := newMemObjects()
	objects.puts[ManifestKey("escrow", "store-1")] = manifestRaw
	objects.puts[ObjectKey("escrow", "store-1")] = ciphertext

	keyOut := filepath.Join(t.TempDir(), "master.key")
	got, err := Fetch(context.Background(), "store-1", FetchOptions{
		Objects:      objects,
		Prefix:       "escrow",
		IdentityPath: identityPath,
		KeyOut:       keyOut,
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if got.KeySHA256 != keyFingerprint {
		t.Fatalf("manifest = %+v", got)
	}
	raw, err := os.ReadFile(keyOut)
	if err != nil || string(raw) != string(keyset) {
		t.Fatalf("key = %q, err = %v", raw, err)
	}

	if _, err := Fetch(context.Background(), "store-1", FetchOptions{
		Objects: objects, Prefix: "escrow", IdentityPath: identityPath, KeyOut: keyOut,
	}); err == nil {
		t.Fatal("existing key-out must be refused")
	}

	_, otherPath := testIdentity(t)
	otherOut := filepath.Join(t.TempDir(), "other.key")
	if _, err := Fetch(context.Background(), "store-1", FetchOptions{
		Objects: objects, Prefix: "escrow", IdentityPath: otherPath, KeyOut: otherOut,
	}); err == nil {
		t.Fatal("wrong identity must be refused")
	}
	if _, err := os.Stat(otherOut); !os.IsNotExist(err) {
		t.Fatal("wrong identity must not leave a key file")
	}

	bad := manifest
	bad.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	badRaw, _ := json.Marshal(bad)
	objects.puts[ManifestKey("escrow", "store-1")] = badRaw
	if _, err := Fetch(context.Background(), "store-1", FetchOptions{
		Objects: objects, Prefix: "escrow", IdentityPath: identityPath, KeyOut: filepath.Join(t.TempDir(), "bad.key"),
	}); err == nil {
		t.Fatal("bad checksum must be refused")
	}
}

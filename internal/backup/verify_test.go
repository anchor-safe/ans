package backup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/crypto"
)

func testManifest(t *testing.T, archive *Archive, keyFile string) Manifest {
	t.Helper()
	fingerprint, err := KeyFingerprint(keyFile)
	if err != nil {
		t.Fatalf("KeyFingerprint: %v", err)
	}
	return Manifest{
		FormatVersion: FormatVersion,
		SchemaVersion: Schema,
		AppVersion:    "test",
		CreatedAt:     time.Unix(1, 0).UTC(),
		ClusterID:     "cluster-1",
		StoreID:       "store-1",
		ObjectKey:     "prefix/object.snapshot.json.gz",
		Size:          archive.Size,
		SHA256:        archive.SHA256,
		Compression:   Compression,
		SSE:           "AES256",
		KeySHA256:     fingerprint,
		AppliedIndex:  42,
	}
}

func TestReadDocumentLimit(t *testing.T) {
	archive, err := WriteDocument(t.TempDir(), validDocument())
	if err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	if _, err := ReadDocumentLimit(archive.Path, 16); !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("small limit = %v, want ErrDocumentTooLarge", err)
	}
	doc, err := ReadDocumentLimit(archive.Path, 1<<20)
	if err != nil {
		t.Fatalf("large limit: %v", err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("document: %v", err)
	}
}

func TestVerifyRejectsOversizedDocument(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "master.key")
	if err := os.WriteFile(keyFile, []byte("keyset"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	archive, err := WriteDocument(dir, validDocument())
	if err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	manifest := testManifest(t, archive, keyFile)
	if _, err := VerifyLimit(manifest, archive.Path, keyFile, 16); !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("VerifyLimit = %v, want ErrDocumentTooLarge", err)
	}
}

func TestVerifyArchive(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "master.key")
	if err := os.WriteFile(keyPath, []byte("keyset"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	archive, err := WriteDocument(dir, validDocument())
	if err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	manifest := testManifest(t, archive, keyPath)
	doc, err := Verify(manifest, archive.Path, keyPath)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if doc.Meta.StoreID != "store-1" {
		t.Fatalf("doc = %+v", doc)
	}

	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	manifestPath := filepath.Join(dir, "object.manifest.json")
	if err := os.WriteFile(manifestPath, raw, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if _, err := ReadManifest(manifestPath); err != nil {
		t.Fatalf("ReadManifest: %v", err)
	}

	bad := manifest
	bad.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := Verify(bad, archive.Path, keyPath); err == nil {
		t.Fatal("checksum mismatch must fail")
	}
	bad = manifest
	bad.Size++
	if _, err := Verify(bad, archive.Path, keyPath); err == nil {
		t.Fatal("size mismatch must fail")
	}
	bad = manifest
	bad.SchemaVersion = 2
	bad.FormatVersion = FormatVersion
	if _, err := Verify(bad, archive.Path, keyPath); err == nil {
		t.Fatal("schema mismatch must fail")
	}

	otherKey := filepath.Join(dir, "other.key")
	if err := os.WriteFile(otherKey, []byte("other-keyset"), 0o600); err != nil {
		t.Fatalf("write other key: %v", err)
	}
	if _, err := Verify(manifest, archive.Path, otherKey); err == nil {
		t.Fatal("wrong key fingerprint must fail")
	}
}

func TestVerifyAcceptsOldKeyIDsAfterRotation(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "master.key")
	ring, err := crypto.Create(keyPath)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	archive, err := WriteDocument(dir, validDocument())
	if err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	manifest := testManifest(t, archive, keyPath)
	manifest.KeyIDs = ring.KeyIDs()
	if _, _, err := crypto.RotateFile(keyPath, ""); err != nil {
		t.Fatalf("RotateFile: %v", err)
	}
	if _, err := Verify(manifest, archive.Path, keyPath); err != nil {
		t.Fatalf("Verify after rotation: %v", err)
	}

	manifest.KeyIDs = append(manifest.KeyIDs, 999999)
	if _, err := Verify(manifest, archive.Path, keyPath); err == nil {
		t.Fatal("missing key id must fail")
	}
}

package backup

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// ReadManifest reads and validates a manifest file.
func ReadManifest(path string) (Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	if err := manifest.Validate(); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// ReadDocument reads and validates a gzip snapshot document.
func ReadDocument(path string) (Document, error) {
	file, err := os.Open(path)
	if err != nil {
		return Document{}, fmt.Errorf("open snapshot: %w", err)
	}
	defer file.Close()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return Document{}, fmt.Errorf("open gzip snapshot: %w", err)
	}
	defer gz.Close()
	var doc Document
	if err := json.NewDecoder(gz).Decode(&doc); err != nil {
		return Document{}, fmt.Errorf("decode snapshot: %w", err)
	}
	if err := doc.Validate(); err != nil {
		return Document{}, err
	}
	return doc, nil
}

// Verify checks a manifest against the archive and the keyset, then returns
// the validated document. It does not write to the target data directory.
func Verify(manifest Manifest, archivePath, keyFile string) (Document, error) {
	if err := manifest.Validate(); err != nil {
		return Document{}, err
	}
	info, err := os.Stat(archivePath)
	if err != nil {
		return Document{}, fmt.Errorf("stat snapshot: %w", err)
	}
	if info.Size() != manifest.Size {
		return Document{}, fmt.Errorf("snapshot size %d does not match manifest %d", info.Size(), manifest.Size)
	}
	file, err := os.Open(archivePath)
	if err != nil {
		return Document{}, fmt.Errorf("open snapshot: %w", err)
	}
	hash := sha256.New()
	_, copyErr := io.Copy(hash, file)
	closeErr := file.Close()
	if copyErr != nil {
		return Document{}, fmt.Errorf("checksum snapshot: %w", copyErr)
	}
	if closeErr != nil {
		return Document{}, fmt.Errorf("close snapshot: %w", closeErr)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != manifest.SHA256 {
		return Document{}, fmt.Errorf("snapshot checksum mismatch")
	}
	fingerprint, err := KeyFingerprint(keyFile)
	if err != nil {
		return Document{}, err
	}
	if fingerprint != manifest.KeySHA256 {
		return Document{}, fmt.Errorf("keyset fingerprint does not match the backup")
	}
	doc, err := ReadDocument(archivePath)
	if err != nil {
		return Document{}, err
	}
	if doc.Schema != manifest.SchemaVersion {
		return Document{}, fmt.Errorf("snapshot schema %d does not match manifest %d", doc.Schema, manifest.SchemaVersion)
	}
	if doc.Meta.StoreID != manifest.StoreID {
		return Document{}, fmt.Errorf("snapshot store id does not match manifest")
	}
	if manifest.ClusterID != "" && doc.Meta.ClusterID != manifest.ClusterID {
		return Document{}, fmt.Errorf("snapshot cluster id does not match manifest")
	}
	return doc, nil
}

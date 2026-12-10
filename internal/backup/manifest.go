package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"
)

// FormatVersion is the backup object/manifest format. A breaking change bumps
// this value and is refused by older restores.
const FormatVersion = 1

// Compression is the only archive compression supported by format 1.
const Compression = "gzip"

// Manifest describes one uploaded snapshot. It is stored next to the object
// and is required for restore and status.
type Manifest struct {
	FormatVersion int       `json:"format_version"`
	SchemaVersion int       `json:"schema_version"`
	AppVersion    string    `json:"app_version"`
	CreatedAt     time.Time `json:"created_at"`
	ClusterID     string    `json:"cluster_id,omitempty"`
	StoreID       string    `json:"store_id"`
	ObjectKey     string    `json:"object_key"`
	Size          int64     `json:"size"`
	SHA256        string    `json:"sha256"`
	Compression   string    `json:"compression"`
	SSE           string    `json:"sse,omitempty"`
	KeySHA256     string    `json:"key_sha256"`
	KeyIDs        []uint32  `json:"key_ids,omitempty"`
	AppliedIndex  uint64    `json:"applied_index"`
}

// Validate checks the manifest before upload or restore.
func (m Manifest) Validate() error {
	if m.FormatVersion != FormatVersion {
		return fmt.Errorf("backup: unsupported format %d; want %d", m.FormatVersion, FormatVersion)
	}
	if m.SchemaVersion != Schema {
		return fmt.Errorf("backup: unsupported schema %d; want %d", m.SchemaVersion, Schema)
	}
	if m.CreatedAt.IsZero() {
		return fmt.Errorf("backup: created_at is required")
	}
	if strings.TrimSpace(m.StoreID) == "" {
		return fmt.Errorf("backup: store id is required")
	}
	if strings.TrimSpace(m.ObjectKey) == "" || strings.HasPrefix(m.ObjectKey, "/") {
		return fmt.Errorf("backup: object key is invalid")
	}
	if m.Size <= 0 {
		return fmt.Errorf("backup: size must be positive")
	}
	if !isHexDigest(m.SHA256) || !isHexDigest(m.KeySHA256) {
		return fmt.Errorf("backup: sha256 and key_sha256 must be hex digests")
	}
	seenKeys := make(map[uint32]struct{}, len(m.KeyIDs))
	for _, id := range m.KeyIDs {
		if id == 0 {
			return fmt.Errorf("backup: key id must be non-zero")
		}
		if _, ok := seenKeys[id]; ok {
			return fmt.Errorf("backup: duplicate key id %d", id)
		}
		seenKeys[id] = struct{}{}
	}
	if m.Compression != Compression {
		return fmt.Errorf("backup: unsupported compression %q", m.Compression)
	}
	return nil
}

func isHexDigest(value string) bool {
	if len(value) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// KeyFingerprint returns the SHA-256 of the keyset file. It detects a wrong key
// without exposing key material.
func KeyFingerprint(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read keyset: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

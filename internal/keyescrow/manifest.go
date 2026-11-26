package keyescrow

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"
)

// FormatVersion is the escrow manifest format.
const FormatVersion = 1

// AgeFormat identifies the only wrapper used by format 1.
const AgeFormat = "age-x25519"

// Manifest describes one age-encrypted keyset object.
type Manifest struct {
	FormatVersion int       `json:"format_version"`
	AgeFormat     string    `json:"age_format"`
	CreatedAt     time.Time `json:"created_at"`
	StoreID       string    `json:"store_id"`
	Recipient     string    `json:"recipient"`
	ObjectKey     string    `json:"object_key"`
	Size          int64     `json:"size"`
	SHA256        string    `json:"sha256"`
	KeySHA256     string    `json:"key_sha256"`
}

// ObjectKey returns the stable age object key for a store.
func ObjectKey(prefix, storeID string) string {
	return path.Join(strings.Trim(prefix, "/"), storeID, "master.key.age")
}

// ManifestKey returns the manifest key next to the age object.
func ManifestKey(prefix, storeID string) string {
	return path.Join(strings.Trim(prefix, "/"), storeID, "master.key.manifest.json")
}

// Validate checks the manifest envelope and digests.
func (m Manifest) Validate() error {
	if m.FormatVersion != FormatVersion {
		return fmt.Errorf("keyescrow: unsupported format %d; want %d", m.FormatVersion, FormatVersion)
	}
	if m.AgeFormat != AgeFormat {
		return fmt.Errorf("keyescrow: unsupported age format %q", m.AgeFormat)
	}
	if m.CreatedAt.IsZero() {
		return fmt.Errorf("keyescrow: created_at is required")
	}
	if strings.TrimSpace(m.StoreID) == "" || strings.TrimSpace(m.Recipient) == "" {
		return fmt.Errorf("keyescrow: store id and recipient are required")
	}
	if strings.TrimSpace(m.ObjectKey) == "" || strings.HasPrefix(m.ObjectKey, "/") {
		return fmt.Errorf("keyescrow: invalid object key")
	}
	if m.Size <= 0 || !isDigest(m.SHA256) || !isDigest(m.KeySHA256) {
		return fmt.Errorf("keyescrow: size and digests are required")
	}
	return nil
}

// Bytes encodes the manifest for upload.
func (m Manifest) Bytes() ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(m)
}

func isDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

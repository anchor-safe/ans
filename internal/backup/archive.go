package backup

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Archive is one compressed, checksummed snapshot file on local disk.
type Archive struct {
	Path   string
	Size   int64
	SHA256 string
}

// WriteDocument writes a validated document as a gzip JSON file in dir. The
// file is created with 0600 permissions and must be removed by the caller after
// upload. An empty dir uses the system temporary directory.
func WriteDocument(dir string, doc Document) (*Archive, error) {
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return writeArchive(dir, func(w io.Writer) error {
		return json.NewEncoder(w).Encode(doc)
	})
}

// WriteStream writes a caller-produced gzip JSON document to dir. The callback
// must produce one valid JSON document; memory stays bounded by the callback.
func WriteStream(dir string, write func(io.Writer) error) (*Archive, error) {
	if write == nil {
		return nil, fmt.Errorf("archive writer is required")
	}
	return writeArchive(dir, write)
}

func writeArchive(dir string, write func(io.Writer) error) (*Archive, error) {
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create archive directory: %w", err)
	}
	file, err := os.CreateTemp(dir, "ans-backup-*.json.gz")
	if err != nil {
		return nil, fmt.Errorf("create archive: %w", err)
	}
	path := file.Name()
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(path)
	}
	if err := file.Chmod(0o600); err != nil {
		cleanup()
		return nil, fmt.Errorf("set archive permissions: %w", err)
	}

	hash := sha256.New()
	gz := gzip.NewWriter(io.MultiWriter(file, hash))
	if err := write(gz); err != nil {
		_ = gz.Close()
		cleanup()
		return nil, fmt.Errorf("encode archive: %w", err)
	}
	if err := gz.Close(); err != nil {
		cleanup()
		return nil, fmt.Errorf("finish archive: %w", err)
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return nil, fmt.Errorf("sync archive: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("close archive: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("stat archive: %w", err)
	}
	return &Archive{
		Path:   filepath.Clean(path),
		Size:   info.Size(),
		SHA256: hex.EncodeToString(hash.Sum(nil)),
	}, nil
}

// Remove deletes the archive file.
func (a *Archive) Remove() error {
	if a == nil || a.Path == "" {
		return nil
	}
	return os.Remove(a.Path)
}

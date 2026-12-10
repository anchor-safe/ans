package anchorage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrStoreEmpty means no keyset envelope exists yet.
var ErrStoreEmpty = errors.New("anchorage store is empty")

// Store persists the encrypted keyset envelope. Implementations must never see
// plaintext key material.
type Store interface {
	Load() ([]byte, error)
	Save(raw []byte) error
	Exists() (bool, error)
}

// FileStore keeps the envelope in a single 0600 file inside a 0700 directory.
type FileStore struct {
	path string
}

// NewFileStore returns a file store at path.
func NewFileStore(path string) *FileStore {
	return &FileStore{path: path}
}

// Path reports the envelope path.
func (f *FileStore) Path() string { return f.path }

// Load reads the envelope.
func (f *FileStore) Load() ([]byte, error) {
	raw, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrStoreEmpty
	}
	if err != nil {
		return nil, fmt.Errorf("read anchorage store: %w", err)
	}
	return raw, nil
}

// Exists reports whether an envelope is present.
func (f *FileStore) Exists() (bool, error) {
	_, err := os.Stat(f.path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	default:
		return false, fmt.Errorf("stat anchorage store: %w", err)
	}
}

// Save replaces the envelope atomically: a 0600 temp file in the same
// directory is synced and renamed over the target.
func (f *FileStore) Save(raw []byte) error {
	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create anchorage directory: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".anchorage-keyset-*")
	if err != nil {
		return fmt.Errorf("create temporary store: %w", err)
	}
	tempPath := temp.Name()
	cleanup := func() {
		_ = temp.Close()
		_ = os.Remove(tempPath)
	}
	if err := temp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("set store permissions: %w", err)
	}
	if _, err := temp.Write(raw); err != nil {
		cleanup()
		return fmt.Errorf("write store: %w", err)
	}
	if err := temp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync store: %w", err)
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("close store: %w", err)
	}
	if err := os.Rename(tempPath, f.path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("replace store: %w", err)
	}
	if dirHandle, err := os.Open(dir); err == nil {
		_ = dirHandle.Sync()
		_ = dirHandle.Close()
	}
	return nil
}

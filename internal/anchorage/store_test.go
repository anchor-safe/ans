package anchorage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFileStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewFileStore(filepath.Join(dir, "keys", "anchorage-keyset.json"))
	if _, err := store.Load(); !errors.Is(err, ErrStoreEmpty) {
		t.Fatalf("empty load err = %v", err)
	}
	exists, err := store.Exists()
	if err != nil || exists {
		t.Fatalf("exists = %v, %v", exists, err)
	}
	if err := store.Save([]byte(`{"format":"ans-anchorage-1"}`)); err != nil {
		t.Fatalf("save: %v", err)
	}
	raw, err := store.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if string(raw) != `{"format":"ans-anchorage-1"}` {
		t.Fatalf("raw = %s", raw)
	}
	info, err := os.Stat(store.Path())
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("mode = %04o, want 0600", mode)
	}
	dirInfo, err := os.Stat(filepath.Dir(store.Path()))
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if mode := dirInfo.Mode().Perm(); mode != 0o700 {
		t.Fatalf("dir mode = %04o, want 0700", mode)
	}
	if err := store.Save([]byte("second")); err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	raw, err = store.Load()
	if err != nil || string(raw) != "second" {
		t.Fatalf("overwrite raw = %s, err = %v", raw, err)
	}
}

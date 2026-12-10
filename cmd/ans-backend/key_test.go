package main

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

func TestLiveKeyIDsFindsStoredCiphertext(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(t.TempDir(), "keys", "master.key")
	ring, err := crypto.Create(keyPath)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	st, err := bbolt.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	index := model.NewIndex("payments")
	rec, err := ring.EncryptIndex("store-1", "payments", index)
	if err != nil {
		t.Fatalf("EncryptIndex: %v", err)
	}
	if err := st.PutProject(context.Background(), "payments", rec, 0, nil, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	ids, err := liveKeyIDs(dir)
	if err != nil {
		t.Fatalf("liveKeyIDs: %v", err)
	}
	if _, ok := ids[ring.PrimaryKeyID()]; !ok {
		t.Fatalf("key ids = %v, want %d", ids, ring.PrimaryKeyID())
	}
}

func TestKeyRetireRefusesLiveKey(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(t.TempDir(), "keys", "master.key")
	ring, err := crypto.Create(keyPath)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	oldID := ring.PrimaryKeyID()
	st, err := bbolt.Open(dir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	index := model.NewIndex("payments")
	rec, err := ring.EncryptIndex("store-1", "payments", index)
	if err != nil {
		t.Fatalf("EncryptIndex: %v", err)
	}
	if err := st.PutProject(context.Background(), "payments", rec, 0, nil, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, _, err := crypto.RotateFile(keyPath, ""); err != nil {
		t.Fatalf("RotateFile: %v", err)
	}
	err = runKeyRetire([]string{
		"--key-file", keyPath,
		"--key-id", strconv.FormatUint(uint64(oldID), 10),
		"--data-dir", dir,
		"--force",
	})
	if err == nil || !strings.Contains(err.Error(), "still used by live records") {
		t.Fatalf("retire error = %v", err)
	}
}

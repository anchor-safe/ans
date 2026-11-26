package raft

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/backup"
)

// ImportDocument writes a logical snapshot into a fresh FSM data directory as
// store.db. The caller must start the node with an empty raft.db (for example
// --raft-single) so a new cluster bootstraps around the restored state.
func ImportDocument(dir string, doc backup.Document) error {
	if err := doc.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	target := filepath.Join(dir, "store.db")
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("store %s already exists; restore into a fresh directory", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect store target: %w", err)
	}
	temp, err := os.CreateTemp(dir, "store.db.restore-*")
	if err != nil {
		return fmt.Errorf("create temporary store: %w", err)
	}
	tempPath := temp.Name()
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("close temporary store: %w", err)
	}
	cleanup := func() { _ = os.Remove(tempPath) }

	db, err := bolt.Open(tempPath, 0o600, nil)
	if err != nil {
		cleanup()
		return fmt.Errorf("open temporary store: %w", err)
	}
	fsm, err := NewFSM(db)
	if err != nil {
		_ = db.Close()
		cleanup()
		return err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		_ = db.Close()
		cleanup()
		return fmt.Errorf("encode snapshot: %w", err)
	}
	if err := fsm.Restore(io.NopCloser(bytes.NewReader(raw))); err != nil {
		_ = db.Close()
		cleanup()
		return err
	}
	if err := db.Close(); err != nil {
		cleanup()
		return fmt.Errorf("close restored store: %w", err)
	}
	if err := os.Rename(tempPath, target); err != nil {
		cleanup()
		return fmt.Errorf("publish restored store: %w", err)
	}
	if directory, err := os.Open(dir); err == nil {
		_ = directory.Sync()
		_ = directory.Close()
	}
	return nil
}

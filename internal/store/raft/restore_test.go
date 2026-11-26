package raft

import (
	"path/filepath"
	"testing"

	bolt "go.etcd.io/bbolt"
)

func TestImportDocument(t *testing.T) {
	source := newTestFSM(t)
	applyRaw(t, source, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	applyRaw(t, source, command{Op: opPutProject, Project: "payments", Index: ptr(testRecord(2, "index-two"))})
	doc, err := source.ExportDocument()
	if err != nil {
		t.Fatalf("ExportDocument: %v", err)
	}

	dest := t.TempDir()
	if err := ImportDocument(dest, doc); err != nil {
		t.Fatalf("ImportDocument: %v", err)
	}
	db, err := bolt.Open(filepath.Join(dest, "store.db"), 0o600, nil)
	if err != nil {
		t.Fatalf("open restored store: %v", err)
	}
	defer db.Close()
	fsm, err := NewFSM(db)
	if err != nil {
		t.Fatalf("NewFSM: %v", err)
	}
	meta, err := fsm.Meta()
	if err != nil || meta.StoreID != "store-1" || meta.ClusterID != "cluster-1" {
		t.Fatalf("meta = %+v, err = %v", meta, err)
	}
	index, err := fsm.GetProjectIndex("payments")
	if err != nil || string(index.Ciphertext) != "index-two" {
		t.Fatalf("index = %+v, err = %v", index, err)
	}
	if err := ImportDocument(dest, doc); err == nil {
		t.Fatal("import over an existing store must fail")
	}
}

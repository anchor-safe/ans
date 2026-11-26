package raft

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

type bufferSink struct {
	bytes.Buffer
	cancelled bool
}

func (s *bufferSink) ID() string { return "test-snapshot" }
func (s *bufferSink) Cancel() error {
	s.cancelled = true
	return nil
}
func (s *bufferSink) Close() error { return nil }

func TestSnapshotRoundTrip(t *testing.T) {
	source := newTestFSM(t)
	applyRaw(t, source, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	applyRaw(t, source, command{Op: opPutProject, Project: "payments", Record: ptr(testRecord(2, "ciphertext-two"))})

	snapshot, err := source.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	sink := &bufferSink{}
	if err := snapshot.Persist(sink); err != nil {
		t.Fatalf("Persist: %v", err)
	}
	if sink.cancelled {
		t.Fatal("sink was cancelled")
	}

	var doc snapshotDoc
	if err := json.Unmarshal(sink.Bytes(), &doc); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if doc.Schema != snapshotSchema || doc.Meta.StoreID != "store-1" {
		t.Fatalf("snapshot doc = %+v", doc)
	}

	target := newTestFSM(t)
	if err := target.Restore(io.NopCloser(bytes.NewReader(sink.Bytes()))); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	meta, err := target.Meta()
	if err != nil {
		t.Fatalf("Meta after restore: %v", err)
	}
	if meta.StoreID != "store-1" || meta.ClusterID != "cluster-1" {
		t.Fatalf("meta = %+v", meta)
	}
	record, err := target.GetProject("payments")
	if err != nil {
		t.Fatalf("GetProject after restore: %v", err)
	}
	if string(record.Ciphertext) != "ciphertext-two" || record.Revision != 2 {
		t.Fatalf("record = %+v", record)
	}
}

func TestRestoreRejectsUnknownSchema(t *testing.T) {
	target := newTestFSM(t)
	raw, err := json.Marshal(snapshotDoc{Schema: 99})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := target.Restore(io.NopCloser(bytes.NewReader(raw))); err == nil {
		t.Fatal("expected an error for an unknown schema")
	}
}

func TestRestoreReplacesExistingState(t *testing.T) {
	source := newTestFSM(t)
	applyRaw(t, source, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	applyRaw(t, source, command{Op: opPutProject, Project: "alpha", Record: ptr(testRecord(1, "a"))})
	snapshot, _ := source.Snapshot()
	sink := &bufferSink{}
	if err := snapshot.Persist(sink); err != nil {
		t.Fatalf("Persist: %v", err)
	}

	target := newTestFSM(t)
	applyRaw(t, target, command{Op: opPutProject, Project: "stale", Record: ptr(testRecord(1, "s"))})
	if err := target.Restore(io.NopCloser(bytes.NewReader(sink.Bytes()))); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if _, err := target.GetProject("stale"); err == nil {
		t.Fatal("stale project survived restore")
	}
	if _, err := target.GetProject("alpha"); err != nil {
		t.Fatalf("alpha missing after restore: %v", err)
	}
}

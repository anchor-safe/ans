package raft

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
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
	applyRaw(t, source, command{Op: opPutProject, Project: "payments", Index: ptr(testRecord(2, "index-two")), IfRevision: 0, PutSecrets: []secretPut{{ID: "id-1", Record: testRecord(1, "secret-one")}, {ID: "id-2", Record: testRecord(1, "secret-two")}}})
	applyRaw(t, source, command{Op: opAppendAudit, Audit: []audit.Event{{
		Time: time.Unix(1_700_000_000, 0).UTC().Format(time.RFC3339Nano), Op: "reveal", Caller: "alice", Decision: "allow",
	}}})
	app := store.AppRef{
		AppNamespace: "argocd",
		AppName:      "blackbox",
		Project:      "default",
		SourceRepo:   "https://git.example/apps.git",
		SourcePath:   "helm/blackbox",
		Refs:         []string{"payments/dev/database#password"},
	}
	applyRaw(t, source, command{Op: opPutAppRefs, AppRef: &app})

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

	var doc backup.Document
	if err := json.Unmarshal(sink.Bytes(), &doc); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if doc.Schema != backup.Schema || doc.Meta.StoreID != "store-1" {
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
	record, err := target.GetProjectIndex("payments")
	if err != nil {
		t.Fatalf("GetProject after restore: %v", err)
	}
	if string(record.Ciphertext) != "index-two" || record.Revision != 2 {
		t.Fatalf("index = %+v", record)
	}
	for id, want := range map[string]string{"id-1": "secret-one", "id-2": "secret-two"} {
		secret, err := target.GetSecret("payments", id)
		if err != nil {
			t.Fatalf("GetSecret(%s) after restore: %v", id, err)
		}
		if string(secret.Ciphertext) != want {
			t.Fatalf("secret %s = %+v", id, secret)
		}
	}
	page, err := target.ListAudit(audit.ListOptions{})
	if err != nil || len(page.Records) != 1 || page.Records[0].Op != "reveal" || page.Records[0].ID != 1 {
		t.Fatalf("audit after restore = %+v, %v", page, err)
	}
	apps, err := target.AppsForField("payments", "dev", "database", "password")
	if err != nil || len(apps) != 1 || apps[0].AppName != "blackbox" {
		t.Fatalf("app refs after restore = %+v, %v", apps, err)
	}
}

func TestRestoreRejectsUnknownSchema(t *testing.T) {
	target := newTestFSM(t)
	raw, err := json.Marshal(backup.Document{Schema: 99})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := target.Restore(io.NopCloser(bytes.NewReader(raw))); err == nil {
		t.Fatal("expected an error for an unknown schema")
	}
}

func TestRestoreRejectsInvalidDocumentWithoutChangingState(t *testing.T) {
	target := newTestFSM(t)
	applyRaw(t, target, command{Op: opPutProject, Project: "keep", Index: ptr(testRecord(1, "index-keep"))})
	doc := backup.Document{
		Schema:   backup.Schema,
		Meta:     backup.Meta{SchemaVersion: backup.Schema},
		Projects: map[string]model.Record{},
		Secrets:  map[string]model.Record{},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := target.Restore(io.NopCloser(bytes.NewReader(raw))); err == nil {
		t.Fatal("expected an error for an invalid document")
	}
	if _, err := target.GetProjectIndex("keep"); err != nil {
		t.Fatalf("state changed after rejected restore: %v", err)
	}
}

func TestRestoreReplacesExistingState(t *testing.T) {
	source := newTestFSM(t)
	applyRaw(t, source, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	applyRaw(t, source, command{Op: opPutProject, Project: "alpha", Index: ptr(testRecord(1, "index-a"))})
	snapshot, _ := source.Snapshot()
	sink := &bufferSink{}
	if err := snapshot.Persist(sink); err != nil {
		t.Fatalf("Persist: %v", err)
	}

	target := newTestFSM(t)
	applyRaw(t, target, command{Op: opPutProject, Project: "stale", Index: ptr(testRecord(1, "index-s"))})
	if err := target.Restore(io.NopCloser(bytes.NewReader(sink.Bytes()))); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if _, err := target.GetProjectIndex("stale"); err == nil {
		t.Fatal("stale project survived restore")
	}
	if _, err := target.GetProjectIndex("alpha"); err != nil {
		t.Fatalf("alpha missing after restore: %v", err)
	}
	page, err := target.ListAudit(audit.ListOptions{})
	if err != nil || len(page.Records) != 0 {
		t.Fatalf("old snapshot audit = %+v, %v", page, err)
	}
}

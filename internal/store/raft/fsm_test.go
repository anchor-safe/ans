package raft

import (
	"encoding/json"
	"errors"
	"testing"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

func newTestFSM(t *testing.T) *FSM {
	t.Helper()
	db, err := bolt.Open(t.TempDir()+"/store.db", 0o600, nil)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	fsm, err := NewFSM(db)
	if err != nil {
		t.Fatalf("NewFSM: %v", err)
	}
	return fsm
}

func applyRaw(t *testing.T, f *FSM, cmd command) ApplyResult {
	t.Helper()
	raw, err := json.Marshal(cmd)
	if err != nil {
		t.Fatalf("marshal command: %v", err)
	}
	result, ok := f.Apply(&hraft.Log{Data: raw}).(ApplyResult)
	if !ok {
		t.Fatalf("unexpected apply result %T", f.Apply(&hraft.Log{Data: raw}))
	}
	return result
}

func testRecord(revision uint64, ciphertext string) model.Record {
	return model.Record{
		V:          model.RecordVersion,
		Alg:        model.AlgTinkAES256GCM,
		Revision:   revision,
		Ciphertext: []byte(ciphertext),
	}
}

func TestInitMetaIsIdempotent(t *testing.T) {
	fsm := newTestFSM(t)
	first := applyRaw(t, fsm, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	if first.Code != "" {
		t.Fatalf("first init: %+v", first)
	}
	second := applyRaw(t, fsm, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	if second.Code != "" {
		t.Fatalf("second init: %+v", second)
	}
	meta, err := fsm.Meta()
	if err != nil {
		t.Fatalf("Meta: %v", err)
	}
	if meta.StoreID != "store-1" || meta.ClusterID != "cluster-1" || meta.SchemaVersion != schemaVersion {
		t.Fatalf("meta = %+v", meta)
	}
}

func TestInitMetaRejectsDifferentIdentity(t *testing.T) {
	fsm := newTestFSM(t)
	applyRaw(t, fsm, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	result := applyRaw(t, fsm, command{Op: opInitMeta, StoreID: "store-2", ClusterID: "cluster-1"})
	if result.Code != codeInvalid {
		t.Fatalf("result = %+v", result)
	}
}

func TestPutProjectCAS(t *testing.T) {
	fsm := newTestFSM(t)
	applyRaw(t, fsm, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})

	if r := applyRaw(t, fsm, command{Op: opPutProject, Project: "payments", Index: ptr(testRecord(1, "one")), IfRevision: 0}); r.Code != "" {
		t.Fatalf("create: %+v", r)
	}
	if r := applyRaw(t, fsm, command{Op: opPutProject, Project: "payments", Index: ptr(testRecord(1, "dup")), IfRevision: 0}); r.Code != codeConflict {
		t.Fatalf("duplicate create: %+v", r)
	}
	if r := applyRaw(t, fsm, command{Op: opPutProject, Project: "payments", Index: ptr(testRecord(2, "two")), IfRevision: 1}); r.Code != "" {
		t.Fatalf("update: %+v", r)
	}
	if r := applyRaw(t, fsm, command{Op: opPutProject, Project: "payments", Index: ptr(testRecord(3, "three")), IfRevision: 1}); r.Code != codeConflict {
		t.Fatalf("stale update: %+v", r)
	}

	rec, err := fsm.GetProjectIndex("payments")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if rec.Revision != 2 || string(rec.Ciphertext) != "two" {
		t.Fatalf("record = %+v", rec)
	}
}

func TestDeleteProject(t *testing.T) {
	fsm := newTestFSM(t)
	for _, name := range []string{"alpha", "beta"} {
		if r := applyRaw(t, fsm, command{Op: opPutProject, Project: name, Index: ptr(testRecord(1, name))}); r.Code != "" {
			t.Fatalf("create %s: %+v", name, r)
		}
	}
	if r := applyRaw(t, fsm, command{Op: opDeleteProject, Project: "alpha"}); r.Code != "" {
		t.Fatalf("delete: %+v", r)
	}
	if _, err := fsm.GetProjectIndex("alpha"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted project still readable: %v", err)
	}
	if r := applyRaw(t, fsm, command{Op: opDeleteProject, Project: "alpha"}); r.Code != codeNotFound {
		t.Fatalf("second delete: %+v", r)
	}
	if r := applyRaw(t, fsm, command{Op: opDeleteProject}); r.Code != codeInvalid {
		t.Fatalf("empty project: %+v", r)
	}
	list, err := fsm.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(list) != 1 || list[0].Name != "beta" {
		t.Fatalf("list = %+v", list)
	}
}

func TestUnknownCommandIsRejected(t *testing.T) {
	fsm := newTestFSM(t)
	result := applyRaw(t, fsm, command{Op: "delete_everything"})
	if result.Code != codeInvalid {
		t.Fatalf("result = %+v", result)
	}
}

func TestListProjectsSorted(t *testing.T) {
	fsm := newTestFSM(t)
	for _, name := range []string{"beta", "alpha"} {
		applyRaw(t, fsm, command{Op: opPutProject, Project: name, Index: ptr(testRecord(1, name))})
	}
	list, err := fsm.ListProjects()
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	if len(list) != 2 || list[0].Name != "alpha" || list[1].Name != "beta" {
		t.Fatalf("list = %+v", list)
	}
}

func TestMetaMissing(t *testing.T) {
	fsm := newTestFSM(t)
	if _, err := fsm.Meta(); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func ptr[T any](v T) *T { return &v }

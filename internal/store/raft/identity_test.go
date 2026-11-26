package raft

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authz"
)

func identity(id, name, hash string, bindings map[string]authz.Role) authz.Identity {
	return authz.Identity{
		ID:        id,
		Name:      name,
		Bindings:  bindings,
		TokenHash: hash,
		CreatedAt: time.Unix(1, 0).UTC(),
	}
}

func TestIdentityCommands(t *testing.T) {
	fsm := newTestFSM(t)
	stored := identity("id-1", "alice", "hash-1", map[string]authz.Role{"payments": authz.RoleViewer})
	if result := applyRaw(t, fsm, command{Op: opPutIdentity, Identity: &stored}); result.Code != "" {
		t.Fatalf("put identity: %+v", result)
	}
	got, err := fsm.GetIdentity("id-1")
	if err != nil {
		t.Fatalf("GetIdentity: %v", err)
	}
	if got.Name != "alice" || got.RoleFor("payments") != authz.RoleViewer {
		t.Fatalf("identity = %+v", got)
	}
	byHash, err := fsm.GetIdentityByHash("hash-1")
	if err != nil || byHash.ID != "id-1" {
		t.Fatalf("GetIdentityByHash: %+v %v", byHash, err)
	}
	list, err := fsm.ListIdentities()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListIdentities: %+v %v", list, err)
	}
}

func TestIdentityHashConflict(t *testing.T) {
	fsm := newTestFSM(t)
	first := identity("id-1", "alice", "hash-1", nil)
	applyRaw(t, fsm, command{Op: opPutIdentity, Identity: &first})
	second := identity("id-2", "bob", "hash-1", nil)
	result := applyRaw(t, fsm, command{Op: opPutIdentity, Identity: &second})
	if result.Code != codeConflict {
		t.Fatalf("result = %+v", result)
	}
}

func TestIdentityRejectsInvalidBindings(t *testing.T) {
	fsm := newTestFSM(t)
	bad := identity("id-1", "alice", "hash-1", map[string]authz.Role{"Payments": authz.RoleViewer})
	result := applyRaw(t, fsm, command{Op: opPutIdentity, Identity: &bad})
	if result.Code != codeInvalid {
		t.Fatalf("result = %+v", result)
	}
}

func TestIdentityDelete(t *testing.T) {
	fsm := newTestFSM(t)
	stored := identity("id-1", "alice", "hash-1", nil)
	applyRaw(t, fsm, command{Op: opPutIdentity, Identity: &stored})
	if result := applyRaw(t, fsm, command{Op: opDeleteIdentity, IdentityID: "id-1"}); result.Code != "" {
		t.Fatalf("delete: %+v", result)
	}
	if _, err := fsm.GetIdentityByHash("hash-1"); err != authz.ErrNotFound {
		t.Fatalf("hash lookup after delete: %v", err)
	}
	if result := applyRaw(t, fsm, command{Op: opDeleteIdentity, IdentityID: "id-1"}); result.Code != codeNotFound {
		t.Fatalf("second delete: %+v", result)
	}
}

func TestSnapshotCarriesIdentities(t *testing.T) {
	source := newTestFSM(t)
	applyRaw(t, source, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	stored := identity("id-1", "alice", "hash-1", map[string]authz.Role{"payments": authz.RoleEditor})
	applyRaw(t, source, command{Op: opPutIdentity, Identity: &stored})

	snapshot, err := source.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	sink := &bufferSink{}
	if err := snapshot.Persist(sink); err != nil {
		t.Fatalf("Persist: %v", err)
	}
	var doc snapshotDoc
	if err := json.Unmarshal(sink.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if doc.Schema != snapshotSchema || len(doc.Identities) != 1 {
		t.Fatalf("snapshot doc = %+v", doc)
	}

	target := newTestFSM(t)
	if err := target.Restore(io.NopCloser(bytes.NewReader(sink.Bytes()))); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	restored, err := target.GetIdentityByHash("hash-1")
	if err != nil {
		t.Fatalf("GetIdentityByHash after restore: %v", err)
	}
	if restored.ID != "id-1" {
		t.Fatalf("restored = %+v", restored)
	}
}

func TestRestoreSchemaOneHasNoIdentities(t *testing.T) {
	doc := snapshotDoc{Schema: 1, Meta: Meta{StoreID: "s", ClusterID: "c", SchemaVersion: 1}, Projects: nil}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	target := newTestFSM(t)
	if err := target.Restore(io.NopCloser(bytes.NewReader(raw))); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	list, err := target.ListIdentities()
	if err != nil || len(list) != 0 {
		t.Fatalf("identities after schema-1 restore: %+v %v", list, err)
	}
}

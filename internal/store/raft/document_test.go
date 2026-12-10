package raft

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/store"
)

func TestStreamDocument(t *testing.T) {
	source := newTestFSM(t)
	applyRaw(t, source, command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	applyRaw(t, source, command{Op: opPutProject, Project: "payments", Index: ptr(testRecord(1, "index")), PutSecrets: []secretPut{{ID: "id-1", Record: testRecord(1, "secret")}}})
	applyRaw(t, source, command{Op: opAppendAudit, Audit: []audit.Event{{
		Time: time.Unix(1, 0).UTC().Format(time.RFC3339Nano), Op: "reveal", Decision: "allow",
	}}})
	app := store.AppRef{AppNamespace: "argocd", AppName: "app", SourcePath: "helm/app", Refs: []string{"payments/dev/id-1#password"}}
	applyRaw(t, source, command{Op: opPutAppRefs, AppRef: &app})

	var buf bytes.Buffer
	meta, err := source.StreamDocument(context.Background(), &buf)
	if err != nil {
		t.Fatalf("StreamDocument: %v", err)
	}
	if meta.StoreID != "store-1" || meta.ClusterID != "cluster-1" {
		t.Fatalf("meta = %+v", meta)
	}
	var doc backup.Document
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if doc.Meta.StoreID != "store-1" || len(doc.Projects) != 1 || len(doc.Secrets) != 1 || len(doc.Audit) != 1 || len(doc.Refs) != 1 {
		t.Fatalf("doc = %+v", doc)
	}
}

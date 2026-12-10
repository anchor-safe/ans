package backupdoc

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

func TestWriteMatchesDocumentSchema(t *testing.T) {
	db, err := bolt.Open(filepath.Join(t.TempDir(), "test.db"), 0o600, nil)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.Update(func(tx *bolt.Tx) error {
		projects, _ := tx.CreateBucketIfNotExists([]byte("projects"))
		secrets, _ := tx.CreateBucketIfNotExists([]byte("secrets"))
		identities, _ := tx.CreateBucketIfNotExists([]byte("identities"))
		auditBucket, _ := tx.CreateBucketIfNotExists([]byte("audit"))
		apps, _ := tx.CreateBucketIfNotExists([]byte("app_refs"))
		record, _ := json.Marshal(model.Record{Revision: 1, Ciphertext: []byte("ciphertext")})
		if err := projects.Put([]byte("payments"), record); err != nil {
			return err
		}
		if err := secrets.Put([]byte("payments/id-1"), record); err != nil {
			return err
		}
		identity, _ := json.Marshal(authz.Identity{ID: "id-1", Name: "alice", TokenHash: "hash-1"})
		if err := identities.Put([]byte("id-1"), identity); err != nil {
			return err
		}
		auditRecord, _ := json.Marshal(audit.Record{ID: 1, Event: audit.Event{
			Time: time.Unix(1, 0).UTC().Format(time.RFC3339Nano), Op: "reveal", Decision: "allow",
		}})
		if err := auditBucket.Put([]byte{0, 0, 0, 0, 0, 0, 0, 1}, auditRecord); err != nil {
			return err
		}
		app := store.AppRef{AppNamespace: "argocd", AppName: "app", SourcePath: "helm/app", Refs: []string{"payments/dev/id-1#password"}}
		rawApp, _ := json.Marshal(app)
		return apps.Put([]byte(app.Key()), rawApp)
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	var buf bytes.Buffer
	err = db.View(func(tx *bolt.Tx) error {
		return Write(context.Background(), &buf, tx, backup.Meta{StoreID: "store-1", SchemaVersion: backup.Schema}, Buckets{
			Projects:   "projects",
			Secrets:    "secrets",
			Identities: "identities",
			Audit:      "audit",
			AppRefs:    "app_refs",
		})
	})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	var doc backup.Document
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("decode streamed document: %v\n%s", err, buf.String())
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("validate streamed document: %v", err)
	}
	if doc.Meta.StoreID != "store-1" || len(doc.Projects) != 1 || len(doc.Secrets) != 1 || len(doc.Identities) != 1 || len(doc.Audit) != 1 || len(doc.Refs) != 1 {
		t.Fatalf("document = %+v", doc)
	}
}

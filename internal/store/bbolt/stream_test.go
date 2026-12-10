package bbolt

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

func TestStreamDocument(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()
	ctx := context.Background()
	if err := st.PutProject(ctx, "payments", model.Record{Revision: 1, Ciphertext: []byte("index")}, 0, []store.SecretRecord{{ID: "id-1", Record: model.Record{Revision: 1, Ciphertext: []byte("secret")}}}, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}
	if err := st.PutIdentity(ctx, authz.Identity{ID: "id-1", Name: "alice", TokenHash: "hash-1", CreatedAt: time.Unix(1, 0).UTC()}); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	if err := st.AppendAudit(ctx, []audit.Event{{Time: time.Now().UTC().Format(time.RFC3339Nano), Op: "reveal", Decision: "allow"}}, audit.Retention{}); err != nil {
		t.Fatalf("AppendAudit: %v", err)
	}
	if err := st.UpsertAppRefs(ctx, store.AppRef{AppNamespace: "argocd", AppName: "app", SourcePath: "helm/app", Refs: []string{"payments/dev/id-1#password"}}); err != nil {
		t.Fatalf("UpsertAppRefs: %v", err)
	}

	var buf bytes.Buffer
	meta, err := st.StreamDocument(ctx, &buf)
	if err != nil {
		t.Fatalf("StreamDocument: %v", err)
	}
	if meta.StoreID == "" {
		t.Fatal("streamed meta has no store id")
	}
	var doc backup.Document
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("decode streamed document: %v", err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("validate streamed document: %v", err)
	}
	if len(doc.Projects) != 1 || len(doc.Secrets) != 1 || len(doc.Identities) != 1 || len(doc.Audit) != 1 || len(doc.Refs) != 1 {
		t.Fatalf("document = %+v", doc)
	}
}

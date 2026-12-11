package bbolt

import (
	"context"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

func TestExportImportDocument(t *testing.T) {
	ctx := context.Background()
	sourceDir := t.TempDir()
	source, err := Open(sourceDir)
	if err != nil {
		t.Fatalf("Open source: %v", err)
	}
	index := model.Record{V: 1, Alg: model.AlgTinkAES256GCM, Revision: 2, Ciphertext: []byte("index-ciphertext")}
	secret := model.Record{V: 1, Alg: model.AlgTinkAES256GCM, Revision: 1, Ciphertext: []byte("secret-ciphertext")}
	if err := source.PutProject(ctx, "payments", index, 0, []store.SecretRecord{{ID: "id-1", Record: secret}}, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}
	identity := authz.Identity{
		ID:            "alice-id",
		Name:          "alice",
		DefaultViewer: true,
		TokenHash:     authz.HashToken("alice-token"),
		CreatedAt:     time.Unix(1, 0).UTC(),
	}
	expiry := time.Unix(2_000_000_000, 0).UTC()
	identity.ExpiresAt = &expiry
	if err := source.PutIdentity(ctx, identity); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	user := authn.User{
		ID: "user-1", Username: "alice", IdentityID: identity.ID,
		PasswordHash: "hash", Source: authn.SourceLocal,
		CreatedAt: time.Unix(1, 0).UTC(), UpdatedAt: time.Unix(1, 0).UTC(),
		PasswordChangedAt: time.Unix(1, 0).UTC(),
	}
	if err := source.PutUser(ctx, user); err != nil {
		t.Fatalf("PutUser: %v", err)
	}
	if err := source.AppendAudit(ctx, []audit.Event{{
		Time: time.Unix(1_700_000_000, 0).UTC().Format(time.RFC3339Nano), Op: "reveal", Caller: "alice", Decision: "allow",
	}}, audit.Retention{}); err != nil {
		t.Fatalf("AppendAudit: %v", err)
	}
	if err := source.UpsertAppRefs(ctx, store.AppRef{
		AppNamespace: "argocd",
		AppName:      "blackbox",
		Project:      "default",
		SourceRepo:   "https://git.example/apps.git",
		SourcePath:   "helm/blackbox",
		Refs:         []string{"payments/dev/database#password"},
	}); err != nil {
		t.Fatalf("UpsertAppRefs: %v", err)
	}
	doc, err := source.ExportDocument(ctx)
	if err != nil {
		t.Fatalf("ExportDocument: %v", err)
	}
	if err := source.Close(); err != nil {
		t.Fatalf("Close source: %v", err)
	}
	if doc.Meta.StoreID == "" || doc.Meta.SchemaVersion != 4 || len(doc.Projects) != 1 || len(doc.Secrets) != 1 || len(doc.Identities) != 1 || len(doc.Users) != 1 || len(doc.Audit) != 1 || len(doc.Refs) != 1 {
		t.Fatalf("document = %+v", doc)
	}

	dest := t.TempDir()
	if err := ImportDocument(dest, doc); err != nil {
		t.Fatalf("ImportDocument: %v", err)
	}
	restored, err := Open(dest)
	if err != nil {
		t.Fatalf("Open restored: %v", err)
	}
	defer restored.Close()
	storeID, err := restored.StoreID(ctx)
	if err != nil || storeID != doc.Meta.StoreID {
		t.Fatalf("store id = %q, err = %v", storeID, err)
	}
	projects, err := restored.ListProjects(ctx)
	if err != nil || len(projects) != 1 || projects[0].Name != "payments" || projects[0].Record.Revision != 2 {
		t.Fatalf("projects = %+v, err = %v", projects, err)
	}
	if err := restored.ReadProject(ctx, "payments", func(reader store.ProjectReader) error {
		got, err := reader.Secret("id-1")
		if err != nil {
			return err
		}
		if string(got.Ciphertext) != "secret-ciphertext" {
			t.Fatalf("secret = %+v", got)
		}
		return nil
	}); err != nil {
		t.Fatalf("ReadProject: %v", err)
	}
	gotIdentity, err := restored.GetIdentityByHash(ctx, identity.TokenHash)
	if err != nil || gotIdentity.ID != identity.ID || !gotIdentity.DefaultViewer {
		t.Fatalf("identity = %+v, err = %v", gotIdentity, err)
	}
	gotUser, err := restored.GetUserByUsername(ctx, "alice")
	if err != nil || gotUser.ID != user.ID || gotUser.IdentityID != identity.ID {
		t.Fatalf("user = %+v, err = %v", gotUser, err)
	}
	if gotIdentity.ExpiresAt == nil || !gotIdentity.ExpiresAt.Equal(expiry) {
		t.Fatalf("restored expiry = %v, want %v", gotIdentity.ExpiresAt, expiry)
	}
	page, err := restored.ListAudit(ctx, audit.ListOptions{})
	if err != nil || len(page.Records) != 1 || page.Records[0].Op != "reveal" || page.Records[0].ID != 1 {
		t.Fatalf("restored audit = %+v, %v", page, err)
	}
	apps, err := restored.AppsForField(ctx, "payments", "dev", "database", "password")
	if err != nil || len(apps) != 1 || apps[0].AppName != "blackbox" {
		t.Fatalf("restored app refs = %+v, %v", apps, err)
	}

	if err := ImportDocument(dest, doc); err == nil {
		t.Fatal("import over an existing store must fail")
	}
}

func TestExportEmptyStore(t *testing.T) {
	ctx := context.Background()
	source, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	doc, err := source.ExportDocument(ctx)
	if err != nil {
		t.Fatalf("ExportDocument: %v", err)
	}
	if err := source.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	dest := t.TempDir()
	if err := ImportDocument(dest, doc); err != nil {
		t.Fatalf("ImportDocument: %v", err)
	}
	restored, err := Open(dest)
	if err != nil {
		t.Fatalf("Open restored: %v", err)
	}
	defer restored.Close()
	projects, err := restored.ListProjects(ctx)
	if err != nil || len(projects) != 0 {
		t.Fatalf("projects = %+v, err = %v", projects, err)
	}
}

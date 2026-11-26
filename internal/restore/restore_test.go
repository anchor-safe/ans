package restore

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/bbolt"
	"github.com/anchor-safe/ans/internal/store/raft"
)

func fixture(t *testing.T) (archive *backup.Archive, manifest backup.Manifest, manifestPath, keyPath string) {
	t.Helper()
	dir := t.TempDir()
	keyPath = filepath.Join(dir, "master.key")
	if err := os.WriteFile(keyPath, []byte("keyset"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	sourceDir := filepath.Join(dir, "source")
	source, err := bbolt.Open(sourceDir)
	if err != nil {
		t.Fatalf("Open source: %v", err)
	}
	ctx := context.Background()
	index := model.Record{V: 1, Alg: model.AlgTinkAES256GCM, Revision: 2, Ciphertext: []byte("index")}
	secret := model.Record{V: 1, Alg: model.AlgTinkAES256GCM, Revision: 1, Ciphertext: []byte("secret")}
	if err := source.PutProject(ctx, "payments", index, 0, []store.SecretRecord{{ID: "id-1", Record: secret}}, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}
	if err := source.PutIdentity(ctx, authz.Identity{ID: "alice", Name: "alice", TokenHash: authz.HashToken("token"), CreatedAt: time.Unix(1, 0).UTC()}); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	doc, err := source.ExportDocument(ctx)
	if err != nil {
		t.Fatalf("ExportDocument: %v", err)
	}
	if err := source.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	archive, err = backup.WriteDocument(dir, doc)
	if err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	fingerprint, err := backup.KeyFingerprint(keyPath)
	if err != nil {
		t.Fatalf("KeyFingerprint: %v", err)
	}
	manifest = backup.Manifest{
		FormatVersion: backup.FormatVersion,
		SchemaVersion: backup.Schema,
		AppVersion:    "test",
		CreatedAt:     time.Unix(1, 0).UTC(),
		ClusterID:     doc.Meta.ClusterID,
		StoreID:       doc.Meta.StoreID,
		ObjectKey:     "object.snapshot.json.gz",
		Size:          archive.Size,
		SHA256:        archive.SHA256,
		Compression:   backup.Compression,
		KeySHA256:     fingerprint,
	}
	manifestPath = filepath.Join(dir, "object.manifest.json")
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(manifestPath, raw, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	return archive, manifest, manifestPath, keyPath
}

func TestRunBbolt(t *testing.T) {
	archive, _, manifestPath, keyPath := fixture(t)
	dest := t.TempDir()
	result, err := Run(context.Background(), Options{
		From:     archive.Path,
		Manifest: manifestPath,
		DataDir:  dest,
		KeyFile:  keyPath,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.StoreID == "" || result.Size != archive.Size || result.Raft {
		t.Fatalf("result = %+v", result)
	}
	restored, err := bbolt.Open(dest)
	if err != nil {
		t.Fatalf("Open restored: %v", err)
	}
	defer restored.Close()
	projects, err := restored.ListProjects(context.Background())
	if err != nil || len(projects) != 1 || projects[0].Name != "payments" {
		t.Fatalf("projects = %+v, err = %v", projects, err)
	}
	if _, err := restored.GetIdentityByHash(context.Background(), authz.HashToken("token")); err != nil {
		t.Fatalf("identity missing: %v", err)
	}
}

func TestRunRaft(t *testing.T) {
	archive, _, manifestPath, keyPath := fixture(t)
	dest := t.TempDir()
	result, err := Run(context.Background(), Options{
		From:     archive.Path,
		Manifest: manifestPath,
		DataDir:  dest,
		KeyFile:  keyPath,
		Raft:     true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !result.Raft {
		t.Fatalf("result = %+v", result)
	}
	db, err := bolt.Open(filepath.Join(dest, "store.db"), 0o600, nil)
	if err != nil {
		t.Fatalf("open fsm: %v", err)
	}
	defer db.Close()
	fsm, err := raft.NewFSM(db)
	if err != nil {
		t.Fatalf("NewFSM: %v", err)
	}
	meta, err := fsm.Meta()
	if err != nil || meta.StoreID != result.StoreID {
		t.Fatalf("meta = %+v, err = %v", meta, err)
	}
	if _, err := fsm.GetProjectIndex("payments"); err != nil {
		t.Fatalf("project missing: %v", err)
	}
}

func TestRunRejectsBadChecksum(t *testing.T) {
	archive, manifest, manifestPath, keyPath := fixture(t)
	manifest.SHA256 = "0000000000000000000000000000000000000000000000000000000000000000"
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(manifestPath, raw, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := Run(context.Background(), Options{From: archive.Path, Manifest: manifestPath, DataDir: t.TempDir(), KeyFile: keyPath}); err == nil {
		t.Fatal("bad checksum must be refused")
	}
}

func TestRunRejectsWrongKey(t *testing.T) {
	archive, _, manifestPath, _ := fixture(t)
	other := filepath.Join(t.TempDir(), "other.key")
	if err := os.WriteFile(other, []byte("other"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := Run(context.Background(), Options{From: archive.Path, Manifest: manifestPath, DataDir: t.TempDir(), KeyFile: other}); err == nil {
		t.Fatal("wrong key must be refused")
	}
}

func TestManifestKeyFor(t *testing.T) {
	got, err := manifestKeyFor("prefix/a.snapshot.json.gz")
	if err != nil || got != "prefix/a.manifest.json" {
		t.Fatalf("manifestKeyFor = %q, %v", got, err)
	}
	if _, err := manifestKeyFor("a.bin"); err == nil {
		t.Fatal("unknown suffix must fail")
	}
}

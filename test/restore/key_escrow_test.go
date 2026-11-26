package restore_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/keyescrow"
	"github.com/anchor-safe/ans/internal/restore"
)

func TestKeyEscrowRestoreDrill(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "master.key")
	source := start(t, t.TempDir(), keyPath)
	createProject(t, source.srv.URL)
	put(t, source.srv.URL, "password", "escrow-restore-value")
	doc, err := source.store.ExportDocument(context.Background())
	if err != nil {
		t.Fatalf("ExportDocument: %v", err)
	}
	source.Close()

	dir := t.TempDir()
	archive, err := backup.WriteDocument(dir, doc)
	if err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	defer archive.Remove()
	keyFingerprint, err := backup.KeyFingerprint(keyPath)
	if err != nil {
		t.Fatalf("KeyFingerprint: %v", err)
	}
	const dataBucket = "data"
	const escrowBucket = "escrow"
	snapshotKey := "dev/test.snapshot.json.gz"
	manifestKey := "dev/test.manifest.json"
	dataManifest := backup.Manifest{
		FormatVersion: backup.FormatVersion,
		SchemaVersion: backup.Schema,
		AppVersion:    "test",
		CreatedAt:     time.Unix(1, 0).UTC(),
		StoreID:       doc.Meta.StoreID,
		ObjectKey:     snapshotKey,
		Size:          archive.Size,
		SHA256:        archive.SHA256,
		Compression:   backup.Compression,
		KeySHA256:     keyFingerprint,
	}
	dataManifestRaw, _ := json.Marshal(dataManifest)

	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("GenerateX25519Identity: %v", err)
	}
	identityPath := filepath.Join(t.TempDir(), "age.key")
	if err := os.WriteFile(identityPath, []byte(identity.String()+"\n"), 0o600); err != nil {
		t.Fatalf("write identity: %v", err)
	}
	keyset, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("read keyset: %v", err)
	}
	ageBytes, escrowFingerprint, err := keyescrow.WrapBytes(keyset, identity.Recipient().String())
	if err != nil {
		t.Fatalf("WrapBytes: %v", err)
	}
	escrowManifest := keyescrow.Manifest{
		FormatVersion: keyescrow.FormatVersion,
		AgeFormat:     keyescrow.AgeFormat,
		CreatedAt:     time.Unix(1, 0).UTC(),
		StoreID:       doc.Meta.StoreID,
		Recipient:     identity.Recipient().String(),
		ObjectKey:     keyescrow.ObjectKey("escrow", doc.Meta.StoreID),
		Size:          int64(len(ageBytes)),
		SHA256:        digest(ageBytes),
		KeySHA256:     escrowFingerprint,
	}
	escrowManifestRaw, err := escrowManifest.Bytes()
	if err != nil {
		t.Fatalf("escrow manifest: %v", err)
	}

	objects := map[string][]byte{
		dataBucket + "/" + snapshotKey:                                         mustRead(t, archive.Path),
		dataBucket + "/" + manifestKey:                                         dataManifestRaw,
		escrowBucket + "/" + keyescrow.ObjectKey("escrow", doc.Meta.StoreID):   ageBytes,
		escrowBucket + "/" + keyescrow.ManifestKey("escrow", doc.Meta.StoreID): escrowManifestRaw,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("location") != "" {
			_, _ = io.WriteString(w, `<LocationConstraint>us-east-1</LocationConstraint>`)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/")
		raw, ok := objects[key]
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		w.Header().Set("Last-Modified", "Thu, 01 Jan 2026 00:00:00 GMT")
		w.Header().Set("ETag", `"etag"`)
		_, _ = w.Write(raw)
	}))
	defer server.Close()

	endpoint := strings.TrimPrefix(server.URL, "http://")
	escrowClient, err := backup.NewS3(backup.S3Options{
		Endpoint: endpoint, Bucket: escrowBucket, Region: "us-east-1",
		AccessKey: "access", SecretKey: "secret", Secure: false, PathStyle: true, SSE: "none",
	})
	if err != nil {
		t.Fatalf("escrow client: %v", err)
	}
	keyOut := filepath.Join(t.TempDir(), "unwrapped.key")
	dest := t.TempDir()
	result, err := restore.Run(context.Background(), restore.Options{
		From:    "s3://" + dataBucket + "/" + snapshotKey,
		DataDir: dest,
		KeyEscrow: &keyescrow.FetchOptions{
			Objects:      escrowClient,
			Prefix:       "escrow",
			IdentityPath: identityPath,
			KeyOut:       keyOut,
		},
		S3: backup.S3Options{
			Endpoint: endpoint, Region: "us-east-1",
			AccessKey: "access", SecretKey: "secret", Secure: false, PathStyle: true,
		},
	})
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if result.StoreID != doc.Meta.StoreID {
		t.Fatalf("result = %+v", result)
	}
	if info, err := os.Stat(keyOut); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key-out = %v, err = %v", info, err)
	}

	restored := start(t, dest, keyOut)
	defer restored.Close()
	status, body := get(t, restored.srv.URL, "password")
	if status != http.StatusOK || !strings.Contains(string(body), "escrow-restore-value") {
		t.Fatalf("get = %d: %s", status, body)
	}

	other, _ := age.GenerateX25519Identity()
	otherPath := filepath.Join(t.TempDir(), "other.key")
	_ = os.WriteFile(otherPath, []byte(other.String()+"\n"), 0o600)
	wrongOut := filepath.Join(t.TempDir(), "wrong.key")
	if _, err := restore.Run(context.Background(), restore.Options{
		From:    "s3://" + dataBucket + "/" + snapshotKey,
		DataDir: t.TempDir(),
		KeyEscrow: &keyescrow.FetchOptions{
			Objects: escrowClient, Prefix: "escrow", IdentityPath: otherPath, KeyOut: wrongOut,
		},
		S3: backup.S3Options{
			Endpoint: endpoint, Region: "us-east-1",
			AccessKey: "access", SecretKey: "secret", Secure: false, PathStyle: true,
		},
	}); err == nil {
		t.Fatal("wrong identity must refuse restore")
	}
	if _, err := os.Stat(wrongOut); !os.IsNotExist(err) {
		t.Fatal("wrong identity must not leave a key file")
	}
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

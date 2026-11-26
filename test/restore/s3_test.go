package restore_test

import (
	"context"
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

	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/restore"
)

func TestS3RestoreDrill(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "master.key")
	source := start(t, t.TempDir(), keyPath)
	createProject(t, source.srv.URL)
	put(t, source.srv.URL, "password", "s3-secret-value")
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
	fingerprint, err := backup.KeyFingerprint(keyPath)
	if err != nil {
		t.Fatalf("KeyFingerprint: %v", err)
	}
	const bucket = "ans-backups"
	snapshotKey := "dev/test.snapshot.json.gz"
	manifestKey := "dev/test.manifest.json"
	manifest := backup.Manifest{
		FormatVersion: backup.FormatVersion,
		SchemaVersion: backup.Schema,
		AppVersion:    "test",
		CreatedAt:     time.Now().UTC(),
		StoreID:       doc.Meta.StoreID,
		ObjectKey:     snapshotKey,
		Size:          archive.Size,
		SHA256:        archive.SHA256,
		Compression:   backup.Compression,
		KeySHA256:     fingerprint,
	}
	manifestRaw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	objects := map[string][]byte{
		snapshotKey: mustRead(t, archive.Path),
		manifestKey: manifestRaw,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("location") != "" {
			_, _ = io.WriteString(w, `<LocationConstraint>us-east-1</LocationConstraint>`)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/"+bucket+"/")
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

	dest := t.TempDir()
	result, err := restore.Run(context.Background(), restore.Options{
		From:    "s3://" + bucket + "/" + snapshotKey,
		DataDir: dest,
		KeyFile: keyPath,
		S3: backup.S3Options{
			Endpoint:  strings.TrimPrefix(server.URL, "http://"),
			Region:    "us-east-1",
			AccessKey: "access",
			SecretKey: "secret",
			Secure:    false,
			PathStyle: true,
		},
	})
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if result.StoreID != doc.Meta.StoreID {
		t.Fatalf("result = %+v", result)
	}

	restored := start(t, dest, keyPath)
	defer restored.Close()
	status, body := get(t, restored.srv.URL, "password")
	if status != http.StatusOK || !strings.Contains(string(body), "s3-secret-value") {
		t.Fatalf("get after restore = %d: %s", status, body)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}

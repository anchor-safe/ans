package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type memObjects struct {
	mu        sync.Mutex
	puts      map[string][]byte
	fail      error
	list      []Object
	deletes   []string
	deleteErr error
}

func newMemObjects() *memObjects { return &memObjects{puts: map[string][]byte{}} }

func (m *memObjects) Put(_ context.Context, key string, reader io.Reader, _ int64, _ string) error {
	if m.fail != nil {
		return m.fail
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.puts[key] = raw
	return nil
}

func (m *memObjects) Get(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not implemented")
}

func (m *memObjects) List(context.Context, string) ([]Object, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := append([]Object(nil), m.list...)
	for key := range m.puts {
		out = append(out, Object{Key: key})
	}
	return out, nil
}

func (m *memObjects) Delete(_ context.Context, key string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deletes = append(m.deletes, key)
	delete(m.puts, key)
	return nil
}

func testService(t *testing.T) (*Service, *memObjects, string) {
	t.Helper()
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "master.key")
	if err := os.WriteFile(keyPath, []byte("test-keyset"), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	objects := newMemObjects()
	service := NewService(ServiceOptions{
		Enabled:    true,
		Source:     SnapshotSourceFunc(func(context.Context) (Document, uint64, error) { return validDocument(), 42, nil }),
		Objects:    objects,
		Bucket:     "ans-backups",
		Prefix:     "ans-backups",
		KeyFile:    keyPath,
		AppVersion: "test",
		SSE:        "AES256",
		Schedule:   "0 2 * * *",
		TempDir:    dir,
		Now:        func() time.Time { return time.Date(2026, 11, 27, 2, 0, 0, 0, time.UTC) },
		NewRunID:   func() string { return "run-1" },
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return service, objects, dir
}

type streamingSource struct {
	doc    Document
	called bool
}

func (s *streamingSource) Snapshot(context.Context) (Document, uint64, error) {
	s.called = true
	return Document{}, 0, errors.New("Snapshot must not be called for a streaming source")
}

func (s *streamingSource) Stream(_ context.Context, w io.Writer) (Meta, uint64, error) {
	if err := json.NewEncoder(w).Encode(s.doc); err != nil {
		return Meta{}, 0, err
	}
	return s.doc.Meta, 7, nil
}

func TestServiceStreamingSource(t *testing.T) {
	service, objects, _ := testService(t)
	source := &streamingSource{doc: validDocument()}
	service.opts.Source = source
	status, err := service.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if source.called {
		t.Fatal("Snapshot was called for a streaming source")
	}
	if !status.OK || status.ObjectKey == "" {
		t.Fatalf("status = %+v", status)
	}
	if _, ok := objects.puts[status.ObjectKey]; !ok {
		t.Fatalf("object not uploaded: %+v", objects.puts)
	}
}

func TestServiceCloseCancelsRun(t *testing.T) {
	service, _, _ := testService(t)
	service.opts.Source = SnapshotSourceFunc(func(ctx context.Context) (Document, uint64, error) {
		<-ctx.Done()
		return Document{}, 0, ctx.Err()
	})
	if err := service.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for !service.Running() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if service.Running() {
		t.Fatal("service still running after Close")
	}
}

func TestServiceRun(t *testing.T) {
	service, objects, tempDir := testService(t)
	status, err := service.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !status.OK || status.ObjectKey == "" || status.ManifestKey == "" || status.Size == 0 || status.SHA256 == "" {
		t.Fatalf("status = %+v", status)
	}
	wantObject := "ans-backups/cluster-1/2026/11/27/20261127T020000Z-run-1.snapshot.json.gz"
	if status.ObjectKey != wantObject {
		t.Fatalf("object key = %q, want %q", status.ObjectKey, wantObject)
	}
	if status.ManifestKey != "ans-backups/cluster-1/2026/11/27/20261127T020000Z-run-1.manifest.json" {
		t.Fatalf("manifest key = %q", status.ManifestKey)
	}
	if len(objects.puts) != 2 {
		t.Fatalf("puts = %d", len(objects.puts))
	}
	snapshot := objects.puts[status.ObjectKey]
	sum := sha256.Sum256(snapshot)
	if hex.EncodeToString(sum[:]) != status.SHA256 {
		t.Fatal("snapshot checksum mismatch")
	}
	var manifest Manifest
	if err := json.Unmarshal(objects.puts[status.ManifestKey], &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if manifest.AppliedIndex != 42 || manifest.SHA256 != status.SHA256 || manifest.ObjectKey != status.ObjectKey {
		t.Fatalf("manifest = %+v", manifest)
	}
	if got := service.Status(); got.Last == nil || !got.Last.OK || got.Running {
		t.Fatalf("status = %+v", got)
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatalf("read temp dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "master.key" {
		t.Fatalf("archive was not removed: %v", entries)
	}
}

func TestServiceSingleFlight(t *testing.T) {
	service, _, _ := testService(t)
	release := make(chan struct{})
	started := make(chan struct{})
	service.opts.Source = SnapshotSourceFunc(func(context.Context) (Document, uint64, error) {
		close(started)
		<-release
		return validDocument(), 1, nil
	})
	done := make(chan error, 1)
	go func() {
		_, err := service.Run(context.Background())
		done <- err
	}()
	<-started
	if _, err := service.Run(context.Background()); !errors.Is(err, ErrBusy) {
		t.Fatalf("second run error = %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("first run: %v", err)
	}
}

func TestServiceUploadFailure(t *testing.T) {
	service, objects, _ := testService(t)
	objects.fail = errors.New("s3 down")
	if _, err := service.Run(context.Background()); err == nil {
		t.Fatal("expected upload failure")
	}
	status := service.Status()
	if status.Last == nil || status.Last.OK || status.Last.Error == "" || status.Running {
		t.Fatalf("status = %+v", status)
	}
}

func TestServiceDisabled(t *testing.T) {
	service := NewService(ServiceOptions{})
	if _, err := service.Run(context.Background()); !errors.Is(err, ErrDisabled) {
		t.Fatalf("run error = %v", err)
	}
	if _, err := service.List(context.Background()); !errors.Is(err, ErrDisabled) {
		t.Fatalf("list error = %v", err)
	}
}

func TestServiceManifestRecordsKeyIDs(t *testing.T) {
	service, objects, _ := testService(t)
	service.opts.KeyIDs = []uint32{11, 22}
	status, err := service.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(objects.puts[status.ManifestKey], &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if len(manifest.KeyIDs) != 2 || manifest.KeyIDs[0] != 11 || manifest.KeyIDs[1] != 22 {
		t.Fatalf("key ids = %v", manifest.KeyIDs)
	}
}

func TestServiceRetentionFailureKeepsBackupOK(t *testing.T) {
	service, objects, _ := testService(t)
	service.opts.Retention = RetentionPolicy{MaxSnapshots: 1, MinSnapshots: 1}
	oldSnapshot, oldManifest := pairKeys("ans-backups", "cluster-1", time.Date(2026, 11, 27, 1, 0, 0, 0, time.UTC), "old")
	objects.list = []Object{{Key: oldSnapshot}, {Key: oldManifest}}
	objects.deleteErr = errors.New("delete denied")
	status, err := service.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !status.OK || status.Pruned != 0 || !strings.Contains(status.RetentionError, "delete denied") {
		t.Fatalf("status = %+v", status)
	}
}

func TestServiceRequiresKey(t *testing.T) {
	service, _, _ := testService(t)
	service.opts.KeyFile = filepath.Join(t.TempDir(), "missing")
	if _, err := service.Run(context.Background()); err == nil {
		t.Fatal("expected a missing key error")
	}
}

func TestServiceList(t *testing.T) {
	service, objects, _ := testService(t)
	objects.mu.Lock()
	objects.list = []Object{{Key: "a", Size: 1}}
	objects.mu.Unlock()
	list, err := service.List(context.Background())
	if err != nil || len(list) != 1 || list[0].Key != "a" {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
}

func TestServiceStatusCopy(t *testing.T) {
	service, _, _ := testService(t)
	if _, err := service.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	first := service.Status()
	first.Last.OK = false
	second := service.Status()
	if second.Last == nil || !second.Last.OK {
		t.Fatal("Status must return a copy")
	}
}

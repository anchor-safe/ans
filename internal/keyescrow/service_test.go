package keyescrow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/backup"
)

type memObjects struct {
	mu       sync.Mutex
	puts     map[string][]byte
	putCalls int
	fail     error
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
	m.putCalls++
	return nil
}

func (m *memObjects) Get(_ context.Context, key string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, ok := m.puts[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(raw)), nil
}

func (m *memObjects) List(context.Context, string) ([]backup.Object, error) {
	return nil, nil
}

func testEscrowService(t *testing.T) (*Service, *memObjects, string, string) {
	t.Helper()
	identity, identityPath := testIdentity(t)
	keyPath := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(keyPath, []byte("keyset-one"), 0o600); err != nil {
		t.Fatalf("write keyset: %v", err)
	}
	objects := newMemObjects()
	service := NewService(ServiceOptions{
		Enabled:   true,
		Objects:   objects,
		KeyFile:   keyPath,
		Recipient: identity.Recipient().String(),
		Prefix:    "escrow",
		StoreID: func(context.Context) (string, error) {
			return "store-1", nil
		},
		Now:    func() time.Time { return time.Unix(10, 0).UTC() },
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return service, objects, identityPath, keyPath
}

type blockingObjects struct {
	*memObjects
	once sync.Once
	done chan struct{}
}

func (b *blockingObjects) Put(ctx context.Context, _ string, _ io.Reader, _ int64, _ string) error {
	b.once.Do(func() { close(b.done) })
	<-ctx.Done()
	return ctx.Err()
}

func TestServiceCloseCancelsRun(t *testing.T) {
	service, objects, _, _ := testEscrowService(t)
	service.opts.Objects = &blockingObjects{memObjects: objects, done: make(chan struct{})}
	if err := service.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-service.opts.Objects.(*blockingObjects).done:
	case <-time.After(time.Second):
		t.Fatal("escrow did not reach Put")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := service.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if service.Status().Running {
		t.Fatal("service still running after Close")
	}
}

func TestServiceRunAndSkip(t *testing.T) {
	service, objects, identityPath, keyPath := testEscrowService(t)
	status, err := service.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !status.OK || status.Skipped || status.ObjectKey != "escrow/store-1/master.key.age" || status.Size == 0 {
		t.Fatalf("status = %+v", status)
	}
	if len(objects.puts) != 2 {
		t.Fatalf("puts = %d", len(objects.puts))
	}
	ciphertext := objects.puts[status.ObjectKey]
	plain, err := UnwrapBytes(ciphertext, identityPath, status.KeySHA256)
	if err != nil {
		t.Fatalf("UnwrapBytes: %v", err)
	}
	if string(plain) != "keyset-one" {
		t.Fatalf("keyset = %q", plain)
	}
	var manifest Manifest
	if err := json.Unmarshal(objects.puts[ManifestKey("escrow", "store-1")], &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if manifest.KeySHA256 != status.KeySHA256 || manifest.SHA256 != status.SHA256 {
		t.Fatalf("manifest = %+v", manifest)
	}

	before := objects.putCalls
	status, err = service.Run(context.Background())
	if err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if !status.Skipped || !status.OK {
		t.Fatalf("second status = %+v", status)
	}
	if objects.putCalls != before {
		t.Fatal("unchanged keyset uploaded again")
	}

	if err := os.WriteFile(keyPath, []byte("keyset-two"), 0o600); err != nil {
		t.Fatalf("rewrite keyset: %v", err)
	}
	status, err = service.Run(context.Background())
	if err != nil {
		t.Fatalf("changed Run: %v", err)
	}
	if status.Skipped || !status.OK || objects.putCalls != before+2 {
		t.Fatalf("changed status = %+v, put calls = %d", status, objects.putCalls)
	}
}

func TestServiceFailureAndMissingStore(t *testing.T) {
	service, objects, _, _ := testEscrowService(t)
	objects.fail = errors.New("s3 down")
	if _, err := service.Run(context.Background()); err == nil {
		t.Fatal("expected upload failure")
	}
	status := service.Status()
	if status.Last == nil || status.Last.OK || status.Last.Error == "" || status.Running {
		t.Fatalf("status = %+v", status)
	}

	service, _, _, _ = testEscrowService(t)
	service.opts.StoreID = func(context.Context) (string, error) { return "", errors.New("not ready") }
	if _, err := service.Run(context.Background()); err == nil {
		t.Fatal("expected store id failure")
	}
}

func TestServiceDisabled(t *testing.T) {
	service := NewService(ServiceOptions{})
	if _, err := service.Run(context.Background()); err == nil {
		t.Fatal("disabled service must refuse Run")
	}
	if err := service.Start(context.Background()); err == nil {
		t.Fatal("disabled service must refuse Start")
	}
}

func TestServiceStatusCopy(t *testing.T) {
	service, _, _, _ := testEscrowService(t)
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

package anchorage

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	backupstore "github.com/anchor-safe/ans/internal/backup"
)

type fakeObjectStore struct {
	objects map[string][]byte
	fail    bool
}

func (f *fakeObjectStore) Put(_ context.Context, key string, reader io.Reader, _ int64, _ string) error {
	if f.fail {
		return errors.New("s3 unavailable")
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	if f.objects == nil {
		f.objects = map[string][]byte{}
	}
	f.objects[key] = raw
	return nil
}

func (f *fakeObjectStore) Get(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeObjectStore) List(context.Context, string) ([]backupstore.Object, error) {
	return nil, nil
}

type failingSink struct{}

func (failingSink) Save(context.Context, []byte) error { return errors.New("backup down") }

func TestS3BackupWritesLatestAndVersioned(t *testing.T) {
	store := &fakeObjectStore{}
	sink := NewS3Backup(store, "ans-anchorage")
	sink.now = func() time.Time { return time.Unix(1700000000, 0).UTC() }
	if err := sink.Save(context.Background(), []byte("ciphertext")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if string(store.objects["ans-anchorage/latest.json"]) != "ciphertext" {
		t.Fatalf("latest = %s", store.objects["ans-anchorage/latest.json"])
	}
	if _, ok := store.objects["ans-anchorage/anchorage-20231114T221320Z.json"]; !ok {
		t.Fatalf("objects = %v", store.objects)
	}
}

func TestServiceBacksUpOnInitAndReplace(t *testing.T) {
	store := &fakeObjectStore{}
	sink := NewS3Backup(store, "ans-anchorage")
	service, err := New(Options{
		Store:  NewFileStore(filepath.Join(t.TempDir(), "keys", "anchorage-keyset.json")),
		KDF:    testKDF(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Backup: sink,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	status, err := service.Init(context.Background(), testPassphrase)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if status.Backup == nil || status.Backup.LastAt.IsZero() {
		t.Fatalf("backup status = %+v", status.Backup)
	}
	if _, ok := store.objects["ans-anchorage/latest.json"]; !ok {
		t.Fatal("init did not upload the envelope")
	}
	if _, err := service.CastOff(context.Background(), testPassphrase); err != nil {
		t.Fatalf("CastOff: %v", err)
	}
	if _, err := service.ReplaceKeyset(context.Background(), testKeyset(t)); err != nil {
		t.Fatalf("ReplaceKeyset: %v", err)
	}
	if _, err := service.BackupNow(context.Background()); err != nil {
		t.Fatalf("BackupNow: %v", err)
	}
	if len(store.objects) < 2 {
		t.Fatalf("objects = %d", len(store.objects))
	}
}

func TestBackupFailureDoesNotBlockState(t *testing.T) {
	service, err := New(Options{
		Store:  NewFileStore(filepath.Join(t.TempDir(), "keys", "anchorage-keyset.json")),
		KDF:    testKDF(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Backup: failingSink{},
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	status, err := service.Init(context.Background(), testPassphrase)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if status.Backup == nil || status.Backup.LastError == "" {
		t.Fatalf("backup status = %+v", status.Backup)
	}
	if !status.Initialized || status.Version != 1 {
		t.Fatalf("status = %+v", status)
	}
}

func TestValidateEnvelope(t *testing.T) {
	service := testService(t, t.TempDir(), nil, "token")
	if _, err := service.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	raw, err := service.store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if err := ValidateEnvelope(raw); err != nil {
		t.Fatalf("ValidateEnvelope: %v", err)
	}
	if err := ValidateEnvelope([]byte("not an envelope")); err == nil {
		t.Fatal("invalid envelope was accepted")
	}
}

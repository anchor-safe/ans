package bbolt

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

func TestContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T) store.Store {
		s, err := Open(t.TempDir())
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

func TestPersistenceAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	first, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	rec := model.Record{
		V:          model.RecordVersion,
		Alg:        model.AlgTinkAES256GCM,
		Revision:   2,
		Ciphertext: []byte("ciphertext"),
	}
	if err := first.PutProject(t.Context(), "payments", rec, 0, nil, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}
	id, err := first.StoreID(t.Context())
	if err != nil {
		t.Fatalf("StoreID: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	second, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer second.Close()
	gotID, err := second.StoreID(t.Context())
	if err != nil {
		t.Fatalf("StoreID after reopen: %v", err)
	}
	if gotID != id {
		t.Fatalf("store id changed across reopen: %q then %q", id, gotID)
	}
	var got model.Record
	err = second.ReadProject(t.Context(), "payments", func(reader store.ProjectReader) error {
		got, err = reader.Index()
		return err
	})
	if err != nil {
		t.Fatalf("ReadProject after reopen: %v", err)
	}
	if got.Revision != 2 || string(got.Ciphertext) != "ciphertext" {
		t.Fatalf("record mismatch: %+v", got)
	}
}

func TestSecondProcessCannotOpen(t *testing.T) {
	dir := t.TempDir()
	first, err := Open(dir)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	defer first.Close()

	_, err = OpenWithTimeout(dir, 100*time.Millisecond)
	if err == nil {
		t.Fatal("expected the second open to fail")
	}
	if !strings.Contains(err.Error(), "locked") {
		t.Fatalf("expected a lock error, got %v", err)
	}
}

func TestOpenRejectsUnwritableDirectory(t *testing.T) {
	_, err := Open("/proc/definitely-not-writable/ans")
	if err == nil {
		t.Fatal("expected an error for an unwritable directory")
	}
	if errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unexpected sentinel: %v", err)
	}
}

package bbolt

import (
	"testing"

	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

func TestReferenceStoreContract(t *testing.T) {
	storetest.RunReferences(t, func(t *testing.T) store.ReferenceStore {
		s, err := Open(t.TempDir())
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

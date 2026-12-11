package bbolt

import (
	"testing"

	"github.com/anchor-safe/ans/internal/authn"
	authnstoretest "github.com/anchor-safe/ans/internal/authn/storetest"
)

func TestUserStoreContract(t *testing.T) {
	authnstoretest.Run(t, func(t *testing.T) authn.Store {
		store, err := Open(t.TempDir())
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = store.Close() })
		return store
	})
}

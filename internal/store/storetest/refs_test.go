package storetest

import (
	"testing"

	"github.com/anchor-safe/ans/internal/store"
)

func TestMemoryReferences(t *testing.T) {
	RunReferences(t, func(*testing.T) store.ReferenceStore { return NewMemory() })
}

package raft

import (
	"testing"

	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

func TestReferenceStoreContract(t *testing.T) {
	storetest.RunReferences(t, func(t *testing.T) store.ReferenceStore {
		return NewStore(newCluster(t, 1).leader(t))
	})
}

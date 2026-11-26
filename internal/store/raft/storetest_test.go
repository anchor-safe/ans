package raft

import (
	"testing"

	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

func TestStoreContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T) store.Store {
		return NewStore(newCluster(t, 1).leader(t))
	})
}

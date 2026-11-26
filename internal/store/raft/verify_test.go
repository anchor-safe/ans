package raft

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/store"
)

func TestReadsFailWithUnavailableWithoutQuorum(t *testing.T) {
	cluster := newCluster(t, 3)
	leader := cluster.leader(t)
	storeClient := NewStore(leader)

	for _, node := range cluster.others(leader) {
		cluster.stop(t, node)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if err := storeClient.ReadProject(context.Background(), "anything", func(store.ProjectReader) error { return nil }); errors.Is(err, store.ErrUnavailable) {
			if _, err := storeClient.ListProjects(context.Background()); !errors.Is(err, store.ErrUnavailable) {
				t.Fatalf("ListProjects error = %v, want ErrUnavailable", err)
			}
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("reads never reported ErrUnavailable without quorum")
}

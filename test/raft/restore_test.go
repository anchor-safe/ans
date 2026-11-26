package raft_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
	raftstore "github.com/anchor-safe/ans/internal/store/raft"
)

func fastTimeouts() raftstore.Timeouts {
	return raftstore.Timeouts{
		Heartbeat:         100 * time.Millisecond,
		Election:          100 * time.Millisecond,
		LeaderLease:       50 * time.Millisecond,
		Commit:            10 * time.Millisecond,
		Apply:             3 * time.Second,
		SnapshotInterval:  10 * time.Second,
		SnapshotThreshold: 1 << 20,
		TrailingLogs:      1024,
	}
}

func startNode(t *testing.T, dataDir, id string) *raftstore.Node {
	t.Helper()
	_, transport := hraft.NewInmemTransport(hraft.ServerAddress(id))
	node, err := raftstore.New(raftstore.Options{
		ID:        id,
		DataDir:   dataDir,
		Transport: transport,
		Timeouts:  fastTimeouts(),
	})
	if err != nil {
		t.Fatalf("New node: %v", err)
	}
	return node
}

func waitLeader(t *testing.T, node *raftstore.Node) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if node.IsLeader() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("node did not become leader")
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(dst, 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", dst, err)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			copyTree(t, srcPath, dstPath)
			continue
		}
		raw, err := os.ReadFile(srcPath)
		if err != nil {
			t.Fatalf("read %s: %v", srcPath, err)
		}
		if err := os.WriteFile(dstPath, raw, 0o600); err != nil {
			t.Fatalf("write %s: %v", dstPath, err)
		}
	}
}

func TestRestoreNodeDataDirectory(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	live := filepath.Join(base, "live")
	backup := filepath.Join(base, "backup")
	const id = "restore-node"

	node := startNode(t, live, id)
	if _, err := node.BootstrapIfNeeded(ctx, raftstore.BootstrapOptions{Single: true}); err != nil {
		t.Fatalf("BootstrapIfNeeded: %v", err)
	}
	waitLeader(t, node)
	if err := node.InitMeta("store-restore", "cluster-restore"); err != nil {
		t.Fatalf("InitMeta: %v", err)
	}
	storeClient := raftstore.NewStore(node)
	index := model.Record{V: model.RecordVersion, Alg: model.AlgTinkAES256GCM, Revision: 1, Ciphertext: []byte("index-value")}
	secret := model.Record{V: model.RecordVersion, Alg: model.AlgTinkAES256GCM, Revision: 1, Ciphertext: []byte("secret-value")}
	secretID := "11111111111111111111111111111111"
	secondID := "22222222222222222222222222222222"
	secondSecret := model.Record{V: model.RecordVersion, Alg: model.AlgTinkAES256GCM, Revision: 1, Ciphertext: []byte("second-secret")}
	if err := storeClient.PutProject(ctx, "payments", index, 0, []store.SecretRecord{
		{ID: secretID, Record: secret},
		{ID: secondID, Record: secondSecret},
	}, nil); err != nil {
		t.Fatalf("PutProject: %v", err)
	}
	if err := storeClient.PutProject(ctx, "billing", index, 0, nil, nil); err != nil {
		t.Fatalf("PutProject billing: %v", err)
	}
	if err := storeClient.DeleteProject(ctx, "billing"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	if err := node.Shutdown(); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	copyTree(t, live, backup)
	if err := os.RemoveAll(live); err != nil {
		t.Fatalf("remove live data: %v", err)
	}
	copyTree(t, backup, live)

	restored := startNode(t, live, id)
	defer restored.Shutdown()
	bootstrapped, err := restored.BootstrapIfNeeded(ctx, raftstore.BootstrapOptions{Single: true})
	if err != nil {
		t.Fatalf("restored BootstrapIfNeeded: %v", err)
	}
	if bootstrapped {
		t.Fatal("a restored node must not bootstrap a new cluster")
	}
	waitLeader(t, restored)

	var got model.Record
	var gotSecrets map[string]model.Record
	if err := raftstore.NewStore(restored).ReadProject(ctx, "payments", func(reader store.ProjectReader) error {
		var err error
		got, err = reader.Index()
		if err != nil {
			return err
		}
		gotSecrets, err = reader.Secrets([]string{secretID, secondID})
		return err
	}); err != nil {
		t.Fatalf("ReadProject after restore: %v", err)
	}
	if string(got.Ciphertext) != "index-value" {
		t.Fatalf("index = %+v", got)
	}
	if len(gotSecrets) != 2 || string(gotSecrets[secretID].Ciphertext) != "secret-value" || string(gotSecrets[secondID].Ciphertext) != "second-secret" {
		t.Fatalf("secrets = %+v", gotSecrets)
	}
	if _, err := raftstore.NewStore(restored).StoreID(ctx); err != nil {
		t.Fatalf("StoreID after restore: %v", err)
	}
	if err := raftstore.NewStore(restored).ReadProject(ctx, "billing", func(store.ProjectReader) error { return nil }); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted project came back after restore: %v", err)
	}
}

package raft

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"path/filepath"
	"testing"
	"time"

	hraft "github.com/hashicorp/raft"
	bolt "go.etcd.io/bbolt"
)

func fastTimeouts() Timeouts {
	return Timeouts{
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

func waitLeader(t *testing.T, nodes []*Node, timeout time.Duration) *Node {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		for _, node := range nodes {
			if node.IsLeader() {
				return node
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no leader was elected")
	return nil
}

func TestSingleNodeApplyAndVerify(t *testing.T) {
	db, err := bolt.Open(filepath.Join(t.TempDir(), "store.db"), 0o600, nil)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	fsm, err := NewFSM(db)
	if err != nil {
		t.Fatalf("NewFSM: %v", err)
	}

	addr, transport := hraft.NewInmemTransport(hraft.ServerAddress("n1"))
	inmem := hraft.NewInmemStore()
	node, err := New(Options{
		ID:            "n1",
		FSM:           fsm,
		Transport:     transport,
		LogStore:      inmem,
		StableStore:   inmem,
		SnapshotStore: hraft.NewInmemSnapshotStore(),
		Timeouts:      fastTimeouts(),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = node.Shutdown() })

	if err := node.Bootstrap([]hraft.Server{{ID: "n1", Address: addr, Suffrage: hraft.Voter}}); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	waitLeader(t, []*Node{node}, 5*time.Second)
	if err := node.VerifyLeader(); err != nil {
		t.Fatalf("VerifyLeader: %v", err)
	}

	result, err := node.ApplyCommand(command{Op: opInitMeta, StoreID: "store-1", ClusterID: "cluster-1"})
	if err != nil {
		t.Fatalf("ApplyCommand: %v", err)
	}
	if result.Code != "" {
		t.Fatalf("result = %+v", result)
	}
	if node.AppliedIndex() == 0 {
		t.Fatal("applied index did not advance")
	}
	if len(node.Stats()) == 0 {
		t.Fatal("stats are empty")
	}
}

func TestStreamLayerKeepsAdvertiseName(t *testing.T) {
	layer, err := newStreamLayer("127.0.0.1:0", "localhost:8300", nil)
	if err != nil {
		t.Fatalf("newStreamLayer: %v", err)
	}
	defer layer.Close()
	if got := layer.Addr().String(); got != "localhost:8300" {
		t.Fatalf("advertise = %q, want the configured DNS name", got)
	}
}

func TestTLSStreamLayerRejectsPlaintext(t *testing.T) {
	layer, err := newStreamLayer("127.0.0.1:0", "127.0.0.1:0", testTLSConfig(t))
	if err != nil {
		t.Fatalf("newStreamLayer: %v", err)
	}
	defer layer.Close()
	addr := layer.listener.Addr().String()

	handshake := make(chan error, 1)
	go func() {
		conn, err := layer.Accept()
		if err != nil {
			handshake <- err
			return
		}
		defer conn.Close()
		handshake <- conn.(*tls.Conn).Handshake()
	}()
	client, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		t.Fatalf("TLS dial: %v", err)
	}
	_ = client.Close()
	if err := <-handshake; err != nil {
		t.Fatalf("TLS handshake failed: %v", err)
	}

	plainHandshake := make(chan error, 1)
	go func() {
		conn, err := layer.Accept()
		if err != nil {
			plainHandshake <- err
			return
		}
		defer conn.Close()
		plainHandshake <- conn.(*tls.Conn).Handshake()
	}()
	raw, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("plaintext dial: %v", err)
	}
	_, _ = raw.Write([]byte("this is not a TLS client hello\n"))
	_ = raw.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 1)
	_, _ = raw.Read(buf)
	_ = raw.Close()
	if err := <-plainHandshake; err == nil {
		t.Fatal("plaintext handshake was accepted")
	}
}

func testTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		MinVersion:   tls.VersionTLS12,
	}
}

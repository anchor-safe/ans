package anchorage

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"

	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/keyescrow"
)

const testPassphrase = "correct horse battery staple"

func testService(t *testing.T, dir string, peers []string, token string) *Service {
	t.Helper()
	return testServiceWithStore(t, NewFileStore(filepath.Join(dir, "keys", "anchorage-keyset.json")), peers, token)
}

func testServiceWithStore(t *testing.T, store Store, peers []string, token string) *Service {
	t.Helper()
	service, err := New(Options{
		Store:  store,
		KDF:    testKDF(),
		Peers:  peers,
		Token:  token,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return service
}

func TestInitCastOffAndMoor(t *testing.T) {
	service := testService(t, t.TempDir(), nil, "token")
	status, err := service.Init(context.Background(), testPassphrase)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if status.State != Moored || !status.Initialized || status.Version != 1 {
		t.Fatalf("status = %+v", status)
	}
	if _, err := service.Init(context.Background(), testPassphrase); !errors.Is(err, ErrAlreadyInitialized) {
		t.Fatalf("second init err = %v", err)
	}
	if _, err := service.CastOff(context.Background(), "wrong passphrase value"); !errors.Is(err, ErrPassphrase) {
		t.Fatalf("wrong passphrase err = %v", err)
	}
	status, err = service.CastOff(context.Background(), testPassphrase)
	if err != nil {
		t.Fatalf("CastOff: %v", err)
	}
	if status.State != Underway || status.PrimaryKeyID == 0 || len(status.KeyIDs) == 0 {
		t.Fatalf("status = %+v", status)
	}
	keyset, version, err := service.Keyset()
	if err != nil || len(keyset) == 0 || version != 1 {
		t.Fatalf("Keyset = %d, %d, %v", len(keyset), version, err)
	}
	if _, ids, err := crypto.InspectKeyset(keyset); err != nil || len(ids) != len(status.KeyIDs) {
		t.Fatalf("inspect keyset = %v, %v", ids, err)
	}
	status = service.Moor()
	if status.State != Moored || len(status.KeyIDs) != 0 {
		t.Fatalf("moored status = %+v", status)
	}
	if _, _, err := service.Keyset(); !errors.Is(err, ErrMoored) {
		t.Fatalf("keyset while moored err = %v", err)
	}
}

func TestCastOffInitCreatesKeyset(t *testing.T) {
	service := testService(t, t.TempDir(), nil, "token")
	status, err := service.CastOffInit(context.Background(), testPassphrase)
	if err != nil {
		t.Fatalf("CastOffInit: %v", err)
	}
	if status.State != Underway || !status.Initialized || status.Version != 1 || status.PrimaryKeyID == 0 {
		t.Fatalf("status = %+v", status)
	}
	second, err := service.CastOffInit(context.Background(), testPassphrase)
	if err != nil {
		t.Fatalf("second CastOffInit: %v", err)
	}
	if second.Version != 1 || second.State != Underway {
		t.Fatalf("second status = %+v", second)
	}
}

func TestReplaceKeysetKeepsPassphrase(t *testing.T) {
	service := testService(t, t.TempDir(), nil, "token")
	if _, err := service.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if _, err := service.CastOff(context.Background(), testPassphrase); err != nil {
		t.Fatalf("CastOff: %v", err)
	}
	replacement := testKeyset(t)
	status, err := service.ReplaceKeyset(context.Background(), replacement)
	if err != nil {
		t.Fatalf("ReplaceKeyset: %v", err)
	}
	if status.Version != 2 {
		t.Fatalf("version = %d", status.Version)
	}
	primary, _, err := crypto.InspectKeyset(replacement)
	if err != nil || status.PrimaryKeyID != primary {
		t.Fatalf("primary = %d, %v, want %d", status.PrimaryKeyID, err, primary)
	}
	service.Moor()
	if _, err := service.ReplaceKeyset(context.Background(), replacement); !errors.Is(err, ErrMoored) {
		t.Fatalf("replace while moored err = %v", err)
	}
	status, err = service.CastOff(context.Background(), testPassphrase)
	if err != nil {
		t.Fatalf("CastOff after replace: %v", err)
	}
	if status.Version != 2 {
		t.Fatalf("version after cast off = %d", status.Version)
	}
	got, _, err := service.Keyset()
	if err != nil {
		t.Fatalf("Keyset: %v", err)
	}
	if string(got) != string(replacement) {
		t.Fatal("cast off returned a different keyset")
	}
}

func TestLifeboatRecovery(t *testing.T) {
	dir := t.TempDir()
	service := testService(t, dir, nil, "token")
	if _, err := service.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	status, err := service.CastOff(context.Background(), testPassphrase)
	if err != nil {
		t.Fatalf("CastOff: %v", err)
	}
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("GenerateX25519Identity: %v", err)
	}
	identityPath := filepath.Join(t.TempDir(), "identity.txt")
	if err := writeFile(identityPath, identity.String()+"\n"); err != nil {
		t.Fatalf("write identity: %v", err)
	}
	ciphertext, err := service.Lifeboat(identity.Recipient().String())
	if err != nil {
		t.Fatalf("Lifeboat: %v", err)
	}
	keyset, err := keyescrow.UnwrapBytes(ciphertext, identityPath, "")
	if err != nil {
		t.Fatalf("UnwrapBytes: %v", err)
	}

	recovered := testService(t, t.TempDir(), nil, "token")
	imported, err := recovered.Import(context.Background(), "another long passphrase", keyset)
	if err != nil {
		t.Fatalf("Import: %v", err)
	}
	if imported.State != Underway || imported.Version != 1 || imported.PrimaryKeyID != status.PrimaryKeyID {
		t.Fatalf("imported = %+v, original = %+v", imported, status)
	}
	recovered.Moor()
	if _, err := recovered.CastOff(context.Background(), "another long passphrase"); err != nil {
		t.Fatalf("CastOff imported: %v", err)
	}
	if _, err := recovered.ReplaceKeyset(context.Background(), testKeyset(t)); err != nil {
		t.Fatalf("replace after import: %v", err)
	}
	if _, err := recovered.Import(context.Background(), "another long passphrase", []byte("not a keyset")); !errors.Is(err, ErrInvalidKeyset) {
		t.Fatalf("invalid import err = %v", err)
	}
}

func TestTowFromPeer(t *testing.T) {
	const token = "peer-token"
	peer := testService(t, t.TempDir(), nil, token)
	if _, err := peer.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("peer Init: %v", err)
	}
	if _, err := peer.CastOff(context.Background(), testPassphrase); err != nil {
		t.Fatalf("peer CastOff: %v", err)
	}
	peerServer, err := NewServer(peer, token, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	httpServer := httptest.NewServer(peerServer.Handler())
	defer httpServer.Close()

	client := testService(t, t.TempDir(), []string{httpServer.URL}, token)
	took, err := client.Tow(context.Background())
	if err != nil || !took {
		t.Fatalf("Tow = %v, %v", took, err)
	}
	if !client.Underway() {
		t.Fatal("client is still moored")
	}
	peerKeyset, peerVersion, err := peer.Keyset()
	if err != nil {
		t.Fatalf("peer Keyset: %v", err)
	}
	clientKeyset, clientVersion, err := client.Keyset()
	if err != nil {
		t.Fatalf("client Keyset: %v", err)
	}
	if clientVersion != peerVersion || string(clientKeyset) != string(peerKeyset) {
		t.Fatal("tow changed the keyset")
	}
	if _, err := client.ReplaceKeyset(context.Background(), testKeyset(t)); err != nil {
		t.Fatalf("replace after tow: %v", err)
	}

	moored := testService(t, t.TempDir(), nil, token)
	mooredServer, err := NewServer(moored, token, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewServer moored: %v", err)
	}
	mooredHTTP := httptest.NewServer(mooredServer.Handler())
	defer mooredHTTP.Close()
	client2 := testService(t, t.TempDir(), []string{mooredHTTP.URL}, token)
	if took, err := client2.Tow(context.Background()); took || err == nil {
		t.Fatalf("tow from moored = %v, %v", took, err)
	}
}

func TestReloadPicksUpPeerRotation(t *testing.T) {
	const token = "peer-token"
	path := filepath.Join(t.TempDir(), "keys", "anchorage-keyset.json")
	peer := testServiceWithStore(t, NewFileStore(path), nil, token)
	if _, err := peer.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if _, err := peer.CastOff(context.Background(), testPassphrase); err != nil {
		t.Fatalf("CastOff: %v", err)
	}
	server, err := NewServer(peer, token, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()

	client := testServiceWithStore(t, NewFileStore(path), []string{httpServer.URL}, token)
	if took, err := client.Tow(context.Background()); err != nil || !took {
		t.Fatalf("Tow = %v, %v", took, err)
	}
	replacement := testKeyset(t)
	if _, err := peer.ReplaceKeyset(context.Background(), replacement); err != nil {
		t.Fatalf("ReplaceKeyset: %v", err)
	}
	changed, err := client.Reload(context.Background())
	if err != nil || !changed {
		t.Fatalf("Reload = %v, %v", changed, err)
	}
	clientKeyset, version, err := client.Keyset()
	if err != nil {
		t.Fatalf("Keyset: %v", err)
	}
	if version != 2 || string(clientKeyset) != string(replacement) {
		t.Fatalf("version = %d, keyset matches = %t", version, string(clientKeyset) == string(replacement))
	}
	if changed, err := client.Reload(context.Background()); err != nil || changed {
		t.Fatalf("second Reload = %v, %v", changed, err)
	}
}

func TestNewRejectsCorruptStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys", "anchorage-keyset.json")
	if err := writeFile(path, "not json"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := New(Options{Store: NewFileStore(path), KDF: testKDF()}); err == nil {
		t.Fatal("corrupt store was accepted")
	}
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

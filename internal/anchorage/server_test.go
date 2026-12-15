package anchorage

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"

	"github.com/anchor-safe/ans/internal/keyescrow"
)

const serverToken = "anchorage-token"

func testHTTPServer(t *testing.T, dir string) (*Service, *httptest.Server) {
	t.Helper()
	service := testService(t, dir, nil, serverToken)
	server, err := NewServer(service, serverToken, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	return service, httpServer
}

func request(t *testing.T, method, url, token string, body []byte) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, raw
}

func TestHealthAndReadinessStayOpen(t *testing.T) {
	service, server := testHTTPServer(t, t.TempDir())
	resp, body := request(t, http.MethodGet, server.URL+"/healthz", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz = %d, %s", resp.StatusCode, body)
	}
	resp, body = request(t, http.MethodGet, server.URL+"/readyz", "", nil)
	if resp.StatusCode != http.StatusServiceUnavailable || !bytes.Contains(body, []byte("anchorage_moored")) {
		t.Fatalf("readyz = %d, %s", resp.StatusCode, body)
	}
	if _, err := service.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if _, err := service.CastOff(context.Background(), testPassphrase); err != nil {
		t.Fatalf("CastOff: %v", err)
	}
	resp, body = request(t, http.MethodGet, server.URL+"/readyz", "", nil)
	if resp.StatusCode != http.StatusOK || !bytes.Contains(body, []byte("underway")) {
		t.Fatalf("readyz underway = %d, %s", resp.StatusCode, body)
	}
}

func TestBackupAPIRequiresTokenAndReportsDisabled(t *testing.T) {
	_, server := testHTTPServer(t, t.TempDir())
	resp, body := request(t, http.MethodGet, server.URL+"/v1/anchorage/backups", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth backups = %d, %s", resp.StatusCode, body)
	}
	resp, body = request(t, http.MethodGet, server.URL+"/v1/anchorage/backups", serverToken, nil)
	if resp.StatusCode != http.StatusServiceUnavailable || !bytes.Contains(body, []byte("backup_disabled")) {
		t.Fatalf("disabled backups = %d, %s", resp.StatusCode, body)
	}
}

func TestBackupAPIStatusAndList(t *testing.T) {
	store := &fakeObjectStore{}
	service, err := New(Options{
		Store:  NewFileStore(filepath.Join(t.TempDir(), "keys", "anchorage-keyset.json")),
		KDF:    testKDF(),
		Token:  serverToken,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Backup: NewS3Backup(store, "ans-anchorage"),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := service.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	server, err := NewServer(service, serverToken, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)

	resp, body := request(t, http.MethodGet, httpServer.URL+"/v1/anchorage/status", serverToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, %s", resp.StatusCode, body)
	}
	var status Status
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.Backup == nil || status.Backup.LastAt.IsZero() {
		t.Fatalf("backup status = %+v", status.Backup)
	}

	resp, body = request(t, http.MethodGet, httpServer.URL+"/v1/anchorage/backups", serverToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("backups = %d, %s", resp.StatusCode, body)
	}
	var list struct {
		Objects []BackupObject `json:"objects"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode backups: %v", err)
	}
	if len(list.Objects) != 2 || list.Objects[0].Key == "" || list.Objects[0].Size == 0 {
		t.Fatalf("objects = %+v", list.Objects)
	}
}

func TestAPIRequiresToken(t *testing.T) {
	_, server := testHTTPServer(t, t.TempDir())
	resp, body := request(t, http.MethodGet, server.URL+"/v1/anchorage/status", "", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, %s", resp.StatusCode, body)
	}
	resp, _ = request(t, http.MethodGet, server.URL+"/v1/anchorage/status", "wrong-token", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d", resp.StatusCode)
	}
}

func TestCastOffKeysetReplaceAndMoor(t *testing.T) {
	service, server := testHTTPServer(t, t.TempDir())
	if _, err := service.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}

	resp, body := request(t, http.MethodGet, server.URL+"/v1/anchorage/keyset", serverToken, nil)
	if resp.StatusCode != http.StatusConflict || !bytes.Contains(body, []byte("anchorage_moored")) {
		t.Fatalf("moored keyset = %d, %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}

	bad, _ := json.Marshal(map[string]string{"passphrase": "wrong passphrase value"})
	resp, _ = request(t, http.MethodPost, server.URL+"/v1/anchorage/cast-off", serverToken, bad)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("wrong passphrase = %d", resp.StatusCode)
	}

	good, _ := json.Marshal(map[string]string{"passphrase": testPassphrase})
	resp, body = request(t, http.MethodPost, server.URL+"/v1/anchorage/cast-off", serverToken, good)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cast off = %d, %s", resp.StatusCode, body)
	}
	var status Status
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if status.State != Underway || status.Version != 1 {
		t.Fatalf("status = %+v", status)
	}

	resp, keyset := request(t, http.MethodGet, server.URL+"/v1/anchorage/keyset", serverToken, nil)
	if resp.StatusCode != http.StatusOK || len(keyset) == 0 {
		t.Fatalf("keyset = %d, %d bytes", resp.StatusCode, len(keyset))
	}
	if got := resp.Header.Get("Content-Type"); got != "application/octet-stream" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := resp.Header.Get("X-Ans-Anchorage-Version"); got != "1" {
		t.Fatalf("version header = %q", got)
	}

	replacement := testKeyset(t)
	resp, body = request(t, http.MethodPut, server.URL+"/v1/anchorage/keyset", serverToken, replacement)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("replace = %d, %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &status); err != nil || status.Version != 2 {
		t.Fatalf("replace status = %+v, %v", status, err)
	}
	resp, body = request(t, http.MethodPost, server.URL+"/v1/anchorage/moor", serverToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("moor = %d, %s", resp.StatusCode, body)
	}
	resp, _ = request(t, http.MethodGet, server.URL+"/v1/anchorage/keyset", serverToken, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("keyset after moor = %d", resp.StatusCode)
	}
}

func TestCastOffInitEndpoint(t *testing.T) {
	service, server := testHTTPServer(t, t.TempDir())
	body, _ := json.Marshal(map[string]any{"passphrase": testPassphrase, "init": true})
	resp, raw := request(t, http.MethodPost, server.URL+"/v1/anchorage/cast-off", serverToken, body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cast off init = %d, %s", resp.StatusCode, raw)
	}
	var status Status
	if err := json.Unmarshal(raw, &status); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if status.State != Underway || status.Version != 1 || !service.Underway() {
		t.Fatalf("status = %+v", status)
	}
}

func TestLifeboatAndImport(t *testing.T) {
	service, server := testHTTPServer(t, t.TempDir())
	if _, err := service.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if _, err := service.CastOff(context.Background(), testPassphrase); err != nil {
		t.Fatalf("CastOff: %v", err)
	}
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("GenerateX25519Identity: %v", err)
	}
	resp, body := request(t, http.MethodGet, server.URL+"/v1/anchorage/lifeboat?recipient="+identity.Recipient().String(), serverToken, nil)
	if resp.StatusCode != http.StatusOK || len(body) == 0 {
		t.Fatalf("lifeboat = %d, %s", resp.StatusCode, body)
	}
	identityPath := filepath.Join(t.TempDir(), "identity.txt")
	if err := os.WriteFile(identityPath, []byte(identity.String()+"\n"), 0o600); err != nil {
		t.Fatalf("write identity: %v", err)
	}
	keyset, err := keyescrow.UnwrapBytes(body, identityPath, "")
	if err != nil {
		t.Fatalf("UnwrapBytes: %v", err)
	}

	importBody, _ := json.Marshal(map[string]any{"passphrase": "another long passphrase", "keyset": keyset})
	_, second := testHTTPServer(t, t.TempDir())
	resp, body = request(t, http.MethodPost, second.URL+"/v1/anchorage/import", serverToken, importBody)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("import = %d, %s", resp.StatusCode, body)
	}
	var status Status
	if err := json.Unmarshal(body, &status); err != nil || status.State != Underway || len(status.KeyIDs) == 0 {
		t.Fatalf("import status = %+v, %v", status, err)
	}
}

func TestTowEndpoint(t *testing.T) {
	service, server := testHTTPServer(t, t.TempDir())
	if _, err := service.Init(context.Background(), testPassphrase); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if _, err := service.CastOff(context.Background(), testPassphrase); err != nil {
		t.Fatalf("CastOff: %v", err)
	}
	resp, body := request(t, http.MethodPost, server.URL+"/v1/anchorage/tow", serverToken, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tow = %d, %s", resp.StatusCode, body)
	}
	var towed towResponse
	if err := json.Unmarshal(body, &towed); err != nil {
		t.Fatalf("decode tow: %v", err)
	}
	if towed.Version != 1 || len(towed.Keyset) == 0 || len(towed.KEK) != kdfKeyLength {
		t.Fatalf("towed = %+v", towed)
	}

	_, moored := testHTTPServer(t, t.TempDir())
	resp, _ = request(t, http.MethodPost, moored.URL+"/v1/anchorage/tow", serverToken, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("moored tow = %d", resp.StatusCode)
	}
}

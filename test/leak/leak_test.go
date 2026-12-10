package leak_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

// TestMarkerNeverReachesDiskLogsOrAudit proves AC-002: the plaintext marker must
// never appear in the data directory, the server logs or the audit stream.
func TestMarkerNeverReachesDiskLogsOrAudit(t *testing.T) {
	dataDir := t.TempDir()
	keyPath := filepath.Join(t.TempDir(), "keys", "master.key")
	const marker = "MARKER-9f3c2a-do-not-leak-4b1d"
	const token = "leak-test-token-0123456789"

	st, err := bbolt.Open(dataDir)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	keys, err := crypto.LoadOrCreate(keyPath)
	if err != nil {
		t.Fatalf("load key: %v", err)
	}

	var auditBuf, logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	server, err := api.New(api.Options{
		Store:  st,
		Keys:   keys,
		Audit:  audit.New(&auditBuf),
		Token:  token,
		Logger: logger,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	defer hs.Close()

	create, err := http.NewRequest(http.MethodPost, hs.URL+"/v1/projects",
		strings.NewReader(`{"name":"payments"}`))
	if err != nil {
		t.Fatalf("build project: %v", err)
	}
	create.Header.Set("Authorization", "Bearer "+token)
	create.Header.Set("Content-Type", "application/json")
	created, err := hs.Client().Do(create)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	_ = created.Body.Close()
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create project status = %d", created.StatusCode)
	}

	envReq, _ := http.NewRequest(http.MethodPost, hs.URL+"/v1/projects/payments/envs", strings.NewReader(`{"name":"dev"}`))
	envReq.Header.Set("Authorization", "Bearer "+token)
	envResp, err := hs.Client().Do(envReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = envResp.Body.Close()
	if envResp.StatusCode != http.StatusCreated {
		t.Fatalf("create env status = %d", envResp.StatusCode)
	}

	put, err := http.NewRequest(http.MethodPut, hs.URL+"/v1/projects/payments/envs/dev/secrets/main/fields/db-password",
		strings.NewReader(`{"value":"`+marker+`"}`))
	if err != nil {
		t.Fatalf("build PUT: %v", err)
	}
	put.Header.Set("Authorization", "Bearer "+token)
	put.Header.Set("Content-Type", "application/json")
	resp, err := hs.Client().Do(put)
	if err != nil {
		t.Fatalf("PUT: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT status = %d", resp.StatusCode)
	}

	get, err := http.NewRequest(http.MethodGet, hs.URL+"/v1/projects/payments/envs/dev/secrets/main/fields/db-password", nil)
	if err != nil {
		t.Fatalf("build GET: %v", err)
	}
	get.Header.Set("Authorization", "Bearer "+token)
	resp, err = hs.Client().Do(get)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read GET: %v", err)
	}
	var got struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if got.Value != marker {
		t.Fatalf("stored value did not round-trip: %q", got.Value)
	}

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		t.Fatalf("read data dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("data directory is empty")
	}
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(dataDir, entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		if bytes.Contains(content, []byte(marker)) {
			t.Fatalf("plaintext marker found in data file %s", entry.Name())
		}
	}

	if strings.Contains(auditBuf.String(), marker) {
		t.Fatal("plaintext marker found in the audit stream")
	}
	if strings.Contains(logBuf.String(), marker) {
		t.Fatal("plaintext marker found in the server logs")
	}
}

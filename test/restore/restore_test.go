package restore_test

import (
	"encoding/json"
	"io"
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

const token = "restore-test-token-0123456789"

type harness struct {
	srv   *httptest.Server
	store *bbolt.Store
}

func (h *harness) Close() {
	h.srv.Close()
	_ = h.store.Close()
}

func start(t *testing.T, dataDir, keyPath string) *harness {
	t.Helper()
	st, err := bbolt.Open(dataDir)
	if err != nil {
		t.Fatalf("open store %s: %v", dataDir, err)
	}
	keys, err := crypto.LoadOrCreate(keyPath)
	if err != nil {
		t.Fatalf("load key %s: %v", keyPath, err)
	}
	server, err := api.New(api.Options{
		Store: st,
		Keys:  keys,
		Audit: audit.New(io.Discard),
		Token: token,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	return &harness{srv: httptest.NewServer(server), store: st}
}

func createProject(t *testing.T, base string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, base+"/v1/projects", strings.NewReader(`{"name":"payments"}`))
	if err != nil {
		t.Fatalf("build project: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("create project status = %d: %s", resp.StatusCode, raw)
	}
	envReq, err := http.NewRequest(http.MethodPost, base+"/v1/projects/payments/envs", strings.NewReader(`{"name":"dev"}`))
	if err != nil {
		t.Fatalf("build env: %v", err)
	}
	envReq.Header.Set("Authorization", "Bearer "+token)
	envReq.Header.Set("Content-Type", "application/json")
	envResp, err := http.DefaultClient.Do(envReq)
	if err != nil {
		t.Fatalf("create env: %v", err)
	}
	defer envResp.Body.Close()
	if envResp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(envResp.Body)
		t.Fatalf("create env status = %d: %s", envResp.StatusCode, raw)
	}
}

func put(t *testing.T, base, field, value string) {
	t.Helper()
	body := `{"value":` + quote(value) + `}`
	req, err := http.NewRequest(http.MethodPut, base+"/v1/projects/payments/envs/dev/secrets/main/fields/"+field, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build PUT: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("PUT status = %d: %s", resp.StatusCode, raw)
	}
}

func get(t *testing.T, base, field string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, base+"/v1/projects/payments/envs/dev/secrets/main/fields/"+field, nil)
	if err != nil {
		t.Fatalf("build GET: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read GET: %v", err)
	}
	return resp.StatusCode, raw
}

func quote(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		copyFile(t, filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name()))
	}
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(dst), err)
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	if err := os.WriteFile(dst, raw, 0o600); err != nil {
		t.Fatalf("write %s: %v", dst, err)
	}
}

func createEnv(t *testing.T, base, env string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, base+"/v1/projects/payments/envs", strings.NewReader(`{"name":"`+env+`"}`))
	if err != nil {
		t.Fatalf("build env: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("create env: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("create env status = %d: %s", resp.StatusCode, raw)
	}
}

func putEnv(t *testing.T, base, env, field, value string) {
	t.Helper()
	body := `{"value":` + quote(value) + `}`
	req, err := http.NewRequest(http.MethodPut, base+"/v1/projects/payments/envs/"+env+"/secrets/main/fields/"+field, strings.NewReader(body))
	if err != nil {
		t.Fatalf("build PUT: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("PUT status = %d: %s", resp.StatusCode, raw)
	}
}

func getEnv(t *testing.T, base, env, field string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, base+"/v1/projects/payments/envs/"+env+"/secrets/main/fields/"+field, nil)
	if err != nil {
		t.Fatalf("build GET: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read GET: %v", err)
	}
	return resp.StatusCode, raw
}

// TestRestoreKeepsEnvironmentsSeparate proves that a backup/restore round trip
// preserves two environments and does not mix their values.
func TestRestoreKeepsEnvironmentsSeparate(t *testing.T) {
	srcData := t.TempDir()
	srcKey := filepath.Join(t.TempDir(), "master.key")

	source := start(t, srcData, srcKey)
	createProject(t, source.srv.URL)
	createEnv(t, source.srv.URL, "prod")
	putEnv(t, source.srv.URL, "dev", "shared", "dev-value")
	putEnv(t, source.srv.URL, "prod", "shared", "prod-value")
	source.Close()

	dstData := t.TempDir()
	dstKey := filepath.Join(t.TempDir(), "master.key")
	copyTree(t, srcData, dstData)
	copyFile(t, srcKey, dstKey)

	restored := start(t, dstData, dstKey)
	defer restored.Close()
	for env, want := range map[string]string{"dev": "dev-value", "prod": "prod-value"} {
		status, body := getEnv(t, restored.srv.URL, env, "shared")
		if status != http.StatusOK {
			t.Fatalf("GET %s after restore = %d: %s", env, status, body)
		}
		var got struct {
			Value string `json:"value"`
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatalf("decode %s: %v", env, err)
		}
		if got.Value != want {
			t.Fatalf("%s value = %q, want %q", env, got.Value, want)
		}
	}
}

// TestRestoreDrill proves the documented backup/restore path end to end: with
// both the data file and the key file restored, values are readable; with the
// data file alone and a fresh key, reads fail closed.
func TestRestoreDrill(t *testing.T) {
	srcData := t.TempDir()
	srcKey := filepath.Join(t.TempDir(), "master.key")

	source := start(t, srcData, srcKey)
	createProject(t, source.srv.URL)
	put(t, source.srv.URL, "db-password", "s3cr3t-value")
	source.Close()

	// Restore both artifacts into a fresh location.
	dstData := t.TempDir()
	dstKey := filepath.Join(t.TempDir(), "master.key")
	copyTree(t, srcData, dstData)
	copyFile(t, srcKey, dstKey)

	restored := start(t, dstData, dstKey)
	status, body := get(t, restored.srv.URL, "db-password")
	restored.Close()
	if status != http.StatusOK {
		t.Fatalf("GET after restore = %d: %s", status, body)
	}
	var got struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Value != "s3cr3t-value" {
		t.Fatalf("restored value = %q", got.Value)
	}

	// Data without its key must not reveal anything.
	orphanData := t.TempDir()
	copyTree(t, srcData, orphanData)
	orphan := start(t, orphanData, filepath.Join(t.TempDir(), "other.key"))
	status, body = get(t, orphan.srv.URL, "db-password")
	orphan.Close()
	if status != http.StatusInternalServerError {
		t.Fatalf("orphan store status = %d: %s", status, body)
	}
	if !strings.Contains(string(body), `"key_mismatch"`) {
		t.Fatalf("orphan store body = %s", body)
	}
	if strings.Contains(string(body), "s3cr3t-value") {
		t.Fatal("orphan store leaked a value")
	}
}

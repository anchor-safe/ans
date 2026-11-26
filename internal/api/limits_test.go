package api_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/model"
)

func testKeyPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "keys", "master.key")
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	return string(raw)
}

func TestValueTooLarge(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")
	body := mustJSON(t, map[string]string{"value": strings.Repeat("x", model.MaxValueBytes+1)})

	resp, raw := e.request(t, http.MethodPut, fieldPath("payments", testSecret, "db-password"), body, testToken)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
	}
	assertCode(t, raw, "payload_too_large")
}

func TestRequestBodyTooLarge(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")
	body := `{"value":"` + strings.Repeat("x", model.MaxDocumentBytes+1024) + `"}`

	resp, raw := e.request(t, http.MethodPut, fieldPath("payments", testSecret, "db-password"), body, testToken)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
	}
	assertCode(t, raw, "payload_too_large")
}

func TestDocumentTooLarge(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")
	body := mustJSON(t, map[string]string{"value": strings.Repeat("x", model.MaxValueBytes)})

	sawTooLarge := false
	accepted := 0
	for i := 0; i < 20; i++ {
		path := fieldPath("payments", testSecret, fmt.Sprintf("f%02d", i))
		resp, raw := e.request(t, http.MethodPut, path, body, testToken)
		if resp.StatusCode == http.StatusRequestEntityTooLarge {
			assertCode(t, raw, "payload_too_large")
			sawTooLarge = true
			break
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("PUT %s: %d %s", path, resp.StatusCode, raw)
		}
		accepted++
	}
	if !sawTooLarge {
		t.Fatalf("document limit was never enforced after %d fields", accepted)
	}
	if accepted == 0 {
		t.Fatal("expected at least one field to fit")
	}

	resp, raw := e.request(t, http.MethodGet, fieldPath("payments", testSecret, "f00"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("project became unreadable after a rejected write: %d %s", resp.StatusCode, raw)
	}
}

package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
)

func TestAuditAttributesAllowedRequests(t *testing.T) {
	env := newAuthEnv(t)
	const marker = "s3cr3t-audit-marker"
	resp, body := doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/projects/payments/fields/a", `{"value":"`+marker+`"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("seed: %d %s", resp.StatusCode, body)
	}
	const token = "viewer-token-0123456789"
	identity := env.identity(t, "viewer", token, false, map[string]authz.Role{"payments": authz.RoleViewer})

	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/projects/payments/fields/a", "", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reveal: %d %s", resp.StatusCode, body)
	}

	found := false
	for _, line := range bytes.Split(bytes.TrimSpace(env.audit.Bytes()), []byte("\n")) {
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid audit JSON: %v", err)
		}
		if event["op"] != "reveal" || event["caller"] != "viewer" {
			continue
		}
		if event["caller_id"] != identity.ID || event["decision"] != "allow" {
			t.Fatalf("event = %v", event)
		}
		if strings.Contains(string(line), marker) || strings.Contains(string(line), token) {
			t.Fatalf("audit event leaks secret material: %s", line)
		}
		found = true
	}
	if !found {
		t.Fatalf("no attributed reveal event: %s", env.audit.String())
	}
}

package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

func TestAtomicIdentityCreateAndRotate(t *testing.T) {
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	base := storetest.NewMemory()
	auditLog := &failingAuditStore{Memory: base}
	server, err := api.New(api.Options{
		Store:      base,
		AuditLog:   auditLog,
		Keys:       keys,
		Identities: base,
		Audit:      audit.New(&strings.Builder{}),
		Token:      testToken,
		Cluster:    stubCluster{status: api.ClusterStatus{ClusterID: "cluster-1", StoreID: "store-1"}},
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	defer hs.Close()

	resp, body := doAuthRequest(t, hs.URL, http.MethodPost, "/v1/identities", `{"name":"alice"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	var created identityResponse
	if err := json.Unmarshal(body, &created); err != nil || created.Token == "" {
		t.Fatalf("decode create: %+v, %v", created, err)
	}

	auditLog.fail.Store(true)
	resp, body = doAuthRequest(t, hs.URL, http.MethodPost, "/v1/identities", `{"name":"blocked"}`, testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("failed create: %d %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), `"token"`) {
		t.Fatalf("failed create leaked a token: %s", body)
	}
	list, err := base.ListIdentities(context.Background())
	if err != nil {
		t.Fatalf("ListIdentities: %v", err)
	}
	for _, identity := range list {
		if identity.Name == "blocked" {
			t.Fatalf("failed create persisted an identity: %+v", identity)
		}
	}

	resp, body = doAuthRequest(t, hs.URL, http.MethodPost, "/v1/identities/"+created.ID+"/rotate", `{}`, testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("failed rotate: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, hs.URL, http.MethodGet, "/v1/me", "", created.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("old token after failed rotate: %d %s", resp.StatusCode, body)
	}

	auditLog.fail.Store(false)
	resp, body = doAuthRequest(t, hs.URL, http.MethodPost, "/v1/identities/"+created.ID+"/rotate", `{}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rotate: %d %s", resp.StatusCode, body)
	}
	var rotated identityResponse
	if err := json.Unmarshal(body, &rotated); err != nil || rotated.Token == "" {
		t.Fatalf("decode rotate: %+v, %v", rotated, err)
	}
	resp, body = doAuthRequest(t, hs.URL, http.MethodGet, "/v1/me", "", created.Token)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old token after rotate: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, hs.URL, http.MethodGet, "/v1/me", "", rotated.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("new token: %d %s", resp.StatusCode, body)
	}

	page, err := base.ListAudit(context.Background(), audit.ListOptions{})
	if err != nil || len(page.Records) != 2 {
		t.Fatalf("audit = %+v, %v", page, err)
	}
	if page.Records[0].Op != "identity_rotate" || page.Records[1].Op != "identity_create" {
		t.Fatalf("audit ops = %+v", page.Records)
	}
}

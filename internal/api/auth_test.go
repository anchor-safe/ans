package api_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/authz/authztest"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type authEnv struct {
	server     *httptest.Server
	identities authz.Store
	audit      *bytes.Buffer
}

func newAuthEnv(t *testing.T) *authEnv {
	t.Helper()
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	identities := storetest.NewMemory()
	var auditBuf bytes.Buffer
	server, err := api.New(api.Options{
		Store:      identities,
		AuditLog:   identities,
		Keys:       keys,
		Identities: identities,
		Token:      testToken,
		Audit:      audit.New(&auditBuf),
		Cluster:    stubCluster{status: api.ClusterStatus{ClusterID: "cluster-1", StoreID: "store-1"}},
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	return &authEnv{server: hs, identities: identities, audit: &auditBuf}
}

func (e *authEnv) identity(t *testing.T, name, token string, admin bool, bindings map[string]authz.Role) authz.Identity {
	t.Helper()
	id, err := authz.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	identity := authz.Identity{
		ID:        id,
		Name:      name,
		Admin:     admin,
		Bindings:  bindings,
		TokenHash: authz.HashToken(token),
		CreatedAt: time.Unix(1, 0).UTC(),
	}
	if err := e.identities.PutIdentity(context.Background(), identity); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	return identity
}

func doAuthRequest(t *testing.T, base, method, path, body, token string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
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

func TestAuthenticationResolvesRootAndScoped(t *testing.T) {
	env := newAuthEnv(t)
	const aliceToken = "alice-token-0123456789"
	env.identity(t, "alice", aliceToken, false, map[string]authz.Role{"payments": authz.RoleViewer})

	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("root /me: %d %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"name":"root"`) || !strings.Contains(string(body), `"root":true`) {
		t.Fatalf("root /me body = %s", body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", aliceToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("alice /me: %d %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"name":"alice"`) || !strings.Contains(string(body), `"payments":"viewer"`) {
		t.Fatalf("alice /me body = %s", body)
	}

	for _, token := range []string{"", "unknown-token-0123456789"} {
		resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", token)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("token %q: %d %s", token, resp.StatusCode, body)
		}
		assertCode(t, body, "unauthenticated")
	}

	identity, err := env.identities.GetIdentityByHash(context.Background(), authz.HashToken(aliceToken))
	if err != nil {
		t.Fatalf("lookup identity: %v", err)
	}
	if err := env.identities.DeleteIdentity(context.Background(), identity.ID); err != nil {
		t.Fatalf("delete identity: %v", err)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", aliceToken)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token: %d %s", resp.StatusCode, body)
	}
}

type failingIdentityStore struct {
	authz.Store
	err error
}

func (f failingIdentityStore) GetIdentityByHash(context.Context, string) (authz.Identity, error) {
	return authz.Identity{}, f.err
}

func TestAuthenticationFailsClosedOnStoreError(t *testing.T) {
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	server, err := api.New(api.Options{
		Store:      storetest.NewMemory(),
		Keys:       keys,
		Identities: failingIdentityStore{Store: authztest.NewMemory(), err: errors.New("raft unavailable")},
		Token:      testToken,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	defer hs.Close()

	resp, body := doAuthRequest(t, hs.URL, http.MethodGet, "/v1/me", "", "some-scoped-token-0123456789")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	assertCode(t, body, "not_ready")
}

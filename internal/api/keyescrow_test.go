package api_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/anchor-safe/ans/internal/keyescrow"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type escrowEnv struct {
	server     *httptest.Server
	identities authz.Store
	audit      *bytes.Buffer
}

func newEscrowEnv(t *testing.T, service api.KeyEscrowService) *escrowEnv {
	t.Helper()
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	identities := authztest.NewMemory()
	var auditBuf bytes.Buffer
	server, err := api.New(api.Options{
		Store:      storetest.NewMemory(),
		Keys:       keys,
		Identities: identities,
		Token:      testToken,
		Audit:      audit.New(&auditBuf),
		Cluster:    stubCluster{status: api.ClusterStatus{ClusterID: "cluster-1", StoreID: "store-1"}},
		KeyEscrow:  service,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	return &escrowEnv{server: hs, identities: identities, audit: &auditBuf}
}

type fakeEscrow struct {
	status   keyescrow.Status
	startErr error
	started  int
}

func (f *fakeEscrow) Status() keyescrow.Status { return f.status }
func (f *fakeEscrow) Start(context.Context) error {
	if f.startErr != nil {
		return f.startErr
	}
	f.started++
	return nil
}

func TestKeyEscrowAdminAPI(t *testing.T) {
	last := &keyescrow.RunStatus{StartedAt: time.Unix(1, 0).UTC(), FinishedAt: time.Unix(2, 0).UTC(), OK: true, KeySHA256: "fp"}
	service := &fakeEscrow{status: keyescrow.Status{Enabled: true, Recipient: "age1public", Prefix: "escrow", Last: last}}
	env := newEscrowEnv(t, service)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/key-escrow/status", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: %d %s", resp.StatusCode, body)
	}
	var status keyescrow.Status
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !status.Enabled || status.Recipient != "age1public" || status.Last == nil || !status.Last.OK {
		t.Fatalf("status = %+v", status)
	}
	if strings.Contains(string(body), "AGE-SECRET-KEY") {
		t.Fatal("status leaked a private identity")
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/key-escrow/run", "", testToken)
	if resp.StatusCode != http.StatusAccepted || service.started != 1 {
		t.Fatalf("run: %d %s started=%d", resp.StatusCode, body, service.started)
	}
	if !strings.Contains(env.audit.String(), `"op":"key_escrow_run"`) {
		t.Fatalf("run not audited: %s", env.audit.String())
	}
	service.startErr = keyescrow.ErrBusy
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/key-escrow/run", "", testToken)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("busy: %d %s", resp.StatusCode, body)
	}
}

func TestKeyEscrowRequiresAdmin(t *testing.T) {
	env := newEscrowEnv(t, &fakeEscrow{status: keyescrow.Status{Enabled: true}})
	const token = "viewer-token-0123456789"
	if err := env.identities.PutIdentity(context.Background(), authz.Identity{ID: "v", Name: "viewer", TokenHash: authz.HashToken(token), CreatedAt: time.Unix(1, 0).UTC()}); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	for _, target := range []struct{ method, path string }{
		{http.MethodGet, "/v1/key-escrow/status"},
		{http.MethodPost, "/v1/key-escrow/run"},
	} {
		resp, body := doAuthRequest(t, env.server.URL, target.method, target.path, "", token)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s %s: %d %s", target.method, target.path, resp.StatusCode, body)
		}
	}
}

func TestKeyEscrowDisabled(t *testing.T) {
	env := newEscrowEnv(t, &fakeEscrow{status: keyescrow.Status{Enabled: false}, startErr: keyescrow.ErrDisabled})
	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/key-escrow/status", "", testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"enabled":false`) {
		t.Fatalf("status: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/key-escrow/run", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("run: %d %s", resp.StatusCode, body)
	}
}

func TestKeyEscrowNilService(t *testing.T) {
	env := newEscrowEnv(t, nil)
	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/key-escrow/status", "", testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"enabled":false`) {
		t.Fatalf("status: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/key-escrow/run", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("run: %d %s", resp.StatusCode, body)
	}
}

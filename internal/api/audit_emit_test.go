package api_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/keyescrow"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type failingAuditStore struct {
	*storetest.Memory
	fail atomic.Bool
}

func (s *failingAuditStore) AppendAudit(ctx context.Context, events []audit.Event, retention audit.Retention) error {
	if s.fail.Load() {
		return errors.New("audit unavailable")
	}
	return s.Memory.AppendAudit(ctx, events, retention)
}

func (s *failingAuditStore) PutIdentityWithAudit(ctx context.Context, identity authz.Identity, event audit.Event, retention audit.Retention) error {
	if s.fail.Load() {
		return errors.New("audit unavailable")
	}
	return s.Memory.PutIdentityWithAudit(ctx, identity, event, retention)
}

func TestAuditFailClosedAllowAndDeny(t *testing.T) {
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	base := storetest.NewMemory()
	auditLog := &failingAuditStore{Memory: base}
	var auditBuf bytes.Buffer
	server, err := api.New(api.Options{
		Store:        base,
		AuditLog:     auditLog,
		Keys:         keys,
		Identities:   base,
		Audit:        audit.New(&auditBuf),
		Token:        testToken,
		Cluster:      stubCluster{status: api.ClusterStatus{ClusterID: "cluster-1", StoreID: "store-1"}},
		Backup:       auditBackupStub{},
		KeyEscrow:    auditKeyEscrowStub{},
		ClusterAdmin: &stubClusterAdmin{},
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	defer hs.Close()

	resp, body := doAuthRequest(t, hs.URL, http.MethodPost, "/v1/projects", `{"name":"payments"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", resp.StatusCode, body)
	}
	if resp, body := doAuthRequest(t, hs.URL, http.MethodPost, "/v1/projects/payments/envs", `{"name":"dev"}`, testToken); resp.StatusCode != http.StatusCreated {
		t.Fatalf("create env: %d %s", resp.StatusCode, body)
	}
	page, err := base.ListAudit(context.Background(), audit.ListOptions{})
	if err != nil || len(page.Records) != 2 || page.Records[0].Op != "env_create" || page.Records[1].Op != "project_create" {
		t.Fatalf("audit after create = %+v, %v", page, err)
	}
	resp, body = doAuthRequest(t, hs.URL, http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"main"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create secret: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, hs.URL, http.MethodPut, fieldPath("payments", "main", "password"), `{"value":"secret"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put field: %d %s", resp.StatusCode, body)
	}

	const viewerToken = "viewer-token-0123456789"
	id, err := authz.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	if err := base.PutIdentity(context.Background(), authz.Identity{
		ID: id, Name: "viewer", TokenHash: authz.HashToken(viewerToken), CreatedAt: time.Unix(1, 0).UTC(),
	}); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}

	auditLog.fail.Store(true)
	resp, body = doAuthRequest(t, hs.URL, http.MethodPost, "/v1/projects", `{"name":"billing"}`, testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("failed audit create: %d %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "not_ready") {
		t.Fatalf("failed audit body = %s", body)
	}

	resp, body = doAuthRequest(t, hs.URL, http.MethodGet, "/v1/projects", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("failed audit list: %d %s", resp.StatusCode, body)
	}

	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"reveal", http.MethodGet, fieldPath("payments", "main", "password"), ""},
		{"resolve", http.MethodPost, "/v1/resolve", `{"refs":[{"project":"payments","env":"dev","secret":"main","field":"password"}]}`},
		{"delete", http.MethodDelete, fieldPath("payments", "main", "password"), ""},
	} {
		resp, body := doAuthRequest(t, hs.URL, tc.method, tc.path, tc.body, testToken)
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("%s with failed audit: %d %s", tc.name, resp.StatusCode, body)
		}
	}

	for _, tc := range []struct {
		name   string
		path   string
		body   string
		status int
	}{
		{"secret", "/v1/projects/payments/envs/dev/secrets", `{"name":"other"}`, http.StatusServiceUnavailable},
		{"identity", "/v1/identities", `{"name":"blocked"}`, http.StatusServiceUnavailable},
		{"backup", "/v1/backups/run", "", http.StatusAccepted},
		{"escrow", "/v1/key-escrow/run", "", http.StatusAccepted},
		{"cluster", "/v1/cluster/voters", `{"id":"n1","address":"n1:8300"}`, http.StatusAccepted},
	} {
		resp, body := doAuthRequest(t, hs.URL, http.MethodPost, tc.path, tc.body, testToken)
		if resp.StatusCode != tc.status {
			t.Fatalf("%s with failed audit: %d %s", tc.name, resp.StatusCode, body)
		}
	}

	resp, body = doAuthRequest(t, hs.URL, http.MethodGet, "/v1/projects/payments", "", viewerToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("denied read with failed audit: %d %s", resp.StatusCode, body)
	}
	for _, want := range []string{`"op":"project_create"`, `"op":"list_secrets"`, `"op":"reveal"`, `"op":"resolve"`, `"op":"delete"`} {
		if !strings.Contains(auditBuf.String(), want) {
			t.Fatalf("stdout audit missing %q: %s", want, auditBuf.String())
		}
	}
	page, err = base.ListAudit(context.Background(), audit.ListOptions{})
	if err != nil || len(page.Records) != 4 {
		t.Fatalf("failed appends reached the store: %+v, %v", page, err)
	}
}

type auditBackupStub struct{}

func (auditBackupStub) Status() backup.Status                         { return backup.Status{} }
func (auditBackupStub) Start(context.Context) error                   { return nil }
func (auditBackupStub) List(context.Context) ([]backup.Object, error) { return nil, nil }

type auditKeyEscrowStub struct{}

func (auditKeyEscrowStub) Status() keyescrow.Status    { return keyescrow.Status{} }
func (auditKeyEscrowStub) Start(context.Context) error { return nil }

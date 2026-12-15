package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

type fakeAnchorage struct {
	status     api.AnchorageStatus
	objects    []api.AnchorageBackupObject
	statusErr  error
	backupsErr error
}

func (f *fakeAnchorage) Status(context.Context) (api.AnchorageStatus, error) {
	if f.statusErr != nil {
		return api.AnchorageStatus{}, f.statusErr
	}
	return f.status, nil
}

func (f *fakeAnchorage) Backups(context.Context) ([]api.AnchorageBackupObject, error) {
	if f.backupsErr != nil {
		return nil, f.backupsErr
	}
	return f.objects, nil
}

func newAnchorageEnv(t *testing.T, service api.AnchorageService) *backupEnv {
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
		Anchorage:  service,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	return &backupEnv{server: hs, identities: identities, audit: &auditBuf}
}

func TestAnchorageAdminAPI(t *testing.T) {
	last := time.Unix(1700000000, 0).UTC()
	service := &fakeAnchorage{
		status: api.AnchorageStatus{
			Enabled:     true,
			State:       "underway",
			Initialized: true,
			Version:     2,
			Backup:      &api.AnchorageBackupStatus{Enabled: true, LastAt: &last},
		},
		objects: []api.AnchorageBackupObject{{Key: "ans-prod/latest.json", Size: 120, LastModified: last}},
	}
	env := newAnchorageEnv(t, service)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/anchorage/status", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: %d %s", resp.StatusCode, body)
	}
	var status api.AnchorageStatus
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !status.Enabled || status.State != "underway" || status.Version != 2 || status.Backup == nil || !status.Backup.Enabled || status.Backup.LastAt == nil {
		t.Fatalf("status = %+v", status)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/anchorage/backups", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("backups: %d %s", resp.StatusCode, body)
	}
	var list struct {
		Objects []api.AnchorageBackupObject `json:"objects"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode backups: %v", err)
	}
	if len(list.Objects) != 1 || list.Objects[0].Key != "ans-prod/latest.json" || list.Objects[0].Size != 120 {
		t.Fatalf("objects = %+v", list.Objects)
	}

	service.backupsErr = api.ErrAnchorageBackupDisabled
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/anchorage/backups", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(body), "not configured") {
		t.Fatalf("disabled backups: %d %s", resp.StatusCode, body)
	}

	service.statusErr = errors.New("anchorage down")
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/anchorage/status", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unavailable status: %d %s", resp.StatusCode, body)
	}
}

func TestAnchorageAdminAPINilAndForbidden(t *testing.T) {
	env := newAnchorageEnv(t, nil)
	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/anchorage/status", "", testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"enabled":false`) {
		t.Fatalf("nil status: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/anchorage/backups", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("nil backups: %d %s", resp.StatusCode, body)
	}

	const viewerToken = "viewer-token-0123456789"
	if err := env.identities.PutIdentity(context.Background(), authz.Identity{
		ID:        "viewer-id",
		Name:      "viewer",
		TokenHash: authz.HashToken(viewerToken),
		CreatedAt: time.Unix(1, 0).UTC(),
	}); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	for _, path := range []string{"/v1/anchorage/status", "/v1/anchorage/backups"} {
		resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, path, "", viewerToken)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s: %d %s", path, resp.StatusCode, body)
		}
	}
}

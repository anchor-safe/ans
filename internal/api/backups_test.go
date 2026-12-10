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
	"github.com/anchor-safe/ans/internal/backup"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type backupEnv struct {
	server     *httptest.Server
	identities authz.Store
	audit      *bytes.Buffer
}

func newBackupEnv(t *testing.T, service api.BackupService) *backupEnv {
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
		Backup:     service,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	return &backupEnv{server: hs, identities: identities, audit: &auditBuf}
}

type fakeBackup struct {
	status   backup.Status
	objects  []backup.Object
	listErr  error
	startErr error
	started  int
}

func (f *fakeBackup) Status() backup.Status { return f.status }
func (f *fakeBackup) Start(context.Context) error {
	if f.startErr != nil {
		return f.startErr
	}
	f.started++
	return nil
}
func (f *fakeBackup) List(context.Context) ([]backup.Object, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.objects, nil
}

func TestBackupAdminAPI(t *testing.T) {
	last := &backup.RunStatus{StartedAt: time.Unix(1, 0).UTC(), FinishedAt: time.Unix(2, 0).UTC(), OK: true, ObjectKey: "key", Pruned: 2}
	service := &fakeBackup{
		status: backup.Status{
			Enabled: true, Bucket: "ans-backups", Prefix: "dev", Schedule: "0 2 * * *", Last: last,
			Retention: backup.RetentionStatus{MaxSnapshots: 30, MaxAge: "2160h0m0s", MinSnapshots: 2, Enabled: true},
		},
		objects: []backup.Object{{Key: "dev/a.snapshot.json.gz", Size: 10, LastModified: time.Unix(3, 0).UTC()}},
	}
	env := newBackupEnv(t, service)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/backups/status", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status: %d %s", resp.StatusCode, body)
	}
	var status backup.Status
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if !status.Enabled || status.Bucket != "ans-backups" || status.Last == nil || !status.Last.OK {
		t.Fatalf("status = %+v", status)
	}
	if !status.Retention.Enabled || status.Retention.MaxSnapshots != 30 || status.Retention.MinSnapshots != 2 || status.Last.Pruned != 2 {
		t.Fatalf("retention status = %+v", status)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/backups", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: %d %s", resp.StatusCode, body)
	}
	var list struct {
		Objects []struct {
			Key  string `json:"key"`
			Size int64  `json:"size"`
		} `json:"objects"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Objects) != 1 || list.Objects[0].Key != "dev/a.snapshot.json.gz" || list.Objects[0].Size != 10 {
		t.Fatalf("objects = %+v", list.Objects)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/backups/run", "", testToken)
	if resp.StatusCode != http.StatusAccepted || service.started != 1 {
		t.Fatalf("run: %d %s started=%d", resp.StatusCode, body, service.started)
	}
	if !strings.Contains(env.audit.String(), `"op":"backup_run"`) {
		t.Fatalf("backup run not audited: %s", env.audit.String())
	}

	service.startErr = backup.ErrBusy
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/backups/run", "", testToken)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("busy: %d %s", resp.StatusCode, body)
	}
}

func TestBackupAPIRequiresAdmin(t *testing.T) {
	env := newBackupEnv(t, &fakeBackup{status: backup.Status{Enabled: true}})
	const token = "viewer-token-0123456789"
	if err := env.identities.PutIdentity(context.Background(), authz.Identity{
		ID:        "viewer-id",
		Name:      "viewer",
		TokenHash: authz.HashToken(token),
		CreatedAt: time.Unix(1, 0).UTC(),
	}); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	for _, request := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/v1/backups/status"},
		{http.MethodGet, "/v1/backups"},
		{http.MethodPost, "/v1/backups/run"},
	} {
		resp, body := doAuthRequest(t, env.server.URL, request.method, request.path, "", token)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s %s: %d %s", request.method, request.path, resp.StatusCode, body)
		}
	}
}

func TestBackupAPIDisabled(t *testing.T) {
	env := newBackupEnv(t, &fakeBackup{
		status:   backup.Status{Enabled: false},
		listErr:  backup.ErrDisabled,
		startErr: backup.ErrDisabled,
	})
	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/backups/status", "", testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"enabled":false`) {
		t.Fatalf("status: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/backups", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("list: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/backups/run", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("run: %d %s", resp.StatusCode, body)
	}
}

func TestBackupAPINilService(t *testing.T) {
	env := newBackupEnv(t, nil)
	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/backups/status", "", testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"enabled":false`) {
		t.Fatalf("status: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/backups/run", "", testToken)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("run: %d %s", resp.StatusCode, body)
	}
}

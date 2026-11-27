package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/authz/authztest"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/raft"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type stubClusterAdmin struct {
	mu          sync.Mutex
	calls       []string
	addErr      error
	removeErr   error
	transferErr error
	waitErr     error
	applied     uint64
}

func (s *stubClusterAdmin) record(call string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call)
}

func (s *stubClusterAdmin) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

func (s *stubClusterAdmin) AddVoter(_ context.Context, id, address string, _ time.Duration) error {
	s.record("add:" + id + ":" + address)
	return s.addErr
}

func (s *stubClusterAdmin) RemoveVoter(_ context.Context, id string, dead bool, _ time.Duration) error {
	if dead {
		s.record("remove:" + id + ":dead")
	} else {
		s.record("remove:" + id + ":alive")
	}
	return s.removeErr
}

func (s *stubClusterAdmin) TransferLeader(_ context.Context, id string, _ time.Duration) error {
	s.record("transfer:" + id)
	return s.transferErr
}

func (s *stubClusterAdmin) WaitForVoter(_ context.Context, apiURL, _ string, id string, _ uint64, _ time.Duration) error {
	s.record("wait:" + id + ":" + apiURL)
	return s.waitErr
}

func (s *stubClusterAdmin) AppliedIndex() uint64 { return s.applied }

type clusterEnv struct {
	server     *httptest.Server
	identities authz.Store
	audit      *bytes.Buffer
}

func newClusterEnv(t *testing.T, leader api.LeaderResolver, admin api.ClusterAdmin) *clusterEnv {
	t.Helper()
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	identities := authztest.NewMemory()
	var auditBuf bytes.Buffer
	server, err := api.New(api.Options{
		Store:        storetest.NewMemory(),
		Keys:         keys,
		Identities:   identities,
		Token:        testToken,
		Audit:        audit.New(&auditBuf),
		Leader:       leader,
		Cluster:      stubCluster{status: api.ClusterStatus{ClusterID: "cluster-1", StoreID: "store-1"}},
		ClusterAdmin: admin,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	return &clusterEnv{server: hs, identities: identities, audit: &auditBuf}
}

func (e *clusterEnv) identity(t *testing.T, name, token string, admin bool) {
	t.Helper()
	id, err := authz.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	identity := authz.Identity{
		ID:        id,
		Name:      name,
		Admin:     admin,
		TokenHash: authz.HashToken(token),
		CreatedAt: time.Unix(1, 0).UTC(),
	}
	if err := e.identities.PutIdentity(context.Background(), identity); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
}

func TestClusterMembershipRoleMatrix(t *testing.T) {
	admin := &stubClusterAdmin{}
	env := newClusterEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, admin)
	const viewerToken = "viewer-token-0123456789"
	const editorToken = "editor-token-0123456789"
	const adminToken = "admin-token-0123456789"
	env.identity(t, "viewer", viewerToken, false)
	env.identity(t, "editor", editorToken, false)
	env.identity(t, "admin", adminToken, true)

	add := struct{ method, path, body string }{http.MethodPost, "/v1/cluster/voters", `{"id":"n3","address":"n3:8300","api_url":"http://n3:8080"}`}
	remove := struct{ method, path, body string }{http.MethodPost, "/v1/cluster/voters/n3/remove", `{"dead":true}`}
	transfer := struct{ method, path, body string }{http.MethodPost, "/v1/cluster/leader-transfer", `{"id":"n2"}`}
	for _, tc := range []struct{ method, path, body string }{add, remove, transfer} {
		for _, role := range []struct {
			name  string
			token string
			want  int
		}{
			{"viewer", viewerToken, http.StatusForbidden},
			{"editor", editorToken, http.StatusForbidden},
			{"admin", adminToken, http.StatusOK},
			{"root", testToken, http.StatusOK},
		} {
			resp, body := doAuthRequest(t, env.server.URL, tc.method, tc.path, tc.body, role.token)
			if resp.StatusCode != role.want {
				t.Fatalf("%s %s as %s: status = %d, want %d, body = %s", tc.method, tc.path, role.name, resp.StatusCode, role.want, body)
			}
		}
	}
	if !strings.Contains(env.audit.String(), `"op":"cluster_add_voter"`) {
		t.Fatalf("audit missing add event: %s", env.audit.String())
	}
	if !strings.Contains(env.audit.String(), `"decision":"deny"`) {
		t.Fatalf("audit missing deny event: %s", env.audit.String())
	}
	calls := admin.Calls()
	want := []string{"add:n3:n3:8300", "wait:n3:http://n3:8080", "remove:n3:dead", "transfer:n2"}
	for _, expected := range want {
		count := 0
		for _, call := range calls {
			if call == expected {
				count++
			}
		}
		if count != 2 {
			t.Fatalf("call %q executed %d times, want 2 (admin + root); calls = %v", expected, count, calls)
		}
	}
}

func TestClusterAddVoterCatchUp(t *testing.T) {
	admin := &stubClusterAdmin{applied: 42}
	env := newClusterEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, admin)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/cluster/voters", `{"id":"n3","address":"n3:8300"}`, testToken)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("add without api_url: status = %d, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"catching_up":true`) {
		t.Fatalf("add without api_url: body = %s", body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/cluster/voters", `{"id":"n3","address":"n3:8300","api_url":"http://n3:8080"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("add with api_url: status = %d, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"catching_up":false`) {
		t.Fatalf("add with api_url: body = %s", body)
	}
	found := false
	for _, call := range admin.Calls() {
		if call == "wait:n3:http://n3:8080" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no catch-up wait: %v", admin.Calls())
	}

	admin.waitErr = errors.New("raft: voter did not catch up within 30s")
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/cluster/voters", `{"id":"n3","address":"n3:8300","api_url":"http://n3:8080"}`, testToken)
	if resp.StatusCode != http.StatusAccepted || !strings.Contains(string(body), `"catching_up":true`) {
		t.Fatalf("add with wait error: status = %d, body = %s", resp.StatusCode, body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/cluster/voters", `{"id":"n3","address":"n3:8300","api_url":"http://elsewhere:8080"}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("mismatched api_url host: status = %d, body = %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/cluster/voters", `{"id":"n3","address":"n3:8300","api_url":"file:///etc/passwd"}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("bad api_url: status = %d, body = %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/cluster/voters", `{"id":"","address":""}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty add: status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestClusterMembershipErrorMapping(t *testing.T) {
	admin := &stubClusterAdmin{}
	env := newClusterEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, admin)

	cases := []struct {
		name string
		err  error
		path string
		body string
		want int
	}{
		{"not leader", raft.ErrNotLeader, "/v1/cluster/voters", `{"id":"n3","address":"n3:8300"}`, http.StatusServiceUnavailable},
		{"voter limit", raft.ErrVoterLimit, "/v1/cluster/voters", `{"id":"n3","address":"n3:8300"}`, http.StatusConflict},
		{"unknown voter", raft.ErrVoterNotFound, "/v1/cluster/voters/n9/remove", `{"dead":true}`, http.StatusConflict},
		{"unsafe removal", raft.ErrUnsafeRemoval, "/v1/cluster/voters/n3/remove", `{"dead":true}`, http.StatusConflict},
		{"leader removal", raft.ErrLeaderRemoval, "/v1/cluster/voters/n3/remove", `{"dead":true}`, http.StatusConflict},
		{"transfer unknown", raft.ErrVoterNotFound, "/v1/cluster/leader-transfer", `{"id":"n9"}`, http.StatusConflict},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			admin.addErr, admin.removeErr, admin.transferErr = nil, nil, nil
			switch {
			case strings.Contains(tc.path, "/remove"):
				admin.removeErr = tc.err
			case strings.Contains(tc.path, "leader-transfer"):
				admin.transferErr = tc.err
			default:
				admin.addErr = tc.err
			}
			resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, tc.path, tc.body, testToken)
			if resp.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d, body = %s", resp.StatusCode, tc.want, body)
			}
			if !strings.Contains(string(body), `"error"`) {
				t.Fatalf("body = %s", body)
			}
		})
	}

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/cluster/leader-transfer", `{"id":""}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("empty transfer: status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestClusterMembershipForwardsToLeader(t *testing.T) {
	admin := &stubClusterAdmin{}
	leader := newClusterEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, admin)
	follower := newClusterEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: false, URL: leader.server.URL}}, admin)

	resp, body := doAuthRequest(t, follower.server.URL, http.MethodPost, "/v1/cluster/voters", `{"id":"n3","address":"n3:8300"}`, testToken)
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("forwarded add: status = %d, body = %s", resp.StatusCode, body)
	}
	calls := admin.Calls()
	if len(calls) != 1 || calls[0] != "add:n3:n3:8300" {
		t.Fatalf("leader calls = %v", calls)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded["added"] != true {
		t.Fatalf("body = %s", body)
	}
}

func TestClusterMembershipRequiresAuth(t *testing.T) {
	admin := &stubClusterAdmin{}
	env := newClusterEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, admin)
	req, err := http.NewRequest(http.MethodPost, env.server.URL+"/v1/cluster/voters", strings.NewReader(`{"id":"n3","address":"n3:8300"}`))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, raw)
	}
	if len(admin.Calls()) != 0 {
		t.Fatalf("unauthenticated call reached membership: %v", admin.Calls())
	}
}

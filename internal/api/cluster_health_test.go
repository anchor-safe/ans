package api_test

import (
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
	"github.com/anchor-safe/ans/internal/authz"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type stubClusterHealth struct {
	local    api.NodeHealth
	urls     map[string]string
	quorum   error
	localErr error
}

func (s stubClusterHealth) Local(context.Context) (api.NodeHealth, error) {
	return s.local, s.localErr
}

func (s stubClusterHealth) MemberURLs() map[string]string {
	out := make(map[string]string, len(s.urls))
	for id, address := range s.urls {
		out[id] = address
	}
	return out
}

func (s stubClusterHealth) ConfirmQuorum(context.Context) error { return s.quorum }

func peerNodeHandler(t *testing.T, node api.NodeHealth, ready bool, reason string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/v1/cluster/node"):
			if r.Header.Get("Authorization") != "Bearer "+testToken {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(node)
		case r.URL.Path == "/readyz":
			w.Header().Set("Content-Type", "application/json")
			if ready {
				_ = json.NewEncoder(w).Encode(map[string]string{"status": "ready"})
				return
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "not_ready", "reason": reason})
		default:
			http.NotFound(w, r)
		}
	}))
}

type healthEnv struct {
	server     *httptest.Server
	identities authz.Store
}

func newHealthEnv(t *testing.T, cluster api.ClusterStatus, health api.ClusterHealthSource) *healthEnv {
	t.Helper()
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	identities := storetest.NewMemory()
	server, err := api.New(api.Options{
		Store:         identities,
		AuditLog:      identities,
		Keys:          keys,
		Identities:    identities,
		Token:         testToken,
		Leader:        stubLeader{info: api.LeaderInfo{IsLeader: true}},
		Cluster:       stubCluster{status: cluster},
		ClusterHealth: health,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	return &healthEnv{server: hs, identities: identities}
}

func (e *healthEnv) scopedIdentity(t *testing.T, name, token string, admin bool) {
	t.Helper()
	id, err := authz.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	identity := authz.Identity{ID: id, Name: name, Admin: admin, TokenHash: authz.HashToken(token), CreatedAt: time.Unix(1, 0).UTC()}
	if err := e.identities.PutIdentity(context.Background(), identity); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
}

func TestClusterNodeContract(t *testing.T) {
	local := api.NodeHealth{ID: "node0", State: "Leader", Leader: "node0", Term: 7, LastLogIndex: 42, AppliedIndex: 42, LastContact: "1ms"}
	env := newHealthEnv(t, api.ClusterStatus{ClusterID: "cluster-1"}, stubClusterHealth{local: local})

	resp, body := doRequest(t, env.server.URL, http.MethodGet, "/v1/cluster/node", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	var got api.NodeHealth
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got != local {
		t.Fatalf("node = %+v", got)
	}
}

func TestClusterNodeRequiresAdmin(t *testing.T) {
	env := newHealthEnv(t, api.ClusterStatus{ClusterID: "cluster-1"}, stubClusterHealth{local: api.NodeHealth{ID: "node0"}})
	const token = "viewer-token-0123456789"
	env.scopedIdentity(t, "viewer", token, false)
	resp, body := doRequest(t, env.server.URL, http.MethodGet, "/v1/cluster/node", "", map[string]string{"Authorization": "Bearer " + token})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestClusterHealthAggregatesMembers(t *testing.T) {
	peer1 := peerNodeHandler(t, api.NodeHealth{ID: "node1", State: "Follower", Leader: "node0", Term: 7, LastLogIndex: 42, AppliedIndex: 40, LastContact: "12ms"}, true, "")
	defer peer1.Close()
	peer2 := peerNodeHandler(t, api.NodeHealth{ID: "node2", State: "Follower", Leader: "node0", Term: 7, LastLogIndex: 42, AppliedIndex: 42}, false, "key_mismatch")
	defer peer2.Close()

	leader := "node0"
	env := newHealthEnv(t, api.ClusterStatus{
		ClusterID: "cluster-1",
		Leader:    &leader,
		Members: []api.ClusterMember{
			{ID: "node0", Address: "node0:8300", Voter: true, Leader: true},
			{ID: "node1", Address: "node1:8300", Voter: true},
			{ID: "node2", Address: "node2:8300", Voter: true},
		},
	}, stubClusterHealth{
		local:  api.NodeHealth{ID: "node0", State: "Leader", Leader: "node0", Term: 7, LastLogIndex: 42, AppliedIndex: 42},
		urls:   map[string]string{"node1": peer1.URL + "/ans", "node2": peer2.URL},
		quorum: nil,
	})

	resp, body := doRequest(t, env.server.URL, http.MethodGet, "/v1/cluster/health", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	var got api.ClusterHealthStatus
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.Quorum || got.Voters != 3 || got.Reachable != 3 || got.Ready != 2 {
		t.Fatalf("summary = %+v", got)
	}
	if got.LeaderAppliedIndex != 42 || len(got.Members) != 3 {
		t.Fatalf("health = %+v", got)
	}
	byID := map[string]api.ClusterHealthMember{}
	for _, member := range got.Members {
		byID[member.ID] = member
	}
	if node := byID["node0"]; !node.Reachable || !node.Ready || node.Lag == nil || *node.Lag != 0 {
		t.Fatalf("node0 = %+v", node)
	}
	if node := byID["node1"]; !node.Reachable || !node.Ready || node.State != "Follower" || node.Lag == nil || *node.Lag != 2 || node.LastContact != "12ms" {
		t.Fatalf("node1 = %+v", node)
	}
	if node := byID["node2"]; !node.Reachable || node.Ready || node.ReadyReason != "key_mismatch" {
		t.Fatalf("node2 = %+v", node)
	}
}

func TestClusterHealthIsolatesFailures(t *testing.T) {
	leader := "node0"
	env := newHealthEnv(t, api.ClusterStatus{
		ClusterID: "cluster-1",
		Leader:    &leader,
		Members: []api.ClusterMember{
			{ID: "node0", Address: "node0:8300", Voter: true, Leader: true},
			{ID: "node1", Address: "node1:8300", Voter: true},
			{ID: "node2", Address: "node2:8300", Voter: true},
		},
	}, stubClusterHealth{
		local:  api.NodeHealth{ID: "node0", State: "Leader", AppliedIndex: 42},
		urls:   map[string]string{"node1": "http://127.0.0.1:1"},
		quorum: nil,
	})

	resp, body := doRequest(t, env.server.URL, http.MethodGet, "/v1/cluster/health", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	var got api.ClusterHealthStatus
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Reachable != 1 || got.Ready != 1 {
		t.Fatalf("summary = %+v", got)
	}
	for _, member := range got.Members {
		switch member.ID {
		case "node0":
			if !member.Reachable {
				t.Fatalf("leader row = %+v", member)
			}
		case "node1":
			if member.Reachable || !strings.Contains(member.Error, "unreachable") {
				t.Fatalf("node1 = %+v", member)
			}
		case "node2":
			if member.Reachable || !strings.Contains(member.Error, "api url is not configured") {
				t.Fatalf("node2 = %+v", member)
			}
		}
	}
}

func TestClusterHealthReportsLostQuorum(t *testing.T) {
	leader := "node0"
	env := newHealthEnv(t, api.ClusterStatus{
		ClusterID: "cluster-1",
		Leader:    &leader,
		Members: []api.ClusterMember{
			{ID: "node0", Address: "node0:8300", Voter: true, Leader: true},
		},
	}, stubClusterHealth{
		local:  api.NodeHealth{ID: "node0", State: "Leader", AppliedIndex: 42},
		quorum: errors.New("leadership lost"),
	})

	resp, body := doRequest(t, env.server.URL, http.MethodGet, "/v1/cluster/health", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	var got api.ClusterHealthStatus
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Quorum {
		t.Fatalf("quorum must be false: %+v", got)
	}
	if got.Voters != 1 || got.Reachable != 1 {
		t.Fatalf("summary = %+v", got)
	}
}

func TestClusterHealthRequiresAdmin(t *testing.T) {
	env := newHealthEnv(t, api.ClusterStatus{ClusterID: "cluster-1"}, stubClusterHealth{local: api.NodeHealth{ID: "node0"}})
	const token = "viewer-token-0123456789"
	env.scopedIdentity(t, "viewer", token, false)
	resp, body := doRequest(t, env.server.URL, http.MethodGet, "/v1/cluster/health", "", map[string]string{"Authorization": "Bearer " + token})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
}

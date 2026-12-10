package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/storetest"
)

type stubLeader struct {
	info api.LeaderInfo
	err  error
}

func (s stubLeader) Leader(context.Context) (api.LeaderInfo, error) { return s.info, s.err }

type stubCluster struct {
	status api.ClusterStatus
	err    error
}

func (s stubCluster) Status(context.Context) (api.ClusterStatus, error) { return s.status, s.err }

func newRoutingEnv(t *testing.T, leader api.LeaderResolver, cluster api.ClusterInfo) *httptest.Server {
	t.Helper()
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	server, err := api.New(api.Options{
		Store:   storetest.NewMemory(),
		Keys:    keys,
		Token:   testToken,
		Leader:  leader,
		Cluster: cluster,
	})
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	return hs
}

func doRequest(t *testing.T, base, method, path, body string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = stringReader(body)
	}
	req, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	for k, v := range headers {
		req.Header.Set(k, v)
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

func TestLeaderServesLocally(t *testing.T) {
	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, stubCluster{})
	resp, body := doRequest(t, srv.URL, http.MethodGet, "/v1/projects", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestFollowerForwardsToLeader(t *testing.T) {
	var gotAuth, gotForward, gotBody string
	leader := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotForward = r.Header.Get("X-Ans-Forwarded")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"from":"leader"}`)
	}))
	defer leader.Close()

	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{URL: leader.URL}}, stubCluster{})
	resp, body := doRequest(t, srv.URL, http.MethodPut, "/v1/projects/payments/envs/dev/secrets/main/fields/db-password",
		`{"value":"x"}`, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if string(body) != `{"from":"leader"}` {
		t.Fatalf("body = %s", body)
	}
	if gotAuth != "Bearer "+testToken {
		t.Fatalf("authorization = %q", gotAuth)
	}
	if gotForward != "1" {
		t.Fatalf("forward header = %q", gotForward)
	}
	if gotBody != `{"value":"x"}` {
		t.Fatalf("body forwarded = %q", gotBody)
	}
}

func TestFollowerWithoutLeaderReturnsNotReady(t *testing.T) {
	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{}}, stubCluster{})
	resp, body := doRequest(t, srv.URL, http.MethodGet, "/v1/projects", "", nil)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	assertCode(t, body, "not_ready")
}

func TestForwardingNeverLoops(t *testing.T) {
	leader := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("a forwarded request must not be forwarded again")
	}))
	defer leader.Close()

	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{URL: leader.URL}}, stubCluster{})
	resp, body := doRequest(t, srv.URL, http.MethodGet, "/v1/projects", "", map[string]string{"X-Ans-Forwarded": "1"})
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
}

func TestUnreachableLeaderReturnsNotReady(t *testing.T) {
	leader := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := leader.URL
	leader.Close()

	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{URL: url}}, stubCluster{})
	resp, body := doRequest(t, srv.URL, http.MethodGet, "/v1/projects", "", nil)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	assertCode(t, body, "not_ready")
}

func TestClusterEndpointIsServedLocally(t *testing.T) {
	leader := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the cluster endpoint must not be forwarded")
	}))
	defer leader.Close()

	leaderID := "n0"
	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{URL: leader.URL}}, stubCluster{status: api.ClusterStatus{
		ClusterID:    "cluster-1",
		StoreID:      "store-1",
		Leader:       &leaderID,
		Term:         3,
		AppliedIndex: 42,
		Members:      []api.ClusterMember{{ID: "n0", Address: "n0:8300", Voter: true, Leader: true}},
	}})
	resp, body := doRequest(t, srv.URL, http.MethodGet, "/v1/cluster", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	var status api.ClusterStatus
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if status.ClusterID != "cluster-1" || status.Leader == nil || *status.Leader != "n0" {
		t.Fatalf("status = %+v", status)
	}
}

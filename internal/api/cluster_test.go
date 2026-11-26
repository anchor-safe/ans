package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/api"
)

func stringReader(s string) *strings.Reader { return strings.NewReader(s) }

func TestClusterEndpointContract(t *testing.T) {
	leaderID := "n1"
	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, stubCluster{status: api.ClusterStatus{
		ClusterID:    "cluster-1",
		StoreID:      "store-1",
		Leader:       &leaderID,
		Term:         7,
		AppliedIndex: 99,
		Members: []api.ClusterMember{
			{ID: "n0", Address: "n0:8300", Voter: true},
			{ID: "n1", Address: "n1:8300", Voter: true, Leader: true},
		},
	}})

	resp, body := doRequest(t, srv.URL, http.MethodGet, "/v1/cluster", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	var status api.ClusterStatus
	if err := json.Unmarshal(body, &status); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if status.ClusterID != "cluster-1" || status.StoreID != "store-1" || status.Term != 7 || status.AppliedIndex != 99 {
		t.Fatalf("status = %+v", status)
	}
	if status.Leader == nil || *status.Leader != "n1" {
		t.Fatalf("leader = %v", status.Leader)
	}
	if len(status.Members) != 2 || !status.Members[1].Leader {
		t.Fatalf("members = %+v", status.Members)
	}
}

func TestClusterEndpointReportsNullLeader(t *testing.T) {
	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, stubCluster{status: api.ClusterStatus{ClusterID: "cluster-1"}})
	resp, body := doRequest(t, srv.URL, http.MethodGet, "/v1/cluster", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"leader":null`) {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(string(body), `"members":[]`) {
		t.Fatalf("members must be an empty array: %s", body)
	}
}

func TestClusterEndpointRequiresAuth(t *testing.T) {
	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, stubCluster{})
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/cluster", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestClusterEndpointUnavailable(t *testing.T) {
	srv := newRoutingEnv(t, stubLeader{info: api.LeaderInfo{IsLeader: true}}, stubCluster{err: errClusterUnavailable{}})
	resp, body := doRequest(t, srv.URL, http.MethodGet, "/v1/cluster", "", nil)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}
}

type errClusterUnavailable struct{}

func (errClusterUnavailable) Error() string { return "cluster unavailable" }

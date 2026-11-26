package api

import (
	"context"
	"net/http"
)

// ClusterMember is one Raft member.
type ClusterMember struct {
	ID      string `json:"id"`
	Address string `json:"address"`
	Voter   bool   `json:"voter"`
	Leader  bool   `json:"leader"`
}

// ClusterStatus is the secret-free cluster view returned by /v1/cluster.
type ClusterStatus struct {
	ClusterID    string          `json:"cluster_id"`
	StoreID      string          `json:"store_id"`
	Leader       *string         `json:"leader"`
	Term         uint64          `json:"term"`
	AppliedIndex uint64          `json:"applied_index"`
	Members      []ClusterMember `json:"members"`
}

// ClusterInfo provides the cluster view; the backend adapts the Raft node.
type ClusterInfo interface {
	Status(ctx context.Context) (ClusterStatus, error)
}

func (s *Server) cluster(w http.ResponseWriter, r *http.Request) {
	if s.clusterInfo == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster information is unavailable", nil)
		return
	}
	status, err := s.clusterInfo.Status(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster information is unavailable", nil)
		return
	}
	if status.Members == nil {
		status.Members = []ClusterMember{}
	}
	writeJSON(w, http.StatusOK, status)
}

package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/store/raft"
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

// ClusterAdmin is the guarded membership surface over the Raft node.
type ClusterAdmin interface {
	AddVoter(ctx context.Context, id, address string, timeout time.Duration) error
	RemoveVoter(ctx context.Context, id string, dead bool, timeout time.Duration) error
	TransferLeader(ctx context.Context, id string, timeout time.Duration) error
	WaitForVoter(ctx context.Context, apiURL, token, id string, targetIndex uint64, timeout time.Duration) error
	AppliedIndex() uint64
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

type clusterAddVoterRequest struct {
	ID      string `json:"id"`
	Address string `json:"address"`
	APIURL  string `json:"api_url"`
}

func (s *Server) clusterAddVoter(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "cluster_add_voter") {
		return
	}
	if s.clusterAdmin == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster membership is unavailable", nil)
		return
	}
	var req clusterAddVoterRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	req.Address = strings.TrimSpace(req.Address)
	req.APIURL = strings.TrimSpace(req.APIURL)
	if req.ID == "" || req.Address == "" {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "id and address are required", nil)
		return
	}
	if req.APIURL != "" {
		parsed, err := url.Parse(req.APIURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "api_url must be an http(s) URL", nil)
			return
		}
		peerHost, _, splitErr := net.SplitHostPort(req.Address)
		if splitErr != nil {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "address must be host:port", nil)
			return
		}
		if !strings.EqualFold(parsed.Hostname(), peerHost) {
			writeError(w, http.StatusBadRequest, codeInvalidArgument, "api_url host must match the voter address host", nil)
			return
		}
	}
	if err := s.clusterAdmin.AddVoter(r.Context(), req.ID, req.Address, 30*time.Second); err != nil {
		s.writeClusterError(w, err)
		return
	}
	if err := s.emitCritical(r.Context(), audit.Event{Op: "cluster_add_voter", Decision: "allow"}); err != nil {
		s.auditUnavailable(w)
		return
	}
	if req.APIURL == "" {
		writeJSON(w, http.StatusAccepted, map[string]any{"added": true, "catching_up": true})
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	err := s.clusterAdmin.WaitForVoter(r.Context(), req.APIURL, token, req.ID, s.clusterAdmin.AppliedIndex(), 30*time.Second)
	if err != nil {
		writeJSON(w, http.StatusAccepted, map[string]any{"added": true, "catching_up": true, "wait_error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": true, "catching_up": false})
}

func (s *Server) clusterRemoveVoter(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "cluster_remove_voter") {
		return
	}
	if s.clusterAdmin == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster membership is unavailable", nil)
		return
	}
	id := chi.URLParam(r, "id")
	var req struct {
		Dead bool `json:"dead"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if err := s.clusterAdmin.RemoveVoter(r.Context(), id, req.Dead, 30*time.Second); err != nil {
		s.writeClusterError(w, err)
		return
	}
	if err := s.emitCritical(r.Context(), audit.Event{Op: "cluster_remove_voter", Decision: "allow"}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": true})
}

func (s *Server) clusterTransferLeader(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "cluster_leader_transfer") {
		return
	}
	if s.clusterAdmin == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster membership is unavailable", nil)
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, err)
		return
	}
	if strings.TrimSpace(req.ID) == "" {
		writeError(w, http.StatusBadRequest, codeInvalidArgument, "id is required", nil)
		return
	}
	if err := s.clusterAdmin.TransferLeader(r.Context(), strings.TrimSpace(req.ID), 30*time.Second); err != nil {
		s.writeClusterError(w, err)
		return
	}
	if err := s.emitCritical(r.Context(), audit.Event{Op: "cluster_leader_transfer", Decision: "allow"}); err != nil {
		s.auditUnavailable(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transferred": true})
}

func (s *Server) writeClusterError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, raft.ErrNotLeader):
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster leadership is unavailable; retry", nil)
	case errors.Is(err, raft.ErrVoterLimit),
		errors.Is(err, raft.ErrVoterNotFound),
		errors.Is(err, raft.ErrUnsafeRemoval),
		errors.Is(err, raft.ErrLeaderRemoval):
		writeError(w, http.StatusConflict, codeConflict, err.Error(), nil)
	default:
		s.fail(w, err)
	}
}

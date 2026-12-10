package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	clusterProbeTimeout = 1500 * time.Millisecond
	clusterProbeBody    = 64 << 10
)

// NodeHealth is the local Raft view used by cluster health probing.
type NodeHealth struct {
	ID           string `json:"id"`
	State        string `json:"state"`
	Leader       string `json:"leader"`
	Term         uint64 `json:"term"`
	LastLogIndex uint64 `json:"last_log_index"`
	AppliedIndex uint64 `json:"applied_index"`
	LastContact  string `json:"last_contact,omitempty"`
}

// ClusterHealthSource supplies the leader-side inputs for a health probe. The
// member URL map comes from configuration, never from a request.
type ClusterHealthSource interface {
	Local(ctx context.Context) (NodeHealth, error)
	MemberURLs() map[string]string
	ConfirmQuorum(ctx context.Context) error
}

// ClusterHealthMember is one probed member. Raft fields are omitted when the
// member did not answer.
type ClusterHealthMember struct {
	ID           string `json:"id"`
	APIURL       string `json:"api_url,omitempty"`
	Reachable    bool   `json:"reachable"`
	Ready        bool   `json:"ready"`
	ReadyReason  string `json:"ready_reason,omitempty"`
	State        string `json:"state,omitempty"`
	Term         uint64 `json:"term,omitempty"`
	LastLogIndex uint64 `json:"last_log_index,omitempty"`
	AppliedIndex uint64 `json:"applied_index,omitempty"`
	Lag          *int64 `json:"lag,omitempty"`
	LastContact  string `json:"last_contact,omitempty"`
	Error        string `json:"error,omitempty"`
}

// ClusterHealthStatus is the secret-free answer to /v1/cluster/health.
type ClusterHealthStatus struct {
	CheckedAt          time.Time             `json:"checked_at"`
	ClusterID          string                `json:"cluster_id"`
	Leader             *string               `json:"leader"`
	Quorum             bool                  `json:"quorum"`
	Voters             int                   `json:"voters"`
	Reachable          int                   `json:"reachable"`
	Ready              int                   `json:"ready"`
	LeaderAppliedIndex uint64                `json:"leader_applied_index"`
	Members            []ClusterHealthMember `json:"members"`
}

// clusterProbeClient bounds peer probes and refuses redirects so a peer cannot
// steer the leader at another address.
var clusterProbeClient = &http.Client{
	Timeout: clusterProbeTimeout,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func (s *Server) clusterNode(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "cluster_node") {
		return
	}
	if s.clusterHealthSource == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "node health is unavailable", nil)
		return
	}
	local, err := s.clusterHealthSource.Local(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "node health is unavailable", nil)
		return
	}
	writeJSON(w, http.StatusOK, local)
}

func (s *Server) clusterHealth(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r, "cluster_health") {
		return
	}
	if s.clusterHealthSource == nil || s.clusterInfo == nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster health is unavailable", nil)
		return
	}
	ctx := r.Context()
	local, err := s.clusterHealthSource.Local(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster health is unavailable", nil)
		return
	}
	status, err := s.clusterInfo.Status(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, codeNotReady, "cluster health is unavailable", nil)
		return
	}
	if status.Members == nil {
		status.Members = []ClusterMember{}
	}

	out := ClusterHealthStatus{
		CheckedAt:          s.now().UTC(),
		ClusterID:          status.ClusterID,
		Leader:             status.Leader,
		Quorum:             s.clusterHealthSource.ConfirmQuorum(ctx) == nil,
		LeaderAppliedIndex: local.AppliedIndex,
	}
	urls := s.clusterHealthSource.MemberURLs()
	out.Members = make([]ClusterHealthMember, len(status.Members))

	var wg sync.WaitGroup
	for i, member := range status.Members {
		if member.Voter {
			out.Voters++
		}
		if member.ID == local.ID {
			reason := s.readinessReason(ctx)
			out.Members[i] = ClusterHealthMember{
				ID:           local.ID,
				Reachable:    true,
				Ready:        reason == "",
				ReadyReason:  reason,
				State:        local.State,
				Term:         local.Term,
				LastLogIndex: local.LastLogIndex,
				AppliedIndex: local.AppliedIndex,
				Lag:          lagOf(local.AppliedIndex, local.AppliedIndex),
				LastContact:  local.LastContact,
			}
			continue
		}
		base := strings.TrimSpace(urls[member.ID])
		if base == "" {
			out.Members[i] = ClusterHealthMember{
				ID:    member.ID,
				Error: "api url is not configured for this member",
			}
			continue
		}
		wg.Add(1)
		go func(index int, id, base string) {
			defer wg.Done()
			out.Members[index] = s.probeMember(ctx, id, base, local.AppliedIndex)
		}(i, member.ID, base)
	}
	wg.Wait()

	for _, member := range out.Members {
		if member.Reachable {
			out.Reachable++
		}
		if member.Ready {
			out.Ready++
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// probeMember reads one peer's local stats and readiness. A failed probe is a
// row error, never a failed request.
func (s *Server) probeMember(ctx context.Context, id, base string, leaderApplied uint64) ClusterHealthMember {
	row := ClusterHealthMember{ID: id, APIURL: base}
	node, err := s.fetchNodeHealth(ctx, base)
	if err != nil {
		row.Error = err.Error()
		return row
	}
	if node.ID != id {
		row.Error = "peer reported a different node id"
		return row
	}
	row.Reachable = true
	row.State = node.State
	row.Term = node.Term
	row.LastLogIndex = node.LastLogIndex
	row.AppliedIndex = node.AppliedIndex
	row.Lag = lagOf(leaderApplied, node.AppliedIndex)
	row.LastContact = node.LastContact

	ready, reason, err := s.fetchReadiness(ctx, base)
	switch {
	case err != nil:
		row.Error = "readiness probe failed: " + err.Error()
	case !ready:
		row.ReadyReason = reason
		row.Error = "node is not ready"
	default:
		row.Ready = true
	}
	return row
}

func (s *Server) fetchNodeHealth(ctx context.Context, base string) (NodeHealth, error) {
	endpoint, err := probeEndpoint(base, "/v1/cluster/node")
	if err != nil {
		return NodeHealth{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return NodeHealth{}, errors.New("cannot build the node probe")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.rootToken)
	resp, err := clusterProbeClient.Do(req)
	if err != nil {
		return NodeHealth{}, probeError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return NodeHealth{}, fmt.Errorf("node stats returned HTTP %d", resp.StatusCode)
	}
	var node NodeHealth
	if err := json.NewDecoder(io.LimitReader(resp.Body, clusterProbeBody)).Decode(&node); err != nil {
		return NodeHealth{}, errors.New("node stats response is invalid")
	}
	if node.ID == "" {
		return NodeHealth{}, errors.New("node stats response has no id")
	}
	return node, nil
}

func (s *Server) fetchReadiness(ctx context.Context, base string) (bool, string, error) {
	// /readyz stays at the root even when the API is mounted under a base path.
	endpoint, err := probeRootEndpoint(base, "/readyz")
	if err != nil {
		return false, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false, "", errors.New("cannot build the readiness probe")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := clusterProbeClient.Do(req)
	if err != nil {
		return false, "", probeError(err)
	}
	defer resp.Body.Close()
	var payload struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, clusterProbeBody)).Decode(&payload)
	if resp.StatusCode != http.StatusOK {
		if payload.Reason == "" {
			payload.Reason = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return false, payload.Reason, nil
	}
	if payload.Status != "" && payload.Status != "ready" {
		return false, payload.Reason, nil
	}
	return true, "", nil
}

// probeEndpoint accepts the configured API base (which may carry a base path)
// and joins a probe path without letting the path escape that base.
func probeEndpoint(base, path string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(base))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("api url must be an http(s) URL")
	}
	return strings.TrimSuffix(parsed.String(), "/") + path, nil
}

// probeRootEndpoint targets a path outside the API base path.
func probeRootEndpoint(base, path string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(base))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("api url must be an http(s) URL")
	}
	return parsed.Scheme + "://" + parsed.Host + path, nil
}

func probeError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return errors.New("node is unreachable")
	}
	return errors.New("node probe failed")
}

func lagOf(leaderApplied, memberApplied uint64) *int64 {
	if leaderApplied <= memberApplied {
		zero := int64(0)
		return &zero
	}
	lag := int64(leaderApplied - memberApplied)
	return &lag
}

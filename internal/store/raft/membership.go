package raft

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	hraft "github.com/hashicorp/raft"
)

var (
	// ErrNotLeader is returned for a membership change on a non-leader.
	ErrNotLeader = errors.New("raft: not the leader")
	// ErrVoterLimit is returned when the three-voter limit is reached.
	ErrVoterLimit = errors.New("raft: voter limit reached")
	// ErrVoterNotFound is returned for an unknown member.
	ErrVoterNotFound = errors.New("raft: voter not found")
	// ErrUnsafeRemoval is returned when a removal would break quorum.
	ErrUnsafeRemoval = errors.New("raft: removal would leave fewer than two voters")
	// ErrLeaderRemoval is returned when the caller tries to remove the leader.
	ErrLeaderRemoval = errors.New("raft: transfer leadership before removing the leader")
)

const maxVoters = 3

// AddVoter adds one voter after checking the leader, duplicates and the
// three-voter limit. It returns once the configuration is committed; use
// WaitForVoter for a bounded catch-up check.
func (n *Node) AddVoter(ctx context.Context, id, address string, timeout time.Duration) error {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(address) == "" {
		return errors.New("raft: voter id and address are required")
	}
	if err := n.requireLeader(); err != nil {
		return err
	}
	config, err := n.configuration()
	if err != nil {
		return err
	}
	voters := 0
	for _, server := range config.Servers {
		if server.Suffrage != hraft.Voter {
			continue
		}
		voters++
		if string(server.ID) == id {
			return fmt.Errorf("raft: voter %q already exists", id)
		}
		if string(server.Address) == address {
			return fmt.Errorf("raft: address %q already exists", address)
		}
	}
	if voters >= maxVoters {
		return ErrVoterLimit
	}
	if timeout <= 0 {
		timeout = n.applyTimeout
	}
	future := n.raft.AddVoter(hraft.ServerID(id), hraft.ServerAddress(address), 0, timeout)
	if err := future.Error(); err != nil {
		return fmt.Errorf("raft: add voter: %w", err)
	}
	return nil
}

// RemoveVoter removes a voter only when it is confirmed dead and the cluster
// keeps at least two voters. Removing the current leader is refused; transfer
// leadership first or let the caller fail closed.
func (n *Node) RemoveVoter(_ context.Context, id string, dead bool, timeout time.Duration) error {
	if strings.TrimSpace(id) == "" {
		return ErrVoterNotFound
	}
	if !dead {
		return errors.New("raft: refusing to remove a voter without dead confirmation")
	}
	if err := n.requireLeader(); err != nil {
		return err
	}
	config, err := n.configuration()
	if err != nil {
		return err
	}
	_, leaderID := n.Leader()
	voters := 0
	found := false
	for _, server := range config.Servers {
		if server.Suffrage != hraft.Voter {
			continue
		}
		voters++
		if string(server.ID) == id {
			found = true
			if id == string(leaderID) {
				return ErrLeaderRemoval
			}
		}
	}
	if !found {
		return ErrVoterNotFound
	}
	if voters <= 2 {
		return ErrUnsafeRemoval
	}
	if timeout <= 0 {
		timeout = n.applyTimeout
	}
	future := n.raft.RemoveServer(hraft.ServerID(id), 0, timeout)
	if err := future.Error(); err != nil {
		return fmt.Errorf("raft: remove voter: %w", err)
	}
	return nil
}

// TransferLeader moves leadership to a current voter.
func (n *Node) TransferLeader(ctx context.Context, id string, timeout time.Duration) error {
	if strings.TrimSpace(id) == "" {
		return ErrVoterNotFound
	}
	if err := n.requireLeader(); err != nil {
		return err
	}
	config, err := n.configuration()
	if err != nil {
		return err
	}
	var target *hraft.Server
	for _, server := range config.Servers {
		if server.Suffrage == hraft.Voter && string(server.ID) == id {
			copy := server
			target = &copy
			break
		}
	}
	if target == nil {
		return ErrVoterNotFound
	}
	if timeout <= 0 {
		timeout = n.applyTimeout
	}
	done := make(chan error, 1)
	go func() {
		done <- n.raft.LeadershipTransferToServer(target.ID, target.Address).Error()
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("raft: transfer leadership: %w", err)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return fmt.Errorf("raft: transfer leadership: timed out after %s", timeout)
	}
}

// WaitForVoter polls a member HTTP API until it reports the target applied
// index and voter membership. It is used for a bounded catch-up check; an
// empty apiURL means the caller accepts an asynchronous catch-up.
func (n *Node) WaitForVoter(ctx context.Context, apiURL, token, id string, targetIndex uint64, timeout time.Duration) error {
	if apiURL == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	client := &http.Client{Timeout: 5 * time.Second}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	endpoint := strings.TrimSuffix(apiURL, "/") + "/v1/cluster"
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err == nil {
			var status struct {
				AppliedIndex uint64 `json:"applied_index"`
				Members      []struct {
					ID    string `json:"id"`
					Voter bool   `json:"voter"`
				} `json:"members"`
			}
			decodeErr := json.NewDecoder(resp.Body).Decode(&status)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK && decodeErr == nil {
				member := false
				for _, entry := range status.Members {
					if entry.ID == id && entry.Voter {
						member = true
					}
				}
				if member && status.AppliedIndex >= targetIndex {
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("raft: voter did not catch up within %s", timeout)
		case <-ticker.C:
		}
	}
}

func (n *Node) requireLeader() error {
	if n.raft.State() != hraft.Leader {
		return ErrNotLeader
	}
	if err := n.raft.VerifyLeader().Error(); err != nil {
		return fmt.Errorf("raft: leader verification: %w", err)
	}
	return nil
}

func (n *Node) configuration() (hraft.Configuration, error) {
	future := n.raft.GetConfiguration()
	if err := future.Error(); err != nil {
		return hraft.Configuration{}, fmt.Errorf("raft: get configuration: %w", err)
	}
	return future.Configuration(), nil
}

package raft

import (
	"context"
	"errors"
	"fmt"
	"strings"

	hraft "github.com/hashicorp/raft"
)

// BootstrapPeer is one configured voter plus the API URL used to coordinate
// automatic bootstrap.
type BootstrapPeer struct {
	Server hraft.Server
	APIURL string
}

// BootstrapProbe reports whether a peer API is reachable and whether it
// already belongs to a cluster. A connection error is reported as not
// reachable, not as a fatal error.
type BootstrapProbe func(ctx context.Context, apiURL string) (reachable, hasCluster bool, err error)

// BootstrapOptions controls automatic cluster bootstrap.
type BootstrapOptions struct {
	// Enabled allows this node to take part in automatic bootstrap.
	Enabled bool
	// Single bootstraps a one-node cluster for development.
	Single bool
	// Peers is the full initial voter configuration, including this node.
	Peers []BootstrapPeer
	// Probe checks peer APIs before anyone creates a cluster.
	Probe BootstrapProbe
	// Force makes this node the candidate regardless of ID. Recovery only:
	// the all-peers-reachable check still applies.
	Force bool
}

// HasExistingState reports whether this node already has a log, term or snapshot.
func (n *Node) HasExistingState() (bool, error) {
	return hraft.HasExistingState(n.logStore, n.stableStore, n.snapshotStore)
}

// BootstrapIfNeeded bootstraps at most once. It returns true when this call
// created the cluster.
//
// When peers are configured, bootstrap is automatic: every node waits until
// all configured voters are reachable and none reports a cluster, then only the
// voter with the lowest ID creates the configuration. No per-node bootstrap
// flag is needed.
func (n *Node) BootstrapIfNeeded(ctx context.Context, opts BootstrapOptions) (bool, error) {
	existing, err := n.HasExistingState()
	if err != nil {
		return false, fmt.Errorf("check existing state: %w", err)
	}
	if existing {
		return false, nil
	}
	if opts.Single {
		server := hraft.Server{ID: hraft.ServerID(n.id), Address: n.transport.LocalAddr(), Suffrage: hraft.Voter}
		if err := n.Bootstrap([]hraft.Server{server}); err != nil {
			return false, fmt.Errorf("bootstrap single node: %w", err)
		}
		return true, nil
	}
	if !opts.Enabled {
		return false, nil
	}
	if len(opts.Peers) == 0 {
		return false, errors.New("raft: bootstrap requires at least one peer")
	}

	selfFound := false
	candidate := ""
	voters := 0
	for _, peer := range opts.Peers {
		if peer.Server.Suffrage != hraft.Voter {
			continue
		}
		voters++
		id := string(peer.Server.ID)
		if id == n.id {
			selfFound = true
		}
		if candidate == "" || id < candidate {
			candidate = id
		}
	}
	if !selfFound {
		return false, fmt.Errorf("raft: node %q is not in the peer list", n.id)
	}
	if voters == 0 {
		return false, errors.New("raft: bootstrap requires at least one voter")
	}

	reachable := 0
	for _, peer := range opts.Peers {
		if peer.Server.Suffrage != hraft.Voter {
			continue
		}
		if string(peer.Server.ID) == n.id {
			// This process is by definition up; its API may still be starting.
			reachable++
			continue
		}
		if opts.Probe == nil {
			return false, errors.New("raft: bootstrap requires a peer probe")
		}
		apiURL := strings.TrimSpace(peer.APIURL)
		if apiURL == "" {
			return false, fmt.Errorf("raft: peer %q has no API URL", peer.Server.ID)
		}
		ok, hasCluster, err := opts.Probe(ctx, apiURL)
		if err != nil {
			return false, fmt.Errorf("raft: probe peer %s: %w", peer.Server.ID, err)
		}
		if !ok {
			continue
		}
		if hasCluster {
			// Someone already owns a cluster; wait to be contacted.
			return false, nil
		}
		reachable++
	}
	if reachable < voters {
		return false, fmt.Errorf("raft: bootstrap waiting for peers: %d/%d reachable", reachable, voters)
	}
	if !opts.Force && candidate != n.id {
		return false, nil
	}

	servers := make([]hraft.Server, 0, voters)
	for _, peer := range opts.Peers {
		if peer.Server.Suffrage == hraft.Voter {
			servers = append(servers, peer.Server)
		}
	}
	if err := n.Bootstrap(servers); err != nil {
		return false, fmt.Errorf("bootstrap cluster: %w", err)
	}
	return true, nil
}

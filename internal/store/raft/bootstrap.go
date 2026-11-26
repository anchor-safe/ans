package raft

import (
	"context"
	"errors"
	"fmt"

	hraft "github.com/hashicorp/raft"
)

// BootstrapOptions controls automatic cluster bootstrap.
type BootstrapOptions struct {
	// Enabled allows this node to bootstrap. Only the first pod should set it.
	Enabled bool
	// Single bootstraps a one-node cluster for development.
	Single bool
	// Peers is the full initial configuration used when bootstrapping.
	Peers []hraft.Server
	// PeerProbe reports whether any peer already has a cluster. A true
	// answer prevents a second bootstrap.
	PeerProbe func(ctx context.Context) (bool, error)
}

// HasExistingState reports whether this node already has a log, term or snapshot.
func (n *Node) HasExistingState() (bool, error) {
	return hraft.HasExistingState(n.logStore, n.stableStore, n.snapshotStore)
}

// BootstrapIfNeeded bootstraps at most once. It returns true when this call
// created the cluster.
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
	if opts.PeerProbe != nil {
		peerHasCluster, err := opts.PeerProbe(ctx)
		if err != nil {
			return false, fmt.Errorf("probe peers: %w", err)
		}
		if peerHasCluster {
			return false, nil
		}
	}
	if len(opts.Peers) == 0 {
		return false, errors.New("raft: bootstrap requires at least one peer")
	}
	if err := n.Bootstrap(opts.Peers); err != nil {
		return false, fmt.Errorf("bootstrap cluster: %w", err)
	}
	return true, nil
}

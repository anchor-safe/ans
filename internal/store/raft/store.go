package raft

import (
	"context"
	"errors"
	"fmt"

	hraft "github.com/hashicorp/raft"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

// Store adapts a Node to the store.Store contract.
type Store struct {
	node *Node
}

// NewStore returns a Store backed by node.
func NewStore(node *Node) *Store {
	return &Store{node: node}
}

// Node returns the underlying Raft node.
func (s *Store) Node() *Node { return s.node }

// StoreID returns the replicated store identity.
func (s *Store) StoreID(context.Context) (string, error) {
	meta, err := s.node.FSM().Meta()
	if errors.Is(err, store.ErrNotFound) {
		return "", store.ErrNotInitialized
	}
	if err != nil {
		return "", err
	}
	return meta.StoreID, nil
}

// ListProjects returns summaries from the leader's FSM.
func (s *Store) ListProjects(context.Context) ([]store.ProjectMeta, error) {
	if err := s.node.VerifyLeader(); err != nil {
		return nil, mapLeadershipError(err)
	}
	return s.node.FSM().ListProjects()
}

// GetProject returns a record from the leader's FSM after a quorum check.
func (s *Store) GetProject(_ context.Context, project string) (model.Record, error) {
	if err := s.node.VerifyLeader(); err != nil {
		return model.Record{}, mapLeadershipError(err)
	}
	return s.node.FSM().GetProject(project)
}

// PutProject applies a put_project command through Raft.
func (s *Store) PutProject(_ context.Context, project string, record model.Record, ifRevision uint64) error {
	result, err := s.node.ApplyCommand(command{
		Op:         opPutProject,
		Project:    project,
		Record:     &record,
		IfRevision: ifRevision,
	})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeConflict:
		return store.ErrRevisionConflict
	default:
		return fmt.Errorf("fsm rejected command: %s", result.Message)
	}
}

// Close shuts down the node.
func (s *Store) Close() error { return s.node.Shutdown() }

func mapLeadershipError(err error) error {
	switch {
	case errors.Is(err, hraft.ErrNotLeader),
		errors.Is(err, hraft.ErrLeadershipLost),
		errors.Is(err, hraft.ErrLeadershipTransferInProgress):
		return fmt.Errorf("%w: %v", store.ErrUnavailable, err)
	default:
		return err
	}
}

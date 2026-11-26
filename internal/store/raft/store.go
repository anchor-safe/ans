package raft

import (
	"context"
	"errors"
	"fmt"

	hraft "github.com/hashicorp/raft"

	"github.com/anchor-safe/ans/internal/authz"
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

// DeleteProject applies a delete_project command through Raft.
func (s *Store) DeleteProject(_ context.Context, project string) error {
	result, err := s.node.ApplyCommand(command{Op: opDeleteProject, Project: project})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeNotFound:
		return store.ErrNotFound
	default:
		return fmt.Errorf("fsm rejected command: %s", result.Message)
	}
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

// ListIdentities reads local replicated identity state. It is intentionally not
// leader-verified: followers must authenticate a request before forwarding it.
func (s *Store) ListIdentities(context.Context) ([]authz.Identity, error) {
	return s.node.FSM().ListIdentities()
}

// GetIdentity reads local replicated identity state.
func (s *Store) GetIdentity(_ context.Context, id string) (authz.Identity, error) {
	return s.node.FSM().GetIdentity(id)
}

// GetIdentityByHash reads local replicated identity state by token hash.
func (s *Store) GetIdentityByHash(_ context.Context, hash string) (authz.Identity, error) {
	return s.node.FSM().GetIdentityByHash(hash)
}

// PutIdentity applies an identity command through Raft.
func (s *Store) PutIdentity(_ context.Context, identity authz.Identity) error {
	result, err := s.node.ApplyCommand(command{Op: opPutIdentity, Identity: &identity})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeConflict:
		return authz.ErrConflict
	default:
		return fmt.Errorf("fsm rejected identity: %s", result.Message)
	}
}

// DeleteIdentity applies a delete command through Raft.
func (s *Store) DeleteIdentity(_ context.Context, id string) error {
	result, err := s.node.ApplyCommand(command{Op: opDeleteIdentity, IdentityID: id})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeNotFound:
		return authz.ErrNotFound
	default:
		return fmt.Errorf("fsm rejected identity delete: %s", result.Message)
	}
}

var _ authz.Store = (*Store)(nil)

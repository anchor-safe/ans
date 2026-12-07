package raft

import (
	"context"
	"errors"
	"fmt"
	"time"

	hraft "github.com/hashicorp/raft"

	"github.com/anchor-safe/ans/internal/audit"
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

// ListProjects returns encrypted indexes from the leader's FSM.
func (s *Store) ListProjects(ctx context.Context) ([]store.ProjectIndex, error) {
	if err := s.node.VerifyLeader(); err != nil {
		return nil, mapLeadershipError(err)
	}
	if err := s.node.WaitLeaderApplied(ctx, 0); err != nil {
		return nil, fmt.Errorf("%w: %v", store.ErrUnavailable, err)
	}
	return s.node.FSM().ListProjects()
}

// ReadProject verifies leadership once, then reads the index and only the
// requested secrets from local FSM state.
func (s *Store) ReadProject(ctx context.Context, project string, fn func(store.ProjectReader) error) error {
	if err := s.node.VerifyLeader(); err != nil {
		return mapLeadershipError(err)
	}
	if err := s.node.WaitLeaderApplied(ctx, 0); err != nil {
		return fmt.Errorf("%w: %v", store.ErrUnavailable, err)
	}
	index, err := s.node.FSM().GetProjectIndex(project)
	if err != nil {
		return err
	}
	return fn(fsmReader{fsm: s.node.FSM(), project: project, index: index})
}

type fsmReader struct {
	fsm     *FSM
	project string
	index   model.Record
}

func (r fsmReader) Index() (model.Record, error) { return r.index, nil }

func (r fsmReader) Secret(id string) (model.Record, error) {
	return r.fsm.GetSecret(r.project, id)
}

func (r fsmReader) Secrets(ids []string) (map[string]model.Record, error) {
	return r.fsm.GetSecrets(r.project, ids)
}

// DeleteProject applies a delete_project command through Raft.
func (s *Store) DeleteProject(_ context.Context, project string) error {
	return s.deleteProject(project, nil, audit.Retention{})
}

// DeleteProjectWithAudit removes the project and appends audit events in one
// replicated command.
func (s *Store) DeleteProjectWithAudit(_ context.Context, project string, events []audit.Event, retention audit.Retention) error {
	return s.deleteProject(project, events, retention)
}

func (s *Store) deleteProject(project string, events []audit.Event, retention audit.Retention) error {
	result, err := s.node.ApplyCommand(command{
		Op:       opDeleteProject,
		Project:  project,
		Audit:    events,
		AuditMax: retention.MaxEvents,
	})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeNotFound:
		return store.ErrNotFound
	case codeAuditUnavailable:
		return store.ErrAuditUnavailable
	default:
		return fmt.Errorf("fsm rejected command: %s", result.Message)
	}
}

// PutProject applies an index CAS plus secret puts/deletes through Raft.
func (s *Store) PutProject(_ context.Context, project string, index model.Record, ifRevision uint64, puts []store.SecretRecord, deletes []string) error {
	return s.putProject(project, index, ifRevision, puts, deletes, nil, audit.Retention{})
}

// PutProjectWithAudit applies the project mutation and audit events as one
// replicated command.
func (s *Store) PutProjectWithAudit(_ context.Context, project string, index model.Record, ifRevision uint64, puts []store.SecretRecord, deletes []string, events []audit.Event, retention audit.Retention) error {
	return s.putProject(project, index, ifRevision, puts, deletes, events, retention)
}

func (s *Store) putProject(project string, index model.Record, ifRevision uint64, puts []store.SecretRecord, deletes []string, events []audit.Event, retention audit.Retention) error {
	putSecrets := make([]secretPut, 0, len(puts))
	for _, put := range puts {
		putSecrets = append(putSecrets, secretPut{ID: put.ID, Record: put.Record})
	}
	result, err := s.node.ApplyCommand(command{
		Op:            opPutProject,
		Project:       project,
		Index:         &index,
		IfRevision:    ifRevision,
		PutSecrets:    putSecrets,
		DeleteSecrets: deletes,
		Audit:         events,
		AuditMax:      retention.MaxEvents,
	})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeConflict:
		return store.ErrRevisionConflict
	case codeAuditUnavailable:
		return store.ErrAuditUnavailable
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

// PutIdentityWithAudit writes the identity and its audit event in one command.
func (s *Store) PutIdentityWithAudit(_ context.Context, identity authz.Identity, event audit.Event, retention audit.Retention) error {
	result, err := s.node.ApplyCommand(command{
		Op:       opPutIdentity,
		Identity: &identity,
		Audit:    []audit.Event{event},
		AuditMax: retention.MaxEvents,
	})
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
	return s.deleteIdentity(id, nil, audit.Retention{})
}

// DeleteIdentityWithAudit removes the identity and appends its audit event as
// one replicated command.
func (s *Store) DeleteIdentityWithAudit(_ context.Context, id string, event audit.Event, retention audit.Retention) error {
	return s.deleteIdentity(id, []audit.Event{event}, retention)
}

func (s *Store) deleteIdentity(id string, events []audit.Event, retention audit.Retention) error {
	result, err := s.node.ApplyCommand(command{
		Op:         opDeleteIdentity,
		IdentityID: id,
		Audit:      events,
		AuditMax:   retention.MaxEvents,
	})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeNotFound:
		return authz.ErrNotFound
	case codeAuditUnavailable:
		return store.ErrAuditUnavailable
	default:
		return fmt.Errorf("fsm rejected identity delete: %s", result.Message)
	}
}

// AppendAudit assigns IDs and appends value-free events through Raft.
func (s *Store) AppendAudit(_ context.Context, events []audit.Event, retention audit.Retention) error {
	if len(events) == 0 {
		return nil
	}
	result, err := s.node.ApplyCommand(command{Op: opAppendAudit, Audit: events, AuditMax: retention.MaxEvents})
	if err != nil {
		return mapLeadershipError(err)
	}
	if result.Code != "" {
		return fmt.Errorf("fsm rejected audit append: %s", result.Message)
	}
	return nil
}

// ListAudit returns a leader-consistent page of audit records.
func (s *Store) ListAudit(ctx context.Context, opts audit.ListOptions) (audit.ListResult, error) {
	if err := s.node.VerifyLeader(); err != nil {
		return audit.ListResult{}, mapLeadershipError(err)
	}
	if err := s.node.WaitLeaderApplied(ctx, 0); err != nil {
		return audit.ListResult{}, fmt.Errorf("%w: %v", store.ErrUnavailable, err)
	}
	return s.node.FSM().ListAudit(opts)
}

// PruneAudit removes events older than the configured age through Raft.
func (s *Store) PruneAudit(_ context.Context, retention audit.Retention) error {
	if retention.MaxAge <= 0 {
		return nil
	}
	before := time.Now().Add(-retention.MaxAge).UTC().Format(time.RFC3339Nano)
	result, err := s.node.ApplyCommand(command{Op: opPruneAudit, AuditBefore: before})
	if err != nil {
		return mapLeadershipError(err)
	}
	if result.Code != "" {
		return fmt.Errorf("fsm rejected audit prune: %s", result.Message)
	}
	return nil
}

var _ authz.Store = (*Store)(nil)
var _ authz.AuditedStore = (*Store)(nil)
var _ store.AuditStore = (*Store)(nil)

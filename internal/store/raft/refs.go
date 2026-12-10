package raft

import (
	"context"
	"fmt"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/refindex"
)

func (f *FSM) applyPutAppRefs(cmd command) ApplyResult {
	if cmd.AppRef == nil {
		return ApplyResult{Code: codeInvalid, Message: "app_ref is required"}
	}
	if err := f.db.Update(func(tx *bolt.Tx) error {
		return refindex.Put(tx, *cmd.AppRef)
	}); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) applyDeleteAppRefs(cmd command) ApplyResult {
	if cmd.AppKey == "" {
		return ApplyResult{Code: codeInvalid, Message: "app_key is required"}
	}
	if err := f.db.Update(func(tx *bolt.Tx) error {
		return refindex.Delete(tx, cmd.AppKey)
	}); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) AppsForField(project, env, secret, field string) ([]store.AppRef, error) {
	var out []store.AppRef
	err := f.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.AppsForField(tx, project, env, secret, field)
		return err
	})
	return out, err
}

func (f *FSM) AppsForSecret(project, env, secret string) ([]store.AppRef, error) {
	var out []store.AppRef
	err := f.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.AppsForSecret(tx, project, env, secret)
		return err
	})
	return out, err
}

func (f *FSM) AppsForEnv(project, env string) ([]store.AppRef, error) {
	var out []store.AppRef
	err := f.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.AppsForEnv(tx, project, env)
		return err
	})
	return out, err
}

func (f *FSM) AppsForProject(project string) ([]store.AppRef, error) {
	var out []store.AppRef
	err := f.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.AppsForProject(tx, project)
		return err
	})
	return out, err
}

func (f *FSM) ListAppRefs() ([]store.AppRef, error) {
	var out []store.AppRef
	err := f.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.List(tx)
		return err
	})
	return out, err
}

// UpsertAppRefs replaces one application source's references through Raft.
func (s *Store) UpsertAppRefs(_ context.Context, app store.AppRef) error {
	result, err := s.node.ApplyCommand(command{Op: opPutAppRefs, AppRef: &app})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeInvalid:
		return fmt.Errorf("%w: %s", store.ErrInvalidReference, result.Message)
	default:
		return fmt.Errorf("fsm rejected app refs: %s", result.Message)
	}
}

// DeleteAppRefs removes one application source through Raft.
func (s *Store) DeleteAppRefs(_ context.Context, appKey string) error {
	result, err := s.node.ApplyCommand(command{Op: opDeleteAppRefs, AppKey: appKey})
	if err != nil {
		return mapLeadershipError(err)
	}
	if result.Code != "" {
		return fmt.Errorf("fsm rejected app ref delete: %s", result.Message)
	}
	return nil
}

// AppsForField returns applications using one field from the leader's FSM.
func (s *Store) AppsForField(ctx context.Context, project, env, secret, field string) ([]store.AppRef, error) {
	if err := s.node.VerifyLeader(); err != nil {
		return nil, mapLeadershipError(err)
	}
	if err := s.node.WaitLeaderApplied(ctx, 0); err != nil {
		return nil, fmt.Errorf("%w: %v", store.ErrUnavailable, err)
	}
	return s.node.FSM().AppsForField(project, env, secret, field)
}

// AppsForSecret returns applications using any field of a secret.
func (s *Store) AppsForSecret(ctx context.Context, project, env, secret string) ([]store.AppRef, error) {
	if err := s.node.VerifyLeader(); err != nil {
		return nil, mapLeadershipError(err)
	}
	if err := s.node.WaitLeaderApplied(ctx, 0); err != nil {
		return nil, fmt.Errorf("%w: %v", store.ErrUnavailable, err)
	}
	return s.node.FSM().AppsForSecret(project, env, secret)
}

// AppsForEnv returns applications using any secret in an environment.
func (s *Store) AppsForEnv(ctx context.Context, project, env string) ([]store.AppRef, error) {
	if err := s.node.VerifyLeader(); err != nil {
		return nil, mapLeadershipError(err)
	}
	if err := s.node.WaitLeaderApplied(ctx, 0); err != nil {
		return nil, fmt.Errorf("%w: %v", store.ErrUnavailable, err)
	}
	return s.node.FSM().AppsForEnv(project, env)
}

// AppsForProject returns applications using any secret of a project.
func (s *Store) AppsForProject(ctx context.Context, project string) ([]store.AppRef, error) {
	if err := s.node.VerifyLeader(); err != nil {
		return nil, mapLeadershipError(err)
	}
	if err := s.node.WaitLeaderApplied(ctx, 0); err != nil {
		return nil, fmt.Errorf("%w: %v", store.ErrUnavailable, err)
	}
	return s.node.FSM().AppsForProject(project)
}

// ListAppRefs returns every indexed application source.
func (s *Store) ListAppRefs(ctx context.Context) ([]store.AppRef, error) {
	if err := s.node.VerifyLeader(); err != nil {
		return nil, mapLeadershipError(err)
	}
	if err := s.node.WaitLeaderApplied(ctx, 0); err != nil {
		return nil, fmt.Errorf("%w: %v", store.ErrUnavailable, err)
	}
	return s.node.FSM().ListAppRefs()
}

var _ store.ReferenceStore = (*Store)(nil)

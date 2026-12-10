package bbolt

import (
	"context"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/store"
	"github.com/anchor-safe/ans/internal/store/refindex"
)

// UpsertAppRefs replaces the references of one application source.
func (s *Store) UpsertAppRefs(_ context.Context, app store.AppRef) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return refindex.Put(tx, app)
	})
}

// DeleteAppRefs removes one application source.
func (s *Store) DeleteAppRefs(_ context.Context, appKey string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		return refindex.Delete(tx, appKey)
	})
}

// AppsForField returns applications using one field.
func (s *Store) AppsForField(_ context.Context, project, env, secret, field string) ([]store.AppRef, error) {
	var out []store.AppRef
	err := s.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.AppsForField(tx, project, env, secret, field)
		return err
	})
	return out, err
}

// AppsForSecret returns applications using any field of a secret.
func (s *Store) AppsForSecret(_ context.Context, project, env, secret string) ([]store.AppRef, error) {
	var out []store.AppRef
	err := s.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.AppsForSecret(tx, project, env, secret)
		return err
	})
	return out, err
}

// AppsForEnv returns applications using any secret in an environment.
func (s *Store) AppsForEnv(_ context.Context, project, env string) ([]store.AppRef, error) {
	var out []store.AppRef
	err := s.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.AppsForEnv(tx, project, env)
		return err
	})
	return out, err
}

// AppsForProject returns applications using any secret of a project.
func (s *Store) AppsForProject(_ context.Context, project string) ([]store.AppRef, error) {
	var out []store.AppRef
	err := s.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.AppsForProject(tx, project)
		return err
	})
	return out, err
}

// ListAppRefs returns every indexed application source.
func (s *Store) ListAppRefs(_ context.Context) ([]store.AppRef, error) {
	var out []store.AppRef
	err := s.db.View(func(tx *bolt.Tx) error {
		var err error
		out, err = refindex.List(tx)
		return err
	})
	return out, err
}

var _ store.ReferenceStore = (*Store)(nil)

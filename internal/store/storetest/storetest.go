// Package storetest provides a reusable contract suite for Store
// implementations plus an in-memory reference store for tests.
package storetest

import (
	"bytes"
	"context"
	"sort"
	"sync"
	"testing"

	"github.com/anchor-safe/ans/internal/model"
	"github.com/anchor-safe/ans/internal/store"
)

// Run exercises the Store contract. open must return a fresh, empty store for
// each subtest.
func Run(t *testing.T, open func(t *testing.T) store.Store) {
	t.Helper()
	ctx := context.Background()

	t.Run("store id is stable", func(t *testing.T) {
		s := open(t)
		first, err := s.StoreID(ctx)
		if err != nil {
			t.Fatalf("StoreID: %v", err)
		}
		if first == "" {
			t.Fatal("StoreID returned an empty identifier")
		}
		second, err := s.StoreID(ctx)
		if err != nil {
			t.Fatalf("StoreID: %v", err)
		}
		if first != second {
			t.Fatalf("StoreID changed: %q then %q", first, second)
		}
	})

	t.Run("empty list", func(t *testing.T) {
		s := open(t)
		list, err := s.ListProjects(ctx)
		if err != nil {
			t.Fatalf("ListProjects: %v", err)
		}
		if len(list) != 0 {
			t.Fatalf("expected no projects, got %d", len(list))
		}
	})

	t.Run("create and get", func(t *testing.T) {
		s := open(t)
		rec := record(1, "one")
		if err := s.PutProject(ctx, "alpha", rec, 0); err != nil {
			t.Fatalf("PutProject create: %v", err)
		}
		got, err := s.GetProject(ctx, "alpha")
		if err != nil {
			t.Fatalf("GetProject: %v", err)
		}
		assertRecord(t, got, rec)
	})

	t.Run("create conflict", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "one"), 0); err != nil {
			t.Fatalf("first create: %v", err)
		}
		if err := s.PutProject(ctx, "alpha", record(1, "two"), 0); err != store.ErrRevisionConflict {
			t.Fatalf("expected ErrRevisionConflict, got %v", err)
		}
	})

	t.Run("revision conflict", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "one"), 0); err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := s.PutProject(ctx, "alpha", record(2, "two"), 7); err != store.ErrRevisionConflict {
			t.Fatalf("expected ErrRevisionConflict, got %v", err)
		}
	})

	t.Run("update", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "one"), 0); err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := s.PutProject(ctx, "alpha", record(2, "two"), 1); err != nil {
			t.Fatalf("update: %v", err)
		}
		got, err := s.GetProject(ctx, "alpha")
		if err != nil {
			t.Fatalf("GetProject: %v", err)
		}
		assertRecord(t, got, record(2, "two"))
	})

	t.Run("not found", func(t *testing.T) {
		s := open(t)
		if _, err := s.GetProject(ctx, "missing"); err != store.ErrNotFound {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("delete project", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "one"), 0); err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := s.DeleteProject(ctx, "alpha"); err != nil {
			t.Fatalf("DeleteProject: %v", err)
		}
		if _, err := s.GetProject(ctx, "alpha"); err != store.ErrNotFound {
			t.Fatalf("expected ErrNotFound after delete, got %v", err)
		}
		list, err := s.ListProjects(ctx)
		if err != nil {
			t.Fatalf("ListProjects: %v", err)
		}
		if len(list) != 0 {
			t.Fatalf("project still listed: %+v", list)
		}
	})

	t.Run("delete missing project", func(t *testing.T) {
		s := open(t)
		if err := s.DeleteProject(ctx, "missing"); err != store.ErrNotFound {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("list is sorted", func(t *testing.T) {
		s := open(t)
		for _, name := range []string{"beta", "alpha", "gamma"} {
			if err := s.PutProject(ctx, name, record(1, name), 0); err != nil {
				t.Fatalf("create %s: %v", name, err)
			}
		}
		list, err := s.ListProjects(ctx)
		if err != nil {
			t.Fatalf("ListProjects: %v", err)
		}
		var names []string
		for _, meta := range list {
			names = append(names, meta.Name)
		}
		want := []string{"alpha", "beta", "gamma"}
		if len(names) != len(want) {
			t.Fatalf("got %v, want %v", names, want)
		}
		for i := range want {
			if names[i] != want[i] {
				t.Fatalf("got %v, want %v", names, want)
			}
		}
	})
}

func record(revision uint64, ciphertext string) model.Record {
	return model.Record{
		V:          model.RecordVersion,
		Alg:        model.AlgTinkAES256GCM,
		Revision:   revision,
		Ciphertext: []byte(ciphertext),
	}
}

func assertRecord(t *testing.T, got, want model.Record) {
	t.Helper()
	if got.V != want.V || got.Alg != want.Alg || got.Revision != want.Revision {
		t.Fatalf("record metadata mismatch: got %+v, want %+v", got, want)
	}
	if !bytes.Equal(got.Ciphertext, want.Ciphertext) {
		t.Fatalf("ciphertext mismatch: got %q, want %q", got.Ciphertext, want.Ciphertext)
	}
}

// NewMemory returns an in-memory Store suitable for tests.
func NewMemory() store.Store {
	return &memory{id: "mem-store", projects: map[string]model.Record{}}
}

type memory struct {
	mu       sync.RWMutex
	id       string
	projects map[string]model.Record
}

func (m *memory) StoreID(context.Context) (string, error) { return m.id, nil }

func (m *memory) ListProjects(context.Context) ([]store.ProjectMeta, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]store.ProjectMeta, 0, len(m.projects))
	for name, rec := range m.projects {
		out = append(out, store.ProjectMeta{Name: name, Revision: rec.Revision})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *memory) GetProject(_ context.Context, project string) (model.Record, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.projects[project]
	if !ok {
		return model.Record{}, store.ErrNotFound
	}
	return rec, nil
}

func (m *memory) DeleteProject(_ context.Context, project string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.projects[project]; !ok {
		return store.ErrNotFound
	}
	delete(m.projects, project)
	return nil
}

func (m *memory) PutProject(_ context.Context, project string, rec model.Record, ifRevision uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, exists := m.projects[project]
	if ifRevision == 0 {
		if exists {
			return store.ErrRevisionConflict
		}
	} else if !exists || current.Revision != ifRevision {
		return store.ErrRevisionConflict
	}
	m.projects[project] = rec
	return nil
}

func (m *memory) Close() error { return nil }

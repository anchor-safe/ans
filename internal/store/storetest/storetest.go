// Package storetest provides a reusable contract suite for Store
// implementations plus an in-Memory reference store for tests.
package storetest

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authz"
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
		second, err := s.StoreID(ctx)
		if err != nil || first == "" || first != second {
			t.Fatalf("StoreID = %q then %q, err %v", first, second, err)
		}
	})

	t.Run("empty list", func(t *testing.T) {
		s := open(t)
		list, err := s.ListProjects(ctx)
		if err != nil || len(list) != 0 {
			t.Fatalf("ListProjects = %+v, %v", list, err)
		}
	})

	t.Run("create and read index", func(t *testing.T) {
		s := open(t)
		index := record(1, "index-one")
		if err := s.PutProject(ctx, "alpha", index, 0, nil, nil); err != nil {
			t.Fatalf("PutProject: %v", err)
		}
		err := s.ReadProject(ctx, "alpha", func(reader store.ProjectReader) error {
			got, err := reader.Index()
			if err != nil {
				return err
			}
			if !bytes.Equal(got.Ciphertext, index.Ciphertext) || got.Revision != 1 {
				return fmt.Errorf("index = %+v", got)
			}
			if _, err := reader.Secret("missing"); err == nil {
				return fmt.Errorf("missing secret did not fail")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("ReadProject: %v", err)
		}
	})

	t.Run("create conflict", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "one"), 0, nil, nil); err != nil {
			t.Fatalf("first create: %v", err)
		}
		if err := s.PutProject(ctx, "alpha", record(1, "two"), 0, nil, nil); err != store.ErrRevisionConflict {
			t.Fatalf("expected ErrRevisionConflict, got %v", err)
		}
	})

	t.Run("revision conflict", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "one"), 0, nil, nil); err != nil {
			t.Fatalf("create: %v", err)
		}
		if err := s.PutProject(ctx, "alpha", record(2, "two"), 7, nil, nil); err != store.ErrRevisionConflict {
			t.Fatalf("expected ErrRevisionConflict, got %v", err)
		}
	})

	t.Run("put and batch read secrets", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "index-one"), 0, nil, nil); err != nil {
			t.Fatalf("create index: %v", err)
		}
		first := record(1, "secret-one")
		second := record(1, "secret-two")
		index := record(2, "index-two")
		if err := s.PutProject(ctx, "alpha", index, 1, []store.SecretRecord{
			{ID: idOne, Record: first},
			{ID: idTwo, Record: second},
		}, nil); err != nil {
			t.Fatalf("PutProject: %v", err)
		}
		err := s.ReadProject(ctx, "alpha", func(reader store.ProjectReader) error {
			got, err := reader.Secrets([]string{idOne, idTwo})
			if err != nil {
				return err
			}
			if !bytes.Equal(got[idOne].Ciphertext, first.Ciphertext) || !bytes.Equal(got[idTwo].Ciphertext, second.Ciphertext) {
				return fmt.Errorf("secrets = %+v", got)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("ReadProject: %v", err)
		}
	})

	t.Run("write isolation", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "index-one"), 0, nil, nil); err != nil {
			t.Fatalf("create index: %v", err)
		}
		first := record(1, "secret-one")
		second := record(1, "secret-two")
		if err := s.PutProject(ctx, "alpha", record(2, "index-two"), 1, []store.SecretRecord{
			{ID: idOne, Record: first},
			{ID: idTwo, Record: second},
		}, nil); err != nil {
			t.Fatalf("seed: %v", err)
		}
		updated := record(2, "secret-one-updated")
		if err := s.PutProject(ctx, "alpha", record(3, "index-three"), 2, []store.SecretRecord{{ID: idOne, Record: updated}}, nil); err != nil {
			t.Fatalf("update: %v", err)
		}
		err := s.ReadProject(ctx, "alpha", func(reader store.ProjectReader) error {
			one, err := reader.Secret(idOne)
			if err != nil {
				return err
			}
			two, err := reader.Secret(idTwo)
			if err != nil {
				return err
			}
			if !bytes.Equal(one.Ciphertext, updated.Ciphertext) {
				return fmt.Errorf("updated secret = %+v", one)
			}
			if !bytes.Equal(two.Ciphertext, second.Ciphertext) {
				return fmt.Errorf("other secret changed: %+v", two)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("ReadProject: %v", err)
		}
	})

	t.Run("delete secret", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "index-one"), 0, nil, nil); err != nil {
			t.Fatalf("create index: %v", err)
		}
		if err := s.PutProject(ctx, "alpha", record(2, "index"), 1, []store.SecretRecord{{ID: idOne, Record: record(1, "one")}}, nil); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := s.PutProject(ctx, "alpha", record(3, "index"), 2, nil, []string{idOne}); err != nil {
			t.Fatalf("delete: %v", err)
		}
		err := s.ReadProject(ctx, "alpha", func(reader store.ProjectReader) error {
			if _, err := reader.Secret(idOne); err == nil {
				return fmt.Errorf("deleted secret still readable")
			}
			return nil
		})
		if err != nil {
			t.Fatalf("ReadProject: %v", err)
		}
	})

	t.Run("delete project", func(t *testing.T) {
		s := open(t)
		if err := s.PutProject(ctx, "alpha", record(1, "index-one"), 0, nil, nil); err != nil {
			t.Fatalf("create index: %v", err)
		}
		if err := s.PutProject(ctx, "alpha", record(2, "index"), 1, []store.SecretRecord{{ID: idOne, Record: record(1, "one")}}, nil); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := s.DeleteProject(ctx, "alpha"); err != nil {
			t.Fatalf("DeleteProject: %v", err)
		}
		if err := s.ReadProject(ctx, "alpha", func(store.ProjectReader) error { return nil }); err != store.ErrNotFound {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
		if err := s.DeleteProject(ctx, "alpha"); err != store.ErrNotFound {
			t.Fatalf("second delete = %v", err)
		}
	})

	t.Run("list is sorted", func(t *testing.T) {
		s := open(t)
		for _, name := range []string{"beta", "alpha", "gamma"} {
			if err := s.PutProject(ctx, name, record(1, name), 0, nil, nil); err != nil {
				t.Fatalf("create %s: %v", name, err)
			}
		}
		list, err := s.ListProjects(ctx)
		if err != nil {
			t.Fatalf("ListProjects: %v", err)
		}
		names := make([]string, 0, len(list))
		for _, item := range list {
			names = append(names, item.Name)
		}
		if strings.Join(names, ",") != "alpha,beta,gamma" {
			t.Fatalf("names = %v", names)
		}
	})
}

const (
	idOne = "11111111111111111111111111111111"
	idTwo = "22222222222222222222222222222222"
)

func record(revision uint64, ciphertext string) model.Record {
	return model.Record{
		V:          model.RecordVersion,
		Alg:        model.AlgTinkAES256GCM,
		Revision:   revision,
		Ciphertext: []byte(ciphertext),
	}
}

// NewMemory returns an in-Memory Store suitable for tests.
func NewMemory() *Memory {
	return &Memory{
		id:             "mem-store",
		projects:       map[string]model.Record{},
		secrets:        map[string]model.Record{},
		identities:     map[string]authz.Identity{},
		identityHashes: map[string]string{},
		appRefs:        map[string]store.AppRef{},
		fieldApps:      map[string]map[string]struct{}{},
	}
}

type Memory struct {
	mu             sync.RWMutex
	id             string
	projects       map[string]model.Record
	secrets        map[string]model.Record
	identities     map[string]authz.Identity
	identityHashes map[string]string
	appRefs        map[string]store.AppRef
	fieldApps      map[string]map[string]struct{}
	auditRecords   []audit.Record
	nextAuditID    uint64
}

func (m *Memory) StoreID(context.Context) (string, error) { return m.id, nil }

func (m *Memory) ListProjects(context.Context) ([]store.ProjectIndex, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]store.ProjectIndex, 0, len(m.projects))
	for name, rec := range m.projects {
		out = append(out, store.ProjectIndex{Name: name, Record: rec})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *Memory) ReadProject(_ context.Context, project string, fn func(store.ProjectReader) error) error {
	m.mu.RLock()
	index, ok := m.projects[project]
	if !ok {
		m.mu.RUnlock()
		return store.ErrNotFound
	}
	secrets := map[string]model.Record{}
	prefix := project + "/"
	for key, rec := range m.secrets {
		if strings.HasPrefix(key, prefix) {
			secrets[strings.TrimPrefix(key, prefix)] = rec
		}
	}
	m.mu.RUnlock()
	return fn(memoryReader{index: index, secrets: secrets})
}

func (m *Memory) PutProject(_ context.Context, project string, index model.Record, ifRevision uint64, puts []store.SecretRecord, deletes []string) error {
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
	for _, id := range deletes {
		delete(m.secrets, project+"/"+id)
	}
	for _, put := range puts {
		m.secrets[project+"/"+put.ID] = put.Record
	}
	m.projects[project] = index
	return nil
}

func (m *Memory) DeleteProject(_ context.Context, project string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.projects[project]; !ok {
		return store.ErrNotFound
	}
	delete(m.projects, project)
	prefix := project + "/"
	for key := range m.secrets {
		if strings.HasPrefix(key, prefix) {
			delete(m.secrets, key)
		}
	}
	return nil
}

func (m *Memory) Close() error { return nil }

// UpsertAppRefs replaces one application source's references.
func (m *Memory) UpsertAppRefs(_ context.Context, app store.AppRef) error {
	if err := app.Validate(); err != nil {
		return err
	}
	refs, err := store.NormalizeRefs(app.Refs)
	if err != nil {
		return err
	}
	app.Refs = refs
	key := app.Key()

	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.appRefs[key]; ok {
		m.removeFieldLinksLocked(old)
	}
	if len(refs) == 0 {
		delete(m.appRefs, key)
		return nil
	}
	m.appRefs[key] = app
	for _, ref := range refs {
		project, env, secret, field := splitRef(ref)
		fieldKey := store.FieldRefPrefix(project, env, secret, field)
		if m.fieldApps[fieldKey] == nil {
			m.fieldApps[fieldKey] = map[string]struct{}{}
		}
		m.fieldApps[fieldKey][key] = struct{}{}
	}
	return nil
}

// DeleteAppRefs removes one application source from the index.
func (m *Memory) DeleteAppRefs(_ context.Context, appKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.appRefs[appKey]; ok {
		m.removeFieldLinksLocked(old)
		delete(m.appRefs, appKey)
	}
	return nil
}

func (m *Memory) AppsForField(_ context.Context, project, env, secret, field string) ([]store.AppRef, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	keys := m.fieldApps[store.FieldRefPrefix(project, env, secret, field)]
	out := make([]store.AppRef, 0, len(keys))
	for key := range keys {
		if app, ok := m.appRefs[key]; ok {
			out = append(out, cloneAppRef(app))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out, nil
}

func (m *Memory) AppsForSecret(_ context.Context, project, env, secret string) ([]store.AppRef, error) {
	prefix := project + "/" + env + "/" + secret + "#"
	return m.appsMatching(func(ref string) bool { return strings.HasPrefix(ref, prefix) })
}

func (m *Memory) AppsForEnv(_ context.Context, project, env string) ([]store.AppRef, error) {
	prefix := project + "/" + env + "/"
	return m.appsMatching(func(ref string) bool { return strings.HasPrefix(ref, prefix) })
}

func (m *Memory) AppsForProject(_ context.Context, project string) ([]store.AppRef, error) {
	prefix := project + "/"
	return m.appsMatching(func(ref string) bool { return strings.HasPrefix(ref, prefix) })
}

func (m *Memory) ListAppRefs(context.Context) ([]store.AppRef, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]store.AppRef, 0, len(m.appRefs))
	for _, app := range m.appRefs {
		out = append(out, cloneAppRef(app))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out, nil
}

func (m *Memory) appsMatching(match func(string) bool) ([]store.AppRef, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]store.AppRef, 0)
	for _, app := range m.appRefs {
		for _, ref := range app.Refs {
			if match(ref) {
				out = append(out, cloneAppRef(app))
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out, nil
}

func (m *Memory) removeFieldLinksLocked(app store.AppRef) {
	for _, ref := range app.Refs {
		project, env, secret, field := splitRef(ref)
		fieldKey := store.FieldRefPrefix(project, env, secret, field)
		links := m.fieldApps[fieldKey]
		delete(links, app.Key())
		if len(links) == 0 {
			delete(m.fieldApps, fieldKey)
		}
	}
}

func splitRef(ref string) (string, string, string, string) {
	project, rest, _ := strings.Cut(ref, "/")
	env, rest, _ := strings.Cut(rest, "/")
	secret, field, _ := strings.Cut(rest, "#")
	return project, env, secret, field
}

func cloneAppRef(app store.AppRef) store.AppRef {
	app.Refs = append([]string(nil), app.Refs...)
	return app
}

// ListIdentities returns identities sorted by name and id.
func (m *Memory) ListIdentities(context.Context) ([]authz.Identity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]authz.Identity, 0, len(m.identities))
	for _, identity := range m.identities {
		out = append(out, identity)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].ID < out[j].ID
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *Memory) GetIdentity(_ context.Context, id string) (authz.Identity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	identity, ok := m.identities[id]
	if !ok {
		return authz.Identity{}, authz.ErrNotFound
	}
	return identity, nil
}

func (m *Memory) GetIdentityByHash(_ context.Context, hash string) (authz.Identity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	id, ok := m.identityHashes[hash]
	if !ok {
		return authz.Identity{}, authz.ErrNotFound
	}
	identity, ok := m.identities[id]
	if !ok {
		return authz.Identity{}, authz.ErrNotFound
	}
	return identity, nil
}

func (m *Memory) PutIdentity(_ context.Context, identity authz.Identity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.putIdentityLocked(identity)
}

func (m *Memory) putIdentityLocked(identity authz.Identity) error {
	if identity.ID == "" || identity.TokenHash == "" {
		return fmt.Errorf("identity id and token hash are required")
	}
	if existing, ok := m.identityHashes[identity.TokenHash]; ok && existing != identity.ID {
		return authz.ErrConflict
	}
	if current, ok := m.identities[identity.ID]; ok && current.TokenHash != identity.TokenHash {
		delete(m.identityHashes, current.TokenHash)
	}
	m.identities[identity.ID] = identity
	m.identityHashes[identity.TokenHash] = identity.ID
	return nil
}

// PutIdentityWithAudit writes the identity and its audit event under one lock.
func (m *Memory) PutIdentityWithAudit(_ context.Context, identity authz.Identity, event audit.Event, retention audit.Retention) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.putIdentityLocked(identity); err != nil {
		return err
	}
	m.appendAuditLocked([]audit.Event{event}, retention, time.Now())
	return nil
}

func (m *Memory) DeleteIdentity(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.deleteIdentityLocked(id)
}

// DeleteIdentityWithAudit removes the identity and appends its audit event
// under one lock.
func (m *Memory) DeleteIdentityWithAudit(_ context.Context, id string, event audit.Event, retention audit.Retention) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.deleteIdentityLocked(id); err != nil {
		return err
	}
	m.appendAuditLocked([]audit.Event{event}, retention, time.Now())
	return nil
}

func (m *Memory) deleteIdentityLocked(id string) error {
	identity, ok := m.identities[id]
	if !ok {
		return authz.ErrNotFound
	}
	delete(m.identities, id)
	delete(m.identityHashes, identity.TokenHash)
	return nil
}

// AppendAudit assigns sequence IDs and appends value-free events.
func (m *Memory) AppendAudit(_ context.Context, events []audit.Event, retention audit.Retention) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.appendAuditLocked(events, retention, time.Now())
	return nil
}

func (m *Memory) appendAuditLocked(events []audit.Event, retention audit.Retention, now time.Time) {
	for _, event := range events {
		m.nextAuditID++
		m.auditRecords = append(m.auditRecords, audit.Record{ID: m.nextAuditID, Event: event})
	}
	m.pruneAuditLocked(retention, now)
}

// ListAudit returns newest-first matching records.
func (m *Memory) ListAudit(_ context.Context, opts audit.ListOptions) (audit.ListResult, error) {
	opts = opts.Normalize()
	m.mu.RLock()
	defer m.mu.RUnlock()
	records := make([]audit.Record, 0, opts.Limit)
	var next uint64
	for i := len(m.auditRecords) - 1; i >= 0; i-- {
		record := m.auditRecords[i]
		if !opts.Match(record) {
			continue
		}
		if len(records) == opts.Limit {
			next = records[len(records)-1].ID
			break
		}
		records = append(records, record)
	}
	return audit.ListResult{Records: records, NextBeforeID: next}, nil
}

// PruneAudit applies age and count retention.
func (m *Memory) PruneAudit(_ context.Context, retention audit.Retention) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneAuditLocked(retention, time.Now())
	return nil
}

func (m *Memory) pruneAuditLocked(retention audit.Retention, now time.Time) {
	if retention.MaxAge > 0 {
		cutoff := now.Add(-retention.MaxAge)
		kept := m.auditRecords[:0]
		for _, record := range m.auditRecords {
			ts, err := time.Parse(time.RFC3339Nano, record.Time)
			if err == nil && ts.Before(cutoff) {
				continue
			}
			kept = append(kept, record)
		}
		m.auditRecords = kept
	}
	if retention.MaxEvents > 0 && len(m.auditRecords) > retention.MaxEvents {
		m.auditRecords = append([]audit.Record(nil), m.auditRecords[len(m.auditRecords)-retention.MaxEvents:]...)
	}
}

type memoryReader struct {
	index   model.Record
	secrets map[string]model.Record
}

func (r memoryReader) Index() (model.Record, error) { return r.index, nil }

func (r memoryReader) Secret(id string) (model.Record, error) {
	rec, ok := r.secrets[id]
	if !ok {
		return model.Record{}, fmt.Errorf("%w: secret %q is missing", model.ErrCorrupt, id)
	}
	return rec, nil
}

func (r memoryReader) Secrets(ids []string) (map[string]model.Record, error) {
	out := make(map[string]model.Record, len(ids))
	for _, id := range ids {
		rec, err := r.Secret(id)
		if err != nil {
			return nil, err
		}
		out[id] = rec
	}
	return out, nil
}

var (
	_ store.Store          = (*Memory)(nil)
	_ store.AuditStore     = (*Memory)(nil)
	_ store.ReferenceStore = (*Memory)(nil)
	_ authz.Store          = (*Memory)(nil)
	_ authz.AuditedStore   = (*Memory)(nil)
)

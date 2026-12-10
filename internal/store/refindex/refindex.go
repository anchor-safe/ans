// Package refindex implements the bbolt layout for the application reference
// index shared by the single-node and Raft stores.
package refindex

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/store"
)

const (
	// AppBucket stores one JSON store.AppRef per application source.
	AppBucket = "app_refs"
	// FieldBucket stores field -> application source links.
	FieldBucket = "field_refs"
)

// EnsureBuckets creates the reference buckets.
func EnsureBuckets(tx *bolt.Tx) error {
	if _, err := tx.CreateBucketIfNotExists([]byte(AppBucket)); err != nil {
		return fmt.Errorf("create app refs bucket: %w", err)
	}
	if _, err := tx.CreateBucketIfNotExists([]byte(FieldBucket)); err != nil {
		return fmt.Errorf("create field refs bucket: %w", err)
	}
	return nil
}

// Put replaces one application source's references and updates the reverse
// field index in the same transaction.
func Put(tx *bolt.Tx, app store.AppRef) error {
	if err := app.Validate(); err != nil {
		return err
	}
	refs, err := store.NormalizeRefs(app.Refs)
	if err != nil {
		return err
	}
	app.Refs = refs
	key := []byte(app.Key())
	apps := tx.Bucket([]byte(AppBucket))
	fields := tx.Bucket([]byte(FieldBucket))
	if apps == nil || fields == nil {
		return fmt.Errorf("reference buckets are missing")
	}
	if raw := apps.Get(key); raw != nil {
		var old store.AppRef
		if err := json.Unmarshal(raw, &old); err != nil {
			return fmt.Errorf("decode app ref %q: %w", app.Key(), err)
		}
		if err := removeLinks(fields, old); err != nil {
			return err
		}
	}
	if len(refs) == 0 {
		return apps.Delete(key)
	}
	raw, err := json.Marshal(app)
	if err != nil {
		return fmt.Errorf("encode app ref %q: %w", app.Key(), err)
	}
	if err := apps.Put(key, raw); err != nil {
		return err
	}
	for _, ref := range refs {
		project, env, secret, field := splitRef(ref)
		link := []byte(store.FieldRefKey(project, env, secret, field, app.Key()))
		if err := fields.Put(link, nil); err != nil {
			return err
		}
	}
	return nil
}

// Delete removes one application source and its field links.
func Delete(tx *bolt.Tx, appKey string) error {
	apps := tx.Bucket([]byte(AppBucket))
	fields := tx.Bucket([]byte(FieldBucket))
	if apps == nil || fields == nil {
		return fmt.Errorf("reference buckets are missing")
	}
	raw := apps.Get([]byte(appKey))
	if raw == nil {
		return nil
	}
	var app store.AppRef
	if err := json.Unmarshal(raw, &app); err != nil {
		return fmt.Errorf("decode app ref %q: %w", appKey, err)
	}
	if err := removeLinks(fields, app); err != nil {
		return err
	}
	return apps.Delete([]byte(appKey))
}

func removeLinks(fields *bolt.Bucket, app store.AppRef) error {
	for _, ref := range app.Refs {
		project, env, secret, field := splitRef(ref)
		if err := fields.Delete([]byte(store.FieldRefKey(project, env, secret, field, app.Key()))); err != nil {
			return err
		}
	}
	return nil
}

// AppsForField returns all application sources linked to one field.
func AppsForField(tx *bolt.Tx, project, env, secret, field string) ([]store.AppRef, error) {
	return appsWithPrefix(tx, store.FieldRefPrefix(project, env, secret, field))
}

// AppsForSecret returns all application sources linked to any field of a secret.
func AppsForSecret(tx *bolt.Tx, project, env, secret string) ([]store.AppRef, error) {
	return appsWithPrefix(tx, strings.Join([]string{project, env, secret, ""}, "\x00"))
}

// AppsForEnv returns all application sources linked to any secret in an environment.
func AppsForEnv(tx *bolt.Tx, project, env string) ([]store.AppRef, error) {
	return appsWithPrefix(tx, store.EnvRefPrefix(project, env))
}

// AppsForProject returns all application sources linked to any secret of a project.
func AppsForProject(tx *bolt.Tx, project string) ([]store.AppRef, error) {
	return appsWithPrefix(tx, project+"\x00")
}

func appsWithPrefix(tx *bolt.Tx, prefix string) ([]store.AppRef, error) {
	fields := tx.Bucket([]byte(FieldBucket))
	apps := tx.Bucket([]byte(AppBucket))
	if fields == nil || apps == nil {
		return nil, fmt.Errorf("reference buckets are missing")
	}
	keys := make(map[string]struct{})
	cursor := fields.Cursor()
	for k, _ := cursor.Seek([]byte(prefix)); k != nil && strings.HasPrefix(string(k), prefix); k, _ = cursor.Next() {
		parts := strings.SplitN(string(k), "\x00", 5)
		if len(parts) != 5 {
			continue
		}
		keys[parts[4]] = struct{}{}
	}
	out := make([]store.AppRef, 0, len(keys))
	for key := range keys {
		raw := apps.Get([]byte(key))
		if raw == nil {
			continue
		}
		var app store.AppRef
		if err := json.Unmarshal(raw, &app); err != nil {
			return nil, fmt.Errorf("decode app ref %q: %w", key, err)
		}
		out = append(out, app)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out, nil
}

// List returns every indexed application source sorted by key.
func List(tx *bolt.Tx) ([]store.AppRef, error) {
	apps := tx.Bucket([]byte(AppBucket))
	if apps == nil {
		return nil, fmt.Errorf("app refs bucket is missing")
	}
	out := make([]store.AppRef, 0)
	if err := apps.ForEach(func(_, raw []byte) error {
		var app store.AppRef
		if err := json.Unmarshal(raw, &app); err != nil {
			return fmt.Errorf("decode app ref: %w", err)
		}
		out = append(out, app)
		return nil
	}); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key() < out[j].Key() })
	return out, nil
}

// Import writes a backup's app refs into an empty or existing index.
func Import(tx *bolt.Tx, refs []store.AppRef) error {
	if err := EnsureBuckets(tx); err != nil {
		return err
	}
	for _, app := range refs {
		if err := Put(tx, app); err != nil {
			return err
		}
	}
	return nil
}

// Clear removes every indexed application source.
func Clear(tx *bolt.Tx) error {
	if err := EnsureBuckets(tx); err != nil {
		return err
	}
	for _, name := range []string{AppBucket, FieldBucket} {
		bucket := tx.Bucket([]byte(name))
		cursor := bucket.Cursor()
		for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
			if err := cursor.Delete(); err != nil {
				return err
			}
		}
	}
	return nil
}

func splitRef(ref string) (string, string, string, string) {
	project, rest, _ := strings.Cut(ref, "/")
	env, rest, _ := strings.Cut(rest, "/")
	secret, field, _ := strings.Cut(rest, "#")
	return project, env, secret, field
}

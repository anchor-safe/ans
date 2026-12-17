// Package store defines the persistence contract for project indexes and
// per-secret encrypted records. The bbolt and Raft adapters implement it.
package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/model"
)

var (
	// ErrNotFound is returned when a project/index does not exist.
	ErrNotFound = errors.New("not found")
	// ErrRevisionConflict is returned when the caller's expected index revision
	// does not match the stored one.
	ErrRevisionConflict = errors.New("revision conflict")
	// ErrUnavailable is returned when the store cannot serve a linearizable
	// request, for example without quorum or on a non-leader.
	ErrUnavailable = errors.New("store unavailable")
	// ErrNotInitialized is returned before the store identity exists.
	ErrNotInitialized = errors.New("store not initialized")
	// ErrInvalidReference is returned for a malformed application reference.
	ErrInvalidReference = errors.New("invalid reference")
	// ErrAuditUnavailable is returned when a mutation rolled back because its
	// atomic audit append failed.
	ErrAuditUnavailable = errors.New("audit unavailable")
)

// AppRef records the fields of one consumer usage. Argo CD records use
// kind=argocd (empty kind is treated as argocd for legacy records); other
// consumers such as Ansible or GitLab reuse the same shape with their source
// location, owner and registering identity.
type AppRef struct {
	Kind           string    `json:"kind,omitempty"`
	AppNamespace   string    `json:"app_namespace,omitempty"`
	AppName        string    `json:"app_name"`
	Project        string    `json:"project,omitempty"`
	Owner          string    `json:"owner,omitempty"`
	RegisteredBy   string    `json:"registered_by,omitempty"`
	SourceRepo     string    `json:"source_repo,omitempty"`
	SourcePath     string    `json:"source_path,omitempty"`
	SourceRevision string    `json:"source_revision,omitempty"`
	Refs           []string  `json:"refs"`
	UpdatedAt      time.Time `json:"updated_at,omitempty"`
}

// EffectiveKind returns the normalized kind, treating legacy empty values as
// argocd.
func (a AppRef) EffectiveKind() string {
	if a.Kind == "" {
		return "argocd"
	}
	return a.Kind
}

// Key returns the stable identity of one consumer source. Legacy/argocd keys
// keep the original four-part form so existing records remain addressable;
// other kinds are prefixed to coexist in the same bucket without collisions.
func (a AppRef) Key() string {
	base := AppRefKey(a.AppNamespace, a.AppName, a.SourceRepo, a.SourcePath)
	if a.Kind == "" || a.Kind == "argocd" {
		return base
	}
	return a.Kind + "\x00" + base
}

// AppRefKey builds the stable key for an application source. NUL separators
// keep keys unambiguous even when repository URLs contain slashes. Callers must
// validate the AppRef first; Validate rejects control characters that could
// otherwise collide with the separators.
func AppRefKey(namespace, name, repo, path string) string {
	return strings.Join([]string{namespace, name, repo, path}, "\x00")
}

// FieldRefKey builds one reverse-index key for a field and application source.
func FieldRefKey(project, env, secret, field, appKey string) string {
	return strings.Join([]string{project, env, secret, field, appKey}, "\x00")
}

// FieldRefPrefix returns the prefix for all applications using one field.
func FieldRefPrefix(project, env, secret, field string) string {
	return strings.Join([]string{project, env, secret, field, ""}, "\x00")
}

// EnvRefPrefix returns the prefix for all applications using one environment.
func EnvRefPrefix(project, env string) string {
	return strings.Join([]string{project, env, ""}, "\x00")
}

// NormalizeRefs validates and sorts project/env/secret#field references.
func NormalizeRefs(refs []string) ([]string, error) {
	seen := make(map[string]struct{}, len(refs))
	out := make([]string, 0, len(refs))
	for _, raw := range refs {
		ref := strings.TrimSpace(raw)
		project, rest, ok := strings.Cut(ref, "/")
		if !ok || project == "" || strings.Contains(project, "#") {
			return nil, fmt.Errorf("%w: %q", ErrInvalidReference, raw)
		}
		env, rest, ok := strings.Cut(rest, "/")
		if !ok || env == "" {
			return nil, fmt.Errorf("%w: %q", ErrInvalidReference, raw)
		}
		secret, field, ok := strings.Cut(rest, "#")
		if !ok || !model.ValidProject(project) || !model.ValidEnv(env) || !model.ValidSecret(secret) || !model.ValidField(field) {
			return nil, fmt.Errorf("%w: %q", ErrInvalidReference, raw)
		}
		normalized := project + "/" + env + "/" + secret + "#" + field
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	sort.Strings(out)
	return out, nil
}

// Validate checks the usage kind/source identity and its references.
func (a AppRef) Validate() error {
	kind := a.EffectiveKind()
	if !validUsageKind(kind) {
		return fmt.Errorf("%w: invalid usage kind", ErrInvalidReference)
	}
	if kind == "argocd" && !validAppRefText(a.AppNamespace, 253) {
		return fmt.Errorf("%w: application namespace is required", ErrInvalidReference)
	}
	if a.AppNamespace != "" && !validAppRefText(a.AppNamespace, 253) {
		return fmt.Errorf("%w: invalid usage namespace", ErrInvalidReference)
	}
	if !validAppRefText(a.AppName, 253) {
		return fmt.Errorf("%w: usage name is required", ErrInvalidReference)
	}
	if a.Project != "" && !validAppRefText(a.Project, 253) {
		return fmt.Errorf("%w: invalid application project", ErrInvalidReference)
	}
	if a.Owner != "" && !validAppRefText(a.Owner, 128) {
		return fmt.Errorf("%w: invalid usage owner", ErrInvalidReference)
	}
	if a.RegisteredBy != "" && !validAppRefText(a.RegisteredBy, 128) {
		return fmt.Errorf("%w: invalid registered_by", ErrInvalidReference)
	}
	if a.SourceRepo != "" && !validAppRefText(a.SourceRepo, 2048) {
		return fmt.Errorf("%w: invalid source repository", ErrInvalidReference)
	}
	if a.SourcePath != "" && !validAppRefText(a.SourcePath, 1024) {
		return fmt.Errorf("%w: invalid source path", ErrInvalidReference)
	}
	if a.SourceRevision != "" && !validAppRefText(a.SourceRevision, 256) {
		return fmt.Errorf("%w: invalid source revision", ErrInvalidReference)
	}
	if _, err := NormalizeRefs(a.Refs); err != nil {
		return err
	}
	return nil
}

func validUsageKind(kind string) bool {
	if len(kind) == 0 || len(kind) > 32 {
		return false
	}
	for i := 0; i < len(kind); i++ {
		c := kind[i]
		if i == 0 {
			if c < 'a' || c > 'z' {
				return false
			}
			continue
		}
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// validAppRefText rejects empty or overlong values and control characters.
// The NUL separator makes control characters unsafe in key components.
func validAppRefText(value string, max int) bool {
	if strings.TrimSpace(value) == "" || len(value) > max {
		return false
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// ReferenceStore records which application sources use which fields. It is
// additive; Store implementations may expose it alongside Store.
type ReferenceStore interface {
	// UpsertAppRefs replaces the refs for one application source. Empty refs
	// remove the source from the index.
	UpsertAppRefs(ctx context.Context, app AppRef) error
	// DeleteAppRefs removes one application source from the index.
	DeleteAppRefs(ctx context.Context, appKey string) error
	// AppsForField returns applications using project/env/secret#field.
	AppsForField(ctx context.Context, project, env, secret, field string) ([]AppRef, error)
	// AppsForSecret returns applications using any field of the secret.
	AppsForSecret(ctx context.Context, project, env, secret string) ([]AppRef, error)
	// AppsForEnv returns applications using any secret in the environment.
	AppsForEnv(ctx context.Context, project, env string) ([]AppRef, error)
	// AppsForProject returns applications using any secret of the project.
	AppsForProject(ctx context.Context, project string) ([]AppRef, error)
	// ListAppRefs returns every indexed application source sorted by key.
	ListAppRefs(ctx context.Context) ([]AppRef, error)
}

// AuditedStore applies a project mutation and its audit events atomically.
// It is additive; implementations may expose it alongside Store.
type AuditedStore interface {
	// PutProjectWithAudit applies an index CAS plus secret puts/deletes and
	// appends events in one transaction.
	PutProjectWithAudit(ctx context.Context, project string, index model.Record, ifIndexRevision uint64, puts []SecretRecord, deletes []string, events []audit.Event, retention audit.Retention) error
	// DeleteProjectWithAudit removes a project and appends events in one transaction.
	DeleteProjectWithAudit(ctx context.Context, project string, events []audit.Event, retention audit.Retention) error
}

// ProjectIndex is one project's encrypted index record.
type ProjectIndex struct {
	Name   string
	Record model.Record
}

// SecretRecord is one encrypted secret document and its opaque id.
type SecretRecord struct {
	ID     string
	Record model.Record
}

// ProjectReader exposes the index and requested secrets of one project after a
// single leadership check. It is valid only inside ReadProject's callback.
type ProjectReader interface {
	Index() (model.Record, error)
	Secret(id string) (model.Record, error)
	Secrets(ids []string) (map[string]model.Record, error)
}

// Store persists project indexes and secret records.
type Store interface {
	// StoreID returns the immutable identifier of this store instance.
	StoreID(ctx context.Context) (string, error)
	// ListProjects returns encrypted indexes sorted by project name.
	ListProjects(ctx context.Context) ([]ProjectIndex, error)
	// ReadProject verifies leadership once and invokes fn with local readers.
	ReadProject(ctx context.Context, project string, fn func(ProjectReader) error) error
	// PutProject atomically applies an index CAS plus secret puts/deletes.
	PutProject(ctx context.Context, project string, index model.Record, ifIndexRevision uint64, puts []SecretRecord, deletes []string) error
	// DeleteProject removes the index and every secret record of the project.
	DeleteProject(ctx context.Context, project string) error
	// Close releases resources held by the store.
	Close() error
}

// AuditStore persists the replicated, value-free audit log.
type AuditStore interface {
	// AppendAudit assigns sequence IDs and appends events, enforcing retention.
	AppendAudit(ctx context.Context, events []audit.Event, retention audit.Retention) error
	// ListAudit returns newest-first records matching opts.
	ListAudit(ctx context.Context, opts audit.ListOptions) (audit.ListResult, error)
	// PruneAudit removes events outside retention.
	PruneAudit(ctx context.Context, retention audit.Retention) error
}

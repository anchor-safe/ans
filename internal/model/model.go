// Package model defines the persisted record format, the encrypted project
// index, the per-secret documents, validation rules and AAD derivation shared
// by the crypto, store and API layers.
package model

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"time"
)

const (
	// RecordVersion is the on-disk envelope format version.
	RecordVersion = 1
	// SchemaVersion is the plaintext index/secret schema version.
	SchemaVersion = 4
	// AlgTinkAES256GCM identifies the only encryption algorithm used today.
	AlgTinkAES256GCM = "TINK_AES256_GCM"

	// MaxValueBytes is the maximum size of a single field value.
	MaxValueBytes = 64 << 10
	// MaxDocumentBytes is the maximum size of a serialized plaintext record.
	MaxDocumentBytes = 1 << 20
)

var (
	ErrInvalidProject    = errors.New("invalid project name")
	ErrInvalidEnv        = errors.New("invalid environment name")
	ErrInvalidSecret     = errors.New("invalid secret name")
	ErrInvalidField      = errors.New("invalid field name")
	ErrInvalidSecretID   = errors.New("invalid secret id")
	ErrEmptyValue        = errors.New("value is empty")
	ErrValueTooLarge     = errors.New("value too large")
	ErrDocumentTooLarge  = errors.New("document too large")
	ErrCorrupt           = errors.New("corrupt document")
	ErrSchemaUnsupported = errors.New("unsupported document schema")
)

var (
	projectPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)
	envPattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)
	namePattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
	fieldPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	secretIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// ValidProject reports whether name is an acceptable project identifier.
func ValidProject(name string) bool { return projectPattern.MatchString(name) }

// ValidEnv reports whether name is an acceptable environment identifier.
func ValidEnv(name string) bool { return envPattern.MatchString(name) }

// ValidSecret reports whether name is an acceptable secret identifier.
func ValidSecret(name string) bool { return namePattern.MatchString(name) }

// ValidField reports whether name is an acceptable field identifier.
func ValidField(name string) bool { return fieldPattern.MatchString(name) }

// ValidSecretID reports whether id is an opaque secret identifier.
func ValidSecretID(id string) bool { return secretIDPattern.MatchString(id) }

// FieldEntry is one named value inside a secret.
type FieldEntry struct {
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SecretMeta is the value-free description of one secret in the project index.
type SecretMeta struct {
	ID        string    `json:"id"`
	Revision  uint64    `json:"revision"`
	UpdatedAt time.Time `json:"updated_at"`
	Fields    []string  `json:"fields"`
}

// EnvMeta is one environment in the project index.
type EnvMeta struct {
	Description string                `json:"description,omitempty"`
	CreatedAt   time.Time             `json:"created_at"`
	Secrets     map[string]SecretMeta `json:"secrets"`
}

// Index is the plaintext project index. It never contains field values.
type Index struct {
	Schema   int                `json:"schema"`
	Project  string             `json:"project"`
	Revision uint64             `json:"revision"`
	Envs     map[string]EnvMeta `json:"envs"`
}

// SecretDocument is the plaintext content of one secret. It never reaches disk.
type SecretDocument struct {
	Schema    int                   `json:"schema"`
	Project   string                `json:"project"`
	Env       string                `json:"env"`
	ID        string                `json:"id"`
	Revision  uint64                `json:"revision"`
	UpdatedAt time.Time             `json:"updated_at"`
	Fields    map[string]FieldEntry `json:"fields"`
}

// Record is the only representation that is persisted, for either an index or
// a secret document.
type Record struct {
	V          int    `json:"v"`
	Alg        string `json:"alg"`
	Revision   uint64 `json:"revision"`
	Ciphertext []byte `json:"ciphertext"`
}

// NewIndex returns an empty project index at revision 1.
func NewIndex(project string) Index {
	return Index{
		Schema:   SchemaVersion,
		Project:  project,
		Revision: 1,
		Envs:     map[string]EnvMeta{},
	}
}

// NewEnvMeta returns an empty environment record.
func NewEnvMeta(description string, now time.Time) EnvMeta {
	return EnvMeta{
		Description: description,
		CreatedAt:   now.UTC(),
		Secrets:     map[string]SecretMeta{},
	}
}

// NewSecretDocument returns an empty secret document at revision 1.
func NewSecretDocument(project, env, id string, now time.Time) SecretDocument {
	return SecretDocument{
		Schema:    SchemaVersion,
		Project:   project,
		Env:       env,
		ID:        id,
		Revision:  1,
		UpdatedAt: now.UTC(),
		Fields:    map[string]FieldEntry{},
	}
}

// NewSecretID returns a random 32-character hex identifier.
func NewSecretID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate secret id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// Marshal serializes the index and enforces the record size limit.
func (i Index) Marshal() ([]byte, error) {
	if i.Envs == nil {
		i.Envs = map[string]EnvMeta{}
	}
	for envName, env := range i.Envs {
		if env.Secrets == nil {
			env.Secrets = map[string]SecretMeta{}
		}
		for name, meta := range env.Secrets {
			if meta.Fields == nil {
				meta.Fields = []string{}
				env.Secrets[name] = meta
			}
		}
		i.Envs[envName] = env
	}
	b, err := json.Marshal(i)
	if err != nil {
		return nil, fmt.Errorf("marshal index: %w", err)
	}
	if len(b) > MaxDocumentBytes {
		return nil, ErrDocumentTooLarge
	}
	return b, nil
}

// ParseIndex decodes a plaintext index and normalizes missing maps.
func ParseIndex(b []byte) (Index, error) {
	var i Index
	if err := json.Unmarshal(b, &i); err != nil {
		return Index{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if i.Envs == nil {
		i.Envs = map[string]EnvMeta{}
	}
	for envName, env := range i.Envs {
		if env.Secrets == nil {
			env.Secrets = map[string]SecretMeta{}
		}
		for name, meta := range env.Secrets {
			if meta.Fields == nil {
				meta.Fields = []string{}
				env.Secrets[name] = meta
			}
		}
		i.Envs[envName] = env
	}
	return i, nil
}

// Validate checks the index against the project key and record revision.
func (i Index) Validate(project string, revision uint64) error {
	if i.Schema != SchemaVersion {
		return fmt.Errorf("%w: %d", ErrSchemaUnsupported, i.Schema)
	}
	if i.Project != project {
		return fmt.Errorf("%w: project %q does not match %q", ErrCorrupt, i.Project, project)
	}
	if i.Revision != revision {
		return fmt.Errorf("%w: index revision %d does not match %d", ErrCorrupt, i.Revision, revision)
	}
	ids := make(map[string]string)
	for envName, env := range i.Envs {
		if !ValidEnv(envName) {
			return fmt.Errorf("%w: invalid environment name %q", ErrCorrupt, envName)
		}
		if len(env.Description) > 256 {
			return fmt.Errorf("%w: environment %q description is too long", ErrCorrupt, envName)
		}
		for name, meta := range env.Secrets {
			if !ValidSecret(name) {
				return fmt.Errorf("%w: invalid secret name %q in environment %q", ErrCorrupt, name, envName)
			}
			if !ValidSecretID(meta.ID) {
				return fmt.Errorf("%w: invalid secret id %q for %q", ErrCorrupt, meta.ID, name)
			}
			if other, ok := ids[meta.ID]; ok {
				return fmt.Errorf("%w: secret id %q is shared by %q and %q", ErrCorrupt, meta.ID, other, name)
			}
			ids[meta.ID] = name
			if meta.Revision == 0 || meta.Revision > i.Revision {
				return fmt.Errorf("%w: secret %q revision %d for index revision %d", ErrCorrupt, name, meta.Revision, i.Revision)
			}
			if !sort.StringsAreSorted(meta.Fields) {
				return fmt.Errorf("%w: secret %q field names are not sorted", ErrCorrupt, name)
			}
			for index, field := range meta.Fields {
				if !ValidField(field) {
					return fmt.Errorf("%w: invalid field name %q in secret %q", ErrCorrupt, field, name)
				}
				if index > 0 && meta.Fields[index-1] == field {
					return fmt.Errorf("%w: duplicate field %q in secret %q", ErrCorrupt, field, name)
				}
			}
		}
	}
	return nil
}

// Marshal serializes the secret document and enforces the record size limit.
func (d SecretDocument) Marshal() ([]byte, error) {
	if d.Fields == nil {
		d.Fields = map[string]FieldEntry{}
	}
	b, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("marshal secret: %w", err)
	}
	if len(b) > MaxDocumentBytes {
		return nil, ErrDocumentTooLarge
	}
	return b, nil
}

// ParseSecretDocument decodes a plaintext secret and normalizes missing maps.
func ParseSecretDocument(b []byte) (SecretDocument, error) {
	var d SecretDocument
	if err := json.Unmarshal(b, &d); err != nil {
		return SecretDocument{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if d.Fields == nil {
		d.Fields = map[string]FieldEntry{}
	}
	return d, nil
}

// Validate checks the secret against the project/env/id key and record revision.
func (d SecretDocument) Validate(project, env, id string, revision uint64) error {
	if d.Schema != SchemaVersion {
		return fmt.Errorf("%w: %d", ErrSchemaUnsupported, d.Schema)
	}
	if d.Project != project {
		return fmt.Errorf("%w: project %q does not match %q", ErrCorrupt, d.Project, project)
	}
	if !ValidEnv(d.Env) || d.Env != env {
		return fmt.Errorf("%w: environment %q does not match %q", ErrCorrupt, d.Env, env)
	}
	if d.ID != id {
		return fmt.Errorf("%w: secret id %q does not match %q", ErrCorrupt, d.ID, id)
	}
	if d.Revision != revision {
		return fmt.Errorf("%w: secret revision %d does not match %d", ErrCorrupt, d.Revision, revision)
	}
	for field, entry := range d.Fields {
		if !ValidField(field) {
			return fmt.Errorf("%w: invalid field name %q", ErrCorrupt, field)
		}
		if err := ValidateValue(entry.Value); err != nil {
			return fmt.Errorf("%w: field %q: %v", ErrCorrupt, field, err)
		}
	}
	return nil
}

// ValidateValue checks a single field value.
func ValidateValue(v string) error {
	if v == "" {
		return ErrEmptyValue
	}
	if len(v) > MaxValueBytes {
		return ErrValueTooLarge
	}
	return nil
}

// AADIndex binds an index ciphertext to the store, project and revision.
func AADIndex(storeID, project string, revision uint64) []byte {
	return []byte(fmt.Sprintf("ans:v1|%s|project|%s|index|%d", storeID, project, revision))
}

// AADSecret binds a secret ciphertext to the store, project, environment, secret id and revision.
func AADSecret(storeID, project, env, id string, revision uint64) []byte {
	return []byte(fmt.Sprintf("ans:v1|%s|project|%s|env|%s|secret|%s|%d", storeID, project, env, id, revision))
}

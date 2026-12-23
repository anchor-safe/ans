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
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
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
	// Metadata limits.
	MaxDescriptionBytes = 256
	MaxDisplayNameRunes = 256
	MaxOwnerRunes       = 256
	MaxTags             = 32
	MaxTagRunes         = 64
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
	ErrInvalidTag        = errors.New("invalid tag")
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

func validSingleLineText(value string, maxRunes int) bool {
	if !utf8.ValidString(value) {
		return false
	}
	count := 0
	for _, r := range value {
		if unicode.IsControl(r) {
			return false
		}
		count++
	}
	return count <= maxRunes
}

// ValidDisplayName reports whether a display name is empty or valid UTF-8
// single-line text within the metadata limit. Empty values fall back to slug.
func ValidDisplayName(value string) bool {
	return value == "" || validSingleLineText(value, MaxDisplayNameRunes)
}

// ValidOwner reports whether an owner label is empty or valid bounded text.
func ValidOwner(value string) bool {
	return value == "" || validSingleLineText(value, MaxOwnerRunes)
}

// ValidDescription reports whether a description respects the legacy 256-byte
// limit shared with environments.
func ValidDescription(value string) bool {
	return len(value) <= MaxDescriptionBytes
}

// ValidTags reports whether tags fit the metadata limits and contain no
// control characters.
func ValidTags(tags []string) bool {
	if len(tags) > MaxTags {
		return false
	}
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		if tag == "" || !validSingleLineText(tag, MaxTagRunes) {
			return false
		}
		if _, ok := seen[tag]; ok {
			return false
		}
		seen[tag] = struct{}{}
	}
	return true
}

// NormalizeTags trims, deduplicates and sorts tag labels.
func NormalizeTags(tags []string) ([]string, error) {
	if len(tags) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" || !validSingleLineText(tag, MaxTagRunes) {
			return nil, ErrInvalidTag
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	if len(out) > MaxTags {
		return nil, ErrInvalidTag
	}
	sort.Strings(out)
	return out, nil
}

// DisplayNameOrSlug returns the effective display name for a view.
func DisplayNameOrSlug(displayName, slug string) string {
	if displayName != "" {
		return displayName
	}
	return slug
}

// FieldEntry is one named value inside a secret.
type FieldEntry struct {
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SecretMeta is the value-free description of one secret in the project index.
type SecretMeta struct {
	ID          string    `json:"id"`
	Revision    uint64    `json:"revision"`
	UpdatedAt   time.Time `json:"updated_at"`
	Fields      []string  `json:"fields"`
	DisplayName string    `json:"display_name,omitempty"`
	Description string    `json:"description,omitempty"`
	Owner       string    `json:"owner,omitempty"`
	Tags        []string  `json:"tags,omitempty"`
	CreatedAt   time.Time `json:"created_at,omitempty"`
	CreatedBy   string    `json:"created_by,omitempty"`
	UpdatedBy   string    `json:"updated_by,omitempty"`
}

// EnvMeta is one environment in the project index.
type EnvMeta struct {
	Description string                `json:"description,omitempty"`
	CreatedAt   time.Time             `json:"created_at"`
	Secrets     map[string]SecretMeta `json:"secrets"`
	DisplayName string                `json:"display_name,omitempty"`
	Owner       string                `json:"owner,omitempty"`
	Tags        []string              `json:"tags,omitempty"`
	CreatedBy   string                `json:"created_by,omitempty"`
	UpdatedAt   time.Time             `json:"updated_at,omitempty"`
	UpdatedBy   string                `json:"updated_by,omitempty"`
}

// Index is the plaintext project index. It never contains field values.
type Index struct {
	Schema      int                `json:"schema"`
	Project     string             `json:"project"`
	Revision    uint64             `json:"revision"`
	Envs        map[string]EnvMeta `json:"envs"`
	DisplayName string             `json:"display_name,omitempty"`
	Description string             `json:"description,omitempty"`
	Owner       string             `json:"owner,omitempty"`
	Tags        []string           `json:"tags,omitempty"`
	CreatedAt   time.Time          `json:"created_at,omitempty"`
	CreatedBy   string             `json:"created_by,omitempty"`
	UpdatedAt   time.Time          `json:"updated_at,omitempty"`
	UpdatedBy   string             `json:"updated_by,omitempty"`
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
	if !ValidDisplayName(i.DisplayName) || !ValidDescription(i.Description) || !ValidOwner(i.Owner) || !ValidTags(i.Tags) || !ValidOwner(i.CreatedBy) || !ValidOwner(i.UpdatedBy) {
		return fmt.Errorf("%w: invalid project metadata", ErrCorrupt)
	}
	ids := make(map[string]string)
	for envName, env := range i.Envs {
		if !ValidEnv(envName) {
			return fmt.Errorf("%w: invalid environment name %q", ErrCorrupt, envName)
		}
		if !ValidDescription(env.Description) {
			return fmt.Errorf("%w: environment %q description is too long", ErrCorrupt, envName)
		}
		if !ValidDisplayName(env.DisplayName) || !ValidOwner(env.Owner) || !ValidTags(env.Tags) || !ValidOwner(env.CreatedBy) || !ValidOwner(env.UpdatedBy) {
			return fmt.Errorf("%w: environment %q metadata is invalid", ErrCorrupt, envName)
		}
		for name, meta := range env.Secrets {
			if !ValidSecret(name) {
				return fmt.Errorf("%w: invalid secret name %q in environment %q", ErrCorrupt, name, envName)
			}
			if !ValidSecretID(meta.ID) {
				return fmt.Errorf("%w: invalid secret id %q for %q", ErrCorrupt, meta.ID, name)
			}
			if !ValidDisplayName(meta.DisplayName) || !ValidDescription(meta.Description) || !ValidOwner(meta.Owner) || !ValidTags(meta.Tags) || !ValidOwner(meta.CreatedBy) || !ValidOwner(meta.UpdatedBy) {
				return fmt.Errorf("%w: secret %q metadata is invalid", ErrCorrupt, name)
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

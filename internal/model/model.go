// Package model defines the persisted record format and the plaintext document
// inside it, together with the validation rules and the AAD derivation shared by
// the crypto and API layers.
package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"
)

const (
	// RecordVersion is the on-disk record format version.
	RecordVersion = 1
	// DocumentSchema is the plaintext document schema version.
	DocumentSchema = 2
	// AlgTinkAES256GCM identifies the only encryption algorithm used today.
	AlgTinkAES256GCM = "TINK_AES256_GCM"

	// MaxValueBytes is the maximum size of a single field value.
	MaxValueBytes = 64 << 10
	// MaxDocumentBytes is the maximum size of a serialized plaintext document.
	MaxDocumentBytes = 1 << 20
)

var (
	ErrInvalidProject    = errors.New("invalid project name")
	ErrInvalidSecret     = errors.New("invalid secret name")
	ErrInvalidField      = errors.New("invalid field name")
	ErrEmptyValue        = errors.New("value is empty")
	ErrValueTooLarge     = errors.New("value too large")
	ErrDocumentTooLarge  = errors.New("document too large")
	ErrCorrupt           = errors.New("corrupt document")
	ErrSchemaUnsupported = errors.New("unsupported document schema")
)

var (
	projectPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)
	// Secret and field names share one shape; names may not contain "/" or "#".
	namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
)

// ValidProject reports whether name is an acceptable project identifier.
func ValidProject(name string) bool { return projectPattern.MatchString(name) }

// ValidSecret reports whether name is an acceptable secret identifier.
func ValidSecret(name string) bool { return namePattern.MatchString(name) }

// ValidField reports whether name is an acceptable field identifier.
func ValidField(name string) bool { return namePattern.MatchString(name) }

// FieldEntry is one named value inside a secret.
type FieldEntry struct {
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Secret is a named group of fields. It is the authorization unit and carries
// its own revision while the project document owns the CAS/revision boundary.
type Secret struct {
	Revision  uint64                `json:"revision"`
	UpdatedAt time.Time             `json:"updated_at"`
	Fields    map[string]FieldEntry `json:"fields"`
}

// Document is the plaintext content of a project. It never reaches disk.
type Document struct {
	Schema   int               `json:"schema"`
	Project  string            `json:"project"`
	Revision uint64            `json:"revision"`
	Secrets  map[string]Secret `json:"secrets"`
}

// Record is the only project representation that is persisted.
type Record struct {
	V          int    `json:"v"`
	Alg        string `json:"alg"`
	Revision   uint64 `json:"revision"`
	Ciphertext []byte `json:"ciphertext"`
}

// NewDocument returns an empty document at revision 1.
func NewDocument(project string) Document {
	return Document{
		Schema:   DocumentSchema,
		Project:  project,
		Revision: 1,
		Secrets:  map[string]Secret{},
	}
}

// NewSecret returns an empty secret at revision 1.
func NewSecret(now time.Time) Secret {
	return Secret{
		Revision:  1,
		UpdatedAt: now.UTC(),
		Fields:    map[string]FieldEntry{},
	}
}

// Marshal serializes the document and enforces the size limit.
func (d Document) Marshal() ([]byte, error) {
	if d.Secrets == nil {
		d.Secrets = map[string]Secret{}
	}
	for name, secret := range d.Secrets {
		if secret.Fields == nil {
			secret.Fields = map[string]FieldEntry{}
			d.Secrets[name] = secret
		}
	}
	b, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("marshal document: %w", err)
	}
	if len(b) > MaxDocumentBytes {
		return nil, ErrDocumentTooLarge
	}
	return b, nil
}

// ParseDocument decodes a plaintext document and normalizes missing maps.
func ParseDocument(b []byte) (Document, error) {
	var d Document
	if err := json.Unmarshal(b, &d); err != nil {
		return Document{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if d.Secrets == nil {
		d.Secrets = map[string]Secret{}
	}
	for name, secret := range d.Secrets {
		if secret.Fields == nil {
			secret.Fields = map[string]FieldEntry{}
			d.Secrets[name] = secret
		}
	}
	return d, nil
}

// Validate checks that the document is internally consistent with the record
// key and revision it was decrypted for. A schema other than 2 is reported as
// ErrSchemaUnsupported so the API can fail closed without a compatibility path.
func (d Document) Validate(project string, revision uint64) error {
	if d.Schema != DocumentSchema {
		return fmt.Errorf("%w: %d", ErrSchemaUnsupported, d.Schema)
	}
	if d.Project != project {
		return fmt.Errorf("%w: project %q does not match %q", ErrCorrupt, d.Project, project)
	}
	if d.Revision != revision {
		return fmt.Errorf("%w: revision %d does not match %d", ErrCorrupt, d.Revision, revision)
	}
	for name, secret := range d.Secrets {
		if !ValidSecret(name) {
			return fmt.Errorf("%w: invalid secret name %q", ErrCorrupt, name)
		}
		if secret.Revision == 0 || secret.Revision > d.Revision {
			return fmt.Errorf("%w: secret %q has revision %d for document revision %d", ErrCorrupt, name, secret.Revision, d.Revision)
		}
		for field, entry := range secret.Fields {
			if !ValidField(field) {
				return fmt.Errorf("%w: invalid field name %q in secret %q", ErrCorrupt, field, name)
			}
			if err := ValidateValue(entry.Value); err != nil {
				return fmt.Errorf("%w: secret %q field %q: %v", ErrCorrupt, name, field, err)
			}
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

// AAD returns the associated data that binds a ciphertext to the store, project
// and revision it was created for.
func AAD(storeID, project string, revision uint64) []byte {
	return []byte(fmt.Sprintf("ans:v1|%s|%s|%d", storeID, project, revision))
}

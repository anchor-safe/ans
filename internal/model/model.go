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
	DocumentSchema = 1
	// AlgTinkAES256GCM identifies the only encryption algorithm used today.
	AlgTinkAES256GCM = "TINK_AES256_GCM"

	// MaxValueBytes is the maximum size of a single field value.
	MaxValueBytes = 64 << 10
	// MaxDocumentBytes is the maximum size of a serialized plaintext document.
	MaxDocumentBytes = 1 << 20
)

var (
	ErrInvalidProject   = errors.New("invalid project name")
	ErrInvalidField     = errors.New("invalid field name")
	ErrEmptyValue       = errors.New("value is empty")
	ErrValueTooLarge    = errors.New("value too large")
	ErrDocumentTooLarge = errors.New("document too large")
	ErrCorrupt          = errors.New("corrupt document")
)

var (
	projectPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)
	fieldPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
)

// ValidProject reports whether name is an acceptable project identifier.
func ValidProject(name string) bool { return projectPattern.MatchString(name) }

// ValidField reports whether name is an acceptable field identifier.
func ValidField(name string) bool { return fieldPattern.MatchString(name) }

// FieldEntry is one named secret inside a project document.
type FieldEntry struct {
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Document is the plaintext content of a project. It never reaches disk.
type Document struct {
	Schema   int                   `json:"schema"`
	Project  string                `json:"project"`
	Revision uint64                `json:"revision"`
	Fields   map[string]FieldEntry `json:"fields"`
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
		Fields:   map[string]FieldEntry{},
	}
}

// Marshal serializes the document and enforces the size limit.
func (d Document) Marshal() ([]byte, error) {
	if d.Fields == nil {
		d.Fields = map[string]FieldEntry{}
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

// ParseDocument decodes a plaintext document and normalizes a missing field map.
func ParseDocument(b []byte) (Document, error) {
	var d Document
	if err := json.Unmarshal(b, &d); err != nil {
		return Document{}, fmt.Errorf("%w: %v", ErrCorrupt, err)
	}
	if d.Fields == nil {
		d.Fields = map[string]FieldEntry{}
	}
	return d, nil
}

// Validate checks that the document is internally consistent with the record
// key and revision it was decrypted for.
func (d Document) Validate(project string, revision uint64) error {
	if d.Schema != DocumentSchema {
		return fmt.Errorf("%w: unsupported schema %d", ErrCorrupt, d.Schema)
	}
	if d.Project != project {
		return fmt.Errorf("%w: project %q does not match %q", ErrCorrupt, d.Project, project)
	}
	if d.Revision != revision {
		return fmt.Errorf("%w: revision %d does not match %d", ErrCorrupt, d.Revision, revision)
	}
	for name, entry := range d.Fields {
		if !ValidField(name) {
			return fmt.Errorf("%w: invalid field name %q", ErrCorrupt, name)
		}
		if err := ValidateValue(entry.Value); err != nil {
			return fmt.Errorf("%w: field %q: %v", ErrCorrupt, name, err)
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

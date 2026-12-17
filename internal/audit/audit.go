// Package audit emits one JSON event per operation. Events describe what was
// accessed and by whom, never the secret value itself.
package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"sync"
	"time"
)

// Event is a single audit record. It deliberately has no value field.
type Event struct {
	Time             string   `json:"ts"`
	RequestID        string   `json:"request_id,omitempty"`
	Op               string   `json:"op"`
	Application      string   `json:"application,omitempty"`
	AppNamespace     string   `json:"app_namespace,omitempty"`
	Caller           string   `json:"caller,omitempty"`
	CallerID         string   `json:"caller_id,omitempty"`
	Project          string   `json:"project,omitempty"`
	Env              string   `json:"env,omitempty"`
	Secret           string   `json:"secret,omitempty"`
	SourceProject    string   `json:"source_project,omitempty"`
	SourceEnv        string   `json:"source_env,omitempty"`
	SourceSecret     string   `json:"source_secret,omitempty"`
	Secrets          []string `json:"secrets,omitempty"`
	Field            string   `json:"field,omitempty"`
	Fields           []string `json:"fields,omitempty"`
	Decision         string   `json:"decision"`
	Revision         uint64   `json:"revision,omitempty"`
	CiphertextSHA256 string   `json:"ciphertext_sha256,omitempty"`
	DurationMS       int64    `json:"duration_ms"`
}

// Record is one stored audit event with its replicated sequence number.
type Record struct {
	ID uint64 `json:"id"`
	Event
}

// Retention bounds the replicated audit log.
type Retention struct {
	MaxEvents int
	MaxAge    time.Duration
}

// ListOptions filters and pages the audit log. BeforeID is exclusive.
type ListOptions struct {
	BeforeID  uint64
	Limit     int
	Op        string
	Decision  string
	Caller    string
	CallerID  string
	Project   string
	Env       string
	Secret    string
	RequestID string
	From      time.Time
	To        time.Time
}

// ListResult is one page of newest-first audit records. NextBeforeID is zero
// when there are no older matching records.
type ListResult struct {
	Records      []Record
	NextBeforeID uint64
}

const (
	// DefaultListLimit is the API page size when none is requested.
	DefaultListLimit = 100
	// MaxListLimit caps one audit page.
	MaxListLimit = 500
)

// Normalize applies the default and maximum page size.
func (o ListOptions) Normalize() ListOptions {
	if o.Limit <= 0 {
		o.Limit = DefaultListLimit
	}
	if o.Limit > MaxListLimit {
		o.Limit = MaxListLimit
	}
	return o
}

// Match reports whether r satisfies every non-empty filter.
func (o ListOptions) Match(r Record) bool {
	if o.BeforeID > 0 && r.ID >= o.BeforeID {
		return false
	}
	if o.Op != "" && r.Op != o.Op {
		return false
	}
	if o.Decision != "" && r.Decision != o.Decision {
		return false
	}
	if o.Caller != "" && r.Caller != o.Caller {
		return false
	}
	if o.CallerID != "" && r.CallerID != o.CallerID {
		return false
	}
	if o.Project != "" && r.Project != o.Project {
		return false
	}
	if o.Env != "" && r.Env != o.Env {
		return false
	}
	if o.Secret != "" && r.Secret != o.Secret {
		return false
	}
	if o.RequestID != "" && r.RequestID != o.RequestID {
		return false
	}
	if o.From.IsZero() && o.To.IsZero() {
		return true
	}
	ts, err := time.Parse(time.RFC3339Nano, r.Time)
	if err != nil {
		return false
	}
	if !o.From.IsZero() && ts.Before(o.From) {
		return false
	}
	if !o.To.IsZero() && ts.After(o.To) {
		return false
	}
	return true
}

// Logger serializes events as newline-delimited JSON.
type Logger struct {
	mu  sync.Mutex
	enc *json.Encoder
	now func() time.Time
}

// New returns a logger writing to w.
func New(w io.Writer) *Logger {
	return &Logger{enc: json.NewEncoder(w), now: time.Now}
}

// Emit writes one event. A zero time is filled with the current UTC time.
func (l *Logger) Emit(e Event) error {
	if e.Time == "" {
		e.Time = l.now().UTC().Format(time.RFC3339Nano)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.enc.Encode(e)
}

// Fingerprint returns a short, stable identifier for a bearer token so audit
// events can distinguish callers without recording the token.
func Fingerprint(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])[:8]
}

// Digest returns the hex SHA-256 of b.
func Digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

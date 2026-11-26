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
	Caller           string   `json:"caller,omitempty"`
	CallerID         string   `json:"caller_id,omitempty"`
	Project          string   `json:"project,omitempty"`
	Secret           string   `json:"secret,omitempty"`
	Secrets          []string `json:"secrets,omitempty"`
	Field            string   `json:"field,omitempty"`
	Fields           []string `json:"fields,omitempty"`
	Decision         string   `json:"decision"`
	Revision         uint64   `json:"revision,omitempty"`
	CiphertextSHA256 string   `json:"ciphertext_sha256,omitempty"`
	DurationMS       int64    `json:"duration_ms"`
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

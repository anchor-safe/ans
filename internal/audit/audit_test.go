package audit

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestEmitWritesOneValueFreeJSONEvent(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf)

	err := logger.Emit(Event{
		RequestID:        "req-1",
		Op:               "put",
		Caller:           Fingerprint("token-1"),
		Project:          "payments",
		Field:            "db-password",
		Decision:         "allow",
		Revision:         3,
		CiphertextSHA256: Digest([]byte("ciphertext")),
		DurationMS:       2,
	})
	if err != nil {
		t.Fatalf("Emit: %v", err)
	}

	line := strings.TrimSuffix(buf.String(), "\n")
	if strings.Contains(line, "\n") {
		t.Fatalf("expected a single line, got %q", buf.String())
	}

	var raw map[string]any
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		t.Fatalf("event is not valid JSON: %v", err)
	}
	if _, ok := raw["value"]; ok {
		t.Fatal("audit event must not carry a value field")
	}
	if raw["op"] != "put" || raw["project"] != "payments" || raw["decision"] != "allow" {
		t.Fatalf("unexpected event: %v", raw)
	}
	if raw["ts"] == "" || raw["ts"] == nil {
		t.Fatal("timestamp missing")
	}
}

func TestFingerprint(t *testing.T) {
	a := Fingerprint("token-a")
	b := Fingerprint("token-b")
	if len(a) != 8 {
		t.Fatalf("fingerprint length = %d", len(a))
	}
	if a == b {
		t.Fatal("different tokens must have different fingerprints")
	}
	if a != Fingerprint("token-a") {
		t.Fatal("fingerprint must be stable")
	}
}

func TestDigest(t *testing.T) {
	if Digest(nil) != Digest([]byte{}) {
		t.Fatal("digest of empty input must be stable")
	}
	if Digest([]byte("a")) == Digest([]byte("b")) {
		t.Fatal("different input must digest differently")
	}
}

func TestEmitIncludesCallerIdentity(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf)
	if err := logger.Emit(Event{Op: "reveal", Caller: "alice", CallerID: "id-1", Decision: "allow"}); err != nil {
		t.Fatalf("Emit: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if raw["caller"] != "alice" || raw["caller_id"] != "id-1" {
		t.Fatalf("event = %v", raw)
	}
	if _, ok := raw["value"]; ok {
		t.Fatal("audit event carries a value")
	}
}

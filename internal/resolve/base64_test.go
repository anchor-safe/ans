package resolve

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
)

func TestBase64AwareSubstitution(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("ans:payments/dev/main#db-password"))
	backend := &stubBackend{values: map[string]string{"payments/dev/main#db-password": "s3cr3t"}}
	resolver := &Resolver{Backend: backend}
	input := []byte("data:\n  password: " + encoded + "\n")

	out, err := resolver.Process(context.Background(), input)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	field := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(out)), "data:"))
	field = strings.TrimSpace(strings.TrimPrefix(field, "password:"))
	decoded, err := base64.StdEncoding.DecodeString(field)
	if err != nil {
		t.Fatalf("output is not base64: %q (%v)", field, err)
	}
	if string(decoded) != "s3cr3t" {
		t.Fatalf("decoded = %q", decoded)
	}
	if backend.calls != 1 || len(backend.refs) != 1 {
		t.Fatalf("backend calls=%d refs=%+v", backend.calls, backend.refs)
	}
}

func TestBase64WithoutReferenceIsUntouched(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("hello world"))
	backend := &stubBackend{values: map[string]string{}}
	resolver := &Resolver{Backend: backend}
	input := []byte("data:\n  message: " + encoded + "\n")

	out, err := resolver.Process(context.Background(), input)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if string(out) != string(input) {
		t.Fatalf("unrelated base64 changed:\n%s", out)
	}
	if backend.calls != 0 {
		t.Fatalf("backend called %d times", backend.calls)
	}
}

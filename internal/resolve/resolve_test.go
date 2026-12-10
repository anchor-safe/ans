package resolve

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestProcessResolvesOneBatch(t *testing.T) {
	backend := &stubBackend{values: map[string]string{
		"payments/dev/main#db-password": "s3cr3t",
		"payments/dev/main#db-host":     "db.internal",
	}}
	resolver := &Resolver{Backend: backend}
	input := []byte("apiVersion: v1\nkind: ConfigMap\ndata:\n  password: ans:payments/dev/main#db-password\n  host: ans:payments/dev/main#db-host\n")

	out, err := resolver.Process(context.Background(), input)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if backend.calls != 1 {
		t.Fatalf("backend calls = %d, want 1", backend.calls)
	}
	if len(backend.refs) != 2 {
		t.Fatalf("refs = %+v", backend.refs)
	}
	text := string(out)
	if !strings.Contains(text, "password: s3cr3t") || !strings.Contains(text, "host: db.internal") {
		t.Fatalf("output:\n%s", text)
	}
	if strings.Contains(text, "ans:") {
		t.Fatalf("unresolved reference left:\n%s", text)
	}
}

func TestProcessMissingValueEmitsNothing(t *testing.T) {
	backend := &stubBackend{values: map[string]string{"payments/dev/main#db-password": "s3cr3t"}}
	resolver := &Resolver{Backend: backend}
	input := []byte("data:\n  a: ans:payments/dev/main#db-password\n  b: ans:payments/dev/main#missing\n")

	out, err := resolver.Process(context.Background(), input)
	if out != nil {
		t.Fatalf("output must be nil on failure, got %q", out)
	}
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeReferenceNotFound {
		t.Fatalf("got %v", err)
	}
	if len(typed.Missing) != 1 || typed.Missing[0] != "payments/dev/main#missing" {
		t.Fatalf("missing = %v", typed.Missing)
	}
}

func TestProcessTooManyReferences(t *testing.T) {
	backend := &stubBackend{values: map[string]string{}}
	resolver := &Resolver{Backend: backend, MaxRefs: 2}
	input := []byte("a: ans:p/dev/main#a\nb: ans:p/dev/main#b\nc: ans:p/dev/main#c\n")
	out, err := resolver.Process(context.Background(), input)
	if out != nil {
		t.Fatal("output must be nil")
	}
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeTooManyReferences {
		t.Fatalf("got %v", err)
	}
	if backend.calls != 0 {
		t.Fatal("backend must not be called")
	}
}

func TestProcessEmptyInput(t *testing.T) {
	backend := &stubBackend{}
	resolver := &Resolver{Backend: backend}
	out, err := resolver.Process(context.Background(), nil)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if len(out) != 0 || backend.calls != 0 {
		t.Fatalf("out=%q calls=%d", out, backend.calls)
	}
}

func TestProcessBackendError(t *testing.T) {
	backend := &stubBackend{err: fmt.Errorf("connection refused")}
	resolver := &Resolver{Backend: backend}
	_, err := resolver.Process(context.Background(), []byte("a: ans:p/dev/main#f\n"))
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeBackendUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestProcessTypedBackendErrorPassesThrough(t *testing.T) {
	backend := &stubBackend{err: &Error{Code: CodeUnauthenticated, Message: "bad token"}}
	resolver := &Resolver{Backend: backend}
	_, err := resolver.Process(context.Background(), []byte("a: ans:p/dev/main#f\n"))
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeUnauthenticated {
		t.Fatalf("got %v", err)
	}
}

func TestProcessEscapedReference(t *testing.T) {
	backend := &stubBackend{values: map[string]string{}}
	resolver := &Resolver{Backend: backend}
	out, err := resolver.Process(context.Background(), []byte("a: \\ans:p/dev/main#f\n"))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if !strings.Contains(string(out), "a: ans:p/dev/main#f") {
		t.Fatalf("output:\n%s", out)
	}
	if backend.calls != 0 {
		t.Fatal("backend must not be called for an escaped reference")
	}
}

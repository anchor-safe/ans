package resolve

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type stubBackend struct {
	values map[string]string
	calls  int
	refs   []Ref
	err    error
}

func (s *stubBackend) Resolve(_ context.Context, refs []Ref) (map[string]string, error) {
	s.calls++
	s.refs = refs
	if s.err != nil {
		return nil, s.err
	}
	return s.values, nil
}

func annotatedStream(t *testing.T, body string) []byte {
	t.Helper()
	return []byte("apiVersion: v1\nkind: Secret\nmetadata:\n  annotations:\n    anchor-safe.github.io/project: payments\n    anchor-safe.github.io/env: dev\n" + body)
}

func TestGenericPlaceholderResolves(t *testing.T) {
	backend := &stubBackend{values: map[string]string{"payments/dev/main#db-password": "s3cr3t"}}
	resolver := &Resolver{Backend: backend}
	out, err := resolver.Process(context.Background(), annotatedStream(t, "data:\n  password: <main#db-password>\n"))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if !strings.Contains(string(out), "password: s3cr3t") {
		t.Fatalf("output:\n%s", out)
	}
	if len(backend.refs) != 1 || backend.refs[0].Key() != "payments/dev/main#db-password" {
		t.Fatalf("refs = %+v", backend.refs)
	}
}

func TestGenericPlaceholderWithOp(t *testing.T) {
	backend := &stubBackend{values: map[string]string{"payments/dev/main#db-password": "s3cr3t"}}
	resolver := &Resolver{Backend: backend}
	out, err := resolver.Process(context.Background(), annotatedStream(t, "data:\n  password: <main#db-password|b64>\n"))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if !strings.Contains(string(out), "password: czNjcjN0") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestGenericPlaceholderIgnoredWithoutAnnotation(t *testing.T) {
	backend := &stubBackend{values: map[string]string{"payments/dev/main#db-password": "s3cr3t"}}
	resolver := &Resolver{Backend: backend}
	input := []byte("data:\n  password: <main#db-password>\n")
	out, err := resolver.Process(context.Background(), input)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if string(out) != string(input) {
		t.Fatalf("unannotated document changed:\n%s", out)
	}
	if backend.calls != 0 {
		t.Fatalf("backend called %d times", backend.calls)
	}
}

func TestGenericEscapeAndNonMatching(t *testing.T) {
	backend := &stubBackend{values: map[string]string{"payments/dev/main#db-password": "s3cr3t"}}
	resolver := &Resolver{Backend: backend}
	body := "data:\n  literal: \\<main#db-password>\n  prose: <not a placeholder>\n  resolved: <main#db-password>\n"
	out, err := resolver.Process(context.Background(), annotatedStream(t, body))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	text := string(out)
	if !strings.Contains(text, "literal: <main#db-password>") {
		t.Fatalf("escape not honored:\n%s", text)
	}
	if !strings.Contains(text, "prose: <not a placeholder>") {
		t.Fatalf("non-matching text changed:\n%s", text)
	}
	if !strings.Contains(text, "resolved: s3cr3t") {
		t.Fatalf("reference not resolved:\n%s", text)
	}
}

func TestGenericBadOperationFails(t *testing.T) {
	backend := &stubBackend{values: map[string]string{"payments/dev/main#db-password": "s3cr3t"}}
	resolver := &Resolver{Backend: backend}
	_, err := resolver.Process(context.Background(), annotatedStream(t, "data:\n  password: <main#db-password|nope>\n"))
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeUnsupportedOp {
		t.Fatalf("got %v", err)
	}
}

func TestGenericMissingValueFails(t *testing.T) {
	backend := &stubBackend{values: map[string]string{}}
	resolver := &Resolver{Backend: backend}
	_, err := resolver.Process(context.Background(), annotatedStream(t, "data:\n  password: <main#db-password>\n"))
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeReferenceNotFound {
		t.Fatalf("got %v", err)
	}
}

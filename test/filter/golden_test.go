package filter_test

import (
	"context"
	"os"
	"testing"

	"github.com/anchor-safe/ans/internal/resolve"
)

type mapBackend map[string]string

func (m mapBackend) Resolve(context.Context, []resolve.Ref) (map[string]string, error) {
	return m, nil
}

func TestGolden(t *testing.T) {
	input, err := os.ReadFile("testdata/input.yaml")
	if err != nil {
		t.Fatalf("read input: %v", err)
	}
	want, err := os.ReadFile("testdata/expected.yaml")
	if err != nil {
		t.Fatalf("read expected: %v", err)
	}

	resolver := &resolve.Resolver{Backend: mapBackend{
		"payments/main#db-password": "s3cr3t",
		"payments/main#db-host":     "db.internal",
		"payments/main#token":       "abc",
		"payments/main#bundle":      `{"db":{"host":"h"}}`,
		"payments/main#dsn":         "a;b;c",
	}}
	got, err := resolver.Process(context.Background(), input)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

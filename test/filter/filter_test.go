package filter_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/anchor-safe/ans/internal/client"
	"github.com/anchor-safe/ans/internal/resolve"
)

const token = "filter-test-token-0123456789"

type httpBackend struct {
	client *client.Client
}

func (b httpBackend) Resolve(ctx context.Context, refs []resolve.Ref) (map[string]string, error) {
	request := make([]client.Ref, 0, len(refs))
	for _, ref := range refs {
		request = append(request, client.Ref{Project: ref.Project, Secret: ref.Secret, Field: ref.Field})
	}
	values, err := b.client.Resolve(ctx, request)
	if err != nil {
		var apiErr *client.Error
		if errors.As(err, &apiErr) {
			switch apiErr.Status {
			case http.StatusUnauthorized:
				return nil, &resolve.Error{Code: resolve.CodeUnauthenticated}
			case http.StatusForbidden:
				return nil, &resolve.Error{Code: resolve.CodeForbidden, Forbidden: details(apiErr.Details, "forbidden")}
			case http.StatusNotFound:
				return nil, &resolve.Error{Code: resolve.CodeReferenceNotFound, Missing: details(apiErr.Details, "missing")}
			}
		}
		return nil, &resolve.Error{Code: resolve.CodeBackendUnavailable, Message: err.Error()}
	}
	return values, nil
}

func details(raw map[string]any, key string) []string {
	items, ok := raw[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if value, ok := item.(string); ok {
			out = append(out, value)
		}
	}
	return out
}

func newBackend(t *testing.T, status int, body any) (*httptest.Server, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Errorf("authorization = %q", got)
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestOneCallForManyReferences(t *testing.T) {
	srv, calls := newBackend(t, http.StatusOK, map[string]any{
		"revisions": map[string]uint64{"payments": 3},
		"values":    map[string]string{"payments/dev/main#a": "one", "payments/dev/main#b": "two"},
	})
	c, err := client.New(srv.URL, token)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	resolver := &resolve.Resolver{Backend: httpBackend{client: c}}
	out, err := resolver.Process(context.Background(), []byte("x: ans:payments/dev/main#a\ny: ans:payments/dev/main#b\nz: ans:payments/dev/main#a\n"))
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if atomic.LoadInt32(calls) != 1 {
		t.Fatalf("backend calls = %d, want 1", *calls)
	}
	if string(out) != "x: one\ny: two\nz: one\n" {
		t.Fatalf("output = %q", out)
	}
}

func TestMissingReferenceMapsToNotFound(t *testing.T) {
	srv, _ := newBackend(t, http.StatusNotFound, map[string]any{
		"error": map[string]any{"code": "not_found", "details": map[string]any{"missing": []string{"payments/dev/main#missing"}}},
	})
	c, err := client.New(srv.URL, token)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	resolver := &resolve.Resolver{Backend: httpBackend{client: c}}
	out, err := resolver.Process(context.Background(), []byte("a: ans:payments/dev/main#missing\n"))
	if out != nil {
		t.Fatalf("output must be nil, got %q", out)
	}
	var typed *resolve.Error
	if !errors.As(err, &typed) || typed.Code != resolve.CodeReferenceNotFound {
		t.Fatalf("got %v", err)
	}
	if len(typed.Missing) != 1 || typed.Missing[0] != "payments/dev/main#missing" {
		t.Fatalf("missing = %v", typed.Missing)
	}
}

func TestUnauthenticatedMapsToTypedError(t *testing.T) {
	srv, _ := newBackend(t, http.StatusUnauthorized, map[string]any{
		"error": map[string]any{"code": "unauthenticated"},
	})
	c, err := client.New(srv.URL, token)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	resolver := &resolve.Resolver{Backend: httpBackend{client: c}}
	_, err = resolver.Process(context.Background(), []byte("a: ans:payments/dev/main#f\n"))
	var typed *resolve.Error
	if !errors.As(err, &typed) || typed.Code != resolve.CodeUnauthenticated {
		t.Fatalf("got %v", err)
	}
}

func TestUnreachableBackendFailsClosed(t *testing.T) {
	srv, _ := newBackend(t, http.StatusOK, map[string]any{})
	url := srv.URL
	srv.Close()
	c, err := client.New(url, token)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	resolver := &resolve.Resolver{Backend: httpBackend{client: c}}
	out, err := resolver.Process(context.Background(), []byte("a: ans:payments/dev/main#f\n"))
	if out != nil {
		t.Fatalf("output = %q", out)
	}
	var typed *resolve.Error
	if !errors.As(err, &typed) || typed.Code != resolve.CodeBackendUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestInvalidOperationNeverCallsBackend(t *testing.T) {
	srv, calls := newBackend(t, http.StatusOK, map[string]any{})
	c, err := client.New(srv.URL, token)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	resolver := &resolve.Resolver{Backend: httpBackend{client: c}}
	out, err := resolver.Process(context.Background(), []byte("a: ans:payments/dev/main#f|nope\n"))
	if out != nil {
		t.Fatalf("output = %q", out)
	}
	var typed *resolve.Error
	if !errors.As(err, &typed) || typed.Code != resolve.CodeUnsupportedOp {
		t.Fatalf("got %v", err)
	}
	if atomic.LoadInt32(calls) != 0 {
		t.Fatalf("backend was called %d times", *calls)
	}
}

func TestForbiddenMapsToTypedError(t *testing.T) {
	srv, _ := newBackend(t, http.StatusForbidden, map[string]any{
		"error": map[string]any{
			"code":    "forbidden",
			"message": "access to one or more references is denied",
			"details": map[string]any{"forbidden": []string{"payments/dev/private#a"}},
		},
	})
	c, err := client.New(srv.URL, token)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	resolver := &resolve.Resolver{Backend: httpBackend{client: c}}
	out, err := resolver.Process(context.Background(), []byte("a: ans:payments/dev/private#a\n"))
	if out != nil {
		t.Fatalf("output must be nil, got %q", out)
	}
	var typed *resolve.Error
	if !errors.As(err, &typed) || typed.Code != resolve.CodeForbidden {
		t.Fatalf("got %v", err)
	}
	if len(typed.Forbidden) != 1 || typed.Forbidden[0] != "payments/dev/private#a" {
		t.Fatalf("forbidden = %v", typed.Forbidden)
	}
}

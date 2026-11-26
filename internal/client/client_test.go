package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPutAndGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization header = %q", got)
		}
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/projects/payments/fields/db-password":
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "field": "db-password", "revision": 2})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments/fields/db-password":
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "field": "db-password", "value": "s3cr3t", "revision": 2})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, "test-token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	rev, err := c.PutField(ctx, "payments", "db-password", "s3cr3t")
	if err != nil {
		t.Fatalf("PutField: %v", err)
	}
	if rev != 2 {
		t.Fatalf("revision = %d", rev)
	}

	value, rev, err := c.GetField(ctx, "payments", "db-password")
	if err != nil {
		t.Fatalf("GetField: %v", err)
	}
	if value != "s3cr3t" || rev != 2 {
		t.Fatalf("got %q at revision %d", value, rev)
	}
}

func TestResolveSendsRefs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Refs []map[string]string `json:"refs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode refs: %v", err)
		}
		if len(body.Refs) != 2 {
			t.Errorf("refs = %d", len(body.Refs))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"revisions": map[string]uint64{"payments": 3},
			"values":    map[string]string{"payments#a": "1", "payments#b": "2"},
		})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	values, err := c.Resolve(context.Background(), []Ref{{Project: "payments", Field: "a"}, {Project: "payments", Field: "b"}})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if values["payments#a"] != "1" || values["payments#b"] != "2" {
		t.Fatalf("values = %v", values)
	}
}

func TestErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    "not_found",
				"message": "field not found",
				"details": map[string]any{"missing": []string{"payments#x"}},
			},
		})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, _, err = c.GetField(context.Background(), "payments", "x")
	if err == nil {
		t.Fatal("expected an error")
	}
	if !IsNotFound(err) {
		t.Fatalf("IsNotFound(%v) = false", err)
	}
	var apiErr *Error
	if !asError(err, &apiErr) {
		t.Fatalf("not an *Error: %T", err)
	}
	if apiErr.Code != "not_found" || apiErr.Status != 404 {
		t.Fatalf("unexpected error: %+v", apiErr)
	}
}

func TestNewRejectsBadURL(t *testing.T) {
	for _, base := range []string{"", "not-a-url", "/relative"} {
		if _, err := New(base, "token"); err == nil {
			t.Fatalf("expected %q to be rejected", base)
		}
	}
}

func asError(err error, target **Error) bool {
	e, ok := err.(*Error)
	if ok {
		*target = e
	}
	return ok
}

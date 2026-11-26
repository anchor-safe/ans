package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPutAndGetField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization header = %q", got)
		}
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/projects/payments/secrets/main/fields/db-password":
			_ = json.NewEncoder(w).Encode(map[string]any{"project_revision": 3, "secret_revision": 2})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments/secrets/main/fields/db-password":
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "secret": "main", "field": "db-password", "value": "s3cr3t", "revision": 2, "project_revision": 3})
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

	projectRev, secretRev, err := c.PutField(ctx, "payments", "main", "db-password", "s3cr3t")
	if err != nil {
		t.Fatalf("PutField: %v", err)
	}
	if projectRev != 3 || secretRev != 2 {
		t.Fatalf("revisions = %d/%d", projectRev, secretRev)
	}

	value, rev, err := c.GetField(ctx, "payments", "main", "db-password")
	if err != nil {
		t.Fatalf("GetField: %v", err)
	}
	if value != "s3cr3t" || rev != 2 {
		t.Fatalf("got %q at revision %d", value, rev)
	}
}

func TestSecretAndProjectMethods(t *testing.T) {
	var putSecretBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "payments", "revision": 1})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"project": "payments", "revision": 4,
				"secrets": map[string]any{"main": map[string]any{"revision": 2, "fields": []string{"a"}}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/payments/secrets":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "secret": "main", "revision": 1, "project_revision": 2})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/payments/secrets/main":
			_ = json.NewEncoder(w).Encode(map[string]any{"project": "payments", "secret": "main", "revision": 2, "project_revision": 4, "fields": map[string]string{"a": "one"}})
		case r.Method == http.MethodPut && r.URL.Path == "/v1/projects/payments/secrets/main":
			_ = json.NewDecoder(r.Body).Decode(&putSecretBody)
			_ = json.NewEncoder(w).Encode(map[string]any{"project_revision": 5, "secret_revision": 3})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/projects/payments/secrets/main":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/projects/payments":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	rev, err := c.CreateProject(ctx, "payments")
	if err != nil || rev != 1 {
		t.Fatalf("CreateProject: %d %v", rev, err)
	}
	project, err := c.GetProject(ctx, "payments")
	if err != nil {
		t.Fatalf("GetProject: %v", err)
	}
	if project.Revision != 4 || project.Secrets["main"].Revision != 2 || len(project.Secrets["main"].Fields) != 1 {
		t.Fatalf("project = %+v", project)
	}
	secretRev, projectRev, err := c.CreateSecret(ctx, "payments", "main")
	if err != nil || secretRev != 1 || projectRev != 2 {
		t.Fatalf("CreateSecret: %d/%d %v", secretRev, projectRev, err)
	}
	secret, err := c.GetSecret(ctx, "payments", "main")
	if err != nil || secret.Fields["a"] != "one" || secret.Revision != 2 {
		t.Fatalf("GetSecret: %+v %v", secret, err)
	}
	projectRev, secretRev, err = c.PutSecret(ctx, "payments", "main", 2, map[string]string{"a": "b"})
	if err != nil || projectRev != 5 || secretRev != 3 {
		t.Fatalf("PutSecret: %d/%d %v", projectRev, secretRev, err)
	}
	if putSecretBody["if_revision"] != float64(2) {
		t.Fatalf("if_revision body = %v", putSecretBody)
	}
	if err := c.DeleteSecret(ctx, "payments", "main"); err != nil {
		t.Fatalf("DeleteSecret: %v", err)
	}
	if err := c.DeleteProject(ctx, "payments"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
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
		if body.Refs[0]["secret"] != "main" || body.Refs[0]["field"] != "a" {
			t.Errorf("first ref = %v", body.Refs[0])
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"revisions": map[string]uint64{"payments/main": 3},
			"values":    map[string]string{"payments/main#a": "1", "payments/main#b": "2"},
		})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	values, err := c.Resolve(context.Background(), []Ref{
		{Project: "payments", Secret: "main", Field: "a"},
		{Project: "payments", Secret: "main", Field: "b"},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if values["payments/main#a"] != "1" || values["payments/main#b"] != "2" {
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
				"details": map[string]any{"missing": []string{"payments/main#x"}},
			},
		})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, _, err = c.GetField(context.Background(), "payments", "main", "x")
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

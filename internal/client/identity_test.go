package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIdentityClient(t *testing.T) {
	var sawCreateBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer admin-token" {
			t.Errorf("authorization = %q", got)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/me":
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "alice", "root": false, "admin": false, "bindings": map[string]string{"payments": "viewer"}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/identities":
			_ = json.NewEncoder(w).Encode(map[string]any{"identities": []map[string]any{{"id": "id-1", "name": "alice", "admin": false, "bindings": map[string]string{"payments": "viewer"}}}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/identities":
			_ = json.NewDecoder(r.Body).Decode(&sawCreateBody)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "id-2", "name": "bob", "admin": false, "can_register_apps": true, "bindings": map[string]string{"payments": "editor"}, "token": "ans_secret_value"})
		case r.Method == http.MethodPut && r.URL.Path == "/v1/identities/id-2":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "id-2", "name": "bob2", "admin": true, "bindings": map[string]string{}})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/identities/id-2":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "not_found"}})
		}
	}))
	defer srv.Close()

	c, err := New(srv.URL, "admin-token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	me, err := c.Me(ctx)
	if err != nil || me.Name != "alice" || me.Bindings["payments"] != "viewer" {
		t.Fatalf("Me: %+v %v", me, err)
	}
	list, err := c.ListIdentities(ctx)
	if err != nil || len(list) != 1 || list[0].ID != "id-1" {
		t.Fatalf("ListIdentities: %+v %v", list, err)
	}

	created, err := c.CreateIdentityWithCapabilities(ctx, "bob", false, true, map[string]string{"payments": "editor"}, nil)
	if err != nil {
		t.Fatalf("CreateIdentity: %v", err)
	}
	if created.ID != "id-2" || created.Token != "ans_secret_value" || !created.CanRegisterApps {
		t.Fatalf("created = %+v", created)
	}
	if sawCreateBody["name"] != "bob" || sawCreateBody["can_register_apps"] != true {
		t.Fatalf("create body = %+v", sawCreateBody)
	}

	updated, err := c.UpdateIdentity(ctx, "id-2", "bob2", true, nil)
	if err != nil || updated.Name != "bob2" || !updated.Admin {
		t.Fatalf("UpdateIdentity: %+v %v", updated, err)
	}
	if err := c.DeleteIdentity(ctx, "id-2"); err != nil {
		t.Fatalf("DeleteIdentity: %v", err)
	}
}

func TestIdentityClientErrorMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": "forbidden"}})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "token")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := c.ListIdentities(context.Background()); err == nil {
		t.Fatal("expected an error")
	} else {
		var apiErr *Error
		if !asClientError(err, &apiErr) || apiErr.Code != "forbidden" {
			t.Fatalf("error = %v", err)
		}
	}
}

func asClientError(err error, target **Error) bool {
	apiErr, ok := err.(*Error)
	if ok {
		*target = apiErr
	}
	return ok
}

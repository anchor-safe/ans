package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type identityResponse struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Admin     bool              `json:"admin"`
	Bindings  map[string]string `json:"bindings"`
	Token     string            `json:"token"`
	CreatedAt string            `json:"created_at"`
}

func TestIdentityCRUD(t *testing.T) {
	env := newAuthEnv(t)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities",
		`{"name":"alice","bindings":{"payments":"viewer","payments/database":"editor"}}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	var created identityResponse
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.ID == "" || created.Token == "" || created.Name != "alice" || created.Bindings["payments"] != "viewer" || created.Bindings["payments/database"] != "editor" {
		t.Fatalf("created = %+v", created)
	}
	if len(created.Token) < 40 {
		t.Fatalf("token = %q", created.Token)
	}

	resp, listing := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/identities", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: %d %s", resp.StatusCode, listing)
	}
	if strings.Contains(string(listing), `"token"`) || strings.Contains(string(listing), "token_hash") {
		t.Fatalf("listing leaks token material: %s", listing)
	}

	resp, me := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", created.Token)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(me), `"name":"alice"`) {
		t.Fatalf("me with new token: %d %s", resp.StatusCode, me)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/identities/"+created.ID,
		`{"name":"alice2","bindings":{"billing":"editor"}}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update: %d %s", resp.StatusCode, body)
	}
	resp, me = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", created.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me after update: %d %s", resp.StatusCode, me)
	}
	if !strings.Contains(string(me), `"name":"alice2"`) || !strings.Contains(string(me), `"billing":"editor"`) {
		t.Fatalf("me after update = %s", me)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodDelete, "/v1/identities/root", "", testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete root: %d %s", resp.StatusCode, body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities",
		`{"name":"bad","bindings":{"Payments":"viewer"}}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid bindings: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities",
		`{"name":"bad-scope","bindings":{"payments/db/extra":"viewer"}}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid scope: %d %s", resp.StatusCode, body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodDelete, "/v1/identities/"+created.ID, "", testToken)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", created.Token)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token: %d %s", resp.StatusCode, body)
	}
}

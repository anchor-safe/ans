package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authz"
)

type identityResponse struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Admin         bool              `json:"admin"`
	DefaultViewer bool              `json:"default_viewer"`
	Bindings      map[string]string `json:"bindings"`
	Token         string            `json:"token"`
	CreatedAt     string            `json:"created_at"`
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

func TestDefaultViewerIdentity(t *testing.T) {
	env := newAuthEnv(t)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities",
		`{"name":"observer","default_viewer":true,"bindings":{"payments":"viewer"}}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	var created identityResponse
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if !created.DefaultViewer || created.Token == "" {
		t.Fatalf("created = %+v", created)
	}

	resp, listing := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/identities", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: %d %s", resp.StatusCode, listing)
	}
	var listed struct {
		Identities []identityResponse `json:"identities"`
	}
	if err := json.Unmarshal(listing, &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listed.Identities) != 1 || !listed.Identities[0].DefaultViewer {
		t.Fatalf("listed = %+v", listed.Identities)
	}

	var me struct {
		Name          string `json:"name"`
		Admin         bool   `json:"admin"`
		DefaultViewer bool   `json:"default_viewer"`
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", created.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me: %d %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &me); err != nil {
		t.Fatalf("decode me: %v", err)
	}
	if me.Name != "observer" || !me.DefaultViewer {
		t.Fatalf("me = %+v", me)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/identities/"+created.ID,
		`{"name":"observer","default_viewer":false,"bindings":{}}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", created.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("me after update: %d %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &me); err != nil {
		t.Fatalf("decode me after update: %v", err)
	}
	if me.DefaultViewer {
		t.Fatalf("default viewer survived update: %s", body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities",
		`{"name":"admin-viewer","admin":true,"default_viewer":true}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create admin: %d %s", resp.StatusCode, body)
	}
	var adminCreated identityResponse
	if err := json.Unmarshal(body, &adminCreated); err != nil {
		t.Fatalf("decode admin: %v", err)
	}
	if !adminCreated.Admin || adminCreated.DefaultViewer {
		t.Fatalf("admin must normalize default_viewer off: %+v", adminCreated)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", adminCreated.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin me: %d %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &me); err != nil {
		t.Fatalf("decode admin me: %v", err)
	}
	if !me.Admin || me.DefaultViewer {
		t.Fatalf("admin me = %+v", me)
	}

	legacyToken := "legacy-default-viewer-0123456789"
	legacyID, err := authz.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	if err := env.identities.PutIdentity(context.Background(), authz.Identity{
		ID:        legacyID,
		Name:      "legacy",
		TokenHash: authz.HashToken(legacyToken),
		CreatedAt: time.Unix(1, 0).UTC(),
	}); err != nil {
		t.Fatalf("PutIdentity legacy: %v", err)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", legacyToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("legacy me: %d %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &me); err != nil {
		t.Fatalf("decode legacy me: %v", err)
	}
	if me.DefaultViewer {
		t.Fatalf("legacy identity must default to false: %s", body)
	}
}

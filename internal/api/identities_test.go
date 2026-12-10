package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authz"
)

type identityResponse struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Admin           bool              `json:"admin"`
	DefaultViewer   bool              `json:"default_viewer"`
	CanRegisterApps bool              `json:"can_register_apps"`
	Bindings        map[string]string `json:"bindings"`
	Token           string            `json:"token"`
	CreatedAt       string            `json:"created_at"`
	ExpiresAt       *string           `json:"expires_at"`
	Expired         bool              `json:"expired"`
}

func TestIdentityCRUD(t *testing.T) {
	env := newAuthEnv(t)

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities",
		`{"name":"alice","can_register_apps":true,"bindings":{"payments":"viewer","payments/database":"editor"}}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}
	var created identityResponse
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.ID == "" || created.Token == "" || created.Name != "alice" || !created.CanRegisterApps || created.Bindings["payments"] != "viewer" || created.Bindings["payments/database"] != "editor" {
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
		`{"name":"bad-scope","bindings":{"payments/dev/db/extra":"viewer"}}`, testToken)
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

func parseExpiry(t *testing.T, raw string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		t.Fatalf("parse expiry %q: %v", raw, err)
	}
	return parsed
}

func TestIdentityExpiryLifecycle(t *testing.T) {
	env := newAuthEnv(t)
	now := time.Now()

	resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities", `{"name":"default"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create default: %d %s", resp.StatusCode, body)
	}
	var defaulted identityResponse
	if err := json.Unmarshal(body, &defaulted); err != nil {
		t.Fatalf("decode default: %v", err)
	}
	if defaulted.ExpiresAt == nil || defaulted.Expired {
		t.Fatalf("default expiry = %+v", defaulted)
	}
	if ttl := parseExpiry(t, *defaulted.ExpiresAt).Sub(now); ttl < authz.DefaultTokenTTL-time.Minute || ttl > authz.DefaultTokenTTL+time.Minute {
		t.Fatalf("default ttl = %v", ttl)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities", `{"name":"finite","expires_in":3600}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create finite: %d %s", resp.StatusCode, body)
	}
	var finite identityResponse
	if err := json.Unmarshal(body, &finite); err != nil {
		t.Fatalf("decode finite: %v", err)
	}
	if finite.ExpiresAt == nil || finite.Expired {
		t.Fatalf("finite expiry = %+v", finite)
	}
	if ttl := parseExpiry(t, *finite.ExpiresAt).Sub(now); ttl < 3500*time.Second || ttl > 3700*time.Second {
		t.Fatalf("finite ttl = %v", ttl)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities", `{"name":"forever","expires_in":0}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create perpetual: %d %s", resp.StatusCode, body)
	}
	var forever identityResponse
	if err := json.Unmarshal(body, &forever); err != nil {
		t.Fatalf("decode perpetual: %v", err)
	}
	if forever.ExpiresAt != nil || forever.Expired {
		t.Fatalf("perpetual expiry = %+v", forever)
	}

	for _, invalid := range []string{
		`{"name":"negative","expires_in":-1}`,
		fmt.Sprintf(`{"name":"toolong","expires_in":%d}`, int64(authz.MaxTokenTTL/time.Second)+1),
	} {
		resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities", invalid, testToken)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("invalid create %s: %d %s", invalid, resp.StatusCode, body)
		}
	}

	firstExpiry := *finite.ExpiresAt
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/identities/"+finite.ID,
		`{"name":"finite","bindings":{}}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update without expires_in: %d %s", resp.StatusCode, body)
	}
	var updated identityResponse
	if err := json.Unmarshal(body, &updated); err != nil {
		t.Fatalf("decode update: %v", err)
	}
	if updated.ExpiresAt == nil || *updated.ExpiresAt != firstExpiry {
		t.Fatalf("omitted update changed expiry: %+v", updated)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/identities/"+finite.ID,
		`{"name":"finite","bindings":{},"expires_in":0}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update to perpetual: %d %s", resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, &updated); err != nil {
		t.Fatalf("decode perpetual update: %v", err)
	}
	if updated.ExpiresAt != nil {
		t.Fatalf("perpetual update expiry = %+v", updated)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPut, "/v1/identities/"+finite.ID,
		`{"name":"finite","bindings":{},"expires_in":3600}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restore finite: %d %s", resp.StatusCode, body)
	}
	oldToken := finite.Token
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities/"+finite.ID+"/rotate", `{}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rotate: %d %s", resp.StatusCode, body)
	}
	var rotated identityResponse
	if err := json.Unmarshal(body, &rotated); err != nil {
		t.Fatalf("decode rotate: %v", err)
	}
	if rotated.Token == "" || rotated.ExpiresAt == nil {
		t.Fatalf("rotated = %+v", rotated)
	}
	if ttl := time.Until(parseExpiry(t, *rotated.ExpiresAt)); ttl < authz.DefaultTokenTTL-time.Minute || ttl > authz.DefaultTokenTTL+time.Minute {
		t.Fatalf("rotated finite ttl = %v", ttl)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", oldToken)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old token after rotate: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", rotated.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("new token after rotate: %d %s", resp.StatusCode, body)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities/"+finite.ID+"/rotate", `{"expires_in":0}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rotate to perpetual: %d %s", resp.StatusCode, body)
	}
	var perpetual identityResponse
	if err := json.Unmarshal(body, &perpetual); err != nil {
		t.Fatalf("decode perpetual rotate: %v", err)
	}
	if perpetual.ExpiresAt != nil {
		t.Fatalf("perpetual rotate expiry = %+v", perpetual)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities/"+forever.ID+"/rotate", `{}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rotate perpetual: %d %s", resp.StatusCode, body)
	}
	var rotatedPerpetual identityResponse
	if err := json.Unmarshal(body, &rotatedPerpetual); err != nil {
		t.Fatalf("decode perpetual rotate: %v", err)
	}
	if rotatedPerpetual.ExpiresAt != nil || rotatedPerpetual.Token == "" {
		t.Fatalf("perpetual rotation = %+v", rotatedPerpetual)
	}

	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities/root/rotate", `{}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("rotate root: %d %s", resp.StatusCode, body)
	}
	resp, body = doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities/missing/rotate", `{}`, testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("rotate missing: %d %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), `"token"`) {
		t.Fatalf("missing rotate leaked a token: %s", body)
	}
}

func TestExpiredIdentityRejected(t *testing.T) {
	env := newAuthEnv(t)
	const expiredToken = "expired-token-0123456789"
	id, err := authz.NewID()
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	past := time.Now().Add(-time.Hour)
	if err := env.identities.PutIdentity(context.Background(), authz.Identity{
		ID:        id,
		Name:      "expired",
		TokenHash: authz.HashToken(expiredToken),
		CreatedAt: time.Unix(1, 0).UTC(),
		ExpiresAt: &past,
	}); err != nil {
		t.Fatalf("PutIdentity: %v", err)
	}
	resp, body := doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", expiredToken)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expired me: %d %s", resp.StatusCode, body)
	}
	if strings.Contains(string(body), "expired") {
		t.Fatalf("expired reason leaked: %s", body)
	}
	auditText := env.audit.String()
	for _, want := range []string{`"op":"auth_expired"`, `"caller":"expired"`, `"caller_id":"` + id + `"`, `"decision":"deny"`} {
		if !strings.Contains(auditText, want) {
			t.Fatalf("audit missing %q: %s", want, auditText)
		}
	}
	if strings.Contains(auditText, expiredToken) {
		t.Fatalf("audit leaked the token: %s", auditText)
	}

	const perpetualToken = "perpetual-token-0123456789"
	env.identity(t, "perpetual", perpetualToken, false, nil)
	resp, body = doAuthRequest(t, env.server.URL, http.MethodGet, "/v1/me", "", perpetualToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("perpetual me: %d %s", resp.StatusCode, body)
	}
}

func TestIdentityRotateAuthorization(t *testing.T) {
	env := newAuthEnv(t)
	const viewerToken = "viewer-token-0123456789"
	const editorToken = "editor-token-0123456789"
	const adminToken = "admin-token-0123456789"
	env.identity(t, "viewer", viewerToken, false, nil)
	env.identity(t, "editor", editorToken, false, nil)
	env.identity(t, "admin", adminToken, true, nil)
	target := env.identity(t, "target", "target-token-0123456789", false, nil)

	for _, tc := range []struct {
		name  string
		token string
		want  int
	}{
		{"viewer", viewerToken, http.StatusForbidden},
		{"editor", editorToken, http.StatusForbidden},
		{"admin", adminToken, http.StatusOK},
		{"root", testToken, http.StatusOK},
	} {
		resp, body := doAuthRequest(t, env.server.URL, http.MethodPost, "/v1/identities/"+target.ID+"/rotate", `{}`, tc.token)
		if resp.StatusCode != tc.want {
			t.Fatalf("%s rotate: %d %s", tc.name, resp.StatusCode, body)
		}
	}
}

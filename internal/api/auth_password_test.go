package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/api"
	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/crypto"
	"github.com/anchor-safe/ans/internal/store/bbolt"
)

func newPasswordEnv(t *testing.T) *env {
	t.Helper()
	return newPasswordEnvWith(t, nil, false)
}

func newPasswordEnvWith(t *testing.T, users authn.Store, ha bool) *env {
	t.Helper()
	st, err := bbolt.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	keys, err := crypto.Create(filepath.Join(t.TempDir(), "keys", "master.key"))
	if err != nil {
		t.Fatalf("create key: %v", err)
	}
	var auditBuf, logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	options := api.Options{
		Store:            st,
		Identities:       st,
		Users:            users,
		Keys:             keys,
		Audit:            audit.New(&auditBuf),
		Token:            testToken,
		Logger:           logger,
		PasswordAuth:     true,
		SessionTTL:       time.Hour,
		LockoutThreshold: 3,
		LockoutWindow:    time.Minute,
	}
	if ha {
		options.Leader = stubLeader{info: api.LeaderInfo{IsLeader: true}}
	}
	server, err := api.New(options)
	if err != nil {
		t.Fatalf("api.New: %v", err)
	}
	hs := httptest.NewServer(server)
	t.Cleanup(hs.Close)
	return &env{server: hs, store: st, audit: &auditBuf, logs: &logBuf}
}

func createPasswordUser(t *testing.T, env *env, body string) map[string]any {
	t.Helper()
	resp, raw := env.request(t, http.MethodPost, "/v1/users", body, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create user: %d %s", resp.StatusCode, raw)
	}
	var created map[string]any
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatalf("decode created user: %v", err)
	}
	return created
}

func TestPasswordLoginAndChange(t *testing.T) {
	env := newPasswordEnv(t)

	resp, raw := env.request(t, http.MethodGet, "/v1/auth/methods", "", "")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"password"`) {
		t.Fatalf("methods: %d %s", resp.StatusCode, raw)
	}

	created := createPasswordUser(t, env, `{"username":"alice","identity":{"name":"alice","bindings":{"payments":"viewer"}}}`)
	temp, _ := created["temporary_password"].(string)
	if temp == "" {
		t.Fatalf("no temporary password: %v", created)
	}
	if strings.Contains(strings.ToLower(mustJSON(t, created)), "password_hash") {
		t.Fatal("user response leaked a password hash")
	}

	resp, raw = env.request(t, http.MethodPost, "/v1/auth/login", `{"username":"alice","password":"`+temp+`"}`, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login: %d %s", resp.StatusCode, raw)
	}
	var login struct {
		Token              string `json:"token"`
		MustChangePassword bool   `json:"must_change_password"`
	}
	if err := json.Unmarshal(raw, &login); err != nil || login.Token == "" || !login.MustChangePassword {
		t.Fatalf("login = %+v, %v", login, err)
	}

	resp, raw = env.request(t, http.MethodGet, "/v1/projects", "", login.Token)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "password_change_required") {
		t.Fatalf("must-change gate: %d %s", resp.StatusCode, raw)
	}

	resp, raw = env.request(t, http.MethodPost, "/v1/auth/password",
		`{"current_password":"`+temp+`","new_password":"a-new-long-password"}`, login.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("change password: %d %s", resp.StatusCode, raw)
	}
	var changed struct {
		Token              string `json:"token"`
		MustChangePassword bool   `json:"must_change_password"`
	}
	if err := json.Unmarshal(raw, &changed); err != nil || changed.Token == "" || changed.MustChangePassword {
		t.Fatalf("changed = %+v, %v", changed, err)
	}
	resp, raw = env.request(t, http.MethodGet, "/v1/projects", "", changed.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("projects after change: %d %s", resp.StatusCode, raw)
	}
	resp, raw = env.request(t, http.MethodGet, "/v1/projects", "", login.Token)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old session after change: %d %s", resp.StatusCode, raw)
	}

	resp, _ = env.request(t, http.MethodPost, "/v1/auth/logout", "", changed.Token)
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	resp, _ = env.request(t, http.MethodGet, "/v1/projects", "", changed.Token)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session after logout: %d", resp.StatusCode)
	}
}

func TestPasswordLoginLockoutAndReset(t *testing.T) {
	env := newPasswordEnv(t)
	created := createPasswordUser(t, env, `{"username":"bob","identity":{"name":"bob"}}`)
	temp, _ := created["temporary_password"].(string)

	resp, first := env.request(t, http.MethodPost, "/v1/auth/login", `{"username":"bob","password":"wrong-password"}`, "")
	resp2, second := env.request(t, http.MethodPost, "/v1/auth/login", `{"username":"nobody","password":"wrong-password"}`, "")
	if resp.StatusCode != http.StatusUnauthorized || resp2.StatusCode != http.StatusUnauthorized || string(first) != string(second) {
		t.Fatalf("generic failure: %d %s / %d %s", resp.StatusCode, first, resp2.StatusCode, second)
	}
	for i := 0; i < 3; i++ {
		env.request(t, http.MethodPost, "/v1/auth/login", `{"username":"bob","password":"wrong-password"}`, "")
	}
	resp, raw := env.request(t, http.MethodPost, "/v1/auth/login", `{"username":"bob","password":"`+temp+`"}`, "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("locked login: %d %s", resp.StatusCode, raw)
	}

	// Admin reset clears the lockout and returns a one-time password.
	resp, raw = env.request(t, http.MethodGet, "/v1/users", "", testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"bob"`) {
		t.Fatalf("list users: %d %s", resp.StatusCode, raw)
	}
	var users struct {
		Users []struct {
			ID string `json:"id"`
		} `json:"users"`
	}
	if err := json.Unmarshal(raw, &users); err != nil || len(users.Users) != 1 {
		t.Fatalf("users = %+v, %v", users, err)
	}
	resp, raw = env.request(t, http.MethodPost, "/v1/users/"+users.Users[0].ID+"/password", "", testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"temporary_password"`) {
		t.Fatalf("reset: %d %s", resp.StatusCode, raw)
	}
}

type laggingSessions struct {
	authn.Store
	mu     sync.Mutex
	misses int
}

func (l *laggingSessions) GetSession(ctx context.Context, hash string) (authn.Session, error) {
	l.mu.Lock()
	if l.misses > 0 {
		l.misses--
		l.mu.Unlock()
		return authn.Session{}, authn.ErrNotFound
	}
	l.mu.Unlock()
	return l.Store.GetSession(ctx, hash)
}

func TestFreshSessionSurvivesReplicationLag(t *testing.T) {
	st, err := bbolt.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	lagging := &laggingSessions{Store: st, misses: 1}
	env := newPasswordEnvWith(t, lagging, true)

	created := createPasswordUser(t, env, `{"username":"laggy","identity":{"name":"laggy"}}`)
	temp, _ := created["temporary_password"].(string)
	resp, raw := env.request(t, http.MethodPost, "/v1/auth/login", `{"username":"laggy","password":"`+temp+`"}`, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login: %d %s", resp.StatusCode, raw)
	}
	var login struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &login); err != nil || login.Token == "" {
		t.Fatalf("login = %+v, %v", login, err)
	}
	resp, raw = env.request(t, http.MethodGet, "/v1/me", "", login.Token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fresh session after lag: %d %s", resp.StatusCode, raw)
	}
	lagging.mu.Lock()
	remaining := lagging.misses
	lagging.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("session lookup did not retry: remaining misses %d", remaining)
	}
}

func TestUserAdminGuards(t *testing.T) {
	env := newPasswordEnv(t)
	first := createPasswordUser(t, env, `{"username":"alice","identity":{"name":"alice"}}`)
	identity := first["identity"].(map[string]any)
	identityID := identity["id"].(string)

	resp, raw := env.request(t, http.MethodPost, "/v1/users",
		`{"username":"ALICE","identity":{"name":"other"}}`, testToken)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate username: %d %s", resp.StatusCode, raw)
	}
	resp, raw = env.request(t, http.MethodPost, "/v1/users",
		`{"username":"bob","identity_id":"`+identityID+`"}`, testToken)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate identity: %d %s", resp.StatusCode, raw)
	}
	resp, raw = env.request(t, http.MethodDelete, "/v1/identities/"+identityID, "", testToken)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("linked identity delete: %d %s", resp.StatusCode, raw)
	}
	resp, raw = env.request(t, http.MethodPost, "/v1/identities/"+identityID+"/rotate", `{}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("user identity rotate: %d %s", resp.StatusCode, raw)
	}
}

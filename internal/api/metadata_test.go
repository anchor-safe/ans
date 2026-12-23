package api_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/authz"
)

func TestEntityMetadataAndSlugViews(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))

	resp, raw := e.request(t, http.MethodPost, "/v1/projects",
		`{"slug":"payments","display_name":"Платежи 🚀","description":"Money","owner":"platform","tags":["prod","core"]}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project = %d %s", resp.StatusCode, raw)
	}
	var created struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		DisplayName string `json:"display_name"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if created.Name != "payments" || created.Slug != "payments" || created.DisplayName != "Платежи 🚀" {
		t.Fatalf("project create = %+v", created)
	}

	resp, raw = e.request(t, http.MethodPost, "/v1/projects/payments/envs",
		`{"slug":"prod","display_name":"Production","description":"Live","owner":"ops","tags":["live"]}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create env = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPost, "/v1/projects/payments/envs/prod/secrets",
		`{"slug":"database","display_name":"База данных","description":"Primary DB","owner":"dba","tags":["postgres"],"fields":{"password":"secret-value"}}`, testToken)
	if resp.StatusCode != http.StatusCreated || !strings.Contains(string(raw), `"display_name":"База данных"`) || strings.Contains(string(raw), "secret-value") {
		t.Fatalf("create secret = %d %s", resp.StatusCode, raw)
	}

	resp, raw = e.request(t, http.MethodGet, "/v1/projects", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list projects = %d %s", resp.StatusCode, raw)
	}
	if !strings.Contains(string(raw), `"slug":"payments"`) || !strings.Contains(string(raw), `"display_name":"Платежи 🚀"`) || !strings.Contains(string(raw), `"owner":"platform"`) {
		t.Fatalf("project list metadata = %s", raw)
	}
	resp, raw = e.request(t, http.MethodGet, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("project detail = %d %s", resp.StatusCode, raw)
	}
	for _, want := range []string{`"slug":"prod"`, `"display_name":"Production"`, `"display_name":"База данных"`, `"owner":"dba"`, `"tags":["postgres"]`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("project detail missing %s: %s", want, raw)
		}
	}
	resp, raw = e.request(t, http.MethodGet, "/v1/projects/payments/envs/prod/secrets/database", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get secret = %d %s", resp.StatusCode, raw)
	}
	for _, want := range []string{`"slug":"database"`, `"display_name":"База данных"`, `"description":"Primary DB"`, `"owner":"dba"`, `"fields":{"password":"secret-value"}`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("secret response missing %s: %s", want, raw)
		}
	}

	// PATCH metadata without touching secret values.
	resp, raw = e.request(t, http.MethodPatch, "/v1/projects/payments/envs/prod/secrets/database",
		`{"description":"Updated DB","tags":["pg","primary"]}`, testToken)
	if resp.StatusCode != http.StatusOK || strings.Contains(string(raw), "secret-value") {
		t.Fatalf("patch secret = %d %s", resp.StatusCode, raw)
	}
	var meta struct {
		Slug        string   `json:"slug"`
		DisplayName string   `json:"display_name"`
		Description string   `json:"description"`
		Owner       string   `json:"owner"`
		Tags        []string `json:"tags"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil || meta.Slug != "database" || meta.DisplayName != "База данных" || meta.Description != "Updated DB" || meta.Owner != "dba" || len(meta.Tags) != 2 {
		t.Fatalf("patched meta = %+v, %v", meta, err)
	}

	// Updating fields preserves metadata.
	resp, raw = e.request(t, http.MethodPut, secretFieldPathFor("payments", "prod", "database", "host"), `{"value":"db.internal"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("put field = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodGet, "/v1/projects/payments/envs/prod/secrets/database", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get patched secret = %d %s", resp.StatusCode, raw)
	}
	var after struct {
		DisplayName string `json:"display_name"`
		Description string `json:"description"`
		Owner       string `json:"owner"`
	}
	_ = json.Unmarshal(raw, &after)
	if after.DisplayName != "База данных" || after.Description != "Updated DB" || after.Owner != "dba" {
		t.Fatalf("metadata lost after field write: %+v", after)
	}

	resp, raw = e.request(t, http.MethodPatch, "/v1/projects/payments", `{"display_name":"Payments"}`, testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"display_name":"Payments"`) {
		t.Fatalf("patch project = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPatch, "/v1/projects/payments/envs/prod", `{"owner":"sre","tags":["live","eu"]}`, testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"owner":"sre"`) {
		t.Fatalf("patch env = %d %s", resp.StatusCode, raw)
	}
	if !strings.Contains(e.audit.String(), `"op":"project_metadata"`) || !strings.Contains(e.audit.String(), `"op":"env_metadata"`) || !strings.Contains(e.audit.String(), `"op":"secret_metadata"`) {
		t.Fatalf("missing metadata audit: %s", e.audit.String())
	}

	// New secret copy inherits metadata; overwrite keeps target metadata.
	resp, raw = e.request(t, http.MethodPost, "/v1/projects/payments/envs/prod/secrets/database/copy",
		`{"target_env":"prod","target_secret":"database-copy"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("copy = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodGet, "/v1/projects/payments/envs/prod/secrets/database-copy", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get copied secret = %d %s", resp.StatusCode, raw)
	}
	var copied struct {
		DisplayName string `json:"display_name"`
		Description string `json:"description"`
		Owner       string `json:"owner"`
	}
	_ = json.Unmarshal(raw, &copied)
	if copied.DisplayName != "База данных" || copied.Description != "Updated DB" || copied.Owner != "dba" {
		t.Fatalf("copied metadata = %+v", copied)
	}
	resp, raw = e.request(t, http.MethodPatch, "/v1/projects/payments/envs/prod/secrets/database-copy", `{"owner":"target-owner","description":"target"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch copy target = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPost, "/v1/projects/payments/envs/prod/secrets/database/copy",
		`{"target_env":"prod","target_secret":"database-copy","overwrite":true}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("overwrite copy = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodGet, "/v1/projects/payments/envs/prod/secrets/database-copy", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get overwritten secret = %d %s", resp.StatusCode, raw)
	}
	_ = json.Unmarshal(raw, &copied)
	if copied.Owner != "target-owner" || copied.Description != "target" {
		t.Fatalf("overwrite changed target metadata: %+v", copied)
	}
}

func TestLegacyCreatesAndSlugConflicts(t *testing.T) {
	e := newEnv(t, t.TempDir(), filepath.Join(t.TempDir(), "keys", "master.key"))

	resp, raw := e.request(t, http.MethodPost, "/v1/projects", `{"name":"legacy"}`, testToken)
	if resp.StatusCode != http.StatusCreated || !strings.Contains(string(raw), `"display_name":"legacy"`) || !strings.Contains(string(raw), `"slug":"legacy"`) {
		t.Fatalf("legacy project = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPost, "/v1/projects/legacy/envs", `{"name":"dev","description":"Development"}`, testToken)
	if resp.StatusCode != http.StatusCreated || !strings.Contains(string(raw), `"display_name":"dev"`) {
		t.Fatalf("legacy env = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPost, "/v1/projects/legacy/envs/dev/secrets", `{"name":"main","fields":{"a":"one"}}`, testToken)
	if resp.StatusCode != http.StatusCreated || !strings.Contains(string(raw), `"display_name":"main"`) {
		t.Fatalf("legacy secret = %d %s", resp.StatusCode, raw)
	}

	resp, raw = e.request(t, http.MethodPost, "/v1/projects", `{"slug":"legacy","display_name":"Duplicate"}`, testToken)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"suggested_slug":"legacy-2"`) {
		t.Fatalf("project conflict = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPost, "/v1/projects/legacy/envs", `{"slug":"dev","display_name":"Duplicate"}`, testToken)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"suggested_slug":"dev-2"`) {
		t.Fatalf("env conflict = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPost, "/v1/projects/legacy/envs/dev/secrets", `{"slug":"main","display_name":"Duplicate"}`, testToken)
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"suggested_slug":"main-2"`) {
		t.Fatalf("secret conflict = %d %s", resp.StatusCode, raw)
	}

	resp, raw = e.request(t, http.MethodPost, "/v1/projects/legacy/envs/dev/secrets", `{"slug":"bad","display_name":"bad\nname"}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid display name = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPatch, "/v1/projects/legacy/envs/dev/secrets/main", `{"unknown":true}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown metadata field = %d %s", resp.StatusCode, raw)
	}
	resp, raw = e.request(t, http.MethodPatch, "/v1/projects/legacy/envs/dev/secrets/main", `{"owner":"bad\nline"}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid owner = %d %s", resp.StatusCode, raw)
	}
}

func TestMetadataAuthorization(t *testing.T) {
	e := newAuthEnv(t)
	e.createProject(t, "payments")
	e.putField(t, "payments", testSecret, "a", "one", testToken)
	const viewerToken = "viewer-token-0123456789"
	e.identity(t, "viewer", viewerToken, false, map[string]authz.Role{"payments": authz.RoleViewer})
	resp, raw := doAuthRequest(t, e.server.URL, http.MethodPatch, "/v1/projects/payments/envs/dev/secrets/main", `{"owner":"x"}`, viewerToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("viewer metadata patch = %d %s", resp.StatusCode, raw)
	}
	resp, raw = doAuthRequest(t, e.server.URL, http.MethodGet, "/v1/projects/payments", "", viewerToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"display_name":"main"`) {
		t.Fatalf("viewer project = %d %s", resp.StatusCode, raw)
	}
}

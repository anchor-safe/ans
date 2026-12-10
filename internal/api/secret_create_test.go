package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestCreateSecretWithFields(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")

	resp, body := e.request(t, http.MethodPost, "/v1/projects/payments/envs/dev/secrets",
		`{"name":"database","fields":{"user":"app","pass":"super-secret-value"}}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create secret: %d %s", resp.StatusCode, body)
	}
	var created struct {
		Project         string `json:"project"`
		Secret          string `json:"secret"`
		Revision        uint64 `json:"revision"`
		ProjectRevision uint64 `json:"project_revision"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.Revision != 1 || created.ProjectRevision != 3 {
		t.Fatalf("created revisions = %+v", created)
	}

	resp, body = e.request(t, http.MethodGet, secretPath("payments", "database"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get secret: %d %s", resp.StatusCode, body)
	}
	var got struct {
		Revision uint64            `json:"revision"`
		Fields   map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	if got.Revision != 1 || got.Fields["user"] != "app" || got.Fields["pass"] != "super-secret-value" {
		t.Fatalf("secret = %+v", got)
	}

	resp, body = e.request(t, http.MethodGet, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get project: %d %s", resp.StatusCode, body)
	}
	var project struct {
		Revision uint64 `json:"revision"`
		Envs     map[string]struct {
			Secrets map[string]struct {
				Revision uint64   `json:"revision"`
				Fields   []string `json:"fields"`
			} `json:"secrets"`
		} `json:"envs"`
	}
	if err := json.Unmarshal(body, &project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if project.Revision != 3 || project.Envs["dev"].Secrets["database"].Revision != 1 {
		t.Fatalf("project = %+v", project)
	}
	if strings.Join(project.Envs["dev"].Secrets["database"].Fields, ",") != "pass,user" {
		t.Fatalf("project fields = %+v", project.Envs["dev"].Secrets["database"].Fields)
	}

	auditText := e.audit.String()
	if !strings.Contains(auditText, `"op":"secret_create"`) {
		t.Fatalf("missing secret_create audit: %s", auditText)
	}
	if strings.Contains(auditText, "super-secret-value") {
		t.Fatalf("audit leaked a field value: %s", auditText)
	}
	var found bool
	for _, line := range strings.Split(strings.TrimSpace(auditText), "\n") {
		var event struct {
			Op       string   `json:"op"`
			Fields   []string `json:"fields"`
			Revision uint64   `json:"revision"`
		}
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("decode audit: %v", err)
		}
		if event.Op != "secret_create" {
			continue
		}
		found = true
		if strings.Join(event.Fields, ",") != "pass,user" || event.Revision != 1 {
			t.Fatalf("secret_create audit = %+v", event)
		}
	}
	if !found {
		t.Fatalf("secret_create audit not found: %s", auditText)
	}
}

func TestCreateSecretWithoutFields(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")

	resp, body := e.request(t, http.MethodPost, "/v1/projects/payments/envs/dev/secrets", `{"name":"empty"}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create secret: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, secretPath("payments", "empty"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get secret: %d %s", resp.StatusCode, body)
	}
	var got struct {
		Revision uint64            `json:"revision"`
		Fields   map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	if got.Revision != 1 || len(got.Fields) != 0 {
		t.Fatalf("secret = %+v", got)
	}
}

func TestCreateSecretRejectsInvalidFieldsWithoutWriting(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "payments")

	for name, body := range map[string]string{
		"invalid field name": `{"name":"database","fields":{"bad name":"value"}}`,
		"empty field value":  `{"name":"database","fields":{"password":""}}`,
	} {
		resp, raw := e.request(t, http.MethodPost, "/v1/projects/payments/envs/dev/secrets", body, testToken)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status = %d %s", name, resp.StatusCode, raw)
		}
	}

	resp, body := e.request(t, http.MethodGet, "/v1/projects/payments", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get project: %d %s", resp.StatusCode, body)
	}
	var project struct {
		Revision uint64 `json:"revision"`
		Envs     map[string]struct {
			Secrets map[string]json.RawMessage `json:"secrets"`
		} `json:"envs"`
	}
	if err := json.Unmarshal(body, &project); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	if project.Revision != 2 || len(project.Envs) != 1 || len(project.Envs["dev"].Secrets) != 0 {
		t.Fatalf("project after rejected creates = %+v", project)
	}
	if strings.Contains(e.audit.String(), `"op":"secret_create"`) {
		t.Fatalf("rejected creates wrote an allow audit: %s", e.audit.String())
	}
}

func TestMixedCaseFieldLifecycle(t *testing.T) {
	e := newEnv(t, t.TempDir(), testKeyPath(t))
	e.createProject(t, "prod")

	resp, body := e.request(t, http.MethodPost, "/v1/projects/prod/envs/dev/secrets",
		`{"name":"settings","fields":{"appType":"admin","ApiKey":"k1"}}`, testToken)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create secret: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, secretPath("prod", "settings"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get secret: %d %s", resp.StatusCode, body)
	}
	var got struct {
		Revision uint64            `json:"revision"`
		Fields   map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	if got.Revision != 1 || got.Fields["appType"] != "admin" || got.Fields["ApiKey"] != "k1" {
		t.Fatalf("created secret = %+v", got)
	}

	resp, body = e.request(t, http.MethodPut, secretPath("prod", "settings"),
		`{"if_revision":1,"fields":{"appType":"production"}}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update secret: %d %s", resp.StatusCode, body)
	}
	resp, body = e.request(t, http.MethodGet, fieldPath("prod", "settings", "appType"), "", testToken)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "production") {
		t.Fatalf("get field: %d %s", resp.StatusCode, body)
	}
}

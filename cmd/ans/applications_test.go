package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type refCapture struct {
	mu     sync.Mutex
	bodies []string
}

func (c *refCapture) add(body string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bodies = append(c.bodies, body)
}

func (c *refCapture) last() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.bodies) == 0 {
		return ""
	}
	return c.bodies[len(c.bodies)-1]
}

func newRefServer(t *testing.T, values map[string]string, resolveStatus int) (*httptest.Server, *refCapture) {
	t.Helper()
	capture := &refCapture{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("authorization = %q", got)
		}
		switch r.URL.Path {
		case "/v1/applications/refs":
			body, err := io.ReadAll(r.Body)
			_ = r.Body.Close()
			if err != nil {
				t.Errorf("read registration: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			capture.add(string(body))
			w.WriteHeader(http.StatusNoContent)
		case "/v1/resolve":
			if resolveStatus != 0 && resolveStatus != http.StatusOK {
				w.WriteHeader(resolveStatus)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]any{"code": "not_found", "details": map[string]any{"missing": []string{"payments/dev/main#password"}}},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"revisions": map[string]uint64{"payments": 1}, "values": values})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, capture
}

func registrationRefs(t *testing.T, body string) []string {
	t.Helper()
	var payload struct {
		Application struct {
			Name      string `json:"name"`
			Project   string `json:"project"`
			Namespace string `json:"namespace"`
			Source    struct {
				Repo string `json:"repo"`
				Path string `json:"path"`
			} `json:"source"`
		} `json:"application"`
		Refs []string `json:"refs"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode registration %q: %v", body, err)
	}
	if payload.Application.Name != "blackbox" || payload.Application.Project != "default" || payload.Application.Source.Path != "manifests/blackbox" {
		t.Fatalf("registration identity = %+v", payload.Application)
	}
	return payload.Refs
}

func setArgoEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ARGOCD_APP_NAME", "blackbox")
	t.Setenv("ARGOCD_APP_PROJECT_NAME", "default")
	t.Setenv("ARGOCD_APP_SOURCE_REPO_URL", "https://git.example/apps.git")
	t.Setenv("ARGOCD_APP_SOURCE_PATH", "manifests/blackbox")
	t.Setenv("ARGOCD_APP_SOURCE_TARGET_REVISION", "HEAD")
}

func TestGenerateRegistersApplicationRefs(t *testing.T) {
	setArgoEnv(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "app.yaml"), "value: <ans:payments/dev/main#password>\n")
	srv, capture := newRefServer(t, map[string]string{"payments/dev/main#password": "s3cr3t"}, http.StatusOK)

	out, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, "")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(out, "value: s3cr3t") {
		t.Fatalf("output = %q", out)
	}
	refs := registrationRefs(t, capture.last())
	if len(refs) != 1 || refs[0] != "payments/dev/main#password" {
		t.Fatalf("refs = %v", refs)
	}
}

func TestGenerateRegistersEmptyRefs(t *testing.T) {
	setArgoEnv(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "app.yaml"), "value: plain\n")
	srv, capture := newRefServer(t, map[string]string{}, http.StatusOK)

	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, ""); err != nil {
		t.Fatalf("execute: %v", err)
	}
	refs := registrationRefs(t, capture.last())
	if len(refs) != 0 {
		t.Fatalf("refs = %v, want empty", refs)
	}
}

func TestGenerateRegistersBeforeResolveFailure(t *testing.T) {
	setArgoEnv(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "app.yaml"), "value: <ans:payments/dev/main#password>\n")
	srv, capture := newRefServer(t, nil, http.StatusNotFound)

	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, ""); err == nil {
		t.Fatal("expected resolve failure")
	}
	refs := registrationRefs(t, capture.last())
	if len(refs) != 1 || refs[0] != "payments/dev/main#password" {
		t.Fatalf("refs = %v", refs)
	}
}

func TestGenerateRegistersValuesRefsBeforeHelm(t *testing.T) {
	setArgoEnv(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "Chart.yaml"), "apiVersion: v2\nname: t\nversion: 0.1.0\n")
	writeTestFile(t, filepath.Join(dir, "values.yaml"), "password: <ans:payments/dev/main#password>\n")
	installFakeHelm(t, `set -eu
cat >/dev/null
printf 'apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: t\n'`)
	srv, capture := newRefServer(t, map[string]string{"payments/dev/main#password": "s3cr3t"}, http.StatusOK)

	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, ""); err != nil {
		t.Fatalf("execute: %v", err)
	}
	refs := registrationRefs(t, capture.last())
	if len(refs) != 1 || refs[0] != "payments/dev/main#password" {
		t.Fatalf("refs = %v", refs)
	}
}

package generate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func installFakeHelm(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "helm")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatalf("write fake helm: %v", err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatalf("chmod fake helm: %v", err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestDetect(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		want  Kind
	}{
		{"helm", []string{"Chart.yaml"}, Helm},
		{"kustomize", []string{"kustomization.yaml"}, Kustomize},
		{"kustomize yml", []string{"kustomization.yml"}, Kustomize},
		{"kustomize capital", []string{"Kustomization"}, Kustomize},
		{"plain", []string{"deployment.yaml"}, Plain},
		{"empty", nil, Plain},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range tt.files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("x: y\n"), 0o600); err != nil {
					t.Fatalf("write: %v", err)
				}
			}
			if got := Detect(dir); got != tt.want {
				t.Fatalf("Detect = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPlainRenderIsSortedAndSkipsMarker(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"b.yaml":   "b: 2\n",
		"a.yml":    "a: 1\n",
		"ans.yaml": "marker: true\n",
		"note.txt": "ignored\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	kind, out, err := Render(context.Background(), dir, "release", "default", nil)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if kind != Plain {
		t.Fatalf("kind = %q", kind)
	}
	want := "a: 1\n---\nb: 2\n"
	if string(out) != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

func TestPlainRenderEmptyDirectory(t *testing.T) {
	kind, out, err := Render(context.Background(), t.TempDir(), "release", "default", nil)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if kind != Plain || len(out) != 0 {
		t.Fatalf("kind=%q out=%q", kind, out)
	}
}

func TestHelmWithoutBinaryFailsClearly(t *testing.T) {
	if _, err := exec.LookPath("helm"); err == nil {
		t.Skip("helm is installed; the missing-binary path is not exercised")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("apiVersion: v2\nname: x\nversion: 0.1.0\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	_, _, err := Render(context.Background(), dir, "release", "default", nil)
	if err == nil || !strings.Contains(err.Error(), "helm is required") {
		t.Fatalf("got %v", err)
	}
}

func TestRenderRemoteBuildsHelmCommand(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	stdinFile := filepath.Join(t.TempDir(), "stdin.txt")
	t.Setenv("ARGS_FILE", argsFile)
	t.Setenv("STDIN_FILE", stdinFile)
	installFakeHelm(t, `set -eu
printf '%s\n' "$@" > "$ARGS_FILE"
cat > "$STDIN_FILE"
printf 'apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: remote\n'`)

	credsDir := t.TempDir()
	writeCredential(t, credsDir, "NEXUS_HELM_USERNAME", "alice")
	writeCredential(t, credsDir, "NEXUS_HELM_PASSWORD", "s3cr3t")
	writeCredential(t, credsDir, "ca.pem", "ca")
	writeCredential(t, credsDir, "cert.pem", "cert")
	writeCredential(t, credsDir, "key.pem", "key")

	opts := RemoteOptions{
		RepoURL: "https://nexus.example/helm",
		Chart:   "app",
		Version: "1.2.3",
		Credentials: CredentialOptions{
			Dir:                   credsDir,
			Type:                  "NEXUS",
			CAFile:                "ca.pem",
			CertFile:              "cert.pem",
			KeyFile:               "key.pem",
			InsecureSkipTLSVerify: true,
			PassCredentials:       true,
		},
		ValuesStdin: []byte("password: resolved\n"),
	}
	kind, out, err := RenderRemote(context.Background(), t.TempDir(), "release", "monitoring", []string{"values.yaml", "extra.yaml"}, opts)
	if err != nil {
		t.Fatalf("RenderRemote: %v", err)
	}
	if kind != RemoteHelm {
		t.Fatalf("kind = %q", kind)
	}
	if !strings.Contains(string(out), "kind: ConfigMap") {
		t.Fatalf("output = %q", out)
	}

	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	joined := strings.Join(strings.Fields(string(args)), " ")
	for _, want := range []string{
		"template release app",
		"--repo https://nexus.example/helm",
		"--namespace monitoring",
		"--include-crds",
		"--version 1.2.3",
		"--username alice",
		"--password s3cr3t",
		"--ca-file " + filepath.Join(credsDir, "ca.pem"),
		"--cert-file " + filepath.Join(credsDir, "cert.pem"),
		"--key-file " + filepath.Join(credsDir, "key.pem"),
		"--insecure-skip-tls-verify",
		"--pass-credentials",
		"--values values.yaml",
		"--values extra.yaml",
		"--values -",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args = %q, missing %q", joined, want)
		}
	}

	stdin, err := os.ReadFile(stdinFile)
	if err != nil {
		t.Fatalf("read stdin: %v", err)
	}
	if string(stdin) != "password: resolved\n" {
		t.Fatalf("stdin = %q", stdin)
	}
}

func TestRenderRemoteValidatesRequiredFields(t *testing.T) {
	_, _, err := RenderRemote(context.Background(), t.TempDir(), "release", "default", nil, RemoteOptions{Chart: "app"})
	if err == nil || !strings.Contains(err.Error(), "repository URL") {
		t.Fatalf("error = %v", err)
	}
	_, _, err = RenderRemote(context.Background(), t.TempDir(), "release", "default", nil, RemoteOptions{RepoURL: "https://nexus.example/helm"})
	if err == nil || !strings.Contains(err.Error(), "chart name") {
		t.Fatalf("error = %v", err)
	}
}

func TestRenderRemoteCredentialFailure(t *testing.T) {
	opts := RemoteOptions{
		RepoURL:     "https://nexus.example/helm",
		Chart:       "app",
		Credentials: CredentialOptions{Dir: filepath.Join(t.TempDir(), "missing"), Type: "NEXUS"},
	}
	_, out, err := RenderRemote(context.Background(), t.TempDir(), "release", "default", nil, opts)
	if err == nil || !strings.Contains(err.Error(), "credentials") {
		t.Fatalf("error = %v", err)
	}
	if out != nil {
		t.Fatalf("output must be nil on credential failure, got %q", out)
	}
}

func TestRenderLocalUsesValuesStdin(t *testing.T) {
	stdinFile := filepath.Join(t.TempDir(), "stdin.txt")
	t.Setenv("STDIN_FILE", stdinFile)
	installFakeHelm(t, `set -eu
cat > "$STDIN_FILE"
printf 'apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: local\n'`)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Chart.yaml"), []byte("apiVersion: v2\nname: x\nversion: 0.1.0\n"), 0o600); err != nil {
		t.Fatalf("write chart: %v", err)
	}
	kind, _, err := RenderLocal(context.Background(), dir, "release", "default", nil, []byte("password: resolved\n"))
	if err != nil {
		t.Fatalf("RenderLocal: %v", err)
	}
	if kind != Helm {
		t.Fatalf("kind = %q", kind)
	}
	stdin, err := os.ReadFile(stdinFile)
	if err != nil {
		t.Fatalf("read stdin: %v", err)
	}
	if string(stdin) != "password: resolved\n" {
		t.Fatalf("stdin = %q", stdin)
	}
}

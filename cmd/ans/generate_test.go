package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anchor-safe/ans/internal/resolve"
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

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestGenerateCommandPlainSource(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("data:\n  password: ans:payments/dev/main#db-password\n"), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ans.yaml"), []byte("marker: true\n"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	srv := stubBackend(t, map[string]string{"payments/dev/main#db-password": "s3cr3t"}, http.StatusOK, nil)
	defer srv.Close()

	out, errOut, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, "")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(errOut, "detected source: plain") {
		t.Fatalf("stderr = %q", errOut)
	}
	if !strings.Contains(out, "password: s3cr3t") {
		t.Fatalf("output = %q", out)
	}
	if strings.Contains(out, "marker: true") {
		t.Fatalf("marker file must not be rendered: %q", out)
	}
}

func TestGenerateHelmPreResolvesValues(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "Chart.yaml"), "apiVersion: v2\nname: pre\nversion: 0.1.0\n")
	writeTestFile(t, filepath.Join(dir, "values.yaml"), "password: <ans:payments/dev/main#password>\n")

	stdinFile := filepath.Join(t.TempDir(), "stdin.txt")
	t.Setenv("STDIN_FILE", stdinFile)
	installFakeHelm(t, `set -eu
input=$(cat)
printf '%s' "$input" > "$STDIN_FILE"
value=$(printf '%s\n' "$input" | sed -n 's/^password:[[:space:]]*//p' | head -n 1)
b64=$(printf '%s' "$value" | base64 | tr -d '\n')
sha=$(printf '%s' "$value" | sha256sum | cut -d' ' -f1)
printf 'apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: pre\ndata:\n  b64: "%s"\n  sha: "%s"\n  direct: "<ans:payments/dev/main#password>"\n  quoted: "%s"\n' "$b64" "$sha" "$value"`)

	srv := stubBackend(t, map[string]string{"payments/dev/main#password": "s3cr3t"}, http.StatusOK, nil)
	defer srv.Close()

	out, errOut, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, "")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(errOut, "detected source: helm") {
		t.Fatalf("stderr = %q", errOut)
	}
	if strings.Contains(errOut, "s3cr3t") {
		t.Fatalf("stderr leaked the secret: %q", errOut)
	}

	b64 := base64.StdEncoding.EncodeToString([]byte("s3cr3t"))
	sum := sha256.Sum256([]byte("s3cr3t"))
	sha := hex.EncodeToString(sum[:])
	for _, want := range []string{
		`b64: "` + b64 + `"`,
		`sha: "` + sha + `"`,
		`direct: "s3cr3t"`,
		`quoted: "s3cr3t"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output = %q, missing %q", out, want)
		}
	}
	if strings.Contains(out, "<ans:") {
		t.Fatalf("output contains an unresolved reference: %q", out)
	}

	stdin, err := os.ReadFile(stdinFile)
	if err != nil {
		t.Fatalf("read stdin: %v", err)
	}
	if !strings.Contains(string(stdin), "password: s3cr3t") {
		t.Fatalf("Helm stdin = %q", stdin)
	}
	if strings.Contains(string(stdin), "<ans:") {
		t.Fatalf("Helm stdin contains an unresolved reference: %q", stdin)
	}
}

func TestGenerateHelmMultipleValuesCleanup(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "Chart.yaml"), "apiVersion: v2\nname: multi\nversion: 0.1.0\n")
	writeTestFile(t, filepath.Join(dir, "values.yaml"), "password: <ans:payments/dev/main#first>\n")
	writeTestFile(t, filepath.Join(dir, "extra.yaml"), "password: <ans:payments/dev/main#second>\n")

	pathsFile := filepath.Join(t.TempDir(), "paths.txt")
	dumpFile := filepath.Join(t.TempDir(), "dump.txt")
	t.Setenv("VALUES_PATHS", pathsFile)
	t.Setenv("VALUES_DUMP", dumpFile)
	t.Setenv("ARGOCD_ENV_HELM_VALUES_FILES", "values.yaml;extra.yaml")
	installFakeHelm(t, `set -eu
prev=""
for arg in "$@"; do
  if [ "$prev" = "--values" ]; then
    printf '%s\n' "$arg" >> "$VALUES_PATHS"
    printf 'mode=%s\n' "$(stat -c '%a' "$arg")" >> "$VALUES_DUMP"
    cat "$arg" >> "$VALUES_DUMP"
    printf '\n' >> "$VALUES_DUMP"
  fi
  prev="$arg"
done
printf 'apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: multi\n'`)

	srv := stubBackend(t, map[string]string{
		"payments/dev/main#first":  "first-secret",
		"payments/dev/main#second": "second-secret",
	}, http.StatusOK, nil)
	defer srv.Close()

	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, ""); err != nil {
		t.Fatalf("execute: %v", err)
	}

	pathsRaw, err := os.ReadFile(pathsFile)
	if err != nil {
		t.Fatalf("read paths: %v", err)
	}
	paths := strings.Fields(string(pathsRaw))
	if len(paths) != 2 {
		t.Fatalf("temp paths = %v, want 2", paths)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("temp values file %s was not removed (err=%v)", path, err)
		}
	}

	dump, err := os.ReadFile(dumpFile)
	if err != nil {
		t.Fatalf("read dump: %v", err)
	}
	if got := strings.Count(string(dump), "mode=600"); got != 2 {
		t.Fatalf("temp modes = %q, want two 600 entries", dump)
	}
	first := strings.Index(string(dump), "password: first-secret")
	second := strings.Index(string(dump), "password: second-secret")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("values order in dump = %q", dump)
	}
}

func TestGenerateHelmFailureEmitsNothing(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "Chart.yaml"), "apiVersion: v2\nname: fail\nversion: 0.1.0\n")
	writeTestFile(t, filepath.Join(dir, "values.yaml"), "password: plain\n")
	installFakeHelm(t, `echo 'helm exploded' >&2
exit 1`)

	srv := stubBackend(t, map[string]string{}, http.StatusOK, nil)
	defer srv.Close()

	out, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, "")
	if err == nil {
		t.Fatal("expected Helm failure")
	}
	if out != "" {
		t.Fatalf("stdout must be empty on Helm failure, got %q", out)
	}
	if !strings.Contains(err.Error(), "helm failed") || !strings.Contains(err.Error(), "helm exploded") {
		t.Fatalf("error = %v", err)
	}
}

func TestGenerateHelmBackendFailureEmitsNothing(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "Chart.yaml"), "apiVersion: v2\nname: backend\nversion: 0.1.0\n")
	writeTestFile(t, filepath.Join(dir, "values.yaml"), "password: <ans:payments/dev/main#missing>\n")

	srv := stubBackend(t, nil, http.StatusNotFound, []string{"payments/dev/main#missing"})
	defer srv.Close()

	out, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, "")
	if err == nil {
		t.Fatal("expected backend failure")
	}
	if out != "" {
		t.Fatalf("stdout must be empty on backend failure, got %q", out)
	}
	var typed *resolve.Error
	if !errors.As(err, &typed) || typed.Code != resolve.CodeReferenceNotFound {
		t.Fatalf("error = %v, want reference_not_found", err)
	}
}

func TestGenerateHelmCleansTempOnFailure(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "Chart.yaml"), "apiVersion: v2\nname: cleanup\nversion: 0.1.0\n")
	writeTestFile(t, filepath.Join(dir, "values.yaml"), "password: <ans:payments/dev/main#first>\n")
	writeTestFile(t, filepath.Join(dir, "extra.yaml"), "password: <ans:payments/dev/main#second>\n")

	pathsFile := filepath.Join(t.TempDir(), "paths.txt")
	t.Setenv("VALUES_PATHS", pathsFile)
	t.Setenv("ARGOCD_ENV_HELM_VALUES_FILES", "values.yaml;extra.yaml")
	installFakeHelm(t, `set -eu
prev=""
for arg in "$@"; do
  if [ "$prev" = "--values" ]; then
    printf '%s\n' "$arg" >> "$VALUES_PATHS"
  fi
  prev="$arg"
done
echo 'chart failed' >&2
exit 1`)

	srv := stubBackend(t, map[string]string{
		"payments/dev/main#first":  "first-secret",
		"payments/dev/main#second": "second-secret",
	}, http.StatusOK, nil)
	defer srv.Close()

	if _, _, err := execute(t, []string{"--backend", srv.URL, "--token", "test-token", "generate", "--path", dir}, ""); err == nil {
		t.Fatal("expected Helm failure")
	}

	pathsRaw, err := os.ReadFile(pathsFile)
	if err != nil {
		t.Fatalf("read paths: %v", err)
	}
	for _, path := range strings.Fields(string(pathsRaw)) {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("temp values file %s was not removed after failure (err=%v)", path, err)
		}
	}
}

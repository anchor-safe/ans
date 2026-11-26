package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateCommandPlainSource(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.yaml"), []byte("data:\n  password: ans:payments/main#db-password\n"), 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ans.yaml"), []byte("marker: true\n"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	srv := stubBackend(t, map[string]string{"payments/main#db-password": "s3cr3t"}, http.StatusOK, nil)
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

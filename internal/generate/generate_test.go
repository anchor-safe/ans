package generate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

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

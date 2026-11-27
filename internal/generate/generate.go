// Package generate detects the kind of an application source and renders it to
// a single YAML stream before reference resolution.
package generate

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Kind is the detected source type.
type Kind string

const (
	// Helm means a local chart with Chart.yaml.
	Helm Kind = "helm"
	// RemoteHelm means a chart rendered from a Helm repository.
	RemoteHelm Kind = "helm-remote"
	// Kustomize means a kustomization file is present.
	Kustomize Kind = "kustomize"
	// Plain means top-level YAML files without a chart or kustomization.
	Plain Kind = "plain"
)

// Detect reports which renderer applies to dir.
func Detect(dir string) Kind {
	if exists(filepath.Join(dir, "Chart.yaml")) {
		return Helm
	}
	for _, name := range []string{"kustomization.yaml", "kustomization.yml", "Kustomization"} {
		if exists(filepath.Join(dir, name)) {
			return Kustomize
		}
	}
	return Plain
}

// Render produces the manifests for dir using the detected renderer.
func Render(ctx context.Context, dir, release, namespace string, valuesFiles []string) (Kind, []byte, error) {
	return RenderLocal(ctx, dir, release, namespace, valuesFiles, nil)
}

// RenderLocal renders a local source. valuesStdin, when non-nil, is passed to
// Helm as an additional values stream; this lets callers resolve values before
// Helm without writing a temporary file.
func RenderLocal(ctx context.Context, dir, release, namespace string, valuesFiles []string, valuesStdin []byte) (Kind, []byte, error) {
	kind := Detect(dir)
	switch kind {
	case Helm:
		args := []string{"template", release, ".", "--namespace", namespace, "--include-crds"}
		for _, file := range valuesFiles {
			args = append(args, "--values", file)
		}
		if valuesStdin != nil {
			args = append(args, "--values", "-")
		}
		out, err := runCommand(ctx, dir, valuesStdin, "helm", args...)
		return kind, out, err
	case Kustomize:
		out, err := run(ctx, dir, "kustomize", "build", ".")
		return kind, out, err
	default:
		out, err := renderPlain(dir)
		return kind, out, err
	}
}

// RemoteOptions configures rendering a chart from a Helm repository.
type RemoteOptions struct {
	RepoURL     string
	Chart       string
	Version     string
	ReleaseName string
	Credentials CredentialOptions
	ValuesStdin []byte
}

// RenderRemote renders a chart from a Helm repository without vendoring the
// chart into the source directory. Values files and ValuesStdin are passed to
// Helm as-is; callers that resolve placeholders in values must prepare them
// before calling this function.
func RenderRemote(ctx context.Context, dir, release, namespace string, valuesFiles []string, opts RemoteOptions) (Kind, []byte, error) {
	if opts.RepoURL == "" {
		return RemoteHelm, nil, fmt.Errorf("remote helm: repository URL is required")
	}
	if opts.Chart == "" {
		return RemoteHelm, nil, fmt.Errorf("remote helm: chart name is required")
	}
	creds, err := ResolveCredentials(opts.Credentials)
	if err != nil {
		return RemoteHelm, nil, fmt.Errorf("remote helm credentials: %w", err)
	}

	args := []string{"template"}
	if opts.ReleaseName != "" {
		release = opts.ReleaseName
	}
	args = append(args,
		release,
		opts.Chart,
		"--repo", opts.RepoURL,
		"--namespace", namespace,
		"--include-crds",
	)
	if opts.Version != "" {
		args = append(args, "--version", opts.Version)
	}
	args = append(args, creds.Args()...)
	for _, file := range valuesFiles {
		args = append(args, "--values", file)
	}
	if opts.ValuesStdin != nil {
		args = append(args, "--values", "-")
	}

	out, err := runCommand(ctx, dir, opts.ValuesStdin, "helm", args...)
	return RemoteHelm, out, err
}

func renderPlain(dir string) ([]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read source directory: %w", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == "ans.yaml" {
			continue
		}
		if strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".yml") {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	var out bytes.Buffer
	for i, name := range names {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", name, err)
		}
		if i > 0 {
			out.WriteString("---\n")
		}
		out.Write(raw)
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			out.WriteByte('\n')
		}
	}
	return out.Bytes(), nil
}

func run(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	return runCommand(ctx, dir, nil, name, args...)
}

func runCommand(ctx context.Context, dir string, stdin []byte, name string, args ...string) ([]byte, error) {
	if _, err := exec.LookPath(name); err != nil {
		return nil, fmt.Errorf("%s is required for this source kind but was not found in PATH", name)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			return nil, fmt.Errorf("%s failed: %w", name, err)
		}
		return nil, fmt.Errorf("%s failed: %w: %s", name, err, message)
	}
	return out, nil
}

func exists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

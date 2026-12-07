package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/client"
	"github.com/anchor-safe/ans/internal/generate"
	"github.com/anchor-safe/ans/internal/resolve"
)

func newGenerateCommand(g *globals) *cobra.Command {
	var path string
	cmd := &cobra.Command{
		Use:   "generate",
		Short: "Detect the source kind, render it and resolve references",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			release := envOr("ARGOCD_APP_NAME", "release")
			namespace := envOr("ARGOCD_APP_NAMESPACE", "default")
			remote, err := remoteOptions()
			if err != nil {
				return err
			}

			c, err := g.client()
			if err != nil {
				return err
			}
			resolver := &resolve.Resolver{Backend: &clientBackend{client: c}}
			app := argoApplicationRef()
			register := func(refs []string) {
				registerApplicationRefs(cmd.Context(), c, app, refs)
			}

			values := valuesFiles()
			helmSource := remote != nil || generate.Detect(path) == generate.Helm
			var valuesRefs []string
			var valuesStdin []byte
			var cleanup func()
			if helmSource {
				if len(values) == 0 && hasValuesFile(path) {
					values = []string{"values.yaml"}
				}
				values, valuesStdin, valuesRefs, cleanup, err = prepareValues(cmd.Context(), resolver, path, values, register)
				if err != nil {
					return err
				}
				defer cleanup()
			}

			var kind generate.Kind
			var rendered []byte
			if remote != nil {
				if remote.ReleaseName != "" {
					release = remote.ReleaseName
				}
				remote.ValuesStdin = valuesStdin
				kind, rendered, err = generate.RenderRemote(cmd.Context(), path, release, namespace, values, *remote)
			} else {
				kind, rendered, err = generate.RenderLocal(cmd.Context(), path, release, namespace, values, valuesStdin)
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "detected source: %s\n", kind)

			if app != nil {
				renderedRefs, err := resolve.Collect(rendered)
				if err != nil {
					return err
				}
				all := append([]string(nil), valuesRefs...)
				for _, ref := range renderedRefs {
					all = append(all, ref.Key())
				}
				register(uniqueRefs(all))
			}

			out, err := resolver.Process(cmd.Context(), rendered)
			if err != nil {
				return err
			}
			_, err = cmd.OutOrStdout().Write(out)
			return err
		},
	}
	cmd.Flags().StringVar(&path, "path", ".", "source directory to render")
	return cmd
}

func valuesFiles() []string {
	raw := os.Getenv("ARGOCD_ENV_HELM_VALUES_FILES")
	if raw == "" {
		return nil
	}
	var files []string
	for _, part := range strings.Split(raw, ";") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			files = append(files, trimmed)
		}
	}
	return files
}

// prepareValues collects and registers references, then resolves values before
// Helm runs. A single file is returned as an in-memory stream; multiple files
// are written as ordered 0600 temp files and removed by cleanup.
func prepareValues(ctx context.Context, resolver *resolve.Resolver, baseDir string, files []string, register func([]string)) ([]string, []byte, []string, func(), error) {
	if len(files) == 0 {
		return nil, nil, nil, func() {}, nil
	}

	type rawValues struct {
		name string
		raw  []byte
	}
	raws := make([]rawValues, 0, len(files))
	refs := make([]string, 0)
	for _, file := range files {
		raw, err := readValuesFile(baseDir, file)
		if err != nil {
			return nil, nil, nil, func() {}, err
		}
		collected, err := resolve.Collect(raw)
		if err != nil {
			return nil, nil, nil, func() {}, fmt.Errorf("collect values %s: %w", file, err)
		}
		for _, ref := range collected {
			refs = append(refs, ref.Key())
		}
		raws = append(raws, rawValues{name: file, raw: raw})
	}
	refs = uniqueRefs(refs)
	if register != nil && len(refs) > 0 {
		register(refs)
	}

	if len(raws) == 1 {
		processed, err := resolver.Process(ctx, raws[0].raw)
		if err != nil {
			return nil, nil, nil, func() {}, fmt.Errorf("resolve values %s: %w", raws[0].name, err)
		}
		return nil, processed, refs, func() {}, nil
	}

	dir, err := os.MkdirTemp("", "ans-values-")
	if err != nil {
		return nil, nil, nil, func() {}, fmt.Errorf("create values temp dir: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(dir) }

	paths := make([]string, 0, len(raws))
	for index, item := range raws {
		processed, err := resolver.Process(ctx, item.raw)
		if err != nil {
			cleanup()
			return nil, nil, nil, func() {}, fmt.Errorf("resolve values %s: %w", item.name, err)
		}
		target := filepath.Join(dir, fmt.Sprintf("values-%d.yaml", index))
		if err := os.WriteFile(target, processed, 0o600); err != nil {
			cleanup()
			return nil, nil, nil, func() {}, fmt.Errorf("write resolved values %s: %w", item.name, err)
		}
		paths = append(paths, target)
	}
	return paths, nil, refs, cleanup, nil
}

func readValuesFile(baseDir, file string) ([]byte, error) {
	path := file
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read values %s: %w", file, err)
	}
	return raw, nil
}

func hasValuesFile(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "values.yaml"))
	return err == nil && !info.IsDir()
}

// argoApplicationRef returns the CMP application identity. It is nil outside
// Argo, where refresh registration is not needed.
func argoApplicationRef() *client.ApplicationRef {
	name := strings.TrimSpace(os.Getenv("ARGOCD_APP_NAME"))
	if name == "" {
		return nil
	}
	return &client.ApplicationRef{
		Name:     name,
		Project:  strings.TrimSpace(os.Getenv("ARGOCD_APP_PROJECT_NAME")),
		Repo:     strings.TrimSpace(os.Getenv("ARGOCD_APP_SOURCE_REPO_URL")),
		Path:     strings.TrimSpace(os.Getenv("ARGOCD_APP_SOURCE_PATH")),
		Revision: strings.TrimSpace(os.Getenv("ARGOCD_APP_SOURCE_TARGET_REVISION")),
	}
}

// registerApplicationRefs is best-effort: the index improves refresh targeting
// but must never fail a render.
func registerApplicationRefs(ctx context.Context, c *client.Client, app *client.ApplicationRef, refs []string) {
	if app == nil {
		return
	}
	next := *app
	next.Refs = uniqueRefs(refs)
	if err := c.RegisterApplicationRefs(ctx, next); err != nil {
		fmt.Fprintf(os.Stderr, "register application refs: %v\n", err)
	}
}

func uniqueRefs(refs []string) []string {
	seen := make(map[string]struct{}, len(refs))
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		if _, ok := seen[ref]; ok {
			continue
		}
		seen[ref] = struct{}{}
		out = append(out, ref)
	}
	sort.Strings(out)
	return out
}

// remoteOptions returns nil when HELM_REPO_URL is unset, preserving the local
// Helm/Kustomize/plain path. It reads only plugin parameters; credentials are
// resolved later from the mounted directory.
func remoteOptions() (*generate.RemoteOptions, error) {
	repoURL := envOr("ARGOCD_ENV_HELM_REPO_URL", "")
	if repoURL == "" {
		return nil, nil
	}
	chart := envOr("ARGOCD_ENV_HELM_CHART_NAME", "")
	if chart == "" {
		return nil, errors.New("HELM_CHART_NAME is required when HELM_REPO_URL is set")
	}
	insecure, err := envBool("ARGOCD_ENV_HELM_INSECURE_SKIP_TLS_VERIFY", "ANS_HELM_INSECURE_SKIP_TLS_VERIFY")
	if err != nil {
		return nil, err
	}
	passCredentials, err := envBool("ARGOCD_ENV_HELM_PASS_CREDENTIALS", "ANS_HELM_PASS_CREDENTIALS")
	if err != nil {
		return nil, err
	}
	return &generate.RemoteOptions{
		RepoURL:     repoURL,
		Chart:       chart,
		Version:     envOr("ARGOCD_ENV_HELM_CHART_VERSION", ""),
		ReleaseName: envOr("ARGOCD_ENV_HELM_RELEASE_NAME", ""),
		Credentials: generate.CredentialOptions{
			Dir:                   envOr("ANS_HELM_CREDENTIALS_DIR", "/app/ans/secret"),
			Type:                  envPair("ARGOCD_ENV_HELM_CREDENTIALS_TYPE", "ANS_HELM_CREDENTIALS_TYPE"),
			UsernameFile:          envPair("ARGOCD_ENV_HELM_USERNAME_FILE", "ANS_HELM_USERNAME_FILE"),
			PasswordFile:          envPair("ARGOCD_ENV_HELM_PASSWORD_FILE", "ANS_HELM_PASSWORD_FILE"),
			CAFile:                envPair("ARGOCD_ENV_HELM_CA_FILE", "ANS_HELM_CA_FILE"),
			CertFile:              envPair("ARGOCD_ENV_HELM_CERT_FILE", "ANS_HELM_CERT_FILE"),
			KeyFile:               envPair("ARGOCD_ENV_HELM_KEY_FILE", "ANS_HELM_KEY_FILE"),
			InsecureSkipTLSVerify: insecure,
			PassCredentials:       passCredentials,
		},
	}, nil
}

// envPair prefers the CMP-provided ARGOCD_ENV_ value and falls back to the
// chart-level ANS_ default.
func envPair(primary, fallback string) string {
	return firstNonEmpty(envOr(primary, ""), envOr(fallback, ""))
}

func envBool(primary, fallback string) (bool, error) {
	raw := strings.TrimSpace(envPair(primary, fallback))
	if raw == "" {
		return false, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be a boolean: %w", primary, err)
	}
	return value, nil
}

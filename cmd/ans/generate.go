package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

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
			kind, rendered, err := generate.Render(cmd.Context(), path, release, namespace, valuesFiles())
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.ErrOrStderr(), "detected source: %s\n", kind)

			c, err := g.client()
			if err != nil {
				return err
			}
			resolver := &resolve.Resolver{Backend: &clientBackend{client: c}}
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

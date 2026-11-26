// Command ans is the Anchor Safe CLI.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/client"
)

const (
	exitOK              = 0
	exitError           = 1
	exitUsage           = 2
	exitNotFound        = 4
	exitUnauthenticated = 5
)

func main() {
	os.Exit(run())
}

func run() int {
	root := newRootCommand()
	if err := root.Execute(); err != nil {
		var usage usageError
		if errors.As(err, &usage) {
			fmt.Fprintln(os.Stderr, "ans:", err)
			fmt.Fprintln(os.Stderr, root.UsageString())
			return exitUsage
		}
		var apiErr *client.Error
		if errors.As(err, &apiErr) {
			fmt.Fprintln(os.Stderr, "ans:", err)
			switch apiErr.Status {
			case 401:
				return exitUnauthenticated
			case 404:
				return exitNotFound
			}
			return exitError
		}
		fmt.Fprintln(os.Stderr, "ans:", err)
		return exitError
	}
	return exitOK
}

func newRootCommand() *cobra.Command {
	g := &globals{}
	root := &cobra.Command{
		Use:           "ans",
		Short:         "Anchor Safe secret store client",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	flags := root.PersistentFlags()
	flags.StringVar(&g.config, "config", "", "path to a YAML config file")
	flags.StringVar(&g.backend, "backend", "", "backend base URL (default ANS_BACKEND or config)")
	flags.StringVar(&g.token, "token", "", "bearer token (default ANS_TOKEN or config)")
	flags.StringVar(&g.tokenFile, "token-file", "", "file containing the bearer token")
	root.AddCommand(
		newSetCommand(g),
		newGetCommand(g),
		newDeleteCommand(g),
		newProjectsCommand(g),
		newFieldsCommand(g),
		newResolveCommand(g),
		newGenerateCommand(g),
		newTokenCommand(g),
	)
	return root
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

type usageError struct{ err error }

func (u usageError) Error() string { return u.err.Error() }
func (u usageError) Unwrap() error { return u.err }

func exactArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != n {
			return usageError{fmt.Errorf("expected %d arguments, got %d", n, len(args))}
		}
		return nil
	}
}

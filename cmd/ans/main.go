// Command ans is the Anchor Safe CLI.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/client"
	"github.com/anchor-safe/ans/internal/model"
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
		newSecretsCommand(g),
		newEnvCommand(g),
		newFieldsCommand(g),
		newResolveCommand(g),
		newCheckCommand(g),
		newUsageCommand(g),
		newGenerateCommand(g),
		newProjectCommand(g),
		newSecretCommand(g),
		newTokenCommand(g),
		newClusterCommand(g),
		newAnchorageCommand(g),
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

// parseFieldRef parses project/env/secret#field.
func parseFieldRef(arg string) (project, env, secret, field string, err error) {
	scope, field, ok := strings.Cut(arg, "#")
	if !ok || field == "" || strings.Contains(field, "/") || !model.ValidField(field) {
		return "", "", "", "", usageError{fmt.Errorf("invalid reference %q, want project/env/secret#field", arg)}
	}
	parts := strings.Split(scope, "/")
	if len(parts) != 3 {
		return "", "", "", "", usageError{fmt.Errorf("invalid reference %q, want project/env/secret#field", arg)}
	}
	project, env, secret = parts[0], parts[1], parts[2]
	if !model.ValidProject(project) || !model.ValidEnv(env) || !model.ValidSecret(secret) {
		return "", "", "", "", usageError{fmt.Errorf("invalid reference %q, want project/env/secret#field", arg)}
	}
	return project, env, secret, field, nil
}

// parseSecretRef parses project/env/secret without a field.
func parseSecretRef(arg string) (project, env, secret string, err error) {
	if strings.Contains(arg, "#") {
		return "", "", "", usageError{fmt.Errorf("invalid reference %q, want project/env/secret", arg)}
	}
	parts := strings.Split(arg, "/")
	if len(parts) != 3 {
		return "", "", "", usageError{fmt.Errorf("invalid reference %q, want project/env/secret", arg)}
	}
	project, env, secret = parts[0], parts[1], parts[2]
	if !model.ValidProject(project) || !model.ValidEnv(env) || !model.ValidSecret(secret) {
		return "", "", "", usageError{fmt.Errorf("invalid reference %q, want project/env/secret", arg)}
	}
	return project, env, secret, nil
}

// parseEnvRef parses project/env.
func parseEnvRef(arg string) (project, env string, err error) {
	if strings.Contains(arg, "#") {
		return "", "", usageError{fmt.Errorf("invalid reference %q, want project/env", arg)}
	}
	parts := strings.Split(arg, "/")
	if len(parts) != 2 {
		return "", "", usageError{fmt.Errorf("invalid reference %q, want project/env", arg)}
	}
	project, env = parts[0], parts[1]
	if !model.ValidProject(project) || !model.ValidEnv(env) {
		return "", "", usageError{fmt.Errorf("invalid reference %q, want project/env", arg)}
	}
	return project, env, nil
}

func exactArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != n {
			return usageError{fmt.Errorf("expected %d arguments, got %d", n, len(args))}
		}
		return nil
	}
}

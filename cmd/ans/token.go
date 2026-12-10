package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/model"
)

func newTokenCommand(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Manage scoped identity tokens (admin only)",
	}
	cmd.AddCommand(newTokenCreateCommand(g), newTokenListCommand(g), newTokenRotateCommand(g), newTokenRevokeCommand(g))
	return cmd
}

func newTokenCreateCommand(g *globals) *cobra.Command {
	var name string
	var admin bool
	var canRegisterApps bool
	var projects []string
	var envs []string
	var secrets []string
	var expiresIn time.Duration
	var noExpiry bool
	cmd := &cobra.Command{
		Use:   "create --name <name> [--project <project>:viewer|editor]... [--env <project>/<env>:viewer|editor]... [--secret <project>/<env>/<secret>:viewer|editor]... [--admin] [--can-register-apps] [--expires-in <duration> | --no-expiry]",
		Short: "Create an identity and print its token once",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(name) == "" {
				return usageError{errors.New("--name is required")}
			}
			bindings, err := parseBindings(append(append(append([]string(nil), projects...), envs...), secrets...))
			if err != nil {
				return usageError{err}
			}
			expiry, err := expiryFromFlags(expiresIn, noExpiry)
			if err != nil {
				return usageError{err}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			created, err := c.CreateIdentityWithCapabilities(cmd.Context(), name, admin, canRegisterApps, bindings, expiry)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "id: %s\nname: %s\nexpires: %s\ntoken: %s\n", created.ID, created.Name, formatIdentityExpiry(created.ExpiresAt), created.Token)
			fmt.Fprintln(cmd.ErrOrStderr(), "store this token now; it will not be shown again")
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "identity name")
	cmd.Flags().BoolVar(&admin, "admin", false, "grant the global admin role")
	cmd.Flags().BoolVar(&canRegisterApps, "can-register-apps", false, "allow registering Argo application references")
	cmd.Flags().StringArrayVar(&projects, "project", nil, "binding as project:viewer or project:editor (repeatable)")
	cmd.Flags().StringArrayVar(&envs, "env", nil, "binding as project/env:viewer or project/env:editor (repeatable)")
	cmd.Flags().StringArrayVar(&secrets, "secret", nil, "binding as project/env/secret:viewer or project/env/secret:editor (repeatable)")
	cmd.Flags().DurationVar(&expiresIn, "expires-in", 0, "token lifetime, e.g. 720h; omitted uses the server default")
	cmd.Flags().BoolVar(&noExpiry, "no-expiry", false, "create a token that never expires")
	return cmd
}

func newTokenListCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List identities, bindings and expiry",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := g.client()
			if err != nil {
				return err
			}
			identities, err := c.ListIdentities(cmd.Context())
			if err != nil {
				return err
			}
			for _, identity := range identities {
				state := "valid"
				if identity.Expired {
					state = "expired"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%t\t%s\t%s\t%s\n", identity.ID, identity.Name, identity.Admin, formatBindings(identity.Bindings), formatIdentityExpiry(identity.ExpiresAt), state)
			}
			return nil
		},
	}
}

func newTokenRotateCommand(g *globals) *cobra.Command {
	var expiresIn time.Duration
	var noExpiry bool
	cmd := &cobra.Command{
		Use:   "rotate <id> [--expires-in <duration> | --no-expiry]",
		Short: "Replace an identity token and print the new one once",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			expiry, err := expiryFromFlags(expiresIn, noExpiry)
			if err != nil {
				return usageError{err}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			rotated, err := c.RotateIdentity(cmd.Context(), args[0], expiry)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "id: %s\nname: %s\nexpires: %s\ntoken: %s\n", rotated.ID, rotated.Name, formatIdentityExpiry(rotated.ExpiresAt), rotated.Token)
			fmt.Fprintln(cmd.ErrOrStderr(), "store this token now; it will not be shown again")
			return nil
		},
	}
	cmd.Flags().DurationVar(&expiresIn, "expires-in", 0, "new lifetime, e.g. 720h; omitted preserves the current mode")
	cmd.Flags().BoolVar(&noExpiry, "no-expiry", false, "make the rotated token never expire")
	return cmd
}

func expiryFromFlags(expiresIn time.Duration, noExpiry bool) (*int64, error) {
	if expiresIn < 0 {
		return nil, errors.New("--expires-in must be positive")
	}
	if noExpiry && expiresIn > 0 {
		return nil, errors.New("--expires-in and --no-expiry are mutually exclusive")
	}
	if noExpiry {
		never := int64(0)
		return &never, nil
	}
	if expiresIn == 0 {
		return nil, nil
	}
	if expiresIn%time.Second != 0 {
		return nil, errors.New("--expires-in must be a whole number of seconds")
	}
	seconds := int64(expiresIn / time.Second)
	return &seconds, nil
}

func formatIdentityExpiry(expiresAt *time.Time) string {
	if expiresAt == nil {
		return "never"
	}
	return expiresAt.UTC().Format(time.RFC3339)
}

func newTokenRevokeCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "revoke <id>",
		Short: "Revoke an identity",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.DeleteIdentity(cmd.Context(), args[0]); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "revoked")
			return nil
		},
	}
}

func parseBindings(values []string) (map[string]string, error) {
	bindings := map[string]string{}
	for _, value := range values {
		scope, role, ok := strings.Cut(value, ":")
		if !ok || scope == "" || role == "" {
			return nil, fmt.Errorf("invalid binding %q, want <scope>:viewer or <scope>:editor", value)
		}
		if role != "viewer" && role != "editor" {
			return nil, fmt.Errorf("invalid role %q for %q", role, scope)
		}
		if !validBindingScope(scope) {
			return nil, fmt.Errorf("invalid binding scope %q", scope)
		}
		bindings[scope] = role
	}
	return bindings, nil
}

func validBindingScope(scope string) bool {
	parts := strings.Split(scope, "/")
	switch len(parts) {
	case 1:
		return model.ValidProject(parts[0])
	case 2:
		return model.ValidProject(parts[0]) && model.ValidEnv(parts[1])
	case 3:
		return model.ValidProject(parts[0]) && model.ValidEnv(parts[1]) && model.ValidSecret(parts[2])
	default:
		return false
	}
}

func formatBindings(bindings map[string]string) string {
	parts := make([]string, 0, len(bindings))
	for project, role := range bindings {
		parts = append(parts, project+":"+role)
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

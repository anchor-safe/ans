package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/model"
)

func newTokenCommand(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Manage scoped identity tokens (admin only)",
	}
	cmd.AddCommand(newTokenCreateCommand(g), newTokenListCommand(g), newTokenRevokeCommand(g))
	return cmd
}

func newTokenCreateCommand(g *globals) *cobra.Command {
	var name string
	var admin bool
	var projects []string
	var secrets []string
	cmd := &cobra.Command{
		Use:   "create --name <name> [--project <project>:viewer|editor]... [--secret <project>/<secret>:viewer|editor]... [--admin]",
		Short: "Create an identity and print its token once",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(name) == "" {
				return usageError{errors.New("--name is required")}
			}
			bindings, err := parseBindings(append(append([]string(nil), projects...), secrets...))
			if err != nil {
				return usageError{err}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			created, err := c.CreateIdentity(cmd.Context(), name, admin, bindings)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "id: %s\nname: %s\ntoken: %s\n", created.ID, created.Name, created.Token)
			fmt.Fprintln(cmd.ErrOrStderr(), "store this token now; it will not be shown again")
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "identity name")
	cmd.Flags().BoolVar(&admin, "admin", false, "grant the global admin role")
	cmd.Flags().StringArrayVar(&projects, "project", nil, "binding as project:viewer or project:editor (repeatable)")
	cmd.Flags().StringArrayVar(&secrets, "secret", nil, "binding as project/secret:viewer or project/secret:editor (repeatable)")
	return cmd
}

func newTokenListCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List identities and bindings",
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
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%t\t%s\n", identity.ID, identity.Name, identity.Admin, formatBindings(identity.Bindings))
			}
			return nil
		},
	}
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
	if strings.Contains(scope, "/") {
		project, secret, ok := strings.Cut(scope, "/")
		return ok && !strings.Contains(secret, "/") && model.ValidProject(project) && model.ValidSecret(secret)
	}
	return model.ValidProject(scope)
}

func formatBindings(bindings map[string]string) string {
	parts := make([]string, 0, len(bindings))
	for project, role := range bindings {
		parts = append(parts, project+":"+role)
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

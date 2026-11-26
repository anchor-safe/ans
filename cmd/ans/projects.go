package main

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/model"
)

func newProjectsCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "projects",
		Short: "List projects, revisions and visible secret counts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := g.client()
			if err != nil {
				return err
			}
			projects, err := c.ListProjects(cmd.Context())
			if err != nil {
				return err
			}
			for _, project := range projects {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%d\t%d\n", project.Name, project.Revision, project.SecretCount); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newSecretsCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "secrets <project>",
		Short: "List secret names, field counts and revisions",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !model.ValidProject(args[0]) {
				return usageError{fmt.Errorf("invalid project name %q", args[0])}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			project, err := c.GetProject(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			names := make([]string, 0, len(project.Secrets))
			for name := range project.Secrets {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				secret := project.Secrets[name]
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%d\t%d\n", name, len(secret.Fields), secret.Revision); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newFieldsCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "fields <project>/<secret>",
		Short: "List field names in a secret",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, secret, err := parseSecretRef(args[0])
			if err != nil {
				return err
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			metadata, err := c.GetProject(cmd.Context(), project)
			if err != nil {
				return err
			}
			summary, ok := metadata.Secrets[secret]
			if !ok {
				return fmt.Errorf("secret %q not found in project %q", secret, project)
			}
			names := append([]string(nil), summary.Fields...)
			sort.Strings(names)
			for _, name := range names {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), name); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newProjectCommand(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project",
		Short: "Manage projects (admin only)",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "create <name>",
		Short: "Create an empty project",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !model.ValidProject(args[0]) {
				return usageError{fmt.Errorf("invalid project name %q", args[0])}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			revision, err := c.CreateProject(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "created %s (revision %d)\n", args[0], revision)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "delete <name>",
		Short: "Delete a project and all its secrets",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !model.ValidProject(args[0]) {
				return usageError{fmt.Errorf("invalid project name %q", args[0])}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.DeleteProject(cmd.Context(), args[0]); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "deleted %s\n", args[0])
			return nil
		},
	})
	return cmd
}

func newSecretCommand(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "secret",
		Short: "Manage secrets",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "create <project>/<secret>",
		Short: "Create an empty secret",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, secret, err := parseSecretRef(args[0])
			if err != nil {
				return err
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			secretRevision, projectRevision, err := c.CreateSecret(cmd.Context(), project, secret)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "created %s/%s (project %d, secret %d)\n", project, secret, projectRevision, secretRevision)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "delete <project>/<secret>",
		Short: "Delete a secret and all its fields",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, secret, err := parseSecretRef(args[0])
			if err != nil {
				return err
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.DeleteSecret(cmd.Context(), project, secret); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "deleted %s/%s\n", project, secret)
			return nil
		},
	})
	return cmd
}

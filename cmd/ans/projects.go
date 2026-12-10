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
		Short: "List projects, revisions and visible environment/secret counts",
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
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%d\t%d\t%d\n", project.Name, project.Revision, project.EnvCount, project.SecretCount); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newEnvCommand(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "env",
		Short: "Manage project environments",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "create <project> <env>",
		Short: "Create an environment",
		Args:  exactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, env := args[0], args[1]
			if !model.ValidProject(project) || !model.ValidEnv(env) {
				return usageError{fmt.Errorf("invalid project or environment name")}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			revision, err := c.CreateEnv(cmd.Context(), project, env, cmd.Flag("description").Value.String())
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "created %s/%s (project revision %d)\n", project, env, revision)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "delete <project> <env>",
		Short: "Delete an empty environment",
		Args:  exactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, env := args[0], args[1]
			if !model.ValidProject(project) || !model.ValidEnv(env) {
				return usageError{fmt.Errorf("invalid project or environment name")}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.DeleteEnv(cmd.Context(), project, env); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "deleted %s/%s\n", project, env)
			return nil
		},
	})
	create := cmd.Commands()[0]
	create.Flags().String("description", "", "environment description")
	return cmd
}

func newSecretsCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "secrets <project>/<env>",
		Short: "List secret names, field counts and revisions in an environment",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, env, err := parseEnvRef(args[0])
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
			envMeta, ok := metadata.Envs[env]
			if !ok {
				return fmt.Errorf("environment %q not found in project %q", env, project)
			}
			names := make([]string, 0, len(envMeta.Secrets))
			for name := range envMeta.Secrets {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				secret := envMeta.Secrets[name]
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
		Use:   "fields <project>/<env>/<secret>",
		Short: "List field names in a secret",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, env, secret, err := parseSecretRef(args[0])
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
			envMeta, ok := metadata.Envs[env]
			if !ok {
				return fmt.Errorf("environment %q not found in project %q", env, project)
			}
			summary, ok := envMeta.Secrets[secret]
			if !ok {
				return fmt.Errorf("secret %q not found in %s/%s", secret, project, env)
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
		Use:   "create <project>/<env>/<secret>",
		Short: "Create an empty secret",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, env, secret, err := parseSecretRef(args[0])
			if err != nil {
				return err
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			secretRevision, projectRevision, err := c.CreateSecret(cmd.Context(), project, env, secret)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "created %s/%s/%s (project %d, secret %d)\n", project, env, secret, projectRevision, secretRevision)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "delete <project>/<env>/<secret>",
		Short: "Delete a secret and all its fields",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, env, secret, err := parseSecretRef(args[0])
			if err != nil {
				return err
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.DeleteSecret(cmd.Context(), project, env, secret); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "deleted %s/%s/%s\n", project, env, secret)
			return nil
		},
	})
	return cmd
}

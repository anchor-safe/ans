package main

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/client"
)

func newUsageCommand(g *globals) *cobra.Command {
	usageCmd := &cobra.Command{
		Use:   "usage",
		Short: "Record where and by whom a secret is used",
	}
	var usage client.Usage
	var clear bool
	register := &cobra.Command{
		Use:   "register [project/env/secret#field...]",
		Short: "Register or replace a usage record; --clear removes it",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if usage.Kind == "" || usage.Name == "" {
				return usageError{err: errors.New("--kind and --name are required")}
			}
			if clear && len(args) > 0 {
				return usageError{err: errors.New("--clear does not accept references")}
			}
			if !clear && len(args) == 0 {
				return usageError{err: errors.New("at least one reference or --clear is required")}
			}
			refs := make([]string, 0, len(args))
			for _, arg := range args {
				project, env, secret, field, err := parseFieldRef(arg)
				if err != nil {
					return err
				}
				refs = append(refs, project+"/"+env+"/"+secret+"#"+field)
			}
			usage.Refs = refs
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.UpsertUsage(cmd.Context(), usage); err != nil {
				var apiErr *client.Error
				if errors.As(err, &apiErr) && apiErr.Status == 400 {
					return usageError{err: err}
				}
				return err
			}
			if clear {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "cleared %s %s\n", usage.Kind, usage.Name)
			} else {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "registered %s %s\n", usage.Kind, usage.Name)
			}
			return err
		},
	}
	flags := register.Flags()
	flags.StringVar(&usage.Kind, "kind", "", "consumer kind: argocd, ansible, gitlab or other")
	flags.StringVar(&usage.Name, "name", "", "consumer name (playbook, job, application)")
	flags.StringVar(&usage.Namespace, "namespace", "", "consumer namespace (required for argocd)")
	flags.StringVar(&usage.Project, "project", "", "optional consumer project")
	flags.StringVar(&usage.SourceRepo, "repo", "", "source repository")
	flags.StringVar(&usage.SourcePath, "path", "", "source path (inventory, playbook, pipeline file)")
	flags.StringVar(&usage.SourceRevision, "revision", "", "source revision or ref")
	flags.StringVar(&usage.Owner, "owner", "", "owner team or person")
	flags.BoolVar(&clear, "clear", false, "remove the usage record instead of registering refs")
	usageCmd.AddCommand(register)
	return usageCmd
}

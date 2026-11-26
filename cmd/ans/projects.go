package main

import (
	"fmt"
	"sort"

	"github.com/spf13/cobra"
)

func newProjectsCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "projects",
		Short: "List projects and their revisions",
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
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%d\n", project.Name, project.Revision); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newFieldsCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "fields <project>",
		Short: "List field names in a project",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := g.client()
			if err != nil {
				return err
			}
			project, err := c.GetProject(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			names := make([]string, 0, len(project.Fields))
			for name := range project.Fields {
				names = append(names, name)
			}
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

package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newDeleteCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <project>/<env>/<secret>#<field>",
		Short: "Delete a secret field",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, env, secret, field, err := parseFieldRef(args[0])
			if err != nil {
				return err
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.DeleteField(cmd.Context(), project, env, secret, field); err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), "deleted")
			return nil
		},
	}
}

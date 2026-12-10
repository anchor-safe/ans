package main

import (
	"io"

	"github.com/spf13/cobra"
)

func newGetCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "get <project>/<env>/<secret>#<field>",
		Short: "Reveal a secret field on stdout",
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
			value, _, err := c.GetField(cmd.Context(), project, env, secret, field)
			if err != nil {
				return err
			}
			_, err = io.WriteString(cmd.OutOrStdout(), value)
			return err
		},
	}
}

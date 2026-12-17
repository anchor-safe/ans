package main

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/client"
	"github.com/anchor-safe/ans/internal/resolve"
)

func newCheckCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "check [project/env/secret#field...]",
		Short: "Validate references without revealing values",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			refs := make([]client.Ref, 0, len(args))
			if len(args) > 0 {
				for _, arg := range args {
					project, env, secret, field, err := parseFieldRef(arg)
					if err != nil {
						return err
					}
					refs = append(refs, client.Ref{Project: project, Env: env, Secret: secret, Field: field})
				}
			} else {
				input, err := io.ReadAll(cmd.InOrStdin())
				if err != nil {
					return err
				}
				collected, err := resolve.Collect(input)
				if err != nil {
					return usageError{err: err}
				}
				for _, ref := range collected {
					refs = append(refs, client.Ref{Project: ref.Project, Env: ref.Env, Secret: ref.Secret, Field: ref.Field})
				}
			}
			if len(refs) == 0 {
				return usageError{err: errors.New("no references found")}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.Check(cmd.Context(), refs); err != nil {
				var apiErr *client.Error
				if errors.As(err, &apiErr) && apiErr.Status == 400 {
					return usageError{err: err}
				}
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "ok")
			return err
		},
	}
}

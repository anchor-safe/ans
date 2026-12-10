package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func newSetCommand(g *globals) *cobra.Command {
	var value string
	cmd := &cobra.Command{
		Use:   "set <project>/<env>/<secret>#<field>",
		Short: "Create or replace a secret field",
		Args:  exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			project, env, secret, field, err := parseFieldRef(args[0])
			if err != nil {
				return err
			}
			v, err := resolveValue(cmd, value)
			if err != nil {
				return err
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			projectRevision, secretRevision, err := c.PutField(cmd.Context(), project, env, secret, field, v)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "project %d\tsecret %d\n", projectRevision, secretRevision)
			return nil
		},
	}
	cmd.Flags().StringVar(&value, "value", "", "field value; when omitted, read from stdin")
	return cmd
}

func resolveValue(cmd *cobra.Command, value string) (string, error) {
	if cmd.Flags().Changed("value") {
		return value, nil
	}
	if stdinIsTerminal() {
		fmt.Fprintln(cmd.ErrOrStderr(), "reading value from stdin, end with Ctrl-D")
	}
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", fmt.Errorf("read value from stdin: %w", err)
	}
	s := string(raw)
	s = strings.TrimSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\r")
	return s, nil
}

func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

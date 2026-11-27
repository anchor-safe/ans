package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/anchor-safe/ans/internal/client"
)

func newClusterCommand(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cluster",
		Short: "Inspect and change Raft cluster membership (admin only)",
	}
	cmd.AddCommand(
		newClusterStatusCommand(g),
		newClusterAddVoterCommand(g),
		newClusterRemoveVoterCommand(g),
		newClusterTransferLeaderCommand(g),
	)
	return cmd
}

func newClusterStatusCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Print cluster, store, leader and member state",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := g.client()
			if err != nil {
				return err
			}
			status, err := c.ClusterStatus(cmd.Context())
			if err != nil {
				return err
			}
			leader := "<none>"
			if status.Leader != nil && *status.Leader != "" {
				leader = *status.Leader
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "cluster:\t%s\n", status.ClusterID)
			fmt.Fprintf(out, "store:\t%s\n", status.StoreID)
			fmt.Fprintf(out, "leader:\t%s\n", leader)
			fmt.Fprintf(out, "term:\t%d\n", status.Term)
			fmt.Fprintf(out, "applied:\t%d\n", status.AppliedIndex)
			printClusterMembers(out, status.Members)
			return nil
		},
	}
}

func newClusterAddVoterCommand(g *globals) *cobra.Command {
	var id, address, apiURL string
	cmd := &cobra.Command{
		Use:   "add-voter --id <id> --address <host:port> [--api-url <url>]",
		Short: "Add one voter; waits for catch-up when --api-url is set",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(id) == "" || strings.TrimSpace(address) == "" {
				return usageError{errors.New("--id and --address are required")}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			catchingUp, err := c.AddVoter(cmd.Context(), id, address, apiURL)
			if err != nil {
				return err
			}
			if catchingUp {
				fmt.Fprintf(cmd.OutOrStdout(), "added %s (catching up; poll `ans cluster status`)\n", id)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "added %s (caught up)\n", id)
			}
			return printClusterState(cmd, c)
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "voter server ID")
	cmd.Flags().StringVar(&address, "address", "", "voter Raft address host:port")
	cmd.Flags().StringVar(&apiURL, "api-url", "", "optional member API URL for a bounded catch-up check")
	return cmd
}

func newClusterRemoveVoterCommand(g *globals) *cobra.Command {
	var id string
	var dead bool
	cmd := &cobra.Command{
		Use:   "remove-voter --id <id> --dead",
		Short: "Remove a confirmed-dead voter",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(id) == "" {
				return usageError{errors.New("--id is required")}
			}
			if !dead {
				return usageError{errors.New("--dead is required: confirm the node is gone")}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.RemoveVoter(cmd.Context(), id, true); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", id)
			return printClusterState(cmd, c)
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "voter server ID")
	cmd.Flags().BoolVar(&dead, "dead", false, "confirm the node is permanently gone")
	return cmd
}

func newClusterTransferLeaderCommand(g *globals) *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "transfer-leader --id <id>",
		Short: "Transfer leadership to another voter",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(id) == "" {
				return usageError{errors.New("--id is required")}
			}
			c, err := g.client()
			if err != nil {
				return err
			}
			if err := c.TransferLeader(cmd.Context(), id); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "transferred leadership to %s\n", id)
			return printClusterState(cmd, c)
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "target voter server ID")
	return cmd
}

func printClusterState(cmd *cobra.Command, c *client.Client) error {
	status, err := c.ClusterStatus(cmd.Context())
	if err != nil {
		return err
	}
	printClusterMembers(cmd.OutOrStdout(), status.Members)
	return nil
}

func printClusterMembers(out io.Writer, members []client.ClusterMember) {
	for _, member := range members {
		role := "nonvoter"
		if member.Voter {
			role = "voter"
		}
		if member.Leader {
			role += ",leader"
		}
		fmt.Fprintf(out, "%s\t%s\t%s\n", member.ID, member.Address, role)
	}
}

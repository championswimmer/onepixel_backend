package cmd

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"onepixel_backend/cli/internal/api"
	"onepixel_backend/cli/internal/output"
	"onepixel_backend/common/dtos"
	"onepixel_backend/common/radix64"
)

func newGroupsCmd(ctx *AppContext) *cobra.Command {
	groupsCmd := &cobra.Command{
		Use:     "groups",
		Aliases: []string{"group", "g"},
		Short:   "List and create URL groups",
	}
	groupsCmd.AddCommand(
		newGroupsListCmd(ctx),
		newGroupsCreateCmd(ctx),
	)
	return groupsCmd
}

func newGroupsListCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List your URL groups",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := ctx.requireAuth()
			if err != nil {
				return err
			}
			groups, err := client.ListGroups(cmd.Context())
			if err != nil {
				return err
			}
			if groups == nil {
				groups = []dtos.UrlGroupResponse{}
			}
			return ctx.writeOutput(groups, func() error {
				if ctx.Quiet {
					for _, g := range groups {
						if _, err := fmt.Fprintln(ctx.Out, g.ShortPath); err != nil {
							return err
						}
					}
					return nil
				}
				if len(groups) == 0 {
					_, err := fmt.Fprintln(ctx.Out, "No groups found.")
					return err
				}
				rows := make([][]string, 0, len(groups))
				for _, g := range groups {
					rows = append(rows, []string{
						g.ShortPath,
						strconv.FormatUint(g.CreatorID, 10),
					})
				}
				return output.WriteTable(ctx.Out, []string{"GROUP", "CREATOR ID"}, rows)
			})
		},
	}
}

func newGroupsCreateCmd(ctx *AppContext) *cobra.Command {
	var creatorID uint64

	c := &cobra.Command{
		Use:     "create <name>",
		Aliases: []string{"new", "add"},
		Short:   "Create a new URL group",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			if !radix64.IsValidGroupName(name) {
				return fmt.Errorf("invalid group name %q: must be 1-%d radix64 characters and not start with '0'", name, radix64.MaxSafeStringLength)
			}

			client, res, err := ctx.newClient()
			if err != nil {
				return err
			}
			if api.NormalizeBearerToken(res.Token) == "" && strings.TrimSpace(res.APIKey) == "" {
				return fmt.Errorf("not logged in; run '%s login' or set ONEPIXEL_TOKEN", ctx.BinName)
			}

			resp, err := client.CreateGroup(cmd.Context(), name, creatorID)
			if err != nil {
				return err
			}
			return ctx.writeOutput(resp, func() error {
				if ctx.Quiet {
					_, err := fmt.Fprintln(ctx.Out, resp.ShortPath)
					return err
				}
				_, err := fmt.Fprintf(ctx.Out, "Created group %s (creator_id: %d)\n", resp.ShortPath, resp.CreatorID)
				return err
			})
		},
	}
	c.Flags().Uint64Var(&creatorID, "creator-id", 0, "Owner user ID (required when using an admin API key without a user token)")
	return c
}

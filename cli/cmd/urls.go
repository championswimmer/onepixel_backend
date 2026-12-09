package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"onepixel_backend/cli/internal/api"
	"onepixel_backend/cli/internal/output"
	"onepixel_backend/common/dtos"
)

func newURLsCmd(ctx *AppContext) *cobra.Command {
	urlsCmd := &cobra.Command{
		Use:     "urls",
		Aliases: []string{"url"},
		Short:   "List, inspect, and update shortened URLs",
	}
	urlsCmd.AddCommand(
		newURLsListCmd(ctx, "list", []string{"ls"}),
		newURLsGetCmd(ctx, "get", []string{"info"}),
		newURLsUpdateCmd(ctx, "update", []string{"edit"}),
	)
	return urlsCmd
}

func newURLsListCmd(ctx *AppContext, use string, aliases []string) *cobra.Command {
	var group string
	var userID uint64

	c := &cobra.Command{
		Use:     use,
		Aliases: aliases,
		Short:   "List shortened URLs",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runURLsList(ctx, cmd, group, userID, cmd.Flags().Changed("user-id"))
		},
	}
	f := c.Flags()
	f.StringVarP(&group, "group", "g", "", "Filter URLs by group name")
	f.Uint64Var(&userID, "user-id", 0, "List URLs for a specific user ID (requires admin API key)")
	return c
}

func runURLsList(ctx *AppContext, cmd *cobra.Command, group string, userID uint64, userIDChanged bool) error {
	client, res, err := ctx.newClient()
	if err != nil {
		return err
	}
	if api.NormalizeBearerToken(res.Token) == "" && strings.TrimSpace(res.APIKey) == "" {
		return fmt.Errorf("not logged in; run '%s login' or set ONEPIXEL_TOKEN", ctx.BinName)
	}

	var adminUserID *uint64
	if userIDChanged {
		if res.APIKey == "" {
			return errors.New("admin API key required for --user-id; pass --api-key or set ONEPIXEL_API_KEY")
		}
		adminUserID = &userID
	}

	urls, err := client.ListURLs(cmd.Context(), adminUserID)
	if err != nil {
		return err
	}
	if urls == nil {
		urls = []dtos.UrlResponse{}
	}

	group = strings.TrimSpace(group)
	if group != "" {
		filtered := make([]dtos.UrlResponse, 0)
		for _, u := range urls {
			if u.Group == group {
				filtered = append(filtered, u)
			}
		}
		urls = filtered
	}

	return ctx.writeOutput(urls, func() error {
		if ctx.Quiet {
			for _, u := range urls {
				if _, err := fmt.Fprintln(ctx.Out, u.ShortURL); err != nil {
					return err
				}
			}
			return nil
		}
		if len(urls) == 0 {
			_, err := fmt.Fprintln(ctx.Out, "No URLs found.")
			return err
		}
		rows := make([][]string, 0, len(urls))
		for _, u := range urls {
			rows = append(rows, []string{
				u.ShortURL,
				u.ShortCode,
				u.Group,
				u.LongURL,
				u.CreatedAt.UTC().Format("2006-01-02 15:04:05"),
			})
		}
		return output.WriteTable(ctx.Out, []string{"SHORT URL", "CODE", "GROUP", "LONG URL", "CREATED"}, rows)
	})
}

func newURLsGetCmd(ctx *AppContext, use string, aliases []string) *cobra.Command {
	var group string

	c := &cobra.Command{
		Use:     use + " <ref>",
		Aliases: aliases,
		Short:   "Inspect destination URL and hit count for a short URL",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runURLsGet(ctx, cmd, args[0], group)
		},
	}
	c.Flags().StringVarP(&group, "group", "g", "", "URL group name")
	return c
}

func runURLsGet(ctx *AppContext, cmd *cobra.Command, ref, group string) error {
	g, code, err := output.ParseShortRef(ref, group)
	if err != nil {
		return err
	}
	client, _, err := ctx.newClient()
	if err != nil {
		return err
	}
	info, err := client.GetURLInfo(cmd.Context(), g, code)
	if err != nil {
		return err
	}
	return ctx.writeOutput(info, func() error {
		if ctx.Quiet {
			_, err := fmt.Fprintln(ctx.Out, info.LongURL)
			return err
		}
		_, err := fmt.Fprintf(ctx.Out, "Long URL: %s\nHits:     %d\n", info.LongURL, info.HitCount)
		return err
	})
}

func newURLsUpdateCmd(ctx *AppContext, use string, aliases []string) *cobra.Command {
	var group string

	c := &cobra.Command{
		Use:     use + " <ref> <new-long-url>",
		Aliases: aliases,
		Short:   "Update the destination URL of an existing short URL",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runURLsUpdate(ctx, cmd, args[0], args[1], group)
		},
	}
	c.Flags().StringVarP(&group, "group", "g", "", "URL group name")
	return c
}

func runURLsUpdate(ctx *AppContext, cmd *cobra.Command, ref, rawLongURL, group string) error {
	g, code, err := output.ParseShortRef(ref, group)
	if err != nil {
		return err
	}
	newLongURL := strings.TrimSpace(rawLongURL)
	if newLongURL == "" {
		return errors.New("new long URL is required")
	}

	client, _, err := ctx.requireAuth()
	if err != nil {
		return err
	}
	resp, err := client.UpdateURL(cmd.Context(), g, code, newLongURL)
	if err != nil {
		return err
	}
	return ctx.writeOutput(resp, func() error {
		if ctx.Quiet {
			_, err := fmt.Fprintln(ctx.Out, resp.ShortURL)
			return err
		}
		_, err := fmt.Fprintf(ctx.Out, "%s\n-> %s\n", resp.ShortURL, resp.LongURL)
		return err
	})
}

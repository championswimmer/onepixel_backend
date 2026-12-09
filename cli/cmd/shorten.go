package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"onepixel_backend/common/radix64"
)

func newShortenCmd(ctx *AppContext) *cobra.Command {
	var codeFlag, group string

	c := &cobra.Command{
		Use:     "shorten <long-url> [shortcode]",
		Aliases: []string{"s", "new", "create"},
		Short:   "Create a shortened URL (random, custom, or within a group)",
		Args:    cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			longURL := strings.TrimSpace(args[0])
			if longURL == "" {
				return errors.New("long URL is required")
			}

			codeFlag = strings.TrimSpace(codeFlag)
			if len(args) == 2 && codeFlag != "" {
				return errors.New("cannot specify both positional shortcode and --code")
			}

			shortCode := codeFlag
			if len(args) == 2 {
				shortCode = strings.TrimSpace(args[1])
			}
			group = strings.TrimSpace(group)

			if shortCode != "" && !radix64.IsValidShortCode(shortCode) {
				return fmt.Errorf("invalid short code %q: must be 1-%d radix64 characters", shortCode, radix64.MaxSafeStringLength)
			}
			if group != "" && !radix64.IsValidGroupName(group) {
				return fmt.Errorf("invalid group name %q: must be 1-%d radix64 characters and not start with '0'", group, radix64.MaxSafeStringLength)
			}

			client, _, err := ctx.requireAuth()
			if err != nil {
				return err
			}
			resp, err := client.CreateURL(cmd.Context(), longURL, shortCode, group)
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
		},
	}

	f := c.Flags()
	f.StringVarP(&codeFlag, "code", "c", "", "Custom short code")
	f.StringVarP(&group, "group", "g", "", "URL group name")
	return c
}

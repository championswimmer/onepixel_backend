package cmd

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/spf13/cobra"

	"onepixel_backend/cli/internal/output"
	"onepixel_backend/common/dtos"
)

func newStatsCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "stats",
		Short: "Show redirect counts for your short URLs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := ctx.requireAuth()
			if err != nil {
				return err
			}
			stats, err := client.GetStats(cmd.Context())
			if err != nil {
				return err
			}
			if stats == nil {
				stats = []dtos.EventRedirectCountView{}
			}
			sort.Slice(stats, func(i, j int) bool {
				if stats[i].Redirects != stats[j].Redirects {
					return stats[i].Redirects > stats[j].Redirects
				}
				return stats[i].ShortURL < stats[j].ShortURL
			})

			return ctx.writeOutput(stats, func() error {
				if ctx.Quiet {
					for _, s := range stats {
						if _, err := fmt.Fprintf(ctx.Out, "%s\t%d\n", s.ShortURL, s.Redirects); err != nil {
							return err
						}
					}
					return nil
				}
				if len(stats) == 0 {
					_, err := fmt.Fprintln(ctx.Out, "No redirect stats found.")
					return err
				}
				rows := make([][]string, 0, len(stats))
				for _, s := range stats {
					rows = append(rows, []string{
						s.ShortURL,
						strconv.FormatUint(s.Redirects, 10),
					})
				}
				return output.WriteTable(ctx.Out, []string{"SHORT URL", "REDIRECTS"}, rows)
			})
		},
	}
}

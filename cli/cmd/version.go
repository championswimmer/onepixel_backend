package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"onepixel_backend/cli/internal/version"
)

func newVersionCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print CLI version and build information",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			info := version.Get()
			return ctx.writeOutput(info, func() error {
				_, err := fmt.Fprintf(
					ctx.Out,
					"%s %s (commit: %s, built: %s, %s, %s/%s)\n",
					ctx.BinName,
					info.Version,
					info.Commit,
					info.Date,
					info.GoVersion,
					info.OS,
					info.Arch,
				)
				return err
			})
		},
	}
}

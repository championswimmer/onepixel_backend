package cmd

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"onepixel_backend/cli/internal/config"
	"onepixel_backend/cli/internal/output"
)

type configShowView struct {
	ConfigPath string `json:"config_path"`
	APIURL     string `json:"api_url"`
	Email      string `json:"email,omitempty"`
	UserID     uint64 `json:"user_id,omitempty"`
	Token      string `json:"token"`
	APIKey     string `json:"api_key"`
}

func newConfigCmd(ctx *AppContext) *cobra.Command {
	configCmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect and update CLI configuration",
	}
	configCmd.AddCommand(
		newConfigShowCmd(ctx),
		newConfigSetURLCmd(ctx),
		newConfigPathCmd(ctx),
	)
	return configCmd
}

func newConfigShowCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Display effective CLI configuration with masked secrets",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			res, err := ctx.resolve()
			if err != nil {
				return err
			}
			view := configShowView{
				ConfigPath: res.ConfigPath,
				APIURL:     res.APIURL,
				Email:      res.Email,
				UserID:     res.UserID,
				Token:      output.MaskSecret(res.Token),
				APIKey:     output.MaskSecret(res.APIKey),
			}
			return ctx.writeOutput(view, func() error {
				email := view.Email
				if email == "" {
					email = "not set"
				}
				userID := "not set"
				if view.UserID != 0 {
					userID = strconv.FormatUint(view.UserID, 10)
				}
				rows := [][]string{
					{"Config Path", view.ConfigPath},
					{"API URL", view.APIURL},
					{"Email", email},
					{"User ID", userID},
					{"Token", view.Token},
					{"API Key", view.APIKey},
				}
				return output.WriteTable(ctx.Out, nil, rows)
			})
		},
	}
}

func newConfigSetURLCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "set-url <url>",
		Short: "Persist a custom onepixel API base URL in config",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			rawURL := strings.TrimRight(strings.TrimSpace(args[0]), "/")
			u, err := url.Parse(rawURL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return fmt.Errorf("invalid API URL %q: must be an http:// or https:// URL", args[0])
			}
			if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) && !ctx.Quiet {
				_, _ = fmt.Fprintln(ctx.Err, "Warning: using cleartext http:// for a non-localhost API URL; credentials will not be encrypted in transit.")
			}

			res, err := ctx.resolve()
			if err != nil {
				return err
			}
			cfg := res.Stored
			if cfg == nil {
				cfg = &config.Config{}
			}
			cfg.APIURL = rawURL
			if err := config.Save(res.ConfigPath, cfg); err != nil {
				return err
			}
			return ctx.writeOutput(map[string]string{
				"api_url":     rawURL,
				"config_path": res.ConfigPath,
			}, func() error {
				if ctx.Quiet {
					_, err := fmt.Fprintln(ctx.Out, rawURL)
					return err
				}
				_, err := fmt.Fprintf(ctx.Out, "API URL set to %s\n", rawURL)
				return err
			})
		},
	}
}

func newConfigPathCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "path",
		Short: "Print the resolved configuration file path",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			res, err := ctx.resolve()
			if err != nil {
				return err
			}
			return ctx.writeOutput(map[string]string{"config_path": res.ConfigPath}, func() error {
				_, err := fmt.Fprintln(ctx.Out, res.ConfigPath)
				return err
			})
		},
	}
}

func isLoopbackHost(host string) bool {
	return strings.EqualFold(host, "localhost") || host == "127.0.0.1" || host == "::1"
}

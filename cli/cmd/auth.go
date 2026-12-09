package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"onepixel_backend/cli/internal/api"
	"onepixel_backend/cli/internal/config"
	"onepixel_backend/cli/internal/output"
	"onepixel_backend/common/dtos"
)

type authSummary struct {
	ID                 uint64 `json:"id"`
	Email              string `json:"email"`
	Tier               string `json:"tier"`
	SubscriptionStatus string `json:"subscription_status"`
	ConfigPath         string `json:"config_path"`
}

func addAuthCommands(rootCmd *cobra.Command, ctx *AppContext) {
	authCmd := &cobra.Command{
		Use:   "auth",
		Short: "Authenticate and manage your onepixel session",
	}
	authCmd.AddCommand(
		newLoginCmd(ctx, "login", nil),
		newSignupCmd(ctx),
		newLogoutCmd(ctx),
		newWhoamiCmd(ctx, "status", nil),
		newAuthPasswordCmd(ctx),
	)

	rootCmd.AddCommand(
		newLoginCmd(ctx, "login", nil),
		newSignupCmd(ctx),
		newLogoutCmd(ctx),
		newWhoamiCmd(ctx, "whoami", []string{"me"}),
		authCmd,
	)
}

func newLoginCmd(ctx *AppContext, use string, aliases []string) *cobra.Command {
	var email, password string
	var passwordStdin, tokenOnly bool

	c := &cobra.Command{
		Use:     use,
		Aliases: aliases,
		Short:   "Log in to onepixel and save credentials to config",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runLogin(ctx, cmd, email, password, passwordStdin, tokenOnly)
		},
	}
	f := c.Flags()
	f.StringVarP(&email, "email", "e", "", "Account email address")
	f.StringVarP(&password, "password", "p", "", "Account password")
	f.BoolVar(&passwordStdin, "password-stdin", false, "Read password from standard input")
	f.BoolVar(&tokenOnly, "token-only", false, "Validate and save --token or ONEPIXEL_TOKEN without calling /users/login")
	return c
}

func runLogin(ctx *AppContext, cmd *cobra.Command, email, password string, passwordStdin, tokenOnly bool) error {
	useTokenMode := tokenOnly || (strings.TrimSpace(ctx.FlagToken) != "" &&
		strings.TrimSpace(email) == "" &&
		password == "" &&
		!passwordStdin)

	if useTokenMode {
		client, res, err := ctx.newClient()
		if err != nil {
			return err
		}
		if api.NormalizeBearerToken(res.Token) == "" {
			return errors.New("no token provided; pass --token or set ONEPIXEL_TOKEN")
		}
		user, err := client.GetMe(cmd.Context())
		if err != nil {
			return err
		}
		if err := saveAuthConfig(ctx, res, api.NormalizeBearerToken(res.Token), user, true); err != nil {
			return err
		}
		return writeAuthSummary(ctx, res.ConfigPath, user, fmt.Sprintf("Logged in as %s (tier: %s)", user.Email, user.Tier))
	}

	resolvedEmail, resolvedPassword, err := resolveCredentials(ctx, email, password, passwordStdin, "Password: ")
	if err != nil {
		return err
	}

	client, res, err := ctx.newClient()
	if err != nil {
		return err
	}
	user, err := client.Login(cmd.Context(), resolvedEmail, resolvedPassword)
	if err != nil {
		return err
	}
	if user.Token == nil || strings.TrimSpace(*user.Token) == "" {
		return errors.New("server did not return an auth token")
	}
	if err := saveAuthConfig(ctx, res, *user.Token, user, true); err != nil {
		return err
	}

	return writeAuthSummary(ctx, res.ConfigPath, user, fmt.Sprintf("Logged in as %s (tier: %s)", user.Email, user.Tier))
}

func newSignupCmd(ctx *AppContext) *cobra.Command {
	var email, password string
	var passwordStdin bool

	c := &cobra.Command{
		Use:   "signup",
		Short: "Register a new onepixel account and save credentials",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			resolvedEmail, resolvedPassword, err := resolveCredentials(ctx, email, password, passwordStdin, "Password (min 8 chars): ")
			if err != nil {
				return err
			}
			if len(resolvedPassword) < 8 {
				return errors.New("password must be at least 8 characters")
			}

			client, res, err := ctx.newClient()
			if err != nil {
				return err
			}
			user, err := client.Signup(cmd.Context(), resolvedEmail, resolvedPassword)
			if err != nil {
				return err
			}
			if user.Token == nil || strings.TrimSpace(*user.Token) == "" {
				return errors.New("server did not return an auth token")
			}
			if err := saveAuthConfig(ctx, res, *user.Token, user, true); err != nil {
				return err
			}

			return writeAuthSummary(ctx, res.ConfigPath, user, fmt.Sprintf("Signed up and logged in as %s (tier: %s)", user.Email, user.Tier))
		},
	}
	f := c.Flags()
	f.StringVarP(&email, "email", "e", "", "Account email address")
	f.StringVarP(&password, "password", "p", "", "Account password (min 8 characters)")
	f.BoolVar(&passwordStdin, "password-stdin", false, "Read password from standard input")
	return c
}

func newLogoutCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Clear saved authentication credentials from config",
		Args:  cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			res, err := ctx.resolve()
			if err != nil {
				return err
			}
			cfg := res.Stored
			if cfg == nil {
				cfg = &config.Config{}
			}
			cfg.ClearAuth()
			if err := config.Save(res.ConfigPath, cfg); err != nil {
				return err
			}
			return ctx.writeOutput(map[string]bool{"logged_out": true}, func() error {
				if ctx.Quiet {
					return nil
				}
				_, err := fmt.Fprintln(ctx.Out, "Logged out.")
				return err
			})
		},
	}
}

func newWhoamiCmd(ctx *AppContext, use string, aliases []string) *cobra.Command {
	return &cobra.Command{
		Use:     use,
		Aliases: aliases,
		Short:   "Show the authenticated user profile, tier, and limits",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := ctx.requireAuth()
			if err != nil {
				return err
			}
			user, err := client.GetMe(cmd.Context())
			if err != nil {
				return err
			}
			return ctx.writeOutput(user, func() error {
				if ctx.Quiet {
					_, err := fmt.Fprintln(ctx.Out, user.Email)
					return err
				}
				return printUserSummary(ctx.Out, user)
			})
		},
	}
}

func newAuthPasswordCmd(ctx *AppContext) *cobra.Command {
	var password string
	var passwordStdin bool

	c := &cobra.Command{
		Use:   "password",
		Short: "Update your account password and refresh the stored token",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, res, err := ctx.requireAuth()
			if err != nil {
				return err
			}
			newPassword, err := resolvePassword(ctx, password, passwordStdin, "New password (min 8 chars): ")
			if err != nil {
				return err
			}
			if len(newPassword) < 8 {
				return errors.New("password must be at least 8 characters")
			}

			userID := res.UserID
			if userID == 0 {
				me, err := client.GetMe(cmd.Context())
				if err != nil {
					return err
				}
				userID = me.ID
			}

			user, err := client.UpdatePassword(cmd.Context(), userID, newPassword)
			if err != nil {
				return err
			}
			if user.Token != nil && strings.TrimSpace(*user.Token) != "" {
				if err := saveAuthConfig(ctx, res, *user.Token, user, false); err != nil {
					return err
				}
			}

			return writeAuthSummary(ctx, res.ConfigPath, user, fmt.Sprintf("Password updated for %s.", user.Email))
		},
	}
	f := c.Flags()
	f.StringVarP(&password, "password", "p", "", "New password (min 8 characters)")
	f.BoolVar(&passwordStdin, "password-stdin", false, "Read new password from standard input")
	return c
}

func resolveCredentials(ctx *AppContext, email, password string, passwordStdin bool, pwPrompt string) (string, string, error) {
	resolvedEmail := strings.TrimSpace(email)
	if resolvedEmail == "" {
		var err error
		resolvedEmail, err = ctx.readEmail("Email: ")
		if err != nil {
			return "", "", err
		}
	}
	if resolvedEmail == "" {
		return "", "", errors.New("email is required")
	}

	resolvedPassword, err := resolvePassword(ctx, password, passwordStdin, pwPrompt)
	if err != nil {
		return "", "", err
	}
	return resolvedEmail, resolvedPassword, nil
}

func resolvePassword(ctx *AppContext, password string, passwordStdin bool, prompt string) (string, error) {
	if password != "" && passwordStdin {
		return "", errors.New("cannot specify both --password and --password-stdin")
	}
	var resolved string
	if passwordStdin {
		line, err := readLine(ctx.In)
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read password from stdin: %w", err)
		}
		resolved = line
	} else if password != "" {
		resolved = password
	} else {
		var err error
		resolved, err = ctx.readPassword(prompt)
		if err != nil {
			return "", err
		}
	}
	if resolved == "" {
		return "", errors.New("password is required")
	}
	return resolved, nil
}

func writeAuthSummary(ctx *AppContext, configPath string, user *dtos.UserResponse, message string) error {
	summary := authSummary{
		ID:                 user.ID,
		Email:              user.Email,
		Tier:               user.Tier,
		SubscriptionStatus: user.SubscriptionStatus,
		ConfigPath:         configPath,
	}
	return ctx.writeOutput(summary, func() error {
		if ctx.Quiet {
			_, err := fmt.Fprintln(ctx.Out, user.Email)
			return err
		}
		_, err := fmt.Fprintln(ctx.Out, message)
		return err
	})
}

func saveAuthConfig(ctx *AppContext, res *config.Resolved, token string, user *dtos.UserResponse, persistAPIURL bool) error {
	cfg := res.Stored
	if cfg == nil {
		cfg = &config.Config{}
	}
	if persistAPIURL && (strings.TrimSpace(ctx.FlagAPIURL) != "" || strings.TrimSpace(os.Getenv("ONEPIXEL_API_URL")) != "") {
		cfg.APIURL = res.APIURL
	}
	cfg.Token = token
	if user != nil {
		cfg.Email = user.Email
		cfg.UserID = user.ID
	}
	return config.Save(res.ConfigPath, cfg)
}

func printUserSummary(out io.Writer, user *dtos.UserResponse) error {
	rows := [][]string{
		{"User ID", strconv.FormatUint(user.ID, 10)},
		{"Email", user.Email},
		{"Tier", user.Tier},
		{"Subscription Status", user.SubscriptionStatus},
		{"Can Create URLs", strconv.FormatBool(user.CanCreateUrls)},
		{"Can Use Groups", strconv.FormatBool(user.CanUseGroups)},
		{"Max Total Links", formatRateLimit(user.Limits.MaxTotalLinks)},
		{"Max Links / Day", formatRateLimit(user.Limits.MaxLinksPerDay)},
		{"Max Links / Minute", formatRateLimit(user.Limits.MaxLinksPerMinute)},
		{"Max Groups", strconv.FormatInt(user.Limits.MaxGroups, 10)},
		{"Min Group Name Length", strconv.Itoa(user.Limits.MinGroupNameLength)},
	}
	return output.WriteTable(out, nil, rows)
}

func formatRateLimit(v int64) string {
	if v == 0 {
		return "unlimited"
	}
	return strconv.FormatInt(v, 10)
}

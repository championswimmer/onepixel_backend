package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

type adminUserSummary struct {
	ID                 uint64 `json:"id"`
	Email              string `json:"email"`
	Tier               string `json:"tier"`
	SubscriptionStatus string `json:"subscription_status"`
}

func newAdminCmd(ctx *AppContext) *cobra.Command {
	adminCmd := &cobra.Command{
		Use:   "admin",
		Short: "Administrative user management commands (requires --api-key or ONEPIXEL_API_KEY)",
	}
	adminCmd.AddCommand(
		newAdminCreateUserCmd(ctx),
		newAdminSetTierCmd(ctx),
		newAdminGetUserCmd(ctx),
	)
	return adminCmd
}

func newAdminCreateUserCmd(ctx *AppContext) *cobra.Command {
	var email, password string
	var passwordStdin bool

	c := &cobra.Command{
		Use:   "create-user",
		Short: "Create a user using the admin API key",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := ctx.requireAdminKey()
			if err != nil {
				return err
			}
			resolvedEmail, resolvedPassword, err := resolveCredentials(ctx, email, password, passwordStdin, "Password (min 8 chars): ")
			if err != nil {
				return err
			}
			if len(resolvedPassword) < 8 {
				return errors.New("password must be at least 8 characters")
			}

			user, err := client.AdminCreateUser(cmd.Context(), resolvedEmail, resolvedPassword)
			if err != nil {
				return err
			}
			summary := adminUserSummary{
				ID:                 user.ID,
				Email:              user.Email,
				Tier:               user.Tier,
				SubscriptionStatus: user.SubscriptionStatus,
			}
			return ctx.writeOutput(summary, func() error {
				if ctx.Quiet {
					_, err := fmt.Fprintln(ctx.Out, user.ID)
					return err
				}
				_, err := fmt.Fprintf(ctx.Out, "Created user %d (%s, tier: %s)\n", user.ID, user.Email, user.Tier)
				return err
			})
		},
	}
	f := c.Flags()
	f.StringVarP(&email, "email", "e", "", "Email address for the new user")
	f.StringVarP(&password, "password", "p", "", "Password for the new user (min 8 characters)")
	f.BoolVar(&passwordStdin, "password-stdin", false, "Read password from standard input")
	return c
}

func newAdminSetTierCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "set-tier <user-id> <tier>",
		Short: "Set a user's account tier (free, trial, pro, or max)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, _, err := ctx.requireAdminKey()
			if err != nil {
				return err
			}
			userID, err := parseUserID(args[0])
			if err != nil {
				return err
			}
			tier := strings.ToLower(strings.TrimSpace(args[1]))
			switch tier {
			case "free", "trial", "pro", "max":
			default:
				return fmt.Errorf("invalid tier %q: must be one of free, trial, pro, max", args[1])
			}

			user, err := client.AdminSetUserTier(cmd.Context(), userID, tier)
			if err != nil {
				return err
			}
			return ctx.writeOutput(user, func() error {
				if ctx.Quiet {
					_, err := fmt.Fprintln(ctx.Out, user.Tier)
					return err
				}
				_, err := fmt.Fprintf(ctx.Out, "Updated user %d (%s) tier to %s\n", user.ID, user.Email, user.Tier)
				return err
			})
		},
	}
}

func newAdminGetUserCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "get-user <user-id>",
		Short: "Fetch user profile and limits by user ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, _, err := ctx.requireAdminKey()
			if err != nil {
				return err
			}
			userID, err := parseUserID(args[0])
			if err != nil {
				return err
			}
			user, err := client.GetUser(cmd.Context(), userID)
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

func parseUserID(raw string) (uint64, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("invalid user ID %q: must be a positive integer", raw)
	}
	return id, nil
}

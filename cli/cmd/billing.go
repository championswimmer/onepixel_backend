package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"onepixel_backend/cli/internal/output"
	"onepixel_backend/common/dtos"
)

func newBillingCmd(ctx *AppContext) *cobra.Command {
	billingCmd := &cobra.Command{
		Use:   "billing",
		Short: "Inspect billing plans and manage Stripe checkout or portal sessions",
	}
	billingCmd.AddCommand(
		newBillingPlansCmd(ctx),
		newBillingCheckoutCmd(ctx),
		newBillingPortalCmd(ctx),
	)
	return billingCmd
}

func newBillingPlansCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "plans",
		Short: "List available subscription plans and limits",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := ctx.newClient()
			if err != nil {
				return err
			}
			plans, err := client.GetPlans(cmd.Context())
			if err != nil {
				return err
			}
			return ctx.writeOutput(plans, func() error {
				if ctx.Quiet {
					for _, p := range plans.Plans {
						if _, err := fmt.Fprintln(ctx.Out, p.Key); err != nil {
							return err
						}
					}
					return nil
				}
				if _, err := fmt.Fprintf(ctx.Out, "Trial period: %d days\n\n", plans.TrialPeriodDays); err != nil {
					return err
				}
				if len(plans.Plans) == 0 {
					_, err := fmt.Fprintln(ctx.Out, "No plans available.")
					return err
				}
				rows := make([][]string, 0, len(plans.Plans))
				for _, p := range plans.Plans {
					rows = append(rows, []string{
						p.Key,
						p.Name,
						formatPlanPrice(p.UnitAmount, p.Currency),
						p.Interval,
						formatGroupAllowance(p.Limits.MaxGroups),
						formatPlanLimits(p.Limits),
					})
				}
				return output.WriteTable(ctx.Out, []string{"KEY", "NAME", "PRICE", "INTERVAL", "GROUPS", "LIMITS"}, rows)
			})
		},
	}
}

func newBillingCheckoutCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "checkout <price-key>",
		Short: "Create a Stripe Checkout Session for a subscription plan",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			priceKey := strings.TrimSpace(args[0])
			client, _, err := ctx.requireAuth()
			if err != nil {
				return err
			}
			resp, err := client.CreateCheckoutSession(cmd.Context(), priceKey)
			if err != nil {
				return err
			}
			return ctx.writeOutput(resp, func() error {
				if ctx.Quiet {
					_, err := fmt.Fprintln(ctx.Out, resp.URL)
					return err
				}
				_, err := fmt.Fprintf(ctx.Out, "Checkout URL: %s\nSession ID:   %s\n", resp.URL, resp.SessionID)
				return err
			})
		},
	}
}

func newBillingPortalCmd(ctx *AppContext) *cobra.Command {
	return &cobra.Command{
		Use:   "portal",
		Short: "Create a Stripe Billing Portal session",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, _, err := ctx.requireAuth()
			if err != nil {
				return err
			}
			resp, err := client.CreatePortalSession(cmd.Context())
			if err != nil {
				return err
			}
			return ctx.writeOutput(resp, func() error {
				if ctx.Quiet {
					_, err := fmt.Fprintln(ctx.Out, resp.URL)
					return err
				}
				_, err := fmt.Fprintf(ctx.Out, "Billing Portal URL: %s\n", resp.URL)
				return err
			})
		},
	}
}

func formatPlanPrice(unitAmount int64, currency string) string {
	cur := strings.ToUpper(strings.TrimSpace(currency))
	amount := float64(unitAmount) / 100.0
	if cur == "" || cur == "USD" {
		return fmt.Sprintf("$%.2f", amount)
	}
	return fmt.Sprintf("%.2f %s", amount, cur)
}

func formatGroupAllowance(maxGroups int64) string {
	if maxGroups <= 0 {
		return "no"
	}
	return fmt.Sprintf("yes (max %d)", maxGroups)
}

func formatPlanLimits(limits dtos.TierLimits) string {
	return fmt.Sprintf(
		"total=%s, day=%s, min=%s",
		formatRateLimit(limits.MaxTotalLinks),
		formatRateLimit(limits.MaxLinksPerDay),
		formatRateLimit(limits.MaxLinksPerMinute),
	)
}

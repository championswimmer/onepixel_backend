package config

import (
	"os"
	"strconv"

	"github.com/samber/lo"
)

// StripePlanConfig holds non-secret Stripe catalog metadata for a subscription tier.
// Secret values (STRIPE_BILLING_KEY / STRIPE_API_KEY, STRIPE_WEBHOOK_SECRET) must never be committed here
// and should only be injected via runtime environment secrets.
type StripePlanConfig struct {
	Key         string
	Tier        string
	Name        string
	ProductID   string
	PriceID     string
	Currency    string
	UnitAmount  int64 // smallest currency unit (e.g. 1000 = $10.00 USD)
	Interval    string
	TaxCode     string
	TaxBehavior string
}

// StripePaymentsConfig holds non-secret Stripe billing settings and tier catalog entries.
type StripePaymentsConfig struct {
	ManagedPaymentsEnabled bool
	TrialPeriodDays        int64
	DefaultTaxCode         string
	DefaultTaxBehavior     string
	ProYearly              StripePlanConfig
	MaxYearly              StripePlanConfig
	Plans                  map[string]StripePlanConfig
}

// TierForPriceID maps a configured Stripe Price ID to its onepixel account tier.
func (c StripePaymentsConfig) TierForPriceID(priceID string) (string, bool) {
	for _, plan := range c.Plans {
		if plan.PriceID != "" && plan.PriceID == priceID {
			return plan.Tier, true
		}
	}
	return "", false
}

// StripePayments holds non-secret Stripe product/price catalog defaults (overridable via env for sandboxes).
var StripePayments StripePaymentsConfig

// Runs after env.go#init because "payments.go" sorts alphabetically after "env.go".
func init() {
	managedPayments := true
	if raw := os.Getenv("STRIPE_MANAGED_PAYMENTS"); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			managedPayments = parsed
		}
	}

	proProductID, _ := lo.Coalesce(os.Getenv("STRIPE_PRODUCT_ID_PRO"), "prod_Vl1FIRZnKJUJUe")
	proPriceID, _ := lo.Coalesce(os.Getenv("STRIPE_PRICE_ID_PRO_YEARLY"), "price_1UjVCyFBrDKKi4z4NU9hhPEn")

	maxProductID, _ := lo.Coalesce(os.Getenv("STRIPE_PRODUCT_ID_MAX"), "prod_Vl1FfiaZCn48q3")
	maxPriceID, _ := lo.Coalesce(os.Getenv("STRIPE_PRICE_ID_MAX_YEARLY"), "price_1UjVCzFBrDKKi4z438MYNY7Z")

	proYearly := StripePlanConfig{
		Key:         "pro_yearly",
		Tier:        "pro",
		Name:        "onepixel Pro",
		ProductID:   proProductID,
		PriceID:     proPriceID,
		Currency:    "usd",
		UnitAmount:  1000,
		Interval:    "year",
		TaxCode:     "txcd_10103000",
		TaxBehavior: "exclusive",
	}

	maxYearly := StripePlanConfig{
		Key:         "max_yearly",
		Tier:        "max",
		Name:        "onepixel Max",
		ProductID:   maxProductID,
		PriceID:     maxPriceID,
		Currency:    "usd",
		UnitAmount:  4000,
		Interval:    "year",
		TaxCode:     "txcd_10103000",
		TaxBehavior: "exclusive",
	}

	StripePayments = StripePaymentsConfig{
		ManagedPaymentsEnabled: managedPayments,
		TrialPeriodDays:        30,
		DefaultTaxCode:         "txcd_10103000",
		DefaultTaxBehavior:     "exclusive",
		ProYearly:              proYearly,
		MaxYearly:              maxYearly,
		Plans: map[string]StripePlanConfig{
			proYearly.Key: proYearly,
			maxYearly.Key: maxYearly,
		},
	}
}

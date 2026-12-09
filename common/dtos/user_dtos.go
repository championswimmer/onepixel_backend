package dtos

import "time"

// TierLimits describes link and URL group entitlements for an AccountTier.
// A zero limit means unlimited for rate/total caps, or disallowed for MaxGroups.
type TierLimits struct {
	CanCreateUrls      bool  `json:"can_create_urls"`
	MaxTotalLinks      int64 `json:"max_total_links"`       // 0 = unlimited
	MaxLinksPerDay     int64 `json:"max_links_per_day"`     // 0 = unlimited (rolling 24h window)
	MaxLinksPerMinute  int64 `json:"max_links_per_minute"`  // 0 = unlimited (rolling 1m safety window)
	MaxGroups          int64 `json:"max_groups"`            // 0 = groups not allowed
	MinGroupNameLength int   `json:"min_group_name_length"` // 0 = groups not allowed
}

/// Requests

type CreateUserRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginUserRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type UpdateUserRequest struct {
	Password string `json:"password"`
}

type UpdateUserTierRequest struct {
	Tier string `json:"tier" example:"pro"`
}

/// Responses

type UserResponse struct {
	ID                 uint64     `json:"id" example:"1" jsonschema:"ID of the user"`
	Email              string     `json:"email" example:"user@test.com" jsonschema:"Email address of the user"`
	Tier               string     `json:"tier" example:"free" jsonschema:"Account tier: free, trial, pro or max"`
	SubscriptionStatus string     `json:"subscription_status" example:"none" jsonschema:"Billing subscription status"`
	HasPaymentMethod   bool       `json:"has_payment_method" example:"false" jsonschema:"Whether a payment method is on file"`
	HasBillingAccount  bool       `json:"has_billing_account" example:"false" jsonschema:"Whether a billing customer exists for the user"`
	BillingRiskFlag    string     `json:"billing_risk_flag" example:"none" jsonschema:"Billing risk flag of the account"`
	TrialEndsAt        *time.Time `json:"trial_ends_at,omitempty" jsonschema:"When the trial ends, absent if not on a trial"`
	CurrentPeriodEnd   *time.Time `json:"current_period_end,omitempty" jsonschema:"End of the current billing period, absent if none"`
	CancelAtPeriodEnd  bool       `json:"cancel_at_period_end" example:"false" jsonschema:"Whether the subscription is set to cancel at the end of the period"`
	CanCreateUrls      bool       `json:"can_create_urls" example:"false" jsonschema:"Whether the account can currently create short links"`
	CanUseGroups       bool       `json:"can_use_groups" example:"false" jsonschema:"Whether the account can currently use URL groups"`
	Limits             TierLimits `json:"limits" jsonschema:"Limits of the account tier"`
	Token              *string    `json:"token" example:"<JWT_TOKEN>" jsonschema:"Login token, only present right after login or registration"`
}

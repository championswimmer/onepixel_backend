package dtos

import (
	"onepixel_backend/src/db/models"
	"time"
)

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
	ID                 uint64            `json:"id" example:"1" jsonschema:"ID of the user"`
	Email              string            `json:"email" example:"user@test.com" jsonschema:"Email address of the user"`
	Tier               string            `json:"tier" example:"free" jsonschema:"Account tier: free, trial, pro or max"`
	SubscriptionStatus string            `json:"subscription_status" example:"none" jsonschema:"Billing subscription status"`
	HasPaymentMethod   bool              `json:"has_payment_method" example:"false" jsonschema:"Whether a payment method is on file"`
	HasBillingAccount  bool              `json:"has_billing_account" example:"false" jsonschema:"Whether a billing customer exists for the user"`
	BillingRiskFlag    string            `json:"billing_risk_flag" example:"none" jsonschema:"Billing risk flag of the account"`
	TrialEndsAt        *time.Time        `json:"trial_ends_at,omitempty" jsonschema:"When the trial ends, absent if not on a trial"`
	CurrentPeriodEnd   *time.Time        `json:"current_period_end,omitempty" jsonschema:"End of the current billing period, absent if none"`
	CancelAtPeriodEnd  bool              `json:"cancel_at_period_end" example:"false" jsonschema:"Whether the subscription is set to cancel at the end of the period"`
	CanCreateUrls      bool              `json:"can_create_urls" example:"false" jsonschema:"Whether the account can currently create short links"`
	CanUseGroups       bool              `json:"can_use_groups" example:"false" jsonschema:"Whether the account can currently use URL groups"`
	Limits             models.TierLimits `json:"limits" jsonschema:"Limits of the account tier"`
	Token              *string           `json:"token" example:"<JWT_TOKEN>" jsonschema:"Login token, only present right after login or registration"`
}

/// Converters

func CreateUserResponseFromUser(user *models.User, token *string) UserResponse {
	subStatus := string(user.SubscriptionStatus)
	if subStatus == "" {
		subStatus = string(models.SubscriptionStatusNone)
	}
	riskFlag := user.BillingRiskFlag
	if riskFlag == "" {
		riskFlag = models.BillingRiskNone
	}
	hasBillingAccount := user.StripeCustomerID != nil && *user.StripeCustomerID != ""
	return UserResponse{
		ID:                 user.ID,
		Email:              user.Email,
		Tier:               string(user.Tier),
		SubscriptionStatus: subStatus,
		HasPaymentMethod:   user.HasPaymentMethod,
		HasBillingAccount:  hasBillingAccount,
		BillingRiskFlag:    riskFlag,
		TrialEndsAt:        user.TrialEndsAt,
		CurrentPeriodEnd:   user.CurrentPeriodEnd,
		CancelAtPeriodEnd:  user.CancelAtPeriodEnd,
		CanCreateUrls:      user.CanCreateUrls(),
		CanUseGroups:       user.CanUseGroups(),
		Limits:             user.Tier.Limits(),
		Token:              token,
	}
}

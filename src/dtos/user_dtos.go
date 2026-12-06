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
	ID                 uint64            `json:"id" example:"1"`
	Email              string            `json:"email" example:"user@test.com"`
	Tier               string            `json:"tier" example:"free"`
	SubscriptionStatus string            `json:"subscription_status" example:"none"`
	HasPaymentMethod   bool              `json:"has_payment_method" example:"false"`
	HasBillingAccount  bool              `json:"has_billing_account" example:"false"`
	BillingRiskFlag    string            `json:"billing_risk_flag" example:"none"`
	TrialEndsAt        *time.Time        `json:"trial_ends_at,omitempty"`
	CurrentPeriodEnd   *time.Time        `json:"current_period_end,omitempty"`
	CancelAtPeriodEnd  bool              `json:"cancel_at_period_end" example:"false"`
	CanCreateUrls      bool              `json:"can_create_urls" example:"false"`
	CanUseGroups       bool              `json:"can_use_groups" example:"false"`
	Limits             models.TierLimits `json:"limits"`
	Token              *string           `json:"token" example:"<JWT_TOKEN>"`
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

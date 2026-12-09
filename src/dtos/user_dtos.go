package dtos

import (
	commondtos "onepixel_backend/common/dtos"
	"onepixel_backend/src/db/models"
)

/// Requests

type CreateUserRequest = commondtos.CreateUserRequest
type LoginUserRequest = commondtos.LoginUserRequest
type UpdateUserRequest = commondtos.UpdateUserRequest
type UpdateUserTierRequest = commondtos.UpdateUserTierRequest

/// Responses

type UserResponse = commondtos.UserResponse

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

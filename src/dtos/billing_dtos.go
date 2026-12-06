package dtos

import "onepixel_backend/src/db/models"

type CreateCheckoutSessionRequest struct {
	PriceKey string `json:"price_key" example:"pro_yearly"`
}

type CheckoutSessionResponse struct {
	URL       string `json:"url" example:"https://checkout.stripe.com/c/pay/cs_test_123"`
	SessionID string `json:"session_id" example:"cs_test_123"`
}

type PortalSessionResponse struct {
	URL string `json:"url" example:"https://billing.stripe.com/p/session/bps_test_123"`
}

type PlanOptionResponse struct {
	Key        string            `json:"key" example:"pro_yearly"`
	Tier       string            `json:"tier" example:"pro"`
	Name       string            `json:"name" example:"onepixel Pro"`
	Currency   string            `json:"currency" example:"usd"`
	UnitAmount int64             `json:"unit_amount" example:"1000"`
	Interval   string            `json:"interval" example:"year"`
	Limits     models.TierLimits `json:"limits"`
}

type PlansResponse struct {
	TrialPeriodDays int64                `json:"trial_period_days" example:"30"`
	Plans           []PlanOptionResponse `json:"plans"`
}

type WebhookAckResponse struct {
	Received bool `json:"received" example:"true"`
}

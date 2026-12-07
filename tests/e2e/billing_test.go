package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"
	"onepixel_backend/src/config"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/routes/api"
	"onepixel_backend/src/services/billing"
	"onepixel_backend/tests"
)

type e2eMockStripeService struct {
	webhookVerifier   *billing.StripeClientService
	customerID        string
	subscriptionsByID map[string]*stripe.Subscription
}

func (m *e2eMockStripeService) CreateCustomer(ctx context.Context, userID uint64, email string) (string, error) {
	return m.customerID, nil
}

func (m *e2eMockStripeService) CreateCheckoutSession(ctx context.Context, input billing.CheckoutSessionInput) (*stripe.CheckoutSession, error) {
	return &stripe.CheckoutSession{
		ID:  "cs_e2e_1",
		URL: "https://checkout.stripe.com/c/pay/cs_e2e_1",
	}, nil
}

func (m *e2eMockStripeService) CreateBillingPortalSession(ctx context.Context, customerID string, returnURL string) (*stripe.BillingPortalSession, error) {
	return &stripe.BillingPortalSession{
		ID:  "bps_e2e_1",
		URL: "https://billing.stripe.com/p/session/bps_e2e_1",
	}, nil
}

func (m *e2eMockStripeService) ConstructWebhookEvent(payload []byte, signatureHeader string) (stripe.Event, error) {
	return m.webhookVerifier.ConstructWebhookEvent(payload, signatureHeader)
}

func (m *e2eMockStripeService) RetrieveSubscription(ctx context.Context, subscriptionID string) (*stripe.Subscription, error) {
	return m.subscriptionsByID[subscriptionID], nil
}

func (m *e2eMockStripeService) RetrieveInvoice(ctx context.Context, invoiceID string) (*stripe.Invoice, error) {
	return nil, nil
}

func (m *e2eMockStripeService) RetrieveCharge(ctx context.Context, chargeID string) (*stripe.Charge, error) {
	return nil, nil
}

func (m *e2eMockStripeService) FindSubscriptionIDForPaymentIntent(ctx context.Context, paymentIntentID string) (string, error) {
	return "", nil
}

func signTestWebhook(t *testing.T, secret string, eventMap map[string]any) ([]byte, string) {
	t.Helper()
	if _, ok := eventMap["object"]; !ok {
		eventMap["object"] = "event"
	}
	payload, err := json.Marshal(eventMap)
	require.NoError(t, err)
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{
		Payload: payload,
		Secret:  secret,
	})
	return signed.Payload, signed.Header
}

func TestBillingE2E_FullSubscriptionLifecycle(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	const testWebhookSecret = "whsec_test_e2e_secret_12345"
	cusID := "cus_e2e_life_1"
	subID := "sub_e2e_life_1"
	trialEnd := time.Now().Add(30 * 24 * time.Hour).Unix()
	periodEnd := time.Now().Add(365 * 24 * time.Hour).Unix()

	mockSvc := &e2eMockStripeService{
		webhookVerifier: billing.NewStripeClientService("", testWebhookSecret),
		customerID:      cusID,
		subscriptionsByID: map[string]*stripe.Subscription{
			subID: {
				ID:       subID,
				Customer: &stripe.Customer{ID: cusID},
				Status:   stripe.SubscriptionStatusTrialing,
				TrialEnd: trialEnd,
				Items: &stripe.SubscriptionItemList{
					Data: []*stripe.SubscriptionItem{
						{
							CurrentPeriodEnd: trialEnd,
							Price:            &stripe.Price{ID: config.StripePayments.ProYearly.PriceID},
						},
					},
				},
			},
		},
	}
	api.SetBillingStripeService(mockSvc)
	t.Cleanup(func() {
		api.SetBillingStripeService(billing.NewStripeClientService(config.StripeApiKey, config.StripeWebhookSecret))
	})

	// 1. GET /api/v1/billing/plans (public) + verify CSP header
	plansReq := httptest.NewRequest("GET", "/api/v1/billing/plans", nil)
	plansResp := lo.Must(tests.App.Test(plansReq))
	assert.Equal(t, 200, plansResp.StatusCode)
	csp := plansResp.Header.Get("Content-Security-Policy")
	assert.Contains(t, csp, "https://*.stripe.com")
	assert.Contains(t, csp, "https://*.link.com")
	assert.Contains(t, csp, "https://cdn.jsdelivr.net")
	assert.Contains(t, csp, "https://www.googletagmanager.com")
	assert.Contains(t, csp, "https://us.i.posthog.com")

	var plansBody dtos.PlansResponse
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(plansResp.Body)), &plansBody))
	assert.EqualValues(t, 30, plansBody.TrialPeriodDays)
	require.Len(t, plansBody.Plans, 2)
	assert.Equal(t, "pro_yearly", plansBody.Plans[0].Key)
	assert.Equal(t, "max_yearly", plansBody.Plans[1].Key)

	// 2. Public signup -> 201 free user
	signupReq := httptest.NewRequest("POST", "/api/v1/users/signup", bytes.NewBufferString(`{"email":"e2e-billing-user@test.com","password":"password123"}`))
	signupReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	signupResp := lo.Must(tests.App.Test(signupReq))
	assert.Equal(t, 201, signupResp.StatusCode)

	var signupUser dtos.UserResponse
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(signupResp.Body)), &signupUser))
	require.NotNil(t, signupUser.Token)
	token := *signupUser.Token
	assert.Equal(t, "free", signupUser.Tier)
	assert.False(t, signupUser.CanCreateUrls)
	assert.False(t, signupUser.HasBillingAccount)

	// 3. Creating URL while free -> 402
	createUrlReq := httptest.NewRequest("POST", "/api/v1/urls", bytes.NewBufferString(`{"long_url":"https://example.com/blocked"}`))
	createUrlReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	createUrlReq.Header.Set("Authorization", "Bearer "+token)
	assert.Equal(t, 402, lo.Must(tests.App.Test(createUrlReq)).StatusCode)

	// 4. Portal session before checkout -> 400
	portalBeforeReq := httptest.NewRequest("POST", "/api/v1/billing/portal-session", bytes.NewBufferString(`{}`))
	portalBeforeReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	portalBeforeReq.Header.Set("Authorization", "Bearer "+token)
	assert.Equal(t, 400, lo.Must(tests.App.Test(portalBeforeReq)).StatusCode)

	// 5. Checkout session with invalid price_key -> 422
	badCheckoutReq := httptest.NewRequest("POST", "/api/v1/billing/checkout-session", bytes.NewBufferString(`{"price_key":"bad_key"}`))
	badCheckoutReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	badCheckoutReq.Header.Set("Authorization", "Bearer "+token)
	assert.Equal(t, 422, lo.Must(tests.App.Test(badCheckoutReq)).StatusCode)

	// 6. Checkout session with pro_yearly -> 200
	checkoutReq := httptest.NewRequest("POST", "/api/v1/billing/checkout-session", bytes.NewBufferString(`{"price_key":"pro_yearly"}`))
	checkoutReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	checkoutReq.Header.Set("Authorization", "Bearer "+token)
	checkoutResp := lo.Must(tests.App.Test(checkoutReq))
	assert.Equal(t, 200, checkoutResp.StatusCode)

	var checkoutBody dtos.CheckoutSessionResponse
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(checkoutResp.Body)), &checkoutBody))
	assert.Equal(t, "cs_e2e_1", checkoutBody.SessionID)
	assert.Equal(t, "https://checkout.stripe.com/c/pay/cs_e2e_1", checkoutBody.URL)

	// 7. Webhook with invalid signature -> 400
	badSigReq := httptest.NewRequest("POST", "/api/v1/billing/webhook", bytes.NewBufferString(`{"id":"evt_bad","type":"checkout.session.completed"}`))
	badSigReq.Header.Set("Stripe-Signature", "t=12345,v1=deadbeef")
	assert.Equal(t, 400, lo.Must(tests.App.Test(badSigReq)).StatusCode)

	// Oversized webhook payload (> 64KB) -> 400
	bigPayload := bytes.Repeat([]byte("a"), 65*1024)
	bigReq := httptest.NewRequest("POST", "/api/v1/billing/webhook", bytes.NewBuffer(bigPayload))
	bigReq.Header.Set("Stripe-Signature", "t=12345,v1=deadbeef")
	assert.Equal(t, 400, lo.Must(tests.App.Test(bigReq)).StatusCode)

	// 8. Signed checkout.session.completed (trialing, no_payment_required) -> 200
	payload1, sig1 := signTestWebhook(t, testWebhookSecret, map[string]any{
		"id":          "evt_e2e_1",
		"api_version": stripe.APIVersion,
		"type":        "checkout.session.completed",
		"data": map[string]any{
			"object": map[string]any{
				"id":             "cs_e2e_1",
				"mode":           "subscription",
				"payment_status": "no_payment_required",
				"customer":       cusID,
				"subscription":   subID,
			},
		},
	})
	whReq1 := httptest.NewRequest("POST", "/api/v1/billing/webhook", bytes.NewReader(payload1))
	whReq1.Header.Set("Stripe-Signature", sig1)
	whResp1 := lo.Must(tests.App.Test(whReq1))
	assert.Equal(t, 200, whResp1.StatusCode)
	var ack1 dtos.WebhookAckResponse
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(whResp1.Body)), &ack1))
	assert.True(t, ack1.Received)

	// Replay same evt_e2e_1 -> 200 idempotent
	whReplayReq := httptest.NewRequest("POST", "/api/v1/billing/webhook", bytes.NewReader(payload1))
	whReplayReq.Header.Set("Stripe-Signature", sig1)
	assert.Equal(t, 200, lo.Must(tests.App.Test(whReplayReq)).StatusCode)

	// 9. GET /api/v1/users/me -> trial active
	meReq := httptest.NewRequest("GET", "/api/v1/users/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+token)
	meResp := lo.Must(tests.App.Test(meReq))
	assert.Equal(t, 200, meResp.StatusCode)

	var meUser dtos.UserResponse
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(meResp.Body)), &meUser))
	assert.Equal(t, "trial", meUser.Tier)
	assert.Equal(t, "trialing", meUser.SubscriptionStatus)
	assert.True(t, meUser.HasPaymentMethod)
	assert.True(t, meUser.HasBillingAccount)
	assert.True(t, meUser.CanCreateUrls)
	assert.False(t, meUser.CanUseGroups)
	assert.Nil(t, meUser.Token)

	// Checkout while trialing -> 409
	dupCheckoutReq := httptest.NewRequest("POST", "/api/v1/billing/checkout-session", bytes.NewBufferString(`{"price_key":"max_yearly"}`))
	dupCheckoutReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	dupCheckoutReq.Header.Set("Authorization", "Bearer "+token)
	assert.Equal(t, 409, lo.Must(tests.App.Test(dupCheckoutReq)).StatusCode)

	// Portal session now succeeds -> 200
	portalReq := httptest.NewRequest("POST", "/api/v1/billing/portal-session", bytes.NewBufferString(`{}`))
	portalReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	portalReq.Header.Set("Authorization", "Bearer "+token)
	portalResp := lo.Must(tests.App.Test(portalReq))
	assert.Equal(t, 200, portalResp.StatusCode)
	var portalBody dtos.PortalSessionResponse
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(portalResp.Body)), &portalBody))
	assert.Equal(t, "https://billing.stripe.com/p/session/bps_e2e_1", portalBody.URL)

	// 10. Create URL while trialing -> 201
	urlReq := httptest.NewRequest("POST", "/api/v1/urls", bytes.NewBufferString(`{"long_url":"https://example.com/e2e-billing-live"}`))
	urlReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	urlReq.Header.Set("Authorization", "Bearer "+token)
	urlResp := lo.Must(tests.App.Test(urlReq))
	assert.Equal(t, 201, urlResp.StatusCode)
	var urlBody dtos.UrlResponse
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(urlResp.Body)), &urlBody))
	shortCode := strings.TrimPrefix(urlBody.ShortURL, config.RedirUrlBase)
	require.NotEmpty(t, shortCode)

	// 11. Signed customer.subscription.updated -> active Pro -> group creation works
	payload2, sig2 := signTestWebhook(t, testWebhookSecret, map[string]any{
		"id":          "evt_e2e_2",
		"api_version": stripe.APIVersion,
		"type":        "customer.subscription.updated",
		"data": map[string]any{
			"object": map[string]any{
				"id":        subID,
				"customer":  cusID,
				"status":    "active",
				"trial_end": trialEnd,
				"items": map[string]any{
					"data": []map[string]any{
						{
							"current_period_end": periodEnd,
							"price": map[string]any{
								"id": config.StripePayments.ProYearly.PriceID,
							},
						},
					},
				},
			},
		},
	})
	whReq2 := httptest.NewRequest("POST", "/api/v1/billing/webhook", bytes.NewReader(payload2))
	whReq2.Header.Set("Stripe-Signature", sig2)
	assert.Equal(t, 200, lo.Must(tests.App.Test(whReq2)).StatusCode)

	meReq2 := httptest.NewRequest("GET", "/api/v1/users/me", nil)
	meReq2.Header.Set("Authorization", "Bearer "+token)
	meResp2 := lo.Must(tests.App.Test(meReq2))
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(meResp2.Body)), &meUser))
	assert.Equal(t, "pro", meUser.Tier)
	assert.True(t, meUser.CanUseGroups)

	groupReq := httptest.NewRequest("POST", "/api/v1/urls/groups", bytes.NewBufferString(`{"short_path":"e2ebillgrp"}`))
	groupReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	groupReq.Header.Set("Authorization", "Bearer "+token)
	assert.Equal(t, 201, lo.Must(tests.App.Test(groupReq)).StatusCode)

	// 12. Signed customer.subscription.deleted -> canceled/free -> 402 on new URL, 302 on redirect
	payload3, sig3 := signTestWebhook(t, testWebhookSecret, map[string]any{
		"id":          "evt_e2e_3",
		"api_version": stripe.APIVersion,
		"type":        "customer.subscription.deleted",
		"data": map[string]any{
			"object": map[string]any{
				"id":       subID,
				"customer": cusID,
				"status":   "canceled",
			},
		},
	})
	whReq3 := httptest.NewRequest("POST", "/api/v1/billing/webhook", bytes.NewReader(payload3))
	whReq3.Header.Set("Stripe-Signature", sig3)
	assert.Equal(t, 200, lo.Must(tests.App.Test(whReq3)).StatusCode)

	meReq3 := httptest.NewRequest("GET", "/api/v1/users/me", nil)
	meReq3.Header.Set("Authorization", "Bearer "+token)
	meResp3 := lo.Must(tests.App.Test(meReq3))
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(meResp3.Body)), &meUser))
	assert.Equal(t, "free", meUser.Tier)
	assert.Equal(t, "canceled", meUser.SubscriptionStatus)
	assert.False(t, meUser.HasPaymentMethod)
	assert.False(t, meUser.CanCreateUrls)

	blockedReq := httptest.NewRequest("POST", "/api/v1/urls", bytes.NewBufferString(`{"long_url":"https://example.com/blocked-after-cancel"}`))
	blockedReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	blockedReq.Header.Set("Authorization", "Bearer "+token)
	assert.Equal(t, 402, lo.Must(tests.App.Test(blockedReq)).StatusCode)

	// Existing short URL still redirects with 302!
	redirReq := httptest.NewRequest("GET", config.RedirUrlBase+shortCode, nil)
	redirReq.Header.Set("User-Agent", "e2e-billing-redirect")
	redirReq.Header.Set("X-Forwarded-For", "42.108.28.82")
	redirResp := lo.Must(tests.MainApp.Test(redirReq))
	assert.Equal(t, 302, redirResp.StatusCode)
	assert.Equal(t, "https://example.com/e2e-billing-live", redirResp.Header.Get("Location"))
}

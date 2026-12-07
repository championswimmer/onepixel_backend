package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stripe/stripe-go/v87"
	"onepixel_backend/src/config"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/services/billing"
	_ "onepixel_backend/tests/providers"
)

type mockStripeService struct {
	customerIDToReturn    string
	checkoutSessionToRet  *stripe.CheckoutSession
	portalSessionToRet    *stripe.BillingPortalSession
	lastCheckoutInput     *billing.CheckoutSessionInput
	subscriptionsByID     map[string]*stripe.Subscription
	invoicesByID          map[string]*stripe.Invoice
	chargesByID           map[string]*stripe.Charge
	subIDByPaymentIntent  map[string]string
	constructEventFn      func(payload []byte, sig string) (stripe.Event, error)
}

func (m *mockStripeService) CreateCustomer(ctx context.Context, userID uint64, email string) (string, error) {
	if m.customerIDToReturn != "" {
		return m.customerIDToReturn, nil
	}
	return "cus_default_mock", nil
}

func (m *mockStripeService) CreateCheckoutSession(ctx context.Context, input billing.CheckoutSessionInput) (*stripe.CheckoutSession, error) {
	copyInput := input
	m.lastCheckoutInput = &copyInput
	if m.checkoutSessionToRet != nil {
		return m.checkoutSessionToRet, nil
	}
	return &stripe.CheckoutSession{
		ID:  "cs_test_mock",
		URL: "https://checkout.stripe.com/c/pay/cs_test_mock",
	}, nil
}

func (m *mockStripeService) CreateBillingPortalSession(ctx context.Context, customerID string, returnURL string) (*stripe.BillingPortalSession, error) {
	if m.portalSessionToRet != nil {
		return m.portalSessionToRet, nil
	}
	return &stripe.BillingPortalSession{
		ID:  "bps_test_mock",
		URL: "https://billing.stripe.com/p/session/bps_test_mock",
	}, nil
}

func (m *mockStripeService) ConstructWebhookEvent(payload []byte, signatureHeader string) (stripe.Event, error) {
	if m.constructEventFn != nil {
		return m.constructEventFn(payload, signatureHeader)
	}
	var evt stripe.Event
	if err := json.Unmarshal(payload, &evt); err != nil {
		return stripe.Event{}, err
	}
	return evt, nil
}

func (m *mockStripeService) RetrieveSubscription(ctx context.Context, subscriptionID string) (*stripe.Subscription, error) {
	if sub, ok := m.subscriptionsByID[subscriptionID]; ok {
		return sub, nil
	}
	return nil, errors.New("subscription not found")
}

func (m *mockStripeService) RetrieveInvoice(ctx context.Context, invoiceID string) (*stripe.Invoice, error) {
	if inv, ok := m.invoicesByID[invoiceID]; ok {
		return inv, nil
	}
	return nil, errors.New("invoice not found")
}

func (m *mockStripeService) RetrieveCharge(ctx context.Context, chargeID string) (*stripe.Charge, error) {
	if ch, ok := m.chargesByID[chargeID]; ok {
		return ch, nil
	}
	return nil, errors.New("charge not found")
}

func (m *mockStripeService) FindSubscriptionIDForPaymentIntent(ctx context.Context, paymentIntentID string) (string, error) {
	if subID, ok := m.subIDByPaymentIntent[paymentIntentID]; ok {
		return subID, nil
	}
	return "", nil
}

func makeRawEventPayload(t *testing.T, id string, eventType string, dataObj any) []byte {
	t.Helper()
	raw, err := json.Marshal(dataObj)
	require.NoError(t, err)
	evt := map[string]any{
		"id":   id,
		"type": eventType,
		"data": map[string]any{
			"object": json.RawMessage(raw),
		},
	}
	payload, err := json.Marshal(evt)
	require.NoError(t, err)
	return payload
}

func TestBuildCheckoutSessionParams(t *testing.T) {
	params := billing.BuildCheckoutSessionParams(billing.CheckoutSessionInput{
		UserID:          42,
		CustomerID:      "cus_params_42",
		PriceKey:        "pro_yearly",
		PriceID:         config.StripePayments.ProYearly.PriceID,
		TrialPeriodDays: 30,
		SuccessURL:      "http://localhost:5173/#/billing/success?session_id={CHECKOUT_SESSION_ID}",
		CancelURL:       "http://localhost:5173/#/billing?canceled=true",
	})

	assert.Nil(t, params.AllowedPaymentMethodTypes)
	require.NotNil(t, params.Mode)
	assert.Equal(t, "subscription", *params.Mode)
	require.NotNil(t, params.UIMode)
	assert.Equal(t, "hosted_page", *params.UIMode)
	require.NotNil(t, params.ManagedPayments)
	require.NotNil(t, params.ManagedPayments.Enabled)
	assert.Equal(t, config.StripePayments.ManagedPaymentsEnabled, *params.ManagedPayments.Enabled)
	require.NotNil(t, params.PaymentMethodCollection)
	assert.Equal(t, "always", *params.PaymentMethodCollection)
	require.NotNil(t, params.IntegrationIdentifier)
	assert.Equal(t, "hosted_web_0001", *params.IntegrationIdentifier)
	require.NotNil(t, params.AllowPromotionCodes)
	assert.True(t, *params.AllowPromotionCodes)
	require.NotNil(t, params.CustomerUpdate)
	assert.Equal(t, "auto", *params.CustomerUpdate.Address)
	require.NotNil(t, params.SubscriptionData)
	require.NotNil(t, params.SubscriptionData.TrialPeriodDays)
	assert.EqualValues(t, 30, *params.SubscriptionData.TrialPeriodDays)
	assert.Equal(t, "42", *params.ClientReferenceID)
	assert.Equal(t, "cus_params_42", *params.Customer)
}

func TestBillingController_CheckoutAndPortal(t *testing.T) {
	ctx := context.Background()
	ctrl := CreateBillingController()
	mockSvc := &mockStripeService{
		customerIDToReturn: "cus_checkout_1",
	}
	ctrl.SetStripeService(mockSvc)

	user, _, err := userController.Create("billing-checkout-unit@test.com", "password123")
	require.NoError(t, err)

	// Portal session fails with 400 when user has no StripeCustomerID
	_, err = ctrl.CreatePortalSession(ctx, user.ID)
	var billingErr *BillingError
	require.ErrorAs(t, err, &billingErr)
	status, _ := billingErr.ErrorDetails()
	assert.Equal(t, 400, status)

	// Invalid price key -> 422
	_, err = ctrl.CreateCheckoutSession(ctx, user.ID, "invalid_plan")
	require.ErrorAs(t, err, &billingErr)
	status, _ = billingErr.ErrorDetails()
	assert.Equal(t, 422, status)

	// First-time checkout grants 30-day trial and creates customer
	checkoutResp, err := ctrl.CreateCheckoutSession(ctx, user.ID, "pro_yearly")
	require.NoError(t, err)
	assert.Equal(t, "cs_test_mock", checkoutResp.SessionID)
	assert.Equal(t, "https://checkout.stripe.com/c/pay/cs_test_mock", checkoutResp.URL)
	require.NotNil(t, mockSvc.lastCheckoutInput)
	assert.EqualValues(t, 30, mockSvc.lastCheckoutInput.TrialPeriodDays)
	assert.Equal(t, "cus_checkout_1", mockSvc.lastCheckoutInput.CustomerID)
	// Dashboard uses hash routing: URLs without "/#/" 404 on GitHub Pages.
	assert.Contains(t, mockSvc.lastCheckoutInput.SuccessURL, "/#/billing/success?session_id={CHECKOUT_SESSION_ID}")
	assert.Contains(t, mockSvc.lastCheckoutInput.CancelURL, "/#/billing?canceled=true")

	// Portal session now succeeds
	portalResp, err := ctrl.CreatePortalSession(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, "https://billing.stripe.com/p/session/bps_test_mock", portalResp.URL)

	// Active/trialing subscription -> 409
	subID := "sub_active_conflict_1"
	_, err = userController.UpdateSubscriptionState(user.ID, SubscriptionStateUpdate{
		Tier:                 models.TierTrial,
		StripeCustomerID:     &mockSvc.customerIDToReturn,
		StripeSubscriptionID: &subID,
		SubscriptionStatus:   models.SubscriptionStatusTrialing,
		HasPaymentMethod:     true,
		TrialEndsAt:          func() *time.Time { t := time.Now().Add(72 * time.Hour); return &t }(),
	})
	require.NoError(t, err)

	_, err = ctrl.CreateCheckoutSession(ctx, user.ID, "max_yearly")
	require.ErrorAs(t, err, &billingErr)
	status, _ = billingErr.ErrorDetails()
	assert.Equal(t, 409, status)

	// Previously trialed & canceled user gets 0 trial days
	_, err = userController.UpdateSubscriptionState(user.ID, SubscriptionStateUpdate{
		Tier:                 models.TierFree,
		StripeCustomerID:     &mockSvc.customerIDToReturn,
		StripeSubscriptionID: &subID,
		SubscriptionStatus:   models.SubscriptionStatusCanceled,
		HasPaymentMethod:     false,
		TrialEndsAt:          func() *time.Time { t := time.Now().Add(-24 * time.Hour); return &t }(),
	})
	require.NoError(t, err)

	_, err = ctrl.CreateCheckoutSession(ctx, user.ID, "pro_yearly")
	require.NoError(t, err)
	assert.EqualValues(t, 0, mockSvc.lastCheckoutInput.TrialPeriodDays)
}

func TestBillingController_WebhookLifecycleAndIdempotency(t *testing.T) {
	ctx := context.Background()
	ctrl := CreateBillingController()

	user, _, err := userController.Create("billing-lifecycle-unit@test.com", "password123")
	require.NoError(t, err)

	cusID := "cus_life_1"
	subID := "sub_life_1"
	trialEnd := time.Now().Add(30 * 24 * time.Hour).Unix()
	periodEnd := time.Now().Add(365 * 24 * time.Hour).Unix()

	subTrialing := &stripe.Subscription{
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
	}

	subProActive := &stripe.Subscription{
		ID:       subID,
		Customer: &stripe.Customer{ID: cusID},
		Status:   stripe.SubscriptionStatusActive,
		TrialEnd: trialEnd,
		Items: &stripe.SubscriptionItemList{
			Data: []*stripe.SubscriptionItem{
				{
					CurrentPeriodEnd: periodEnd,
					Price:            &stripe.Price{ID: config.StripePayments.ProYearly.PriceID},
				},
			},
		},
	}

	mockSvc := &mockStripeService{
		subscriptionsByID: map[string]*stripe.Subscription{
			subID: subTrialing,
		},
	}
	ctrl.SetStripeService(mockSvc)

	// 1. checkout.session.completed with payment_status="no_payment_required" (30-day trial)
	payload1 := makeRawEventPayload(t, "evt_life_1", "checkout.session.completed", map[string]any{
		"id":                  "cs_life_1",
		"mode":                "subscription",
		"payment_status":      "no_payment_required",
		"customer":            cusID,
		"subscription":        subID,
		"client_reference_id": stringFromUint(user.ID),
	})

	require.NoError(t, ctrl.HandleWebhook(ctx, payload1, "sig_ok"))

	u, err := userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierTrial, u.Tier)
	assert.Equal(t, models.SubscriptionStatusTrialing, u.SubscriptionStatus)
	assert.True(t, u.HasPaymentMethod)
	assert.NotNil(t, u.TrialEndsAt)
	require.NotNil(t, u.StripeCustomerID)
	assert.Equal(t, cusID, *u.StripeCustomerID)

	// 2. customer.subscription.updated -> active Pro
	payload2 := makeRawEventPayload(t, "evt_life_2", "customer.subscription.updated", subProActive)
	require.NoError(t, ctrl.HandleWebhook(ctx, payload2, "sig_ok"))

	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierPro, u.Tier)
	assert.Equal(t, models.SubscriptionStatusActive, u.SubscriptionStatus)
	assert.True(t, u.HasPaymentMethod)
	assert.NotNil(t, u.CurrentPeriodEnd)

	// 3. customer.subscription.updated -> Max upgrade
	subMax := &stripe.Subscription{
		ID:       subID,
		Customer: &stripe.Customer{ID: cusID},
		Status:   stripe.SubscriptionStatusActive,
		TrialEnd: trialEnd,
		Items: &stripe.SubscriptionItemList{
			Data: []*stripe.SubscriptionItem{
				{
					CurrentPeriodEnd: periodEnd,
					Price:            &stripe.Price{ID: config.StripePayments.MaxYearly.PriceID},
				},
			},
		},
	}
	payload3 := makeRawEventPayload(t, "evt_life_3", "customer.subscription.updated", subMax)
	require.NoError(t, ctrl.HandleWebhook(ctx, payload3, "sig_ok"))

	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierMax, u.Tier)
	assert.Equal(t, models.SubscriptionStatusActive, u.SubscriptionStatus)

	// 4. Duplicate evt_life_3 is idempotent (even if payload had different status, it won't reprocess)
	subDowngradedFake := &stripe.Subscription{
		ID:       subID,
		Customer: &stripe.Customer{ID: cusID},
		Status:   stripe.SubscriptionStatusCanceled,
	}
	payload3Dup := makeRawEventPayload(t, "evt_life_3", "customer.subscription.updated", subDowngradedFake)
	require.NoError(t, ctrl.HandleWebhook(ctx, payload3Dup, "sig_ok"))
	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierMax, u.Tier)

	// 5. customer.subscription.updated -> past_due keeps paid tier (Max)
	subPastDue := &stripe.Subscription{
		ID:       subID,
		Customer: &stripe.Customer{ID: cusID},
		Status:   stripe.SubscriptionStatusPastDue,
		TrialEnd: trialEnd,
		Items:    subMax.Items,
	}
	payload4 := makeRawEventPayload(t, "evt_life_4", "customer.subscription.updated", subPastDue)
	require.NoError(t, ctrl.HandleWebhook(ctx, payload4, "sig_ok"))

	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierMax, u.Tier)
	assert.Equal(t, models.SubscriptionStatusPastDue, u.SubscriptionStatus)
	assert.True(t, u.HasPaymentMethod)
	assert.True(t, u.HasActiveBillingAccess())

	// 6. invoice.paid restores active
	mockSvc.subscriptionsByID[subID] = subMax
	payload5 := makeRawEventPayload(t, "evt_life_5", "invoice.paid", map[string]any{
		"id":       "in_life_5",
		"customer": cusID,
		"parent": map[string]any{
			"type": "subscription_details",
			"subscription_details": map[string]any{
				"subscription": subID,
			},
		},
	})
	require.NoError(t, ctrl.HandleWebhook(ctx, payload5, "sig_ok"))

	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierMax, u.Tier)
	assert.Equal(t, models.SubscriptionStatusActive, u.SubscriptionStatus)

	// 7. customer.updated logs only and NEVER overwrites login email
	payloadCust := makeRawEventPayload(t, "evt_life_cust", "customer.updated", map[string]any{
		"id":    cusID,
		"email": "changed-in-stripe@evil.com",
	})
	require.NoError(t, ctrl.HandleWebhook(ctx, payloadCust, "sig_ok"))
	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, "billing-lifecycle-unit@test.com", u.Email)

	// 8. customer.subscription.deleted -> TierFree & HasPaymentMethod = false
	payload6 := makeRawEventPayload(t, "evt_life_6", "customer.subscription.deleted", map[string]any{
		"id":       subID,
		"customer": cusID,
		"status":   "canceled",
	})
	require.NoError(t, ctrl.HandleWebhook(ctx, payload6, "sig_ok"))

	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierFree, u.Tier)
	assert.Equal(t, models.SubscriptionStatusCanceled, u.SubscriptionStatus)
	assert.False(t, u.HasPaymentMethod)
	assert.False(t, u.HasActiveBillingAccess())
}

func TestBillingController_AsyncCheckoutAndRiskGraphWebhooks(t *testing.T) {
	ctx := context.Background()
	ctrl := CreateBillingController()

	user, _, err := userController.Create("billing-risk-unit@test.com", "password123")
	require.NoError(t, err)

	cusID := "cus_risk_1"
	subID := "sub_risk_1"
	chID := "ch_risk_1"
	piID := "pi_risk_1"

	require.NoError(t, userController.SetStripeCustomerID(user.ID, cusID))

	subPro := &stripe.Subscription{
		ID:       subID,
		Customer: &stripe.Customer{ID: cusID},
		Status:   stripe.SubscriptionStatusActive,
		Items: &stripe.SubscriptionItemList{
			Data: []*stripe.SubscriptionItem{
				{
					CurrentPeriodEnd: time.Now().Add(365 * 24 * time.Hour).Unix(),
					Price:            &stripe.Price{ID: config.StripePayments.ProYearly.PriceID},
				},
			},
		},
	}

	mockSvc := &mockStripeService{
		subscriptionsByID: map[string]*stripe.Subscription{
			subID: subPro,
		},
		chargesByID: map[string]*stripe.Charge{
			chID: {
				ID:            chID,
				PaymentIntent: &stripe.PaymentIntent{ID: piID},
			},
		},
		subIDByPaymentIntent: map[string]string{
			piID: subID,
		},
	}
	ctrl.SetStripeService(mockSvc)

	// Unpaid checkout.session.completed must NOT activate access
	unpaidPayload := makeRawEventPayload(t, "evt_async_1", "checkout.session.completed", map[string]any{
		"id":             "cs_async_1",
		"mode":           "subscription",
		"payment_status": "unpaid",
		"customer":       cusID,
		"subscription":   subID,
	})
	require.NoError(t, ctrl.HandleWebhook(ctx, unpaidPayload, "sig_ok"))

	u, err := userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierFree, u.Tier)
	assert.False(t, u.HasActiveBillingAccess())

	// checkout.session.async_payment_succeeded activates Pro
	asyncOKPayload := makeRawEventPayload(t, "evt_async_2", "checkout.session.async_payment_succeeded", map[string]any{
		"id":           "cs_async_1",
		"mode":         "subscription",
		"customer":     cusID,
		"subscription": subID,
	})
	require.NoError(t, ctrl.HandleWebhook(ctx, asyncOKPayload, "sig_ok"))

	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierPro, u.Tier)
	assert.Equal(t, models.SubscriptionStatusActive, u.SubscriptionStatus)
	assert.True(t, u.HasPaymentMethod)

	// radar.early_fraud_warning.created resolved via Charge -> PaymentIntent -> Subscription
	efwPayload := makeRawEventPayload(t, "evt_efw_1", "radar.early_fraud_warning.created", map[string]any{
		"id":     "issfr_1",
		"charge": chID,
	})
	require.NoError(t, ctrl.HandleWebhook(ctx, efwPayload, "sig_ok"))

	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.BillingRiskFraudWarning, u.BillingRiskFlag)

	// charge.dispute.created resolved via Charge -> PaymentIntent -> Subscription
	disputePayload := makeRawEventPayload(t, "evt_disp_1", "charge.dispute.created", map[string]any{
		"id":     "dp_1",
		"charge": chID,
	})
	require.NoError(t, ctrl.HandleWebhook(ctx, disputePayload, "sig_ok"))

	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.BillingRiskDisputed, u.BillingRiskFlag)

	// charge.refunded resolved via Charge object graph
	refundPayload := makeRawEventPayload(t, "evt_ref_1", "charge.refunded", map[string]any{
		"id":              chID,
		"refunded":        true,
		"amount_refunded": 1000,
		"payment_intent":  piID,
	})
	require.NoError(t, ctrl.HandleWebhook(ctx, refundPayload, "sig_ok"))

	// checkout.session.async_payment_failed reverts to free when subscription is unpaid
	mockSvc.subscriptionsByID[subID] = &stripe.Subscription{
		ID:       subID,
		Customer: &stripe.Customer{ID: cusID},
		Status:   stripe.SubscriptionStatusUnpaid,
	}
	asyncFailPayload := makeRawEventPayload(t, "evt_async_fail_1", "checkout.session.async_payment_failed", map[string]any{
		"id":           "cs_async_1",
		"mode":         "subscription",
		"customer":     cusID,
		"subscription": subID,
	})
	require.NoError(t, ctrl.HandleWebhook(ctx, asyncFailPayload, "sig_ok"))

	u, err = userController.FindUserByID(user.ID)
	require.NoError(t, err)
	assert.Equal(t, models.TierFree, u.Tier)
	assert.Equal(t, models.SubscriptionStatusUnpaid, u.SubscriptionStatus)
	assert.False(t, u.HasPaymentMethod)
}

func stringFromUint(v uint64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

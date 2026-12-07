package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/stripe/stripe-go/v87"
	"gorm.io/gorm"
	"onepixel_backend/src/config"
	"onepixel_backend/src/db"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/services/billing"
	"onepixel_backend/src/utils/applogger"
)

type BillingError struct {
	status  int
	message string
}

func (e *BillingError) Error() string {
	return e.message
}

func (e *BillingError) ErrorDetails() (int, string) {
	return e.status, e.message
}

var (
	BillingInvalidPriceKeyError = &BillingError{
		status:  fiber.StatusUnprocessableEntity,
		message: "price_key must be one of: pro_yearly, max_yearly",
	}
	BillingSubscriptionAlreadyActiveError = &BillingError{
		status:  fiber.StatusConflict,
		message: "user already has an active or trialing subscription",
	}
	BillingNoCustomerError = &BillingError{
		status:  fiber.StatusBadRequest,
		message: "user does not have a billing account",
	}
	BillingInvalidWebhookError = &BillingError{
		status:  fiber.StatusBadRequest,
		message: "invalid webhook signature or payload",
	}
	BillingUserNotFoundError = &BillingError{
		status:  fiber.StatusNotFound,
		message: "user not found",
	}
)

type BillingController struct {
	db              *gorm.DB
	usersController *UsersController
	stripeService   billing.StripeService
}

func CreateBillingController() *BillingController {
	return &BillingController{
		db:              db.GetAppDB(),
		usersController: CreateUsersController(),
		stripeService:   billing.NewStripeClientService(config.StripeApiKey, config.StripeWebhookSecret),
	}
}

// SetStripeService replaces the StripeService dependency (used in tests).
func (c *BillingController) SetStripeService(svc billing.StripeService) {
	c.stripeService = svc
}

// GetPlans returns the public subscription plan catalog with tier limits.
func (c *BillingController) GetPlans() dtos.PlansResponse {
	pro := config.StripePayments.ProYearly
	max := config.StripePayments.MaxYearly

	return dtos.PlansResponse{
		TrialPeriodDays: config.StripePayments.TrialPeriodDays,
		Plans: []dtos.PlanOptionResponse{
			{
				Key:        pro.Key,
				Tier:       pro.Tier,
				Name:       pro.Name,
				Currency:   pro.Currency,
				UnitAmount: pro.UnitAmount,
				Interval:   pro.Interval,
				Limits:     models.TierPro.Limits(),
			},
			{
				Key:        max.Key,
				Tier:       max.Tier,
				Name:       max.Name,
				Currency:   max.Currency,
				UnitAmount: max.UnitAmount,
				Interval:   max.Interval,
				Limits:     models.TierMax.Limits(),
			},
		},
	}
}

// CreateCheckoutSession creates a Stripe Checkout Session for a user and plan price key.
func (c *BillingController) CreateCheckoutSession(ctx context.Context, userID uint64, priceKey string) (*dtos.CheckoutSessionResponse, error) {
	plan, ok := config.StripePayments.Plans[priceKey]
	if !ok {
		return nil, BillingInvalidPriceKeyError
	}

	user, err := c.usersController.FindUserByID(userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, BillingUserNotFoundError
	}
	if err != nil {
		return nil, err
	}

	if user.StripeSubscriptionID != nil && *user.StripeSubscriptionID != "" &&
		(user.SubscriptionStatus == models.SubscriptionStatusActive || user.SubscriptionStatus == models.SubscriptionStatusTrialing) {
		return nil, BillingSubscriptionAlreadyActiveError
	}

	customerID := ""
	if user.StripeCustomerID != nil {
		customerID = *user.StripeCustomerID
	}
	if customerID == "" {
		customerID, err = c.stripeService.CreateCustomer(ctx, user.ID, user.Email)
		if err != nil {
			return nil, err
		}
		if err := c.usersController.SetStripeCustomerID(user.ID, customerID); err != nil {
			return nil, err
		}
	}

	var trialPeriodDays int64
	if user.TrialEndsAt == nil && user.StripeSubscriptionID == nil {
		trialPeriodDays = config.StripePayments.TrialPeriodDays
	}

	// The dashboard uses hash-based routing (GitHub Pages has no server-side routes), so every
	// dashboard URL handed to Stripe must go through "/#/..." or the host returns a 404.
	dashboardBase := strings.TrimRight(config.DashboardUrl, "/")
	session, err := c.stripeService.CreateCheckoutSession(ctx, billing.CheckoutSessionInput{
		UserID:          user.ID,
		CustomerID:      customerID,
		PriceKey:        plan.Key,
		PriceID:         plan.PriceID,
		TrialPeriodDays: trialPeriodDays,
		SuccessURL:      dashboardBase + "/#/billing/success?session_id={CHECKOUT_SESSION_ID}",
		CancelURL:       dashboardBase + "/#/billing?canceled=true",
	})
	if err != nil {
		return nil, err
	}

	return &dtos.CheckoutSessionResponse{
		URL:       session.URL,
		SessionID: session.ID,
	}, nil
}

// CreatePortalSession creates a Stripe Billing Portal session for a user with an existing Stripe Customer ID.
func (c *BillingController) CreatePortalSession(ctx context.Context, userID uint64) (*dtos.PortalSessionResponse, error) {
	user, err := c.usersController.FindUserByID(userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, BillingUserNotFoundError
	}
	if err != nil {
		return nil, err
	}

	if user.StripeCustomerID == nil || *user.StripeCustomerID == "" {
		return nil, BillingNoCustomerError
	}

	returnURL := strings.TrimRight(config.DashboardUrl, "/") + "/#/billing"
	session, err := c.stripeService.CreateBillingPortalSession(ctx, *user.StripeCustomerID, returnURL)
	if err != nil {
		return nil, err
	}

	return &dtos.PortalSessionResponse{
		URL: session.URL,
	}, nil
}

// HandleWebhook verifies, deduplicates, and processes incoming Stripe webhook events.
func (c *BillingController) HandleWebhook(ctx context.Context, payload []byte, signatureHeader string) error {
	event, err := c.stripeService.ConstructWebhookEvent(payload, signatureHeader)
	if err != nil {
		return BillingInvalidWebhookError
	}

	var existing models.StripeWebhookEvent
	if err := c.db.Where("event_id = ?", event.ID).First(&existing).Error; err == nil {
		return nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	if err := c.processWebhookEvent(ctx, event); err != nil {
		return err
	}

	record := &models.StripeWebhookEvent{
		EventID:     event.ID,
		EventType:   string(event.Type),
		ProcessedAt: time.Now().UTC(),
	}
	if err := c.db.Create(record).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil
		}
		return err
	}
	return nil
}

func (c *BillingController) processWebhookEvent(ctx context.Context, event stripe.Event) error {
	if event.Data == nil {
		return nil
	}

	switch event.Type {
	case "checkout.session.completed":
		return c.handleCheckoutSessionCompleted(ctx, event.Data.Raw)
	case "checkout.session.async_payment_succeeded":
		return c.handleCheckoutSessionAsyncSucceeded(ctx, event.Data.Raw)
	case "checkout.session.async_payment_failed":
		return c.handleCheckoutSessionAsyncFailed(ctx, event.Data.Raw)
	case "customer.subscription.created", "customer.subscription.updated":
		return c.handleSubscriptionEvent(event.Data.Raw, false)
	case "customer.subscription.deleted":
		return c.handleSubscriptionEvent(event.Data.Raw, true)
	case "invoice.paid":
		return c.handleInvoicePaid(ctx, event.Data.Raw)
	case "invoice.payment_failed":
		return c.handleInvoicePaymentFailed(ctx, event.Data.Raw)
	case "charge.dispute.created":
		return c.handleChargeDisputeCreated(ctx, event.Data.Raw)
	case "charge.refunded":
		return c.handleChargeRefunded(ctx, event.Data.Raw)
	case "radar.early_fraud_warning.created":
		return c.handleRadarEarlyFraudWarning(ctx, event.Data.Raw)
	case "customer.updated":
		var cust stripe.Customer
		if err := json.Unmarshal(event.Data.Raw, &cust); err != nil {
			return err
		}
		applogger.Info("Stripe customer.updated received", cust.ID, cust.Email)
		return nil
	default:
		applogger.Info("Ignoring unhandled Stripe event type:", string(event.Type))
		return nil
	}
}

func (c *BillingController) handleCheckoutSessionCompleted(ctx context.Context, raw []byte) error {
	var session stripe.CheckoutSession
	if err := json.Unmarshal(raw, &session); err != nil {
		return err
	}

	if session.Mode != stripe.CheckoutSessionModeSubscription {
		return nil
	}
	if session.PaymentStatus == stripe.CheckoutSessionPaymentStatusUnpaid {
		applogger.Info("Checkout session unpaid; deferring activation until async payment succeeds", session.ID)
		return nil
	}

	user := c.resolveUserForCheckoutSession(&session, true)
	if user == nil {
		applogger.Warn("checkout.session.completed: unable to resolve user", session.ID)
		return nil
	}

	if session.Customer != nil && session.Customer.ID != "" &&
		(user.StripeCustomerID == nil || *user.StripeCustomerID == "") {
		if err := c.usersController.SetStripeCustomerID(user.ID, session.Customer.ID); err != nil {
			return err
		}
		custID := session.Customer.ID
		user.StripeCustomerID = &custID
	}

	if session.Subscription == nil || session.Subscription.ID == "" {
		return nil
	}
	sub, err := c.stripeService.RetrieveSubscription(ctx, session.Subscription.ID)
	if err != nil {
		return err
	}
	return c.syncUserFromSubscription(user, sub)
}

func (c *BillingController) handleCheckoutSessionAsyncSucceeded(ctx context.Context, raw []byte) error {
	var session stripe.CheckoutSession
	if err := json.Unmarshal(raw, &session); err != nil {
		return err
	}
	if session.Mode != stripe.CheckoutSessionModeSubscription {
		return nil
	}

	user := c.resolveUserForCheckoutSession(&session, false)
	if user == nil {
		applogger.Warn("checkout.session.async_payment_succeeded: unable to resolve user", session.ID)
		return nil
	}
	if session.Subscription == nil || session.Subscription.ID == "" {
		return nil
	}
	sub, err := c.stripeService.RetrieveSubscription(ctx, session.Subscription.ID)
	if err != nil {
		return err
	}
	return c.syncUserFromSubscription(user, sub)
}

func (c *BillingController) handleCheckoutSessionAsyncFailed(ctx context.Context, raw []byte) error {
	var session stripe.CheckoutSession
	if err := json.Unmarshal(raw, &session); err != nil {
		return err
	}
	if session.Mode != stripe.CheckoutSessionModeSubscription {
		return nil
	}

	user := c.resolveUserForCheckoutSession(&session, false)
	if user == nil {
		return nil
	}

	if session.Subscription != nil && session.Subscription.ID != "" {
		sub, err := c.stripeService.RetrieveSubscription(ctx, session.Subscription.ID)
		if err != nil {
			return err
		}
		return c.syncUserFromSubscription(user, sub)
	}

	_, err := c.usersController.UpdateSubscriptionState(user.ID, SubscriptionStateUpdate{
		Tier:                 models.TierFree,
		StripeCustomerID:     user.StripeCustomerID,
		StripeSubscriptionID: user.StripeSubscriptionID,
		SubscriptionStatus:   models.SubscriptionStatusUnpaid,
		HasPaymentMethod:     false,
		TrialEndsAt:          user.TrialEndsAt,
		CurrentPeriodEnd:     nil,
		CancelAtPeriodEnd:    false,
		BillingRiskFlag:      user.BillingRiskFlag,
	})
	return err
}

func (c *BillingController) handleSubscriptionEvent(raw []byte, deleted bool) error {
	var sub stripe.Subscription
	if err := json.Unmarshal(raw, &sub); err != nil {
		return err
	}
	if deleted {
		sub.Status = stripe.SubscriptionStatusCanceled
	}

	var customerID string
	if sub.Customer != nil {
		customerID = sub.Customer.ID
	}
	user := c.resolveUserByCustomerOrSubscription(customerID, sub.ID)
	if user == nil {
		applogger.Warn("subscription webhook: unable to resolve user", sub.ID)
		return nil
	}
	return c.syncUserFromSubscription(user, &sub)
}

func (c *BillingController) handleInvoicePaid(ctx context.Context, raw []byte) error {
	var inv stripe.Invoice
	if err := json.Unmarshal(raw, &inv); err != nil {
		return err
	}
	customerID := ""
	if inv.Customer != nil {
		customerID = inv.Customer.ID
	}
	subID := subscriptionIDFromInvoice(&inv)
	user := c.resolveUserByCustomerOrSubscription(customerID, subID)
	if user == nil {
		applogger.Warn("invoice.paid: unable to resolve user", inv.ID)
		return nil
	}
	if subID == "" {
		return nil
	}
	sub, err := c.stripeService.RetrieveSubscription(ctx, subID)
	if err != nil {
		return err
	}
	return c.syncUserFromSubscription(user, sub)
}

func (c *BillingController) handleInvoicePaymentFailed(ctx context.Context, raw []byte) error {
	var inv stripe.Invoice
	if err := json.Unmarshal(raw, &inv); err != nil {
		return err
	}
	customerID := ""
	if inv.Customer != nil {
		customerID = inv.Customer.ID
	}
	subID := subscriptionIDFromInvoice(&inv)
	user := c.resolveUserByCustomerOrSubscription(customerID, subID)
	if user == nil {
		applogger.Warn("invoice.payment_failed: unable to resolve user", inv.ID)
		return nil
	}

	if subID != "" {
		sub, err := c.stripeService.RetrieveSubscription(ctx, subID)
		if err != nil {
			return err
		}
		if sub.Status != stripe.SubscriptionStatusActive && sub.Status != stripe.SubscriptionStatusTrialing {
			return c.syncUserFromSubscription(user, sub)
		}
	}

	tier := user.Tier
	if tier == models.TierFree || tier == models.TierTrial {
		if resolved, ok := tierFromInvoice(&inv); ok {
			tier = resolved
		}
	}
	_, err := c.usersController.UpdateSubscriptionState(user.ID, SubscriptionStateUpdate{
		Tier:                 tier,
		StripeCustomerID:     user.StripeCustomerID,
		StripeSubscriptionID: user.StripeSubscriptionID,
		SubscriptionStatus:   models.SubscriptionStatusPastDue,
		HasPaymentMethod:     user.HasPaymentMethod,
		TrialEndsAt:          user.TrialEndsAt,
		CurrentPeriodEnd:     user.CurrentPeriodEnd,
		CancelAtPeriodEnd:    user.CancelAtPeriodEnd,
		BillingRiskFlag:      user.BillingRiskFlag,
	})
	return err
}

func (c *BillingController) handleChargeDisputeCreated(ctx context.Context, raw []byte) error {
	var dispute stripe.Dispute
	if err := json.Unmarshal(raw, &dispute); err != nil {
		return err
	}

	user, err := c.resolveUserFromChargeGraph(ctx, chargeIDFrom(dispute.Charge), dispute.Charge, dispute.PaymentIntent)
	if err != nil {
		return err
	}
	if user == nil {
		applogger.Warn("charge.dispute.created: unable to resolve user", dispute.ID)
		return nil
	}

	riskFlag := models.BillingRiskDisputed
	if user.BillingRiskFlag == models.BillingRiskSuspended {
		riskFlag = models.BillingRiskSuspended
	}
	_, err = c.usersController.UpdateSubscriptionState(user.ID, SubscriptionStateUpdate{
		Tier:                 user.Tier,
		StripeCustomerID:     user.StripeCustomerID,
		StripeSubscriptionID: user.StripeSubscriptionID,
		SubscriptionStatus:   user.SubscriptionStatus,
		HasPaymentMethod:     user.HasPaymentMethod,
		TrialEndsAt:          user.TrialEndsAt,
		CurrentPeriodEnd:     user.CurrentPeriodEnd,
		CancelAtPeriodEnd:    user.CancelAtPeriodEnd,
		BillingRiskFlag:      riskFlag,
	})
	return err
}

func (c *BillingController) handleRadarEarlyFraudWarning(ctx context.Context, raw []byte) error {
	var efw stripe.RadarEarlyFraudWarning
	if err := json.Unmarshal(raw, &efw); err != nil {
		return err
	}

	user, err := c.resolveUserFromChargeGraph(ctx, chargeIDFrom(efw.Charge), efw.Charge, efw.PaymentIntent)
	if err != nil {
		return err
	}
	if user == nil {
		applogger.Warn("radar.early_fraud_warning.created: unable to resolve user", efw.ID)
		return nil
	}

	riskFlag := models.BillingRiskFraudWarning
	if user.BillingRiskFlag == models.BillingRiskSuspended {
		riskFlag = models.BillingRiskSuspended
	}
	_, err = c.usersController.UpdateSubscriptionState(user.ID, SubscriptionStateUpdate{
		Tier:                 user.Tier,
		StripeCustomerID:     user.StripeCustomerID,
		StripeSubscriptionID: user.StripeSubscriptionID,
		SubscriptionStatus:   user.SubscriptionStatus,
		HasPaymentMethod:     user.HasPaymentMethod,
		TrialEndsAt:          user.TrialEndsAt,
		CurrentPeriodEnd:     user.CurrentPeriodEnd,
		CancelAtPeriodEnd:    user.CancelAtPeriodEnd,
		BillingRiskFlag:      riskFlag,
	})
	return err
}

func (c *BillingController) handleChargeRefunded(ctx context.Context, raw []byte) error {
	var charge stripe.Charge
	if err := json.Unmarshal(raw, &charge); err != nil {
		return err
	}

	user, err := c.resolveUserFromChargeGraph(ctx, charge.ID, &charge, charge.PaymentIntent)
	if err != nil {
		return err
	}
	if user == nil {
		applogger.Warn("charge.refunded: unable to resolve user", charge.ID)
		return nil
	}
	applogger.Info(fmt.Sprintf("charge.refunded: user=%d charge=%s refunded=%t amount_refunded=%d", user.ID, charge.ID, charge.Refunded, charge.AmountRefunded))
	return nil
}

func (c *BillingController) resolveUserForCheckoutSession(session *stripe.CheckoutSession, allowClientRefFallback bool) *models.User {
	var customerID, subscriptionID string
	if session.Customer != nil {
		customerID = session.Customer.ID
	}
	if session.Subscription != nil {
		subscriptionID = session.Subscription.ID
	}
	if user := c.resolveUserByCustomerOrSubscription(customerID, subscriptionID); user != nil {
		return user
	}
	if allowClientRefFallback && session.ClientReferenceID != "" {
		var userID uint64
		if _, err := fmt.Sscanf(session.ClientReferenceID, "%d", &userID); err == nil && userID > 0 {
			if user, err := c.usersController.FindUserByID(userID); err == nil {
				return user
			}
		}
	}
	return nil
}

func (c *BillingController) resolveUserByCustomerOrSubscription(customerID string, subscriptionID string) *models.User {
	if customerID != "" {
		if user, err := c.usersController.FindUserByStripeCustomerID(customerID); err == nil {
			return user
		}
	}
	if subscriptionID != "" {
		if user, err := c.usersController.FindUserByStripeSubscriptionID(subscriptionID); err == nil {
			return user
		}
	}
	return nil
}

func (c *BillingController) resolveUserFromChargeGraph(ctx context.Context, chargeID string, embeddedCharge *stripe.Charge, embeddedPI *stripe.PaymentIntent) (*models.User, error) {
	if embeddedCharge != nil && embeddedCharge.Customer != nil && embeddedCharge.Customer.ID != "" {
		if user, err := c.usersController.FindUserByStripeCustomerID(embeddedCharge.Customer.ID); err == nil {
			return user, nil
		}
	}

	piID := ""
	if embeddedPI != nil {
		piID = embeddedPI.ID
	}
	if embeddedCharge != nil && embeddedCharge.PaymentIntent != nil && piID == "" {
		piID = embeddedCharge.PaymentIntent.ID
	}

	if chargeID != "" {
		charge, err := c.stripeService.RetrieveCharge(ctx, chargeID)
		if err != nil {
			return nil, err
		}
		if charge != nil {
			if charge.Customer != nil && charge.Customer.ID != "" {
				if user, err := c.usersController.FindUserByStripeCustomerID(charge.Customer.ID); err == nil {
					return user, nil
				}
			}
			if charge.PaymentIntent != nil && charge.PaymentIntent.ID != "" && piID == "" {
				piID = charge.PaymentIntent.ID
			}
		}
	}

	if piID != "" {
		subID, err := c.stripeService.FindSubscriptionIDForPaymentIntent(ctx, piID)
		if err != nil {
			return nil, err
		}
		if subID != "" {
			if user, err := c.usersController.FindUserByStripeSubscriptionID(subID); err == nil {
				return user, nil
			}
		}
	}

	return nil, nil
}

func (c *BillingController) syncUserFromSubscription(user *models.User, sub *stripe.Subscription) error {
	if user == nil || sub == nil {
		return nil
	}

	customerID := user.StripeCustomerID
	if sub.Customer != nil && sub.Customer.ID != "" {
		id := sub.Customer.ID
		customerID = &id
	}

	subscriptionID := user.StripeSubscriptionID
	if sub.ID != "" {
		id := sub.ID
		subscriptionID = &id
	}

	trialEndsAt := user.TrialEndsAt
	if sub.TrialEnd > 0 {
		t := time.Unix(sub.TrialEnd, 0).UTC()
		trialEndsAt = &t
	}

	currentPeriodEnd := currentPeriodEndFromSubscription(sub)
	if currentPeriodEnd == nil && sub.Status != stripe.SubscriptionStatusCanceled {
		currentPeriodEnd = user.CurrentPeriodEnd
	}

	resolvedTier, hasResolvedTier := tierFromSubscription(sub)

	var (
		tier              models.AccountTier
		subStatus         models.SubscriptionStatus
		hasPaymentMethod  bool
		cancelAtPeriodEnd bool
	)

	switch sub.Status {
	case stripe.SubscriptionStatusTrialing:
		tier = models.TierTrial
		subStatus = models.SubscriptionStatusTrialing
		hasPaymentMethod = true
		cancelAtPeriodEnd = sub.CancelAtPeriodEnd
	case stripe.SubscriptionStatusActive:
		if hasResolvedTier {
			tier = resolvedTier
		} else if user.Tier == models.TierPro || user.Tier == models.TierMax {
			tier = user.Tier
		} else {
			tier = models.TierPro
		}
		subStatus = models.SubscriptionStatusActive
		hasPaymentMethod = true
		cancelAtPeriodEnd = sub.CancelAtPeriodEnd
	case stripe.SubscriptionStatusPastDue:
		if hasResolvedTier {
			tier = resolvedTier
		} else if user.Tier == models.TierPro || user.Tier == models.TierMax {
			tier = user.Tier
		} else {
			tier = models.TierFree
		}
		subStatus = models.SubscriptionStatusPastDue
		hasPaymentMethod = true
		cancelAtPeriodEnd = sub.CancelAtPeriodEnd
	case stripe.SubscriptionStatusCanceled,
		stripe.SubscriptionStatusUnpaid,
		stripe.SubscriptionStatusIncompleteExpired,
		stripe.SubscriptionStatusPaused,
		stripe.SubscriptionStatusIncomplete:
		tier = models.TierFree
		subStatus = models.SubscriptionStatus(sub.Status)
		if !subStatus.IsValid() {
			subStatus = models.SubscriptionStatusCanceled
		}
		hasPaymentMethod = false
		cancelAtPeriodEnd = false
	default:
		tier = models.TierFree
		subStatus = models.SubscriptionStatus(sub.Status)
		if !subStatus.IsValid() {
			subStatus = models.SubscriptionStatusNone
		}
		hasPaymentMethod = false
		cancelAtPeriodEnd = false
	}

	_, err := c.usersController.UpdateSubscriptionState(user.ID, SubscriptionStateUpdate{
		Tier:                 tier,
		StripeCustomerID:     customerID,
		StripeSubscriptionID: subscriptionID,
		SubscriptionStatus:   subStatus,
		HasPaymentMethod:     hasPaymentMethod,
		TrialEndsAt:          trialEndsAt,
		CurrentPeriodEnd:     currentPeriodEnd,
		CancelAtPeriodEnd:    cancelAtPeriodEnd,
		BillingRiskFlag:      user.BillingRiskFlag,
	})
	return err
}

func tierFromSubscription(sub *stripe.Subscription) (models.AccountTier, bool) {
	if sub == nil || sub.Items == nil {
		return "", false
	}
	for _, item := range sub.Items.Data {
		if item == nil {
			continue
		}
		if item.Price != nil && item.Price.ID != "" {
			if tierStr, ok := config.StripePayments.TierForPriceID(item.Price.ID); ok {
				return models.AccountTier(tierStr), true
			}
		}
		if item.Plan != nil && item.Plan.ID != "" {
			if tierStr, ok := config.StripePayments.TierForPriceID(item.Plan.ID); ok {
				return models.AccountTier(tierStr), true
			}
		}
	}
	return "", false
}

func tierFromInvoice(inv *stripe.Invoice) (models.AccountTier, bool) {
	if inv == nil || inv.Lines == nil {
		return "", false
	}
	for _, line := range inv.Lines.Data {
		if line == nil || line.Pricing == nil || line.Pricing.PriceDetails == nil {
			continue
		}
		if line.Pricing.PriceDetails.Price != nil && line.Pricing.PriceDetails.Price.ID != "" {
			if tierStr, ok := config.StripePayments.TierForPriceID(line.Pricing.PriceDetails.Price.ID); ok {
				return models.AccountTier(tierStr), true
			}
		}
	}
	return "", false
}

func currentPeriodEndFromSubscription(sub *stripe.Subscription) *time.Time {
	if sub == nil || sub.Items == nil {
		return nil
	}
	var maxPeriodEnd int64
	for _, item := range sub.Items.Data {
		if item != nil && item.CurrentPeriodEnd > maxPeriodEnd {
			maxPeriodEnd = item.CurrentPeriodEnd
		}
	}
	if maxPeriodEnd <= 0 {
		return nil
	}
	t := time.Unix(maxPeriodEnd, 0).UTC()
	return &t
}

func subscriptionIDFromInvoice(inv *stripe.Invoice) string {
	if inv == nil || inv.Parent == nil || inv.Parent.SubscriptionDetails == nil || inv.Parent.SubscriptionDetails.Subscription == nil {
		return ""
	}
	return inv.Parent.SubscriptionDetails.Subscription.ID
}

func chargeIDFrom(c *stripe.Charge) string {
	if c == nil {
		return ""
	}
	return c.ID
}

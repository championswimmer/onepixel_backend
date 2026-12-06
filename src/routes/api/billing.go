package api

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"onepixel_backend/src/config"
	"onepixel_backend/src/controllers"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/security"
	"onepixel_backend/src/server/parsers"
	"onepixel_backend/src/server/validators"
	"onepixel_backend/src/services/billing"
)

const maxStripeWebhookPayloadBytes = 64 * 1024

var billingController *controllers.BillingController

// BillingRoute defines the routes for /api/v1/billing
func BillingRoute() func(router fiber.Router) {
	billingController = controllers.CreateBillingController()

	return func(router fiber.Router) {
		router.Get("/plans", getBillingPlans)
		router.Post("/checkout-session", security.MandatoryJwtAuthMiddleware, createCheckoutSession)
		router.Post("/portal-session", security.MandatoryJwtAuthMiddleware, createPortalSession)
		router.Post("/webhook", handleStripeWebhook)
	}
}

// SetBillingStripeService overrides the StripeService used by the mounted BillingController (for tests).
func SetBillingStripeService(svc billing.StripeService) {
	if billingController != nil {
		billingController.SetStripeService(svc)
	}
}

// getBillingPlans
//
//	@Summary		List subscription billing plans
//	@Description	Returns available subscription plans, trial duration, and tier limits
//	@ID				get-billing-plans
//	@Tags			billing
//	@Produce		json
//	@Success		200	{object}	dtos.PlansResponse
//	@Router			/billing/plans [get]
func getBillingPlans(ctx *fiber.Ctx) error {
	return ctx.Status(fiber.StatusOK).JSON(billingController.GetPlans())
}

// createCheckoutSession
//
//	@Summary		Create Stripe Checkout Session
//	@Description	Creates a hosted Stripe Checkout Session for a subscription plan (30-day trial for first-time subscribers)
//	@ID				create-checkout-session
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Param			request	body		dtos.CreateCheckoutSessionRequest	true	"Checkout plan selection"
//	@Success		200		{object}	dtos.CheckoutSessionResponse
//	@Failure		400		{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		401		{object}	dtos.ErrorResponse	"Unauthorized"
//	@Failure		409		{object}	dtos.ErrorResponse	"User already has an active or trialing subscription"
//	@Failure		422		{object}	dtos.ErrorResponse	"Invalid price_key"
//	@Router			/billing/checkout-session [post]
//	@Security		BearerToken
func createCheckoutSession(ctx *fiber.Ctx) error {
	req, parseErr := parsers.ParseBody[dtos.CreateCheckoutSessionRequest](ctx)
	if parseErr != nil {
		return parsers.SendParsingError(ctx, parseErr)
	}

	if validErr := validators.ValidateCreateCheckoutSessionRequest(req); validErr != nil {
		return validators.SendValidationError(ctx, validErr)
	}

	user := ctx.Locals(config.LOCALS_USER).(*models.User)
	resp, err := billingController.CreateCheckoutSession(ctx.UserContext(), user.ID, req.PriceKey)
	if err != nil {
		return sendBillingControllerError(ctx, err)
	}

	return ctx.Status(fiber.StatusOK).JSON(resp)
}

// createPortalSession
//
//	@Summary		Create Stripe Customer Portal Session
//	@Description	Creates a Stripe Billing Portal session for managing an existing billing account
//	@ID				create-portal-session
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	dtos.PortalSessionResponse
//	@Failure		400	{object}	dtos.ErrorResponse	"User does not have a billing account"
//	@Failure		401	{object}	dtos.ErrorResponse	"Unauthorized"
//	@Router			/billing/portal-session [post]
//	@Security		BearerToken
func createPortalSession(ctx *fiber.Ctx) error {
	user := ctx.Locals(config.LOCALS_USER).(*models.User)
	resp, err := billingController.CreatePortalSession(ctx.UserContext(), user.ID)
	if err != nil {
		return sendBillingControllerError(ctx, err)
	}

	return ctx.Status(fiber.StatusOK).JSON(resp)
}

// handleStripeWebhook
//
//	@Summary		Handle Stripe webhooks
//	@Description	Receives and verifies signed Stripe webhook events and updates subscription state idempotently
//	@ID				handle-stripe-webhook
//	@Tags			billing
//	@Accept			json
//	@Produce		json
//	@Param			Stripe-Signature	header		string	true	"Stripe webhook signature header"
//	@Success		200					{object}	dtos.WebhookAckResponse
//	@Failure		400					{object}	dtos.ErrorResponse	"Invalid webhook signature or payload"
//	@Router			/billing/webhook [post]
func handleStripeWebhook(ctx *fiber.Ctx) error {
	payload := ctx.Body()
	if len(payload) == 0 || len(payload) > maxStripeWebhookPayloadBytes {
		return ctx.Status(fiber.StatusBadRequest).JSON(dtos.CreateErrorResponse(fiber.StatusBadRequest, "invalid webhook payload size"))
	}

	sigHeader := ctx.Get("Stripe-Signature")
	if err := billingController.HandleWebhook(ctx.UserContext(), payload, sigHeader); err != nil {
		return sendBillingControllerError(ctx, err)
	}

	return ctx.Status(fiber.StatusOK).JSON(dtos.WebhookAckResponse{Received: true})
}

func sendBillingControllerError(ctx *fiber.Ctx, err error) error {
	var e *controllers.BillingError
	if errors.As(err, &e) {
		status, message := e.ErrorDetails()
		return ctx.Status(status).JSON(dtos.CreateErrorResponse(status, message))
	}
	return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
}

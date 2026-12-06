package billing

import (
	"context"
	"errors"
	"os"
	"strconv"

	"github.com/stripe/stripe-go/v87"
	"onepixel_backend/src/config"
)

var ErrStripeNotConfigured = errors.New("stripe is not configured")

// CheckoutSessionInput holds the domain parameters needed to create a Stripe Checkout Session.
type CheckoutSessionInput struct {
	UserID          uint64
	CustomerID      string
	PriceKey        string
	PriceID         string
	TrialPeriodDays int64
	SuccessURL      string
	CancelURL       string
}

// StripeService abstracts Stripe SDK calls so BillingController can be tested without live Stripe requests.
type StripeService interface {
	CreateCustomer(ctx context.Context, userID uint64, email string) (string, error)
	CreateCheckoutSession(ctx context.Context, input CheckoutSessionInput) (*stripe.CheckoutSession, error)
	CreateBillingPortalSession(ctx context.Context, customerID string, returnURL string) (*stripe.BillingPortalSession, error)
	ConstructWebhookEvent(payload []byte, signatureHeader string) (stripe.Event, error)
	RetrieveSubscription(ctx context.Context, subscriptionID string) (*stripe.Subscription, error)
	RetrieveInvoice(ctx context.Context, invoiceID string) (*stripe.Invoice, error)
	RetrieveCharge(ctx context.Context, chargeID string) (*stripe.Charge, error)
	FindSubscriptionIDForPaymentIntent(ctx context.Context, paymentIntentID string) (string, error)
}

// StripeClientService is the production StripeService backed by stripe.NewClient.
type StripeClientService struct {
	apiKey        string
	webhookSecret string
	client        *stripe.Client
}

// NewStripeClientService constructs a StripeClientService using an explicit per-client API key.
func NewStripeClientService(apiKey string, webhookSecret string) *StripeClientService {
	var client *stripe.Client
	if apiKey != "" {
		client = stripe.NewClient(apiKey)
	}
	return &StripeClientService{
		apiKey:        apiKey,
		webhookSecret: webhookSecret,
		client:        client,
	}
}

func (s *StripeClientService) getClient() (*stripe.Client, error) {
	if s.client != nil {
		return s.client, nil
	}
	if config.StripeApiKey != "" {
		s.apiKey = config.StripeApiKey
		s.client = stripe.NewClient(config.StripeApiKey)
		return s.client, nil
	}
	return nil, ErrStripeNotConfigured
}

func (s *StripeClientService) getWebhookSecret() string {
	if s.webhookSecret != "" {
		return s.webhookSecret
	}
	return config.StripeWebhookSecret
}

// BuildCheckoutSessionParams builds Stripe CheckoutSessionCreateParams according to onepixel's billing setup.
func BuildCheckoutSessionParams(input CheckoutSessionInput) *stripe.CheckoutSessionCreateParams {
	userIDStr := strconv.FormatUint(input.UserID, 10)
	params := &stripe.CheckoutSessionCreateParams{
		Mode:                    stripe.String(string(stripe.CheckoutSessionModeSubscription)),
		UIMode:                  stripe.String(string(stripe.CheckoutSessionUIModeHostedPage)),
		PaymentMethodCollection: stripe.String("always"),
		IntegrationIdentifier:   stripe.String("hosted_web_0001"),
		Customer:                stripe.String(input.CustomerID),
		ClientReferenceID:       stripe.String(userIDStr),
		AllowPromotionCodes:     stripe.Bool(true),
		CustomerUpdate: &stripe.CheckoutSessionCreateCustomerUpdateParams{
			Address: stripe.String("auto"),
		},
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{
			{
				Price:    stripe.String(input.PriceID),
				Quantity: stripe.Int64(1),
			},
		},
		SuccessURL: stripe.String(input.SuccessURL),
		CancelURL:  stripe.String(input.CancelURL),
		Metadata: map[string]string{
			"onepixel_user_id": userIDStr,
			"price_key":        input.PriceKey,
		},
	}

	if config.StripePayments.ManagedPaymentsEnabled || os.Getenv("STRIPE_MANAGED_PAYMENTS") != "" {
		params.ManagedPayments = &stripe.CheckoutSessionCreateManagedPaymentsParams{
			Enabled: stripe.Bool(config.StripePayments.ManagedPaymentsEnabled),
		}
	}

	if config.StripeTaxIdCollection {
		params.TaxIDCollection = &stripe.CheckoutSessionCreateTaxIDCollectionParams{
			Enabled: stripe.Bool(true),
		}
	}

	subData := &stripe.CheckoutSessionCreateSubscriptionDataParams{
		Metadata: map[string]string{
			"onepixel_user_id": userIDStr,
			"price_key":        input.PriceKey,
		},
	}
	if input.TrialPeriodDays > 0 {
		subData.TrialPeriodDays = stripe.Int64(input.TrialPeriodDays)
	}
	params.SubscriptionData = subData

	return params
}

func (s *StripeClientService) CreateCustomer(ctx context.Context, userID uint64, email string) (string, error) {
	client, err := s.getClient()
	if err != nil {
		return "", err
	}
	cust, err := client.V1Customers.Create(ctx, &stripe.CustomerCreateParams{
		Email: stripe.String(email),
		Metadata: map[string]string{
			"onepixel_user_id": strconv.FormatUint(userID, 10),
		},
	})
	if err != nil {
		return "", err
	}
	return cust.ID, nil
}

func (s *StripeClientService) CreateCheckoutSession(ctx context.Context, input CheckoutSessionInput) (*stripe.CheckoutSession, error) {
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	return client.V1CheckoutSessions.Create(ctx, BuildCheckoutSessionParams(input))
}

func (s *StripeClientService) CreateBillingPortalSession(ctx context.Context, customerID string, returnURL string) (*stripe.BillingPortalSession, error) {
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	params := &stripe.BillingPortalSessionCreateParams{
		Customer:  stripe.String(customerID),
		ReturnURL: stripe.String(returnURL),
	}
	if config.StripePortalConfigID != "" {
		params.Configuration = stripe.String(config.StripePortalConfigID)
	}
	return client.V1BillingPortalSessions.Create(ctx, params)
}

func (s *StripeClientService) ConstructWebhookEvent(payload []byte, signatureHeader string) (stripe.Event, error) {
	secret := s.getWebhookSecret()
	if secret == "" {
		return stripe.Event{}, ErrStripeNotConfigured
	}
	client, err := s.getClient()
	if err != nil {
		// Signature verification does not require an API key; construct an unauthenticated client for ConstructEvent.
		client = stripe.NewClient("")
	}
	return client.ConstructEvent(payload, signatureHeader, secret, stripe.WithIgnoreAPIVersionMismatch())
}

func (s *StripeClientService) RetrieveSubscription(ctx context.Context, subscriptionID string) (*stripe.Subscription, error) {
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	return client.V1Subscriptions.Retrieve(ctx, subscriptionID, &stripe.SubscriptionRetrieveParams{
		Expand: []*string{
			stripe.String("default_payment_method"),
			stripe.String("items.data.price"),
		},
	})
}

func (s *StripeClientService) RetrieveInvoice(ctx context.Context, invoiceID string) (*stripe.Invoice, error) {
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	return client.V1Invoices.Retrieve(ctx, invoiceID, &stripe.InvoiceRetrieveParams{
		Expand: []*string{
			stripe.String("parent.subscription_details.subscription"),
		},
	})
}

func (s *StripeClientService) RetrieveCharge(ctx context.Context, chargeID string) (*stripe.Charge, error) {
	client, err := s.getClient()
	if err != nil {
		return nil, err
	}
	return client.V1Charges.Retrieve(ctx, chargeID, &stripe.ChargeRetrieveParams{
		Expand: []*string{
			stripe.String("customer"),
			stripe.String("payment_intent"),
		},
	})
}

func (s *StripeClientService) FindSubscriptionIDForPaymentIntent(ctx context.Context, paymentIntentID string) (string, error) {
	client, err := s.getClient()
	if err != nil {
		return "", err
	}
	list := client.V1InvoicePayments.List(ctx, &stripe.InvoicePaymentListParams{
		Payment: &stripe.InvoicePaymentListPaymentParams{
			Type:          stripe.String("payment_intent"),
			PaymentIntent: stripe.String(paymentIntentID),
		},
		Expand: []*string{
			stripe.String("data.invoice"),
			stripe.String("data.invoice.parent.subscription_details.subscription"),
		},
	})
	for invPay, iterErr := range list.All(ctx) {
		if iterErr != nil {
			return "", iterErr
		}
		if invPay.Invoice != nil &&
			invPay.Invoice.Parent != nil &&
			invPay.Invoice.Parent.SubscriptionDetails != nil &&
			invPay.Invoice.Parent.SubscriptionDetails.Subscription != nil &&
			invPay.Invoice.Parent.SubscriptionDetails.Subscription.ID != "" {
			return invPay.Invoice.Parent.SubscriptionDetails.Subscription.ID, nil
		}
	}
	return "", nil
}

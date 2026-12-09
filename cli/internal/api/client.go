// Package api provides the HTTP client for the onepixel REST API.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"onepixel_backend/cli/internal/version"
	"onepixel_backend/common/dtos"
)

const (
	defaultBaseURL       = "https://onepixel.link"
	maxResponseBodyBytes = 10 << 20 // 10 MiB cap for API responses
	maxRawErrorSnippet   = 512
)

type authMode int

const (
	authNone authMode = iota
	authUser
	authAdmin
)

// APIError represents a non-2xx HTTP response returned by the onepixel API.
type APIError struct {
	StatusCode int
	Message    string
}

// Error implements the error interface.
func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("api error (%d)", e.StatusCode)
	}
	return fmt.Sprintf("api error (%d): %s", e.StatusCode, e.Message)
}

// Client calls the onepixel REST API over HTTP.
type Client struct {
	HTTP      *http.Client
	BaseURL   string
	Token     string
	APIKey    string
	UserAgent string
}

func newDefaultHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return fmt.Errorf("unexpected HTTP redirect to %s; check your API URL", req.URL)
		},
	}
}

// NewClient constructs a Client configured with baseURL, JWT token, and optional admin API key.
func NewClient(baseURL, token, apiKey string) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	return &Client{
		HTTP:      newDefaultHTTPClient(),
		BaseURL:   base,
		Token:     token,
		APIKey:    apiKey,
		UserAgent: "onepixel-cli/" + version.Version,
	}
}

func (c *Client) doJSON(ctx context.Context, auth authMode, method, path string, body, out any) error {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}

	var reqBody io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, base+path, reqBody)
	if err != nil {
		return fmt.Errorf("create request %s %s: %w", method, path, err)
	}

	req.Header.Set("Accept", "application/json")
	ua := c.UserAgent
	if ua == "" {
		ua = "onepixel-cli/" + version.Version
	}
	req.Header.Set("User-Agent", ua)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch auth {
	case authUser:
		if tok := NormalizeBearerToken(c.Token); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	case authAdmin:
		if key := strings.TrimSpace(c.APIKey); key != "" {
			req.Header.Set("X-API-Key", key)
		}
	}

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = newDefaultHTTPClient()
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("execute request %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes+1))
	if err != nil {
		return fmt.Errorf("read response %s %s: %w", method, path, err)
	}
	if len(raw) > maxResponseBodyBytes {
		return fmt.Errorf("response %s %s exceeded %d bytes", method, path, maxResponseBodyBytes)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return decodeAPIError(resp.StatusCode, raw)
	}

	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode response %s %s: %w", method, path, err)
		}
	}
	return nil
}

// NormalizeBearerToken trims whitespace and any leading "Bearer " prefix.
func NormalizeBearerToken(token string) string {
	tok := strings.TrimSpace(token)
	if len(tok) >= 7 && strings.EqualFold(tok[:7], "bearer ") {
		tok = strings.TrimSpace(tok[7:])
	}
	return tok
}

func decodeAPIError(statusCode int, raw []byte) *APIError {
	var errResp dtos.ErrorResponse
	msg := ""
	if err := json.Unmarshal(raw, &errResp); err == nil {
		msg = strings.TrimSpace(errResp.Message)
	}
	if msg == "" {
		msg = strings.TrimSpace(string(raw))
		if len(msg) > maxRawErrorSnippet {
			msg = msg[:maxRawErrorSnippet] + "..."
		}
	}
	if msg == "" {
		msg = http.StatusText(statusCode)
	}
	return &APIError{
		StatusCode: statusCode,
		Message:    msg,
	}
}

// Login authenticates an existing user and returns the user profile with a JWT token.
func (c *Client) Login(ctx context.Context, email, password string) (*dtos.UserResponse, error) {
	var out dtos.UserResponse
	err := c.doJSON(ctx, authNone, http.MethodPost, "/api/v1/users/login", dtos.LoginUserRequest{
		Email:    email,
		Password: password,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Signup registers a new user account via the public signup endpoint.
func (c *Client) Signup(ctx context.Context, email, password string) (*dtos.UserResponse, error) {
	var out dtos.UserResponse
	err := c.doJSON(ctx, authNone, http.MethodPost, "/api/v1/users/signup", dtos.CreateUserRequest{
		Email:    email,
		Password: password,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// GetMe returns the profile, tier, billing status, and limits for the authenticated user.
func (c *Client) GetMe(ctx context.Context) (*dtos.UserResponse, error) {
	var out dtos.UserResponse
	if err := c.doJSON(ctx, authUser, http.MethodGet, "/api/v1/users/me", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetUser fetches a user profile by ID (uses admin API key if set, otherwise user JWT).
func (c *Client) GetUser(ctx context.Context, userID uint64) (*dtos.UserResponse, error) {
	auth := authUser
	if strings.TrimSpace(c.APIKey) != "" {
		auth = authAdmin
	}
	var out dtos.UserResponse
	path := fmt.Sprintf("/api/v1/users/%d", userID)
	if err := c.doJSON(ctx, auth, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdatePassword changes the password of userID and returns the updated user and refreshed JWT.
func (c *Client) UpdatePassword(ctx context.Context, userID uint64, password string) (*dtos.UserResponse, error) {
	var out dtos.UserResponse
	path := fmt.Sprintf("/api/v1/users/%d", userID)
	err := c.doJSON(ctx, authUser, http.MethodPatch, path, dtos.UpdateUserRequest{
		Password: password,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminCreateUser creates a user via the admin-key-protected endpoint.
func (c *Client) AdminCreateUser(ctx context.Context, email, password string) (*dtos.UserResponse, error) {
	var out dtos.UserResponse
	err := c.doJSON(ctx, authAdmin, http.MethodPost, "/api/v1/users", dtos.CreateUserRequest{
		Email:    email,
		Password: password,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// AdminSetUserTier sets a user's account tier using the admin API key.
func (c *Client) AdminSetUserTier(ctx context.Context, userID uint64, tier string) (*dtos.UserResponse, error) {
	var out dtos.UserResponse
	path := fmt.Sprintf("/api/v1/users/%d/tier", userID)
	err := c.doJSON(ctx, authAdmin, http.MethodPatch, path, dtos.UpdateUserTierRequest{
		Tier: tier,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ListURLs lists short URLs for the authenticated user, or for adminUserID when using an admin key.
func (c *Client) ListURLs(ctx context.Context, adminUserID *uint64) ([]dtos.UrlResponse, error) {
	path := "/api/v1/urls"
	auth := authUser
	if adminUserID != nil {
		path += "?userid=" + strconv.FormatUint(*adminUserID, 10)
		auth = authAdmin
	} else if NormalizeBearerToken(c.Token) == "" && strings.TrimSpace(c.APIKey) != "" {
		auth = authAdmin
	}
	var out []dtos.UrlResponse
	if err := c.doJSON(ctx, auth, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateURL creates a random or custom short URL, optionally inside a URL group.
func (c *Client) CreateURL(ctx context.Context, longURL, shortCode, group string) (*dtos.UrlResponse, error) {
	var method, path string
	switch {
	case group == "" && shortCode == "":
		method = http.MethodPost
		path = "/api/v1/urls"
	case group == "" && shortCode != "":
		method = http.MethodPut
		path = "/api/v1/urls/" + url.PathEscape(shortCode)
	case group != "" && shortCode == "":
		method = http.MethodPost
		path = "/api/v1/urls/groups/" + url.PathEscape(group) + "/shorten"
	default:
		method = http.MethodPost
		path = "/api/v1/urls/groups/" + url.PathEscape(group) + "/shorten/" + url.PathEscape(shortCode)
	}

	var out dtos.UrlResponse
	err := c.doJSON(ctx, authUser, method, path, dtos.CreateUrlRequest{LongUrl: longURL}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// GetURLInfo fetches the destination URL and hit count for a short URL.
func (c *Client) GetURLInfo(ctx context.Context, group, shortCode string) (*dtos.UrlInfoResponse, error) {
	path := "/api/v1/urls/" + url.PathEscape(shortCode)
	if group != "" {
		path = "/api/v1/urls/groups/" + url.PathEscape(group) + "/" + url.PathEscape(shortCode)
	}
	var out dtos.UrlInfoResponse
	if err := c.doJSON(ctx, authNone, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateURL changes the destination long URL of an existing short URL.
func (c *Client) UpdateURL(ctx context.Context, group, shortCode, longURL string) (*dtos.UrlResponse, error) {
	path := "/api/v1/urls/" + url.PathEscape(shortCode)
	if group != "" {
		path = "/api/v1/urls/groups/" + url.PathEscape(group) + "/" + url.PathEscape(shortCode)
	}
	var out dtos.UrlResponse
	err := c.doJSON(ctx, authUser, http.MethodPatch, path, dtos.UpdateUrlRequest{LongUrl: longURL}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ListGroups returns all URL groups owned by the authenticated user.
func (c *Client) ListGroups(ctx context.Context) ([]dtos.UrlGroupResponse, error) {
	var out []dtos.UrlGroupResponse
	if err := c.doJSON(ctx, authUser, http.MethodGet, "/api/v1/urls/groups", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateGroup creates a new URL group. creatorID is optional when using a user JWT and required with an admin key.
func (c *Client) CreateGroup(ctx context.Context, shortPath string, creatorID uint64) (*dtos.UrlGroupResponse, error) {
	auth := authUser
	if creatorID != 0 || NormalizeBearerToken(c.Token) == "" {
		if strings.TrimSpace(c.APIKey) != "" {
			auth = authAdmin
		}
	}
	var out dtos.UrlGroupResponse
	err := c.doJSON(ctx, auth, http.MethodPost, "/api/v1/urls/groups", dtos.CreateUrlGroupRequest{
		ShortPath: shortPath,
		CreatorID: creatorID,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// GetStats returns redirect counts per short URL for the authenticated user.
func (c *Client) GetStats(ctx context.Context) ([]dtos.EventRedirectCountView, error) {
	if NormalizeBearerToken(c.Token) == "" {
		return nil, &APIError{
			StatusCode: http.StatusUnauthorized,
			Message:    "authentication token is required for stats",
		}
	}
	var out []dtos.EventRedirectCountView
	if err := c.doJSON(ctx, authUser, http.MethodGet, "/api/v1/stats", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetPlans returns available subscription billing plans and tier limits.
func (c *Client) GetPlans(ctx context.Context) (*dtos.PlansResponse, error) {
	var out dtos.PlansResponse
	if err := c.doJSON(ctx, authNone, http.MethodGet, "/api/v1/billing/plans", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateCheckoutSession starts a Stripe Checkout Session for the given price key.
func (c *Client) CreateCheckoutSession(ctx context.Context, priceKey string) (*dtos.CheckoutSessionResponse, error) {
	var out dtos.CheckoutSessionResponse
	err := c.doJSON(ctx, authUser, http.MethodPost, "/api/v1/billing/checkout-session", dtos.CreateCheckoutSessionRequest{
		PriceKey: priceKey,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// CreatePortalSession creates a Stripe Billing Portal session for managing an existing billing account.
func (c *Client) CreatePortalSession(ctx context.Context) (*dtos.PortalSessionResponse, error) {
	var out dtos.PortalSessionResponse
	if err := c.doJSON(ctx, authUser, http.MethodPost, "/api/v1/billing/portal-session", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

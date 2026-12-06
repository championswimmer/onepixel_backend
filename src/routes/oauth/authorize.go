package oauth

import (
	"bytes"
	_ "embed"
	"html/template"
	"net/url"
	"slices"
	"strings"

	"github.com/gofiber/fiber/v2"
	"onepixel_backend/src/config"
	"onepixel_backend/src/security"
	"onepixel_backend/src/utils/applogger"
)

//go:embed authorize.html
var authorizeTemplateSource string

var authorizeTemplate = template.Must(template.New("authorize").Parse(authorizeTemplateSource))

// authParams are the validated parameters of an authorization request
type authParams struct {
	Client        *security.OAuthClient
	RedirectURI   string
	State         string
	CodeChallenge string
	Resource      string
}

// authError is a failed authorization request. When Redirect is false the
// client_id or redirect_uri cannot be trusted, so the error is shown to the
// user and never redirected.
type authError struct {
	Redirect    bool
	Code        string
	Description string
}

// authPage is the data for authorize.html
type authPage struct {
	Fatal        string // set: render only this error
	ClientName   string
	RedirectHost string
	Fields       map[string]string // hidden fields carrying the request
	Email        string
	Error        string
}

// normalizeResource lowercases scheme/host and drops a trailing slash so
// resource indicators can be compared.
func normalizeResource(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	u.Fragment = ""
	return u.String()
}

// resourceMatches reports whether resource is empty (defaults to the MCP
// resource) or identifies the MCP resource
func resourceMatches(resource string) bool {
	return resource == "" || normalizeResource(resource) == normalizeResource(config.McpResourceUrl)
}

// validateAuthRequest validates an authorization request; get reads a parameter
func validateAuthRequest(get func(string) string) (*authParams, *authError) {
	client, err := security.ParseOAuthClientID(get("client_id"))
	if err != nil {
		return nil, &authError{Description: "Unknown or invalid client."}
	}
	redirectURI := get("redirect_uri")
	if !slices.Contains(client.RedirectURIs, redirectURI) {
		return nil, &authError{Description: "The redirect URI does not match this application's registration."}
	}
	state := get("state")
	if get("response_type") != "code" {
		return nil, &authError{Redirect: true, Code: "unsupported_response_type", Description: "response_type must be code"}
	}
	challenge := get("code_challenge")
	if challenge == "" || get("code_challenge_method") != "S256" || !security.IsValidPKCEChallenge(challenge) {
		return nil, &authError{Redirect: true, Code: "invalid_request", Description: "PKCE with code_challenge_method S256 is required"}
	}
	if !resourceMatches(get("resource")) {
		return nil, &authError{Redirect: true, Code: "invalid_target", Description: "unknown resource"}
	}
	return &authParams{
		Client:        client,
		RedirectURI:   redirectURI,
		State:         state,
		CodeChallenge: challenge,
		Resource:      config.McpResourceUrl,
	}, nil
}

// redirectWith redirects to the client's redirect URI with extra query params,
// preserving any query the URI already has
func redirectWith(c *fiber.Ctx, redirectURI string, params map[string]string) error {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("invalid redirect URI")
	}
	q := u.Query()
	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	setPageHeaders(c)
	return c.Redirect(u.String(), fiber.StatusFound)
}

// handleAuthError renders the error page or redirects the error to the client
func handleAuthError(c *fiber.Ctx, aerr *authError, redirectURI, state string) error {
	if !aerr.Redirect {
		return renderPage(c, fiber.StatusBadRequest, authPage{Fatal: aerr.Description})
	}
	return redirectWith(c, redirectURI, map[string]string{
		"error":             aerr.Code,
		"error_description": aerr.Description,
		"state":             state,
	})
}

// setPageHeaders sets the headers of every response of the authorize page.
// The global CSP of the admin app is replaced: no framing, inline styles only.
func setPageHeaders(c *fiber.Ctx) {
	c.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	c.Set("X-Frame-Options", "DENY")
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")
	c.Set("Referrer-Policy", "no-referrer")
	c.Set("X-Content-Type-Options", "nosniff")
}

func renderPage(c *fiber.Ctx, status int, page authPage) error {
	var buf bytes.Buffer
	if err := authorizeTemplate.Execute(&buf, page); err != nil {
		applogger.Error("oauth: rendering authorize page", "error", err)
		return c.SendStatus(fiber.StatusInternalServerError)
	}
	setPageHeaders(c)
	c.Set("Content-Type", fiber.MIMETextHTMLCharsetUTF8)
	return c.Status(status).Send(buf.Bytes())
}

func consentPage(p *authParams, email, errMsg string) authPage {
	redirectHost := p.RedirectURI
	if u, err := url.Parse(p.RedirectURI); err == nil {
		redirectHost = u.Scheme + "://" + u.Host
	}
	return authPage{
		ClientName:   p.Client.Name,
		RedirectHost: redirectHost,
		Fields: map[string]string{
			"client_id":             p.Client.ID,
			"redirect_uri":          p.RedirectURI,
			"state":                 p.State,
			"code_challenge":        p.CodeChallenge,
			"code_challenge_method": "S256",
			"response_type":         "code",
			"resource":              p.Resource,
		},
		Email: email,
		Error: errMsg,
	}
}

// authorizePage validates the request and renders the sign-in and consent page
func authorizePage(c *fiber.Ctx) error {
	get := func(key string) string { return c.Query(key) }
	params, aerr := validateAuthRequest(get)
	if aerr != nil {
		return handleAuthError(c, aerr, get("redirect_uri"), get("state"))
	}
	return renderPage(c, fiber.StatusOK, consentPage(params, "", ""))
}

// authorizeSubmit checks the user's credentials and redirects back to the
// client with an authorization code
func authorizeSubmit(c *fiber.Ctx) error {
	get := func(key string) string { return postValue(c, key) }
	params, aerr := validateAuthRequest(get)
	if aerr != nil {
		return handleAuthError(c, aerr, get("redirect_uri"), get("state"))
	}

	email := strings.TrimSpace(get("email"))
	password := get("password")
	if email == "" || password == "" {
		return renderPage(c, fiber.StatusUnauthorized, consentPage(params, email, "Incorrect email or password."))
	}
	user, err := usersController.VerifyEmailAndPassword(email, password)
	if err != nil {
		// deliberately generic: do not reveal whether the account exists
		return renderPage(c, fiber.StatusUnauthorized, consentPage(params, email, "Incorrect email or password."))
	}

	code, err := security.CreateAuthCode(user.ID, params.Client.ID, params.RedirectURI, params.CodeChallenge, params.Resource)
	if err != nil {
		applogger.Error("oauth: creating auth code", "error", err)
		return handleAuthError(c, &authError{Redirect: true, Code: "server_error", Description: "could not issue authorization code"}, params.RedirectURI, params.State)
	}
	return redirectWith(c, params.RedirectURI, map[string]string{"code": code, "state": params.State})
}

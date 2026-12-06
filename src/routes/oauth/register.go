package oauth

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"onepixel_backend/src/security"
)

const (
	maxRedirectURIs      = 10
	maxRedirectURILength = 512
	// the client id embeds the redirect URIs and travels in the authorize URL,
	// which must fit the server's 4KB request line/header buffer
	maxRedirectURIsTotalBytes = 1024
	maxClientNameLength       = 100
	maxRegisterBodySize       = 16 * 1024
)

var customSchemeRe = regexp.MustCompile(`^[a-z][a-z0-9+.\-]*$`)

// schemes that are never acceptable as redirect URIs
var forbiddenSchemes = []string{"javascript", "data", "file", "vbscript", "blob", "about", "ftp", "ws", "wss"}

type registerRequest struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// oauthError sends an RFC 6749 / 7591 style JSON error
func oauthError(c *fiber.Ctx, status int, code, description string) error {
	return c.Status(status).JSON(fiber.Map{"error": code, "error_description": description})
}

// validateRedirectURI accepts https, loopback http and private-use schemes,
// and rejects fragments and dangerous schemes.
func validateRedirectURI(raw string) bool {
	if raw == "" || len(raw) > maxRedirectURILength || strings.Contains(raw, "#") {
		return false
	}
	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Scheme != strings.ToLower(u.Scheme) || u.Fragment != "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return u.Hostname() != "" && u.User == nil
	case "http":
		return u.User == nil && slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, u.Hostname())
	}
	return customSchemeRe.MatchString(u.Scheme) && !slices.Contains(forbiddenSchemes, u.Scheme)
}

// sanitizeClientName trims, drops control characters and caps the length
func sanitizeClientName(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if utf8.RuneCountInString(name) > maxClientNameLength {
		name = string([]rune(name)[:maxClientNameLength])
	}
	if name == "" {
		return "Unnamed application"
	}
	return name
}

// registerClient implements RFC 7591 dynamic client registration for public clients
func registerClient(c *fiber.Ctx) error {
	if len(c.Body()) > maxRegisterBodySize {
		return oauthError(c, fiber.StatusBadRequest, "invalid_client_metadata", "request body too large")
	}
	var req registerRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return oauthError(c, fiber.StatusBadRequest, "invalid_client_metadata", "request body must be valid JSON")
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > maxRedirectURIs {
		return oauthError(c, fiber.StatusBadRequest, "invalid_redirect_uri", "between 1 and 10 redirect_uris are required")
	}
	totalBytes := 0
	for _, uri := range req.RedirectURIs {
		totalBytes += len(uri)
		if totalBytes > maxRedirectURIsTotalBytes {
			return oauthError(c, fiber.StatusBadRequest, "invalid_redirect_uri", "redirect_uris are too long in total")
		}
		if !validateRedirectURI(uri) {
			return oauthError(c, fiber.StatusBadRequest, "invalid_redirect_uri", "unsupported redirect_uri: "+truncate(uri, 64))
		}
	}
	if req.TokenEndpointAuthMethod != "" && req.TokenEndpointAuthMethod != "none" {
		return oauthError(c, fiber.StatusBadRequest, "invalid_client_metadata", "only public clients (token_endpoint_auth_method none) are supported")
	}
	for _, g := range req.GrantTypes {
		if g != "authorization_code" && g != "refresh_token" {
			return oauthError(c, fiber.StatusBadRequest, "invalid_client_metadata", "unsupported grant_type: "+truncate(g, 64))
		}
	}
	for _, r := range req.ResponseTypes {
		if r != "code" {
			return oauthError(c, fiber.StatusBadRequest, "invalid_client_metadata", "unsupported response_type: "+truncate(r, 64))
		}
	}

	name := sanitizeClientName(req.ClientName)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"client_id":                  security.CreateOAuthClientID(name, req.RedirectURIs),
		"client_id_issued_at":        time.Now().Unix(),
		"client_name":                name,
		"redirect_uris":              req.RedirectURIs,
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "..."
}

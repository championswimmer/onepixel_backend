package oauth

import (
	"github.com/gofiber/fiber/v2"
	"onepixel_backend/src/config"
)

func setMetadataHeaders(c *fiber.Ctx) {
	c.Set("Access-Control-Allow-Origin", "*")
	c.Set("Cache-Control", "public, max-age=3600")
}

// metadataPreflight answers CORS preflights for the well-known documents
func metadataPreflight(c *fiber.Ctx) error {
	c.Set("Access-Control-Allow-Origin", "*")
	c.Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	c.Set("Access-Control-Allow-Headers", "*")
	return c.SendStatus(fiber.StatusNoContent)
}

// protectedResourceMetadata serves RFC 9728 protected resource metadata
func protectedResourceMetadata(c *fiber.Ctx) error {
	setMetadataHeaders(c)
	return c.JSON(fiber.Map{
		"resource":                 config.McpResourceUrl,
		"authorization_servers":    []string{config.AdminBaseUrl},
		"bearer_methods_supported": []string{"header"},
	})
}

// authorizationServerMetadata serves RFC 8414 authorization server metadata
func authorizationServerMetadata(c *fiber.Ctx) error {
	setMetadataHeaders(c)
	return c.JSON(fiber.Map{
		"issuer":                                config.AdminBaseUrl,
		"authorization_endpoint":                config.AdminBaseUrl + "/oauth/authorize",
		"token_endpoint":                        config.AdminBaseUrl + "/oauth/token",
		"registration_endpoint":                 config.AdminBaseUrl + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
	})
}

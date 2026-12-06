// Package oauth implements the OAuth 2.1 authorization server that protects
// the MCP endpoint (RFC 8414 metadata, RFC 7591 dynamic client registration,
// authorization code + PKCE). It is stateless; see security/oauth.go.
package oauth

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"onepixel_backend/src/config"
	"onepixel_backend/src/controllers"
)

var usersController *controllers.UsersController

// OAuthRoute defines the routes for /oauth
func OAuthRoute() func(router fiber.Router) {
	usersController = controllers.CreateUsersController()

	return func(router fiber.Router) {
		router.Post("/register", rateLimit(10), registerClient)
		router.Get("/authorize", authorizePage)
		router.Post("/authorize", rateLimit(10), authorizeSubmit)
		router.Post("/token", rateLimit(60), issueToken)
	}
}

// WellKnownRoute defines the routes for /.well-known
func WellKnownRoute() func(router fiber.Router) {
	return func(router fiber.Router) {
		router.Get("/oauth-protected-resource", protectedResourceMetadata)
		router.Get("/oauth-protected-resource/mcp", protectedResourceMetadata)
		router.Get("/oauth-authorization-server", authorizationServerMetadata)
		router.Options("/*", metadataPreflight)
	}
}

// rateLimit limits requests per client IP per minute (disabled in tests)
func rateLimit(max int) fiber.Handler {
	if config.Env == "test" {
		return func(c *fiber.Ctx) error { return c.Next() }
	}
	return limiter.New(limiter.Config{
		Max:          max,
		Expiration:   1 * time.Minute,
		KeyGenerator: clientIP,
	})
}

// clientIP is the first X-Forwarded-For hop (behind a proxy c.IP() is the
// proxy itself), falling back to the connection's IP.
func clientIP(c *fiber.Ctx) string {
	if first := strings.TrimSpace(strings.Split(c.Get("X-Forwarded-For"), ",")[0]); first != "" {
		return first
	}
	return c.IP()
}

// postValue reads a field from an application/x-www-form-urlencoded body only
// (never the query string)
func postValue(c *fiber.Ctx, key string) string {
	return string(c.Request().PostArgs().Peek(key))
}

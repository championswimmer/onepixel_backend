package server

import (
	"fmt"
	"onepixel_backend/src/config"
	"onepixel_backend/src/controllers"
	"onepixel_backend/src/docs"
	_ "onepixel_backend/src/docs"
	"onepixel_backend/src/routes/api"
	"onepixel_backend/src/routes/mcp"
	"onepixel_backend/src/routes/oauth"
	"onepixel_backend/src/routes/redirect"
	"onepixel_backend/src/utils/applogger"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/swagger"
)

// CreateAdminApp creates the fiber app
//
//	@title		onepixel API
//	@version	0.1
//	@description.markdown
//	@termsOfService				https://github.com/championswimmer/onepixel_backend
//	@contact.name				Arnav Gupta
//	@contact.email				dev@championswimmer.in
//	@license.name				MIT
//	@license.url				https://opensource.org/licenses/MIT
//	@host						onepixel.link
//	@BasePath					/api/v1
//	@schemes					http https
//
//	@tag.name					users
//	@tag.description			Operations about users
//	@tag.name					urls
//	@tag.description			Operations about urls
//	@tag.name					billing
//	@tag.description			Billing and Stripe subscription operations
//
//	@securityDefinitions.apiKey	BearerToken
//	@in							header
//	@name						Authorization
//	@securityDefinitions.apiKey	APIKeyAuth
//	@in							header
//	@name						X-API-Key
func CreateAdminApp() *fiber.App {
	app := fiber.New()
	app.Use(otelMiddleware())

	cspHeader := strings.Join([]string{
		"default-src 'self'",
		"script-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net https://www.googletagmanager.com https://us-assets.i.posthog.com https://*.posthog.com https://*.stripe.com https://*.link.com",
		"style-src 'self' 'unsafe-inline' https://cdn.jsdelivr.net https://*.stripe.com",
		"font-src 'self' data: https://cdn.jsdelivr.net",
		"img-src 'self' data: https://*.stripe.com https://*.link.com",
		"connect-src 'self' https://www.googletagmanager.com https://www.google-analytics.com https://us.i.posthog.com https://*.posthog.com https://*.stripe.com https://*.link.com",
		"frame-src 'self' https://*.stripe.com https://*.link.com",
	}, "; ")

	app.Use(func(c *fiber.Ctx) error {
		c.Set("Content-Security-Policy", cspHeader)
		return c.Next()
	})

	apiV1 := app.Group("/api/v1")

	apiV1.Route("/users", api.UsersRoute())
	apiV1.Route("/urls", api.UrlsRoute())
	apiV1.Route("/stats", api.StatsRoute())
	apiV1.Route("/billing", api.BillingRoute())

	app.Route("/oauth", oauth.OAuthRoute())
	app.Route("/.well-known", oauth.WellKnownRoute())
	app.All("/mcp", mcp.McpRoute())

	if config.Env == "production" {
		docs.SwaggerInfo.Host = config.AdminHost
	} else {
		docs.SwaggerInfo.Host = fmt.Sprintf("%s:%s", config.AdminHost, config.Port)
	}

	app.Get("/docs/*", swagger.HandlerDefault)
	app.Static("/", "./public_html", fiber.Static{
		Compress:      true,
		MaxAge:        60 * 60, // 1 hour
		CacheDuration: time.Hour * 1,
	})
	return app
}

func CreateMainApp() *fiber.App {
	app := fiber.New()
	app.Use(otelMiddleware())
	eventsController := controllers.CreateEventsController()

	app.Route("/", redirect.RedirectRoute())
	app.Get("/", func(c *fiber.Ctx) error {
		RedirUrlBase := c.Protocol() + "://" + config.AdminHost
		if config.Env == "local" {
			RedirUrlBase += ":" + config.Port
		}
		applogger.Debug("redirect: root: " + c.OriginalURL())
		eventsController.LogRedirectAsync(&controllers.EventRedirectData{
			UrlGroupID: 0,
			ShortURL:   "/",
			CreatorID:  0,
			// copied: c.Get aliases fasthttp's reusable request buffer, and the event is logged
			// asynchronously, after this handler has returned
			IPAddress: strings.Clone(strings.Split(c.Get("X-Forwarded-For"), ",")[0]),
			UserAgent: strings.Clone(c.Get("User-Agent")),
			Referer:   strings.Clone(c.Get("Referer")),
		})
		return redirect.Redirect(c, RedirUrlBase)
	})

	return app
}

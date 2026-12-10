package redirect

import (
	"errors"
	"github.com/gofiber/fiber/v2"
	"github.com/samber/lo"
	"onepixel_backend/src/controllers"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/server/validators"
	"onepixel_backend/src/utils"
	"onepixel_backend/src/utils/applogger"
	"strings"
)

var urlsController *controllers.UrlsController
var eventsController *controllers.EventsController

func RedirectRoute() func(router fiber.Router) {
	urlsController = controllers.CreateUrlsController()
	eventsController = controllers.CreateEventsController()

	return func(router fiber.Router) {
		router.Get("/:group/:shortcode", redirectGroupedShortCode)
		router.Get("/:shortcode", redirectShortCode)
	}

}

func redirectShortCode(ctx *fiber.Ctx) error {
	shortcode := ctx.Params("shortcode")
	applogger.Debug("redirect: shortcode: " + ctx.OriginalURL())
	validErr := validators.ValidateRedirectShortCodeRequest(shortcode)
	if validErr != nil {
		return validators.SendValidationError(ctx, validErr)
	}

	url, urlErr := urlsController.GetUrlWithShortCode(shortcode)
	if urlErr != nil {
		return sendRedirectError(ctx, urlErr)
	}

	return redirectToDestination(ctx, url, url.ShortURL)
}

func redirectGroupedShortCode(ctx *fiber.Ctx) error {
	group := ctx.Params("group")
	validErr := validators.ValidateRedirectGroupRequest(group)
	if validErr != nil {
		return validators.SendValidationError(ctx, validErr)
	}

	shortcode := ctx.Params("shortcode")
	validErr = validators.ValidateRedirectShortCodeRequest(shortcode)
	if validErr != nil {
		return validators.SendValidationError(ctx, validErr)
	}

	// a group's ID is its name decoded from radix64 (the name is validated above),
	// so the URL is found with a single query, without fetching the group first
	groupID := lo.Must(utils.Radix64Decode(group))
	url, urlErr := urlsController.GetUrlWithShortCodeInGroup(shortcode, groupID)
	if urlErr != nil {
		return sendRedirectError(ctx, urlErr)
	}

	return redirectToDestination(ctx, url, group+"/"+url.ShortURL)
}

func redirectToDestination(ctx *fiber.Ctx, url *models.Url, canonicalShortURL string) error {
	eventsController.LogRedirectAsync(&controllers.EventRedirectData{
		ShortUrlID: url.ID,
		UrlGroupID: url.UrlGroupID,
		ShortURL:   canonicalShortURL,
		CreatorID:  url.CreatorID,
		// copied: ctx.Get aliases fasthttp's reusable request buffer, and the event is logged
		// asynchronously, after this handler has returned
		IPAddress: strings.Clone(strings.Split(ctx.Get("X-Forwarded-For"), ",")[0]),
		UserAgent: strings.Clone(ctx.Get("User-Agent")),
		Referer:   strings.Clone(ctx.Get("Referer")),
	})

	controllers.RecordHit(url)

	return Redirect(ctx, url.LongURL)
}

// Redirect sends the one and only kind of redirect onepixel makes: 302 Found, marked uncacheable.
//
// It is deliberately never a 301: browsers and CDNs cache permanent redirects, so repeat visitors would
// skip our server (their clicks would go uncounted in the analytics) and an edited destination would
// not reach anyone who had visited before. Every short-link redirect, including the site root, goes
// through here so that it stays that way.
func Redirect(ctx *fiber.Ctx, location string) error {
	ctx.Set(fiber.HeaderCacheControl, "no-store")
	return ctx.Redirect(location, fiber.StatusFound)
}

func sendRedirectError(ctx *fiber.Ctx, err error) error {
	var e *controllers.UrlError
	if errors.As(err, &e) {
		status, message := e.ErrorDetails()
		return ctx.Status(status).JSON(dtos.CreateErrorResponse(status, message))
	}

	return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, err.Error()))
}

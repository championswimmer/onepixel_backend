package api

import (
	"onepixel_backend/src/config"
	"onepixel_backend/src/controllers"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/security"
	"onepixel_backend/src/server/parsers"
	"onepixel_backend/src/server/validators"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

var urlsController *controllers.UrlsController

// UrlsRoute
func UrlsRoute() func(router fiber.Router) {
	// initialize UrlsController
	urlsController = controllers.CreateUrlsController()

	return func(router fiber.Router) {
		router.Get("/", security.OptionalJwtAuthMiddleware, security.OptionalAdminApiKeyAuthMiddleware, getAllUrls)
		router.Get("/groups", security.MandatoryJwtAuthMiddleware, getUrlGroups)
		router.Post("/groups", security.OptionalJwtAuthMiddleware, security.OptionalAdminApiKeyAuthMiddleware, createUrlGroup)
		router.Post("/groups/:group/shorten", security.MandatoryJwtAuthMiddleware, createGroupedRandomUrl)
		router.Post("/groups/:group/shorten/:shortcode", security.MandatoryJwtAuthMiddleware, createGroupedSpecificUrl)
		router.Get("/groups/:group/:shortcode", getGroupedUrlInfo)
		// the grouped route is registered before the single-segment one, like the GET routes
		router.Patch("/groups/:group/:shortcode", security.MandatoryJwtAuthMiddleware, updateGroupedUrl)
		router.Post("/", security.MandatoryJwtAuthMiddleware, createRandomUrl)
		router.Put("/:shortcode", security.MandatoryJwtAuthMiddleware, createSpecificUrl)
		router.Patch("/:shortcode", security.MandatoryJwtAuthMiddleware, updateUrl)
		router.Get("/:shortcode", getUrlInfo)
	}
}

// getAllUrls
//
//	@Summary		Get all urls
//	@Description	Get all urls
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Success		200	{array}		dtos.UrlResponse
//	@Failure		500	{object}	dtos.ErrorResponse	"something went wrong"
//	@Router			/urls [get]
//	@Security		BearerToken
func getAllUrls(ctx *fiber.Ctx) error {
	userObj := ctx.Locals(config.LOCALS_USER)
	admin := ctx.Locals(config.LOCALS_ADMIN)
	if userObj == nil && admin == nil {
		return ctx.Status(fiber.StatusUnauthorized).JSON(dtos.CreateErrorResponse(fiber.StatusUnauthorized, "unauthorised: neither admin key nor auth header provided"))
	}

	var urls []models.Url
	if admin != nil && admin.(bool) {
		u := ctx.Query("userid")
		var (
			userID *uint64
			err    error
		)
		if u != "" {
			uID, err := strconv.ParseUint(u, 10, 64)
			if err != nil {
				return ctx.Status(fiber.StatusNotFound).JSON(dtos.CreateErrorResponse(fiber.StatusNotFound, "invalid user id"))
			}
			userID = &uID
		}

		urls, err = urlsController.GetUrls(userID)
		if err != nil {
			return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
		}
	}

	// for user who is not admin
	if userObj != nil && admin == nil {
		var err error
		user := *userObj.(*models.User)
		urls, err = urlsController.GetUrls(&user.ID)
		if err != nil {
			return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
		}
	}

	urlResponses := make([]dtos.UrlResponse, 0)
	for _, url := range urls {
		urlResponses = append(urlResponses, dtos.CreateUrlResponse(&url))
	}

	return ctx.Status(fiber.StatusOK).JSON(urlResponses)
}

// getUrlGroups
//
//	@Summary		Get URL groups for the current user
//	@Description	Get all URL groups created by the authenticated user
//	@ID				get-url-groups
//	@Tags			urls
//	@Produce		json
//	@Success		200	{array}		dtos.UrlGroupResponse
//	@Failure		500	{object}	dtos.ErrorResponse	"something went wrong"
//	@Router			/urls/groups [get]
//	@Security		BearerToken
func getUrlGroups(ctx *fiber.Ctx) error {
	user := ctx.Locals(config.LOCALS_USER).(*models.User)

	groups, err := urlsController.GetUrlGroupsByCreator(user.ID)
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
	}

	groupResponses := make([]dtos.UrlGroupResponse, 0)
	for _, group := range groups {
		groupResponses = append(groupResponses, dtos.CreateUrlGroupResponse(&group))
	}

	return ctx.Status(fiber.StatusOK).JSON(groupResponses)
}

// createRandomUrl
//
//	@Summary		Create random short url
//	@Description	Create random short url
//	@ID				create-random-url
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			url	body		dtos.CreateUrlRequest	true	"Url"
//	@Success		201	{object}	dtos.UrlResponse
//	@Failure		400	{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		402	{object}	dtos.ErrorResponse	"Account is read-only or trial link limit reached"
//	@Failure		422	{object}	dtos.ErrorResponse	"long_url is required to create url"
//	@Failure		429	{object}	dtos.ErrorResponse	"Tier link rate limit reached"
//	@Router			/urls [post]
//	@Security		BearerToken
func createRandomUrl(ctx *fiber.Ctx) error {
	return createUrl(ctx, "", "")
}

// createSpecificUrl
//
//	@Summary		Create specific short url
//	@Description	Create specific short url
//	@ID				create-specific-url
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			shortcode	path		string					true	"Shortcode"
//	@Param			url			body		dtos.CreateUrlRequest	true	"Url"
//	@Success		201			{object}	dtos.UrlResponse
//	@Failure		400			{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		402			{object}	dtos.ErrorResponse	"Account is read-only or trial link limit reached"
//	@Failure		422			{object}	dtos.ErrorResponse	"long_url is required to create url"
//	@Failure		409			{object}	dtos.ErrorResponse	"Shortcode already exists"
//	@Failure		403			{object}	dtos.ErrorResponse	"Shortcode is not allowed"
//	@Failure		429			{object}	dtos.ErrorResponse	"Tier link rate limit reached"
//	@Router			/urls/{shortcode} [put]
//	@Security		BearerToken
func createSpecificUrl(ctx *fiber.Ctx) error {
	return createUrl(ctx, "", ctx.Params("shortcode"))
}

// createUrlGroup
//
//	@Summary		Create URL group
//	@Description	Create a URL group. The authenticated user becomes the owner of the group, and only the owner can add URLs to it.
//	@Description	An admin (X-API-Key) may instead create a group on behalf of any user by passing `creator_id`.
//	@ID				create-url-group
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			urlGroup	body		dtos.CreateUrlGroupRequest	true	"URL group"
//	@Success		201			{object}	dtos.UrlGroupResponse
//	@Failure		400			{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		401			{object}	dtos.ErrorResponse	"Neither a valid JWT nor admin key provided"
//	@Failure		402			{object}	dtos.ErrorResponse	"Account is read-only, tier lacks groups, or group limit reached"
//	@Failure		403			{object}	dtos.ErrorResponse	"creator_id does not match the authenticated user"
//	@Failure		409			{object}	dtos.ErrorResponse	"URL group already exists"
//	@Failure		422			{object}	dtos.ErrorResponse	"invalid group"
//	@Router			/urls/groups [post]
//	@Security		BearerToken
//	@Security		APIKeyAuth
func createUrlGroup(ctx *fiber.Ctx) error {
	userObj := ctx.Locals(config.LOCALS_USER)
	isAdmin, _ := ctx.Locals(config.LOCALS_ADMIN).(bool)
	if userObj == nil && !isAdmin {
		return ctx.Status(fiber.StatusUnauthorized).JSON(dtos.CreateErrorResponse(fiber.StatusUnauthorized, "unauthorised: neither admin key nor auth header provided"))
	}

	cur, parseErr := parsers.ParseBody[dtos.CreateUrlGroupRequest](ctx)
	if parseErr != nil {
		return parsers.SendParsingError(ctx, parseErr)
	}

	validErr := validators.ValidateCreateUrlGroupRequest(cur.ShortPath)
	if validErr != nil {
		return validators.SendValidationError(ctx, validErr)
	}

	// the creator of the group becomes its owner
	ownerID := cur.CreatorID
	if user, ok := userObj.(*models.User); ok {
		if ownerID == 0 {
			ownerID = user.ID
		} else if ownerID != user.ID && !isAdmin {
			return ctx.Status(fiber.StatusForbidden).JSON(dtos.CreateErrorResponse(fiber.StatusForbidden, "creator_id does not match the authenticated user"))
		}
	}
	if ownerID == 0 {
		// admin key without a user to default to
		return validators.SendValidationError(ctx, validators.ValidateCreateUrlGroupDtoRequest(cur))
	}

	urlGroup, createErr := urlsController.CreateUrlGroup(cur.ShortPath, ownerID)
	if createErr != nil {
		return sendUrlControllerError(ctx, createErr)
	}

	return ctx.Status(fiber.StatusCreated).JSON(dtos.CreateUrlGroupResponse(urlGroup))
}

// createGroupedSpecificUrl
//
//	@Summary		Create grouped short URL with specific shortcode
//	@Description	Create a grouped short URL for a URL group owned by the authenticated user
//	@ID				create-grouped-specific-url
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			group		path		string					true	"URL group"
//	@Param			shortcode	path		string					true	"Shortcode"
//	@Param			url			body		dtos.CreateUrlRequest	true	"Url"
//	@Success		201			{object}	dtos.UrlResponse
//	@Failure		400			{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		402			{object}	dtos.ErrorResponse	"Account is read-only, tier lacks groups, or trial link limit reached"
//	@Failure		403			{object}	dtos.ErrorResponse	"URL group does not belong to the user"
//	@Failure		404			{object}	dtos.ErrorResponse	"URL group not found"
//	@Failure		409			{object}	dtos.ErrorResponse	"URL already exists"
//	@Failure		422			{object}	dtos.ErrorResponse	"invalid shortcode"
//	@Failure		429			{object}	dtos.ErrorResponse	"Tier link rate limit reached"
//	@Router			/urls/groups/{group}/shorten/{shortcode} [post]
//	@Security		BearerToken
func createGroupedSpecificUrl(ctx *fiber.Ctx) error {
	return createUrl(ctx, ctx.Params("group"), ctx.Params("shortcode"))
}

// createGroupedRandomUrl
//
//	@Summary		Create grouped short URL with random shortcode
//	@Description	Create a grouped short URL for a URL group owned by the authenticated user
//	@ID				create-grouped-random-url
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			group	path		string					true	"URL group"
//	@Param			url		body		dtos.CreateUrlRequest	true	"Url"
//	@Success		201		{object}	dtos.UrlResponse
//	@Failure		400		{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		402		{object}	dtos.ErrorResponse	"Account is read-only, tier lacks groups, or trial link limit reached"
//	@Failure		403		{object}	dtos.ErrorResponse	"URL group does not belong to the user"
//	@Failure		404		{object}	dtos.ErrorResponse	"URL group not found"
//	@Failure		422		{object}	dtos.ErrorResponse	"invalid group"
//	@Failure		429		{object}	dtos.ErrorResponse	"Tier link rate limit reached"
//	@Router			/urls/groups/{group}/shorten [post]
//	@Security		BearerToken
func createGroupedRandomUrl(ctx *fiber.Ctx) error {
	return createUrl(ctx, ctx.Params("group"), "")
}

// getGroupedUrlInfo
//
//	@Summary		Get grouped URL info
//	@Description	Get URL info for a URL in a specific group
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			group		path		string	true	"URL group"
//	@Param			shortcode	path		string	true	"Shortcode"
//	@Success		200			{object}	dtos.UrlInfoResponse
//	@Failure		404			{object}	dtos.ErrorResponse	"URL or group not found"
//	@Router			/urls/groups/{group}/{shortcode} [get]
func getGroupedUrlInfo(ctx *fiber.Ctx) error {
	group := ctx.Params("group")
	shortcode := ctx.Params("shortcode")

	urlGroup, groupErr := urlsController.GetUrlGroupByShortPath(group)
	if groupErr != nil {
		return sendUrlControllerError(ctx, groupErr)
	}

	longUrl, hitCount, err := urlsController.GetUrlInfoInGroup(shortcode, urlGroup.ID)
	if err != nil {
		return sendUrlControllerError(ctx, err)
	}

	return ctx.Status(fiber.StatusOK).JSON(dtos.CreateUrlInfoResponse(longUrl, hitCount))
}

// getUrlInfo
//
//	@Summary		Get URL info
//	@Description	Get URL info
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			shortcode	path		string	true	"Shortcode"
//	@Success		200			{object}	dtos.UrlInfoResponse
//	@Failure		404			{object}	dtos.ErrorResponse	"URL not found"
//	@Router			/urls/{shortcode} [get]
func getUrlInfo(ctx *fiber.Ctx) error {
	shortcode := ctx.Params("shortcode")
	validErr := validators.ValidateCreateShortCodeRequest(shortcode)
	if validErr != nil {
		return validators.SendValidationError(ctx, validErr)
	}

	longUrl, hitCount, err := urlsController.GetUrlInfo(shortcode)
	if err != nil {
		return sendUrlControllerError(ctx, err)
	}

	return ctx.Status(fiber.StatusOK).JSON(dtos.CreateUrlInfoResponse(longUrl, hitCount))
}

// createUrl is shared by the four create routes: an empty group means the default group and an
// empty shortcode means a random one.
func createUrl(ctx *fiber.Ctx, group string, shortcode string) error {
	user := ctx.Locals(config.LOCALS_USER).(*models.User)

	cur, parseErr := parsers.ParseBody[dtos.CreateUrlRequest](ctx)
	if parseErr != nil {
		return parsers.SendParsingError(ctx, parseErr)
	}

	params := controllers.CreateUrlParams{LongURL: cur.LongUrl, ShortCode: shortcode, Group: group}
	validErr := validators.ValidateCreateUrlParams(params)
	if validErr != nil {
		return validators.SendValidationError(ctx, validErr)
	}

	createdUrl, createErr := urlsController.CreateUrl(user.ID, params)
	if createErr != nil {
		return sendUrlControllerError(ctx, createErr)
	}

	return ctx.Status(fiber.StatusCreated).JSON(dtos.CreateUrlResponse(createdUrl))
}

// updateUrl
//
//	@Summary		Update the destination of a short URL
//	@Description	Change the long URL a short URL redirects to. Only the creator can update a URL; the shortcode and group can not be changed.
//	@ID				update-url
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			shortcode	path		string					true	"Shortcode"
//	@Param			url			body		dtos.UpdateUrlRequest	true	"Url"
//	@Success		200			{object}	dtos.UrlResponse
//	@Failure		400			{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		401			{object}	dtos.ErrorResponse	"Not authenticated"
//	@Failure		402			{object}	dtos.ErrorResponse	"Account is read-only"
//	@Failure		403			{object}	dtos.ErrorResponse	"URL does not belong to the user"
//	@Failure		404			{object}	dtos.ErrorResponse	"URL not found"
//	@Failure		422			{object}	dtos.ErrorResponse	"long_url is required or shortcode is invalid"
//	@Router			/urls/{shortcode} [patch]
//	@Security		BearerToken
func updateUrl(ctx *fiber.Ctx) error {
	return updateUrlInGroup(ctx, "", ctx.Params("shortcode"))
}

// updateGroupedUrl
//
//	@Summary		Update the destination of a grouped short URL
//	@Description	Change the long URL a short URL in a URL group redirects to. Only the creator can update a URL; the shortcode and group can not be changed.
//	@ID				update-grouped-url
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			group		path		string					true	"URL group"
//	@Param			shortcode	path		string					true	"Shortcode"
//	@Param			url			body		dtos.UpdateUrlRequest	true	"Url"
//	@Success		200			{object}	dtos.UrlResponse
//	@Failure		400			{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		401			{object}	dtos.ErrorResponse	"Not authenticated"
//	@Failure		402			{object}	dtos.ErrorResponse	"Account is read-only"
//	@Failure		403			{object}	dtos.ErrorResponse	"URL or URL group does not belong to the user"
//	@Failure		404			{object}	dtos.ErrorResponse	"URL or URL group not found"
//	@Failure		422			{object}	dtos.ErrorResponse	"long_url is required, or group or shortcode is invalid"
//	@Router			/urls/groups/{group}/{shortcode} [patch]
//	@Security		BearerToken
func updateGroupedUrl(ctx *fiber.Ctx) error {
	return updateUrlInGroup(ctx, ctx.Params("group"), ctx.Params("shortcode"))
}

func updateUrlInGroup(ctx *fiber.Ctx, group string, shortcode string) error {
	user := ctx.Locals(config.LOCALS_USER).(*models.User)

	uur, parseErr := parsers.ParseBody[dtos.UpdateUrlRequest](ctx)
	if parseErr != nil {
		return parsers.SendParsingError(ctx, parseErr)
	}

	validErr := validators.ValidateUpdateUrlRequest(uur)
	if validErr == nil {
		validErr = validators.ValidateUrlRef(&dtos.UrlRef{Group: group, ShortCode: shortcode})
	}
	if validErr != nil {
		return validators.SendValidationError(ctx, validErr)
	}

	updatedUrl, updateErr := urlsController.UpdateUrl(user.ID, group, shortcode, uur.LongUrl)
	if updateErr != nil {
		return sendUrlControllerError(ctx, updateErr)
	}

	return ctx.Status(fiber.StatusOK).JSON(dtos.CreateUrlResponse(updatedUrl))
}

// sendUrlControllerError sends any error as the JSON error response with its own status
func sendUrlControllerError(ctx *fiber.Ctx, err error) error {
	resp := dtos.ErrorResponseFrom(err)
	return ctx.Status(resp.Status).JSON(resp)
}

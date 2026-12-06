package api

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"gorm.io/gorm"
	"onepixel_backend/src/config"
	"onepixel_backend/src/controllers"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/security"
	"onepixel_backend/src/server/parsers"
	"onepixel_backend/src/server/validators"
)

var usersController *controllers.UsersController

// UsersRoute defines the routes for /api/v1/users
func UsersRoute() func(router fiber.Router) {
	// initialize UsersController
	usersController = controllers.CreateUsersController()

	signupHandlers := []fiber.Handler{}
	if config.Env != "test" {
		signupHandlers = append(signupHandlers, limiter.New(limiter.Config{
			Max:        10,
			Expiration: 1 * time.Minute,
		}))
	}
	signupHandlers = append(signupHandlers, signupUser)

	return func(router fiber.Router) {
		router.Post("/", security.MandatoryAdminApiKeyAuthMiddleware, registerUser)
		router.Post("/signup", signupHandlers...)
		router.Post("/login", loginUser)
		router.Get("/me", security.MandatoryJwtAuthMiddleware, getCurrentUserInfo)
		router.Get("/:userid", security.OptionalJwtAuthMiddleware, security.OptionalAdminApiKeyAuthMiddleware, getUserInfo)
		router.Patch("/:userid", security.MandatoryJwtAuthMiddleware, updateUserInfo)
		router.Patch("/:userid/tier", security.MandatoryAdminApiKeyAuthMiddleware, updateUserTier)
	}
}

// registerUser
//
//	@Summary		Register new user
//	@Description	Register new user
//	@ID				register-user
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			user	body		dtos.CreateUserRequest	true	"User"
//	@Success		201		{object}	dtos.UserResponse
//	@Failure		400		{object}	dtos.ErrorResponse "The request body is not valid"
//	@Failure		422		{object}	dtos.ErrorResponse "email and password are required to create user"
//	@Failure		409		{object}	dtos.ErrorResponse "User with this email already exists"
//	@Router			/users [post]
//	@Security		APIKeyAuth
func registerUser(ctx *fiber.Ctx) error {

	u, parseError := parsers.ParseBody[dtos.CreateUserRequest](ctx)
	if parseError != nil {
		return parsers.SendParsingError(ctx, parseError)
	}

	validateErr := validators.ValidateCreateUserRequest(u)
	if validateErr != nil {
		return validators.SendValidationError(ctx, validateErr)
	}

	savedUser, token, err := usersController.Create(u.Email, u.Password)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ctx.Status(fiber.StatusConflict).JSON(dtos.CreateErrorResponse(fiber.StatusConflict, "User with this email already exists"))
		} else {
			return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
		}
	}

	return ctx.Status(fiber.StatusCreated).JSON(dtos.CreateUserResponseFromUser(savedUser, &token))
}

// signupUser
//
//	@Summary		Sign up a new user account
//	@Description	Public self-serve registration endpoint returning user info and JWT
//	@ID				signup-user
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			user	body		dtos.CreateUserRequest	true	"User"
//	@Success		201		{object}	dtos.UserResponse
//	@Failure		400		{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		409		{object}	dtos.ErrorResponse	"User with this email already exists"
//	@Failure		422		{object}	dtos.ErrorResponse	"Invalid email or password"
//	@Router			/users/signup [post]
func signupUser(ctx *fiber.Ctx) error {
	u, parseError := parsers.ParseBody[dtos.CreateUserRequest](ctx)
	if parseError != nil {
		return parsers.SendParsingError(ctx, parseError)
	}

	validateErr := validators.ValidateSignupUserRequest(u)
	if validateErr != nil {
		return validators.SendValidationError(ctx, validateErr)
	}

	savedUser, token, err := usersController.Create(strings.TrimSpace(u.Email), u.Password)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ctx.Status(fiber.StatusConflict).JSON(dtos.CreateErrorResponse(fiber.StatusConflict, "User with this email already exists"))
		}
		return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
	}

	return ctx.Status(fiber.StatusCreated).JSON(dtos.CreateUserResponseFromUser(savedUser, &token))
}

// loginUser
//
//	@Summary		Login user
//	@Description	Login user
//	@ID				login-user
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			user	body		dtos.LoginUserRequest true	"User"
//	@Success		200		{object}	dtos.UserResponse
//	@Failure		401		{object}	dtos.ErrorResponse "Invalid email or password"
//	@Router			/users/login [post]
func loginUser(ctx *fiber.Ctx) error {
	u, parseError := parsers.ParseBody[dtos.LoginUserRequest](ctx)
	if parseError != nil {
		return parsers.SendParsingError(ctx, parseError)
	}

	validateErr := validators.ValidateLoginUserRequest(u)
	if validateErr != nil {
		return validators.SendValidationError(ctx, validateErr)
	}

	user, err := usersController.VerifyEmailAndPassword(u.Email, u.Password)
	if err != nil {
		return ctx.Status(fiber.StatusUnauthorized).JSON(dtos.CreateErrorResponse(fiber.StatusUnauthorized, err.Error()))
	}
	token := security.CreateJWTFromUser(user)

	return ctx.Status(fiber.StatusOK).JSON(dtos.CreateUserResponseFromUser(user, &token))
}

// getCurrentUserInfo
//
//	@Summary		Get current authenticated user info
//	@Description	Returns fresh user profile, tier, billing status, and limits from DB for the authenticated user
//	@ID				get-current-user-info
//	@Tags			users
//	@Produce		json
//	@Success		200	{object}	dtos.UserResponse
//	@Failure		401	{object}	dtos.ErrorResponse	"Unauthorized"
//	@Failure		404	{object}	dtos.ErrorResponse	"User not found"
//	@Router			/users/me [get]
//	@Security		BearerToken
func getCurrentUserInfo(ctx *fiber.Ctx) error {
	jwtUser := ctx.Locals(config.LOCALS_USER).(*models.User)
	user, err := usersController.FindUserByID(jwtUser.ID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ctx.Status(fiber.StatusNotFound).JSON(dtos.CreateErrorResponse(fiber.StatusNotFound, "user not found"))
	}
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
	}
	return ctx.Status(fiber.StatusOK).JSON(dtos.CreateUserResponseFromUser(user, nil))
}

// getUserInfo
//
//	@Summary		Get user info
//	@Description	Get user info by ID (must match authenticated user unless admin key is used)
//	@ID				get-user-info
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			userid	path		uint				true	"User ID"
//	@Success		200		{object}	dtos.UserResponse
//	@Failure		401		{object}	dtos.ErrorResponse	"Unauthorized"
//	@Failure		403		{object}	dtos.ErrorResponse	"Forbidden"
//	@Failure		404		{object}	dtos.ErrorResponse	"User not found"
//	@Router			/users/{userid} [get]
//	@Security		BearerToken
//	@Security		APIKeyAuth
func getUserInfo(ctx *fiber.Ctx) error {
	userObj := ctx.Locals(config.LOCALS_USER)
	isAdmin, _ := ctx.Locals(config.LOCALS_ADMIN).(bool)
	if userObj == nil && !isAdmin {
		return ctx.Status(fiber.StatusUnauthorized).JSON(dtos.CreateErrorResponse(fiber.StatusUnauthorized, "Unauthorized: neither admin key nor auth header provided"))
	}

	userID, err := strconv.ParseUint(ctx.Params("userid"), 10, 64)
	if err != nil {
		return ctx.Status(fiber.StatusNotFound).JSON(dtos.CreateErrorResponse(fiber.StatusNotFound, "invalid user id"))
	}

	if !isAdmin {
		jwtUser := userObj.(*models.User)
		if userID != jwtUser.ID {
			return ctx.Status(fiber.StatusForbidden).JSON(dtos.CreateErrorResponse(fiber.StatusForbidden, "cannot access another user's info"))
		}
	}

	user, err := usersController.FindUserByID(userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ctx.Status(fiber.StatusNotFound).JSON(dtos.CreateErrorResponse(fiber.StatusNotFound, "user not found"))
	}
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
	}

	return ctx.Status(fiber.StatusOK).JSON(dtos.CreateUserResponseFromUser(user, nil))
}

// updateUserInfo
//
//	@Summary		Update user info
//	@Description	Update user info
//	@ID				update-user-info
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			userid	path		uint					true	"User ID"
//	@Param			user	body		dtos.UpdateUserRequest	true	"User"
//	@Success		200		{object}	dtos.UserResponse
//	@Failure		400		{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		403		{object}	dtos.ErrorResponse	"Forbidden"
//	@Failure		404		{object}	dtos.ErrorResponse	"User not found"
//	@Failure		422		{object}	dtos.ErrorResponse	"Email and password are required"
//	@Router			/users/{userid} [patch]
//	@Security		BearerToken
func updateUserInfo(ctx *fiber.Ctx) error {
	jwtUser := ctx.Locals(config.LOCALS_USER).(*models.User)

	userID, err := strconv.ParseUint(ctx.Params("userid"), 10, 64)
	if err != nil {
		return ctx.Status(fiber.StatusNotFound).JSON(dtos.CreateErrorResponse(fiber.StatusNotFound, "invalid user id"))
	}
	if userID != jwtUser.ID {
		return ctx.Status(fiber.StatusForbidden).JSON(dtos.CreateErrorResponse(fiber.StatusForbidden, "cannot update another user"))
	}

	u, parseError := parsers.ParseBody[dtos.UpdateUserRequest](ctx)
	if parseError != nil {
		return parsers.SendParsingError(ctx, parseError)
	}

	validateErr := validators.ValidatUpdateUserRequest(u)
	if validateErr != nil {
		return validators.SendValidationError(ctx, validateErr)
	}

	updatedUser, token, err := usersController.Update(userID, u.Password)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ctx.Status(fiber.StatusNotFound).JSON(dtos.CreateErrorResponse(fiber.StatusNotFound, "user not found"))
	}
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
	}

	return ctx.Status(fiber.StatusOK).JSON(dtos.CreateUserResponseFromUser(updatedUser, &token))
}

// updateUserTier
//
//	@Summary		Update user account tier
//	@Description	Set the account tier (free, trial, pro, max) of a user. Admin only.
//	@ID				update-user-tier
//	@Tags			users
//	@Accept			json
//	@Produce		json
//	@Param			userid	path		uint						true	"User ID"
//	@Param			tier	body		dtos.UpdateUserTierRequest	true	"Tier"
//	@Success		200		{object}	dtos.UserResponse
//	@Failure		400		{object}	dtos.ErrorResponse	"The request body is not valid"
//	@Failure		404		{object}	dtos.ErrorResponse	"User not found"
//	@Failure		422		{object}	dtos.ErrorResponse	"invalid tier"
//	@Router			/users/{userid}/tier [patch]
//	@Security		APIKeyAuth
func updateUserTier(ctx *fiber.Ctx) error {
	u, parseError := parsers.ParseBody[dtos.UpdateUserTierRequest](ctx)
	if parseError != nil {
		return parsers.SendParsingError(ctx, parseError)
	}

	validateErr := validators.ValidateUpdateUserTierRequest(u)
	if validateErr != nil {
		return validators.SendValidationError(ctx, validateErr)
	}

	userID, err := strconv.ParseUint(ctx.Params("userid"), 10, 64)
	if err != nil {
		return ctx.Status(fiber.StatusNotFound).JSON(dtos.CreateErrorResponse(fiber.StatusNotFound, "invalid user id"))
	}

	user, err := usersController.UpdateTier(userID, models.AccountTier(u.Tier))
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ctx.Status(fiber.StatusNotFound).JSON(dtos.CreateErrorResponse(fiber.StatusNotFound, "user not found"))
	}
	if err != nil {
		return ctx.Status(fiber.StatusInternalServerError).JSON(dtos.CreateErrorResponse(fiber.StatusInternalServerError, "something went wrong"))
	}

	return ctx.Status(fiber.StatusOK).JSON(dtos.CreateUserResponseFromUser(user, nil))
}

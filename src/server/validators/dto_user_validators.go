package validators

import (
	"net/mail"
	"strings"

	"github.com/gofiber/fiber/v2"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/dtos"
)

var mandatoryUserDtoFieldsError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "Email and password are required",
}

var invalidEmailError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "A valid email address is required",
}

var passwordTooShortError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "Password must be at least 8 characters",
}

func ValidateCreateUserRequest(dto *dtos.CreateUserRequest) *ValidationError {
	if dto.Email == "" || dto.Password == "" {
		return mandatoryUserDtoFieldsError
	}
	return nil
}

func ValidateSignupUserRequest(dto *dtos.CreateUserRequest) *ValidationError {
	email := strings.TrimSpace(dto.Email)
	if email == "" || dto.Password == "" {
		return mandatoryUserDtoFieldsError
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(addr.Address, "@") {
		return invalidEmailError
	}
	if len(dto.Password) < 8 {
		return passwordTooShortError
	}
	return nil
}

func ValidatUpdateUserRequest(dto *dtos.UpdateUserRequest) *ValidationError {
	if dto.Password == "" {
		return mandatoryUserDtoFieldsError
	}
	return nil
}

func ValidateLoginUserRequest(dto *dtos.LoginUserRequest) *ValidationError {
	if dto.Email == "" || dto.Password == "" {
		return mandatoryUserDtoFieldsError
	}
	return nil
}

var invalidTierError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "tier must be one of: free, trial, pro, max",
}

func ValidateUpdateUserTierRequest(dto *dtos.UpdateUserTierRequest) *ValidationError {
	if !models.AccountTier(dto.Tier).IsValid() {
		return invalidTierError
	}
	return nil
}

package validators

import (
	"github.com/gofiber/fiber/v2"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/dtos"
)

var mandatoryUserDtoFieldsError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "Email and password are required",
}

func ValidateCreateUserRequest(dto *dtos.CreateUserRequest) *ValidationError {
	if dto.Email == "" || dto.Password == "" {
		return mandatoryUserDtoFieldsError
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

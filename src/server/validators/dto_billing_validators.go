package validators

import (
	"github.com/gofiber/fiber/v2"
	"onepixel_backend/src/config"
	"onepixel_backend/src/dtos"
)

var invalidPriceKeyError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "price_key must be one of: pro_yearly, max_yearly",
}

func ValidateCreateCheckoutSessionRequest(dto *dtos.CreateCheckoutSessionRequest) *ValidationError {
	if _, ok := config.StripePayments.Plans[dto.PriceKey]; !ok {
		return invalidPriceKeyError
	}
	return nil
}

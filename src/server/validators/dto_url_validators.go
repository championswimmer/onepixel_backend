package validators

import (
	"github.com/gofiber/fiber/v2"
	"onepixel_backend/src/controllers"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/utils"
	"strings"
)

var mandatoryUrlDtoFieldError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "long_url is required",
}

var mandatoryUrlGroupCreatorFieldError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "creator_id is required",
}

var invalidShortCodeError = &ValidationError{
	status:  fiber.StatusNotFound,
	message: "Invalid short code",
}

var invalidUrlGroupError = &ValidationError{
	status:  fiber.StatusNotFound,
	message: "Invalid url group",
}

var invalidCreateShortCodeError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "invalid shortcode",
}

var invalidCreateUrlGroupError = &ValidationError{
	status:  fiber.StatusUnprocessableEntity,
	message: "invalid group",
}

func ValidateCreateUrlRequest(dto *dtos.CreateUrlRequest) *ValidationError {
	if dto.LongUrl == "" {
		return mandatoryUrlDtoFieldError
	}
	return nil
}

// ValidateUpdateUrlRequest checks the body of an update-URL request.
func ValidateUpdateUrlRequest(dto *dtos.UpdateUrlRequest) *ValidationError {
	if dto.LongUrl == "" {
		return mandatoryUrlDtoFieldError
	}
	return nil
}

// ValidateOptionalShortCode accepts an empty short code (meaning a random one) or a valid one.
func ValidateOptionalShortCode(shortcode string) *ValidationError {
	if shortcode == "" {
		return nil
	}
	return ValidateCreateShortCodeRequest(shortcode)
}

// ValidateOptionalGroup accepts an empty group (meaning the default group) or a valid group name.
func ValidateOptionalGroup(group string) *ValidationError {
	if group == "" {
		return nil
	}
	return ValidateCreateUrlGroupRequest(group)
}

// ValidateUrlRef checks a reference to an existing URL: a valid short code and an optional valid group.
func ValidateUrlRef(ref *dtos.UrlRef) *ValidationError {
	if err := ValidateOptionalGroup(ref.Group); err != nil {
		return err
	}
	return ValidateCreateShortCodeRequest(ref.ShortCode)
}

// ValidateCreateUrlParams runs the same checks the HTTP create routes run: long URL required,
// optional valid short code and optional valid group.
func ValidateCreateUrlParams(p controllers.CreateUrlParams) *ValidationError {
	if err := ValidateCreateUrlRequest(&dtos.CreateUrlRequest{LongUrl: p.LongURL}); err != nil {
		return err
	}
	if err := ValidateOptionalShortCode(p.ShortCode); err != nil {
		return err
	}
	return ValidateOptionalGroup(p.Group)
}

func ValidateCreateUrlGroupDtoRequest(dto *dtos.CreateUrlGroupRequest) *ValidationError {
	if dto.CreatorID == 0 {
		return mandatoryUrlGroupCreatorFieldError
	}
	return ValidateCreateUrlGroupRequest(dto.ShortPath)
}

func ValidateRedirectShortCodeRequest(shortcode string) *ValidationError {
	return validateRadix64Token(shortcode, invalidShortCodeError)
}

func ValidateRedirectGroupRequest(group string) *ValidationError {
	return validateGroupName(group, invalidUrlGroupError)
}

func ValidateCreateShortCodeRequest(shortcode string) *ValidationError {
	return validateRadix64Token(shortcode, invalidCreateShortCodeError)
}

func ValidateCreateUrlGroupRequest(group string) *ValidationError {
	return validateGroupName(group, invalidCreateUrlGroupError)
}

// validateGroupName makes sure a group name has exactly one spelling.
// A group's ID is its name decoded from radix64, and leading zeros don't change
// that value ("0A" and "A" are the same group), so names may not start with '0'.
// This also rules out "0", which is the default group.
func validateGroupName(group string, err *ValidationError) *ValidationError {
	if strings.HasPrefix(group, "0") {
		return err
	}
	return validateRadix64Token(group, err)
}

func validateRadix64Token(token string, err *ValidationError) *ValidationError {
	if token == "" {
		return err
	}
	if len(token) > utils.MaxSafeStringLength {
		return err
	}
	for _, char := range token {
		if _, ok := utils.AlphabetIndex[char]; !ok {
			return err
		}
	}
	return nil
}

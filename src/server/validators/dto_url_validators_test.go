package validators

import (
	"github.com/stretchr/testify/assert"
	"onepixel_backend/src/controllers"
	"onepixel_backend/src/dtos"
	"testing"
)

func TestValidateCreateUrlGroupDtoRequest(t *testing.T) {
	t.Run("Valid", func(t *testing.T) {
		err := ValidateCreateUrlGroupDtoRequest(&dtos.CreateUrlGroupRequest{
			ShortPath: "grp123",
			CreatorID: 1,
		})
		assert.Nil(t, err)
	})

	t.Run("MissingCreatorID", func(t *testing.T) {
		err := ValidateCreateUrlGroupDtoRequest(&dtos.CreateUrlGroupRequest{
			ShortPath: "grp123",
		})
		assert.Equal(t, mandatoryUrlGroupCreatorFieldError, err)
	})

	t.Run("InvalidGroupToken", func(t *testing.T) {
		err := ValidateCreateUrlGroupDtoRequest(&dtos.CreateUrlGroupRequest{
			ShortPath: "bad!",
			CreatorID: 1,
		})
		assert.Equal(t, invalidCreateUrlGroupError, err)
	})
}

func TestValidateCreateShortCodeRequest(t *testing.T) {
	t.Run("AcceptsRadix64", func(t *testing.T) {
		assert.Nil(t, ValidateCreateShortCodeRequest("Abc_-09"))
	})

	t.Run("RejectsEmpty", func(t *testing.T) {
		assert.Equal(t, invalidCreateShortCodeError, ValidateCreateShortCodeRequest(""))
	})

	t.Run("RejectsTooLong", func(t *testing.T) {
		assert.Equal(t, invalidCreateShortCodeError, ValidateCreateShortCodeRequest("abcdefghijk"))
	})

	t.Run("RejectsInvalidChars", func(t *testing.T) {
		assert.Equal(t, invalidCreateShortCodeError, ValidateCreateShortCodeRequest("bad!"))
	})
}

func TestGroupNamesHaveASingleSpelling(t *testing.T) {
	t.Run("AcceptsNamesWithoutLeadingZero", func(t *testing.T) {
		assert.Nil(t, ValidateCreateUrlGroupRequest("grp0"))
		assert.Nil(t, ValidateRedirectGroupRequest("grp0"))
	})

	t.Run("RejectsLeadingZero", func(t *testing.T) {
		assert.Equal(t, invalidCreateUrlGroupError, ValidateCreateUrlGroupRequest("0grp"))
		assert.Equal(t, invalidUrlGroupError, ValidateRedirectGroupRequest("0grp"))
	})

	t.Run("RejectsDefaultGroup", func(t *testing.T) {
		assert.Equal(t, invalidCreateUrlGroupError, ValidateCreateUrlGroupRequest("0"))
		assert.Equal(t, invalidUrlGroupError, ValidateRedirectGroupRequest("0"))
	})
}

func TestValidateUpdateUrlRequest(t *testing.T) {
	assert.Nil(t, ValidateUpdateUrlRequest(&dtos.UpdateUrlRequest{LongUrl: "https://example.com"}))
	assert.Equal(t, mandatoryUrlDtoFieldError, ValidateUpdateUrlRequest(&dtos.UpdateUrlRequest{}))
}

func TestValidateOptionalShortCodeAndGroup(t *testing.T) {
	assert.Nil(t, ValidateOptionalShortCode(""))
	assert.Nil(t, ValidateOptionalShortCode("abc123"))
	assert.Equal(t, invalidCreateShortCodeError, ValidateOptionalShortCode("bad!"))

	assert.Nil(t, ValidateOptionalGroup(""))
	assert.Nil(t, ValidateOptionalGroup("grp123"))
	assert.Equal(t, invalidCreateUrlGroupError, ValidateOptionalGroup("bad!"))
	assert.Equal(t, invalidCreateUrlGroupError, ValidateOptionalGroup("0grp"))
}

func TestValidateUrlRef(t *testing.T) {
	assert.Nil(t, ValidateUrlRef(&dtos.UrlRef{ShortCode: "abc123"}))
	assert.Nil(t, ValidateUrlRef(&dtos.UrlRef{Group: "grp123", ShortCode: "abc123"}))
	assert.Equal(t, invalidCreateShortCodeError, ValidateUrlRef(&dtos.UrlRef{}))
	assert.Equal(t, invalidCreateShortCodeError, ValidateUrlRef(&dtos.UrlRef{Group: "grp123", ShortCode: "bad!"}))
	assert.Equal(t, invalidCreateUrlGroupError, ValidateUrlRef(&dtos.UrlRef{Group: "bad!", ShortCode: "abc123"}))
}

func TestValidateCreateUrlParams(t *testing.T) {
	assert.Nil(t, ValidateCreateUrlParams(controllers.CreateUrlParams{LongURL: "https://example.com"}))
	assert.Nil(t, ValidateCreateUrlParams(controllers.CreateUrlParams{LongURL: "https://example.com", ShortCode: "abc123", Group: "grp123"}))
	assert.Equal(t, mandatoryUrlDtoFieldError, ValidateCreateUrlParams(controllers.CreateUrlParams{ShortCode: "abc123"}))
	assert.Equal(t, invalidCreateShortCodeError, ValidateCreateUrlParams(controllers.CreateUrlParams{LongURL: "https://example.com", ShortCode: "bad!"}))
	assert.Equal(t, invalidCreateUrlGroupError, ValidateCreateUrlParams(controllers.CreateUrlParams{LongURL: "https://example.com", Group: "bad!"}))

	// a validation error is usable as a dtos.AppError
	var appErr dtos.AppError = ValidateCreateUrlParams(controllers.CreateUrlParams{})
	status, message := appErr.ErrorDetails()
	assert.Equal(t, 422, status)
	assert.Equal(t, "long_url is required", message)
}

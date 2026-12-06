package toolkit

import (
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"

	"onepixel_backend/src/controllers"
	"onepixel_backend/src/server/validators"
)

func TestToolError(t *testing.T) {
	err := ToolError(controllers.UrlGroupTierError)
	assert.EqualError(t, err, "402: URL groups require a pro or max account")

	// unknown errors do not leak their message
	assert.EqualError(t, ToolError(errors.New("db password is hunter2")), "500: something went wrong")
}

func TestCheck(t *testing.T) {
	// a nil *ValidationError must not become a non-nil error
	assert.NoError(t, Check(validators.ValidateOptionalGroup("")))
	assert.NoError(t, Check(validators.ValidateCreateShortCodeRequest("abc")))

	assert.EqualError(t, Check(validators.ValidateCreateShortCodeRequest("no spaces")), "422: invalid shortcode")
}

func TestUserID(t *testing.T) {
	id, err := UserID(&sdk.RequestExtra{TokenInfo: &auth.TokenInfo{UserID: "42"}})
	assert.NoError(t, err)
	assert.Equal(t, uint64(42), id)

	for _, extra := range []*sdk.RequestExtra{nil, {}, {TokenInfo: &auth.TokenInfo{}}, {TokenInfo: &auth.TokenInfo{UserID: "abc"}}} {
		_, err := UserID(extra)
		assert.EqualError(t, err, "401: authentication required")
	}
}

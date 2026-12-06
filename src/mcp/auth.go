package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"gorm.io/gorm"

	"onepixel_backend/src/controllers"
	"onepixel_backend/src/security"
)

// NewTokenVerifier verifies MCP access tokens issued by the OAuth server (see security.VerifyMcpAccessToken)
// and that their user still exists, so that tokens of deleted users stop working.
func NewTokenVerifier(users *controllers.UsersController) auth.TokenVerifier {
	return func(_ context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		userID, expiresAt, err := security.VerifyMcpAccessToken(token)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", auth.ErrInvalidToken, err)
		}
		if _, err := users.FindUserByID(userID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, fmt.Errorf("%w: user not found", auth.ErrInvalidToken)
			}
			return nil, err
		}
		return &auth.TokenInfo{UserID: strconv.FormatUint(userID, 10), Expiration: expiresAt}, nil
	}
}

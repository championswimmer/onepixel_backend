package oauth

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"onepixel_backend/src/security"
	"onepixel_backend/src/utils/applogger"
)

// issueToken implements the token endpoint for the authorization_code and
// refresh_token grants (form encoded, public clients)
func issueToken(c *fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Pragma", "no-cache")

	if !resourceMatches(postValue(c, "resource")) {
		return oauthError(c, fiber.StatusBadRequest, "invalid_target", "unknown resource")
	}

	clientID := postValue(c, "client_id")
	if clientID == "" {
		return oauthError(c, fiber.StatusBadRequest, "invalid_request", "client_id is required")
	}
	if _, err := security.ParseOAuthClientID(clientID); err != nil {
		return oauthError(c, fiber.StatusBadRequest, "invalid_client", "unknown client")
	}

	var tokens security.TokenSet
	switch grantType := postValue(c, "grant_type"); grantType {
	case "authorization_code":
		code, redirectURI, verifier := postValue(c, "code"), postValue(c, "redirect_uri"), postValue(c, "code_verifier")
		if code == "" || redirectURI == "" || verifier == "" {
			return oauthError(c, fiber.StatusBadRequest, "invalid_request", "code, redirect_uri and code_verifier are required")
		}
		userID, resource, err := security.ExchangeAuthCode(code, clientID, redirectURI, verifier)
		if err != nil {
			return oauthError(c, fiber.StatusBadRequest, "invalid_grant", "the authorization code is invalid, expired or already used")
		}
		if exists, err := userExists(userID); err != nil {
			return tokenServerError(c, err)
		} else if !exists {
			return oauthError(c, fiber.StatusBadRequest, "invalid_grant", "the user no longer exists")
		}
		tokens, err = security.IssueMcpTokens(userID, clientID, resource)
		if err != nil {
			return tokenServerError(c, err)
		}
	case "refresh_token":
		refreshToken := postValue(c, "refresh_token")
		if refreshToken == "" {
			return oauthError(c, fiber.StatusBadRequest, "invalid_request", "refresh_token is required")
		}
		var err error
		tokens, err = security.RefreshMcpTokens(refreshToken, clientID)
		if err != nil {
			return oauthError(c, fiber.StatusBadRequest, "invalid_grant", "the refresh token is invalid or expired")
		}
		if exists, err := userExists(tokens.UserID); err != nil {
			return tokenServerError(c, err)
		} else if !exists {
			return oauthError(c, fiber.StatusBadRequest, "invalid_grant", "the user no longer exists")
		}
	case "":
		return oauthError(c, fiber.StatusBadRequest, "invalid_request", "grant_type is required")
	default:
		return oauthError(c, fiber.StatusBadRequest, "unsupported_grant_type", "grant_type must be authorization_code or refresh_token")
	}

	return c.JSON(fiber.Map{
		"access_token":  tokens.AccessToken,
		"token_type":    "Bearer",
		"expires_in":    tokens.ExpiresIn,
		"refresh_token": tokens.RefreshToken,
	})
}

// userExists reports whether the user still exists
func userExists(userID uint64) (bool, error) {
	_, err := usersController.FindUserByID(userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
}

func tokenServerError(c *fiber.Ctx, err error) error {
	applogger.Error("oauth: token endpoint", "error", err)
	return oauthError(c, fiber.StatusInternalServerError, "server_error", "something went wrong")
}

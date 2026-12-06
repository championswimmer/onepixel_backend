package security

import (
	"onepixel_backend/src/config"
	"onepixel_backend/src/db/models"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
)

const testRedirectURI = "http://127.0.0.1:8123/callback"

// RFC 7636 appendix B
const (
	rfcVerifier  = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	rfcChallenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

func signWith(key []byte, method jwt.SigningMethod, claims jwt.MapClaims) string {
	s, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		panic(err)
	}
	return s
}

func TestPKCE_S256(t *testing.T) {
	assert.True(t, VerifyPKCES256(rfcVerifier, rfcChallenge))
	assert.False(t, VerifyPKCES256(rfcVerifier, "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cX"))
	assert.False(t, VerifyPKCES256(rfcVerifier, ""))
	assert.False(t, VerifyPKCES256("", rfcChallenge))
	// too short (42) and too long (129)
	assert.False(t, VerifyPKCES256(strings.Repeat("a", 42), rfcChallenge))
	assert.False(t, VerifyPKCES256(strings.Repeat("a", 129), rfcChallenge))
	// illegal character
	assert.False(t, VerifyPKCES256(rfcVerifier[:42]+"!", rfcChallenge))
	assert.True(t, IsValidPKCEChallenge(rfcChallenge))
	assert.False(t, IsValidPKCEChallenge("short"))
	assert.False(t, IsValidPKCEChallenge(rfcChallenge[:42]+"="))
}

func TestOAuth_KeyIsDerived(t *testing.T) {
	assert.NotEqual(t, SigningKey, oauthSigningKey)
	assert.Len(t, oauthSigningKey, 32)
}

func TestOAuth_ClientID(t *testing.T) {
	id := CreateOAuthClientID("My Client", []string{testRedirectURI})
	client, err := ParseOAuthClientID(id)
	assert.NoError(t, err)
	assert.Equal(t, "My Client", client.Name)
	assert.Equal(t, []string{testRedirectURI}, client.RedirectURIs)
	assert.Equal(t, id, client.ID)

	_, err = ParseOAuthClientID(id + "x")
	assert.ErrorIs(t, err, ErrOAuthInvalidClient)
	_, err = ParseOAuthClientID("")
	assert.ErrorIs(t, err, ErrOAuthInvalidClient)
	_, err = ParseOAuthClientID("garbage.not.jwt")
	assert.ErrorIs(t, err, ErrOAuthInvalidClient)

	// a REST token or access token is not a client id
	_, err = ParseOAuthClientID(CreateJWTFromUser(&models.User{ID: 1}))
	assert.ErrorIs(t, err, ErrOAuthInvalidClient)
	tokens, _ := IssueMcpTokens(1, id, "")
	_, err = ParseOAuthClientID(tokens.AccessToken)
	assert.ErrorIs(t, err, ErrOAuthInvalidClient)
}

func TestOAuth_AuthCodeExchange(t *testing.T) {
	clientID := CreateOAuthClientID("c", []string{testRedirectURI})
	code, err := CreateAuthCode(42, clientID, testRedirectURI, rfcChallenge, config.McpResourceUrl)
	assert.NoError(t, err)

	// wrong verifier, redirect uri and client do not consume the code
	_, _, err = ExchangeAuthCode(code, clientID, testRedirectURI, strings.Repeat("a", 43))
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)
	_, _, err = ExchangeAuthCode(code, clientID, testRedirectURI+"/", rfcVerifier)
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)
	_, _, err = ExchangeAuthCode(code, CreateOAuthClientID("other", []string{testRedirectURI}), testRedirectURI, rfcVerifier)
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)

	userID, resource, err := ExchangeAuthCode(code, clientID, testRedirectURI, rfcVerifier)
	assert.NoError(t, err)
	assert.Equal(t, uint64(42), userID)
	assert.Equal(t, config.McpResourceUrl, resource)

	// single use
	_, _, err = ExchangeAuthCode(code, clientID, testRedirectURI, rfcVerifier)
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)
}

func TestOAuth_AuthCodeExpiredAndTampered(t *testing.T) {
	clientID := CreateOAuthClientID("c", []string{testRedirectURI})
	expired := signWith(oauthSigningKey, jwt.SigningMethodHS256, jwt.MapClaims{
		"use": oauthUseCode, "sub": "1", "cid": clientIDHash(clientID), "redirect_uri": testRedirectURI,
		"code_challenge": rfcChallenge, "jti": "expired-jti", "exp": time.Now().Add(-time.Minute).Unix(),
	})
	_, _, err := ExchangeAuthCode(expired, clientID, testRedirectURI, rfcVerifier)
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)

	code, _ := CreateAuthCode(1, clientID, testRedirectURI, rfcChallenge, "")
	parts := strings.Split(code, ".")
	tampered := parts[0] + "." + parts[1] + "." + parts[2][:len(parts[2])-2] + "AA"
	_, _, err = ExchangeAuthCode(tampered, clientID, testRedirectURI, rfcVerifier)
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)

	// signed with the raw REST key instead of the derived key
	wrongKey := signWith(SigningKey, jwt.SigningMethodHS256, jwt.MapClaims{
		"use": oauthUseCode, "sub": "1", "cid": clientIDHash(clientID), "redirect_uri": testRedirectURI,
		"code_challenge": rfcChallenge, "jti": "wrong-key-jti", "exp": time.Now().Add(time.Minute).Unix(),
	})
	_, _, err = ExchangeAuthCode(wrongKey, clientID, testRedirectURI, rfcVerifier)
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)
}

func TestOAuth_KindsCannotBeCrossUsed(t *testing.T) {
	clientID := CreateOAuthClientID("c", []string{testRedirectURI})
	code, _ := CreateAuthCode(7, clientID, testRedirectURI, rfcChallenge, "")
	tokens, err := IssueMcpTokens(7, clientID, "")
	assert.NoError(t, err)

	// only the access token verifies as an access token
	_, _, err = VerifyMcpAccessToken(tokens.RefreshToken)
	assert.Error(t, err)
	_, _, err = VerifyMcpAccessToken(code)
	assert.Error(t, err)
	_, _, err = VerifyMcpAccessToken(clientID)
	assert.Error(t, err)

	// refresh token only works as a refresh token
	_, err = RefreshMcpTokens(tokens.AccessToken, clientID)
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)
	_, err = RefreshMcpTokens(code, clientID)
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)

	// access token is not a code
	_, _, err = ExchangeAuthCode(tokens.AccessToken, clientID, testRedirectURI, rfcVerifier)
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)
}

func TestOAuth_VerifyMcpAccessToken(t *testing.T) {
	clientID := CreateOAuthClientID("c", []string{testRedirectURI})
	tokens, err := IssueMcpTokens(99, clientID, "")
	assert.NoError(t, err)
	assert.Equal(t, 3600, tokens.ExpiresIn)

	userID, exp, err := VerifyMcpAccessToken(tokens.AccessToken)
	assert.NoError(t, err)
	assert.Equal(t, uint64(99), userID)
	assert.WithinDuration(t, time.Now().Add(time.Hour), exp, time.Minute)

	// wrong audience
	wrongAud, _ := IssueMcpTokens(99, clientID, "https://other.example/mcp")
	_, _, err = VerifyMcpAccessToken(wrongAud.AccessToken)
	assert.Error(t, err)

	// expired
	expired := signWith(oauthSigningKey, jwt.SigningMethodHS256, jwt.MapClaims{
		"use": oauthUseAccess, "sub": "99", "aud": config.McpResourceUrl, "exp": time.Now().Add(-time.Minute).Unix(),
	})
	_, _, err = VerifyMcpAccessToken(expired)
	assert.Error(t, err)

	// no exp, no sub, non numeric sub
	noExp := signWith(oauthSigningKey, jwt.SigningMethodHS256, jwt.MapClaims{
		"use": oauthUseAccess, "sub": "99", "aud": config.McpResourceUrl,
	})
	_, _, err = VerifyMcpAccessToken(noExp)
	assert.Error(t, err)
	noSub := signWith(oauthSigningKey, jwt.SigningMethodHS256, jwt.MapClaims{
		"use": oauthUseAccess, "aud": config.McpResourceUrl, "exp": time.Now().Add(time.Hour).Unix(),
	})
	_, _, err = VerifyMcpAccessToken(noSub)
	assert.Error(t, err)
	badSub := signWith(oauthSigningKey, jwt.SigningMethodHS256, jwt.MapClaims{
		"use": oauthUseAccess, "sub": "abc", "aud": config.McpResourceUrl, "exp": time.Now().Add(time.Hour).Unix(),
	})
	_, _, err = VerifyMcpAccessToken(badSub)
	assert.Error(t, err)

	// signed with the raw REST key
	rawKey := signWith(SigningKey, jwt.SigningMethodHS256, jwt.MapClaims{
		"use": oauthUseAccess, "sub": "99", "aud": config.McpResourceUrl, "exp": time.Now().Add(time.Hour).Unix(),
	})
	_, _, err = VerifyMcpAccessToken(rawKey)
	assert.Error(t, err)

	// HS512 is rejected, alg none is rejected
	hs512 := signWith(oauthSigningKey, jwt.SigningMethodHS512, jwt.MapClaims{
		"use": oauthUseAccess, "sub": "99", "aud": config.McpResourceUrl, "exp": time.Now().Add(time.Hour).Unix(),
	})
	_, _, err = VerifyMcpAccessToken(hs512)
	assert.Error(t, err)
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.MapClaims{
		"use": oauthUseAccess, "sub": "99", "aud": config.McpResourceUrl, "exp": time.Now().Add(time.Hour).Unix(),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	_, _, err = VerifyMcpAccessToken(none)
	assert.Error(t, err)

	// tampered signature and malformed input never panic
	for _, bad := range []string{"", ".", "..", "a.b.c", "not a token", tokens.AccessToken + "x", tokens.AccessToken[:20]} {
		assert.NotPanics(t, func() {
			_, _, err := VerifyMcpAccessToken(bad)
			assert.Error(t, err)
		})
	}
}

func TestOAuth_RefreshMcpTokens(t *testing.T) {
	clientID := CreateOAuthClientID("c", []string{testRedirectURI})
	tokens, _ := IssueMcpTokens(5, clientID, "")

	refreshed, err := RefreshMcpTokens(tokens.RefreshToken, clientID)
	assert.NoError(t, err)
	assert.Equal(t, uint64(5), refreshed.UserID)
	userID, _, err := VerifyMcpAccessToken(refreshed.AccessToken)
	assert.NoError(t, err)
	assert.Equal(t, uint64(5), userID)

	// bound to the client
	_, err = RefreshMcpTokens(tokens.RefreshToken, CreateOAuthClientID("other", []string{testRedirectURI}))
	assert.ErrorIs(t, err, ErrOAuthInvalidGrant)
}

func TestOAuth_ConsumeAuthCodeGC(t *testing.T) {
	assert.True(t, consumeAuthCode("gc-jti-old", time.Now().Add(-time.Hour)))
	usedCodes.Lock()
	usedCodes.lastGC = time.Time{}
	usedCodes.Unlock()
	assert.True(t, consumeAuthCode("gc-jti-new", time.Now().Add(time.Hour)))
	usedCodes.Lock()
	_, stillThere := usedCodes.seen["gc-jti-old"]
	usedCodes.Unlock()
	assert.False(t, stillThere)
	assert.False(t, consumeAuthCode("gc-jti-new", time.Now().Add(time.Hour)))
}

func TestValidateJWT_Hardening(t *testing.T) {
	exp := time.Now().Add(time.Hour).Unix()

	// OAuth artifacts are rejected by the REST validator
	clientID := CreateOAuthClientID("c", []string{testRedirectURI})
	tokens, _ := IssueMcpTokens(1, clientID, "")
	for _, tok := range []string{clientID, tokens.AccessToken, tokens.RefreshToken} {
		_, err := ValidateJWT(tok)
		assert.Error(t, err)
	}

	// REST-key tokens carrying aud or use are rejected
	_, err := ValidateJWT(signWith(SigningKey, SigningMethod, jwt.MapClaims{"sub": "1", "exp": exp, "aud": config.McpResourceUrl}))
	assert.Error(t, err)
	_, err = ValidateJWT(signWith(SigningKey, SigningMethod, jwt.MapClaims{"sub": "1", "exp": exp, "use": "access"}))
	assert.Error(t, err)

	// validly signed tokens with missing or invalid claims return an error, not a panic
	for name, claims := range map[string]jwt.MapClaims{
		"no sub":      {"exp": exp},
		"no exp":      {"sub": "1"},
		"empty":       {},
		"bad sub":     {"sub": "abc", "exp": exp},
		"numeric sub": {"sub": 1, "exp": exp},
		"expired":     {"sub": "1", "exp": time.Now().Add(-time.Minute).Unix()},
	} {
		tok := signWith(SigningKey, SigningMethod, claims)
		assert.NotPanics(t, func() {
			_, err := ValidateJWT(tok)
			assert.Error(t, err, name)
		}, name)
	}

	// other algorithms are rejected
	_, err = ValidateJWT(signWith(SigningKey, jwt.SigningMethodHS512, jwt.MapClaims{"sub": "1", "exp": exp}))
	assert.Error(t, err)

	// normal tokens still work
	user, err := ValidateJWT(CreateJWTFromUser(&models.User{ID: 77}))
	assert.NoError(t, err)
	assert.Equal(t, uint64(77), user.ID)
}

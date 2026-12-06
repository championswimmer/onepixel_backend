package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"onepixel_backend/src/config"
	"strconv"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Kinds of OAuth artifact, carried in the `use` claim so that one kind
// can never be replayed as another.
const (
	oauthUseClient  = "client"
	oauthUseCode    = "code"
	oauthUseAccess  = "access"
	oauthUseRefresh = "refresh"
)

var (
	// ErrOAuthInvalidClient means the client_id is not a valid signed client id
	ErrOAuthInvalidClient = errors.New("invalid client")
	// ErrOAuthInvalidGrant means an authorization code or refresh token is
	// invalid, expired, already used, or does not match the request
	ErrOAuthInvalidGrant = errors.New("invalid grant")
)

// oauthSigningKey is derived from the REST signing key, so OAuth artifacts
// (some handed out by the unauthenticated /oauth/register) can never be
// verified by the REST path, and vice versa.
var oauthSigningKey = deriveOAuthKey(config.JwtSigningKey)

func deriveOAuthKey(root string) []byte {
	mac := hmac.New(sha256.New, []byte(root))
	mac.Write([]byte("onepixel-oauth-v1"))
	return mac.Sum(nil)
}

// OAuthClient is a dynamically registered (RFC 7591) public client. It is
// stateless: everything is carried inside the signed client id.
type OAuthClient struct {
	ID           string
	Name         string
	RedirectURIs []string
}

// TokenSet is the result of issuing or refreshing MCP tokens.
type TokenSet struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	// UserID is the user the tokens were issued to (not serialized)
	UserID uint64 `json:"-"`
}

func signOAuthArtifact(use string, claims jwt.MapClaims) (string, error) {
	claims["use"] = use
	claims["iat"] = jwt.NewNumericDate(time.Now())
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(oauthSigningKey)
}

// parseOAuthArtifact verifies signature, algorithm, `use` and (when
// requireExp) expiry. It never panics on malformed input.
func parseOAuthArtifact(token, use string, requireExp bool, opts ...jwt.ParserOption) (jwt.MapClaims, error) {
	opts = append(opts, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if requireExp {
		opts = append(opts, jwt.WithExpirationRequired())
	}
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (interface{}, error) {
		return oauthSigningKey, nil
	}, opts...)
	if err != nil {
		return nil, err
	}
	if got, _ := claims["use"].(string); got != use {
		return nil, errors.New("wrong token kind")
	}
	return claims, nil
}

func claimString(claims jwt.MapClaims, key string) string {
	s, _ := claims[key].(string)
	return s
}

func claimUserID(claims jwt.MapClaims) (uint64, error) {
	subject, err := claims.GetSubject()
	if err != nil || subject == "" {
		return 0, errors.New("token has no valid subject")
	}
	return strconv.ParseUint(subject, 10, 64)
}

// clientIDHash binds codes and refresh tokens to a client without embedding the
// (long) client id in them.
func clientIDHash(clientID string) string {
	sum := sha256.Sum256([]byte(clientID))
	return hex.EncodeToString(sum[:])
}

func randomJTI() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ---- client ids

// CreateOAuthClientID returns a signed, non-expiring client id for a
// dynamically registered client. The caller validates name and redirect URIs.
func CreateOAuthClientID(name string, redirectURIs []string) string {
	id, err := signOAuthArtifact(oauthUseClient, jwt.MapClaims{
		"client_name":   name,
		"redirect_uris": redirectURIs,
	})
	if err != nil {
		// signing with an HMAC key only fails on programmer error
		panic(err)
	}
	return id
}

// ParseOAuthClientID verifies a client id and returns the client it describes.
func ParseOAuthClientID(id string) (*OAuthClient, error) {
	claims, err := parseOAuthArtifact(id, oauthUseClient, false)
	if err != nil {
		return nil, ErrOAuthInvalidClient
	}
	rawURIs, _ := claims["redirect_uris"].([]interface{})
	uris := make([]string, 0, len(rawURIs))
	for _, raw := range rawURIs {
		if u, ok := raw.(string); ok {
			uris = append(uris, u)
		}
	}
	if len(uris) == 0 {
		return nil, ErrOAuthInvalidClient
	}
	return &OAuthClient{ID: id, Name: claimString(claims, "client_name"), RedirectURIs: uris}, nil
}

// ---- PKCE

// VerifyPKCES256 checks an RFC 7636 S256 code_verifier against a code_challenge.
func VerifyPKCES256(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	for _, r := range verifier {
		isUnreserved := r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
			r == '-' || r == '.' || r == '_' || r == '~'
		if !isUnreserved {
			return false
		}
	}
	sum := sha256.Sum256([]byte(verifier))
	expected := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(expected), []byte(challenge)) == 1
}

// IsValidPKCEChallenge reports whether c has the shape of an S256 challenge
// (43 base64url characters, the unpadded encoding of a SHA-256 digest).
func IsValidPKCEChallenge(c string) bool {
	if len(c) != 43 {
		return false
	}
	for _, r := range c {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// ---- authorization codes

// usedCodes records consumed auth code jti values until the code would have
// expired anyway.
//
// LIMITATION: this set is per-process. With several replicas a code could be
// redeemed once on each replica within its 5 minute life. PKCE bounds that
// risk (an attacker also needs the code_verifier). A shared store is needed to
// close it fully.
var usedCodes = struct {
	sync.Mutex
	seen   map[string]time.Time
	lastGC time.Time
}{seen: map[string]time.Time{}}

// consumeAuthCode marks jti as used. It returns false if it was used before.
func consumeAuthCode(jti string, expiresAt time.Time) bool {
	usedCodes.Lock()
	defer usedCodes.Unlock()
	now := time.Now()
	if now.Sub(usedCodes.lastGC) > time.Minute {
		for id, exp := range usedCodes.seen {
			if exp.Before(now) {
				delete(usedCodes.seen, id)
			}
		}
		usedCodes.lastGC = now
	}
	if _, used := usedCodes.seen[jti]; used {
		return false
	}
	usedCodes.seen[jti] = expiresAt
	return true
}

// CreateAuthCode returns a short-lived, single-use authorization code bound to
// the user, client, redirect URI, PKCE challenge and resource.
func CreateAuthCode(userID uint64, clientID, redirectURI, codeChallenge, resource string) (string, error) {
	jti, err := randomJTI()
	if err != nil {
		return "", err
	}
	return signOAuthArtifact(oauthUseCode, jwt.MapClaims{
		"sub":            strconv.FormatUint(userID, 10),
		"cid":            clientIDHash(clientID),
		"redirect_uri":   redirectURI,
		"code_challenge": codeChallenge,
		"resource":       resource,
		"jti":            jti,
		"exp":            jwt.NewNumericDate(time.Now().Add(config.OAuthAuthCodeTTL)),
	})
}

// ExchangeAuthCode redeems an authorization code, verifying PKCE, the exact
// client and redirect URI, and single use. Any failure returns
// ErrOAuthInvalidGrant. A code is only consumed once every check passed.
func ExchangeAuthCode(code, clientID, redirectURI, codeVerifier string) (userID uint64, resource string, err error) {
	claims, perr := parseOAuthArtifact(code, oauthUseCode, true)
	if perr != nil {
		return 0, "", ErrOAuthInvalidGrant
	}
	if subtle.ConstantTimeCompare([]byte(claimString(claims, "cid")), []byte(clientIDHash(clientID))) != 1 {
		return 0, "", ErrOAuthInvalidGrant
	}
	if claimString(claims, "redirect_uri") != redirectURI {
		return 0, "", ErrOAuthInvalidGrant
	}
	if !VerifyPKCES256(codeVerifier, claimString(claims, "code_challenge")) {
		return 0, "", ErrOAuthInvalidGrant
	}
	userID, uerr := claimUserID(claims)
	jti := claimString(claims, "jti")
	exp, eerr := claims.GetExpirationTime()
	if uerr != nil || jti == "" || eerr != nil || exp == nil {
		return 0, "", ErrOAuthInvalidGrant
	}
	if !consumeAuthCode(jti, exp.Time) {
		return 0, "", ErrOAuthInvalidGrant
	}
	return userID, claimString(claims, "resource"), nil
}

// ---- access and refresh tokens

// IssueMcpTokens creates an access token (audience = the MCP resource) and a
// refresh token for the user. resource defaults to the MCP resource.
func IssueMcpTokens(userID uint64, clientID, resource string) (TokenSet, error) {
	if resource == "" {
		resource = config.McpResourceUrl
	}
	sub := strconv.FormatUint(userID, 10)
	access, err := signOAuthArtifact(oauthUseAccess, jwt.MapClaims{
		"sub": sub,
		"aud": resource,
		"cid": clientIDHash(clientID),
		"exp": jwt.NewNumericDate(time.Now().Add(config.OAuthAccessTokenTTL)),
	})
	if err != nil {
		return TokenSet{}, err
	}
	refresh, err := signOAuthArtifact(oauthUseRefresh, jwt.MapClaims{
		"sub":      sub,
		"cid":      clientIDHash(clientID),
		"resource": resource,
		"exp":      jwt.NewNumericDate(time.Now().Add(config.OAuthRefreshTokenTTL)),
	})
	if err != nil {
		return TokenSet{}, err
	}
	return TokenSet{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int(config.OAuthAccessTokenTTL / time.Second),
		UserID:       userID,
	}, nil
}

// RefreshMcpTokens exchanges a refresh token for a new access and refresh pair
// (sliding expiry).
//
// LIMITATION: the design is stateless, so the old refresh token stays valid
// until it expires. There is no revocation and no refresh token reuse
// detection.
func RefreshMcpTokens(refreshToken, clientID string) (TokenSet, error) {
	claims, err := parseOAuthArtifact(refreshToken, oauthUseRefresh, true)
	if err != nil {
		return TokenSet{}, ErrOAuthInvalidGrant
	}
	if subtle.ConstantTimeCompare([]byte(claimString(claims, "cid")), []byte(clientIDHash(clientID))) != 1 {
		return TokenSet{}, ErrOAuthInvalidGrant
	}
	userID, err := claimUserID(claims)
	if err != nil {
		return TokenSet{}, ErrOAuthInvalidGrant
	}
	return IssueMcpTokens(userID, clientID, claimString(claims, "resource"))
}

// VerifyMcpAccessToken verifies an MCP access token: HS256, use=access,
// audience equal to the MCP resource, and a valid expiry. It never panics.
func VerifyMcpAccessToken(token string) (userID uint64, expiresAt time.Time, err error) {
	claims, err := parseOAuthArtifact(token, oauthUseAccess, true, jwt.WithAudience(config.McpResourceUrl))
	if err != nil {
		return 0, time.Time{}, err
	}
	userID, err = claimUserID(claims)
	if err != nil {
		return 0, time.Time{}, err
	}
	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil {
		return 0, time.Time{}, errors.New("token has no valid expiry")
	}
	return userID, exp.Time, nil
}

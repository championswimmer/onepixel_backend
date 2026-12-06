package security

import (
	"errors"
	"onepixel_backend/src/config"
	"onepixel_backend/src/db/models"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/samber/lo"
)

var SigningKey = []byte(config.JwtSigningKey)
var SigningMethod = jwt.SigningMethodHS256
var KeyDuration = config.JwtDurationDays

func CreateJWTFromUser(u *models.User) string {
	token := jwt.NewWithClaims(SigningMethod, jwt.MapClaims{
		"sub": strconv.Itoa(int(u.ID)),
		"iat": jwt.NewNumericDate(time.Now()),
		"exp": jwt.NewNumericDate(time.Now().AddDate(0, 0, KeyDuration)), // 7 days
	})

	return lo.Must(token.SignedString(SigningKey))
}

// ValidateJWT validates a REST API token and returns the user it was issued to.
// It only accepts HS256 tokens that carry a subject and an expiry, and rejects
// OAuth artifacts (tokens carrying an `aud` or `use` claim) so those can never
// be used against the REST API.
func ValidateJWT(t string) (*models.User, error) {
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(t, claims, func(token *jwt.Token) (interface{}, error) {
		return SigningKey, nil
	}, jwt.WithValidMethods([]string{SigningMethod.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if _, ok := claims["aud"]; ok {
		return nil, errors.New("token is not a REST API token")
	}
	if _, ok := claims["use"]; ok {
		return nil, errors.New("token is not a REST API token")
	}
	subject, err := claims.GetSubject()
	if err != nil || subject == "" {
		return nil, errors.New("token has no valid subject")
	}
	sub, err := strconv.ParseUint(subject, 10, 64)
	if err != nil {
		return nil, errors.New("token has no valid subject")
	}
	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil {
		return nil, errors.New("token has no valid expiry")
	}
	if exp.Before(time.Now()) {
		return nil, jwt.ErrTokenExpired
	}
	return &models.User{ID: sub}, nil
}

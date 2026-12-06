package config

import "time"

const (
	LOCALS_USER  = "user"
	LOCALS_ADMIN = "admin"
)

// OAuth artifact lifetimes
const (
	OAuthAccessTokenTTL  = 1 * time.Hour
	OAuthRefreshTokenTTL = 30 * 24 * time.Hour
	OAuthAuthCodeTTL     = 5 * time.Minute
)

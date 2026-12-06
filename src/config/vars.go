package config

import (
	"os"
	"strconv"

	"github.com/samber/lo"
)

var Env string

var DBLogging string
var DBDialect string
var DBUrl string
var UseFileDB bool
var CommonAppEventDB bool

var EventDBUrl string
var EventDBDialect string

var Port string
var MainHost string
var AdminHost string
var RedirUrlBase string

// AdminBaseUrl is the public origin of the admin app (also the OAuth issuer)
var AdminBaseUrl string

// McpResourceUrl is the canonical URI of the MCP resource server (the OAuth audience)
var McpResourceUrl string

var AdminApiKey string
var AdminUserEmail string

var JwtSigningKey string
var JwtDurationDays int

var PosthogApiKey string

var AllowedOrigins string

var StripeApiKey string
var StripeWebhookSecret string
var StripePortalConfigID string
var StripeTaxIdCollection bool
var DashboardUrl string

// should run after env.go#init as this `vars` is alphabetically after `env`
func init() {
	Env, _ = lo.Coalesce(
		os.Getenv("RAILWAY_ENVIRONMENT"),
		os.Getenv("ENV"),
		"local",
	)
	DBLogging = os.Getenv("DB_LOGGING")
	DBDialect = os.Getenv("DB_DIALECT")
	DBUrl, _ = lo.Coalesce(
		os.Getenv("DATABASE_PRIVATE_URL"),
		os.Getenv("DATABASE_URL"),
	)
	UseFileDB, _ = strconv.ParseBool(os.Getenv("USE_FILE_DB"))
	CommonAppEventDB, _ = strconv.ParseBool(os.Getenv("COMMON_APP_EVENT_DB"))

	EventDBDialect = os.Getenv("EVENTDB_DIALECT")
	if CommonAppEventDB {
		EventDBUrl = DBUrl
	} else {
		EventDBUrl, _ = lo.Coalesce(
			os.Getenv("EVENTDB_PRIVATE_URL"),
			os.Getenv("EVENTDB_URL"),
		)
	}
	Port = os.Getenv("PORT")
	MainHost = os.Getenv("MAIN_SITE_HOST")
	AdminHost = os.Getenv("ADMIN_SITE_HOST")
	RedirUrlBase = "http://" + MainHost + ":" + Port + "/"
	if Env == "production" {
		RedirUrlBase = "https://" + MainHost + "/"
	}
	AdminBaseUrl = "http://" + AdminHost + ":" + Port
	if Env == "production" {
		AdminBaseUrl = "https://" + AdminHost
	}
	McpResourceUrl = AdminBaseUrl + "/mcp"
	AdminApiKey = os.Getenv("ADMIN_API_KEY")
	AdminUserEmail = os.Getenv("ADMIN_USER_EMAIL")
	JwtSigningKey = os.Getenv("JWT_SIGNING_KEY")
	JwtDurationDays, _ = strconv.Atoi(os.Getenv("JWT_DURATION_DAYS"))
	PosthogApiKey = os.Getenv("POSTHOG_API_KEY")
	AllowedOrigins = os.Getenv("ALLOWED_ORIGINS") // P8bfd
	StripeApiKey, _ = lo.Coalesce(
		os.Getenv("STRIPE_BILLING_KEY"),
		os.Getenv("STRIPE_API_KEY"),
	)
	StripeWebhookSecret = os.Getenv("STRIPE_WEBHOOK_SECRET")
	StripePortalConfigID = os.Getenv("STRIPE_PORTAL_CONFIG_ID")
	StripeTaxIdCollection, _ = strconv.ParseBool(os.Getenv("STRIPE_TAX_ID_COLLECTION"))
	DashboardUrl, _ = lo.Coalesce(
		os.Getenv("DASHBOARD_URL"),
		"http://localhost:5173",
	)
}

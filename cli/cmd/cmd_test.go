package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"onepixel_backend/cli/internal/config"
	"onepixel_backend/cli/internal/version"
	"onepixel_backend/common/dtos"
)

func runCLI(t *testing.T, arg0 string, in string, args ...string) (string, string, error) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	var reader io.Reader = strings.NewReader(in)
	err := Execute(arg0, args, reader, &outBuf, &errBuf)
	return outBuf.String(), errBuf.String(), err
}

func TestDetectBinaryNameAndHelp(t *testing.T) {
	cases := []struct {
		arg0 string
		want string
	}{
		{"onepixel", "onepixel"},
		{"/usr/local/bin/onepixel", "onepixel"},
		{"onepixel.exe", "onepixel"},
		{"/usr/local/bin/1px", "1px"},
		{`C:\bin\1px.exe`, "1px"},
		{`C:\bin\1px.EXE`, "1px"},
		{`C:\bin\1PX.EXE`, "1px"},
		{"1px", "1px"},
	}

	for _, tc := range cases {
		assert.Equal(t, tc.want, detectBinaryName(tc.arg0), "arg0=%s", tc.arg0)
	}

	out, errOut, err := runCLI(t, "/usr/local/bin/1px", "", "--help")
	require.NoError(t, err)
	assert.Empty(t, errOut)
	assert.Contains(t, out, "1px [command]")
	assert.Contains(t, out, "1px manages shortened URLs")

	compOut, _, err := runCLI(t, "/usr/local/bin/1px", "", "completion", "bash")
	require.NoError(t, err)
	assert.Contains(t, compOut, "__1px_")
}

func TestEndToEndCLIWorkflow(t *testing.T) {
	const (
		testJWT      = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.supersecretjwtvalue"
		refreshedJWT = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.refreshedjwtvalue"
		testAdminKey = "adm-super-secret-key-9876"
	)

	var (
		lastLoginReq     dtos.LoginUserRequest
		lastCreateURLReq dtos.CreateUrlRequest
		lastUpdateURLReq dtos.UpdateUrlRequest
		lastSetTierReq   dtos.UpdateUserTierRequest
	)

	createdAt := time.Date(2026, 5, 1, 12, 30, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		tok := testJWT

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/users/login":
			require.NoError(t, json.NewDecoder(r.Body).Decode(&lastLoginReq))
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{
				ID:                 42,
				Email:              lastLoginReq.Email,
				Tier:               "pro",
				SubscriptionStatus: "active",
				CanCreateUrls:      true,
				CanUseGroups:       true,
				Limits: dtos.TierLimits{
					CanCreateUrls:      true,
					MaxTotalLinks:      1000,
					MaxLinksPerDay:     100,
					MaxLinksPerMinute:  10,
					MaxGroups:          5,
					MinGroupNameLength: 2,
				},
				Token: &tok,
			})

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/users/signup":
			var req dtos.CreateUserRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{
				ID:                 43,
				Email:              req.Email,
				Tier:               "free",
				SubscriptionStatus: "none",
				CanCreateUrls:      true,
				Token:              &tok,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/users/me":
			if r.Header.Get("Authorization") != "Bearer "+testJWT && r.Header.Get("Authorization") != "Bearer "+refreshedJWT {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(dtos.CreateErrorResponse(401, "unauthorized"))
				return
			}
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{
				ID:                 42,
				Email:              "alice@example.com",
				Tier:               "pro",
				SubscriptionStatus: "active",
				CanCreateUrls:      true,
				CanUseGroups:       true,
				Limits: dtos.TierLimits{
					CanCreateUrls:      true,
					MaxTotalLinks:      0,
					MaxLinksPerDay:     100,
					MaxLinksPerMinute:  10,
					MaxGroups:          5,
					MinGroupNameLength: 2,
				},
			})

		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/users/42":
			assert.Equal(t, "Bearer "+testJWT, r.Header.Get("Authorization"))
			var req dtos.UpdateUserRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			newTok := refreshedJWT
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{
				ID:                 42,
				Email:              "alice@example.com",
				Tier:               "pro",
				SubscriptionStatus: "active",
				Token:              &newTok,
			})

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/urls":
			assert.Equal(t, "Bearer "+testJWT, r.Header.Get("Authorization"))
			require.NoError(t, json.NewDecoder(r.Body).Decode(&lastCreateURLReq))
			_ = json.NewEncoder(w).Encode(dtos.UrlResponse{
				ShortURL:  "https://1px.li/abc123",
				LongURL:   lastCreateURLReq.LongUrl,
				CreatorID: 42,
				ShortCode: "abc123",
				CreatedAt: createdAt,
			})

		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/urls/launch26":
			assert.Equal(t, "Bearer "+testJWT, r.Header.Get("Authorization"))
			require.NoError(t, json.NewDecoder(r.Body).Decode(&lastCreateURLReq))
			_ = json.NewEncoder(w).Encode(dtos.UrlResponse{
				ShortURL:  "https://1px.li/launch26",
				LongURL:   lastCreateURLReq.LongUrl,
				CreatorID: 42,
				ShortCode: "launch26",
				CreatedAt: createdAt,
			})

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/urls/groups/teamA/shorten/roadmap":
			assert.Equal(t, "Bearer "+testJWT, r.Header.Get("Authorization"))
			require.NoError(t, json.NewDecoder(r.Body).Decode(&lastCreateURLReq))
			_ = json.NewEncoder(w).Encode(dtos.UrlResponse{
				ShortURL:  "https://1px.li/teamA/roadmap",
				LongURL:   lastCreateURLReq.LongUrl,
				CreatorID: 42,
				ShortCode: "roadmap",
				Group:     "teamA",
				CreatedAt: createdAt,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/urls":
			_ = json.NewEncoder(w).Encode([]dtos.UrlResponse{
				{
					ShortURL:  "https://1px.li/abc123",
					LongURL:   "https://example.com/one",
					CreatorID: 42,
					ShortCode: "abc123",
					CreatedAt: createdAt,
				},
				{
					ShortURL:  "https://1px.li/teamA/roadmap",
					LongURL:   "https://example.com/roadmap",
					CreatorID: 42,
					ShortCode: "roadmap",
					Group:     "teamA",
					CreatedAt: createdAt,
				},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/urls/launch26":
			_ = json.NewEncoder(w).Encode(dtos.UrlInfoResponse{
				LongURL:  "https://example.com/launch",
				HitCount: 7,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/urls/groups/teamA/roadmap":
			_ = json.NewEncoder(w).Encode(dtos.UrlInfoResponse{
				LongURL:  "https://example.com/roadmap",
				HitCount: 19,
			})

		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/urls/groups/teamA/roadmap":
			assert.Equal(t, "Bearer "+testJWT, r.Header.Get("Authorization"))
			require.NoError(t, json.NewDecoder(r.Body).Decode(&lastUpdateURLReq))
			_ = json.NewEncoder(w).Encode(dtos.UrlResponse{
				ShortURL:  "https://1px.li/teamA/roadmap",
				LongURL:   lastUpdateURLReq.LongUrl,
				CreatorID: 42,
				ShortCode: "roadmap",
				Group:     "teamA",
				CreatedAt: createdAt,
			})

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/urls/groups":
			var req dtos.CreateUrlGroupRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			_ = json.NewEncoder(w).Encode(dtos.UrlGroupResponse{
				ShortPath: req.ShortPath,
				CreatorID: 42,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/urls/groups":
			_ = json.NewEncoder(w).Encode([]dtos.UrlGroupResponse{
				{ShortPath: "teamA", CreatorID: 42},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/stats":
			assert.Equal(t, "Bearer "+testJWT, r.Header.Get("Authorization"))
			_ = json.NewEncoder(w).Encode([]dtos.EventRedirectCountView{
				{ShortURL: "https://1px.li/low", Redirects: 2},
				{ShortURL: "https://1px.li/b-tie", Redirects: 10},
				{ShortURL: "https://1px.li/a-tie", Redirects: 10},
				{ShortURL: "https://1px.li/top", Redirects: 50},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/billing/plans":
			_ = json.NewEncoder(w).Encode(dtos.PlansResponse{
				TrialPeriodDays: 30,
				Plans: []dtos.PlanOptionResponse{
					{
						Key:        "pro_yearly",
						Tier:       "pro",
						Name:       "onepixel Pro",
						Currency:   "usd",
						UnitAmount: 1000,
						Interval:   "year",
						Limits: dtos.TierLimits{
							CanCreateUrls:  true,
							MaxTotalLinks:  1000,
							MaxLinksPerDay: 100,
							MaxGroups:      5,
						},
					},
				},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/billing/checkout-session":
			assert.Equal(t, "Bearer "+testJWT, r.Header.Get("Authorization"))
			var req dtos.CreateCheckoutSessionRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			_ = json.NewEncoder(w).Encode(dtos.CheckoutSessionResponse{
				URL:       "https://checkout.stripe.com/c/pay/cs_test_1",
				SessionID: "cs_test_1",
			})

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/billing/portal-session":
			assert.Equal(t, "Bearer "+testJWT, r.Header.Get("Authorization"))
			_ = json.NewEncoder(w).Encode(dtos.PortalSessionResponse{
				URL: "https://billing.stripe.com/p/session/bps_test_1",
			})

		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/users":
			assert.Equal(t, testAdminKey, r.Header.Get("X-API-Key"))
			var req dtos.CreateUserRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			createdTok := "created-user-secret-jwt"
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{
				ID:    99,
				Email: req.Email,
				Tier:  "free",
				Token: &createdTok,
			})

		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/users/99/tier":
			assert.Equal(t, testAdminKey, r.Header.Get("X-API-Key"))
			require.NoError(t, json.NewDecoder(r.Body).Decode(&lastSetTierReq))
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{
				ID:    99,
				Email: "bob@example.com",
				Tier:  lastSetTierReq.Tier,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/users/99":
			assert.Equal(t, testAdminKey, r.Header.Get("X-API-Key"))
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{
				ID:                 99,
				Email:              "bob@example.com",
				Tier:               "max",
				SubscriptionStatus: "active",
				CanCreateUrls:      true,
				CanUseGroups:       true,
			})

		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(dtos.CreateErrorResponse(404, "not found: "+r.Method+" "+r.URL.Path))
		}
	}))
	defer srv.Close()

	cfgPath := filepath.Join(t.TempDir(), "nested", "config.json")

	// Clear env vars that might interfere from developer shell.
	t.Setenv("ONEPIXEL_API_URL", "")
	t.Setenv("ONEPIXEL_TOKEN", "")
	t.Setenv("ONEPIXEL_API_KEY", "")
	t.Setenv("ONEPIXEL_CONFIG", "")

	// 1. stats while logged out must fail with helpful login error (never panic/hit server).
	_, _, err := runCLI(t, "1px", "", "--config", cfgPath, "--api-url", srv.URL, "stats")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not logged in; run '1px login'")

	// 2. login via flags and verify config file written with 0600 permissions.
	out, _, err := runCLI(t, "1px", "", "--config", cfgPath, "--api-url", srv.URL, "login", "--email", "alice@example.com", "--password", "secret123")
	require.NoError(t, err)
	assert.Equal(t, "alice@example.com", lastLoginReq.Email)
	assert.Equal(t, "secret123", lastLoginReq.Password)
	assert.Contains(t, out, "Logged in as alice@example.com (tier: pro)")

	info, err := os.Stat(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	savedCfg, err := config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, testJWT, savedCfg.Token)
	assert.Equal(t, srv.URL, savedCfg.APIURL)
	assert.Equal(t, uint64(42), savedCfg.UserID)

	// 3. whoami
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "whoami")
	require.NoError(t, err)
	assert.Contains(t, out, "alice@example.com")
	assert.Contains(t, out, "unlimited")

	// 4. shorten: random, custom, grouped, -q, --json
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "shorten", "https://example.com/one")
	require.NoError(t, err)
	assert.Contains(t, out, "https://1px.li/abc123")
	assert.Contains(t, out, "-> https://example.com/one")

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "shorten", "-q", "https://example.com/launch", "launch26")
	require.NoError(t, err)
	assert.Equal(t, "https://1px.li/launch26\n", out)

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "shorten", "--json", "-g", "teamA", "-c", "roadmap", "https://example.com/roadmap")
	require.NoError(t, err)
	var shortenJSON dtos.UrlResponse
	require.NoError(t, json.Unmarshal([]byte(out), &shortenJSON))
	assert.Equal(t, "teamA", shortenJSON.Group)
	assert.Equal(t, "roadmap", shortenJSON.ShortCode)

	// 5. urls list (--group, -q)
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "urls", "list", "--group", "teamA", "-q")
	require.NoError(t, err)
	assert.Equal(t, "https://1px.li/teamA/roadmap\n", out)

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "ls")
	require.NoError(t, err)
	assert.Contains(t, out, "https://1px.li/abc123")
	assert.Contains(t, out, "https://1px.li/teamA/roadmap")

	// 6. urls get (code, group/code, full URL) — public, no auth required!
	out, _, err = runCLI(t, "1px", "", "--api-url", srv.URL, "urls", "get", "launch26")
	require.NoError(t, err)
	assert.Contains(t, out, "https://example.com/launch")
	assert.Contains(t, out, "7")

	out, _, err = runCLI(t, "1px", "", "--api-url", srv.URL, "info", "teamA/roadmap")
	require.NoError(t, err)
	assert.Contains(t, out, "https://example.com/roadmap")
	assert.Contains(t, out, "19")

	out, _, err = runCLI(t, "1px", "", "--api-url", srv.URL, "urls", "get", "-q", "https://1px.li/teamA/roadmap")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/roadmap\n", out)

	// 7. urls update
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "urls", "update", "teamA/roadmap", "https://example.com/roadmap-v2")
	require.NoError(t, err)
	assert.Equal(t, "https://example.com/roadmap-v2", lastUpdateURLReq.LongUrl)
	assert.Contains(t, out, "https://1px.li/teamA/roadmap")

	// 8. groups create & list
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "groups", "create", "teamA")
	require.NoError(t, err)
	assert.Contains(t, out, "Created group teamA")

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "groups", "list")
	require.NoError(t, err)
	assert.Contains(t, out, "teamA")

	// 9. stats sorted by redirects desc then short URL asc
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "stats", "-q")
	require.NoError(t, err)
	expectedStats := "https://1px.li/top\t50\nhttps://1px.li/a-tie\t10\nhttps://1px.li/b-tie\t10\nhttps://1px.li/low\t2\n"
	assert.Equal(t, expectedStats, out)

	// 10. billing plans (public), checkout, portal
	out, _, err = runCLI(t, "1px", "", "--api-url", srv.URL, "billing", "plans")
	require.NoError(t, err)
	assert.Contains(t, out, "Trial period: 30 days")
	assert.Contains(t, out, "pro_yearly")
	assert.Contains(t, out, "$10.00")

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "billing", "checkout", "-q", "pro_yearly")
	require.NoError(t, err)
	assert.Equal(t, "https://checkout.stripe.com/c/pay/cs_test_1\n", out)

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "billing", "portal", "-q")
	require.NoError(t, err)
	assert.Equal(t, "https://billing.stripe.com/p/session/bps_test_1\n", out)

	// 11. admin commands (including verifying --json does not leak newly created user JWT)
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "--api-key", testAdminKey, "admin", "create-user", "--email", "bob@example.com", "--password", "strongpass1")
	require.NoError(t, err)
	assert.Contains(t, out, "Created user 99 (bob@example.com")

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "--api-key", testAdminKey, "admin", "create-user", "--json", "--email", "bob2@example.com", "--password", "strongpass1")
	require.NoError(t, err)
	assert.NotContains(t, out, "created-user-secret-jwt")
	assert.Contains(t, out, `"email": "bob2@example.com"`)

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "--api-key", testAdminKey, "admin", "set-tier", "99", "max")
	require.NoError(t, err)
	assert.Equal(t, "max", lastSetTierReq.Tier)
	assert.Contains(t, out, "tier to max")

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "--api-key", testAdminKey, "admin", "get-user", "99")
	require.NoError(t, err)
	assert.Contains(t, out, "bob@example.com")

	// 12. config show (never exposes raw token/api_key) and config set-url
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "--api-key", testAdminKey, "config", "show")
	require.NoError(t, err)
	assert.NotContains(t, out, testJWT)
	assert.NotContains(t, out, testAdminKey)
	assert.Contains(t, out, "set (***")

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "--api-key", testAdminKey, "config", "show", "--json")
	require.NoError(t, err)
	assert.NotContains(t, out, testJWT)
	assert.NotContains(t, out, testAdminKey)

	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "config", "set-url", "https://custom.example.com/")
	require.NoError(t, err)
	assert.Contains(t, out, "https://custom.example.com")

	// Restore srv.URL for token-only / password tests below.
	_, _, err = runCLI(t, "1px", "", "--config", cfgPath, "config", "set-url", srv.URL)
	require.NoError(t, err)

	// 13. auth password refreshes token
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "auth", "password", "--password-stdin")
	// Empty stdin should error
	require.Error(t, err)

	out, _, err = runCLI(t, "1px", "newstrongpass\n", "--config", cfgPath, "auth", "password", "--password-stdin")
	require.NoError(t, err)
	assert.Contains(t, out, "Password updated")
	savedCfg, err = config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, refreshedJWT, savedCfg.Token)

	// 14. logout clears token and subsequent whoami fails with helpful login message
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "logout")
	require.NoError(t, err)
	assert.Contains(t, out, "Logged out.")

	_, _, err = runCLI(t, "1px", "", "--config", cfgPath, "whoami")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not logged in; run '1px login'")

	// 15. login --token <jwt> validates via GetMe and saves to config
	out, _, err = runCLI(t, "1px", "", "--config", cfgPath, "--token", testJWT, "login", "--token-only")
	require.NoError(t, err)
	assert.Contains(t, out, "Logged in as alice@example.com")
	savedCfg, err = config.Load(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, testJWT, savedCfg.Token)

	// 16. signup via stdin
	out, _, err = runCLI(t, "1px", "charlie@example.com\ncharliepass1\n", "--config", cfgPath, "signup")
	require.NoError(t, err)
	assert.Contains(t, out, "Signed up and logged in as charlie@example.com")

	// 17. version
	out, _, err = runCLI(t, "1px", "", "version")
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(out, "1px "+version.Version))
}

func TestValidationErrors(t *testing.T) {
	t.Setenv("ONEPIXEL_API_URL", "")
	t.Setenv("ONEPIXEL_TOKEN", "")
	t.Setenv("ONEPIXEL_API_KEY", "")
	cfgPath := filepath.Join(t.TempDir(), "config.json")

	// Both positional shortcode and --code
	_, _, err := runCLI(t, "onepixel", "", "--config", cfgPath, "--token", "tok", "shorten", "-c", "abc", "https://example.com", "xyz")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot specify both")

	// Invalid short code
	_, _, err = runCLI(t, "onepixel", "", "--config", cfgPath, "--token", "tok", "shorten", "https://example.com", "bad/code")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid short code")

	// Invalid group name starting with 0
	_, _, err = runCLI(t, "onepixel", "", "--config", cfgPath, "--token", "tok", "groups", "create", "0team")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid group name")

	// Invalid tier
	_, _, err = runCLI(t, "onepixel", "", "--config", cfgPath, "--api-key", "key", "admin", "set-tier", "1", "enterprise")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid tier")

	// Missing admin key
	_, _, err = runCLI(t, "onepixel", "", "--config", cfgPath, "admin", "get-user", "1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "admin API key required")

	// Invalid config set-url
	_, _, err = runCLI(t, "onepixel", "", "--config", cfgPath, "config", "set-url", "ftp://example.com")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid API URL")

	// Signup password too short
	_, _, err = runCLI(t, "onepixel", "", "--config", cfgPath, "signup", "-e", "a@b.com", "-p", "short")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least 8 characters")
}

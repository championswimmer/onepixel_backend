package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"onepixel_backend/cli/internal/version"
	"onepixel_backend/common/dtos"
)

func TestNewClient_DefaultsAndBaseURLTrim(t *testing.T) {
	c1 := NewClient("", "tok", "key")
	assert.Equal(t, defaultBaseURL, c1.BaseURL)
	assert.Equal(t, "tok", c1.Token)
	assert.Equal(t, "key", c1.APIKey)
	assert.Equal(t, "onepixel-cli/"+version.Version, c1.UserAgent)
	require.NotNil(t, c1.HTTP)
	assert.Equal(t, 30*time.Second, c1.HTTP.Timeout)

	c2 := NewClient("https://api.example.com///", "", "")
	assert.Equal(t, "https://api.example.com", c2.BaseURL)
}

func TestClient_AuthHeadersAndBearerPrefixStripping(t *testing.T) {
	tests := []struct {
		name       string
		token      string
		apiKey     string
		wantAuth   string
		wantAPIKey string
	}{
		{
			name:       "plain token ignores api key on user endpoint",
			token:      "jwt-123",
			apiKey:     "admin-key",
			wantAuth:   "Bearer jwt-123",
			wantAPIKey: "",
		},
		{
			name:     "strips Bearer prefix",
			token:    "Bearer jwt-456",
			wantAuth: "Bearer jwt-456",
		},
		{
			name:     "strips lowercase bearer prefix",
			token:    "bearer jwt-789",
			wantAuth: "Bearer jwt-789",
		},
		{
			name:   "no credentials",
			token:  "",
			apiKey: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "application/json", r.Header.Get("Accept"))
				assert.Equal(t, "onepixel-cli/"+version.Version, r.Header.Get("User-Agent"))
				assert.Equal(t, tc.wantAuth, r.Header.Get("Authorization"))
				assert.Equal(t, tc.wantAPIKey, r.Header.Get("X-API-Key"))
				assert.Empty(t, r.Header.Get("Content-Type"))

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":1,"email":"a@b.com"}`))
			}))
			defer srv.Close()

			c := NewClient(srv.URL, tc.token, tc.apiKey)
			_, err := c.GetMe(context.Background())
			require.NoError(t, err)
		})
	}
}

func TestClient_UserEndpoints(t *testing.T) {
	ctx := context.Background()

	t.Run("Login", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/v1/users/login", r.URL.Path)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

			var req dtos.LoginUserRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			assert.Equal(t, "u@example.com", req.Email)
			assert.Equal(t, "pw123456", req.Password)

			tok := "jwt-login"
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{ID: 1, Email: req.Email, Token: &tok})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "", "")
		resp, err := c.Login(ctx, "u@example.com", "pw123456")
		require.NoError(t, err)
		assert.Equal(t, uint64(1), resp.ID)
		require.NotNil(t, resp.Token)
		assert.Equal(t, "jwt-login", *resp.Token)
	})

	t.Run("Signup", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/v1/users/signup", r.URL.Path)

			var req dtos.CreateUserRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			assert.Equal(t, "new@example.com", req.Email)
			assert.Equal(t, "pw123456", req.Password)

			tok := "jwt-signup"
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{ID: 2, Email: req.Email, Token: &tok})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "", "")
		resp, err := c.Signup(ctx, "new@example.com", "pw123456")
		require.NoError(t, err)
		assert.Equal(t, uint64(2), resp.ID)
	})

	t.Run("GetMe", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/api/v1/users/me", r.URL.Path)
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{ID: 3, Email: "me@example.com", Tier: "pro"})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok", "")
		resp, err := c.GetMe(ctx)
		require.NoError(t, err)
		assert.Equal(t, "pro", resp.Tier)
	})

	t.Run("GetUser", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/api/v1/users/42", r.URL.Path)
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{ID: 42, Email: "u42@example.com"})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok", "")
		resp, err := c.GetUser(ctx, 42)
		require.NoError(t, err)
		assert.Equal(t, uint64(42), resp.ID)
	})

	t.Run("UpdatePassword", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPatch, r.Method)
			assert.Equal(t, "/api/v1/users/42", r.URL.Path)

			var req dtos.UpdateUserRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			assert.Equal(t, "newpass123", req.Password)

			tok := "refreshed"
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{ID: 42, Token: &tok})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok", "")
		resp, err := c.UpdatePassword(ctx, 42, "newpass123")
		require.NoError(t, err)
		require.NotNil(t, resp.Token)
		assert.Equal(t, "refreshed", *resp.Token)
	})

	t.Run("AdminCreateUser", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/v1/users", r.URL.Path)
			assert.Equal(t, "adm-key", r.Header.Get("X-API-Key"))

			var req dtos.CreateUserRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			assert.Equal(t, "adm@example.com", req.Email)
			assert.Equal(t, "pw", req.Password)

			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{ID: 9, Email: req.Email})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "", "adm-key")
		resp, err := c.AdminCreateUser(ctx, "adm@example.com", "pw")
		require.NoError(t, err)
		assert.Equal(t, uint64(9), resp.ID)
	})

	t.Run("AdminSetUserTier", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPatch, r.Method)
			assert.Equal(t, "/api/v1/users/9/tier", r.URL.Path)
			assert.Equal(t, "adm-key", r.Header.Get("X-API-Key"))

			var req dtos.UpdateUserTierRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			assert.Equal(t, "max", req.Tier)

			_ = json.NewEncoder(w).Encode(dtos.UserResponse{ID: 9, Tier: "max"})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "", "adm-key")
		resp, err := c.AdminSetUserTier(ctx, 9, "max")
		require.NoError(t, err)
		assert.Equal(t, "max", resp.Tier)
	})
}

func TestClient_URLEndpoints(t *testing.T) {
	ctx := context.Background()

	t.Run("ListURLs without and with adminUserID", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/api/v1/urls", r.URL.Path)
			if r.URL.RawQuery == "" {
				_ = json.NewEncoder(w).Encode([]dtos.UrlResponse{{ShortCode: "abc123"}})
				return
			}
			assert.Equal(t, "userid=77", r.URL.RawQuery)
			_ = json.NewEncoder(w).Encode([]dtos.UrlResponse{{ShortCode: "xyz789", CreatorID: 77}})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok", "")
		urls, err := c.ListURLs(ctx, nil)
		require.NoError(t, err)
		require.Len(t, urls, 1)
		assert.Equal(t, "abc123", urls[0].ShortCode)

		uid := uint64(77)
		cAdmin := NewClient(srv.URL, "", "adm")
		urlsAdmin, err := cAdmin.ListURLs(ctx, &uid)
		require.NoError(t, err)
		require.Len(t, urlsAdmin, 1)
		assert.Equal(t, uint64(77), urlsAdmin[0].CreatorID)
	})

	t.Run("CreateURL all 4 route combinations and path escaping", func(t *testing.T) {
		cases := []struct {
			name       string
			group      string
			shortCode  string
			wantMethod string
			wantURI    string
		}{
			{
				name:       "random default group",
				wantMethod: http.MethodPost,
				wantURI:    "/api/v1/urls",
			},
			{
				name:       "custom default group",
				shortCode:  "my-code",
				wantMethod: http.MethodPut,
				wantURI:    "/api/v1/urls/my-code",
			},
			{
				name:       "random in group",
				group:      "teamA",
				wantMethod: http.MethodPost,
				wantURI:    "/api/v1/urls/groups/teamA/shorten",
			},
			{
				name:       "custom in group with escaping",
				group:      "team A",
				shortCode:  "code/1",
				wantMethod: http.MethodPost,
				wantURI:    "/api/v1/urls/groups/team%20A/shorten/code%2F1",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					assert.Equal(t, tc.wantMethod, r.Method)
					assert.Equal(t, tc.wantURI, r.RequestURI)

					var req dtos.CreateUrlRequest
					require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
					assert.Equal(t, "https://example.org", req.LongUrl)

					w.WriteHeader(http.StatusCreated)
					_ = json.NewEncoder(w).Encode(dtos.UrlResponse{
						ShortCode: tc.shortCode,
						Group:     tc.group,
						LongURL:   req.LongUrl,
					})
				}))
				defer srv.Close()

				c := NewClient(srv.URL, "tok", "")
				resp, err := c.CreateURL(ctx, "https://example.org", tc.shortCode, tc.group)
				require.NoError(t, err)
				assert.Equal(t, "https://example.org", resp.LongURL)
			})
		}
	})

	t.Run("GetURLInfo ungrouped and grouped", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			switch r.RequestURI {
			case "/api/v1/urls/abc":
				_ = json.NewEncoder(w).Encode(dtos.UrlInfoResponse{LongURL: "https://one.test", HitCount: 5})
			case "/api/v1/urls/groups/team%20A/sub%2F1":
				_ = json.NewEncoder(w).Encode(dtos.UrlInfoResponse{LongURL: "https://two.test", HitCount: 9})
			default:
				t.Fatalf("unexpected URI: %s", r.RequestURI)
			}
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "", "")
		info1, err := c.GetURLInfo(ctx, "", "abc")
		require.NoError(t, err)
		assert.Equal(t, int64(5), info1.HitCount)

		info2, err := c.GetURLInfo(ctx, "team A", "sub/1")
		require.NoError(t, err)
		assert.Equal(t, int64(9), info2.HitCount)
	})

	t.Run("UpdateURL ungrouped and grouped", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPatch, r.Method)
			var req dtos.UpdateUrlRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			assert.Equal(t, "https://updated.example.com", req.LongUrl)

			switch r.RequestURI {
			case "/api/v1/urls/abc":
				_ = json.NewEncoder(w).Encode(dtos.UrlResponse{ShortCode: "abc", LongURL: req.LongUrl})
			case "/api/v1/urls/groups/teamA/abc":
				_ = json.NewEncoder(w).Encode(dtos.UrlResponse{Group: "teamA", ShortCode: "abc", LongURL: req.LongUrl})
			default:
				t.Fatalf("unexpected URI: %s", r.RequestURI)
			}
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok", "")
		r1, err := c.UpdateURL(ctx, "", "abc", "https://updated.example.com")
		require.NoError(t, err)
		assert.Equal(t, "https://updated.example.com", r1.LongURL)

		r2, err := c.UpdateURL(ctx, "teamA", "abc", "https://updated.example.com")
		require.NoError(t, err)
		assert.Equal(t, "teamA", r2.Group)
	})
}

func TestClient_GroupStatsAndBillingEndpoints(t *testing.T) {
	ctx := context.Background()

	t.Run("ListGroups", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/api/v1/urls/groups", r.URL.Path)
			_ = json.NewEncoder(w).Encode([]dtos.UrlGroupResponse{{ShortPath: "docs", CreatorID: 1}})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok", "")
		groups, err := c.ListGroups(ctx)
		require.NoError(t, err)
		require.Len(t, groups, 1)
		assert.Equal(t, "docs", groups[0].ShortPath)
	})

	t.Run("CreateGroup", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/v1/urls/groups", r.URL.Path)
			body, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			assert.Contains(t, string(body), `"short_path":"teamX"`)
			assert.Contains(t, string(body), `"creator_id":15`)

			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(dtos.UrlGroupResponse{ShortPath: "teamX", CreatorID: 15})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "", "adm-key")
		grp, err := c.CreateGroup(ctx, "teamX", 15)
		require.NoError(t, err)
		assert.Equal(t, "teamX", grp.ShortPath)
		assert.Equal(t, uint64(15), grp.CreatorID)
	})

	t.Run("GetStats", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/api/v1/stats", r.URL.Path)
			_ = json.NewEncoder(w).Encode([]dtos.EventRedirectCountView{{Redirects: 42, ShortURL: "abc123"}})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok", "")
		stats, err := c.GetStats(ctx)
		require.NoError(t, err)
		require.Len(t, stats, 1)
		assert.Equal(t, uint64(42), stats[0].Redirects)
		assert.Equal(t, "abc123", stats[0].ShortURL)
	})

	t.Run("GetPlans", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/api/v1/billing/plans", r.URL.Path)
			_ = json.NewEncoder(w).Encode(dtos.PlansResponse{
				TrialPeriodDays: 30,
				Plans: []dtos.PlanOptionResponse{
					{Key: "pro_yearly", Tier: "pro", UnitAmount: 1000},
				},
			})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "", "")
		plans, err := c.GetPlans(ctx)
		require.NoError(t, err)
		assert.Equal(t, int64(30), plans.TrialPeriodDays)
		require.Len(t, plans.Plans, 1)
		assert.Equal(t, "pro_yearly", plans.Plans[0].Key)
	})

	t.Run("CreateCheckoutSession", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/v1/billing/checkout-session", r.URL.Path)

			var req dtos.CreateCheckoutSessionRequest
			require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
			assert.Equal(t, "pro_yearly", req.PriceKey)

			_ = json.NewEncoder(w).Encode(dtos.CheckoutSessionResponse{
				URL:       "https://checkout.stripe.com/pay/cs_123",
				SessionID: "cs_123",
			})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok", "")
		resp, err := c.CreateCheckoutSession(ctx, "pro_yearly")
		require.NoError(t, err)
		assert.Equal(t, "cs_123", resp.SessionID)
	})

	t.Run("CreatePortalSession", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/v1/billing/portal-session", r.URL.Path)
			_ = json.NewEncoder(w).Encode(dtos.PortalSessionResponse{
				URL: "https://billing.stripe.com/p/session/bps_123",
			})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "tok", "")
		resp, err := c.CreatePortalSession(ctx)
		require.NoError(t, err)
		assert.Equal(t, "https://billing.stripe.com/p/session/bps_123", resp.URL)
	})
}

func TestClient_ErrorDecoding(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		wantMsg    string
	}{
		{
			name:       "401 middleware JSON without status field",
			statusCode: http.StatusUnauthorized,
			body:       `{"message":"missing or malformed JWT"}`,
			wantMsg:    "missing or malformed JWT",
		},
		{
			name:       "402 ErrorResponse",
			statusCode: http.StatusPaymentRequired,
			body:       `{"status":402,"message":"Account is read-only"}`,
			wantMsg:    "Account is read-only",
		},
		{
			name:       "409 ErrorResponse",
			statusCode: http.StatusConflict,
			body:       `{"status":409,"message":"Shortcode already exists"}`,
			wantMsg:    "Shortcode already exists",
		},
		{
			name:       "422 ErrorResponse",
			statusCode: http.StatusUnprocessableEntity,
			body:       `{"status":422,"message":"long_url is required"}`,
			wantMsg:    "long_url is required",
		},
		{
			name:       "429 ErrorResponse",
			statusCode: http.StatusTooManyRequests,
			body:       `{"status":429,"message":"Tier link rate limit reached"}`,
			wantMsg:    "Tier link rate limit reached",
		},
		{
			name:       "non-JSON 502 Bad Gateway",
			statusCode: http.StatusBadGateway,
			body:       "  <html>502 Bad Gateway</html> \n",
			wantMsg:    "<html>502 Bad Gateway</html>",
		},
		{
			name:       "empty body falls back to HTTP status text",
			statusCode: http.StatusInternalServerError,
			body:       "",
			wantMsg:    "Internal Server Error",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.statusCode)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()

			c := NewClient(srv.URL, "tok", "")
			_, err := c.GetMe(context.Background())
			require.Error(t, err)

			var apiErr *APIError
			require.True(t, errors.As(err, &apiErr))
			assert.Equal(t, tc.statusCode, apiErr.StatusCode)
			assert.Equal(t, tc.wantMsg, apiErr.Message)
			assert.True(t, strings.Contains(apiErr.Error(), tc.wantMsg))
			assert.Contains(t, apiErr.Error(), "api error (")
		})
	}
}

func TestClient_AuthIsolationAndRedirects(t *testing.T) {
	ctx := context.Background()

	t.Run("public endpoints omit both JWT and X-API-Key", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Empty(t, r.Header.Get("Authorization"))
			assert.Empty(t, r.Header.Get("X-API-Key"))
			switch r.URL.Path {
			case "/api/v1/users/login":
				_ = json.NewEncoder(w).Encode(dtos.UserResponse{ID: 1})
			case "/api/v1/billing/plans":
				_ = json.NewEncoder(w).Encode(dtos.PlansResponse{})
			default:
				_ = json.NewEncoder(w).Encode(dtos.UrlInfoResponse{LongURL: "https://example.com"})
			}
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "secret-jwt", "secret-admin-key")
		_, err := c.Login(ctx, "a@b.com", "pw")
		require.NoError(t, err)
		_, err = c.GetPlans(ctx)
		require.NoError(t, err)
		_, err = c.GetURLInfo(ctx, "", "abc")
		require.NoError(t, err)
	})

	t.Run("ListURLs prefers JWT over X-API-Key when adminUserID is nil", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "Bearer secret-jwt", r.Header.Get("Authorization"))
			assert.Empty(t, r.Header.Get("X-API-Key"))
			_ = json.NewEncoder(w).Encode([]dtos.UrlResponse{})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "secret-jwt", "secret-admin-key")
		_, err := c.ListURLs(ctx, nil)
		require.NoError(t, err)
	})

	t.Run("AdminCreateUser sends X-API-Key only", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Empty(t, r.Header.Get("Authorization"))
			assert.Equal(t, "secret-admin-key", r.Header.Get("X-API-Key"))
			_ = json.NewEncoder(w).Encode(dtos.UserResponse{ID: 2})
		}))
		defer srv.Close()

		c := NewClient(srv.URL, "secret-jwt", "secret-admin-key")
		_, err := c.AdminCreateUser(ctx, "u@example.com", "pw123456")
		require.NoError(t, err)
	})

	t.Run("GetStats rejects empty token client-side", func(t *testing.T) {
		c := NewClient("https://onepixel.link", "Bearer ", "")
		_, err := c.GetStats(ctx)
		require.Error(t, err)
		var apiErr *APIError
		require.True(t, errors.As(err, &apiErr))
		assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
	})

	t.Run("refuses HTTP redirects so credentials cannot leak cross-origin", func(t *testing.T) {
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("redirect target must never be contacted")
		}))
		defer target.Close()

		redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
		}))
		defer redir.Close()

		c := NewClient(redir.URL, "", "secret-admin-key")
		_, err := c.AdminCreateUser(ctx, "a@b.com", "pw123456")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unexpected HTTP redirect")
	})
}

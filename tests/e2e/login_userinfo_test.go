package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"onepixel_backend/src/config"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/utils/applogger"
	"onepixel_backend/tests"
	"strconv"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
)

func TestUsersRoute_LoginUser(t *testing.T) {
	// ---- REGISTER USER
	responseBody := tests.TestUtil_CreateUser(t, "user51341@test.com", "123456")

	// ---- LOGIN USER

	reqBody := []byte(`{"email": "user51341@test.com" , "password": "123456"}`)

	req := httptest.NewRequest("POST", "/api/v1/users/login", bytes.NewBuffer(reqBody))
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")

	resp := lo.Must(tests.App.Test(req))

	assert.Equal(t, 200, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Error reading response body: %v", err)
	}
	if err := json.Unmarshal(body, &responseBody); err != nil {
		t.Fatalf("Error unmarshalling response body: %v", err)
	}

	assert.NotNil(t, *responseBody.Token)
	applogger.Info(*responseBody.Token)
}

func TestUsersRoute_GetUserInfoUnauthorized(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/v1/users/1", nil)
	resp := lo.Must(tests.App.Test(req))
	assert.Equal(t, 401, resp.StatusCode)
}

func TestUsersRoute_GetUserInfoUnauthorizedInvalidJWT(t *testing.T) {
	req := httptest.NewRequest("GET", "/api/v1/users/1", nil)
	req.Header.Set("Authorization", "xxxxxxxx")
	resp := lo.Must(tests.App.Test(req))
	assert.Equal(t, 401, resp.StatusCode)
}

func TestUsersRoute_GetUserInfo(t *testing.T) {
	created := tests.TestUtil_CreateUser(t, "userinfo-self@test.com", "123456")
	other := tests.TestUtil_CreateUser(t, "userinfo-other@test.com", "123456")

	req := httptest.NewRequest("GET", "/api/v1/users/"+strconv.FormatUint(created.ID, 10), nil)
	req.Header.Set("Authorization", "Bearer "+*created.Token)
	resp := lo.Must(tests.App.Test(req))
	assert.Equal(t, 200, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	assert.NoError(t, err)
	var userResp dtos.UserResponse
	assert.NoError(t, json.Unmarshal(body, &userResp))

	assert.Equal(t, created.ID, userResp.ID)
	assert.Equal(t, "userinfo-self@test.com", userResp.Email)
	assert.Equal(t, "free", userResp.Tier)
	assert.Equal(t, "none", userResp.SubscriptionStatus)
	assert.False(t, userResp.HasPaymentMethod)
	assert.False(t, userResp.HasBillingAccount)
	assert.Equal(t, "none", userResp.BillingRiskFlag)
	assert.False(t, userResp.CanCreateUrls)
	assert.False(t, userResp.CanUseGroups)
	assert.False(t, userResp.Limits.CanCreateUrls)
	assert.Nil(t, userResp.Token)

	// Accessing another user's ID returns 403
	forbiddenReq := httptest.NewRequest("GET", "/api/v1/users/"+strconv.FormatUint(other.ID, 10), nil)
	forbiddenReq.Header.Set("Authorization", "Bearer "+*created.Token)
	forbiddenResp := lo.Must(tests.App.Test(forbiddenReq))
	assert.Equal(t, 403, forbiddenResp.StatusCode)

	// Admin querying nonexistent user returns 404
	notFoundReq := httptest.NewRequest("GET", "/api/v1/users/9999999", nil)
	notFoundReq.Header.Set("X-API-Key", config.AdminApiKey)
	notFoundResp := lo.Must(tests.App.Test(notFoundReq))
	assert.Equal(t, 404, notFoundResp.StatusCode)

	// PATCH another user returns 403
	patchReq := httptest.NewRequest("PATCH", "/api/v1/users/"+strconv.FormatUint(other.ID, 10), bytes.NewBufferString(`{"password":"newpassword123"}`))
	patchReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	patchReq.Header.Set("Authorization", "Bearer "+*created.Token)
	patchResp := lo.Must(tests.App.Test(patchReq))
	assert.Equal(t, 403, patchResp.StatusCode)
}

func TestUsersRoute_SignupAndMe(t *testing.T) {
	// Invalid email -> 422
	badEmailReq := httptest.NewRequest("POST", "/api/v1/users/signup", bytes.NewBufferString(`{"email":"not-an-email","password":"password123"}`))
	badEmailReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	assert.Equal(t, 422, lo.Must(tests.App.Test(badEmailReq)).StatusCode)

	// Short password (< 8) -> 422
	shortPassReq := httptest.NewRequest("POST", "/api/v1/users/signup", bytes.NewBufferString(`{"email":"signup-short@test.com","password":"1234567"}`))
	shortPassReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	assert.Equal(t, 422, lo.Must(tests.App.Test(shortPassReq)).StatusCode)

	// Valid signup -> 201
	signupReq := httptest.NewRequest("POST", "/api/v1/users/signup", bytes.NewBufferString(`{"email":"signup-valid@test.com","password":"password123"}`))
	signupReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	signupResp := lo.Must(tests.App.Test(signupReq))
	assert.Equal(t, 201, signupResp.StatusCode)

	var created dtos.UserResponse
	assert.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(signupResp.Body)), &created))
	assert.Equal(t, "signup-valid@test.com", created.Email)
	assert.Equal(t, "free", created.Tier)
	assert.NotNil(t, created.Token)

	// Duplicate signup -> 409
	dupReq := httptest.NewRequest("POST", "/api/v1/users/signup", bytes.NewBufferString(`{"email":"signup-valid@test.com","password":"password123"}`))
	dupReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	assert.Equal(t, 409, lo.Must(tests.App.Test(dupReq)).StatusCode)

	// GET /api/v1/users/me -> 200 with token: null
	meReq := httptest.NewRequest("GET", "/api/v1/users/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+*created.Token)
	meResp := lo.Must(tests.App.Test(meReq))
	assert.Equal(t, 200, meResp.StatusCode)

	var meBody map[string]interface{}
	assert.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(meResp.Body)), &meBody))
	assert.Equal(t, "signup-valid@test.com", meBody["email"])
	assert.Nil(t, meBody["token"])
}

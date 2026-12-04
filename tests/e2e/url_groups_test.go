package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"onepixel_backend/src/config"
	"onepixel_backend/src/db"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/dtos"
	"onepixel_backend/tests"
	"strconv"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
)

func TestUrlsRoute_GroupedUrls(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	owner := tests.TestUtil_CreateUser(t, "group-owner@test.com", "123456")
	other := tests.TestUtil_CreateUser(t, "group-other@test.com", "123456")
	tests.TestUtil_SetUserTier(t, owner.ID, "pro")
	tests.TestUtil_SetUserTier(t, other.ID, "pro")

	groupReqBody := []byte(`{"short_path":"grpE2E","creator_id":` + strconv.FormatUint(owner.ID, 10) + `}`)
	groupReq := httptest.NewRequest("POST", "/api/v1/urls/groups", bytes.NewBuffer(groupReqBody))
	groupReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	groupReq.Header.Set("X-API-Key", config.AdminApiKey)
	groupResp := lo.Must(tests.App.Test(groupReq))

	assert.Equal(t, 201, groupResp.StatusCode)
	var groupResponseBody dtos.UrlGroupResponse
	body, err := io.ReadAll(groupResp.Body)
	if err != nil {
		t.Fatalf("Error reading response body: %v", err)
	}
	if err := json.Unmarshal(body, &groupResponseBody); err != nil {
		t.Fatalf("Error unmarshalling response body: %v", err)
	}
	assert.Equal(t, "grpE2E", groupResponseBody.ShortPath)
	assert.Equal(t, owner.ID, groupResponseBody.CreatorID)

	specificReq := httptest.NewRequest("POST", "/api/v1/urls/groups/grpE2E/shorten/grp123", bytes.NewBuffer([]byte(`{"long_url":"https://example.com/grouped-specific"}`)))
	specificReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	specificReq.Header.Set("Authorization", *owner.Token)
	specificResp := lo.Must(tests.App.Test(specificReq))

	assert.Equal(t, 201, specificResp.StatusCode)
	var specificUrlResponse dtos.UrlResponse
	body, err = io.ReadAll(specificResp.Body)
	if err != nil {
		t.Fatalf("Error reading response body: %v", err)
	}
	if err := json.Unmarshal(body, &specificUrlResponse); err != nil {
		t.Fatalf("Error unmarshalling response body: %v", err)
	}
	assert.Equal(t, config.RedirUrlBase+"grpE2E/grp123", specificUrlResponse.ShortURL)

	randomReq := httptest.NewRequest("POST", "/api/v1/urls/groups/grpE2E/shorten", bytes.NewBuffer([]byte(`{"long_url":"https://example.com/grouped-random"}`)))
	randomReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	randomReq.Header.Set("Authorization", *owner.Token)
	randomResp := lo.Must(tests.App.Test(randomReq))

	assert.Equal(t, 201, randomResp.StatusCode)
	var randomUrlResponse dtos.UrlResponse
	body, err = io.ReadAll(randomResp.Body)
	if err != nil {
		t.Fatalf("Error reading response body: %v", err)
	}
	if err := json.Unmarshal(body, &randomUrlResponse); err != nil {
		t.Fatalf("Error unmarshalling response body: %v", err)
	}
	assert.Contains(t, randomUrlResponse.ShortURL, config.RedirUrlBase+"grpE2E/")

	forbiddenReq := httptest.NewRequest("POST", "/api/v1/urls/groups/grpE2E/shorten/forbid1", bytes.NewBuffer([]byte(`{"long_url":"https://example.com/forbidden"}`)))
	forbiddenReq.Header.Set("Content-Type", "application/json; charset=UTF-8")
	forbiddenReq.Header.Set("Authorization", *other.Token)
	forbiddenResp := lo.Must(tests.App.Test(forbiddenReq))

	assert.Equal(t, 403, forbiddenResp.StatusCode)

	redirectReq := httptest.NewRequest("GET", config.RedirUrlBase+"grpE2E/grp123", nil)
	redirectReq.Header.Set("User-Agent", "grouped-test-agent")
	redirectReq.Header.Set("X-Forwarded-For", "42.108.28.82")
	redirectResp := lo.Must(tests.MainApp.Test(redirectReq))

	assert.Equal(t, 301, redirectResp.StatusCode)
	assert.Equal(t, "https://example.com/grouped-specific", redirectResp.Header.Get("Location"))

	time.Sleep(200 * time.Millisecond)

	var redirectCount int64
	err = db.GetEventsDB().Model(&models.EventRedirect{}).Where("short_url = ?", "grpE2E/grp123").Count(&redirectCount).Error
	assert.Nil(t, err)
	assert.GreaterOrEqual(t, redirectCount, int64(1))
}

func createGroupRequest(body string, headers map[string]string) *http.Request {
	req := httptest.NewRequest("POST", "/api/v1/urls/groups", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	return req
}

func shortenInGroupRequest(group string, token string) *http.Request {
	req := httptest.NewRequest("POST", "/api/v1/urls/groups/"+group+"/shorten", bytes.NewBufferString(`{"long_url":"https://example.com/owned"}`))
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("Authorization", token)
	return req
}

func TestUrlsRoute_UserCreatedGroupIsOwnedByCreator(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	owner := tests.TestUtil_CreateUser(t, "self-group-owner@test.com", "123456")
	other := tests.TestUtil_CreateUser(t, "self-group-other@test.com", "123456")

	// a regular user (JWT only, no admin key) can create a group and becomes its owner
	resp := lo.Must(tests.App.Test(createGroupRequest(`{"short_path":"ownGrp1"}`, map[string]string{"Authorization": *owner.Token})))
	assert.Equal(t, 201, resp.StatusCode)
	var group dtos.UrlGroupResponse
	assert.Nil(t, json.Unmarshal(lo.Must(io.ReadAll(resp.Body)), &group))
	assert.Equal(t, "ownGrp1", group.ShortPath)
	assert.Equal(t, owner.ID, group.CreatorID)

	// the owner can add URLs, anyone else cannot
	assert.Equal(t, 201, lo.Must(tests.App.Test(shortenInGroupRequest("ownGrp1", *owner.Token))).StatusCode)
	assert.Equal(t, 403, lo.Must(tests.App.Test(shortenInGroupRequest("ownGrp1", *other.Token))).StatusCode)

	// creating the same group again conflicts, even for another user
	dup := lo.Must(tests.App.Test(createGroupRequest(`{"short_path":"ownGrp1"}`, map[string]string{"Authorization": *other.Token})))
	assert.Equal(t, 409, dup.StatusCode)

	// a user cannot create a group on behalf of someone else
	spoofBody := `{"short_path":"ownGrp2","creator_id":` + strconv.FormatUint(owner.ID, 10) + `}`
	spoof := lo.Must(tests.App.Test(createGroupRequest(spoofBody, map[string]string{"Authorization": *other.Token})))
	assert.Equal(t, 403, spoof.StatusCode)

	// no credentials at all
	anon := lo.Must(tests.App.Test(createGroupRequest(`{"short_path":"ownGrp3"}`, nil)))
	assert.Equal(t, 401, anon.StatusCode)

	// invalid group name
	bad := lo.Must(tests.App.Test(createGroupRequest(`{"short_path":"bad group!"}`, map[string]string{"Authorization": *owner.Token})))
	assert.Equal(t, 422, bad.StatusCode)

	// admin key alone still needs creator_id
	noOwner := lo.Must(tests.App.Test(createGroupRequest(`{"short_path":"ownGrp4"}`, map[string]string{"X-API-Key": config.AdminApiKey})))
	assert.Equal(t, 422, noOwner.StatusCode)
}

func TestRedirect_GroupedUrlNotFound(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	owner := tests.TestUtil_CreateUser(t, "redirect-404-owner@test.com", "123456")
	assert.Equal(t, 201, lo.Must(tests.App.Test(createGroupRequest(`{"short_path":"nf404"}`, map[string]string{"Authorization": *owner.Token}))).StatusCode)
	assert.Equal(t, 201, lo.Must(tests.App.Test(shortenInGroupRequest("nf404", *owner.Token))).StatusCode)

	for name, path := range map[string]string{
		"unknown group":                "nogroup/abc",
		"unknown shortcode in group":   "nf404/nocode",
		"group name with leading zero": "0nf404/abc",
		"default group as a path":      "0/abc",
		"shortcode of another group":   "grpE2E/nocode",
	} {
		resp := lo.Must(tests.MainApp.Test(httptest.NewRequest("GET", config.RedirUrlBase+path, nil)))
		assert.Equal(t, 404, resp.StatusCode, name)
	}
}

func TestUrlsRoute_GroupNameWithLeadingZeroIsRejected(t *testing.T) {
	owner := tests.TestUtil_CreateUser(t, "leading-zero-owner@test.com", "123456")
	resp := lo.Must(tests.App.Test(createGroupRequest(`{"short_path":"0lead"}`, map[string]string{"Authorization": *owner.Token})))
	assert.Equal(t, 422, resp.StatusCode)
}

func TestUrlsRoute_GroupsRequirePro(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	user := tests.TestUtil_CreateUser(t, "group-free@test.com", "123456")
	assert.Equal(t, "free", user.Tier)

	createGroup := func() int {
		body := []byte(`{"short_path":"freeGrp","creator_id":` + strconv.FormatUint(user.ID, 10) + `}`)
		req := httptest.NewRequest("POST", "/api/v1/urls/groups", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
		req.Header.Set("X-API-Key", config.AdminApiKey)
		return lo.Must(tests.App.Test(req)).StatusCode
	}
	shorten := func(path string) int {
		req := httptest.NewRequest("POST", path, bytes.NewBuffer([]byte(`{"long_url":"https://example.com/tier"}`)))
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
		req.Header.Set("Authorization", *user.Token)
		return lo.Must(tests.App.Test(req)).StatusCode
	}

	// free: group creation blocked; plain shorten works
	assert.Equal(t, 403, createGroup())
	assert.Equal(t, 201, shorten("/api/v1/urls"))

	// pro: group creation and grouped shorten work
	tests.TestUtil_SetUserTier(t, user.ID, "pro")
	assert.Equal(t, 201, createGroup())
	assert.Equal(t, 201, shorten("/api/v1/urls/groups/freeGrp/shorten"))

	// downgraded: grouped shorten blocked, plain shorten still works
	tests.TestUtil_SetUserTier(t, user.ID, "free")
	assert.Equal(t, 403, shorten("/api/v1/urls/groups/freeGrp/shorten"))
	assert.Equal(t, 403, shorten("/api/v1/urls/groups/freeGrp/shorten/abc123"))
	assert.Equal(t, 201, shorten("/api/v1/urls"))
}

func TestUsersRoute_UpdateTier(t *testing.T) {
	user := tests.TestUtil_CreateUser(t, "tier-update@test.com", "123456")
	patch := func(userID string, body string, apiKey string) int {
		req := httptest.NewRequest("PATCH", "/api/v1/users/"+userID+"/tier", bytes.NewBuffer([]byte(body)))
		req.Header.Set("Content-Type", "application/json; charset=UTF-8")
		if apiKey != "" {
			req.Header.Set("X-API-Key", apiKey)
		}
		return lo.Must(tests.App.Test(req)).StatusCode
	}
	id := strconv.FormatUint(user.ID, 10)

	assert.Equal(t, 401, patch(id, `{"tier":"pro"}`, ""))
	assert.Equal(t, 422, patch(id, `{"tier":"platinum"}`, config.AdminApiKey))
	assert.Equal(t, 404, patch("999999", `{"tier":"pro"}`, config.AdminApiKey))
	assert.Equal(t, 200, patch(id, `{"tier":"trial"}`, config.AdminApiKey))
}

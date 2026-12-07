package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"onepixel_backend/src/config"
	"onepixel_backend/src/dtos"
	"onepixel_backend/tests"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
)

// doJSON sends a request to the admin app and returns the status code and raw body
func doJSON(t *testing.T, method string, path string, body string, token *string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	if token != nil {
		req.Header.Set("Authorization", *token)
	}
	resp := lo.Must(tests.App.Test(req))
	return resp.StatusCode, lo.Must(io.ReadAll(resp.Body))
}

func decodeUrlResponse(t *testing.T, raw []byte) dtos.UrlResponse {
	t.Helper()
	var res dtos.UrlResponse
	assert.Nil(t, json.Unmarshal(raw, &res))
	return res
}

func TestUrlsRoute_UpdateUrl(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	owner := tests.TestUtil_CreateUser(t, "upd-e2e-owner@test.com", "123456")
	other := tests.TestUtil_CreateUser(t, "upd-e2e-other@test.com", "123456")
	tests.TestUtil_SetUserTier(t, owner.ID, "max")
	tests.TestUtil_SetUserTier(t, other.ID, "max")

	status, _ := doJSON(t, "PUT", "/api/v1/urls/upde2e1", `{"long_url":"https://example.com/before"}`, owner.Token)
	assert.Equal(t, 201, status)

	t.Run("RequiresAuth", func(t *testing.T) {
		status, _ := doJSON(t, "PATCH", "/api/v1/urls/upde2e1", `{"long_url":"https://example.com/anon"}`, nil)
		assert.Equal(t, 401, status)
		status, _ = doJSON(t, "PATCH", "/api/v1/urls/groups/e2eupdg/upde2e1", `{"long_url":"https://example.com/anon"}`, nil)
		assert.Equal(t, 401, status)
	})

	t.Run("NonOwnerIsForbidden", func(t *testing.T) {
		status, body := doJSON(t, "PATCH", "/api/v1/urls/upde2e1", `{"long_url":"https://example.com/evil"}`, other.Token)
		assert.Equal(t, 403, status)
		var errResp dtos.ErrorResponse
		assert.Nil(t, json.Unmarshal(body, &errResp))
		assert.Equal(t, 403, errResp.Status)
		assert.Equal(t, "URL does not belong to the user", errResp.Message)
	})

	t.Run("OwnerUpdatesDestination", func(t *testing.T) {
		status, body := doJSON(t, "PATCH", "/api/v1/urls/upde2e1", `{"long_url":"https://example.com/after"}`, owner.Token)
		assert.Equal(t, 200, status)
		res := decodeUrlResponse(t, body)
		assert.Equal(t, "https://example.com/after", res.LongURL)
		assert.Equal(t, config.RedirUrlBase+"upde2e1", res.ShortURL)
		assert.Equal(t, "upde2e1", res.ShortCode)
		assert.Equal(t, "", res.Group)
		assert.Equal(t, owner.ID, res.CreatorID)
		assert.False(t, res.CreatedAt.IsZero())

		// the redirect and the info route see the new destination
		redirect := lo.Must(tests.MainApp.Test(httptest.NewRequest("GET", config.RedirUrlBase+"upde2e1", nil)))
		assert.Equal(t, 302, redirect.StatusCode)
		assert.Equal(t, "https://example.com/after", redirect.Header.Get("Location"))

		status, body = doJSON(t, "GET", "/api/v1/urls/upde2e1", "", nil)
		assert.Equal(t, 200, status)
		var info dtos.UrlInfoResponse
		assert.Nil(t, json.Unmarshal(body, &info))
		assert.Equal(t, "https://example.com/after", info.LongURL)
	})

	t.Run("InvalidRequests", func(t *testing.T) {
		status, _ := doJSON(t, "PATCH", "/api/v1/urls/upde2e1", `{}`, owner.Token)
		assert.Equal(t, 422, status)
		status, _ = doJSON(t, "PATCH", "/api/v1/urls/bad!code", `{"long_url":"https://example.com/x"}`, owner.Token)
		assert.Equal(t, 422, status)
		status, _ = doJSON(t, "PATCH", "/api/v1/urls/upde2e1", `not json`, owner.Token)
		assert.Equal(t, 400, status)
		status, _ = doJSON(t, "PATCH", "/api/v1/urls/nosuchcode", `{"long_url":"https://example.com/x"}`, owner.Token)
		assert.Equal(t, 404, status)
	})

	t.Run("ReadOnlyAccountCannotUpdate", func(t *testing.T) {
		tests.TestUtil_SetUserTier(t, owner.ID, "free")
		status, _ := doJSON(t, "PATCH", "/api/v1/urls/upde2e1", `{"long_url":"https://example.com/ro"}`, owner.Token)
		assert.Equal(t, 402, status)
		tests.TestUtil_SetUserTier(t, owner.ID, "max")
	})

	t.Run("GetUrlsShapeIsBackwardsCompatible", func(t *testing.T) {
		status, body := doJSON(t, "GET", "/api/v1/urls", "", owner.Token)
		assert.Equal(t, 200, status)
		var items []map[string]any
		assert.Nil(t, json.Unmarshal(body, &items))
		item, ok := lo.Find(items, func(m map[string]any) bool { return m["short_code"] == "upde2e1" })
		assert.True(t, ok)
		// the original fields keep their names and meaning ...
		assert.Equal(t, config.RedirUrlBase+"upde2e1", item["short_url"])
		assert.Equal(t, "https://example.com/after", item["long_url"])
		assert.EqualValues(t, owner.ID, item["creator_id"])
		// ... and the additive ones are there, `group` only for grouped urls
		assert.Contains(t, item, "created_at")
		assert.NotContains(t, item, "group")
	})
}

func TestUrlsRoute_UpdateGroupedUrl(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	owner := tests.TestUtil_CreateUser(t, "upd-grp-owner@test.com", "123456")
	other := tests.TestUtil_CreateUser(t, "upd-grp-other@test.com", "123456")
	tests.TestUtil_SetUserTier(t, owner.ID, "max")
	tests.TestUtil_SetUserTier(t, other.ID, "max")

	status, _ := doJSON(t, "POST", "/api/v1/urls/groups", `{"short_path":"e2eupdg"}`, owner.Token)
	assert.Equal(t, 201, status)
	// the same code exists in the default group and in the group
	status, _ = doJSON(t, "PUT", "/api/v1/urls/updsame", `{"long_url":"https://example.com/default"}`, owner.Token)
	assert.Equal(t, 201, status)
	status, _ = doJSON(t, "POST", "/api/v1/urls/groups/e2eupdg/shorten/updsame", `{"long_url":"https://example.com/grouped-before"}`, owner.Token)
	assert.Equal(t, 201, status)

	t.Run("OwnerUpdatesOnlyTheGroupedUrl", func(t *testing.T) {
		status, body := doJSON(t, "PATCH", "/api/v1/urls/groups/e2eupdg/updsame", `{"long_url":"https://example.com/grouped-after"}`, owner.Token)
		assert.Equal(t, 200, status)
		res := decodeUrlResponse(t, body)
		assert.Equal(t, "https://example.com/grouped-after", res.LongURL)
		assert.Equal(t, config.RedirUrlBase+"e2eupdg/updsame", res.ShortURL)
		assert.Equal(t, "updsame", res.ShortCode)
		assert.Equal(t, "e2eupdg", res.Group)

		grouped := lo.Must(tests.MainApp.Test(httptest.NewRequest("GET", config.RedirUrlBase+"e2eupdg/updsame", nil)))
		assert.Equal(t, "https://example.com/grouped-after", grouped.Header.Get("Location"))
		def := lo.Must(tests.MainApp.Test(httptest.NewRequest("GET", config.RedirUrlBase+"updsame", nil)))
		assert.Equal(t, "https://example.com/default", def.Header.Get("Location"))
	})

	t.Run("NonOwnerIsForbidden", func(t *testing.T) {
		status, _ := doJSON(t, "PATCH", "/api/v1/urls/groups/e2eupdg/updsame", `{"long_url":"https://example.com/evil"}`, other.Token)
		assert.Equal(t, 403, status)
		status, _ = doJSON(t, "PATCH", "/api/v1/urls/updsame", `{"long_url":"https://example.com/evil"}`, other.Token)
		assert.Equal(t, 403, status)
	})

	t.Run("NotFoundAndInvalid", func(t *testing.T) {
		status, _ := doJSON(t, "PATCH", "/api/v1/urls/groups/e2eupdg/nocode", `{"long_url":"https://example.com/x"}`, owner.Token)
		assert.Equal(t, 404, status)
		status, _ = doJSON(t, "PATCH", "/api/v1/urls/groups/nogroup/updsame", `{"long_url":"https://example.com/x"}`, owner.Token)
		assert.Equal(t, 404, status)
		status, _ = doJSON(t, "PATCH", "/api/v1/urls/groups/bad!/updsame", `{"long_url":"https://example.com/x"}`, owner.Token)
		assert.Equal(t, 422, status)
		status, _ = doJSON(t, "PATCH", "/api/v1/urls/groups/e2eupdg/updsame", `{}`, owner.Token)
		assert.Equal(t, 422, status)
	})

	t.Run("GroupedInfoCountsGroupedHits", func(t *testing.T) {
		// by now the grouped URL was redirected once (OwnerUpdatesOnlyTheGroupedUrl), the default one once too
		redirect := httptest.NewRequest("GET", config.RedirUrlBase+"e2eupdg/updsame", nil)
		redirect.Header.Set("X-Forwarded-For", "42.108.28.82")
		assert.Equal(t, 302, lo.Must(tests.MainApp.Test(redirect)).StatusCode)

		hits := func(path string) dtos.UrlInfoResponse {
			_, body := doJSON(t, "GET", path, "", nil)
			var info dtos.UrlInfoResponse
			assert.Nil(t, json.Unmarshal(body, &info))
			return info
		}
		var grouped dtos.UrlInfoResponse
		for i := 0; i < 20; i++ {
			grouped = hits("/api/v1/urls/groups/e2eupdg/updsame")
			if grouped.HitCount >= 2 {
				break
			}
			waitForEvents()
		}
		assert.EqualValues(t, 2, grouped.HitCount)

		// grouped hits are not counted for the default-group URL with the same code
		def := hits("/api/v1/urls/updsame")
		assert.Equal(t, "https://example.com/default", def.LongURL)
		assert.EqualValues(t, 1, def.HitCount)
	})
}

// waitForEvents gives the asynchronous redirect logger time to write its event
func waitForEvents() { time.Sleep(100 * time.Millisecond) }

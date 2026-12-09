package e2e

import (
	"encoding/json"
	"net/http/httptest"
	"onepixel_backend/src/config"
	"onepixel_backend/src/controllers"
	"onepixel_backend/src/dtos"
	"onepixel_backend/tests"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
)

// The listing shows a running hit count kept on the url row, which the redirects feed from the side
func TestUrlsRoute_ListShowsHitCount(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	user := tests.TestUtil_CreateUser(t, "hitcount-e2e@test.com", "123456")
	tests.TestUtil_SetUserTier(t, user.ID, "pro")
	status, _ := doJSON(t, "PUT", "/api/v1/urls/hitcnt1", `{"long_url":"https://example.com/hits"}`, user.Token)
	assert.Equal(t, 201, status)

	hitCount := func() int64 {
		status, body := doJSON(t, "GET", "/api/v1/urls", "", user.Token)
		assert.Equal(t, 200, status)
		var urls []dtos.UrlResponse
		assert.Nil(t, json.Unmarshal(body, &urls))
		assert.Len(t, urls, 1)
		return urls[0].HitCount
	}
	assert.EqualValues(t, 0, hitCount())

	for range 3 {
		resp := lo.Must(tests.MainApp.Test(httptest.NewRequest("GET", config.RedirUrlBase+"hitcnt1", nil)))
		assert.Equal(t, 302, resp.StatusCode)
	}
	controllers.FlushHitCounts()
	assert.EqualValues(t, 3, hitCount())

	// a second flush adds nothing
	controllers.FlushHitCounts()
	assert.EqualValues(t, 3, hitCount())
}

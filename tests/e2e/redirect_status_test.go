package e2e

import (
	"bytes"
	"net/http/httptest"
	"onepixel_backend/src/config"
	"onepixel_backend/tests"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
)

// Every redirect onepixel makes is a 302 that must not be cached: a cached 301 would hide repeat
// clicks from the analytics and keep sending returning visitors to an old destination after an edit.
func TestRedirects_Are302AndUncacheable(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	user := tests.TestUtil_CreateUser(t, "redirect-status@test.com", "123456")
	tests.TestUtil_SetUserTier(t, user.ID, "pro")

	create := httptest.NewRequest("PUT", "/api/v1/urls/rs302a", bytes.NewBufferString(`{"long_url":"https://example.com/rs302"}`))
	create.Header.Set("Content-Type", "application/json; charset=UTF-8")
	create.Header.Set("Authorization", *user.Token)
	assert.Equal(t, 201, lo.Must(tests.App.Test(create)).StatusCode)

	for name, target := range map[string]string{
		"short link": config.RedirUrlBase + "rs302a",
		"site root":  config.RedirUrlBase,
	} {
		resp := lo.Must(tests.MainApp.Test(httptest.NewRequest("GET", target, nil)))
		assert.Equal(t, 302, resp.StatusCode, name)
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"), name)
	}

	// the edited destination is what the next click gets
	patch := httptest.NewRequest("PATCH", "/api/v1/urls/rs302a", bytes.NewBufferString(`{"long_url":"https://example.com/rs302-edited"}`))
	patch.Header.Set("Content-Type", "application/json; charset=UTF-8")
	patch.Header.Set("Authorization", *user.Token)
	assert.Equal(t, 200, lo.Must(tests.App.Test(patch)).StatusCode)
	resp := lo.Must(tests.MainApp.Test(httptest.NewRequest("GET", config.RedirUrlBase+"rs302a", nil)))
	assert.Equal(t, "https://example.com/rs302-edited", resp.Header.Get("Location"))
}

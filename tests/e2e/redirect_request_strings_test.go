package e2e

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"onepixel_backend/src/config"
	"onepixel_backend/tests"
	"strings"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
)

// The redirect event is logged asynchronously, after the handler has returned. The request strings it
// uses (User-Agent, Referer, X-Forwarded-For) must be copies: fasthttp reuses its request buffers, so
// aliasing them lets a later request overwrite them while the event is still being written. This is a
// data race that only the race detector (make test_e2e runs with -race) can see.
func TestRedirects_EventDoesNotAliasRequestBuffers(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	user := tests.TestUtil_CreateUser(t, "redirect-alias@test.com", "123456")
	tests.TestUtil_SetUserTier(t, user.ID, "pro")
	create := httptest.NewRequest("PUT", "/api/v1/urls/rsalias1", bytes.NewBufferString(`{"long_url":"https://example.com/rsalias"}`))
	create.Header.Set("Content-Type", "application/json; charset=UTF-8")
	create.Header.Set("Authorization", *user.Token)
	assert.Equal(t, 201, lo.Must(tests.App.Test(create)).StatusCode)

	for _, target := range []string{config.RedirUrlBase + "rsalias1", config.RedirUrlBase} {
		for i := 0; i < 150; i++ {
			req := httptest.NewRequest("GET", target, nil)
			// varying lengths, so a reused buffer is rewritten at the same offsets
			req.Header.Set("User-Agent", fmt.Sprintf("agent-%d-%s", i, strings.Repeat("u", i%40)))
			req.Header.Set("Referer", fmt.Sprintf("https://ref.example/%d/%s", i, strings.Repeat("r", i%25)))
			req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d, 10.0.0.%d", i%250, i%250))
			assert.Equal(t, 302, lo.Must(tests.MainApp.Test(req)).StatusCode)
		}
	}
}

package dtos

import (
	"encoding/json"
	"errors"
	"fmt"
	"onepixel_backend/src/config"
	"onepixel_backend/src/db/models"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type testAppError struct{}

func (testAppError) Error() string               { return "boom" }
func (testAppError) ErrorDetails() (int, string) { return 418, "teapot" }

func TestErrorResponseFrom(t *testing.T) {
	assert.Equal(t, ErrorResponse{Status: 418, Message: "teapot"}, ErrorResponseFrom(testAppError{}))
	assert.Equal(t, ErrorResponse{Status: 418, Message: "teapot"}, ErrorResponseFrom(fmt.Errorf("wrapped: %w", testAppError{})))
	assert.Equal(t, ErrorResponse{Status: 500, Message: "something went wrong"}, ErrorResponseFrom(errors.New("db exploded")))
}

func TestCreateUrlResponse(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	url := &models.Url{ShortURL: "abc", LongURL: "https://example.com", CreatorID: 7}
	url.CreatedAt = created

	def := CreateUrlResponse(url)
	assert.Equal(t, config.RedirUrlBase+"abc", def.ShortURL)
	assert.Equal(t, "abc", def.ShortCode)
	assert.Equal(t, "", def.Group)
	assert.Equal(t, created, def.CreatedAt)
	raw, _ := json.Marshal(def)
	assert.NotContains(t, string(raw), `"group"`)

	url.UrlGroupID = 5
	url.UrlGroup = models.UrlGroup{ShortPath: "grp"}
	grouped := CreateUrlResponse(url)
	assert.Equal(t, config.RedirUrlBase+"grp/abc", grouped.ShortURL)
	assert.Equal(t, "abc", grouped.ShortCode)
	assert.Equal(t, "grp", grouped.Group)
}

func TestCreateUrlDetailsResponse(t *testing.T) {
	url := &models.Url{ShortURL: "abc", LongURL: "https://example.com"}

	// nil stats: empty buckets must marshal as [] (not null) and no last_hit_at
	raw, err := json.Marshal(CreateUrlDetailsResponse(url, nil))
	assert.Nil(t, err)
	var decoded map[string]any
	assert.Nil(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, []any{}, decoded["top_countries"])
	assert.Equal(t, []any{}, decoded["top_referers"])
	assert.NotContains(t, decoded, "last_hit_at")
	assert.EqualValues(t, 0, decoded["hit_count"])

	last := time.Now()
	details := CreateUrlDetailsResponse(url, &models.UrlStats{
		TotalHits: 9, HitsLast24h: 1, HitsLast7d: 2, HitsLast30d: 3, LastHitAt: &last,
		TopCountries: []models.CountBucket{{Value: "IN", Hits: 4}},
	})
	assert.EqualValues(t, 9, details.HitCount)
	assert.EqualValues(t, 3, details.HitsLast30d)
	assert.Equal(t, &last, details.LastHitAt)
	assert.Equal(t, []CountBucket{{Value: "IN", Hits: 4}}, details.TopCountries)
	assert.Equal(t, []CountBucket{}, details.TopReferers)
}

func TestListConvertersNeverMarshalNull(t *testing.T) {
	raw, _ := json.Marshal(CreateUrlListResponse(nil, 0, 50, 0))
	assert.JSONEq(t, `{"urls":[],"total":0,"limit":50,"offset":0}`, string(raw))

	raw, _ = json.Marshal(CreateUrlGroupListResponse(nil))
	assert.JSONEq(t, `{"groups":[]}`, string(raw))
}

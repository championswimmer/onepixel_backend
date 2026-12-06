package controllers

import (
	"fmt"
	"onepixel_backend/src/db/models"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
)

func newMaxUser(t *testing.T, email string) *models.User {
	t.Helper()
	user, _, err := userController.Create(email, "123456")
	assert.Nil(t, err)
	_, err = userController.UpdateTier(user.ID, models.TierMax)
	assert.Nil(t, err)
	return user
}

func insertHit(t *testing.T, shortURL string, creatorID uint64, country string, referer string, at time.Time) {
	t.Helper()
	err := eventsController.eventDb.Create(&models.EventRedirect{
		ID:        uuid.New(),
		CreatedAt: at,
		ShortURL:  shortURL,
		CreatorID: creatorID,
		Referer:   referer,
		GeoIpData: models.GeoIpData{LocationCountry: country},
	}).Error
	assert.Nil(t, err)
}

func TestUrlsController_CreateAndGetOwnedUrl(t *testing.T) {
	owner := newMaxUser(t, "core-owner@test.com")
	other := newMaxUser(t, "core-other@test.com")
	group, err := urlsController.CreateUrlGroup("coregrp", owner.ID)
	assert.Nil(t, err)

	t.Run("CreateUrlDispatchesAndSetsGroup", func(t *testing.T) {
		random, err := urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://a.example.com"})
		assert.Nil(t, err)
		assert.EqualValues(t, 0, random.UrlGroupID)
		assert.NotEmpty(t, random.ShortURL)

		specific, err := urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://b.example.com", ShortCode: "core01"})
		assert.Nil(t, err)
		assert.Equal(t, "core01", specific.ShortURL)

		groupedRandom, err := urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://c.example.com", Group: "coregrp"})
		assert.Nil(t, err)
		assert.Equal(t, group.ID, groupedRandom.UrlGroupID)
		assert.Equal(t, "coregrp", groupedRandom.UrlGroup.ShortPath)

		groupedSpecific, err := urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://d.example.com", ShortCode: "core01", Group: "coregrp"})
		assert.Nil(t, err)
		assert.Equal(t, group.ID, groupedSpecific.UrlGroupID)
		assert.Equal(t, "coregrp", groupedSpecific.UrlGroup.ShortPath)

		_, err = urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://dup.example.com", ShortCode: "core01"})
		assert.ErrorIs(t, err, UrlExistsError)
	})

	t.Run("CreateUrlGroupErrors", func(t *testing.T) {
		_, err := urlsController.CreateUrl(other.ID, CreateUrlParams{LongURL: "https://x.example.com", Group: "coregrp"})
		assert.ErrorIs(t, err, UrlGroupForbiddenError)
		_, err = urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://x.example.com", Group: "nosuchgrp"})
		assert.ErrorIs(t, err, UrlGroupNotFound)
		_, err = urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://x.example.com", ShortCode: "waytoolongcode"})
		assert.ErrorIs(t, err, invalidShortCodeError)
	})

	t.Run("GetOwnedUrlIsScopedByGroup", func(t *testing.T) {
		def, err := urlsController.GetOwnedUrl(owner.ID, "", "core01")
		assert.Nil(t, err)
		assert.Equal(t, "https://b.example.com", def.LongURL)

		grouped, err := urlsController.GetOwnedUrl(owner.ID, "coregrp", "core01")
		assert.Nil(t, err)
		assert.Equal(t, "https://d.example.com", grouped.LongURL)
		assert.Equal(t, "coregrp", grouped.UrlGroup.ShortPath)
	})

	t.Run("GetOwnedUrlErrors", func(t *testing.T) {
		_, err := urlsController.GetOwnedUrl(other.ID, "", "core01")
		assert.ErrorIs(t, err, UrlForbiddenOwnerError)
		status, msg := UrlForbiddenOwnerError.ErrorDetails()
		assert.Equal(t, 403, status)
		assert.Equal(t, "URL does not belong to the user", msg)

		_, err = urlsController.GetOwnedUrl(other.ID, "coregrp", "core01")
		assert.ErrorIs(t, err, UrlGroupForbiddenError)
		_, err = urlsController.GetOwnedUrl(owner.ID, "", "nocode")
		assert.ErrorIs(t, err, UrlNotFound)
		_, err = urlsController.GetOwnedUrl(owner.ID, "coregrp", "nocode")
		assert.ErrorIs(t, err, UrlNotFound)
		_, err = urlsController.GetOwnedUrl(owner.ID, "nosuchgrp", "core01")
		assert.ErrorIs(t, err, UrlGroupNotFound)
	})
}

func TestUrlsController_UpdateUrl(t *testing.T) {
	owner := newMaxUser(t, "update-owner@test.com")
	other := newMaxUser(t, "update-other@test.com")
	_, err := urlsController.CreateUrlGroup("updgrp", owner.ID)
	assert.Nil(t, err)
	_, err = urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://old-default.example.com", ShortCode: "upd001"})
	assert.Nil(t, err)
	_, err = urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://old-grouped.example.com", ShortCode: "upd001", Group: "updgrp"})
	assert.Nil(t, err)

	t.Run("UpdatesOnlyLongUrlInTheAddressedGroup", func(t *testing.T) {
		before, err := urlsController.GetOwnedUrl(owner.ID, "updgrp", "upd001")
		assert.Nil(t, err)

		updated, err := urlsController.UpdateUrl(owner.ID, "updgrp", "upd001", "https://new-grouped.example.com")
		assert.Nil(t, err)
		assert.Equal(t, "https://new-grouped.example.com", updated.LongURL)
		assert.Equal(t, "upd001", updated.ShortURL)
		assert.Equal(t, before.UrlGroupID, updated.UrlGroupID)
		assert.Equal(t, "updgrp", updated.UrlGroup.ShortPath)
		assert.Equal(t, owner.ID, updated.CreatorID)
		assert.True(t, before.CreatedAt.Equal(updated.CreatedAt))

		// the same code in the default group is untouched
		def, err := urlsController.GetOwnedUrl(owner.ID, "", "upd001")
		assert.Nil(t, err)
		assert.Equal(t, "https://old-default.example.com", def.LongURL)

		updated, err = urlsController.UpdateUrl(owner.ID, "", "upd001", "https://new-default.example.com")
		assert.Nil(t, err)
		assert.Equal(t, "https://new-default.example.com", updated.LongURL)
		grouped, err := urlsController.GetOwnedUrl(owner.ID, "updgrp", "upd001")
		assert.Nil(t, err)
		assert.Equal(t, "https://new-grouped.example.com", grouped.LongURL)

		// redirect lookups see the new destination
		lookup, err := urlsController.GetUrlWithShortCode("upd001")
		assert.Nil(t, err)
		assert.Equal(t, "https://new-default.example.com", lookup.LongURL)
	})

	t.Run("OwnershipAndNotFound", func(t *testing.T) {
		_, err := urlsController.UpdateUrl(other.ID, "", "upd001", "https://evil.example.com")
		assert.ErrorIs(t, err, UrlForbiddenOwnerError)
		_, err = urlsController.UpdateUrl(other.ID, "updgrp", "upd001", "https://evil.example.com")
		assert.ErrorIs(t, err, UrlGroupForbiddenError)
		_, err = urlsController.UpdateUrl(owner.ID, "", "nocode", "https://x.example.com")
		assert.ErrorIs(t, err, UrlNotFound)
		_, err = urlsController.UpdateUrl(owner.ID, "nosuchgrp", "upd001", "https://x.example.com")
		assert.ErrorIs(t, err, UrlGroupNotFound)

		def, err := urlsController.GetOwnedUrl(owner.ID, "", "upd001")
		assert.Nil(t, err)
		assert.Equal(t, "https://new-default.example.com", def.LongURL)
	})

	t.Run("ReadOnlyAccountCannotUpdate", func(t *testing.T) {
		_, err := userController.UpdateTier(owner.ID, models.TierFree)
		assert.Nil(t, err)
		_, err = urlsController.UpdateUrl(owner.ID, "", "upd001", "https://readonly.example.com")
		assert.ErrorIs(t, err, AccountReadOnlyError)
		_, err = urlsController.UpdateUrl(owner.ID, "updgrp", "upd001", "https://readonly.example.com")
		assert.ErrorIs(t, err, AccountReadOnlyError)

		// reads still work and the URL is unchanged
		def, err := urlsController.GetOwnedUrl(owner.ID, "", "upd001")
		assert.Nil(t, err)
		assert.Equal(t, "https://new-default.example.com", def.LongURL)
	})
}

func TestUrlsController_ListUrls(t *testing.T) {
	owner := newMaxUser(t, "list-owner@test.com")
	other := newMaxUser(t, "list-other@test.com")
	_, err := urlsController.CreateUrlGroup("listgrp", owner.ID)
	assert.Nil(t, err)

	codes := []string{"lst001", "lst002", "lst003", "lst004", "lst005"}
	for i, code := range codes {
		group := ""
		if i >= 3 {
			group = "listgrp"
		}
		_, err := urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: fmt.Sprintf("https://list%d.example.com", i), ShortCode: code, Group: group})
		assert.Nil(t, err)
		// spread creation times so the order is unambiguous
		err = urlsController.db.Model(&models.Url{}).Where("short_url = ?", code).
			Update("created_at", time.Now().Add(time.Duration(i-10)*time.Hour)).Error
		assert.Nil(t, err)
	}
	_, err = urlsController.CreateUrl(other.ID, CreateUrlParams{LongURL: "https://other.example.com", ShortCode: "lst006"})
	assert.Nil(t, err)

	shortCodes := func(page *UrlPage) []string {
		return lo.Map(page.Urls, func(u models.Url, _ int) string { return u.ShortURL })
	}

	t.Run("UnboundedKeepsGetUrlsBehaviour", func(t *testing.T) {
		page, err := urlsController.ListUrls(&owner.ID, ListUrlsOptions{})
		assert.Nil(t, err)
		assert.EqualValues(t, 5, page.Total)
		assert.Equal(t, codes, shortCodes(page))
		assert.Equal(t, "listgrp", page.Urls[4].UrlGroup.ShortPath)

		urls, err := urlsController.GetUrls(&owner.ID)
		assert.Nil(t, err)
		assert.Equal(t, page.Urls, urls)
	})

	t.Run("Paging", func(t *testing.T) {
		page, err := urlsController.ListUrls(&owner.ID, ListUrlsOptions{Limit: 2})
		assert.Nil(t, err)
		assert.EqualValues(t, 5, page.Total)
		assert.Equal(t, codes[:2], shortCodes(page))

		page, err = urlsController.ListUrls(&owner.ID, ListUrlsOptions{Limit: 2, Offset: 2})
		assert.Nil(t, err)
		assert.EqualValues(t, 5, page.Total)
		assert.Equal(t, codes[2:4], shortCodes(page))

		page, err = urlsController.ListUrls(&owner.ID, ListUrlsOptions{Limit: 2, Offset: 4})
		assert.Nil(t, err)
		assert.Equal(t, codes[4:], shortCodes(page))

		page, err = urlsController.ListUrls(&owner.ID, ListUrlsOptions{Limit: 2, Offset: 50})
		assert.Nil(t, err)
		assert.EqualValues(t, 5, page.Total)
		assert.Empty(t, page.Urls)
	})

	t.Run("GroupFilter", func(t *testing.T) {
		group := "listgrp"
		page, err := urlsController.ListUrls(&owner.ID, ListUrlsOptions{Group: &group})
		assert.Nil(t, err)
		assert.EqualValues(t, 2, page.Total)
		assert.Equal(t, codes[3:], shortCodes(page))

		page, err = urlsController.ListUrls(&owner.ID, ListUrlsOptions{Group: &group, Limit: 1})
		assert.Nil(t, err)
		assert.EqualValues(t, 2, page.Total)
		assert.Equal(t, codes[3:4], shortCodes(page))

		_, err = urlsController.ListUrls(&other.ID, ListUrlsOptions{Group: &group})
		assert.ErrorIs(t, err, UrlGroupForbiddenError)
		missing := "nosuchgrp"
		_, err = urlsController.ListUrls(&owner.ID, ListUrlsOptions{Group: &missing})
		assert.ErrorIs(t, err, UrlGroupNotFound)
	})

	t.Run("EveryoneWhenUserIsNil", func(t *testing.T) {
		page, err := urlsController.ListUrls(nil, ListUrlsOptions{})
		assert.Nil(t, err)
		assert.GreaterOrEqual(t, page.Total, int64(6))
		assert.Contains(t, shortCodes(page), "lst006")
	})
}

func TestEventsController_RedirectStats(t *testing.T) {
	owner := newMaxUser(t, "stats-owner@test.com")
	_, err := urlsController.CreateUrlGroup("statgrp", owner.ID)
	assert.Nil(t, err)
	def, err := urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://stats-default.example.com", ShortCode: "stat01"})
	assert.Nil(t, err)
	grouped, err := urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://stats-grouped.example.com", ShortCode: "stat01", Group: "statgrp"})
	assert.Nil(t, err)
	untouched, err := urlsController.CreateUrl(owner.ID, CreateUrlParams{LongURL: "https://stats-none.example.com", ShortCode: "stat02"})
	assert.Nil(t, err)

	now := time.Now()
	insertHit(t, "stat01", owner.ID, "IN", "https://a.example.com", now.Add(-1*time.Hour))
	insertHit(t, "stat01", owner.ID, "IN", "https://a.example.com", now.Add(-2*time.Hour))
	insertHit(t, "stat01", owner.ID, "US", "", now.Add(-3*24*time.Hour))
	insertHit(t, "stat01", owner.ID, "US", "https://b.example.com", now.Add(-10*24*time.Hour))
	insertHit(t, "stat01", owner.ID, "DE", "", now.Add(-40*24*time.Hour))
	for i := 1; i <= 6; i++ {
		insertHit(t, "statgrp/stat01", owner.ID, fmt.Sprintf("C%d", i), "", now.Add(-time.Duration(i)*time.Minute))
	}

	t.Run("CountsUseTheCanonicalShortUrl", func(t *testing.T) {
		count, err := eventsController.GetRedirectsCountForUrl(def)
		assert.Nil(t, err)
		assert.EqualValues(t, 5, count)

		count, err = eventsController.GetRedirectsCountForUrl(grouped)
		assert.Nil(t, err)
		assert.EqualValues(t, 6, count)

		count, err = eventsController.GetRedirectsCountForUrl(untouched)
		assert.Nil(t, err)
		assert.EqualValues(t, 0, count)
	})

	t.Run("GetUrlInfoInGroupCountsGroupedHits", func(t *testing.T) {
		groupRow, err := urlsController.GetUrlGroupByShortPath("statgrp")
		assert.Nil(t, err)
		_, hits, err := urlsController.GetUrlInfoInGroup("stat01", groupRow.ID)
		assert.Nil(t, err)
		assert.EqualValues(t, 6, hits)

		_, hits, err = urlsController.GetUrlInfo("stat01")
		assert.Nil(t, err)
		assert.EqualValues(t, 5, hits)
	})

	t.Run("StatsWindowsLastHitAndTopBuckets", func(t *testing.T) {
		stats, err := eventsController.GetRedirectStatsForUrl(def, now)
		assert.Nil(t, err)
		assert.EqualValues(t, 5, stats.TotalHits)
		assert.EqualValues(t, 2, stats.HitsLast24h)
		assert.EqualValues(t, 3, stats.HitsLast7d)
		assert.EqualValues(t, 4, stats.HitsLast30d)
		if assert.NotNil(t, stats.LastHitAt) {
			assert.WithinDuration(t, now.Add(-1*time.Hour), *stats.LastHitAt, time.Second)
		}
		assert.Equal(t, []models.CountBucket{{Value: "IN", Hits: 2}, {Value: "US", Hits: 2}, {Value: "DE", Hits: 1}}, stats.TopCountries)
		// empty referers are skipped
		assert.Equal(t, []models.CountBucket{{Value: "https://a.example.com", Hits: 2}, {Value: "https://b.example.com", Hits: 1}}, stats.TopReferers)
	})

	t.Run("TopBucketsAreLimitedToFive", func(t *testing.T) {
		stats, err := eventsController.GetRedirectStatsForUrl(grouped, now)
		assert.Nil(t, err)
		assert.EqualValues(t, 6, stats.TotalHits)
		assert.Len(t, stats.TopCountries, 5)
		assert.Equal(t, []models.CountBucket{}, stats.TopReferers)
	})

	t.Run("NoHitsGivesEmptyStats", func(t *testing.T) {
		stats, err := eventsController.GetRedirectStatsForUrl(untouched, now)
		assert.Nil(t, err)
		assert.EqualValues(t, 0, stats.TotalHits)
		assert.EqualValues(t, 0, stats.HitsLast30d)
		assert.Nil(t, stats.LastHitAt)
		assert.NotNil(t, stats.TopCountries)
		assert.Empty(t, stats.TopCountries)
		assert.NotNil(t, stats.TopReferers)
		assert.Empty(t, stats.TopReferers)
	})

	t.Run("GetOwnedUrlDetails", func(t *testing.T) {
		details, err := urlsController.GetOwnedUrlDetails(owner.ID, "statgrp", "stat01")
		assert.Nil(t, err)
		assert.Equal(t, "statgrp", details.Url.UrlGroup.ShortPath)
		assert.EqualValues(t, 6, details.Stats.TotalHits)

		other := newMaxUser(t, "stats-other@test.com")
		_, err = urlsController.GetOwnedUrlDetails(other.ID, "", "stat01")
		assert.ErrorIs(t, err, UrlForbiddenOwnerError)
	})
}

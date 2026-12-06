package controllers

import (
	"errors"
	"fmt"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/utils/applogger"
	_ "onepixel_backend/tests/providers"
	"testing"
	"time"
)

var urlsController = CreateUrlsController()
var eventsController = CreateEventsController()

func TestUrlsController(t *testing.T) {
	user, _, _ := userController.Create("user14612@test.com", "123456")
	assert.NotNil(t, user)
	userController.UpdateTier(user.ID, models.TierMax)

	t.Run("CreateSpecificShortUrl", func(t *testing.T) {
		url, err := urlsController.CreateSpecificShortUrl("ax_bg", "https://example.com", user.ID)
		assert.Nil(t, err)
		assert.NotNil(t, url)
		assert.EqualValues(t, user.ID, url.CreatorID)
		applogger.Info("URL Created", "url ", url.ShortURL, "longUrl", url.LongURL)

	})

	t.Run("CreateRandomShortUrl", func(t *testing.T) {
		url, err := urlsController.CreateRandomShortUrl("https://google.com", user.ID)
		assert.Nil(t, err)
		assert.NotNil(t, url)
		assert.EqualValues(t, user.ID, url.CreatorID)
		applogger.Info("URL Created", "url ", url.ShortURL, "longUrl", url.LongURL)

	})

	t.Run("CreateUrlGroup", func(t *testing.T) {
		urlGroup, err := urlsController.CreateUrlGroup("grp", user.ID)
		assert.Nil(t, err)
		assert.NotNil(t, urlGroup)
	})

	t.Run("CreateUrlGroupDuplicateFail", func(t *testing.T) {
		_, err := urlsController.CreateUrlGroup("dupgrp", user.ID)
		assert.Nil(t, err)

		_, err = urlsController.CreateUrlGroup("dupgrp", user.ID)
		assert.ErrorIs(t, err, UrlGroupExistsError)
	})

	t.Run("GroupedUrlsRequireOwnership", func(t *testing.T) {
		otherUser, _, err := userController.Create("user24680@test.com", "123456")
		assert.Nil(t, err)
		userController.UpdateTier(otherUser.ID, models.TierMax)

		urlGroup, err := urlsController.CreateUrlGroup("grpown", user.ID)
		assert.Nil(t, err)

		groupedUrl, err := urlsController.CreateSpecificShortUrlInGroup("ownabc", "https://owner.example.com", user.ID, urlGroup.ID)
		assert.Nil(t, err)
		assert.EqualValues(t, urlGroup.ID, groupedUrl.UrlGroupID)

		_, err = urlsController.CreateRandomShortUrlInGroup("https://forbidden.example.com", otherUser.ID, urlGroup.ID)
		assert.ErrorIs(t, err, UrlGroupForbiddenError)
	})

	t.Run("FreeAndNoCardAccountsAreReadOnly", func(t *testing.T) {
		freeUser, _, err := userController.Create("user-free-readonly@test.com", "123456")
		assert.Nil(t, err)
		assert.Equal(t, models.TierFree, freeUser.Tier)
		assert.False(t, freeUser.CanCreateUrls())
		assert.False(t, freeUser.CanUseGroups())

		_, err = urlsController.CreateUrlGroup("freegrp", freeUser.ID)
		assert.ErrorIs(t, err, AccountReadOnlyError)

		_, err = urlsController.CreateRandomShortUrl("https://free.example.com", freeUser.ID)
		assert.ErrorIs(t, err, AccountReadOnlyError)

		_, err = urlsController.CreateSpecificShortUrl("free01", "https://free.example.com", freeUser.ID)
		assert.ErrorIs(t, err, AccountReadOnlyError)

		// Reads remain allowed for read-only accounts
		urls, err := urlsController.GetUrls(&freeUser.ID)
		assert.Nil(t, err)
		assert.Empty(t, urls)

		groups, err := urlsController.GetUrlGroupsByCreator(freeUser.ID)
		assert.Nil(t, err)
		assert.Empty(t, groups)

		// Downgraded user cannot create grouped urls even in a group they own
		userController.UpdateTier(freeUser.ID, models.TierPro)
		group, err := urlsController.CreateUrlGroup("progrp", freeUser.ID)
		assert.Nil(t, err)
		userController.UpdateTier(freeUser.ID, models.TierFree)
		_, err = urlsController.CreateRandomShortUrlInGroup("https://down.example.com", freeUser.ID, group.ID)
		assert.ErrorIs(t, err, AccountReadOnlyError)
	})

	t.Run("TrialRequiresCardAndEnforcesLimits", func(t *testing.T) {
		trialUser, _, err := userController.Create("user-trial-limits@test.com", "123456")
		assert.Nil(t, err)

		// Trial without card on file (non-comped) is read-only
		future := time.Now().Add(30 * 24 * time.Hour)
		_, err = userController.UpdateSubscriptionState(trialUser.ID, SubscriptionStateUpdate{
			Tier:               models.TierTrial,
			SubscriptionStatus: models.SubscriptionStatusTrialing,
			HasPaymentMethod:   false,
			TrialEndsAt:        &future,
		})
		assert.Nil(t, err)
		_, err = urlsController.CreateRandomShortUrl("https://nocard.example.com", trialUser.ID)
		assert.ErrorIs(t, err, AccountReadOnlyError)
		status, _ := AccountReadOnlyError.ErrorDetails()
		assert.Equal(t, 402, status)

		// Trial with card on file allows up to 10 total links and no groups
		_, err = userController.UpdateSubscriptionState(trialUser.ID, SubscriptionStateUpdate{
			Tier:               models.TierTrial,
			SubscriptionStatus: models.SubscriptionStatusTrialing,
			HasPaymentMethod:   true,
			TrialEndsAt:        &future,
		})
		assert.Nil(t, err)

		_, err = urlsController.CreateUrlGroup("trial1", trialUser.ID)
		assert.ErrorIs(t, err, UrlGroupTierError)
		status, _ = UrlGroupTierError.ErrorDetails()
		assert.Equal(t, 402, status)

		for i := 0; i < 10; i++ {
			_, err = urlsController.CreateRandomShortUrl(fmt.Sprintf("https://trial%d.example.com", i), trialUser.ID)
			assert.Nil(t, err)
		}
		_, err = urlsController.CreateRandomShortUrl("https://trial11.example.com", trialUser.ID)
		assert.ErrorIs(t, err, TrialLinkLimitError)
		status, _ = TrialLinkLimitError.ErrorDetails()
		assert.Equal(t, 402, status)

		// Expired trial is read-only
		past := time.Now().Add(-1 * time.Hour)
		_, err = userController.UpdateSubscriptionState(trialUser.ID, SubscriptionStateUpdate{
			Tier:               models.TierTrial,
			SubscriptionStatus: models.SubscriptionStatusTrialing,
			HasPaymentMethod:   true,
			TrialEndsAt:        &past,
		})
		assert.Nil(t, err)
		_, err = urlsController.CreateRandomShortUrl("https://expired.example.com", trialUser.ID)
		assert.ErrorIs(t, err, AccountReadOnlyError)
	})

	t.Run("ProEnforcesGroupMinLengthMaxOneGroupAnd20LinksPerDay", func(t *testing.T) {
		proUser, _, err := userController.Create("user-pro-limits@test.com", "123456")
		assert.Nil(t, err)
		_, err = userController.UpdateSubscriptionState(proUser.ID, SubscriptionStateUpdate{
			Tier:               models.TierPro,
			SubscriptionStatus: models.SubscriptionStatusActive,
			HasPaymentMethod:   true,
		})
		assert.Nil(t, err)

		// Pro requires >= 5 char group name
		_, err = urlsController.CreateUrlGroup("abcd", proUser.ID)
		var urlErr *UrlError
		assert.ErrorAs(t, err, &urlErr)
		status, _ := urlErr.ErrorDetails()
		assert.Equal(t, 422, status)

		// First >= 5 char group succeeds; second fails with group limit
		_, err = urlsController.CreateUrlGroup("pro01", proUser.ID)
		assert.Nil(t, err)
		_, err = urlsController.CreateUrlGroup("pro02", proUser.ID)
		assert.ErrorIs(t, err, UrlGroupLimitError)
		status, _ = UrlGroupLimitError.ErrorDetails()
		assert.Equal(t, 402, status)

		// 20 links per 24h succeed, 21st hits daily limit
		var firstCreated *models.Url
		for i := 0; i < 20; i++ {
			created, createErr := urlsController.CreateRandomShortUrl(fmt.Sprintf("https://pro%d.example.com", i), proUser.ID)
			assert.Nil(t, createErr)
			if i == 0 {
				firstCreated = created
			}
		}
		_, err = urlsController.CreateRandomShortUrl("https://pro21.example.com", proUser.ID)
		assert.ErrorIs(t, err, ProDailyLinkLimitError)
		status, _ = ProDailyLinkLimitError.ErrorDetails()
		assert.Equal(t, 429, status)

		// Backdating one URL older than 24h frees a slot
		err = urlsController.db.Model(&models.Url{}).
			Where("id = ? AND url_group_id = ?", firstCreated.ID, firstCreated.UrlGroupID).
			Update("created_at", time.Now().Add(-25*time.Hour)).Error
		assert.Nil(t, err)

		_, err = urlsController.CreateRandomShortUrl("https://pro-after-24h.example.com", proUser.ID)
		assert.Nil(t, err)
	})

	t.Run("MaxEnforces3CharMin10GroupsAnd10LinksPerMinuteSafetyLimit", func(t *testing.T) {
		maxUser, _, err := userController.Create("user-max-limits@test.com", "123456")
		assert.Nil(t, err)
		_, err = userController.UpdateSubscriptionState(maxUser.ID, SubscriptionStateUpdate{
			Tier:               models.TierMax,
			SubscriptionStatus: models.SubscriptionStatusActive,
			HasPaymentMethod:   true,
		})
		assert.Nil(t, err)

		// 1-char and 2-char groups rejected
		for _, shortName := range []string{"x", "xy"} {
			_, err = urlsController.CreateUrlGroup(shortName, maxUser.ID)
			var urlErr *UrlError
			assert.ErrorAs(t, err, &urlErr)
			status, _ := urlErr.ErrorDetails()
			assert.Equal(t, 422, status)
		}

		// 3-char group and up to 10 groups succeed; 11th rejected
		for i := 0; i < 10; i++ {
			name := fmt.Sprintf("m%02d", i)
			_, err = urlsController.CreateUrlGroup(name, maxUser.ID)
			assert.Nil(t, err)
		}
		_, err = urlsController.CreateUrlGroup("m10", maxUser.ID)
		assert.ErrorIs(t, err, UrlGroupLimitError)

		// 10 links per minute safety limit; 11th blocked
		var firstCreated *models.Url
		for i := 0; i < 10; i++ {
			created, createErr := urlsController.CreateRandomShortUrl(fmt.Sprintf("https://max%d.example.com", i), maxUser.ID)
			assert.Nil(t, createErr)
			if i == 0 {
				firstCreated = created
			}
		}
		_, err = urlsController.CreateRandomShortUrl("https://max11.example.com", maxUser.ID)
		assert.ErrorIs(t, err, MaxMinuteLinkLimitError)
		status, _ := MaxMinuteLinkLimitError.ErrorDetails()
		assert.Equal(t, 429, status)

		// Backdating one URL older than 1 minute frees a slot
		err = urlsController.db.Model(&models.Url{}).
			Where("id = ? AND url_group_id = ?", firstCreated.ID, firstCreated.UrlGroupID).
			Update("created_at", time.Now().Add(-2*time.Minute)).Error
		assert.Nil(t, err)

		_, err = urlsController.CreateRandomShortUrl("https://max-after-1m.example.com", maxUser.ID)
		assert.Nil(t, err)

		// Suspended billing risk flag renders account read-only
		_, err = userController.UpdateSubscriptionState(maxUser.ID, SubscriptionStateUpdate{
			Tier:               models.TierMax,
			SubscriptionStatus: models.SubscriptionStatusActive,
			HasPaymentMethod:   true,
			BillingRiskFlag:    models.BillingRiskSuspended,
		})
		assert.Nil(t, err)
		_, err = urlsController.CreateRandomShortUrl("https://suspended.example.com", maxUser.ID)
		assert.ErrorIs(t, err, AccountReadOnlyError)
	})

	t.Run("GroupedAndUngroupedLookupsAreScoped", func(t *testing.T) {
		urlGroup, err := urlsController.CreateUrlGroup("grpdup", user.ID)
		assert.Nil(t, err)

		groupedUrl, err := urlsController.CreateSpecificShortUrlInGroup("same01", "https://group.example.com", user.ID, urlGroup.ID)
		assert.Nil(t, err)
		assert.EqualValues(t, urlGroup.ID, groupedUrl.UrlGroupID)

		ungroupedUrl, err := urlsController.CreateSpecificShortUrl("same01", "https://default.example.com", user.ID)
		assert.Nil(t, err)
		assert.EqualValues(t, uint64(0), ungroupedUrl.UrlGroupID)

		defaultLookup, err := urlsController.GetUrlWithShortCode("same01")
		assert.Nil(t, err)
		assert.Equal(t, "https://default.example.com", defaultLookup.LongURL)
		assert.EqualValues(t, uint64(0), defaultLookup.UrlGroupID)

		groupedLookup, err := urlsController.GetUrlWithShortCodeInGroup("same01", urlGroup.ID)
		assert.Nil(t, err)
		assert.Equal(t, "https://group.example.com", groupedLookup.LongURL)
		assert.EqualValues(t, urlGroup.ID, groupedLookup.UrlGroupID)

		lookupGroup, err := urlsController.GetUrlGroupByShortPath("grpdup")
		assert.Nil(t, err)
		assert.EqualValues(t, urlGroup.ID, lookupGroup.ID)
	})

	t.Run("MissingUrlGroupReturnsTypedError", func(t *testing.T) {
		_, err := urlsController.GetUrlGroupByShortPath("missinggrp")
		assert.True(t, errors.Is(err, UrlGroupNotFound))
	})

	t.Run("GetUrlInfo", func(t *testing.T) {
		// Add a new URL
		url, err := urlsController.CreateSpecificShortUrl("test123", "https://example.com", user.ID)
		assert.Nil(t, err)
		assert.NotNil(t, url)

		// Fetch the URL info
		longUrl, hitCount, err := urlsController.GetUrlInfo("test123")
		assert.Nil(t, err)
		assert.Equal(t, "https://example.com", longUrl)
		assert.Equal(t, int64(0), hitCount)

		// Simulate a hit
		eventsController.LogRedirectAsync(&EventRedirectData{
			ShortUrlID: url.ID,
			UrlGroupID: url.UrlGroupID,
			ShortURL:   url.ShortURL,
			CreatorID:  url.CreatorID,
			IPAddress:  "127.0.0.1",
			UserAgent:  "test-agent",
			Referer:    "test-referer",
		})

		time.Sleep(200 * time.Millisecond)

		// Fetch the URL info again
		longUrl, hitCount, err = urlsController.GetUrlInfo("test123")
		assert.Nil(t, err)
		assert.Equal(t, "https://example.com", longUrl)
		assert.Equal(t, int64(1), hitCount)
	})

	t.Run("GetUrls", func(t *testing.T) {
		// Add a new URL
		url, err := urlsController.CreateSpecificShortUrl("test456", "https://example.com", user.ID)
		assert.Nil(t, err)
		assert.NotNil(t, url)

		// Fetch URLs by user ID
		urls, err := urlsController.GetUrls(&user.ID)
		assert.Nil(t, err)
		assert.NotNil(t, urls)
		assert.Greater(t, len(urls), 0)
		assert.Equal(t, user.ID, urls[0].CreatorID)
	})

	t.Run("GetAllUrlsByAdmin", func(t *testing.T) {
		// Add a new URL
		url, err := urlsController.CreateSpecificShortUrl("test777", "https://example.com", user.ID)
		assert.Nil(t, err)
		assert.NotNil(t, url)

		// Fetch all URLs
		var u *uint64
		urls, err := urlsController.GetUrls(u)
		assert.Nil(t, err)
		assert.Greater(t, len(urls), 0)
		_, found := lo.Find(urls, func(item models.Url) bool {
			return item.ShortURL == "test777"
		})
		assert.True(t, found)
		groupedUrl, ok := lo.Find(urls, func(item models.Url) bool {
			return item.UrlGroupID != 0
		})
		assert.True(t, ok)
		assert.NotEmpty(t, groupedUrl.UrlGroup.ShortPath)
	})
}

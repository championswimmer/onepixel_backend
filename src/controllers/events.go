package controllers

import (
	"errors"
	"fmt"
	"onepixel_backend/src/db"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/utils/applogger"
	"onepixel_backend/src/utils/clientinfo"
	posthogutil "onepixel_backend/src/utils/posthog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/oschwald/geoip2-golang"
	"github.com/samber/lo"
	"gorm.io/gorm"
)

type EventsController struct {
	// event logging eventDb (not the main app eventDb)
	eventDb *gorm.DB
	geoipDB *geoip2.Reader
}

func CreateEventsController() *EventsController {
	return &EventsController{
		eventDb: db.GetEventsDB(),
		geoipDB: db.GetGeoIPDB(),
	}
}

type EventRedirectData struct {
	ShortUrlID uint64
	UrlGroupID uint64
	ShortURL   string
	CreatorID  uint64
	IPAddress  string
	UserAgent  string
	Referer    string
}

// synced is a synchronized locker to access user-specific views
var synced = lo.Synchronize()

func (c *EventsController) getViewForUser(userId uint64) *gorm.DB {
	var evdb *gorm.DB
	synced.Do(func() {
		viewName := (&models.EventRedirect{}).TableName() + "_" + fmt.Sprint(userId)
		viewOption := gorm.ViewOption{
			Replace: true,
			Query:   c.eventDb.Model(&models.EventRedirect{}).Where("creator_id = ?", userId),
		}
		lo.Try(func() error {
			err := c.eventDb.Migrator().CreateView(viewName, viewOption)
			if err != nil {
				applogger.Error("getViewForUser: failed to create view for user id: ", userId, err)
			}
			return err
		})
		evdb = c.eventDb.Table(viewName)
	})
	return evdb
}

func (c *EventsController) LogRedirectAsync(redirData *EventRedirectData) {
	lo.Async(func() uuid.UUID {

		event := &models.EventRedirect{
			ID:         uuid.New(),
			ShortURL:   redirData.ShortURL,
			ShortUrlID: redirData.ShortUrlID,
			UrlGroupID: redirData.UrlGroupID,
			CreatorID:  redirData.CreatorID,
			UserAgent:  redirData.UserAgent,
			IPAddress:  redirData.IPAddress,
			Referer:    redirData.Referer,
		}
		lo.TryCatchWithErrorValue(func() error {
			geoIpData, err := clientinfo.GetGeoIpDataFromIP(c.geoipDB, redirData.IPAddress)
			event.GeoIpData = *geoIpData
			return err
		}, func(e any) {
			applogger.Warn("LogRedirectAsync: failed to get geoip data: ", e)
		})

		lo.Try(func() error {
			tx := c.eventDb.Create(event)
			if tx.Error != nil {
				applogger.Error("LogRedirectAsync: failed to create event redirect: ", tx.Error)
			}
			return tx.Error
		})

		// Fire PostHog redirect event
		go (func() {
			properties := map[string]interface{}{
				"short_url":    redirData.ShortURL,
				"short_url_id": redirData.ShortUrlID,
				"url_group_id": redirData.UrlGroupID,
				"user_agent":   redirData.UserAgent,
				"ip_address":   redirData.IPAddress,
				"referer":      redirData.Referer,
			}

			// Add geo data if available
			if event.GeoIpData.LocationCity != "" {
				properties["city"] = event.GeoIpData.LocationCity
			}
			if event.GeoIpData.LocationCountry != "" {
				properties["country"] = event.GeoIpData.LocationCountry
			}

			// Use creator ID as distinct ID, fallback to IP if not available
			distinctId := strconv.FormatUint(redirData.CreatorID, 10)
			if distinctId == "0" {
				distinctId = redirData.IPAddress
			}

			posthogutil.TrackEvent(distinctId, "redirect", properties)
		})()

		return event.ID
	})

}

func (c *EventsController) GetRedirectsCountForUserId(userId uint64) ([]models.EventRedirectCountView, error) {
	view := c.getViewForUser(userId)
	rows, err := view.Model(&models.EventRedirect{}).
		Select("count(id) as redirects, short_url").
		Group("short_url").
		Rows()

	if err != nil {
		applogger.Error("GetRedirectsCountForUserId: ", err)
		return nil, err
	}
	data := make([]models.EventRedirectCountView, 0)
	for rows.Next() {
		var d models.EventRedirectCountView
		lo.Must0(view.Model(&models.EventRedirect{}).ScanRows(rows, &d))
		data = append(data, d)
	}
	return data, nil
}

func (c *EventsController) GetRedirectsCountForShortCode(shortcode string) (int64, error) {
	var count int64
	err := c.eventDb.Model(&models.EventRedirect{}).Where("short_url = ?", shortcode).Count(&count).Error
	if err != nil {
		applogger.Error("GetRedirectsCountForShortCode: ", err)
		return 0, err
	}
	return count, nil
}

// canonicalShortURL is the short_url value the redirect path logs for a URL:
// `code` for the default group and `group/code` for a grouped URL.
// url.UrlGroup must be loaded for grouped URLs.
func canonicalShortURL(url *models.Url) (string, error) {
	if url.UrlGroupID == _defaultUrlGroupId {
		return url.ShortURL, nil
	}
	if url.UrlGroup.ShortPath == "" {
		return "", errors.New("url group is not loaded for grouped url")
	}
	return url.UrlGroup.ShortPath + "/" + url.ShortURL, nil
}

// GetRedirectsCountForUrl counts the redirects of a URL by the canonical short_url
// logged by the redirect path. For a grouped URL url.UrlGroup must be loaded.
func (c *EventsController) GetRedirectsCountForUrl(url *models.Url) (int64, error) {
	shortURL, err := canonicalShortURL(url)
	if err != nil {
		return 0, err
	}
	return c.countRedirects(c.eventDb.Where("short_url = ?", shortURL))
}

func (c *EventsController) countRedirects(query *gorm.DB) (int64, error) {
	var count int64
	if err := query.Model(&models.EventRedirect{}).Count(&count).Error; err != nil {
		applogger.Error("countRedirects: ", err)
		return 0, err
	}
	return count, nil
}

const _topBucketsLimit = 5

// GetRedirectStatsForUrl returns the total, rolling 24h/7d/30d (relative to now) hit counts,
// the last hit time and the top 5 countries and referers of a URL.
// For a grouped URL url.UrlGroup must be loaded.
func (c *EventsController) GetRedirectStatsForUrl(url *models.Url, now time.Time) (*models.UrlStats, error) {
	shortURL, err := canonicalShortURL(url)
	if err != nil {
		return nil, err
	}
	forUrl := func() *gorm.DB { return c.eventDb.Model(&models.EventRedirect{}).Where("short_url = ?", shortURL) }

	stats := &models.UrlStats{TopCountries: []models.CountBucket{}, TopReferers: []models.CountBucket{}}
	if stats.TotalHits, err = c.countRedirects(forUrl()); err != nil {
		return nil, err
	}
	windows := []struct {
		since time.Time
		into  *int64
	}{
		{now.Add(-24 * time.Hour), &stats.HitsLast24h},
		{now.Add(-7 * 24 * time.Hour), &stats.HitsLast7d},
		{now.Add(-30 * 24 * time.Hour), &stats.HitsLast30d},
	}
	for _, w := range windows {
		if *w.into, err = c.countRedirects(forUrl().Where("created_at >= ?", w.since)); err != nil {
			return nil, err
		}
	}
	if stats.TotalHits == 0 {
		// aggregates over zero rows are not reliable (ClickHouse max() gives the epoch, not NULL)
		return stats, nil
	}

	var last models.EventRedirect
	if err = forUrl().Select("created_at").Order("created_at desc").Take(&last).Error; err != nil {
		applogger.Error("GetRedirectStatsForUrl: last hit: ", err)
		return nil, err
	}
	stats.LastHitAt = &last.CreatedAt

	if stats.TopCountries, err = c.topBuckets(forUrl(), "location_country"); err != nil {
		return nil, err
	}
	if stats.TopReferers, err = c.topBuckets(forUrl(), "referer"); err != nil {
		return nil, err
	}
	return stats, nil
}

// topBuckets returns the most frequent non-empty values of a column, most hits first
func (c *EventsController) topBuckets(query *gorm.DB, column string) ([]models.CountBucket, error) {
	buckets := []models.CountBucket{}
	err := query.
		Select(column + " as bucket_value, count(*) as hits").
		Where(column + " <> ''").
		Group(column).
		Order("hits desc, " + column + " asc").
		Limit(_topBucketsLimit).
		Scan(&buckets).Error
	if err != nil {
		applogger.Error("topBuckets: ", column, err)
		return nil, err
	}
	return buckets, nil
}

/*
```clickhouse
select count(id)                                 as redirects,
       location_city || ', ' || location_country as city,
       short_url
from events_redirect
where created_at >= '2024-02-18'
  and created_at <= '2024-02-19'
group by short_url,
         location_city,
         location_country
order by redirects desc
```
*/

package dtos

import (
	"onepixel_backend/src/config"
	"onepixel_backend/src/db/models"
	"time"
)

/// Requests

type CreateUrlRequest struct {
	LongUrl string `json:"long_url" jsonschema:"The destination URL that the short link redirects to"`
}

type CreateUrlGroupRequest struct {
	ShortPath string `json:"short_path" jsonschema:"Name of the URL group, used as the path prefix of its short links"`
	// CreatorID is optional for authenticated users (defaults to the caller, and must match if given).
	// It is required only when an admin API key is used without a user JWT.
	CreatorID uint64 `json:"creator_id,omitempty" jsonschema:"Owner of the group, only needed with an admin API key"`
}

// UpdateUrlRequest changes the destination of an existing short URL.
type UpdateUrlRequest struct {
	LongUrl string `json:"long_url" jsonschema:"The new destination URL that the short link redirects to"`
}

// UrlRef identifies one short URL by its group and short code.
type UrlRef struct {
	Group     string `json:"group,omitempty" jsonschema:"Name of the URL group the short link is in, omit for the default group"`
	ShortCode string `json:"short_code" jsonschema:"The short code of the link, without the group"`
}

/// Responses

type UrlResponse struct {
	ShortURL  string    `json:"short_url" example:"https://1px.li/nhg145" jsonschema:"The full short link, including the group when there is one"` // Example url will pick up host and protocol(http/https) based on the env
	LongURL   string    `json:"long_url" example:"https://www.google.com" jsonschema:"The destination URL that the short link redirects to"`
	CreatorID uint64    `json:"creator_id" example:"1" jsonschema:"ID of the user who created the link"`
	ShortCode string    `json:"short_code" example:"nhg145" jsonschema:"The short code of the link, without the group"`
	Group     string    `json:"group,omitempty" example:"teamA" jsonschema:"Name of the URL group the link is in, absent for the default group"`
	CreatedAt time.Time `json:"created_at" jsonschema:"When the link was created"`
}

// CountBucket is a value (for example a country) together with the number of hits it accounts for.
type CountBucket struct {
	Value string `json:"value" example:"IN" jsonschema:"The country or referer"`
	Hits  int64  `json:"hits" example:"12" jsonschema:"Number of redirects with this value"`
}

// UrlDetailsResponse is a short URL together with its redirect statistics.
type UrlDetailsResponse struct {
	ShortURL     string        `json:"short_url" example:"https://1px.li/nhg145" jsonschema:"The full short link, including the group when there is one"`
	LongURL      string        `json:"long_url" example:"https://www.google.com" jsonschema:"The destination URL that the short link redirects to"`
	CreatorID    uint64        `json:"creator_id" example:"1" jsonschema:"ID of the user who created the link"`
	ShortCode    string        `json:"short_code" example:"nhg145" jsonschema:"The short code of the link, without the group"`
	Group        string        `json:"group,omitempty" example:"teamA" jsonschema:"Name of the URL group the link is in, absent for the default group"`
	CreatedAt    time.Time     `json:"created_at" jsonschema:"When the link was created"`
	HitCount     int64         `json:"hit_count" jsonschema:"Total number of redirects ever served"`
	HitsLast24h  int64         `json:"hits_last_24h" jsonschema:"Number of redirects in the last 24 hours"`
	HitsLast7d   int64         `json:"hits_last_7d" jsonschema:"Number of redirects in the last 7 days"`
	HitsLast30d  int64         `json:"hits_last_30d" jsonschema:"Number of redirects in the last 30 days"`
	LastHitAt    *time.Time    `json:"last_hit_at,omitempty" jsonschema:"When the link was last visited, absent if it never was"`
	TopCountries []CountBucket `json:"top_countries" jsonschema:"The top 5 visitor countries by number of redirects"`
	TopReferers  []CountBucket `json:"top_referers" jsonschema:"The top 5 referers by number of redirects"`
}

// UrlListResponse is one page of short URLs.
type UrlListResponse struct {
	Urls   []UrlResponse `json:"urls" jsonschema:"The short links on this page"`
	Total  int64         `json:"total" jsonschema:"Total number of links matching the filter, across all pages"`
	Limit  int           `json:"limit" jsonschema:"Maximum number of links per page"`
	Offset int           `json:"offset" jsonschema:"Number of links skipped before this page"`
}

type UrlGroupResponse struct {
	ShortPath string `json:"short_path" example:"teamA" jsonschema:"Name of the URL group"`
	CreatorID uint64 `json:"creator_id" example:"1" jsonschema:"ID of the user who owns the group"`
}

// UrlGroupListResponse lists URL groups.
type UrlGroupListResponse struct {
	Groups []UrlGroupResponse `json:"groups" jsonschema:"The URL groups"`
}

type UrlInfoResponse struct {
	LongURL  string `json:"long_url" jsonschema:"The destination URL that the short link redirects to"`
	HitCount int64  `json:"hit_count" jsonschema:"Total number of redirects ever served"`
}

/// Converters

// urlGroupName is the name of the group of a URL, empty for the default group or an unloaded group.
func urlGroupName(url *models.Url) string {
	if url.UrlGroupID == 0 {
		return ""
	}
	return url.UrlGroup.ShortPath
}

func CreateUrlResponse(url *models.Url) UrlResponse {
	shortURL := url.ShortURL
	group := urlGroupName(url)
	if group != "" {
		shortURL = group + "/" + shortURL
	}
	return UrlResponse{
		ShortURL:  config.RedirUrlBase + shortURL,
		LongURL:   url.LongURL,
		CreatorID: url.CreatorID,
		ShortCode: url.ShortURL,
		Group:     group,
		CreatedAt: url.CreatedAt,
	}
}

// CreateUrlDetailsResponse converts a URL and its statistics (zero statistics when nil).
func CreateUrlDetailsResponse(url *models.Url, stats *models.UrlStats) UrlDetailsResponse {
	if stats == nil {
		stats = &models.UrlStats{}
	}
	u := CreateUrlResponse(url)
	return UrlDetailsResponse{
		ShortURL:     u.ShortURL,
		LongURL:      u.LongURL,
		CreatorID:    u.CreatorID,
		ShortCode:    u.ShortCode,
		Group:        u.Group,
		CreatedAt:    u.CreatedAt,
		HitCount:     stats.TotalHits,
		HitsLast24h:  stats.HitsLast24h,
		HitsLast7d:   stats.HitsLast7d,
		HitsLast30d:  stats.HitsLast30d,
		LastHitAt:    stats.LastHitAt,
		TopCountries: createCountBuckets(stats.TopCountries),
		TopReferers:  createCountBuckets(stats.TopReferers),
	}
}

func createCountBuckets(buckets []models.CountBucket) []CountBucket {
	res := make([]CountBucket, 0, len(buckets))
	for _, b := range buckets {
		res = append(res, CountBucket{Value: b.Value, Hits: b.Hits})
	}
	return res
}

// CreateUrlListResponse converts a page of URLs; limit and offset are echoed back as given.
func CreateUrlListResponse(urls []models.Url, total int64, limit int, offset int) UrlListResponse {
	res := UrlListResponse{Urls: make([]UrlResponse, 0, len(urls)), Total: total, Limit: limit, Offset: offset}
	for _, url := range urls {
		res.Urls = append(res.Urls, CreateUrlResponse(&url))
	}
	return res
}

// CreateUrlGroupListResponse converts a list of URL groups.
func CreateUrlGroupListResponse(groups []models.UrlGroup) UrlGroupListResponse {
	res := UrlGroupListResponse{Groups: make([]UrlGroupResponse, 0, len(groups))}
	for _, group := range groups {
		res.Groups = append(res.Groups, CreateUrlGroupResponse(&group))
	}
	return res
}

func CreateUrlGroupResponse(group *models.UrlGroup) UrlGroupResponse {
	return UrlGroupResponse{
		ShortPath: group.ShortPath,
		CreatorID: group.CreatorID,
	}
}

func CreateUrlInfoResponse(longUrl string, hitCount int64) UrlInfoResponse {
	return UrlInfoResponse{
		LongURL:  longUrl,
		HitCount: hitCount,
	}
}

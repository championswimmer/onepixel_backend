package dtos

import (
	commondtos "onepixel_backend/common/dtos"
	"onepixel_backend/src/config"
	"onepixel_backend/src/db/models"
)

/// Requests

type CreateUrlRequest = commondtos.CreateUrlRequest
type CreateUrlGroupRequest = commondtos.CreateUrlGroupRequest
type UpdateUrlRequest = commondtos.UpdateUrlRequest
type UrlRef = commondtos.UrlRef

/// Responses

type UrlResponse = commondtos.UrlResponse
type CountBucket = commondtos.CountBucket
type UrlDetailsResponse = commondtos.UrlDetailsResponse
type UrlListResponse = commondtos.UrlListResponse
type UrlGroupResponse = commondtos.UrlGroupResponse
type UrlGroupListResponse = commondtos.UrlGroupListResponse
type UrlInfoResponse = commondtos.UrlInfoResponse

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
		HitCount:  url.HitCount,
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

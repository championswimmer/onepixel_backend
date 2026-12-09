package dtos

import "time"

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
	ShortURL  string    `json:"short_url" example:"https://1px.li/nhg145" jsonschema:"The full short link, including the group when there is one"`
	LongURL   string    `json:"long_url" example:"https://www.google.com" jsonschema:"The destination URL that the short link redirects to"`
	CreatorID uint64    `json:"creator_id" example:"1" jsonschema:"ID of the user who created the link"`
	ShortCode string    `json:"short_code" example:"nhg145" jsonschema:"The short code of the link, without the group"`
	Group     string    `json:"group,omitempty" example:"teamA" jsonschema:"Name of the URL group the link is in, absent for the default group"`
	CreatedAt time.Time `json:"created_at" jsonschema:"When the link was created"`
	HitCount  int64     `json:"hit_count" example:"12" jsonschema:"Approximate number of redirects served, kept cheap for listings; the link's details have the exact count"`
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

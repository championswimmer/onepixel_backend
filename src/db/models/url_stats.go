package models

import "time"

// CountBucket is one row of a "top N" aggregation: a value and how many hits it got.
// The column aliases deliberately avoid the SQL words `key` and `count` (ClickHouse).
type CountBucket struct {
	Value string `gorm:"column:bucket_value"`
	Hits  int64  `gorm:"column:hits"`
}

// UrlStats are the redirect statistics of a single short URL.
type UrlStats struct {
	// TotalHits is the number of redirects ever served for the URL
	TotalHits int64
	// HitsLast24h, HitsLast7d and HitsLast30d count redirects inside those rolling windows
	HitsLast24h int64
	HitsLast7d  int64
	HitsLast30d int64
	// LastHitAt is the time of the most recent redirect, nil when there has been none
	LastHitAt *time.Time
	// TopCountries and TopReferers hold up to 5 buckets, most hits first
	TopCountries []CountBucket
	TopReferers  []CountBucket
}

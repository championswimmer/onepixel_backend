package controllers

import (
	"onepixel_backend/src/db"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/utils/applogger"
	"sync"
	"time"

	"gorm.io/gorm"
)

const _hitCountFlushInterval = 5 * time.Second

// urlKey identifies a url row: the primary key is the pair of group id and id
type urlKey struct{ groupID, id uint64 }

// pendingHits are the redirects not yet added to the urls' hit_count
var (
	pendingHits   = map[urlKey]int64{}
	pendingHitsMu sync.Mutex
)

// RecordHit counts a redirect of the url. It only touches memory, so it never slows a redirect down;
// the counts are written to the urls table in batches (see RunHitFlusher).
//
// The count is approximate, and so is kept for cheap listings only: hits not yet flushed are lost if
// the process dies, and a failed write is dropped. The events DB stays the exact source of truth.
func RecordHit(url *models.Url) {
	pendingHitsMu.Lock()
	pendingHits[urlKey{url.UrlGroupID, url.ID}]++
	pendingHitsMu.Unlock()
}

// RunHitFlusher flushes the recorded hits every few seconds, forever. Run it in its own goroutine.
func RunHitFlusher() {
	for range time.Tick(_hitCountFlushInterval) {
		FlushHitCounts()
	}
}

// FlushHitCounts adds the recorded hits to the hit_count of their urls, one update per url.
// Several instances can flush at once: the counts just add up.
func FlushHitCounts() {
	pendingHitsMu.Lock()
	hits := pendingHits
	pendingHits = map[urlKey]int64{}
	pendingHitsMu.Unlock()

	appDb := db.GetAppDB()
	for key, n := range hits {
		err := appDb.Model(&models.Url{}).
			Where("url_group_id = ? AND id = ?", key.groupID, key.id).
			UpdateColumn("hit_count", gorm.Expr("hit_count + ?", n)).Error
		if err != nil {
			applogger.Warn("FlushHitCounts: dropped ", n, " hits of url ", key.groupID, "/", key.id, ": ", err)
		}
	}
}

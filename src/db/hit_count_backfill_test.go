package db

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"onepixel_backend/src/db/models"
)

func memoryDB(t *testing.T) *gorm.DB {
	t.Helper()
	d, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	assert.Nil(t, err)
	sqlDB, err := d.DB()
	assert.Nil(t, err)
	sqlDB.SetMaxOpenConns(1) // every connection to :memory: is a database of its own
	return d
}

func TestBackfillHitCounts(t *testing.T) {
	appDb, eventsDb := memoryDB(t), memoryDB(t)
	assert.Nil(t, appDb.AutoMigrate(&models.Url{}))
	assert.Nil(t, eventsDb.AutoMigrate(&models.EventRedirect{}))

	// the same url id in two groups are two urls; the third url has no events
	for _, u := range []models.Url{{ID: 1, UrlGroupID: 0, ShortURL: "a"}, {ID: 1, UrlGroupID: 7, ShortURL: "a"}, {ID: 2, UrlGroupID: 0, ShortURL: "b"}} {
		assert.Nil(t, appDb.Create(&u).Error)
	}
	for _, e := range []models.EventRedirect{{ShortUrlID: 1, UrlGroupID: 0}, {ShortUrlID: 1, UrlGroupID: 0}, {ShortUrlID: 1, UrlGroupID: 7}} {
		e.ID = uuid.New()
		assert.Nil(t, eventsDb.Create(&e).Error)
	}

	assert.Nil(t, backfillHitCounts(appDb, eventsDb))

	hits := func(groupID, id uint64) int64 {
		var u models.Url
		assert.Nil(t, appDb.Where("url_group_id = ? AND id = ?", groupID, id).First(&u).Error)
		return u.HitCount
	}
	assert.EqualValues(t, 2, hits(0, 1))
	assert.EqualValues(t, 1, hits(7, 1))
	assert.EqualValues(t, 0, hits(0, 2))

	// running it again sets the same counts instead of adding to them
	assert.Nil(t, backfillHitCounts(appDb, eventsDb))
	assert.EqualValues(t, 2, hits(0, 1))
}

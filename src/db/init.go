package db

import (
	"os"
	"sync"

	"onepixel_backend/src/config"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/utils"
	"onepixel_backend/src/utils/applogger"

	"github.com/oschwald/geoip2-golang"

	"github.com/samber/lo"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var appDb *gorm.DB        // singleton
var eventsDb *gorm.DB     // singleton
var reader *geoip2.Reader // singleton
var createAppDbOnce sync.Once
var createEventsDbOnce sync.Once
var createGeoIPDbOnce sync.Once

const urlGroupShortPathIndexName = "idx_url_groups_short_path"
const urlGroupScopedShortCodeIndexName = "idx_urls_group_shortcode"

func getGormConfig() (dbConfig *gorm.Config) {
	dbConfig = &gorm.Config{
		TranslateError: true,
	}
	var dbLogLevel logger.LogLevel = lo.Switch[string, logger.LogLevel](config.DBLogging).
		Case("info", logger.Info).
		Case("warn", logger.Warn).
		Case("error", logger.Error).
		Default(logger.Error)

	dbConfig.Logger = logger.Default.LogMode(dbLogLevel)
	return
}

type DatabaseProvider func(dbUrl string, config *gorm.Config) *gorm.DB

var dbProviders map[string]DatabaseProvider = map[string]DatabaseProvider{}

func InjectDBProvider(name string, provider DatabaseProvider) {
	dbProviders[name] = provider
}

func init() {
	if config.UseFileDB {
		InjectDBProvider("sqlite", ProvideSqliteDB)
		InjectDBProvider("duckdb", ProvideDuckDB)
	} else {
		InjectDBProvider("postgres", ProvidePostgresDB)
		InjectDBProvider("clickhouse", ProvideClickhouseDB)
	}
}

func GetAppDB() *gorm.DB {

	createAppDbOnce.Do(func() {
		applogger.Warn("App: Initialising database")
		switch config.DBDialect {
		case "sqlite":
			appDb = dbProviders["sqlite"](config.DBUrl, getGormConfig())
			break
		case "postgres":
			appDb = dbProviders["postgres"](config.DBUrl, getGormConfig())
			break
		default:
			panic("Database config incorrect")
		}

		lo.Must0(appDb.AutoMigrate(&models.User{}))
		lo.Must0(appDb.AutoMigrate(&models.UrlGroup{}))
		// the migration that adds hit_count also starts it off from the redirects logged so far
		needsHitCountBackfill := appDb.Migrator().HasTable(&models.Url{}) && !appDb.Migrator().HasColumn(&models.Url{}, "HitCount")
		lo.Must0(appDb.AutoMigrate(&models.Url{}))
		if needsHitCountBackfill {
			applogger.Info("App: backfilling urls hit_count from the events db")
			if err := backfillHitCounts(appDb, GetEventsDB()); err != nil {
				// not fatal: the counts just start from 0
				applogger.Error("App: backfilling urls hit_count failed: ", err)
			}
		}
		lo.Must0(appDb.AutoMigrate(&models.StripeWebhookEvent{}))
		lo.Must0(ensureAppIndexes(appDb))
	})

	return appDb
}

// backfillHitCounts sets the hit_count of every url to the number of its redirects in the events db.
// It runs on startup, before any redirect is served, so it can set the counts instead of adding to them.
func backfillHitCounts(appDb *gorm.DB, eventsDb *gorm.DB) error {
	var totals []struct {
		ShortUrlID uint64
		UrlGroupID uint64
		Hits       int64
	}
	err := eventsDb.Model(&models.EventRedirect{}).
		Select("short_url_id, url_group_id, count(*) as hits").
		Group("short_url_id, url_group_id").
		Scan(&totals).Error
	if err != nil {
		return err
	}
	for _, t := range totals {
		err := appDb.Model(&models.Url{}).
			Where("url_group_id = ? AND id = ?", t.UrlGroupID, t.ShortUrlID).
			UpdateColumn("hit_count", t.Hits).Error
		if err != nil {
			return err
		}
	}
	return nil
}

func ensureAppIndexes(appDb *gorm.DB) error {
	migrator := appDb.Migrator()

	for _, legacyIndexName := range []string{"idx_urls_short_url", "uni_urls_short_url"} {
		if migrator.HasIndex(&models.Url{}, legacyIndexName) {
			applogger.Warn("App: dropping legacy urls short_url index ", legacyIndexName)
			if err := migrator.DropIndex(&models.Url{}, legacyIndexName); err != nil {
				return err
			}
		}
	}

	if !migrator.HasIndex(&models.UrlGroup{}, urlGroupShortPathIndexName) {
		applogger.Info("App: creating url_groups short path index")
		if err := migrator.CreateIndex(&models.UrlGroup{}, urlGroupShortPathIndexName); err != nil {
			return err
		}
	}

	if !migrator.HasIndex(&models.Url{}, urlGroupScopedShortCodeIndexName) {
		applogger.Info("App: creating urls scoped shortcode index")
		if err := migrator.CreateIndex(&models.Url{}, urlGroupScopedShortCodeIndexName); err != nil {
			return err
		}
	}

	indexStatements := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_stripe_customer_id ON users (stripe_customer_id) WHERE stripe_customer_id IS NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_stripe_subscription_id ON users (stripe_subscription_id) WHERE stripe_subscription_id IS NOT NULL`,
		`CREATE INDEX IF NOT EXISTS idx_urls_creator_created_at ON urls (creator_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_url_groups_creator_id ON url_groups (creator_id)`,
	}
	for _, stmt := range indexStatements {
		if err := appDb.Exec(stmt).Error; err != nil {
			return err
		}
	}

	return nil
}

func GetEventsDB() *gorm.DB {
	createEventsDbOnce.Do(func() {
		applogger.Warn("Events: Initialising database")

		switch config.EventDBDialect {
		case "clickhouse":
			eventsDb = dbProviders["clickhouse"](config.EventDBUrl, getGormConfig())
			break
		case "postgres":
			eventsDb = dbProviders["postgres"](config.EventDBUrl, getGormConfig())
			break
		case "duckdb":
			eventsDb = dbProviders["duckdb"](config.EventDBUrl, getGormConfig())
			break
		default:
			panic("EventDB config incorrect")
		}

		// try to automigrate
		err, success := lo.TryWithErrorValue(func() error {
			return eventsDb.AutoMigrate(&models.EventRedirect{})
		})
		if !success {
			applogger.Error("Events: AutoMigrate failed", err)
		}

	})

	return eventsDb
}

func GetGeoIPDB() *geoip2.Reader {

	// download file : https://git.io/GeoLite2-City.mmdb
	createGeoIPDbOnce.Do(func() {
		applogger.Warn("GeoIP: Initialising database")
		fresh := utils.IsFileFresh(30, "./GeoLite2-City.mmdb")
		if !fresh {
			applogger.Error("GeoIP: GeoLite2-City.mmdb is not fresh; downloading again")
			lo.Try(func() error {
				return os.Remove("./GeoLite2-City.mmdb")
			})
			lo.Must0(utils.DownloadFile("https://git.io/GeoLite2-City.mmdb", "./GeoLite2-City.mmdb"))
			applogger.Info("GeoIP: GeoLite2-City.mmdb downloaded")
		}

		reader = lo.Must(geoip2.Open("./GeoLite2-City.mmdb"))

	})

	return reader

}

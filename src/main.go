package main

import (
	"context"
	"fmt"
	"onepixel_backend/src/config"
	"onepixel_backend/src/controllers"
	"onepixel_backend/src/db"
	"onepixel_backend/src/server"
	"onepixel_backend/src/telemetry"
	"onepixel_backend/src/utils/applogger"
	"onepixel_backend/src/utils/applogger/otelsink"
	posthogutil "onepixel_backend/src/utils/posthog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/samber/lo"
)

func main() {
	// Telemetry is opt-in (OTEL_EXPORTER_OTLP_ENDPOINT); a failure to set it up must never stop the app.
	shutdownTelemetry, err := telemetry.Init(context.Background())
	if err != nil {
		applogger.Error("telemetry: init failed, continuing without telemetry: ", err)
	}
	if telemetry.Enabled() {
		otelsink.Register()
	}

	// Initialize the database
	appDb := db.GetAppDB()
	eventDb := db.GetEventsDB()
	geoipDb := db.GetGeoIPDB()

	// Create the app
	adminApp := server.CreateAdminApp()
	mainApp := server.CreateMainApp()

	go controllers.RunHitFlusher()

	app := fiber.New()

	// Add CORS middleware
	app.Use(cors.New(cors.Config{
		AllowOrigins:     config.AllowedOrigins,
		AllowCredentials: true,
	}))

	app.Use(func(c *fiber.Ctx) error {
		host := strings.Split(c.Hostname(), ":")[0]
		applogger.Debug("host: ", host)
		switch host {
		case config.AdminHost: // API and landing pages
			adminApp.Handler()(c.Context())
			return nil
		case config.MainHost: // the shortener site
			mainApp.Handler()(c.Context())
			return nil
		default:
			c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"message": "called via unsupported host",
			})
			return nil
		}
	})

	// Wait for interrupt signal to gracefully shutdown the server with a timeout of 30 seconds.
	// Use a buffered channel to avoid missing signals as recommended for signal.Notify
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM)
	signal.Notify(quit, syscall.SIGINT)

	// closed once the shutdown goroutine has finished, so main does not exit before it
	done := make(chan struct{})

	go func() {
		defer close(done)

		// Deferred so it is the LAST step of the shutdown (even if an earlier step panics):
		// flush and stop telemetry so everything logged and traced above is exported.
		defer func() {
			tctx, tcancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer tcancel()
			if err := shutdownTelemetry(tctx); err != nil {
				applogger.Error("telemetry: shutdown: ", err)
			}
		}()

		<-quit
		applogger.Info("Server is shutting down...")

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		// write out the redirects counted since the last flush, while the app DB is still open
		controllers.FlushHitCounts()

		lo.Must0(lo.Must(appDb.DB()).Close())
		lo.Must0(lo.Must(eventDb.DB()).Close())
		lo.Must0(geoipDb.Close())

		// Close PostHog client
		posthogutil.Close()

		lo.Must0(adminApp.ShutdownWithContext(ctx))
		lo.Must0(mainApp.ShutdownWithContext(ctx))
		lo.Must0(app.ShutdownWithContext(ctx))
	}()

	lo.Must0(app.Listen(fmt.Sprintf(":%s", config.Port)))
	// Listen returns as soon as the app is shut down; wait for the rest of the shutdown sequence
	<-done
}

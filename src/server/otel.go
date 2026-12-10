package server

import (
	"github.com/gofiber/contrib/otelfiber/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/utils"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// useOtel registers the middleware that traces and measures every request of a
// sub-app. Call it first, before any route. It uses the global OTel providers,
// which are no-ops unless telemetry.Init enabled exporting, so it is harmless
// when telemetry is off.
//
// They must be registered inside each sub-app (not on the outer host-dispatching
// app), because only there does fiber know the matched route pattern.
//
// Cardinality and privacy: nothing request-specific is exported.
//   - otelfiber sets http.route to the matched route PATTERN (e.g.
//     "/:shortcode"); requests that match no route report the pattern of the
//     last middleware ("/"), never the raw path.
//   - The span name is "<METHOD> <pattern>".
//   - url.path and url.full are overwritten with the pattern (a second
//     middleware sets them after routing, when the pattern is known), and
//     url.query is emptied, so short codes, group names, user ids and OAuth
//     codes or tokens in query strings never reach a span. The SDK keeps the
//     last value of a duplicated key, which is what makes the overrides work.
//   - Metric attributes only carry method, scheme, host, protocol, status code
//     and http.route.
//   - The client IP is not collected.
//
// This is a public edge service, so trace context is neither read from incoming
// requests (a client could otherwise force every one of its requests to be
// sampled) nor written to responses: an empty propagator is used.
func useOtel(app *fiber.App) {
	app.Use(
		otelfiber.Middleware(
			otelfiber.WithCollectClientIP(false),
			otelfiber.WithPropagators(propagation.NewCompositeTextMapPropagator()),
			otelfiber.WithSpanNameFormatter(func(c *fiber.Ctx) string {
				return c.Method() + " " + c.Route().Path
			}),
			// start-time placeholders: the real (pattern) values are set below, after routing
			otelfiber.WithCustomAttributes(func(c *fiber.Ctx) []attribute.KeyValue {
				return []attribute.KeyValue{
					attribute.String("url.path", ""),
					attribute.String("url.query", ""),
					attribute.String("url.full", ""),
				}
			}),
		),
		redactURLAttributes,
	)
}

// redactURLAttributes runs inside otelfiber's middleware. Once routing is done
// it replaces the span's url.path / url.full with the route pattern.
func redactURLAttributes(c *fiber.Ctx) error {
	err := c.Next()
	if span := trace.SpanFromContext(c.UserContext()); span.IsRecording() {
		pattern := c.Route().Path
		span.SetAttributes(
			attribute.String("url.path", pattern),
			attribute.String("url.full", utils.CopyString(c.Protocol()+"://"+c.Hostname()+pattern)),
		)
	}
	return err
}

package server

import (
	"github.com/gofiber/contrib/otelfiber/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/utils"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
)

// otelMiddleware traces and measures every request of a sub-app. It uses the
// global OTel providers, which are no-ops unless telemetry.Init enabled
// exporting, so it is harmless when telemetry is off.
//
// It must be registered inside each sub-app (not on the outer host-dispatching
// app), because only there does fiber know the matched route pattern.
//
// Cardinality: otelfiber sets http.route to the matched route PATTERN
// (e.g. "/:shortcode"), and requests that match no route report the pattern of
// the last middleware ("/"), never the raw path. The span name is
// "<METHOD> <pattern>" for the same reason. Metric attributes only carry the
// method, scheme, host, protocol, status code and http.route. The client IP is
// not collected.
//
// The raw url.path stays on (sampled) spans for debugging, but the query string
// is redacted (it can carry OAuth codes or tokens): url.query is emptied and
// url.full is rebuilt without it. Custom attributes are applied last and the
// SDK keeps the last value of a duplicated key, so they override otelfiber's.
//
// This is a public edge service, so trace context is neither read from incoming
// requests (a client could otherwise force every one of its requests to be
// sampled) nor written to responses: an empty propagator is used.
func otelMiddleware() fiber.Handler {
	return otelfiber.Middleware(
		otelfiber.WithCollectClientIP(false),
		otelfiber.WithCustomAttributes(func(c *fiber.Ctx) []attribute.KeyValue {
			return []attribute.KeyValue{
				attribute.String("url.query", ""),
				attribute.String("url.full", utils.CopyString(c.Protocol()+"://"+c.Hostname()+c.Path())),
			}
		}),
		otelfiber.WithPropagators(propagation.NewCompositeTextMapPropagator()),
		otelfiber.WithSpanNameFormatter(func(c *fiber.Ctx) string {
			return c.Method() + " " + c.Route().Path
		}),
	)
}

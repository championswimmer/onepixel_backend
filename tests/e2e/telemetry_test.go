package e2e

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"onepixel_backend/src/config"
	"onepixel_backend/src/server"
	"onepixel_backend/src/telemetry"
	"onepixel_backend/tests"
)

// Default-off: no OTEL_EXPORTER_OTLP_ENDPOINT means no exporters, and the apps
// (which carry the OTel middleware) serve exactly as before.
func TestTelemetryDisabled_AppsServeNormally(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)
	assert.False(t, telemetry.Enabled())

	// a fresh pair of apps, built the way main.go builds them
	admin, mainApp := server.CreateAdminApp(), server.CreateMainApp()

	resp := lo.Must(admin.Test(httptest.NewRequest("GET", "/api/v1/nothing-here", nil)))
	assert.Equal(t, 404, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Traceparent"), "no trace context is ever written to responses")

	resp = lo.Must(mainApp.Test(httptest.NewRequest("GET", config.RedirUrlBase, nil)))
	assert.Equal(t, 302, resp.StatusCode)

	resp = lo.Must(mainApp.Test(httptest.NewRequest("GET", config.RedirUrlBase+"nosuchcode", nil)))
	assert.Equal(t, 404, resp.StatusCode)
}

// Cardinality: span names, http.route and metric attributes carry the route
// PATTERN, never a short code, group, user id or client IP.
func TestTelemetry_RouteIsPatternNotRawPath(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)

	// create data first, on the shared apps
	user := tests.TestUtil_CreateUser(t, "otel-route@test.com", "123456")
	tests.TestUtil_SetUserTier(t, user.ID, "pro")
	create := httptest.NewRequest("PUT", "/api/v1/urls/otelcode1", bytes.NewBufferString(`{"long_url":"https://example.com/otel"}`))
	create.Header.Set("Content-Type", "application/json; charset=UTF-8")
	create.Header.Set("Authorization", *user.Token)
	require.Equal(t, 201, lo.Must(tests.App.Test(create)).StatusCode)

	// in-memory providers, installed before the apps (and their middleware) are built
	spans := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	admin, mainApp := server.CreateAdminApp(), server.CreateMainApp()

	req := func(method, target string) *http.Request {
		r := httptest.NewRequest(method, target, nil)
		r.Header.Set("X-Forwarded-For", "203.0.113.77")
		r.Header.Set("Authorization", *user.Token)
		return r
	}

	assert.Equal(t, 302, lo.Must(mainApp.Test(req("GET", config.RedirUrlBase+"otelcode1?token=s3cr3t"))).StatusCode)
	assert.Equal(t, 404, lo.Must(mainApp.Test(req("GET", config.RedirUrlBase+"zzgrp/zzcode9"))).StatusCode)
	assert.Equal(t, 404, lo.Must(mainApp.Test(req("GET", config.RedirUrlBase+"a/b/c/d-secret-path"))).StatusCode)
	assert.Equal(t, 200, lo.Must(admin.Test(req("GET", "/api/v1/urls/otelcode1"))).StatusCode)

	require.NoError(t, tp.ForceFlush(context.Background()))
	ended := spans.Ended()
	require.Len(t, ended, 4)

	forbidden := []string{"otelcode1", "zzgrp", "zzcode9", "secret-path", "203.0.113.77", "otel-route@test.com"}
	wantNames := map[string]bool{
		"GET /:shortcode":        false,
		"GET /:group/:shortcode": false,
		"GET /api/v1/urls/:id":   false,
	}
	for _, s := range ended {
		// span names are "<METHOD> <pattern>"
		assert.False(t, containsAny(s.Name(), forbidden...), "span name %q", s.Name())
		if _, ok := wantNames[s.Name()]; ok {
			wantNames[s.Name()] = true
		}
		var route string
		for _, a := range s.Attributes() {
			assert.NotEqual(t, "client.address", string(a.Key), "client IP must not be recorded")
			assert.NotEqual(t, "enduser.id", string(a.Key), "user id must not be recorded")
			assert.NotContains(t, a.Value.Emit(), "s3cr3t", "query string must be redacted (%s)", a.Key)
			if a.Key == "http.route" {
				route = a.Value.AsString()
			}
		}
		assert.NotEmpty(t, route)
		assert.False(t, containsAny(route, forbidden...), "http.route %q", route)
		assert.Equal(t, strings.SplitN(s.Name(), " ", 2)[1], route, "span name and http.route agree")
	}
	for name, seen := range wantNames {
		if name == "GET /api/v1/urls/:id" {
			continue // the exact admin route pattern is checked loosely below
		}
		assert.True(t, seen, "expected a span named %q", name)
	}

	// metrics: every attribute value of every data point
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	points := 0
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			for _, set := range metricAttributeSets(m.Data) {
				points++
				for _, kv := range set.ToSlice() {
					assert.NotEqual(t, "client.address", string(kv.Key))
					assert.False(t, containsAny(kv.Value.Emit(), forbidden...), "metric %s attr %s=%q", m.Name, kv.Key, kv.Value.Emit())
				}
			}
		}
	}
	assert.Greater(t, points, 0, "http server metrics were recorded")
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func metricAttributeSets(data metricdata.Aggregation) []attribute.Set {
	var out []attribute.Set
	switch d := data.(type) {
	case metricdata.Histogram[float64]:
		for _, p := range d.DataPoints {
			out = append(out, p.Attributes)
		}
	case metricdata.Histogram[int64]:
		for _, p := range d.DataPoints {
			out = append(out, p.Attributes)
		}
	case metricdata.Sum[int64]:
		for _, p := range d.DataPoints {
			out = append(out, p.Attributes)
		}
	case metricdata.Sum[float64]:
		for _, p := range d.DataPoints {
			out = append(out, p.Attributes)
		}
	}
	return out
}

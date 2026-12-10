package e2e

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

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

	// in-memory providers, installed before the apps (and their middleware) are built;
	// the globals are put back to no-ops afterwards so later tests run with telemetry off
	spans := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	t.Cleanup(func() {
		_ = tp.Shutdown(context.Background())
		_ = mp.Shutdown(context.Background())
		otel.SetTracerProvider(tracenoop.NewTracerProvider())
		otel.SetMeterProvider(metricnoop.NewMeterProvider())
	})
	admin, mainApp := server.CreateAdminApp(), server.CreateMainApp()

	req := func(method, target string, body string) *http.Request {
		r := httptest.NewRequest(method, target, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json; charset=UTF-8")
		r.Header.Set("X-Forwarded-For", "203.0.113.77")
		r.Header.Set("Authorization", *user.Token)
		r.Header.Set("X-API-Key", config.AdminApiKey)
		return r
	}
	userTierPath := "/api/v1/users/" + strconv.FormatUint(user.ID, 10) + "/tier"

	assert.Equal(t, 302, lo.Must(mainApp.Test(req("GET", config.RedirUrlBase+"otelcode1?token=s3cr3t", ""))).StatusCode)
	assert.Equal(t, 404, lo.Must(mainApp.Test(req("GET", config.RedirUrlBase+"zzgrp/zzcode9", ""))).StatusCode)
	assert.Equal(t, 404, lo.Must(mainApp.Test(req("GET", config.RedirUrlBase+"a/b/c/d-secret-path", ""))).StatusCode)
	assert.Equal(t, 200, lo.Must(admin.Test(req("GET", "/api/v1/urls/otelcode1", ""))).StatusCode)
	assert.Equal(t, 200, lo.Must(admin.Test(req("PATCH", userTierPath, `{"tier":"pro"}`))).StatusCode)

	require.NoError(t, tp.ForceFlush(context.Background()))
	ended := spans.Ended()
	require.Len(t, ended, 5)

	forbidden := []string{"otelcode1", "zzgrp", "zzcode9", "secret-path", "s3cr3t", "203.0.113.77", "otel-route@test.com", userTierPath}
	wantNames := map[string]bool{
		"GET /:shortcode":                  false,
		"GET /:group/:shortcode":           false,
		"GET /":                            false, // matched no route
		"GET /api/v1/urls/:shortcode":      false,
		"PATCH /api/v1/users/:userid/tier": false,
	}
	for _, s := range ended {
		// span names are "<METHOD> <pattern>"
		_, ok := wantNames[s.Name()]
		assert.True(t, ok, "unexpected span name %q", s.Name())
		wantNames[s.Name()] = true
		assert.False(t, containsAny(s.Name(), forbidden...), "span name %q", s.Name())

		attrs := map[string]string{}
		for _, a := range s.Attributes() {
			assert.NotEqual(t, "client.address", string(a.Key), "client IP must not be recorded")
			assert.NotEqual(t, "enduser.id", string(a.Key), "user id must not be recorded")
			// nothing request-specific in ANY attribute value
			assert.False(t, containsAny(a.Value.Emit(), forbidden...), "span %q attr %s=%q", s.Name(), a.Key, a.Value.Emit())
			attrs[string(a.Key)] = a.Value.Emit()
		}
		route := attrs["http.route"]
		assert.NotEmpty(t, route)
		assert.Equal(t, strings.SplitN(s.Name(), " ", 2)[1], route, "span name and http.route agree")
		assert.Equal(t, route, attrs["url.path"], "url.path is the route pattern")
		assert.Equal(t, "", attrs["url.query"])
		assert.True(t, strings.HasSuffix(attrs["url.full"], route), "url.full %q ends with the pattern", attrs["url.full"])
	}
	for name, seen := range wantNames {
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

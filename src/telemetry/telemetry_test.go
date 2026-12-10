package telemetry

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"
	lognoop "go.opentelemetry.io/otel/log/noop"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	tracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

// clearEnv blanks every env var this package reads so tests do not depend on
// the developer's shell. t.Setenv restores the originals afterwards.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_PROTOCOL",
		"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "OTEL_EXPORTER_OTLP_METRICS_PROTOCOL",
		"OTEL_EXPORTER_OTLP_LOGS_PROTOCOL", "OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_SERVICE_NAME", "OTEL_RESOURCE_ATTRIBUTES", "OTEL_TRACES_SAMPLER",
		"OTEL_TRACES_SAMPLER_ARG", "RAILWAY_GIT_COMMIT_SHA",
		"RAILWAY_ENVIRONMENT_NAME", "RAILWAY_SERVICE_NAME",
	} {
		t.Setenv(k, "")
	}
	resetGlobals(t)
}

// resetGlobals puts the global OTel state back to no-ops now and after the test.
func resetGlobals(t *testing.T) {
	t.Helper()
	reset := func() {
		otel.SetTracerProvider(tracenoop.NewTracerProvider())
		otel.SetMeterProvider(metricnoop.NewMeterProvider())
		otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())
		mu.Lock()
		enabled = false
		logProv = lognoop.NewLoggerProvider()
		mu.Unlock()
	}
	reset()
	t.Cleanup(reset)
}

type captured struct {
	path, auth, contentType string
	body                    []byte
}

type fakeDuckparq struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []captured
}

func newFakeDuckparq(t *testing.T) *fakeDuckparq {
	t.Helper()
	f := &fakeDuckparq{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rd io.Reader = r.Body
		if r.Header.Get("Content-Encoding") == "gzip" {
			gz, err := gzip.NewReader(r.Body)
			if err == nil {
				rd = gz
			}
		}
		body, _ := io.ReadAll(rd)
		f.mu.Lock()
		f.reqs = append(f.reqs, captured{r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type"), body})
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeDuckparq) byPath(p string) []captured {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []captured
	for _, r := range f.reqs {
		if r.path == p {
			out = append(out, r)
		}
	}
	return out
}

func TestDisabledByDefault(t *testing.T) {
	clearEnv(t)
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request to %s", r.URL)
	}))
	defer trap.Close() // deliberately not wired into any env var

	shutdown, err := Init(context.Background())
	require.NoError(t, err)
	require.NotNil(t, shutdown)
	assert.False(t, Enabled())
	assert.NotNil(t, LoggerProvider())
	assert.IsType(t, lognoop.NewLoggerProvider(), LoggerProvider())

	_, span := otel.Tracer("t").Start(context.Background(), "noop")
	assert.False(t, span.SpanContext().IsValid(), "global tracer must remain a no-op")
	span.End()

	assert.NoError(t, shutdown(context.Background()))
	assert.NoError(t, shutdown(context.Background()))
}

func TestEnabledExportsAllSignals(t *testing.T) {
	clearEnv(t)
	srv := newFakeDuckparq(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Authorization=Bearer test-token")
	t.Setenv("OTEL_TRACES_SAMPLER", "always_on") // env wins over our 10% default

	shutdown, err := Init(context.Background())
	require.NoError(t, err)
	require.True(t, Enabled())

	ctx := context.Background()
	ctx, span := otel.Tracer("test").Start(ctx, "test-span")
	require.True(t, span.SpanContext().IsSampled())

	counter, err := otel.Meter("test").Int64Counter("test.counter")
	require.NoError(t, err)
	counter.Add(ctx, 3, metric.WithAttributes(attribute.String("k", "v")))

	var rec log.Record
	rec.SetTimestamp(time.Now())
	rec.SetSeverity(log.SeverityInfo)
	rec.SetBody(attribute.StringValue("hello from test"))
	LoggerProvider().Logger("test").Emit(ctx, rec)
	span.End()

	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, shutdown(sctx))
	assert.False(t, Enabled())
	assert.NoError(t, shutdown(sctx), "second shutdown must be safe")

	for _, p := range []string{"/v1/traces", "/v1/metrics", "/v1/logs"} {
		reqs := srv.byPath(p)
		require.NotEmpty(t, reqs, "no POST to %s", p)
		for _, r := range reqs {
			assert.Equal(t, "Bearer test-token", r.auth, p)
			assert.Equal(t, "application/x-protobuf", r.contentType, p)
		}
	}

	var got tracepb.ExportTraceServiceRequest
	require.NoError(t, proto.Unmarshal(srv.byPath("/v1/traces")[0].body, &got))
	require.Len(t, got.ResourceSpans, 1)
	rs := got.ResourceSpans[0]
	var svc string
	for _, kv := range rs.Resource.Attributes {
		if kv.Key == "service.name" {
			svc = kv.Value.GetStringValue()
		}
	}
	assert.Equal(t, "onepixel", svc)
	require.Len(t, rs.ScopeSpans, 1)
	require.Len(t, rs.ScopeSpans[0].Spans, 1)
	assert.Equal(t, "test-span", rs.ScopeSpans[0].Spans[0].Name)
}

func TestProtocolGuard(t *testing.T) {
	for _, k := range []string{
		"OTEL_EXPORTER_OTLP_PROTOCOL", "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL",
	} {
		t.Run(k, func(t *testing.T) {
			clearEnv(t)
			srv := newFakeDuckparq(t)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
			t.Setenv(k, "grpc")

			shutdown, err := Init(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), "grpc")
			require.NotNil(t, shutdown)
			assert.NoError(t, shutdown(context.Background()))
			assert.False(t, Enabled())
			assert.IsType(t, lognoop.NewLoggerProvider(), LoggerProvider())
		})
	}
}

func TestResourceFromRailwayEnv(t *testing.T) {
	clearEnv(t)
	t.Setenv("RAILWAY_GIT_COMMIT_SHA", "0123456789abcdef")
	t.Setenv("RAILWAY_ENVIRONMENT_NAME", "production")
	t.Setenv("RAILWAY_SERVICE_NAME", "onepixel_backend")
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "team=core")

	res, err := buildResource(context.Background())
	require.NoError(t, err)
	want := map[string]string{
		"service.name":                "onepixel",
		"service.version":             "0123456",
		"deployment.environment.name": "production",
		"railway.service.name":        "onepixel_backend",
		"team":                        "core",
	}
	assertAttrs(t, res, want)

	t.Setenv("OTEL_SERVICE_NAME", "custom")
	res, err = buildResource(context.Background())
	require.NoError(t, err)
	assertAttrs(t, res, map[string]string{"service.name": "custom"})
}

func TestResourceOmitsUnsetRailwayAttrs(t *testing.T) {
	clearEnv(t)
	res, err := buildResource(context.Background())
	require.NoError(t, err)
	for _, k := range []string{"service.version", "deployment.environment.name", "railway.service.name"} {
		_, ok := res.Set().Value(attribute.Key(k))
		assert.False(t, ok, k)
	}
	assertAttrs(t, res, map[string]string{"service.name": "onepixel"})
}

func assertAttrs(t *testing.T, res *resource.Resource, want map[string]string) {
	t.Helper()
	for k, v := range want {
		got, ok := res.Set().Value(attribute.Key(k))
		require.True(t, ok, "missing %s", k)
		assert.Equal(t, v, got.AsString(), k)
	}
}

func TestDefaultSampler(t *testing.T) {
	clearEnv(t)
	s, ok := defaultSampler()
	require.True(t, ok)
	assert.Equal(t, "ParentBased{root:TraceIDRatioBased{0.1},remoteParentSampled:AlwaysOnSampler,remoteParentNotSampled:AlwaysOffSampler,localParentSampled:AlwaysOnSampler,localParentNotSampled:AlwaysOffSampler}", s.Description())

	t.Setenv("OTEL_TRACES_SAMPLER", "always_off")
	_, ok = defaultSampler()
	assert.False(t, ok, "explicit OTEL_TRACES_SAMPLER must win")
}

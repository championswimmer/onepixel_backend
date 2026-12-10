// Package telemetry bootstraps the OpenTelemetry SDK (traces, metrics and logs)
// and exports it over OTLP/HTTP (for example to duckparq).
//
// Telemetry is strictly opt-in: unless OTEL_EXPORTER_OTLP_ENDPOINT is set,
// Init installs nothing and every accessor returns a no-op implementation.
//
// Endpoint, headers, timeouts and compression are read by the OTLP exporters
// from the standard OTEL_EXPORTER_OTLP_* environment variables. Only the
// http/protobuf protocol is supported.
//
// This package must not depend on src/utils/applogger: applogger feeds records
// into LoggerProvider(), so logging through it from here would loop. Internal
// SDK errors are written straight to os.Stderr instead.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/log"
	logglobal "go.opentelemetry.io/otel/log/global"
	lognoop "go.opentelemetry.io/otel/log/noop"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const (
	endpointEnv = "OTEL_EXPORTER_OTLP_ENDPOINT"
	samplerEnv  = "OTEL_TRACES_SAMPLER"

	// DefaultServiceName is used when OTEL_SERVICE_NAME is not set.
	DefaultServiceName = "onepixel"

	// defaultSampleRatio is the trace sampling ratio used when OTEL_TRACES_SAMPLER
	// is unset: the redirect path is high-volume.
	defaultSampleRatio = 0.1
)

var (
	mu      sync.Mutex
	enabled bool
	logProv log.LoggerProvider = lognoop.NewLoggerProvider()
)

// Init configures global OpenTelemetry providers. It is a complete no-op (returns a
// no-op shutdown, nil error, installs nothing) when OTEL_EXPORTER_OTLP_ENDPOINT is unset/empty.
func Init(ctx context.Context) (shutdown func(context.Context) error, err error) {
	noop := func(context.Context) error { return nil }

	if strings.TrimSpace(os.Getenv(endpointEnv)) == "" {
		return noop, nil
	}
	if err := checkProtocols(); err != nil {
		return noop, err
	}

	mu.Lock()
	defer mu.Unlock()
	if enabled {
		return noop, errors.New("telemetry: already initialized")
	}

	res, err := buildResource(ctx)
	if err != nil {
		return noop, fmt.Errorf("telemetry: build resource: %w", err)
	}

	// Build everything first; only register globals once all of it succeeded.
	var cleanup []func(context.Context) error
	fail := func(err error) (func(context.Context) error, error) {
		for _, c := range cleanup {
			_ = c(ctx)
		}
		return noop, err
	}

	traceExp, err := otlptracehttp.New(ctx)
	if err != nil {
		return fail(fmt.Errorf("telemetry: trace exporter: %w", err))
	}
	traceOpts := []sdktrace.TracerProviderOption{
		sdktrace.WithBatcher(traceExp),
		sdktrace.WithResource(res),
	}
	if s, ok := defaultSampler(); ok {
		traceOpts = append(traceOpts, sdktrace.WithSampler(s))
	}
	tp := sdktrace.NewTracerProvider(traceOpts...)
	cleanup = append(cleanup, tp.Shutdown)

	metricExp, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return fail(fmt.Errorf("telemetry: metric exporter: %w", err))
	}
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp)),
		sdkmetric.WithResource(res),
	)
	cleanup = append(cleanup, mp.Shutdown)

	logExp, err := otlploghttp.New(ctx)
	if err != nil {
		return fail(fmt.Errorf("telemetry: log exporter: %w", err))
	}
	lp := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExp)),
		sdklog.WithResource(res),
	)
	cleanup = append(cleanup, lp.Shutdown)

	otel.SetErrorHandler(otel.ErrorHandlerFunc(newStderrErrorHandler().handle))
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))
	logglobal.SetLoggerProvider(lp)
	logProv = lp
	enabled = true

	var once sync.Once
	shutdown = func(ctx context.Context) error {
		var result error
		once.Do(func() {
			// Stop reporting as enabled first so new work goes to no-ops.
			mu.Lock()
			enabled = false
			logProv = lognoop.NewLoggerProvider()
			mu.Unlock()

			result = errors.Join(
				tp.ForceFlush(ctx), mp.ForceFlush(ctx), lp.ForceFlush(ctx),
				tp.Shutdown(ctx), mp.Shutdown(ctx), lp.Shutdown(ctx),
			)
		})
		return result
	}
	return shutdown, nil
}

// Enabled reports whether Init actually installed exporters.
func Enabled() bool {
	mu.Lock()
	defer mu.Unlock()
	return enabled
}

// LoggerProvider returns the OTel log LoggerProvider (a no-op provider when disabled).
func LoggerProvider() log.LoggerProvider {
	mu.Lock()
	defer mu.Unlock()
	return logProv
}

// checkProtocols rejects any OTLP protocol other than http/protobuf.
func checkProtocols() error {
	for _, k := range []string{
		"OTEL_EXPORTER_OTLP_PROTOCOL",
		"OTEL_EXPORTER_OTLP_TRACES_PROTOCOL",
		"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL",
		"OTEL_EXPORTER_OTLP_LOGS_PROTOCOL",
	} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" && v != "http/protobuf" {
			return fmt.Errorf("telemetry: %s=%q is not supported (only \"http/protobuf\")", k, v)
		}
	}
	return nil
}

// defaultSampler returns the 10% parent-based ratio sampler when OTEL_TRACES_SAMPLER
// is unset. When it is set, ok is false and the SDK's own env handling applies
// (OTEL_TRACES_SAMPLER, OTEL_TRACES_SAMPLER_ARG).
func defaultSampler() (s sdktrace.Sampler, ok bool) {
	if strings.TrimSpace(os.Getenv(samplerEnv)) != "" {
		return nil, false
	}
	return sdktrace.ParentBased(sdktrace.TraceIDRatioBased(defaultSampleRatio)), true
}

// buildResource describes this process. OTEL_SERVICE_NAME and
// OTEL_RESOURCE_ATTRIBUTES are applied last so they override the defaults.
func buildResource(ctx context.Context) (*resource.Resource, error) {
	attrs := []attribute.KeyValue{attribute.String("service.name", DefaultServiceName)}
	if sha := os.Getenv("RAILWAY_GIT_COMMIT_SHA"); sha != "" {
		if len(sha) > 7 {
			sha = sha[:7]
		}
		attrs = append(attrs, attribute.String("service.version", sha))
	}
	if v := os.Getenv("RAILWAY_ENVIRONMENT_NAME"); v != "" {
		attrs = append(attrs, attribute.String("deployment.environment.name", v))
	}
	if v := os.Getenv("RAILWAY_SERVICE_NAME"); v != "" {
		attrs = append(attrs, attribute.String("railway.service.name", v))
	}
	return resource.New(ctx,
		resource.WithTelemetrySDK(),
		resource.WithAttributes(attrs...),
		resource.WithFromEnv(),
	)
}

package otelsink

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/log"
	sdklog "go.opentelemetry.io/otel/sdk/log"

	"onepixel_backend/src/telemetry"
	"onepixel_backend/src/utils/applogger"
)

// collector is an sdklog.Processor that keeps every record it is given.
type collector struct {
	mu   sync.Mutex
	recs []sdklog.Record
}

func (c *collector) OnEmit(_ context.Context, r *sdklog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recs = append(c.recs, r.Clone())
	return nil
}
func (c *collector) Enabled(context.Context, sdklog.EnabledParameters) bool { return true }
func (c *collector) Shutdown(context.Context) error                         { return nil }
func (c *collector) ForceFlush(context.Context) error                       { return nil }

func newSink(t *testing.T) (applogger.Sink, *collector) {
	t.Helper()
	c := &collector{}
	lp := sdklog.NewLoggerProvider(sdklog.WithProcessor(c))
	return New(lp), c
}

func TestSeverityMapping(t *testing.T) {
	cases := []struct {
		level applogger.Level
		sev   log.Severity
		text  string
	}{
		{applogger.LevelInfo, log.SeverityInfo, "INFO"},
		{applogger.LevelWarn, log.SeverityWarn, "WARN"},
		{applogger.LevelError, log.SeverityError, "ERROR"},
		{applogger.LevelFatal, log.SeverityFatal, "FATAL"},
		{applogger.LevelPanic, log.SeverityFatal, "FATAL"}, // Panic is exported as Fatal
	}
	for _, tc := range cases {
		sink, c := newSink(t)
		sink(tc.level, "hello world")
		require.Len(t, c.recs, 1, "level %d", tc.level)
		r := c.recs[0]
		assert.Equal(t, tc.sev, r.Severity())
		assert.Equal(t, tc.text, r.SeverityText())
		assert.Equal(t, "hello world", r.Body().AsString())
		assert.False(t, r.Timestamp().IsZero())
		assert.Equal(t, "applogger", r.InstrumentationScope().Name)
	}
}

func TestTraceAndDebugAreDropped(t *testing.T) {
	sink, c := newSink(t)
	sink(applogger.LevelTrace, "trace")
	sink(applogger.LevelDebug, "debug")
	sink(applogger.Level(99), "unknown")
	assert.Empty(t, c.recs)
}

// End to end through applogger itself: Debug is dropped, Info is exported, and
// the body is the plain message text (no colour codes, prefix or timestamp).
func TestRegisteredViaApplogger(t *testing.T) {
	sink, c := newSink(t)
	applogger.AddSink(sink)

	applogger.Debug("not exported")
	applogger.Info("redirect", 42, "done")

	require.Len(t, c.recs, 1)
	assert.Equal(t, log.SeverityInfo, c.recs[0].Severity())
	assert.Equal(t, "redirect 42 done", c.recs[0].Body().AsString())
}

// With telemetry disabled the provider is a no-op: registering must be safe.
func TestRegisterWithTelemetryDisabled(t *testing.T) {
	require.False(t, telemetry.Enabled())
	assert.NotPanics(t, func() {
		Register()
		applogger.Info("goes nowhere but stdout")
	})
}

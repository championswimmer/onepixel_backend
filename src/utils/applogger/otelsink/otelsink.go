// Package otelsink bridges applogger to the OpenTelemetry logs API: every
// applogger record at Info or above is also emitted as an OTel log record.
//
// It lives in its own package because it must import both applogger and
// telemetry, while telemetry must never import applogger (that would loop:
// applogger feeds this sink, which feeds the telemetry log pipeline).
//
// The sink must never call back into applogger.
package otelsink

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/log"

	"onepixel_backend/src/telemetry"
	"onepixel_backend/src/utils/applogger"
)

// loggerName is the OTel instrumentation scope name of the emitted records.
const loggerName = "applogger"

// Register adds the bridge, backed by telemetry.LoggerProvider(), to
// applogger. Call it once, only when telemetry.Enabled().
func Register() {
	applogger.AddSink(New(telemetry.LoggerProvider()))
}

// New returns an applogger.Sink that emits records to provider. Trace and
// Debug records are dropped (they are noisy and only useful on stdout).
func New(provider log.LoggerProvider) applogger.Sink {
	logger := provider.Logger(loggerName)
	return func(level applogger.Level, msg string) {
		sev, text, ok := severity(level)
		if !ok {
			return
		}
		now := time.Now()
		var rec log.Record
		rec.SetTimestamp(now)
		rec.SetObservedTimestamp(now)
		rec.SetSeverity(sev)
		rec.SetSeverityText(text)
		rec.SetBody(attribute.StringValue(msg))
		logger.Emit(context.Background(), rec)
	}
}

// severity maps an applogger level to an OTel severity. ok is false for
// levels that must not be exported.
func severity(l applogger.Level) (sev log.Severity, text string, ok bool) {
	switch l {
	case applogger.LevelInfo:
		return log.SeverityInfo, "INFO", true
	case applogger.LevelWarn:
		return log.SeverityWarn, "WARN", true
	case applogger.LevelError:
		return log.SeverityError, "ERROR", true
	case applogger.LevelFatal, applogger.LevelPanic:
		return log.SeverityFatal, "FATAL", true
	default: // Trace, Debug and anything unknown
		return 0, "", false
	}
}

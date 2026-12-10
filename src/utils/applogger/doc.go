// Package applogger wraps the standard library log package with ANSI-coloured
// per-level loggers (stdout for Trace..Warn, stderr for Error..Panic).
//
// Besides writing to stdout/stderr, every record is forwarded to the Sinks
// registered with AddSink (for example an OpenTelemetry logs bridge). Sinks run
// synchronously on the logging goroutine after the line has been written, in
// registration order, and receive the level and the plain message text. For
// Fatal and Panic the sinks run before the process exits or panics.
//
// Sink rules: a sink must be fast (it runs inline on the caller), must be safe
// for concurrent use, and must NEVER call back into applogger, which would
// recurse. Panics in a sink are recovered and ignored. With no sinks
// registered, logging output and behaviour are unchanged.
package applogger

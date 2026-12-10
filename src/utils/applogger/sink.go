package applogger

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

// Level is the severity of a log record as seen by a Sink.
type Level int

const (
	LevelTrace Level = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
	LevelPanic
)

// Sink receives every log record after it has been written to stdout/stderr.
// msg is the message text exactly as the existing logger formats it (the same
// fmt.Sprintln-style join of the arguments, WITHOUT the trailing newline,
// WITHOUT colour codes, prefix, timestamp or file:line).
//
// A Sink is called synchronously on the goroutine that is logging, so it must
// be fast, must be safe for concurrent use, and must NEVER call back into
// applogger (that would recurse). A panic inside a Sink is recovered and
// ignored.
type Sink func(level Level, msg string)

var (
	// sinks holds an immutable slice; AddSink replaces it copy-on-write, so
	// the logging fast path is a single atomic load.
	sinks   atomic.Pointer[[]Sink]
	sinksMu sync.Mutex // serialises writers (AddSink) only

	// exit is os.Exit in production; tests override it to avoid exiting.
	exit = os.Exit
)

// AddSink registers a sink that will receive every record logged after the
// call, in registration order. Safe for concurrent use with logging. A nil
// sink is ignored.
func AddSink(s Sink) {
	if s == nil {
		return
	}
	sinksMu.Lock()
	defer sinksMu.Unlock()
	var next []Sink
	if cur := sinks.Load(); cur != nil {
		next = make([]Sink, len(*cur), len(*cur)+1)
		copy(next, *cur)
	}
	next = append(next, s)
	sinks.Store(&next)
}

// resetSinks removes all sinks. For tests only.
func resetSinks() {
	sinksMu.Lock()
	defer sinksMu.Unlock()
	sinks.Store(nil)
}

// notify forwards a record to the registered sinks. With no sinks registered
// it costs one atomic load and does not format the message.
func notify(level Level, v []interface{}) {
	cur := sinks.Load()
	if cur == nil || len(*cur) == 0 {
		return
	}
	msg := strings.TrimSuffix(fmt.Sprintln(v...), "\n")
	for _, s := range *cur {
		callSink(s, level, msg)
	}
}

func callSink(s Sink, level Level, msg string) {
	defer func() { _ = recover() }()
	s(level, msg)
}

package applogger

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type rec struct {
	level Level
	msg   string
}

type recorder struct {
	mu   sync.Mutex
	recs []rec
}

func (r *recorder) sink(l Level, m string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.recs = append(r.recs, rec{l, m})
}

func (r *recorder) got() []rec {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]rec(nil), r.recs...)
}

// allLoggers pairs each level with its logger and exported function.
func allLoggers() []struct {
	level  Level
	logger *log.Logger
	fn     func(...interface{})
	prefix string
	stderr bool
} {
	return []struct {
		level  Level
		logger *log.Logger
		fn     func(...interface{})
		prefix string
		stderr bool
	}{
		{LevelTrace, traceLogger, Trace, _cyanbold + "[TRACE] " + _reset, false},
		{LevelDebug, debugLogger, Debug, _bluebold + "[DEBUG] " + _reset, false},
		{LevelInfo, infoLogger, Info, _greenbold + "[INFO] " + _reset, false},
		{LevelWarn, warnLogger, Warn, _yellowbold + "[WARN] " + _reset, false},
		{LevelError, errorLogger, Error, _redbold + "[ERROR] " + _reset, true},
		{LevelFatal, fatalLogger, Fatal, _magentabold + "[FATAL] " + _reset, true},
		{LevelPanic, panicLogger, func(v ...interface{}) {
			defer func() { _ = recover() }()
			Panic(v...)
		}, _magentabold + "[PANIC] " + _reset, true},
	}
}

// setup isolates global state: no sinks, exit stubbed, writers captured.
func setup(t *testing.T) *bytes.Buffer {
	t.Helper()
	resetSinks()
	oldExit := exit
	exit = func(int) {}
	buf := &bytes.Buffer{}
	type saved struct {
		l *log.Logger
		w interface{ Write([]byte) (int, error) }
	}
	var olds []saved
	for _, e := range allLoggers() {
		olds = append(olds, saved{e.logger, e.logger.Writer()})
		e.logger.SetOutput(buf)
	}
	t.Cleanup(func() {
		resetSinks()
		exit = oldExit
		for _, s := range olds {
			s.l.SetOutput(s.w)
		}
	})
	return buf
}

func TestDefaultStreamsAndPrefixes(t *testing.T) {
	for _, e := range allLoggers() {
		want := os.Stdout
		if e.stderr {
			want = os.Stderr
		}
		if e.logger.Writer() != want {
			t.Errorf("level %d: wrong default stream", e.level)
		}
		if e.logger.Prefix() != e.prefix {
			t.Errorf("level %d: prefix %q, want %q", e.level, e.logger.Prefix(), e.prefix)
		}
		if e.logger.Flags() != log.LstdFlags|log.LUTC|log.Lmsgprefix|log.Lshortfile {
			t.Errorf("level %d: flags changed", e.level)
		}
	}
}

// Output must be identical with no sink, and with sinks registered, and must
// match the pre-change format (prefix after timestamp/file via Lmsgprefix).
func TestOutputUnchanged(t *testing.T) {
	buf := setup(t)
	for _, e := range allLoggers() {
		e.logger.SetFlags(0) // exact golden comparison without timestamp
	}
	t.Cleanup(func() {
		for _, e := range allLoggers() {
			e.logger.SetFlags(logFlags)
		}
	})

	run := func() string {
		buf.Reset()
		for _, e := range allLoggers() {
			e.fn("hello", 42, "x")
		}
		return buf.String()
	}
	var golden strings.Builder
	for _, e := range allLoggers() {
		// Same as the original: logger.Println(v...) with Lmsgprefix.
		fmt.Fprintf(&golden, "%shello 42 x\n", e.prefix)
	}
	if got := run(); got != golden.String() {
		t.Fatalf("no sinks: output differs\n got: %q\nwant: %q", got, golden.String())
	}
	AddSink(func(Level, string) {})
	AddSink(func(Level, string) { panic("boom") })
	if got := run(); got != golden.String() {
		t.Fatalf("with sinks: output differs\n got: %q\nwant: %q", got, golden.String())
	}
}

// Full default flags: timestamp + file:line still come out in the old shape.
func TestOutputUnchangedWithDefaultFlags(t *testing.T) {
	buf := setup(t)
	AddSink(func(Level, string) {})
	Info("a", 1)
	re := regexp.MustCompile(`^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d app_logger\.go:\d+: ` +
		regexp.QuoteMeta(_greenbold+"[INFO] "+_reset) + `a 1\n$`)
	if !re.MatchString(buf.String()) {
		t.Fatalf("unexpected line: %q", buf.String())
	}
}

func TestSinkPerFunction(t *testing.T) {
	setup(t)
	r := &recorder{}
	AddSink(r.sink)
	for _, e := range allLoggers() {
		e.fn("msg", 1, 2, "z")
		e.fn() // empty args
		e.fn(fmt.Errorf("err"))
	}
	got := r.got()
	if len(got) != 3*len(allLoggers()) {
		t.Fatalf("got %d records, want %d", len(got), 3*len(allLoggers()))
	}
	for i, e := range allLoggers() {
		want := []rec{{e.level, "msg 1 2 z"}, {e.level, ""}, {e.level, "err"}}
		for j, w := range want {
			if got[i*3+j] != w {
				t.Errorf("level %d call %d: got %+v want %+v", e.level, j, got[i*3+j], w)
			}
		}
	}
}

func TestMessageMatchesLoggerFormatting(t *testing.T) {
	setup(t)
	r := &recorder{}
	AddSink(r.sink)
	Info("a", "b", 1, 2, "c") // Sprintln: spaces always between operands
	Info("trailing\n")
	got := r.got()
	if got[0].msg != "a b 1 2 c" || got[1].msg != "trailing\n" {
		t.Fatalf("got %+v", got)
	}
}

func TestSinksInOrder(t *testing.T) {
	setup(t)
	var order []int
	for i := 0; i < 3; i++ {
		i := i
		AddSink(func(Level, string) { order = append(order, i) })
	}
	Warn("x")
	if fmt.Sprint(order) != "[0 1 2]" {
		t.Fatalf("order %v", order)
	}
}

func TestPanickingSinkIsolated(t *testing.T) {
	buf := setup(t)
	r := &recorder{}
	AddSink(func(Level, string) { panic("bad sink") })
	AddSink(r.sink)
	Error("still works")
	if len(r.got()) != 1 {
		t.Fatalf("later sink not called: %+v", r.got())
	}
	if !strings.Contains(buf.String(), "still works") {
		t.Fatal("log line missing")
	}
}

func TestNoSinks(t *testing.T) {
	buf := setup(t)
	for _, e := range allLoggers() {
		e.fn("zero")
	}
	if n := strings.Count(buf.String(), "zero\n"); n != len(allLoggers()) {
		t.Fatalf("got %d lines", n)
	}
	AddSink(nil) // ignored
	Info("still ok")
}

func TestFatalCallsSinkBeforeExit(t *testing.T) {
	setup(t)
	var events []string
	AddSink(func(l Level, m string) { events = append(events, fmt.Sprintf("sink:%d:%s", l, m)) })
	exit = func(code int) { events = append(events, fmt.Sprintf("exit:%d", code)) }
	Fatal("dead")
	if fmt.Sprint(events) != "[sink:5:dead exit:1]" {
		t.Fatalf("events %v", events)
	}
}

func TestPanicCallsSinkBeforePanicking(t *testing.T) {
	setup(t)
	var events []string
	AddSink(func(l Level, m string) { events = append(events, fmt.Sprintf("sink:%d:%s", l, m)) })
	func() {
		defer func() {
			r := recover()
			events = append(events, "recovered")
			v, ok := r.([]interface{})
			if !ok || len(v) != 2 || v[0] != "boom" || v[1] != 7 {
				t.Errorf("panic value changed: %#v", r)
			}
		}()
		Panic("boom", 7)
	}()
	if fmt.Sprint(events) != "[sink:6:boom 7 recovered]" {
		t.Fatalf("events %v", events)
	}
}

func TestConcurrentLoggingWhileAddingSinks(t *testing.T) {
	setup(t)
	for _, e := range allLoggers() {
		e.logger.SetOutput(discard{})
	}
	var calls atomic.Int64
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				Info("concurrent", i)
				Warn("concurrent", i)
			}
		}()
	}
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				AddSink(func(Level, string) { calls.Add(1) })
			}
		}()
	}
	wg.Wait()
	if n := len(*sinks.Load()); n != 80 {
		t.Fatalf("sinks = %d, want 80", n)
	}
	before := calls.Load()
	Info("final")
	if calls.Load()-before != 80 {
		t.Fatalf("final call reached %d sinks", calls.Load()-before)
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

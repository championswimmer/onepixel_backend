package telemetry

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// errorRepeatInterval is how long an identical error is suppressed after it was printed.
const errorRepeatInterval = time.Minute

// stderrErrorHandler writes OTel SDK/exporter errors to os.Stderr, dropping
// identical messages repeated within errorRepeatInterval. It deliberately avoids
// applogger, which feeds records back into this package.
type stderrErrorHandler struct {
	mu   sync.Mutex
	seen map[string]time.Time
	now  func() time.Time
}

func newStderrErrorHandler() *stderrErrorHandler {
	return &stderrErrorHandler{seen: map[string]time.Time{}, now: time.Now}
}

func (h *stderrErrorHandler) handle(err error) {
	if err == nil {
		return
	}
	msg := err.Error()
	now := h.now()

	h.mu.Lock()
	if last, ok := h.seen[msg]; ok && now.Sub(last) < errorRepeatInterval {
		h.mu.Unlock()
		return
	}
	if len(h.seen) > 100 { // bound memory
		for k, t := range h.seen {
			if now.Sub(t) >= errorRepeatInterval {
				delete(h.seen, k)
			}
		}
	}
	h.seen[msg] = now
	h.mu.Unlock()

	fmt.Fprintf(os.Stderr, "telemetry: opentelemetry error: %s\n", msg)
}

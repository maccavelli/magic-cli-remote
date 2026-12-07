package ws

import (
	"strings"
	"sync"
	"testing"
	"time"

	"log/slog"

	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
)

type logSink struct {
	mu sync.Mutex
	sb strings.Builder
}

func (l *logSink) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sb.Write(p)
}

func (l *logSink) lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Split(strings.TrimSpace(l.sb.String()), "\n")
}

// TestVersionRefusalCountsSuppressed is row VM11's other half: after the
// limiter's window, the next refusal's line carries how many were suppressed.
func TestVersionRefusalCountsSuppressed(t *testing.T) {
	wiretest.Track(t)
	var sink logSink
	s := New(Options{Log: slog.New(slog.NewTextHandler(&sink, nil))})
	now := time.Unix(1_000_000, 0)
	s.now = func() time.Time { return now }
	c := &client{remoteAddr: "192.0.2.7:5555"}
	for range 8 {
		if msg := s.versionRefusal(c, nil); msg == "" {
			t.Fatal("[VM11] an auth with no wire was not refused")
		}
	}
	if n := len(sink.lines()); n != 1 {
		t.Fatalf("[VM11] eight refusals logged %d lines, want 1", n)
	}
	now = now.Add(authLogWindow + time.Second)
	s.versionRefusal(c, nil)
	lines := sink.lines()
	if len(lines) != 2 || !strings.Contains(lines[1], "suppressed=7") {
		t.Errorf("[VM11] the line after the window does not carry suppressed=7: %v", lines)
	}
}

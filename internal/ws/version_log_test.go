package ws_test

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestVersionRefusalLogIsLimited is row VM11: version refusals from one remote
// host leave one log line in all, through the auth limiter (MADR 0201 D1), at
// any level and from any path, and the line carries no byte of an invalid
// `wire` and no request id.
func TestVersionRefusalLogIsLimited(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	h := newVersionHost(t, nil)
	conn := h.dial(ctx, t)
	for i := range 8 {
		// The invalid frame goes first, so the one line logged is the one that
		// could carry its bytes.
		frame := pairFrame("ABCD-EFGH", wireJSON(31337, strings.Repeat("Z", 64)))
		if i%2 == 1 {
			frame = authFrame(h.token, wireJSON(1, strings.Repeat("ab", 32)), "[2,1]")
		}
		if _, code, _ := roundTrip(ctx, t, conn, frame); code != "version_mismatch" {
			t.Fatalf("[VM11] refusal %d: code %q", i, code)
		}
	}
	var lines []string
	for _, line := range strings.Split(h.log.String(), "\n") {
		if strings.Contains(line, "code=version_mismatch") || strings.Contains(line, "version mismatch") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		t.Fatalf("[VM11] eight refusals from one host left %d log lines at any level, want 1:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if !strings.Contains(lines[0], "authentication rejected") || !strings.Contains(lines[0], "level=WARN") {
		t.Errorf("[VM11] the line is not the limiter's rejection line: %s", lines[0])
	}
	for _, bad := range []string{"31337", "ZZZZ", "req_id"} {
		if strings.Contains(lines[0], bad) {
			// [VM11,VM8]: no client byte of an invalid wire is VM8's rule too, so VM8's
			// plant (check the length only) fails here as well, by design.
			t.Errorf("[VM11,VM8] the line carries %q: %s", bad, lines[0])
		}
	}
}

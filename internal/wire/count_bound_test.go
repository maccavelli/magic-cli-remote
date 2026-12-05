package wire

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// freshCounts gives the test an empty count and log limiter, outside a test
// binary's charging, and puts the process-wide state back when it ends. No
// test in this module runs in parallel, so nothing else reports meanwhile.
func freshCounts(t *testing.T) {
	t.Helper()
	counts.mu.Lock()
	n, logged, keys := counts.n, counts.logged, counts.keys
	counts.n, counts.logged, counts.keys = nil, nil, nil
	counts.mu.Unlock()
	t.Cleanup(func() {
		counts.mu.Lock()
		counts.n, counts.logged, counts.keys = n, logged, keys
		counts.mu.Unlock()
	})
}

// releaseMode runs the release branches with a clock that reads *at.
func releaseMode(t *testing.T, at *time.Time) {
	t.Helper()
	inTestBinary, clock = func() bool { return false }, func() time.Time { return *at }
	t.Cleanup(func() { inTestBinary, clock = testing.Testing, time.Now })
}

// keysHeld is how many count keys edge holds.
func keysHeld(edge Edge) int {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	n := 0
	for k := range counts.n {
		if k.edge == edge {
			n++
		}
	}
	return n
}

// logLines decodes the JSON log lines in buf.
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("a log line is not JSON: %v: %q", err, line)
		}
		out = append(out, m)
	}
	return out
}

// TestCountIsBounded is row AV2 (AD89): whatever a peer sends, each edge
// holds at most maxKeysPerEdge count keys plus (overflow), each frame logs at
// most one line, and the logged type and path are cut.
func TestCountIsBounded(t *testing.T) {
	freshCounts(t)
	at := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	releaseMode(t, &at)
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	report := func(edge Edge, typ string, vs []Violation) {
		t.Helper()
		buf.Reset()
		Report(nil, log, edge, typ, vs)
		if n := len(logLines(t, &buf)); n > 1 {
			t.Fatalf("[AV2] one %s frame of %s with %d violations logged %d lines, want at most 1", edge, typ, len(vs), n)
		}
	}

	// Each case starts from an empty count, so its bound is its own.
	reset := func() {
		counts.mu.Lock()
		counts.n, counts.logged, counts.keys = nil, nil, nil
		counts.mu.Unlock()
	}
	bounded := func(what string) {
		t.Helper()
		for _, edge := range []Edge{Inbound, Outbound} {
			if held := keysHeld(edge); held > maxKeysPerEdge+1 {
				t.Errorf("[AV2] after %s the %s edge holds %d keys, want at most %d and %s", what, edge, held,
					maxKeysPerEdge, OverflowType)
			}
		}
	}

	// One frame with many distinct unknown keys.
	var b strings.Builder
	b.WriteString(`{"v":2,"type":"session.list","payload":{`)
	for i := range 1000 {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `"k%d":1`, i)
	}
	b.WriteString(`}}`)
	vs := CheckRequest([]byte(b.String()), "session.list")
	if len(vs) != 1000 {
		t.Fatalf("the many-keys frame raised %d violations, want 1000", len(vs))
	}
	report(Inbound, "session.list", vs)
	bounded("1000 unknown keys in one frame")

	// Many frames of distinct made-up types.
	reset()
	for i := range 1000 {
		typ := fmt.Sprintf("made.up_%d", i)
		report(Inbound, typ, CheckRequest(fmt.Appendf(nil, `{"v":2,"type":%q}`, typ), typ))
	}
	bounded("1000 made-up types")

	// Distinct paths that are not unknown keys (array indexes) reach the cap
	// on either edge; the rest count under (overflow), and a key held before
	// the cap keeps counting. The count does not depend on the build, so this
	// runs as a test binary does, charging a local tracker: an outbound
	// violation logs only outside one (V2a), and this case is about the count.
	inTestBinary = testing.Testing
	sink := &Tracker{name: "cap"}
	for _, edge := range []Edge{Inbound, Outbound} {
		reset()
		held := Violation{Path: "/payload/items/0/kind", Rule: "want a string"}
		for i := range 1000 {
			Report(sink, nil, edge, "session.history", []Violation{{Path: fmt.Sprintf("/payload/items/%d/kind", i), Rule: "want a string"}})
		}
		if n := keysHeld(edge); n != maxKeysPerEdge+1 {
			t.Errorf("[AV2] the %s edge holds %d keys after 1000 distinct paths, want %d and %s", edge, n,
				maxKeysPerEdge, OverflowType)
		}
		if got, want := Count(edge, OverflowType, ""), int64(1000-maxKeysPerEdge); got != want {
			t.Errorf("[AV2] %s %s counted %d, want %d", edge, OverflowType, got, want)
		}
		Report(sink, nil, edge, "session.history", []Violation{held})
		if got := Count(edge, "session.history", held.Path); got != 2 {
			t.Errorf("[AV2] a %s key held before the cap counted %d, want 2", edge, got)
		}
	}
	inTestBinary = func() bool { return false }

	// The logged type and path are cut, and the line says how many
	// violations the frame held.
	reset()
	long := strings.Repeat("t", 1000)
	buf.Reset()
	// Two violations under different keys, both due: the line names the first.
	Report(nil, log, Inbound, long, []Violation{
		{Path: "/" + strings.Repeat("p", 1000), Rule: "want a string"},
		{Path: "/q", Rule: "want a string"},
	})
	lines := logLines(t, &buf)
	if len(lines) != 1 {
		t.Fatalf("[AV2] the long frame logged %d lines, want 1", len(lines))
	}
	if typ, _ := lines[0]["type"].(string); typ != strings.Repeat("t", logTypeBytes)+"…" {
		t.Errorf("[AV2] the logged type is %d bytes, want cut at %d: %.80q", len(typ), logTypeBytes, typ)
	}
	if path, _ := lines[0]["path"].(string); path != "/"+strings.Repeat("p", logPathBytes-1)+"…" {
		t.Errorf("[AV2] the logged path is %d bytes, want cut at %d: %.80q", len(path), logPathBytes, path)
	}
	if n, _ := lines[0]["violations"].(float64); n != 2 {
		t.Errorf("[AV2] the line gives violations=%v, want 2", lines[0]["violations"])
	}
}

// TestCountPathWithoutParent is countPath's guard: an unknown property whose
// path has no parent counts at its own path.
func TestCountPathWithoutParent(t *testing.T) {
	if got := countPath(Violation{Path: "x", Rule: ruleUnknownProperty}); got != "x" {
		t.Errorf("[AV1] an unknown property with no parent counted at %q, want x", got)
	}
}

// TestCutKeepsRunes is the cut's other branch: it never splits a rune.
func TestCutKeepsRunes(t *testing.T) {
	if got := cut("aé", 2); got != "a…" {
		t.Errorf("[AV2] cut split a rune: %q", got)
	}
	if got := cut("abc", 3); got != "abc" {
		t.Errorf("[AV2] cut changed a value within its bound: %q", got)
	}
}

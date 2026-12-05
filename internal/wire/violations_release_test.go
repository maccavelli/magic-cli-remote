package wire

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// TestCheckRequestEdges is the rest of CheckRequest and CheckEvent (AV1,
// EN1, V2a): input that is not one JSON value, a frame that is not an
// object, and a mapped def the schema lacks are each reported, not dropped.
func TestCheckRequestEdges(t *testing.T) {
	if vs := CheckEvent([]byte("{")); len(vs) != 1 || !strings.HasPrefix(vs[0].Rule, "not one JSON value") {
		t.Errorf("[V2a] an event that is not JSON: %v", vs)
	}
	if vs := CheckRequest([]byte("{"), "ping"); len(vs) != 1 || !strings.HasPrefix(vs[0].Rule, "not one JSON value") {
		t.Errorf("[AV1] a frame that is not JSON: %v", vs)
	}
	if vs := CheckRequest([]byte(`[1]`), "ping"); len(vs) != 1 || vs[0].Rule != "want an object" {
		t.Errorf("[EN1] a frame that is not an object: %v", vs)
	}
	requestDefs["test.no_def"] = "no.such.def"
	t.Cleanup(func() { delete(requestDefs, "test.no_def") })
	vs := CheckRequest([]byte(`{"v":2,"type":"ping","payload":{}}`), "test.no_def")
	if len(vs) != 1 || vs[0].Path != "/payload" || !strings.Contains(vs[0].Rule, `no schema definition "no.such.def"`) {
		t.Errorf("[AV1] a mapped def the schema lacks: %v", vs)
	}
}

// TestReleaseBranchesCountAndLog is AD6 outside a test binary: a violation is
// counted and charged to no test; an inbound one logs at warn and an outbound
// one at error, each at most once a minute per type and path; no edge keeps a
// tracker; outbound validation is off in a release build (debugBuild false).
func TestReleaseBranchesCountAndLog(t *testing.T) {
	// The count and the log limiter are process-wide; start from empty ones so
	// a repeated run (-count) starts as the first did.
	freshCounts(t)
	at := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	releaseMode(t, &at)

	if tr := CurrentTracker(); tr != nil {
		t.Errorf("[AV1] a release edge kept tracker %v", tr.Name())
	}
	if OutboundEnabled() != debugBuild {
		t.Errorf("[V3] outbound validation on in a release build: %v", OutboundEnabled())
	}
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	vs := []Violation{{Path: "/release_case", Rule: "unknown property"}}
	// release.case has no request def and the violation is an unknown key, so
	// it counts under (unmapped) at the parent path (AD89).
	before := Count(Inbound, UnmappedType, "")

	Report(nil, log, Inbound, "release.case", vs)
	Report(nil, log, Inbound, "release.case", vs) // within the minute: counted, not logged
	if n := strings.Count(buf.String(), "level=WARN msg=\"wire schema violation\""); n != 1 {
		t.Errorf("[AV1] %d warn lines inside one minute, want 1:\n%s", n, buf.String())
	}
	if d := Count(Inbound, UnmappedType, "") - before; d != 2 {
		t.Errorf("[AV1] counted %d, want 2", d)
	}
	at = at.Add(logEvery)
	Report(nil, log, Inbound, "release.case", vs)
	if n := strings.Count(buf.String(), "level=WARN"); n != 2 {
		t.Errorf("[AV1] a minute later the violation did not log again: %d lines", n)
	}
	Report(nil, log, Outbound, "release.case", vs)
	if !strings.Contains(buf.String(), "level=ERROR msg=\"wire schema violation\" edge=outbound type=release.case "+
		"path=/release_case rule=\"unknown property\"") {
		t.Errorf("[V2a] an outbound violation did not log at error with its type and path:\n%s", buf.String())
	}
	buf.Reset()
	Report(nil, nil, Inbound, "release.case", nil) // nothing to report
	if buf.Len() != 0 {
		t.Errorf("an empty report logged: %s", buf.String())
	}

	// No logger given: the default one logs. A minute on, so the shared
	// (unmapped) key may log again.
	at = at.Add(logEvery)
	prev := slog.Default()
	slog.SetDefault(log)
	t.Cleanup(func() { slog.SetDefault(prev) })
	Report(nil, nil, Inbound, "release.nil_log", vs)
	if !strings.Contains(buf.String(), "type=release.nil_log") {
		t.Errorf("[AV1] a report with no logger did not reach the default logger:\n%s", buf.String())
	}

	// A release build sends events unchecked (V3).
	if !debugBuild {
		ReportOutbound(nil, log, "release.unchecked", map[string]any{"type": "not_in_the_schema"})
		if n := Count(Outbound, "release.unchecked", "/type"); n != 0 {
			t.Errorf("[V3] a release build checked an outbound event: %d counted", n)
		}
	}
}

// TestCheckRequestUnmappedType is RV1's other half (AD81): a request type
// with no mapped def has only its envelope checked.
func TestCheckRequestUnmappedType(t *testing.T) {
	if vs := CheckRequest([]byte(`{"v":2,"type":"pong","payload":{"x":1}}`), "pong"); len(vs) != 0 {
		t.Errorf("[RV1] an unmapped type's payload was checked: %v", vs)
	}
}

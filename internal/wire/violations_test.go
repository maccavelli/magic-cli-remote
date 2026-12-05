package wire_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/session"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
	"github.com/maccavelli/magic-cli-remote/internal/ws"
)

// fakeTB is a test the tracker can see without running one: a name, the
// cleanups it was given, and what it reported. Fatalf stops the caller the way
// testing's does, through a panic the case recovers.
type fakeTB struct {
	testing.TB
	name     string
	cleanups []func()
	errs     []string
	fatal    string
}

type fatalStop struct{}

func (f *fakeTB) Name() string                   { return f.name }
func (f *fakeTB) Helper()                        {}
func (f *fakeTB) Cleanup(fn func())              { f.cleanups = append(f.cleanups, fn) }
func (f *fakeTB) Errorf(format string, a ...any) { f.errs = append(f.errs, fmt.Sprintf(format, a...)) }
func (f *fakeTB) Fatalf(format string, a ...any) {
	f.fatal = fmt.Sprintf(format, a...)
	panic(fatalStop{})
}

// end runs f's cleanups last-registered first, as testing does.
func (f *fakeTB) end() {
	for i := len(f.cleanups) - 1; i >= 0; i-- {
		f.cleanups[i]()
	}
}

// guarded runs fn and reports whether it stopped through Fatalf.
func guarded(fn func()) (stopped bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(fatalStop); !ok {
				panic(r)
			}
			stopped = true
		}
	}()
	fn()
	return false
}

var aViolation = []wire.Violation{{Path: "/plan_kind", Rule: "not one of the enum"}}

// TestViolationFailsItsTest is row TB1 (AD80, AD84): a violation is charged
// to the test that built the edge, even when it is raised while a subtest of
// that test runs, and fails it unless it expected violations.
func TestViolationFailsItsTest(t *testing.T) {
	t.Run("charged to the builder, not the running test", func(t *testing.T) {
		a := &fakeTB{TB: t, name: "A"}
		wiretest.Track(a)
		built := wire.CurrentTracker() // A builds the edge
		b := &fakeTB{TB: t, name: "A/B"}
		wiretest.Track(b)
		wire.Report(built, nil, wire.Outbound, "plan", aViolation) // raised while A/B runs
		b.end()
		if len(b.errs) != 0 {
			t.Errorf("[TB1] the running subtest was charged: %q", b.errs)
		}
		a.end()
		if len(a.errs) != 1 || !strings.Contains(a.errs[0], "outbound plan /plan_kind: not one of the enum") {
			t.Errorf("[TB1] the test that built the edge was not failed naming the violation: %q", a.errs)
		}
	})
	t.Run("an expecting test is not failed", func(t *testing.T) {
		c := &fakeTB{TB: t, name: "C"}
		wiretest.Track(c)
		wire.ExpectViolations(c)
		wire.Report(wire.CurrentTracker(), nil, wire.Inbound, "session.history", aViolation)
		if got := wire.Violations(c); len(got) != 1 {
			t.Errorf("[TB1] an expected violation was not recorded: %v", got)
		}
		c.end()
		if len(c.errs) != 0 {
			t.Errorf("[TB1] a test that expected violations was failed: %q", c.errs)
		}
	})
	t.Run("a clean test passes, and a second Track is a no-op", func(t *testing.T) {
		d := &fakeTB{TB: t, name: "D"}
		wiretest.Track(d)
		wiretest.Track(d)
		if len(d.cleanups) != 1 {
			t.Errorf("[TB1] a second Track registered %d cleanups, want 1", len(d.cleanups))
		}
		d.end()
		if len(d.errs) != 0 {
			t.Errorf("[TB1] a test with no violation was failed: %q", d.errs)
		}
	})
	t.Run("two unrelated tests cannot be tracked at once", func(t *testing.T) {
		x := &fakeTB{TB: t, name: "X"}
		wiretest.Track(x)
		defer x.end()
		y := &fakeTB{TB: t, name: "Y"}
		if !guarded(func() { wiretest.Track(y) }) || !strings.Contains(y.fatal, "Y is tracked while X runs") {
			t.Errorf("[TB1] tracking an unrelated test while another runs was not refused: %q", y.fatal)
		}
	})
	t.Run("ExpectViolations needs a tracked test", func(t *testing.T) {
		z := &fakeTB{TB: t, name: "Z"}
		if !guarded(func() { wire.ExpectViolations(z) }) || !strings.Contains(z.fatal, "call wiretest.Track(t) first") {
			t.Errorf("[TB1] ExpectViolations on an untracked test was not refused: %q", z.fatal)
		}
		if !guarded(func() { wire.Violations(z) }) || !strings.Contains(z.fatal, "is not tracked") {
			t.Errorf("[TB1] Violations on an untracked test was not refused: %q", z.fatal)
		}
	})
}

// mustPanic returns the panic message fn raises, or fails the test.
func mustPanic(t *testing.T, row string, fn func()) (msg string) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Errorf("[%s] no panic", row)
			return
		}
		msg = fmt.Sprint(r)
	}()
	fn()
	return ""
}

// TestEdgeWithoutTrackPanics is row TB2 (AD84, AD93): in a test binary an
// edge built with no tracked test panics naming wiretest.Track, on the test's
// own goroutine. TestUntrackedReportExits covers a violation from such an
// edge.
func TestEdgeWithoutTrackPanics(t *testing.T) {
	for name, build := range map[string]func(){
		"wire.CurrentTracker": func() { wire.CurrentTracker() },
		"session.NewManager":  func() { session.NewManager(nil, nil, nil, nil) },
		"ws.New":              func() { ws.New(ws.Options{}) },
	} {
		if msg := mustPanic(t, "TB2", build); !strings.Contains(msg, "wiretest.Track(t)") {
			t.Errorf("[TB2] %s: the panic does not name wiretest.Track: %q", name, msg)
		}
	}
	// A frame that passes reports nothing, so an untracked edge only stops the
	// run on a real violation.
	wire.Report(nil, nil, wire.Inbound, "ping", nil)
}

// TestUntrackedReportExits is row TB2 (AD93): a violation from an edge no
// tracked test built (a struct-literal Server) is printed naming
// wiretest.Track(t), and the test binary exits with status 1, which no recover
// on the edge can swallow. It runs in a child process, because the exit ends
// the process.
func TestUntrackedReportExits(t *testing.T) {
	if os.Getenv("WIRE_TB2_CHILD") == "1" {
		func() {
			defer func() { _ = recover() }() // an edge's recover: a panic would end here
			wire.Report(nil, nil, wire.Inbound, "ping", aViolation)
		}()
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestUntrackedReportExits$", "-test.count=1")
	cmd.Env = append(os.Environ(), "WIRE_TB2_CHILD=1")
	out, err := cmd.CombinedOutput()
	wiretest.WantViolationExit(t, "TB2", out, err,
		"wire: inbound ping violation /plan_kind: not one of the enum from an edge no tracked test built; "+
			"call wiretest.Track(t)")
}

// TestLateViolationFailsTheRun is row TB3 (AD84, AD90): a violation charged
// to a test that has ended, here on a bare goroutine, is printed naming the
// test and the violation, and the test binary exits with status 1. It runs in
// a child process, because the exit ends the process.
// TestLateViolationFailsTheRunThroughServer (internal/ws) runs the same row
// through the edges whose recovers would swallow a panic.
func TestLateViolationFailsTheRun(t *testing.T) {
	if os.Getenv("WIRE_TB3_CHILD") == "1" {
		var built *wire.Tracker
		t.Run("A", func(t *testing.T) {
			wiretest.Track(t)
			built = wire.CurrentTracker()
		})
		done := make(chan struct{})
		go func() {
			defer close(done)
			wire.Report(built, nil, wire.Outbound, "plan", aViolation)
		}()
		<-done
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestLateViolationFailsTheRun$", "-test.count=1")
	cmd.Env = append(os.Environ(), "WIRE_TB3_CHILD=1")
	out, err := cmd.CombinedOutput()
	wiretest.WantViolationExit(t, "TB3", out, err,
		"wire: outbound plan violation /plan_kind: not one of the enum raised after TestLateViolationFailsTheRun/A ended")
}

// TestCountsPerEdgeTypeAndPath is AD88's reading of AV1's count: in memory,
// per edge, type and path (by shape, AD89; a mapped type and a path that is
// not an unknown key count as they are).
func TestCountsPerEdgeTypeAndPath(t *testing.T) {
	c := &fakeTB{TB: t, name: "counts"}
	wiretest.Track(c)
	wire.ExpectViolations(c)
	defer c.end()
	const typ = "session.history"
	before := wire.Count(wire.Inbound, typ, "/plan_kind")
	wire.Report(wire.CurrentTracker(), nil, wire.Inbound, typ, aViolation)
	wire.Report(wire.CurrentTracker(), nil, wire.Inbound, typ, aViolation)
	if got := wire.Count(wire.Inbound, typ, "/plan_kind") - before; got != 2 {
		t.Errorf("[AV1] count rose by %d, want 2", got)
	}
	if got := wire.Count(wire.Outbound, typ, "/plan_kind"); got != 0 {
		t.Errorf("[AV1] the other edge counted %d", got)
	}
	// An inbound type with no request def counts under (unmapped) (AD89).
	unmapped := wire.Count(wire.Inbound, wire.UnmappedType, "/plan_kind")
	wire.Report(wire.CurrentTracker(), nil, wire.Inbound, "made.up_type", aViolation)
	if got := wire.Count(wire.Inbound, wire.UnmappedType, "/plan_kind") - unmapped; got != 1 {
		t.Errorf("[AV1] a made-up inbound type counted %d under %s, want 1", got, wire.UnmappedType)
	}
	if got := wire.Count(wire.Inbound, "made.up_type", "/plan_kind"); got != 0 {
		t.Errorf("[AV1] a made-up inbound type counted %d under its own name, want 0", got)
	}
	// An outbound type counts under its own name: (unmapped) is for inbound
	// types with no request def, and plan has none.
	out := wire.Count(wire.Outbound, "plan", "/plan_kind")
	wire.Report(wire.CurrentTracker(), nil, wire.Outbound, "plan", aViolation)
	if got := wire.Count(wire.Outbound, "plan", "/plan_kind") - out; got != 1 {
		t.Errorf("[AV1] an outbound plan violation counted %d under plan, want 1", got)
	}
}

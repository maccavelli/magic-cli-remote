package wire

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"
)

// Edge names where a frame was checked
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD6, AD80, AD84).
type Edge string

const (
	// Inbound is a client request reaching the daemon's dispatch.
	Inbound Edge = "inbound"
	// Outbound is an event the daemon sends.
	Outbound Edge = "outbound"
)

// Recorded is one violation an edge raised, as a test sees it.
type Recorded struct {
	Edge Edge
	Type string
	Violation
}

func (r Recorded) String() string {
	return fmt.Sprintf("%s %s %s: %s", r.Edge, r.Type, r.Path, r.Rule)
}

// Tracker is the test an edge charges its violations to (AD84). An edge takes
// it when it is built, with CurrentTracker, so a violation raised later on
// any goroutine is charged to the test that built the edge, not to whichever
// test is running then. Outside a test binary it is always nil.
type Tracker struct {
	name string
	tb   testing.TB

	mu     sync.Mutex
	got    []Recorded
	expect bool
	done   bool
}

// Name is the tracked test's name.
func (tr *Tracker) Name() string { return tr.name }

// tracked is the stack of tracked tests. No test in this module runs in
// parallel, so the only nesting is t.Run: a subtest is tracked above its
// parent and leaves before it (Begin refuses any other shape).
var tracked struct {
	mu    sync.Mutex
	stack []*Tracker
}

// Begin makes tb the tracked test and returns its tracker; fresh is false
// when tb was already the tracked test, so a helper and its test may both
// call it. A test tracked while another runs that is not its ancestor fails
// tb: the edge could not tell the two apart (AD84). Use wiretest.Track.
func Begin(tb testing.TB) (tr *Tracker, fresh bool) {
	tb.Helper()
	tracked.mu.Lock()
	defer tracked.mu.Unlock()
	if n := len(tracked.stack); n > 0 {
		top := tracked.stack[n-1]
		if top.tb == tb {
			return top, false
		}
		if !strings.HasPrefix(tb.Name(), top.name+"/") {
			tb.Fatalf("wiretest.Track: %s is tracked while %s runs; tests that run at the same time cannot be tracked",
				tb.Name(), top.name)
		}
	}
	tr = &Tracker{name: tb.Name(), tb: tb}
	tracked.stack = append(tracked.stack, tr)
	return tr, true
}

// Finish ends tr's test: it leaves the stack, a later violation charged to it
// exits the test binary (AD84, AD90), and its violations are returned with
// whether the test expected them.
func (tr *Tracker) Finish() (got []Recorded, expected bool) {
	tracked.mu.Lock()
	for i := len(tracked.stack) - 1; i >= 0; i-- {
		if tracked.stack[i] == tr {
			tracked.stack = append(tracked.stack[:i], tracked.stack[i+1:]...)
			break
		}
	}
	tracked.mu.Unlock()
	tr.mu.Lock()
	defer tr.mu.Unlock()
	tr.done = true
	return append([]Recorded(nil), tr.got...), tr.expect
}

// ExpectViolations marks tb, which must be tracked, as a test that raises
// violations on purpose: they are still recorded, and do not fail it (AD80).
func ExpectViolations(tb testing.TB) {
	tb.Helper()
	tracked.mu.Lock()
	defer tracked.mu.Unlock()
	for _, tr := range tracked.stack {
		if tr.tb == tb {
			tr.mu.Lock()
			tr.expect = true
			tr.mu.Unlock()
			return
		}
	}
	tb.Fatalf("wire.ExpectViolations: %s is not tracked; call wiretest.Track(t) first", tb.Name())
}

// Violations returns what tb's edges have raised so far; tb must be tracked.
func Violations(tb testing.TB) []Recorded {
	tb.Helper()
	tracked.mu.Lock()
	defer tracked.mu.Unlock()
	for _, tr := range tracked.stack {
		if tr.tb == tb {
			tr.mu.Lock()
			got := append([]Recorded(nil), tr.got...)
			tr.mu.Unlock()
			return got
		}
	}
	tb.Fatalf("wire.Violations: %s is not tracked", tb.Name())
	return nil
}

// CurrentTracker is what an edge keeps when it is built: the tracked test in a
// test binary, nil elsewhere. In a test binary with no tracked test it panics
// (row TB2): an edge built there would charge its violations to no test.
func CurrentTracker() *Tracker {
	if !inTestBinary() {
		return nil
	}
	tracked.mu.Lock()
	defer tracked.mu.Unlock()
	if len(tracked.stack) == 0 {
		panic("wire: an edge (ws.New or session.NewManager) was built in a test with no tracked test; " +
			"call wiretest.Track(t) first")
	}
	return tracked.stack[len(tracked.stack)-1]
}

// counts holds every violation seen, in any build, per edge and a type and
// path by shape (AD6, AD88, AD89): the count lives in memory and nothing else
// shows it. keys is how many keys each edge holds besides OverflowType, at
// most maxKeysPerEdge, so a peer cannot grow it.
var counts struct {
	mu     sync.Mutex
	n      map[countKey]int64
	logged map[countKey]time.Time
	keys   map[Edge]int
}

const (
	// UnmappedType is the type an inbound frame counts under when its type
	// has no request def (AD89).
	UnmappedType = "(unmapped)"
	// OverflowType is the type a violation counts under, with an empty path,
	// when its key is new and its edge already holds maxKeysPerEdge keys.
	OverflowType = "(overflow)"

	maxKeysPerEdge = 256
	logTypeBytes   = 64
	logPathBytes   = 256

	ruleUnknownProperty = "unknown property"
)

// countType is the type edge counts a frame of typ under: an inbound type
// with no request def counts as UnmappedType, so made-up types share a key.
func countType(edge Edge, typ string) string {
	if edge == Inbound {
		if _, ok := RequestDef(typ); !ok {
			return UnmappedType
		}
	}
	return typ
}

// countPath is the path a violation counts under: an unknown property counts
// under its parent, so the peer's key names are not kept.
func countPath(v Violation) string {
	if v.Rule == ruleUnknownProperty {
		if i := strings.LastIndexByte(v.Path, '/'); i >= 0 {
			return v.Path[:i]
		}
	}
	return v.Path
}

// cut returns s, or its first n bytes and "…" when it is longer, never
// splitting a rune.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

type countKey struct {
	edge      Edge
	typ, path string
}

// Count returns how many violations edge has raised for typ at path.
func Count(edge Edge, typ, path string) int64 {
	counts.mu.Lock()
	defer counts.mu.Unlock()
	return counts.n[countKey{edge, typ, path}]
}

// logEvery is how often one edge, type and path may log (AD6).
const logEvery = time.Minute

// inTestBinary and clock are seams: this package's own tests run the release
// branches by replacing them.
var (
	inTestBinary = testing.Testing
	clock        = time.Now
)

// OutboundEnabled reports whether the daemon validates the events it sends:
// in a test binary and in a debug build, never in a release build (AD6, rows
// V2a and V3).
func OutboundEnabled() bool { return debugBuild || inTestBinary() }

// CheckEvent validates one marshalled event in the Send direction.
func CheckEvent(b []byte) []Violation {
	v, err := Decode(b)
	if err != nil {
		return []Violation{{Path: "", Rule: "not one JSON value: " + err.Error()}}
	}
	return ValidateEvent(v, Send)
}

// ReportOutbound validates an event about to be sent, when OutboundEnabled,
// and reports what fails as Outbound violations of typ (AD6, rows V2a and
// V3). The caller sends the event whatever this finds.
func ReportOutbound(tr *Tracker, log *slog.Logger, typ string, ev any) {
	if !OutboundEnabled() {
		return
	}
	b, err := json.Marshal(ev)
	if err != nil {
		Report(tr, log, Outbound, typ, []Violation{{Path: "", Rule: "does not marshal: " + err.Error()}})
		return
	}
	Report(tr, log, Outbound, typ, CheckEvent(b))
}

// CheckRequest validates one inbound frame in the Receive direction: the
// envelope against protocol.Envelope (AD88), then its payload against the def
// x-mcr-request maps typ to (AD81, AD85). An absent or null payload is not
// checked; a type with no mapped def has only its envelope checked. Payload
// paths start at /payload, so they read as paths in the frame.
func CheckRequest(frame []byte, typ string) []Violation {
	v, err := Decode(frame)
	if err != nil {
		return []Violation{{Path: "", Rule: "not one JSON value: " + err.Error()}}
	}
	c := &checker{dir: Receive}
	c.d_protocol_Envelope("", v)
	out := c.out
	def, ok := RequestDef(typ)
	m, _ := v.(map[string]any) // not an object: the envelope check said so, and m["payload"] is nil
	payload := m["payload"]
	if !ok || payload == nil {
		return out
	}
	pv, err := Validate(def, payload, Receive)
	if err != nil {
		return append(out, Violation{Path: "/payload", Rule: err.Error()})
	}
	for _, p := range pv {
		out = append(out, Violation{Path: "/payload" + p.Path, Rule: p.Rule})
	}
	return out
}

// Report records vs, raised by edge for one frame of typ. Each is counted by
// shape (AD89). In a test binary each is charged, with its full path, to tr,
// the test that built the edge; tr nil (row TB2) or a test that has ended
// (row TB3) stops the run. Outside a test binary the frame logs at most
// one line, inbound at warn and outbound at error: for its first violation
// whose key has not logged in the last minute.
func Report(tr *Tracker, log *slog.Logger, edge Edge, typ string, vs []Violation) {
	if len(vs) == 0 {
		return
	}
	now := clock()
	ct := countType(edge, typ)
	var first *Violation
	counts.mu.Lock()
	if counts.n == nil {
		counts.n = map[countKey]int64{}
		counts.logged = map[countKey]time.Time{}
		counts.keys = map[Edge]int{}
	}
	for i, v := range vs {
		k := countKey{edge, ct, countPath(v)}
		if _, held := counts.n[k]; !held {
			if counts.keys[edge] >= maxKeysPerEdge {
				k = countKey{edge: edge, typ: OverflowType}
			} else {
				counts.keys[edge]++
			}
		}
		counts.n[k]++
		if first != nil {
			continue
		}
		if last, ok := counts.logged[k]; !ok || now.Sub(last) >= logEvery {
			counts.logged[k] = now
			first = &vs[i]
		}
	}
	counts.mu.Unlock()

	if inTestBinary() {
		charge(tr, edge, typ, vs)
		return
	}
	if first == nil {
		return
	}
	if log == nil {
		log = slog.Default()
	}
	level := slog.LevelWarn
	if edge == Outbound {
		level = slog.LevelError
	}
	log.Log(context.Background(), level, "wire schema violation",
		slog.String("edge", string(edge)),
		slog.String("type", cut(typ, logTypeBytes)),
		slog.String("path", cut(first.Path, logPathBytes)),
		slog.String("rule", first.Rule),
		slog.Int("violations", len(vs)),
	)
}

// failRun prints msg and exits the test binary with status 1, which no
// recover can stop.
func failRun(msg string) {
	fmt.Fprintf(os.Stderr, "%s\nFAIL\n", msg)
	os.Exit(1)
}

func charge(tr *Tracker, edge Edge, typ string, vs []Violation) {
	// Neither case panics: net/http's recover on the WebSocket read loop and
	// dispatchAsync's would swallow it (AD90, AD93).
	if tr == nil {
		failRun(fmt.Sprintf("wire: %s %s violation %s from an edge no tracked test built; call wiretest.Track(t) "+
			"before building it (AD93)", edge, typ, vs[0]))
	}
	tr.mu.Lock()
	defer tr.mu.Unlock()
	if tr.done {
		failRun(fmt.Sprintf("wire: %s %s violation %s raised after %s ended, charged to it (AD84, AD90)",
			edge, typ, vs[0], tr.name))
	}
	for _, v := range vs {
		tr.got = append(tr.got, Recorded{Edge: edge, Type: typ, Violation: v})
	}
}

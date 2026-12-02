package event

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unsafe"
)

// declaredTypes reads every `Type… Type = "…"` constant out of this package's
// own source. Reading the source rather than keeping a hand-written list is the
// point: a list would need updating by the same person who forgot to classify
// the new type, so it would agree with the mistake.
func declaredTypes(t *testing.T) map[Type]string {
	t.Helper()
	out := map[Type]string{}
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		file, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok || vs.Type == nil {
					continue
				}
				id, ok := vs.Type.(*ast.Ident)
				if !ok || id.Name != "Type" {
					continue
				}
				for i, name := range vs.Names {
					if i >= len(vs.Values) {
						continue
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					v, err := strconv.Unquote(lit.Value)
					if err != nil {
						continue
					}
					out[Type(v)] = name.Name
				}
			}
		}
	}
	if len(out) < 20 {
		t.Fatalf("only found %d event types; the source scan is broken, not the classifier", len(out))
	}
	return out
}

// TestClassOfIsExhaustive is row G4x (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md).
// ClassOf's default is ClassTelemetry, evicted first. A new type that nobody
// classified would silently land there, which is the wrong answer for anything
// worth adding to a transcript. ClassOf reads the table generated into
// semantics_gen.go, so this test requires every declared constant to have an
// entry there and a variant in the schema the table is generated from.
func TestClassOfIsExhaustive(t *testing.T) {
	declared := declaredTypes(t)

	b, err := os.ReadFile(filepath.Join("..", "..", "schema", "mcremote-wire.schema.json"))
	if err != nil {
		t.Fatalf("[G4x] %v", err)
	}
	var doc struct {
		Defs map[string]json.RawMessage `json:"$defs"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("[G4x] schema: %v", err)
	}

	var noEntry, noVariant []string
	for typ, constName := range declared {
		if _, ok := semantics[typ]; !ok {
			noEntry = append(noEntry, constName)
		}
		if _, ok := doc.Defs["variant."+string(typ)]; !ok {
			noVariant = append(noVariant, constName)
		}
	}
	sort.Strings(noEntry)
	sort.Strings(noVariant)
	if len(noEntry) > 0 {
		t.Errorf("[G4x] event types with no entry in the generated table (they would fall to ClassTelemetry and be evicted first): %v", noEntry)
	}
	if len(noVariant) > 0 {
		t.Errorf("[G4x] event types with no variant in schema/mcremote-wire.schema.json: %v", noVariant)
	}
}

// TestUnknownTypeDefaults is row G4u: a type outside Types() is droppable and
// ClassTelemetry, read from the generated table, as the switches answered.
func TestUnknownTypeDefaults(t *testing.T) {
	unknown := Type("no_such_event_type")
	if IsControl(unknown) {
		t.Errorf("[G4u] IsControl(%q) = true, want false", unknown)
	}
	if c := ClassOf(unknown); c != ClassTelemetry {
		t.Errorf("[G4u] ClassOf(%q) = %v, want %v", unknown, c, ClassTelemetry)
	}
}

func TestAnchorsOutrankEverythingElse(t *testing.T) {
	anchors := []Type{
		TypeUserMessage, TypeTurnComplete, TypeError,
		TypePermission, TypePermissionResolved,
		TypeQuestion, TypeQuestionResolved, TypeTranscriptRemove,
	}
	for _, tp := range anchors {
		if got := ClassOf(tp); got != ClassAnchor {
			t.Errorf("%s is %s, want anchor: it is part of what a conversation is", tp, got)
		}
	}
	// The three types that filled 73% of the operator's transcript bytes must
	// all rank below content (MADR 0138 F16).
	for _, tp := range []Type{TypeAvailableCommands, TypeToolUpdate, TypeNotice} {
		if ClassOf(tp) >= ClassContent {
			t.Errorf("%s ranks %s; the bulk telemetry types must be evicted before content", tp, ClassOf(tp))
		}
	}
}

// TestAgentNoticeIsContent: an agent's notice is kept for a phone that was not
// watching when it arrived, so it must outlive telemetry and progress when the
// transcript is trimmed (MADR 0188 D2).
func TestAgentNoticeIsContent(t *testing.T) {
	if got := ClassOf(TypeAgentNotice); got != ClassContent {
		t.Fatalf("agent_notice is %s, want content", got)
	}
}

// An identified plan is retained as the stable plan is: progress, restated
// whole by the agent's next update (MADR 0192 D3).
func TestIdentifiedPlanIsProgress(t *testing.T) {
	if got, want := ClassOf(TypeIdentifiedPlan), ClassOf(TypePlan); got != want || got != ClassProgress {
		t.Fatalf("identified_plan is %s, plan is %s; want both progress", got, want)
	}
}

// An engine result is retained as the notice it replaces is: telemetry,
// restated by running the command again (0208-PLAN P5 Deviation 2).
func TestEngineResultIsRetainedLikeANotice(t *testing.T) {
	if got, want := ClassOf(TypeEngineResult), ClassOf(TypeNotice); got != want || got != ClassTelemetry {
		t.Fatalf("engine_result is %s, notice is %s; want both telemetry", got, want)
	}
}

func TestBytesTracksStructGrowth(t *testing.T) {
	// A 45th field the budget does not count is how a budget silently stops
	// bounding anything. eventHeaderBytes is derived from the type, so this
	// asserts that derivation rather than a written-down number.
	if got, want := eventHeaderBytes, int(unsafe.Sizeof(Event{})); got != want {
		t.Fatalf("eventHeaderBytes = %d, want %d", got, want)
	}

	// Every string field on Event must be summed by Bytes. Fill each one and
	// check the total moves; a field Bytes forgets shows up as a zero delta.
	base := Event{}
	baseline := Bytes(&base)
	rt := reflect.TypeFor[Event]()
	var forgotten []string
	for i := range rt.NumField() {
		f := rt.Field(i)
		if f.Type.Kind() != reflect.String || f.Name == "Type" {
			continue
		}
		ev := Event{}
		reflect.ValueOf(&ev).Elem().Field(i).SetString(strings.Repeat("q", 64))
		if Bytes(&ev)-baseline != 64 {
			forgotten = append(forgotten, f.Name)
		}
	}
	if len(forgotten) > 0 {
		t.Fatalf("string fields Bytes does not count: %v", forgotten)
	}
}

// TestBytesCountsConfigOptionStrings: a config option's category, and each
// value's id, name and group, count by their length. A grouped catalog is
// hundreds of values, and their strings are most of its size (0208-PLAN P7
// Deviation 2).
func TestBytesCountsConfigOptionStrings(t *testing.T) {
	sized := func(o ConfigOption) int {
		return Bytes(&Event{Type: TypeSessionConfig, ConfigOptions: []ConfigOption{o}})
	}
	base := sized(ConfigOption{Values: []ConfigOptionValue{{}}})
	for _, c := range []struct {
		field string
		opt   ConfigOption
	}{
		{"category", ConfigOption{Category: "thought_level", Values: []ConfigOptionValue{{}}}},
		{"value id", ConfigOption{Values: []ConfigOptionValue{{ID: "thought_level"}}}},
		{"value name", ConfigOption{Values: []ConfigOptionValue{{Name: "thought_level"}}}},
		{"value group", ConfigOption{Values: []ConfigOptionValue{{Group: "thought_level"}}}},
	} {
		if got := sized(c.opt) - base; got != len("thought_level") {
			t.Errorf("%s adds %d bytes, want %d", c.field, got, len("thought_level"))
		}
	}
}

// A usage report's session cost is a second allocation with a string in it,
// so the budget must count it (MADR 0189 D1).
func TestBytesCountsSessionCost(t *testing.T) {
	plain := Event{Type: TypeUsage, Usage: &Usage{Used: 1}}
	costed := Event{Type: TypeUsage, Usage: &Usage{Used: 1,
		SessionCost: &SessionCost{Amount: 0.5, Currency: "USD"}}}
	want := int(unsafe.Sizeof(SessionCost{})) + len("USD")
	if got := Bytes(&costed) - Bytes(&plain); got != want {
		t.Fatalf("session cost adds %d bytes, want %d", got, want)
	}
}

// A tool's diffs are retained with its event, so the budget must count them
// (PLAN 0208 P2 Deviation 2).
func TestBytesCountsToolDiffs(t *testing.T) {
	plain := Event{Type: TypeToolUpdate, ToolID: "t1"}
	diffed := Event{Type: TypeToolUpdate, ToolID: "t1", Diffs: []ToolDiff{
		{Path: "/a.go", OldText: "old", NewText: "new text"},
		{Path: "/b.go", NewText: "created"},
	}}
	want := 2*int(unsafe.Sizeof(ToolDiff{})) + len("/a.go") + len("old") + len("new text") +
		len("/b.go") + len("created")
	if got := Bytes(&diffed) - Bytes(&plain); got != want {
		t.Fatalf("diffs add %d bytes, want %d", got, want)
	}
}

// A typed form's strings are retained with the question, so the budget must
// count them (MADR 0191 D4).
func TestBytesCountsQuestionFormFields(t *testing.T) {
	plain := Event{Type: TypeQuestion, Questions: []QuestionItem{{ID: "a"}}}
	form := Event{Type: TypeQuestion, Questions: []QuestionItem{{ID: "a",
		Kind: "integer", Default: []string{"12", "345"}, Format: "email", Pattern: "^x+$"}}}
	want := len("integer") + len("12") + len("345") + len("email") + len("^x+$")
	if got := Bytes(&form) - Bytes(&plain); got != want {
		t.Fatalf("form fields add %d bytes, want %d", got, want)
	}
}

func TestBytesDoesNotUnderReportRetainedSize(t *testing.T) {
	// The budget's whole job is to bound memory, so under-reporting is the
	// failure that matters. Compare the accounting against what the allocator
	// actually retains for the same events.
	const n = 20000
	evs := make([]Event, 0, n)
	accounted := 0

	var m0, m1 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m0)
	for i := range n {
		ev := Event{
			Type:      TypeAssistantChunk,
			SessionID: "session-0000-1111-2222",
			Text:      strings.Repeat("t", 700+i%64),
			ToolID:    "tool-abcdef",
		}
		accounted += Bytes(&ev)
		evs = append(evs, ev)
	}
	runtime.GC()
	runtime.ReadMemStats(&m1)
	runtime.KeepAlive(evs)

	retained := int(m1.HeapAlloc - m0.HeapAlloc)
	if retained <= 0 {
		t.Skip("heap delta not measurable in this environment")
	}
	// Under-reporting by more than 25% means the budget does not bound what it
	// claims to (0138-PLAN, "what would falsify this plan").
	if accounted < retained*3/4 {
		t.Fatalf("Bytes accounted %d for %d retained (%.0f%%); it must not under-report by more than 25%%",
			accounted, retained, 100*float64(accounted)/float64(retained))
	}
	t.Logf("accounted=%d retained=%d ratio=%.2f mean=%d B/event",
		accounted, retained, float64(accounted)/float64(retained), accounted/n)
}

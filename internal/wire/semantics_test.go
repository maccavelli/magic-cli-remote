package wire_test

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/protocol"
)

const (
	freezeFile = "testdata/wire-semantics-p1.json"
	opsFile    = "testdata/wire-ops.json"
)

func delivery(t event.Type) string {
	if event.IsControl(t) {
		return "control"
	}
	return "droppable"
}

// keyword reads a string x-mcr-* keyword from each variant.
func keyword(t *testing.T, row, kw string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for typ, v := range variants(t, defsOf(t, loadSchema(t))) {
		s, ok := v[kw].(string)
		if !ok {
			t.Errorf("[%s] $defs.%s%s has no string %s", row, variantPrefix, typ, kw)
			continue
		}
		out[typ] = s
	}
	return out
}

type semantics struct {
	Delivery  string `json:"delivery"`
	Retention string `json:"retention"`
}

type freeze struct {
	Note  string               `json:"note"`
	Types map[string]semantics `json:"types"`
}

// loadFreeze reads testdata/wire-semantics-p1.json, the switches' answers
// frozen before P2 (MADR AD38). From P2 it is the reference, never rewritten.
func loadFreeze(t *testing.T) map[string]semantics {
	t.Helper()
	var f freeze
	if err := json.Unmarshal(readRepoFile(t, freezeFile), &f); err != nil {
		t.Fatalf("%s: %v", freezeFile, err)
	}
	return f.Types
}

// TestDeliveryKeywordMatchesIsControl is row S2: x-mcr-delivery equals the
// delivery frozen from IsControl before P2, for every event type. From P2
// IsControl reads tables generated from this keyword, so comparing the two
// would compare the schema with itself (MADR AD51).
func TestDeliveryKeywordMatchesIsControl(t *testing.T) {
	got := keyword(t, "S2", "x-mcr-delivery")
	frozen := loadFreeze(t)
	for _, typ := range event.Types() {
		if want := frozen[string(typ)].Delivery; got[string(typ)] != want {
			t.Errorf("[S2] %s: x-mcr-delivery is %q, the freeze says %q", typ, got[string(typ)], want)
		}
	}
}

// TestRetentionKeywordMatchesClassOf is row S3: x-mcr-retention equals the
// class frozen from ClassOf before P2, for every event type (MADR AD51).
func TestRetentionKeywordMatchesClassOf(t *testing.T) {
	got := keyword(t, "S3", "x-mcr-retention")
	frozen := loadFreeze(t)
	for _, typ := range event.Types() {
		if want := frozen[string(typ)].Retention; got[string(typ)] != want {
			t.Errorf("[S3] %s: x-mcr-retention is %q, the freeze says %q", typ, got[string(typ)], want)
		}
	}
}

// TestSemanticsFreezeMatchesSwitches is rows G4f and G4: the live IsControl
// and ClassOf, which from P2 read the generated tables, give the frozen answer
// for every type, and the freeze holds nothing else. It serves two rows, so
// its failures carry the multi-row tag [G4f,G4] (MADR AD51; go-shared 0004
// S66).
func TestSemanticsFreezeMatchesSwitches(t *testing.T) {
	frozen := loadFreeze(t)
	live := map[string]semantics{}
	for _, typ := range event.Types() {
		live[string(typ)] = semantics{Delivery: delivery(typ), Retention: event.ClassOf(typ).String()}
	}
	for _, typ := range slices.Sorted(maps.Keys(live)) {
		g, ok := frozen[typ]
		if !ok {
			t.Errorf("[G4f,G4] %s: %s has no entry", freezeFile, typ)
			continue
		}
		if g != live[typ] {
			t.Errorf("[G4f,G4] %s: %s is %+v, IsControl and ClassOf say %+v", freezeFile, typ, g, live[typ])
		}
	}
	for typ := range frozen {
		if _, ok := live[typ]; !ok {
			t.Errorf("[G4f,G4] %s: %s is not in event.Types()", freezeFile, typ)
		}
	}
}

// The seven ops of MADR AD2 (0252 §5.3).
var ops = []string{"append", "upsert", "replace", "remove", "set", "point", "status"}

type opEntry struct {
	Op     string `json:"op"`
	Key    string `json:"key,omitempty"`
	Cite   string `json:"cite"`
	Anchor string `json:"anchor"`
}

type opsDoc struct {
	Note  string             `json:"note"`
	Types map[string]opEntry `json:"types"`
}

func loadOps(t *testing.T) opsDoc {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(readRepoFile(t, opsFile)))
	dec.DisallowUnknownFields()
	var d opsDoc
	if err := dec.Decode(&d); err != nil {
		t.Fatalf("%s: %v", opsFile, err)
	}
	return d
}

// TestOpKeywordsMatchTheReducers is row S4a's Go half, with S4b and S4o: every
// event type has an entry in the op oracle, and the schema's x-mcr-op and
// x-mcr-key equal it (MADR AD39). The Dart half (P5) checks the reducer
// against the same file.
func TestOpKeywordsMatchTheReducers(t *testing.T) {
	oracle := loadOps(t).Types
	vs := variants(t, defsOf(t, loadSchema(t)))
	for _, typ := range event.Types() {
		want, ok := oracle[string(typ)]
		if !ok {
			t.Errorf("%s has no entry for %s", opsFile, typ)
			continue
		}
		if !slices.Contains(ops, want.Op) {
			t.Errorf("%s: %s's op %q is not one of %v", opsFile, typ, want.Op, ops)
		}
		v := vs[string(typ)]
		if got, _ := v["x-mcr-op"].(string); got != want.Op {
			t.Errorf("%s: x-mcr-op is %q, the oracle says %q (%s)", typ, got, want.Op, want.Cite)
		}
		if got, _ := v["x-mcr-key"].(string); got != want.Key {
			t.Errorf("%s: x-mcr-key is %q, the oracle says %q (%s)", typ, got, want.Key, want.Cite)
		}
	}
	for typ := range oracle {
		if _, ok := vs[typ]; !ok {
			t.Errorf("%s has an entry for %q, which has no variant", opsFile, typ)
		}
	}
}

// TestWireOpsCitationsHold is row S4o: each entry's path:line exists, and the
// line holds its anchor, so the oracle cannot drift from the code it cites.
func TestWireOpsCitationsHold(t *testing.T) {
	d := loadOps(t)
	if len(d.Types) == 0 {
		t.Fatalf("[S4o] %s holds no entries", opsFile)
	}
	files := map[string][]string{}
	for _, typ := range slices.Sorted(maps.Keys(d.Types)) {
		e := d.Types[typ]
		rel, lineText, ok := strings.Cut(e.Cite, ":")
		n, err := strconv.Atoi(lineText)
		if !ok || err != nil || n < 1 || e.Anchor == "" {
			t.Errorf("[S4o] %s: cite %q and anchor %q must be path:line and non-empty", typ, e.Cite, e.Anchor)
			continue
		}
		lines, seen := files[rel]
		if !seen {
			b, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
			if err != nil {
				t.Errorf("[S4o] %s: %v", typ, err)
				continue
			}
			lines = strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
			files[rel] = lines
		}
		if n > len(lines) {
			t.Errorf("[S4o] %s: %s has %d lines", typ, e.Cite, len(lines))
			continue
		}
		if !strings.Contains(lines[n-1], e.Anchor) {
			t.Errorf("[S4o] %s: %s does not hold %q; it reads %q", typ, e.Cite, e.Anchor, strings.TrimSpace(lines[n-1]))
		}
	}
}

// openEnums is MADR AD2's list of agent-relayed enums, as schema locations.
// The event union and plan_kind are not in it: both are the daemon's, closed
// (AD111, row CX5).
var openEnums = []string{
	"$defs/event.ConfigOption/properties/kind",
	"$defs/event.PlanEntry/properties/priority",
	"$defs/event.PlanEntry/properties/status",
	"$defs/variant.agent_notice/properties/notice_severity",
	"$defs/variant.tool_call/properties/status",
	"$defs/variant.tool_call/properties/tool_kind",
	"$defs/variant.tool_call_update/properties/status",
	"$defs/variant.tool_call_update/properties/tool_kind",
}

// closedEnums is AD2's daemon-defined enums, with the Go registry each must
// equal: the envelope type constants of internal/protocol and
// protocol.ErrorCodes().
func closedEnums(t *testing.T) map[string][]string {
	t.Helper()
	return map[string][]string{
		"$defs/protocol.Envelope/properties/type":     envelopeTypes(t),
		"$defs/protocol.ErrorPayload/properties/code": protocol.ErrorCodes(),
		// plan_kind is the daemon's: acpagent maps a plan to items or markdown
		// and declines any other shape (AD111, row CX5).
		"$defs/variant.identified_plan/properties/plan_kind": {event.PlanKindItems, event.PlanKindMarkdown},
		// The join plane's type enum is closed, and its values are compared with
		// the relay's Type… constants by TestWireSchemaCoversRelayFrames (RL1),
		// so S7 lists it with no registry of its own.
		"$defs/relay.Envelope/properties/type": nil,
	}
}

// envelopeTypes returns the string values of the Type… constants declared in
// internal/protocol's non-test files: the envelope types.
func envelopeTypes(t *testing.T) []string {
	t.Helper()
	dir := filepath.Join(repoRoot, "internal", "protocol")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("[S7] %v", err)
	}
	fset := token.NewFileSet()
	var out []string
	for _, e := range entries {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("[S7] %v", err)
		}
		ast.Inspect(f, func(node ast.Node) bool {
			vs, ok := node.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || len(vs.Values) != 1 || !strings.HasPrefix(vs.Names[0].Name, "Type") {
				return true
			}
			if lit, ok := vs.Values[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					out = append(out, s)
				}
			}
			return true
		})
	}
	if len(out) < 20 {
		t.Fatalf("[S7] the scan found %d envelope types: it is not reading internal/protocol", len(out))
	}
	return out
}

// TestOpenEnumsAreAgentRelayed is row S7: every enum says whether it is open;
// exactly AD2's agent-relayed enums are, and the event union is closed on its
// type (AD111). The daemon-defined enums, plan_kind among them, are closed and
// list exactly their Go registry's values.
func TestOpenEnumsAreAgentRelayed(t *testing.T) {
	doc := loadSchema(t)
	union, _ := defsOf(t, doc)[unionDef].(map[string]any)
	if _, has := union["x-mcr-open"]; has {
		t.Errorf("[S7] $defs.%s must not carry x-mcr-open: the event union is closed (an unknown type is a violation)", unionDef)
	}
	wantClosed := closedEnums(t)
	var found, closed []string
	var walk func(at string, v any)
	walk = func(at string, v any) {
		switch n := v.(type) {
		case map[string]any:
			if values, isEnum := n["enum"].([]any); isEnum {
				open, ok := n["x-mcr-open"].(bool)
				if !ok {
					t.Errorf("[S7] %s has an enum without x-mcr-open true or false", at)
				}
				if open {
					found = append(found, at)
				} else if ok {
					closed = append(closed, at)
					checkClosedValues(t, at, values, wantClosed[at])
				}
			}
			for k, c := range n {
				walk(at+"/"+k, c)
			}
		case []any:
			for i, c := range n {
				walk(at+"/"+strconv.Itoa(i), c)
			}
		}
	}
	native := map[string]any{}
	for name, def := range defsOf(t, doc) {
		if !strings.HasPrefix(name, importedPrefix) { // imported contract enums are x-open-enum (0246 S74)
			native[name] = def
		}
	}
	walk("$defs", native)
	// The imported contract enums are the contract's, open by its own marker (0246 S74): each carries
	// x-open-enum true and no x-mcr-open, so none is counted above and none passes unmarked.
	imported := 0
	var checkImported func(at string, v any)
	checkImported = func(at string, v any) {
		switch n := v.(type) {
		case map[string]any:
			if _, isEnum := n["enum"]; isEnum {
				imported++
				if open, _ := n["x-open-enum"].(bool); !open {
					t.Errorf("[S7] %s is an imported enum without x-open-enum true", at)
				}
				if _, has := n["x-mcr-open"]; has {
					t.Errorf("[S7] %s is an imported enum carrying x-mcr-open; the contract's marker is x-open-enum", at)
				}
			}
			for k, c := range n {
				checkImported(at+"/"+k, c)
			}
		case []any:
			for i, c := range n {
				checkImported(at+"/"+strconv.Itoa(i), c)
			}
		}
	}
	for name, def := range defsOf(t, doc) {
		if strings.HasPrefix(name, importedPrefix) {
			checkImported("$defs/"+name, def)
		}
	}
	if imported < 10 {
		t.Errorf("[S7] the schema imports %d contract enums; the scan is not reading them", imported)
	}
	sort.Strings(found)
	if strings.Join(found, "\n") != strings.Join(openEnums, "\n") {
		t.Errorf("[S7] open enums are\n  %s\nwant AD2's\n  %s", strings.Join(found, "\n  "), strings.Join(openEnums, "\n  "))
	}
	sort.Strings(closed)
	if want := slices.Sorted(maps.Keys(wantClosed)); !slices.Equal(closed, want) {
		t.Errorf("[S7] closed enums are %v, want AD2's daemon-defined %v", closed, want)
	}
}

// checkClosedValues compares a closed enum's values with its Go registry.
func checkClosedValues(t *testing.T, at string, values []any, registry []string) {
	t.Helper()
	if registry == nil {
		return // reported as an unexpected closed enum by the caller
	}
	got := make([]string, 0, len(values))
	for _, v := range values {
		s, _ := v.(string)
		got = append(got, s)
	}
	want := slices.Clone(registry)
	sort.Strings(got)
	sort.Strings(want)
	for _, w := range want {
		if _, ok := slices.BinarySearch(got, w); !ok {
			t.Errorf("[S7] %s lacks %q, which Go declares", at, w)
		}
	}
	for _, g := range got {
		if _, ok := slices.BinarySearch(want, g); !ok {
			t.Errorf("[S7] %s lists %q, which Go does not declare", at, g)
		}
	}
}

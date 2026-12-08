// Package wire_test checks schema/mcremote-wire.schema.json against the Go
// types it describes (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
// D3 and Amendment F). Until P2 nothing is generated: Go is the truth, and these
// tests fail when the committed schema stops describing it.
package wire_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/protocol"
)

// repoRoot is the repository's top, seen from this package's directory.
const repoRoot = "../.."

const schemaFile = "schema/mcremote-wire.schema.json"

// The JSON Schema dialect and the revision form (row W8, MADR AD25).
const (
	schemaDialect = "https://json-schema.org/draft/2020-12/schema"
	schemaIDBase  = "https://github.com/maccavelli/magic-cli-remote/schema/mcremote-wire/"
)

// Hand-written $defs entries: the event union, its variants, and the request
// payloads no Go struct describes (request.Empty, 0251-MADR AD85). Every other
// entry is a Go struct, extracted.
const (
	unionDef      = "event"
	variantPrefix = "variant."
	requestPrefix = "request."
	// importedPrefix names the defs scripts/wiregen.py imports from the auth contract
	// (0246-MADR S74): the contract's Go types are authcontract's, not extracted here, and
	// the drift gate (make wiregen-check-go) holds them.
	importedPrefix = "authcontract."
)

// structuralKeys are the keywords extraction produces. Everything else in a
// committed def (enum, description, x-mcr-open, x-mcr-bound, x-mcr-legacy and
// the other x-mcr-* keywords) is hand-written and not compared by S1.
var structuralKeys = map[string]bool{
	"type": true, "properties": true, "items": true, "additionalProperties": true,
	"format": true, "contentEncoding": true, "$ref": true, "x-mcr-omit": true, "x-mcr-raw": true,
	orderKey: true,
}

// orderKey is AD63's keyword (row OR1): an object def's JSON keys in Go
// declaration order, which is the order encoding/json writes them.
const orderKey = "x-mcr-order"

// customJSON names every reached type with its own MarshalJSON or
// UnmarshalJSON, and what that does to its shape (MADR AD36). A new one fails
// S1 until it is named here.
var customJSON = map[string]string{
	// MarshalJSON marshals plain(p), its own fields, each clipped: the shape
	// is the struct's.
	"event.CodexPayload": "same-shape",
	// UnmarshalJSON also accepts the pre-0109 ordered answers array; the
	// field carries x-mcr-legacy.
	"protocol.QuestionRespondPayload": "legacy",
}

// protocolRoots is every protocol payload, reflected. S1p checks it against
// a go/ast scan of internal/protocol, so a payload added there and not here
// fails.
var protocolRoots = []any{
	protocol.Envelope{},
	protocol.AgentSessionsListPayload{},
	protocol.AgentSessionsResultPayload{},
	protocol.AgentsListPayload{},
	protocol.AuthCatalogPayload{},
	protocol.AuthCatalogRequestPayload{},
	protocol.AuthInputConditionPayload{},
	protocol.AuthInputOptionPayload{},
	protocol.AuthInputPayload{},
	protocol.AuthMethodPayload{},
	protocol.AuthOKPayload{},
	protocol.AuthPayload{},
	protocol.AuthResumePayload{},
	protocol.ClearCredentialPayload{},
	protocol.CodexExecutionReadPayload{},
	protocol.CodexExecutionReadResultPayload{},
	protocol.CodexExecutionWritePayload{},
	protocol.CodexExecutionWriteResultPayload{},
	protocol.CodexPermissionsWritePayload{},
	protocol.CodexTerminalOutputPayload{},
	protocol.CodexThreadsReadPayload{},
	protocol.CodexThreadsReadResultPayload{},
	protocol.CodexThreadsWritePayload{},
	protocol.CodexThreadsWriteResultPayload{},
	protocol.CommandsListPayload{},
	protocol.DeviceFlowPayload{},
	protocol.DeviceFlowResultPayload{},
	protocol.DeviceFlowUpdatePayload{},
	protocol.DevicesListResultPayload{},
	protocol.ErrorPayload{},
	protocol.EventPayload{},
	protocol.ModelsListPayload{},
	protocol.ModelsResultPayload{},
	protocol.OAuthCancelPayload{},
	protocol.PairClaimPayload{},
	protocol.PairOKPayload{},
	protocol.PermissionReceiptPayload{},
	protocol.PermissionReceiptRequestPayload{},
	protocol.PermissionRespondPayload{},
	protocol.ProjectsListPayload{},
	protocol.ProjectsResultPayload{},
	protocol.ProviderAuthPayload{},
	protocol.ProviderInfoPayload{},
	protocol.ProvidersPrewarmPayload{},
	protocol.ProvidersResultPayload{},
	protocol.ProvidersSetPrewarmPayload{},
	protocol.QuestionRespondPayload{},
	protocol.ReceiptsListResultPayload{},
	protocol.ResumedPayload{},
	protocol.SeqBoundsPayload{},
	protocol.SessionCreatePayload{},
	protocol.SessionDiagnosticsResultPayload{},
	protocol.SessionDiffPayload{},
	protocol.SessionDiffResultPayload{},
	protocol.SessionForkPayload{},
	protocol.SessionHistoryPayload{},
	protocol.SessionHistoryResultPayload{},
	protocol.SessionIDPayload{},
	protocol.SessionListResultPayload{},
	protocol.SessionPendingAsksResultPayload{},
	protocol.SessionPromptPayload{},
	protocol.SessionRefreshSkillsPayload{},
	protocol.SessionReleasePayload{},
	protocol.SessionRenamePayload{},
	protocol.SessionRenameResultPayload{},
	protocol.SessionRevertPayload{},
	protocol.SessionSetCollaborationPayload{},
	protocol.SessionSetConfigPayload{},
	protocol.SessionSetModePayload{},
	protocol.SessionSharePayload{},
	protocol.SessionShareStateResultPayload{},
	protocol.SessionShellPayload{},
	protocol.SessionToolOutputPayload{},
	protocol.SessionToolOutputResultPayload{},
	protocol.SessionUnrevertPayload{},
	protocol.SetActiveUpstreamPayload{},
	protocol.SetCredentialPayload{},
	protocol.StartAuthPayload{},
	protocol.UpstreamAuthPayload{},
	protocol.WorkspaceListPayload{},
	protocol.WorkspaceListResultPayload{},
	protocol.WorkspaceReadPayload{},
	protocol.WorkspaceReadResultPayload{},
	protocol.WorkspaceSearchPayload{},
	protocol.WorkspaceSearchResultPayload{},
}

func readRepoFile(t *testing.T, rel string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return b
}

func loadJSON(t *testing.T, rel string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(readRepoFile(t, rel), &doc); err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return doc
}

func loadSchema(t *testing.T) map[string]any {
	t.Helper()
	return loadJSON(t, schemaFile)
}

func defsOf(t *testing.T, doc map[string]any) map[string]any {
	t.Helper()
	defs, ok := doc["$defs"].(map[string]any)
	if !ok {
		t.Fatalf("%s: no $defs object", schemaFile)
	}
	return defs
}

// variants maps each event type to its variant, read from the union's oneOf.
func variants(t *testing.T, defs map[string]any) map[string]map[string]any {
	t.Helper()
	union, ok := defs[unionDef].(map[string]any)
	if !ok {
		t.Fatalf("%s: no $defs.%s", schemaFile, unionDef)
	}
	arms, ok := union["oneOf"].([]any)
	if !ok {
		t.Fatalf("$defs.%s: no oneOf list", unionDef)
	}
	out := map[string]map[string]any{}
	for i, arm := range arms {
		am, _ := arm.(map[string]any)
		ref, _ := am["$ref"].(string)
		name := strings.TrimPrefix(ref, "#/$defs/")
		v, ok := defs[name].(map[string]any)
		if !ok || !strings.HasPrefix(name, variantPrefix) {
			t.Fatalf("$defs.%s.oneOf[%d]: %q is not a variant in $defs", unionDef, i, ref)
		}
		typ := strings.TrimPrefix(name, variantPrefix)
		if _, dup := out[typ]; dup {
			t.Fatalf("$defs.%s.oneOf: two arms for %q", unionDef, typ)
		}
		out[typ] = v
	}
	return out
}

// extractor reflects Go types into JSON Schema. It records what it cannot
// describe rather than guessing.
type extractor struct {
	defs map[string]map[string]any
	errs []string
}

var (
	timeType      = reflect.TypeFor[time.Time]()
	rawType       = reflect.TypeFor[json.RawMessage]()
	marshalerT    = reflect.TypeFor[json.Marshaler]()
	unmarshalerT  = reflect.TypeFor[json.Unmarshaler]()
	stringPtrType = reflect.TypeFor[*string]()
)

func defName(t reflect.Type) string { return path.Base(t.PkgPath()) + "." + t.Name() }

func extract(roots ...reflect.Type) *extractor {
	x := &extractor{defs: map[string]map[string]any{}}
	for _, r := range roots {
		x.structDef(r)
	}
	return x
}

func (x *extractor) fail(format string, args ...any) {
	x.errs = append(x.errs, fmt.Sprintf(format, args...))
}

func (x *extractor) schemaOf(t reflect.Type, where string) map[string]any {
	switch t {
	case timeType:
		return map[string]any{"type": "string", "format": "date-time"}
	case rawType:
		return map[string]any{"x-mcr-raw": true}
	}
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return map[string]any{"type": "integer"}
	case reflect.Float32, reflect.Float64:
		return map[string]any{"type": "number"}
	case reflect.Pointer:
		return x.schemaOf(t.Elem(), where)
	case reflect.Slice:
		if t.Elem().Kind() == reflect.Uint8 {
			// encoding/json writes a []byte as a base64 string (MADR AD43).
			return map[string]any{"type": "string", "contentEncoding": "base64"}
		}
		return map[string]any{"type": "array", "items": x.schemaOf(t.Elem(), where+"[]")}
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			x.fail("%s: map key %s is not a string", where, t.Key())
			return map[string]any{}
		}
		if t.Elem() == stringPtrType {
			return map[string]any{"type": "object", "additionalProperties": map[string]any{"type": []any{"string", "null"}}}
		}
		return map[string]any{"type": "object", "additionalProperties": x.schemaOf(t.Elem(), where+"{}")}
	case reflect.Struct:
		if t.Name() == "" {
			x.fail("%s: an anonymous struct has no def name", where)
			return map[string]any{}
		}
		x.structDef(t)
		return map[string]any{"$ref": "#/$defs/" + defName(t)}
	default:
		x.fail("%s: Go kind %s has no schema shape", where, t.Kind())
		return map[string]any{}
	}
}

func (x *extractor) structDef(t reflect.Type) {
	name := defName(t)
	if _, done := x.defs[name]; done {
		return
	}
	props := map[string]any{}
	def := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	x.defs[name] = def
	custom := reflect.PointerTo(t).Implements(marshalerT) || reflect.PointerTo(t).Implements(unmarshalerT)
	switch _, named := customJSON[name]; {
	case custom && !named:
		x.fail("%s has its own MarshalJSON or UnmarshalJSON: name its shape in customJSON (MADR AD36)", name)
	case !custom && named:
		x.fail("%s is in customJSON but has no MarshalJSON or UnmarshalJSON any more", name)
	}
	x.fields(t, name, props)
	order := []any{}
	for f := range t.Fields() {
		if key, ok := jsonKey(f); ok {
			order = append(order, key)
		}
	}
	def[orderKey] = order
}

// jsonKey is the key encoding/json writes field f under, and whether it writes
// f at all.
func jsonKey(f reflect.StructField) (string, bool) {
	tag := f.Tag.Get("json")
	if !f.IsExported() || tag == "-" {
		return "", false
	}
	key, _, _ := strings.Cut(tag, ",")
	if key == "" {
		key = f.Name
	}
	return key, true
}

// fields adds t's JSON fields to props.
func (x *extractor) fields(t reflect.Type, name string, props map[string]any) {
	for f := range t.Fields() {
		if !f.IsExported() {
			continue
		}
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		key, opts, _ := strings.Cut(tag, ",")
		if f.Anonymous && key == "" {
			// encoding/json promotes an untagged embedded struct's fields. No
			// reached type embeds one today, so the shape is not named (AD36).
			x.fail("%s: embedded %s: field promotion is a shape the schema does not name", name, f.Type)
			continue
		}
		if key == "" {
			key = f.Name
		}
		where := name + "." + key
		s := x.schemaOf(f.Type, where)
		for opt := range strings.SplitSeq(opts, ",") {
			switch opt {
			case "":
			case "omitempty":
				s["x-mcr-omit"] = "empty"
			case "omitzero":
				s["x-mcr-omit"] = "zero"
			default:
				x.fail("%s: tag option %q has no schema shape", where, opt)
			}
		}
		if _, omitted := s["x-mcr-omit"]; !omitted && f.Type != rawType && canBeNil(f.Type) {
			x.nullable(s, where)
		}
		if _, dup := props[key]; dup {
			x.fail("%s: two fields encode as %q", name, key)
		}
		props[key] = s
	}
}

func canBeNil(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Slice, reflect.Map, reflect.Pointer:
		return true
	default:
		return false
	}
}

// nullable types a field that encodes as null when nil, because its tag has
// neither omitempty nor omitzero, as [T, "null"] (MADR AD44). A $ref has no
// such form, so a nil-able struct reached that way is refused by name.
func (x *extractor) nullable(s map[string]any, where string) {
	typ, ok := s["type"].(string)
	if !ok {
		x.fail("%s: can encode as null, but its schema has no single type to widen (AD44)", where)
		return
	}
	s["type"] = []any{typ, "null"}
}

// project keeps only the structural keywords of a committed schema node.
func project(v any) any {
	switch n := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range n {
			if !structuralKeys[k] {
				continue
			}
			if k == "properties" {
				props := map[string]any{}
				pv0, _ := val.(map[string]any)
				for pk, pv := range pv0 {
					props[pk] = project(pv)
				}
				out[k] = props
				continue
			}
			out[k] = project(val)
		}
		return out
	case []any:
		out := make([]any, len(n))
		for i, e := range n {
			out[i] = project(e)
		}
		return out
	default:
		return v
	}
}

func canon(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("<unmarshalable: %v>", err)
	}
	return string(b)
}

func rootTypes() []reflect.Type {
	roots := []reflect.Type{reflect.TypeFor[event.Event]()}
	for _, r := range protocolRoots {
		roots = append(roots, reflect.TypeOf(r))
	}
	for _, r := range relayRoots {
		roots = append(roots, reflect.TypeOf(r))
	}
	return roots
}

// TestWireSchemaMatchesGoTypes is rows S1, S1s, S1b, S1n and W8: the committed schema's
// structural keywords equal what reflection extracts from event.Event and every
// protocol root, and every event type has a variant. Its failures carry no
// row tag because it serves several rows, and go-shared's plant.py would
// count a failure tagged with one row against a plant for another.
func TestWireSchemaMatchesGoTypes(t *testing.T) {
	doc := loadSchema(t)
	if got := doc["$schema"]; got != schemaDialect {
		t.Errorf("$schema is %v, want %s", got, schemaDialect)
	}
	id, _ := doc["$id"].(string)
	if !regexp.MustCompile(`^` + regexp.QuoteMeta(schemaIDBase) + `[1-9][0-9]*$`).MatchString(id) {
		t.Errorf("$id %q does not end in an integer revision after %s", id, schemaIDBase)
	}

	defs := defsOf(t, doc)
	x := extract(rootTypes()...)
	for _, e := range x.errs {
		t.Errorf("%s", e)
	}
	for _, name := range slices.Sorted(maps.Keys(x.defs)) {
		want := x.defs[name]
		got, ok := defs[name].(map[string]any)
		if !ok {
			t.Errorf("$defs.%s is missing (extracted from Go)", name)
			continue
		}
		compareDef(t, name, got, want)
	}
	for name := range defs {
		if name == unionDef || strings.HasPrefix(name, variantPrefix) || strings.HasPrefix(name, requestPrefix) ||
			strings.HasPrefix(name, importedPrefix) {
			continue
		}
		if _, ok := x.defs[name]; !ok {
			t.Errorf("$defs.%s describes no Go type that a root reaches", name)
		}
	}
	checkLegacy(t, defs)
	checkRealNullFrame(t, defs)

	vs := variants(t, defs)
	declared := map[string]bool{}
	for _, typ := range event.Types() {
		declared[string(typ)] = true
		if _, ok := vs[string(typ)]; !ok {
			t.Errorf("event type %q has no variant in $defs.%s.oneOf", typ, unionDef)
		}
	}
	for typ := range vs {
		if !declared[typ] {
			t.Errorf("variant %q is not in event.Types()", typ)
		}
	}
}

func compareDef(t *testing.T, name string, got, want map[string]any) {
	t.Helper()
	pg, _ := project(got).(map[string]any)
	gotProps, _ := pg["properties"].(map[string]any)
	wantProps, _ := want["properties"].(map[string]any)
	for key, w := range wantProps {
		g, ok := gotProps[key]
		if !ok {
			t.Errorf("$defs.%s.properties.%s is missing", name, key)
			continue
		}
		if canon(g) != canon(w) {
			t.Errorf("$defs.%s.properties.%s is %s, Go says %s", name, key, canon(g), canon(w))
		}
	}
	for key := range gotProps {
		if _, ok := wantProps[key]; !ok {
			t.Errorf("$defs.%s.properties.%s has no Go field", name, key)
		}
	}
	delete(pg, "properties")
	w := map[string]any{"type": want["type"], "additionalProperties": want["additionalProperties"], orderKey: want[orderKey]}
	if canon(pg) != canon(w) {
		t.Errorf("$defs.%s is %s outside its properties, want %s", name, canon(pg), canon(w))
	}
}

// checkRealNullFrame is row S1n's real-frame case: the daemon sends a zero
// DevicesListResultPayload when it has no device store (internal/ws/server.go,
// handleDevicesList), which encodes devices as null, and the schema must allow it.
func checkRealNullFrame(t *testing.T, defs map[string]any) {
	t.Helper()
	b, err := json.Marshal(protocol.DevicesListResultPayload{})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"devices":null}` {
		t.Errorf("a zero DevicesListResultPayload encodes as %s, want {\"devices\":null}", b)
	}
	def, _ := defs["protocol.DevicesListResultPayload"].(map[string]any)
	props, _ := def["properties"].(map[string]any)
	devices, _ := props["devices"].(map[string]any)
	types, _ := devices["type"].([]any)
	if !slices.Contains(types, any("null")) {
		t.Errorf("$defs.protocol.DevicesListResultPayload.properties.devices has type %s; the frame %s needs null", canon(devices["type"]), b)
	}
}

// checkLegacy is row S1s's x-mcr-legacy case: a "legacy" type carries it on
// at least one property, and nothing else carries it anywhere.
func checkLegacy(t *testing.T, defs map[string]any) {
	t.Helper()
	for name, d := range defs {
		dm, _ := d.(map[string]any)
		props, _ := dm["properties"].(map[string]any)
		marked := 0
		for key, p := range props {
			pm, _ := p.(map[string]any)
			if _, ok := pm["x-mcr-legacy"]; !ok {
				continue
			}
			marked++
			if customJSON[name] != "legacy" {
				t.Errorf("$defs.%s.properties.%s carries x-mcr-legacy, but %s accepts no second shape", name, key, name)
			}
		}
		if customJSON[name] == "legacy" && marked == 0 {
			t.Errorf("$defs.%s accepts a legacy shape (customJSON) but no property carries x-mcr-legacy", name)
		}
	}
}

// TestWireSchemaCoversEveryPayload is row S1p: a go/ast scan of internal/protocol
// finds every exported struct named …Payload; each is a reflected root, and
// each root has a def.
func TestWireSchemaCoversEveryPayload(t *testing.T) {
	scanned := scanPayloads(t, filepath.Join(repoRoot, "internal", "protocol"))
	listed := map[string]bool{}
	for _, r := range protocolRoots {
		listed[reflect.TypeOf(r).Name()] = true
	}
	for _, name := range scanned {
		if !listed[name] {
			t.Errorf("[S1p] protocol.%s is a payload struct missing from protocolRoots", name)
		}
	}
	for name := range listed {
		if name != "Envelope" && !slices.Contains(scanned, name) {
			t.Errorf("[S1p] protocolRoots lists protocol.%s, which the scan does not find", name)
		}
	}
	defs := defsOf(t, loadSchema(t))
	for _, r := range protocolRoots {
		if _, ok := defs[defName(reflect.TypeOf(r))]; !ok {
			t.Errorf("[S1p] $defs.%s is missing", defName(reflect.TypeOf(r)))
		}
	}
}

// scanPayloads returns the exported struct types named …Payload declared in
// dir's non-test Go files. An alias (type A = B) is not a struct declaration.
func scanPayloads(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("[S1p] %v", err)
	}
	fset := token.NewFileSet()
	var names []string
	for _, e := range entries {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("[S1p] %v", err)
		}
		ast.Inspect(f, func(node ast.Node) bool {
			ts, ok := node.(*ast.TypeSpec)
			if !ok || ts.Assign.IsValid() || !ts.Name.IsExported() || !strings.HasSuffix(ts.Name.Name, "Payload") {
				return true
			}
			if _, isStruct := ts.Type.(*ast.StructType); isStruct {
				names = append(names, ts.Name.Name)
			}
			return true
		})
	}
	if len(names) < 20 {
		t.Fatalf("[S1p] the scan found %d payload structs: it is not reading internal/protocol", len(names))
	}
	sort.Strings(names)
	return names
}

// TestWireSchemaVariantsAreClosed is row S1v: each variant is closed (its
// required list is S6r's, from the corpus, AD55), names its type as a const, and holds only
// event.Event's properties, each either a $ref to that property or an inline
// schema of the same JSON type (MADR AD37).
func TestWireSchemaVariantsAreClosed(t *testing.T) {
	defs := defsOf(t, loadSchema(t))
	ev, ok := defs[defName(reflect.TypeFor[event.Event]())].(map[string]any)
	if !ok {
		t.Fatalf("[S1v] $defs.event.Event is missing")
	}
	evProps, _ := ev["properties"].(map[string]any)
	for typ, v := range variants(t, defs) {
		where := variantPrefix + typ
		if v["type"] != "object" {
			t.Errorf("[S1v] $defs.%s.type is %v, want object", where, v["type"])
		}
		if v["additionalProperties"] != false {
			t.Errorf("[S1v] $defs.%s is not closed (additionalProperties must be false)", where)
		}
		props, _ := v["properties"].(map[string]any)
		if c := props["type"]; canon(c) != canon(map[string]any{"const": typ}) {
			t.Errorf("[S1v] $defs.%s.properties.type is %s, want {\"const\":%q}", where, canon(c), typ)
		}
		for key, p := range props {
			if key == "type" {
				continue
			}
			base, ok := evProps[key].(map[string]any)
			if !ok {
				t.Errorf("[S1v] $defs.%s.properties.%s is not a property of event.Event", where, key)
				continue
			}
			pm, _ := p.(map[string]any)
			if ref, isRef := pm["$ref"]; isRef {
				if want := "#/$defs/event.Event/properties/" + key; ref != want {
					t.Errorf("[S1v] $defs.%s.properties.%s refers to %v, want %s", where, key, ref, want)
				}
				continue
			}
			if g, w := canon(project(pm)), canon(project(base)); g != w {
				t.Errorf("[S1v] $defs.%s.properties.%s is %s outside its enum, event.Event says %s", where, key, g, w)
			}
		}
	}
}

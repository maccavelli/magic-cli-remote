package ws

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// TestRequestTypesMapped is row RV1 (0251-MADR, AD81 and AD85): every type
// handleMessage's `switch env.Type` and codexPhoneOperations handle is mapped
// by x-mcr-request to a payload def, and the map names no other type.
func TestRequestTypesMapped(t *testing.T) {
	wireName := map[string]string{}
	for _, kv := range protocolTypeConstants(t) {
		wireName[kv[0]] = kv[1]
	}
	var handled []string
	consts := append(dispatchSwitchConstants(t, readSource(t, "server.go")),
		codexOperationConstants(t, readSource(t, "codex_handlers.go"))...)
	for _, name := range consts {
		v, ok := wireName[name]
		if !ok {
			t.Fatalf("protocol.%s has no string value; the constant scan is broken", name)
		}
		handled = append(handled, v)
	}
	slices.Sort(handled)
	handled = slices.Compact(handled)
	if len(handled) < 40 {
		t.Fatalf("only %d handled types found; the dispatch scan is broken", len(handled))
	}
	mapped := wire.RequestTypes()
	for _, typ := range handled {
		if _, ok := wire.RequestDef(typ); !ok {
			t.Errorf("[RV1] the dispatch handles %q, but no def's x-mcr-request names it", typ)
		}
	}
	for _, typ := range mapped {
		if !slices.Contains(handled, typ) {
			t.Errorf("[RV1] x-mcr-request names %q, which the dispatch does not handle", typ)
		}
	}
}

// dispatchSwitchConstants returns every protocol.Type… label of
// handleMessage's `switch env.Type`, whatever its arm does.
func dispatchSwitchConstants(t *testing.T, body string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "server.go", body, 0)
	if err != nil {
		t.Fatalf("parse server.go: %v", err)
	}
	var out []string
	switches := 0
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Name.Name != "handleMessage" {
			continue
		}
		ast.Inspect(fd, func(n ast.Node) bool {
			st, ok := n.(*ast.SwitchStmt)
			if !ok {
				return true
			}
			sel, ok := st.Tag.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Type" {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "env" {
				return true
			}
			switches++
			for _, stmt := range st.Body.List {
				if clause, ok := stmt.(*ast.CaseClause); ok {
					out = append(out, protocolTypeNames(clause.List)...)
				}
			}
			return true
		})
	}
	if switches != 1 {
		t.Fatalf("found %d `switch env.Type` in handleMessage, want 1; the scan is broken", switches)
	}
	return out
}

// codexOperationConstants returns every key of codexPhoneOperations.
func codexOperationConstants(t *testing.T, body string) []string {
	t.Helper()
	i := strings.Index(body, "var codexPhoneOperations = map[string]codexPhoneOperation{")
	if i < 0 {
		t.Fatal("codexPhoneOperations not found; the source scan is broken")
	}
	j := strings.Index(body[i:], "\n}\n")
	if j < 0 {
		t.Fatal("codexPhoneOperations not delimited")
	}
	var out []string
	for _, m := range regexp.MustCompile(`(?m)^\tprotocol\.(Type\w+): \{`).FindAllStringSubmatch(body[i:i+j], -1) {
		out = append(out, m[1])
	}
	if len(out) == 0 {
		t.Fatal("no codex operations found; the source scan is broken")
	}
	return out
}

// envelopeSend is one protocol.NewEnvelope call in this package: the envelope
// type, and the payload's def name when its Go type is a named type.
type envelopeSend struct {
	pos, typ, def string
}

// TestResponseTypesMapped is row RS1 (0251-MADR, AD86): every envelope type
// this package sends with a schema def as its payload is mapped by
// x-mcr-response to that def, and the map names no other pair. The package is
// type-checked, so a payload held in a variable is seen by its static type.
func TestResponseTypesMapped(t *testing.T) {
	sends := envelopeSends(t)
	defs := schemaDefNames(t)
	seen := map[string]bool{}
	for _, s := range sends {
		if s.def == "" || !defs[s.def] {
			continue
		}
		seen[s.typ+" "+s.def] = true
		got, ok := wire.ResponseDef(s.typ)
		switch {
		case !ok:
			t.Errorf("[RS1] %s sends %q with %s, but no def's x-mcr-response names it", s.pos, s.typ, s.def)
		case got != s.def:
			t.Errorf("[RS1] %s sends %q with %s, but x-mcr-response maps it to %s", s.pos, s.typ, s.def, got)
		}
	}
	for _, typ := range wire.ResponseTypes() {
		def, _ := wire.ResponseDef(typ)
		if !seen[typ+" "+def] {
			t.Errorf("[RS1] x-mcr-response maps %q to %s, but this package never sends that pair", typ, def)
		}
	}
}

// envelopeSends type-checks this package's non-test files and returns every
// protocol.NewEnvelope call. An envelope type that is not a constant is a
// failure naming its position: the scan could not see what it sends.
func envelopeSends(t *testing.T) []envelopeSend {
	t.Helper()
	files, imp := packageSources(t)
	fset := token.NewFileSet()
	var parsed []*ast.File
	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		parsed = append(parsed, af)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: imp}
	if _, err := conf.Check("github.com/maccavelli/magic-cli-remote/internal/ws", fset, parsed, info); err != nil {
		t.Fatalf("type-check internal/ws: %v", err)
	}
	var out []envelopeSend
	for _, f := range parsed {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 3 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			fn, ok := info.Uses[sel.Sel].(*types.Func)
			if !ok || fn.Name() != "NewEnvelope" || fn.Pkg() == nil || path.Base(fn.Pkg().Path()) != "protocol" {
				return true
			}
			pos := fset.Position(call.Pos())
			where := fmt.Sprintf("%s:%d", filepath.Base(pos.Filename), pos.Line)
			tv := info.Types[call.Args[0]]
			if tv.Value == nil || tv.Value.Kind() != constant.String {
				t.Errorf("[RS1] %s: the envelope type is not a constant; the scan cannot see what it sends", where)
				return true
			}
			out = append(out, envelopeSend{pos: where, typ: constant.StringVal(tv.Value), def: namedDef(info.Types[call.Args[2]].Type)})
			return true
		})
	}
	if len(out) < 40 {
		t.Fatalf("only %d NewEnvelope calls found; the scan is broken", len(out))
	}
	return out
}

// namedDef names a payload's Go type as the schema does ("protocol.AuthOKPayload"),
// or "" when it is not a named type.
func namedDef(typ types.Type) string {
	if p, ok := typ.(*types.Pointer); ok {
		typ = p.Elem()
	}
	n, ok := typ.(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return ""
	}
	return path.Base(n.Obj().Pkg().Path()) + "." + n.Obj().Name()
}

// packageSources lists this package's non-test Go files for the host's build
// and returns an importer over the export data `go list -export` builds.
func packageSources(t *testing.T) ([]string, types.Importer) {
	t.Helper()
	cmd := exec.Command("go", "list", "-export", "-deps", "-json", ".")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -export: %v\n%s", err, stderr.String())
	}
	type pkg struct {
		ImportPath, Dir, Export string
		GoFiles                 []string
	}
	exports := map[string]string{}
	var self pkg
	dec := json.NewDecoder(bytes.NewReader(b))
	for {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("go list -export output: %v", err)
		}
		exports[p.ImportPath] = p.Export
		if strings.HasSuffix(p.ImportPath, "/internal/ws") {
			self = p
		}
	}
	if len(self.GoFiles) == 0 {
		t.Fatal("go list found no files for internal/ws")
	}
	files := make([]string, 0, len(self.GoFiles))
	for _, f := range self.GoFiles {
		files = append(files, filepath.Join(self.Dir, f))
	}
	lookup := func(importPath string) (io.ReadCloser, error) {
		file := exports[importPath]
		if file == "" {
			return nil, fmt.Errorf("no export data for %s", importPath)
		}
		return os.Open(file)
	}
	return files, importer.ForCompiler(token.NewFileSet(), "gc", lookup)
}

// schemaDefNames returns the names of the schema's $defs entries.
func schemaDefNames(t *testing.T) map[string]bool {
	t.Helper()
	var doc struct {
		Defs map[string]json.RawMessage `json:"$defs"`
	}
	if err := json.Unmarshal([]byte(readSource(t, "../../schema/mcremote-wire.schema.json")), &doc); err != nil {
		t.Fatalf("parse the schema: %v", err)
	}
	out := map[string]bool{}
	for name := range doc.Defs {
		out[name] = true
	}
	return out
}

package wire_test

import (
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// debugBuildIn parses file and returns its build constraint and the value
// it gives debugBuild.
func debugBuildIn(t *testing.T, file string) (constraint.Expr, string) {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	var expr constraint.Expr
	for _, g := range f.Comments {
		for _, c := range g.List {
			if constraint.IsGoBuild(c.Text) {
				if expr, err = constraint.Parse(c.Text); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	value := ""
	ast.Inspect(f, func(n ast.Node) bool {
		if vs, ok := n.(*ast.ValueSpec); ok && len(vs.Names) == 1 && vs.Names[0].Name == "debugBuild" {
			if id, ok := vs.Values[0].(*ast.Ident); ok {
				value = id.Name
			}
		}
		return true
	})
	if expr == nil || value == "" {
		t.Fatalf("[V3] %s has no //go:build line or no debugBuild constant", file)
	}
	return expr, value
}

// TestOutboundValidationOffInRelease is row V3 (AD6): outbound events are
// validated in a debug build (tag debugpprof) and a test binary, and never in
// a release build, which has no debugpprof tag.
func TestOutboundValidationOffInRelease(t *testing.T) {
	for _, tc := range []struct {
		file string
		tags map[string]bool
		want string
	}{
		{"debug_off.go", map[string]bool{}, "false"},
		{"debug_on.go", map[string]bool{"debugpprof": true}, "true"},
	} {
		expr, value := debugBuildIn(t, tc.file)
		if !expr.Eval(func(tag string) bool { return tc.tags[tag] }) {
			t.Errorf("[V3] %s is not built with tags %v", tc.file, tc.tags)
		}
		other := map[string]bool{"debugpprof": !tc.tags["debugpprof"]}
		if expr.Eval(func(tag string) bool { return other[tag] }) {
			t.Errorf("[V3] %s is also built with tags %v: both files would define debugBuild", tc.file, other)
		}
		if value != tc.want {
			t.Errorf("[V3] %s sets debugBuild = %s, want %s", tc.file, value, tc.want)
		}
		if !strings.Contains(expr.String(), "debugpprof") {
			t.Errorf("[V3] %s's constraint %q does not name debugpprof", tc.file, expr)
		}
	}
	if !wire.OutboundEnabled() {
		t.Error("[V2a] outbound validation is off in a test binary")
	}
}

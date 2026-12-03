package wire_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/maccavelli/magic-cli-remote/internal/event"
)

const semanticsGenFile = "internal/event/semantics_gen.go"

var spaces = regexp.MustCompile(`\s+`)

// entryComments parses semantics_gen.go and returns, for each key of the
// semantics map, the text of the comment group that ends on the line above
// that key, whitespace collapsed.
func entryComments(t *testing.T) map[string]string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join(repoRoot, semanticsGenFile), nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("[G1c] %v", err)
	}
	byEndLine := map[int]*ast.CommentGroup{}
	for _, cg := range f.Comments {
		byEndLine[fset.Position(cg.End()).Line] = cg
	}
	out := map[string]string{}
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) != 1 || vs.Names[0].Name != "semantics" || len(vs.Values) != 1 {
			return true
		}
		lit, ok := vs.Values[0].(*ast.CompositeLit)
		if !ok {
			return false
		}
		for _, el := range lit.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, ok := kv.Key.(*ast.BasicLit)
			if !ok || key.Kind != token.STRING {
				continue
			}
			name, err := strconv.Unquote(key.Value)
			if err != nil {
				continue
			}
			text := ""
			if cg := byEndLine[fset.Position(kv.Pos()).Line-1]; cg != nil {
				text = spaces.ReplaceAllString(strings.TrimSpace(cg.Text()), " ")
			}
			out[name] = text
		}
		return false
	})
	if len(out) < 20 {
		t.Fatalf("[G1c] found %d entries in %s's semantics map: the parse is broken", len(out), semanticsGenFile)
	}
	return out
}

// TestSemanticsCommentsFromSchema is row G1c: each event type's entry in the
// generated semantics table carries, as its own comment, that type's variant
// description (MADR AD49), so the reason for a type's delivery and class
// travels with it. Matching per entry, not anywhere in the file, matters: the
// six codex variants share descriptions.
func TestSemanticsCommentsFromSchema(t *testing.T) {
	entries := entryComments(t)
	vs := variants(t, defsOf(t, loadSchema(t)))
	for _, typ := range event.Types() {
		desc, _ := vs[string(typ)]["description"].(string)
		want := spaces.ReplaceAllString(strings.TrimSpace(desc), " ")
		if want == "" {
			t.Errorf("[G1c] $defs.%s%s has no description", variantPrefix, typ)
			continue
		}
		got, ok := entries[string(typ)]
		if !ok {
			t.Errorf("[G1c] %s has no entry in %s", typ, semanticsGenFile)
			continue
		}
		if got != want {
			t.Errorf("[G1c] %s's entry comment is %q, its description is %q", typ, got, want)
		}
	}
}

type workflow struct {
	Jobs map[string]struct {
		Defaults struct {
			Run struct {
				WorkingDirectory string `yaml:"working-directory"`
			} `yaml:"run"`
		} `yaml:"defaults"`
		Steps []struct {
			Name             string `yaml:"name"`
			Uses             string `yaml:"uses"`
			Run              string `yaml:"run"`
			WorkingDirectory string `yaml:"working-directory"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// TestWorkflowRunsWiregenCheck is rows G6w and G6d: ci.yml, parsed rather
// than searched, runs `make wiregen-check-go` in the go job after Go is set up,
// and `make wiregen-check-dart` in the flutter job after Flutter is set up
// (P4), each from the repository root and in no other job. The flutter job's
// default directory is apps/mobile, so its step sets `working-directory: '.'`.
// A commented-out step or one in the wrong job fails (MADR AD31, Amendment F).
func TestWorkflowRunsWiregenCheck(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("[G6w] %v", err)
	}
	var wf workflow
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatalf("[G6w] ci.yml: %v", err)
	}
	for _, c := range []struct {
		row, run, job, setup string
	}{
		{"G6w", "make wiregen-check-go", "go", "actions/setup-go@"},
		{"G6d", "make wiregen-check-dart", "flutter", "subosito/flutter-action@"},
	} {
		found := 0
		for name, job := range wf.Jobs {
			setUp := false
			for _, step := range job.Steps {
				if strings.HasPrefix(step.Uses, c.setup) {
					setUp = true
				}
				if strings.TrimSpace(step.Run) != c.run {
					continue
				}
				found++
				if name != c.job {
					t.Errorf("[%s] job %q runs %q; only the %s job may", c.row, name, c.run, c.job)
				}
				dir := step.WorkingDirectory
				if dir == "" {
					dir = job.Defaults.Run.WorkingDirectory
				}
				if dir != "" && dir != "." {
					t.Errorf("[%s,G6w] job %q runs %q from %q, not the repository root", c.row, name, c.run, dir)
				}
				if !setUp {
					t.Errorf("[%s] job %q runs %q before %s", c.row, name, c.run, c.setup)
				}
			}
		}
		if found != 1 {
			t.Errorf("[%s] ci.yml runs %q in %d steps, want exactly 1 (in the %s job)", c.row, c.run, found, c.job)
		}
	}
}

// TestPubspecHasNoCodegenDependency is row W9 (AD25): the generated Dart is
// plain code, so apps/mobile/pubspec.yaml names no code-generation package.
func TestPubspecHasNoCodegenDependency(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot, "apps", "mobile", "pubspec.yaml"))
	if err != nil {
		t.Fatalf("[W9] %v", err)
	}
	var spec struct {
		Dependencies    map[string]any `yaml:"dependencies"`
		DevDependencies map[string]any `yaml:"dev_dependencies"`
	}
	if err := yaml.Unmarshal(b, &spec); err != nil {
		t.Fatalf("[W9] pubspec.yaml: %v", err)
	}
	for _, deps := range []map[string]any{spec.Dependencies, spec.DevDependencies} {
		for name := range deps {
			if name == "build_runner" || strings.HasSuffix(name, "_serializable") || strings.HasSuffix(name, "_generator") ||
				name == "freezed" {
				t.Errorf("[W9] pubspec.yaml depends on %s; the wire's Dart is plain generated code (AD25)", name)
			}
		}
	}
}

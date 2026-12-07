package wire_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/relay"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// relayRoots is every join-plane struct of internal/relay, reflected (0251
// P8a, row RL1). TestWireSchemaCoversRelayFrames checks it against a go/ast
// scan of that package, so a struct added there and not here fails.
var relayRoots = []any{
	relay.Envelope{},
	relay.ErrorPayload{},
	relay.JoinPayload{},
	relay.RegisterPayload{},
	relay.SessionPayload{},
	relay.TunnelPayload{},
}

// TestSchemaRevisionAndHash is row NR1: SchemaRev is the $id's integer and
// SchemaSHA256 the SHA-256 of the schema file with its line endings read as LF
// (0251-MADR AD98, AD117). Written from the file, not from the generator.
func TestSchemaRevisionAndHash(t *testing.T) {
	raw := readRepoFile(t, schemaFile)
	sum := sha256.Sum256(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")))
	if got, want := wire.SchemaSHA256, hex.EncodeToString(sum[:]); got != want {
		t.Errorf("[NR1] SchemaSHA256 is %q, the LF-normalised schema file hashes to %q; run make wiregen", got, want)
	}
	id, _ := loadSchema(t)["$id"].(string)
	rev, err := strconv.Atoi(strings.TrimPrefix(id, schemaIDBase))
	if err != nil {
		t.Fatalf("[NR1] $id %q does not end in an integer revision: %v", id, err)
	}
	if wire.SchemaRev != rev {
		t.Errorf("[NR1] SchemaRev is %d, the $id's revision is %d; run make wiregen", wire.SchemaRev, rev)
	}
}

// TestWireSchemaCoversRelayFrames is row RL1: a go/ast scan of internal/relay
// finds its Envelope and every …Payload struct, and each is a reflected root
// with a def; the join plane's `type` enum is closed and equals the package's
// Type… constants.
func TestWireSchemaCoversRelayFrames(t *testing.T) {
	dir := filepath.Join(repoRoot, "internal", "relay")
	structs, consts := scanRelay(t, dir)
	listed := map[string]bool{}
	for _, r := range relayRoots {
		listed[reflect.TypeOf(r).Name()] = true
	}
	defs := defsOf(t, loadSchema(t))
	for _, name := range structs {
		if !listed[name] {
			t.Errorf("[RL1] relay.%s is a join-plane struct missing from relayRoots", name)
		}
	}
	for name := range listed {
		if !slices.Contains(structs, name) {
			t.Errorf("[RL1] relayRoots lists relay.%s, which the scan does not find", name)
		}
		if _, ok := defs["relay."+name]; !ok {
			t.Errorf("[RL1] $defs.relay.%s is missing", name)
		}
	}
	env, _ := defs["relay.Envelope"].(map[string]any)
	props, _ := env["properties"].(map[string]any)
	typ, _ := props["type"].(map[string]any)
	enum, _ := typ["enum"].([]any)
	var have []string
	for _, e := range enum {
		s, _ := e.(string)
		have = append(have, s)
	}
	slices.Sort(have)
	if open, _ := typ["x-mcr-open"].(bool); open {
		t.Errorf("[RL1] $defs.relay.Envelope.properties.type is open; the join plane's type enum is closed")
	}
	if !slices.Equal(have, consts) {
		t.Errorf("[RL1] $defs.relay.Envelope.properties.type.enum is %v, the Type… constants are %v", have, consts)
	}
}

// scanRelay returns the exported struct names in dir's non-test Go files that
// are Envelope or end in Payload, and the sorted values of its Type… string
// constants.
func scanRelay(t *testing.T, dir string) (structs, consts []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("[RL1] %v", err)
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("[RL1] %v", err)
		}
		ast.Inspect(f, func(node ast.Node) bool {
			switch d := node.(type) {
			case *ast.TypeSpec:
				_, isStruct := d.Type.(*ast.StructType)
				if isStruct && !d.Assign.IsValid() && d.Name.IsExported() &&
					(d.Name.Name == "Envelope" || strings.HasSuffix(d.Name.Name, "Payload")) {
					structs = append(structs, d.Name.Name)
				}
			case *ast.ValueSpec:
				for i, name := range d.Names {
					if !strings.HasPrefix(name.Name, "Type") || i >= len(d.Values) {
						continue
					}
					if lit, ok := d.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if s, err := strconv.Unquote(lit.Value); err == nil {
							consts = append(consts, s)
						}
					}
				}
			}
			return true
		})
	}
	if len(structs) < 4 || len(consts) < 8 {
		t.Fatalf("[RL1] the scan found %d structs and %d constants: it is not reading internal/relay", len(structs), len(consts))
	}
	slices.Sort(structs)
	slices.Sort(consts)
	return structs, consts
}

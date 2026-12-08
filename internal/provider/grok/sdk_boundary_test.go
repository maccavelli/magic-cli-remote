package grok

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// sdkModule is go-llmprovider-sdk, which only this package may import, for
// grok's static floor (MADR 0235 D4, D5).
const sdkModule = "github.com/maccavelli/go-llmprovider-sdk"

// contractModule is the auth contract, a nested module of the SDK that the
// packages of contractPackages may import (MADR 0246 D1).
const contractModule = sdkModule + "/authcontract"

// contractPackages are the packages, relative to the module root, that may
// import contractModule (MADR 0246 D1): the envelope, the sign-in handle's
// types, the owned lifecycle, the server, the shared ACP adapter and the
// agent packages' mappers. Any other package, internal/session among them,
// may not.
var contractPackages = map[string]bool{
	"internal/protocol":           true,
	"internal/provider":           true,
	"internal/providerauth":       true,
	"internal/ws":                 true,
	"internal/provider/acpagent":  true,
	"internal/provider/codex":     true,
	"internal/provider/grok":      true,
	"internal/provider/kilo":      true,
	"internal/provider/httpagent": true,
	"internal/provider/opencode":  true,
	"internal/provider/gobble":    true,
}

// contractNames are the names grok's production code may use from the
// contract: its types and the constants its mapper reads (MADR 0246 D1).
var contractNames = map[string]bool{
	"Method": true, "Step": true, "Answer": true, "Failure": true, "ErrorKind": true, "Kind": true,
	"Completion": true, "Paste": true, "Yields": true, "ClientIdentity": true, "Feature": true,
	"Consent": true, "Link": true, "LinkRel": true, "Field": true, "FieldType": true, "StepKind": true,
	"SessionKind": true, "SchemaVersion": true,
	"KindAPIKey": true, "KindTokenPaste": true, "KindDeviceCode": true, "KindBrowser": true,
	"KindOAuth": true, "KindVendorImport": true, "KindHostOnly": true,
	"CompletionValue": true, "CompletionDevice": true, "CompletionBrowserPaste": true,
	"CompletionBrowserLoopback": true, "CompletionAtStart": true, "CompletionLocalFile": true,
	"CompletionHostCommand": true,
	"StepOpenURL":           true, "StepShowCode": true, "StepPaste": true, "StepConfirm": true, "StepForm": true,
	"StepWaiting": true, "StepDone": true, "StepFailed": true,
	"FailureCanceled": true, "FailureTimeout": true, "FailureDenied": true, "FailureExpired": true,
	"FailureAuth": true, "FailureQuota": true, "FailureRateLimited": true, "FailureNotPermitted": true,
	"FailureWorkspace": true, "FailureContextOverflow": true, "FailureEmptyAnswer": true,
	"FailureIncomplete": true, "FailureInvalidRequest": true, "FailureInvalidProvider": true,
	"FailureOffline": true, "FailureUnavailable": true, "FailureUnsupported": true, "FailureOther": true,
	"ClientNone": true, "ClientVendorBorrowed": true, "ClientAppRegistered": true, "ClientUnknown": true,
	"PasteNone": true, "PasteURLOrCode": true, "PasteURLOnly": true, "PasteCode": true,
}

// sdkAllowed is every SDK import this package may make, with the only names
// its production code may use from each: the floor needs the grok id, its
// static list, its rank order and its display names, and nothing that
// fetches, lists or caches (MADR 0235 D4, as amended 2026-11-06).
var sdkAllowed = map[string]map[string]bool{
	sdkModule + "/llmprovider":         {"ProviderGrok": true},
	sdkModule + "/llmprovider/catalog": {"Static": true, "SortByRank": true, "LabelName": true},
	contractModule:                     contractNames,
}

// TestSDKIsImportedOnlyByGrok walks every Go file of the module. A file
// outside this package that imports the SDK fails, except that contractModule
// is allowed in contractPackages (MADR 0246 D1); so does an import here of
// any other SDK package, or a production use of any other SDK name. Test
// files here may use more of the SDK, to check the floor against it.
func TestSDKIsImportedOnlyByGrok(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	here, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	files := 0
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "testdata", "vendor", "node_modules", "apps", "bin", "build":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		files++
		rel, _ := filepath.Rel(root, p)
		inGrok := filepath.Dir(p) == here
		pkg := filepath.ToSlash(filepath.Dir(rel))
		mode := parser.ImportsOnly
		production := inGrok && !strings.HasSuffix(p, "_test.go")
		if production {
			mode = parser.SkipObjectResolution
		}
		f, err := parser.ParseFile(fset, p, nil, mode)
		if err != nil {
			return err
		}
		names := map[string]string{}
		for _, imp := range f.Imports {
			ip, _ := strconv.Unquote(imp.Path.Value)
			if !strings.HasPrefix(ip, sdkModule) {
				continue
			}
			switch _, allowed := sdkAllowed[ip]; {
			case ip == contractModule:
				if !contractPackages[pkg] {
					t.Errorf("%s imports %s; only the packages of MADR 0246 D1 may", rel, ip)
				}
				if inGrok {
					names[path.Base(ip)] = ip
				}
			case !inGrok:
				t.Errorf("%s imports %s; only internal/provider/grok may (MADR 0235 D4)", rel, ip)
			case !allowed:
				t.Errorf("%s imports %s; grok may import only llmprovider and llmprovider/catalog", rel, ip)
			default:
				name := path.Base(ip)
				if imp.Name != nil {
					name = imp.Name.Name
				}
				names[name] = ip
			}
		}
		if !production || len(names) == 0 {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if ip, ok := names[id.Name]; ok && !sdkAllowed[ip][sel.Sel.Name] {
				t.Errorf("%s uses %s.%s; grok may use only catalog.Static, catalog.SortByRank, "+
					"catalog.LabelName, llmprovider.ProviderGrok (MADR 0235 D4) and the authcontract names "+
					"of contractNames (MADR 0246 D1)", rel, id.Name, sel.Sel.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Fatalf("scanned only %d Go files; the walk is not seeing the module", files)
	}
}

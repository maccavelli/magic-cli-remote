package protocol

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/go-llmprovider-sdk/authcontract"
)

// contractTypes maps each imported def of the wire schema to the authcontract
// Go type that is its Go side (0246-MADR S90: no generated mirror, so the
// contract's type is the only one).
var contractTypes = map[string]reflect.Type{
	"Answer":         reflect.TypeFor[authcontract.Answer](),
	"ClientIdentity": reflect.TypeFor[authcontract.ClientIdentity](),
	"Completion":     reflect.TypeFor[authcontract.Completion](),
	"Consent":        reflect.TypeFor[authcontract.Consent](),
	"ErrorKind":      reflect.TypeFor[authcontract.ErrorKind](),
	"Failure":        reflect.TypeFor[authcontract.Failure](),
	"Feature":        reflect.TypeFor[authcontract.Feature](),
	"Field":          reflect.TypeFor[authcontract.Field](),
	"FieldType":      reflect.TypeFor[authcontract.FieldType](),
	"Kind":           reflect.TypeFor[authcontract.Kind](),
	"Link":           reflect.TypeFor[authcontract.Link](),
	"LinkRel":        reflect.TypeFor[authcontract.LinkRel](),
	"Method":         reflect.TypeFor[authcontract.Method](),
	"Paste":          reflect.TypeFor[authcontract.Paste](),
	"SessionKind":    reflect.TypeFor[authcontract.SessionKind](),
	"Step":           reflect.TypeFor[authcontract.Step](),
	"StepKind":       reflect.TypeFor[authcontract.StepKind](),
	"Yields":         reflect.TypeFor[authcontract.Yields](),
}

// TestImportedDefsMapToAuthcontractTypes is row S90's Go half: the set of
// imported defs equals contractTypes' keys; an enum def is a string type of
// the contract; an object def's JSON members are its Go type's, the required
// ones exactly those with no omitempty or omitzero, and x-nullable exactly
// the pointer fields. So the schema and the contract's Go types cannot
// drift apart unseen, and no Magic type stands in for either.
func TestImportedDefsMapToAuthcontractTypes(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "schema", "mcremote-wire.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs map[string]struct {
			Enum       []string `json:"enum"`
			Required   []string `json:"required"`
			Properties map[string]struct {
				Nullable bool `json:"x-nullable"`
			} `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	var have []string
	for name := range doc.Defs {
		if short, ok := strings.CutPrefix(name, "authcontract."); ok {
			have = append(have, short)
		}
	}
	slices.Sort(have)
	var want []string
	for name := range contractTypes {
		want = append(want, name)
	}
	slices.Sort(want)
	if !slices.Equal(have, want) {
		t.Fatalf("imported defs are %v, contractTypes names %v", have, want)
	}
	for _, name := range want {
		def, typ := doc.Defs["authcontract."+name], contractTypes[name]
		if typ.PkgPath() != "github.com/maccavelli/go-llmprovider-sdk/authcontract" || typ.Name() != name {
			t.Errorf("%s maps to %v, not authcontract.%s", name, typ, name)
		}
		if def.Enum != nil {
			if typ.Kind() != reflect.String {
				t.Errorf("%s is an enum in the schema and %v in Go", name, typ.Kind())
			}
			continue
		}
		if typ.Kind() != reflect.Struct {
			t.Errorf("%s is an object in the schema and %v in Go", name, typ.Kind())
			continue
		}
		props, required := map[string]bool{}, map[string]bool{}
		for i := range typ.NumField() {
			f := typ.Field(i)
			key, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			if key == "" || key == "-" {
				continue
			}
			props[key] = f.Type.Kind() == reflect.Pointer
			if !strings.Contains(opts, "omitempty") && !strings.Contains(opts, "omitzero") {
				required[key] = true
			}
		}
		for key, ptr := range props {
			p, ok := def.Properties[key]
			switch {
			case !ok:
				t.Errorf("%s.%s is a Go member the schema lacks", name, key)
			case p.Nullable != ptr:
				t.Errorf("%s.%s: x-nullable is %v, the Go field's pointer is %v", name, key, p.Nullable, ptr)
			}
		}
		for key := range def.Properties {
			if _, ok := props[key]; !ok {
				t.Errorf("%s.%s is a schema member Go lacks", name, key)
			}
		}
		for _, key := range def.Required {
			if !required[key] {
				t.Errorf("%s.%s is required in the schema, and optional in Go", name, key)
			}
			delete(required, key)
		}
		for key := range required {
			t.Errorf("%s.%s is required in Go, and optional in the schema", name, key)
		}
	}
}

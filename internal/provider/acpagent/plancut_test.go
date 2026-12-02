package acpagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPlanCutAtSchemaBound is row S5c (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
// replacing S5b's comparison by AD51): it reads the plan bound from the schema
// itself, not from the generated constant plans.go uses, and checks that
// capPlanContent keeps exactly the bound and cuts one byte more.
func TestPlanCutAtSchemaBound(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "schema", "mcremote-wire.schema.json"))
	if err != nil {
		t.Fatalf("[S5c] %v", err)
	}
	var doc struct {
		Defs map[string]struct {
			Properties map[string]struct {
				Bound *int `json:"x-mcr-bound"`
			} `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("[S5c] %v", err)
	}
	p := doc.Defs["variant.identified_plan"].Properties["plan_content"].Bound
	if p == nil || *p <= 0 {
		t.Fatal("[S5c] $defs.variant.identified_plan.properties.plan_content has no positive x-mcr-bound")
	}
	bound := *p

	exact := strings.Repeat("a", bound)
	if got, cut := capPlanContent(exact); got != exact || cut {
		t.Errorf("[S5c] a plan of exactly %d bytes came back as %d bytes, cut=%v; want it whole", bound, len(got), cut)
	}
	over := strings.Repeat("a", bound+1)
	if got, cut := capPlanContent(over); len(got) != bound || !cut {
		t.Errorf("[S5c] a plan of %d bytes came back as %d bytes, cut=%v; want %d bytes, cut", bound+1, len(got), cut, bound)
	}
}

package acpagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestBoundKeywordsMatchConstants is row S5b's test half
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md): the schema's
// x-mcr-bound on identified_plan's plan_content equals maxPlanContent. It lives
// here because maxPlanContent is unexported (MADR AD32).
func TestBoundKeywordsMatchConstants(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "schema", "mcremote-wire.schema.json"))
	if err != nil {
		t.Fatalf("[S5b] %v", err)
	}
	var doc struct {
		Defs map[string]struct {
			Properties map[string]struct {
				Bound *int `json:"x-mcr-bound"`
			} `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("[S5b] %v", err)
	}
	bound := doc.Defs["variant.identified_plan"].Properties["plan_content"].Bound
	if bound == nil {
		t.Fatal("[S5b] $defs.variant.identified_plan.properties.plan_content has no x-mcr-bound")
	}
	if *bound != maxPlanContent {
		t.Errorf("[S5b] the schema bounds plan_content at %d bytes, maxPlanContent is %d", *bound, maxPlanContent)
	}
}

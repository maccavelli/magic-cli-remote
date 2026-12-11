package session

import (
	"strconv"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// stampFields is the tail of a history.json written under this daemon's schema.
var stampFields = `"schema_rev":` + strconv.Itoa(wire.SchemaRev) + `,"schema_sha256":"` + wire.SchemaSHA256 + `"}`

// TestLoadHistoryRunsNoSchemaCheck is row CX2 (0251 AD109, replacing row V5):
// Store.LoadHistory reads history.json with no wire-schema check and no
// warning. A file whose events break the schema (a key the schema does not
// hold, a plan_kind outside its list, an event with no session_id) loads every
// event, on every load, and logs nothing.
func TestLoadHistoryRunsNoSchemaCheck(t *testing.T) {
	body := []byte(`{"events":[` +
		`{"type":"notice","seq":1,"text":"before","not_in_the_schema":true},` +
		`{"type":"identified_plan","session_id":"s","seq":2,"plan_id":"p3","plan_kind":"file"},` +
		`{"type":"notice","seq":3,"text":"after"}],` + stampFields)
	store, buf := storeWithLog(t, "cx2-1", body)

	for load := 1; load <= 2; load++ {
		got := store.LoadHistory("cx2-1")
		if len(got) != 3 {
			t.Fatalf("[CX2] load %d kept %d of 3 events: %+v", load, len(got), got)
		}
		if got[1].PlanKind != "file" || got[0].Text != "before" || got[2].Text != "after" {
			t.Errorf("[CX2] load %d changed the events: %+v", load, got)
		}
	}
	if out := buf.String(); strings.Contains(out, "wire schema") || strings.Contains(out, "WARN") {
		t.Errorf("[CX2] LoadHistory logged for a file that breaks the schema:\n%s", out)
	}
}

package gobble

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent/acptest"
	"github.com/maccavelli/magic-cli-remote/internal/wire/corpus"
)

// TestCorpusMatchesProducers is the capture-driven acpagent corpus case
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD53; row
// S6c). It lives here because acpagent must name no provider
// (TestNoProviderIsNamedInAcpagent). The gobble provider is acpagent with
// gobble's Spec: one prompt turn, during which the agent sends every
// session/update the 0.12.0 capture holds. Coalescing is off, so the corpus
// does not depend on timing.
func TestCorpusMatchesProducers(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON, "openai"))
	zero := time.Duration(0)
	p := New(acpagent.Config{Bin: st.bin, StreamCoalesce: &zero}, nil)
	s, a := acptest.Start(t, p, acptest.Options{AuthMethods: safeAuthMethodIDs(),
		Replies: map[string]string{"session/new": sessionNew}})

	f, err := os.Open(fixture)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var updates []json.RawMessage
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		var fr struct {
			Method string `json:"method"`
			Params struct {
				Update json.RawMessage `json:"update"`
			} `json:"params"`
		}
		if err := json.Unmarshal(sc.Bytes(), &fr); err != nil {
			t.Fatal(err)
		}
		if fr.Method == "session/update" {
			updates = append(updates, fr.Params.Update)
		}
	}

	ctx := context.Background()
	if err := s.Prompt(ctx, []provider.Content{{Type: "text", Text: "go"}}); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	m := a.Await("session/prompt")
	for _, u := range updates {
		a.Notify("session/update", map[string]any{"sessionId": "agent-1", "update": u})
	}
	a.Respond(m, map[string]any{"stopReason": "end_turn"})

	var evs []event.Event
	deadline := time.After(acptest.Budget)
	for done := false; !done; {
		select {
		case ev := <-s.Events():
			evs = append(evs, ev)
			done = ev.Type == event.TypeTurnComplete
		case <-deadline:
			t.Fatalf("no turn_complete within %s; got %d events", acptest.Budget, len(evs))
		}
	}
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	corpus.Check(t, corpus.Case{Name: "acpagent-gobble-0.12.0", Producer: "acpagent", Provenance: "capture",
		Source: "internal/provider/gobble/" + fixture + " (its session/update notifications, through gobble's Spec on acpagent)"},
		evs, map[string]string{cwd: "<cwd>", home: "/home/<user>"})
}

package httpagent

import (
	"os"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wire/corpus"
)

// TestCorpusMatchesProducers is httpagent's corpus case
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD53, AD58;
// row S6c): the diagnostics_changed marker, made by the real provider code
// from an engine global event (MADR 0112 A6).
func TestCorpusMatchesProducers(t *testing.T) {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	s := newHookSession(t, nil)
	p := s.p
	registerFor(t, s, "/work/project")
	p.mu.Lock()
	p.generation = 3
	p.mu.Unlock()
	p.noteDiagnosticsChanged(3)
	var markers []event.Event
	for _, ev := range drainEvents(s) {
		if ev.Type == event.TypeDiagnosticsChanged {
			markers = append(markers, ev)
		}
	}
	corpus.Check(t, corpus.Case{Name: "httpagent-diagnostics-changed", Producer: "httpagent", Provenance: "input",
		Source: "OpenCode server global event stream (a diagnostics-affecting engine event), MADR 0112 A6"},
		markers, map[string]string{cwd: "<cwd>", home: "/home/<user>"})
}

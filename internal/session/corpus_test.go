package session_test

import (
	"context"
	"os"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/wire/corpus"
)

// The corpus cases the session manager produces
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD53, AD58;
// row S6c). The manager runs asynchronously, so each case keeps only the
// event types it is for, in order, which makes it independent of timing.

func firstOf(t *testing.T, sink *eventSink, typ event.Type) []event.Event {
	t.Helper()
	sink.waitForEvent(t, typ)
	for _, ev := range sink.snapshot() {
		if ev.Type == typ {
			return []event.Event{ev}
		}
	}
	t.Fatalf("no %s event", typ)
	return nil
}

// settled waits until the manager has emitted what it emits at create, so a
// prompt's events take the same seq on every run.
func settled(t *testing.T, sink *eventSink) {
	t.Helper()
	sink.waitForEvent(t, event.TypeRemoteCommands)
	sink.waitForEvent(t, event.TypeSessionStatus)
}

func TestCorpusMatchesProducers(t *testing.T) {
	cwd, _ := os.Getwd()
	home, _ := os.UserHomeDir()
	roots := map[string]string{cwd: "<cwd>", home: "/home/<user>"}
	ctx := context.Background()

	t.Run("session-remote-commands", func(t *testing.T) {
		_, _, sink, _ := newCmdManager(t)
		corpus.Check(t, corpus.Case{Name: "session-remote-commands", Producer: "session", Provenance: "input",
			Source: "the session manager's command resolution at session create (MADR 0023), for a provider with no commands of its own"},
			firstOf(t, sink, event.TypeRemoteCommands), roots)
	})

	t.Run("session-help", func(t *testing.T) {
		mgr, _, sink, meta := newCmdManager(t)
		settled(t, sink)
		if err := mgr.Prompt(ctx, meta.ID, "/help", nil, "dev-a"); err != nil {
			t.Fatal(err)
		}
		evs := firstOf(t, sink, event.TypeUserMessage)
		evs = append(evs, firstOf(t, sink, event.TypeNotice)...)
		corpus.Check(t, corpus.Case{Name: "session-help", Producer: "session", Provenance: "input",
			Source: "the built-in /help command (MADR 0023), typed as a prompt: the manager echoes it and answers with a notice"},
			evs, roots)
	})

	t.Run("session-engine-result", func(t *testing.T) {
		p := &runtimeProvider{recordingProvider: &recordingProvider{},
			usage: provider.Result{Method: "_x.ai/session/usage", Body: []byte(grokUsageAnswer(t))}}
		mgr, sink, meta := newRuntimeManager(t, p)
		settled(t, sink)
		if err := mgr.Prompt(ctx, meta.ID, "/usage", nil, "dev-a"); err != nil {
			t.Fatal(err)
		}
		corpus.Check(t, corpus.Case{Name: "session-engine-result", Producer: "session", Provenance: "capture",
			Source: "internal/provider/grok/testdata/wire/1.0.70/frames.jsonl (its _x.ai/session/usage answer), sent for /usage (MADR 0208 D12)"},
			firstOf(t, sink, event.TypeEngineResult), roots)
	})

	t.Run("session-turn-removed", func(t *testing.T) {
		mgr, p, sink, meta := newCmdManager(t)
		settled(t, sink)
		if err := mgr.Prompt(ctx, meta.ID, "/help", nil, "dev-a"); err != nil {
			t.Fatal(err)
		}
		sink.waitForEvent(t, event.TypeUserMessage)
		p.mu.Lock()
		live := p.live[0]
		p.mu.Unlock()
		live.events <- event.Event{Type: event.TypeTranscriptRemove, SessionID: live.id, RemoveTurns: 1}
		var evs []event.Event
		evs = append(evs, firstOf(t, sink, event.TypeUserMessage)...)
		evs = append(evs, firstOf(t, sink, event.TypeTranscriptRemove)...)
		corpus.Check(t, corpus.Case{Name: "session-turn-removed", Producer: "session", Provenance: "input",
			Source: "OpenCode session revert (acp_revert.go: a transcript_remove with remove_turns), turned into a seq range by the manager (0214 MADR P6e)"},
			evs, roots)
	})
}

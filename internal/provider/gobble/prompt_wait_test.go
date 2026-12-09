package gobble

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	acp "github.com/maccavelli/acp-go-sdk2"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent/acptest"
)

// fakeClock is an acpagent.Config.NewTimer on a clock the test moves. A timer's
// deadline is its duration counted from the start of the test, not from when it
// was armed: a wait arms its timer after it emits its request (session.go and
// extensions.go emit, then arm), so a test that moves the clock when it sees the
// request may move it before the timer exists. Counting from the start makes
// the outcome the same whichever comes first: a timer armed after the clock has
// passed its deadline fires at once. It models an ask that has waited that long.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Duration
	timers []*fakeTimer
}

type fakeTimer struct {
	at time.Duration
	ch chan time.Time
}

func (c *fakeClock) NewTimer(d time.Duration) acpagent.Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{at: d, ch: make(chan time.Time, 1)}
	c.timers = append(c.timers, t)
	if t.at <= c.now {
		t.ch <- time.Unix(0, 0)
	}
	return acpagent.Timer{C: t.ch, Stop: func() bool { return true }}
}

// Advance moves the clock and fires every timer now due.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now += d
	for _, t := range c.timers {
		if t.at <= c.now {
			select {
			case t.ch <- time.Unix(0, 0):
			default:
			}
		}
	}
}

// Armed is how many timers have been started.
func (c *fakeClock) Armed() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.timers)
}

// budget is how long a wait for an event may take: what the test binary's own
// deadline leaves, never a fixed few seconds that a loaded runner can pass.
func budget(t *testing.T) time.Duration {
	t.Helper()
	if d, ok := t.Deadline(); ok {
		if left := time.Until(d) - 10*time.Second; left > time.Second {
			return left
		}
	}
	return 10 * time.Minute
}

// collect reads s's events, keeping every one, until each type in want has been
// seen once. The two requests of a pair of asks reach the stream in either
// order, so a wait that skips the events it is not looking for loses one.
func collect(t *testing.T, s provider.Session, want ...event.Type) []event.Event {
	t.Helper()
	missing := map[event.Type]bool{}
	for _, w := range want {
		missing[w] = true
	}
	var seen []event.Event
	deadline := time.After(budget(t))
	for len(missing) > 0 {
		select {
		case ev := <-s.Events():
			seen = append(seen, ev)
			delete(missing, ev.Type)
		case <-deadline:
			t.Fatalf("[L8,AL8] still waiting for %v after %s; saw %d events", missing, budget(t), len(seen))
		}
	}
	return seen
}

// first is the first event of type typ in evs.
func first(t *testing.T, evs []event.Event, typ event.Type) event.Event {
	t.Helper()
	for _, ev := range evs {
		if ev.Type == typ {
			return ev
		}
	}
	t.Fatalf("no %s event among %d", typ, len(evs))
	return event.Event{}
}

const permissionParams = `{"sessionId":"agent-1","toolCall":{"toolCallId":"t1","title":"run"},` +
	`"options":[{"optionId":"allow_once","name":"Allow once","kind":"allow_once"}]}`

// asked is a gobble session with two asks showing.
type asked struct {
	s                  provider.Session
	a                  *acptest.Agent
	perm, form         event.Event
	permCall, formCall string
	seen               []event.Event // every event read while waiting for the two requests
}

// askBoth starts a gobble session on cfg, with a permission and a form sent and
// both showing.
func askBoth(t *testing.T, cfg acpagent.Config) asked {
	t.Helper()
	st := newStub(t, stubStatus(sourceAuthJSON, "openai"))
	cfg.Bin = st.bin
	s, a := acptest.Start(t, New(cfg, nil), acptest.Options{
		AuthMethods: safeAuthMethodIDs(),
		Replies:     map[string]string{"session/new": sessionNew},
	})
	var perm map[string]any
	if err := json.Unmarshal([]byte(permissionParams), &perm); err != nil {
		t.Fatal(err)
	}
	permCall := a.Call("session/request_permission", perm)
	formCall := a.Call("elicitation/create", acp.CreateElicitationRequest{Form: &acp.CreateElicitationForm{
		Message: "Which name?", Mode: "form",
		RequestedSchema: acp.ElicitationSchema{Type: "object", Required: []string{"name"},
			Properties: map[string]acp.ElicitationPropertySchema{
				"name": {String: &acp.ElicitationPropertySchemaString{Type: "string"}},
			}},
		Session: &acp.ElicitationSessionScope{SessionId: "agent-1"},
	}})
	seen := collect(t, s, event.TypePermission, event.TypeQuestion)
	return asked{s: s, a: a, permCall: permCall, formCall: formCall, seen: seen,
		perm: first(t, seen, event.TypePermission), form: first(t, seen, event.TypeQuestion)}
}

// MADR 0257 L8, with the clock seam (AL8): a gobble permission and a gobble
// form, left 24 hours, are still pending and still answerable, and no timer
// was ever armed. The control is the same two asks under a 120 s timeout on
// the same clock, which cancels both.
//
// Nothing here waits a fixed time. The asks are answered after the clock moves,
// and the answers reach the agent only once each wait has returned, so by then
// any timer the waits would have armed exists (and, on the fake clock, has
// fired); the checks read that settled state.
func TestGobblePromptWaitsWithoutTimeout(t *testing.T) {
	t.Run("default_config", func(t *testing.T) {
		clock := &fakeClock{}
		cfg := defaultSection().providerConfig()
		cfg.NewTimer = clock.NewTimer
		q := askBoth(t, cfg)

		clock.Advance(24 * time.Hour)

		if err := q.s.(provider.PermissionSession).RespondPermission(context.Background(), q.perm.PermissionID, "allow_once", false, "dev"); err != nil {
			t.Fatalf("[L8,T1] answering the permission after 24 h: %v", err)
		}
		if m := q.a.AnswerTo(q.permCall); m.Error != nil {
			t.Errorf("[L8,T1] the permission was answered with an error: %+v", m.Error)
		}
		if err := q.s.(provider.QuestionSession).RespondQuestion(context.Background(), q.form.QuestionID,
			provider.QuestionAnswers{"name": {"Ada"}}, false); err != nil {
			t.Fatalf("[L8,T1] answering the form after 24 h: %v", err)
		}
		if m := q.a.AnswerTo(q.formCall); m.Error != nil {
			t.Errorf("[L8,T1] the form was answered with an error: %+v", m.Error)
		}

		for _, ev := range append(q.seen, acptest.Drain(q.s)...) {
			switch ev.Type {
			case event.TypeNotice:
				t.Errorf("[L8,T1] after 24 h: a notice %q, want none", ev.Text)
			case event.TypePermissionResolved, event.TypeQuestionResolved:
				if ev.TimedOut || ev.Status == event.PermissionStatusCancelled {
					t.Errorf("[L8,T1] after 24 h: %s %s timed_out=%v, want the answers' own resolutions", ev.Type, ev.Status, ev.TimedOut)
				}
			}
		}
		if n := clock.Armed(); n != 0 {
			t.Errorf("[L8,T1] %d timers armed for gobble's asks, want none", n)
		}
	})

	t.Run("control_120s_times_out", func(t *testing.T) {
		clock := &fakeClock{}
		sec := defaultSection()
		sec.PermissionTimeoutSeconds = 120
		cfg := sec.providerConfig()
		cfg.NewTimer = clock.NewTimer
		q := askBoth(t, cfg)

		clock.Advance(24 * time.Hour)
		resolved := collect(t, q.s, event.TypePermissionResolved, event.TypeQuestionResolved)
		for _, ev := range resolved {
			if (ev.Type == event.TypePermissionResolved || ev.Type == event.TypeQuestionResolved) && !ev.TimedOut {
				t.Errorf("[L8,AL8] control: %s = %+v, want timed_out", ev.Type, ev)
			}
		}
	})
}

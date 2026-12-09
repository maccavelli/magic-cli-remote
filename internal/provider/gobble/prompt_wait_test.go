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

// fakeClock is an acpagent.Config.NewTimer on a clock the test moves.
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
	t := &fakeTimer{at: c.now + d, ch: make(chan time.Time, 1)}
	c.timers = append(c.timers, t)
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

const permissionParams = `{"sessionId":"agent-1","toolCall":{"toolCallId":"t1","title":"run"},` +
	`"options":[{"optionId":"allow_once","name":"Allow once","kind":"allow_once"}]}`

// askBoth starts a gobble session on cfg, with the two asks sent and showing.
func askBoth(t *testing.T, cfg acpagent.Config) (provider.Session, *acptest.Agent, event.Event, event.Event, string, string) {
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
	p := acptest.Next(t, s, event.TypePermission)
	q := acptest.Next(t, s, event.TypeQuestion)
	return s, a, p, q, permCall, formCall
}

// MADR 0257 L8, with the clock seam (AL8): a gobble permission and a gobble
// form, left 24 hours, are still pending and still answerable, and no timer
// was ever armed. The control is the same two asks under a 120 s timeout on
// the same clock, which cancels both.
func TestGobblePromptWaitsWithoutTimeout(t *testing.T) {
	t.Run("default_config", func(t *testing.T) {
		clock := &fakeClock{}
		cfg := defaultSection().providerConfig()
		cfg.NewTimer = clock.NewTimer
		s, a, p, q, permCall, formCall := askBoth(t, cfg)

		clock.Advance(24 * time.Hour)
		time.Sleep(150 * time.Millisecond) // a wait that wrongly fired needs a moment to emit
		for _, ev := range acptest.Drain(s) {
			switch ev.Type {
			case event.TypePermissionResolved, event.TypeQuestionResolved, event.TypeNotice:
				t.Errorf("[L8,T1] after 24 h: %s %+v, want nothing resolved and no notice", ev.Type, ev)
			}
		}
		if n := clock.Armed(); n != 0 {
			t.Errorf("[L8,T1] %d timers armed for gobble's asks, want none", n)
		}

		if err := s.(provider.PermissionSession).RespondPermission(context.Background(), p.PermissionID, "allow_once", false, "dev"); err != nil {
			t.Fatalf("[L8,T1] answering the permission after 24 h: %v", err)
		}
		if m := a.AnswerTo(permCall); m.Error != nil {
			t.Errorf("[L8,T1] the permission was answered with an error: %+v", m.Error)
		}
		if err := s.(provider.QuestionSession).RespondQuestion(context.Background(), q.QuestionID,
			provider.QuestionAnswers{"name": {"Ada"}}, false); err != nil {
			t.Fatalf("[L8,T1] answering the form after 24 h: %v", err)
		}
		if m := a.AnswerTo(formCall); m.Error != nil {
			t.Errorf("[L8,T1] the form was answered with an error: %+v", m.Error)
		}
	})

	t.Run("control_120s_times_out", func(t *testing.T) {
		clock := &fakeClock{}
		sec := defaultSection()
		sec.PermissionTimeoutSeconds = 120
		cfg := sec.providerConfig()
		cfg.NewTimer = clock.NewTimer
		s, _, _, _, _, _ := askBoth(t, cfg)

		clock.Advance(24 * time.Hour)
		deadline := time.After(acptest.Budget)
		seen := map[event.Type]bool{}
		for !seen[event.TypePermissionResolved] || !seen[event.TypeQuestionResolved] {
			select {
			case ev := <-s.Events():
				if ev.Type != event.TypePermissionResolved && ev.Type != event.TypeQuestionResolved {
					continue
				}
				if !ev.TimedOut {
					t.Fatalf("[L8,AL8] control: %s = %+v, want timed_out", ev.Type, ev)
				}
				seen[ev.Type] = true
			case <-deadline:
				t.Fatalf("[L8,AL8] control: timed out resolutions %v within %s, want the permission's and the form's: the clock does not reach both ask waits", seen, acptest.Budget)
			}
		}
	})
}

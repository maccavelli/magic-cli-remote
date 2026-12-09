package acpagent

import (
	"context"
	"sync"
	"testing"
	"time"

	acp "github.com/maccavelli/acp-go-sdk2"
	"github.com/maccavelli/magic-cli-remote/internal/event"
)

// fakeTimers is a Config.NewTimer that arms nothing real: each timer it hands
// out fires when the test says so.
type fakeTimers struct {
	mu      sync.Mutex
	armed   []time.Duration
	chans   []chan time.Time
	stopped int
}

func (f *fakeTimers) newTimer(d time.Duration) Timer {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan time.Time, 1)
	f.armed = append(f.armed, d)
	f.chans = append(f.chans, ch)
	return Timer{C: ch, Stop: func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.stopped++
		return true
	}}
}

func (f *fakeTimers) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.armed)
}

// stoppedCount is how many times a timer's Stop has been called.
func (f *fakeTimers) stoppedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopped
}

// fire expires timer i.
func (f *fakeTimers) fire(i int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chans[i] <- time.Now()
}

// waitArmed waits until n timers are armed.
func (f *fakeTimers) waitArmed(t *testing.T, n int) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for f.count() < n {
		select {
		case <-deadline:
			t.Fatalf("[AL8] %d timers armed, want %d", f.count(), n)
		case <-time.After(2 * time.Millisecond):
		}
	}
}

// MADR 0257, P1 amendment, AL8: a permission wait and a form wait arm their
// timer through Config.NewTimer, with Config.PermissionTimeout; expiry resolves
// each cancelled and timed out; a zero timeout arms none.
func TestConfigNewTimerArmsTheAsksTimer(t *testing.T) {
	t.Run("permission", func(t *testing.T) {
		f := &fakeTimers{}
		s := newExtSession(120 * time.Second)
		s.cfg.NewTimer = f.newTimer
		done := make(chan acp.RequestPermissionResponse, 1)
		go func() {
			title := "Bash"
			resp, _ := s.RequestPermission(t.Context(), acp.RequestPermissionRequest{
				Options:  []acp.PermissionOption{{OptionId: "allow", Name: "Allow", Kind: "allow_once"}},
				ToolCall: acp.ToolCallUpdate{Title: &title},
			})
			done <- resp
		}()
		f.waitArmed(t, 1)
		if f.armed[0] != 120*time.Second {
			t.Fatalf("[AL8] armed %v, want 120s", f.armed[0])
		}
		f.fire(0)
		resp := <-done
		if resp.Outcome.Cancelled == nil {
			t.Fatalf("[AL8] outcome = %+v, want cancelled", resp.Outcome)
		}
		if ev := waitEvent(t, s, event.TypePermissionResolved); !ev.TimedOut {
			t.Fatalf("[AL8] resolved = %+v, want TimedOut", ev)
		}
		if n := f.stoppedCount(); n != 1 {
			t.Fatalf("[AL8] the permission wait stopped its timer %d times, want 1", n)
		}
	})
	t.Run("form", func(t *testing.T) {
		f := &fakeTimers{}
		s := newExtSession(90 * time.Second)
		s.cfg.NewTimer = f.newTimer
		done := make(chan questionResult, 1)
		go func() {
			done <- s.awaitAnswers(t.Context(), "q1", event.Event{Type: event.TypeQuestion, QuestionID: "q1"})
		}()
		f.waitArmed(t, 1)
		if f.armed[0] != 90*time.Second {
			t.Fatalf("[AL8] armed %v, want 90s", f.armed[0])
		}
		f.fire(0)
		if res := <-done; !res.cancelled {
			t.Fatalf("[AL8] result = %+v, want cancelled", res)
		}
		if n := f.stoppedCount(); n != 1 {
			t.Fatalf("[AL8] the form wait stopped its timer %d times, want 1", n)
		}
	})
	t.Run("zero_arms_none", func(t *testing.T) {
		f := &fakeTimers{}
		s := newExtSession(0)
		s.cfg.NewTimer = f.newTimer
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan questionResult, 1)
		go func() {
			done <- s.awaitAnswers(ctx, "q1", event.Event{Type: event.TypeQuestion, QuestionID: "q1"})
		}()
		waitEvent(t, s, event.TypeQuestion)
		cancel()
		<-done
		if n := f.count(); n != 0 {
			t.Fatalf("[AL8] %d timers armed with a zero timeout, want none", n)
		}
	})
}

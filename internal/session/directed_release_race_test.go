package session

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
)

// MADR 0256 D10: the release sweep's concurrency guards (DR25 to DR29). Each
// test forces its interleaving through a test-only hook, or by holding a lock
// itself, and each failure names its row, as go-shared's plant.py reads it.

// setAutoCloseHook installs beforeAutoCloseHook for one test.
func setAutoCloseHook(t *testing.T, hook func(id string)) {
	t.Helper()
	beforeAutoCloseHook.Store(&hook)
	t.Cleanup(func() { beforeAutoCloseHook.Store(nil) })
}

// setCandidatesHook installs releaseCandidatesHook for one test. It runs once:
// the interleaving it forces is one concurrent change.
func setCandidatesHook(t *testing.T, hook func()) {
	t.Helper()
	ran := false
	once := func() {
		if !ran {
			ran = true
			hook()
		}
	}
	releaseCandidatesHook.Store(&once)
	t.Cleanup(func() { releaseCandidatesHook.Store(nil) })
}

// releasedTo creates a session owned by dev-a and releases it to target.
func releasedTo(t *testing.T, mgr *Manager, id, target string) Meta {
	t.Helper()
	if _, err := mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{LocalSessionID: id}, "dev-a"); err != nil {
		t.Fatal(err)
	}
	released, err := mgr.Release(id, "dev-a", target)
	if err != nil {
		t.Fatal(err)
	}
	return released
}

// TestOpenReleaseOfADyingSession: a revocation heard while a directed
// release's session is dying (its provider disconnected, its auto-close not
// yet run) opens the release in the dying entry too, so the close's final
// write keeps it open (DR25).
func TestOpenReleaseOfADyingSession(t *testing.T) {
	store, mgr, prov, _ := persistFixture(t)
	closed := make(chan struct{})
	var once sync.Once
	mgr.OnProviderIdle = func(provider.ID) { once.Do(func() { close(closed) }) }
	released := releasedTo(t, mgr, "sess-dying", "dev-b")

	opened := -1
	setAutoCloseHook(t, func(id string) {
		if id == "sess-dying" {
			opened = mgr.OpenReleasesNaming([]string{"dev-b"})
		}
	})
	prov.feed("sess-dying", statusEvent("sess-dying", StatusDisconnected))
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("[DR25] the dying session's auto-close did not finish")
	}

	if opened != 1 {
		t.Errorf("[DR25] the sweep during the auto-close opened %d releases, want 1", opened)
	}
	rec, err := store.Get("sess-dying")
	if err != nil || rec.OwnerDeviceID != "" || rec.PendingHandoffTo != "" || rec.HandoffNonce != released.HandoffNonce {
		t.Errorf("[DR25] the record after the auto-close: owner %q, pending %q, nonce %q, %v; want open with nonce %q",
			rec.OwnerDeviceID, rec.PendingHandoffTo, rec.HandoffNonce, err, released.HandoffNonce)
	}
}

// TestPendingAsksSkipADyingSession: asked while a session is dying (its
// provider disconnected, its auto-close not yet run), PendingAsks does not
// list that session's open asks (DR36). The disconnect is broadcast before
// the auto-close, so the broadcast is the window.
func TestPendingAsksSkipADyingSession(t *testing.T) {
	wiretest.Track(t)
	p := &scriptedProvider{}
	reg := provider.NewRegistry()
	reg.Register(p)
	var mgr *Manager
	var dying []event.Event
	asked := make(chan struct{})
	var once sync.Once
	mgr = NewManager(reg, nil, nil, func(ev event.Event) {
		if ev.Type == event.TypeSessionStatus && ev.Status == StatusDisconnected {
			once.Do(func() {
				dying = mgr.PendingAsks("device-a")
				close(asked)
			})
		}
	})
	t.Cleanup(func() { mgr.CloseAll(context.Background()) })
	meta, err := mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{}, "device-a")
	if err != nil {
		t.Fatal(err)
	}
	p.last.events <- event.Event{Type: event.TypePermission, SessionID: meta.ID, PermissionID: "perm-1"}
	for deadline := time.Now().Add(5 * time.Second); len(mgr.PendingAsks("device-a")) != 1; {
		if time.Now().After(deadline) {
			t.Fatal("precondition: the ask was never pending")
		}
		time.Sleep(time.Millisecond)
	}
	p.last.events <- event.Event{Type: event.TypeSessionStatus, SessionID: meta.ID, Status: StatusDisconnected}
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("the disconnect was never broadcast")
	}
	if len(dying) != 0 {
		t.Errorf("[DR36] PendingAsks during the dying session's broadcast returned %+v, want none", dying)
	}
}

// TestOpenReleaseRechecksALiveSessionUnderItsLock: a live candidate that its
// target claims and releases to another device before the sweep takes its
// lock is not opened (DR26).
func TestOpenReleaseRechecksALiveSessionUnderItsLock(t *testing.T) {
	store, mgr, _, _ := persistFixture(t)
	releasedTo(t, mgr, "sess-live", "dev-b")
	setCandidatesHook(t, func() {
		if _, err := mgr.Claim("sess-live", "dev-b"); err != nil {
			t.Errorf("claim by the target: %v", err)
		}
		if _, err := mgr.Release("sess-live", "dev-b", "dev-d"); err != nil {
			t.Errorf("release to dev-d: %v", err)
		}
	})

	if n := mgr.OpenReleasesNaming([]string{"dev-b"}); n != 0 {
		t.Errorf("[DR26] the sweep opened %d releases, want 0", n)
	}
	if owner, pending, _ := mgr.Audience("sess-live"); owner != "" || pending != "dev-d" {
		t.Errorf("[DR26] the live session: owner %q, pending %q; want still directed to dev-d", owner, pending)
	}
	if rec, err := store.Get("sess-live"); err != nil || rec.PendingHandoffTo != "dev-d" {
		t.Errorf("[DR26] the record: pending %q, %v; want still directed to dev-d", rec.PendingHandoffTo, err)
	}
}

// TestOpenReleaseRechecksAStoredRecordUnderItsLock: a stored candidate that
// its target claims by first touch before the sweep takes its lock is not
// opened, and not counted as opened (DR27).
func TestOpenReleaseRechecksAStoredRecordUnderItsLock(t *testing.T) {
	store, mgr, _, _ := persistFixture(t)
	releasedTo(t, mgr, "sess-stored", "dev-b")
	if err := mgr.close(context.Background(), "sess-stored", false); err != nil {
		t.Fatal(err)
	}
	setCandidatesHook(t, func() {
		if err := mgr.Authorize("sess-stored", "dev-b", true); err != nil {
			t.Errorf("first touch by the target: %v", err)
		}
	})

	if n := mgr.OpenReleasesNaming([]string{"dev-b"}); n != 0 {
		t.Errorf("[DR27] the sweep opened %d releases, want 0", n)
	}
	if rec, err := store.Get("sess-stored"); err != nil || rec.OwnerDeviceID != "dev-b" || rec.PendingHandoffTo != "" {
		t.Errorf("[DR27] the record: owner %q, pending %q, %v; want owned by dev-b", rec.OwnerDeviceID, rec.PendingHandoffTo, err)
	}
}

// TestOpenReleaseOfAClosedSessionWithNoStore: with no session store, a live
// candidate closed before the sweep takes its lock is skipped (DR28).
func TestOpenReleaseOfAClosedSessionWithNoStore(t *testing.T) {
	wiretest.Track(t)
	reg := provider.NewRegistry()
	reg.Register(newFeedProvider())
	mgr := NewManager(reg, nil, nil, nil)
	t.Cleanup(func() { mgr.CloseAll(context.Background()) })
	releasedTo(t, mgr, "sess-nostore", "dev-b")
	setCandidatesHook(t, func() {
		if err := mgr.close(context.Background(), "sess-nostore", false); err != nil {
			t.Errorf("close: %v", err)
		}
	})

	n, err := sweepRecovering(mgr, "dev-b")
	if err != nil {
		t.Errorf("[DR28] the sweep over a closed session with no store: %v", err)
	} else if n != 0 {
		t.Errorf("[DR28] the sweep opened %d releases, want 0", n)
	}
}

// sweepRecovering runs OpenReleasesNaming and turns a panic into an error, so
// the failure is reported under its row.
func sweepRecovering(mgr *Manager, target string) (n int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return mgr.OpenReleasesNaming([]string{target}), nil
}

// TestOpenReleasesDoNotWaitOnUnrelatedLocks: a sweep does not wait on the
// per-session lock of a stored session that is not a directed release, held
// as a create holds it, and still opens the release that qualifies (DR29).
func TestOpenReleasesDoNotWaitOnUnrelatedLocks(t *testing.T) {
	store, mgr, _, _ := persistFixture(t)
	ctx := context.Background()
	if _, err := mgr.Create(ctx, provider.IDFake, provider.StartOptions{LocalSessionID: "sess-owned"}, "dev-a"); err != nil {
		t.Fatal(err)
	}
	releasedTo(t, mgr, "sess-released", "dev-b")
	for _, id := range []string{"sess-owned", "sess-released"} {
		if err := mgr.close(ctx, id, false); err != nil {
			t.Fatal(err)
		}
	}
	unlock, err := mgr.lockCreate(ctx, "sess-owned")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() { done <- mgr.OpenReleasesNaming([]string{"dev-b"}) }()
	select {
	case n := <-done:
		if n != 1 {
			t.Errorf("[DR29] the sweep opened %d releases, want 1", n)
		}
	case <-time.After(10 * time.Second):
		t.Error("[DR29] the sweep waited on the lock of a stored session that is not a directed release")
		unlock()
		<-done
		return
	}
	unlock()
	if rec, err := store.Get("sess-released"); err != nil || rec.PendingHandoffTo != "" {
		t.Errorf("[DR29] the stored release: pending %q, %v; want opened", rec.PendingHandoffTo, err)
	}
}

// TestAgentSessionsListDecidesFromWhatItListed: a stored directed release
// whose record cannot be read again after the listing is still judged by the
// record the listing returned: hidden from a non-target, shown to its target
// (DR39).
func TestAgentSessionsListDecidesFromWhatItListed(t *testing.T) {
	store, mgr, _, _ := persistFixture(t)
	t.Cleanup(func() { afterAgentSessionsListedHook.Store(nil) })
	for _, tc := range []struct {
		device string
		listed bool
	}{{"dev-c", false}, {"dev-b", true}} {
		if err := store.Save(Record{
			ID: "rec-x", Provider: provider.IDFake, Name: "rec-x", Status: StatusDisconnected,
			AgentSessionID: "agent-x", PendingHandoffTo: "dev-b", HandoffNonce: "nonce-x",
		}); err != nil {
			t.Fatal(err)
		}
		hook := func() {
			if err := store.Delete("rec-x"); err != nil {
				t.Errorf("remove the record after the listing: %v", err)
			}
		}
		afterAgentSessionsListedHook.Store(&hook)
		got, err := mgr.VisibleAgentSessions(provider.IDFake, tc.device, []provider.AgentSessionMeta{{ID: "agent-x"}})
		afterAgentSessionsListedHook.Store(nil)
		if err != nil {
			t.Fatal(err)
		}
		if listed := len(got) == 1; listed != tc.listed {
			t.Errorf("[DR39] %s is shown a directed release whose record went away after the listing: %v, want %v",
				tc.device, listed, tc.listed)
		}
	}
}

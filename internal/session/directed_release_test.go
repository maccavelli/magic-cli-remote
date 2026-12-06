package session_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/auth"
	"github.com/maccavelli/magic-cli-remote/internal/config"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/fake"
	"github.com/maccavelli/magic-cli-remote/internal/receipt"
	"github.com/maccavelli/magic-cli-remote/internal/session"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
)

// MADR 0256: a directed release is seen and acted on by its target only, a
// first touch of a released session is a claim, and a caller with no device id
// or a record written before ownership keeps today's access. Each failure
// names its row, as go-shared's plant.py reads it.

const (
	relA = "device-a" // the releasing device
	relB = "device-b" // the release's target
	relC = "device-c" // any other paired device
)

// audienceFixture is a store-backed manager with the fake provider and the
// permission-asking test provider.
type audienceFixture struct {
	mgr   *session.Manager
	store *session.Store
	prov  *permProvider
}

func newAudienceFixture(t *testing.T) *audienceFixture {
	wiretest.Track(t)
	t.Helper()
	store, err := session.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	prov := &permProvider{}
	reg := provider.NewRegistry()
	reg.Register(fake.New())
	reg.Register(prov)
	mgr := session.NewManager(reg, store, nil, nil)
	t.Cleanup(func() { mgr.CloseAll(context.Background()) })
	return &audienceFixture{mgr: mgr, store: store, prov: prov}
}

// releasedTo creates a fake session owned by relA and releases it to target;
// an empty target is an open release.
func (f *audienceFixture) releasedTo(t *testing.T, target string) string {
	t.Helper()
	meta, err := f.mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{Name: "s"}, relA)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.mgr.Release(meta.ID, relA, target); err != nil {
		t.Fatal(err)
	}
	return meta.ID
}

// saveRecord writes a session record that is not live.
func saveRecord(t *testing.T, store *session.Store, id, owner, target, nonce string) {
	t.Helper()
	if err := store.Save(session.Record{
		ID:               id,
		Provider:         provider.IDFake,
		Name:             id,
		Status:           "disconnected",
		OwnerDeviceID:    owner,
		PendingHandoffTo: target,
		HandoffNonce:     nonce,
	}); err != nil {
		t.Fatal(err)
	}
}

// handoffState is what a session says about its owner and release.
type handoffState struct {
	owner, target, nonce string
}

func liveState(t *testing.T, mgr *session.Manager, id string) handoffState {
	t.Helper()
	meta, err := mgr.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return handoffState{meta.OwnerDeviceID, meta.PendingHandoffTo, meta.HandoffNonce}
}

func storedState(t *testing.T, store *session.Store, id string) handoffState {
	t.Helper()
	rec, err := store.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	return handoffState{rec.OwnerDeviceID, rec.PendingHandoffTo, rec.HandoffNonce}
}

func asksOf(mgr *session.Manager, deviceID, sessionID string) int {
	n := 0
	for _, ev := range mgr.PendingAsks(deviceID) {
		if ev.SessionID == sessionID {
			n++
		}
	}
	return n
}

// TestPendingAsksFollowAudience: an ask pending on a directed release is
// listed for its target only (DR5).
func TestPendingAsksFollowAudience(t *testing.T) {
	f := newAudienceFixture(t)
	meta, err := f.mgr.Create(context.Background(), provider.ID("permtest"), provider.StartOptions{}, relA)
	if err != nil {
		t.Fatal(err)
	}
	f.prov.lastSession().emitPermissionRequest("perm-1", "bash", "ls")
	waitForReceipt(t, 2*time.Second, func() bool { return asksOf(f.mgr, relA, meta.ID) == 1 })
	if _, err := f.mgr.Release(meta.ID, relA, relB); err != nil {
		t.Fatal(err)
	}
	if got := asksOf(f.mgr, relB, meta.ID); got != 1 {
		t.Errorf("[DR5] the target lists %d asks of its directed release, want 1", got)
	}
	for _, dev := range []string{relA, relC} {
		if got := asksOf(f.mgr, dev, meta.ID); got != 0 {
			t.Errorf("[DR5] %s lists %d asks of a release directed to %s, want 0", dev, got, relB)
		}
	}
}

// TestNonTargetReadsForbidden: a non-target's read of a directed release is
// refused as an owned session's non-owner is, the target's is not, and a read
// changes nothing (DR6).
func TestNonTargetReadsForbidden(t *testing.T) {
	f := newAudienceFixture(t)
	id := f.releasedTo(t, relB)
	before := liveState(t, f.mgr, id)
	ctx := context.Background()
	reads := []struct {
		name string
		read func(deviceID string) error
	}{
		{"HistoryFor", func(dev string) error { _, err := f.mgr.HistoryFor(id, dev); return err }},
		{"HistoryPageFor", func(dev string) error { _, _, _, err := f.mgr.HistoryPageFor(id, dev, 0, 10); return err }},
		{"HistoryPageBeforeFor", func(dev string) error {
			_, _, _, err := f.mgr.HistoryPageBeforeFor(id, dev, 0, 10)
			return err
		}},
		{"ToolOutput", func(dev string) error { _, _, err := f.mgr.ToolOutput(id, "tool-1", dev); return err }},
		{"ModelCatalog", func(dev string) error {
			_, err := f.mgr.ModelCatalog(ctx, id, dev, provider.CatalogScopeModels)
			return err
		}},
		// codex.execution.* reads and the Codex global reads authorize exactly so.
		{"CodexReads", func(dev string) error { return f.mgr.Authorize(id, dev, false) }},
	}
	for _, r := range reads {
		t.Run(r.name, func(t *testing.T) {
			if err := r.read(relC); !errors.Is(err, session.ErrForbidden) {
				t.Errorf("[DR6] %s by a non-target of a directed release: %v, want ErrForbidden", r.name, err)
			}
			if err := r.read(relB); errors.Is(err, session.ErrForbidden) {
				t.Errorf("[DR6] %s by the target: %v, want it allowed", r.name, err)
			}
		})
	}
	if got := liveState(t, f.mgr, id); got != before {
		t.Errorf("[DR6] the reads changed the session: %+v, want %+v", got, before)
	}
}

// TestNonTargetCannotClaimByFirstTouch: an operation that claims on first
// touch, sent by a non-target, is refused and changes nothing (DR7).
func TestNonTargetCannotClaimByFirstTouch(t *testing.T) {
	f := newAudienceFixture(t)
	id := f.releasedTo(t, relB)
	before := liveState(t, f.mgr, id)
	if before.nonce == "" {
		t.Fatal("precondition: a release carries a handoff nonce")
	}
	ctx := context.Background()
	touches := []struct {
		name  string
		touch func() error
	}{
		{"Prompt", func() error { return f.mgr.Prompt(ctx, id, "hi", nil, relC) }},
		{"SetMode", func() error { return f.mgr.SetMode(ctx, id, "default", relC) }},
		{"Cancel", func() error { return f.mgr.Cancel(ctx, id, relC) }},
		{"RespondPermission", func() error { return f.mgr.RespondPermission(ctx, id, "perm-1", "allow", false, relC) }},
		{"Rename", func() error { _, err := f.mgr.Rename(ctx, id, "taken", relC); return err }},
		{"Authorize", func() error { return f.mgr.Authorize(id, relC, true) }},
		{"Close", func() error { return f.mgr.Close(ctx, id, relC) }},
	}
	for _, tc := range touches {
		if err := tc.touch(); !errors.Is(err, session.ErrForbidden) {
			t.Errorf("[DR7] %s by a non-target of a directed release: %v, want ErrForbidden", tc.name, err)
		}
	}
	if got := liveState(t, f.mgr, id); got != before {
		t.Errorf("[DR7] the live session after the refused touches: %+v, want %+v", got, before)
	}
	if got := storedState(t, f.store, id); got != before {
		t.Errorf("[DR7] the stored record after the refused touches: %+v, want %+v", got, before)
	}
}

// receiptAudience is a store-backed manager whose devices A, B and C are
// enrolled with signing keys, with handoff receipts on or off.
type receiptAudience struct {
	mgr        *session.Manager
	store      *session.Store
	rcpt       *receipt.Store
	a, b, c    string
	transports chan string // the device each receipt round trip asked to sign
	log        *lockedLog
}

// lockedLog is a log sink that is safe for the manager's concurrent writers.
type lockedLog struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// hasClaimFor reports whether deviceID's chain holds a handoff-claim receipt
// whose subject names nonce, the release's (MADR 0078 D4).
func (f *receiptAudience) hasClaimFor(t *testing.T, deviceID, nonce string) bool {
	t.Helper()
	lines, err := f.rcpt.Lines(deviceID)
	if err != nil {
		return false
	}
	for _, line := range lines {
		payload, err := receipt.DecodePayloadUnverified(line)
		if err != nil {
			t.Fatal(err)
		}
		var s receipt.Statement
		if err := json.Unmarshal(payload, &s); err != nil {
			t.Fatal(err)
		}
		if s.PredicateType == receipt.PredicateTypeSessionHandoffClaim && len(s.Subject) > 0 &&
			strings.Contains(s.Subject[0].Name, nonce) {
			return true
		}
	}
	return false
}

// nothingWithin reports whether happened stays false for d. Receipts are
// signed on their own goroutine, so a check that nothing was signed waits.
func nothingWithin(d time.Duration, happened func() bool) bool {
	for deadline := time.Now().Add(d); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if happened() {
			return false
		}
	}
	return !happened()
}

// releasesIn counts the handoff-release receipts in a device's chain.
func (f *receiptAudience) releasesIn(t *testing.T, deviceID string) int {
	n := 0
	for _, pt := range f.chain(t, deviceID) {
		if pt == receipt.PredicateTypeSessionHandoffRelease {
			n++
		}
	}
	return n
}

func newReceiptAudience(t *testing.T, handoffs bool) *receiptAudience {
	wiretest.Track(t)
	t.Helper()
	dir := t.TempDir()
	as, err := auth.OpenStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	f := &receiptAudience{transports: make(chan string, 64)}
	keys := map[string]*ecdsa.PrivateKey{}
	var key *ecdsa.PrivateKey
	f.a, key = enrollDeviceKey(t, as, "phone-a")
	keys[f.a] = key
	f.b, key = enrollDeviceKey(t, as, "phone-b")
	keys[f.b] = key
	f.c, key = enrollDeviceKey(t, as, "phone-c")
	keys[f.c] = key
	daemonKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if f.rcpt, err = receipt.NewStore(dir); err != nil {
		t.Fatal(err)
	}
	if f.store, err = session.OpenStore(dir); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(fake.New())
	f.log = &lockedLog{}
	f.mgr = session.NewManager(reg, f.store, slog.New(slog.NewTextHandler(f.log, nil)), nil)
	t.Cleanup(func() { f.mgr.CloseAll(context.Background()) })
	f.mgr.SetReceiptSupport(session.ReceiptSupport{
		Config:    config.ReceiptsConfig{Enabled: true, AllowPatterns: []string{"*"}, Handoffs: handoffs},
		Store:     f.rcpt,
		AuthStore: as,
		DaemonKey: daemonKey,
		Transport: &fakeReceiptTransport{
			behavior: func(_ context.Context, deviceID, _, _ string, statement json.RawMessage) (string, error) {
				f.transports <- deviceID
				return receipt.SignES256Compact(keys[deviceID], statement)
			},
		},
	})
	return f
}

// chain returns the predicate types in a device's receipt chain, oldest first.
func (f *receiptAudience) chain(t *testing.T, deviceID string) []string {
	t.Helper()
	lines, err := f.rcpt.Lines(deviceID)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		payload, err := receipt.DecodePayloadUnverified(line)
		if err != nil {
			t.Fatal(err)
		}
		var s receipt.Statement
		if err := json.Unmarshal(payload, &s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s.PredicateType)
	}
	return out
}

// claimsIn counts the handoff-claim receipts in a device's chain.
func (f *receiptAudience) claimsIn(t *testing.T, deviceID string) int {
	n := 0
	for _, pt := range f.chain(t, deviceID) {
		if pt == receipt.PredicateTypeSessionHandoffClaim {
			n++
		}
	}
	return n
}

// settle waits out any receipt round trip still in flight.
func (f *receiptAudience) settle() { time.Sleep(150 * time.Millisecond) }

func (f *receiptAudience) releasedTo(t *testing.T, target string) string {
	t.Helper()
	meta, err := f.mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{Name: "s"}, f.a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.mgr.Release(meta.ID, f.a, target); err != nil {
		t.Fatal(err)
	}
	return meta.ID
}

// TestFirstTouchOfAReleaseIsAClaim: the target's first touch of a directed
// release, and any device's first touch of an open release, live or stored,
// does what session.claim does: the owner is set, the release is cleared and
// persisted, and the claim receipt fires when handoff receipts are on (DR8).
func TestFirstTouchOfAReleaseIsAClaim(t *testing.T) {
	for _, handoffs := range []bool{true, false} {
		t.Run(fmt.Sprintf("handoffs=%v", handoffs), func(t *testing.T) {
			f := newReceiptAudience(t, handoffs)
			ctx := context.Background()
			type touch struct {
				name, claimer string
				id            func() string
				touch         func(id, dev string) error
				live          bool
			}
			touches := []touch{
				{"the target's first touch of a live directed release", f.b,
					func() string { return f.releasedTo(t, f.b) },
					func(id, dev string) error { return f.mgr.Cancel(ctx, id, dev) }, true},
				{"another device's first touch of a live open release", f.c,
					func() string { return f.releasedTo(t, "") },
					func(id, dev string) error { return f.mgr.Cancel(ctx, id, dev) }, true},
				{"the target's first touch of a stored directed release", f.b,
					func() string {
						saveRecord(t, f.store, "stored-directed", "", f.b, "nonce-stored")
						return "stored-directed"
					},
					func(id, dev string) error { return f.mgr.Authorize(id, dev, true) }, false},
			}
			for _, tc := range touches {
				id := tc.id()
				f.settle()
				claimsBefore := f.claimsIn(t, tc.claimer)
				if err := tc.touch(id, tc.claimer); err != nil {
					t.Fatalf("[DR8] %s: %v", tc.name, err)
				}
				want := handoffState{owner: tc.claimer}
				if tc.live {
					if got := liveState(t, f.mgr, id); got != want {
						t.Errorf("[DR8] %s: the live session is %+v, want %+v", tc.name, got, want)
					}
				}
				if got := storedState(t, f.store, id); got != want {
					t.Errorf("[DR8] %s: the stored record is %+v, want %+v", tc.name, got, want)
				}
				if handoffs {
					waitForReceipt(t, 2*time.Second, func() bool { return f.claimsIn(t, tc.claimer) == claimsBefore+1 })
					if got := f.claimsIn(t, tc.claimer); got != claimsBefore+1 {
						t.Errorf("[DR8] %s: the claimer's chain holds %d claim receipts, want %d", tc.name, got, claimsBefore+1)
					}
				} else {
					f.settle()
					if got := f.claimsIn(t, tc.claimer); got != 0 {
						t.Errorf("[DR8] %s: %d claim receipts with handoff receipts off, want 0", tc.name, got)
					}
				}
			}
			if !handoffs && len(f.transports) != 0 {
				t.Errorf("[DR8] the receipt transport was asked %d times with handoff receipts off", len(f.transports))
			}
		})
	}
}

// TestStoredDirectedReleaseRefusesNonTarget: a directed release that is not
// live refuses a non-target's reads and first touches in authorize's disk
// branch, and lets its target in (DR12).
func TestStoredDirectedReleaseRefusesNonTarget(t *testing.T) {
	f := newAudienceFixture(t)
	saveRecord(t, f.store, "stored-1", "", relB, "nonce-1")
	want := handoffState{target: relB, nonce: "nonce-1"}
	ctx := context.Background()
	refused := []struct {
		name string
		call func() error
	}{
		{"HistoryFor", func() error { _, err := f.mgr.HistoryFor("stored-1", relC); return err }},
		{"Authorize read", func() error { return f.mgr.Authorize("stored-1", relC, false) }},
		{"Authorize claim", func() error { return f.mgr.Authorize("stored-1", relC, true) }},
		{"Delete", func() error { return f.mgr.Delete(ctx, "stored-1", relC) }},
	}
	for _, r := range refused {
		if err := r.call(); !errors.Is(err, session.ErrForbidden) {
			t.Errorf("[DR12] %s by a non-target of a stored directed release: %v, want ErrForbidden", r.name, err)
		}
	}
	if got := storedState(t, f.store, "stored-1"); got != want {
		t.Errorf("[DR12] the stored record after the refused calls: %+v, want %+v", got, want)
	}
	if err := f.mgr.Authorize("stored-1", relB, false); err != nil {
		t.Errorf("[DR12] the target's read of its stored directed release: %v, want nil", err)
	}
}

// TestEmptyDeviceIDKeepsAccess: a daemon-internal caller with no device id
// keeps today's access to a directed release, live or stored, and is still
// refused an owned session (DR13).
func TestEmptyDeviceIDKeepsAccess(t *testing.T) {
	f := newAudienceFixture(t)
	id := f.releasedTo(t, relB)
	released := liveState(t, f.mgr, id)
	for _, claim := range []bool{false, true} {
		if err := f.mgr.Authorize(id, "", claim); err != nil {
			t.Errorf("[DR13] Authorize(claim=%v) of a directed release with no device id: %v, want nil", claim, err)
		}
	}
	if got := liveState(t, f.mgr, id); got != released {
		t.Errorf("[DR13] no device id changed the release: %+v, want %+v", got, released)
	}
	if !ownsInList(f.mgr, "", id) {
		t.Error("[DR13] ListFor with no device id leaves out a directed release")
	}

	saveRecord(t, f.store, "stored-1", "", relB, "nonce-1")
	for _, claim := range []bool{false, true} {
		if err := f.mgr.Authorize("stored-1", "", claim); err != nil {
			t.Errorf("[DR13] Authorize(claim=%v) of a stored directed release with no device id: %v, want nil", claim, err)
		}
	}
	if got, want := storedState(t, f.store, "stored-1"), (handoffState{target: relB, nonce: "nonce-1"}); got != want {
		t.Errorf("[DR13] no device id changed the stored release: %+v, want %+v", got, want)
	}

	owned, err := f.mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{Name: "owned"}, relA)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.mgr.Authorize(owned.ID, "", false); !errors.Is(err, session.ErrForbidden) {
		t.Errorf("[DR13] Authorize of an owned session with no device id: %v, want ErrForbidden as today", err)
	}

	asking, err := f.mgr.Create(context.Background(), provider.ID("permtest"), provider.StartOptions{}, relA)
	if err != nil {
		t.Fatal(err)
	}
	f.prov.lastSession().emitPermissionRequest("perm-1", "bash", "ls")
	waitForReceipt(t, 2*time.Second, func() bool { return asksOf(f.mgr, relA, asking.ID) == 1 })
	if got := asksOf(f.mgr, "", asking.ID); got != 0 {
		t.Errorf("[DR13] PendingAsks with no device id lists %d asks of an owned session, want 0 as today", got)
	}
	if _, err := f.mgr.Release(asking.ID, relA, relB); err != nil {
		t.Fatal(err)
	}
	if got := asksOf(f.mgr, "", asking.ID); got != 1 {
		t.Errorf("[DR13] PendingAsks with no device id lists %d asks of a directed release, want 1", got)
	}
}

// TestPreOwnershipRecordUnchanged: a session with no owner and no handoff
// nonce, live or stored, is seen by every device, and a first touch stamps the
// owner and fires no claim receipt (DR14).
func TestPreOwnershipRecordUnchanged(t *testing.T) {
	f := newReceiptAudience(t, true)
	ctx := context.Background()

	legacy, err := f.mgr.Create(ctx, provider.IDFake, provider.StartOptions{Name: "legacy"}, "")
	if err != nil {
		t.Fatal(err)
	}
	saveRecord(t, f.store, "stored-legacy", "", "", "")
	for _, id := range []string{legacy.ID, "stored-legacy"} {
		for _, dev := range []string{f.a, f.b, f.c} {
			if !ownsInList(f.mgr, dev, id) {
				t.Errorf("[DR14] %s does not see the pre-ownership session %s", dev, id)
			}
			if err := f.mgr.Authorize(id, dev, false); err != nil {
				t.Errorf("[DR14] %s's read of the pre-ownership session %s: %v, want nil", dev, id, err)
			}
		}
	}

	if err := f.mgr.Cancel(ctx, legacy.ID, f.c); err != nil {
		t.Fatalf("[DR14] the first touch of a live pre-ownership session: %v", err)
	}
	if got, want := liveState(t, f.mgr, legacy.ID), (handoffState{owner: f.c}); got != want {
		t.Errorf("[DR14] the live pre-ownership session after a first touch: %+v, want %+v", got, want)
	}
	if err := f.mgr.Authorize("stored-legacy", f.b, true); err != nil {
		t.Fatalf("[DR14] the first touch of a stored pre-ownership record: %v", err)
	}
	if got, want := storedState(t, f.store, "stored-legacy"), (handoffState{owner: f.b}); got != want {
		t.Errorf("[DR14] the stored pre-ownership record after a first touch: %+v, want %+v", got, want)
	}
	nothingWithin(500*time.Millisecond, func() bool {
		return len(f.transports) != 0 || len(f.chain(t, f.b)) != 0 || len(f.chain(t, f.c)) != 0
	})
	for _, dev := range []string{f.b, f.c} {
		if got := f.chain(t, dev); len(got) != 0 {
			t.Errorf("[DR14] a first touch of a pre-ownership session wrote receipts %v to %s's chain, want none", got, dev)
		}
	}
	if len(f.transports) != 0 {
		t.Errorf("[DR14] a first touch of a pre-ownership session asked for %d receipts, want none", len(f.transports))
	}
}

// resume sends what session.create sends for a known session: its id.
func resume(mgr *session.Manager, id, deviceID string) error {
	_, err := mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{LocalSessionID: id}, deviceID)
	return err
}

// TestCreateRefusesNonTargetOfLiveRelease: session.create naming a live
// directed release, from a device that is not its target, is refused and
// changes nothing (DR19, Amendment B D8).
func TestCreateRefusesNonTargetOfLiveRelease(t *testing.T) {
	f := newAudienceFixture(t)
	id := f.releasedTo(t, relB)
	before := liveState(t, f.mgr, id)
	for _, dev := range []string{relC, relA} {
		if err := resume(f.mgr, id, dev); !errors.Is(err, session.ErrForbidden) {
			t.Errorf("[DR19] session.create of a live release directed to %s, from %s: %v, want ErrForbidden", relB, dev, err)
		}
	}
	if got := liveState(t, f.mgr, id); got != before {
		t.Errorf("[DR19] the live release after the refused creates: %+v, want %+v", got, before)
	}
	if got := storedState(t, f.store, id); got != before {
		t.Errorf("[DR19] the stored record after the refused creates: %+v, want %+v", got, before)
	}
}

// TestCreateRefusesNonTargetOfStoredRelease: the same for a directed release
// that is not live (DR20, D8).
func TestCreateRefusesNonTargetOfStoredRelease(t *testing.T) {
	f := newAudienceFixture(t)
	saveRecord(t, f.store, "stored-1", "", relB, "nonce-1")
	if err := resume(f.mgr, "stored-1", relC); !errors.Is(err, session.ErrForbidden) {
		t.Errorf("[DR20] session.create of a stored release directed to %s, from %s: %v, want ErrForbidden", relB, relC, err)
	}
	if got, want := storedState(t, f.store, "stored-1"), (handoffState{target: relB, nonce: "nonce-1"}); got != want {
		t.Errorf("[DR20] the stored record after the refused create: %+v, want %+v", got, want)
	}
	if _, err := f.mgr.Get("stored-1"); !errors.Is(err, session.ErrNotLive) {
		t.Errorf("[DR20] the refused create left the session live: %v", err)
	}
}

// TestAdoptionRefusesNonTarget: session.create with an agent_session_id that
// resolves to a directed release, live or stored, is refused to a device that
// is not its target (DR21, D8).
func TestAdoptionRefusesNonTarget(t *testing.T) {
	f := newAudienceFixture(t)
	ctx := context.Background()
	id := f.releasedTo(t, relB)
	before := liveState(t, f.mgr, id)
	live, err := f.mgr.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.Save(session.Record{
		ID: "stored-1", Provider: provider.IDFake, Name: "stored", Status: "disconnected",
		AgentSessionID: "agent-stored", PendingHandoffTo: relB, HandoffNonce: "nonce-1",
	}); err != nil {
		t.Fatal(err)
	}
	// Adoption only resolves the id; the live and stored checks then refuse
	// (D8), so each failure also names DR19's or DR20's row, by design (0251
	// AD67).
	for agentID, rows := range map[string]string{live.AgentSessionID: "DR21,DR19", "agent-stored": "DR21,DR20"} {
		_, err := f.mgr.Create(ctx, provider.IDFake, provider.StartOptions{AgentSessionID: agentID}, relC)
		if !errors.Is(err, session.ErrForbidden) {
			t.Errorf("[%s] session.create adopting %q, a release directed to %s, from %s: %v, want ErrForbidden",
				rows, agentID, relB, relC, err)
		}
	}
	if got := liveState(t, f.mgr, id); got != before {
		t.Errorf("[DR21,DR19] the live release after the refused adoption: %+v, want %+v", got, before)
	}
	if got, want := storedState(t, f.store, "stored-1"), (handoffState{target: relB, nonce: "nonce-1"}); got != want {
		t.Errorf("[DR21,DR20] the stored release after the refused adoption: %+v, want %+v", got, want)
	}
}

// TestResumeOfAReleaseIsAClaim: session.create naming a released session, from
// its target or, for an open release, from any device, live or stored, is a
// claim: the caller owns it, the release is cleared and persisted, and the
// claim receipt fires when handoff receipts are on (DR22, D8).
func TestResumeOfAReleaseIsAClaim(t *testing.T) {
	for _, handoffs := range []bool{true, false} {
		t.Run(fmt.Sprintf("handoffs=%v", handoffs), func(t *testing.T) {
			f := newReceiptAudience(t, handoffs)
			cases := []struct {
				name, claimer string
				id            func() string
			}{
				{"the target resumes a live directed release", f.b, func() string { return f.releasedTo(t, f.b) }},
				{"another device resumes a live open release", f.c, func() string { return f.releasedTo(t, "") }},
				{"the target resumes a stored directed release", f.b, func() string {
					saveRecord(t, f.store, "stored-directed", "", f.b, "nonce-stored")
					return "stored-directed"
				}},
			}
			for _, tc := range cases {
				id := tc.id()
				nonce := storedState(t, f.store, id).nonce
				if nonce == "" {
					t.Fatalf("precondition: %s: the release carries a nonce", tc.name)
				}
				if err := resume(f.mgr, id, tc.claimer); err != nil {
					t.Fatalf("[DR22] %s: %v", tc.name, err)
				}
				want := handoffState{owner: tc.claimer}
				if got := liveState(t, f.mgr, id); got != want {
					t.Errorf("[DR22] %s: the live session is %+v, want %+v", tc.name, got, want)
				}
				if got := storedState(t, f.store, id); got != want {
					t.Errorf("[DR22] %s: the stored record is %+v, want %+v", tc.name, got, want)
				}
				claimed := func() bool { return f.hasClaimFor(t, tc.claimer, nonce) }
				if handoffs {
					waitForReceipt(t, 2*time.Second, claimed)
				} else if !nothingWithin(300*time.Millisecond, claimed) {
					t.Errorf("[DR22] %s: a claim receipt with handoff receipts off", tc.name)
				}
			}
			// An owned record that a first touch before MADR 0256 left with
			// its nonce is not a release: its owner's resume claims nothing.
			if err := f.store.Save(session.Record{
				ID: "owned-stale", Provider: provider.IDFake, Name: "owned-stale", Status: "disconnected",
				OwnerDeviceID: f.c, PendingHandoffTo: f.c, HandoffNonce: "nonce-stale",
			}); err != nil {
				t.Fatal(err)
			}
			claimsBefore := f.claimsIn(t, f.c)
			if err := resume(f.mgr, "owned-stale", f.c); err != nil {
				t.Fatalf("[DR22] the owner resumes its own session: %v", err)
			}
			if !nothingWithin(500*time.Millisecond, func() bool { return f.claimsIn(t, f.c) > claimsBefore }) {
				t.Errorf("[DR22] the owner's resume of its own session wrote a claim receipt, want none")
			}
			// A caller with no device id is let in, even to a directed release,
			// live or stored, and claims nothing (D5, D8): no receipt round
			// trip, and no receipt attempt that fails.
			directed := f.releasedTo(t, f.b)
			saveRecord(t, f.store, "stored-directed-2", "", f.b, "nonce-stored-2")
			if handoffs {
				// Every release receipt so far (cases one and two, and this
				// one) is in the releaser's chain, so no round trip is still
				// in flight when the channel is emptied.
				waitForReceipt(t, 2*time.Second, func() bool { return f.releasesIn(t, f.a) == 3 })
			}
			for len(f.transports) > 0 {
				<-f.transports
			}
			for _, id := range []string{directed, "stored-directed-2"} {
				if err := resume(f.mgr, id, ""); err != nil {
					t.Errorf("[DR22] a resume of directed release %s with no device id: %v, want it let in", id, err)
				}
			}
			if !nothingWithin(500*time.Millisecond, func() bool {
				return len(f.transports) > 0 || strings.Contains(f.log.String(), "receipt:")
			}) {
				t.Errorf("[DR22] a resume with no device id attempted a receipt: %d round trips; log %q",
					len(f.transports), f.log.String())
			}
		})
	}
}

// TestAgentSessionsListEmptyDeviceUnfiltered: a caller with no device id gets
// the provider's whole list, directed releases and owned sessions included
// (DR33, as DR13).
func TestAgentSessionsListEmptyDeviceUnfiltered(t *testing.T) {
	f := newAudienceFixture(t)
	directed := f.releasedTo(t, relB)
	owned, err := f.mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{Name: "s"}, relA)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.Save(session.Record{
		ID: "stored-1", Provider: provider.IDFake, Name: "stored-1", Status: "disconnected",
		AgentSessionID: "agent-stored", PendingHandoffTo: relB, HandoffNonce: "nonce-stored",
	}); err != nil {
		t.Fatal(err)
	}
	native := []provider.AgentSessionMeta{{ID: directed}, {ID: owned.ID}, {ID: "agent-stored"}, {ID: "agent-free"}}
	got, err := f.mgr.VisibleAgentSessions(provider.IDFake, "", native)
	if err != nil {
		t.Fatalf("[DR33] VisibleAgentSessions with no device id: %v", err)
	}
	if len(got) != len(native) {
		t.Errorf("[DR33] VisibleAgentSessions with no device id kept %d of %d native sessions, want all: %+v", len(got), len(native), got)
	}
}

// TestAgentSessionsListResolvesAsAdoptionDoes: when two stored records carry
// the same agent session id, the native session follows the first in the
// store's listing, the one adoption resolves it to, so a directed release
// listed first stays hidden from a non-target (DR30).
func TestAgentSessionsListResolvesAsAdoptionDoes(t *testing.T) {
	f := newAudienceFixture(t)
	for _, rec := range []session.Record{
		{ID: "rec-1", PendingHandoffTo: relB, HandoffNonce: "nonce-1"},
		{ID: "rec-2", OwnerDeviceID: relC},
	} {
		rec.Provider, rec.Name, rec.Status, rec.AgentSessionID = provider.IDFake, rec.ID, "disconnected", "agent-dup"
		if err := f.store.Save(rec); err != nil {
			t.Fatal(err)
		}
	}
	if rec, ok := f.store.ResolveAgentSession(provider.IDFake, "agent-dup"); !ok || rec.ID != "rec-1" {
		t.Fatalf("precondition: adoption resolves agent-dup to %q, %v; want rec-1", rec.ID, ok)
	}
	got, err := f.mgr.VisibleAgentSessions(provider.IDFake, relC, []provider.AgentSessionMeta{{ID: "agent-dup"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("[DR30] device-c is shown agent-dup, whose first record is a release directed to device-b: %+v", got)
	}
}

// TestAgentSessionsListMatchesWithinTheProvider: a native session is matched
// only to daemon sessions of its own provider, as adoption matches it, so
// another provider's session with the same agent session id, live or stored,
// does not hide it (DR31).
func TestAgentSessionsListMatchesWithinTheProvider(t *testing.T) {
	f := newAudienceFixture(t)
	other, err := f.mgr.Create(context.Background(), provider.ID("permtest"), provider.StartOptions{}, relA)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.Save(session.Record{
		ID: "stored-perm", Provider: provider.ID("permtest"), Name: "stored-perm", Status: "disconnected",
		AgentSessionID: "agent-perm", AgentSessionAliases: []string{"agent-perm-old"},
		PendingHandoffTo: relB, HandoffNonce: "nonce-perm",
	}); err != nil {
		t.Fatal(err)
	}
	native := []provider.AgentSessionMeta{{ID: other.AgentSessionID}, {ID: "agent-perm"}, {ID: "agent-perm-old"}}
	got, err := f.mgr.VisibleAgentSessions(provider.IDFake, relC, native)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, s := range got {
		listed[s.ID] = true
	}
	for _, s := range native {
		if !listed[s.ID] {
			t.Errorf("[DR31] the fake provider's native session %q is hidden by another provider's session", s.ID)
		}
	}
}

// TestAgentSessionsListMatchOrder: when the match sources disagree, a live
// entry decides over a stored record of another session, and a record's own
// agent session id over another record's alias, as adoption resolves them
// (DR40).
func TestAgentSessionsListMatchOrder(t *testing.T) {
	f := newAudienceFixture(t)
	live, err := f.mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{Name: "s"}, relC)
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range []session.Record{
		// Another session's record that also carries the live entry's id. Its
		// id sorts before the live session's own record, so the stored match
		// is this one and the two sources disagree.
		{ID: "00000000-0000-0000-0000-000000000000", AgentSessionID: live.AgentSessionID, PendingHandoffTo: relB, HandoffNonce: "nonce-stale"},
		// X as one record's own id, released to device-b ...
		{ID: "rec-exact", AgentSessionID: "agent-x", PendingHandoffTo: relB, HandoffNonce: "nonce-exact"},
		// ... and as another record's alias, owned by device-c.
		{ID: "rec-alias", AgentSessionID: "agent-y", AgentSessionAliases: []string{"agent-x"}, OwnerDeviceID: relC},
	} {
		rec.Provider, rec.Name, rec.Status = provider.IDFake, rec.ID, "disconnected"
		if err := f.store.Save(rec); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.mgr.VisibleAgentSessions(provider.IDFake, relC,
		[]provider.AgentSessionMeta{{ID: live.AgentSessionID}, {ID: "agent-x"}})
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, s := range got {
		listed[s.ID] = true
	}
	if !listed[live.AgentSessionID] {
		t.Errorf("[DR40] device-c is not shown its live session: another session's stored record decided over the live entry")
	}
	if listed["agent-x"] {
		t.Errorf("[DR40] device-c is shown agent-x: another record's alias decided over the record whose own id it is")
	}
}

package ws_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/maccavelli/magic-cli-remote/internal/auth"
	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/protocol"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/fake"
	"github.com/maccavelli/magic-cli-remote/internal/session"
	"github.com/maccavelli/magic-cli-remote/internal/testexec"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
	"github.com/maccavelli/magic-cli-remote/internal/ws"
)

// MADR 0256: a directed release's events, terminal output and resume window
// reach its target only; an open release reaches every device; revoking the
// target opens the release. Each failure names its row, as go-shared's
// plant.py reads it.

// syncBuffer is a log sink that is safe for concurrent writes.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// audienceHarness is a server with three paired devices, a, b and c, over a
// store-backed session manager whose events reach the wire only through the
// test's own broadcasts.
type audienceHarness struct {
	srv    *ws.Server
	mgr    *session.Manager
	store  *session.Store
	dir    string
	auth   *auth.Store
	url    string
	log    *syncBuffer
	ids    map[string]string
	tokens map[string]string
}

var audienceDevices = []string{"a", "b", "c"}

func newAudienceHarness(t *testing.T) *audienceHarness {
	t.Helper()
	return newAudienceHarnessWith(t, fake.New())
}

// newAudienceHarnessWith builds the harness over prov, which takes the fake
// provider's id.
func newAudienceHarnessWith(t *testing.T, prov provider.Provider) *audienceHarness {
	wiretest.Track(t)
	t.Helper()
	dir := t.TempDir()
	as, err := auth.OpenStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := &audienceHarness{auth: as, dir: dir, log: &syncBuffer{}, ids: map[string]string{}, tokens: map[string]string{}}
	for _, name := range audienceDevices {
		dev, token, err := as.Create("phone-" + name)
		if err != nil {
			t.Fatal(err)
		}
		h.ids[name], h.tokens[name] = dev.ID, token
	}
	if h.store, err = session.OpenStore(dir); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(prov)
	h.mgr = session.NewManager(reg, h.store, slog.New(slog.NewTextHandler(h.log, nil)), nil)
	t.Cleanup(func() { h.mgr.CloseAll(context.Background()) })
	h.srv = ws.New(ws.Options{
		Store:              as,
		Sessions:           h.mgr,
		Registry:           reg,
		RequireDeviceToken: true,
		Version:            "test",
		ListenAddr:         "127.0.0.1:0",
		ResumeWindow:       120 * time.Second,
		Log:                slog.New(slog.NewTextHandler(h.log, nil)),
	})
	ts := httptest.NewServer(h.srv.Handler())
	t.Cleanup(ts.Close)
	h.url = "ws" + ts.URL[len("http"):] + "/v1/ws"
	return h
}

// connect authenticates a device over protocol v2, offering the Codex surface
// when codex is set.
func (h *audienceHarness) connect(ctx context.Context, t *testing.T, name string, codex bool) *websocket.Conn {
	t.Helper()
	conn := dialNegotiation(ctx, t, h.url)
	surface := 0
	if codex {
		surface = 1
	}
	env, _ := protocol.NewEnvelope(protocol.TypeAuth, "auth-"+name, protocol.AuthPayload{Wire: stamp(),
		Token: h.tokens[name], Protocols: []int{1, 2}, CodexSurfaceVersion: surface,
	})
	writeEnv(ctx, t, conn, env)
	readUntil(ctx, t, conn, protocol.TypeAuthOK)
	return conn
}

func (h *audienceHarness) connectAll(ctx context.Context, t *testing.T, codex bool) map[string]*websocket.Conn {
	t.Helper()
	conns := map[string]*websocket.Conn{}
	for _, name := range audienceDevices {
		conns[name] = h.connect(ctx, t, name, codex)
	}
	return conns
}

// ownedByA creates a fake session owned by device a.
func (h *audienceHarness) ownedByA(t *testing.T) string {
	t.Helper()
	meta, err := h.mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{Name: "s"}, h.ids["a"])
	if err != nil {
		t.Fatal(err)
	}
	return meta.ID
}

// release has device a release its session to the named device, or openly
// when target is empty.
func (h *audienceHarness) release(t *testing.T, id, target string) {
	t.Helper()
	if _, err := h.mgr.Release(id, h.ids["a"], h.ids[target]); err != nil {
		t.Fatal(err)
	}
}

func (h *audienceHarness) chunk(id, text string) event.Event {
	return event.Event{Type: event.TypeAssistantChunk, SessionID: id, Text: text}
}

// received sends session.list on conn and returns every frame that arrived
// before its reply. A connection's frames leave in the order they were queued,
// so whatever was broadcast to it before this call has arrived by its end.
func received(ctx context.Context, t *testing.T, conn *websocket.Conn, reqID string) []protocol.Envelope {
	t.Helper()
	list, _ := protocol.NewEnvelope(protocol.TypeSessionList, reqID, struct{}{})
	writeEnv(ctx, t, conn, list)
	var frames []protocol.Envelope
	for {
		env := readEnv(ctx, t, conn)
		if env.ID == reqID {
			return frames
		}
		frames = append(frames, env)
	}
}

// eventTexts returns the text of each event frame for sessionID.
func eventTexts(t *testing.T, frames []protocol.Envelope, sessionID string) []string {
	t.Helper()
	var out []string
	for _, env := range frames {
		if env.Type != protocol.TypeEvent {
			continue
		}
		var p protocol.EventPayload
		if err := json.Unmarshal(env.Payload, &p); err != nil {
			t.Fatal(err)
		}
		if p.Event.SessionID == sessionID {
			out = append(out, p.Event.Text)
		}
	}
	return out
}

// terminalChunks returns the data of each codex.terminal.output frame for
// sessionID.
func terminalChunks(t *testing.T, frames []protocol.Envelope, sessionID string) []string {
	t.Helper()
	var out []string
	for _, env := range frames {
		if env.Type != protocol.TypeCodexTerminalOutput {
			continue
		}
		var p protocol.CodexTerminalOutputPayload
		if err := json.Unmarshal(env.Payload, &p); err != nil {
			t.Fatal(err)
		}
		if p.SessionID == sessionID {
			out = append(out, string(p.Output.Data))
		}
	}
	return out
}

// checkAudience fails row's test unless exactly the devices in want received
// text among the events of sessionID.
func checkAudience(ctx context.Context, t *testing.T, row string, conns map[string]*websocket.Conn, sessionID, text string, want ...string) {
	t.Helper()
	for _, name := range audienceDevices {
		conn, ok := conns[name]
		if !ok {
			continue
		}
		got := slices.Contains(eventTexts(t, received(ctx, t, conn, "barrier-"+name), sessionID), text)
		if wanted := slices.Contains(want, name); got != wanted {
			t.Errorf("[%s] device %s received %q: %v, want %v", row, name, text, got, wanted)
		}
	}
}

// TestDirectedReleaseEventsReachTargetOnly: a directed release's live event
// reaches its target, not the releasing device or any other (DR1).
func TestDirectedReleaseEventsReachTargetOnly(t *testing.T) {
	h := newAudienceHarness(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conns := h.connectAll(ctx, t, false)
	id := h.ownedByA(t)
	h.release(t, id, "b")
	h.srv.BroadcastEvent(h.chunk(id, "after-release"))
	// A straggler for a directed release that is only stored: its audience
	// comes from the record (Audience), and is still the target alone.
	h.saveStoredRelease(t, "stored-1", "b")
	h.srv.BroadcastEvent(h.chunk("stored-1", "stored-straggler"))
	for _, name := range audienceDevices {
		frames := received(ctx, t, conns[name], "barrier-"+name)
		want := name == "b"
		if got := slices.Contains(eventTexts(t, frames, id), "after-release"); got != want {
			t.Errorf("[DR1] device %s received %q: %v, want %v", name, "after-release", got, want)
		}
		if got := slices.Contains(eventTexts(t, frames, "stored-1"), "stored-straggler"); got != want {
			t.Errorf("[DR1] device %s received a stored directed release's event: %v, want %v", name, got, want)
		}
	}
}

// TestOpenReleaseEventsReachEveryDevice: an open release's live event reaches
// every authed device, the releasing device included (DR2).
func TestOpenReleaseEventsReachEveryDevice(t *testing.T) {
	h := newAudienceHarness(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conns := h.connectAll(ctx, t, false)
	id := h.ownedByA(t)
	h.release(t, id, "")
	h.srv.BroadcastEvent(h.chunk(id, "after-release"))
	checkAudience(ctx, t, "DR2", conns, id, "after-release", "a", "b", "c")
}

// TestDirectedReleaseTerminalOutputTargetOnly: a directed release's Codex
// terminal output reaches its target's Codex connection only (DR3).
func TestDirectedReleaseTerminalOutputTargetOnly(t *testing.T) {
	h := newAudienceHarness(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conns := h.connectAll(ctx, t, true)
	id := h.ownedByA(t)
	h.release(t, id, "b")
	h.srv.BroadcastCodexTerminalOutput(id, provider.TerminalOutput{
		TerminalID: "term-1", Sequence: 1, Stream: "stdout", Data: []byte("after-release"),
	})
	// A session the daemon does not know has no audience at all.
	h.srv.BroadcastCodexTerminalOutput("no-such-session", provider.TerminalOutput{
		TerminalID: "term-1", Sequence: 1, Stream: "stdout", Data: []byte("unknown"),
	})
	for _, name := range audienceDevices {
		frames := received(ctx, t, conns[name], "barrier-"+name)
		got := slices.Contains(terminalChunks(t, frames, id), "after-release")
		if want := name == "b"; got != want {
			t.Errorf("[DR3] device %s received the directed release's terminal output: %v, want %v", name, got, want)
		}
		if unknown := terminalChunks(t, frames, "no-such-session"); len(unknown) != 0 {
			t.Errorf("[DR3] device %s received terminal output of an unknown session: %v", name, unknown)
		}
	}
}

// TestResumeWindowsFollowAudience: after a directed release, a resume by the
// target gets the session's retained-seq window and a resume by any other
// device, the releasing one included, gets none (DR4).
func TestResumeWindowsFollowAudience(t *testing.T) {
	h := newAudienceHarness(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	id := h.ownedByA(t)
	if err := h.mgr.Prompt(ctx, id, "hi", nil, h.ids["a"]); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; {
		if _, latest := h.mgr.SeqBounds(id); latest > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("precondition: the session never retained an event")
		}
		time.Sleep(5 * time.Millisecond)
	}
	resumeTokens := map[string]string{}
	for _, name := range audienceDevices {
		conn := dialNegotiation(ctx, t, h.url)
		resumeTokens[name] = authV2(ctx, t, conn, h.tokens[name], nil, 0).ResumeToken
		_ = conn.Close(websocket.StatusNormalClosure, "backgrounded")
	}
	h.release(t, id, "b")
	for _, name := range audienceDevices {
		conn := dialNegotiation(ctx, t, h.url)
		ok := authV2(ctx, t, conn, h.tokens[name], &protocol.AuthResumePayload{
			Token: resumeTokens[name], Sessions: map[string]uint64{id: 0},
		}, 0)
		if ok.ResumeFailed || ok.Resumed == nil {
			t.Fatalf("precondition: device %s's resume failed", name)
		}
		_, got := ok.Resumed.Sessions[id]
		if want := name == "b"; got != want {
			t.Errorf("[DR4] device %s's resume carries the directed release's window: %v, want %v", name, got, want)
		}
	}
}

// TestClaimedSessionEventsReachOwnerOnly: once the target claims, the release
// is gone and every later event reaches the new owner only (DR9).
func TestClaimedSessionEventsReachOwnerOnly(t *testing.T) {
	h := newAudienceHarness(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conns := h.connectAll(ctx, t, false)
	id := h.ownedByA(t)
	h.release(t, id, "b")
	if _, err := h.mgr.Claim(id, h.ids["b"]); err != nil {
		t.Fatal(err)
	}
	meta, err := h.mgr.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	if meta.OwnerDeviceID != h.ids["b"] || meta.PendingHandoffTo != "" || meta.HandoffNonce != "" {
		t.Errorf("[DR9] after the claim: owner %q, pending %q, nonce %q; want owner b and no release",
			meta.OwnerDeviceID, meta.PendingHandoffTo, meta.HandoffNonce)
	}
	h.srv.BroadcastEvent(h.chunk(id, "after-claim"))
	checkAudience(ctx, t, "DR9", conns, id, "after-claim", "b")
}

// TestNoEventToNonTargetAfterRelease: events broadcast while a release runs
// may still reach the owner, but none broadcast after Release returns reaches
// a device other than the target (DR11, D4).
func TestNoEventToNonTargetAfterRelease(t *testing.T) {
	h := newAudienceHarness(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conns := h.connectAll(ctx, t, false)
	id := h.ownedByA(t)

	var sent atomic.Int64
	broadcast := func() {
		n := sent.Add(1)
		h.srv.BroadcastEvent(h.chunk(id, strconv.FormatInt(n, 10)))
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 300 {
			select {
			case <-stop:
				return
			default:
			}
			broadcast()
			time.Sleep(100 * time.Microsecond)
		}
	}()
	for sent.Load() < 20 {
		time.Sleep(time.Millisecond)
	}
	h.release(t, id, "b")
	mark := sent.Load() // every event numbered above this was numbered after Release returned
	for range 5 {
		broadcast()
	}
	close(stop)
	<-done

	for _, name := range audienceDevices {
		after := 0
		for _, text := range eventTexts(t, received(ctx, t, conns[name], "barrier-"+name), id) {
			n, err := strconv.ParseInt(text, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			if n > mark {
				after++
			}
		}
		if name == "b" && after == 0 {
			t.Errorf("[DR11] the target received none of the events broadcast after Release returned")
		}
		// A non-target receiving a post-release event is DR1's leak too, so
		// this failure names both rows, by design (0251 AD67).
		if name != "b" && after != 0 {
			t.Errorf("[DR11,DR1] device %s received %d events broadcast after Release returned, want 0", name, after)
		}
	}
}

// pairWithCert pairs a device presenting cert and returns its device id.
func pairWithCert(ctx context.Context, t *testing.T, ts *httptest.Server, codes *auth.PairCodeStore, name string, cert *tls.Certificate) string {
	t.Helper()
	code, err := codes.Create(name, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	conn := dialWSS(ctx, t, ts, cert)
	claim, _ := protocol.NewEnvelope(protocol.TypePairClaim, "pair-"+name, protocol.PairClaimPayload{Wire: stamp(), Code: code.Display})
	writeEnv(ctx, t, conn, claim)
	got := readEnv(ctx, t, conn)
	if got.Type != protocol.TypePairOK {
		t.Fatalf("%s pair: want pair_ok got %s payload=%s", name, got.Type, string(got.Payload))
	}
	var ok protocol.PairOKPayload
	if err := json.Unmarshal(got.Payload, &ok); err != nil {
		t.Fatal(err)
	}
	return ok.DeviceID
}

// openedLines counts the log lines that say sessionID's directed release was
// opened.
func openedLines(log, sessionID string) int {
	n := 0
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "directed release opened") && strings.Contains(line, sessionID) {
			n++
		}
	}
	return n
}

// TestRevokeOpensDirectedReleases: when a running daemon hears that a
// directed release's target is revoked, the release becomes open: the target
// is cleared and persisted, the nonce is kept, one log line names the
// session, and every device then gets its events (DR16, D7).
func TestRevokeOpensDirectedReleases(t *testing.T) {
	t.Run("DisconnectDevices", func(t *testing.T) {
		h := newAudienceHarness(t)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		conns := h.connectAll(ctx, t, false)
		id := h.ownedByA(t)
		h.release(t, id, "b")
		nonce := func() string { m, _ := h.mgr.Get(id); return m.HandoffNonce }()
		toC := h.ownedByA(t)
		h.release(t, toC, "c")
		if err := h.store.Save(session.Record{
			ID: "stored-1", Provider: provider.IDFake, Name: "stored", Status: "disconnected",
			PendingHandoffTo: h.ids["b"], HandoffNonce: "nonce-stored",
		}); err != nil {
			t.Fatal(err)
		}

		if _, err := h.auth.Revoke(h.ids["b"]); err != nil {
			t.Fatal(err)
		}
		h.srv.DisconnectDevices([]string{h.ids["b"]})
		h.srv.WaitSweeps() // the sweep runs after the reply (D12)
		delete(conns, "b")

		live, err := h.mgr.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if live.OwnerDeviceID != "" || live.PendingHandoffTo != "" || live.HandoffNonce != nonce {
			t.Errorf("[DR16] the live release after its target's revocation: owner %q, pending %q, nonce %q; want open with nonce %q",
				live.OwnerDeviceID, live.PendingHandoffTo, live.HandoffNonce, nonce)
		}
		for sid, wantNonce := range map[string]string{id: nonce, "stored-1": "nonce-stored"} {
			rec, err := h.store.Get(sid)
			if err != nil {
				t.Fatal(err)
			}
			if rec.OwnerDeviceID != "" || rec.PendingHandoffTo != "" || rec.HandoffNonce != wantNonce {
				t.Errorf("[DR16] the stored record %s after its target's revocation: owner %q, pending %q, nonce %q; want open with nonce %q",
					sid, rec.OwnerDeviceID, rec.PendingHandoffTo, rec.HandoffNonce, wantNonce)
			}
			if got := openedLines(h.log.String(), sid); got != 1 {
				t.Errorf("[DR16] %d log lines say %s's release was opened, want 1", got, sid)
			}
		}
		if other, err := h.mgr.Get(toC); err != nil || other.PendingHandoffTo != h.ids["c"] {
			t.Errorf("[DR16] a release directed to another device: %+v, %v; want it still directed to c", other, err)
		}
		// Once open, the release reaches every device: DR2's rule, which D7
		// names, so this failure names both rows, by design (0251 AD67).
		h.srv.BroadcastEvent(h.chunk(id, "after-revoke"))
		checkAudience(ctx, t, "DR16,DR2", conns, id, "after-revoke", "a", "c")
	})

	t.Run("re-pair", func(t *testing.T) {
		wiretest.Track(t)
		dir := t.TempDir()
		as, err := auth.OpenStore(filepath.Join(dir, "devices.json"))
		if err != nil {
			t.Fatal(err)
		}
		codes, err := auth.OpenPairCodeStore(filepath.Join(dir, "pair_codes.json"))
		if err != nil {
			t.Fatal(err)
		}
		reg := provider.NewRegistry()
		reg.Register(fake.New())
		mgr := session.NewManager(reg, nil, nil, nil)
		t.Cleanup(func() { mgr.CloseAll(context.Background()) })
		srv := ws.New(ws.Options{
			Store: as, PairCodes: codes, Sessions: mgr, Registry: reg,
			RequireDeviceToken: true, RequireClientKey: true, Version: "test",
		})
		ts := startTLS(t, srv)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		certA, _ := genClientCert(t)
		certB, _ := genClientCert(t)
		devA := pairWithCert(ctx, t, ts, codes, "phone-a", &certA)
		devB := pairWithCert(ctx, t, ts, codes, "phone-b", &certB)
		meta, err := mgr.Create(ctx, provider.IDFake, provider.StartOptions{Name: "s"}, devA)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := mgr.Release(meta.ID, devA, devB); err != nil {
			t.Fatal(err)
		}
		if again := pairWithCert(ctx, t, ts, codes, "phone-b", &certB); again == devB {
			t.Fatal("precondition: a re-pair makes a new device row")
		}
		srv.WaitSweeps() // the sweep runs after the reply (D12)
		got, err := mgr.Get(meta.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.PendingHandoffTo != "" || got.HandoffNonce == "" {
			t.Errorf("[DR16] after the target re-paired: pending %q, nonce %q; want open with the nonce kept",
				got.PendingHandoffTo, got.HandoffNonce)
		}
	})

	t.Run("persist first", func(t *testing.T) {
		testexec.SkipIfNoPOSIXModes(t)
		h := newAudienceHarness(t)
		id := h.ownedByA(t)
		h.release(t, id, "b")
		h.saveStoredRelease(t, "stored-1", "b")
		root := filepath.Join(h.dir, "sessions")
		freeze(t, 0o555, filepath.Join(root, id), filepath.Join(root, "stored-1"), root)
		h.srv.DisconnectDevices([]string{h.ids["b"]})
		h.srv.WaitSweeps() // the sweep runs after the reply (D12)
		got, err := h.mgr.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if got.PendingHandoffTo != h.ids["b"] {
			t.Errorf("[DR16] a live release whose record could not be written: pending %q, want it still directed to b", got.PendingHandoffTo)
		}
		if rec, err := h.store.Get("stored-1"); err != nil || rec.PendingHandoffTo != h.ids["b"] {
			t.Errorf("[DR16] a stored release whose record could not be written: %+v, %v; want it still directed to b", rec, err)
		}
		for _, sid := range []string{id, "stored-1"} {
			if n := openedLines(h.log.String(), sid); n != 0 {
				t.Errorf("[DR16] %d log lines say the unwritten release %s was opened, want 0", n, sid)
			}
		}
		if n := strings.Count(h.log.String(), "could not persist the opening of a directed release"); n != 2 {
			t.Errorf("[DR16] %d warnings that an opening could not be written, want 2", n)
		}
	})

	t.Run("records not listable", func(t *testing.T) {
		testexec.SkipIfNoPOSIXModes(t)
		h := newAudienceHarness(t)
		id := h.ownedByA(t)
		h.release(t, id, "b")
		h.saveStoredRelease(t, "stored-1", "b")
		// Writable and searchable, not readable: records can be written by
		// path, but the store cannot list them.
		freeze(t, 0o300, filepath.Join(h.dir, "sessions"))
		// The sweep itself, not its wiring into DisconnectDevices (DR16's).
		h.mgr.OpenReleasesNaming([]string{h.ids["b"]})
		if got, err := h.mgr.Get(id); err != nil || got.PendingHandoffTo != "" {
			t.Errorf("[DR24] a live release with the records unlistable: %+v, %v; want it opened", got, err)
		}
		if !strings.Contains(h.log.String(), "could not list session records") {
			t.Error("[DR24] no warning that the session records could not be listed")
		}
		freeze(t, 0o700, filepath.Join(h.dir, "sessions"))
		if rec, err := h.store.Get("stored-1"); err != nil || rec.PendingHandoffTo != h.ids["b"] {
			t.Errorf("[DR24] an unlisted stored release: %+v, %v; want it still directed to b", rec, err)
		}
	})
}

// saveStoredRelease writes the record of a session that is not live, released
// by device a to the named device.
func (h *audienceHarness) saveStoredRelease(t *testing.T, id, target string) {
	t.Helper()
	if err := h.store.Save(session.Record{
		ID: id, Provider: provider.IDFake, Name: id, Status: "disconnected",
		PendingHandoffTo: h.ids[target], HandoffNonce: "nonce-" + id,
	}); err != nil {
		t.Fatal(err)
	}
}

// freeze sets dirs to mode and restores them to 0o700 when the test ends.
func freeze(t *testing.T, mode os.FileMode, dirs ...string) {
	t.Helper()
	for _, dir := range dirs {
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	}
}

// TestResumeSkipsAnOrphanTranscript: a resume naming a session whose
// transcript is on disk with no record gets no window for it. Its owner is
// unknown, so it is not a session the device may see (DR35).
func TestResumeSkipsAnOrphanTranscript(t *testing.T) {
	h := newAudienceHarness(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := h.store.SaveHistory("orphan-1", []event.Event{{Type: event.TypeAssistantChunk, SessionID: "orphan-1", Seq: 5}}, nil); err != nil {
		t.Fatal(err)
	}
	if _, latest := h.mgr.SeqBounds("orphan-1"); latest == 0 {
		t.Fatal("precondition: the orphan transcript has no retained seq")
	}
	conn := dialNegotiation(ctx, t, h.url)
	token := authV2(ctx, t, conn, h.tokens["c"], nil, 0).ResumeToken
	_ = conn.Close(websocket.StatusNormalClosure, "backgrounded")
	conn = dialNegotiation(ctx, t, h.url)
	ok := authV2(ctx, t, conn, h.tokens["c"], &protocol.AuthResumePayload{
		Token: token, Sessions: map[string]uint64{"orphan-1": 0},
	}, 0)
	if ok.ResumeFailed || ok.Resumed == nil {
		t.Fatal("precondition: device c's resume failed")
	}
	if w, got := ok.Resumed.Sessions["orphan-1"]; got {
		t.Errorf("[DR35] device c's resume carries an orphan transcript's window %+v, want none", w)
	}
}

// TestCreateOfALiveReleaseIgnoresAStaleRecord: the target's session.create of
// a live directed release is let in even when the stored record is stale and
// still names the releasing owner, as a late debounced flush can leave it.
// The live entry decides (DR37).
func TestCreateOfALiveReleaseIgnoresAStaleRecord(t *testing.T) {
	h := newAudienceHarness(t)
	id := h.ownedByA(t)
	h.release(t, id, "b")
	rec, err := h.store.Get(id)
	if err != nil {
		t.Fatal(err)
	}
	rec.OwnerDeviceID, rec.PendingHandoffTo = h.ids["a"], ""
	if err := h.store.Save(rec); err != nil {
		t.Fatal(err)
	}
	meta, err := h.mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{LocalSessionID: id}, h.ids["b"])
	if err != nil || meta.OwnerDeviceID != h.ids["b"] {
		t.Errorf("[DR37] the target's session.create of a live release with a stale record: owner %q, %v; want owned by b",
			meta.OwnerDeviceID, err)
	}
}

// blockingFake is the fake provider whose Start, for one session id, holds the
// per-session lock as a slow provider start does, until the test releases it,
// and then fails, so the stored record is left as it was.
type blockingFake struct {
	*fake.Provider
	block   string
	started chan struct{}
	release chan struct{}
}

func newBlockingFake(block string) *blockingFake {
	return &blockingFake{Provider: fake.New(), block: block, started: make(chan struct{}), release: make(chan struct{})}
}

func (p *blockingFake) Start(ctx context.Context, opts provider.StartOptions) (provider.Session, error) {
	if opts.LocalSessionID != p.block {
		return p.Provider.Start(ctx, opts)
	}
	close(p.started)
	<-p.release
	return nil, errors.New("start refused by the test")
}

// sweepBlocked builds a harness whose stored release "stored-1", directed to
// b, has its per-session lock held by b's resume inside a provider start. It
// returns the harness, the provider, and the resume's result.
func sweepBlocked(t *testing.T) (*audienceHarness, *blockingFake, chan error) {
	t.Helper()
	bf := newBlockingFake("stored-1")
	h := newAudienceHarnessWith(t, bf)
	h.saveStoredRelease(t, "stored-1", "b")
	resumed := make(chan error, 1)
	go func() {
		_, err := h.mgr.Create(context.Background(), provider.IDFake, provider.StartOptions{LocalSessionID: "stored-1"}, h.ids["b"])
		resumed <- err
	}()
	select {
	case <-bf.started:
	case <-time.After(5 * time.Second):
		t.Fatal("precondition: the resume never reached the provider's start")
	}
	return h, bf, resumed
}

// unblock lets the held start fail and waits for the resume to return.
func unblock(t *testing.T, bf *blockingFake, resumed chan error) {
	t.Helper()
	close(bf.release)
	select {
	case err := <-resumed:
		if err == nil {
			t.Fatal("precondition: the held resume succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("precondition: the held resume never returned")
	}
}

// revokeB revokes device b on a goroutine. It reports whether
// DisconnectDevices returned within the admin socket's 2 s deadline; replied
// is closed when it returns.
func revokeB(h *audienceHarness) (replied chan struct{}, inTime bool) {
	replied = make(chan struct{})
	go func() {
		h.srv.DisconnectDevices([]string{h.ids["b"]})
		close(replied)
	}()
	select {
	case <-replied:
		return replied, true
	case <-time.After(2 * time.Second):
		return replied, false
	}
}

// TestRevokeRepliesBeforeTheSweep: DisconnectDevices returns the count while
// the release sweep is still waiting on a session's lock, so the admin
// socket's 2 s reply and a re-pair's reply never wait on it; the release opens
// once the lock is free, and a panic in the sweep is logged and contained
// (DR41, D12).
func TestRevokeRepliesBeforeTheSweep(t *testing.T) {
	t.Run("replies first", func(t *testing.T) {
		h, bf, resumed := sweepBlocked(t)
		replied, inTime := revokeB(h)
		if !inTime {
			t.Error("[DR41] DisconnectDevices waited on the release sweep past the admin socket's 2 s deadline")
		}
		unblock(t, bf, resumed)
		<-replied
		h.srv.WaitSweeps()
		// That the sweep opens the release at all is DR16's rule, so this
		// failure names both rows, by design (0251 AD67); so do the two below.
		if rec, err := h.store.Get("stored-1"); err != nil || rec.PendingHandoffTo != "" {
			t.Errorf("[DR41,DR16] the release once its lock was free: pending %q, %v; want opened", rec.PendingHandoffTo, err)
		}
	})

	t.Run("a panic is contained", func(t *testing.T) {
		restore := ws.SetOpenReleasesNamingForTest(func(*session.Manager, []string) int { panic("sweep panic for the test") })
		defer restore()
		h := newAudienceHarness(t)
		h.srv.DisconnectDevices([]string{h.ids["b"]})
		h.srv.WaitSweeps()
		if !strings.Contains(h.log.String(), "revocation sweep panic") {
			t.Errorf("[DR41,DR16] no log line for a panic in the release sweep; log %q", h.log.String())
		}
	})
}

// TestShutdownWaitsForTheRevocationSweep: CloseClients waits for a release
// sweep in flight, up to its bound, and a revocation heard after shutdown
// began starts none; DR18 opens what is left at the next start (DR42, D12).
func TestShutdownWaitsForTheRevocationSweep(t *testing.T) {
	// Without D12's reply-first sweep there is no sweep in flight to wait for,
	// so that failure names DR41 as well, by design (0251 AD67).
	t.Run("waits", func(t *testing.T) {
		h, bf, resumed := sweepBlocked(t)
		if replied, inTime := revokeB(h); !inTime {
			t.Error("[DR42,DR41] DisconnectDevices waited on the release sweep")
			unblock(t, bf, resumed)
			<-replied
			return
		}
		closed := make(chan struct{})
		go func() {
			h.srv.CloseClients()
			close(closed)
		}()
		select {
		case <-closed:
			// Without DR16's sweep nothing is in flight; both rows, by design.
			t.Error("[DR42,DR16] CloseClients returned while a release sweep was in flight")
		case <-time.After(300 * time.Millisecond):
		}
		unblock(t, bf, resumed)
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			t.Fatal("[DR42] CloseClients never returned after the sweep could finish")
		}
		if rec, err := h.store.Get("stored-1"); err != nil || rec.PendingHandoffTo != "" {
			t.Errorf("[DR42,DR16] the release when CloseClients returned: pending %q, %v; want opened", rec.PendingHandoffTo, err)
		}
	})

	t.Run("bounded", func(t *testing.T) {
		restore := ws.SetSweepDrainTimeoutForTest(100 * time.Millisecond)
		defer restore()
		h, bf, resumed := sweepBlocked(t)
		if replied, inTime := revokeB(h); !inTime {
			t.Error("[DR42,DR41] DisconnectDevices waited on the release sweep")
			unblock(t, bf, resumed)
			<-replied
			return
		}
		closed := make(chan struct{})
		go func() {
			h.srv.CloseClients()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			t.Error("[DR42] CloseClients did not give up on a sweep stuck past its bound")
		}
		if !strings.Contains(h.log.String(), "revocation sweep still running at shutdown") {
			// Without DR16's sweep nothing is left behind; both rows, by design.
			t.Errorf("[DR42,DR16] no warning that a sweep was left at shutdown; log %q", h.log.String())
		}
		unblock(t, bf, resumed)
		<-closed
		h.srv.WaitSweeps()
	})

	t.Run("after shutdown", func(t *testing.T) {
		h := newAudienceHarness(t)
		h.saveStoredRelease(t, "stored-1", "b")
		h.srv.CloseClients()
		h.srv.DisconnectDevices([]string{h.ids["b"]})
		h.srv.WaitSweeps()
		if rec, err := h.store.Get("stored-1"); err != nil || rec.PendingHandoffTo != h.ids["b"] {
			t.Errorf("[DR42] a revocation heard after shutdown began: pending %q, %v; want still directed to b (DR18 opens it at the next start)",
				rec.PendingHandoffTo, err)
		}
		if !strings.Contains(h.log.String(), "revocation heard during shutdown") {
			t.Errorf("[DR42] no warning that a revocation's sweep was skipped at shutdown; log %q", h.log.String())
		}
	})
}

// TestDisconnectDevicesWithoutSessionManager: a server built with no session
// manager, as ws.New allows, disconnects revoked devices without sweeping any
// release (DR38).
func TestDisconnectDevicesWithoutSessionManager(t *testing.T) {
	wiretest.Track(t)
	log := &syncBuffer{}
	srv := ws.New(ws.Options{Version: "test", Log: slog.New(slog.NewTextHandler(log, nil))})
	n, err := func() (n int, err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		return srv.DisconnectDevices([]string{"revoked-x"}), nil
	}()
	if err != nil || n != 0 {
		t.Errorf("[DR38] DisconnectDevices on a server with no session manager: %d, %v; want 0 and no panic", n, err)
	}
	// The sweep runs on its own goroutine (D12), whose panic is logged.
	srv.WaitSweeps()
	if strings.Contains(log.String(), "revocation sweep panic") {
		t.Errorf("[DR38] a release sweep ran on a server with no session manager and panicked; log %q", log.String())
	}
}

// listingFake is the fake provider with native session discovery: it lists
// the sessions the test gives it.
type listingFake struct {
	*fake.Provider
	native []provider.AgentSessionMeta
}

func (p *listingFake) ListAgentSessions(context.Context) ([]provider.AgentSessionMeta, error) {
	return p.native, nil
}

// agentSessionsList sends agent_sessions.list on conn and returns its reply.
func agentSessionsList(ctx context.Context, t *testing.T, conn *websocket.Conn, reqID string) protocol.Envelope {
	t.Helper()
	req, _ := protocol.NewEnvelope(protocol.TypeAgentSessionsList, reqID, protocol.AgentSessionsListPayload{Provider: string(provider.IDFake)})
	writeEnv(ctx, t, conn, req)
	for {
		if env := readEnv(ctx, t, conn); env.ID == reqID {
			return env
		}
	}
}

// TestAgentSessionsListFollowsAudience: agent_sessions.list shows a device only
// the native sessions it may see (MADR 0256 D11). A directed release, live,
// stored or matched by an alias, is hidden from every device but its target
// (DR30); an open release, the device's own session and a native session no
// daemon session represents are listed as today (DR31); another device's
// session is hidden (DR32).
func TestAgentSessionsListFollowsAudience(t *testing.T) {
	lister := &listingFake{Provider: fake.New()}
	h := newAudienceHarnessWith(t, lister)
	directed := h.ownedByA(t)
	h.release(t, directed, "b")
	open := h.ownedByA(t)
	h.release(t, open, "")
	own := h.ownedByA(t)
	for _, rec := range []session.Record{
		{ID: "stored-1", AgentSessionID: "agent-stored"},
		{ID: "stored-2", AgentSessionID: "agent-new", AgentSessionAliases: []string{"agent-old"}},
	} {
		rec.Provider, rec.Name, rec.Status = provider.IDFake, rec.ID, "disconnected"
		rec.PendingHandoffTo, rec.HandoffNonce = h.ids["b"], "nonce-"+rec.ID
		if err := h.store.Save(rec); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{directed, open, own, "agent-stored", "agent-old", "agent-free"} {
		lister.native = append(lister.native, provider.AgentSessionMeta{ID: id, Title: "title " + id, Preview: "preview " + id})
	}

	type want struct {
		row    string
		listed bool
	}
	// For each native session, the row that decides it and whether each device
	// is shown it.
	cases := map[string]map[string]want{
		directed:       {"a": {"DR30", false}, "b": {"DR31", true}, "c": {"DR30", false}},
		"agent-stored": {"a": {"DR30", false}, "b": {"DR31", true}, "c": {"DR30", false}},
		"agent-old":    {"a": {"DR30", false}, "b": {"DR31", true}, "c": {"DR30", false}},
		open:           {"a": {"DR31", true}, "b": {"DR31", true}, "c": {"DR31", true}},
		"agent-free":   {"a": {"DR31", true}, "b": {"DR31", true}, "c": {"DR31", true}},
		own:            {"a": {"DR31", true}, "b": {"DR32", false}, "c": {"DR32", false}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, name := range audienceDevices {
		conn := h.connect(ctx, t, name, false)
		env := agentSessionsList(ctx, t, conn, "list-"+name)
		if env.Type != protocol.TypeAgentSessionsResult {
			t.Fatalf("device %s's agent_sessions.list answered %s: %s", name, env.Type, env.Payload)
		}
		var res protocol.AgentSessionsResultPayload
		if err := json.Unmarshal(env.Payload, &res); err != nil {
			t.Fatal(err)
		}
		listed := map[string]bool{}
		for _, s := range res.Sessions {
			listed[s.ID] = true
		}
		for id, byDevice := range cases {
			w := byDevice[name]
			if listed[id] != w.listed {
				t.Errorf("[%s] device %s is shown native session %q: %v, want %v", w.row, name, id, listed[id], w.listed)
			}
		}
	}
}

// TestAgentSessionsListFailsClosed: when the session records cannot be listed,
// no device can be told which native sessions are directed releases, so the
// list is refused with agent_sessions_list_failed and one warning (DR34).
func TestAgentSessionsListFailsClosed(t *testing.T) {
	testexec.SkipIfNoPOSIXModes(t)
	lister := &listingFake{Provider: fake.New()}
	h := newAudienceHarnessWith(t, lister)
	id := h.ownedByA(t)
	h.release(t, id, "b")
	h.saveStoredRelease(t, "stored-1", "b")
	lister.native = []provider.AgentSessionMeta{{ID: id}, {ID: "agent-free"}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn := h.connect(ctx, t, "c", false)
	// Writable and searchable, not readable: the store cannot list them.
	freeze(t, 0o300, filepath.Join(h.dir, "sessions"))
	env := agentSessionsList(ctx, t, conn, "list-c")
	freeze(t, 0o700, filepath.Join(h.dir, "sessions"))
	var code string
	if env.Type == protocol.TypeError {
		var p protocol.ErrorPayload
		if err := json.Unmarshal(env.Payload, &p); err != nil {
			t.Fatal(err)
		}
		code = p.Code
	}
	if code != protocol.ErrAgentSessionsListFailed {
		t.Errorf("[DR34] agent_sessions.list with the records unlistable answered %s %s, want error %s",
			env.Type, env.Payload, protocol.ErrAgentSessionsListFailed)
	}
	// The manager's warning; the server's log of the error reply says less.
	if n := strings.Count(h.log.String(), "could not list session records; agent_sessions.list refused"); n != 1 {
		t.Errorf("[DR34] %d warnings that the session records could not be listed, want 1", n)
	}
}

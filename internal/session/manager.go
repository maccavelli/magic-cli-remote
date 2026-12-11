// Package session manages live agent sessions and event fan-out.
package session

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/maccavelli/magic-cli-remote/internal/auth"
	"github.com/maccavelli/magic-cli-remote/internal/config"
	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/picker"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/receipt"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// Names this package repeats (MADR 0131, P4).
const (
	// reasonInvalidSignature: the reason a receipt is refused for a bad device signature.
	reasonInvalidSignature = "invalid_signature"
)

// StatusDisconnected is the session status reported once the backing provider
// process is gone. Sessions in this state are no longer live.
const StatusDisconnected = "disconnected"

// historyBudgetBytes bounds one session's replay ring.
//
// It replaces an 800-event count that had nothing to do with memory: it was
// "aligned with the mobile client's kMaxTranscriptItems (800)" (MADR 0018 E4),
// and counting events let one provider's telemetry evict the operator's own
// words. Six of 34 stored sessions were truncated and two retained no
// user_message at all, while a codex session spent 695 of 723 slots on the
// stdout of one command (MADR 0138 F1).
//
// 32 MiB is roughly 21,000 events at the 1,523 B/event that event.Bytes
// measures for a realistic transcript — about 26× the old cap. The daemon's
// whole RSS is 51 MB against a 32 GB host and a 1,450 MB kilo engine, so this
// spends headroom the process has three orders of magnitude of.
const historyBudgetBytes = 32 << 20

// historyTrimToBytes is what a session is cut back to once it exceeds its
// budget. Trimming in batches rather than one event at a time keeps the
// eviction scan amortised.
const historyTrimToBytes = historyBudgetBytes * 3 / 4

// globalBudgetBytes bounds every live session's ring together, so one chatty
// session cannot set the daemon's memory ceiling on its own. 12× the
// per-session budget under a default max_live_sessions of 16.
const globalBudgetBytes = 384 << 20

// historyRingCapEstimate is the event count advertised in the v2 capability
// block. Caps.HistoryRing has always meant "events", and old phones size their
// own buffers from it, so it stays an event count: the byte budget is
// advertised separately as Caps.HistoryBudgetBytes. Conservative on purpose —
// a client that under-fetches pages again, one that over-fetches gets an empty
// page and concludes the ring is shorter than it is.
const historyRingCapEstimate = historyBudgetBytes / 2048

// HistoryRingCap exposes the advertised ring size for the v2 capability block
// (MADR 0068 D1) so the advertised limit cannot drift from the enforced one.
const HistoryRingCap = historyRingCapEstimate

// HistoryBudgetBytes exposes the enforced per-session byte budget for the same
// capability block (MADR 0138 Phase 2).
const HistoryBudgetBytes = historyBudgetBytes

// historyDefaultPage is the default number of events returned by a single
// session.history response when the client does not set limit.
const historyDefaultPage = 200

// historyMaxPage caps client-requested page size.
const historyMaxPage = 800

// historyMaxResponseBytes soft-caps one history_result frame (~0.5 MiB) so a
// tool-heavy ring cannot force a multi-megabyte JSON blob onto a slow phone.
const historyMaxResponseBytes = 512 << 10

// maxSessionNameLen bounds user-managed labels independently of the transport
// frame limit. It matches the create-name boundary in ws.Server.
const maxSessionNameLen = 256

var (
	// ErrNotLive is returned when a mutating op targets a missing or dead session.
	ErrNotLive = errors.New("session not found or not live")
	// ErrForbidden is returned when a device is not the session owner (R4=B).
	ErrForbidden = errors.New("session access forbidden")
	// ErrNotReleased is returned when Claim targets a session that still has
	// an owner — a device may only claim a session its owner has released
	// (MADR 0078 D3).
	ErrNotReleased = errors.New("session not released for handoff")
	// ErrPersist is returned when a security-critical durable write fails
	// (create owner stamp or first-touch claim). Callers must treat this as
	// failure — never widen ownership without a durable record (MADR 0056 H-4).
	ErrPersist = errors.New("session persist failed")
	// ErrShuttingDown is returned when Create is attempted after CloseAll has
	// begun (Phase 1.6): the daemon is draining and must not start new agents.
	ErrShuttingDown = errors.New("session manager shutting down")
	// ErrSessionIDMismatch is returned when a provider starts a session under
	// an id other than the LocalSessionID it was asked for (MADR 0201 D4).
	ErrSessionIDMismatch = errors.New("provider session id does not match the requested id")
)

// The values of Meta.NameSource (MADR 0187 D2).
const (
	NameSourceUser      = "user"
	NameSourceGenerated = "generated"
)

// effectiveNameSource is a name's source, reading a record written before
// MADR 0187 as the user's when it has a name: a name nobody can classify is
// never overwritten (D4).
func effectiveNameSource(name, source string) string {
	if source != "" || name == "" {
		return source
	}
	return NameSourceUser
}

// Meta is public session metadata.
type Meta struct {
	ID       string      `json:"id"`
	Provider provider.ID `json:"provider"`
	Name     string      `json:"name"`
	// NameSource says where Name came from: NameSourceUser (typed at create,
	// /new, Rename, or a codex rename) or NameSourceGenerated (the agent's
	// own title). A generated title never replaces a user's name. Empty with
	// an empty Name means unnamed (MADR 0187 D2–D4).
	NameSource string `json:"name_source,omitempty"`
	// Model is the agent model this session was last (re)started with. Empty
	// means the provider's default. Persisted on disk with the session record
	// so resume after restart keeps the same model (Phase 3.3).
	Model string `json:"model,omitempty"`
	// ThinkingLevel is the session's reasoning/thinking effort override.
	// Empty means the provider default. Set at create and by /thinking.
	ThinkingLevel string `json:"thinking_level,omitempty"`
	// ThinkingMutability says when a change to ThinkingLevel takes effect, so
	// a client can say so before the user acts rather than after a refusal.
	// Empty means unknown — clients assume settable (MADR 0123 D7, C2).
	// Reported by the live session; it is not persisted, because it is a
	// property of the provider build in front of us, not of the record.
	ThinkingMutability provider.ThinkingMutability `json:"thinking_mutability,omitempty"`
	// Cumulative token cost for this session, accrued at each turn end
	// (MADR 0138 Phase 6). Unlike event.Usage, which is deliberately per-turn,
	// these are session totals: the turn figure says what the last question
	// cost, these say what the session has cost so far. Absent on a provider
	// that reports no usage, and never guessed.
	Turns        int   `json:"turns,omitempty"`
	InputTokens  int64 `json:"input_tokens,omitempty"`
	OutputTokens int64 `json:"output_tokens,omitempty"`
	CachedTokens int64 `json:"cached_tokens,omitempty"`
	// SessionCost is the agent's latest report of the whole session's cost,
	// in its own currency. Reported, not accrued: each report is already a
	// total, so it replaces the last and a report without one leaves it alone.
	// Resume keeps it; a fork starts without one (MADR 0189 D2).
	SessionCost *event.SessionCost `json:"session_cost,omitempty"`

	ModeID              string   `json:"mode_id,omitempty"`
	CollaborationModeID string   `json:"collaboration_mode_id,omitempty"`
	PermissionProfileID string   `json:"permission_profile_id,omitempty"`
	ApprovalsReviewer   string   `json:"approvals_reviewer,omitempty"`
	ServiceTier         string   `json:"service_tier,omitempty"`
	Personality         string   `json:"personality,omitempty"`
	CWD                 string   `json:"cwd,omitempty"`
	AgentSessionID      string   `json:"agent_session_id,omitempty"`
	AgentSessionAliases []string `json:"agent_session_aliases,omitempty"`
	// OwnerDeviceID is the paired device that created (or claimed) the session.
	// Empty means legacy/unowned — visible to all devices until claimed (R4=B).
	OwnerDeviceID string `json:"owner_device_id,omitempty"`
	// PendingHandoffTo scopes a released session (OwnerDeviceID == "") to a
	// single target device during a handoff (MADR 0078 D2): only that device
	// sees and may claim it. Empty during a release means an *open* release —
	// any paired device may claim, exactly like a legacy unowned session.
	// Always empty once the session has an owner (cleared on claim).
	PendingHandoffTo string `json:"pending_handoff_to,omitempty"`
	// HandoffNonce is the per-transfer id minted at release, so the claim
	// receipt can share the release receipt's subject name and an auditor can
	// link the two halves across the devices' separate chains (MADR 0078 D4).
	// Cleared on claim; only meaningful while a release is pending.
	HandoffNonce string    `json:"handoff_nonce,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	// UpdatedAt is the durable record's last write. Disk-backed (not live)
	// rows use this so the phone can put recently closed sessions first.
	UpdatedAt time.Time `json:"updated_at"`
	Status    string    `json:"status"`
	Live      bool      `json:"live"`
	// LastSeq is the highest seq this session has sent. Create seeds from it
	// as well as from the durable history, so a failed history save cannot
	// make seq go backwards (MADR 0201 D14).
	LastSeq uint64 `json:"last_seq,omitempty"`
}

type entry struct {
	meta   Meta
	sess   provider.Session
	cancel context.CancelFunc
	// deliverMu is held from the moment an event for this session is given
	// its seq until every client delivery that event causes has been made, so
	// clients see seqs in order (MADR 0201 D11). Lock order: lockCreate, then
	// deliverMu, then advertiseMu, then m.mu. Never hold two entries'
	// deliverMu at once.
	deliverMu sync.Mutex
	// dead is set briefly while auto-close runs after a disconnected status.
	// Entries are removed from m.sessions on close; dead is not a long-lived
	// tombstone (R2=A).
	dead bool
	// history is a bounded ring buffer of every event this session emitted,
	// oldest first, for session.history replay. Bounded by historyBudgetBytes
	// and evicted lowest-content-class-first (MADR 0138 Phase 2).
	history []event.Event
	// historyBytes is the running sum of event.Bytes over history. Maintained
	// on append and recomputed by reindexHistoryLocked after any deletion.
	historyBytes int
	// histGen is the generation of the ring: a fresh histGenSeq value on
	// every change to it (MADR 0201 D15).
	histGen uint64
	// lastEventAt is when this session last appended to its ring. The global
	// budget evicts from the coldest session first, and that ordering needs a
	// clock that tracks events rather than the metadata writes UpdatedAt tracks.
	lastEventAt time.Time
	// globalTrimNoticed records that the operator has already been told this
	// session was trimmed by the global budget, so a busy host does not repeat
	// it on every event.
	globalTrimNoticed bool
	// ctxPressureNoticed is the highest context-pressure threshold already
	// reported for this session, as a percentage. It is a crossing, not a
	// level: a session that drops back below (a /compact, a /clear) re-arms,
	// so the operator is told again the next time it climbs.
	ctxPressureNoticed int
	// replayWithheld counts the replay-marked events kept out of live delivery
	// since the last live one; replayWarned records that the current turn has
	// already warned about one (MADR 0201 D12).
	replayWithheld int
	replayWarned   bool
	// replayIndex maps replayKey(ev) to the positions in history carrying that
	// key, so a session/load replay can find a duplicate without scanning the
	// ring. It indexes every event, not only replayed ones, because the scan it
	// replaces compared against the whole ring (MADR 0138 F15).
	//
	// Rebuilt on any deletion or trim; appends update it in place. Guarded by
	// m.mu, like every other entry field.
	replayIndex map[uint64][]int
	// replayCompares counts the field comparisons made while confirming a hash
	// hit. With the index it grows O(n) over a replay; the linear scan it
	// replaces grew O(n²). Read by tests via exported_test helpers — it is the
	// only signal that distinguishes the two implementations without timing
	// them, and a timing assertion is not a check this repository trusts.
	replayCompares uint64
	// pending asks are authoritative while the live entry exists. History is
	// bounded, so it cannot reliably answer whether an old request remains open.
	pendingPermissions map[string]event.Event
	pendingQuestions   map[string]event.Event
	// seq is the per-session monotonic event sequence, stamped onto each event
	// as it enters history (and therefore onto the broadcast copy too).
	seq uint64
	// keyed is the session's keyed state (0251 MADR AD10): every keyed type's
	// current snapshot and its seq, updated in appendHistoryLocked under the
	// lock that stamps seq, and never evicted with the ring (row K8). It is
	// saved beside the events and emptied with them by /clear (row CL1).
	keyed wire.State
	// agentCommands is the set of slash commands the agent last advertised over
	// ACP (available_commands), if any. Used to decide whether an unknown
	// /command should be forwarded to the agent or reported as unavailable.
	agentCommands []string
	// agentModes is the operating-mode list last advertised for this session
	// (session_mode), and currentModeID the active one. Tracked so /plan and
	// /mode can resolve a mode id without asking the provider (MADR 0022).
	agentModes          []event.SessionMode
	currentModeID       string
	collabModes         []event.CollaborationMode
	currentCollabModeID string
	// lastUsage is the most recent token/context report (usage_update). It is
	// what /context answers from, and its presence is what makes /context
	// available at all on a provider that reports usage (MADR 0023).
	lastUsage *event.Usage
	// advertised is the canonical command list last sent to clients, kept so a
	// re-resolution only emits when the answer actually changed.
	advertised []event.RemoteCommand
	// Turn timing for the "turn latency" record (MADR 0137 Phase 2).
	//
	// promptAt is set when a prompt is accepted, firstOutputAt when the first
	// visible output of that turn arrives. Both are cleared at turn end, so a
	// second turn cannot inherit the first one's clock. They measure the number
	// the user actually feels, which nothing in the daemon measured before: it
	// logged how long it took to hand a prompt to an engine and then nothing
	// until the turn ended, which is why a 20x regression produced no signal.
	// noticeDedupe suppresses a notice identical to the one before it
	// (MADR 0137 F6a). Guarded by m.mu, like every other entry field.
	noticeDedupe event.NoticeDeduper
	// compactionSeen holds a hash of the last state kept for each compaction
	// ID, so an identical repeat is dropped (MADR 0190 D2). Bounded by
	// maxCompactionStates.
	compactionSeen map[string]uint64
	// toolOutputs keeps the whole of each tool output cutToolEventLocked cut
	// for the phone, for session.tool_output (MADR 0208 D11).
	toolOutputs toolOutputs
	// silentWatch follows the turn a forwarded slash command started, for
	// silent-command detection (MADR 0208 D10). Nil when no such turn runs.
	silentWatch *silentWatch

	promptAt      time.Time
	firstOutputAt time.Time
}

// appendHistoryLocked stamps ev with the next sequence number and records it.
// Caller holds m.mu; the stamp is visible to the caller's broadcast copy.
//
// Before appending it applies the native-identity rules from MADR 0112 A3, so
// the durable ring holds one row per native part instead of growing by a full
// transcript copy every time a session is resumed:
//
//   - a replacement snapshot deletes every older row for that native part;
//   - the first authoritative user part also deletes the message-level
//     optimistic row the daemon wrote before submission;
//   - a tombstone deletes the rows it names and is itself retained, so a client
//     that reconnects learns about the removal.
//
// Rows carrying no native ids — every provider but OpenCode, and anything
// persisted before this — are never matched by these rules. Guessing an
// identity for them would let one retraction delete unrelated content.
// Sequence gaps left by deletion are valid and expected.
//
// It returns the error from folding the event into the keyed state, if any; the
// event is in the ring either way, and the caller logs it.
func (e *entry) appendHistoryLocked(ev *event.Event) error {
	if ev.Replay && e.hasReplayDuplicateLocked(ev) {
		return nil
	}
	e.histGen = histGenSeq.Add(1)
	switch {
	case ev.Type == event.TypeTranscriptRemove && ev.RemoveTurns > 0:
		ev.RemoveFromSeq, ev.RemoveToSeq = e.removeTurnsLocked(ev.RemoveTurns)
	case ev.Type == event.TypeTranscriptRemove && ev.NativeMessageID != "":
		e.removeNativeLocked(ev.NativeMessageID, ev.NativePartID)
	case ev.Replace && ev.NativeMessageID != "" && ev.NativePartID != "":
		e.removeNativeLocked(ev.NativeMessageID, ev.NativePartID)
		if ev.Type == event.TypeUserMessage {
			// The optimistic row has the message id but no part id; the first
			// authoritative user part supersedes it.
			e.removeOptimisticUserLocked(ev.NativeMessageID)
		}
	}
	e.seq++
	ev.Seq = e.seq
	foldErr := e.foldKeyedLocked(ev)
	e.history = append(e.history, *ev)
	e.historyBytes += event.Bytes(ev)
	e.indexReplayLocked(len(e.history) - 1)
	e.enforceHistoryBudgetLocked()
	return foldErr
}

// foldKeyedLocked folds a just-stamped event into the keyed state (AD10). Only
// keyed types are encoded. A failure leaves the state as it was and is returned
// for the caller to log, since the transcript itself is unaffected.
func (e *entry) foldKeyedLocked(ev *event.Event) error { return foldKeyed(&e.keyed, ev) }

// foldKeyed folds a stamped event into state, for a live session's ring and for
// the state saved with a session that is not live (rows K8e and K8f).
func foldKeyed(state *wire.State, ev *event.Event) error {
	state.Note(ev.Seq)
	if !wire.Keyed(ev.Type) {
		return nil
	}
	raw, err := json.Marshal(ev)
	if err == nil {
		_, err = state.Apply(ev.Seq, raw)
	}
	if err != nil {
		return fmt.Errorf("keyed state not updated by a %s event: %w", ev.Type, err)
	}
	return nil
}

// enforceHistoryBudgetLocked evicts until the session is back under
// historyTrimToBytes, lowest class first and oldest first within a class.
//
// The newest event is never evicted: a transcript that drops what just arrived
// is worse than one that is briefly over budget, and a single event larger than
// the whole budget would otherwise be discarded the instant it landed.
//
// Returns the classes it evicted from, highest first, or ClassTelemetry-1 when
// nothing was evicted. Callers use it to decide whether the operator needs to
// be told that content — not just telemetry — is being dropped.
func (e *entry) enforceHistoryBudgetLocked() (evictedUpTo event.Class, evicted bool) {
	if e.historyBytes <= historyBudgetBytes || len(e.history) < 2 {
		return 0, false
	}
	need := e.historyBytes - historyTrimToBytes
	drop := make([]bool, len(e.history))
	freed := 0
	newest := len(e.history) - 1

	for cls := event.ClassTelemetry; freed < need; cls++ {
		for i := 0; i < newest && freed < need; i++ {
			if drop[i] || event.ClassOf(e.history[i].Type) != cls {
				continue
			}
			drop[i] = true
			freed += event.Bytes(&e.history[i])
			evictedUpTo, evicted = cls, true
		}
		if cls == event.ClassAnchor {
			// Nothing ranks above an anchor. Everything evictable is gone and
			// the session is still over budget; stop rather than loop forever.
			break
		}
	}
	if !evicted {
		return 0, false
	}

	kept := e.history[:0]
	for i := range e.history {
		if drop[i] {
			continue
		}
		kept = append(kept, e.history[i])
	}
	e.history = kept
	e.reindexHistoryLocked()
	return evictedUpTo, true
}

// replayFieldSep separates the fields folded into a replay key. Unit Separator
// cannot occur in an event type, a tool id or an agent session id, so no two
// distinct field tuples can produce the same byte sequence by concatenation.
const replayFieldSep = 0x1F

const (
	fnvOffset64 uint64 = 14695981039346656037
	fnvPrime64  uint64 = 1099511628211
)

func fnv1aString(h uint64, s string) uint64 {
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= fnvPrime64
	}
	return h
}

func fnv1aByte(h uint64, b byte) uint64 {
	h ^= uint64(b)
	h *= fnvPrime64
	return h
}

// replayKey folds the exact four fields the replay dedupe compares — Type,
// Text, ToolID, AgentSessionID, in that order — into one hash. It allocates
// nothing: the loop reads the strings directly rather than concatenating them.
func replayKey(ev *event.Event) uint64 {
	h := fnvOffset64
	h = fnv1aString(h, string(ev.Type))
	h = fnv1aByte(h, replayFieldSep)
	h = fnv1aString(h, ev.Text)
	h = fnv1aByte(h, replayFieldSep)
	h = fnv1aString(h, ev.ToolID)
	h = fnv1aByte(h, replayFieldSep)
	h = fnv1aString(h, ev.AgentSessionID)
	return h
}

// hasReplayDuplicateLocked reports whether the ring already holds ev, by the
// same four-field identity the pre-index scan used.
//
// A hash hit is confirmed field by field before anything is discarded. A 64-bit
// collision is astronomically unlikely, but the failure it would cause —
// silently dropping a user's message during a session/load — is exactly the
// defect this record exists to fix, so it is not left to probability.
func (e *entry) hasReplayDuplicateLocked(ev *event.Event) bool {
	for _, i := range e.replayIndex[replayKey(ev)] {
		if i < 0 || i >= len(e.history) {
			continue
		}
		e.replayCompares++
		h := &e.history[i]
		if h.Type == ev.Type && h.Text == ev.Text &&
			h.ToolID == ev.ToolID && h.AgentSessionID == ev.AgentSessionID {
			return true
		}
	}
	return false
}

// indexReplayLocked records the event at position i in the replay index.
func (e *entry) indexReplayLocked(i int) {
	if i < 0 || i >= len(e.history) {
		return
	}
	if e.replayIndex == nil {
		e.replayIndex = make(map[uint64][]int)
	}
	k := replayKey(&e.history[i])
	e.replayIndex[k] = append(e.replayIndex[k], i)
}

// Manager tracks sessions created via providers.
type Manager struct {
	reg     *provider.Registry
	store   *Store
	log     *slog.Logger
	onEvent EventHandler
	// violationsTo is the test that built the manager, in a test binary
	// (0251 AD84); nil elsewhere. checkOutbound charges violations to it.
	violationsTo *wire.Tracker
	// maxLive caps concurrent live sessions (0 = unlimited).
	maxLive int
	// epoch identifies this seq-counter lineage (MADR 0068 P3). Minted
	// fresh whenever the previous run did not shut down cleanly — seq may
	// have regressed by up to persistDebounce of events — and kept across
	// clean restarts. Empty when the manager has no store (tests).
	epoch string
	// silent holds the silent-command marks, in the store's data directory
	// (MADR 0208 D10). Nil when the manager has no store.
	silent *silentMarks

	// createMu guards createLocks. Creates are serialized per session id (not
	// globally): close-and-replace for one id must not race another Create for
	// that id, but a slow agent launch (up to startTimeout) must not block
	// every other device's session.create.
	createMu    sync.Mutex
	createLocks map[string]*createLock

	// advertiseMu serializes canonical-command advertisement. Resolution reads a
	// snapshot of the session and then compares it with the last list sent, so
	// two concurrent advertisers — session create and the pump, when the agent's
	// modes or commands arrive — could otherwise store the *stale* snapshot last
	// and leave clients with a list nothing will correct. Held across the
	// snapshot, not just the store, or the same race just moves.
	advertiseMu sync.Mutex

	mu           sync.RWMutex
	sessions     map[string]*entry
	pendingShell map[string]pendingShellConfirmation
	// reserved counts Creates that passed the maxLive check but have not yet
	// inserted their entry, so concurrent creates of different ids cannot
	// overshoot the cap now that they no longer share one lock.
	reserved int
	// shuttingDown is set by CloseAll; Create fails closed once true so a
	// Start that finishes after shutdown cannot re-insert a live session.
	shuttingDown bool

	// Debounced disk writes for chatty session_status updates (Phase 4.3).
	// Create / claim / close always flush immediately via persistNow.
	//
	// dirtyPersist is a set of session ids, not a snapshot of Meta: the flush
	// re-reads the authoritative in-memory meta so a debounced write can never
	// revert a newer immediate write (e.g. an owner claim) nor resurrect a
	// deleted session — ids no longer live are dropped at flush time.
	persistMu    sync.Mutex
	dirtyPersist map[string]struct{}
	persistTimer *time.Timer
	// purged is ids that session.delete has removed from disk. writePersist
	// refuses to Save them (and undoes a Save that raced the mark) so a
	// debounced flush cannot resurrect an ended session as a fake resume row.
	//
	// Bounded by maxPurgedIDs, oldest first (MADR 0095 F7): the window a
	// tombstone guards is one persistDebounce, and ids are UUIDs so
	// clearPurged (Create of the same id) never fires for a deleted
	// session — without the bound the set grew for the life of the daemon.
	// purgedOrder is insertion order for that trim and must stay in step
	// with the map.
	purged      map[string]struct{}
	purgedOrder []string

	// Debounced durable transcript writes (Phase D). Close / CloseAll flush
	// immediately so a restart still sees the last ring.
	historyMu         sync.Mutex
	dirtyHistory      map[string]struct{}
	historyDirtySince map[string]time.Time
	historyTimer      *time.Timer
	// historyWriteMu serializes every durable transcript write and delete.
	// savedHistGen is the ring generation each session's file was last
	// written from (MADR 0201 D15).
	historyWriteMu sync.Mutex
	savedHistGen   map[string]uint64

	// runCtx is cancelled by CloseAll so session pumps deriving from it also
	// exit when the manager shuts down.
	runCtx    context.Context
	runCancel context.CancelFunc

	// OnProviderIdle is invoked after the last live session of a provider is
	// removed (MADR 0089 D7 stop-when-idle). Optional; must not block long.
	OnProviderIdle func(id provider.ID)

	// receiptsMu guards receipts (MADR 0077 P7). Set once, after construction,
	// via SetReceiptSupport — daemon.go wires it in only when ws.Server (the
	// Transport implementation) exists, breaking what would otherwise be a
	// construction-order cycle (mirrors the existing onEvent/eventHub bridge).
	receiptsMu sync.RWMutex
	receipts   ReceiptSupport
	// globalBudget overrides globalBudgetBytes. Zero uses the constant; tests
	// set a small value so the cross-session eviction can be exercised without
	// allocating hundreds of megabytes.
	globalBudget int
}

// enforceGlobalBudgetLocked keeps every live session's ring inside
// globalBudgetBytes, so one chatty session cannot set the daemon's memory
// ceiling for the host.
//
// It evicts from the coldest session first — least recently appended to — and
// never from activeID while any other session still has bytes to give. A
// session being prompted right now is the one the operator is looking at.
//
// Returns the ids it trimmed for the first time, so the caller can tell those
// operators their transcript is being shortened. A transcript that silently
// shrinks is the failure this whole record is about; a global budget that
// shrinks it silently would just move the failure.
//
// Caller holds m.mu.
func (m *Manager) enforceGlobalBudgetLocked(activeID string) (firstTrimmed []string) {
	budget := m.globalBudget
	if budget <= 0 {
		budget = globalBudgetBytes
	}
	total := 0
	for _, e := range m.sessions {
		total += e.historyBytes
	}
	if total <= budget {
		return nil
	}

	cold := make([]*entry, 0, len(m.sessions))
	ids := make(map[*entry]string, len(m.sessions))
	for id, e := range m.sessions {
		if e.dead || id == activeID {
			continue
		}
		cold = append(cold, e)
		ids[e] = id
	}
	sort.Slice(cold, func(i, j int) bool { return cold[i].lastEventAt.Before(cold[j].lastEventAt) })

	share := budget / max(len(m.sessions), 1)
	trim := func(e *entry, id string) {
		before := e.historyBytes
		// Squeeze to a share of the global budget rather than to the
		// per-session budget, which this session is already inside.
		if e.trimToLocked(share) {
			total -= before - e.historyBytes
			if !e.globalTrimNoticed {
				e.globalTrimNoticed = true
				firstTrimmed = append(firstTrimmed, id)
			}
		}
	}

	for _, e := range cold {
		if total <= budget {
			return firstTrimmed
		}
		trim(e, ids[e])
	}

	// Last resort: the active session gives too.
	//
	// "Never trim the session being prompted" is a preference, not an
	// exemption — the same shape as the class rule, where anchors are evicted
	// only once nothing else remains. Without this the guarantee was not
	// `budget` but `budget + one session's per-session budget`, which a
	// 16-session soak measured as 403.5 MB against a 384 MiB bound. A budget
	// that can be exceeded by design is not a budget.
	if total > budget {
		if e, ok := m.sessions[activeID]; ok && !e.dead {
			trim(e, activeID)
		}
	}
	return firstTrimmed
}

// trimToLocked evicts by the class rule until the session is at or under
// budget, and reports whether anything was dropped.
func (e *entry) trimToLocked(budget int) bool {
	if e.historyBytes <= budget || len(e.history) < 2 {
		return false
	}
	need := e.historyBytes - budget
	drop := make([]bool, len(e.history))
	freed := 0
	newest := len(e.history) - 1
	for cls := event.ClassTelemetry; freed < need; cls++ {
		for i := 0; i < newest && freed < need; i++ {
			if drop[i] || event.ClassOf(e.history[i].Type) != cls {
				continue
			}
			drop[i] = true
			freed += event.Bytes(&e.history[i])
		}
		if cls == event.ClassAnchor {
			break
		}
	}
	if freed == 0 {
		return false
	}
	kept := e.history[:0]
	for i := range e.history {
		if !drop[i] {
			kept = append(kept, e.history[i])
		}
	}
	e.history = kept
	e.reindexHistoryLocked()
	return true
}

// reindexHistoryLocked recomputes the replay index and the byte total from the
// ring. Every deletion and every eviction shifts positions, and a stale
// position is a wrong answer rather than a slow one, so both are rebuilt rather
// than patched.
//
// The index and the byte total are rebuilt together on purpose: they are two
// views of the same slice, and letting them be maintained separately is how one
// of them ends up describing a ring that no longer exists. It is
// O(len(history)) and runs only on an eviction or a native-identity removal,
// both rare next to appends.
func (e *entry) reindexHistoryLocked() {
	e.histGen = histGenSeq.Add(1)
	if len(e.history) == 0 {
		e.replayIndex = nil
		e.historyBytes = 0
		return
	}
	idx := make(map[uint64][]int, len(e.history))
	total := 0
	for i := range e.history {
		k := replayKey(&e.history[i])
		idx[k] = append(idx[k], i)
		total += event.Bytes(&e.history[i])
	}
	e.replayIndex = idx
	e.historyBytes = total
}

// removeNativeLocked deletes history rows by native identity. An empty partID
// removes the whole message; otherwise only that part is removed. Unknown ids
// simply match nothing, which is what makes removal idempotent.
func (e *entry) removeNativeLocked(messageID, partID string) {
	if messageID == "" {
		return
	}
	before := len(e.history)
	e.history = slices.DeleteFunc(e.history, func(h event.Event) bool {
		if h.NativeMessageID != messageID {
			return false
		}
		if h.Type == event.TypeTranscriptRemove {
			// Tombstones are the record of a removal, not content to remove.
			return false
		}
		if partID == "" {
			return true
		}
		return h.NativePartID == partID
	})
	if len(e.history) != before {
		e.reindexHistoryLocked()
	}
}

// removeTurnsLocked deletes the newest n turns: every row from the n-th
// newest user row to the newest row, except notices, which say what happened,
// and tombstones, which record removals. It returns the range it covered, for
// clients, which remove what those events made; 0, 0 when there is no user
// row. A provider asks for this when it undoes turns whose rows share no
// native id (0214 MADR, added at P6e).
func (e *entry) removeTurnsLocked(n int) (from, to uint64) {
	start := -1
	for i, seen := len(e.history)-1, 0; i >= 0 && seen < n; i-- {
		if e.history[i].Type == event.TypeUserMessage {
			start, seen = i, seen+1
		}
	}
	if start < 0 {
		return 0, 0
	}
	from, to = e.history[start].Seq, e.history[len(e.history)-1].Seq
	before := len(e.history)
	e.history = slices.DeleteFunc(e.history, func(h event.Event) bool {
		return h.Seq >= from && h.Seq <= to && h.Type != event.TypeNotice && h.Type != event.TypeTranscriptRemove
	})
	if len(e.history) != before {
		e.reindexHistoryLocked()
	}
	return from, to
}

// removeOptimisticUserLocked drops the message-level user row the daemon wrote
// before submission, once the agent restates the same message authoritatively.
func (e *entry) removeOptimisticUserLocked(messageID string) {
	if messageID == "" {
		return
	}
	before := len(e.history)
	e.history = slices.DeleteFunc(e.history, func(h event.Event) bool {
		return h.Type == event.TypeUserMessage &&
			h.NativeMessageID == messageID &&
			h.NativePartID == ""
	})
	if len(e.history) != before {
		e.reindexHistoryLocked()
	}
}

// EventHandler is called for every session event (e.g. WS broadcast).
type EventHandler func(ev event.Event)

// ErrLimitReached is returned when MaxLiveSessions would be exceeded.
var ErrLimitReached = errors.New("live session limit reached")

// ReceiptTransport asks a specific device's live connection to sign a
// Statement and waits for its signed reply, or returns an error/timeout
// (MADR 0077 D8). Implemented by *ws.Server; the session package does not
// import ws — same dependency-inversion shape as the existing
// onEvent/eventHub bridge in internal/daemon.
//
// correlationID identifies the pending request so the reply can be matched
// back (the waiter is keyed by it and bound to deviceID — 0077 F2). It is a
// permission id for a permission-decision receipt and a handoff nonce for a
// session-handoff receipt (MADR 0078 D5); the transport treats it as an
// opaque string either way.
type ReceiptTransport interface {
	RequestReceipt(ctx context.Context, deviceID, sessionID, correlationID string, statement json.RawMessage) (jwsCompact string, err error)
}

// ReceiptSupport bundles what the receipt orchestration hook needs (MADR
// 0077 P7). The zero value (Transport nil) means receipts are off — checked
// before any of this phase's code runs, so an operator who never configures
// receipts.enabled pays no cost and the hook is a no-op even if the field is
// never set at all (tests, `fake`-only setups).
type ReceiptSupport struct {
	Config    config.ReceiptsConfig
	Store     *receipt.Store
	AuthStore *auth.Store
	// DaemonKey signs the receipt-unavailable marker (D8) — the daemon's own
	// TLS serving private key, ECDSA P-256 (internal/certs/certs.go:239).
	DaemonKey *ecdsa.PrivateKey
	Transport ReceiptTransport
}

// SetReceiptSupport wires receipt orchestration in after construction (see
// ReceiptSupport's doc comment for why). Safe to call at most once, before
// the manager starts handling permission decisions; safe to never call.
func (m *Manager) SetReceiptSupport(rs ReceiptSupport) {
	m.receiptsMu.Lock()
	m.receipts = rs
	m.receiptsMu.Unlock()
}

// ReceiptsEnabled reports whether the daemon is keeping signed receipts —
// the phone shows its receipt UI only when this is true (MADR 0078 D7's
// capability bit).
func (m *Manager) ReceiptsEnabled() bool {
	m.receiptsMu.RLock()
	defer m.receiptsMu.RUnlock()
	return m.receipts.Store != nil && m.receipts.Config.Enabled
}

// ReceiptEntry is one line of a device's receipt chain, as served to the
// phone (MADR 0078 D8): the raw JWS compact string (the phone re-verifies the
// signature itself — D9) and the decoded Statement (so the phone need not
// re-implement the Statement schema just to display it).
type ReceiptEntry struct {
	JWS       string             `json:"jws"`
	Statement *receipt.Statement `json:"statement,omitempty"`
}

// ReceiptEntriesFor returns deviceID's own receipt chain, newest first
// (MADR 0078 D8). A device may only read its own chain — the caller (the WS
// layer) passes the connection's authenticated device id, never another's.
// Returns an empty slice when receipts are off or the device has no chain.
func (m *Manager) ReceiptEntriesFor(deviceID string) ([]ReceiptEntry, error) {
	m.receiptsMu.RLock()
	store := m.receipts.Store
	enabled := m.receipts.Config.Enabled
	m.receiptsMu.RUnlock()
	if store == nil || !enabled || deviceID == "" {
		return nil, nil
	}
	lines, err := store.Lines(deviceID)
	if err != nil {
		return nil, err
	}
	out := make([]ReceiptEntry, 0, len(lines))
	// Newest first: the phone shows the most recent decision at the top.
	for _, line := range slices.Backward(lines) {
		e := ReceiptEntry{JWS: line}
		if payload, derr := receipt.DecodePayloadUnverified(line); derr == nil {
			var stmt receipt.Statement
			if json.Unmarshal(payload, &stmt) == nil {
				e.Statement = &stmt
			}
		}
		out = append(out, e)
	}
	return out, nil
}

// persistDebounce batches status-only meta writes under chatty agents.
const persistDebounce = 2 * time.Second

// historyPersistDebounce batches transcript snapshots under streaming agents.
const historyPersistDebounce = 1 * time.Second

// historyMaxLatency is the longest a dirty transcript may wait for flush under
// a continuous stream (MADR 0056 M-3 / Phase 5). Debounce may reset, but this
// bound still forces a write.
var historyMaxLatency = 5 * time.Second

type createLock struct {
	// ch is the lock: a one-slot channel, so a waiter can give up when its
	// context ends (MADR 0201 D16). refs counts holders and waiters.
	ch   chan struct{}
	refs int
}

// lockCreate acquires the per-id create lock, returning its release func, or
// returns ctx's error if ctx ends first. A holder may be inside a provider's
// Start, so a waiter must not outlive its own deadline.
func (m *Manager) lockCreate(ctx context.Context, id string) (func(), error) {
	m.createMu.Lock()
	l := m.createLocks[id]
	if l == nil {
		l = &createLock{ch: make(chan struct{}, 1)}
		m.createLocks[id] = l
	}
	l.refs++
	m.createMu.Unlock()

	drop := func() {
		m.createMu.Lock()
		l.refs--
		if l.refs == 0 {
			delete(m.createLocks, id)
		}
		m.createMu.Unlock()
	}
	select {
	case l.ch <- struct{}{}:
	case <-ctx.Done():
		drop()
		return nil, ctx.Err()
	}
	return func() {
		<-l.ch
		drop()
	}, nil
}

// NewManager creates a session manager. store may be nil (no persistence).
// maxLiveSessions bounds concurrent live sessions; 0 means unlimited.
func NewManager(reg *provider.Registry, store *Store, log *slog.Logger, onEvent EventHandler) *Manager {
	return NewManagerWithLimits(reg, store, log, onEvent, 0)
}

// NewManagerWithLimits is like NewManager but sets a live-session cap.
func NewManagerWithLimits(reg *provider.Registry, store *Store, log *slog.Logger, onEvent EventHandler, maxLiveSessions int) *Manager {
	if log == nil {
		log = slog.Default()
	}
	runCtx, runCancel := context.WithCancel(context.Background())
	m := &Manager{
		reg:          reg,
		store:        store,
		log:          log.With(slog.String("component", "session")),
		onEvent:      onEvent,
		violationsTo: wire.CurrentTracker(),
		maxLive:      maxLiveSessions,
		createLocks:  make(map[string]*createLock),
		sessions:     make(map[string]*entry),
		pendingShell: make(map[string]pendingShellConfirmation),
		dirtyPersist: make(map[string]struct{}),
		purged:       make(map[string]struct{}),
		dirtyHistory: make(map[string]struct{}),
		runCtx:       runCtx,
		runCancel:    runCancel,
	}
	if store != nil {
		// Seq-lineage epoch (MADR 0068 P3): keep it across clean restarts,
		// mint fresh after an unclean one. The dirty marker is written now
		// and cleared only by CloseAll's final flush, so a kill -9 leaves
		// it dirty — which is exactly the signal.
		epoch, clean, ok := store.LoadEpoch()
		if !ok || !clean {
			epoch = newEpoch()
		}
		m.epoch = epoch
		if err := store.SaveEpoch(epoch, false); err != nil {
			m.log.Warn("epoch persist failed", slog.String("err", err.Error()))
		}
		// The store's root is data_dir/sessions; the marks sit in data_dir.
		m.silent = openSilentMarks(filepath.Dir(store.root), m.log)
	}
	return m
}

// newEpoch mints an opaque seq-lineage identifier.
func newEpoch() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Fall back to a time-derived value; uniqueness across restarts is
		// what matters, not unpredictability.
		return fmt.Sprintf("t%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// Epoch identifies this manager's seq lineage; empty without a store.
// Clients that see it change must drop cached per-session seqs
// (MADR 0068 P3 / protocol-v2).
func (m *Manager) Epoch() string { return m.epoch }

// SeqBounds reports the oldest retained and newest event seq for a session
// (MADR 0068 P3): first==0 means nothing retained. A client whose cached
// seq is below first knows the ring truncated past it and must refetch in
// full rather than trust a silently filtered page.
func (m *Manager) SeqBounds(id string) (first, latest uint64) {
	m.mu.RLock()
	if e, ok := m.sessions[id]; ok && len(e.history) > 0 {
		first, latest = e.history[0].Seq, e.history[len(e.history)-1].Seq
		m.mu.RUnlock()
		return first, latest
	}
	m.mu.RUnlock()
	if m.store != nil {
		if h := m.store.LoadHistory(id); len(h) > 0 {
			return h[0].Seq, h[len(h)-1].Seq
		}
	}
	return 0, 0
}

// validSessionID constrains client-chosen local session ids. Anything outside
// this shape could alias store paths ("../x" vs "x" hit the same meta.json) or
// nest directories the store's one-level List never returns.
var validSessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type pendingShellConfirmation struct {
	command  string
	deviceID string
	expires  time.Time
}

func shellCommandValid(command string) bool {
	return command != "" && len(command) <= 64<<10 && strings.IndexFunc(command, unicode.IsControl) < 0
}

func (m *Manager) handleUnsandboxedBang(ctx context.Context, id, deviceID, text string) error {
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	execution, ok := sess.(provider.ExecutionSession)
	if !ok {
		m.echoUser(id, text)
		m.emitNotice(id, "This agent has no explicit unsandboxed shell operation.")
		return nil
	}
	command := strings.TrimSpace(strings.TrimPrefix(text, "!"))
	if command == "" {
		m.emitNotice(id, "Usage: !<command> — every invocation requires a separate full-host-access confirmation.")
		return nil
	}
	if after, ok0 := strings.CutPrefix(command, "confirm "); ok0 {
		candidate := strings.TrimSpace(after)
		m.mu.Lock()
		pending, exists := m.pendingShell[id]
		valid := exists && pending.deviceID == deviceID && time.Now().Before(pending.expires) && candidate == pending.command
		if valid {
			delete(m.pendingShell, id)
		}
		m.mu.Unlock()
		if exists && !valid {
			m.emitNotice(id, "Unsandboxed confirmation did not match the pending command; nothing ran.")
			return nil
		}
		if valid {
			result, runErr := execution.RunUnsandboxedShell(ctx, candidate)
			if runErr != nil {
				m.emitNotice(id, "Unsandboxed shell start failed or has an unknown outcome; refresh /ps before retrying.")
				return m.providerErr(id, sess, runErr)
			}
			m.echoUser(id, "!"+candidate)
			m.emitNotice(id, result.Label+" started.")
			return nil
		}
	}
	if !shellCommandValid(command) {
		m.emitNotice(id, "Unsandboxed command is blank, oversized, or contains control characters; nothing ran.")
		return nil
	}
	m.mu.Lock()
	m.pendingShell[id] = pendingShellConfirmation{command: command, deviceID: deviceID, expires: time.Now().Add(2 * time.Minute)}
	m.mu.Unlock()
	m.emitNotice(id, provider.ExecutionLabelUnsandboxed+". This bypasses the Codex sandbox and may change any host data. Confirm exactly: !confirm "+command)
	return nil
}

// LiveCount returns the number of non-dead sessions currently tracked.
func (m *Manager) LiveCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := 0
	for _, e := range m.sessions {
		if !e.dead {
			n++
		}
	}
	return n
}

// Create starts a new session with the given provider, owned by ownerDeviceID.
//
// If opts.LocalSessionID already names a live session, that session is fully
// closed first and replaced (R3=B). The returned Meta is live only after the
// new provider Start succeeds.
//
// ownerDeviceID may be empty in tests; production WS paths pass the authed
// device id (R4=B).
func (m *Manager) Create(ctx context.Context, providerID provider.ID, opts provider.StartOptions, ownerDeviceID string) (Meta, error) {
	return m.create(ctx, providerID, opts, ownerDeviceID, createOptions{})
}

// createOptions are create's internal choices.
type createOptions struct {
	// nameSource is the source of opts.Name, when the caller knows it (Fork).
	// Empty means: the stored source when this re-opens an existing id under
	// its stored name (phone resume, relaunch), else the user's when opts.Name
	// is set (MADR 0187 D2, D4).
	nameSource string
	// resetHistory starts the session with an empty transcript, on disk as
	// well as in memory (/clear, MADR 0201 D17). Seq still continues from the
	// last one sent.
	resetHistory bool
}

// create is Create with the internal choices in co.
func (m *Manager) create(ctx context.Context, providerID provider.ID, opts provider.StartOptions, ownerDeviceID string, co createOptions) (Meta, error) {
	nameSource := co.nameSource
	p, err := m.reg.Get(providerID)
	if err != nil {
		return Meta{}, err
	}
	if opts.LocalSessionID == "" && opts.AgentSessionID != "" {
		// Loaded-thread adoption: prefer an exact live provider id, then the
		// durable exact/alias index. Ownership is still enforced below.
		m.mu.RLock()
		for id, candidate := range m.sessions {
			if candidate.meta.Provider == providerID && candidate.meta.AgentSessionID == opts.AgentSessionID {
				opts.LocalSessionID = id
				break
			}
		}
		m.mu.RUnlock()
		if opts.LocalSessionID == "" && m.store != nil {
			if rec, ok := m.store.ResolveAgentSession(providerID, opts.AgentSessionID); ok {
				opts.LocalSessionID = rec.ID
			}
		}
	}
	if opts.LocalSessionID == "" {
		opts.LocalSessionID = uuid.NewString()
	} else if !validSessionID.MatchString(opts.LocalSessionID) {
		return Meta{}, fmt.Errorf("invalid session id %q", opts.LocalSessionID)
	}

	unlock, err := m.lockCreate(ctx, opts.LocalSessionID)
	if err != nil {
		return Meta{}, err
	}
	defer unlock()

	// Close-and-replace only if the caller owns the existing session (R4=B).
	// Dead entries (mid auto-close) still carry an owner and are checked too.
	replacing := false
	reserved := false
	// The name this id already has, live or stored, and its source. Its
	// session cost and spend totals come along: resume and relaunch keep the
	// agent's last reported total (MADR 0189 D2) and what the session has
	// spent so far (PLAN 0138 Phase 12).
	var priorName, priorSource string
	var priorCost *event.SessionCost
	var priorTotals sessionTotals
	havePrior := false
	// releaseNonce is the nonce of the release this create resumes, if any:
	// resuming a released session is a claim, and fires its receipt (MADR 0256
	// D8). The new record carries no target and no nonce.
	var releaseNonce string
	m.mu.Lock()
	if m.shuttingDown {
		m.mu.Unlock()
		return Meta{}, ErrShuttingDown
	}
	if e, ok := m.sessions[opts.LocalSessionID]; ok {
		replacing = !e.dead
		priorName, priorSource, havePrior = e.meta.Name, e.meta.NameSource, true
		priorCost = e.meta.SessionCost
		priorTotals = totalsOfMeta(e.meta)
		// A live entry with an owner carries no nonce: Claim and a first touch
		// clear it, and live entries do not outlive the daemon.
		releaseNonce = e.meta.HandoffNonce
		// The audience rule (MADR 0256 D8): an owned session's owner, a
		// directed release's target, any device for an open release.
		if ownerDeviceID != "" && !VisibleTo(e.meta.OwnerDeviceID, e.meta.PendingHandoffTo, ownerDeviceID) {
			m.mu.Unlock()
			return Meta{}, fmt.Errorf("%w: %q", ErrForbidden, opts.LocalSessionID)
		}
	}
	// Soft limit: count live sessions plus in-flight creates; replace of an
	// existing id does not grow.
	if m.maxLive > 0 && !replacing {
		live := 0
		for _, e := range m.sessions {
			if !e.dead {
				live++
			}
		}
		if live+m.reserved >= m.maxLive {
			m.mu.Unlock()
			return Meta{}, fmt.Errorf("%w: max %d", ErrLimitReached, m.maxLive)
		}
		m.reserved++
		reserved = true
	}
	m.mu.Unlock()
	defer func() {
		if reserved {
			m.mu.Lock()
			m.reserved--
			m.mu.Unlock()
		}
	}()

	// A persisted (non-live) record is still owned: without this check any
	// device could squat a known id, resume its agent session, and overwrite
	// the record's owner.
	if m.store != nil && opts.LocalSessionID != "" {
		if rec, err := m.store.Get(opts.LocalSessionID); err == nil {
			if !replacing && ownerDeviceID != "" && !VisibleTo(rec.OwnerDeviceID, rec.PendingHandoffTo, ownerDeviceID) {
				return Meta{}, fmt.Errorf("%w: %q", ErrForbidden, opts.LocalSessionID)
			}
			if !havePrior {
				priorName, priorSource, havePrior = rec.Name, rec.NameSource, true
				priorCost = rec.SessionCost
				priorTotals = totalsOfRecord(rec)
				// A record a first touch before MADR 0256 stamped keeps its
				// nonce; it is owned, not released, so it claims nothing.
				if rec.OwnerDeviceID == "" {
					releaseNonce = rec.HandoffNonce
				}
			}
			if opts.ModeID == "" {
				opts.ModeID = rec.ModeID
			}
			if opts.CollaborationModeID == "" {
				opts.CollaborationModeID = rec.CollaborationModeID
			}
			if opts.PermissionProfileID == "" {
				opts.PermissionProfileID = rec.PermissionProfileID
			}
			if opts.ApprovalsReviewer == "" {
				opts.ApprovalsReviewer = rec.ApprovalsReviewer
			}
			if opts.ServiceTier == "" {
				opts.ServiceTier = rec.ServiceTier
			}
			if opts.Personality == "" {
				opts.Personality = rec.Personality
			}
			if opts.ThinkingLevel == "" {
				opts.ThinkingLevel = rec.ThinkingLevel
			}
		}
	}

	// Close-and-replace: never map-overwrite without closing the prior process.
	if err := m.close(ctx, opts.LocalSessionID, false); err != nil && !errors.Is(err, ErrNotLive) {
		return Meta{}, err
	}

	sess, err := p.Start(ctx, opts)
	if err != nil {
		return Meta{}, err
	}
	// Every provider honours LocalSessionID; one that did not would key the
	// session under an id no owner record or client knows (MADR 0201 D4, 0073
	// F-T1).
	if opts.LocalSessionID != "" && sess.ID() != opts.LocalSessionID {
		_ = sess.Close(ctx)
		return Meta{}, fmt.Errorf("%w: asked for %q, got %q",
			ErrSessionIDMismatch, opts.LocalSessionID, sess.ID())
	}

	// Prefer the session's resolved working directory (config default or
	// home-dir fallback) over the raw request value, so metadata reflects
	// where the agent actually runs even when the client sent nothing.
	cwd := opts.CWD
	if c, ok := sess.(provider.CWDSession); ok && c.CWD() != "" {
		cwd = c.CWD()
	}

	switch {
	case opts.Name == "":
		nameSource = ""
	case nameSource != "":
	case havePrior && opts.Name == priorName:
		nameSource = effectiveNameSource(priorName, priorSource)
	default:
		nameSource = NameSourceUser
	}

	runCtx, cancel := context.WithCancel(m.runCtx)
	meta := Meta{
		ID:                  sess.ID(),
		Provider:            providerID,
		Name:                opts.Name,
		NameSource:          nameSource,
		Model:               opts.Model,
		ThinkingLevel:       strings.TrimSpace(opts.ThinkingLevel),
		ModeID:              strings.TrimSpace(opts.ModeID),
		CollaborationModeID: strings.TrimSpace(opts.CollaborationModeID),
		PermissionProfileID: strings.TrimSpace(opts.PermissionProfileID),
		ApprovalsReviewer:   strings.TrimSpace(opts.ApprovalsReviewer),
		ServiceTier:         strings.TrimSpace(opts.ServiceTier),
		Personality:         strings.TrimSpace(opts.Personality),
		CWD:                 cwd,
		AgentSessionID:      sess.AgentSessionID(),
		OwnerDeviceID:       ownerDeviceID,
		SessionCost:         priorCost,
		CreatedAt:           time.Now().UTC(),
		Status:              "idle",
		Live:                true,
	}
	priorTotals.applyTo(&meta)
	if opts.AgentSessionID != "" && opts.AgentSessionID != meta.AgentSessionID {
		meta.AgentSessionAliases = []string{opts.AgentSessionID}
	}
	// Prefer created_at from a prior disk record so resume does not look new.
	var priorLastSeq uint64
	if m.store != nil {
		rec, err := m.store.Get(sess.ID())
		if err == nil {
			priorLastSeq = rec.LastSeq
		}
		if err == nil && !rec.CreatedAt.IsZero() {
			meta.CreatedAt = rec.CreatedAt
			if meta.OwnerDeviceID == "" && rec.OwnerDeviceID != "" {
				meta.OwnerDeviceID = rec.OwnerDeviceID
			}
			for _, alias := range rec.AgentSessionAliases {
				if alias != "" && alias != meta.AgentSessionID && !slices.Contains(meta.AgentSessionAliases, alias) {
					meta.AgentSessionAliases = append(meta.AgentSessionAliases, alias)
				}
			}
			if rec.AgentSessionID != "" && rec.AgentSessionID != meta.AgentSessionID && !slices.Contains(meta.AgentSessionAliases, rec.AgentSessionID) {
				meta.AgentSessionAliases = append(meta.AgentSessionAliases, rec.AgentSessionID)
			}
		}
	}
	// Seed the live ring from durable history so seq continues and cold
	// clients can replay across daemon restart / close-and-replace (Phase D).
	// Seq also continues past the record's LastSeq, which a failed history
	// save cannot shorten (MADR 0201 D14). From the load to the insert below,
	// historyWriteMu keeps a notice for the not-yet-live id (D19) from
	// landing in between.
	m.historyWriteMu.Lock()
	historyLocked := true
	unlockHistory := func() {
		if historyLocked {
			historyLocked = false
			m.historyWriteMu.Unlock()
		}
	}
	defer unlockHistory()
	var priorHist []event.Event
	priorState := &wire.State{}
	priorSeq := priorLastSeq
	if m.store != nil {
		priorHist, priorState = m.store.LoadHistoryState(sess.ID())
		if n := len(priorHist); n > 0 {
			priorSeq = max(priorSeq, priorHist[n-1].Seq)
			// Copy so later ring mutations never alias the store's slice.
			priorHist = append([]event.Event(nil), priorHist...)
		}
		if co.resetHistory {
			// /clear: the cleared conversation must not come back on a cold
			// reload (D17).
			priorHist = nil
			priorState = &wire.State{}
			if err := m.saveHistoryLocked(sess.ID(), nil, nil, histGenSeq.Add(1)); err != nil {
				m.log.Warn("clear session history failed",
					slog.String("session_id", sess.ID()),
					slog.String("err", err.Error()),
				)
			}
		}
	}
	meta.LastSeq = priorSeq

	m.mu.Lock()
	// CloseAll may have flipped shuttingDown while Start ran — abandon the
	// new process rather than re-inserting a live session after drain.
	if m.shuttingDown {
		m.mu.Unlock()
		cancel()
		_ = sess.Close(ctx)
		return Meta{}, ErrShuttingDown
	}
	// Defensive: if another path inserted the same id, close it out-of-band.
	if prev, ok := m.sessions[sess.ID()]; ok {
		delete(m.sessions, sess.ID())
		m.mu.Unlock()
		prev.cancel()
		_ = prev.sess.Close(ctx)
		m.mu.Lock()
		if m.shuttingDown {
			m.mu.Unlock()
			cancel()
			_ = sess.Close(ctx)
			return Meta{}, ErrShuttingDown
		}
	}
	seeded := &entry{
		meta:    meta,
		sess:    sess,
		cancel:  cancel,
		history: priorHist,
		seq:     priorSeq,
		keyed:   *priorState,
	}
	// The ring is seeded from disk before any append, so the replay index has
	// to be built from it. Without this a session/load right after a restart
	// would re-append the whole durable transcript as "new".
	seeded.reindexHistoryLocked()
	m.sessions[sess.ID()] = seeded
	m.mu.Unlock()
	unlockHistory()
	m.clearPurged(sess.ID())

	go m.pump(runCtx, sess)
	// Restore the persisted mode only after the pump is reading. Start has
	// already flipped acpagent.attached (and httpagent.Emit always blocks on
	// control events); SetMode emits TypeMode, which deadlocks if the
	// session/load replay buffer is still full and nobody is consuming.
	if id := strings.TrimSpace(opts.ModeID); id != "" {
		if ms, ok := sess.(provider.ModeSession); ok {
			if err := ms.SetMode(ctx, id); err != nil {
				m.log.Debug("restore persisted mode failed",
					slog.String("session_id", sess.ID()),
					slog.String("mode_id", id),
					slog.String("err", err.Error()),
				)
			}
		}
	}
	// Advertise the canonical command list up front, so a client has it before
	// the first keystroke; the pump re-emits it as the session learns more
	// (agent commands, modes, first usage report).
	m.advertiseCommands(meta.ID)
	// Owner durability is security-critical: do not report success if Save fails.
	if err := m.persistNow(meta); err != nil {
		m.log.Error("session create persist failed; rolling back",
			slog.String("session_id", meta.ID),
			slog.String("err", err.Error()),
		)
		// Bypass owner checks: this device just created it and persist failed.
		_ = m.close(ctx, meta.ID, false)
		return Meta{}, fmt.Errorf("%w: %v", ErrPersist, err)
	}

	m.flushWithheldReplays(meta.ID)
	if ownerDeviceID != "" {
		m.claimReceipt(meta.ID, ownerDeviceID, releaseNonce)
	}
	m.log.Info("session created",
		slog.String("session_id", meta.ID),
		slog.String("provider", string(providerID)),
		slog.String("agent_session_id", meta.AgentSessionID),
		slog.String("owner_device_id", meta.OwnerDeviceID),
	)
	return meta, nil
}

func (m *Manager) pump(ctx context.Context, sess provider.Session) {
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-sess.Events():
			if !ok {
				if ctx.Err() == nil {
					m.autoClose(sess.ID(), sess, "events closed")
				}
				return
			}
			autoClose := false
			reresolve := false
			var persistMeta *Meta
			// Captured at TypePermissionResolved from the matching TypePermission
			// entry (still in e.pendingPermissions at that point) for the receipt
			// orchestration hook below — the resolved event alone carries no
			// tool_name/detail (MADR 0077 P7).
			var receiptReq event.Event
			receiptReqOK := false
			// Filled under the lock at turn end; logged after it is released,
			// so a log write never happens with m.mu held.
			var turnRec *turnLatency
			// Sessions the global budget trimmed on this event. The notice is
			// emitted after the lock is dropped, like advertiseCommands.
			var globalTrimmed []string
			// Context-pressure text for this turn, or empty. Same deal: built
			// under the lock, emitted after it.
			var ctxPressure string
			// Cancelled resolutions for asks still open when a turn ends
			// (D20). Built under the lock, emitted after the event itself.
			var abandoned []event.Event
			// A forwarded command whose turn ended with nothing to show
			// (MADR 0208 D10). Found under the lock, marked after it.
			var silentHit string
			var silentProv provider.ID
			// Held until this event and everything it triggers are delivered
			// (D11); nil when sess no longer owns an entry.
			delivering := m.lockPumpDelivery(sess)
			release := func() {
				if delivering != nil {
					delivering.deliverMu.Unlock()
					delivering = nil
				}
			}
			if delivering != nil {
				m.noteReplay(sess.ID(), delivering, &ev)
			}
			m.mu.Lock()
			e, mine := m.sessions[sess.ID()]
			// Only touch (or broadcast for) the entry when it still belongs to
			// THIS pump's session. After close-and-replace, a stale buffered
			// event from the old process must not stamp state — least of all
			// death — onto the replacement entry, nor reach clients under the
			// replacement's id.
			mine = mine && e.sess == sess && e == delivering
			if !mine {
				release()
			}
			if mine {
				if ev.Type == event.TypeSessionStatus && ev.Status != "" {
					e.meta.Status = ev.Status
					if ev.AgentSessionID != "" {
						if e.meta.AgentSessionID != "" && e.meta.AgentSessionID != ev.AgentSessionID && !slices.Contains(e.meta.AgentSessionAliases, e.meta.AgentSessionID) {
							e.meta.AgentSessionAliases = append(e.meta.AgentSessionAliases, e.meta.AgentSessionID)
						}
						e.meta.AgentSessionID = ev.AgentSessionID
					}
					if ev.Status == StatusDisconnected {
						e.dead = true
						e.meta.Live = false
						autoClose = true
					}
					// Snapshot; the disk write happens after unlock — persist
					// under m.mu would stall every session on slow disk.
					meta := e.meta
					persistMeta = &meta
				}
				if ev.Type == event.TypeAvailableCommands {
					names := make([]string, 0, len(ev.Commands))
					for _, c := range ev.Commands {
						if n := strings.TrimPrefix(c.Name, "/"); n != "" {
							names = append(names, n)
						}
					}
					e.agentCommands = names
					reresolve = true
				}
				if ev.Type == event.TypeMode {
					// Same merge rule as the clients': the full list arrives at
					// session create/load, later updates carry only the new
					// current id.
					if len(ev.Modes) > 0 {
						e.agentModes = ev.Modes
						reresolve = true
					}
					if ev.CurrentModeID != "" {
						e.currentModeID = ev.CurrentModeID
						e.meta.ModeID = ev.CurrentModeID
						if e.meta.Provider == provider.IDCodex {
							e.meta.PermissionProfileID = ev.CurrentModeID
						}
						meta := e.meta
						persistMeta = &meta
					}
					if ev.ApprovalsReviewer != "" && e.meta.Provider == provider.IDCodex {
						e.meta.ApprovalsReviewer = ev.ApprovalsReviewer
						meta := e.meta
						persistMeta = &meta
					}
				}
				if ev.Type == event.TypeSessionConfig {
					// An ACP agent's model and thinking switches follow its
					// config options (MADR 0208 D1).
					reresolve = true
				}
				if ev.Type == event.TypeCollaboration {
					if len(ev.CollaborationModes) > 0 {
						e.collabModes = ev.CollaborationModes
						reresolve = true
					}
					if ev.CurrentCollaborationModeID != "" {
						e.currentCollabModeID = ev.CurrentCollaborationModeID
						e.meta.CollaborationModeID = ev.CurrentCollaborationModeID
						meta := e.meta
						persistMeta = &meta
					}
				}
				if ev.Type == event.TypeSessionTitle {
					// A title the agent generated never replaces a name the
					// user set. It is withheld entirely, like a duplicate
					// notice below, because the phone renames the chat on
					// any session_title it receives (MADR 0187 D3).
					if ev.TitleGenerated && effectiveNameSource(e.meta.Name, e.meta.NameSource) == NameSourceUser {
						m.mu.Unlock()
						release()
						continue
					}
					title := strings.TrimSpace(ev.Title)
					if title != "" && title != e.meta.Name {
						e.meta.Name = title
						// An unflagged title follows a user's own rename
						// (codex thread/name/updated).
						e.meta.NameSource = NameSourceUser
						if ev.TitleGenerated {
							e.meta.NameSource = NameSourceGenerated
						}
						meta := e.meta
						persistMeta = &meta
					}
				}
				if ev.Type == event.TypeUsage && ev.Usage != nil {
					// The first report is also what makes /context possible, so
					// the advertised list needs a second look.
					reresolve = e.lastUsage == nil
					e.lastUsage = ev.Usage
					// The agent's session total replaces the stored one; a
					// report without one leaves it (MADR 0189 D2).
					if c := ev.Usage.SessionCost; c != nil &&
						(e.meta.SessionCost == nil || *e.meta.SessionCost != *c) {
						cost := *c
						e.meta.SessionCost = &cost
						meta := e.meta
						persistMeta = &meta
					}
				}
				// Suppress a notice identical to the one before it
				// (MADR 0137 F6a). One codex session recorded 77 copies of a
				// single upstream deprecation warning; a once-per-engine
				// message must not become once-per-turn noise on the phone.
				//
				// Here rather than at the 42 TypeNotice emit sites across six
				// provider packages: this is where every provider's events
				// converge and where the per-session state already lives, so
				// one guard covers all of them and any future site — which a
				// per-site guard would silently let opt out.
				//
				// A replayed event is never suppressed. session/load re-emits
				// the prior conversation, and dropping a notice from it would
				// rewrite history the phone is trying to reconstruct.
				if !ev.Replay && ev.Type == event.TypeNotice &&
					!e.noticeDedupe.ShouldEmit("", ev.Text) {
					m.mu.Unlock()
					release()
					continue
				}
				// An agent's notice repeats the same way (MADR 0188 D2). Its kind
				// carries the severity, so it never matches a daemon notice.
				if !ev.Replay && ev.Type == event.TypeAgentNotice &&
					!e.noticeDedupe.ShouldEmit("agent:"+ev.NoticeSeverity, ev.NoticeTitle+"\n"+ev.NoticeDescription) {
					m.mu.Unlock()
					release()
					continue
				}
				// A compaction's state repeats per ID, not as a run, so it has
				// its own memory rather than the notice deduper (MADR 0190 D2).
				if !ev.Replay && ev.Type == event.TypeCompaction && !e.compactionChangedLocked(&ev) {
					m.mu.Unlock()
					release()
					continue
				}
				// Turn timing (MADR 0137 Phase 2). Recorded before the
				// switch below so a turn-ending event still sees the first
				// output that preceded it.
				if !e.promptAt.IsZero() && e.firstOutputAt.IsZero() && isTurnOutput(ev.Type) {
					e.firstOutputAt = ev.Timestamp
					if e.firstOutputAt.IsZero() {
						e.firstOutputAt = time.Now().UTC()
					}
				}
				if !e.promptAt.IsZero() && (ev.Type == event.TypeTurnComplete || ev.Type == event.TypeError) {
					turnRec = newTurnLatency(e, ev)
					e.promptAt = time.Time{}
					e.firstOutputAt = time.Time{}
					if m := e.accrueTurnCostLocked(); m != nil {
						persistMeta = m
					}
					ctxPressure = e.contextPressureLocked()
				}
				// Silent-command detection (MADR 0208 D10): a forwarded
				// command's turn that ends with nothing but bookkeeping. An
				// error is output, and a cancelled turn says nothing either way.
				if w := e.silentWatch; w != nil && !ev.Replay {
					switch {
					case ev.Type == event.TypeTurnComplete:
						e.silentWatch = nil
						if !w.output && ev.StopReason != "cancelled" {
							silentHit, silentProv = w.command, e.meta.Provider
						}
					case ev.Type == event.TypeError:
						e.silentWatch = nil
					case breaksSilence(ev.Type):
						w.output = true
					}
				}
				e.cutToolEventLocked(&ev)
				if err := e.appendHistoryLocked(&ev); err != nil {
					m.log.Warn("keyed state not updated", slog.String("session_id", sess.ID()), slog.String("err", err.Error()))
				}
				e.lastEventAt = time.Now()
				globalTrimmed = m.enforceGlobalBudgetLocked(sess.ID())
				switch ev.Type {
				case event.TypePermission:
					if ev.PermissionID != "" {
						if e.pendingPermissions == nil {
							e.pendingPermissions = make(map[string]event.Event)
						}
						e.pendingPermissions[ev.PermissionID] = ev
					}
				case event.TypeQuestion:
					if ev.QuestionID != "" {
						if e.pendingQuestions == nil {
							e.pendingQuestions = make(map[string]event.Event)
						}
						e.pendingQuestions[ev.QuestionID] = ev
					}
				case event.TypePermissionResolved:
					receiptReq, receiptReqOK = e.pendingPermissions[ev.PermissionID]
					delete(e.pendingPermissions, ev.PermissionID)
				case event.TypeQuestionResolved:
					delete(e.pendingQuestions, ev.QuestionID)
				case event.TypeTurnComplete, event.TypeError:
					if !ev.Replay {
						abandoned = abandonedAsksLocked(e, sess.ID())
					}
					clear(e.pendingPermissions)
					clear(e.pendingQuestions)
				}
			}
			histID := ""
			if mine {
				histID = sess.ID()
			}
			m.mu.Unlock()
			if turnRec != nil {
				turnRec.log(m.log)
			}
			if mine && !ev.Replay && ev.Type == event.TypePermissionResolved && receiptReqOK {
				// Outside the lock and never awaited here — D8's non-blocking
				// requirement. A no-op instantly if receipts aren't configured
				// (checked first thing inside). !ev.Replay is defense in depth:
				// a session/load replay re-emits the prior conversation's
				// permission events through this same pump, and a replayed
				// resolution must never mint a second receipt for a decision
				// already receipted in its first life. (Today replayed events
				// are re-translated from the agent's own transcript and carry
				// no DeviceID, so maybeCreateReceipt's DeviceID guard would
				// also skip them — but that's incidental, not contractual.)
				m.maybeCreateReceipt(sess.ID(), ev, receiptReq)
			}
			if histID != "" {
				m.scheduleHistoryPersist(histID)
			}
			if persistMeta != nil {
				// Disconnect status must hit disk immediately; idle/running
				// chatter is debounced (Phase 4.3). Advisory: log-only on fail.
				if autoClose || persistMeta.Status == StatusDisconnected {
					_ = m.persistNow(*persistMeta)
				} else {
					m.persist(persistMeta.ID)
				}
			}
			// The event itself goes first, then what it triggered: each was
			// stamped after it, so delivering them first would show clients a
			// later seq before this one (D11).
			//
			// Replay events (session/load re-emitting the prior conversation)
			// go into history for cold clients but are never broadcast live —
			// a client that resumed a session it already displays would
			// append the whole conversation again.
			if mine && !ev.Replay && m.onEvent != nil {
				m.checkOutbound(ev)
				m.onEvent(ev)
			}
			// Asks still open when the turn ended are closed for every
			// client, after the event that ended them (MADR 0201 D20).
			for _, a := range abandoned {
				m.emitEventLocked(sess.ID(), delivering, a)
			}
			if reresolve {
				// Outside m.mu: resolution reads provider capabilities and
				// emits its own event.
				m.advertiseCommandsLocked(sess.ID(), delivering)
			}
			if ctxPressure != "" {
				m.emitEventLocked(sess.ID(), delivering, event.Event{
					Type:      event.TypeNotice,
					SessionID: sess.ID(),
					Timestamp: time.Now().UTC(),
					Text:      ctxPressure,
				})
			}
			release()
			if silentHit != "" {
				// After release: it writes a file, emits a notice and
				// re-advertises, each taking the delivery lock itself.
				m.noteSilent(sess.ID(), silentProv, silentHit)
			}
			for _, trimmedID := range globalTrimmed {
				// After release: these may be other sessions, whose delivery
				// locks must not nest inside this one's. Once per session: a
				// busy host must not repeat this on every event.
				m.emitEvent(trimmedID, event.Event{
					Type:      event.TypeNotice,
					SessionID: trimmedID,
					Timestamp: time.Now().UTC(),
					Text: "Older parts of this transcript were dropped to stay " +
						"inside the host's memory budget. The conversation itself " +
						"is kept; tool output and status updates go first.",
				})
			}
			if autoClose {
				if ctx.Err() == nil {
					m.autoClose(sess.ID(), sess, "provider disconnected")
				}
				return
			}
		}
	}
}

// noteReplay makes replay suppression visible (MADR 0201 D12). Replay-marked
// events are withheld from live delivery; a provider whose replay flag stuck
// on would otherwise silence a session without a trace. A burst is counted and
// logged at debug when a live event ends it. A replay event while a turn is in
// flight is the signature of a stuck flag, and warns once per turn. Caller
// holds e.deliverMu, not m.mu.
func (m *Manager) noteReplay(id string, e *entry, ev *event.Event) {
	burst, warn := 0, false
	m.mu.Lock()
	if ev.Replay {
		e.replayWithheld++
		if !e.promptAt.IsZero() && !e.replayWarned {
			e.replayWarned = true
			warn = true
		}
	} else {
		burst, e.replayWithheld = e.replayWithheld, 0
	}
	m.mu.Unlock()
	if warn {
		m.log.Warn("replay-marked event during a turn; withheld from live delivery",
			slog.String("session_id", id),
			slog.String("type", string(ev.Type)),
		)
	}
	m.logWithheldReplays(id, burst)
}

// flushWithheldReplays logs a replay burst still being counted for id, for
// Create's return: a session/load replay may be followed by no live event.
func (m *Manager) flushWithheldReplays(id string) {
	n := 0
	m.mu.Lock()
	if e := m.sessions[id]; e != nil {
		n, e.replayWithheld = e.replayWithheld, 0
	}
	m.mu.Unlock()
	m.logWithheldReplays(id, n)
}

func (m *Manager) logWithheldReplays(id string, n int) {
	if n > 0 {
		m.log.Debug("replay events withheld from live delivery",
			slog.String("session_id", id),
			slog.Int("count", n),
		)
	}
}

// abandonedAsksLocked returns a cancelled resolution for each ask still open
// on e: permissions, then questions, each in id order. Asks the provider
// already resolved have left the maps, so none is resolved twice. Caller
// holds m.mu.
func abandonedAsksLocked(e *entry, id string) []event.Event {
	now := time.Now().UTC()
	var out []event.Event
	for _, pid := range slices.Sorted(maps.Keys(e.pendingPermissions)) {
		out = append(out, event.Event{
			Type:         event.TypePermissionResolved,
			SessionID:    id,
			Timestamp:    now,
			PermissionID: pid,
			Status:       event.PermissionStatusCancelled,
		})
	}
	for _, qid := range slices.Sorted(maps.Keys(e.pendingQuestions)) {
		out = append(out, event.Event{
			Type:       event.TypeQuestionResolved,
			SessionID:  id,
			Timestamp:  now,
			QuestionID: qid,
			Status:     event.PermissionStatusCancelled,
		})
	}
	return out
}

// lockPumpDelivery takes the delivery lock of the entry sess belongs to and
// returns that entry, or returns nil when sess no longer owns one.
func (m *Manager) lockPumpDelivery(sess provider.Session) *entry {
	m.mu.RLock()
	e := m.sessions[sess.ID()]
	owned := e != nil && e.sess == sess
	m.mu.RUnlock()
	if !owned {
		return nil
	}
	e.deliverMu.Lock()
	return e
}

// PendingAsks returns a deterministic copy of every unresolved live
// permission/question request on a session deviceID may see (VisibleTo, MADR
// 0256 D1); an empty deviceID gets every unowned session's, as before (D5).
// Entries disappear naturally on close or replacement because they live with
// the session entry.
func (m *Manager) PendingAsks(deviceID string) []event.Event {
	m.mu.RLock()
	out := make([]event.Event, 0)
	for id, e := range m.sessions {
		visible := e.meta.OwnerDeviceID == ""
		if deviceID != "" {
			visible = VisibleTo(e.meta.OwnerDeviceID, e.meta.PendingHandoffTo, deviceID)
		}
		if e.dead || !visible {
			continue
		}
		for _, ev := range e.pendingPermissions {
			ev.SessionID = id
			out = append(out, ev)
		}
		for _, ev := range e.pendingQuestions {
			ev.SessionID = id
			out = append(out, ev)
		}
	}
	m.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].SessionID != out[j].SessionID {
			return out[i].SessionID < out[j].SessionID
		}
		if out[i].Seq != out[j].Seq {
			return out[i].Seq < out[j].Seq
		}
		return askID(out[i]) < askID(out[j])
	})
	return out
}

func askID(ev event.Event) string {
	if ev.PermissionID != "" {
		return ev.PermissionID
	}
	return ev.QuestionID
}

// beforeAutoCloseHook, when set by a test, runs in autoClose before
// closeMatching, while the entry is dying but still registered and its meta is
// persisted, so a test can act in that window (MADR 0256 D10). Nil in
// production.
var beforeAutoCloseHook atomic.Pointer[func(id string)]

func (m *Manager) autoClose(id string, sess provider.Session, reason string) {
	ctx, cancel := context.WithTimeout(m.runCtx, 15*time.Second)
	defer cancel()
	if hook := beforeAutoCloseHook.Load(); hook != nil {
		(*hook)(id)
	}
	// closeMatching removes the entry only while it still holds this exact
	// session — a check-then-close by id alone could tear down a replacement
	// created in between.
	if err := m.closeMatching(ctx, id, sess, false); err != nil {
		if !errors.Is(err, ErrNotLive) {
			m.log.Warn("auto-close session failed",
				slog.String("session_id", id),
				slog.String("reason", reason),
				slog.String("err", err.Error()),
			)
		}
		return
	}
	m.log.Info("session auto-closed",
		slog.String("session_id", id),
		slog.String("reason", reason),
	)
}

// LiveCountFor returns the number of live sessions for one provider.
func (m *Manager) LiveCountFor(id provider.ID) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	n := 0
	for _, e := range m.sessions {
		if e != nil && !e.dead && e.meta.Provider == id {
			n++
		}
	}
	return n
}

// Get returns session metadata if currently tracked (live).
func (m *Manager) Get(id string) (Meta, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.sessions[id]
	if !ok || e.dead {
		return Meta{}, fmt.Errorf("%w: %q", ErrNotLive, id)
	}
	return e.meta, nil
}

// OwnerOf returns the owner device id for a live session, or a persisted
// record if not live. found is false if the session is unknown.
func (m *Manager) OwnerOf(sessionID string) (owner string, found bool) {
	owner, _, state := m.Audience(sessionID)
	return owner, state == OwnerKnown
}

// Audience returns what decides who may see a session: its owner and its
// pending handoff target, from the live entry or else the stored record, with
// the reason for a miss, so the transport can tell an expected drop (a purged
// session's stragglers) from an unexplained one (MADR 0201 D3, 0073 F-T1).
// Every fan-out passes owner and pending to [VisibleTo] (MADR 0256 D1).
func (m *Manager) Audience(sessionID string) (owner, pending string, state OwnerState) {
	m.mu.RLock()
	if e, ok := m.sessions[sessionID]; ok {
		owner, pending = e.meta.OwnerDeviceID, e.meta.PendingHandoffTo
		m.mu.RUnlock()
		return owner, pending, OwnerKnown
	}
	m.mu.RUnlock()
	if m.store != nil {
		if rec, err := m.store.Get(sessionID); err == nil {
			return rec.OwnerDeviceID, rec.PendingHandoffTo, OwnerKnown
		}
	}
	if m.isPurged(sessionID) {
		return "", "", OwnerPurged
	}
	return "", "", OwnerUnknown
}

// afterAgentSessionsListedHook, when set by a test, runs in
// VisibleAgentSessions after the sessions and records are read and before the
// filter, so a test can change a record in that window (MADR 0256 DR39). Nil
// in production.
var afterAgentSessionsListedHook atomic.Pointer[func()]

// VisibleAgentSessions keeps the provider-native sessions deviceID may see
// (MADR 0256 D11). Each is matched to a daemon session as adoption matches
// one: a live entry of the same provider by agent session id, then a stored
// record of that provider by its agent session id, then by an alias. A matched
// session is kept when [VisibleTo] lets deviceID see it, judged by the live
// entry or the record as this call read it; a native session no daemon session
// represents is kept. A caller
// with no device id gets the whole list (D5). When the records cannot be
// listed it returns an error, since no native session could then be told
// apart from a directed release.
func (m *Manager) VisibleAgentSessions(providerID provider.ID, deviceID string, sessions []provider.AgentSessionMeta) ([]provider.AgentSessionMeta, error) {
	if deviceID == "" {
		return sessions, nil
	}
	// Each match keeps the audience read with it, so nothing is read twice and
	// no second read can open a match (MADR 0256 DR39).
	type audience struct{ id, owner, pending string }
	live := map[string]audience{} // agent session id -> a live entry
	m.mu.RLock()
	for id, e := range m.sessions {
		if e.meta.Provider == providerID {
			live[e.meta.AgentSessionID] = audience{id, e.meta.OwnerDeviceID, e.meta.PendingHandoffTo}
		}
	}
	m.mu.RUnlock()
	stored := map[string]audience{}      // agent session id -> a stored record
	storedAlias := map[string]audience{} // alias -> a stored record
	if m.store != nil {
		recs, _, err := m.store.List()
		if err != nil {
			m.log.Warn("could not list session records; agent_sessions.list refused",
				slog.String("err", err.Error()),
			)
			return nil, fmt.Errorf("list session records: %w", err)
		}
		// Backwards, so the first record in the listing wins, as in
		// Store.ResolveAgentSession.
		for i := len(recs) - 1; i >= 0; i-- {
			if rec := recs[i]; rec.Provider == providerID {
				a := audience{rec.ID, rec.OwnerDeviceID, rec.PendingHandoffTo}
				stored[rec.AgentSessionID] = a
				for _, alias := range rec.AgentSessionAliases {
					storedAlias[alias] = a
				}
			}
		}
	}
	if hook := afterAgentSessionsListedHook.Load(); hook != nil {
		(*hook)()
	}
	out := make([]provider.AgentSessionMeta, 0, len(sessions))
	for _, s := range sessions {
		a, matched := live[s.ID]
		if !matched {
			a, matched = stored[s.ID]
		}
		if !matched {
			a, matched = storedAlias[s.ID]
		}
		if matched && !VisibleTo(a.owner, a.pending, deviceID) {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

// OwnerState says whether a session's owner is known, and if not, why.
type OwnerState int

const (
	// OwnerKnown means the session is live or stored; owner is its owner
	// (empty for an unowned session).
	OwnerKnown OwnerState = iota
	// OwnerPurged means the session was deleted on purpose; dropping its late
	// events is correct.
	OwnerPurged
	// OwnerUnknown means there is no live entry, no record, and no delete
	// tombstone.
	OwnerUnknown
)

// VisibleTo reports whether deviceID may see a session with the given owner
// and pending-handoff target. An owned session is visible only to its owner.
// An unowned session is visible to every device (legacy / open release),
// UNLESS a handoff target is named (MADR 0078 D2), in which case only that
// target sees it — narrowing the open-release default to a directed one.
//
// It is the one audience rule (MADR 0256 D1): listing, every event fan-out,
// the resume window, pending asks and [Manager.Authorize] all read it.
func VisibleTo(ownerDeviceID, pendingHandoffTo, deviceID string) bool {
	if ownerDeviceID != "" {
		return ownerDeviceID == deviceID
	}
	if pendingHandoffTo != "" {
		return pendingHandoffTo == deviceID
	}
	return true
}

// errClaimNeedsLock is authorize's signal that it reached a first-touch claim
// without the per-session lock held. Authorize takes the lock and runs again.
var errClaimNeedsLock = errors.New("claim needs the per-session lock")

// Authorize checks that deviceID may access sessionID.
// When claim is true and the session has an empty (legacy) owner, the device
// is stamped as owner (first-touch claim).
//
// A device that [VisibleTo] refuses is refused as an owned session's non-owner
// is (MADR 0256 D2), so only a directed release's target may read or touch it.
// A first touch of a released session is a claim: it clears the release and
// fires the claim receipt, as [Manager.Claim] does (D3). An empty deviceID, a
// daemon-internal caller, keeps its access to an unowned session and claims
// nothing (D5).
//
// A claim runs under the per-session lock Create, Release and Claim hold, so
// the owner check, the persist and the stamp cannot interleave with another
// claimer: the second one waits, sees an owner, and is forbidden (MADR 0201
// D13). Checks that claim nothing never take it.
func (m *Manager) Authorize(sessionID, deviceID string, claim bool) error {
	err := m.authorize(sessionID, deviceID, claim, false)
	if !errors.Is(err, errClaimNeedsLock) {
		return err
	}
	// No caller context: the wait is bounded by the holder, whose Start runs
	// under its own caller's deadline (MADR 0201 D16).
	unlock, err := m.lockCreate(context.Background(), sessionID)
	if err != nil {
		return err
	}
	defer unlock()
	return m.authorize(sessionID, deviceID, claim, true)
}

// authorize is Authorize's body. locked reports that the caller holds
// lockCreate(sessionID); without it a claim returns errClaimNeedsLock.
func (m *Manager) authorize(sessionID, deviceID string, claim, locked bool) error {
	m.mu.Lock()
	if e, ok := m.sessions[sessionID]; ok && !e.dead {
		if e.meta.OwnerDeviceID == "" {
			if claim && deviceID != "" {
				// The target check Claim makes: only a directed release's
				// target may take it by first touch.
				if !VisibleTo(e.meta.OwnerDeviceID, e.meta.PendingHandoffTo, deviceID) {
					m.mu.Unlock()
					return fmt.Errorf("%w: %q", ErrForbidden, sessionID)
				}
				if !locked {
					m.mu.Unlock()
					return errClaimNeedsLock
				}
				// Persist first; only stamp in-memory owner after Save succeeds
				// so a disk failure cannot leave a live claim that restart loses
				// (MADR 0056 H-4).
				nonce := e.meta.HandoffNonce
				claimMeta := e.meta
				claimMeta.OwnerDeviceID = deviceID
				claimMeta.PendingHandoffTo = ""
				claimMeta.HandoffNonce = ""
				m.mu.Unlock()
				if err := m.persistNow(claimMeta); err != nil {
					return fmt.Errorf("%w: %v", ErrPersist, err)
				}
				m.mu.Lock()
				if e2, ok := m.sessions[sessionID]; ok && !e2.dead && e2.meta.OwnerDeviceID == "" {
					e2.meta.OwnerDeviceID = deviceID
					e2.meta.PendingHandoffTo = ""
					e2.meta.HandoffNonce = ""
				}
				m.mu.Unlock()
				m.claimReceipt(sessionID, deviceID, nonce)
				return nil
			}
			// A read, or a caller with no device id (D5).
			if deviceID != "" && !VisibleTo(e.meta.OwnerDeviceID, e.meta.PendingHandoffTo, deviceID) {
				m.mu.Unlock()
				return fmt.Errorf("%w: %q", ErrForbidden, sessionID)
			}
			m.mu.Unlock()
			return nil
		}
		if e.meta.OwnerDeviceID != deviceID {
			m.mu.Unlock()
			return fmt.Errorf("%w: %q", ErrForbidden, sessionID)
		}
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	// Disk-only (not live): used for delete of persisted rows.
	if m.store == nil {
		return fmt.Errorf("%w: %q", ErrNotLive, sessionID)
	}
	rec, err := m.store.Get(sessionID)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrNotLive, sessionID)
	}
	if rec.OwnerDeviceID == "" {
		if claim && deviceID != "" {
			if !VisibleTo(rec.OwnerDeviceID, rec.PendingHandoffTo, deviceID) {
				return fmt.Errorf("%w: %q", ErrForbidden, sessionID)
			}
			if !locked {
				return errClaimNeedsLock
			}
			nonce := rec.HandoffNonce
			rec.OwnerDeviceID = deviceID
			rec.PendingHandoffTo = ""
			rec.HandoffNonce = ""
			if err := m.store.Save(rec); err != nil {
				m.log.Warn("persist session claim failed",
					slog.String("session_id", sessionID),
					slog.String("err", err.Error()),
				)
				return fmt.Errorf("%w: %v", ErrPersist, err)
			}
			m.claimReceipt(sessionID, deviceID, nonce)
			return nil
		}
		if deviceID != "" && !VisibleTo(rec.OwnerDeviceID, rec.PendingHandoffTo, deviceID) {
			return fmt.Errorf("%w: %q", ErrForbidden, sessionID)
		}
		return nil
	}
	if rec.OwnerDeviceID != deviceID {
		return fmt.Errorf("%w: %q", ErrForbidden, sessionID)
	}
	return nil
}

// Release hands a session off for a later Claim (MADR 0078 D1/D2): the owner
// clears its ownership so the session returns to the unowned state, optionally
// scoped to a single target device via toDeviceID (empty = open release, any
// paired device may claim). Only the current owner may release. Persists
// before mutating in-memory state (H-4): a disk failure must not leave a
// live release the next restart loses.
//
// Returns the released Meta (OwnerDeviceID cleared, PendingHandoffTo set) so
// the caller — the WS layer — can trigger a handoff receipt and tell the
// releasing device's UI the session has left its list.
func (m *Manager) Release(sessionID, ownerDeviceID, toDeviceID string) (Meta, error) {
	// Serialize per session id against concurrent create/release/claim, so
	// the persist-then-stamp window below cannot interleave with another
	// ownership mutation for the same session (same lock Create uses).
	unlock, err := m.lockCreate(context.Background(), sessionID)
	if err != nil {
		return Meta{}, err
	}
	defer unlock()

	m.mu.Lock()
	e, ok := m.sessions[sessionID]
	if !ok || e.dead {
		m.mu.Unlock()
		return Meta{}, fmt.Errorf("%w: %q", ErrNotLive, sessionID)
	}
	// Only the owner may release. An unowned session has no owner to hand it
	// off; a different device is forbidden.
	if e.meta.OwnerDeviceID != ownerDeviceID || ownerDeviceID == "" {
		m.mu.Unlock()
		return Meta{}, fmt.Errorf("%w: %q", ErrForbidden, sessionID)
	}
	nonce := uuid.NewString()
	released := e.meta
	released.OwnerDeviceID = ""
	released.PendingHandoffTo = toDeviceID
	released.HandoffNonce = nonce
	m.mu.Unlock()

	if err := m.persistNow(released); err != nil {
		return Meta{}, fmt.Errorf("%w: %v", ErrPersist, err)
	}
	m.mu.Lock()
	if e2, ok := m.sessions[sessionID]; ok && !e2.dead {
		e2.meta.OwnerDeviceID = ""
		e2.meta.PendingHandoffTo = toDeviceID
		e2.meta.HandoffNonce = nonce
	}
	m.mu.Unlock()

	// The releasing device signs "I gave S away" into its own chain (D4).
	m.maybeCreateHandoffReceipt(sessionID, ownerDeviceID, ownerDeviceID, toDeviceID, nonce, true)
	return released, nil
}

// Claim takes ownership of a released session (MADR 0078 D1/D3): the mirror
// of Release. Rejects a session that still has an owner (ErrNotReleased) and
// a claim by anyone other than a named handoff target (ErrForbidden). On
// success the claimer becomes owner, PendingHandoffTo is cleared, and the
// claimer's Meta is returned. Single-winner under the manager lock: two
// devices racing to claim an open release cannot both succeed, since the
// persist-then-stamp ordering re-checks ownership was still empty.
func (m *Manager) Claim(sessionID, deviceID string) (Meta, error) {
	if deviceID == "" {
		return Meta{}, fmt.Errorf("%w: %q", ErrForbidden, sessionID)
	}
	// Per-session serialization (as in Release): two devices racing to claim
	// an open release are ordered here, so exactly one sees OwnerDeviceID
	// empty and the other observes the winner's stamp — single-winner
	// without holding m.mu across the disk write.
	unlock, err := m.lockCreate(context.Background(), sessionID)
	if err != nil {
		return Meta{}, err
	}
	defer unlock()

	m.mu.Lock()
	e, ok := m.sessions[sessionID]
	if !ok || e.dead {
		m.mu.Unlock()
		return Meta{}, fmt.Errorf("%w: %q", ErrNotLive, sessionID)
	}
	if e.meta.OwnerDeviceID != "" {
		m.mu.Unlock()
		return Meta{}, fmt.Errorf("%w: %q", ErrNotReleased, sessionID)
	}
	if e.meta.PendingHandoffTo != "" && e.meta.PendingHandoffTo != deviceID {
		m.mu.Unlock()
		return Meta{}, fmt.Errorf("%w: %q", ErrForbidden, sessionID)
	}
	nonce := e.meta.HandoffNonce
	claimed := e.meta
	claimed.OwnerDeviceID = deviceID
	claimed.PendingHandoffTo = ""
	claimed.HandoffNonce = ""
	m.mu.Unlock()

	if err := m.persistNow(claimed); err != nil {
		return Meta{}, fmt.Errorf("%w: %v", ErrPersist, err)
	}
	m.mu.Lock()
	e2, ok := m.sessions[sessionID]
	if !ok || e2.dead {
		m.mu.Unlock()
		return Meta{}, fmt.Errorf("%w: %q", ErrNotLive, sessionID)
	}
	e2.meta.OwnerDeviceID = deviceID
	e2.meta.PendingHandoffTo = ""
	e2.meta.HandoffNonce = ""
	out := e2.meta
	m.mu.Unlock()

	m.claimReceipt(sessionID, deviceID, nonce)
	return out, nil
}

// claimReceipt has the claiming device sign "I took S" into its own chain
// (MADR 0078 D4), sharing the release's nonce so the two halves link. A
// session that was never released has no nonce and gets no receipt (MADR 0256
// D3). fromDeviceID is left empty: the released Meta no longer names the
// releaser, and the shared nonce subject already links to the release
// Statement, which does record it.
func (m *Manager) claimReceipt(sessionID, deviceID, nonce string) {
	if nonce != "" {
		m.maybeCreateHandoffReceipt(sessionID, deviceID, "", "", nonce, false)
	}
}

// OpenReleasesNaming turns every directed release whose target is one of
// deviceIDs into an open release (MADR 0256 D7). The daemon calls it whenever
// it hears those devices were revoked: a revoked target can never claim, so
// the release would otherwise be reachable by no paired device. It returns
// how many releases it opened.
func (m *Manager) OpenReleasesNaming(deviceIDs []string) int {
	named := make(map[string]bool, len(deviceIDs))
	for _, id := range deviceIDs {
		named[id] = true
	}
	return m.openReleases(func(target string) bool { return named[target] }, "target revoked")
}

// OpenReleasesNotNaming opens every directed release whose target is not one
// of deviceIDs, the devices still paired. A revocation made while the daemon
// was down removed only the device row, so the daemon runs this at start
// (MADR 0256 D7). It returns how many releases it opened.
func (m *Manager) OpenReleasesNotNaming(deviceIDs []string) int {
	paired := make(map[string]bool, len(deviceIDs))
	for _, id := range deviceIDs {
		paired[id] = true
	}
	return m.openReleases(func(target string) bool { return !paired[target] }, "target not paired")
}

// opensRelease reports whether a session is a directed release whose target
// opens accepts. A session with an owner is not a release, whatever its
// target field says.
func opensRelease(owner, target string, opens func(target string) bool) bool {
	return owner == "" && target != "" && opens(target)
}

// releaseCandidatesHook, when set by a test, runs in openReleases after the
// candidates are chosen and before any per-session lock is taken, so a test
// can change a candidate in that window (MADR 0256 D10). Nil in production.
var releaseCandidatesHook atomic.Pointer[func()]

// openReleases opens the directed releases opens accepts among the live
// sessions and stored records. Candidates are chosen before any per-session
// lock is taken, so a session that is not such a release never waits on a
// Create that holds its lock; openRelease checks each again under the lock.
func (m *Manager) openReleases(opens func(target string) bool, reason string) int {
	m.mu.RLock()
	ids := make(map[string]struct{})
	for id, e := range m.sessions {
		if opensRelease(e.meta.OwnerDeviceID, e.meta.PendingHandoffTo, opens) {
			ids[id] = struct{}{}
		}
	}
	m.mu.RUnlock()
	if m.store != nil {
		recs, _, err := m.store.List()
		if err != nil {
			m.log.Warn("could not list session records; their directed releases stay directed",
				slog.String("reason", reason),
				slog.String("err", err.Error()),
			)
		}
		for _, rec := range recs {
			if opensRelease(rec.OwnerDeviceID, rec.PendingHandoffTo, opens) {
				ids[rec.ID] = struct{}{}
			}
		}
	}
	if hook := releaseCandidatesHook.Load(); hook != nil {
		(*hook)()
	}
	opened := 0
	for id := range ids {
		if m.openRelease(id, opens, reason) {
			opened++
		}
	}
	return opened
}

// openRelease opens one session's directed release when opens accepts its
// target. Like Release it holds the per-session lock, which also keeps Claim,
// a first-touch claim and a resuming Create out, and it persists the record
// before it changes the live entry, so a disk failure leaves the release as it
// was. The nonce stays, so a later claim's receipt still links to the
// release's (MADR 0078 D4).
func (m *Manager) openRelease(sessionID string, opens func(target string) bool, reason string) bool {
	unlock, _ := m.lockCreate(context.Background(), sessionID) // a wait without a deadline cannot fail
	defer unlock()
	m.mu.RLock()
	e, ok := m.sessions[sessionID]
	// A dying entry counts as live: its auto-close writes its meta to disk
	// last, so the opening must be in that meta too or the close undoes it.
	live := ok
	var meta Meta
	if live {
		meta = e.meta
	}
	m.mu.RUnlock()

	var target string
	var err error
	switch {
	case live:
		if !opensRelease(meta.OwnerDeviceID, meta.PendingHandoffTo, opens) {
			return false
		}
		target, meta.PendingHandoffTo = meta.PendingHandoffTo, ""
		if err = m.persistNow(meta); err == nil {
			// Look the entry up again: a close removes it under m.mu and then
			// reads it unlocked, so only an entry still registered, dying or
			// not, may be written. cur == e is defence in depth that no path
			// reaches (MADR 0256 Amendment C, b51): lockCreate(sessionID) is
			// held from the snapshot above to here, and the only registration
			// of an entry, in create, runs under that same lock for the same
			// id (create refuses a provider session whose id differs), so no
			// other entry can take this id in between.
			m.mu.Lock()
			if cur, ok := m.sessions[sessionID]; ok && cur == e {
				cur.meta.PendingHandoffTo = ""
			}
			m.mu.Unlock()
		}
	case m.store != nil:
		// Not live: the stored record is the truth, as in authorize.
		rec, getErr := m.store.Get(sessionID)
		if getErr != nil || !opensRelease(rec.OwnerDeviceID, rec.PendingHandoffTo, opens) {
			return false
		}
		target, rec.PendingHandoffTo = rec.PendingHandoffTo, ""
		err = m.store.Save(rec)
	default:
		return false
	}
	if err != nil {
		m.log.Warn("could not persist the opening of a directed release; it stays directed",
			slog.String("session_id", sessionID),
			slog.String("err", err.Error()),
		)
		return false
	}
	m.log.Info("directed release opened",
		slog.String("session_id", sessionID),
		slog.String("target_device_id", target),
		slog.String("reason", reason),
	)
	return true
}

// History returns a copy of the full buffered event replay for a session,
// oldest first (up to historyBufferCap). Live sessions use the in-memory ring;
// closed sessions load durable history from disk when a store is configured
// (Phase D). An unknown or never-active session returns an empty (non-nil)
// slice, not an error.
//
// Wire clients must use HistoryPage / HistoryPageFor instead. This copies the
// whole ring, which is bounded by an event count today and by a byte budget
// after MADR 0138 Phase 2 — at that size a full copy per request is the most
// expensive thing a phone can ask the daemon to do.
//
// Callers that enforce ownership should use Authorize before History, or
// HistoryFor / HistoryPageFor.
func (m *Manager) History(id string) []event.Event {
	m.mu.RLock()
	e, ok := m.sessions[id]
	if ok && !e.dead && len(e.history) > 0 {
		out := make([]event.Event, len(e.history))
		copy(out, e.history)
		m.mu.RUnlock()
		return out
	}
	m.mu.RUnlock()
	if m.store == nil {
		return []event.Event{}
	}
	return m.store.LoadHistory(id)
}

// KeyedState returns a copy of a session's keyed state (0251 MADR AD10): the
// live session's, or the saved one for a session that is not live. It is empty
// for an unknown session. The state holds every keyed type's current snapshot
// even after the ring evicted the events it came from (row K8).
func (m *Manager) KeyedState(id string) *wire.State {
	m.mu.RLock()
	if e, ok := m.sessions[id]; ok && !e.dead {
		st := e.keyed.Clone()
		m.mu.RUnlock()
		return st
	}
	m.mu.RUnlock()
	if m.store == nil {
		return &wire.State{}
	}
	_, st := m.store.LoadHistoryState(id)
	return st
}

// HistoryPage returns a page of history events with Seq > sinceSeq (exclusive),
// oldest first. limit 0 uses historyDefaultPage; values above historyMaxPage
// are clamped. truncated is true when more events remain after this page;
// nextSinceSeq is the last Seq in the page (0 if empty) for the next request.
//
// A soft byte budget (historyMaxResponseBytes) may shorten the page further so
// one WS frame cannot become multi-megabyte under tool-heavy rings (Phase 3.5).
// Closed sessions page from durable disk history when available (Phase D).
func (m *Manager) HistoryPage(id string, sinceSeq uint64, limit int) (events []event.Event, truncated bool, nextSinceSeq uint64) {
	if limit <= 0 {
		limit = historyDefaultPage
	}
	if limit > historyMaxPage {
		limit = historyMaxPage
	}

	window, more := m.historySlice(id, sinceSeq, limit)
	if len(window) == 0 {
		return []event.Event{}, false, 0
	}

	out := window[:historyBudgetPrefix(window)]
	truncated = more || len(out) < len(window)
	if len(out) > 0 {
		nextSinceSeq = out[len(out)-1].Seq
	}
	return out, truncated, nextSinceSeq
}

// HistoryPageBefore returns the newest page of events with Seq < beforeSeq,
// oldest first *within the page* so a client's reducer is unchanged. A
// beforeSeq of 0 means "the newest page in the ring" — the page a chat screen
// opens on.
//
// prevBeforeSeq is the cursor for the next older page, or 0 when this page
// reached the oldest retained event. truncated reports whether anything older
// remains.
//
// This exists because paging was forward-only, and a chat screen opens at the
// bottom: a phone had to walk the whole ring from its oldest event before it
// could learn where the end was, then discard everything but the tail (MADR
// 0138 F17). At 800 events that was one round trip; at a 32 MiB budget it is
// not.
func (m *Manager) HistoryPageBefore(id string, beforeSeq uint64, limit int) (events []event.Event, truncated bool, prevBeforeSeq uint64) {
	if limit <= 0 {
		limit = historyDefaultPage
	}
	if limit > historyMaxPage {
		limit = historyMaxPage
	}

	window, older := m.historySliceBefore(id, beforeSeq, limit)
	if len(window) == 0 {
		return []event.Event{}, false, 0
	}

	// The byte budget trims from the end of a forward page. Here the newest
	// events are the ones that must survive, so measure from the end and keep a
	// suffix rather than a prefix.
	n := historyBudgetSuffix(window)
	out := window[len(window)-n:]
	truncated = older || n < len(window)
	if truncated {
		prevBeforeSeq = out[0].Seq
	}
	return out, truncated, prevBeforeSeq
}

// historyBudgetSuffix returns how many *trailing* events of window fit inside
// historyMaxResponseBytes, encoding each candidate exactly once. At least one
// event is always returned.
func historyBudgetSuffix(window []event.Event) int {
	if len(window) == 0 {
		return 0
	}
	total := 2
	kept := 0
	for i := len(window) - 1; i >= 0; i-- {
		b, err := historyMarshal(&window[i])
		if err != nil {
			if kept == 0 {
				return 1
			}
			return kept
		}
		sep := 0
		if kept > 0 {
			sep = 1
		}
		if kept > 0 && total+sep+len(b) > historyMaxResponseBytes {
			return kept
		}
		total += sep + len(b)
		kept++
	}
	return kept
}

// historySliceBefore returns up to limit events with Seq < beforeSeq, ending at
// the newest such event, plus whether anything older than the window remains.
// beforeSeq 0 means "from the newest event".
func (m *Manager) historySliceBefore(id string, beforeSeq uint64, limit int) (window []event.Event, older bool) {
	if limit <= 0 {
		return nil, false
	}
	take := func(ring []event.Event) ([]event.Event, bool) {
		end := len(ring)
		if beforeSeq > 0 {
			end = sort.Search(len(ring), func(i int) bool { return ring[i].Seq >= beforeSeq })
		}
		if end <= 0 {
			return nil, false
		}
		start := max2(end-limit, 0)
		return ring[start:end], start > 0
	}

	m.mu.RLock()
	e, ok := m.sessions[id]
	if ok && !e.dead && len(e.history) > 0 {
		slice, more := take(e.history)
		out := make([]event.Event, len(slice))
		copy(out, slice)
		m.mu.RUnlock()
		return out, more
	}
	m.mu.RUnlock()
	if m.store == nil {
		return nil, false
	}
	return take(m.store.LoadHistory(id))
}

// max2 is min's twin; Go's builtin min exists but there is no builtin for the
// clamp-to-zero this needs to read clearly at the call site.
func max2(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// HistoryPageBeforeFor is HistoryPageBefore after an ownership check.
func (m *Manager) HistoryPageBeforeFor(sessionID, deviceID string, beforeSeq uint64, limit int) (events []event.Event, truncated bool, prevBeforeSeq uint64, err error) {
	if err := m.Authorize(sessionID, deviceID, false); err != nil {
		if errors.Is(err, ErrNotLive) {
			return []event.Event{}, false, 0, nil
		}
		return nil, false, 0, err
	}
	events, truncated, prevBeforeSeq = m.HistoryPageBefore(sessionID, beforeSeq, limit)
	return events, truncated, prevBeforeSeq, nil
}

// historyMarshal encodes one event for the page byte budget.
//
// A package variable so a test can count how many times the budget encodes an
// event; it is never reassigned in production. The count is the whole point:
// the loop this replaced re-marshalled a shrinking slice, and on the operator's
// own data that cost 505 marshals, 709 MB of allocation and 2.5 s to return 102
// events (MADR 0138 F14). Only a call count distinguishes the two shapes
// without timing them.
var historyMarshal = func(ev *event.Event) ([]byte, error) { return json.Marshal(ev) }

// historyBudgetPrefix returns how many leading events of window fit inside
// historyMaxResponseBytes once encoded as a JSON array, encoding each candidate
// exactly once.
//
// At least one event is always returned, so a single event larger than the
// budget still makes progress instead of wedging the pager at that seq forever.
func historyBudgetPrefix(window []event.Event) int {
	if len(window) == 0 {
		return 0
	}
	// "[" and "]".
	total := 2
	for i := range window {
		b, err := historyMarshal(&window[i])
		if err != nil {
			// An event that will not encode cannot be measured. Keep what is
			// already measured, and never return an empty page: the caller
			// would read it as "no history" rather than "could not encode".
			if i == 0 {
				return 1
			}
			return i
		}
		sep := 0
		if i > 0 {
			// ",".
			sep = 1
		}
		if i > 0 && total+sep+len(b) > historyMaxResponseBytes {
			return i
		}
		total += sep + len(b)
	}
	return len(window)
}

// historySlice returns up to limit events with Seq > sinceSeq, plus whether more
// remained after them. It copies only the candidate window, not the whole ring:
// at a 32 MiB per-session budget a full-ring copy per paged read would dominate
// every history request (MADR 0138, amendment step 1).
//
// The live ring is ordered by Seq ascending — appends are monotonic and the
// deletion paths preserve order — so the start is found by binary search.
// Deletions leave gaps in the sequence, which a search for "first Seq greater
// than sinceSeq" handles and an equality search would not.
func (m *Manager) historySlice(id string, sinceSeq uint64, limit int) (window []event.Event, more bool) {
	if limit <= 0 {
		return nil, false
	}
	m.mu.RLock()
	e, ok := m.sessions[id]
	if ok && !e.dead && len(e.history) > 0 {
		start := historyStartIndex(e.history, sinceSeq)
		end := min(start+limit, len(e.history))
		out := make([]event.Event, end-start)
		copy(out, e.history[start:end])
		more = end < len(e.history)
		m.mu.RUnlock()
		return out, more
	}
	m.mu.RUnlock()
	if m.store == nil {
		return nil, false
	}
	disk := m.store.LoadHistory(id)
	start := historyStartIndex(disk, sinceSeq)
	if start >= len(disk) {
		return nil, false
	}
	end := min(start+limit, len(disk))
	return disk[start:end], end < len(disk)
}

// historyStartIndex returns the first index in ring whose Seq exceeds sinceSeq,
// or len(ring) when none does.
func historyStartIndex(ring []event.Event, sinceSeq uint64) int {
	if sinceSeq == 0 {
		return 0
	}
	return sort.Search(len(ring), func(i int) bool { return ring[i].Seq > sinceSeq })
}

// HistoryFor returns the full history ring after an ownership check (no claim).
func (m *Manager) HistoryFor(sessionID, deviceID string) ([]event.Event, error) {
	if err := m.Authorize(sessionID, deviceID, false); err != nil {
		if errors.Is(err, ErrNotLive) {
			return []event.Event{}, nil
		}
		return nil, err
	}
	return m.History(sessionID), nil
}

// HistoryPageFor is HistoryPage with an ownership check (no claim).
func (m *Manager) HistoryPageFor(sessionID, deviceID string, sinceSeq uint64, limit int) (events []event.Event, truncated bool, nextSinceSeq uint64, err error) {
	if err := m.Authorize(sessionID, deviceID, false); err != nil {
		// Unknown session: empty history is the protocol contract for history
		// (not an error). Forbidden is still an error.
		if errors.Is(err, ErrNotLive) {
			return []event.Event{}, false, 0, nil
		}
		return nil, false, 0, err
	}
	events, truncated, nextSinceSeq = m.HistoryPage(sessionID, sinceSeq, limit)
	return events, truncated, nextSinceSeq, nil
}

// ListSnapshot is an owner-filtered session list with completeness metadata
// (MADR 0056 H-6). Complete is true only when the durable store enumeration
// succeeded without skipping corrupt rows.
type ListSnapshot struct {
	Sessions []Meta
	Complete bool
	Degraded bool
	Skipped  int
}

// List returns all live sessions merged with persisted records (no owner filter).
// Prefer ListFor in multi-device paths.
func (m *Manager) List() []Meta {
	snap, _ := m.ListSnapshot("")
	return snap.Sessions
}

// ListFor returns sessions visible to deviceID (owned by it, or legacy empty owner).
// When deviceID is empty, returns all sessions (test / unrestricted paths).
// Root store errors are swallowed here for backward-compatible internal callers;
// wire clients must use ListSnapshot.
func (m *Manager) ListFor(deviceID string) []Meta {
	snap, _ := m.ListSnapshot(deviceID)
	return snap.Sessions
}

// ListSnapshot returns sessions visible to deviceID plus complete/degraded flags.
// A root store enumeration error is returned and Complete is false.
func (m *Manager) ListSnapshot(deviceID string) (ListSnapshot, error) {
	m.mu.RLock()
	live := make(map[string]Meta, len(m.sessions))
	out := make([]Meta, 0, len(m.sessions))
	for _, e := range m.sessions {
		if e.dead {
			continue
		}
		meta := e.meta
		meta.Live = true
		// Asked of the live session, never read from the record: mutability is
		// a property of the provider binary in front of us right now. Grok
		// gained mid-session changes in a point release (MADR 0106), so a
		// value persisted before that upgrade would be stale in exactly the
		// direction that makes a client lie (MADR 0123 D7). Dead and
		// store-only rows keep the unknown zero value, which clients read as
		// "assume settable".
		if ts, ok := e.sess.(provider.ThinkingSession); ok {
			meta.ThinkingMutability = ts.ThinkingMutability()
		}
		if deviceID != "" && !VisibleTo(meta.OwnerDeviceID, meta.PendingHandoffTo, deviceID) {
			continue
		}
		live[meta.ID] = meta
		out = append(out, meta)
	}
	m.mu.RUnlock()

	if m.store == nil {
		return ListSnapshot{Sessions: out, Complete: true}, nil
	}
	recs, skipped, err := m.store.List()
	if err != nil {
		// Live rows only; never present a partial disk merge as complete.
		return ListSnapshot{
			Sessions: out,
			Complete: false,
			Degraded: true,
		}, err
	}
	for _, rec := range recs {
		if _, ok := live[rec.ID]; ok {
			continue
		}
		if deviceID != "" && !VisibleTo(rec.OwnerDeviceID, rec.PendingHandoffTo, deviceID) {
			continue
		}
		out = append(out, Meta{
			ID:                  rec.ID,
			Provider:            rec.Provider,
			Name:                rec.Name,
			NameSource:          effectiveNameSource(rec.Name, rec.NameSource),
			Model:               rec.Model,
			ThinkingLevel:       rec.ThinkingLevel,
			ModeID:              rec.ModeID,
			CollaborationModeID: rec.CollaborationModeID,
			PermissionProfileID: rec.PermissionProfileID,
			ApprovalsReviewer:   rec.ApprovalsReviewer,
			ServiceTier:         rec.ServiceTier,
			Personality:         rec.Personality,
			CWD:                 rec.CWD,
			AgentSessionID:      rec.AgentSessionID,
			AgentSessionAliases: append([]string(nil), rec.AgentSessionAliases...),
			OwnerDeviceID:       rec.OwnerDeviceID,
			PendingHandoffTo:    rec.PendingHandoffTo,
			HandoffNonce:        rec.HandoffNonce,
			SessionCost:         rec.SessionCost,
			Turns:               rec.Turns,
			InputTokens:         rec.InputTokens,
			OutputTokens:        rec.OutputTokens,
			CachedTokens:        rec.CachedTokens,
			CreatedAt:           rec.CreatedAt,
			UpdatedAt:           rec.UpdatedAt,
			Status:              rec.Status,
			Live:                false,
			LastSeq:             rec.LastSeq,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Live != out[j].Live {
			return out[i].Live
		}
		ti, tj := out[i].UpdatedAt, out[j].UpdatedAt
		if ti.IsZero() {
			ti = out[i].CreatedAt
		}
		if tj.IsZero() {
			tj = out[j].CreatedAt
		}
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return out[i].ID > out[j].ID
	})
	complete := skipped == 0
	return ListSnapshot{
		Sessions: out,
		Complete: complete,
		Degraded: skipped > 0,
		Skipped:  skipped,
	}, nil
}

func (m *Manager) liveSession(id string) (provider.Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.sessions[id]
	if !ok || e.dead {
		return nil, fmt.Errorf("%w: %q", ErrNotLive, id)
	}
	return e.sess, nil
}

// providerErr is err, unless the session the call went to is no longer id's
// live session: closed and removed (closeMatching deletes before it closes),
// replaced, or marked dead by a disconnect. Then the call failed because the
// session ended, and it is reported as ErrNotLive, wrapping err (MADR 0218 D1).
//
// Every caller of liveSession routes the errors of its calls on the session
// through here. liveSession's answer is stale as soon as m.mu is released, and
// a close in that window otherwise surfaces as the provider's own
// "session closed" rather than as session_not_live.
func (m *Manager) providerErr(id string, sess provider.Session, err error) error {
	if err == nil {
		return nil
	}
	m.mu.RLock()
	e, ok := m.sessions[id]
	gone := !ok || e.dead || e.sess != sess
	m.mu.RUnlock()
	if gone {
		return fmt.Errorf("%w: %q: %w", ErrNotLive, id, err)
	}
	return err
}

// Prompt sends a text prompt to a live session owned by (or claimable by)
// deviceID. A leading built-in slash command (see [BuiltinCommands]) is
// intercepted and handled by the daemon; every other prompt — including
// unknown /commands, which belong to the agent — is forwarded unchanged.
func (m *Manager) Prompt(ctx context.Context, id, text string, attachments []provider.Content, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	if strings.HasPrefix(text, "!") {
		return m.handleUnsandboxedBang(ctx, id, deviceID, text)
	}
	// forwarded is the agent command this prompt carries, when it is one, for
	// silent-command detection (MADR 0208 D10).
	var forwarded string
	// A leading token that looks like a command ("/name …") is routed rather
	// than sent verbatim to the agent. A "/" that is not a plausible command
	// name (a path, code, etc.) falls through as a normal prompt.
	if name, rest, ok := parseSlashCommand(text); ok && isCommandName(name) {
		// Canonical commands are resolved against what this session really
		// offers (MADR 0023); anything else belongs to the agent.
		if res, canonical := m.resolveCommand(id, name); canonical {
			handled, forward, err := m.runCanonical(ctx, id, deviceID, res, name, rest, attachments)
			if handled || err != nil {
				return err
			}
			// Not handled here: the agent executes this one. Send its own
			// command text, which may differ from what the user typed.
			text = forward
			forwarded, _, _ = parseSlashCommand(forward)
		} else if !m.agentAdvertises(id, name) {
			// Neither canonical nor offered by the agent. Report it rather than
			// sending confusing literal text to the model.
			m.echoUser(id, text)
			m.emitNotice(id, fmt.Sprintf(
				"“/%s” isn't available over the remote — it's not a built-in and "+
					"the agent hasn't offered it. Type /help for what you can run "+
					"from here.", name))
			return nil
		}
		// Else: the agent owns this command; forward it unchanged (it echoes the
		// user message itself), falling through to the normal prompt path.
		if forwarded == "" {
			forwarded = name
		}
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	parts := make([]provider.Content, 0, 1+len(attachments))
	// Text first so it precedes attachments in the block list; skip an empty
	// text part on an attachment-only prompt.
	if text != "" || len(attachments) == 0 {
		parts = append(parts, provider.Content{Type: "text", Text: text})
	}
	parts = append(parts, attachments...)
	// Start the turn clock immediately before dispatch, so the measurement
	// covers what the user waits for and not the command routing above
	// (MADR 0137 Phase 2). Cleared at turn end by the event pump.
	if forwarded != "" {
		m.armSilentWatch(id, forwarded)
	}
	m.markPromptStart(id)
	if err := sess.Prompt(ctx, parts); err != nil {
		m.clearPromptStart(id)
		return m.providerErr(id, sess, err)
	}
	return nil
}

// markPromptStart begins the turn clock for id. A prompt that replaces an
// unfinished turn resets it rather than keeping the older start, so a stalled
// turn cannot inflate the next one's measurement.
func (m *Manager) markPromptStart(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.sessions[id]; e != nil {
		e.promptAt = time.Now().UTC()
		e.firstOutputAt = time.Time{}
		e.replayWarned = false
	}
}

// clearPromptStart abandons the turn clock when dispatch itself failed: no
// turn ran, so there is nothing to time and no record to emit.
func (m *Manager) clearPromptStart(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.sessions[id]; e != nil {
		e.promptAt = time.Time{}
		e.firstOutputAt = time.Time{}
		e.silentWatch = nil
	}
}

// SetMode switches the session's active operating mode (ACP session modes).
// Errors when the provider session does not support modes.
func (m *Manager) SetMode(ctx context.Context, id, modeID, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	return m.setMode(ctx, id, modeID)
}

// setMode is the unauthorized half of [Manager.SetMode], shared with the /plan
// and /mode builtins (the prompt path authorized the caller already).
func (m *Manager) setMode(ctx context.Context, id, modeID string) error {
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	ms, ok := sess.(provider.ModeSession)
	if !ok {
		return fmt.Errorf("session does not support modes")
	}
	return m.providerErr(id, sess, ms.SetMode(ctx, modeID))
}

// SetCollaborationMode switches the independent Plan/Default axis.
func (m *Manager) SetCollaborationMode(ctx context.Context, id, modeID, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	return m.setCollaborationMode(ctx, id, modeID)
}

// SetExecutionEnvironment validates and stores a host-configured Codex
// environment selection for the next turn.
func (m *Manager) SetExecutionEnvironment(ctx context.Context, id string, selection *provider.EnvironmentSelection, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	environment, ok := sess.(provider.EnvironmentSession)
	if !ok {
		return provider.ErrNativeUnavailable
	}
	return m.providerErr(id, sess, environment.SetExecutionEnvironment(ctx, selection))
}

func (m *Manager) setCollaborationMode(ctx context.Context, id, modeID string) error {
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	cs, ok := sess.(provider.CollaborationModeSession)
	if !ok {
		return provider.ErrCollaborationUnsupported
	}
	return m.providerErr(id, sess, cs.SetCollaborationMode(ctx, modeID))
}

// SetConfigOption changes an agent-defined session config option (ACP session
// config options). Errors when the provider session does not support them.
func (m *Manager) SetConfigOption(ctx context.Context, id, optionID, kind, value, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	cs, ok := sess.(provider.ConfigSession)
	if !ok {
		return fmt.Errorf("session does not support config options")
	}
	return m.providerErr(id, sess, cs.SetConfigOption(ctx, optionID, kind, value))
}

// Rename changes a user-visible session label only after the provider-native
// title accepts the update. It is metadata, never an agent prompt or event.
func (m *Manager) Rename(ctx context.Context, id, title, deviceID string) (Meta, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Meta{}, fmt.Errorf("session name required")
	}
	if len(title) > maxSessionNameLen {
		return Meta{}, fmt.Errorf("session name too long")
	}
	if err := m.Authorize(id, deviceID, true); err != nil {
		return Meta{}, err
	}
	m.mu.RLock()
	e, ok := m.sessions[id]
	var sess provider.Session
	if ok && !e.dead {
		sess = e.sess
	}
	m.mu.RUnlock()
	if sess == nil {
		return Meta{}, fmt.Errorf("%w: %q", ErrNotLive, id)
	}
	rs, ok := sess.(provider.RenameSession)
	if !ok || !sess.Capabilities().Has(provider.CapRename) {
		return Meta{}, fmt.Errorf("session %q does not support rename", id)
	}
	if err := rs.Rename(ctx, title); err != nil {
		return Meta{}, err
	}
	m.mu.Lock()
	e, ok = m.sessions[id]
	if !ok || e.dead || e.sess != sess {
		m.mu.Unlock()
		return Meta{}, fmt.Errorf("%w: %q", ErrNotLive, id)
	}
	e.meta.Name = title
	e.meta.NameSource = NameSourceUser // MADR 0187 D2
	meta := e.meta
	m.mu.Unlock()
	_ = m.persistNow(meta)
	return meta, nil
}

// Diagnostics obtains bounded, read-only project metadata. It intentionally
// does not append history or broadcast a transcript event.
func (m *Manager) Diagnostics(ctx context.Context, id, deviceID string) (provider.Diagnostics, error) {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return provider.Diagnostics{}, err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return provider.Diagnostics{}, err
	}
	ds, ok := sess.(provider.DiagnosticsSession)
	if !ok {
		return provider.Diagnostics{}, fmt.Errorf("session %q does not support diagnostics", id)
	}
	d, err := ds.Diagnostics(ctx)
	return d, m.providerErr(id, sess, err)
}

// ModelCatalog returns the model picker catalog scoped to one live session:
// the models of the model provider that session is using, with its current
// model as the default (MADR 0043 D9). scope is provider.CatalogScopeModels or
// provider.CatalogScopeProviders.
//
// Unlike Diagnostics this does not claim the session — listing what a session
// could switch to is a read, and claiming it would steal ownership from another
// device just because a picker was opened. It still requires ownership: a
// session's model is not public information.
func (m *Manager) ModelCatalog(ctx context.Context, id, deviceID, scope string) (picker.Catalog, error) {
	if err := m.Authorize(id, deviceID, false); err != nil {
		return picker.Catalog{}, err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return picker.Catalog{}, err
	}
	mc, ok := sess.(provider.ModelCatalogSession)
	if !ok {
		return picker.Catalog{}, fmt.Errorf("session %q does not report a model catalog", id)
	}
	c, err := mc.ModelCatalog(ctx, scope)
	return c, m.providerErr(id, sess, err)
}

// Cancel cancels the in-flight turn on a session.
func (m *Manager) Cancel(ctx context.Context, id, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	return m.providerErr(id, sess, sess.Cancel(ctx))
}

// RespondPermission forwards a permission decision to the session.
func (m *Manager) RespondPermission(ctx context.Context, sessionID, permissionID, optionID string, cancelled bool, deviceID string) error {
	if err := m.Authorize(sessionID, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(sessionID)
	if err != nil {
		return err
	}
	ps, ok := sess.(provider.PermissionSession)
	if !ok {
		return fmt.Errorf("session %q does not support remote permissions", sessionID)
	}
	return m.providerErr(sessionID, sess, ps.RespondPermission(ctx, permissionID, optionID, cancelled, deviceID))
}

// maybeCreateReceipt triggers the signed-receipt round trip for one resolved
// permission decision (MADR 0077 P7). Called from the event pump, never from
// RespondPermission's own call path — D8 requires this never delay it, and
// the resolved event alone carries no tool_name/detail to build a Statement
// from, so req (the matching TypePermission event, captured by the caller
// before it was evicted from pendingPermissions) supplies them.
//
// A cancelled resolution or one with no DeviceID (a sweep, a timeout — see
// event.Event's DeviceID doc) has no device decision to attest to and is
// skipped outright, before ShouldReceipt is even consulted.
func (m *Manager) maybeCreateReceipt(sessionID string, resolved, req event.Event) {
	m.receiptsMu.RLock()
	rs := m.receipts
	m.receiptsMu.RUnlock()
	if rs.Transport == nil || !rs.Config.Enabled {
		return
	}
	if resolved.Status != event.PermissionStatusResolved || resolved.DeviceID == "" {
		return
	}
	toolName, detail := req.ToolName, req.Text
	if !receipt.ShouldReceipt(rs.Config, toolName, detail) {
		return
	}
	go m.runReceiptRoundTrip(rs, sessionID, resolved.PermissionID, resolved.DeviceID, resolved.OptionID, toolName, detail)
}

// receiptRoundTripTimeout bounds the phone's signing round trip (MADR 0077
// D8), fully decoupled from any provider's PermissionTimeoutSeconds: by the
// time this runs the permission has already been resolved and returned to
// the caller: this timeout only bounds how long a receipt is worth waiting
// for, never anything user-visible.
const receiptRoundTripTimeout = 10 * time.Second

// runReceiptRoundTrip performs the daemon-constructs/phone-signs round trip
// (D2) and appends exactly one line to deviceID's chain: either the real
// device-signed receipt, or — on timeout or an invalid signature — a
// daemon-signed receipt-unavailable marker (D8), so a gap in the chain is
// never silently indistinguishable from tampering. Always runs in its own
// goroutine (see maybeCreateReceipt); logs and returns on any local error
// building/storing the Statement, since there is nothing further to escalate
// to — the permission decision itself already completed successfully.
func (m *Manager) runReceiptRoundTrip(rs ReceiptSupport, sessionID, permissionID, deviceID, optionID, toolName, detail string) {
	m.signReceipt(rs, deviceID, sessionID, permissionID,
		func(chainScope string, prev *string) (*receipt.Statement, error) {
			return receipt.BuildPermissionDecisionStatement(
				sessionID, permissionID, deviceID, optionID, toolName, detail,
				time.Now().UTC(), chainScope, prev,
			)
		})
}

// signReceipt runs the daemon-constructs/device-signs round trip for one
// receipt of any kind (MADR 0077 D2, generalized in 0078 D5): build the
// Statement (via buildStmt, which receives the device's chain scope and the
// previous-line hash so it can set chain.prev_sha256), ask the device to
// sign it (correlationID keys the reply), verify the signature AND that the
// signed payload equals the sent one, and append to the device's chain — or,
// on timeout/invalid signature, append a daemon-signed receipt-unavailable
// marker so the chain never gaps. Always runs in its own goroutine (callers
// spawn it); logs and returns on any local error.
func (m *Manager) signReceipt(rs ReceiptSupport, deviceID, sessionID, correlationID string, buildStmt func(chainScope string, prev *string) (*receipt.Statement, error)) {
	ctx, cancel := context.WithTimeout(context.Background(), receiptRoundTripTimeout)
	defer cancel()

	// Archive the device's public key beside its chain first, best-effort:
	// the auth store is the ONLY other holder of this key, and a later
	// `pair revoke`/`pair prune` deletes it there — archiving at receipt
	// time is what keeps this chain verifiable for the rest of its life
	// (docs/guides/receipts.md "Revoked devices"). Fetched once here and reused for
	// signature verification below.
	devicePub, devicePubErr := rs.AuthStore.PublicKeyFor(deviceID)
	if devicePubErr == nil {
		if spki, err := x509.MarshalPKIXPublicKey(devicePub); err != nil {
			m.log.Warn("receipt: marshal device key for archive failed",
				slog.String("device_id", deviceID), slog.String("err", err.Error()))
		} else if err := rs.Store.ArchiveKey(deviceID, spki); err != nil {
			m.log.Warn("receipt: archive device key failed",
				slog.String("device_id", deviceID), slog.String("err", err.Error()))
		}
	}

	chainScope := "device:" + deviceID
	lastHash, ok, err := rs.Store.LastHash(deviceID)
	if err != nil {
		m.log.Warn("receipt: read last chain hash failed",
			slog.String("device_id", deviceID), slog.String("err", err.Error()))
		return
	}
	var prevSHA256 *string
	if ok {
		prevSHA256 = &lastHash
	}

	stmt, err := buildStmt(chainScope, prevSHA256)
	if err != nil {
		m.log.Warn("receipt: build statement failed", slog.String("err", err.Error()))
		return
	}
	payload, err := json.Marshal(stmt)
	if err != nil {
		m.log.Warn("receipt: marshal statement failed", slog.String("err", err.Error()))
		return
	}

	reason := ""
	jws, err := rs.Transport.RequestReceipt(ctx, deviceID, sessionID, correlationID, payload)
	switch {
	case err != nil:
		reason = "timeout"
	default:
		if devicePubErr != nil {
			reason = reasonInvalidSignature
			break
		}
		signed, verr := receipt.VerifyES256Compact(devicePub, jws)
		if verr != nil {
			reason = "invalid_signature"
			break
		}
		// D2's other half: a valid signature over the WRONG content is still
		// a rejection. The device signs the statement the daemon constructed —
		// it must not be able to substitute its own and have the daemon
		// durably record that. Compared semantically, not byte-for-byte: the
		// Dart client decodes and re-encodes the statement JSON before signing
		// (its parser has no raw-bytes passthrough), which is
		// content-preserving but not guaranteed byte-preserving.
		if !jsonSemanticallyEqual(payload, signed) {
			m.log.Warn("receipt: device signed a different statement than the daemon sent",
				slog.String("device_id", deviceID), slog.String("correlation_id", correlationID))
			reason = "invalid_signature"
			break
		}
		if err := rs.Store.Append(deviceID, jws); err != nil {
			m.logReceiptAppendFailure(msgReceiptAppendFailed, msgReceiptAppendedCloseFailed, deviceID, err)
		}
		return
	}

	// Re-read the chain hash for the marker: a permission receipt racing on
	// the same device could have appended between our read above and here.
	markerPrev := prevSHA256
	if h, ok2, herr := rs.Store.LastHash(deviceID); herr == nil && ok2 {
		markerPrev = &h
	}
	unavailable, err := receipt.BuildReceiptUnavailableStatement(correlationID, deviceID, reason, chainScope, markerPrev)
	if err != nil {
		m.log.Warn("receipt: build unavailable statement failed", slog.String("err", err.Error()))
		return
	}
	upayload, err := json.Marshal(unavailable)
	if err != nil {
		m.log.Warn("receipt: marshal unavailable statement failed", slog.String("err", err.Error()))
		return
	}
	daemonJWS, err := receipt.SignES256Compact(rs.DaemonKey, upayload)
	if err != nil {
		m.log.Warn("receipt: sign unavailable marker failed", slog.String("err", err.Error()))
		return
	}
	if err := rs.Store.Append(deviceID, daemonJWS); err != nil {
		m.logReceiptAppendFailure(msgMarkerAppendFailed, msgMarkerAppendedCloseFailed, deviceID, err)
	}
}

// The warnings a failed receipt Append logs. A receipt that was written and
// synced, with only the close of its file failing (receipt.ErrCloseAfterSync),
// is in the chain, so it gets the second text of its pair.
const (
	msgReceiptAppendFailed        = "receipt: append failed"
	msgReceiptAppendedCloseFailed = "receipt: appended, but closing its file failed"
	msgMarkerAppendFailed         = "receipt: append unavailable marker failed"
	msgMarkerAppendedCloseFailed  = "receipt: appended unavailable marker, but closing its file failed"
)

// logReceiptAppendFailure logs a failed receipt Append as a warning. If the
// receipt was written and synced and only the close of its file failed
// (receipt.ErrCloseAfterSync), it is in the chain, so the log says that
// (closedAfterSync) and not that the append failed (failed).
func (m *Manager) logReceiptAppendFailure(failed, closedAfterSync, deviceID string, err error) {
	msg := failed
	if errors.Is(err, receipt.ErrCloseAfterSync) {
		msg = closedAfterSync
	}
	m.log.Warn(msg, slog.String("device_id", deviceID), slog.String("err", err.Error()))
}

// maybeCreateHandoffReceipt fires a background handoff receipt round trip
// (MADR 0078 D4) if receipts and handoff attestation are both enabled. The
// signer is the device performing the attested half: the releaser signs the
// release Statement (into its chain), the claimer signs the claim Statement
// (into its). release=true selects the release predicate. Non-blocking:
// callers (Release/Claim) have already completed the ownership change.
func (m *Manager) maybeCreateHandoffReceipt(sessionID, signerDeviceID, fromDeviceID, toDeviceID, nonce string, release bool) {
	m.receiptsMu.RLock()
	rs := m.receipts
	m.receiptsMu.RUnlock()
	if rs.Transport == nil || !rs.Config.Enabled || !rs.Config.Handoffs {
		return
	}
	now := time.Now().UTC()
	// The transport correlates the reply by an opaque id; the handoff subject
	// name is unique per transfer and per side, so it doubles as that id.
	correlationID := "handoff:" + nonce + ":"
	if release {
		correlationID += "release"
	} else {
		correlationID += "claim"
	}
	go m.signReceipt(rs, signerDeviceID, sessionID, correlationID,
		func(chainScope string, prev *string) (*receipt.Statement, error) {
			if release {
				return receipt.BuildHandoffReleaseStatement(
					sessionID, fromDeviceID, toDeviceID, nonce, now, chainScope, prev)
			}
			return receipt.BuildHandoffClaimStatement(
				sessionID, signerDeviceID, fromDeviceID, nonce, now, chainScope, prev)
		})
}

// jsonSemanticallyEqual reports whether a and b decode to the same JSON
// value — same object keys/values, same array elements in order — ignoring
// key order and whitespace. Undecodable input is never equal to anything.
func jsonSemanticallyEqual(a, b []byte) bool {
	var av, bv any
	if json.Unmarshal(a, &av) != nil || json.Unmarshal(b, &bv) != nil {
		return false
	}
	return reflect.DeepEqual(av, bv)
}

// RespondQuestion forwards a multi-question form answer to the session.
func (m *Manager) RespondQuestion(ctx context.Context, sessionID, questionID string, answers provider.QuestionAnswers, cancelled bool, deviceID string) error {
	if err := m.Authorize(sessionID, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(sessionID)
	if err != nil {
		return err
	}
	qs, ok := sess.(provider.QuestionSession)
	if !ok {
		return fmt.Errorf("session %q does not support remote questions", sessionID)
	}
	return m.providerErr(sessionID, sess, qs.RespondQuestion(ctx, questionID, answers, cancelled))
}

// DeclineQuestion forwards the user's explicit "no" to a form that offered it
// (MADR 0191 D3). A session whose protocol has no decline gets a cancel, the
// closest answer it can give (D4).
func (m *Manager) DeclineQuestion(ctx context.Context, sessionID, questionID, deviceID string) error {
	if err := m.Authorize(sessionID, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(sessionID)
	if err != nil {
		return err
	}
	if ds, ok := sess.(provider.QuestionDeclineSession); ok {
		return m.providerErr(sessionID, sess, ds.DeclineQuestion(ctx, questionID))
	}
	qs, ok := sess.(provider.QuestionSession)
	if !ok {
		return fmt.Errorf("session %q does not support remote questions", sessionID)
	}
	return m.providerErr(sessionID, sess, qs.RespondQuestion(ctx, questionID, nil, true))
}

// Fork branches the provider-native conversation into a new live session
// (MADR 0020 Sprint 5). messageID is optional. The new session is owned by
// the same device and resumes the forked agent id.
func (m *Manager) Fork(ctx context.Context, id, messageID, deviceID string) (Meta, error) {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return Meta{}, err
	}
	m.mu.RLock()
	e, ok := m.sessions[id]
	var meta Meta
	var sess provider.Session
	if ok && !e.dead {
		meta = e.meta
		sess = e.sess
	}
	m.mu.RUnlock()
	if sess == nil {
		return Meta{}, fmt.Errorf("%w: %q", ErrNotLive, id)
	}
	fs, ok := sess.(provider.ForkSession)
	if !ok || !sess.Capabilities().Has(provider.CapFork) {
		return Meta{}, fmt.Errorf("session %q does not support fork", id)
	}
	deferGoal := false
	if gs, ok := sess.(provider.GoalSession); ok {
		if g, present := gs.CurrentGoal(); provider.GoalIsActive(g, present) {
			deferGoal = true
		}
	}
	res, err := fs.Fork(ctx, provider.ForkOptions{LastTurnID: messageID, DeferGoalContinuation: deferGoal})
	if err != nil && deferGoal && strings.Contains(err.Error(), "experimental") {
		return Meta{}, fmt.Errorf("pause or clear the active goal before forking")
	}
	if err != nil {
		return Meta{}, err
	}
	if res.ForkedFromID != "" && res.ForkedFromID != sess.AgentSessionID() {
		return Meta{}, fmt.Errorf("fork source mismatch: got %q want %q", res.ForkedFromID, sess.AgentSessionID())
	}
	newAgentID := res.AgentSessionID
	name := meta.Name
	if name != "" {
		name += " (fork)"
	} else {
		name = "fork"
	}
	// The derived name keeps the parent's source: the fork of a session the
	// user named is the user's; any other fork stays open to agent titles
	// (MADR 0187 D2).
	nameSource := NameSourceGenerated
	if effectiveNameSource(meta.Name, meta.NameSource) == NameSourceUser {
		nameSource = NameSourceUser
	}
	return m.create(ctx, meta.Provider, provider.StartOptions{
		Name:                name,
		CWD:                 meta.CWD,
		Model:               meta.Model,
		ThinkingLevel:       meta.ThinkingLevel,
		ModeID:              meta.ModeID,
		CollaborationModeID: meta.CollaborationModeID,
		PermissionProfileID: meta.PermissionProfileID,
		ApprovalsReviewer:   meta.ApprovalsReviewer,
		ServiceTier:         meta.ServiceTier,
		Personality:         meta.Personality,
		AgentSessionID:      newAgentID,
	}, deviceID, createOptions{nameSource: nameSource})
}

// Revert undoes a message in the provider-native session (OpenCode).
func (m *Manager) Revert(ctx context.Context, id, messageID, partID, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	rs, ok := sess.(provider.RevertSession)
	if !ok || !sess.Capabilities().Has(provider.CapRevert) {
		return fmt.Errorf("session %q does not support revert", id)
	}
	if err := rs.Revert(ctx, messageID, partID); err != nil {
		return m.providerErr(id, sess, err)
	}
	m.emitNotice(id, "Reverted message "+messageID)
	return nil
}

// Unrevert restores previously reverted messages.
func (m *Manager) Unrevert(ctx context.Context, id, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	rs, ok := sess.(provider.RevertSession)
	if !ok || !sess.Capabilities().Has(provider.CapRevert) {
		return fmt.Errorf("session %q does not support unrevert", id)
	}
	if err := rs.Unrevert(ctx); err != nil {
		return m.providerErr(id, sess, err)
	}
	m.emitNotice(id, "Restored reverted messages")
	return nil
}

// Diff returns a short file-change summary for the session (OpenCode GET …/diff).
// Also emits a notice so multi-device clients see the same strip.
func (m *Manager) Diff(ctx context.Context, id, messageID, deviceID string) (provider.DiffResult, error) {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return provider.DiffResult{}, err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return provider.DiffResult{}, err
	}
	ds, ok := sess.(provider.DiffSession)
	if !ok || !sess.Capabilities().Has(provider.CapDiff) {
		return provider.DiffResult{}, fmt.Errorf("session %q does not support diff", id)
	}
	res, err := ds.Diff(ctx, messageID)
	if err != nil {
		return provider.DiffResult{}, m.providerErr(id, sess, err)
	}
	if res.Summary != "" {
		m.emitNotice(id, res.Summary)
	}
	return res, nil
}

// workspaceSession resolves an owned, live session that can inspect its
// workspace. Every workspace entry point goes through it so the ownership check
// and the interface assertion cannot drift apart between operations.
func (m *Manager) workspaceSession(id, deviceID string) (provider.WorkspaceSession, error) {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return nil, err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return nil, err
	}
	ws, ok := sess.(provider.WorkspaceSession)
	if !ok || !sess.Capabilities().Has(provider.CapWorkspace) {
		return nil, fmt.Errorf("session %q does not support workspace inspection", id)
	}
	return ws, nil
}

// Shell runs one command in an owned session's working directory.
func (m *Manager) Shell(ctx context.Context, id, command, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	sh, ok := sess.(provider.ShellSession)
	if !ok || !sess.Capabilities().Has(provider.CapShell) {
		return fmt.Errorf("session %q does not support direct shell", id)
	}
	return m.providerErr(id, sess, sh.Shell(ctx, command))
}

// shareSession resolves an owned, live session that can report share state.
func (m *Manager) shareSession(id, deviceID string) (provider.ShareSession, error) {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return nil, err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return nil, err
	}
	sh, ok := sess.(provider.ShareSession)
	if !ok {
		return nil, fmt.Errorf("session %q does not support sharing", id)
	}
	return sh, nil
}

// CurrentShare reads an owned session's publication state.
func (m *Manager) CurrentShare(ctx context.Context, id, deviceID string) (provider.ShareState, error) {
	sh, err := m.shareSession(id, deviceID)
	if err != nil {
		return provider.ShareState{}, err
	}
	st, err := sh.CurrentShare(ctx)
	return st, m.providerErr(id, sh, err)
}

// Share publishes an owned session.
func (m *Manager) Share(ctx context.Context, id, deviceID string) (provider.ShareState, error) {
	sh, err := m.shareSession(id, deviceID)
	if err != nil {
		return provider.ShareState{}, err
	}
	st, err := sh.Share(ctx)
	return st, m.providerErr(id, sh, err)
}

// Unshare revokes an owned session's share.
func (m *Manager) Unshare(ctx context.Context, id, deviceID string) error {
	sh, err := m.shareSession(id, deviceID)
	if err != nil {
		return err
	}
	return m.providerErr(id, sh, sh.Unshare(ctx))
}

// RefreshSkills recycles an owned session's idle engine instance.
func (m *Manager) RefreshSkills(ctx context.Context, id, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	sess, err := m.liveSession(id)
	if err != nil {
		return err
	}
	rs, ok := sess.(provider.SkillRefreshSession)
	if !ok || !sess.Capabilities().Has(provider.CapSkillRefresh) {
		return fmt.Errorf("session %q does not support skill refresh", id)
	}
	return m.providerErr(id, sess, rs.RefreshSkills(ctx))
}

// ListWorkspace lists one directory of an owned session's workspace.
func (m *Manager) ListWorkspace(ctx context.Context, id, path, deviceID string) ([]provider.WorkspaceEntry, error) {
	ws, err := m.workspaceSession(id, deviceID)
	if err != nil {
		return nil, err
	}
	entries, err := ws.ListWorkspace(ctx, path)
	return entries, m.providerErr(id, ws, err)
}

// ReadWorkspace reads one text file from an owned session's workspace.
func (m *Manager) ReadWorkspace(ctx context.Context, id, path, deviceID string) (provider.WorkspaceContent, error) {
	ws, err := m.workspaceSession(id, deviceID)
	if err != nil {
		return provider.WorkspaceContent{}, err
	}
	content, err := ws.ReadWorkspace(ctx, path)
	return content, m.providerErr(id, ws, err)
}

// SearchWorkspace searches an owned session's workspace.
func (m *Manager) SearchWorkspace(ctx context.Context, id, kind, query, deviceID string) (provider.WorkspaceSearch, error) {
	ws, err := m.workspaceSession(id, deviceID)
	if err != nil {
		return provider.WorkspaceSearch{}, err
	}
	found, err := ws.SearchWorkspace(ctx, kind, query)
	return found, m.providerErr(id, ws, err)
}

// Close closes and removes a live session; persistence is updated to disconnected
// unless purge is true (hard delete from disk).
func (m *Manager) Close(ctx context.Context, id, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	return m.close(ctx, id, false)
}

// Delete closes a live session if any and removes disk record.
func (m *Manager) Delete(ctx context.Context, id, deviceID string) error {
	if err := m.Authorize(id, deviceID, true); err != nil {
		return err
	}
	return m.close(ctx, id, true)
}

func (m *Manager) close(ctx context.Context, id string, purge bool) error {
	return m.closeMatching(ctx, id, nil, purge)
}

// closeMatching closes and removes a session. When expect is non-nil the entry
// is only removed if it still holds that exact session, making the removal
// atomic with the identity check (auto-close vs. close-and-replace races).
func (m *Manager) closeMatching(ctx context.Context, id string, expect provider.Session, purge bool) error {
	m.mu.Lock()
	e, ok := m.sessions[id]
	if ok && expect != nil && e.sess != expect {
		// Replaced while we decided to close: the new session is not ours.
		m.mu.Unlock()
		return fmt.Errorf("%w: %q", ErrNotLive, id)
	}
	var histSnap []event.Event
	var histState *wire.State
	var histGen, lastSeq uint64
	if ok {
		// Snapshot history before dropping the entry so close can persist it
		// without holding m.mu across disk I/O (Phase D).
		if !purge && len(e.history) > 0 {
			histSnap = make([]event.Event, len(e.history))
			copy(histSnap, e.history)
		}
		if !purge {
			histState = e.keyed.Clone()
		}
		histGen, lastSeq = e.histGen, e.seq
		// Deleted here, under m.mu, before Close below. providerErr relies on
		// that order: a call that fails because Close ran finds the entry gone
		// and reports ErrNotLive (MADR 0218 D3).
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	// Cancel any pending debounced writes for this id — we flush or purge now.
	// Without clearing dirtyPersist a scheduled meta flush could re-create a
	// just-deleted record up to persistDebounce later.
	m.clearHistoryDirty(id)
	m.clearPersistDirty(id)

	if ok {
		e.cancel()
		var closeErr error
		if purge {
			// Hard delete: purge provider-side durable state when supported
			// (e.g. OpenCode HTTP engine session), then local close.
			if ps, ok := e.sess.(provider.PurgeSession); ok {
				closeErr = ps.Purge(ctx)
			} else {
				closeErr = e.sess.Close(ctx)
			}
		} else {
			closeErr = e.sess.Close(ctx)
		}
		if closeErr != nil {
			m.log.Warn("provider session close failed",
				slog.String("session_id", id),
				slog.Bool("purge", purge),
				slog.String("err", closeErr.Error()),
			)
		}
		meta := e.meta
		meta.Status = StatusDisconnected
		meta.Live = false
		// Persisted below whether or not the history save succeeds (D14).
		meta.LastSeq = max(meta.LastSeq, lastSeq)
		var err error
		if purge {
			if m.store != nil {
				// Mark before Delete so an in-flight FlushPersist Save cannot
				// recreate the row after this returns.
				m.markPurged(id)
				// The live session is gone either way, but a surviving disk
				// record is not a success — report it.
				err = m.deleteStored(id)
			}
		} else {
			// Durable transcript first, then meta — a restart must see history
			// for listed non-live rows (Phase D).
			if m.store != nil {
				if werr := m.saveHistory(id, histSnap, histState, histGen); werr != nil {
					m.log.Warn("persist session history failed",
						slog.String("session_id", id),
						slog.String("err", werr.Error()),
					)
				}
			}
			_ = m.persistNow(meta)
		}
		m.log.Info("session closed", slog.String("session_id", id), slog.Bool("purge", purge))
		if idle := m.OnProviderIdle; idle != nil && m.LiveCountFor(meta.Provider) == 0 {
			idle(meta.Provider)
		}
		// Prefer disk errors to the client; provider close already logged.
		return err
	}

	if purge && m.store != nil {
		m.markPurged(id)
		return m.deleteStored(id)
	}
	return fmt.Errorf("%w: %q", ErrNotLive, id)
}

// maxPurgedIDs bounds the delete tombstone set (see [Manager.purged]).
const maxPurgedIDs = 256

func (m *Manager) markPurged(id string) {
	m.persistMu.Lock()
	if m.purged == nil {
		m.purged = make(map[string]struct{})
	}
	if _, dup := m.purged[id]; !dup {
		m.purged[id] = struct{}{}
		m.purgedOrder = append(m.purgedOrder, id)
		for len(m.purgedOrder) > maxPurgedIDs {
			delete(m.purged, m.purgedOrder[0])
			m.purgedOrder = m.purgedOrder[1:]
		}
	}
	m.persistMu.Unlock()
}

func (m *Manager) clearPurged(id string) {
	m.persistMu.Lock()
	if _, ok := m.purged[id]; ok {
		delete(m.purged, id)
		for i, v := range m.purgedOrder {
			if v == id {
				m.purgedOrder = append(m.purgedOrder[:i], m.purgedOrder[i+1:]...)
				break
			}
		}
	}
	m.persistMu.Unlock()
}

// isPurged reports whether id carries a delete tombstone.
func (m *Manager) isPurged(id string) bool {
	m.persistMu.Lock()
	defer m.persistMu.Unlock()
	_, ok := m.purged[id]
	return ok
}

// CloseAll closes every live session (daemon shutdown; bypasses owner checks).
// It marks the manager as shutting down so concurrent Create calls fail with
// ErrShuttingDown, drains in-flight per-id create locks, then closes sessions.
func (m *Manager) CloseAll(ctx context.Context) {
	m.runCancel()
	m.mu.Lock()
	m.shuttingDown = true
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	// Ensure any debounced status / transcript writes land before tear-down.
	m.FlushPersist()
	m.FlushHistory()

	// Wait for Creates that already hold a createLock (and may be inside
	// provider Start) to finish their unlock path, so we do not race insert.
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		m.createMu.Lock()
		n := len(m.createLocks)
		m.createMu.Unlock()
		if n == 0 {
			break
		}
		select {
		case <-ctx.Done():
			// Still close whatever is registered; residual Creates will fail
			// the post-Start shuttingDown check and tear down their process.
			goto closeSessions
		case <-time.After(10 * time.Millisecond):
		}
	}

closeSessions:
	for _, id := range ids {
		_ = m.close(ctx, id, false)
	}
	// Anything that slipped in between the snapshot and the drain (should be
	// none once shuttingDown is set and createLocks empty) still gets closed.
	m.mu.Lock()
	extra := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		extra = append(extra, id)
	}
	m.mu.Unlock()
	for _, id := range extra {
		_ = m.close(ctx, id, false)
	}
	// Everything above flushed; mark the epoch clean so the next boot keeps
	// the seq lineage (MADR 0068 P3). Written last: a crash anywhere before
	// this line correctly leaves the marker dirty.
	if m.store != nil && m.epoch != "" {
		if err := m.store.SaveEpoch(m.epoch, true); err != nil {
			m.log.Warn("epoch clean-mark failed", slog.String("err", err.Error()))
		}
	}
}

// persist schedules a debounced disk write for a live session's meta (status
// churn). The current in-memory meta is re-read at flush time, so callers pass
// only the id — a stale snapshot can never overwrite a newer immediate write.
func (m *Manager) persist(id string) {
	if m.store == nil {
		return
	}
	m.persistMu.Lock()
	defer m.persistMu.Unlock()
	if m.dirtyPersist == nil {
		m.dirtyPersist = make(map[string]struct{})
	}
	m.dirtyPersist[id] = struct{}{}
	if m.persistTimer != nil {
		m.persistTimer.Reset(persistDebounce)
		return
	}
	m.persistTimer = time.AfterFunc(persistDebounce, m.FlushPersist)
}

// persistNow writes meta immediately and cancels any pending debounced write
// for the same id (create / claim / close / disconnect). Returns a non-nil
// error when the durable write fails (callers that treat ownership as a
// security boundary must fail closed).
func (m *Manager) persistNow(meta Meta) error {
	if m.store == nil {
		return nil
	}
	m.persistMu.Lock()
	delete(m.dirtyPersist, meta.ID)
	m.persistMu.Unlock()
	return m.writePersist(meta)
}

// clearPersistDirty cancels a pending debounced meta write for id. Called on
// close/delete so a scheduled flush cannot resurrect a removed session's record.
func (m *Manager) clearPersistDirty(id string) {
	m.persistMu.Lock()
	delete(m.dirtyPersist, id)
	m.persistMu.Unlock()
}

// FlushPersist writes all pending debounced session records. Safe to call
// repeatedly; used on daemon shutdown and CloseAll. Each id's meta is re-read
// from the live map under m.mu, and ids whose session is gone are dropped, so
// the debounced path never reverts a newer write nor recreates a deleted row.
func (m *Manager) FlushPersist() {
	m.persistMu.Lock()
	if m.persistTimer != nil {
		m.persistTimer.Stop()
		m.persistTimer = nil
	}
	ids := make([]string, 0, len(m.dirtyPersist))
	for id := range m.dirtyPersist {
		ids = append(ids, id)
	}
	m.dirtyPersist = make(map[string]struct{})
	m.persistMu.Unlock()
	for _, id := range ids {
		m.mu.RLock()
		e, ok := m.sessions[id]
		var meta Meta
		if ok {
			meta = e.meta
		}
		m.mu.RUnlock()
		if !ok {
			continue
		}
		_ = m.writePersist(meta)
	}
	m.persistMu.Lock()
	if len(m.dirtyPersist) > 0 && m.persistTimer == nil {
		m.persistTimer = time.AfterFunc(persistDebounce, m.FlushPersist)
	}
	m.persistMu.Unlock()
}

func (m *Manager) writePersist(meta Meta) error {
	if m.store == nil {
		return nil
	}
	if m.isPurged(meta.ID) {
		return nil
	}
	err := m.store.Save(Record{
		ID:                  meta.ID,
		Provider:            meta.Provider,
		Name:                meta.Name,
		NameSource:          meta.NameSource,
		Model:               meta.Model,
		ThinkingLevel:       meta.ThinkingLevel,
		ModeID:              meta.ModeID,
		CollaborationModeID: meta.CollaborationModeID,
		PermissionProfileID: meta.PermissionProfileID,
		ApprovalsReviewer:   meta.ApprovalsReviewer,
		ServiceTier:         meta.ServiceTier,
		Personality:         meta.Personality,
		CWD:                 meta.CWD,
		AgentSessionID:      meta.AgentSessionID,
		AgentSessionAliases: append([]string(nil), meta.AgentSessionAliases...),
		OwnerDeviceID:       meta.OwnerDeviceID,
		PendingHandoffTo:    meta.PendingHandoffTo,
		HandoffNonce:        meta.HandoffNonce,
		SessionCost:         meta.SessionCost,
		Turns:               meta.Turns,
		InputTokens:         meta.InputTokens,
		OutputTokens:        meta.OutputTokens,
		CachedTokens:        meta.CachedTokens,
		CreatedAt:           meta.CreatedAt,
		Status:              meta.Status,
		LastSeq:             meta.LastSeq,
	})
	if err != nil {
		// Always log; security-critical callers also return the error (H-4).
		m.log.Warn("persist session failed",
			slog.String("session_id", meta.ID),
			slog.String("err", err.Error()),
		)
		return err
	}
	// A session.delete that landed during Save would otherwise leave the
	// just-written file as a resumable ghost (kilo showing after End).
	if m.isPurged(meta.ID) {
		return m.deleteStored(meta.ID)
	}
	return nil
}

// scheduleHistoryPersist marks a session's transcript dirty and starts/resets
// the debounce timer. Close paths flush immediately instead.
// Under continuous streams the debounce would reset forever; historyDirtySince
// + historyMaxLatency force a flush within the crash-loss bound (MADR 0056 M-3).
func (m *Manager) scheduleHistoryPersist(id string) {
	if m.store == nil || id == "" {
		return
	}
	m.historyMu.Lock()
	defer m.historyMu.Unlock()
	if m.dirtyHistory == nil {
		m.dirtyHistory = make(map[string]struct{})
	}
	if m.historyDirtySince == nil {
		m.historyDirtySince = make(map[string]time.Time)
	}
	if _, ok := m.historyDirtySince[id]; !ok {
		m.historyDirtySince[id] = time.Now()
	}
	m.dirtyHistory[id] = struct{}{}
	// Force flush when this id has been dirty longer than max latency.
	if since, ok := m.historyDirtySince[id]; ok && time.Since(since) >= historyMaxLatency {
		// Fire the timer now: the flush runs on the timer's goroutine, never
		// on the caller's, which is usually the pump (MADR 0201 D18).
		if m.historyTimer != nil {
			m.historyTimer.Reset(0)
		} else {
			m.historyTimer = time.AfterFunc(0, m.FlushHistory)
		}
		return
	}
	if m.historyTimer != nil {
		m.historyTimer.Reset(historyPersistDebounce)
		return
	}
	m.historyTimer = time.AfterFunc(historyPersistDebounce, m.FlushHistory)
}

func (m *Manager) clearHistoryDirty(id string) {
	m.historyMu.Lock()
	delete(m.dirtyHistory, id)
	if m.historyDirtySince != nil {
		delete(m.historyDirtySince, id)
	}
	m.historyMu.Unlock()
}

// histGenSeq numbers every change to any session's history ring. One counter
// for the package, so a snapshot of a replaced entry never looks newer than
// its replacement's (MADR 0201 D15).
var histGenSeq atomic.Uint64

// saveHistory is the only writer of durable transcripts (MADR 0201 D15).
// Flush, close and /clear all write through it, under historyWriteMu. It
// skips a purged session, so a late flush cannot recreate a deleted one, and
// a snapshot no newer than the one last written, so a stale flush cannot
// overwrite the close-time transcript.
func (m *Manager) saveHistory(id string, snap []event.Event, state *wire.State, gen uint64) error {
	m.historyWriteMu.Lock()
	defer m.historyWriteMu.Unlock()
	return m.saveHistoryLocked(id, snap, state, gen)
}

// saveHistoryLocked is saveHistory for a caller holding historyWriteMu. state
// is the keyed state saved beside snap, nil for none (0251 MADR AD10).
func (m *Manager) saveHistoryLocked(id string, snap []event.Event, state *wire.State, gen uint64) error {
	if m.store == nil || m.isPurged(id) || gen <= m.savedHistGen[id] {
		return nil
	}
	if err := m.store.SaveHistory(id, snap, state); err != nil {
		return err
	}
	if m.savedHistGen == nil {
		m.savedHistGen = make(map[string]uint64)
	}
	m.savedHistGen[id] = gen
	return nil
}

// deleteStored removes id's record and transcript under historyWriteMu, so no
// history write can land after it and recreate the directory (D15).
func (m *Manager) deleteStored(id string) error {
	m.historyWriteMu.Lock()
	defer m.historyWriteMu.Unlock()
	delete(m.savedHistGen, id)
	return m.store.Delete(id)
}

// afterHistorySnapshotHook, when set by a test, runs in FlushHistory between
// taking a session's snapshot and writing it, so a test can order a race.
// Atomic because a timer's flush may still be running when a test restores it.
var afterHistorySnapshotHook atomic.Pointer[func(id string)]

// FlushHistory writes dirty durable transcripts. Safe to call repeatedly;
// used on CloseAll and tests.
func (m *Manager) FlushHistory() {
	if m.store == nil {
		return
	}
	m.historyMu.Lock()
	if m.historyTimer != nil {
		m.historyTimer.Stop()
		m.historyTimer = nil
	}
	ids := make([]string, 0, len(m.dirtyHistory))
	for id := range m.dirtyHistory {
		ids = append(ids, id)
	}
	m.dirtyHistory = make(map[string]struct{})
	// Clear dirty-since for flushed ids so max-latency restarts cleanly.
	if m.historyDirtySince != nil {
		for _, id := range ids {
			delete(m.historyDirtySince, id)
		}
	}
	m.historyMu.Unlock()

	for _, id := range ids {
		m.mu.RLock()
		e, ok := m.sessions[id]
		var snap []event.Event
		var state *wire.State
		var gen uint64
		if ok && !e.dead {
			snap = make([]event.Event, len(e.history))
			copy(snap, e.history)
			state = e.keyed.Clone()
			gen = e.histGen
		}
		dead := ok && e.dead
		m.mu.RUnlock()
		if hook := afterHistorySnapshotHook.Load(); hook != nil {
			(*hook)(id)
		}
		// A dead-but-not-yet-removed entry has a nil snapshot; writing it would
		// clobber the full transcript the close path is about to flush. Skip it
		// (and unknown ids) — the close path owns the final durable write.
		if !ok || dead {
			continue
		}
		if err := m.saveHistory(id, snap, state, gen); err != nil {
			m.log.Warn("persist session history failed",
				slog.String("session_id", id),
				slog.String("err", err.Error()),
			)
		}
	}
	m.historyMu.Lock()
	if len(m.dirtyHistory) > 0 && m.historyTimer == nil {
		m.historyTimer = time.AfterFunc(historyPersistDebounce, m.FlushHistory)
	}
	m.historyMu.Unlock()
}

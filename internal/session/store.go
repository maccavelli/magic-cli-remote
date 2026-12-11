package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/fsutil"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
)

// Record is durable session metadata on disk.
type Record struct {
	ID       string      `json:"id"`
	Provider provider.ID `json:"provider"`
	Name     string      `json:"name"`
	// NameSource is Meta.NameSource. Records written before MADR 0187 omit
	// it; a named one is read as the user's (effectiveNameSource).
	NameSource string `json:"name_source,omitempty"`
	CWD        string `json:"cwd,omitempty"`
	// Model is the agent model this session was last (re)started with.
	// Empty means the provider's default. Persisted so resume after daemon
	// restart does not silently switch models (Phase 3.3).
	Model string `json:"model,omitempty"`
	// ThinkingLevel is the session's reasoning/thinking effort override.
	// Empty means the provider default (MADR 0052).
	ThinkingLevel       string `json:"thinking_level,omitempty"`
	ModeID              string `json:"mode_id,omitempty"`
	CollaborationModeID string `json:"collaboration_mode_id,omitempty"`
	PermissionProfileID string `json:"permission_profile_id,omitempty"`
	ApprovalsReviewer   string `json:"approvals_reviewer,omitempty"`
	ServiceTier         string `json:"service_tier,omitempty"`
	Personality         string `json:"personality,omitempty"`
	AgentSessionID      string `json:"agent_session_id,omitempty"`
	// AgentSessionAliases retain prior provider ids that reconcile to this
	// managed record. Old records omit the field and remain valid.
	AgentSessionAliases []string `json:"agent_session_aliases,omitempty"`
	// OwnerDeviceID is the paired device that owns this session (R4=B).
	// Empty means legacy/unowned — visible until claimed.
	OwnerDeviceID string `json:"owner_device_id,omitempty"`
	// PendingHandoffTo scopes a released session to one target device during
	// a handoff (MADR 0078 D2). Persisted so a release survives a daemon
	// restart mid-transfer; always empty once owned.
	PendingHandoffTo string `json:"pending_handoff_to,omitempty"`
	// HandoffNonce links the release and claim receipts of one transfer
	// (MADR 0078 D4). Persisted alongside PendingHandoffTo.
	HandoffNonce string `json:"handoff_nonce,omitempty"`
	// SessionCost is Meta.SessionCost. Records written before MADR 0189 omit
	// it, which reads as no cost reported.
	SessionCost *event.SessionCost `json:"session_cost,omitempty"`
	// Turns and the token totals are Meta's, accrued at each turn end
	// (PLAN 0138 6.3). Records written before PLAN 0138 Phase 12 omit them,
	// which reads as zero: the spend from before then is not recoverable.
	Turns        int       `json:"turns,omitempty"`
	InputTokens  int64     `json:"input_tokens,omitempty"`
	OutputTokens int64     `json:"output_tokens,omitempty"`
	CachedTokens int64     `json:"cached_tokens,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Status       string    `json:"status"`
	// LastSeq is the highest seq the session sent before it was last
	// persisted (MADR 0201 D14).
	LastSeq uint64 `json:"last_seq,omitempty"`
}

// Store persists session metadata under data_dir/sessions/<id>/meta.json.
type Store struct {
	root string
	log  *slog.Logger
	mu   sync.Mutex
	// rev and sha are the schema stamp this store writes and reads (the
	// daemon's own, wire.SchemaRev and wire.SchemaSHA256); a test sets another
	// to stand for the other side of a rollback.
	rev int
	sha string
	// rename moves a history.json aside; os.Rename, except in a test that makes
	// it fail.
	rename func(oldpath, newpath string) error
	// claim creates the backup name exclusively; claimFile, except in a test
	// that makes it fail (0251 AD145, row SD5).
	claim func(path string) (*os.File, error)
	// stale holds the sessions whose history.json is of another schema and could
	// not be set aside. Nothing is saved over it until a load sets it aside
	// (0251 AD118, row SD1).
	stale map[string]bool
}

// errHistoryStale is SaveHistory's refusal to write over a history.json of
// another schema that could not be set aside.
var errHistoryStale = errors.New("history.json is of another schema and could not be set aside; not overwritten")

// OpenStore creates the sessions root directory.
func OpenStore(dataDir string) (*Store, error) {
	root := filepath.Join(dataDir, "sessions")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	return &Store{root: root, log: slog.Default(), rev: wire.SchemaRev, sha: wire.SchemaSHA256,
		rename: os.Rename, claim: claimFile, stale: map[string]bool{}}, nil
}

// claimFile creates path, failing with fs.ErrExist when it is taken.
func claimFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
}

// atomicWrite durably replaces path with b via unique same-directory staging.
func (s *Store) atomicWrite(path string, b []byte) error {
	return fsutil.WriteFileAtomic(path, b, fsutil.AtomicOptions{
		Perm:     0o600,
		SyncFile: true,
		SyncDir:  true,
	})
}

func (s *Store) safeDir(id string) string {
	// Clean the ID and make it absolute to evaluate out any ".." components,
	// then Join strips the leading slash, pinning it safely under root.
	return filepath.Join(s.root, filepath.Clean("/"+id))
}

func (s *Store) path(id string) string {
	return filepath.Join(s.safeDir(id), "meta.json")
}

// Save writes a session record.
func (s *Store) Save(rec Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.safeDir(rec.ID)
	if dir == s.root {
		return fmt.Errorf("invalid session id")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	rec.UpdatedAt = time.Now().UTC()
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	// tmp + fsync + rename + parent-dir fsync: without the file fsync a crash
	// right after the rename can land an empty meta.json on some filesystems,
	// and without the parent-dir fsync the rename itself can be lost — the exact
	// corruption the rename dance exists to prevent.
	return s.atomicWrite(s.path(rec.ID), b)
}

// Get loads a record by id.
func (s *Store) Get(id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.path(id))
	if err != nil {
		return Record{}, err
	}
	var rec Record
	if err := json.Unmarshal(b, &rec); err != nil {
		return Record{}, err
	}
	return rec, nil
}

// ResolveAgentSession finds the one managed record that already represents a
// provider-native thread. Exact current ids win over historical aliases, so a
// reconnect cannot create a second managed row for one loaded thread.
func (s *Store) ResolveAgentSession(providerID provider.ID, agentSessionID string) (Record, bool) {
	if agentSessionID == "" {
		return Record{}, false
	}
	records, _, err := s.List()
	if err != nil {
		return Record{}, false
	}
	for _, rec := range records {
		if rec.Provider == providerID && rec.AgentSessionID == agentSessionID {
			return rec, true
		}
	}
	for _, rec := range records {
		if rec.Provider != providerID {
			continue
		}
		if slices.Contains(rec.AgentSessionAliases, agentSessionID) {
			return rec, true
		}
	}
	return Record{}, false
}

// List returns all readable records. skipped counts session dirs whose
// meta.json could not be read or decoded (MADR 0056 H-6). A root ReadDir
// failure is returned as err (not masked as an empty complete list).
func (s *Store) List() (out []Record, skipped int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, nil
		}
		return nil, 0, err
	}
	out = make([]Record, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, readErr := os.ReadFile(filepath.Join(s.root, e.Name(), "meta.json"))
		if readErr != nil {
			skipped++
			s.log.Warn("session list skipped unreadable meta",
				slog.String("session_id", e.Name()),
				slog.String("err", readErr.Error()),
			)
			continue
		}
		var rec Record
		if err := json.Unmarshal(b, &rec); err != nil {
			skipped++
			s.log.Warn("session list skipped corrupt meta",
				slog.String("session_id", e.Name()),
				slog.String("err", err.Error()),
			)
			continue
		}
		out = append(out, rec)
	}
	return out, skipped, nil
}

// Delete removes a session directory.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.safeDir(id)
	if dir == s.root {
		return fmt.Errorf("invalid session id")
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("delete session %s: %w", id, err)
	}
	delete(s.stale, id)
	return nil
}

// historyFile is the on-disk shape of a durable transcript (Phase D).
// Same retention policy as the live ring: bounded by bytes, evicted lowest
// content class first (MADR 0138 Phase 2).
type historyFile struct {
	// Events is oldest-first, each stamped with Seq from the live pump.
	Events []event.Event `json:"events"`
	// State is the keyed state document (wire.State.Doc), beside the events
	// and never evicted with them (0251 MADR AD10, rows K7a and K8). Omitted
	// when the session holds no keyed state, which is also what /clear saves
	// (row CL1).
	State json.RawMessage `json:"state,omitempty"`
	// SchemaRev and SchemaSHA256 stamp the file with the wire schema it was
	// written under. A file with another stamp, or none, is set aside on load
	// (0251 AD118, row SD1).
	SchemaRev    int    `json:"schema_rev,omitempty"`
	SchemaSHA256 string `json:"schema_sha256,omitempty"`
}

func (s *Store) historyPath(id string) string {
	return filepath.Join(s.safeDir(id), "history.json")
}

// epochFile records the daemon boot epoch and whether the last shutdown
// flushed cleanly (MADR 0068 P3). A dirty marker at load time means up to
// persistDebounce worth of events may be unflushed and seq counters can
// have regressed — the manager mints a fresh epoch so clients drop cached
// seqs instead of silently filtering real events.
type epochFile struct {
	Epoch string `json:"epoch"`
	Clean bool   `json:"clean"`
}

func (s *Store) epochPath() string { return filepath.Join(s.root, "epoch.json") }

// LoadEpoch returns the persisted boot epoch and clean-shutdown flag;
// ok=false when missing or corrupt (both mean "mint a new epoch").
func (s *Store) LoadEpoch() (epoch string, clean bool, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.epochPath())
	if err != nil {
		return "", false, false
	}
	var f epochFile
	if err := json.Unmarshal(b, &f); err != nil || f.Epoch == "" {
		return "", false, false
	}
	return f.Epoch, f.Clean, true
}

// SaveEpoch atomically persists the boot epoch and clean flag.
func (s *Store) SaveEpoch(epoch string, clean bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(epochFile{Epoch: epoch, Clean: clean})
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return s.atomicWrite(s.epochPath(), b)
}

// SaveHistory atomically writes the durable transcript for a session.
//
// The caller's slice is already classed and budgeted by the live ring, so this
// writes it whole. The independent guard below exists for the paths that do not
// come from a live ring — a caller passing arbitrary history — and applies the
// same class rule rather than a count: re-trimming by count here would undo the
// retention the ring just enforced, which is what made two of the operator's
// sessions lose every user_message (MADR 0138 F1).
//
// Files are 0600 under the session dir (same uid as the daemon; no off-host sync).
//
// state is the session's keyed state (nil or empty for none), saved beside the
// events as `state` with the file's schema stamp (0251 MADR AD10, AD118; rows
// K7a and SD1). The ring may have evicted the events a snapshot came from; the
// state still holds it (row K8).
func (s *Store) SaveHistory(id string, events []event.Event, state *wire.State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := s.safeDir(id)
	if dir == s.root {
		return fmt.Errorf("invalid session id")
	}
	if s.stale[id] {
		return errHistoryStale
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// Bound the file so disk cannot grow without bound, by the same policy the
	// live ring uses.
	events = boundHistoryByClass(events, historyFileBudgetBytes)
	hf := historyFile{Events: events, SchemaRev: s.rev, SchemaSHA256: s.sha}
	if state.Len() > 0 {
		hf.State = state.Doc()
	}
	b, err := json.Marshal(hf)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return s.atomicWrite(s.historyPath(id), b)
}

// stampText names a schema stamp for a warning.
func stampText(rev int, sha string) string {
	if sha == "" {
		return "none"
	}
	return fmt.Sprintf("rev %d, sha256 %s", rev, sha)
}

// setAsideHistory renames a history.json written under another schema to
// history.<rev>-<hash8>.json.bak (history.unstamped.json.bak when it has no
// stamp) in the session's directory, so it is never read again, and warns once
// with both stamps. A name that is taken is never overwritten: the file takes
// history.<stamp>.<n>.json.bak with the first free n, the name made exclusively,
// so a rollback and upgrade cycle keeps every file it sets aside. When the
// rename fails the file stays where it is, the session is marked stale so no save
// writes over it, and the next load tries again (0251 AD118, row SD1). The
// caller holds s.mu.
func (s *Store) setAsideHistory(id string, hf historyFile) {
	stamp := "unstamped"
	if hf.SchemaSHA256 != "" {
		stamp = fmt.Sprintf("%d-%s", hf.SchemaRev, hf.SchemaSHA256[:min(8, len(hf.SchemaSHA256))])
	}
	attrs := []any{
		slog.String("session_id", id),
		slog.String("file_stamp", stampText(hf.SchemaRev, hf.SchemaSHA256)),
		slog.String("daemon_stamp", stampText(s.rev, s.sha)),
	}
	name, err := s.moveAside(id, stamp)
	if err != nil {
		s.stale[id] = true
		s.log.Warn("session history written under another schema; the rename aside failed, the file stays "+
			"and is not overwritten, and the next load tries again", append(attrs, slog.String("err", err.Error()))...)
		return
	}
	delete(s.stale, id)
	s.log.Warn("session history written under another schema; set aside, the transcript starts empty",
		append(attrs, slog.String("set_aside_as", name))...)
}

// moveAside renames history.json to the first free history.<stamp>.json.bak or
// history.<stamp>.<n>.json.bak. Each name is claimed by creating it with
// O_EXCL, so an existing file with content is never replaced; the rename then
// replaces only an empty file, the one this call made or one a crash left (row
// SD7).
func (s *Store) moveAside(id, stamp string) (string, error) {
	dir := s.safeDir(id)
	for n := 0; ; n++ {
		name := "history." + stamp + ".json.bak"
		if n > 0 {
			name = fmt.Sprintf("history.%s.%d.json.bak", stamp, n)
		}
		to := filepath.Join(dir, name)
		f, err := s.claim(to)
		if errors.Is(err, fs.ErrExist) {
			// A 0-byte backup holds no data: a crash between the claim and the
			// rename left it. Its name is free; one with content never is (AD147).
			if fi, serr := os.Stat(to); serr == nil && fi.Mode().IsRegular() && fi.Size() == 0 {
				if err := s.rename(s.historyPath(id), to); err != nil {
					return "", err
				}
				return name, nil
			}
			continue
		}
		if err != nil {
			return "", err
		}
		_ = f.Close()
		if err := s.rename(s.historyPath(id), to); err != nil {
			_ = os.Remove(to)
			return "", err
		}
		return name, nil
	}
}

// LoadHistory returns the durable transcript for a session, or an empty
// non-nil slice when missing/corrupt. Unknown ids are not an error (same
// contract as live History). A file written under another schema is set aside
// and reads as empty (row SD1).
func (s *Store) LoadHistory(id string) []event.Event {
	events, _ := s.LoadHistoryState(id)
	return events
}

// LoadHistoryState is LoadHistory with the keyed state saved beside the events;
// the state is empty when the file holds none.
func (s *Store) LoadHistoryState(id string) ([]event.Event, *wire.State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.historyPath(id))
	if err != nil {
		// A session with no transcript yet is the normal cold case; warning on
		// it would train the reader to ignore this line. Anything else lost a
		// transcript that exists (MADR 0141 F3).
		if os.IsNotExist(err) {
			delete(s.stale, id)
		} else {
			s.log.Warn("session history unreadable; transcript dropped",
				slog.String("session_id", id),
				slog.String("path", s.historyPath(id)),
				slog.String("err", err.Error()),
			)
		}
		return []event.Event{}, &wire.State{}
	}
	var hf historyFile
	if err := json.Unmarshal(b, &hf); err != nil {
		s.log.Warn("session history did not parse; transcript dropped",
			slog.String("session_id", id),
			slog.Int("bytes", len(b)),
			slog.String("err", err.Error()),
			slog.String("hint", "the file must be {\"events\":[...]}; a bare JSON array "+
				"decodes as no events"),
		)
		return []event.Event{}, &wire.State{}
	}
	if hf.Events == nil {
		s.log.Warn("session history has no events key; transcript dropped",
			slog.String("session_id", id),
			slog.Int("bytes", len(b)),
		)
		return []event.Event{}, &wire.State{}
	}
	if hf.SchemaSHA256 != s.sha {
		s.setAsideHistory(id, hf)
		return []event.Event{}, &wire.State{}
	}
	delete(s.stale, id)
	state := &wire.State{}
	if len(hf.State) > 0 {
		st, err := wire.StateFromDoc(hf.State)
		if err != nil {
			// The events are intact; the state is not rebuilt from them (0251
			// AD109), so the session starts with none.
			s.log.Warn("session history state did not parse; keyed state dropped",
				slog.String("session_id", id),
				slog.String("err", err.Error()),
			)
		} else {
			state = st
		}
	}
	return boundHistoryByClass(hf.Events, historyFileBudgetBytes), state
}

// historyFileBudgetBytes bounds one session's durable transcript. Equal to the
// live per-session budget: a file larger than the ring it seeds would be
// silently truncated on load anyway, and a smaller one would throw away
// retention the ring had already decided to keep.
const historyFileBudgetBytes = historyBudgetBytes

// boundHistoryByClass returns events unchanged when it fits budget, and
// otherwise drops lowest-class-first, oldest-first within a class, until it
// does. The newest event is always kept.
//
// This is the same rule entry.enforceHistoryBudgetLocked applies in memory,
// expressed over a plain slice so the file and the ring cannot disagree about
// what a transcript is.
func boundHistoryByClass(events []event.Event, budget int) []event.Event {
	if events == nil {
		// Always write a concrete slice so the file is never null-JSON.
		return []event.Event{}
	}
	total := 0
	for i := range events {
		total += event.Bytes(&events[i])
	}
	if total <= budget || len(events) < 2 {
		return events
	}

	need := total - budget
	drop := make([]bool, len(events))
	freed := 0
	newest := len(events) - 1
	for cls := event.ClassTelemetry; freed < need; cls++ {
		for i := 0; i < newest && freed < need; i++ {
			if drop[i] || event.ClassOf(events[i].Type) != cls {
				continue
			}
			drop[i] = true
			freed += event.Bytes(&events[i])
		}
		if cls == event.ClassAnchor {
			break
		}
	}

	out := make([]event.Event, 0, len(events))
	for i := range events {
		if !drop[i] {
			out = append(out, events[i])
		}
	}
	return out
}

//go:build capture_gobble

package gobble

// The release capture: it records what a gobble release sends, as the fixture
// testdata/wire/<version>/frames.jsonl that fixture_test.go reads (MADR 0249
// Amendments D and E; the steps of 0179-PLAN-gobble-native-acp-provider.md,
// P3). It runs the installed gobble against a paid upstream and spends quota,
// so it is behind the capture_gobble tag and runs only on the owner's word:
//
//	ANTHROPIC_API_KEY=<set in the environment; never printed>
//	MCREMOTE_WIRE_CAPTURE_DIR=<an empty directory for the frames>
//	MCREMOTE_CAPTURE_GOBBLE_BIN=<path>   optional; gobble on PATH by default
//
//	go test -tags capture_gobble ./internal/provider/gobble/ -run '^TestCaptureGobbleRelease$' -count=1 -timeout 1800s -v
//
// The frames land in $MCREMOTE_WIRE_CAPTURE_DIR/gobble/. meta.json and the
// redaction scan are the PLAN's steps, as in 0179 P3. Every other test in this
// file is offline: no gobble, no network, no capture directory.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent"
	"github.com/maccavelli/magic-cli-remote/internal/wirecap"
)

const (
	// captureKeyEnv is the one credential the capture uses, by name: gobble
	// reads it itself. The driver tests only that it is set.
	captureKeyEnv = "ANTHROPIC_API_KEY"
	// captureBinEnv optionally names the gobble binary to capture.
	captureBinEnv = "MCREMOTE_CAPTURE_GOBBLE_BIN"
	// captureModel is the model the owner approved for the capture (MADR 0249
	// AD30): claude's cheap fast alias, after OpenCode Zen's paid account ran
	// out of credits and its free model hit its usage limit. It is named in
	// full so gobble's default never answers instead.
	captureModel = "claude/claude-haiku-5-5"
	// captureTurnLimit bounds one turn.
	captureTurnLimit = 4 * time.Minute
	// captureDeadline bounds the whole run, every call and turn in it (AD24).
	captureDeadline = 25 * time.Minute
	// captureCloseLimit bounds a close, which kills the agent and returns once
	// it is reaped.
	captureCloseLimit = 30 * time.Second
	// captureReplayQuiet ends the wait for a load's replayed updates.
	captureReplayQuiet = 5 * time.Second
	// captureMinSecretLen is the shortest credential value searched for in the
	// frames; a shorter one would match ordinary text.
	captureMinSecretLen = 8
	// captureNoCredentialHome is phase 2's GOBBLE_HOME, under the scratch home.
	captureNoCredentialHome = "gobble-home-no-credential"
	// captureRefusal is gobble's answer to a rename or fork mid-turn, as the
	// offline fakes give it.
	captureRefusal = "-32600 a prompt is already running"
	// captureStopReasonError is the stop reason of a turn that failed (AD27).
	captureStopReasonError = "error"
)

// captureSystemEnv names the variables a child keeps from the parent, when
// set: what a process needs to find programs, write temporary files, speak
// the locale and reach the network. Nothing else passes (AD17).
var captureSystemEnv = []string{
	"PATH", "TMPDIR", "LANG", "LC_ALL", "LC_CTYPE", "TZ", "SSL_CERT_FILE", "SSL_CERT_DIR",
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy",
}

// captureProxyNames are the proxy variables, in upper case, whose URL may carry
// a credential, so the frames scan includes them (AD28).
var captureProxyNames = []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"}

// captureRetryNotices begin the notices gobble's retries produce
// (notify.go's handleRetry); the capture allows none (AD26).
var captureRetryNotices = []string{"gobble is retrying", "gobble stopped retrying"}

// captureCredentialSuffixes mark a variable whose value the frames must never
// hold (AD22).
var captureCredentialSuffixes = []string{"_API_KEY", "_TOKEN", "_SECRET", "_PASSWORD", "_KEY"}

// errCaptureModelRefused stops the capture before any prompt (AD16).
var errCaptureModelRefused = errors.New("gobble refused the capture's model switch; no prompt was sent")

// captureFrames is where wirecap writes gobble's frames under dir.
func captureFrames(dir string) string { return filepath.Join(dir, "gobble", "frames.jsonl") }

// captureConfig is what a capture needs from its environment (AD15, AD20):
// the frames directory, empty of an earlier capture, and the key set. It
// never returns or prints the key's value.
func captureConfig(getenv func(string) string, exists func(string) bool) (dir string, err error) {
	var missing []string
	if getenv(captureKeyEnv) == "" {
		missing = append(missing, captureKeyEnv+" (set, never printed)")
	}
	dir = strings.TrimSpace(getenv(wirecap.EnvDir))
	if dir == "" {
		missing = append(missing, wirecap.EnvDir+" (the frames directory)")
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("the capture needs %s; nothing was started", strings.Join(missing, " and "))
	}
	if f := captureFrames(dir); exists(f) {
		return "", fmt.Errorf("%s already holds a capture, and wirecap appends to it; start from an empty directory", f)
	}
	return dir, nil
}

// fileExists reports whether path names an existing file.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// captureChildEnv is the whole environment for one phase (AD17): the system
// variables the parent sets, the capture's own variables, HOME and
// GOBBLE_HOME as given, and the key only when withKey. No other credential
// and no GOBBLE_*_DIR passes, whatever the parent holds.
func captureChildEnv(parent []string, home, gobbleHome string, withKey bool) []string {
	keep := map[string]bool{wirecap.EnvDir: true, wirecap.EnvHostKey: true}
	for _, name := range captureSystemEnv {
		keep[name] = true
	}
	if withKey {
		keep[captureKeyEnv] = true
	}
	env := []string{"HOME=" + home, "GOBBLE_HOME=" + gobbleHome}
	for _, kv := range parent {
		name, _, ok := strings.Cut(kv, "=")
		if ok && keep[name] {
			env = append(env, kv)
		}
	}
	slices.Sort(env)
	return env
}

// applyEnv makes env the whole process environment, which the agent process
// inherits, and returns what puts the previous one back.
func applyEnv(env []string) (restore func(), err error) {
	saved := os.Environ()
	set := func(kvs []string) error {
		os.Clearenv()
		for _, kv := range kvs {
			name, value, _ := strings.Cut(kv, "=")
			if err := os.Setenv(name, value); err != nil {
				return err
			}
		}
		return nil
	}
	if err := set(env); err != nil {
		_ = set(saved)
		return func() {}, err
	}
	return func() { _ = set(saved) }, nil
}

// isCredentialName reports whether a variable's value must never reach the
// frames.
func isCredentialName(name string) bool {
	if slices.Contains(captureProxyNames, strings.ToUpper(name)) {
		return true
	}
	return slices.ContainsFunc(captureCredentialSuffixes, func(s string) bool { return strings.HasSuffix(name, s) })
}

// quarantineLeaks searches frames for a credential value of parent and, on a
// hit, removes the file, so it cannot be committed (AD25). It returns the
// variables' names only. A missing file holds nothing.
func quarantineLeaks(frames string, parent []string) []string {
	b, err := os.ReadFile(frames)
	if err != nil {
		return nil
	}
	names := framesHoldCredentials(b, parent)
	if len(names) > 0 {
		if err := os.Remove(frames); err != nil {
			names = append(names, "(the file could not be removed: "+err.Error()+")")
		}
	}
	return names
}

// withFramesScan runs run, then scans and quarantines the frames however run
// ends: with an error, early, or by panic (AD25).
func withFramesScan(frames string, parent []string, run func() error) (leaked []string, err error) {
	defer func() { leaked = quarantineLeaks(frames, parent) }()
	return nil, run()
}

// captureSettings is the scratch gobble's settings.yaml: the capture's model as
// its default, a small compaction.keepRecentTokens so /compact has something
// to compact, and every retry off, so no paid call runs twice (AD26).
func captureSettings(model string) string {
	upstream, name, _ := strings.Cut(model, "/")
	return "defaultProvider: " + upstream + "\ndefaultModel: " + name + "\n" +
		"compaction:\n  keepRecentTokens: 1000\n" +
		"retry:\n  enabled: false\n  maxRetries: 0\n  retryAfterCut: false\n  offlineWaitMs: 0\n"
}

// framesHoldCredentials names each credential variable of parent whose value
// appears in frames, as written or as JSON encodes it (AD22). It returns names
// only, never a value.
func framesHoldCredentials(frames []byte, parent []string) []string {
	var found []string
	for _, kv := range parent {
		name, value, ok := strings.Cut(kv, "=")
		if !ok || len(value) < captureMinSecretLen || !isCredentialName(name) {
			continue
		}
		encoded, _ := json.Marshal(value)
		if strings.Contains(string(frames), value) || strings.Contains(string(frames), strings.Trim(string(encoded), `"`)) {
			found = append(found, name)
		}
	}
	slices.Sort(found)
	return found
}

// gobbleVersionNote is gobble's whole `--version` output on one line, its
// commit included, for meta.json's note (AD21).
func gobbleVersionNote(out []byte) string {
	var parts []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, ", ")
}

// captureSession is the session surface the capture drives.
type captureSession interface {
	provider.Session
	SetModel(ctx context.Context, model string) error
	SetThinkingLevel(ctx context.Context, level string) error
	Rename(ctx context.Context, title string) error
	Fork(ctx context.Context, opts provider.ForkOptions) (provider.ForkResult, error)
}

// captureStarter is the provider surface the capture uses.
type captureStarter interface {
	Start(ctx context.Context, opts provider.StartOptions) (provider.Session, error)
	Shutdown()
}

// captureLog records what each step did, for the PLAN, without the turns'
// text: step names, event counts and errors only.
type captureLog interface {
	Logf(format string, args ...any)
}

// closeBounded closes s with a fresh context of its own, so a run cut short
// still kills and reaps its agent (AD24).
func closeBounded(s provider.Session) error {
	ctx, cancel := context.WithTimeout(context.Background(), captureCloseLimit)
	defer cancel()
	return s.Close(ctx)
}

// readTurn reads s's events into counts until stop says the event ends the
// wait. A permission request, the limit or ctx ends it with an error.
func readTurn(ctx context.Context, s provider.Session, counts map[event.Type]int, limit time.Duration, stop func(event.Type) bool) error {
	deadline := time.After(limit)
	for {
		select {
		case ev := <-s.Events():
			counts[ev.Type]++
			if ev.Type == event.TypePermission {
				return errors.New("gobble asked a permission; the capture grants none")
			}
			if ev.Type == event.TypeError {
				return fmt.Errorf("the turn sent an error event (kind %q); no further prompt is sent", ev.ErrorKind)
			}
			if ev.Type == event.TypeNotice && slices.ContainsFunc(captureRetryNotices, func(p string) bool {
				return strings.HasPrefix(ev.Text, p)
			}) {
				return errors.New("gobble retried a model call; the capture allows no retry")
			}
			if ev.Type == event.TypeTurnComplete && ev.StopReason == captureStopReasonError {
				return errors.New("the turn ended with stop reason error; no further prompt is sent")
			}
			if stop(ev.Type) {
				return nil
			}
		case <-deadline:
			return fmt.Errorf("the turn did not finish in %s", limit)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// awaitTurn reads the rest of a turn.
func awaitTurn(ctx context.Context, s provider.Session, counts map[event.Type]int, limit time.Duration) error {
	return readTurn(ctx, s, counts, limit, func(t event.Type) bool { return t == event.TypeTurnComplete })
}

// awaitFirstChunk reads a turn until its first assistant or thought chunk,
// which shows gobble has the prompt and is running it (AD19).
func awaitFirstChunk(ctx context.Context, s provider.Session, counts map[event.Type]int, limit time.Duration) error {
	ended := false
	err := readTurn(ctx, s, counts, limit, func(t event.Type) bool {
		ended = t == event.TypeTurnComplete
		return ended || t == event.TypeAssistantChunk || t == event.TypeThoughtChunk
	})
	if err == nil && ended {
		return errors.New("the turn ended before any assistant or thought chunk")
	}
	return err
}

// promptTurn sends text and waits for its turn.
func promptTurn(ctx context.Context, s provider.Session, log captureLog, name, text string, limit time.Duration) (map[event.Type]int, error) {
	if err := s.Prompt(ctx, []provider.Content{{Type: "text", Text: text}}); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	counts := map[event.Type]int{}
	err := awaitTurn(ctx, s, counts, limit)
	log.Logf("step %s: events %v", name, counts)
	if err != nil {
		return counts, fmt.Errorf("%s: %w", name, err)
	}
	return counts, nil
}

// midTurnRenameAndFork sends a counting prompt, waits until gobble is running
// it, renames and forks, then reads the rest of the turn (AD19). It returns
// the rename's and the fork's errors, which 0179 P3 recorded as refusals.
func midTurnRenameAndFork(ctx context.Context, s captureSession, log captureLog, limit time.Duration) (renameErr, forkErr, err error) {
	if err := s.Prompt(ctx, []provider.Content{{Type: "text", Text: "Count from 1 to 40, one number per line."}}); err != nil {
		return nil, nil, fmt.Errorf("mid-turn prompt: %w", err)
	}
	counts := map[event.Type]int{}
	if err := awaitFirstChunk(ctx, s, counts, limit); err != nil {
		return nil, nil, fmt.Errorf("mid-turn prompt: %w", err)
	}
	renameErr = s.Rename(ctx, "capture gobble, mid-turn")
	_, forkErr = s.Fork(ctx, provider.ForkOptions{})
	log.Logf("step rename and fork, mid-turn: rename refused %t, fork refused %t", renameErr != nil, forkErr != nil)
	err = awaitTurn(ctx, s, counts, limit)
	log.Logf("step mid-turn prompt: events %v", counts)
	if err != nil {
		return renameErr, forkErr, fmt.Errorf("mid-turn prompt: %w", err)
	}
	return renameErr, forkErr, nil
}

// runSessionSteps is 0179 P3's capture on one session, in its order: the model
// and thinking switches, the typed commands, a tool turn, rename and fork idle
// and then mid-turn, three prose turns and /compact. It stops before any
// prompt when the model switch is refused (AD16).
func runSessionSteps(ctx context.Context, s captureSession, log captureLog, model string, limit time.Duration) error {
	if err := s.SetModel(ctx, model); err != nil {
		return fmt.Errorf("%w: %v", errCaptureModelRefused, err)
	}
	log.Logf("step set_config_option model: ok")
	if err := s.SetThinkingLevel(ctx, "low"); err != nil {
		return fmt.Errorf("set thinking level low: %w", err)
	}
	log.Logf("step set_config_option thought_level low: ok")
	for _, c := range [][2]string{{"/model", "/model " + model}, {"/thinking", "/thinking low"}} {
		if _, err := promptTurn(ctx, s, log, c[0], c[1], limit); err != nil {
			return err
		}
	}
	counts, err := promptTurn(ctx, s, log, "tool turn",
		"Use your file read tool to read notes.txt in the current directory, then reply with its first line only.", limit)
	if err != nil {
		return err
	}
	if counts[event.TypeToolCall] == 0 {
		return errors.New("tool turn: no tool_call")
	}
	if err := s.Rename(ctx, "capture gobble"); err != nil {
		return fmt.Errorf("rename, idle: %w", err)
	}
	if res, err := s.Fork(ctx, provider.ForkOptions{}); err != nil || res.AgentSessionID == "" {
		return fmt.Errorf("fork, idle: %+v, %v", res, err)
	}
	log.Logf("step rename and fork, idle: ok")
	renameErr, forkErr, err := midTurnRenameAndFork(ctx, s, log, limit)
	if err != nil {
		return err
	}
	if renameErr == nil || forkErr == nil {
		return fmt.Errorf("rename and fork mid-turn: rename err %v, fork err %v; 0179 P3 recorded both refused", renameErr, forkErr)
	}
	for i, topic := range []string{"how tides work", "the life cycle of stars", "how bridges carry load"} {
		if _, err := promptTurn(ctx, s, log, fmt.Sprintf("prose %d", i+1),
			"Write about 300 words on "+topic+". Plain prose, no headings.", limit); err != nil {
			return err
		}
	}
	counts, err = promptTurn(ctx, s, log, "/compact", "/compact", limit)
	if err != nil {
		return err
	}
	if counts[event.TypeCompaction] == 0 {
		return errors.New("/compact: no compaction event")
	}
	return nil
}

// captureRun is one capture's two phases.
type captureRun struct {
	log         captureLog
	parent      []string
	home, work  string
	model       string
	turnLimit   time.Duration
	newProvider func() captureStarter
	setEnv      func(env []string) (restore func(), err error)
	// first is phase 1's provider. Phase 2 never uses it: its auth status is
	// cached (AD18).
	first captureStarter
}

// phaseOne is the session with the key, then its load on a new agent
// process, which replays it.
func (r *captureRun) phaseOne(ctx context.Context) error {
	restore, err := r.setEnv(captureChildEnv(r.parent, r.home, filepath.Join(r.home, ".gobble"), true))
	if err != nil {
		return err
	}
	defer restore()
	p := r.newProvider()
	r.first = p
	defer p.Shutdown()
	sess, err := p.Start(ctx, provider.StartOptions{CWD: r.work})
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	s, ok := sess.(captureSession)
	if !ok {
		_ = closeBounded(sess)
		return fmt.Errorf("the gobble session lacks a capture operation: %T", sess)
	}
	if err := runSessionSteps(ctx, s, r.log, r.model, r.turnLimit); err != nil {
		_ = closeBounded(s)
		return err
	}
	agentID := s.AgentSessionID()
	if err := closeBounded(s); err != nil {
		return fmt.Errorf("close: %w", err)
	}
	r.log.Logf("step close: ok")
	loaded, err := p.Start(ctx, provider.StartOptions{CWD: r.work, AgentSessionID: agentID})
	if err != nil {
		return fmt.Errorf("session/load: %w", err)
	}
	replay := map[event.Type]int{}
	for quiet := false; !quiet; {
		select {
		case ev := <-loaded.Events():
			replay[ev.Type]++
		case <-time.After(captureReplayQuiet):
			quiet = true
		case <-ctx.Done():
			_ = closeBounded(loaded)
			return ctx.Err()
		}
	}
	r.log.Logf("step session/load: replayed events %v", replay)
	if err := closeBounded(loaded); err != nil {
		return fmt.Errorf("close after load: %w", err)
	}
	return nil
}

// phaseTwo starts with no credential, on a fresh provider and an empty
// GOBBLE_HOME under the scratch home (AD18, AD23): Start must fail after
// initialize alone.
func (r *captureRun) phaseTwo(ctx context.Context) error {
	gobbleHome := filepath.Join(r.home, captureNoCredentialHome)
	if err := os.MkdirAll(gobbleHome, 0o700); err != nil {
		return err
	}
	restore, err := r.setEnv(captureChildEnv(r.parent, r.home, gobbleHome, false))
	if err != nil {
		return err
	}
	defer restore()
	p := r.newProvider()
	defer p.Shutdown()
	s, err := p.Start(ctx, provider.StartOptions{CWD: r.work})
	if s != nil {
		_ = closeBounded(s)
	}
	if !errors.Is(err, acpagent.ErrACPAuthRequired) {
		return fmt.Errorf("start with no credential = %v; want ErrACPAuthRequired", err)
	}
	r.log.Logf("step no credential: Start failed ErrACPAuthRequired")
	return nil
}

// TestCaptureGobbleRelease records the release fixture (AD13).
func TestCaptureGobbleRelease(t *testing.T) {
	dir, err := captureConfig(os.Getenv, fileExists)
	if err != nil {
		t.Fatal(err)
	}
	bin := os.Getenv(captureBinEnv)
	if bin == "" {
		bin = "gobble"
	}
	bin, err = exec.LookPath(bin)
	if err != nil {
		t.Fatalf("gobble: %v", err)
	}
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		t.Fatalf("gobble --version: %v", err)
	}
	t.Logf("gobble version: %s", gobbleVersionNote(out))

	home := t.TempDir()
	work := filepath.Join(home, "work")
	for _, d := range []string{filepath.Join(home, ".gobble"), work} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, ".gobble", "settings.yaml"), []byte(captureSettings(captureModel)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "notes.txt"), []byte("live gobble notes\nsecond line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Before HOME moves, so the capture records this host (MADR 0151 D12).
	captureHost := keepWirecapHostKey(t)
	t.Logf("capture host tag: %s", captureHost)
	parent := os.Environ()

	ctx, cancel := context.WithTimeout(context.Background(), captureDeadline)
	defer cancel()
	r := &captureRun{
		log: t, parent: parent, home: home, work: work, model: captureModel, turnLimit: captureTurnLimit,
		newProvider: func() captureStarter { return New(acpagent.Config{Bin: bin}, slog.New(slog.DiscardHandler)) },
		setEnv:      applyEnv,
	}
	frames := captureFrames(dir)
	leaked, err := withFramesScan(frames, parent, func() error {
		if err := r.phaseOne(ctx); err != nil {
			return err
		}
		return r.phaseTwo(ctx)
	})
	if len(leaked) > 0 {
		t.Errorf("the frames held the value of %v; %s was removed and must not be committed", leaked, frames)
	}
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(frames)
	if err != nil {
		t.Fatalf("the capture: %v", err)
	}
	t.Logf("frames: %d lines in %s", strings.Count(string(b), "\n"), frames)
	if err := captureHostMismatch(filepath.Join(dir, "gobble"), captureHost); err != nil {
		t.Errorf("capture host: %v", err)
	}
}

// TestCaptureRefusesWithoutKeyOrDir is AR20 (AD15): with the key unset, or no
// frames directory, the capture starts nothing and names what is missing.
func TestCaptureRefusesWithoutKeyOrDir(t *testing.T) {
	none := func(string) bool { return false }
	for _, tc := range []struct {
		name    string
		env     map[string]string
		missing []string
	}{
		{"neither", map[string]string{}, []string{captureKeyEnv, wirecap.EnvDir}},
		{"no key", map[string]string{wirecap.EnvDir: "/frames"}, []string{captureKeyEnv}},
		{"no dir", map[string]string{captureKeyEnv: "planted-value"}, []string{wirecap.EnvDir}},
		{"blank dir", map[string]string{captureKeyEnv: "planted-value", wirecap.EnvDir: "  "}, []string{wirecap.EnvDir}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := captureConfig(func(k string) string { return tc.env[k] }, none)
			if err == nil {
				t.Fatalf("captureConfig = %q, nil; want a refusal naming %v", dir, tc.missing)
			}
			for _, m := range tc.missing {
				if !strings.Contains(err.Error(), m) {
					t.Errorf("refusal %q does not name %s", err, m)
				}
			}
			if strings.Contains(err.Error(), "planted-value") {
				t.Errorf("refusal %q prints the key's value", err)
			}
		})
	}
	both := map[string]string{captureKeyEnv: "planted-value", wirecap.EnvDir: "/frames"}
	if dir, err := captureConfig(func(k string) string { return both[k] }, none); err != nil || dir != "/frames" {
		t.Errorf("captureConfig with both = %q, %v; want /frames, nil", dir, err)
	}
}

// TestCaptureRefusesAnExistingCapture is AR26 (AD20): wirecap appends, so a
// directory that already holds frames.jsonl is refused, naming the file.
func TestCaptureRefusesAnExistingCapture(t *testing.T) {
	env := map[string]string{captureKeyEnv: "planted-value", wirecap.EnvDir: "/frames"}
	var asked []string
	dir, err := captureConfig(func(k string) string { return env[k] }, func(p string) bool {
		asked = append(asked, p)
		return p == captureFrames("/frames")
	})
	if err == nil {
		t.Fatalf("captureConfig over an earlier capture = %q, nil; want a refusal", dir)
	}
	if !strings.Contains(err.Error(), captureFrames("/frames")) {
		t.Errorf("refusal %q does not name %s", err, captureFrames("/frames"))
	}
	if !slices.Contains(asked, captureFrames("/frames")) {
		t.Errorf("captureConfig checked %v, not %s", asked, captureFrames("/frames"))
	}
}

// TestCaptureChildEnvironmentIsAllowlisted is AR23 (AD17): from a parent that
// holds other providers' keys and gobble's directory overrides, each phase's
// environment keeps only the allowlist, and phase 2 no key at all.
func TestCaptureChildEnvironmentIsAllowlisted(t *testing.T) {
	parent := []string{
		"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "HOME=/parent/home", "USER=someone", "TERM=xterm",
		captureKeyEnv + "=planted-capture-key-value",
		"KILO_API_KEY=decoy-kilo-value", "OPENAI_API_KEY=decoy-openai-value", "OPENCODE_API_KEY=decoy-opencode-value",
		"GEMINI_API_KEY=decoy-gemini-value", "XAI_API_KEY=decoy-xai-value", "TOGETHER_API_KEY=decoy-together-value",
		"HF_TOKEN=decoy-hf-value",
		"GOBBLE_CONFIG_DIR=/decoy/config", "GOBBLE_DATA_DIR=/decoy/data", "GOBBLE_STATE_DIR=/decoy/state",
		"GOBBLE_CACHE_DIR=/decoy/cache",
		wirecap.EnvDir + "=/frames", wirecap.EnvHostKey + "=/keys/host",
	}
	names := func(env []string) []string {
		var out []string
		for _, kv := range env {
			n, _, _ := strings.Cut(kv, "=")
			out = append(out, n)
		}
		slices.Sort(out)
		return out
	}
	for _, tc := range []struct {
		withKey bool
		want    []string
	}{
		{true, []string{"GOBBLE_HOME", "HOME", "LANG", wirecap.EnvDir, wirecap.EnvHostKey, captureKeyEnv, "PATH"}},
		{false, []string{"GOBBLE_HOME", "HOME", "LANG", wirecap.EnvDir, wirecap.EnvHostKey, "PATH"}},
	} {
		env := captureChildEnv(parent, "/scratch/home", "/scratch/home/.gobble", tc.withKey)
		want := slices.Clone(tc.want)
		slices.Sort(want)
		if got := names(env); !slices.Equal(got, want) {
			t.Errorf("withKey %t: the environment holds %v; want exactly %v", tc.withKey, got, want)
		}
		if !slices.Contains(env, "HOME=/scratch/home") || !slices.Contains(env, "GOBBLE_HOME=/scratch/home/.gobble") {
			t.Errorf("withKey %t: HOME and GOBBLE_HOME are not the scratch ones: %v", tc.withKey, names(env))
		}
		if strings.Contains(strings.Join(env, "\n"), "decoy") {
			t.Errorf("withKey %t: a decoy value passed", tc.withKey)
		}
	}
}

// fakeStarter is a provider that hands out a scripted session or error, and
// records what it saw.
type fakeStarter struct {
	session    provider.Session
	err        error
	starts     int
	shutdowns  int
	gobbleHome string
}

func (f *fakeStarter) Start(context.Context, provider.StartOptions) (provider.Session, error) {
	f.starts++
	return f.session, f.err
}

func (f *fakeStarter) Shutdown() { f.shutdowns++ }

// fakeEnv stands in for the process environment, so the offline tests never
// change the real one.
type fakeEnv struct{ current []string }

func (e *fakeEnv) set(env []string) (func(), error) {
	e.current = env
	return func() { e.current = nil }, nil
}

func (e *fakeEnv) get(name string) (string, bool) {
	for _, kv := range e.current {
		if n, v, _ := strings.Cut(kv, "="); n == name {
			return v, true
		}
	}
	return "", false
}

// TestCaptureNoCredentialPhaseUsesAFreshProvider is AR24 and AR29 (AD18,
// AD23): phase 2 builds its own provider, never phase 1's, with a GOBBLE_HOME
// under the scratch home.
func TestCaptureNoCredentialPhaseUsesAFreshProvider(t *testing.T) {
	home := t.TempDir()
	env := &fakeEnv{}
	first := &fakeStarter{err: errors.New("phase 1's provider was used")}
	var built []*fakeStarter
	r := &captureRun{
		log: t, parent: []string{"PATH=/usr/bin", captureKeyEnv + "=planted-capture-key-value"}, home: home,
		work: filepath.Join(home, "work"), setEnv: env.set, first: first,
		newProvider: func() captureStarter {
			f := &fakeStarter{err: fmt.Errorf("no credential: %w", acpagent.ErrACPAuthRequired)}
			f.gobbleHome, _ = env.get("GOBBLE_HOME")
			built = append(built, f)
			return f
		},
	}
	if err := r.phaseTwo(context.Background()); err != nil {
		t.Fatalf("phaseTwo: %v", err)
	}
	if first.starts != 0 {
		t.Errorf("phase 2 started phase 1's provider %d time(s); want a fresh one", first.starts)
	}
	if len(built) != 1 || built[0].starts != 1 || built[0].shutdowns != 1 {
		t.Fatalf("phase 2 built %d provider(s); want one, started and shut down once", len(built))
	}
	// That phase 2's environment holds no key is AR23's, in
	// TestCaptureChildEnvironmentIsAllowlisted.
	if want := filepath.Join(home, captureNoCredentialHome); built[0].gobbleHome != want {
		t.Errorf("phase 2's GOBBLE_HOME = %q; want %q, under the scratch home", built[0].gobbleHome, want)
	}
}

// fakeTurnSession is a capture session whose events a test scripts. It
// records how many events were still unread when Rename and Fork ran.
type fakeTurnSession struct {
	events            chan event.Event
	turn              []event.Event
	modelErr          error
	prompts           int
	unreadAtRename    int
	unreadAtFork      int
	closes            int
	closedWithLiveCtx bool
}

func newFakeTurnSession(turn ...event.Type) *fakeTurnSession {
	evs := make([]event.Event, 0, len(turn))
	for _, t := range turn {
		evs = append(evs, event.Event{Type: t})
	}
	return newFakeTurnSessionOf(evs...)
}

// newFakeTurnSessionOf is a fake whose every prompt produces turn.
func newFakeTurnSessionOf(turn ...event.Event) *fakeTurnSession {
	return &fakeTurnSession{events: make(chan event.Event, 64), turn: turn}
}

func (f *fakeTurnSession) ID() string                          { return "fake" }
func (f *fakeTurnSession) ProviderID() provider.ID             { return "gobble" }
func (f *fakeTurnSession) AgentSessionID() string              { return "fake-agent" }
func (f *fakeTurnSession) Cancel(context.Context) error        { return nil }
func (f *fakeTurnSession) Events() <-chan event.Event          { return f.events }
func (f *fakeTurnSession) Capabilities() provider.Capabilities { return nil }

func (f *fakeTurnSession) Close(ctx context.Context) error {
	f.closes++
	f.closedWithLiveCtx = ctx.Err() == nil
	return nil
}

func (f *fakeTurnSession) SetModel(ctx context.Context, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return f.modelErr
}

func (f *fakeTurnSession) SetThinkingLevel(context.Context, string) error { return nil }

func (f *fakeTurnSession) Rename(context.Context, string) error {
	f.unreadAtRename = len(f.events)
	return errors.New(captureRefusal)
}

func (f *fakeTurnSession) Fork(context.Context, provider.ForkOptions) (provider.ForkResult, error) {
	f.unreadAtFork = len(f.events)
	return provider.ForkResult{}, errors.New(captureRefusal)
}

func (f *fakeTurnSession) Prompt(context.Context, []provider.Content) error {
	f.prompts++
	for _, ev := range f.turn {
		f.events <- ev
	}
	return nil
}

// TestCaptureMidTurnWaitsForTheFirstChunk is AR25 (AD19): rename and fork run
// only once the turn has produced a chunk, and the turn's events before and
// after them are all read.
func TestCaptureMidTurnWaitsForTheFirstChunk(t *testing.T) {
	s := newFakeTurnSession(event.TypeThoughtChunk, event.TypeAssistantChunk, event.TypeTurnComplete)
	renameErr, forkErr, err := midTurnRenameAndFork(context.Background(), s, t, time.Second)
	if err != nil {
		t.Fatalf("midTurnRenameAndFork: %v", err)
	}
	if s.unreadAtRename != 2 || s.unreadAtFork != 2 {
		t.Errorf("rename ran with %d and fork with %d of the turn's 3 events unread; want 2 each, after the first chunk",
			s.unreadAtRename, s.unreadAtFork)
	}
	if renameErr == nil || forkErr == nil {
		t.Errorf("the refusals were lost: rename %v, fork %v", renameErr, forkErr)
	}
	if len(s.events) != 0 {
		t.Errorf("%d event(s) of the turn left unread", len(s.events))
	}

	ended := newFakeTurnSession(event.TypeTurnComplete)
	if _, _, err := midTurnRenameAndFork(context.Background(), ended, t, time.Second); err == nil {
		t.Error("a turn with no chunk went on to rename and fork; want an error")
	}
}

// TestCaptureGobbleVersionNote is AR27 (AD21): the note keeps every line of
// gobble's --version output, its commit among them.
func TestCaptureGobbleVersionNote(t *testing.T) {
	got := gobbleVersionNote([]byte("gobble 0.12.0\ncommit: c447458422da2549abd885407c0e02b732d96dae\n\n"))
	if want := "gobble 0.12.0, commit: c447458422da2549abd885407c0e02b732d96dae"; got != want {
		t.Errorf("gobbleVersionNote = %q; want %q", got, want)
	}
}

// TestCaptureFindsCredentialValuesInFrames is AR28 (AD22): a credential value
// in the frames, as written or JSON-encoded, is named by its variable; other
// values, short ones and variables that are not credentials are not.
func TestCaptureFindsCredentialValuesInFrames(t *testing.T) {
	parent := []string{
		captureKeyEnv + "=planted-secret-value-1", "XAI_API_KEY=other-secret-value-2", `HF_TOKEN=pla"nted/3value`,
		"SHORT_TOKEN=abc", "PATH=/usr/bin",
	}
	frames := []byte(`{"a":"planted-secret-value-1","b":"/usr/bin","c":"abc","d":"pla\"nted/3value"}`)
	want := []string{"HF_TOKEN", captureKeyEnv}
	slices.Sort(want) // framesHoldCredentials sorts its names
	if got := framesHoldCredentials(frames, parent); !slices.Equal(got, want) {
		t.Errorf("framesHoldCredentials = %v; want %v", got, want)
	}
	if got := framesHoldCredentials([]byte(`{"clean":true}`), parent); len(got) != 0 {
		t.Errorf("clean frames named %v", got)
	}
}

// TestCaptureClosesWithAFreshContextWhenCut is AR30 (AD24): a run cut short
// mid-step closes its session with a context of its own, so the agent is
// killed and reaped, and shuts its provider down.
func TestCaptureClosesWithAFreshContextWhenCut(t *testing.T) {
	s := newFakeTurnSession()
	p := &fakeStarter{session: s}
	env := &fakeEnv{}
	r := &captureRun{
		log: t, home: t.TempDir(), model: captureModel, turnLimit: time.Second, setEnv: env.set,
		newProvider: func() captureStarter { return p },
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.phaseOne(ctx); err == nil {
		t.Fatal("phaseOne on a cut-off context = nil; want an error")
	}
	if s.prompts != 0 {
		t.Errorf("%d prompt(s) sent on a cut-off context", s.prompts)
	}
	if s.closes != 1 || !s.closedWithLiveCtx {
		t.Errorf("the session was closed %d time(s), with a live context %t; want once, with a fresh context",
			s.closes, s.closedWithLiveCtx)
	}
	if p.shutdowns != 1 {
		t.Errorf("the provider was shut down %d time(s); want once", p.shutdowns)
	}
}

// TestCaptureStopsWhenTheModelSwitchIsRefused is AR21 (AD16): a refused model
// switch ends the capture before any prompt, so gobble's default model never
// answers.
func TestCaptureStopsWhenTheModelSwitchIsRefused(t *testing.T) {
	s := newFakeTurnSession(event.TypeTurnComplete)
	s.modelErr = errors.New(`acp session/set_config_option: -32602 unknown model`)
	err := runSessionSteps(context.Background(), s, t, captureModel, time.Second)
	if !errors.Is(err, errCaptureModelRefused) {
		t.Errorf("runSessionSteps = %v; want errCaptureModelRefused", err)
	}
	if s.prompts != 0 {
		t.Errorf("%d prompt(s) sent after the refused switch; want none", s.prompts)
	}
}

// TestCaptureScansTheFramesOnEveryExit is AR31 (AD25): however the run ends,
// the frames are scanned, and a file holding a credential value is removed.
func TestCaptureScansTheFramesOnEveryExit(t *testing.T) {
	parent := []string{captureKeyEnv + "=planted-secret-value-1", "PATH=/usr/bin"}
	frames := captureFrames(t.TempDir())
	if err := os.MkdirAll(filepath.Dir(frames), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(body string) {
		if err := os.WriteFile(frames, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	failed := errors.New("phase 1 failed mid-run")
	leaked, err := withFramesScan(frames, parent, func() error {
		write(`{"leak":"planted-secret-value-1"}` + "\n")
		return failed
	})
	if !errors.Is(err, failed) {
		t.Errorf("withFramesScan = %v; want the run's own error", err)
	}
	if !slices.Equal(leaked, []string{captureKeyEnv}) {
		t.Errorf("a failed run's frames named %v; want [%s]", leaked, captureKeyEnv)
	}
	if fileExists(frames) {
		t.Errorf("%s still exists after a hit; want it removed", frames)
	}
	leaked, err = withFramesScan(frames, parent, func() error {
		write(`{"clean":true}` + "\n")
		return nil
	})
	if err != nil || len(leaked) != 0 || !fileExists(frames) {
		t.Errorf("clean frames: leaked %v, err %v, kept %t; want none, nil, kept", leaked, err, fileExists(frames))
	}
}

// TestCaptureSettingsTurnRetriesOff is AR32 (AD26): the scratch gobble's
// settings turn every retry off.
func TestCaptureSettingsTurnRetriesOff(t *testing.T) {
	s := captureSettings(captureModel)
	for _, want := range []string{
		"defaultProvider: claude\n", "defaultModel: claude-haiku-5-5\n", "  keepRecentTokens: 1000\n",
		"retry:\n  enabled: false\n  maxRetries: 0\n  retryAfterCut: false\n  offlineWaitMs: 0\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("settings.yaml lacks %q:\n%s", want, s)
		}
	}
}

// TestCaptureStopsOnARetryNotice is AR32 (AD26): a retry notice in a turn
// stops the run.
func TestCaptureStopsOnARetryNotice(t *testing.T) {
	for _, text := range []string{
		"gobble is retrying (attempt 2 of 4) in 2s: rate_limited.", "gobble stopped retrying: quota",
	} {
		s := newFakeTurnSessionOf(event.Event{Type: event.TypeNotice, Text: text}, event.Event{Type: event.TypeTurnComplete})
		if _, err := promptTurn(context.Background(), s, t, "turn", "hello", time.Second); err == nil {
			t.Errorf("a turn with the notice %q passed; want the run stopped", text)
		}
	}
	plain := newFakeTurnSessionOf(event.Event{Type: event.TypeNotice, Text: "Context compacted (manual), from 900 tokens."},
		event.Event{Type: event.TypeTurnComplete})
	if _, err := promptTurn(context.Background(), plain, t, "turn", "hello", time.Second); err != nil {
		t.Errorf("a turn with another notice failed: %v", err)
	}
}

// TestCaptureStopsOnAnErroredTurn is AR33 (AD27): a turn that ends with stop
// reason error, or sends an error event, ends the run before another prompt.
func TestCaptureStopsOnAnErroredTurn(t *testing.T) {
	for name, turn := range map[string][]event.Event{
		"stop reason error": {{Type: event.TypeTurnComplete, StopReason: captureStopReasonError}, {Type: event.TypeError}},
		"error event":       {{Type: event.TypeError, ErrorKind: "quota"}, {Type: event.TypeTurnComplete}},
	} {
		s := newFakeTurnSessionOf(turn...)
		err := runSessionSteps(context.Background(), s, t, captureModel, time.Second)
		if err == nil {
			t.Errorf("%s: runSessionSteps = nil; want the run stopped", name)
		}
		if s.prompts != 1 {
			t.Errorf("%s: %d prompt(s) sent; want the failed one only", name, s.prompts)
		}
	}
}

// TestCaptureHandlesProxyVariables is AR34 (AD28): a proxy the parent sets
// reaches the child, none appears when the parent sets none, and the frames
// scan includes the proxies' values.
func TestCaptureHandlesProxyVariables(t *testing.T) {
	parent := []string{"PATH=/usr/bin", "HTTPS_PROXY=http://proxyuser:planted-proxy-pw@proxy.example:3128",
		"all_proxy=socks5://proxy.example:1080"}
	for _, withKey := range []bool{true, false} {
		env := captureChildEnv(parent, "/scratch/home", "/scratch/home/.gobble", withKey)
		for _, want := range parent[1:] {
			if !slices.Contains(env, want) {
				n, _, _ := strings.Cut(want, "=")
				t.Errorf("withKey %t: the child lacks %s, which the parent sets", withKey, n)
			}
		}
	}
	for _, kv := range captureChildEnv([]string{"PATH=/usr/bin"}, "/scratch/home", "/scratch/home/.gobble", true) {
		if n, _, _ := strings.Cut(kv, "="); slices.Contains(captureProxyNames, strings.ToUpper(n)) {
			t.Errorf("the child holds %s, which the parent does not set", n)
		}
	}
	frames := []byte(`{"u":"http://proxyuser:planted-proxy-pw@proxy.example:3128"}`)
	if got := framesHoldCredentials(frames, parent); !slices.Equal(got, []string{"HTTPS_PROXY"}) {
		t.Errorf("framesHoldCredentials = %v; want [HTTPS_PROXY]", got)
	}
}

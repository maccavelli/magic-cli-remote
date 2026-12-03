//go:build capture_opencode

package opencode_test

// The release capture (0255-MADR-re-pin-opencode-to-2.4.4.md, AD1 to AD4): it
// records what an opencode release sends, as the fixture
// testdata/wire/<version>/frames.jsonl that the pin cites, by running Magic's
// own provider (acpagent with the opencode Spec) with wirecap on. It sends
// five free-model turns, so it is behind the capture_opencode tag and runs
// only on the owner's word:
//
//	MCREMOTE_WIRE_CAPTURE_DIR=<an empty directory for the frames>
//	MCREMOTE_CAPTURE_OPENCODE_BIN=<path>          optional; opencode on PATH by default
//	MCREMOTE_LIVE_OPENCODE_MODEL=<a free model>   optional; the free model G1 ran by default
//	MCREMOTE_LIVE_OPENCODE_CREDENTIAL=<a name>    optional; the one credential variable kept, by name
//
//	make capture-opencode
//
// It records the release KnownGoodVersion names, and refuses any other. The
// fixture is $MCREMOTE_WIRE_CAPTURE_DIR/opencode/frames.scrubbed.jsonl: the
// fixed home written /home/user by wirecap, the account name <user> by the
// scrub, and checked for local traces. frames.jsonl beside it is wirecap's raw
// output, still holding the account name: never commit it. meta.json and the
// review of every frame are the PLAN's steps.
// The offline half is capture_opencode_offline_test.go.

import (
	"context"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent"
	"github.com/maccavelli/magic-cli-remote/internal/provider/opencode"
	"github.com/maccavelli/magic-cli-remote/internal/wirecap"
)

const (
	// captureBinEnv optionally names the opencode binary to capture (AD1).
	captureBinEnv = "MCREMOTE_CAPTURE_OPENCODE_BIN"
	// captureTurnLimit bounds one turn.
	captureTurnLimit = 5 * time.Minute
	// captureDeadline bounds the whole run.
	captureDeadline = 25 * time.Minute
	// captureCloseLimit bounds a close.
	captureCloseLimit = 30 * time.Second
)

// captureScript is AD2's five turns: G1's four, then the image turn.
var captureScript = []struct{ name, text string }{
	{"text and thinking", "Think it through, then answer in one short sentence: why is the sky blue?"},
	{"shell", "Run the shell command `ls -la` in the current directory with your bash tool, then reply with the number of entries it listed."},
	{"question", "Use your question tool to ask me whether I prefer red or blue, as a choice between those two options, then reply with my answer."},
	{"subagent", "Use your task tool to start a subagent that reads the first line of README.md and reports it, then reply with what it found."},
	{"image", "Use your read tool to read the image file pixel.png in the current directory, then reply with its width and height in pixels."},
}

// captureAnswers answers a form with each field's default, else its first
// option, else "red".
func captureAnswers(ev event.Event) provider.QuestionAnswers {
	answers := provider.QuestionAnswers{}
	for _, q := range ev.Questions {
		switch {
		case len(q.Default) > 0:
			answers[q.ID] = q.Default
		case len(q.Options) > 0:
			answers[q.ID] = []string{q.Options[0].OptionID}
		default:
			answers[q.ID] = []string{"red"}
		}
	}
	return answers
}

// captureTurn sends text and reads its events to turn_complete, answering a
// form and refusing anything that would make the recording unusable.
func captureTurn(ctx context.Context, t *testing.T, s provider.Session, name, text string) {
	t.Helper()
	if err := s.Prompt(ctx, []provider.Content{{Type: "text", Text: text}}); err != nil {
		t.Fatalf("[P6] %s: prompt: %v", name, err)
	}
	counts := map[event.Type]int{}
	deadline := time.After(captureTurnLimit)
	for {
		select {
		case ev, ok := <-s.Events():
			if !ok {
				t.Fatalf("[P6] %s: the session ended mid-turn", name)
			}
			counts[ev.Type]++
			switch ev.Type {
			case event.TypeQuestion:
				qs, ok := s.(provider.QuestionSession)
				if !ok {
					t.Fatalf("[P6] %s: %T cannot answer a form", name, s)
				}
				if err := qs.RespondQuestion(ctx, ev.QuestionID, captureAnswers(ev), false); err != nil {
					t.Fatalf("[P6] %s: answer: %v", name, err)
				}
			case event.TypeError:
				t.Fatalf("[P6] %s: the turn sent an error event (kind %q): %s", name, ev.ErrorKind, ev.Text)
			case event.TypeTurnComplete:
				if err := captureTurnEnded(ev); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				t.Logf("turn %s: events %v", name, counts)
				return
			}
		case <-deadline:
			t.Fatalf("[P6] %s: the turn did not finish in %s", name, captureTurnLimit)
		case <-ctx.Done():
			t.Fatalf("[P6] %s: %v", name, ctx.Err())
		}
	}
}

// captureProject makes the isolated project, with the README the subagent
// reads and the image the read tool reads, and the isolated home's opencode
// config. It is not a git repository: nothing in the script needs one (0255
// PLAN Deviation 1).
func captureProject(t *testing.T, home, project string) {
	t.Helper()
	png, err := os.ReadFile(filepath.Join("testdata", "capture", "pixel.png"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string][]byte{
		filepath.Join(project, "README.md"): []byte("# capture project\n\nA scratch project for the opencode release capture.\n"),
		filepath.Join(project, "pixel.png"): png,
		filepath.Join(cfg, "opencode.json"): []byte(captureOpencodeConfig),
	} {
		if err := os.WriteFile(path, body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCaptureOpencodeRelease(t *testing.T) {
	dir, err := captureDir(os.Getenv, os.ReadDir)
	if err != nil {
		t.Fatal(err)
	}
	bin := strings.TrimSpace(os.Getenv(captureBinEnv))
	if bin == "" {
		bin = "opencode"
	}
	model := captureModel(os.Getenv)
	// The host key and the account name are read before the home moves.
	hostKey := strings.TrimSpace(os.Getenv(wirecap.EnvHostKey))
	if hostKey == "" {
		if cfg, err := os.UserConfigDir(); err == nil {
			if p := filepath.Join(cfg, "mcremote", "wirecap-host-key"); fileExistsAt(p) {
				hostKey = p
			}
		}
	}
	account := ""
	if u, err := user.Current(); err == nil {
		account = u.Username
	}
	// The home is one fixed, non-identifying path (0255 PLAN Deviation 4), so
	// a path an engine or model echoes, whole or in pieces, names nothing about
	// this host. It must not exist: two runs never share it.
	home := captureHome
	if err := captureMakeHome(home); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	project := filepath.Join(home, "project")
	for _, d := range []string{filepath.Join(home, "tmp"), project} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	env := captureEnv(os.Environ(), home, hostKey)
	// The engine's own temporary files go under the fixed home too, not the
	// host's per-user temporary directory.
	env = append(slices.DeleteFunc(env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return strings.EqualFold(name, "TMPDIR") || strings.EqualFold(name, "TEMP") || strings.EqualFold(name, "TMP")
	}), "TMPDIR="+filepath.Join(home, "tmp"))
	restore, err := captureApplyEnv(env)
	if err != nil {
		t.Fatalf("[P3] %v", err)
	}
	t.Cleanup(restore)

	ver := exec.Command(bin, "--version")
	ver.Env, ver.Dir = env, project
	out, err := ver.Output()
	if err != nil {
		t.Fatalf("[P2] %s --version: %v", bin, err)
	}
	if err := captureVersionOK(string(out), opencode.KnownGoodVersion); err != nil {
		t.Fatal(err)
	}
	captureProject(t, home, project)

	ctx, cancel := context.WithTimeout(context.Background(), captureDeadline)
	defer cancel()
	p := opencode.NewACP(acpagent.Config{Bin: bin, DefaultCWD: project, AlwaysApprove: true})
	t.Cleanup(p.Shutdown)
	s, err := p.Start(ctx, provider.StartOptions{CWD: project, Model: model})
	if err != nil {
		t.Fatalf("start on %s: %v", model, err)
	}
	// Closed on every path, so a run cut short still ends the engine; a second
	// Close after the one below is a no-op.
	t.Cleanup(func() { _ = captureCloseBounded(s) })
	if cm, ok := s.(interface{ CurrentModel() string }); !ok || cm.CurrentModel() != model {
		t.Fatalf("[P5] the session did not take %s", model)
	}
	for _, step := range captureScript {
		captureTurn(ctx, t, s, step.name, step.text)
	}
	if err := captureCloseBounded(s); err != nil {
		t.Logf("close: %v", err)
	}
	p.Shutdown()

	// The scrubbed frames go to a file of their own: wirecap may still hold
	// frames.jsonl open, and truncating it under the tap would lose frames.
	b, err := os.ReadFile(captureFrames(dir))
	if err != nil {
		t.Fatalf("[P7] %v", err)
	}
	if account != "" {
		var n int
		if b, n, err = captureScrub(b, account); err != nil {
			t.Fatal(err)
		}
		t.Logf("scrub: the account name replaced %d time(s) with <user>", n)
	}
	for what, n := range captureTraces(b) {
		t.Errorf("%s the frames hold %s %d time(s); the recording is not kept", captureTraceRow(what), what, n)
	}
	if t.Failed() {
		t.FailNow()
	}
	frames := filepath.Join(dir, "opencode", "frames.scrubbed.jsonl")
	if err := os.WriteFile(frames, b, 0o644); err != nil {
		t.Fatal(err)
	}
	recorded, err := readRecording(frames)
	if err != nil {
		t.Fatalf("[P7] %v", err)
	}
	if err := recordingCovers(recorded); err != nil {
		t.Fatal(err)
	}
	t.Logf("captured %d frames of opencode %s on %s; the fixture is %s", len(recorded), opencode.KnownGoodVersion, model, frames)
}

// captureCloseBounded closes s within captureCloseLimit.
func captureCloseBounded(s provider.Session) error {
	ctx, cancel := context.WithTimeout(context.Background(), captureCloseLimit)
	defer cancel()
	return s.Close(ctx)
}

// fileExistsAt reports whether path names an existing file.
func fileExistsAt(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// captureFrames is where wirecap writes opencode's frames under dir.
func captureFrames(dir string) string { return filepath.Join(dir, "opencode", "frames.jsonl") }

// captureApplyEnv makes env the whole process environment, which the engine
// inherits, and returns what puts the previous one back.
func captureApplyEnv(env []string) (restore func(), err error) {
	saved := os.Environ()
	set := func(kvs []string) error {
		os.Clearenv()
		for _, kv := range kvs {
			name, value, _ := strings.Cut(kv, "=")
			if name == "" {
				continue // Windows' per-drive "=C:" variables cannot be set
			}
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

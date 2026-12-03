package opencode_test

// The offline half of the release capture in capture_opencode_test.go
// (0255-MADR-re-pin-opencode-to-2.4.4.md, AD1 to AD4): what the capture checks
// before it starts opencode, the environment it gives the engine, the scrub,
// and the check that a recording covers the capture's script. Nothing here
// starts opencode or needs the network.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/wirecap"
)

const (
	// captureModelEnv names another free model; unset is captureFreeModel.
	captureModelEnv = "MCREMOTE_LIVE_OPENCODE_MODEL"
	// captureCredentialEnv names the one credential variable the engine may
	// keep; unset keeps none (AD1).
	captureCredentialEnv = "MCREMOTE_LIVE_OPENCODE_CREDENTIAL"
	// captureFreeModel is the free model G1 ran on, and the capture's default.
	captureFreeModel = "opencode/deepseek-v4.1-flash-free"
	// captureEndTurn is the only stop reason a capture turn may end with (P6).
	captureEndTurn = "end_turn"
	// captureTurns is the script's length: G1's four turns and the image turn
	// (AD2).
	captureTurns = 5
	// captureMinUserLen is the shortest account name the scrub replaces: a
	// shorter one would be replaced inside ordinary words.
	captureMinUserLen = 4
)

// captureSystemEnv names the variables the engine keeps from the parent, when
// set: what a process needs to find programs, write temporary files, speak the
// locale and reach the network. Nothing else passes but what captureEnv adds.
// Names compare case-insensitively, as Windows spells them Path or SystemRoot.
var captureSystemEnv = []string{
	"PATH", "TMPDIR", "TEMP", "TMP", "LANG", "LC_ALL", "LC_CTYPE", "TZ", "SSL_CERT_FILE", "SSL_CERT_DIR",
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "SYSTEMROOT", "COMSPEC", "PATHEXT",
}

// captureDir is the frames directory (P4): named by wirecap.EnvDir, existing
// and empty, since wirecap appends to whatever frames it finds.
func captureDir(getenv func(string) string, readDir func(string) ([]os.DirEntry, error)) (string, error) {
	dir := strings.TrimSpace(getenv(wirecap.EnvDir))
	if dir == "" {
		return "", fmt.Errorf("[P4] the capture needs %s, an empty directory for the frames; nothing was started", wirecap.EnvDir)
	}
	entries, err := readDir(dir)
	if err != nil {
		return "", fmt.Errorf("[P4] %s: %w; nothing was started", wirecap.EnvDir, err)
	}
	if len(entries) > 0 {
		return "", fmt.Errorf("[P4] %s is not empty, and wirecap appends to an earlier capture; start from an empty directory", wirecap.EnvDir)
	}
	return dir, nil
}

// captureVersionOK checks `opencode --version`'s output names want (P2).
func captureVersionOK(out, want string) error {
	got := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(out), "opencode "), "v")
	if got != want {
		return fmt.Errorf("[P2] opencode --version = %q; the capture records %s only", strings.TrimSpace(out), want)
	}
	return nil
}

// captureModel is the model the capture runs on: captureModelEnv, else the
// free one.
func captureModel(getenv func(string) string) string {
	if m := strings.TrimSpace(getenv(captureModelEnv)); m != "" {
		return m
	}
	return captureFreeModel
}

// captureEnv is the engine's whole environment (P3): the system variables the
// parent sets, the isolated home's variables, the capture's own wirecap
// variables, and the one credential variable captureCredentialEnv names, when
// the parent sets it. No other variable passes, credential-shaped or not.
func captureEnv(parent []string, home, hostKey string) []string {
	keep := map[string]bool{strings.ToUpper(wirecap.EnvDir): true}
	for _, name := range captureSystemEnv {
		keep[name] = true
	}
	for _, kv := range parent {
		if name, value, ok := strings.Cut(kv, "="); ok && strings.EqualFold(name, captureCredentialEnv) && strings.TrimSpace(value) != "" {
			keep[strings.ToUpper(strings.TrimSpace(value))] = true
		}
	}
	env := []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"OPENCODE_CONFIG_DIR=" + filepath.Join(home, ".config", "opencode"),
		"OPENCODE_DB=" + filepath.Join(home, "opencode.db"),
		"OPENCODE_DISABLE_AUTOUPDATE=1",
		"OPENCODE_DISABLE_FILEWATCHER=1",
	}
	if runtime.GOOS == "windows" {
		env = append(env, "USERPROFILE="+home, "APPDATA="+filepath.Join(home, "AppData", "Roaming"),
			"LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"))
	}
	if hostKey != "" {
		env = append(env, wirecap.EnvHostKey+"="+hostKey)
	}
	for _, kv := range parent {
		name, _, ok := strings.Cut(kv, "=")
		if ok && keep[strings.ToUpper(name)] {
			env = append(env, kv)
		}
	}
	slices.Sort(env)
	return env
}

// captureTurnEnded checks a turn_complete ends a capture turn as the script
// needs (P6): any stop reason but end_turn stops the capture.
func captureTurnEnded(ev event.Event) error {
	if ev.StopReason != captureEndTurn {
		return fmt.Errorf("[P6] the turn ended with stop reason %q, want %s; no further prompt is sent", ev.StopReason, captureEndTurn)
	}
	return nil
}

// captureOpencodeConfig is the isolated home's opencode.json (0255 PLAN
// Deviation 2): it hides the capturing host's local Ollama, which opencode
// discovers at 127.0.0.1:11434 (packages/core/src/plugin/provider/ollama.ts:48
// at v2.4.4) and lists in the model option. disabled_providers becomes a
// provider.use deny policy (packages/core/src/config/normalize.ts:464-471 at
// v2.4.4); a no-prompt probe on 2026-12-03 saw 8 Ollama options without it and
// 0 with it. The owner's own Ollama is not touched.
const captureOpencodeConfig = `{"disabled_providers":["ollama"]}` + "\n"

// captureHome is the capture's fixed, non-identifying home (0255 PLAN
// Deviation 4); macOS spells it /private/tmp/... once resolved.
const captureHome = "/tmp/mcremote-opencode-capture"

// captureMakeHome makes the capture home, and refuses one that already exists,
// so two runs never share one (0255 PLAN Deviation 4, row P22).
//
// It makes the home in one step: os.Mkdir fails on any existing entry, a
// symlink included, and does not follow one, so no other process's directory
// is ever taken for the home.
func captureMakeHome(home string) error {
	err := os.Mkdir(home, 0o700)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("[P22] %s already exists: another capture is running, or one left it behind; remove it and start again", home)
	default:
		return err
	}
}

// captureTracePatterns are what a recording must not hold (0255 PLAN
// Deviations 2 and 4): the capturing host's identifying temporary paths, which
// an engine or a model can echo in pieces wirecap's per-frame redaction cannot
// match, and a local Ollama model the config failed to hide. Keys name what was
// found. /tmp/ is checked apart, in captureOtherTmp.
var captureTracePatterns = map[string][]string{
	"a temporary path":     {"/var/folders/", `AppData\\Local\\Temp`, `AppData\Local\Temp`, "AppData/Local/Temp", "%TEMP%", "%TMP%"},
	"a local Ollama model": {`"Ollama / `, `"ollama/`},
}

// captureOtherTmp counts the /tmp/ paths in frames that are not the fixed
// capture home: a /tmp/ followed by its name, or by a prefix of its name that
// ends its JSON string (a piece of it, split across chunks), is the home;
// anything else is another temporary path.
func captureOtherTmp(frames []byte) int {
	name := strings.TrimPrefix(captureHome, "/tmp/")
	n := 0
	for rest := frames; ; {
		i := bytes.Index(rest, []byte("/tmp/"))
		if i < 0 {
			return n
		}
		rest = rest[i+len("/tmp/"):]
		end := bytes.IndexAny(rest, "\"\\ \t\n")
		tail := rest
		if end >= 0 {
			tail = rest[:end]
		}
		switch {
		case strings.HasPrefix(string(tail), name) && (len(tail) == len(name) || !capturePathByte(tail[len(name)])):
		case end >= 0 && rest[end] == '"' && strings.HasPrefix(name, string(tail)):
		default:
			n++
		}
	}
}

// capturePathByte reports whether b can continue a path name, so the home's
// name followed by it is another name.
func capturePathByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '.' || b == '_' || b == '-'
}

// captureTraces counts each kind of trace in frames, by name only.
func captureTraces(frames []byte) map[string]int {
	found := map[string]int{}
	for what, needles := range captureTracePatterns {
		for _, n := range needles {
			if c := bytes.Count(frames, []byte(n)); c > 0 {
				found[what] += c
			}
		}
	}
	if c := captureOtherTmp(frames); c > 0 {
		found["a temporary path"] += c
	}
	return found
}

// captureTraceRow is the state-table row of a trace kind.
func captureTraceRow(what string) string {
	if what == "a local Ollama model" {
		return "[P20]"
	}
	return "[P21]"
}

// captureScrub replaces the operator's account name with <user> in frames
// (AD4), once wirecap has replaced the home. It returns the count replaced and
// never the name itself.
func captureScrub(frames []byte, user string) ([]byte, int, error) {
	user = strings.TrimSpace(user)
	if len(user) < captureMinUserLen {
		return nil, 0, fmt.Errorf("[P8] the account name is shorter than %d bytes, so replacing it would mangle ordinary words; scrub by hand", captureMinUserLen)
	}
	n := bytes.Count(frames, []byte(user))
	return bytes.ReplaceAll(frames, []byte(user), []byte("<user>")), n, nil
}

// recordingFrame is one message of a recording.
type recordingFrame struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
}

// readRecording reads a recording's frames, one JSON message a line.
func readRecording(path string) ([]recordingFrame, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []recordingFrame
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		var m recordingFrame
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			return nil, fmt.Errorf("line %d: %w", len(out)+1, err)
		}
		out = append(out, m)
	}
	return out, sc.Err()
}

// recordingCovers checks a recording holds what the capture's script makes
// (AD2, P7): five prompt results ending end_turn, a thought chunk, an execute
// (shell) tool call, a form, a subagent's child updates, and a tool update
// carrying an image block. The recording is the agent's output only, so the
// form's answer is not in it.
func recordingCovers(frames []recordingFrame) error {
	var results, thoughts, shells, forms, children, images int
	for _, m := range frames {
		switch {
		case m.Method == "" && len(m.Result) > 0:
			var r struct {
				StopReason string `json:"stopReason"`
			}
			if json.Unmarshal(m.Result, &r) == nil && r.StopReason != "" {
				if r.StopReason != captureEndTurn {
					return fmt.Errorf("[P7] a prompt result ended %q", r.StopReason)
				}
				results++
			}
		case m.Method == "elicitation/create":
			forms++
		case m.Method == childUpdateMethod:
			children++
		case m.Method == "session/update":
			// content is one block on a chunk and a list on a tool update, so
			// it is decoded only once the kind is known.
			var p struct {
				Update struct {
					SessionUpdate string          `json:"sessionUpdate"`
					Kind          string          `json:"kind"`
					Content       json.RawMessage `json:"content"`
				} `json:"update"`
			}
			if json.Unmarshal(m.Params, &p) != nil {
				continue
			}
			switch p.Update.SessionUpdate {
			case "agent_thought_chunk":
				thoughts++
			case "tool_call":
				if p.Update.Kind == "execute" {
					shells++
				}
			case "tool_call_update":
				var content []struct {
					Content struct {
						Type string `json:"type"`
					} `json:"content"`
				}
				if json.Unmarshal(p.Update.Content, &content) != nil {
					continue
				}
				for _, c := range content {
					if c.Content.Type == "image" {
						images++
					}
				}
			}
		}
	}
	var missing []string
	if results != captureTurns {
		missing = append(missing, fmt.Sprintf("%d prompt results, want %d", results, captureTurns))
	}
	for _, c := range []struct {
		n    int
		what string
	}{{thoughts, "a thought chunk"}, {shells, "an execute tool_call"}, {forms, "an elicitation/create form"},
		{children, "a child_update"},
		{images, "a tool_call_update with an image block"}} {
		if c.n == 0 {
			missing = append(missing, "no "+c.what)
		}
	}
	if len(missing) > 0 {
		return errors.New("[P7] the recording lacks: " + strings.Join(missing, "; "))
	}
	return nil
}

func TestCaptureEnvironment(t *testing.T) {
	parent := []string{
		"PATH=/usr/bin", "LANG=C", "OPENAI_API_KEY=planted-openai", "GITHUB_TOKEN=planted-gh",
		"AWS_SECRET=planted-aws", "SOME_PASSWORD=planted-pw", "BASH_ENV=/tmp/rc", "HOME=/real/home",
		"EDITOR=vim", "OPENCODE_API_KEY=planted-oc", wirecap.EnvDir + "=/frames",
	}
	env := captureEnv(parent, "/iso", "/keys/host")
	got := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for _, name := range []string{"OPENAI_API_KEY", "GITHUB_TOKEN", "AWS_SECRET", "SOME_PASSWORD", "BASH_ENV",
		"EDITOR", "OPENCODE_API_KEY"} {
		if _, ok := got[name]; ok {
			t.Errorf("[P3] %s reached the engine's environment", name)
		}
	}
	for name, want := range map[string]string{"HOME": "/iso", "PATH": "/usr/bin", "LANG": "C",
		wirecap.EnvDir: "/frames", wirecap.EnvHostKey: "/keys/host", "OPENCODE_DISABLE_AUTOUPDATE": "1"} {
		if got[name] != want {
			t.Errorf("[P3] %s = %q, want %q", name, got[name], want)
		}
	}
	// The one credential the operator names passes; its value is never logged.
	env = captureEnv(append(parent, captureCredentialEnv+"=OPENCODE_API_KEY"), "/iso", "")
	if !slices.Contains(env, "OPENCODE_API_KEY=planted-oc") {
		t.Errorf("[P3] the credential %s names did not pass", captureCredentialEnv)
	}
	if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "OPENAI_API_KEY=") }) {
		t.Errorf("[P3] a credential %s does not name passed", captureCredentialEnv)
	}
}

func TestCaptureRefusesWithoutAnEmptyDir(t *testing.T) {
	full := t.TempDir()
	if err := os.WriteFile(filepath.Join(full, "frames.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	for _, c := range []struct {
		name, value string
		ok          bool
	}{
		{"unset", "", false},
		{"blank", "   ", false},
		{"missing", filepath.Join(empty, "nope"), false},
		{"not empty", full, false},
		{"empty", empty, true},
	} {
		getenv := func(name string) string {
			if name == wirecap.EnvDir {
				return c.value
			}
			return ""
		}
		dir, err := captureDir(getenv, os.ReadDir)
		if c.ok && (err != nil || dir != empty) {
			t.Errorf("[P4] %s: dir %q, err %v; want the empty directory accepted", c.name, dir, err)
		}
		if !c.ok && err == nil {
			t.Errorf("[P4] %s: accepted %q", c.name, dir)
		}
	}
}

func TestCaptureRefusesAnotherVersion(t *testing.T) {
	if err := captureVersionOK("opencode v2.4.4\n", "2.4.4"); err != nil {
		t.Errorf("[P2] the pinned release was refused: %v", err)
	}
	for _, out := range []string{"opencode v2.4.3\n", "v2.4.40", "", "opencode v2.4.4-beta"} {
		if err := captureVersionOK(out, "2.4.4"); err == nil {
			t.Errorf("[P2] %q was accepted for 2.4.4", out)
		}
	}
}

func TestCaptureStopsOnAnotherStopReason(t *testing.T) {
	if err := captureTurnEnded(event.Event{StopReason: captureEndTurn}); err != nil {
		t.Errorf("[P6] end_turn stopped the capture: %v", err)
	}
	for _, r := range []string{"", "cancelled", "max_tokens", "refusal", "error"} {
		if captureTurnEnded(event.Event{StopReason: r}) == nil {
			t.Errorf("[P6] stop reason %q did not stop the capture", r)
		}
	}
}

func TestCaptureModelDefaultsToTheFreeOne(t *testing.T) {
	none := func(string) string { return "" }
	if got := captureModel(none); got != captureFreeModel {
		t.Errorf("[P5] model %q, want %s", got, captureFreeModel)
	}
	other := func(name string) string {
		if name == captureModelEnv {
			return "opencode/other-free"
		}
		return ""
	}
	if got := captureModel(other); got != "opencode/other-free" {
		t.Errorf("[P5] model %q, want the one %s names", got, captureModelEnv)
	}
}

func TestCaptureScrubReplacesTheAccountName(t *testing.T) {
	in := []byte(`{"text":"drwxr-xr-x  3 planteduser  staff  96 README.md\nowner planteduser"}`)
	out, n, err := captureScrub(in, "planteduser")
	if err != nil || n != 2 || bytes.Contains(out, []byte("planteduser")) || !bytes.Contains(out, []byte("<user>")) {
		t.Errorf("[P8] scrub = %s, %d, %v; want both replaced", out, n, err)
	}
	if _, _, err := captureScrub(in, "mac"); err == nil {
		t.Error("[P8] a three-byte account name was scrubbed automatically")
	}
}

func TestCaptureTracesFindsLocalPaths(t *testing.T) {
	for _, clean := range []string{
		`{"text":"/home/user/project and /private/home/user/project/README.md"}`,
		`{"cwd":"/private/tmp/mcremote-opencode-capture/project"}`,
		`{"text":"the file /tmp/"}{"text":"mcremote-opencode-capture/project/README.md"}`,
		`{"text":"at /private/tmp/mcremote-op"}`,
		"{\"text\":\"the home is `/private/tmp/mcremote-opencode-capture`.\"}",
		`{"text":"in /tmp/mcremote-opencode-capture, then"}`,
	} {
		if got := captureTraces([]byte(clean)); len(got) != 0 {
			t.Errorf("[P21] a clean frame holds %v: %s", got, clean)
		}
	}
	for _, c := range []struct{ frame, what string }{
		{`{"text":"/private"}{"text":"/var/folders/xx/yy/T/project"}`, "a temporary path"},
		{`{"cwd":"/tmp/capture/project"}`, "a temporary path"},
		{`{"text":"/tmp/x"}`, "a temporary path"},
		{`{"text":"/private/tmp/mcremote-opencode-capturex/y"}`, "a temporary path"},
		{`{"text":"/private/var/folders/"}`, "a temporary path"},
		{`{"path":"C:\\Users\\u\\AppData\\Local\\Temp\\x"}`, "a temporary path"},
		{`{"text":"see %TEMP%\\x"}`, "a temporary path"},
		{`{"name":"Ollama / qwen3:8b","value":"ollama/qwen3:8b"}`, "a local Ollama model"},
	} {
		if got := captureTraces([]byte(c.frame)); got[c.what] == 0 {
			t.Errorf("%s %s missed in %s", captureTraceRow(c.what), c.what, c.frame)
		}
	}
}

func TestCaptureConfigHidesOllama(t *testing.T) {
	var cfg struct {
		DisabledProviders []string `json:"disabled_providers"`
	}
	if err := json.Unmarshal([]byte(captureOpencodeConfig), &cfg); err != nil {
		t.Fatalf("[P20] the capture's opencode.json does not parse: %v", err)
	}
	if !slices.Contains(cfg.DisabledProviders, "ollama") {
		t.Errorf("[P20] the capture's opencode.json disables %v, not ollama", cfg.DisabledProviders)
	}
}

func TestCaptureRefusesAnExistingHome(t *testing.T) {
	root := t.TempDir()
	free := filepath.Join(root, "free")
	if err := captureMakeHome(free); err != nil {
		t.Errorf("[P22] a free home was refused: %v", err)
	}
	if err := captureMakeHome(free); err == nil {
		t.Errorf("[P22] an existing home was accepted")
	}
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := captureMakeHome(link); err == nil {
		t.Errorf("[P22] a symlink was accepted as the home")
	}
}

func TestRecordingCarriesNoLocalTraces(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "wire", "2.4.4", "frames.jsonl"))
	if err != nil {
		t.Fatalf("[P21] %v", err)
	}
	for what, n := range captureTraces(b) {
		t.Errorf("%s the recording holds %s %d time(s)", captureTraceRow(what), what, n)
	}
}

func TestRecordingCoversTheScript(t *testing.T) {
	frames, err := readRecording(filepath.Join("testdata", "wire", "2.4.4", "frames.jsonl"))
	if err != nil {
		t.Fatalf("[P7] %v", err)
	}
	if err := recordingCovers(frames); err != nil {
		t.Error(err)
	}
}

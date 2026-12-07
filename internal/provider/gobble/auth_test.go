package gobble

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/gobble-cli/acpext"

	"github.com/maccavelli/magic-cli-remote/internal/config"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/testexec"
)

// Item 8: the catalog is acpext's providers, in its order, each with a key
// method, a device method for the deviceSignIn ids alone (MADR 0179 A9.2: at
// acpext v0.4.0 openai is marked Login and has none), and grok's browser
// sign-in marked unavailable.
func TestCatalogIsAcpextsProviders(t *testing.T) {
	cat, err := newAuth("gobble", nil).catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cat.Source != provider.AuthCatalogSourceStatic {
		t.Errorf("source = %q, want static", cat.Source)
	}
	var got, want []string
	for _, u := range cat.Upstreams {
		got = append(got, u.ID)
	}
	for _, p := range acpext.AuthProviders() {
		want = append(want, p.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("upstreams = %v, want acpext's %v", got, want)
	}
	for i, p := range acpext.AuthProviders() {
		var types []string
		for _, m := range cat.Upstreams[i].Methods {
			types = append(types, m.Type)
			if m.Type == provider.AuthMethodOAuthBrowser && (!m.Unavailable || m.Reason != provider.AuthReasonHostOAuth) {
				t.Errorf("%s's browser sign-in is %+v, want unavailable, host_oauth", p.ID, m)
			}
		}
		if slices.Contains(types, provider.AuthMethodOAuthDevice) != slices.Contains(deviceSignIn, p.ID) {
			t.Errorf("%s methods %v; a device method only for deviceSignIn %v", p.ID, types, deviceSignIn)
		}
		if p.ID == "openai" && slices.Contains(types, provider.AuthMethodOAuthDevice) {
			t.Errorf("openai methods %v; gobble refuses --method device for it", types)
		}
	}
}

// A9.2: the two id tables partition the providers acpext marks Login. A new
// Login provider in a later acpext is in neither and fails here, and someone
// decides which table it belongs in.
func TestDeviceTablesPartitionAcpextsLogins(t *testing.T) {
	listed := map[string]bool{}
	for _, p := range acpext.AuthProviders() {
		listed[p.ID] = true
		if !p.Login {
			continue
		}
		n := 0
		for _, table := range [][]string{deviceSignIn, noPhoneSignIn} {
			if slices.Contains(table, p.ID) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s is marked Login by acpext and is in %d of deviceSignIn %v, noPhoneSignIn %v; want exactly one",
				p.ID, n, deviceSignIn, noPhoneSignIn)
		}
	}
	for name, table := range map[string][]string{"deviceSignIn": deviceSignIn, "noPhoneSignIn": noPhoneSignIn} {
		for _, id := range table {
			if !listed[id] {
				t.Errorf("%s names %q, which acpext does not list", name, id)
			}
		}
	}
}

// Item 8, GK1: a key goes to gobble on stdin, never in argv, and a key write
// that ends with the method line, a done step and exit 0 is nil.
func TestSetCredentialPutsTheKeyOnStdin(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, keyMethodLine+"\n"+keyDoneLine+"\n", 0)
	a := newAuth(st.bin, nil)
	const key = "sk-test-not-a-real-key"
	if err := a.setCredential(context.Background(), "claude", "claude"+methodAPI, key,
		map[string]string{workspaceInput: "ws-1"}); err != nil {
		t.Fatalf("[GK1] setCredential: %v", err)
	}
	runs := st.runs(t)
	if len(runs) != 1 || runs[0] != "auth login claude --api-key - --json --workspace ws-1" {
		t.Fatalf("[GK1] argv = %q, want the login with the workspace", runs)
	}
	if strings.Contains(strings.Join(runs, "\n"), key) {
		t.Fatal("[GK1] the key is in argv")
	}
	if got := st.stdin(t); got != key+"\n" {
		t.Fatalf("[GK1] stdin = %q, want the key", got)
	}
}

// GK2 (MADR 0179 A11.3): a refused key write is gobble's failed step: the
// captured usage error (alone, exit 2), or a refusal after the method line.
func TestSetCredentialReportsGobblesError(t *testing.T) {
	for _, tc := range []struct {
		name, out string
		code      int
		want      string
	}{
		{"the captured usage error", strings.Join(captured(t, "api-key-missing.jsonl"), "\n") + "\n", 2,
			"gobble auth login claude: invalid_request: --api-key -: no key was given"},
		{"a refusal after the method line", keyMethodLine + "\n" + failedStep("claude", "auth", "the key was rejected") + "\n", 1,
			"gobble auth login claude: auth: the key was rejected"},
	} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, tc.out, tc.code)
		err := newAuth(st.bin, nil).setCredential(context.Background(), "claude", "claude"+methodAPI, "sk-test-1", nil)
		if err == nil || err.Error() != tc.want {
			t.Errorf("[GK2] %s: setCredential err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

// Item 8: a device sign-in for a provider without one is unsupported.
func TestDeviceAuthNeedsADeviceSignIn(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	_, _, err := newAuth(st.bin, nil).startDeviceAuth(context.Background(), "", "claude", "claude"+methodDevice, nil)
	if !errors.Is(err, provider.ErrAuthMethodUnsupported) {
		t.Fatalf("err = %v, want ErrAuthMethodUnsupported", err)
	}
	if runs := st.runs(t); len(runs) != 0 {
		t.Fatalf("gobble was run for a provider with no login: %q", runs)
	}
}

// A9.2: openai is marked Login by acpext v0.4.0, but gobble refuses --method
// device for it, so no child is run and the method is unsupported.
func TestDeviceAuthRefusesOpenAI(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	_, _, err := newAuth(st.bin, nil).startDeviceAuth(context.Background(), "", "openai", "openai"+methodDevice, nil)
	if !errors.Is(err, provider.ErrAuthMethodUnsupported) {
		t.Fatalf("err = %v, want ErrAuthMethodUnsupported", err)
	}
	if runs := st.runs(t); len(runs) != 0 {
		t.Fatalf("gobble was run for openai's device sign-in: %q", runs)
	}
}

// A9.3: the read of the device code is bounded. A gobble that prints nothing
// and does not exit fails the start at deviceCodeScanTimeout (shortened here to
// 100 ms), and its child is killed: startDeviceAuth waits for the child to
// end, so returning long before the stub's own 20 s sleep ran out shows the
// kill.
func TestDeviceCodeReadIsBounded(t *testing.T) {
	const sleepSeconds = 20
	dir := t.TempDir()
	bin := testexec.WriteShellStub(t, filepath.Join(dir, "gobble"), "exec sleep "+strconv.Itoa(sleepSeconds)+"\n")
	old := deviceCodeScanTimeout
	deviceCodeScanTimeout = 100 * time.Millisecond
	t.Cleanup(func() { deviceCodeScanTimeout = old })

	start := time.Now()
	_, wait, err := newAuth(bin, nil).startDeviceAuth(context.Background(), "", "grok", "grok"+methodDevice, nil)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("[GS14] a silent gobble gave a flow (wait %v)", wait != nil)
	}
	if !errors.Is(err, errNoDeviceCode) || !strings.Contains(err.Error(), "gobble printed no device code within 100ms") {
		t.Fatalf("[GS14] err = %v, want \"gobble printed no device code within 100ms\"", err)
	}
	if elapsed > sleepSeconds*time.Second/2 {
		t.Fatalf("[GS14] the start returned after %s: the silent child was waited out, not killed", elapsed)
	}
}

// A4: the status maps gobble's rows: usable is configured; only an
// auth.json api_key row's key method is Configured; an env key is ready but
// not the daemon's to remove; an error report is the state's error.
func TestStatusMapsGobblesRows(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON, "openai"))
	a := newAuth(st.bin, nil)
	state, err := a.status(context.Background())
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if state.Status != provider.AuthConfigured {
		t.Errorf("state = %q, want configured", state.Status)
	}
	for _, u := range state.Upstreams {
		want := provider.AuthMissing
		if u.ID == "openai" {
			want = provider.AuthConfigured
		}
		if u.Status != want {
			t.Errorf("%s = %q, want %q", u.ID, u.Status, want)
		}
		if got := u.Methods[0].Configured; got != (u.ID == "openai") || !u.Methods[0].ConfiguredKnown {
			t.Errorf("%s's key method Configured = %v (known %v)", u.ID, got, u.Methods[0].ConfiguredKnown)
		}
	}

	st.setStatus(t, stubStatus("env", "openai"), 0)
	a.drop()
	state, err = a.status(context.Background())
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	for _, u := range state.Upstreams {
		if u.ID == "openai" && (u.Status != provider.AuthConfigured || u.Methods[0].Configured) {
			t.Errorf("an env key: %s = %q, Configured %v; want configured and not removable", u.ID, u.Status, u.Methods[0].Configured)
		}
	}

	st.setStatus(t, `{"error":{"file":"auth.json","message":"auth.json: line 3: invalid character"}}`, 2)
	a.drop()
	state, err = a.status(context.Background())
	if state.Status != provider.AuthError || err == nil || !strings.Contains(err.Error(), "auth.json: line 3") {
		t.Fatalf("an error report: state %q, err %v; want error with gobble's message", state.Status, err)
	}
}

// A9.4: a row gobble gives a reason is not ready, whatever usable says. gobble
// v0.5.0 sets "oauth_unused" on an oauth entry of a provider with no login and
// leaves usable true; after gobble-cli's 0052-MADR D8 a reason means "not
// usable". Such a row is missing, none of its methods is Configured, and its
// id is not in the handshake's preference. kilo's row has no reason and is the
// control.
func TestReasonMeansNotConfigured(t *testing.T) {
	const withReason = `{"providers":[` +
		`{"provider":"claude","source":"auth.json","authType":"oauth","usable":true,"reason":"oauth_unused"},` +
		`{"provider":"openai","source":"auth.json","authType":"api_key","usable":true,"reason":"empty_key"},` +
		`{"provider":"grok","source":"auth.json","authType":"oauth","usable":true,"reason":"oauth_unused"},` +
		`{"provider":"kilo","source":"auth.json","authType":"oauth","usable":true}]}`
	st := newStub(t, withReason)
	a := newAuth(st.bin, nil)
	state, err := a.status(context.Background())
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if state.Status != provider.AuthConfigured {
		t.Errorf("state = %q, want configured: kilo's row has no reason", state.Status)
	}
	for _, u := range state.Upstreams {
		want := provider.AuthMissing
		if u.ID == "kilo" {
			want = provider.AuthConfigured
		}
		if u.Status != want {
			t.Errorf("%s = %q, want %q", u.ID, u.Status, want)
		}
		for _, m := range u.Methods {
			if !m.ConfiguredKnown {
				continue
			}
			wantCfg := u.ID == "kilo" && m.Type == provider.AuthMethodOAuthDevice
			if m.Configured != wantCfg {
				t.Errorf("%s: method %s Configured = %v, want %v", u.ID, m.ID, m.Configured, wantCfg)
			}
		}
	}
	if got := a.readyUpstreams(context.Background()); !slices.Equal(got, []string{"kilo"}) {
		t.Errorf("readyUpstreams = %v, want [kilo]: a row with a reason is not ready", got)
	}

	// With kilo's reason-free row gone, nothing is ready.
	st.setStatus(t, strings.Replace(withReason, `"authType":"oauth","usable":true}`,
		`"authType":"oauth","usable":true,"reason":"oauth_unused"}`, 1), 0)
	a.drop()
	state, err = a.status(context.Background())
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if state.Status != provider.AuthMissing {
		t.Errorf("state = %q, want missing: every row has a reason", state.Status)
	}
	if got := a.readyUpstreams(context.Background()); len(got) != 0 {
		t.Errorf("readyUpstreams = %v, want none", got)
	}
	if a.hasCredential() {
		t.Error("hasCredential = true, want false: every row has a reason")
	}
}

// D3: one status call serves the cache's time, and a write drops it.
func TestStatusIsCachedUntilAWrite(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	a := newAuth(st.bin, nil)
	for range 3 {
		if _, err := a.status(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(st.runs(t)); n != 1 {
		t.Fatalf("%d status runs, want 1 within the cache's time", n)
	}
	if err := a.clearCredential(context.Background(), "openai", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.status(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := len(st.runs(t)); n != 3 {
		t.Fatalf("%d runs, want status, logout, status: a write drops the cache", n)
	}
}

// D4: auth_method_id is empty or one of gobble's methods.
func TestAuthMethodIDRule(t *testing.T) {
	for id, ok := range map[string]bool{"": true, "openai": true, "gobble": false, "openai-login": false} {
		s := defaultSection()
		s.AuthMethodID = id
		err := s.Validate()
		if (err == nil) != ok {
			t.Errorf("auth_method_id %q: err = %v, want ok %v", id, err, ok)
		}
		if err != nil && !strings.Contains(err.Error(), "gemini, openai") {
			t.Errorf("the refusal %q does not name the allowed ids", err)
		}
	}
}

// The section loads with its defaults.
func TestDefaultSectionValidates(t *testing.T) {
	var _ config.ProviderSection = defaultSection()
	if err := defaultSection().Validate(); err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if d := Descriptor(); d.ID != provider.IDGobble || d.Floor != nil || d.Credentials != nil {
		t.Fatalf("descriptor = %+v, want gobble with no floor and no credential adapter", d)
	}
}

// What the rows below feed the stub (MADR 0179 A11). The device stream is the
// release capture's; a key write's two lines are gobble 0.12.0's as its own
// tests state them (loginjson_test.go:164-187: the method line, kind api_key,
// then a done step that yields api_key).
const (
	keyMethodLine = `{"event":"method","provider":"claude","method":{"schema_version":1,"kind":"api_key"}}`
	keyDoneLine   = `{"event":"step","provider":"claude","step":{"schema_version":1,"seq":1,"kind":"done","yields":"api_key"}}`

	// stepFailedVector is go-llmprovider-sdk authcontract v0.1.0's
	// testdata/vectors/step-failed.json, in the captured step envelope (R4).
	stepFailedVector = `{"event":"step","provider":"grok","step":{"schema_version":1,"seq":4,"kind":"failed","error":{"kind":"denied","message":"The sign-in was refused.","retryable":false}}}`

	// hangSeconds is how long a stub that has said its piece sleeps; a start or
	// a wait that returns long before it ended the child.
	hangSeconds = 20
)

// stepLine is a grok step line of kind, with members after the kind.
func stepLine(kind, members string) string {
	return `{"event":"step","provider":"grok","step":{"schema_version":1,"seq":1,"kind":` + strconv.Quote(kind) + members + `}}`
}

// failedStep is a failed step line, for provider, with gobble's kind and message.
func failedStep(provider, kind, message string) string {
	return `{"event":"step","provider":` + strconv.Quote(provider) + `,"step":{"schema_version":1,"seq":3,"kind":"failed","error":{"kind":` +
		strconv.Quote(kind) + `,"message":` + strconv.Quote(message) + `,"retryable":false}}}`
}

func joinLines(l ...string) string { return strings.Join(l, "\n") + "\n" }

func startDevice(t *testing.T, a *auth, st *stub) (provider.DeviceFlow, func(context.Context) error, error) {
	t.Helper()
	return a.startDeviceAuth(context.Background(), "", "grok", "grok"+methodDevice, nil)
}

// quick reports a call that took as long as the sleeping child: it waited the
// child out and did not end it.
func quick(t *testing.T, row string, since time.Time) {
	t.Helper()
	if d := time.Since(since); d > hangSeconds*time.Second/2 {
		t.Errorf("[%s,GS23] returned after %s: the child was waited out, not cancelled", row, d)
	}
}

// GS1: the captured stream, up to its show_code step, is the phone's flow.
func TestDeviceAuthReadsGobblesShowCode(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	flow, wait, err := startDevice(t, newAuth(st.bin, nil), st)
	if err != nil {
		t.Fatalf("[GS1] startDeviceAuth: %v", err)
	}
	if flow.VerificationURI != "https://example.invalid/device" || flow.UserCode != "ABCD-1234" {
		t.Errorf("[GS1] flow = %+v, want the capture's URL and code", flow)
	}
	if err := wait(context.Background()); err != nil {
		t.Errorf("[GS1,GS17] wait: %v", err)
	}
	if runs := st.runs(t); len(runs) != 1 || runs[0] != "auth login grok --method device --json" {
		t.Errorf("[GS1] argv = %q", runs)
	}
}

// GS2: a waiting step, or a step of a kind the contract does not list, is
// skipped before and after show_code.
func TestDeviceAuthSkipsShownSteps(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	dev := captured(t, "device.jsonl")
	st.login(t, joinLines(dev[0], dev[2], stepLine("a_future_kind", `,"text":"x"`), dev[1], dev[2], stepLine("another_kind", ""), dev[3]), 0)
	flow, wait, err := startDevice(t, newAuth(st.bin, nil), st)
	if err != nil || flow.UserCode != "ABCD-1234" {
		t.Fatalf("[GS2] flow %+v, err %v, want the code past the skipped steps", flow, err)
	}
	if err := wait(context.Background()); err != nil {
		t.Errorf("[GS2,GS17] wait: %v, want nil past the skipped steps", err)
	}
}

// GS3: an asking step, before or after show_code, is refused, and the child is
// cancelled and waited for.
func TestDeviceAuthRefusesAskingSteps(t *testing.T) {
	dev := captured(t, "device.jsonl")
	for _, kind := range []string{"open_url", "paste", "confirm", "form"} {
		want := "asked for " + kind + ", which the phone cannot answer here"
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, joinLines(dev[0], stepLine(kind, ""), dev[1]), 0)
		st.loginSleep(t, hangSeconds)
		begin := time.Now()
		_, _, err := startDevice(t, newAuth(st.bin, nil), st)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("[GS3] %s before show_code: err = %v, want %q", kind, err, want)
		}
		quick(t, "GS3", begin)

		st = newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, joinLines(dev[0], dev[1], stepLine(kind, "")), 0)
		st.loginSleep(t, hangSeconds)
		_, wait, err := startDevice(t, newAuth(st.bin, nil), st)
		if err != nil {
			t.Fatalf("[GS3] %s after show_code: start: %v", kind, err)
		}
		begin = time.Now()
		if err := wait(context.Background()); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("[GS3] %s after show_code: wait err = %v, want %q", kind, err, want)
		}
		quick(t, "GS3", begin)
	}
}

// GS4: a show_code with no usable URL or code never becomes a flow.
func TestDeviceAuthRefusesAnIncompleteShowCode(t *testing.T) {
	dev := captured(t, "device.jsonl")
	for name, members := range map[string]string{
		"no url":       `,"code":"ABCD-1234"`,
		"empty code":   `,"url":"https://example.invalid/device","code":""`,
		"blank code":   `,"url":"https://example.invalid/device","code":"   "`,
		"relative url": `,"url":"/device","code":"ABCD-1234"`,
		"http url":     `,"url":"http://example.invalid/device","code":"ABCD-1234"`,
		"script url":   `,"url":"javascript:alert(1)","code":"ABCD-1234"`,
	} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, joinLines(dev[0], stepLine("show_code", members)), 0)
		st.loginSleep(t, hangSeconds)
		begin := time.Now()
		flow, wait, err := startDevice(t, newAuth(st.bin, nil), st)
		if err == nil || !strings.Contains(err.Error(), "gave no usable URL or code") || flow != (provider.DeviceFlow{}) || wait != nil {
			t.Errorf("[GS4] %s: flow %+v, err %v, want no flow and \"gave no usable URL or code\"", name, flow, err)
		}
		quick(t, "GS4", begin)
	}
}

// GS5: show_code's expires_at is the flow's lifetime when it is in the future,
// and 0 when it is past, absent or unreadable; an unreadable one keeps the line.
func TestDeviceAuthExpiry(t *testing.T) {
	dev := captured(t, "device.jsonl")
	const base = `,"url":"https://example.invalid/device","code":"ABCD-1234"`
	for _, tc := range []struct {
		name, members string
		lo, hi        int
	}{
		{"future", base + `,"expires_at":"` + time.Now().Add(90*time.Second).Format(time.RFC3339Nano) + `"`, 85, 90},
		{"past", base + `,"expires_at":"2020-01-01T00:00:00Z"`, 0, 0},
		{"absent", base, 0, 0},
		{"unreadable", base + `,"expires_at":"soon"`, 0, 0},
	} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, joinLines(dev[0], stepLine("show_code", tc.members), dev[3]), 0)
		flow, wait, err := startDevice(t, newAuth(st.bin, nil), st)
		if err != nil || flow.UserCode != "ABCD-1234" {
			t.Errorf("[GS5] %s: flow %+v, err %v, want the flow kept", tc.name, flow, err)
			continue
		}
		if flow.ExpiresIn < tc.lo || flow.ExpiresIn > tc.hi {
			t.Errorf("[GS5] %s: ExpiresIn = %d, want %d to %d", tc.name, flow.ExpiresIn, tc.lo, tc.hi)
		}
		_ = wait(context.Background())
	}
}

// GS6: the retired events, and any other, are skipped: alone they give no flow,
// mixed in they change nothing.
func TestDeviceAuthIgnoresRetiredEvents(t *testing.T) {
	retired := []string{
		`{"event":"device_code","provider":"grok","url":"https://example.invalid/device","code":"ABCD-1234"}`,
		`{"event":"error","provider":"grok","kind":"usage","message":"boom"}`,
		`{"event":"saved","provider":"grok","type":"oauth"}`,
		`{"event":"browser_url","url":"https://example.invalid/b"}`,
	}
	st := newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, joinLines(retired...), 0)
	flow, _, err := startDevice(t, newAuth(st.bin, nil), st)
	if err == nil || !strings.Contains(err.Error(), "ended before it showed a device code") || flow.UserCode != "" {
		t.Errorf("[GS6] retired lines alone: flow %+v, err %v, want no flow and the no-code error", flow, err)
	}

	st = newStub(t, stubStatus(sourceAuthJSON))
	dev := captured(t, "device.jsonl")
	st.login(t, joinLines(retired[0], dev[0], retired[1], dev[1], retired[2], dev[3], retired[3]), 0)
	flow, wait, err := startDevice(t, newAuth(st.bin, nil), st)
	if err != nil || flow.UserCode != "ABCD-1234" {
		t.Fatalf("[GS6] retired lines mixed in: flow %+v, err %v, want the step read's flow", flow, err)
	}
	if err := wait(context.Background()); err != nil {
		t.Errorf("[GS6,GS17] wait: %v", err)
	}
}

// GS7: a line that is not JSON is skipped, and nothing of it is logged.
func TestDeviceAuthSkipsNonJSONLines(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	dev := captured(t, "device.jsonl")
	st.login(t, joinLines("JUNKMARK not json", "{", "[1,2]", "", dev[0], "JUNKMARK again", dev[1], dev[3]), 0)
	var logs bytes.Buffer
	a := newAuth(st.bin, slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	flow, wait, err := startDevice(t, a, st)
	if err != nil || flow.UserCode != "ABCD-1234" {
		t.Fatalf("[GS7] flow %+v, err %v, want the flow past the junk", flow, err)
	}
	_ = wait(context.Background())
	if strings.Contains(logs.String(), "JUNKMARK") {
		t.Errorf("[GS7] a skipped line was logged: %s", logs.String())
	}
}

// GS8: a method that is not a device code is refused, even when a show_code
// follows.
func TestDeviceAuthRefusesANonDeviceMethod(t *testing.T) {
	dev := captured(t, "device.jsonl")
	for _, kind := range []string{"browser", "oauth", "api_key", "something_new"} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		method := `{"event":"method","provider":"grok","method":{"schema_version":1,"kind":` + strconv.Quote(kind) + `}}`
		st.login(t, joinLines(method, dev[1], dev[3]), 0)
		st.loginSleep(t, hangSeconds)
		begin := time.Now()
		flow, _, err := startDevice(t, newAuth(st.bin, nil), st)
		if want := "offered a " + kind + " sign-in, not a device code"; err == nil || !strings.Contains(err.Error(), want) || flow.UserCode != "" {
			t.Errorf("[GS8] %s: flow %+v, err %v, want %q", kind, flow, err, want)
		}
		quick(t, "GS8", begin)
	}
}

// GS9: a method of another schema version is refused.
func TestDeviceAuthRefusesAnotherSchemaVersion(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	dev := captured(t, "device.jsonl")
	st.login(t, joinLines(strings.Replace(dev[0], `"schema_version":1`, `"schema_version":2`, 1), dev[1]), 0)
	st.loginSleep(t, hangSeconds)
	begin := time.Now()
	flow, _, err := startDevice(t, newAuth(st.bin, nil), st)
	if want := "uses auth-contract schema 2; this daemon reads 1"; err == nil || !strings.Contains(err.Error(), want) || flow.UserCode != "" {
		t.Errorf("[GS9] flow %+v, err %v, want %q", flow, err, want)
	}
	quick(t, "GS9", begin)
}

// GS10: a step other than failed before any method line is refused.
func TestDeviceAuthNeedsTheMethodFirst(t *testing.T) {
	dev := captured(t, "device.jsonl")
	for name, first := range map[string]string{"show_code": dev[1], "waiting": dev[2], "done": dev[3]} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, joinLines(first, dev[0], dev[1]), 0)
		st.loginSleep(t, hangSeconds)
		begin := time.Now()
		flow, _, err := startDevice(t, newAuth(st.bin, nil), st)
		if err == nil || !strings.Contains(err.Error(), "printed a step before its method") || flow.UserCode != "" {
			t.Errorf("[GS10] %s first: flow %+v, err %v, want \"printed a step before its method\"", name, flow, err)
		}
		quick(t, "GS10", begin)
	}
}

// GS11: a failed step before show_code is the start's error, with gobble's kind
// and message and no sentinel mapped from the kind.
func TestDeviceAuthStartReportsAFailedStep(t *testing.T) {
	dev := captured(t, "device.jsonl")
	key := captured(t, "api-key-missing.jsonl")[0]
	for _, tc := range []struct{ name, out, want string }{
		{"after the method line", joinLines(dev[0], failedStep("grok", "auth", "the sign-in was refused")), "auth: the sign-in was refused"},
		{"the captured usage error", joinLines(key), "invalid_request: --api-key -: no key was given"},
		{"the same with no provider", joinLines(strings.Replace(key, `"provider":"claude"`, `"provider":""`, 1)), "invalid_request: --api-key -: no key was given"},
	} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, tc.out, 2)
		st.loginSleep(t, hangSeconds)
		begin := time.Now()
		flow, wait, err := startDevice(t, newAuth(st.bin, nil), st)
		if err == nil || !strings.Contains(err.Error(), tc.want) || flow != (provider.DeviceFlow{}) || wait != nil {
			t.Errorf("[GS11] %s: flow %+v, err %v, want no flow and %q", tc.name, flow, err, tc.want)
		}
		if errors.Is(err, provider.ErrAuthMethodUnsupported) {
			t.Errorf("[GS11] %s: a sentinel was mapped from the kind: %v", tc.name, err)
		}
		quick(t, "GS11", begin)
	}
}

// GS12: a done step before any show_code ends the start, and the status cache
// is dropped, since a credential may be stored.
func TestDeviceAuthDoneWithoutACode(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	dev := captured(t, "device.jsonl")
	st.login(t, joinLines(dev[0], dev[3]), 0)
	st.loginSleep(t, hangSeconds)
	a := newAuth(st.bin, nil)
	if _, err := a.status(context.Background()); err != nil {
		t.Fatal(err)
	}
	begin := time.Now()
	flow, _, err := startDevice(t, a, st)
	if want := "ended (done) before it showed a device code"; err == nil || !strings.Contains(err.Error(), want) || flow.UserCode != "" {
		t.Errorf("[GS12,GS17] flow %+v, err %v, want %q", flow, err, want)
	}
	quick(t, "GS12,GS17", begin)
	if _, err := a.status(context.Background()); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range st.runs(t) {
		if r == "auth status --json" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("[GS12,GS17] %d status runs, want 2: the cache is dropped", n)
	}
}

// GS13: no line, or lines with no show_code and no terminal step, then the
// exit: the no-code error, with stderr's last line when the exit was not 0.
func TestDeviceAuthEndsWithoutSteps(t *testing.T) {
	const noCode = "gobble auth login grok: gobble's sign-in ended before it showed a device code"
	dev := captured(t, "device.jsonl")
	for _, tc := range []struct {
		name, out, stderr string
		code              int
		want              func(string) bool
		wantText          string
	}{
		{"no line, exit 0", "", "", 0, func(s string) bool { return s == noCode }, noCode},
		{"waiting only, exit 3, stderr text", joinLines(dev[0], dev[2]), "usage: gobble\nunknown flag --x\n", 3,
			func(s string) bool { return s == noCode+": unknown flag --x" }, noCode + ": unknown flag --x"},
		{"no line, exit 3, no stderr", "", "", 3, func(s string) bool { return s == noCode+": exit status 3" }, noCode + ": exit status 3"},
	} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, tc.out, tc.code)
		if tc.stderr != "" {
			st.loginStderr(t, tc.stderr)
		}
		_, _, err := startDevice(t, newAuth(st.bin, nil), st)
		if err == nil || !tc.want(err.Error()) {
			t.Errorf("[GS13] %s: err = %v, want %q", tc.name, err, tc.wantText)
		}
	}
}

// GS15: a line over 64 KiB ends the read with bufio.ErrTooLong, before a
// terminal step even when the exit is 0, and after one it changes nothing.
func TestDeviceAuthOversizedLine(t *testing.T) {
	dev := captured(t, "device.jsonl")
	long := `{"event":"x","pad":"` + strings.Repeat("x", 65540) + `"}`

	st := newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, joinLines(dev[0], long, dev[1], dev[3]), 0)
	if _, _, err := startDevice(t, newAuth(st.bin, nil), st); !errors.Is(err, bufio.ErrTooLong) {
		t.Errorf("[GS15] before show_code: err = %v, want bufio.ErrTooLong", err)
	}

	// After show_code, the child exiting on its own with 0: the scan error is
	// still the wait's result.
	st = newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, joinLines(dev[0], dev[1], long), 0)
	_, wait, err := startDevice(t, newAuth(st.bin, nil), st)
	if err != nil {
		t.Fatalf("[GS15] after show_code, exit 0: start: %v", err)
	}
	// The line is just over the limit, so the whole output fits the pipe and the
	// child has exited 0 by the time wait reads it.
	time.Sleep(500 * time.Millisecond)
	if err := wait(context.Background()); !errors.Is(err, bufio.ErrTooLong) {
		t.Errorf("[GS15] after show_code, the child exits 0: wait err = %v, want bufio.ErrTooLong even with exit 0", err)
	}

	// After show_code, a child that does not exit: the scan error cancels it.
	st = newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, joinLines(dev[0], dev[1], long), 0)
	st.loginSleep(t, hangSeconds)
	_, wait, err = startDevice(t, newAuth(st.bin, nil), st)
	if err != nil {
		t.Fatalf("[GS15] after show_code, sleeping child: start: %v", err)
	}
	begin := time.Now()
	if err := wait(context.Background()); !errors.Is(err, bufio.ErrTooLong) {
		t.Errorf("[GS15] after show_code, the child does not exit: wait err = %v, want bufio.ErrTooLong", err)
	}
	quick(t, "GS15", begin)

	st = newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, joinLines(dev[0], dev[1], dev[3], long), 0)
	_, wait, err = startDevice(t, newAuth(st.bin, nil), st)
	if err != nil {
		t.Fatalf("[GS15] after done: start: %v", err)
	}
	if err := wait(context.Background()); err != nil {
		t.Errorf("[GS15,GS17] after done: wait err = %v, want nil: the terminal step decides", err)
	}
}

// GS16: seq and provider are not checked.
func TestDeviceAuthIgnoresSeqAndProvider(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	dev := captured(t, "device.jsonl")
	st.login(t, joinLines(
		strings.Replace(dev[0], `"provider":"grok"`, `"provider":""`, 1),
		strings.Replace(strings.Replace(dev[1], `"seq":1`, `"seq":9`, 1), `"provider":"grok"`, `"provider":"other"`, 1),
		strings.Replace(dev[2], `"seq":2`, `"seq":1`, 1),
		strings.Replace(dev[3], `"seq":3`, `"seq":1`, 1)), 0)
	flow, wait, err := startDevice(t, newAuth(st.bin, nil), st)
	if err != nil || flow.UserCode != "ABCD-1234" {
		t.Fatalf("[GS16] flow %+v, err %v, want the flow whatever seq and provider say", flow, err)
	}
	if err := wait(context.Background()); err != nil {
		t.Errorf("[GS16,GS17] wait: %v", err)
	}
}

// GS17: after the flow, done then exit 0 is nil, and the status cache is dropped.
func TestDeviceAuthWaitEndsAtDone(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	a := newAuth(st.bin, nil)
	if _, err := a.status(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, wait, err := startDevice(t, a, st)
	if err != nil {
		t.Fatalf("[GS17] start: %v", err)
	}
	if err := wait(context.Background()); err != nil {
		t.Errorf("[GS17] wait: %v, want nil at done", err)
	}
	if _, err := a.status(context.Background()); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range st.runs(t) {
		if r == "auth status --json" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("[GS17] %d status runs, want 2: the cache is dropped at the end", n)
	}
}

// GS18: after the flow, a failed step (authcontract's vector) and a non-zero
// exit is the wait's error, with gobble's kind and message.
func TestDeviceAuthWaitReportsAFailedStep(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	dev := captured(t, "device.jsonl")
	st.login(t, joinLines(dev[0], dev[1], dev[2], stepFailedVector), 1)
	_, wait, err := startDevice(t, newAuth(st.bin, nil), st)
	if err != nil {
		t.Fatalf("[GS18] start: %v", err)
	}
	if err := wait(context.Background()); err == nil || err.Error() != "gobble auth login grok: denied: The sign-in was refused." {
		t.Errorf("[GS18] wait err = %v, want gobble's kind and message", err)
	}
}

// GS19: a second show_code after the flow is refused, and the child is
// cancelled; after a terminal step the terminal step decides.
func TestDeviceAuthRefusesASecondCode(t *testing.T) {
	dev := captured(t, "device.jsonl")
	st := newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, joinLines(dev[0], dev[1], dev[1]), 0)
	st.loginSleep(t, hangSeconds)
	_, wait, err := startDevice(t, newAuth(st.bin, nil), st)
	if err != nil {
		t.Fatalf("[GS19] start: %v", err)
	}
	begin := time.Now()
	if err := wait(context.Background()); err == nil || !strings.Contains(err.Error(), "showed a second device code") {
		t.Errorf("[GS19] wait err = %v, want \"showed a second device code\"", err)
	}
	quick(t, "GS19", begin)

	st = newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, joinLines(dev[0], dev[1], dev[3], dev[1]), 0)
	_, wait, err = startDevice(t, newAuth(st.bin, nil), st)
	if err != nil {
		t.Fatalf("[GS19] start: %v", err)
	}
	if err := wait(context.Background()); err != nil {
		t.Errorf("[GS19,GS17] done then a second show_code: wait err = %v, want nil: the terminal step came first", err)
	}
}

// GS20: after the flow the last terminal step decides over the exit status, and
// with none the exit decides.
func TestDeviceAuthTerminalStepDecides(t *testing.T) {
	dev := captured(t, "device.jsonl")
	for _, tc := range []struct {
		name, out, stderr string
		code              int
		check             func(error) bool
		want              string
	}{
		{"failed, exit 0", joinLines(dev[0], dev[1], stepFailedVector), "", 0,
			func(err error) bool {
				return err != nil && strings.Contains(err.Error(), "denied: The sign-in was refused.")
			}, "gobble's failure"},
		{"done, exit 1", joinLines(dev[0], dev[1], dev[3]), "", 1, func(err error) bool { return err == nil }, "nil"},
		{"no terminal step, exit 0", joinLines(dev[0], dev[1]), "", 0, func(err error) bool { return err == nil }, "nil"},
		{"no terminal step, exit 3", joinLines(dev[0], dev[1]), "gobble: panic: x\n", 3,
			func(err error) bool {
				return err != nil && strings.Contains(err.Error(), "gobble: panic: x") && strings.Contains(err.Error(), "exit status 3")
			}, "stderr's last line and the exit error"},
	} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, tc.out, tc.code)
		if tc.stderr != "" {
			st.loginStderr(t, tc.stderr)
		}
		_, wait, err := startDevice(t, newAuth(st.bin, nil), st)
		if err != nil {
			t.Errorf("[GS20,GS18,GK4,GS17] %s: start: %v", tc.name, err)
			continue
		}
		if err := wait(context.Background()); !tc.check(err) {
			t.Errorf("[GS20,GS18,GK4,GS17] %s: wait err = %v, want %s", tc.name, err, tc.want)
		}
	}

	st := newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, joinLines(dev[0], dev[1]), 0)
	st.loginSleep(t, hangSeconds)
	_, wait, err := startDevice(t, newAuth(st.bin, nil), st)
	if err != nil {
		t.Fatalf("[GS20,GS18,GK4,GS17] deadline: start: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	begin := time.Now()
	if err := wait(ctx); !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "signal: killed") ||
		!strings.Contains(err.Error(), "context deadline exceeded") {
		t.Errorf("[GS20,GS18,GK4,GS17] no terminal step and a deadline: wait err = %v, want the exit error (signal: killed) naming context deadline exceeded", err)
	}
	quick(t, "GS20,GS18,GK4,GS17", begin)
}

// GS21: the context decides only for a real cancel with no terminal step; a
// terminal step read first decides, and the child is cancelled in each.
func TestDeviceAuthCancelOnlyWithoutATerminalStep(t *testing.T) {
	dev := captured(t, "device.jsonl")
	for _, tc := range []struct {
		name, out string
		check     func(error) bool
		want      string
	}{
		{"a cancel, no terminal step", joinLines(dev[0], dev[1]), func(err error) bool { return errors.Is(err, context.Canceled) }, "context.Canceled"},
		{"failed, then a cancel", joinLines(dev[0], dev[1], stepFailedVector),
			func(err error) bool {
				return err != nil && strings.Contains(err.Error(), "denied: The sign-in was refused.")
			}, "gobble's failure"},
		{"done, then the context ends", joinLines(dev[0], dev[1], dev[3]), func(err error) bool { return err == nil }, "nil"},
	} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, tc.out, 0)
		st.loginSleep(t, hangSeconds)
		_, wait, err := startDevice(t, newAuth(st.bin, nil), st)
		if err != nil {
			t.Errorf("[GS21,GS18,GS20,GS17] %s: start: %v", tc.name, err)
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		time.AfterFunc(300*time.Millisecond, cancel)
		begin := time.Now()
		if err := wait(ctx); !tc.check(err) {
			t.Errorf("[GS21,GS18,GS20,GS17] %s: wait err = %v, want %s", tc.name, err, tc.want)
		}
		quick(t, "GS21,GS18,GS20,GS17", begin)
		cancel()
	}
}

// GS23: a terminal step, or any other start error, and then a child that does
// not exit: the start returns at once.
func TestDeviceAuthStartErrorCancelsTheChild(t *testing.T) {
	dev := captured(t, "device.jsonl")
	st := newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, joinLines(dev[0], failedStep("grok", "auth", "the sign-in was refused")), 0)
	st.loginSleep(t, hangSeconds)
	begin := time.Now()
	_, _, err := startDevice(t, newAuth(st.bin, nil), st)
	if err == nil || !strings.Contains(err.Error(), "auth: the sign-in was refused") {
		t.Errorf("[GS23,GS11] err = %v, want the failed step", err)
	}
	quick(t, "GS23,GS11", begin)
}

// GK3 (R7): a failed message or a stderr line that holds the key never reaches
// the error; the key is matched trimmed, and only when it is not empty.
func TestSetCredentialNeverQuotesTheKey(t *testing.T) {
	for _, tc := range []struct {
		name, key, out, stderr, want string
	}{
		{"a padded key quoted in the message", "  sk-padded-1  ",
			joinLines(keyMethodLine, failedStep("claude", "auth", "rejected sk-padded-1 by gobble")), "",
			"gobble auth login claude: auth"},
		{"an empty key, the message kept", "",
			joinLines(keyMethodLine, failedStep("claude", "auth", "claude: nope")), "",
			"gobble auth login claude: auth: claude: nope"},
		{"the key in the stderr line", "sk-stderr-2", "", "bad key sk-stderr-2\n",
			"gobble auth login claude: exit status 1"},
	} {
		st := newStub(t, stubStatus(sourceAuthJSON))
		st.login(t, tc.out, 1)
		if tc.stderr != "" {
			st.loginStderr(t, tc.stderr)
		}
		err := newAuth(st.bin, nil).setCredential(context.Background(), "claude", "claude"+methodAPI, tc.key, nil)
		if err == nil || err.Error() != tc.want {
			t.Errorf("[GK3,GS22,GK2] %s: err = %v, want %q", tc.name, err, tc.want)
		}
		if k := strings.TrimSpace(tc.key); k != "" && err != nil && strings.Contains(err.Error(), k) {
			t.Errorf("[GK3,GS22,GK2] %s: the key is in the error: %v", tc.name, err)
		}
	}
}

// GK4: a non-zero exit with no failed step is stderr's last line, else the
// exit error.
func TestSetCredentialFallsBackToStderr(t *testing.T) {
	st := newStub(t, stubStatus(sourceAuthJSON))
	st.login(t, "", 1)
	st.loginStderr(t, "gobble: it broke\n")
	err := newAuth(st.bin, nil).setCredential(context.Background(), "claude", "claude"+methodAPI, "sk-test-1", nil)
	if err == nil || err.Error() != "gobble auth login claude: gobble: it broke: exit status 1" {
		t.Errorf("[GK4] stderr line: err = %v", err)
	}
	st.loginStderr(t, "")
	err = newAuth(st.bin, nil).setCredential(context.Background(), "claude", "claude"+methodAPI, "sk-test-1", nil)
	if err == nil || err.Error() != "gobble auth login claude: exit status 1" {
		t.Errorf("[GK4] no stderr: err = %v", err)
	}
}

// GF1: the capture is the known good release's, every line is a method or step
// line, both stderr files are empty, and the two placeholders stand where the
// device URL and code were.
func TestLoginFixtureIsTheKnownGoodRelease(t *testing.T) {
	var meta struct {
		Provider, Version, Date string
		Commands                []string
		Replaced                string `json:"replaced"`
		ExitCodes               string `json:"exit_codes"`
	}
	b, err := os.ReadFile(filepath.Join("testdata", "login", KnownGoodVersion, "meta.json"))
	if err != nil {
		t.Fatalf("[GF1] %v", err)
	}
	if err := json.Unmarshal(b, &meta); err != nil || meta.Version != KnownGoodVersion || meta.Provider == "" || meta.Date == "" || len(meta.Commands) != 2 {
		t.Errorf("[GF1] meta = %+v (%v), want version %s, a provider, a date and the two commands", meta, err, KnownGoodVersion)
	}
	for _, want := range []string{"https://example.invalid/device", "ABCD-1234"} {
		if !strings.Contains(meta.Replaced, want) {
			t.Errorf("[GF1] meta.json's replaced = %q, want it to name %q", meta.Replaced, want)
		}
	}
	for _, want := range []string{"not captured live", "0 for the sign-in", "2 for the key write"} {
		if !strings.Contains(meta.ExitCodes, want) {
			t.Errorf("[GF1] meta.json's exit_codes = %q, want it to state %q", meta.ExitCodes, want)
		}
	}
	kinds := func(file string) (out []string, url, code string) {
		for _, l := range captured(t, file) {
			var ln struct {
				Event  string
				Method *struct{ Kind string }
				Step   *struct{ Kind, URL, Code string }
			}
			if err := json.Unmarshal([]byte(l), &ln); err != nil || (ln.Event != "method" && ln.Event != "step") {
				t.Errorf("[GF1] %s: a line that is neither a method nor a step line", file)
				continue
			}
			if ln.Method != nil {
				out = append(out, "method:"+ln.Method.Kind)
			}
			if ln.Step != nil {
				out = append(out, ln.Step.Kind)
				if ln.Step.Kind == "show_code" {
					url, code = ln.Step.URL, ln.Step.Code
				}
			}
		}
		return out, url, code
	}
	dev, url, code := kinds("device.jsonl")
	if got := strings.Join(dev, " "); got != "method:device_code show_code waiting done" {
		t.Errorf("[GF1] device.jsonl lines = %q", got)
	}
	if url != "https://example.invalid/device" || code != "ABCD-1234" {
		t.Errorf("[GF1] device.jsonl placeholders: url %q, code %q", url, code)
	}
	key, _, _ := kinds("api-key-missing.jsonl")
	if got := strings.Join(key, " "); got != "failed" {
		t.Errorf("[GF1] api-key-missing.jsonl lines = %q, want one failed step", got)
	}
	for _, f := range []string{"device.stderr", "api-key-missing.stderr"} {
		if n := len(captured(t, f)); n != 0 {
			t.Errorf("[GF1] %s has %d lines, want it empty", f, n)
		}
	}
}

// GF3 (R11): every name MADR 0179 A11 says 0246's P4 step 5 deletes or keeps
// exists in this package, so the list that step greps for is true.
func TestCutOverNamesExist(t *testing.T) {
	have := map[string]bool{}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range af.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				have[d.Name.Name] = true
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					switch sp := sp.(type) {
					case *ast.ValueSpec:
						for _, n := range sp.Names {
							have[n.Name] = true
						}
					case *ast.TypeSpec:
						have[sp.Name.Name] = true
						if st, ok := sp.Type.(*ast.StructType); ok {
							for _, fld := range st.Fields.List {
								for _, n := range fld.Names {
									have[sp.Name.Name+"."+n.Name] = true
								}
							}
						}
					}
				}
			}
		}
	}
	for _, name := range []string{
		"startDeviceAuth", "firstDeviceCode", "scanDeviceCode", "deviceCodeScanTimeout", "errNoDeviceCode",
		"loginLine", "loginLine.Event", "loginLine.Method", "loginLine.Step",
		"loginMethod", "loginMethod.SchemaVersion", "loginMethod.Kind",
		"loginStep", "loginStep.Kind", "loginStep.URL", "loginStep.Code", "loginStep.ExpiresAt", "loginStep.Error",
		"loginFailure", "loginFailure.Kind", "loginFailure.Message",
		"failure", "failedError", "refusedError", "noCodeError",
		"eventMethod", "eventStep", "methodKindDeviceCode", "authContractSchema",
		"stepShowCode", "stepWaiting", "stepDone", "stepFailed", "stepOpenURL", "stepPaste", "stepConfirm", "stepForm",
	} {
		if !have[name] {
			t.Errorf("[GF3] %s does not exist in the package", name)
		}
	}
}

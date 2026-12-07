package gobble

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/maccavelli/gobble-cli/acpext"

	"github.com/maccavelli/magic-cli-remote/internal/procutil"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
)

// Names this package repeats (MADR 0131, P4), and the words of gobble's
// `auth login --json` lines that it reads (MADR 0179 A11): a method line, then
// a step line for each step of the sign-in. They are authcontract v0.1.0's, which
// this package may not import (A11.1).
const (
	eventMethod = "method"
	eventStep   = "step"

	// methodKindDeviceCode is the method kind of a device sign-in, and
	// authContractSchema the schema version of the method line this daemon reads.
	methodKindDeviceCode = "device_code"
	authContractSchema   = 1

	stepShowCode = "show_code"
	stepWaiting  = "waiting"
	stepDone     = "done"
	stepFailed   = "failed"
	// The steps that ask something of a person, which the phone cannot answer.
	stepOpenURL = "open_url"
	stepPaste   = "paste"
	stepConfirm = "confirm"
	stepForm    = "form"
)

// Phone provider-auth through gobble's own CLI (MADR 0179 D3, A4): gobble's
// store is written by `gobble auth login` and `logout`, with a key on the
// child's stdin and never in its argv, and read by `gobble auth status
// --json`, which names where each provider's credential comes from and never
// the credential. This package reads and writes no gobble file itself.

// statusTTL is how long one `auth status --json` answer serves, for every
// providers.list in that time. A write, a clear and a finished device flow
// drop it.
const statusTTL = 15 * time.Second

// commandTimeout bounds one short gobble auth command.
const commandTimeout = 10 * time.Second

// deviceCodeScanTimeout bounds the wait for `gobble auth login --method
// device` to print its show_code step (MADR 0179 A9.3, A11), as the other
// device flows bound theirs (grok, codex: 30 s). A variable only so a test can
// shorten it.
var deviceCodeScanTimeout = 30 * time.Second

// errNoDeviceCode is the cause of a start that gave no device code in time.
var errNoDeviceCode = errors.New("gobble printed no device code")

// errNoSteps is scanDeviceCode's end of the output with no show_code and no
// terminal step; startDeviceAuth turns it into E-nocode once the child is
// gone and its stderr known.
var errNoSteps = errors.New("the sign-in ended before it showed a device code")

// The method id suffixes, after the upstream id (as grok's catalog has them).
const (
	methodAPI     = ":api"
	methodDevice  = ":device"
	methodBrowser = ":browser"
)

// deviceSignIn is the upstreams gobble signs in by device code
// (`gobble auth login <id> --method device`): the catalog lists oauth_device,
// and startDeviceAuth accepts it, for these alone. gobble publishes its method
// words nowhere structured, and acpext's Login says only that a provider has a
// sign-in, not how it completes (MADR 0179 A9.2). Removed with noPhoneSignIn
// and their test when the catalog becomes _meta.gobble.methods, at the cut-over
// of 0246-MADR-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over
// (its D11; its PLAN's P4 step 5).
var deviceSignIn = []string{"grok", "kilo"}

// noPhoneSignIn is the upstreams acpext marks Login whose sign-in the phone
// cannot drive through gobble's CLI today: openai's is the ChatGPT plan
// sign-in, which has no device code, and `--method device` is a usage error
// for it (MADR 0179 A9.2). Removed with deviceSignIn, as above.
var noPhoneSignIn = []string{"openai"}

// workspaceInput is Claude's optional workspace, passed as --workspace.
const workspaceInput = "workspace"

// The values of gobble's status rows this package reads (gobble-cli
// internal/cli/auth.go, authStatusRow; Reason from v0.5.0).
const (
	sourceAuthJSON = "auth.json"
	authTypeAPIKey = "api_key"
	authTypeOAuth  = "oauth"
)

// statusRow is one key provider's row of `gobble auth status --json`.
type statusRow struct {
	Provider string `json:"provider"`
	Source   string `json:"source"`
	AuthType string `json:"authType"`
	Usable   bool   `json:"usable"`
	Reason   string `json:"reason"`
}

// ready is whether gobble would use the row's credential: usable, with no
// reason (MADR 0179 A9.4). gobble v0.5.0 sets reason "oauth_unused" on an
// oauth entry of a provider with no login whatever usable says; the rule holds
// before and after gobble-cli's 0052-MADR D8, which makes a reason mean "not
// usable". status, methods and readyUpstreams read this, never Usable alone.
func (r statusRow) ready() bool { return r.Usable && r.Reason == "" }

// statusReport is `gobble auth status --json`'s output: the rows, or, when
// gobble cannot read its files, an error, with exit 2.
type statusReport struct {
	Providers []statusRow `json:"providers"`
	Error     *struct {
		File    string `json:"file"`
		Message string `json:"message"`
	} `json:"error"`
}

// loginLine is one line of `gobble auth login --json` (MADR 0179 A11.1): a
// `method` line or a `step` line, with only the members this package reads.
// The `device_code`, `saved` and `error` events of gobble before v0.7.0 are
// not read (A11.4).
type loginLine struct {
	Event  string       `json:"event"`
	Method *loginMethod `json:"method"`
	Step   *loginStep   `json:"step"`
}

type loginMethod struct {
	SchemaVersion int    `json:"schema_version"`
	Kind          string `json:"kind"`
}

type loginStep struct {
	Kind      string        `json:"kind"`
	URL       string        `json:"url"`
	Code      string        `json:"code"`
	ExpiresAt string        `json:"expires_at"`
	Error     *loginFailure `json:"error"`
}

type loginFailure struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// holds is whether s holds any of values, each trimmed; a value that is empty
// once trimmed holds nothing.
func holds(s string, values []string) bool {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" && strings.Contains(s, v) {
			return true
		}
	}
	return false
}

// failedError is E-failed (MADR 0179, A11's texts): gobble's kind and message,
// "failed" when the kind is empty, and the message left out when it is empty or
// holds a withheld value: the key of a key write, or the URL or code a device
// sign-in showed. The caller prefixes "gobble auth login <id>: ".
func failedError(kind, message string, withheld ...string) error {
	if kind == "" {
		kind = "failed"
	}
	if message == "" || holds(message, withheld) {
		return errors.New(kind)
	}
	return fmt.Errorf("%s: %s", kind, message)
}

// refusedError is E-refused: a device sign-in this daemon will not drive,
// `what` naming why. It never quotes a step.
func refusedError(what string) error {
	return errors.New("gobble's device sign-in " + what)
}

// noCodeError is E-nocode: the sign-in ended before it showed a device code,
// with stderr's last line, else the exit error, when the child did not exit 0.
func noCodeError(stderr []byte, exitErr error, exitOK bool) error {
	const text = "gobble's sign-in ended before it showed a device code"
	if exitOK {
		return errors.New(text)
	}
	if line := lastLine(stderr); line != "" {
		return errors.New(text + ": " + line)
	}
	if exitErr != nil {
		return fmt.Errorf("%s: %w", text, exitErr)
	}
	return errors.New(text)
}

// auth runs gobble's auth CLI for one provider instance.
type auth struct {
	bin string
	log *slog.Logger

	mu     sync.Mutex
	cached *statusReport
	at     time.Time
}

func newAuth(bin string, log *slog.Logger) *auth {
	if bin == "" {
		bin = binName
	}
	if log == nil {
		log = slog.Default()
	}
	return &auth{bin: bin, log: log}
}

// drop forgets the cached status, after anything that changes it.
func (a *auth) drop() {
	a.mu.Lock()
	a.cached = nil
	a.mu.Unlock()
}

// report is the status, from the cache while it is fresh.
func (a *auth) report(ctx context.Context) (*statusReport, error) {
	a.mu.Lock()
	if a.cached != nil && time.Since(a.at) < statusTTL {
		r := a.cached
		a.mu.Unlock()
		return r, nil
	}
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	out, runErr := procutil.Command(ctx, a.bin, "auth", "status", "--json").Output()
	var r statusReport
	if err := json.Unmarshal(out, &r); err != nil {
		if runErr != nil {
			return nil, fmt.Errorf("gobble auth status: %w", runErr)
		}
		return nil, fmt.Errorf("gobble auth status: %w", err)
	}
	if r.Error == nil && runErr != nil {
		return nil, fmt.Errorf("gobble auth status: %w", runErr)
	}
	a.mu.Lock()
	a.cached, a.at = &r, time.Now()
	a.mu.Unlock()
	return &r, nil
}

// rows indexes a report's rows by provider.
func (r *statusReport) rows() map[string]statusRow {
	m := make(map[string]statusRow, len(r.Providers))
	for _, row := range r.Providers {
		m[row.Provider] = row
	}
	return m
}

// methods are an upstream's methods, with Configured from row when known.
// A method is configured only for a credential gobble keeps in auth.json of
// that method's kind, and would use (row.ready): one from an environment
// variable or models.json makes the upstream ready, but is not this daemon's
// to remove (MADR 0179 A4, A9.4).
func methods(p acpext.AuthProvider, row *statusRow) []provider.AuthMethod {
	api := provider.AuthMethod{ID: p.ID + methodAPI, Type: provider.AuthMethodAPIKey, Label: p.Name + " API key"}
	if p.ID == "claude" {
		api.Inputs = []provider.AuthInput{{
			Key: workspaceInput, Type: provider.AuthInputText,
			Message: "Anthropic workspace, for a key not scoped to one (optional)",
		}}
	}
	out := []provider.AuthMethod{api}
	if slices.Contains(deviceSignIn, p.ID) {
		out = append(out, provider.AuthMethod{
			ID: p.ID + methodDevice, Type: provider.AuthMethodOAuthDevice, Label: "Sign in to " + p.Name + " (device code)",
		})
	}
	if p.ID == "grok" {
		// gobble's browser sign-in opens a browser on the host (D3, W3).
		out = append(out, provider.AuthMethod{
			ID: p.ID + methodBrowser, Type: provider.AuthMethodOAuthBrowser, Label: "Sign in to " + p.Name,
			Unavailable: true, Reason: provider.AuthReasonHostOAuth,
		})
	}
	if row == nil {
		return out
	}
	inFile := row.Source == sourceAuthJSON && row.ready()
	for i := range out {
		switch out[i].Type {
		case provider.AuthMethodAPIKey:
			out[i].Configured, out[i].ConfiguredKnown = inFile && row.AuthType == authTypeAPIKey, true
		case provider.AuthMethodOAuthDevice:
			out[i].Configured, out[i].ConfiguredKnown = inFile && row.AuthType == authTypeOAuth, true
		}
	}
	return out
}

// catalog is every upstream gobble can authenticate, in acpext's order
// (D3).
func (a *auth) catalog(context.Context) (provider.AuthCatalog, error) {
	var ups []provider.UpstreamAuth
	for _, p := range acpext.AuthProviders() {
		ups = append(ups, provider.UpstreamAuth{ID: p.ID, Label: p.Name, Methods: methods(p, nil)})
	}
	return provider.AuthCatalog{Upstreams: ups, Source: provider.AuthCatalogSourceStatic}, nil
}

// status is each upstream's presence, never a secret (D3, A4). A report gobble
// could not make is the whole state's error.
func (a *auth) status(ctx context.Context) (provider.AuthState, error) {
	r, err := a.report(ctx)
	if err != nil {
		return provider.AuthState{Status: provider.AuthError}, err
	}
	if r.Error != nil {
		return provider.AuthState{Status: provider.AuthError}, fmt.Errorf("gobble auth status: %s", r.Error.Message)
	}
	rows := r.rows()
	state := provider.AuthState{Status: provider.AuthMissing}
	for _, p := range acpext.AuthProviders() {
		up := provider.UpstreamAuth{ID: p.ID, Label: p.Name, Status: provider.AuthMissing}
		row, ok := rows[p.ID]
		if ok && row.ready() {
			up.Status, state.Status = provider.AuthConfigured, provider.AuthConfigured
		}
		if ok {
			up.Methods = methods(p, &row)
		} else {
			up.Methods = methods(p, nil)
		}
		state.Upstreams = append(state.Upstreams, up)
	}
	return state, nil
}

// readyUpstreams is the handshake's preference: the upstreams with a usable
// credential and no reason, in acpext's order, or none (D4, A9.4).
func (a *auth) readyUpstreams(ctx context.Context) []string {
	r, err := a.report(ctx)
	if err != nil || r.Error != nil {
		return nil
	}
	rows := r.rows()
	var ids []string
	for _, p := range acpext.AuthProviders() {
		if rows[p.ID].ready() {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// hasCredential reports whether any upstream is ready (D4).
func (a *auth) hasCredential() bool {
	return len(a.readyUpstreams(context.Background())) > 0
}

// lookup is upstream id's AuthProvider.
func lookup(id string) (acpext.AuthProvider, bool) {
	for _, p := range acpext.AuthProviders() {
		if p.ID == id {
			return p, true
		}
	}
	return acpext.AuthProvider{}, false
}

// failure is a failed login's error (MADR 0179 A11.3): E-failed from the last
// failed step on stdout, else stderr's last line, else the exit error. A
// withheld value (the key, trimmed, when not empty) is never in the result:
// not in the message, and not in the stderr line, which is then left out.
func failure(stdout, stderr []byte, err error, withheld ...string) error {
	var last *loginFailure
	sc := bufio.NewScanner(bytes.NewReader(stdout))
	for sc.Scan() {
		var ln loginLine
		if json.Unmarshal(sc.Bytes(), &ln) == nil && ln.Event == eventStep && ln.Step != nil && ln.Step.Kind == stepFailed {
			if last = ln.Step.Error; last == nil {
				last = &loginFailure{}
			}
		}
	}
	if last != nil {
		return failedError(last.Kind, last.Message, withheld...)
	}
	if line := lastLine(stderr); line != "" && !holds(line, withheld) {
		return fmt.Errorf("%s: %w", line, err)
	}
	return err
}

func lastLine(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// setCredential stores an API key through `gobble auth login <id> --api-key
// -`, the key on stdin (D3).
func (a *auth) setCredential(ctx context.Context, upstreamID, methodID, secret string, inputs map[string]string) error {
	if _, ok := lookup(upstreamID); !ok {
		return fmt.Errorf("gobble has no upstream %q", upstreamID)
	}
	if methodID != upstreamID+methodAPI {
		return fmt.Errorf("%w: %s", provider.ErrAuthMethodUnsupported, methodID)
	}
	args := []string{"auth", "login", upstreamID, "--api-key", "-", "--json"}
	if ws := strings.TrimSpace(inputs[workspaceInput]); ws != "" {
		args = append(args, "--workspace", ws)
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	cmd := procutil.Command(ctx, a.bin, args...)
	cmd.Stdin = strings.NewReader(secret + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	defer a.drop()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gobble auth login %s: %w", upstreamID, failure(stdout.Bytes(), stderr.Bytes(), err, secret))
	}
	return nil
}

// clearCredential removes an upstream's auth.json entry (D3).
func (a *auth) clearCredential(ctx context.Context, upstreamID, _ string) error {
	if _, ok := lookup(upstreamID); !ok {
		return fmt.Errorf("gobble has no upstream %q", upstreamID)
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	var stderr bytes.Buffer
	cmd := procutil.Command(ctx, a.bin, "auth", "logout", upstreamID)
	cmd.Stderr = &stderr
	defer a.drop()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gobble auth logout %s: %w", upstreamID, failure(nil, stderr.Bytes(), err))
	}
	return nil
}

// startDeviceAuth runs `gobble auth login <id> --method device --json`: the
// first valid show_code step after its method line is the phone's DeviceFlow,
// and wait follows the sign-in to its done or failed step or the exit (MADR 0179
// D3, A11).
func (a *auth) startDeviceAuth(ctx context.Context, bin, upstreamID, methodID string, _ map[string]string) (provider.DeviceFlow, func(context.Context) error, error) {
	if _, ok := lookup(upstreamID); !ok {
		return provider.DeviceFlow{}, nil, fmt.Errorf("gobble has no upstream %q", upstreamID)
	}
	if !slices.Contains(deviceSignIn, upstreamID) || methodID != upstreamID+methodDevice {
		return provider.DeviceFlow{}, nil, fmt.Errorf("%w: %s", provider.ErrAuthMethodUnsupported, methodID)
	}
	if bin == "" {
		bin = a.bin
	}
	// The sign-in outlives this call: wait ends it, or its own context.
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	cmd := procutil.Command(runCtx, bin, "auth", "login", upstreamID, "--method", "device", "--json")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return provider.DeviceFlow{}, nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return provider.DeviceFlow{}, nil, fmt.Errorf("gobble auth login %s: %w", upstreamID, err)
	}
	events := bufio.NewScanner(stdout)
	// exitOK is whether the child itself exited 0: a child cancelled after it
	// exited 0 still has a context error from Wait.
	var exitOK bool
	end := func() error {
		_, _ = io.Copy(io.Discard, stdout)
		err := cmd.Wait()
		exitOK = cmd.ProcessState != nil && cmd.ProcessState.Success()
		cancel()
		a.drop()
		return err
	}
	wrap := func(err error) error { return fmt.Errorf("gobble auth login %s: %w", upstreamID, err) }

	flow, firstErr := firstDeviceCode(events, deviceCodeScanTimeout)
	if firstErr != nil {
		// Any error from the start's read ends the child, or end's wait for it
		// would hold this call as long as the child lives (MADR 0179 A9.3,
		// A11.7).
		cancel()
		exitErr := end()
		if errors.Is(firstErr, errNoSteps) {
			firstErr = noCodeError(stderr.Bytes(), exitErr, exitOK)
		}
		return provider.DeviceFlow{}, nil, wrap(firstErr)
	}
	wait := func(wctx context.Context) error {
		stop := context.AfterFunc(wctx, cancel)
		defer stop()
		// A terminal step read decides the result (MADR 0179 A11.8); lines
		// after it are read and ignored, so the child can finish writing.
		var terminal *loginStep
		var refusal error
		for events.Scan() {
			var ln loginLine
			if json.Unmarshal(events.Bytes(), &ln) != nil || ln.Event != eventStep || ln.Step == nil || terminal != nil || refusal != nil {
				continue
			}
			switch ln.Step.Kind {
			case stepFailed, stepDone:
				terminal = ln.Step
			case stepShowCode:
				refusal = refusedError("showed a second device code")
			case stepOpenURL, stepPaste, stepConfirm, stepForm:
				refusal = refusedError(askedFor(ln.Step.Kind))
			}
			if refusal != nil {
				cancel()
			}
		}
		scanErr := events.Err()
		if scanErr != nil && terminal == nil && refusal == nil {
			cancel()
		}
		exitErr := end()
		switch {
		case terminal != nil && terminal.Kind == stepFailed:
			f := terminal.Error
			if f == nil {
				f = &loginFailure{}
			}
			return wrap(failedError(f.Kind, f.Message, flow.VerificationURI, flow.UserCode))
		case terminal != nil:
			return nil
		case errors.Is(wctx.Err(), context.Canceled):
			return wctx.Err()
		case refusal != nil:
			return wrap(refusal)
		case scanErr != nil:
			return wrap(scanErr)
		case exitOK:
			return nil
		}
		err := failure(nil, stderr.Bytes(), exitErr, flow.VerificationURI, flow.UserCode)
		if wctx.Err() != nil {
			err = fmt.Errorf("%w: %w", err, wctx.Err())
		}
		return wrap(err)
	}
	return flow, wait, nil
}

// firstDeviceCode reads lines up to the first usable show_code step, or the
// error that came instead, for at most timeout (MADR 0179 A9.3). The scan runs
// in a goroutine, so a gobble that prints nothing and does not exit cannot hold
// the caller; at the timeout the goroutine is left to end when the caller
// kills the child, and events is not read again.
func firstDeviceCode(events *bufio.Scanner, timeout time.Duration) (provider.DeviceFlow, error) {
	type result struct {
		flow provider.DeviceFlow
		err  error
	}
	done := make(chan result, 1)
	go func() {
		flow, err := scanDeviceCode(events)
		done <- result{flow, err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.flow, r.err
	case <-timer.C:
		return provider.DeviceFlow{}, fmt.Errorf("%w within %s", errNoDeviceCode, timeout)
	}
}

// scanDeviceCode is firstDeviceCode's read (MADR 0179 A11.2): a loop over two
// states, before the method line and after it, which returns the first valid
// show_code step as the flow, or the error that ended the read. Retired events,
// lines that are not JSON, and steps it does not know are skipped.
func scanDeviceCode(events *bufio.Scanner) (provider.DeviceFlow, error) {
	sawMethod := false
	for events.Scan() {
		var ln loginLine
		if json.Unmarshal(events.Bytes(), &ln) != nil {
			continue
		}
		switch {
		case ln.Event == eventMethod && ln.Method != nil:
			if ln.Method.SchemaVersion != authContractSchema {
				return provider.DeviceFlow{}, refusedError(fmt.Sprintf("uses auth-contract schema %d; this daemon reads %d", ln.Method.SchemaVersion, authContractSchema))
			}
			if ln.Method.Kind != methodKindDeviceCode {
				return provider.DeviceFlow{}, refusedError(fmt.Sprintf("offered a %s sign-in, not a device code", ln.Method.Kind))
			}
			sawMethod = true
		case ln.Event == eventStep && ln.Step != nil:
			st := ln.Step
			if st.Kind == stepFailed {
				f := st.Error
				if f == nil {
					f = &loginFailure{}
				}
				return provider.DeviceFlow{}, failedError(f.Kind, f.Message)
			}
			if !sawMethod {
				return provider.DeviceFlow{}, refusedError("printed a step before its method")
			}
			switch st.Kind {
			case stepShowCode:
				return showCodeFlow(st)
			case stepDone:
				return provider.DeviceFlow{}, refusedError("ended (done) before it showed a device code")
			case stepOpenURL, stepPaste, stepConfirm, stepForm:
				return provider.DeviceFlow{}, refusedError(askedFor(st.Kind))
			case stepWaiting:
				// Shown to a person on the host, not to the phone.
			}
		}
	}
	if err := events.Err(); err != nil {
		return provider.DeviceFlow{}, err
	}
	return provider.DeviceFlow{}, errNoSteps
}

// showCodeFlow is a show_code step as the phone's flow: it needs an absolute
// https URL and a code that is not blank. An expiry in the future is the
// flow's lifetime; a past, absent or unreadable one is 0, so the registry's
// ceiling applies.
func showCodeFlow(st *loginStep) (provider.DeviceFlow, error) {
	u, err := url.Parse(st.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || strings.TrimSpace(st.Code) == "" {
		return provider.DeviceFlow{}, refusedError("gave no usable URL or code")
	}
	flow := provider.DeviceFlow{VerificationURI: st.URL, UserCode: st.Code}
	if t, err := time.Parse(time.RFC3339, st.ExpiresAt); err == nil {
		flow.ExpiresIn = max(0, int(time.Until(t).Seconds()))
	}
	return flow, nil
}

// askedFor is the E-refused text for a step that asks something of a person.
func askedFor(kind string) string {
	return "asked for " + kind + ", which the phone cannot answer here"
}

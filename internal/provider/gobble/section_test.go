package gobble

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/appdirs"
	"github.com/maccavelli/magic-cli-remote/internal/config"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent"
	"github.com/maccavelli/magic-cli-remote/internal/provider/acpagent/acptest"
)

const timeoutKey = "providers.gobble.permission_timeout_seconds"

// MADR 0257 T1: a gobble prompt waits until it is answered, so the default is 0.
func TestGobbleDefaultWaitsForever(t *testing.T) {
	sec := defaultSection()
	if sec.PermissionTimeoutSeconds != 0 {
		t.Errorf("[T1,L8] default permission_timeout_seconds = %d, want 0", sec.PermissionTimeoutSeconds)
	}
	if got := sec.providerConfig().PermissionTimeout; got != 0 {
		t.Errorf("[T1,L8] the provider's PermissionTimeout = %v, want 0", got)
	}
}

// warnings collects the log records a test's provider writes.
type warnings struct {
	mu   sync.Mutex
	msgs []string
}

func (w *warnings) Enabled(context.Context, slog.Level) bool { return true }
func (w *warnings) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool { b.WriteString(" " + a.Key + "=" + a.Value.String()); return true })
	w.mu.Lock()
	defer w.mu.Unlock()
	w.msgs = append(w.msgs, r.Level.String()+" "+b.String())
	return nil
}
func (w *warnings) WithAttrs([]slog.Attr) slog.Handler { return w }
func (w *warnings) WithGroup(string) slog.Handler      { return w }

// about is the records that name the timeout key.
func (w *warnings) about() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for _, m := range w.msgs {
		if strings.Contains(m, "permission_timeout_seconds") {
			out = append(out, m)
		}
	}
	return out
}

// loadGobble loads a config file holding body with gobble's section.
func loadGobble(t *testing.T, body string) *Section {
	t.Helper()
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "MCREMOTE_") && !strings.HasPrefix(name, "MCREMOTE_PROVIDERS_GOBBLE_") {
			t.Setenv(name, "")
			_ = os.Unsetenv(name)
		}
	}
	dir := filepath.Join(t.TempDir(), "cfg")
	if err := appdirs.EnsurePrivateDir(dir); err != nil {
		t.Fatalf("EnsurePrivateDir: %v", err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(config.LoadOptions{ConfigFile: path, Providers: []config.ProviderSectionSpec{Descriptor().SectionSpec()}})
	if err != nil {
		t.Fatalf("the config does not load: %v", err)
	}
	sec, ok := cfg.Providers.Sections["gobble"].(*Section)
	if !ok {
		t.Fatalf("no gobble section: %v", cfg.Providers.Sections)
	}
	return sec
}

// MADR 0257 AR5: any value of the key, from the file or the environment, is
// read as 0, with one warning at start naming the key and the record; two
// sessions on the provider add none. A key left out, or set to 0, warns of
// nothing.
func TestGobbleTimeoutReadAsZeroWithOneWarning(t *testing.T) {
	for _, tc := range []struct {
		name, file, env string
		warns           int
	}{
		{"file", "providers:\n  gobble:\n    permission_timeout_seconds: 120\n", "", 1},
		{"environment", "", "300", 1},
		{"file_and_environment", "providers:\n  gobble:\n    permission_timeout_seconds: 120\n", "300", 1},
		{"zero_in_file", "providers:\n  gobble:\n    permission_timeout_seconds: 0\n", "", 0},
		{"absent", "", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.env != "" {
				t.Setenv("MCREMOTE_PROVIDERS_GOBBLE_PERMISSION_TIMEOUT_SECONDS", tc.env)
			}
			sec := loadGobble(t, tc.file)
			if sec.PermissionTimeoutSeconds != 0 {
				t.Fatalf("[AR5,T1,L8] the loaded value = %d, want 0", sec.PermissionTimeoutSeconds)
			}
			if got := sec.providerConfig().PermissionTimeout; got != 0 {
				t.Fatalf("[AR5,T1,L8] the provider's PermissionTimeout = %v, want 0", got)
			}

			w := &warnings{}
			st := newStub(t, stubStatus(sourceAuthJSON, "openai"))
			sec.Bin = st.bin
			p, ok := Descriptor().New(provider.Build{Section: sec, Log: slog.New(w)}).(*acpagent.Provider)
			if !ok {
				t.Fatal("the descriptor built no acpagent provider")
			}
			for range 2 {
				acptest.Start(t, p, acptest.Options{
					AuthMethods: safeAuthMethodIDs(),
					Replies:     map[string]string{"session/new": sessionNew},
				})
			}
			got := w.about()
			if len(got) != tc.warns {
				t.Fatalf("[AR5,T1,L8] %d warnings about the key, want %d: %q", len(got), tc.warns, got)
			}
			if tc.warns == 1 {
				for _, want := range []string{"WARN", timeoutKey, "0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md"} {
					if !strings.Contains(got[0], want) {
						t.Errorf("[AR5] the warning %q lacks %q", got[0], want)
					}
				}
			}
		})
	}
}

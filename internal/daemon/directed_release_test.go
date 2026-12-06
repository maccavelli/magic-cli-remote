package daemon

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/auth"
	"github.com/maccavelli/magic-cli-remote/internal/config"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/codex"
	"github.com/maccavelli/magic-cli-remote/internal/provider/fake"
	"github.com/maccavelli/magic-cli-remote/internal/provider/grok"
	"github.com/maccavelli/magic-cli-remote/internal/provider/kilo"
	"github.com/maccavelli/magic-cli-remote/internal/provider/opencode"
	"github.com/maccavelli/magic-cli-remote/internal/session"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
)

// syncLog is a log sink that is safe for the daemon's concurrent writers.
type syncLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncLog) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncLog) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

const revokedWhileDown = "device-revoked-while-down"

// saveRecords writes session records that are not live, as a fake session's.
func saveRecords(t *testing.T, store *session.Store, records ...session.Record) {
	t.Helper()
	for _, rec := range records {
		rec.Provider, rec.Name, rec.Status = provider.IDFake, rec.ID, "disconnected"
		if err := store.Save(rec); err != nil {
			t.Fatal(err)
		}
	}
}

// TestStartOpensReleasesToMissingDevices: a revocation made while the daemon
// was down only removed the device row, so at start the daemon opens every
// directed release whose target is not in the auth store, keeping its nonce.
// A release to a paired device, a session with an owner, and a session
// written before ownership are left as they are; without the device list
// nothing is opened (MADR 0256 DR18 and DR23, D7 and D9). Each failure names
// its row, as
// go-shared's plant.py reads it.
func TestStartOpensReleasesToMissingDevices(t *testing.T) {
	t.Run("at start", func(t *testing.T) {
		wiretest.Track(t)
		cfg := config.Defaults()
		cfg.DataDir = t.TempDir()
		cfg.Listen.Host = "127.0.0.1"
		cfg.Listen.Port = 0
		cfg.TLS.Mode = config.TLSModeOff
		cfg.TLS = cfg.TLS.Normalized()
		cfg.Auth.RequireClientKey = false
		cfg.Providers.Sections = config.ProviderSections{"fake": &fake.Section{Enabled: true}, "grok": &grok.Section{},
			"opencode": &opencode.Section{}, "codex": &codex.Section{}, "kilo": &kilo.Section{}}

		devices, err := auth.OpenStore(filepath.Join(cfg.DataDir, "devices.json"))
		if err != nil {
			t.Fatal(err)
		}
		paired, _, err := devices.Create("phone-paired")
		if err != nil {
			t.Fatal(err)
		}
		if err := devices.Flush(); err != nil {
			t.Fatal(err)
		}
		store, err := session.OpenStore(cfg.DataDir)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]session.Record{
			"to-missing":         {HandoffNonce: "nonce-missing"},
			"to-paired":          {PendingHandoffTo: paired.ID, HandoffNonce: "nonce-paired"},
			"owned-by-missing":   {OwnerDeviceID: revokedWhileDown},
			"owned-stale-target": {OwnerDeviceID: paired.ID, PendingHandoffTo: revokedWhileDown},
			"before-ownership":   {},
		}
		saveRecords(t, store,
			session.Record{ID: "to-missing", PendingHandoffTo: revokedWhileDown, HandoffNonce: "nonce-missing"},
			session.Record{ID: "to-paired", PendingHandoffTo: paired.ID, HandoffNonce: "nonce-paired"},
			session.Record{ID: "owned-by-missing", OwnerDeviceID: revokedWhileDown},
			// A first touch before MADR 0256 stamped an owner and left the target.
			session.Record{ID: "owned-stale-target", OwnerDeviceID: paired.ID, PendingHandoffTo: revokedWhileDown},
			session.Record{ID: "before-ownership"},
		)

		// The sweep runs before the daemon serves, so a Run whose context is
		// already done has made it by the time it returns.
		log := &syncLog{}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = Run(ctx, Options{Config: cfg, Version: "test", Log: slog.New(slog.NewTextHandler(log, nil))})

		for id, w := range want {
			got, err := store.Get(id)
			if err != nil {
				t.Fatalf("[DR18] %s: %v", id, err)
			}
			if got.OwnerDeviceID != w.OwnerDeviceID || got.PendingHandoffTo != w.PendingHandoffTo || got.HandoffNonce != w.HandoffNonce {
				t.Errorf("[DR18] %s after start: owner %q, pending %q, nonce %q; want owner %q, pending %q, nonce %q", id,
					got.OwnerDeviceID, got.PendingHandoffTo, got.HandoffNonce, w.OwnerDeviceID, w.PendingHandoffTo, w.HandoffNonce)
			}
		}
		if n := strings.Count(log.String(), "directed release opened"); n != 1 {
			t.Errorf("[DR18] %d log lines say a directed release was opened at start, want 1 (to-missing)", n)
		}
	})

	t.Run("without the device list", func(t *testing.T) {
		wiretest.Track(t)
		store, err := session.OpenStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		saveRecords(t, store, session.Record{ID: "to-missing", PendingHandoffTo: revokedWhileDown, HandoffNonce: "n"})
		mgr := session.NewManager(provider.NewRegistry(), store, slog.New(slog.DiscardHandler), nil)
		t.Cleanup(func() { mgr.CloseAll(context.Background()) })
		log := &syncLog{}
		openReleasesToUnpaired(func() ([]auth.Device, error) { return nil, errors.New("device store unreadable") },
			mgr, slog.New(slog.NewTextHandler(log, nil)))
		if got, err := store.Get("to-missing"); err != nil || got.PendingHandoffTo != revokedWhileDown {
			t.Errorf("[DR23] a release with no device list to judge it by: %+v, %v; want it still directed", got, err)
		}
		if !strings.Contains(log.String(), "could not list paired devices") {
			t.Error("[DR23] no warning that the paired devices could not be listed")
		}
	})
}

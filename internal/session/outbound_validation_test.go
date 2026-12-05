package session

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/maccavelli/magic-cli-remote/internal/event"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
)

// badType is an event type the schema does not hold: on send it fails
// (AD52), and the event is still delivered (AD6).
const badType event.Type = "not_in_the_schema"

// sentAndCharged checks that the bad event reached clients and that the
// manager charged its violation to this test.
func sentAndCharged(t *testing.T, site string, rec *seqRecorder, from int) {
	t.Helper()
	waitDeliveries(t, rec, from+1)
	found := false
	for _, ev := range rec.snapshot()[from:] {
		found = found || ev.Type == badType
	}
	if !found {
		t.Errorf("[V2a] %s: the invalid event was not sent", site)
	}
	for _, r := range wire.Violations(t) {
		if r.Edge == wire.Outbound && r.Type == string(badType) && r.Path == "/type" &&
			strings.Contains(r.Rule, "unknown event type") {
			return
		}
	}
	t.Errorf("[V2a] %s: no outbound violation naming the type and field was charged: %v", site, wire.Violations(t))
}

// TestEmitValidatesAgainstSchema is row V2a (AD6): every way the manager
// sends an event (emitEventLocked, emitStoredEvent and the provider pump)
// validates it in a test build, charges the violation to the test that built
// the manager, and still sends the event.
func TestEmitValidatesAgainstSchema(t *testing.T) {
	t.Run("emitEventLocked", func(t *testing.T) {
		wiretest.Track(t)
		wire.ExpectViolations(t)
		rec := &seqRecorder{}
		p := &metadataProvider{}
		reg := provider.NewRegistry()
		reg.Register(p)
		mgr := NewManager(reg, nil, nil, rec.record)
		meta, err := mgr.Create(context.Background(), "metadata", provider.StartOptions{}, "dev-a")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = mgr.Close(context.Background(), meta.ID, "dev-a") })
		from := rec.len()
		mgr.emitEvent(meta.ID, event.Event{Type: badType, SessionID: meta.ID})
		sentAndCharged(t, "emitEventLocked", rec, from)
	})
	t.Run("the provider pump", func(t *testing.T) {
		wiretest.Track(t)
		wire.ExpectViolations(t)
		rec := &seqRecorder{}
		p := &metadataProvider{}
		reg := provider.NewRegistry()
		reg.Register(p)
		mgr := NewManager(reg, nil, nil, rec.record)
		meta, err := mgr.Create(context.Background(), "metadata", provider.StartOptions{}, "dev-a")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = mgr.Close(context.Background(), meta.ID, "dev-a") })
		from := rec.len()
		p.session.events <- event.Event{Type: badType, SessionID: meta.ID}
		sentAndCharged(t, "the provider pump", rec, from)
	})
	t.Run("an event that does not marshal", func(t *testing.T) {
		wiretest.Track(t)
		wire.ExpectViolations(t)
		mgr := NewManager(provider.NewRegistry(), nil, nil, nil)
		nan := math.NaN()
		mgr.checkOutbound(event.Event{Type: event.TypeUsage, Usage: &event.Usage{CostUSD: &nan}})
		got := wire.Violations(t)
		if len(got) != 1 || got[0].Type != string(event.TypeUsage) || !strings.HasPrefix(got[0].Rule, "does not marshal") {
			t.Errorf("[V2a] an event that does not marshal was not charged: %v", got)
		}
	})
	t.Run("emitStoredEvent", func(t *testing.T) {
		wiretest.Track(t)
		wire.ExpectViolations(t)
		mgr, _, rec, _ := newStoredFakeManager(t)
		ctx := context.Background()
		if _, err := mgr.Create(ctx, provider.IDFake, provider.StartOptions{LocalSessionID: "v2a"}, "dev-a"); err != nil {
			t.Fatal(err)
		}
		if err := mgr.Close(ctx, "v2a", "dev-a"); err != nil {
			t.Fatal(err)
		}
		from := rec.len()
		mgr.emitEvent("v2a", event.Event{Type: badType, SessionID: "v2a"})
		sentAndCharged(t, "emitStoredEvent", rec, from)
	})
}

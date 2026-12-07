package ws_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/maccavelli/magic-cli-remote/internal/agenterr"
	"github.com/maccavelli/magic-cli-remote/internal/protocol"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/providerauth"
)

// legacyDevice is a provider whose device sign-in is the legacy
// provider.DeviceAuth hook, as gobble's is (MADR 0179 A11): the start gives
// flow or startErr, and the wait gives waitErr.
type legacyDevice struct {
	authProbeProvider
	flow     provider.DeviceFlow
	startErr error
	waitErr  error
}

func (p *legacyDevice) StartDeviceAuth(context.Context, string, string, map[string]string) (provider.DeviceFlow, func(context.Context) error, error) {
	if p.startErr != nil {
		return provider.DeviceFlow{}, nil, p.startErr
	}
	return p.flow, func(context.Context) error { return p.waitErr }, nil
}

// startLegacyDevice sends provider.start_auth for a legacyDevice and returns
// the first frame of each type in want, in arrival order, within 10 s.
func startLegacyDevice(t *testing.T, p *legacyDevice, want ...string) map[string]protocol.Envelope {
	t.Helper()
	w, _ := startAuthServer(t, []int{1, 2}, p)
	defer w.close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	env, err := protocol.NewEnvelope(protocol.TypeProviderStartAuth, "start-1",
		protocol.StartAuthPayload{ProviderID: string(p.id), UpstreamID: "grok", MethodID: "grok:device"})
	if err != nil {
		t.Fatal(err)
	}
	env.V = protocol.V2
	writeEnv(ctx, t, w.conn, env)
	got := map[string]protocol.Envelope{}
	for len(got) < len(want) {
		fr := readEnv(ctx, t, w.conn)
		for _, typ := range want {
			if fr.Type == typ {
				if _, seen := got[typ]; !seen {
					got[typ] = fr
				}
			}
		}
	}
	return got
}

// GW1: the phone receives the code the provider's start gave, as
// oauth.device_flow with the lifetime left, and no interval; the frames and the
// schema are unchanged by MADR 0179 A11.
func TestLegacyDeviceFlowFrameCarriesTheCode(t *testing.T) {
	p := &legacyDevice{
		authProbeProvider: authProbeProvider{id: "gobble"},
		flow:              provider.DeviceFlow{VerificationURI: "https://example.invalid/device", UserCode: "ABCD-1234", ExpiresIn: 600},
	}
	fr := startLegacyDevice(t, p, protocol.TypeOAuthDeviceFlow)[protocol.TypeOAuthDeviceFlow]
	var got protocol.DeviceFlowPayload
	if err := json.Unmarshal(fr.Payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.ProviderID != "gobble" || got.UpstreamID != "grok" || got.VerificationURI != "https://example.invalid/device" || got.UserCode != "ABCD-1234" || got.FlowID == "" {
		t.Errorf("[GW1] frame = %+v, want the provider, the upstream, the URL and the code", got)
	}
	if got.ExpiresIn <= 0 || got.ExpiresIn > 600 {
		t.Errorf("[GW1] expires_in = %d, want the lifetime left, in (0, 600]", got.ExpiresIn)
	}
	if strings.Contains(string(fr.Payload), `"interval"`) {
		t.Errorf("[GW1] the frame carries an interval: %s", fr.Payload)
	}

	// No lifetime, or one past the registry's ceiling, is the registry's default
	// lifetime: expires_in is never omitted for a flow the registry holds.
	for name, in := range map[string]int{"no lifetime": 0, "past the ceiling": 100000} {
		p = &legacyDevice{
			authProbeProvider: authProbeProvider{id: "gobble"},
			flow:              provider.DeviceFlow{VerificationURI: "https://example.invalid/device", UserCode: "ABCD-1234", ExpiresIn: in},
		}
		fr = startLegacyDevice(t, p, protocol.TypeOAuthDeviceFlow)[protocol.TypeOAuthDeviceFlow]
		var d protocol.DeviceFlowPayload
		if err := json.Unmarshal(fr.Payload, &d); err != nil {
			t.Fatal(err)
		}
		if max := int(providerauth.DefaultTTL.Seconds()); d.ExpiresIn <= 0 || d.ExpiresIn > max {
			t.Errorf("[GW1] %s: expires_in = %d, want the registry's default, in (0, %d]", name, d.ExpiresIn, max)
		}
	}
}

// GW2: a failure after the flow is oauth.device_flow_result with the error
// clipped at 300 bytes and agenterr's kind of that text; a failure at the start
// is an error frame, credential_failed, with the same text.
func TestLegacyDeviceFlowResultCarriesGobblesText(t *testing.T) {
	long := "gobble auth login grok: denied: " + strings.Repeat("the sign-in was refused. ", 20)
	p := &legacyDevice{
		authProbeProvider: authProbeProvider{id: "gobble"},
		flow:              provider.DeviceFlow{VerificationURI: "https://example.invalid/device", UserCode: "ABCD-1234"},
		waitErr:           errors.New(long),
	}
	fr := startLegacyDevice(t, p, protocol.TypeOAuthDeviceFlowResult)[protocol.TypeOAuthDeviceFlowResult]
	var got protocol.DeviceFlowResultPayload
	if err := json.Unmarshal(fr.Payload, &got); err != nil {
		t.Fatal(err)
	}
	if got.OK || got.Error != long[:300]+"…" {
		t.Errorf("[GW2] result ok=%v, error %q, want not ok and the text clipped at 300 bytes with \"…\"", got.OK, got.Error)
	}
	if want := string(agenterr.Present(long, time.Now()).Kind); got.ErrorKind != want {
		t.Errorf("[GW2] error_kind = %q, want agenterr's %q of the text", got.ErrorKind, want)
	}

	const text = "gobble auth login grok: failed: the sign-in could not start"
	p = &legacyDevice{authProbeProvider: authProbeProvider{id: "gobble"}, startErr: errors.New(text)}
	fr = startLegacyDevice(t, p, protocol.TypeError)[protocol.TypeError]
	var ep protocol.ErrorPayload
	if err := json.Unmarshal(fr.Payload, &ep); err != nil {
		t.Fatal(err)
	}
	if ep.Code != protocol.ErrCredentialFailed || ep.Message != text {
		t.Errorf("[GW2] start error = %+v, want credential_failed with %q", ep, text)
	}
}

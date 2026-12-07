package ws_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/maccavelli/magic-cli-remote/internal/auth"
	"github.com/maccavelli/magic-cli-remote/internal/certs"
	"github.com/maccavelli/magic-cli-remote/internal/protocol"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/fake"
	"github.com/maccavelli/magic-cli-remote/internal/session"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
	"github.com/maccavelli/magic-cli-remote/internal/ws"
)

// genClientCert mints a self-signed P-256 client certificate the way the phone
// does, and returns it alongside the SPKI fingerprint the daemon will record.
func genClientCert(t *testing.T) (tls.Certificate, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "mcremote-client"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, certs.SPKIFingerprint(leaf)
}

// newKeyServer builds a server backed by fresh stores, with client-key
// enforcement toggled by requireClientKey.
func newKeyServer(t *testing.T, requireClientKey bool) (*ws.Server, *auth.Store, *auth.PairCodeStore) {
	wiretest.Track(t)
	t.Helper()
	dir := t.TempDir()
	store, err := auth.OpenStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	codes, err := auth.OpenPairCodeStore(filepath.Join(dir, "pair_codes.json"))
	if err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(fake.New())
	mgr := session.NewManager(reg, nil, nil, nil)
	srv := ws.New(ws.Options{
		Store:              store,
		PairCodes:          codes,
		Sessions:           mgr,
		Registry:           reg,
		RequireDeviceToken: true,
		RequireClientKey:   requireClientKey,
		Version:            "test",
	})
	return srv, store, codes
}

// startTLS serves srv over TLS with RequestClientCert, matching the listener.
func startTLS(t *testing.T, srv *ws.Server) *httptest.Server {
	t.Helper()
	ts := httptest.NewUnstartedServer(srv.Handler())
	ts.TLS = &tls.Config{ClientAuth: tls.RequestClientCert}
	ts.StartTLS()
	t.Cleanup(ts.Close)
	return ts
}

// dialWSS opens a wss connection, presenting cert as the client certificate
// when non-nil (nil means "present no client certificate").
func dialWSS(ctx context.Context, t *testing.T, ts *httptest.Server, cert *tls.Certificate) *websocket.Conn {
	t.Helper()
	tlsCfg := ts.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	if cert != nil {
		tlsCfg.Certificates = []tls.Certificate{*cert}
	}
	httpClient := &http.Client{Transport: &http.Transport{TLSClientConfig: tlsCfg}}
	wsURL := "wss" + ts.URL[len("https"):] + "/v1/ws"
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPClient: httpClient})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.Close(websocket.StatusNormalClosure, "") })
	return conn
}

// TestWSClientKeyEnrolAndAuth covers the enforced path end to end: a device
// enrols its key at pair.claim, then authenticates with the matching cert,
// is rejected client_key_mismatch with a different cert, and client_key_required
// with none.
func TestWSClientKeyEnrolAndAuth(t *testing.T) {
	srv, store, codes := newKeyServer(t, true)
	ts := startTLS(t, srv)

	code, err := codes.Create("phone", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cert, wantFP := genClientCert(t)

	// pair.claim over the connection presenting the client key.
	conn := dialWSS(ctx, t, ts, &cert)
	claim, _ := protocol.NewEnvelope(protocol.TypePairClaim, "1", protocol.PairClaimPayload{Wire: stamp(), Code: code.Display})
	writeEnv(ctx, t, conn, claim)
	got := readEnv(ctx, t, conn)
	if got.Type != protocol.TypePairOK {
		t.Fatalf("want pair_ok got %s payload=%s", got.Type, string(got.Payload))
	}
	var ok protocol.PairOKPayload
	if err := json.Unmarshal(got.Payload, &ok); err != nil {
		t.Fatal(err)
	}

	// The key was recorded on the new device record.
	devices, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ClientKeyFP != wantFP {
		t.Fatalf("device key not enrolled: %+v (want fp %s)", devices, wantFP)
	}
	// MADR 0077 D9: pair.claim over a TLS connection presenting a client cert
	// must also capture the raw SPKI, not just its fingerprint.
	if !bytes.Equal(devices[0].ClientKeySPKI, cert.Leaf.RawSubjectPublicKeyInfo) {
		t.Fatalf("device ClientKeySPKI not captured at pair.claim: got %x want %x",
			devices[0].ClientKeySPKI, cert.Leaf.RawSubjectPublicKeyInfo)
	}

	authWith := func(t *testing.T, cert *tls.Certificate) protocol.Envelope {
		conn := dialWSS(ctx, t, ts, cert)
		env, _ := protocol.NewEnvelope(protocol.TypeAuth, "a", protocol.AuthPayload{Wire: stamp(), Token: ok.Token})
		writeEnv(ctx, t, conn, env)
		return readEnv(ctx, t, conn)
	}

	t.Run("matching key authenticates", func(t *testing.T) {
		got := authWith(t, &cert)
		if got.Type != protocol.TypeAuthOK {
			t.Fatalf("want auth_ok got %s payload=%s", got.Type, string(got.Payload))
		}
	})

	t.Run("different key is client_key_mismatch", func(t *testing.T) {
		other, _ := genClientCert(t)
		got := authWith(t, &other)
		assertAuthErrorCode(t, got, "client_key_mismatch")
	})

	t.Run("no key is client_key_required", func(t *testing.T) {
		got := authWith(t, nil)
		assertAuthErrorCode(t, got, "client_key_required")
	})
}

// TestWSPairClaimRevokesSameClientKeyTwin covers MADR 0072 D4: a second
// pair.claim with the same client cert leaves only one device row.
func TestWSPairClaimRevokesSameClientKeyTwin(t *testing.T) {
	srv, store, codes := newKeyServer(t, true)
	ts := startTLS(t, srv)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cert, wantFP := genClientCert(t)

	claimOnce := func(t *testing.T) string {
		t.Helper()
		code, err := codes.Create("phone", 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		conn := dialWSS(ctx, t, ts, &cert)
		claim, _ := protocol.NewEnvelope(protocol.TypePairClaim, "1", protocol.PairClaimPayload{Wire: stamp(), Code: code.Display})
		writeEnv(ctx, t, conn, claim)
		got := readEnv(ctx, t, conn)
		if got.Type != protocol.TypePairOK {
			t.Fatalf("want pair_ok got %s payload=%s", got.Type, string(got.Payload))
		}
		var ok protocol.PairOKPayload
		if err := json.Unmarshal(got.Payload, &ok); err != nil {
			t.Fatal(err)
		}
		_ = conn.Close(websocket.StatusNormalClosure, "")
		return ok.DeviceID
	}

	first := claimOnce(t)
	second := claimOnce(t)
	if first == second {
		t.Fatal("expected a new device id on re-pair")
	}
	devices, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 {
		t.Fatalf("devices=%+v want single twin after re-pair", devices)
	}
	if devices[0].ID != second || devices[0].ClientKeyFP != wantFP {
		t.Fatalf("surviving device=%+v want id=%s fp=%s", devices[0], second, wantFP)
	}
}

// TestWSClientKeyEnforcementOff confirms a keyless device authenticates by
// token alone while enforcement is off.
func TestWSClientKeyEnforcementOff(t *testing.T) {
	srv, store, _ := newKeyServer(t, false)
	ts := startTLS(t, srv)

	// A legacy device with no recorded client key.
	_, token, err := store.Create("legacy")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Dial presenting no client certificate at all.
	conn := dialWSS(ctx, t, ts, nil)
	env, _ := protocol.NewEnvelope(protocol.TypeAuth, "1", protocol.AuthPayload{Wire: stamp(), Token: token})
	writeEnv(ctx, t, conn, env)
	got := readEnv(ctx, t, conn)
	if got.Type != protocol.TypeAuthOK {
		t.Fatalf("want auth_ok got %s payload=%s", got.Type, string(got.Payload))
	}
}

// TestWSClientKeySPKIBackfill covers MADR 0077 D9's self-healing backfill: a
// device enrolled before ClientKeySPKI existed (fingerprint set, SPKI empty —
// the pre-P1 record shape) gets its public key persisted on its next
// successful auth, without forcing a re-pair, and a second successful auth is
// a no-op that leaves the persisted value unchanged.
func TestWSClientKeySPKIBackfill(t *testing.T) {
	srv, store, _ := newKeyServer(t, true)
	ts := startTLS(t, srv)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cert, fp := genClientCert(t)
	dev, token, err := store.CreateWithClientKey("legacy-phone", fp, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(dev.ClientKeySPKI) != 0 {
		t.Fatalf("fixture device must start with no persisted SPKI, got %x", dev.ClientKeySPKI)
	}

	authWith := func(t *testing.T) protocol.Envelope {
		conn := dialWSS(ctx, t, ts, &cert)
		env, _ := protocol.NewEnvelope(protocol.TypeAuth, "a", protocol.AuthPayload{Wire: stamp(), Token: token})
		writeEnv(ctx, t, conn, env)
		return readEnv(ctx, t, conn)
	}

	if got := authWith(t); got.Type != protocol.TypeAuthOK {
		t.Fatalf("first auth: want auth_ok got %s payload=%s", got.Type, string(got.Payload))
	}
	devices, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || !bytes.Equal(devices[0].ClientKeySPKI, cert.Leaf.RawSubjectPublicKeyInfo) {
		t.Fatalf("backfill after first auth: got %x want %x", devices[0].ClientKeySPKI, cert.Leaf.RawSubjectPublicKeyInfo)
	}
	backfilled := devices[0].ClientKeySPKI

	if got := authWith(t); got.Type != protocol.TypeAuthOK {
		t.Fatalf("second auth: want auth_ok got %s payload=%s", got.Type, string(got.Payload))
	}
	devices, err = store.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || !bytes.Equal(devices[0].ClientKeySPKI, backfilled) {
		t.Fatalf("second auth must be a no-op: got %x want unchanged %x", devices[0].ClientKeySPKI, backfilled)
	}
}

func assertAuthErrorCode(t *testing.T, env protocol.Envelope, wantCode string) {
	t.Helper()
	if env.Type != protocol.TypeAuthError {
		t.Fatalf("want auth_error got %s payload=%s", env.Type, string(env.Payload))
	}
	var p protocol.ErrorPayload
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.Code != wantCode {
		t.Fatalf("want code %q got %q", wantCode, p.Code)
	}
}

// TestHelloRequiresClientKey covers the recon-endpoint gap: with client-key
// enforcement on, a valid token alone must not pass /v1/hello — the presented
// client cert must also match the enrolled key. Otherwise a stolen token would
// still leak the Headscale control URL.
func TestHelloRequiresClientKey(t *testing.T) {
	srv, store, _ := newKeyServer(t, true)
	ts := startTLS(t, srv)

	cert, fp := genClientCert(t)
	_, token, err := store.CreateWithClientKey("phone", fp, nil)
	if err != nil {
		t.Fatal(err)
	}

	hello := func(t *testing.T, present *tls.Certificate) int {
		tlsCfg := ts.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		if present != nil {
			tlsCfg.Certificates = []tls.Certificate{*present}
		}
		client := &http.Client{Transport: &http.Transport{TLSClientConfig: tlsCfg}}
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/hello", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}

	t.Run("token without client cert is rejected", func(t *testing.T) {
		if code := hello(t, nil); code != http.StatusUnauthorized {
			t.Fatalf("want 401 with no client cert, got %d", code)
		}
	})
	t.Run("token with wrong client cert is rejected", func(t *testing.T) {
		other, _ := genClientCert(t)
		if code := hello(t, &other); code != http.StatusUnauthorized {
			t.Fatalf("want 401 with wrong client cert, got %d", code)
		}
	})
	t.Run("token with the enrolled client cert is accepted", func(t *testing.T) {
		if code := hello(t, &cert); code != http.StatusOK {
			t.Fatalf("want 200 with enrolled client cert, got %d", code)
		}
	})
}

// syncWriter serialises slog handler writes across connection goroutines.
type syncWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (w *syncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

func (w *syncWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// A key rejection must leave a host-side trace naming the device and both
// fingerprint prefixes (MADR 0066 D8): before this, a phone whose storage
// reset regenerated its key could hammer auth indefinitely with no way for
// the operator to see which side disagreed about what.
func TestWSClientKeyRejectionLogged(t *testing.T) {
	wiretest.Track(t)
	dir := t.TempDir()
	store, err := auth.OpenStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	codes, err := auth.OpenPairCodeStore(filepath.Join(dir, "pair_codes.json"))
	if err != nil {
		t.Fatal(err)
	}
	logBuf := &syncWriter{}
	reg := provider.NewRegistry()
	reg.Register(fake.New())
	mgr := session.NewManager(reg, nil, nil, nil)
	srv := ws.New(ws.Options{
		Store:              store,
		PairCodes:          codes,
		Sessions:           mgr,
		Registry:           reg,
		RequireDeviceToken: true,
		RequireClientKey:   true,
		Version:            "test",
		Log:                slog.New(slog.NewTextHandler(logBuf, nil)),
	})
	ts := startTLS(t, srv)

	code, err := codes.Create("phone", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	certA, fpA := genClientCert(t)
	conn := dialWSS(ctx, t, ts, &certA)
	claim, _ := protocol.NewEnvelope(protocol.TypePairClaim, "1", protocol.PairClaimPayload{Wire: stamp(), Code: code.Display})
	writeEnv(ctx, t, conn, claim)
	got := readEnv(ctx, t, conn)
	if got.Type != protocol.TypePairOK {
		t.Fatalf("want pair_ok got %s payload=%s", got.Type, string(got.Payload))
	}
	var ok protocol.PairOKPayload
	if err := json.Unmarshal(got.Payload, &ok); err != nil {
		t.Fatal(err)
	}

	authWith := func(t *testing.T, cert *tls.Certificate) protocol.Envelope {
		conn := dialWSS(ctx, t, ts, cert)
		env, _ := protocol.NewEnvelope(protocol.TypeAuth, "a", protocol.AuthPayload{Wire: stamp(), Token: ok.Token})
		writeEnv(ctx, t, conn, env)
		return readEnv(ctx, t, conn)
	}

	certB, fpB := genClientCert(t)
	assertAuthErrorCode(t, authWith(t, &certB), "client_key_mismatch")
	assertAuthErrorCode(t, authWith(t, nil), "client_key_required")

	out := logBuf.String()
	for _, want := range []string{
		"client key rejected",
		"reason=mismatch",
		"reason=missing",
		"device_name=phone",
		"enrolled_fp=" + fpA[:12],
		"presented_fp=" + fpB[:12],
		"presented_fp=-",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("log missing %q in:\n%s", want, out)
		}
	}
	// A successful auth logs no rejection: the two rejections above are the
	// only "client key rejected" records.
	if got := strings.Count(out, "client key rejected"); got != 2 {
		t.Errorf("want exactly 2 rejection records, got %d in:\n%s", got, out)
	}
	got = authWith(t, &certA)
	if got.Type != protocol.TypeAuthOK {
		t.Fatalf("want auth_ok got %s payload=%s", got.Type, string(got.Payload))
	}
	if strings.Count(logBuf.String(), "client key rejected") != 2 {
		t.Error("a successful auth must not add a rejection record")
	}
}

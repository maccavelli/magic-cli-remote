package ws_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/maccavelli/magic-cli-remote/internal/auth"
	"github.com/maccavelli/magic-cli-remote/internal/protocol"
	"github.com/maccavelli/magic-cli-remote/internal/provider"
	"github.com/maccavelli/magic-cli-remote/internal/provider/fake"
	"github.com/maccavelli/magic-cli-remote/internal/session"
	"github.com/maccavelli/magic-cli-remote/internal/wire"
	"github.com/maccavelli/magic-cli-remote/internal/wire/wiretest"
	"github.com/maccavelli/magic-cli-remote/internal/ws"
)

// The version match (0251 P9, rows VM1 to VM10): every auth and pair.claim
// carries `wire`, the schema's rev and hash, and the daemon refuses a
// difference with version_mismatch before the token is checked.

const schemaPath = "../../schema/mcremote-wire.schema.json"

// schemaStamp is this tree's rev and hash, read from the schema file, so these
// tests do not depend on the generated constants they check.
func schemaStamp(t *testing.T) protocol.SchemaStamp {
	t.Helper()
	raw, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		ID string `json:"$id"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	rev, err := strconv.Atoi(doc.ID[strings.LastIndex(doc.ID, "/")+1:])
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")))
	return protocol.SchemaStamp{Rev: rev, SchemaSHA256: hex.EncodeToString(sum[:])}
}

// stamp is the wire a current phone sends, for the other ws tests.
func stamp() protocol.SchemaStamp {
	return protocol.SchemaStamp{Rev: wire.SchemaRev, SchemaSHA256: wire.SchemaSHA256}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type versionHost struct {
	url, token string
	codes      *auth.PairCodeStore
	log        *syncBuf
}

// newVersionHost starts a daemon whose own stamp is host (nil: this build's).
func newVersionHost(t *testing.T, host *protocol.SchemaStamp) *versionHost {
	t.Helper()
	wiretest.Track(t)
	wire.ExpectViolations(t) // these tests send frames that lack or break `wire` on purpose
	dir := t.TempDir()
	store, err := auth.OpenStore(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, token, err := store.Create("test")
	if err != nil {
		t.Fatal(err)
	}
	codes, err := auth.OpenPairCodeStore(filepath.Join(dir, "pair_codes.json"))
	if err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	reg.Register(fake.New())
	buf := &syncBuf{}
	srv := ws.New(ws.Options{
		Store:              store,
		PairCodes:          codes,
		Sessions:           session.NewManager(reg, nil, nil, nil),
		Registry:           reg,
		RequireDeviceToken: true,
		Version:            "test",
		ListenAddr:         "127.0.0.1:0",
		Log:                slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})),
		SchemaStamp:        host,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &versionHost{url: "ws" + ts.URL[len("http"):] + "/v1/ws", token: token, codes: codes, log: buf}
}

func (h *versionHost) dial(ctx context.Context, t *testing.T) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(ctx, h.url, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(websocket.StatusNormalClosure, "") })
	return conn
}

// roundTrip sends one raw frame and returns the reply's type, code and message.
func roundTrip(ctx context.Context, t *testing.T, conn *websocket.Conn, frame string) (typ, code, msg string) {
	t.Helper()
	if err := conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatal(err)
	}
	env := readEnv(ctx, t, conn)
	var p struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(env.Payload, &p)
	return env.Type, p.Code, p.Message
}

func authFrame(token, wireJSON, protocols string) string {
	w := ""
	if wireJSON != "" {
		w = `,"wire":` + wireJSON
	}
	return fmt.Sprintf(`{"v":1,"type":"auth","id":"a","payload":{"token":%q,"protocols":%s%s}}`, token, protocols, w)
}

func pairFrame(code, wireJSON string) string {
	w := ""
	if wireJSON != "" {
		w = `,"wire":` + wireJSON
	}
	return fmt.Sprintf(`{"v":1,"type":"pair.claim","id":"p","payload":{"code":%q,"protocols":[2,1]%s}}`, code, w)
}

func wireJSON(rev int, hash string) string {
	return fmt.Sprintf(`{"rev":%d,"schema_sha256":%q}`, rev, hash)
}

// TestVersionMismatchRefused is rows VM2, VM4's side cases, VM7, VM8 and VM9.
func TestVersionMismatchRefused(t *testing.T) {
	cur := schemaStamp(t)
	other := strings.Repeat("ab", 32)
	if other == cur.SchemaSHA256 {
		other = strings.Repeat("cd", 32)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	hostPrefix := cur.SchemaSHA256[:8]

	t.Run("a different hash is refused before the token and is no failed-auth strike", func(t *testing.T) {
		h := newVersionHost(t, nil)
		conn := h.dial(ctx, t)
		want := fmt.Sprintf("version mismatch: phone schema rev %d (%s), host rev %d (%s); update both",
			cur.Rev, other[:8], cur.Rev, hostPrefix)
		// Eleven refusals, one more than maxFailedAuths: a strike would turn the
		// last into rate_limited. A wrong token must not change the answer.
		for i := range 11 {
			tok := h.token
			if i%2 == 1 {
				tok = "wrong-token"
			}
			typ, code, msg := roundTrip(ctx, t, conn, authFrame(tok, wireJSON(cur.Rev, other), "[2,1]"))
			if typ != protocol.TypeError || code != "version_mismatch" || msg != want {
				t.Fatalf("[VM2] attempt %d: got %s %s %q, want error version_mismatch %q", i, typ, code, msg, want)
			}
		}
		// The connection was never authenticated.
		if typ, code, _ := roundTrip(ctx, t, conn, `{"v":1,"type":"ping","id":"x"}`); typ != protocol.TypeError || code != "unauthorized" {
			t.Fatalf("[VM2] after a refusal the connection answers %s %s, want error unauthorized", typ, code)
		}
	})

	sides := []struct {
		name        string
		host, phone protocol.SchemaStamp
		side        string
	}{
		{"lower phone rev", protocol.SchemaStamp{Rev: 5, SchemaSHA256: cur.SchemaSHA256}, protocol.SchemaStamp{Rev: 3, SchemaSHA256: other}, "the phone"},
		{"lower host rev", protocol.SchemaStamp{Rev: 2, SchemaSHA256: cur.SchemaSHA256}, protocol.SchemaStamp{Rev: 4, SchemaSHA256: other}, "the host"},
		{"equal revs", protocol.SchemaStamp{Rev: 3, SchemaSHA256: cur.SchemaSHA256}, protocol.SchemaStamp{Rev: 3, SchemaSHA256: other}, "both"},
	}
	for _, sc := range sides {
		t.Run("[VM2] names the side to update: "+sc.name, func(t *testing.T) {
			h := newVersionHost(t, &sc.host)
			conn := h.dial(ctx, t)
			want := fmt.Sprintf("version mismatch: phone schema rev %d (%s), host rev %d (%s); update %s",
				sc.phone.Rev, other[:8], sc.host.Rev, hostPrefix, sc.side)
			if _, code, msg := roundTrip(ctx, t, conn, authFrame(h.token, wireJSON(sc.phone.Rev, other), "[2,1]")); code != "version_mismatch" || msg != want {
				t.Errorf("[VM2] auth: got %s %q, want version_mismatch %q", code, msg, want)
			}
			typ, code, msg := roundTrip(ctx, t, conn, pairFrame("ABCD-EFGH", wireJSON(sc.phone.Rev, other)))
			if typ != protocol.TypePairError || code != "version_mismatch" || msg != want {
				t.Errorf("[VM2] pair.claim: got %s %s %q, want pair_error version_mismatch %q", typ, code, msg, want)
			}
		})
	}

	// none: an absent, undecodable or invalid wire reads as an absent one and
	// names the phone (VM2, VM7, VM8).
	noneCases := []struct{ name, wire string }{
		{"[VM2] absent", ""},
		{"[VM7] a string", `"nope"`},
		{"[VM7] an array", `[1,2]`},
		{"[VM7] a number for rev", `{"rev":"3","schema_sha256":"` + cur.SchemaSHA256 + `"}`},
		{"[VM8] empty hash", `{"rev":99,"schema_sha256":""}`},
		{"[VM8] no hash", `{"rev":3}`},
		{"[VM8] no rev", `{"schema_sha256":"` + cur.SchemaSHA256 + `"}`},
		{"[VM8] rev 0", wireJSON(0, cur.SchemaSHA256)},
		{"[VM8] short hash", wireJSON(cur.Rev, cur.SchemaSHA256[:63])},
	}
	for _, nc := range noneCases {
		t.Run(nc.name, func(t *testing.T) {
			h := newVersionHost(t, nil)
			conn := h.dial(ctx, t)
			want := fmt.Sprintf("version mismatch: phone schema rev none, host rev %d (%s); update the phone", cur.Rev, hostPrefix)
			typ, code, msg := roundTrip(ctx, t, conn, authFrame(h.token, nc.wire, "[2,1]"))
			if typ != protocol.TypeError || code != "version_mismatch" || msg != want {
				t.Errorf("auth: got %s %s %q, want error version_mismatch %q", typ, code, msg, want)
			}
			typ, code, msg = roundTrip(ctx, t, conn, pairFrame("ABCD-EFGH", nc.wire))
			if typ != protocol.TypePairError || code != "version_mismatch" || msg != want {
				t.Errorf("pair.claim: got %s %s %q, want pair_error version_mismatch %q", typ, code, msg, want)
			}
		})
	}

	t.Run("[VM8] an invalid hash puts no client byte in the message or the log", func(t *testing.T) {
		upper := strings.ToUpper(cur.SchemaSHA256)
		if upper == cur.SchemaSHA256 {
			t.Skip("the hash has no letters to upper-case")
		}
		for _, bad := range []string{strings.Repeat("Z", 64), upper, strings.Repeat("g", 64)} {
			h := newVersionHost(t, nil)
			conn := h.dial(ctx, t)
			for _, frame := range []string{
				authFrame(h.token, wireJSON(31337, bad), "[2,1]"),
				pairFrame("ABCD-EFGH", wireJSON(31337, bad)),
			} {
				_, code, msg := roundTrip(ctx, t, conn, frame)
				if code != "version_mismatch" {
					t.Fatalf("[VM8] %s: code %q", bad[:8], code)
				}
				if strings.Contains(msg, "31337") || strings.Contains(msg, bad[:8]) {
					t.Errorf("[VM8] the message carries client bytes: %q", msg)
				}
			}
			if log := h.log.String(); strings.Contains(log, "31337") || strings.Contains(log, bad[:8]) {
				t.Errorf("[VM8] the daemon's log carries client bytes:\n%s", log)
			}
		}
	})

	t.Run("[VM9] protocols [1] with no wire is refused too", func(t *testing.T) {
		h := newVersionHost(t, nil)
		conn := h.dial(ctx, t)
		typ, code, _ := roundTrip(ctx, t, conn, authFrame(h.token, "", "[1]"))
		if typ != protocol.TypeError || code != "version_mismatch" {
			// [VM9,VM2]: an absent wire is VM2's case as well, so VM2's plant fails this
			// case too, by design (it is the same refusal on another offer).
			t.Errorf("[VM9,VM2] got %s %s, want error version_mismatch", typ, code)
		}
	})

	t.Run("[VM2] an offer with no mutual version stays bad_version", func(t *testing.T) {
		h := newVersionHost(t, nil)
		conn := h.dial(ctx, t)
		if _, code, _ := roundTrip(ctx, t, conn, authFrame(h.token, "", "[3]")); code != protocol.ErrBadVersion {
			t.Errorf("[VM2] auth: got %q, want bad_version", code)
		}
		if _, code, _ := roundTrip(ctx, t, conn, strings.Replace(pairFrame("ABCD-EFGH", ""), "[2,1]", "[3]", 1)); code != protocol.ErrBadVersion {
			t.Errorf("[VM2] pair.claim: got %q, want bad_version", code)
		}
	})

	t.Run("[VM2] pair.claim keeps its code", func(t *testing.T) {
		h := newVersionHost(t, nil)
		info, err := h.codes.Create("phone", 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		conn := h.dial(ctx, t)
		for _, w := range []string{"", wireJSON(cur.Rev, other)} {
			if typ, code, _ := roundTrip(ctx, t, conn, pairFrame(info.Display, w)); typ != protocol.TypePairError || code != "version_mismatch" {
				t.Fatalf("[VM2] wire %q: got %s %s", w, typ, code)
			}
		}
		typ, code, msg := roundTrip(ctx, t, conn, pairFrame(info.Display, wireJSON(cur.Rev, cur.SchemaSHA256)))
		if typ != protocol.TypePairOK {
			t.Errorf("[VM2] the code was spent by a refused claim: got %s %s %q", typ, code, msg)
		}
	})

	t.Run("[VM12] a type error in another field is bad_payload whatever the key order", func(t *testing.T) {
		h := newVersionHost(t, nil)
		info, err := h.codes.Create("phone", 5*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		conn := h.dial(ctx, t)
		// Eleven refusals, one more than the failed-claim cap: a strike would turn
		// the last into rate_limited.
		for i := range 11 {
			payload := `{"wire":5,"code":123}`
			if i%2 == 1 {
				payload = `{"code":123,"wire":5}`
			}
			frame := fmt.Sprintf(`{"v":1,"type":"pair.claim","id":"p","payload":%s}`, payload)
			if typ, code, _ := roundTrip(ctx, t, conn, frame); typ != protocol.TypePairError || code != "bad_payload" {
				t.Fatalf("[VM12] %s: got %s %s, want pair_error bad_payload", payload, typ, code)
			}
		}
		if typ, code, msg := roundTrip(ctx, t, conn, pairFrame(info.Display, wireJSON(cur.Rev, cur.SchemaSHA256))); typ != protocol.TypePairOK {
			t.Errorf("[VM12] the code did not survive: got %s %s %q", typ, code, msg)
		}
	})

	t.Run("[VM12] a wire key in another case is still wire", func(t *testing.T) {
		h := newVersionHost(t, nil)
		conn := h.dial(ctx, t)
		want := fmt.Sprintf("version mismatch: phone schema rev none, host rev %d (%s); update the phone", cur.Rev, hostPrefix)
		for _, key := range []string{"WIRE", "Wire"} {
			frame := fmt.Sprintf(`{"v":1,"type":"pair.claim","id":"p","payload":{"code":"ABCD-EFGH","protocols":[2,1],%q:5}}`, key)
			typ, code, msg := roundTrip(ctx, t, conn, frame)
			if typ != protocol.TypePairError || code != "version_mismatch" || msg != want {
				t.Errorf("[VM12,VM7] key %s: got %s %s %q, want pair_error version_mismatch %q", key, typ, code, msg, want)
			}
		}
	})

	t.Run("[VM7] a pair.claim payload that is not an object stays bad_payload", func(t *testing.T) {
		h := newVersionHost(t, nil)
		conn := h.dial(ctx, t)
		for _, payload := range []string{`"x"`, `[1]`, `7`} {
			frame := fmt.Sprintf(`{"v":1,"type":"pair.claim","id":"p","payload":%s}`, payload)
			if typ, code, _ := roundTrip(ctx, t, conn, frame); typ != protocol.TypePairError || code != "bad_payload" {
				t.Errorf("[VM7] payload %s: got %s %s, want pair_error bad_payload", payload, typ, code)
			}
		}
	})
}

// TestVersionMatchCaps is row VM3: a matching hash is accepted, and auth_ok
// and pair_ok carry caps.wire with the daemon's rev and hash.
func TestVersionMatchCaps(t *testing.T) {
	cur := schemaStamp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	h := newVersionHost(t, nil)
	conn := h.dial(ctx, t)

	got := readCapsWire(ctx, t, conn, authFrame(h.token, wireJSON(cur.Rev, cur.SchemaSHA256), "[2,1]"), protocol.TypeAuthOK)
	if got != cur {
		t.Errorf("[VM3] auth_ok caps.wire is %+v, want %+v", got, cur)
	}

	info, err := h.codes.Create("phone", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	conn2 := h.dial(ctx, t)
	got = readCapsWire(ctx, t, conn2, pairFrame(info.Display, wireJSON(cur.Rev, cur.SchemaSHA256)), protocol.TypePairOK)
	if got != cur {
		t.Errorf("[VM3] pair_ok caps.wire is %+v, want %+v", got, cur)
	}

	// Rev differs, hash equal: the hash decides (AD117).
	conn3 := h.dial(ctx, t)
	if typ, code, _ := roundTrip(ctx, t, conn3, authFrame(h.token, wireJSON(cur.Rev+7, cur.SchemaSHA256), "[2,1]")); typ != protocol.TypeAuthOK {
		t.Errorf("[VM3] an equal hash with another rev is refused: %s %s", typ, code)
	}
}

func readCapsWire(ctx context.Context, t *testing.T, conn *websocket.Conn, frame, wantType string) protocol.SchemaStamp {
	t.Helper()
	if err := conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatal(err)
	}
	env := readEnv(ctx, t, conn)
	if env.Type != wantType {
		t.Fatalf("[VM3] got %s %s, want %s", env.Type, env.Payload, wantType)
	}
	var p struct {
		Caps struct {
			Wire protocol.SchemaStamp `json:"wire"`
		} `json:"caps"`
	}
	if err := json.Unmarshal(env.Payload, &p); err != nil {
		t.Fatal(err)
	}
	return p.Caps.Wire
}

// TestAuthWithoutWireIsCounted is row VM10: the inbound report counts each
// auth that lacks `wire`, and one that has it adds nothing.
func TestAuthWithoutWireIsCounted(t *testing.T) {
	cur := schemaStamp(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	h := newVersionHost(t, nil)
	conn := h.dial(ctx, t)
	const path = "/payload/wire"
	before := wire.Count(wire.Inbound, "auth", path)
	roundTrip(ctx, t, conn, authFrame(h.token, "", "[2,1]"))
	if got := wire.Count(wire.Inbound, "auth", path); got != before+1 {
		t.Errorf("[VM10] an auth without wire counted %d times at %s, want %d", got-before, path, 1)
	}
	roundTrip(ctx, t, conn, authFrame(h.token, wireJSON(cur.Rev, cur.SchemaSHA256), "[2,1]"))
	if got := wire.Count(wire.Inbound, "auth", path); got != before+1 {
		t.Errorf("[VM10] an auth that carries wire was counted at %s (%d)", path, got-before)
	}
}

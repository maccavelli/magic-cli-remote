# Architecture

magic-cli-remote is a provider-agnostic Go daemon that multiplexes coding-agent CLI sessions and exposes remote control over WebSocket plus JSON to a Flutter phone app.

## Deployment units

| Unit | Role |
| :--- | :--- |
| **mcremote** | Host daemon. Owns providers, sessions, TLS, pairing, and the protocol endpoint. |
| **mcrelay** | Optional public-edge join router. Hosts register; phones join; the edge splices opaque WebSockets. It does not authenticate devices, run agents, or see inner-hop plaintext. |
| **Magic CLI Remote** | Flutter companion. Android is the shipped product APK. Linux desktop is the development target. iOS builds and runs on the simulator. |

Binaries install under `$HOME` (`~/.local/bin` on Unix). The installer never uses root.

## Access paths

The phone selects a path; the daemon does not.

- **Mesh** — Tailscale/Headscale. The phone opens TCP on the host's tailnet address (default port 7531). Headscale coordinates login, keys, IPs, and policy; it does not reverse-proxy mcremote.
- **Relay** — mcrelay when the phone is off-mesh. End-to-end TLS to mcremote; the splice is opaque.
- **LAN / loopback** — development and same-network use.

Pairing QR encodes `mcremote://pair?host=…&code=…&fp=…&mode=…`. After claim, the app stores a durable `mcr_…` token.

## Host daemon

```text
  Flutter app (Android product; Linux desktop for dev)
       │  wss:// (or ws:// offline/dev)
       │  pair QR: mcremote://pair?host=…&code=…&fp=…&mode=…
       ▼
  ┌──────────────── mcremote (host) ────────────────┐
  │  TLS (letsencrypt DNS-01 / selfsigned / off)    │
  │  HTTP: GET /healthz, GET /v1/hello, GET /v1/ws  │
  │  auth (device token + optional client TLS key)  │
  │  session manager + event bus + history ring     │
  │  providers: gobble, grok, opencode, codex,      │
  │             kilo, fake                          │
  │  admin.sock (local Unix, pair-revoke kick)      │
  └───────────┬─────────────┬───────────────────────┘
              │             │ optional outbound
              │             ▼
              │        mcrelay (public edge)
              │        register / join / splice
              ▼
     agent engines (shared processes where applicable)
       gobble acp · grok agent stdio · opencode acp (+ serve --stdio) · codex app-server · kilo serve
```

HTTP surface:

| Endpoint | Auth | Purpose |
| :--- | :--- | :--- |
| `GET /healthz` | none | Liveness |
| `GET /v1/hello` | device token (and client key when required) | Capability probe; reports `protocols: [1, 2]` |
| `GET /v1/ws` | device token after upgrade | Protocol v1/v2 control plane |

TLS modes: Let's Encrypt (DNS-01 on mcremote; HTTP-01 or DNS-01 on mcrelay), file certs, self-signed, or off behind an external terminator. Client frames are capped at 1 MiB serialized UTF-8 JSON.

A local Unix admin socket lives under the runtime directory. `pair revoke` uses it to kick live WebSocket clients.

## Protocol

The same `GET /v1/ws` endpoint serves both versions. Every connection starts as
protocol v1. A client may offer `protocols` on `auth` or `pair.claim`; the server
picks the highest mutual version. Absent an offer, the client stays v1.

v2 is a delta over [protocol-v1.md](guides/protocol-v1.md). Envelope format, message types, auth model, and error codes stay the same. v2 adds:

- a capability block on `auth_ok.caps` (read deadline, ping cadence, resume window, history ring, frame cap, epoch, optional Codex surface)
- WebSocket-ping liveness with a pong-extended deadline
- connection replacement (close code `4001` on a newer login)
- gap signalling (`first_seq` / `latest_seq` / `epoch`)
- reconnect resume (`resume_token` + `auth.resume`)

Full contract: [protocol-v2.md](guides/protocol-v2.md).

Sessions are owned by the device that created them. Handoff is `session.release` then `session.claim` (optional `to_device_id`).

`schema/mcremote-wire.schema.json` (JSON Schema 2020-12) describes the wire. Its struct definitions are extracted from
the Go types: `event.Event` and every `…Payload` in `internal/protocol`. Each event type has a variant, and each
variant carries its delivery, retention and merge rule as `x-mcr-*` keywords, and the reason for them as its
`description`. `scripts/wiregen.py` generates `internal/event/semantics_gen.go` from the variants; `IsControl` and
`ClassOf` read that table, and `make wiregen-check-go` fails when it is stale. The struct definitions still come from
Go: the tests in `internal/wire` fail when the schema stops matching the Go types, the delivery and retention frozen in
`testdata/wire-semantics-p1.json`, or the op oracle in `testdata/wire-ops.json`
([0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)).

The schema also holds the sign-in contract's types as `authcontract.*` defs. They are not extracted from Go: the
generator imports them from the pinned `authcontract` module (the one SDK package the daemon may import for sign-in
types, `internal/provider/grok/sdk_boundary_test.go` names where), copies that module's golden vectors, and emits the
phone's `AuthContract*` Dart types into `wire_gen.dart`; the Go side uses the module's own types, and no Go struct is
generated for them. Nothing on the wire carries them yet.

The generator also writes `internal/wire/validate_gen.go`: a checker per schema definition, which `internal/wire`'s
`ValidateEvent` and `Validate` run in either direction (on send an open, agent-relayed enum must hold a listed
value; on receipt it may hold any; the event `type` and the daemon-defined enums, `plan_kind` among them, are closed
in both directions). `testdata/wire-corpus/` holds what the real producers emit: `acpagent` (through gobble's Spec
for the 0.12.0 capture), `codex`, `httpagent` and the session manager, each case marked as capture- or input-driven, with
ids, paths and times scrubbed. Every corpus frame validates and encodes back to its own bytes. A variant's `required`
list holds the fields whose Go tag has neither `omitempty` nor `omitzero` and that every corpus frame of the type
carries: the tags decide what is optional, and the corpus confirms what is present.

For the phone, the generator writes `apps/mobile/lib/data/protocol/wire_gen.dart`: a sealed `WireEvent` with a
class per event type (a type the build does not know is no event: `WireEvent.fromWire` gives null, and the app drops
the frame, counted by the schema check), every enum as `String` constants (the agent-relayed ones open on receipt),
a JSON decoder that keeps each number's text and each object's key order, an encoder that writes
Go's wire form (keys in each def's `x-mcr-order`, Go's string escapes), and `toSessionEvent()` for today's
`SessionEvent`. Every corpus frame round-trips through it byte for byte, and its `toSessionEvent()` equals
`SessionEvent.fromJson` field for field (`apps/mobile/test/wire_corpus_test.dart`, `wire_gen_parity_test.dart`).
The app decodes each frame with that decoder (`lib/data/protocol/wire_frames.dart`, `decodeFrame`), so an
event keeps its numbers' received text. Its four event call sites read events through `sessionEventFromWire`:
every type the schema knows through the generated parser, which never throws on receipt. A type the build does
not know, and a frame the exact-text decoder refuses, go through the hand-written `SessionEvent.fromJson`, which
also serves as the parity oracle until a later record retires it. The generated `wireOps`, `wireKeys` and
`wireBatchable` tables are checked against the reducer for every type (`wire_tables_test.dart`), and the batching
layer reads `wireBatchable`. `testdata/wire-ops.json` cites the reducer line behind each type's op; after editing
the reducer, `python3 scripts/recite_wire_ops.py` moves the cites.

Each session also holds a keyed state (`internal/wire/state.go`, 0251 P10): the current snapshot of every keyed
event type, with its `seq` as the version, updated where the session manager stamps `seq` and never evicted with the
history ring. A type is keyed when its `x-mcr-op` is `replace` or `set`, or an `upsert` with no key path; an
`x-mcr-op-when` field (`identified_plan`'s `plan_removed`) changes the op while it is true. The state is saved in
`history.json` beside the events, with the schema's revision and hash; a file with another stamp is set aside on load.
The fold itself (which types are keyed, the key, the op and the merge of an upsert) is generated from the schema into
`internal/wire/fold_gen.go` and the tail of `wire_gen.dart`, and `state.go` and `apps/mobile/lib/data/protocol/wire_state.dart`
hold the slots around it. Each corpus case's `state.json` is the Go fold of its `events.jsonl`, and
`testdata/wire-fold-vectors.json` holds the edge cases (the first upsert, empty values, removal, a key other than `plan_id`
and an absent key, an upsert replacing a field whole); both languages must produce them byte for byte (`TestCorpusFold`,
`TestFoldVectors`, `wire_corpus_test.dart`, `wire_fold_vectors_test.dart`). Nothing sends the state on the wire yet.

The generated file also holds a type for every protocol payload and the `wirePayloadReaders` registry;
no app reader uses them yet, and each moves with the feature that reads it. `testdata/wire-payloads/`
holds one Go-written value of each of the 84 payload types (every field set, scrubbed), which the Dart
types round-trip byte for byte and compare with the hand-written classes.

## Providers

Registered adapters: **gobble**, **grok**, **opencode**, **codex**, **kilo**, and **fake**
(tests). Each talks to a host-side engine process: an ACP agent over stdio
per session (gobble's `gobble acp`, grok, and OpenCode's `opencode acp`), `codex app-server`, or
`kilo serve`. OpenCode adds a control plane, `opencode serve --stdio`, for what
ACP lacks. Missing binaries for enabled providers mark those engines not ready;
the daemon still starts.

The phone drives session lifecycle (`session.create`, prompt, cancel, mode/model,
permission answers) over the WebSocket. Host `~/.codex` and peer CLI configs are
inherited by those engines, not isolated by mcremote.

## Receipts

Signed receipts are opt-in (`receipts.enabled: false` by default). Matching
permission decisions append a JWS compact Statement to
`<data_dir>/receipts/<device_id>.jsonl`, hash-chained per device. The phone
re-verifies its own chain on device. Guide: [receipts.md](guides/receipts.md).

## Configuration and paths

Linux and macOS use XDG (`~/.config/mcremote`, `~/.local/share/mcremote`, …).
Windows uses Known Folders (`%AppData%\mcremote` for config,
`%LocalAppData%\mcremote` for the rest). Inspect with `mcremote paths`.
Precedence: CLI flags, `MCREMOTE_*` environment, `config.yaml`, built-in
defaults. mcrelay uses the same layout under the `mcrelay` leaf and `MCRELAY_*`.

Guides: [config.md](guides/config.md), [config-mcrelay.md](guides/config-mcrelay.md).

## Services

`mcremote setup-service` and `mcrelay setup-service` install a user unit:

- Linux: systemd `--user` (optional lingering so the daemon survives logout), or a runit, s6 or OpenRC service where the host has no systemd
- macOS: LaunchAgent for the login session
- Windows: Task Scheduler at-logon task, LeastPrivilege

Everything stays under the installing user's home. Privileged ports 80/443 need a proxy, capabilities, or DNS-01.

## Repository map

```text
cmd/mcremote, cmd/mcrelay
internal/   daemon, ws, session, provider, auth, relay, receipt, admin, …
apps/mobile Flutter companion
configs/    example YAML
deploy/     systemd and launchd unit examples
docs/       this tree
schema/     the wire's JSON Schema
testdata/   data the wire schema's tests read
```

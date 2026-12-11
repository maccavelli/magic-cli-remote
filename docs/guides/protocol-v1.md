# mcremote WebSocket protocol v1

Transport: WebSocket at `GET /v1/ws` over TLS (`wss://`) by default  
Encoding: JSON text frames  
Version field: `"v": 1` on every message

Every client-to-daemon WebSocket message is limited to **1 MiB**, measured as
the exact serialized UTF-8 JSON frame. Attachments are base64 inside that JSON
frame, so their encoded data and all envelope fields count toward the limit.
Clients must preflight the complete serialized request before writing it. A
frame over the transport read limit closes the socket before the daemon can
read a request id or return an application error.

The message and event shapes are also described by a JSON Schema,
[`schema/mcremote-wire.schema.json`](../../schema/mcremote-wire.schema.json),
which tests check against the daemon's Go types. Where this guide and the
schema disagree on a field's name, type or omission, the schema is right; the
prose here stays the place for meaning and rules.

Validation against the schema is **open on receipt, closed on send** for the
enums an agent relays (an agent may send a value this build does not list): a
receiver accepts an unlisted value there, and a sender must only send listed
values. The event `type` and every daemon-defined enum (`plan_kind` among them)
are closed in both directions: an unknown event type or `plan_kind` is a
violation, and the phone drops an event of an unknown type before the reducer.
The phone and the daemon are expected to run the same schema. Nothing is
refused for its shape alone:

- **Requests the daemon receives** are checked against the def the schema's
  `x-mcr-request` names for their `type`, and the envelope against its own def.
  A violation is counted by shape: an unknown key under its parent path, a
  `type` with no request def under `(unmapped)`, and at most 256 keys per edge
  before `(overflow)`. A request logs at most one warning, for its first
  violation whose key has not logged in the last minute. The request is
  handled exactly as before.
- **Events the daemon sends** are checked only in a debug build (`make debug`),
  which logs a violation at error and still sends the event. A release build
  does not check them.
- **`history.json`**: its events are not checked against the schema when it
  loads. The file carries the schema stamp it was written under, and a file
  with another stamp, or none, is set aside instead of read (see Durable
  transcript below).
- **The phone**, in debug and profile builds, checks each event and each
  payload whose `type` the schema's `x-mcr-response` names. It counts
  violations per type and path and shows the total on the Recent errors
  screen; it never drops or refuses a frame for this. A release build does not
  check.

## Transport security (TLS)

The daemon terminates TLS itself, in one of two certificate modes. **The `mode`
param in the pair URI tells the client which one is in force** — the client
never needs to be configured separately.

**`letsencrypt` mode** (default once a domain and ACME email are configured):
the daemon obtains a publicly trusted certificate from an ACME CA using the
DNS-01 challenge, and the pair URI advertises the certificate's DNS name. The
client validates with the ordinary platform trust store, including hostname
verification.

The pair URI *also* carries an `fp`, and in this mode it is an **alternative**
to chain validation, not a replacement for it — accept a certificate that
validates **or** matches the pin. The pin exists for one specific situation: if
ACME issuance fails (undelegated zone, expired Route 53 credential, rate limit,
no network at boot) the daemon does not refuse to start — it falls back to its
self-signed identity. A client with no pin would then reject that certificate
permanently, turning every recoverable issuance failure into a forced re-pair.

Consequently the `fp` advertised in `letsencrypt` mode is the **self-signed
fallback leaf**, not the ACME leaf. That is deliberate: while ACME is healthy
the chain validates and the pin is never consulted, and when ACME fails the pin
is the only thing that gets an already-paired phone connected. It also means a
client must never treat this pin as exclusive — doing so would reject the
perfectly good ACME certificate. Because the rule is *or* rather than *and*, the
~60-day renewal that once argued against pinning here is a non-issue: a stale
pin is never load-bearing.

**`selfsigned` mode** (fallback, and what bare mesh IPs require): the daemon
generates a **self-signed P-256 ECDSA certificate** into the data dir
(`tls.crt` / `tls.key`, mode `0600`) and reuses it on every subsequent run,
regenerating only within 30 days of expiry. SANs cover the machine hostname,
`localhost`, loopback, and every non-link-local interface address, which is
what makes it valid for LAN and mesh (Tailscale `100.64.0.0/10`) addresses. It
is a plain server-auth leaf — `IsCA: false`, no `keyCertSign` — so installing it
in a system or browser trust store to make `curl` work grants trust for its own
SANs and nothing else.

There is no CA to trust in that mode, so clients authenticate the daemon by
**pinning the certificate's SHA-256 fingerprint**, distributed out-of-band by
the same pair QR that carries the pair code:

```text
mcremote://pair?host=wss%3A%2F%2F100.x.y.z%3A7531&code=K7M29X4P&fp=<fingerprint>&mode=selfsigned
```

| param | meaning |
|-------|---------|
| `host` | `host:port`, optionally prefixed `wss://` (TLS) or `ws://` (plaintext). A bare host means "client default", which is TLS. |
| `fp` | SHA-256 of a leaf certificate DER, unpadded **base64url** (43 chars). Present in **both** TLS modes; absent only when TLS is disabled (`ws://` host). |
| `mode` | `selfsigned`, `letsencrypt` or `off`. Selects the certificate acceptance rule below. |

`fp` is also accepted as hex or colon-hex with an optional `sha256:` prefix, so
`openssl x509 -fingerprint -sha256` output can be pasted verbatim; it is
normalised to base64url on the wire.

**Certificate acceptance, by mode**

| `mode` | rule | trust set |
|---|---|---|
| `selfsigned` | fingerprint only — the platform trust store is not consulted | exactly this one certificate |
| `letsencrypt` | valid chain **or** fingerprint match | public CAs for that name ∪ this one certificate |
| `off` | no TLS | — |

`mode` is optional for backwards compatibility. A client that receives a pair
URI with no `mode` must fall back to the pre-`mode` behaviour: treat a present
`fp` as `selfsigned` and an absent one as `off`. An **unrecognised** `mode` must
fail closed — it selects a trust rule, and guessing at one is exactly the wrong
instinct.

**Client obligations**

- Pin `fp` for the identity it was scanned with, and persist it as securely as
  the device token so reconnects and process-death recovery still pin.
- In `selfsigned` mode, accept the peer certificate **iff** its SHA-256 equals
  the pinned value. Verification must not be delegated to the platform trust
  store: a pinned connection has to reject a publicly-trusted certificate just
  as firmly as an unknown self-signed one.
- In `letsencrypt` mode, attempt platform validation (with hostname
  verification) first and consult the pin only if that fails. Do not require
  both: the ACME certificate will not match the pin, and the fallback
  certificate will not chain.
- On failure of every applicable rule, fail closed and permanently — error code
  `cert_mismatch` (`selfsigned`) or `cert_unpinned` (`letsencrypt`). Do not
  retry, do not prompt to continue, do not fall back to plaintext. The remedy is
  fixing the server certificate or re-pairing, never disabling verification.
- Note that a daemon offline for more than 90 days returns with an expired ACME
  certificate; in `letsencrypt` mode the fallback pin covers exactly that gap
  until it renews.

**Plaintext opt-out.** `tls.mode: off` (or `mcremote serve --tls=false`)
serves plain `http://` / `ws://` for deployments that terminate TLS elsewhere.
The daemon logs a warning, the pair URI is then emitted with an explicit
`ws://` host, `mode=off` and no `fp`, and clients must treat that combination as
the only thing that permits an unpinned connection. Clients must preserve this
explicit transport intent or reject it; they must never reinterpret it as TLS.
Android clients reject `mode=off` by platform policy before any credential,
pin, relay, socket, or health-check mutation.

## Envelope

```json
{
  "v": 1,
  "type": "<message_type>",
  "id": "<client-request-id>",
  "payload": { }
}
```

- Client requests should set `id`; server echoes it on responses.
- Server pushes (`event`) may omit `id`.
- **`v` must be `1`.** Other values yield `bad_version`.
- **Idempotent mutations (MADR 0056 H-2b):** for `session.create`,
  `session.prompt`, `session.close`, `session.delete`, `session.rename`,
  `session.fork`, and `session.set_collaboration_mode`, the daemon keys a short-lived ledger by
  `(device_id, request id)`. A second request with the same `id` while the first
  is in flight waits for it; after success, a retry **replays the same response
  frame** and does not re-run the provider. Clients that time out should retry
  once with the **same** `id` (the Android client does this for those types).
  Failed attempts are not replayed; a new execute is allowed.
- **Outbound frames** are capped at 1 MiB; oversize responses are not enqueued.
- **`v` may exceed 1 only after negotiation** — see
  [protocol-v2.md](protocol-v2.md) (MADR 0068). A v1-only peer never sees
  this.

## Connection lifecycle (v1, as shipped)

Documented retroactively (0068 P0 / A1 T5) — this section describes the
behaviour v1 daemons and clients have always had:

- **Read deadline.** After auth, the daemon closes a connection that sends
  no data frame for `limits.ws_read_deadline_seconds` (default 120 s, at
  least 15). Before auth there is an absolute 30 s window to send `auth` or
  `pair.claim`.
- **Only data frames reset the deadline.** WebSocket-level ping/pong control
  frames do **not** reset it (they are consumed inside the read loop). The
  app-level `{"type":"ping"}` message is the liveness contract; the shipped
  clients send it every 10 s (MADR 0063). The daemon never sends pings.
- **Connection replacement.** A successful `auth` closes the device's older
  authenticated sockets with close code **4001 `replaced`**, on v1 as on v2
  ([protocol-v2.md](protocol-v2.md), P2). A client receiving 4001 must not
  auto-reconnect. Not applied when device tokens are off. Capacity is a flat
  pool (`max_ws_clients`, default 8) and only unauthenticated sockets are
  evicted at capacity.
- **Reconnect = full re-auth.** There is no session resumption; a
  reconnecting client re-authenticates and reconciles via `session.list`,
  `session.history {since_seq}` and `session.pending_asks`. The history ring
  is bounded by **bytes** per session (32 MiB), not by an event count, and
  evicts lowest-value content first — telemetry and tool output before the
  conversation, and a `user_message` only when nothing else is left
  (MADR 0138 Phase 2). Every `session.history_result` carries `first_seq`
  and `latest_seq`, so a `since_seq` below `first_seq` is visible as
  truncation.

## Authentication

Device token is required when `auth.require_device_token` is true (default).
Unauthenticated sockets have **30s** to send `auth` or `pair.claim`.

### Long-lived device token

**First message after connect:**

```json
{ "v": 1, "type": "auth", "id": "1", "payload": { "token": "mcr_..." } }
```

(`token` may also be a top-level field on the envelope.)

**Success:**

```json
{ "v": 1, "type": "auth_ok", "id": "1", "payload": { "device_id": "...", "device_name": "..." } }
```

The `auth_ok` payload may additionally carry `home_dir` (the daemon
user's home directory) and `display_name` (the operator-configured
friendly host name, MADR 0102). Both are optional display aids: older
daemons omit them, and clients must fall back to their own defaults
(the dialled address for `display_name`).

**Failure:**

```json
{ "v": 1, "type": "auth_error", "id": "1", "payload": { "message": "...", "code": "invalid_token" } }
```

`auth_error` codes: `invalid_token`, `auth_failed`, `already_authed`, and — when the client-key
allowlist is enforced (see [Client identity](#client-identity-client-key-allowlist)) —
`client_key_required` (no client certificate was presented) and
`client_key_mismatch` (the presented key is not the one enrolled for this
device). The last two are **permanent**: the remedy is re-pairing the device,
never a retry.

### Short pair code (preferred onboarding)

Host runs `mcremote pair code --name phone` → 8-char code, **5 minute TTL**, one-shot
(hashed in `data_dir/pair_codes.json`). Phone claims before holding a durable token:

```json
{ "v": 1, "type": "pair.claim", "id": "1", "payload": { "code": "K7M29X4P", "name": "optional" } }
```

**Success** (socket is also marked authenticated):

```json
{
  "v": 1,
  "type": "pair_ok",
  "id": "1",
  "payload": {
    "token": "mcr_…",
    "device_id": "…",
    "device_name": "phone"
  }
}
```

`pair_ok` may also carry `display_name` (same meaning as on `auth_ok`).
First enrollment never sees `auth_ok`; clients that show a host label
must read the field here as well.

Client **must store** `token` for reconnects.

`pair_error` codes: `invalid_code`, `expired`, `rate_limited`, `already_authed` (socket
already authenticated), `unavailable` (pairing not configured on this daemon),
`bad_payload` (undecodable payload), `bad_version` (no mutually supported protocol
version; the pair code is not consumed), `create_failed` (device store write failed),
`client_key_required` (enforcement is on but the socket presented no client
certificate — see [Client identity](#client-identity-client-key-allowlist)).

Optional: `Authorization: Bearer <token>` on the HTTP Upgrade request. On success the daemon
sends an `auth_ok` for protocol 1 straight away, because the upgrade carries no `protocols`
list; a client that wants v2 sends `auth` instead (MADR 0201 D9).

**Frame order.** The daemon treats the socket as authenticated as soon as it accepts the token
or pair code, a moment before it queues the `auth_ok` or `pair_ok` that answers the request. A
server push, such as an `event` or `providers.prewarm`, can therefore arrive before that reply.
Match the reply to your request by `id`, and handle a push that arrives first exactly as you
would one that arrives after
([0238-MADR-tolerate-pushes-before-the-auth-reply.md](../decisions/0238-MADR-tolerate-pushes-before-the-auth-reply.md)).
The `auth_ok` or `auth_error` sent after a Bearer upgrade has no `id`; match it by `type`.

Unauthenticated clients may only use HTTP `GET /healthz` (liveness only — `{"ok":true}`), plus WS `auth` / `pair.claim`. `GET /v1/hello` requires a device token.

### Client identity (client-key allowlist)

Beyond the bearer device token, each paired device is bound to a **public key it
proves possession of by completing the TLS handshake** (ADR 0005). The model is
SSH `authorized_keys`, not PKI: **there is no CA and no `ClientCAs` pool**, and
the client certificate's validity/expiry is deliberately ignored — the key is
the identity.

**Fingerprint scheme.** A client key's identity is the unpadded **base64url
SHA-256** of the certificate's `RawSubjectPublicKeyInfo` (the SPKI, 43 chars) —
**not** the certificate DER. The certificate may be regenerated around the same
key without changing identity. Both sides must compute this over the same SPKI
bytes.

**Transport.** The daemon serves with `ClientAuth: RequestClientCert` (REQUEST,
not Require, in both `selfsigned` and `letsencrypt` modes). The handshake
therefore completes even when the client presents no certificate or an
unenrolled one, so rejection is a **typed protocol error** (above) rather than
an opaque TLS alert — which the spike found surfaces on the client only as a
generic read failure. The presented certificate is captured from the connection
but never chain-verified; possession is what the handshake proves.

**Enrolment (`pair.claim`).** The daemon reads the client certificate presented
on the pairing connection, computes its SPKI fingerprint, and records it on the
new device record. No extra field in the `pair.claim` payload is needed — the
key rides the TLS layer. With enforcement on, a `pair.claim` on a connection
that presented no client certificate is rejected `client_key_required`.

**Authentication (`auth`).** After resolving the device by token, the daemon
compares the connection's presented SPKI fingerprint to the one stored for that
device:

| enforcement | stored key | presented key | result |
|---|---|---|---|
| on | any | absent | `auth_error` `client_key_required` |
| on | `X` | `Y ≠ X` (incl. a keyless record, whose empty fingerprint nothing matches) | `auth_error` `client_key_mismatch` |
| on | `X` | `X` | `auth_ok` |
| off | — | — | token alone; a presented key is recorded opportunistically on next pair |

**Enforcement flag.** `auth.require_client_key` (env
`MCREMOTE_AUTH_REQUIRE_CLIENT_KEY`) — **default `true`** (decision D7: the fleet
is a single operator-owned phone, so re-pairing a legacy keyless device is the
accepted cost). When `false`, a device whose record has no key authenticates by
token alone, and a key presented at pair time is still recorded so the fleet can
migrate before enforcement is flipped on.

**Revocation** is deleting the device record (`mcremote pair revoke`), which now
denies transport access rather than merely a bearer secret.

## Client → server

| type | payload | response |
|------|---------|----------|
| `auth` | `{ "token", "wire" }` | `auth_ok` / `auth_error` |
| `pair.claim` | `{ "code", "name?", "wire" }` | `pair_ok` / `pair_error` |
| `session.create` | `{ "provider", "name?", "cwd?", "model?", "thinking_level?", "permission_profile_id?", "approvals_reviewer?", "agent?", "agent_session_id?", "session_id?" }` | `session.created` |
| `session.list` | `{}` | `session.list_result` |
| `session.close` | `{ "session_id" }` | `ok` / `error` |
| `session.delete` | `{ "session_id" }` | `ok` / `error` |
| `session.release` | `{ "session_id", "to_device_id"? }` | `ok` / `error` — hand off to another device; see [Session handoff](#session-handoff-madr-0078) |
| `session.claim` | `{ "session_id" }` | `session.created` / `error` — take a released session |
| `session.prompt` | `{ "session_id", "text", "attachments?" }` | `ok` / `error` (`turn_busy` if a turn is already active) — each attachment is `{ "kind", "mime_type", "data", "filename"? }`; see [Prompt attachments](#prompt-attachments) |
| `session.shell` | `{ "session_id", "command" }` | `ok` / `error` (`shell_disabled`, `invalid_command`, `turn_busy`) — see [Direct shell](#direct-shell) |
| `session.share_state` | `{ "session_id" }` | `session.share_state_result` — see [Session sharing](#session-sharing) |
| `session.share` | `{ "session_id" }` | `session.share_result` / `error` (`share_disabled`) |
| `session.unshare` | `{ "session_id" }` | `ok` / `error` (`share_disabled`) |
| `session.refresh_skills` | `{ "session_id" }` | `ok` / `error` (`instance_busy`) — see [Skills and diagnostics](#skills-and-diagnostics) |
| `workspace.list` | `{ "session_id", "path"? }` | `workspace.list_result` — see [Workspace inspection](#workspace-inspection) |
| `workspace.read` | `{ "session_id", "path" }` | `workspace.read_result` |
| `workspace.search` | `{ "session_id", "kind", "query" }` | `workspace.search_result` |
| `session.set_mode` | `{ "session_id", "mode_id" }` | `ok` / `error` |
| `session.set_config_option` | `{ "session_id", "option_id", "kind", "value" }` | `ok` / `error` |
| `session.cancel` | `{ "session_id" }` | `ok` / `error` |
| `session.history` | `{ "session_id", "since_seq?", "before_seq?", "newest?", "limit?" }` | `session.history_result` |
| `session.pending_asks` | `{}` | `session.pending_asks_result` |
| `permission.respond` | `{ "session_id", "permission_id", "option_id"? , "cancelled"? }` | `ok` / `error` |
| `permission.receipt` | `{ "session_id", "permission_id", "jws" }` | `ok` / `error` — reply to a server-pushed `permission.receipt_request`; see [Signed receipts](#signed-receipts-madr-0077-opt-in) |
| `receipts.list` | `{}` | `receipts.list_result` — this device's OWN receipt chain (MADR 0078); see [Signed receipts](#signed-receipts-madr-0077-opt-in) |
| `devices.list` | `{}` | `devices.list_result` — paired-device roster for picking a handoff target (MADR 0078); `{ devices: [{ device_id, name, self }] }`, identity fields only |
| `question.respond` | `{ "session_id", "question_id", "answers"? , "cancelled"? }` | `ok` / `error` |
| `providers.list` | `{}` | `providers.list_result` |
| `providers.set_prewarm` | `{ "provider_id", "prewarm" }` | `ok` `{ provider_id, prewarm, engine }` / `error` — persist and apply `providers.<id>.prewarm` (MADR 0089 D7). `engine` is `running`, `stopped`, or `stopping_when_idle`. Push `providers.prewarm` with the same body. |
| `models.list` | `{ "provider", "scope?", "model_provider?", "session_id?" }` | `models.list_result` |
| `agents.list` | `{ "provider" }` | `agents.list_result` |
| `agent_sessions.list` | `{ "provider" }` | `agent_sessions.list_result` |
| `codex.threads.read` | `{ "action": "list"/"search"/"sections"/"projects"/"delete_preview", ...bounded filters }` | `codex.threads.read_result` |
| `codex.threads.write` | `{ "action": "rename"/"fork"/"archive"/"unarchive"/"delete"/"move_section"/"assign_project"/section/project action, ...typed fields }` | `codex.threads.write_result` |
| `codex.execution.read` | `{ "action": "terminals"/"output"/"environments"/"environment_status"/"environment_info", "session_id", ...bounded selectors }` | `codex.execution.read_result` |
| `codex.execution.write` | `{ "action": "exec"/"shell"/"spawn"/"write"/"resize"/"stop"/"stop_all"/"select_environment", "session_id", ...typed fields, "confirm"? }` | `codex.execution.write_result` |
| `commands.list` | `{ "provider" }` | `commands.list_result` |
| `session.fork` | `{ "session_id", "message_id?" }` | `session.created` |
| `session.revert` | `{ "session_id", "message_id", "part_id?" }` | `ok` |
| `session.unrevert` | `{ "session_id" }` | `ok` |
| `session.diff` | `{ "session_id", "message_id?" }` | `session.diff_result` |
| `session.rename` | `{ "session_id", "name" }` | `session.rename_result` |
| `session.diagnostics` | `{ "session_id" }` | `session.diagnostics_result` |
| `session.tool_output` | `{ "session_id", "tool_call_id" }` | `session.tool_output_result` |
| `ping` | `{}` | `pong` |

### `session.create` (Phase 2)

```json
{
  "provider": "grok",
  "name": "my task",
  "cwd": "/absolute/path",
  "model": "",
  "thinking_level": "",
  "agent": "",
  "agent_session_id": "",
  "session_id": ""
}
```

- `provider`: `fake`, `gobble`, `grok`, `opencode`, `kilo`, or `codex` (see
  `providers.list` for what the host actually offers — registration does not
  imply the binary is installed)
- `model`: optional agent model for this session. Grok takes a model name
  (`-m` flag); opencode a `provider/model` id (e.g.
  `anthropic/claude-sonnet-4-5`) applied via its ACP "model" config option;
  codex a model name sent on each `turn/start`, so a mid-session change through
  `/model` takes effect from the next turn and keeps the thread. Empty uses the
  provider default. Prefer values from
  `models.list`.
- `thinking_level`: optional reasoning/thinking effort for this session (e.g.
  `low`, `high`). Empty means the provider default. Codex sends it as
  `turn/start.effort` and can change it mid-session via `/thinking`. The ACP
  providers (grok, gobble, OpenCode) send it in `session/new` `_meta` and record
  what the agent applied (MADR 0106); they change it mid-session via
  `/thinking`, OpenCode only while the current model has variants. Prefer values from each
  model's `thinking_levels` on `models.list` (MADR 0052).
- `agent`: optional Kilo agent name (e.g. `build`, `plan`), validated against
  the engine's agents and sent with each prompt. Empty uses the engine
  default. Prefer values from `agents.list`. Ignored by the other providers.
- `agent_session_id`: when set, the provider uses ACP `session/load` to resume
- `session_id`: optional fixed mcremote id when reconnecting a persisted record

Error codes: `bad_payload`, `session_create_failed`.

### `models.list` (interactive picker catalog)

Returns a **shared picker catalog** for one registered provider so clients can
render a full interactive model picker (search, groups, single-select today,
multi-select schema-ready).

**Request:**

```json
{
  "provider": "opencode",
  "scope": "models",
  "model_provider": "anthropic",
  "session_id": ""
}
```

| Request field | Meaning |
|---|---|
| `provider` | Required. A registered **agent** provider id (gobble, grok, opencode, kilo, codex, fake) |
| `scope` | `models` (default) or `providers`. With `providers` the reply enumerates **model** providers (anthropic, openai, …) instead of models — a different axis from `providers.list`, which lists agent CLIs |
| `model_provider` | Narrows a `models` request to one model provider id. Empty means the provider's default set |
| `session_id` | Scopes the catalog to a live session: the models of the provider that session is using, with its current model as `default_ids`. The requesting device must own the session |

**Scoping is not optional politeness.** An unscoped OpenCode catalog is 5,788
models across 172 model providers, which serializes to ~532 KB — over half the
1 MiB protocol frame cap (MADR 0043). The default set is therefore the
model providers the host actually has credentials for; everything else is
reached through the `providers` scope plus `model_provider`.

**Reply** `models.list_result`:

```json
{
  "provider": "opencode",
  "model_provider": "opencode",
  "kind": "single",
  "source": "live",
  "allow_custom": true,
  "default_ids": ["opencode/big-pickle"],
  "min_select": 0,
  "max_select": 1,
  "truncated": false,
  "options": [
    {
      "id": "opencode/big-pickle",
      "label": "Big Pickle",
      "description": "200K context",
      "group": "opencode",
      "enabled": true,
      "meta": { "release_date": "2025-10-17", "status": "active", "context": "200K" }
    }
  ]
}
```

| Field | Meaning |
|-------|---------|
| `kind` | `single` (at most one id) or `multi` (bounded by `min_select` / `max_select`; `max_select` 0 = unlimited on multi) |
| `source` | `live` (engine catalog), `static` (built-in fallback), or `merged` |
| `options[]` | Rows: `id` (value returned to server), `label`, `description?`, `group?`, `enabled?` (omit = true), `meta?`, `thinking_levels?` |
| `default_ids` | Suggested pre-selection (first used for single-select) |
| `allow_custom` | Client may accept free-text ids not in `options` |
| `model_provider` | The scope the daemon actually applied, which may differ from the request (a session-scoped request resolves it from the session) |
| `truncated` | The daemon dropped options to stay inside the frame budget. Clients must say so — a catalog quietly missing rows reads as "my model does not exist" |

**Option `thinking_levels`** (MADR 0052): when a model advertises a reasoning
ladder, each entry is `{ "id", "label?", "description?", "default?" }`, ordered
cheapest-first. Empty/absent means the model has no selectable level (opencode,
and some codex/grok models). Wire values match `session.create.thinking_level`
and `/thinking`.

**Option `meta` keys** used by model catalogs: `release_date` (`YYYY-MM-DD` or
`YYYY-MM`), `status` (`deprecated` ranks last), `context`, and — on `providers`
scope rows — `connected`, `model_count`, `default_model`.

**Ordering.** Options are current-model-first, then newest by `release_date`,
then the engine's own order, with `deprecated` last. Where a provider reports no
dates (grok, codex) the engine order is preserved unchanged rather than
guessed at.

**`scope: "providers"`** returns one row per model provider, grouped `Connected`
then `All providers`. A provider with a single implicit model provider (codex,
grok) returns exactly one option, which is how a client knows to hide its
provider step.

Providers that implement no catalog return an empty list with
`allow_custom: true` so free-text still works. Listing may boot a shared engine
(kilo's HTTP engine, or OpenCode's control plane), or spawn a short-lived agent process (grok)
to read a catalog that exists nowhere else, and is handled off
the WS read loop. Results are cached per provider for 5 minutes and invalidated
on engine restart.

Error codes: `bad_payload` (missing `provider`, or an unrecognised `scope`),
`unknown_provider`, `session_forbidden` (a `session_id` the device does not own).

### `agent_sessions.list` (provider-native resume discovery)

Returns a bounded, metadata-only page of resumable sessions from a provider
that supports discovery. Only codex serves it today. The ACP providers (grok,
gobble, OpenCode) answer `unsupported`, because their lister is on the ACP
session and not on the provider, and kilo answers `agent_sessions_list_failed`.
It does not create a daemon session, copy a
transcript, or change ownership. A client imports a chosen entry only by
sending its `id` as `session.create.agent_session_id`.

**Request:**

```json
{ "provider": "codex" }
```

**Reply** `agent_sessions.list_result`:

```json
{
  "provider": "codex",
  "sessions": [
    {
      "id": "<native session id>",
      "cwd": "/absolute/path",
      "title": "Optional agent title",
      "updated_at": "2026-07-26T20:52:14Z"
    }
  ]
}
```

The result is sent only to the authenticated requesting socket, never pushed
or broadcast. `id`, `cwd`, `title`, and `updated_at` are provider-controlled
metadata and clients must not treat their presence as a successful load.

The list holds only the sessions the requesting device may see
([0256-MADR-send-a-directed-release-only-to-its-target.md](../decisions/0256-MADR-send-a-directed-release-only-to-its-target.md),
D11). An entry that a daemon session of the same provider represents, matched
by its agent session id or a former one, follows that session's audience: its
owner sees it, a session released to one device is listed for that device
only, and a session released to no device in particular is listed for every
device. Another device's session is left out. An entry that no daemon session
represents is listed for every device. When the daemon cannot list its stored
sessions it cannot tell these apart, so it answers `agent_sessions_list_failed`.

Since MADR 0112 A1 each entry may additionally carry `model_id` (the full
`provider/model`), `thinking_level` (the reasoning-effort rung — OpenCode 1.x
called this a model "variant", but every 1.18.21 variant was a reasoning
configuration, so the daemon keeps one vocabulary), `agent`, and `aggregate`. All four are
optional and additive; an older client ignores them.

`aggregate` is **whole-session** accounting as the agent reports it, not the
per-turn figure carried by `usage_update`:

```json
{
  "aggregate": {
    "input": 1200, "output": 340,
    "cache_read": 800,
    "cost_usd": 0.0
  }
}
```

A count of zero is omitted from the object; only `cost_usd` can appear as `0`.

An absent `aggregate` means the agent reported no accounting. A present one
whose fields are zero means a known-free or empty session — clients must render
"unknown" and "free" differently. Negative, NaN and infinite values are dropped
by the daemon rather than forwarded.

Error codes: `bad_payload`, `unknown_provider`, `provider_unavailable`,
`unsupported`, `agent_sessions_list_failed`.

### Codex unified thread browser

Protocol-v2 clients that negotiated Codex surface version 1 may use
`codex.threads.read` and `codex.threads.write`. Each action is checked against
its exact app-server capability; project absence leaves the ordinary ungrouped
thread browser usable, and missing experimental search falls back to a bounded
stable `thread/list` scan labelled `stable_fallback`.

Read results populate exactly one of `threads`, `sections`, `projects`, or
`delete_preview`. Thread pages carry `source`, `limit`, cursors, and `truncated`;
thread rows add native status, archive/pin/section, parent/fork, source, loaded,
and project fields without changing `agent_sessions.list` for other providers.

### Codex execution, terminals, and environments

Protocol-v2 clients that negotiated Codex surface version 1 may use
`codex.execution.read` and `codex.execution.write` (MADR 0109 D10/D11/D36/D37).
Every action is checked against its exact app-server capability, and the
session-scoped actions additionally require session ownership. Environment
reads are host-administration projections: they carry configured ids and
allowed roots, never `exec_server_url`, connect timeouts, or credentials.

Three execution authorities exist and are never interchangeable:

| Action | Authority | Confirmation |
|---|---|---|
| `exec` | argv-only, sandboxed under the session's permission profile | none beyond the profile |
| `shell` | full host access, bypasses the Codex sandbox | `confirm: "run unsandboxed"` on **every** call |
| `spawn` | default-off standalone process, unsandboxed | `confirm: "run unsandboxed"` on **every** call |

`exec` never accepts shell text and `shell` never accepts argv, so neither can
be reached through the other. Confirmation is per invocation and is never
cached against the session. `select_environment` changes which host runs work
and takes `confirm: "change execution environment"`; omit the operation to keep
the current selection and send `disable_environment: true` to clear it.

Terminal output is a sequence-numbered live stream, not session history. The
daemon retains 1 MiB per terminal and pushes `codex.terminal.output` to the
owning device's Codex-surface connections. A client that misses chunks replays
with `codex.execution.read` action `output` and `after_sequence`; the response
sets `sequence_gap: true` when the buffer already dropped that position, which
the client must render as a discontinuity rather than as contiguous output.

Terminals survive phone disconnect and managed-session detach. Explicit stop,
process exit, app-server shutdown, or engine replacement ends them.

Permanent thread deletion requires `confirm:"delete permanently"` after an
explicit descendant preview. Section deletion requires `confirm:"delete
section"` and preserves/unsections members. Project deletion requires
`confirm:"delete project"`; it unassigns members and never deletes threads,
roots, or filesystem contents. Project create/import derive native idempotency
from the request envelope id; the phone cannot choose a second key.

### `projects.list` (engine-known project roots)

Lists the projects or worktrees the provider's engine already knows, so a new
session can be rooted at one without typing an absolute path (MADR 0112 A1).
Provider-scoped, not session-scoped: it answers "where could a session run", so
it works before any session exists.

**Request:**

```json
{"v": 1, "type": "projects.list", "id": "req-1",
 "payload": {"provider": "opencode"}}
```

**Result** (`projects.list_result`):

```json
{
  "provider": "opencode",
  "projects": [
    {
      "id": "6f1a99ba9469e7af88357868381f2480016cf91c",
      "name": "magic-cli-remote",
      "worktree": "/absolute/path/to/worktree"
    }
  ]
}
```

`worktree` is always absolute; `name` falls back to the worktree's base name,
never the full path.

**No provider implements discovery today.** OpenCode moved to ACP, which has no
project catalog, so it answers `unsupported`. Kilo has the catalog interface
but no engine route behind it, so it answers `projects_list_failed`. The
contract stands for a provider that implements it.

Selecting an entry **copies `worktree` into the ordinary `cwd` field** of
`session.create`. It does not bypass the daemon's pinned-CWD validation, and no
session is created by this request. Manual directory entry remains available,
and a provider without project discovery answers `unsupported`.

Error codes: `bad_payload`, `unknown_provider`, `provider_unavailable`,
`unsupported`, `projects_list_failed`.

### `agents.list` (Kilo agent picker catalog)

Same shared picker schema as `models.list`, for Kilo top-level agent names
(`build`, `plan`, and configured visible `primary`/`all` agents) from the
engine `GET /agent` route. Subagents and hidden engine agents are not exposed:
they cannot receive a user turn.

**Request:**

```json
{ "provider": "kilo" }
```

**Reply** `agents.list_result` — same fields as `models.list_result`. Options
are grouped by startable mode (`primary`, `all`) and set `allow_custom: false`.
A raw `session.create.agent` is also validated on the daemon and returns
`bad_agent` when unknown, hidden, or a subagent.

Providers without an agent catalog, which today is every provider but Kilo,
return an empty list with `allow_custom: true`.

Error codes: `bad_payload` (missing `provider`), `unknown_provider`.

### `commands.list` (slash-command catalog)

```json
{ "provider": "opencode", "session_id": "…" }
```

Same shared picker schema as `models.list`. The canonical commands below come
first (`group: "remote"`), followed by the provider's own catalog where it has
one — Kilo maps engine `GET /command`; the ACP providers advertise theirs on the
session's `available_commands` instead. `session_id` is optional: with a live
session the canonical entries are enabled by what that session can actually run;
without it only the ones that work on every session of the provider are enabled,
and the rest carry the reason in their description. Session create also emits
`available_commands` and `remote_commands` so autocomplete works without a
round-trip. Invoking a listed command is done with a normal `session.prompt`
whose text is `/name args…`.

### Canonical slash commands (daemon-interpreted)

A `session.prompt` whose text starts with `/name` is routed by the daemon, not
sent verbatim. The canonical vocabulary (`internal/command`, MADR 0023) is the
same on every provider; how each command is satisfied is not:

| command | effect |
|---|---|
| `/help` | list what this session can run, and why anything else cannot |
| `/plan [off]` | switch to the agent's plan mode; `/plan off` returns to its default mode |
| `/mode [id]` | list the agent's modes, or switch to one |
| `/model [name]` | show or switch the model — in place where the provider can, otherwise by restarting the agent |
| `/thinking [level]` | show or switch the reasoning/thinking effort — next-turn on codex; mid-session on grok; on OpenCode only while the current model has variants |
| `/context` | context-window usage for this session |
| `/compact` | summarise the conversation to reclaim context |
| `/clear` (`/reset`) | clear the conversation and restart the agent |
| `/new [name]` | start another session with the same provider/cwd/model |
| `/sessions` | list your sessions |
| `/goal <objective>` | set an autonomous goal (agents that have one) |
| `/diff` | file changes made in this session |
| `/undo` / `/redo` | revert the last turn / restore it |

Each **daemon-handled** command emits a `notice` and echoes the command as a
`user_message`, since the agent never sees it. A command mapped to the agent's own
(grok answers `/context` with its `/session-info`) is forwarded instead, and the
agent's output is the answer.

Per-provider mechanisms as of this revision:

| command | grok | OpenCode |
|---|---|---|
| `/help` `/clear` `/new` `/sessions` | daemon | daemon |
| `/plan` `/mode` | session mode (`session/set_mode`) | session mode (primary agent) |
| `/model` | in place (`session/set_model`) | in place (the ACP model config option) |
| `/thinking` | in place (`session/set_model` `_meta.reasoningEffort`, MADR 0106) | the effort config option, while the model has variants |
| `/context` | forwarded as `/session-info` | daemon, from tracked usage |
| `/compact` | forwarded to grok's `/compact` | forwarded to OpenCode's `/compact` |
| `/goal` | forwarded to grok's `/goal` | forwarded to OpenCode's `/goal` |
| `/diff` `/undo` `/redo` | **unavailable** over ACP | the control plane (0214 PLAN P6d, P6e) |

Availability is per session, and clients do not have to derive it: the daemon
sends the resolved list as a `remote_commands` event (below). A command an agent
advertises via `available_commands` is not automatically trusted — a provider's
declaration wins, because agents advertise commands their shells only execute in
their own terminal UI.

Any non-canonical `/command` is forwarded when the agent advertised it, and
otherwise reported as unavailable rather than sent as confusing literal text.

### `session.set_mode` (agent operating modes)

```json
{ "session_id": "...", "mode_id": "plan" }
```

Valid ids are the ones the session advertised in its `session_mode` event.
Providers without modes return an error (`session does not support modes`).

How each provider implements a mode (MADR 0022):

| provider | mechanism |
|---|---|
| `grok` | ACP `session/set_mode`; ids `default` and `plan`. Grok honors the call but advertises no modes, so the daemon supplies the list and validates ids. |
| `opencode` | the mode id **is** a primary agent name (`build`, `plan`, …); subsequent prompts run as that agent, so a switch takes effect on the next message. |
| `fake` | echoes the switch back (tests). |

### `session.fork` / `session.revert` / `session.unrevert` / `session.diff`

Session-tree operations (MADR 0020 Sprint 5). Which provider serves which is in the table below the
message table.

| Type | Payload | Reply |
|------|---------|-------|
| `session.fork` | `{ "session_id", "message_id?" }` | `session.created` for the new mcremote session (engine fork + resume) |
| `session.revert` | `{ "session_id", "message_id", "part_id?" }` | `ok` + notice |
| `session.unrevert` | `{ "session_id" }` | `ok` + notice |
| `session.diff` | `{ "session_id", "message_id?" }` | `session.diff_result` `{ "session_id", "summary" }` (+ notice) |

Served per provider (revert and unrevert are one capability, offered together):

| Provider | `session.fork` | `session.revert` / `session.unrevert` | `session.diff` |
|---|---|---|---|
| `fake` | no | yes | yes |
| `gobble` | yes | no | no |
| `grok` | yes | no | no |
| `opencode` | no | yes | yes |
| `codex` | yes | no | yes |
| `kilo` | yes | yes | yes |

A provider that does not serve an operation answers with that operation's own error code,
`session_fork_failed`, `session_revert_failed`, `session_unrevert_failed` or `session_diff_failed`, with the
message "session … does not support …"; it is not `unsupported`. A session id that is not live
answers `session_not_live`, and one the device does not own `session_forbidden`.

Kilo's live SSE `session.diff` events are deliberately not rendered; a client
pulls the diff with `session.diff`.

### `session.rename` and `session.diagnostics`

Both operations are owner-authorized and require a live session. They are
direct responses only: neither enters transcript history nor becomes a pushed
event.

| Type | Payload | Reply |
|------|---------|-------|
| `session.rename` | `{ "session_id", "name" }` | `session.rename_result` `{ "session": Meta }` |
| `session.diagnostics` | `{ "session_id" }` | `session.diagnostics_result` `{ "session_id", "diagnostics" }` |

`name` is trimmed, required, and capped at 256 bytes. The daemon updates its
durable name only after the provider-native rename succeeds. Unsupported
providers return `session_rename_failed` or `session_diagnostics_failed`.
A successful rename sets the session's `name_source` to `user`, so the agent's
generated titles no longer replace it (MADR 0187).

`diagnostics` is intentionally bounded and redacted:

```json
{
  "branch": "feature/parity",
  "default_branch": "main",
  "vcs": { "added": 1, "modified": 2, "deleted": 0, "additions": 14, "deletions": 3 },
  "mcp": [{ "name": "gopls", "state": "connected" }]
}
```

It never includes repository paths or content, patches, URLs, headers, tokens,
OAuth state, command arguments, or arbitrary provider configuration.

### `session.tool_output` (the whole of a cut tool output)

The daemon cuts every provider's `tool_call` / `tool_call_update` to 8,000 bytes
of `text`, and each side of each `diffs` entry likewise, in one place before the
event enters history (MADR 0208 D11). A cut event carries `"truncated": true`.
The daemon keeps the whole text and diffs for the live session, up to 8 MiB per
session with the oldest tool evicted first, and returns them here. Reading is
owner-authorized and does not claim the session; it is a direct response, never
a pushed event.

| Type | Payload | Reply |
|------|---------|-------|
| `session.tool_output` | `{ "session_id", "tool_call_id" }` | `session.tool_output_result` `{ "session_id", "tool_call_id", "text?", "diffs?" }` |

A tool that was never cut, whose output was evicted, or whose session is no
longer live answers `tool_output_not_found`. The whole text is itself bounded at
256 KiB per tool, which is what an adapter hands the daemon.

### `session.close` vs `session.delete`

- `session.close` stops the live session and **keeps** the persisted record, with
  `status` set to `disconnected` and `live: false`. The row stays in
  `session.list_result` so the client can resume it later.
- `session.delete` stops the live session (if any) and **hard-deletes** the record
  from disk. Use this to actually remove a row; a `session.close` alone leaves it
  in the list and it will reappear after a refresh.

Both take `{ "session_id" }` and reply `ok`. Error codes: `bad_payload`,
plus `session_close_failed` / `session_delete_failed`.

### `session.history` (transcript replay)

Requests the buffered event history for a session so a client that (re)connects
mid-conversation can rebuild the transcript.

**Request** (older clients may send only `session_id`):

```json
{
  "session_id": "...",
  "since_seq": 0,
  "before_seq": 0,
  "newest": false,
  "limit": 0
}
```

- `since_seq` (optional, exclusive): only events with `seq` **greater than** this
  value are returned, oldest first. Use `0` or omit for the start of the ring.
  This pages **forward**.
- `before_seq` (optional, exclusive): only events with `seq` **less than** this
  value are returned, and the page is the **newest** such events. This pages
  **backward**, one screen at a time.
- `newest` (optional): return the tail of the ring — the page a chat screen
  opens on. A separate flag rather than a `before_seq` sentinel because `0` is
  a natural "no bound" for a `uint64` and could not be told apart from an
  absent field.
- `since_seq` and `before_seq`/`newest` are **mutually exclusive**. Setting both
  is `bad_payload`: they are different questions about the same ring, and
  answering both would have to pick one silently.
- `limit` (optional): max events in this response. `0` / omitted uses the server
  default (200). The server also clamps to a soft byte budget (~512 KiB) so a
  tool-heavy ring cannot force a multi-megabyte frame. On a backward page the
  budget trims the **oldest** end, so the newest events always survive.

**Reply** `session.history_result`:

```json
{
  "session_id": "...",
  "events": [ { ...domain event... }, … ],
  "truncated": false,
  "next_since_seq": 0,
  "prev_before_seq": 0
}
```

- **Each element of `events` is the identical JSON shape as the `event` field
  inside a live `event` push** (same `type` vocabulary and fields). Clients feed
  them straight back through the same reducer used for live events — the server
  does no server-side coalescing; raw chunks are replayed as emitted and the
  client's reducer coalesces them.
- Events are ordered oldest-first, exactly as emitted.
- Events are ordered oldest-first **within the page**, for a backward page too,
  so one reducer handles both directions.
- When `truncated` is true, more events remain. Forward: re-request with
  `since_seq = next_since_seq`. Backward: re-request with
  `before_seq = prev_before_seq`, until `truncated` is false or
  `prev_before_seq` reaches `first_seq`. A reply carries the cursor for the
  direction it was asked in; the other is omitted.
- The daemon keeps a **byte-bounded per-session ring (32 MiB)** for each live
  session, advertised as `history_budget_bytes` in the v2 capability block. It
  buffers every event kind, including the high-frequency
  `assistant_message_chunk` / `thought_chunk` chunks (replaying them is the
  point). When the budget is exceeded it evicts by content class — telemetry
  (`available_commands`, `notice`, `usage_update`), then progress
  (`tool_call_update`, `thought_chunk`), then content, and anchors
  (`user_message`, `turn_complete`, permission decisions) only when nothing
  else remains. The newest event is never evicted (MADR 0138 Phase 2).
- **Durable transcript (Phase D):** the retained history, bounded by the same
  32 MiB budget, is also written under
  `data_dir/sessions/<id>/history.json` (0600, same uid as the daemon). After a
  session closes or the daemon restarts, `session.history` still returns that
  disk slice for listed (non-deleted) sessions. `session.delete` purges the
  transcript with the session directory. Wire paging caps still apply.
- **Keyed state and the schema stamp (0251 P10):** each session also holds a
  *keyed state*, the current snapshot of every keyed event type (plans,
  modes, commands, sub-agents, goal, usage, capabilities, and the like) with its
  `seq` as the version, beside the ring and never evicted with it. It is saved
  in `history.json` as `state`, next to `events`, `schema_rev` and
  `schema_sha256` (the revision and the SHA-256 of the wire schema the daemon
  was built from). `/clear` empties the state with the transcript, and `seq`
  continues past the cleared events. On load, a file whose `schema_sha256`
  differs from the daemon's, or is missing, is renamed in the session's
  directory to `history.<rev>-<hash8>.json.bak` (`history.unstamped.json.bak`
  with no stamp) and never read again; a name already taken by a backup with
  content is never overwritten (the file takes
  `history.<rev>-<hash8>.<n>.json.bak`), while a 0-byte backup, which a crash
  mid-rename leaves, is renamed over and its name reused; and a
  failed rename, or a backup name that cannot be created, leaves the file,
  saves nothing over it and is tried again at the next load (if the file is
  gone by then, saving works again). The daemon logs one warning naming both stamps, and the
  session starts with an empty transcript and keyed state.
  `seq` continues past the session record's `last_seq`. The first daemon built
  with this change therefore sets aside every transcript saved before it. The
  files stay on disk for recovery by hand. Nothing on the wire changes.
- An **unknown or never-active** session returns
  `{ "session_id", "events": [] }` — an empty list, **not** an error.

Error codes: `bad_payload` (malformed payload only); `session_forbidden` if
another device owns the session.

### `session.pending_asks`

Returns a read-only, owner-scoped snapshot of unresolved `permission_request`
and `question_request` events for live sessions. It does not append history or
broadcast an event. This snapshot is authoritative for pending asks because
the bounded history ring may no longer contain an old request that is still
unresolved.

**Request:** `{}`

**Reply** `session.pending_asks_result`:

```json
{ "events": [ { ...permission_or_question_request_event... } ] }
```

Events use the ordinary live-event shape and are sorted by session id, then
sequence, then request id. Matching resolved events, `turn_complete`, `error`,
session close, and replacement remove an ask from later snapshots.

### Session handoff (MADR 0078)

A session can be handed from one paired device to another via **release +
claim** — both additive verbs; a client that never sends them is unaffected.

- **`session.release`** `{ "session_id", "to_device_id"? }` → `ok`.
  Owner-only. Clears the session's owner so it returns to the unowned,
  claimable state. With `to_device_id`, the release is **targeted**: only
  that device sees and may claim it. Without it, the release is **open**: any
  paired device may claim it, exactly like a legacy unowned session. The
  releasing device drops the session from its own view on receiving `ok`.
  Errors: `session_forbidden` (not the owner), `session_not_live`.
- **`session.claim`** `{ "session_id" }` → `session.created`-shaped `Meta`
  (the claimer now owns it). Errors: `session_not_released` (the session
  still has an owner), `session_forbidden` (a targeted release named a
  different device), `session_not_live`.

The transfer changes only *which device controls* the session — the agent
process is daemon-owned and keeps running across a handoff (a live turn
continues; the new owner sees it via history replay + live events on claim).
A permission pending at handoff stays pending and is answered by the new
owner. A released session appears in the target's (or, for an open release,
every device's) `session.list`, with `owner_device_id` empty and (for a
targeted release) `pending_handoff_to` naming the target.

**Who receives a released session's broadcasts**
([0256-MADR-send-a-directed-release-only-to-its-target.md](../decisions/0256-MADR-send-a-directed-release-only-to-its-target.md)).
The rule that decides `session.list` decides everything else too: live
`event` frames, `codex.terminal.output`, the windows in a resume's `resumed`
block, and `session.pending_asks`.

- A **targeted** release reaches its target only. Nothing sent after the
  `ok` reaches the releasing device or any other device. A frame sent while
  the release was being made may still reach the releasing device.
- An **open** release reaches every paired device, the releasing device
  included.
- Any other device that asks about a targeted release (`session.history`,
  `session.tool_output`, `models.list`, `codex.execution.*`, a prompt, a
  `session.create` naming its id or its `agent_session_id`, or any other
  request that names the session) gets `session_forbidden`, as for a session
  another device owns. It cannot take the session by sending it a request.
- The first request that acts on a released session, sent by the target or,
  for an open release, by any device, is a claim: a prompt, a cancel, a mode
  change, a close, a `session.create` that resumes it, and the like. It
  clears `pending_handoff_to` and, when handoff receipts are on, writes the
  claim receipt, just as `session.claim` does. A read (`session.history`,
  `session.tool_output`, `models.list`, a `codex.execution.*` read) claims
  nothing.
- Revoking the target (`mcremote pair revoke`, `pair prune`, or a re-pair
  with the same client key) turns the targeted release into an open one, so
  no session is stranded with a target that can never claim it. The
  revocation's reply does not wait for this: the release opens moments
  later, once no other request holds the session. A daemon that stops in
  the meantime waits up to 5 seconds for it, and a revocation it hears
  after it has begun stopping opens nothing then. A daemon that was stopped
  when the device was revoked, that could not finish before stopping, or
  that heard the revocation while stopping, does this when it next starts.
  If the daemon cannot read the paired devices at start, it opens
  nothing; if it cannot list the stored sessions, it opens only the live
  ones. Either way it logs a warning, and the next start tries again.

To pick a handoff target, a device reads the fleet roster with
**`devices.list`** `{}` → `devices.list_result` `{ "devices": [{ "device_id",
"name", "self" }] }` — identity fields only, the caller's own row flagged
`self`. This is a fleet roster (any paired device may enumerate its
fleetmates to hand a session to one), unlike `receipts.list` which is strictly
own-device. Errors: `devices_list_failed`.

### `session.prompt` error codes

In addition to `bad_payload` / `session_forbidden` / `session_not_live` /
`session_prompt_failed`:

| code | When |
|---|---|
| `turn_busy` | Queue full or session cannot accept another prompt (`provider.ErrTurnBusy`). On every provider (httpagent: kilo; ACP, `acpagent`: grok, opencode, gobble; and codex), a second prompt while busy is **queued** (FIFO, max 4) and returns `ok` with a notice; `turn_busy` only on overflow. Cancel/close clear the queue. Never auto-dequeues while a permission is pending. |

### Error code reference

Every `code` the daemon can put on an `error`, `auth_error` or `pair_error`
frame. The set is closed and enforced: codes are registered in
`internal/protocol` (`ErrorCodes()`), a test asserts no emit site uses an
unregistered one, and another asserts every registered code appears in this
document. Adding a code fails the build until it is listed here.

Codes are a stable contract — branch on them, not on `message`, which is
human-readable and may change.

Codes that belong to one operation are described with it rather than here:

- [Client → server](#client--server): `instance_busy`, `invalid_command`,
  `share_disabled`, `shell_disabled`;
- [Direct shell](#direct-shell): `session_shell_failed`;
- [Session sharing](#session-sharing): `session_share_failed`;
- [Authoring a skill](#authoring-a-skill): `session_refresh_skills_failed`;
- [Workspace inspection](#workspace-inspection): `invalid_path`, `path_escape`,
  `path_symlink`, `binary_content`, `result_too_large`, `invalid_query`,
  `workspace_failed`;
- [`question.respond`](#questionrespond-multi-question-forms): `question_invalid`;
- [`collaboration_mode` event](#collaboration_mode-event-codex-plandefault):
  `collaboration_mode_unsupported`, `collaboration_mode_invalid`,
  `set_collaboration_mode_failed`.

**Envelope and routing** — possible on any request:

| code | When |
|---|---|
| `bad_json` | The frame is not a decodable JSON envelope. The only code returned with an empty request `id`, because the id could not be parsed either. |
| `bad_version` | Envelope `v` is not the supported protocol version. |
| `version_mismatch` | An `auth` or `pair.claim` whose `wire.schema_sha256` is not the daemon's, or whose `wire` is absent, undecodable or invalid (`schema_sha256` not 64 lower-case hex digits, or `rev` below 1). Answered whatever protocol versions are offered, after `bad_version` and before the token check or the pairing code is spent, and it is no failed-auth strike. The message is `version mismatch: phone schema rev <n> (<8 hex>), host rev <m> (<8 hex>); update <the phone\|the host\|both>`; an absent or unusable `wire` reads `none` and names the phone. Permanent: the phone stops reconnecting. |
| `unauthorized` | Any request other than `auth` / `pair.claim` before the socket authenticated. |
| `unknown_type` | Envelope `type` the daemon does not handle. |
| `bad_payload` | Undecodable payload, a missing required id, or an oversize field (`cwd`, `model`, `thinking_level`, `permission_profile_id`, `approvals_reviewer`, `agent`, `agent_session_id`, or a `name` on rename). `session.create` truncates an oversize `name` to 256 bytes instead. |
| `rate_limited` | Transient throttle — too many failed auth/pair attempts, or too many concurrent async requests on this connection. Back off and retry. |
| `deadline_exceeded` | An async handler hit its per-op server deadline (MADR 0056 H-2a). The client may retry mutating ops **with the same request id**. |
| `retry_no_result` | A retry carrying an already-seen request id matched a completed idempotency entry that captured no response frame, so the daemon cannot replay the original answer (MADR 0095 D6). The operation is **not** known to have failed: reconcile via `session.list` / history rather than assuming either outcome. |

An error frame is never replayed to a retry: a retry with the same request id after any error
runs the request again (MADR 0201 D5). Only a success frame is replayed.

**Provider and catalog lookups** — `models.list`, `agents.list`,
`agent_sessions.list`, `commands.list`:

| code | When |
|---|---|
| `unknown_provider` | Provider id the daemon has not registered. |
| `provider_unavailable` | Registered provider whose engine is not ready (binary missing, failed to boot). |
| `unsupported` | The provider cannot serve this request — e.g. native session discovery on a provider without it. |
| `agent_sessions_list_failed` | The provider-native session listing itself failed, or the daemon could not list its stored sessions to filter it. |
| `projects_list_failed` | The engine project listing itself failed. |

**Session ownership and lifecycle** — these **override** the per-operation code
below on any session-scoped request:

| code | When |
|---|---|
| `session_forbidden` | Another device owns the session — or, on `session.claim`, a targeted release named a different device (MADR 0078). |
| `session_not_live` | The session is missing or no longer live; re-create it via `session.create` before interacting. |
| `session_not_released` | `session.claim` on a session whose owner has not released it (MADR 0078). Not claimable until released. |
| `session_limit` | The daemon's live-session cap is reached. |
| `shutting_down` | The daemon is stopping and accepted no new work. |
| `session_cancel_timeout` | `session.cancel` did not finish within the daemon's bound (10 s). The cancel was issued and may still complete; the connection keeps serving. Re-read the session's state rather than assuming either outcome (MADR 0201 D10). |
| `turn_busy` | A turn is already active — see the table above. Not a generic failure; do not retry blindly. |
| `bad_agent` | The agent name is unknown, hidden, or a subagent that cannot be started top-level. |
| `permission_denied` | An OS-level permission denial (EPERM/EACCES): file modes, a provider sandbox policy, or macOS privacy protection (TCC) blocked the daemon or an agent process (MADR 0069). Not retryable without operator action — a mode change, chmod, or a privacy grant. Also sent by the Codex surface operations when the connection did not negotiate Codex surface version 1, or when the device may not use the named session ([protocol-v2.md](protocol-v2.md)). |
| `persist_failed` | A security-critical durable write failed (create owner stamp or first-touch ownership claim). Fail closed; the mutation did not succeed (MADR 0056 H-4). |
| `session_list_failed` | The durable session store could not be enumerated. The list is incomplete; do not prune local transcripts. |
| `deadline_exceeded` | An async operation hit its server-side deadline and was cancelled (MADR 0056 H-2). Reconcile via `session.list` / history; do not assume success. |

**Per-operation failures** — the fallback when none of the above applies. Each
names the request that produced it: `session_create_failed`,
`session_close_failed`, `session_delete_failed`, `session_release_failed`,
`session_claim_failed`, `session_prompt_failed`,
`session_cancel_failed`, `session_history_failed`, `session_set_mode_failed`,
`session_set_config_failed`, `session_fork_failed`, `session_revert_failed`,
`session_unrevert_failed`, `session_diff_failed`, `session_rename_failed`,
`session_diagnostics_failed`, `permission_failed`, `question_failed`,
`receipts_list_failed`, `devices_list_failed`.
`tool_output_not_found` answers `session.tool_output` for a tool with nothing to
fetch: never cut, evicted, or its session no longer live.
`diagnostic_failed` reports that the explicit read-only Codex Doctor process
timed out, exceeded its bound, or returned no valid schema-v1 report.

**Pre-warm control** — `providers.set_prewarm` (MADR 0089 D7). Also emits
`unsupported` (the daemon has no pre-warm controller) and `unknown_provider`
(an id outside the five agents: gobble, grok, opencode, codex, kilo):

| code | When |
|---|---|
| `config_write_failed` | A requested host config mutation did not land (including provider prewarm and Codex permission defaults). Nothing was applied; retain the requested/effective state from the next authoritative read. |
| `codex_threads_read_failed` | A bounded native thread, section, project, or delete-impact read failed. Retain the current browser snapshot and retry explicitly. |
| `codex_threads_write_failed` | A native thread, section, or project mutation failed or could not be reconciled. Refresh the authoritative browser before retrying. |
| `codex_execution_read_failed` | A bounded terminal or execution-environment read failed. Retain the current terminal view and retry explicitly. |
| `codex_execution_write_failed` | An execution, terminal-control, or environment-selection request failed and is known **not** to have run. Safe to retry after fixing the request. |
| `outcome_unknown` | A non-idempotent execution may already have reached the host before the connection failed. **Never** auto-retry: re-read `codex.execution.read`/`terminals` and let the user decide. |
| `not_found` | The terminal a Codex execution request names does not exist: it ended, or the id is wrong. Re-read the terminal list (`codex.execution.read` action `terminals`) rather than retrying. |
| `native_unavailable` | The provider exposes no terminal registry, or an optional native terminal catalog is absent. Daemon-owned terminals may still work. |
| `provider_not_ready` | The flag was persisted but no engine could be started: the agent is not enabled on this daemon. Unlike `provider_unavailable` (a registered engine that failed to boot), there is no engine to pre-warm at all. |

### Remote provider auth (MADR 0074)

All of these require the v2 `provider_auth` capability; a connection without it
is refused with `unsupported` and is never sent an auth frame.

| type | direction | body |
| --- | --- | --- |
| `provider.auth_status` | daemon → phone | one provider's `auth` block, pushed after any credential or status change |
| `provider.auth_catalog` | phone → daemon | `{provider_id, query?, offset?, limit?}` — every upstream the agent supports (D16) |
| `provider.auth_catalog_result` | daemon → phone | `{provider_id, upstreams[], offset, total, truncated, source}`; `source` is `engine` (live read) or `static` (table pinned to a CLI version) |
| `provider.set_credential` | phone → daemon | `{provider_id, upstream_id, method_id, secret, inputs{}}` — write-only, never echoed |
| `provider.clear_credential` | phone → daemon | `{provider_id, upstream_id}` |
| `provider.set_active_upstream` | phone → daemon | `{provider_id, upstream_id}` |
| `provider.start_auth` | phone → daemon | `{provider_id, upstream_id, method_id, inputs{}}` |
| `oauth.device_flow` | daemon → phone | `{flow_id, provider_id, upstream_id?, verification_uri, user_code, expires_in?, interval?}` |
| `oauth.device_flow_update` | daemon → phone | `{flow_id, state}` — a non-terminal change, today only `ready_to_activate`: the credential validated, and publication waits for the provider to go idle (MADR 0074 D28). Best effort; never a completion or a failure |
| `oauth.device_flow_result` | daemon → phone | `{flow_id, ok, error?, error_kind?, state?, retryable?, backup_state?, recovery_available?}` |
| `oauth.cancel` | phone → daemon | `{flow_id}` |

An `auth` block (in `providers.list_result` and `provider.auth_status`) is
`{status, active_upstream?, upstreams[]?, upstream_switch_unsupported?, backup_state?, recovery_available?}`.
`upstream_switch_unsupported` is `true` when the agent cannot switch its active
upstream, and absent otherwise ([MADR 0244](../decisions/0244-MADR-tell-the-phone-when-an-agent-cannot-switch-its-active-upstream.md)
D3). A phone offers `provider.set_active_upstream` only when it is absent; an
older daemon never sends it, which reads as today's "may switch". A switch the
agent cannot make is refused with `unsupported`.

`backup_state` and `recovery_available` are the host's credential backup state for
an agent with a credential coordinator, the same projection
`oauth.device_flow_result` carries ([MADR 0074](../decisions/0074-MADR-remote-provider-auth-from-phone.md)
D42): `backup_state` is one of `unmanaged`, `current`, `pending`, `logged_out`,
`recovery_required`, `reauth_required` or `unsupported`, and `recovery_available`
is `true` when `mcremote auth-recovery` on the host can restore a backup. An
uncoordinated provider and an older daemon omit both, so the block is unchanged
for them; `recovery_available` is also absent when false.

The fields after `error_kind` on `oauth.device_flow_result` come from providers on
the owned, transactional path (MADR 0074 D27). `state` is one of `completed`,
`cancelled`, `expired`, `failed`, `conflict`, `ready_to_activate`,
`recovery_required` or `unsupported_backend`; `retryable` is true for
`cancelled`, `expired`, `conflict` and `failed`. A provider still on the legacy
path sends only `ok`, `error` and `error_kind`. Older clients read `ok` and
ignore the rest.

`provider.auth_catalog` is paged (100 default, 200 max) because the catalog is
~185 vendors for the OpenCode-family agents while the status block is a
handful. `truncated: true` means more entries follow the page; a client that
ignores it will present a partial list as complete.

Auth methods carry optional `available`/`reason` fields (MADR 0083 D4):
absent means the daemon can drive the method; `available: false` names why
not (`browser_only`, `device_unsupported`, `host_oauth`) so the client
can disable the affordance before secret entry. Additive — old daemons send
neither field, old clients ignore both.

**Remote provider auth** (MADR 0074, behind the `provider_auth` capability):
`provider_busy` — a credential change needs an engine restart but a turn is
running; **transient**, retry when the turn ends. `confirm_required` — the
codex surface's code for an action sent without the explicit confirmation it
needs: a `codex.threads.write` permanent, section or project deletion without
its `confirm` phrase, an unsandboxed `codex.execution.write` `shell` or `spawn`
without `confirm: "run unsandboxed"`, or a `select_environment` without
`confirm: "change execution environment"`; provider auth never sends it, since
no device flow destroys the existing credential (MADR 0074 D35).
`credential_failed` — the write or clear failed; deliberately distinct from
`auth_failed`, which is about the phone's own device auth. A method whose
secret the daemon cannot write arrives with `available: false` and a `reason`
(`host_oauth` for a host-only sign-in), never as an error code; the
`keyring_managed` code that once stood for it had no producer and was removed
(MADR 0074 D35). `method_unsupported` — the chosen auth
method cannot be driven from the phone for this agent; pick another method.
`invalid_key` — the submitted credential failed validation before any write
(empty or oversized). `engine_unavailable` — the agent's engine did not
answer the credential operation in time. `credential_not_accepted` — the
native write returned success but the agent is not using the credential
(MADR 0086 D1); pick another sign-in method rather than retrying the same
key. `host_oauth` (method `reason`) — the sign-in finishes on the host, not
the phone.

The credential coordinator's outcomes each have a code of their own (MADR 0074
D36); each used to arrive as `credential_failed`. `provider_auth_busy` —
another credential change is already in progress for this provider;
**transient**, retry shortly. `credential_conflict` — the host's credential
changed during the change, so nothing was replaced; retry. `unsupported_backend`
— the host keeps the credential where the daemon cannot protect it (an OS
keyring); sign in on the host, never by retrying. `recovery_required` — the
provider's credential needs an operator decision first (`mcremote
auth-recovery` on the host). `too_many_sign_ins` — the cap of sign-ins in
progress is reached; **transient**, finish or cancel one. A device-flow result
carries the same classes as its `state` (`completed`, `cancelled`, `expired`,
`failed`, `conflict`, `recovery_required`, `unsupported_backend`) with
`retryable`; a client renders the state and not `ok` alone.

**`auth_error` frames:** `auth_failed` (generic — the detail is withheld from
the peer and logged), `invalid_token`, `client_key_required`,
`client_key_mismatch`, `already_authed`. The two `client_key_*` codes are
**permanent**: re-pair, never retry.

**`pair_error` frames:** `invalid_code`, `expired`, `rate_limited`,
`already_authed`, `unavailable` (pairing not configured on this daemon),
`bad_payload`, `bad_version`, `create_failed` (device-store write failed),
`client_key_required`.

`unavailable` is also sent on `error` frames by the Codex surface operations
when the codex provider is not available.

### `question.respond` (multi-question forms)

Answers a `question_request` event (MADR 0020 Sprint 1b). **Not** a permission.
Raised by OpenCode's questions and by grok's `ask_user_question` tool (MADR 0022
phase 2), which is also how grok asks what to change after a "request changes" on
a plan:

```json
{
  "session_id": "...",
  "question_id": "<engine request id>",
  "answers": {
    "features": ["core", "cli"],
    "next_step": ["ship it"]
  },
  "cancelled": false
}
```

- `answers` is keyed by each request item's additive `id`; each value is the
  list of selected labels or free-text entries. Numeric ids (`"0"`, `"1"`, …)
  represent ordered provider dialects. The pre-0109 array shape is refused as
  `bad_payload`: clients must send the keyed object.
- `cancelled: true` rejects the form (`POST /question/{id}/reject` on OpenCode;
  `{"outcome":"cancelled"}` on grok). Answering nothing is also a rejection: grok
  refuses an accepted outcome that carries no answers.
- On grok, a multi-select answer is joined with `", "` into the one string its
  shell echoes to the model.
- `declined: true` (additive, MADR 0191) is the user's explicit "no", distinct
  from `cancelled`. Send it only on a `question_request` that carries
  `allow_decline: true`. A provider that has no decline treats it as a cancel.
- Error codes: `bad_payload`, `session_forbidden`, `session_not_live`, `question_failed`,
  `question_invalid`.
- `question_invalid` (MADR 0191) refuses an answer that breaks the form's rules:
  a required field left empty, a number out of range, a text of the wrong length
  or format, or too few or too many choices. The message names the field and the
  rule. **The question stays pending**: keep the form open, let the user correct
  the field, and answer again.

A `question_request` item may carry typed-form fields (additive, MADR 0191). A
client that does not know them may ignore them: it then draws a required
free-text or choice field as before, and the daemon still validates the answer.

| Field | Meaning |
|---|---|
| `kind` | `number` or `integer` for a numeric field; absent for text or a choice |
| `optional` | the field may be left empty; fields are required unless this is `true` |
| `default` | the prefilled value: one entry, or the selected `option_id`s of a `multiple` field |
| `min`, `max` | bounds of a numeric field |
| `min_length`, `max_length` | length bounds of a text field, in characters |
| `min_items`, `max_items` | selection bounds of a `multiple` field |
| `format` | `email`, `uri`, `date` or `date-time` for a text field |
| `pattern` | a regular expression a text field must match |

The `question_request` event itself may carry `allow_decline: true`: the form's
provider can return an explicit decline, so offer one beside cancel.

ACP agents' form elicitations arrive this way. The daemon advertises
`elicitation.form` to every ACP agent that uses its default client capabilities
(grok included). Each form becomes a `question_request` with `allow_decline:
true` and typed fields, one per schema property: required fields first, then the
rest by name. URL-mode elicitation is not advertised (MADR 0191).

Domain events (inside live `event` push / history):

| type | fields |
|---|---|
| `question_request` | `question_id`, `status: pending`, `text` (summary), `questions[]` with additive `id`, `header`, `text`, `multiple`, `custom`, additive `secret`, and `options[]` (`option_id` == label, additive `description`) |
| `question_resolved` | `question_id`, `status`: `resolved` \| `cancelled`, `timed_out` (`true` only when the cancellation was the `permission_timeout_seconds` expiry — same semantics as on `permission_resolved`; MADR 0101, additive) |

## Server → client push

| type | payload |
|------|---------|
| `event` | `{ "event": { ... domain event ... } }` |
| `error` | `{ "message", "code?" }` |
| `ok` | none |
| `session.created` | a bare session Meta object (see below) |
| `session.list_result` | `{ "sessions": [ Meta, … ], "complete": true\|false, "degraded?", "skipped?" }` — clients must not destructively prune local transcripts unless `complete` is true (MADR 0056 H-6) |
| `session.history_result` | `{ "session_id", "events": [ domain event, … ], "truncated?", "next_since_seq?", "prev_before_seq?", "first_seq?", "latest_seq?" }` |
| `providers.list_result` | `{ "providers": [ { "id", "ready", "prewarm" }, … ] }` — `prewarm` is always present on a daemon that implements MADR 0089 D7, so a client treats an **absent** key as "host has no pre-warm control" rather than as `false` |
| `providers.prewarm` | `{ "provider_id", "prewarm", "engine" }` — broadcast to every authenticated client after `providers.set_prewarm` lands, so a second phone's switch tracks the change (MADR 0089 D7). `engine` is `running`, `stopped`, or `stopping_when_idle` |
| `models.list_result` | picker catalog for one provider (see below) |
| `agent_sessions.list_result` | `{ "provider", "sessions": [ { "id", "cwd?", "title?", "updated_at?" }, … ] }` |
| `codex.threads.read_result` | exactly one bounded `threads`, `sections`, `projects`, or `delete_preview` arm |
| `codex.threads.write_result` | `{ "ok": true, "thread?", "section?", "project?", "delete?" }` authoritative mutation result |
| `codex.execution.read_result` | exactly one bounded `terminals`, `output` (+`sequence_gap`), `environments`, `environment_status`, or `environment_info` arm |
| `codex.execution.write_result` | `{ "ok": true, "exec?", "execution?", "process?", "stopped?" }` authoritative execution result |
| `codex.terminal.output` | `{ "session_id", "output": { "terminal_id", "sequence", "stream", "data", "cap_reached?" } }` — live push to the owning device only; never session history |
| `session.rename_result` | `{ "session": Meta }` |
| `session.diagnostics_result` | `{ "session_id", "diagnostics": { "branch?", "default_branch?", "vcs?", "mcp?" } }` |
| `session.tool_output_result` | `{ "session_id", "tool_call_id", "text?", "diffs?": [{ "path", "old_text?", "new_text" }] }` |

### Session `Meta`

`session.created` carries a Meta object **directly as its payload** (it is not
wrapped in a `session` key). `session.list_result` carries an array of them.

```json
{
  "id": "mcremote session id",
  "provider": "grok",
  "name": "my task",
  "name_source": "user",
  "model": "optional model id",
  "cwd": "/absolute/path",
  "agent_session_id": "provider-native session id",
  "owner_device_id": "paired device id",
  "created_at": "2026-07-19T00:00:00Z",
  "status": "idle",
  "live": true
}
```

- `name_source` (optional, MADR 0187): where `name` came from.
  - `user`: a name the user set, at `session.create`, by `/new`, by `session.rename`, or by a
    rename inside the engine.
  - `generated`: the agent's own title, from a `session_title` event with
    `title_generated: true`.
  - Absent when the session has no name. A session the daemon persisted before this field existed
    reads as `user` when it has a name.
  - A client may ignore it. It is informational: the daemon enforces the rule it describes (see
    [`session_title`](#session_title-event-session-title-update)).

- `session_cost` (optional, MADR 0189): `{ "amount", "currency" }`, the agent's
  latest report of its whole-session cost, from `usage_update`'s `session_cost`.
  It is replaced by each report that carries one, and kept through reports that
  do not. Resume keeps it; a fork starts without one. Absent when the agent never
  reported a cost.

- `turns`, `input_tokens`, `output_tokens`, `cached_tokens` (optional, MADR 0138
  T3): what this session has spent so far, counted by the daemon. Each turn the
  daemon prompted adds its latest usage report's `input`, `output` and
  `cache_read`. These are session totals, unlike the per-turn buckets on
  `usage_update`. They persist across a daemon restart, and a resume, a relaunch
  and `/clear` keep them. A fork starts at zero. Absent means zero: a provider that
  reports no per-turn tokens, or a session recorded before the daemon persisted
  them (PLAN 0138 Phase 12), which cannot be recovered.

- `last_seq` (optional, MADR 0201 D14): the highest event `seq` the session had sent when its
  record was last written. The daemon seeds a re-created session's `seq` from it as well as
  from the stored transcript, so `seq` never goes backwards, even after a failed transcript
  save. Absent means zero. Clients need not read it: event `seq` is still the authority.

- `status`: last observed session status — `idle`, `running`, `error`, `cancelled`,
  `disconnected`.
- `live`: whether the daemon currently holds a running provider process for this
  session. **Only `live: true` sessions accept `session.prompt`, `session.cancel`
  or `permission.respond`**; clients gate interaction on it. A session goes
  `live: false` when it is closed, when it is only a persisted record from a
  previous daemon run, or when its provider process died (`session_status`
  with `status: "disconnected"` — the daemon then auto-closes the live entry).
  To interact with a non-live session, re-create it via `session.create` passing
  the existing `session_id` and `agent_session_id` (close-and-replace if still live).
- `owner_device_id`: the paired device that created (or first claimed) the session.
  `session.list` only returns sessions owned by the caller (or legacy rows with an
  empty owner). Mutating ops and event pushes are restricted the same way.
  Error code `session_forbidden` means another device owns the session;
  `session_not_live` means it is missing or no longer live. A released session
  (MADR 0078) has an **empty** `owner_device_id` until claimed.
- `pending_handoff_to` (optional, MADR 0078): on a released session, the device
  id a targeted handoff is scoped to — only that device sees and may claim it.
  Absent on owned sessions and on open releases. Present in `session.list`
  results so a target can recognise a session offered specifically to it.
- **Revocation:** `mcremote pair revoke` updates the device store and, when the
  daemon is running, kicks live WebSocket clients for that device via the local
  admin socket (`<runtime_dir>/admin.sock`, not under `data_dir`; see
  [config.md](config.md#locations)).

### Domain event fields

```json
{
  "type": "assistant_message_chunk",
  "session_id": "...",
  "timestamp": "2026-07-19T00:00:00Z",
  "seq": 42,
  "status": "",
  "text": "...",
  "tool_id": "",
  "tool_name": "",
  "error": "",
  "agent_session_id": "",
  "stop_reason": ""
}
```

All fields except `type`, `session_id` and `timestamp` are omitted when empty.

- `seq`: per-session monotonic sequence number, stamped by the daemon as the
  event enters the history ring. The same event carries the same `seq` on the
  live broadcast and in `session.history` replay, so clients can dedupe the
  reconnect overlap and detect ordering. `0`/absent means unstamped (the
  session was not tracked when the event fired).
- `replay`: the agent re-emitted this event while loading an existing
  conversation (session resume via `agent_session_id`). Replay events appear
  in `session.history` (they rebuild the ring for cold clients) but are not
  broadcast live; clients must never append a replay event to a transcript
  that already has content.

- `agent_session_id`: the provider-native session id (e.g. ACP `sessionId`) for the
  session this event belongs to. Included on status / tool / permission / turn
  events so clients can persist it for resume; **deliberately omitted from the
  high-frequency `assistant_message_chunk` and `thought_chunk` events** to cut wire
  noise. Clients should latch the last non-empty value per session rather than
  expecting it on every event.
- `stop_reason`: set on `turn_complete` — why the turn ended. On `turn_complete`
  the `status` field carries the same value. Specified here for the same reason
  as `tool_status` below: an unspecified vocabulary is how codex drifted and how
  `error` reached users as a contentless line (MADR 0036 D2).

  | Value | Meaning | Client rendering |
  |---|---|---|
  | `end_turn` | normal completion | **silent** — no transcript line |
  | `cancelled` | the user or the daemon interrupted the turn | "Turn cancelled", exactly once |
  | `error` | the turn failed | **silent** — see the pairing rule below |
  | `refusal` | the agent declined to continue | its own line |
  | `max_tokens` | the reply hit the model's length limit | its own line |
  | `max_turn_requests` | the agent hit its per-turn request limit | its own line |

  **Pairing rule.** A `stop_reason` of `error` is **always** accompanied by an
  `error` event for the same turn, carrying the failure text (a generic message
  when the engine supplied none). Clients must therefore render nothing for the
  stop itself — the paired `error` event is the report. Emitting a line for both
  produces a contentless "Turn ended (error)" above the real message.

  **Unknown values.** A provider that cannot map its native reason emits it
  as-is rather than inventing one from this table. Clients must degrade
  gracefully — render the raw value in a generic line rather than dropping the
  event or failing.
- `tool_kind`: on `tool_call` / `tool_call_update`, the ACP tool-kind vocabulary
  (`read`, `edit`, `delete`, `move`, `search`, `execute`, `think`, `fetch`, `switch_mode`,
  `other`) when the agent supplied one. Clients use it to group actions
  ("Ran N commands", "Edited N files"); absent means unclassified.
- `text` on `tool_call` / `tool_call_update`: the agent's tool output as it came,
  with its line breaks, indentation and escape bytes, cut to 8,000 bytes on a
  line boundary. A diff block appears as a `diff <path>` line, and a terminal
  block as that terminal's buffered output (MADR 0208 D11).
- `diffs` on `tool_call` / `tool_call_update`: the file changes the tool
  reported, `[{ "path", "old_text?", "new_text" }]`. `old_text` is absent for a
  new file. Each side is cut to 8,000 bytes when longer.
- `truncated` on `tool_call` / `tool_call_update`: the daemon cut `text` or a
  diff, and `session.tool_output` returns the whole of them.
- `tool_status` (`status` field on `tool_call` / `tool_call_update`): the
  daemon's tool-lifecycle vocabulary. The mobile reducer keys the spinner
  off `toolStatus == 'running' || 'pending'` and the terminal-state
  formatting off the rest. Defined here because MADR 0035 D2 was a direct
  consequence of this field being unspecified (codex 0.145.0 emitted
  `in_progress`, every other provider emitted `running`, no test caught
  the drift). Allowed values:

  | Value | Meaning |
  |---|---|
  | `pending` | queued; not yet started (the daemon reserved the slot from a future stream) |
  | `running` | the tool is currently executing; show a spinner |
  | `completed` | terminal: the tool returned successfully |
  | `failed` | terminal: the tool returned an error, was denied, or was declined |

  Each provider is responsible for translating its native vocabulary to
  these four values at the event-emit boundary. The reference mapping is
  kilo's `mapToolStatus` (`internal/provider/kilo/session.go`);
  codex's `codexToolStatus` (`internal/provider/codex/items.go`) handles
  the codex v2 enum (`inProgress` → `running`, `declined` → `failed`); and
  every ACP agent's status goes through acpagent's `toolStatus`
  (`internal/provider/acpagent/toolstatus.go`): ACP's `in_progress` →
  `running`, and an empty or unknown ACP status sends no `status`
  (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD60).

  **Snapshot semantics & detail clipping.** `tool_call_update.text` carries a **snapshot** of tool output/detail (clipped daemon-side at `output.MaxToolShown = 8000`), not an incremental delta. Clients
replace the card detail with non-empty incoming text snapshots.

  **Delivery vs Ordering guarantees (MADR 0034 §2.3).**
  - `tool_call` carries both a **delivery guarantee** (blocking transport send) and an **ordering guarantee** (creates a transcript item position, acting as a stream boundary for pending assistant
    text).
  - `tool_call_update` with a non-empty `tool_id` carries a **delivery guarantee** (must not be dropped under back-pressure) but **no ordering constraint** relative to streaming text chunks, because
    it mutates an item an earlier `tool_call` already positioned. An update with an empty `tool_id` falls back to boundary semantics.

  **Unknown values.** A provider that meets a native status it cannot map emits
  it as-is rather than inventing one from this table — the contract is "do not
  report a status the agent never gave". Clients must degrade gracefully: treat
  anything that is not `running` or `pending` as terminal.
- `error_kind`: on `error` events, the daemon's classification of the failure:
  - `quota` — hard usage/credit limit; retrying won't help until it resets.
  - `rate_limit` — transient throttling (429, and capacity statuses 529/503).
  - `auth` — the provider rejected the agent's credentials (401/403, invalid
    or expired API key/token). The remedy is re-authenticating the agent CLI
    on the daemon host; the daemon's message says so.
  - `server` — a provider-side server failure (500/502/504, "internal server
    error", "bad gateway"); usually temporary, worth retrying.
  - `permission` — an OS/sandbox permission denial on the daemon host
    (MADR 0069); the daemon's message carries the composed remedy.

  Absent for generic errors. Clients should render classified errors as
  actionable cards rather than raw provider text, and must degrade unknown
  values to plain error rendering — the vocabulary is additive over time
  (`auth`/`server` were added after `quota`/`rate_limit`/`permission`, when
  grok was found collapsing 401s into an opaque JSON-RPC "Internal error").
- `retry_at`: on classified `error` events, an RFC 3339 instant for when the
  limit is expected to lift, when the provider's message carried one. Absent
  when unknown.
- `limit_scope`, `limit_window_minutes`, `limit_provider`, `limit_code`: on
  `error` events whose `error_kind` is `quota` or `rate_limit`, which limit was
  hit, as far as the agent's error states it (MADR 0243). Each is absent when
  unknown; the daemon never infers a window from how long the wait is.
  - `limit_scope`: `rate` (throttling), `window` (a rolling window of stated
    length, such as 5 hours), `daily`, `weekly`, `monthly`, `credits` (a balance
    or billing limit that does not lift by time), `free_tier`, or `plan` (a
    plan's usage limit whose window is not stated). The set is additive:
    clients must treat an unknown value as no scope.
  - `limit_window_minutes`: a `window` scope's stated length, such as `300`.
  - `limit_provider`: the upstream the agent named, such as `opencode-zen`.
  - `limit_code`: the provider's own error code, such as
    `FreeUsageLimitError`.

  On these events `error` is the provider's own words when the agent passed
  them on, with when the limit lifts.
- `steer_message`: on `error` events where the agent refused a turn and supplied
  both an explanation and a way forward, the instruction a client may submit as
  the **next turn's user input** if the operator confirms continuation. Present
  only when the provider also explained the refusal, so a client can always show
  the reason alongside the offer; absent otherwise, and a client that does not
  understand the field simply shows the error. Codex sources it from
  `TurnError.misalignment.steer.message` (MADR 0163 D8).
- `timed_out`: on `permission_resolved` and `question_resolved` events, `true`
  when the request was auto-cancelled because the client did not answer within
  `permission_timeout_seconds`. Always accompanies `status: "cancelled"`;
  absent otherwise (including agent-side abandonment and session close). Lets
  a client say "the request timed out" rather than the generic "the agent
  withdrew it". Since MADR 0101 every provider sets it on expiry; before that
  only codex did.
- `attachments`: on `user_message` events, descriptors for the non-text content
  the prompt carried — `[{ "kind": "image", "mime_type": "image/png" }]`. Kind
  and MIME type only; the bytes are never echoed back. Clients render a
  placeholder chip so an image-only prompt still shows as a turn.
- `title`: on `session_title` events, the session's new display title.
- `title_generated` (optional, MADR 0187): on `session_title` events, `true` when the agent wrote
  the title itself (ACP `session_info_update`). Absent when the title follows a user's rename in the
  engine (codex). A client may ignore it.
- `notice_severity`, `notice_title`, `notice_description` (MADR 0188): on `agent_notice` events.
  See [`agent_notice`](#agent_notice-event-an-agents-message-for-the-user).
- `result_method` (MADR 0208 D12): on `engine_result` events, the engine method whose answer is in
  `text`. See [`engine_result`](#engine_result-event-an-engines-answer-as-it-was-sent).
- `compaction_id`, `compaction_status`, `compaction_summary`, `compaction_error`,
  `compaction_truncated` (MADR 0190): on `compaction` events. See
  [`compaction`](#compaction-event-an-agent-compacted-its-context).
- `plan_id`, `plan_kind`, `plan_content`, `plan_truncated`, `plan_removed`
  (MADR 0192, 0249): on `identified_plan` events. See
  [`identified_plan`](#identified_plan-event-an-agents-identified-plans).

- `native_message_id` / `native_part_id`: the agent's own identity for a
  transcript-bearing event. Empty when the provider supplies none; such rows
  keep the previous append-only behaviour and are never matched by identity.
- `replace`: `true` marks an authoritative full snapshot of the identified
  part — discard what you hold for that identity and take this instead. `false`
  (or absent) is an append delta. No provider sets it today; the contract
  stands.

### Direct shell

Runs **one foreground command** in the session's working directory. Available
only when the operator set `providers.opencode.allow_remote_shell`, off by
default (MADR 0112 A9).

This is **remote command execution, not a tool call.** OpenCode's shell endpoint
bypasses the model's tool-permission evaluation entirely, so nothing the agent
would normally ask about is asked.

```json
{"v": 1, "type": "session.shell", "id": "req-1",
 "payload": {"session_id": "s1", "command": "go test ./..."}}
```

The payload carries **only** a session id and a command. Environment, working
directory, agent, model and background settings are all derived from the live
session, so a client cannot widen what the command sees. The agent is the
session's current visible primary agent; the synthetic `auto` mode resolves to
the same normal agent it runs under and is never sent upstream.

The command must be non-empty, valid UTF-8, NUL-free and at most 8,192 bytes.
Beyond that the daemon **does not parse or constrain shell semantics** — and
does not pretend to.

`ok` means the command finished. Its output is **not** in the reply. OpenCode
v2's engine sends no update for the command (0214 gate G5), so the daemon reads
the shell's message back through the control plane and shows it as one `bash`
tool call. There is exactly one transcript representation, capped by the
ordinary 8,000-byte tool-output limit.

**Nothing is ever retried** — not on timeout, not on disconnect. A timed-out
command may still be running, and re-submitting would start a second one.

Only one turn at a time: a shell request claims the same slot as a prompt and
answers `turn_busy` if the session is running, queued, or awaiting a permission
or question.

Clients must show the exact command in a **non-editable** confirmation stating
that it runs directly on the host, bypasses model tool permissions, is recorded
in the OpenCode session, and that **host effects may persist after a timeout**.
Submission takes a second deliberate action.

The command and its output never appear in daemon logs. A sanitized upstream
failure is `session_shell_failed`, which never carries either.

There is no interactive terminal, stdin, PTY, environment editor, command
history, or background-job control. Those are not omissions to be filled in
later; residual shell effects are disclosed rather than represented as
contained.

### Session sharing

OpenCode 1.x could publish a session as a public link, and mcremote exposed
that **only when the operator enabled it** (MADR 0112 A8). OpenCode v2 has no
share API, so no provider offers sharing today, and
`providers.opencode.allow_remote_share` went with the 1.x dialect (0214 MADR
D4, D11). The contract below stands for a provider that implements it.

Reading and mutating are **separate capabilities**:

| Capability | Meaning |
| --- | --- |
| `session_capabilities.share_state` | The session's publication state can be read |
| `session_capabilities.share` | The operator additionally permits changing it |

Reading stays available even where mutation is forbidden. A session shared from
the desktop is public whether or not this daemon may change that, so hiding it
would be the more dangerous silence — the phone shows the state and the link,
and simply offers no share/unshare control.

```json
{"v": 1, "type": "session.share_state", "id": "req-1",
 "payload": {"session_id": "s1"}}
```

The result carries `shared`, an optional validated `url`, and `disabled` when
upstream policy forbids sharing for that session. That upstream refusal is
**never overridden or retried**.

A returned URL must be **https**, at most 2,048 bytes, with no userinfo and no
fragment — it is a string a user will open and may forward onward. A link that
fails validation is reported as `shared: true` with **no url** rather than
discarded: the transcript is public either way, and saying otherwise would
understate the exposure.

The URL is answered on request and is **never written to the session event ring,
durable history, or any log**, so a transcript replay cannot resurface a link
that has since been revoked.

A sanitized upstream failure is `session_share_failed`.

`share` and `unshare` are refused with `share_disabled` **before any request
reaches OpenCode** when policy is off, so a disabled daemon makes zero mutation
calls. Neither is ever retried automatically — a retried share can publish
twice. Clients must confirm each share explicitly, stating that the transcript
is synchronized to OpenCode's service and readable by anyone with the link.

### Skills and diagnostics

`session.diagnostics` reports what the engine can draw on. Beyond the existing
VCS and MCP fields it carries `skills`, `lsp` and `formatters` (MADR 0112 A6);
no provider fills `lsp` or `formatters` today.

Everything in it is **metadata only**, bounded and sorted:

| Section | Forwarded | Never forwarded |
| --- | --- | --- |
| `skills` (≤64) | name, description | file location, instruction content |
| `lsp` (≤32) | name, status | roots, executable paths |
| `formatters` (≤32) | name, enabled, extension **count** | the extension list |
| `mcp` (≤32) | name, normalized state | `error`, URLs, headers, OAuth detail |

On OpenCode v2, `skills` comes from the control plane, `mcp` from the
session's own MCP servers, and `lsp` and `formatters` are absent: v2 has no
route for them (0214 MADR D10).

MCP states come from a closed vocabulary — `connected`, `disabled`, `failed`,
`needs_auth`, `needs_registration` — and anything absent, empty or
unrecognized becomes `unknown`. That mapping is total on purpose: two upstream
states carry a required `error` string containing URLs and bearer tokens, and a
pass-through default would be how such a value escaped.

A `diagnostics_changed` event tells a client its cached report is stale. It
carries **no payload**, for the same reason: the engine's global events name
servers and include errors. The HTTP engines' provider would send it to every
open session, at most once per 500 ms per provider, when its engine dialect
flags an event as affecting diagnostics (`EngineEventNeedsDiagnostics`); no
dialect implements that hook, kilo's included, so no provider emits it today.
The phone is ready for it: it keeps the highest `seq` of these events for each
session and draws no transcript row for them, and an open diagnostics sheet for
that session reloads its report once each time that `seq` rises. A closed sheet
loads on open, as before
(0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD45).

#### Authoring a skill

The daemon has **no skill-write API**. A phone composes an ordinary prompt
asking OpenCode to use its built-in `customize-opencode` skill and write
`.opencode/skills/<name>/SKILL.md` in the current worktree, then submits it
through the normal `session.prompt` path. OpenCode's usual write, edit and
permission rules apply unchanged — there is no bypass, no raw Markdown editor,
and no global-home path.

OpenCode v2 does not yet offer `session.refresh_skills`; that has a record of
its own, proposed. Where a provider offers it, `session.refresh_skills` recycles
the project's **idle** engine instance so
the new skill is discovered, and reloads `/skill` and `/command`. It is never
automatic and requires confirmation, because recycling is disruptive. Stored
sessions, messages and tool history survive it.

A sanitized upstream failure during disposal or reload is
`session_refresh_skills_failed`.

It refuses with `instance_busy` when any session in that project is running,
has a prompt in flight or queued, or is waiting on a permission or question.
The skill file is untouched — retry once that project is idle. Idle sessions in
*other* projects do not make the target busy.

### Workspace inspection

A **read-only** view of the active session's working directory. There is no
write, apply, or execute operation, and none is planned on this surface: it is
a viewer (MADR 0112 A5).

```json
{"v": 1, "type": "workspace.list", "id": "req-1",
 "payload": {"session_id": "s1", "path": "internal/ws"}}
```

| Request | Bounds |
| --- | --- |
| `workspace.list` | 200 entries; directories first, then lexical by path |
| `workspace.read` | UTF-8 text only, at most 262,144 bytes |
| `workspace.search` | `kind` is `text` or `file`; query at most 256 bytes; 100 rows |

Every request requires an authenticated **owner** connection and is scoped to
the session's already approved working directory, which the daemon supplies
itself — a client cannot name a directory. `path` is a normalized relative path
and empty means the session root. Upstream absolute paths are stripped from
every response.

`workspace.search` results carry `cap`, the limit that actually applied. It
differs by kind: file search is asked for 100, while text search, where the
engine has it, may be capped **upstream** (OpenCode 1.18.21 capped it at 10,
with no parameter to raise it). A client must show the real cap rather than
implying the 100-row budget applied. OpenCode v2 has no text-search route, so a
`text` search on it answers that it is not available, naming
[#34](https://github.com/maccavelli/magic-cli-remote/issues/34), and sends
nothing upstream.

Errors are specific so a client can explain the refusal:

| Code | Meaning |
| --- | --- |
| `invalid_path` | absolute, NUL-bearing, over-long, or otherwise unusable |
| `path_escape` | the path leaves the session directory |
| `path_symlink` | a component of the path is a symbolic link |
| `binary_content` | the file is not UTF-8 text |
| `result_too_large` | the file or response exceeds its bound |
| `invalid_query` | the search query is empty, over-long, or an unknown kind |
| `workspace_failed` | a sanitized upstream failure |

Oversize is always a refusal, never a partial view: a truncated file read as
complete is how a reviewer misses the part that mattered.

**Two honest limitations.**

An existing symlink component is *rejected* rather than resolved, because a
resolved link is trusted and its target can change. But OpenCode — not the
daemon — performs the actual file open, so this cannot eliminate a race with a
concurrent local filesystem actor. The supported threat boundary assumes the
engine's own workspace is not concurrently hostile. This is confinement against
paths that are already wrong, not race-proof confinement.

`workspace.read` is a **bounded viewer, not a byte-exact file API**: OpenCode
1.18.21 returned `.trim()`ed content, so trailing whitespace did not survive
there. Do not use it as a transport for content intended to be written back.

VCS status and symbol search are deliberately **not** part of this surface. The
aggregate VCS change count is a Diagnostics field only, with no phone operation
or UI built on it; OpenCode v2 reads it from `/api/vcs/status`.

### Artifacts

An `artifact` event carries an image an agent's tool returned. Every ACP
(`acpagent`) agent produces one for each image block in a `tool_call` or
`tool_call_update`'s content, whatever the tool's status. OpenCode
v2's `read` tool returns an image file this way, and so do its MCP tools. The
event follows the tool event it rides with, one per image block, in content
order. The tool card's own text keeps its `[image]` placeholder. A tool call
with no id produces no artifact. Audio, resources and images anywhere else
(assistant, thought or user messages) produce none. See
[0254-MADR-restore-or-retire-the-artifact-event.md](../decisions/0254-MADR-restore-or-retire-the-artifact-event.md).

```json
{"v": 1, "type": "event", "payload": {
  "type": "artifact", "session_id": "s1",
  "native_message_id": "call_01H…", "native_part_id": "call_01H…#0",
  "artifact": {"mime": "image/png", "bytes": 69, "data": "<base64>"}}}
```

At most one of `url` and `data` is present, and both may be absent:

- `data` is the block's base64, decoded strictly, whose decoded size is at most
  524,288 bytes. When a block has both `data` and a `uri`, `data` wins.
- `url` is the block's `uri` when it has no `data`. It is **https only**, with
  a host, no userinfo, no whitespace, and at most 2,048 bytes as forwarded.
  `http:`, `file:`, `data:` and every other scheme are refused. **The daemon
  never fetches it** — it validates and forwards, so a hostile link cannot turn
  the daemon into a fetcher.
- `truncated: true` means the payload was withheld: too large, malformed or
  empty `data`, a `uri` the daemon will not forward, or a block with neither.
  The metadata is still accurate; only the content is missing, and clients must
  not render a truncated artifact as tappable.

`mime` is the block's `mimeType`, at most 128 bytes. `filename` is the base
name of the `uri`'s path, cut at the last `/` or `\`, without control or
bidirectional control characters, at most 256 bytes; with no `uri`, or a
`data:` one, it is absent. A `file:` URI's directories never reach the wire.

Artifacts carry the same `native_message_id` / `native_part_id` as any other
row, so replay deduplicates them and `transcript_remove` deletes them. The
message id is the tool call's id, and the part id is that id suffixed with
`#<n>`, the block's ordinal among the image blocks of that content list. So a
re-sent update or a `session/load` replay names the same row, and text blocks
that come and go do not renumber the images.

Clients persist artifact **metadata** only; inline bytes are never written to a
transcript cache.

### Detailed usage

`usage_update` keeps its integer `used` and `size` fields unchanged, so an older
client is unaffected. Since MADR 0112 A4 it may additionally carry
`input`, `output`, `reasoning`, `cache_read`, `cache_write` and `cost_usd`.

These describe the **latest assistant turn**, not a cumulative session total —
presenting a per-turn figure as a session total is the specific error the split
avoids. Native aggregate session accounting travels separately on
`agent_sessions.list`.

Counts are non-negative 64-bit integers. A negative or non-finite value is
omitted rather than clamped. `cost_usd` absent means the agent reported no cost;
`cost_usd: 0` is a real value meaning a known-free turn, and the two remain
distinguishable.

Since MADR 0189 it may also carry `session_cost`, which is **not** per turn:

```json
"session_cost": { "amount": 0.42, "currency": "USD" }
```

`session_cost` is the agent's own running total for the whole session (ACP
`usage_update` `cost`), in the agent's currency. `currency` is three upper-case
letters; the daemon does not convert between currencies. It is never copied into
`cost_usd`. Each report states the whole total, so a dropped `usage_update` loses
nothing. A report without `session_cost` does not mean the cost was reset: keep
the last one seen. The daemon also keeps the latest value on the session's
`Meta` as `session_cost`.

### Transcript identity, replacement and removal

An agent can restate or retract content it already streamed. Two mechanisms
carry that, both keyed on native identity (MADR 0112 A3):

**Replacement.** A live `message.part.delta` is an append; a full
`message.part.updated` frame and every replayed part are snapshots, which the contract marks
`replace: true` (no provider sets it today). A client reduces non-user rows by
`(provider, session_id, native_message_id, native_part_id)` and replaces rather
than appends when `replace` is set. Without this, resuming a session appends
the whole conversation a second time, because replay re-delivers text that was
already streamed.

A user message is reduced by `(provider, session_id, native_message_id)`, and
its ordered components by `native_part_id`. The daemon assigns the message id
*before* sending the prompt, so the optimistic row a client renders locally and
the agent's own first authoritative user part are the same row: the snapshot
replaces the optimistic row in place rather than producing a duplicate.

**Removal.** `transcript_remove` deletes delivered content:

```json
{"v": 1, "type": "event", "payload": {
  "type": "transcript_remove", "session_id": "s1",
  "native_message_id": "msg_01H…", "native_part_id": "prt_01H…"}}
```

`native_message_id` alone removes the whole message and all its parts;
adding `native_part_id` removes only that part and leaves the rest of the
message intact. Unknown ids are idempotent no-ops, so a duplicated or late
tombstone is harmless. Removal never crosses a session or provider boundary,
and a legacy row carrying no native ids is never removed by inference.

A tombstone may instead carry a range of the session's sequence numbers. It
removes an undone turn, whose rows share no native id: an OpenCode v2 `/undo`
made permanent by the next prompt.

```json
{"v": 1, "type": "event", "payload": {
  "type": "transcript_remove", "session_id": "s1",
  "remove_from_seq": 41, "remove_to_seq": 57}}
```

- The daemon has removed every row it holds whose `seq` is in that range,
  except notices.
- A client removes the rows that events in the range made, and keeps its own
  system lines.
- A client that does not know the fields keeps those rows until it next replays
  history, which no longer holds them.

`transcript_remove` is a control event: it is not dropped under back-pressure,
because losing one would leave a client rendering content the agent withdrew
with nothing later to correct it.

Compaction emits a bounded `notice` and performs no history fetch. A later
full update for a compacted tool part replaces it by native id.

### Prompt attachments

`session.prompt` carries optional non-text blocks:

```json
{"v": 1, "type": "session.prompt", "id": "req-1",
 "payload": {"session_id": "s1", "text": "transcribe this",
   "attachments": [
     {"kind": "audio", "mime_type": "audio/mpeg",
      "data": "<base64>", "filename": "note.mp3"}
   ]}}
```

`kind` is `image` or `audio`, `data` is base64, and `filename` is optional (a
bare basename). The daemon does not validate `filename`, the MIME family or the
base64 today; it passes each block to the provider. The serialized request must
fit the 1 MiB inbound frame cap.

A provider forwards the kinds it can send. On the ACP providers, an image or
audio block the agent did not advertise is **dropped** with a warning in the
daemon log, and the prompt goes ahead without it. Offer an attachment only when
`session_capabilities` says the session takes it.

Whether a client may offer image or audio comes from the `session_capabilities`
event, which the daemon re-emits at create, at resume, after `/model`, and once
the engine's model catalog finishes loading. For OpenCode the answer follows
the **active model's** advertised inputs (MADR 0112 A2), so it can change
mid-session without a restart. Attachment bytes and data URLs never appear in
daemon logs, and `user_message` echoes carry descriptors only.

Event `type` values: `session_status`, `user_message`, `assistant_message_chunk`, `thought_chunk`, `tool_call`, `tool_call_update`, `permission_request`, `permission_resolved`, `question_request`,
`question_resolved`, `turn_complete`, `error`, `notice`, `agent_notice`, `engine_result`, `compaction`, `available_commands`, `remote_commands`, `plan`, `identified_plan`, `usage_update`,
`session_mode`, `collaboration_mode`, `session_goal`, `session_config`,
`session_capabilities`, `session_title`, `artifact`, `diagnostics_changed`, `transcript_remove`, `approval_summary`, `subagents`, `codex_progress`, `codex_warning`, `codex_model_reroute`,
`codex_model_verification`, `codex_terminal_interaction`, `codex_unsupported_item`.

Every type the daemon emits appears in that list, and a test enforces it
(`TestEventTypesAreDocumented`): a new event type fails the build until it is
added to the list. The test checks the list, not that each type has a section
or a field entry.

### `session_capabilities` event (negotiated ACP support)

Emitted at session create/load from the agent's ACP initialize result. These
fields describe the current engine, not a provider's terminal UI or a guessed
feature set:

```json
{
  "type": "session_capabilities",
  "session_id": "...",
  "capabilities": {
    "image": true,
    "audio": false,
    "load_session": true,
    "embedded_context": true,
    "list_sessions": true,
    "close_session": true,
    "mcp_http": true,
    "mcp_sse": false,
    "mcp_acp": false
  }
}
```

Clients should gate only the corresponding UI affordance on a true value. A
false value means the initialized agent did not negotiate that capability;
future protocol fields are optional and must be ignored when unknown.

### `usage_update` event (token / context usage)

Advisory telemetry: the running token count for the session and the model's
context window, as last reported by the agent.

```json
{
  "type": "usage_update",
  "session_id": "...",
  "usage": { "used": 12480, "size": 258400 }
}
```

- `used`: tokens currently in context.
- `size`: the model's context window, or `0` when the agent did not report one
  (render the count alone, not a percentage).

Unlike most events this one is **droppable** under back-pressure — a stale count
self-corrects on the next report, so it is not worth blocking the stream for.
Clients must therefore not treat a missing update as meaningful. The daemon
suppresses repeats with unchanged numbers, and the first report of each turn is
always sent.

This event is also what enables the `/context` canonical command: it is
unavailable until a session has reported usage at least once.

### `session_config` event (agent-defined config options)

The options the agent exposes for this session, and their current values.
Clients render a settings surface from it and write back with
`session.set_config_option`.

```json
{
  "type": "session_config",
  "session_id": "...",
  "config_options": [
    {
      "id": "model",
      "name": "Model",
      "description": "Which model answers this session",
      "kind": "select",
      "category": "model",
      "current_value": "claude-sonnet-4-5",
      "values": [
        { "id": "claude-sonnet-4-5", "name": "Sonnet 4.5", "group": "Anthropic" },
        { "id": "claude-opus-4-1", "name": "Opus 4.1", "group": "Anthropic" }
      ]
    },
    { "id": "verbose", "name": "Verbose output", "kind": "boolean", "bool_value": false }
  ]
}
```

- `kind` is `select` or `boolean`. A `select` carries `values[]` and
  `current_value`; a `boolean` carries `bool_value`.
- `description` is optional.
- `category` is the agent's semantic category for the option: ACP's `model`,
  `mode` or `thought_level`, or one the agent names. It is for layout only, and
  absent when the agent gave none.
- A value's `group` is the name of the group the agent listed it under, in a
  grouped select. It is absent for an ungrouped one. A value can appear in more
  than one group, for example a `recent` group and its provider's (MADR 0208
  D3).
- A full list replaces the current option list; a single-option update merges
  by `id` so omitted options remain available.
- Echo `id` back as `option_id` on `session.set_config_option`, with the same
  `kind`, and `value` as the chosen `values[].id` (select) or `"true"`/`"false"`
  (boolean).

### `session_title` event (session title update)

The session's title changed in the engine. There are two sources:

- an ACP agent (grok, gobble) wrote a title itself, for example from the first prompt. It is sent
  with `title_generated: true`;
- a rename the user made inside the engine (codex `thread/name/updated`). It is sent without
  `title_generated`.

```json
{
  "type": "session_title",
  "session_id": "...",
  "title": "Fix the migration script",
  "title_generated": true
}
```

Clients should update their session-list label and chat title.

This is distinct from `session.rename`, which is the *client* setting a name. Since MADR 0187, a
generated title never replaces a name the user set (`name_source: "user"` on the session's `Meta`).
The daemon drops such a title before history and push, so a client never receives it. A generated
title is delivered only to a session that is unnamed or already carries a generated name. A title
without `title_generated` is applied as before, and the last one applied is the name.

### `agent_notice` event (an agent's message for the user)

An ACP agent's own `notice` session update (MADR 0188): something it wants the user to know that is
not part of the conversation. Distinct from `notice`, which is the daemon's own system line.

```json
{
  "type": "agent_notice",
  "session_id": "...",
  "notice_severity": "warning",
  "notice_title": "MCP server gopls is unavailable",
  "notice_description": "Code navigation is limited until it reconnects."
}
```

- `notice_severity`: `info`, `warning` or `error`, passed through from the agent. A client should
  treat any other value as `info`.
- `notice_title`: always present and non-empty. It stands alone.
- `notice_description`: optional detail.

The event is must-deliver and is kept in the session's history, so a client that was not connected
when it arrived sees it on replay. A notice identical to the one before it is dropped. Agents send
notices only to a client that advertised `session.notices`. The daemon advertises it to every ACP
agent that uses its default client capabilities (grok included), so the event appears whenever such
an agent sends one.

### `engine_result` event (an engine's answer, as it was sent)

The engine's own answer to an operation the daemon ran for a slash command (MADR 0208 D12), such as
`/usage` or `/status`. The daemon passes the engine's response body through unchanged and adds no
labels.

```json
{
  "type": "engine_result",
  "session_id": "...",
  "result_method": "_x.ai/session/usage",
  "text": "{\"usage\":{\"inputTokens\":0,\"outputTokens\":0,\"numTurns\":0}}"
}
```

- `text`: the engine's response body, byte for byte, as a string. It is JSON for every engine that
  answers in JSON; a client renders it as the engine's JSON (MADR 0208 D13) and must not assume a
  shape, since each engine has its own.
- `result_method`: the method that answered, as it went on the wire.

When the engine cannot answer (an old build, an account that cannot read it), the daemon sends a
`notice` saying why instead. An adapter that has not moved to pass-through yet also still answers
with a `notice` (0208-PLAN P5 moves them one at a time). Like `notice`, the event is must-deliver,
and it is retained as telemetry: running the command again restates it.

### `compaction` event (an agent compacted its context)

The current state of one ACP context compaction (MADR 0190): the agent summarised earlier turns to
free context. Several events can describe one compaction. Fold them by `compaction_id`: the last
state wins, and the compaction keeps the position of its first event.

```json
{
  "type": "compaction",
  "session_id": "...",
  "compaction_id": "c-3",
  "compaction_status": "completed",
  "compaction_summary": "Kept: the failing test, the fix in parser.go, and the open TODO.",
  "compaction_truncated": false
}
```

- `compaction_id`: the agent's ID for this compaction, unique within the session.
- `compaction_status`: `in_progress`, `completed`, `failed` or `cancelled`, passed through from the
  agent. A client should treat any other value as `in_progress`.
- `compaction_summary`: optional. The text of what the agent kept, so far. Non-text content in the
  agent's summary is omitted. Absent when the agent cleared the summary with `null` or `[]`.
- `compaction_error`: optional. The agent's error text, absent once the agent clears it with
  `null` (MADR 0184 amendment of 2026-10-15, E2). Show it only while the status is `failed`
  (MADR 0190 D3): an agent that never clears its error still leaves it on the event.
- `compaction_truncated`: true when the summary was cut at the daemon's 32 KiB bound.

The event is must-deliver and is kept in the session's history. A state identical to the previous
one for the same compaction is dropped. A summary the agent streams in pieces arrives as one event
when it starts and one when the agent updates the compaction, not one per piece. Agents send
compaction updates only to a client that advertised `session.compaction`. The daemon advertises it
to every ACP agent that uses its default client capabilities (grok included), so the event appears
whenever such an agent reports a compaction.

### `question_request` / `question_resolved` events

Emitted for the multi-question form flow. `question_request` carries
`question_id`, `status: "pending"`, a summary `text`, and `questions[]`; the
client answers with `question.respond`. `question_resolved` ends the request the
same way `permission_resolved` ends a permission — see
[`question.respond`](#questionrespond-multi-question-forms) for the payload
shapes and the resolution contract. A `secret: true` item uses an obscured,
widget-local editor. Its value is write-only: it is absent from event JSON,
history, reconnect snapshots, receipts, caches, and structured logs, and is
cleared after provider dispatch or cancellation.

### `session_mode` event (agent operating modes)

Advertises the autonomy/operating modes a session can switch between and which
one is active. Clients render a switcher and enable `/mode` from it. `/plan`
is enabled from this list only for providers whose `plan` id is a
`session_mode` (Grok/OpenCode/Kilo). Codex `/plan` is enabled from
`collaboration_mode`.

```json
{
  "type": "session_mode",
  "session_id": "...",
  "modes": [
    { "id": "default", "name": "Build", "description": "Full tool access; edits allowed" },
    { "id": "plan", "name": "Plan", "description": "Research and plan only; no edits" },
    { "id": "auto", "name": "auto", "description": "Auto-approve (dangerous)", "dangerous": true }
  ],
  "current_mode_id": "plan"
}
```

- The **full list** arrives once at session create/load. Later events carry only
  `current_mode_id` (no `modes`) — a mode *change*, whether from
  `session.set_mode`, a `/plan` command, or the agent switching itself. Clients
  merge: keep the stored list, replace the current id.
- Codex profile-backed mode events may also carry `approvals_reviewer`. The
  profile id and reviewer are independent additive session metadata fields;
  changing either must not widen the other, the approval policy, or sandbox.
- A session with no modes emits nothing; treat mode UI and the mode built-ins as
  unavailable there.
- A mode id of `plan` on `session_mode` is the read-only planning state for
  providers that model plan as an operating mode (Grok, OpenCode, Kilo).
  Codex Plan is **not** a `session_mode` id; it arrives on
  `collaboration_mode` and is switched with `/plan` or
  `session.set_collaboration_mode`. Clients must not enable Codex `/plan`
  from `session_mode` alone.
- **`dangerous`** (optional, default `false` when absent) marks a mode that
  removes a safety control the user would otherwise have — today, one that
  answers permission requests without them. Clients should style such a mode
  distinctly and confirm before switching *to* it; switching away needs no
  confirmation.

  Clients must read this flag rather than inferring danger from the mode id.
  The same id means different things across providers: a provider may ship an
  `auto` mode as its **default** (MADR 0069 D3), so id-matching would alarm on a
  normal state. Only the provider knows what a
  mode costs, so the provider declares it.

  The field is additive: daemons predating it omit it, and clients predating it
  ignore it. Neither direction breaks.
- Mode enforcement is not necessarily engine-side. `auto` is engine-native on
  codex (`approvalPolicy: never`), but on
  OpenCode the daemon answers the permission requests itself, because
  OpenCode's own `--auto` is a client-side responder that never reaches its
  server. Clients see one contract either way (MADR 0044).

### `collaboration_mode` event (Codex Plan/Default)

Independent of `session_mode`. Merge like `session_mode`: a full
`collaboration_modes` list replaces the catalog; a later event with only
`current_collaboration_mode_id` keeps the stored list. Old clients ignore
the event. Developer instruction templates are never included.

```json
{
  "type": "collaboration_mode",
  "session_id": "...",
  "collaboration_modes": [
    { "id": "plan", "name": "Plan" },
    { "id": "default", "name": "Default" }
  ],
  "current_collaboration_mode_id": "default"
}
```

`session.set_collaboration_mode` takes `{session_id, mode_id}` and requires
current ownership. Errors: `collaboration_mode_unsupported`,
`collaboration_mode_invalid`, `turn_busy`, `set_collaboration_mode_failed`.

### `session_goal` event (Codex thread goal)

Additive snapshot of the current thread goal. A payload with `goal` set
replaces client state; a later event with `goal` omitted or null clears it.
Old clients ignore the type. Objectives are never written to daemon logs.

```json
{
  "type": "session_goal",
  "goal": {
    "objective": "Ship the release",
    "status": "active",
    "token_budget": 20000,
    "token_usage": 1200
  }
}
```

Statuses include user-facing `active` / `paused` and engine-reported
`blocked`, `usageLimited`, `budgetLimited`, and `complete`. Mutations go
through `/goal`; there is no separate WebSocket setter.

Inline `/review` is a slash-routed turn, not a new event type. Codex
`enteredReviewMode` / `exitedReviewMode` items become `notice` lines
("Entered review mode" / "Exited review mode"). Review body streams as
ordinary `assistant_message_chunk` text. `exitedReviewMode.review` is used
once as fallback only when no assistant text arrived. Cancel/stop remain
the normal session interrupt. Old clients ignore unknown item types.

### Bounded Codex activity events

The `codex_*` event types project app-server progress, warnings, model routing,
verification, terminal interaction, and completion-affecting unknown items into
one bounded `codex` object. Raw Codex notification or item JSON is never
forwarded. `key` is the stable upsert key: a client replaces an earlier card
with the same key, including a later authoritative completion.

```json
{
  "type": "codex_progress",
  "session_id": "...",
  "codex": {
    "key": "review:4f0c",
    "kind": "guardian_review",
    "status": "completed",
    "title": "Guardian review",
    "text": "approved",
    "resolved": true
  }
}
```

Each string is at most 4096 bytes after control-character normalization;
`values` has at most 32 strings. Terminal interaction reports that input was
sent but never carries the input bytes. Unsupported items expose only the
sanitized item type and terminal status, and only when the completed item can
affect the turn result. Other unknown items are counted and ignored fail-closed.

### `plan` event (agent task list)

Carries the agent's execution plan (ACP `plan` updates, and the other providers'
task lists). **Each
`plan` event is the full current plan (replace-semantics), not a delta** — the
client replaces its stored plan with `entries` on every event.

```json
{
  "type": "plan",
  "session_id": "...",
  "entries": [
    { "content": "Read the config", "status": "completed", "priority": "high" },
    { "content": "Apply the migration", "status": "in_progress", "priority": "medium" }
  ]
}
```

- `status` ∈ `pending`, `in_progress`, `completed`.
- `priority` ∈ `high`, `medium`, `low`. Unknown/absent priorities map to `medium`.
- A **plan clear** is a `plan` event with an empty `entries` list; since empty
  slices are omitted on the wire, a `plan` event with no `entries` key means
  "clear the plan". ACP's `plan_removed` does **not** clear it: it removes one
  identified plan, and arrives as an `identified_plan` event (MADR 0192 D2).
- Note the asymmetry with `session_mode`, where an absent `modes` list means
  "keep what you have". Absence is a *replace* on `plan` and a *merge* on
  `session_mode`; a client that applies one rule to both either cannot clear a
  plan or silently drops its mode list.

### `identified_plan` event (an agent's identified plans)

Carries one of an ACP agent's identified plans (ACP `plan_update`), or its
removal (ACP `plan_removed`). Both are stable since ACP schema 1.35.0 (MADR
0249 Amendment A). An agent may keep
several identified plans beside the `plan` event's plan, so a client keys them
by `plan_id` and never lets one replace another (MADR 0192). The daemon
advertises ACP's `plan` client capability to every ACP agent that uses its
default client capabilities, so agents know they may send them.

```json
{
  "type": "identified_plan",
  "session_id": "...",
  "plan_id": "refactor",
  "plan_kind": "markdown",
  "plan_content": "# Refactor\n\n1. Extract the parser\n2. Add tests"
}
```

- `plan_id` names the plan. Each event restates that plan whole, so a later
  event for the same ID replaces the earlier one.
- `plan_kind` is the plan's shape:
  - `items`: a task list in `entries`, as on `plan`. An items plan with no
    `entries` key is an empty list, **not** a removal.
  - `markdown`: Markdown text in `plan_content`, capped at 32 KiB on a UTF-8
    boundary. `plan_truncated: true` means the daemon cut it.
  - A client ignores a `plan_kind` it does not know: it draws no panel for it
    and leaves the other plans as they are. A daemon before v0.27 could send
    `file` with a `plan_uri`; ACP schema 1.35.0 dropped that shape, so the
    daemon no longer sends it, and an agent's `file` plan is declined (MADR
    0249 Amendment A, AD3, AD7). A Markdown plan's file path, which the
    schema now carries, is not sent: `plan_content` is the plan.
- `plan_removed: true`, with `plan_id` and no `plan_kind`, removes that plan
  only. It never affects the `plan` event's plan or any other ID.
- A client that does not know this event type ignores it, which leaves its
  `plan` untouched. That is why identified plans do not travel on `plan`.

### `subagents` event (background agent set)

Carries the sub-agents the provider has told the daemon about. **Each
`subagents` event is the full current set (replace-semantics), not a delta** —
the client replaces its stored set with `subagents` on every event.

```json
{
  "type": "subagents",
  "session_id": "...",
  "subagents": [
    { "id": "ses_051b0561…", "name": "general",
      "task": "Read a.txt and b.txt", "status": "running" }
  ]
}
```

- `status` ∈ `running`, `completed`, `failed`.
- `id` is provider-scoped and opaque: an OpenCode child session id, a grok
  `subagent_id`, or a codex agent thread id. Clients use it only as a list key.
- `name` is the agent's role or kind (`general`, `explore`, …); `task` is what
  it was asked to do, and may be absent.
- A **clear** is a `subagents` event with an empty set; since empty slices are
  omitted on the wire, a `subagents` event with no `subagents` key means "clear
  the set". Same rule as `plan`, and the same asymmetry with `session_mode`
  noted above — absence is a *replace* here, a *merge* there.
- The daemon clears the set when the turn ends.
- **Sub-agent output never appears in the transcript.** A sub-agent reports to
  the main agent over the engine's own channel; the parent's own reply carries
  the conclusion, and this event carries the status. Clients should render it
  outside the scrolling transcript (the reference client uses a collapsible
  panel above the composer, beside the plan panel).
- Providers that do not report sub-agents never emit this event, and the set
  stays empty.

### `approval_summary` event (auto-approved permissions)

Carries every permission auto-approved so far in the current turn. Emitted only
when auto-approve is armed (a `dangerous` session mode, or `always_approve` in
provider config); a session that never auto-approves never sees this event.

```json
{
  "type": "approval_summary",
  "session_id": "...",
  "approval_group_id": "auto-approvals",
  "status": "running",
  "text": "Auto-approved (3)",
  "approvals": [
    { "tool_name": "bash", "detail": "git status",
      "time": "2026-07-29T14:02:03Z" },
    { "tool_name": "file", "detail": "header.html",
      "time": "2026-07-29T14:02:04Z" },
    { "tool_name": "bash", "detail": "make",
      "time": "2026-07-29T14:02:05Z" }
  ]
}
```

- **Upsert on `approval_group_id`, do not append.** Every event carries the full
  list from the start of the turn, so a client that appends renders the same
  approvals over and over — which is the noise this event exists to remove.
- `status` ∈ `running` (the turn is live, more may arrive), `completed` (final
  summary for this turn or for the stretch that ran under auto-approve).
- `text` is a server-generated fallback line (`Auto-approved (N)`) for a client
  that does not know this type; it renders as an ordinary system message. Per-item
  detail always comes from `approvals`, never from parsing `text`.
- `detail` is a human summary — a command, a path, a pattern list — capped at 120
  runes. Raw tool input JSON is never carried here.
- The list is capped at 512 items; beyond that the oldest are dropped.
- This is **not** an in-place update in the transport sense: it creates a
  transcript position on first emission and is delivered with ordinary control
  guarantees. The replace contract is carried entirely by `approval_group_id`.

### `available_commands` event (slash commands)

Advertised by the agent (ACP `available_commands_update`). Clients show them in the composer; **invoke by sending a normal `session.prompt`** whose text starts with `/name` (optionally followed by
args):

```json
{
  "type": "available_commands",
  "session_id": "...",
  "commands": [
    { "name": "web", "description": "Search the web", "hint": "query" },
    { "name": "plan", "description": "Create a plan", "hint": "what to plan" }
  ]
}
```

### `remote_commands` event (canonical slash commands)

The canonical vocabulary resolved for this session (MADR 0023). Emitted at
session create and again whenever the answer changes — the agent advertises its
commands, modes arrive, the first usage report lands. Replace-semantics: each
event carries the whole list. Unavailable commands are included **with a
reason**, so a client can explain rather than silently omit:

```json
{
  "type": "remote_commands",
  "session_id": "...",
  "remote_commands": [
    { "name": "help", "description": "List the commands available in this session", "available": true },
    { "name": "plan", "hint": "[off]", "description": "Plan without editing; /plan off returns to the default mode", "available": true },
    { "name": "diff", "description": "Show the file changes made in this session", "available": false,
      "reason": "grok exposes no diff over ACP — ask the agent to show its changes" }
  ]
}
```

Clients should offer the `available` entries in autocomplete and use `reason` if
they surface the rest. A daemon that sends no `remote_commands` is older than this
revision; clients fall back to their own built-in list.

### `permission_request` event (Phase 2)

```json
{
  "type": "permission_request",
  "session_id": "...",
  "permission_id": "...",
  "tool_id": "...",
  "tool_name": "Run shell",
  "text": "Run shell",
  "status": "pending",
  "options": [
    { "option_id": "allow_once", "name": "Allow once", "kind": "allow_once" },
    { "option_id": "reject_once", "name": "Reject", "kind": "reject_once" }
  ]
}
```

Client responds with `permission.respond`:

```json
{
  "v": 1,
  "type": "permission.respond",
  "id": "9",
  "payload": {
    "session_id": "...",
    "permission_id": "...",
    "option_id": "allow_once"
  }
}
```

Or `{ "cancelled": true }` to cancel.

#### Plan approval (grok)

grok asks its *client* to approve a finished plan (MADR 0022 phase 2). The daemon
raises it as an ordinary `permission_request` — no new message type — recognisable
by `tool_name: "Plan ready for review"`, with the plan markdown as `text`
(truncated at 8 KB) and three fixed options:

| `option_id` | `kind` | Meaning to the agent |
|---|---|---|
| `plan_approve` | `allow_once` | leave plan mode and start implementing |
| `plan_changes` | `reject_once` | keep planning; the agent then asks what to change |
| `plan_abandon` | `reject_always` | discard the plan and turn plan mode off |

Clients need no plan-specific code: answer with `permission.respond` as usual.
Cancelling (or letting it expire) means "keep planning" — never approve, never
abandon. `always_approve` does **not** auto-answer this request.

### `permission_resolved` event

Emitted **exactly once** for every `permission_request`, when that request leaves the
pending state for any reason. Clients that block input while a permission is pending
**must** clear that state on this event — otherwise an abandoned request (agent gave
up, turn cancelled, session closed) locks the composer forever.

```json
{
  "type": "permission_resolved",
  "session_id": "...",
  "permission_id": "...",
  "timestamp": "2026-07-19T00:00:00Z",
  "status": "resolved",
  "device_id": "dev_...",
  "option_id": "once"
}
```

`status` is one of:

- `resolved` — a decision arrived (via `permission.respond`) and was applied to the
  agent. Note this covers an explicit user *reject/cancel* too: the client's answer
  was delivered.
- `cancelled` — the request was **abandoned** and no decision will ever be applied:
  the agent-side context was cancelled, the session closed while it was pending,
  the turn ended while it was pending, or it timed out. On session close, one such
  event is emitted for every still-pending request. When a turn ends
  (`turn_complete` or `error`), the daemon emits one for every request still pending,
  after the event that ended the turn (MADR 0201 D20), so a second device or a cold
  history replay drops the card too.

`timed_out` is `true` when the `cancelled` above was specifically the
`permission_timeout_seconds` expiry rather than an agent-side abandonment. It is
absent otherwise. Clients that distinguish them can say "the request timed out"
instead of "the agent withdrew it"; clients that do not can ignore the field and
treat every `cancelled` alike.

`device_id` and `option_id` (MADR 0077, additive) record which paired device
resolved the request and which option it chose. **Both are omitted when the
resolution wasn't a single device's fresh answer**: an auto-mode-arm sweep
answering previously pending permissions in bulk, a timeout auto-cancel, or the
engine self-reporting a decision made outside mcremote entirely (caught on
resync). Clients that ignore them see the pre-0077 shape unchanged.

Beyond `permission_id`, `status`, `timed_out`, `device_id` and `option_id`, the
event carries no other request fields — in particular no `options` and no
`tool_id`. Correlate with the original `permission_request` on `permission_id`.

## Signed receipts (MADR 0077, opt-in)

Two additive message types exist only when the daemon has `receipts.enabled:
true` and a resolved permission matched `receipts.allow_patterns` — a client
that never handles them loses nothing (the daemon falls back to a
daemon-signed `receipt-unavailable` marker after 10 s). Full design, Statement
shape, and the `predicateType` registry: [docs/guides/receipts.md](receipts.md).

**`permission.receipt_request` (server → client, push).** No request `id` —
this is server-initiated, not a response. Sent only to the device that
resolved the permission:

```json
{
  "v": 1, "type": "permission.receipt_request",
  "payload": {
    "session_id": "...",
    "permission_id": "...",
    "statement": { "_type": "…", "subject": [...], "predicateType": "…", "predicate": {...}, "chain": {...} }
  }
}
```

**`permission.receipt` (client → server).** The client validates the
statement structurally (it must name this device's own chain — see
receipts.md), signs the statement JSON as an ES256 JWS compact string with
its enrolled client-identity key (ADR 0005, the same key its TLS client
certificate carries), and replies:

```json
{
  "v": 1, "type": "permission.receipt", "id": "...",
  "payload": { "session_id": "...", "permission_id": "...", "jws": "eyJ..." }
}
```

Answered with `ok` unconditionally (a late reply after the daemon's 10 s
window gets the same `ok`; the daemon has already recorded the fallback
marker). The daemon accepts the reply only from the device it asked — another
device's reply is ignored — verifies the JWS against that device's enrolled
public key, **and confirms the signed payload is semantically identical to
the statement it sent** before appending it to the receipt chain.

### Session-handoff receipts (MADR 0078)

A device-to-device session handoff produces two receipts via the *same*
`permission.receipt_request`/`permission.receipt` round trip, differing only
in `predicateType`: the releasing device signs a `session-handoff-release/v1`
statement into its chain, the claiming device a `session-handoff-claim/v1`
statement into its. Both halves carry the same subject name
(`session:<id>/handoff:<nonce>`), which links them across the two devices'
separate chains. A client's structural validation (name this device's own
chain) is unchanged; it accepts these two predicate types in addition to
`permission-decision/v1`. Gated by `receipts.handoffs` (default on when
`receipts.enabled`).

### Reading a device's own chain: `receipts.list`

**`receipts.list` (client → server).** Empty payload. Returns the calling
device's OWN receipt chain, newest first — a device can never read another
device's chain (the analog of session ownership). Each entry is the raw JWS
compact string plus the decoded Statement for display; the client re-verifies
the signature itself against the device's enrolled key before trusting it.

```json
{ "v": 1, "type": "receipts.list", "id": "...", "payload": {} }
```

Reply (`receipts.list_result`):

```json
{
  "v": 1, "type": "receipts.list_result", "id": "...",
  "payload": { "entries": [ { "jws": "eyJ...", "statement": { "_type": "…", "subject": [...], "predicateType": "…", "predicate": {...}, "chain": {...} } } ] }
}
```

Failure: `error` with code `receipts_list_failed`. The v2 `auth_ok` caps
block advertises `receipts: true` when the daemon keeps receipts, so a client
shows its receipt UI only when the feature is live.

## HTTP (non-WS)

Both endpoints are served over the same listener as `/v1/ws`, so they are
`https://` when TLS is on and must be probed with the same pinned certificate.

### `GET /healthz`

No auth — liveness only. `version` was removed deliberately: this endpoint is
reachable unauthenticated, so it must not disclose anything about the host.

```json
{ "ok": true }
```

### `GET /v1/hello`

**Requires a device token** — `Authorization: Bearer <mcr_…>`. Without one the
daemon replies `401` with `WWW-Authenticate` and a bare
`{"error":"unauthorized"}`, disclosing none of the fields below.

The payload names the host's listen address and Headscale control URL, which is
reconnaissance for anyone who can reach the port. Since the daemon may be bound
somewhere reachable by a hostile LAN, it is authenticated rather than public.

Example (authorized):

```json
{
  "version": "dev",
  "listen": "127.0.0.1:7531",
  "headscale_control_url": "http://localhost:8080",
  "protocol": 1,
  "tls_mode": "selfsigned",
  "tls_fell_back": false
}
```

`tls_mode` is the certificate mode actually in force (`selfsigned`,
`letsencrypt`, or `off`). `tls_fell_back` is `true` when `letsencrypt` was
configured but ACME issuance failed and the daemon is serving its self-signed
fallback — poll it to catch a broken renewal before the 90-day cliff. Both are
behind the device-token auth above, never on the public `/healthz`.

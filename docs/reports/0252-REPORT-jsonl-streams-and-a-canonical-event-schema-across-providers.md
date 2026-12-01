# JSONL streams and a canonical event schema across the providers and the phone

Observed 2026-11-29. **This report decides nothing.** It assesses the owner's request below against the code as it
stands, measures what it can, and lays out options. Where it recommends, it says so.

Trees read, all read-only:

| Tree | Revision |
| --- | --- |
| this repository | `master` `5ace3995`, with another stream's uncommitted 0249 work and the 0250 and 0251 files |
| `<gitrepos>/go/gobble-cli` | `main` `c447458` |
| `<gitrepos>/acp-go-sdk2` | `v1.38.0` (`0e11912`) |
| `<gitrepos>/codex` | `065e18b040` |
| `<gitrepos>/opencode` | `2204311ec6` |
| `<gitrepos>/kilocode` | `6d09546fb0` |
| `<gitrepos>/grok-build` | `2bdd1d6a` |
| `<gitrepos>/pi` | `356d346e4` (gobble's ancestor, for its JSONL rules) |

The owner's words, relayed by the coordinator on 2026-11-29, quoted exactly:

> "evaluate my request related to the magic-cli-remote schema adoption and standard creation. look at how gobble
> communicates with the phone app. assess how magic-cli-remote communicates with the phone app. analyze how the other
> providers (grok/codex/opencode/kilo) communicate with mcremote and the phone app. i am now thinking using JSONL-STREAMS
> would be the most efficient, effective, performant, flexible, and robust means to implement this. do a full assessment
> of this, all providers need to be optimized, not just gobble if at all possible, but gobble needs native optimization
> with both mcremote, the phone app, and all points between them. standardizing on a schema seems the best way to make
> this communication canonical and idiomatic. report back with thoughts, ideas, and findings. be thorough."

**Numbering.** The next free number, 0252 (`scripts/check_records.py --next`). The slug avoids the words that
`.markdownlint-cli2.jsonc` excludes from its globs.

`file:N` is a line and `file:N-M` a range. "The phone" is the Flutter app in `apps/mobile`. Paths in this repository
are shortened: `acpagent/`, `codex/`, `kilo/`, `opencode/`, `httpagent/`, `output/` and `gobble.go` are under
`internal/provider/` (`gobble.go` and `notify.go` in its `gobble/`); `ws/`, `session/`, `relay/`, `relayhost/`,
`chunkbuf/`, `event.go`, `retention.go`, `messages.go`, `store.go` and `manager.go` are under `internal/`; Dart files are
under `apps/mobile/lib/`. Upstream paths carry a prefix:

| Prefix | Tree |
| --- | --- |
| `gobble-cli:` | `<gitrepos>/go/gobble-cli/` |
| `acp-go-sdk2:` | `<gitrepos>/acp-go-sdk2/` |
| `codex:` | `<gitrepos>/codex/`; `codex:protocol/` is `codex-rs/app-server-protocol/src/protocol/` |
| `opencode:` | `<gitrepos>/opencode/` |
| `websocket:` | `github.com/coder/websocket` v1.8.15 in the Go module cache |

Associated records:

- [0250-REPORT-markdown-path-and-an-optional-schema-standard-for-the-phone-wire.md](0250-REPORT-markdown-path-and-an-optional-schema-standard-for-the-phone-wire.md)
  (cited as "0250", by section);
- [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](../decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
  and its [PLAN](../decisions/0251-PLAN-an-optional-schema-standard-for-the-phone-wire.md) (cited as "0251"), draft,
  review verdict NOT YET;
- [0068-MADR-protocol-v2-reconnect-resilient-transport.md](../decisions/0068-MADR-protocol-v2-reconnect-resilient-transport.md);
- [0024-MADR-stream-coalescing.md](../decisions/0024-MADR-stream-coalescing.md);
- the guides [protocol-v1.md](../guides/protocol-v1.md) and [protocol-v2.md](../guides/protocol-v2.md).

## 1. Summary

**The verdict on JSONL streams.** Adopt JSONL as the *framing of one canonical event line* wherever the line is not
already framed that way; do not adopt it as a replacement for the WebSocket on the phone hop, and do not expect it to
fix the 0251 review's Blocking findings.

- **Hop 1 is already JSONL** for four of the five providers. ACP (gobble, grok, OpenCode) is JSON-RPC 2.0, one message a
  line on stdio, and Codex's app-server is JSON-RPC on JSONL by default. Only Kilo uses SSE, which is itself line-framed.
  Adopting JSONL there changes nothing. The waste on hop 1 is semantic, not framing: replace-whole snapshots where the
  source has deltas.
- **Most of the measured byte win is batching, which JSONL makes natural.** On a real-shaped turn stream (§3.2), putting
  16 events as lines in one WebSocket message cuts bytes on the wire by 54% direct and 66% through the relay. A JSONL byte
  stream with one flush per event, which is what replacing the WebSocket would give, saves only 6%.
- **Each phone event pays about 24 B of per-message overhead direct, 48 B through the relay.** That is a TLS record and a
  WebSocket header per message, twice on the relay path. Today it is 45% of the bytes on the wire direct, and 62% through
  the relay. Batching amortizes it; nothing else does.
- **JSONL wins clearly where whole documents are rewritten.**
  - `history.json` is rewritten whole, up to the 32 MiB budget, every 1 to 5 s while a session streams
    (`store.go:280-309`, `manager.go:889-895`).
  - The phone cache is rewritten whole on each save (`transcript_cache.dart:314-347`).
  - An append-only JSONL log, which gobble already uses for its own sessions (`gobble-cli:session/jsonl/doc.go`) and this daemon for
    receipts (`architecture.md:95-98`), writes only what is new.
- **CPU is not the argument.** Measured per event: daemon encode plus deflate falls from 5.3 µs to 2.6 µs; phone decode
  falls from 1.54 µs to 1.13 µs (§3.4). At agent rates, neither matters.
- **JSONL solves none of the five Blocking findings.** They are state-model defects. The owner's ruling, a keyed state
  per session that is eviction-proof, is what resolves them, together with per-key versions and in-band keyframes (§7).

**The canonical schema, in five lines.**

1. One event is one JSON line: the 0251 schema's envelope (`seq`, `session_id`, `timestamp`, `type`), plus `key` and `ver`
   for keyed types. The same bytes are stored, sent, persisted and replayed: encoded once.
2. Each type declares one op, `append`, `upsert`, `replace`, `remove`, `set`, `point` or `status`, and its key. The
   generated fold in Go and Dart is the only merge code.
3. Text and tool output are append-only on the wire, so stream size is linear in output (pi's rule). Snapshots are kept
   for small keyed state only, which becomes a keyframe plus versioned deltas.
4. New fields take ACP's shapes where ACP has one: content blocks, tool content, locations. So gobble, grok and OpenCode
   map field for field, and Codex and Kilo map their native deltas in without the conversion to snapshots done today.
5. Gobble gets native optimization through negotiated `_meta.gobble` capabilities on standard ACP: live tool output as
   appends, and a declared coalescing window the daemon then does not repeat. It needs no private protocol.

**Key findings.**

- **F1. Gobble shows no live tool output.** It sends a tool's content only at `ToolEnd` (`gobble-cli:acpserver/prompt.go:115-132`).
  Its agent has no progress event (`gobble-cli:agent/event.go:14-37`), and Magic gives gobble no client terminal
  (`gobble.go:42-48`).
  So a long `go test` is a spinner until it finishes.
- **F2. Three coalescing stages stack on one stream.** gobble's 50 ms or 4 KiB (`gobble-cli:acpserver/coalesce.go:10-15`), the
  daemon's 80 ms (`acpagent/session.go:49`) and the phone's 32 ms (`transcripts_notifier.dart:56-71`). That is up to
  162 ms on a token in mid-run; the first chunk of a run is exempt in the daemon (`chunkbuf.go:11-19`).
- **F3. Native deltas become snapshots.**
  - Codex streams command output as appends (`item/commandExecution/outputDelta`, `codex:protocol/common.rs:2162`). Magic folds them
    into 8,000-byte snapshots (`codex/session.go:2597`, `protocol-v1.md:1472-1473`).
  - grok's terminal output is buffered by Magic itself and re-sent whole in each tool update (`acpagent/session.go:3085-3105`).
  - Measured on a 2,000-line run: snapshots cost 1.02 MB raw to the phone, appends 159 KB. On hop 1, ACP's replace-whole
    rule costs 9.47 MB (§3.3).
- **F4. Lossy flattening at the ACP adapter.**
  - Images, audio and embedded resources become `[image]`, `[audio]` and `[resource]` (`acpagent/session.go:3002-3021`).
  - Tool content becomes text plus diffs; `rawInput`, `rawOutput` and `locations` are dropped (`:3123-3131`).
  - Child-session updates are dropped (`:1989-1995`).
- **F5. Each event is encoded three or four times.**
  - At broadcast, in two passes (`messages.go:1381-1391`, `server.go:388`).
  - Again for every history page.
  - Again inside every whole-file `history.json` rewrite.
- **F6. Three hand-written line readers with different edge rules.**
  - acp-go-sdk2 returns a last line that has no newline (`acp-go-sdk2:connection.go:1714-1740`); Codex's reader drops it
    (`codex/transport.go:99-101`).
  - The SSE reader is a third (`httpagent/provider.go:882`).
  - The limits differ: 32 MiB for ACP, 10 MiB for Codex.
- **F7. The deflate threshold punishes small frames.** coder/websocket sends a message under 128 B uncompressed, and
  outside the shared window (`websocket:conn.go:131-134`, `websocket:write.go:110`). So 0250's compact header (record M6) made frames
  *larger* on the wire, +44% (§3.2). Compact headers should be dropped; batching gets their gain.
- **F8. Codex can suppress notifications Magic discards** (`optOutNotificationMethods`, `codex:protocol/v1.rs:66-69`), and OpenCode's
  new server filters SSE by type (`opencode:packages/server/src/handlers/event.ts:13-16`). Neither filter is used.

**Recommendation.** Option A (§9): amend 0251 to resolve its Blocking findings with the keyed state, then take JSONL where
it pays: the durable transcript, batched frames, and append-only tool output end to end, with gobble's two native
capabilities. Keep the WebSocket, the relay and permessage-deflate as they are.

## 2. The transport map today

### 2.1 Every hop

| Hop | Framing | Encoding and compression | Schema | Evidence |
| --- | --- | --- | --- | --- |
| H1a gobble, grok, OpenCode ↔ daemon | JSON-RPC 2.0, one message per line, LF or CRLF, on a per-session child's stdio | UTF-8 JSON; none | ACP schema 1.35.0, acp-go-sdk2's generated types; `_meta` and `_vendor/*` extensions | `gobble.go:68` (`gobble acp`); `architecture.md:47`; `<gitrepos>/acp-go-sdk2/connection.go:37-45`, `:1714-1740`, `:2615` |
| H1b Codex ↔ daemon | JSON-RPC without the `jsonrpc` member, one message per line on stdio (default); or one WebSocket text frame per message over a Unix socket, loopback TCP or `app-server proxy` | UTF-8 JSON; none | Codex's exported JSON Schema, `codex:codex-rs/app-server-protocol/schema/json/` | `codex/launch.go:22-32`; `codex/config.go:25-32`; `codex/transport.go:23-108`, `:126-222` |
| H1c Kilo ↔ daemon | HTTP REST, plus SSE `data:` lines from `/global/event`, one shared `kilo serve` | UTF-8 JSON; none on loopback | Kilo's OpenAPI (an OpenCode fork) | `kilo/kilo.go:1-9`; `httpagent/provider.go:824-895` |
| H1d OpenCode control plane | HTTP request and response to a `serve --stdio` child, which announces itself in one JSON line | UTF-8 JSON | OpenCode's OpenAPI (`<gitrepos>/opencode/packages/protocol/openapi.json`, 996,350 B) | `opencode/control/control.go:1-16`, `:608`, `:687` |
| H2 inside the daemon | Go structs on channels: provider, then `chunkbuf`, then `Manager.emitEvent` (stamps `seq`), then the ring of structs, then `onEvent`, then `BroadcastEvent` | `json.Marshal` twice per broadcast; `history.json` is one JSON document, rewritten whole | `event.Event`, one flat struct of 44 fields, hand-kept | `session/commands.go:1582-1622`; `ws/server.go:342-399`; `session/store.go:280-309` |
| H3 daemon ↔ phone, direct | One WebSocket text message per envelope, written one at a time from a 1,024-frame queue; a full queue drops the client | permessage-deflate, context takeover, `BestSpeed`, 128 B threshold; TLS | Protocol v1 and v2 (hand-written Go and Dart) | `ws/server.go:569-572`, `:321`, `:3698-3726`; `websocket:compress.go:155`, `websocket:conn.go:131-134` |
| H3r daemon ↔ relay ↔ phone | H3's TLS bytes, each `tcp.Read` sent as one outer binary WebSocket message, spliced message by message | outer TLS; no outer compression (the inner bytes are ciphertext) | the relay's join plane, then opaque | `relayhost/client.go:305-345`; `relay/server.go:536-549`, `:889-980` |
| H4 phone | `_onMessage` runs `jsonDecode` per frame on the UI isolate, then `Envelope.fromJson`, the 73 factories and the reducer behind a 32 ms batch | — | `models.dart` (3,205 lines), hand-written | `mcremote_client.dart:2912-2923`; `transcripts_notifier.dart:56-71` |
| H4c phone cache | One JSON file per session of *reduced items*, not events, rewritten whole in a `compute` isolate | — | the cache's own shape | `transcript_cache.dart:314-347` |
| Captures | `internal/wirecap` writes hop 1 as JSONL: the committed `frames.jsonl` fixtures | — | the provider's | `internal/provider/*/testdata/wire/*/frames.jsonl` |

### 2.2 How each provider streams, from source to phone

| Provider | Engine | Text | Tool output | Plans and state | Adapter, and what it does |
| --- | --- | --- | --- | --- | --- |
| gobble | `gobble acp` per session (ACP stdio) | `agent_message_chunk` appends, coalesced to 50 ms or 4 KiB in gobble | only at the tool's end; replace-whole content | stable `plan`, entries replaced whole (`gobble-cli:acpserver/prompt.go:222-228`) | `acpagent` with gobble's Spec: chunkbuf at 80 ms; `_gobble/retry` and `_meta.gobble` compaction handled (`gobble/notify.go`) |
| grok | `grok agent stdio` per session | ACP chunks | client terminals: Magic runs the command and holds the buffer; each tool update re-sends it whole | ACP plan; usage under `_meta` and `_x.ai/*` | `acpagent`; terminal output inlined into tool text (`acpagent/session.go:3085-3105`) |
| OpenCode | `opencode acp` per session, and a `serve --stdio` control plane | ACP chunks | ACP `tool_call_update` snapshots | ACP; child sessions by `opencode/session/child_update` | `acpagent`, plus the control client for what ACP lacks |
| Codex | one shared `codex app-server` | `item/agentMessage/delta` appends | `item/commandExecution/outputDelta` appends; `item/started` and `item/completed` carry whole items | `turn/plan/updated` replace; thread token usage | `codex` package: chunkbuf with `WithToolLaneAppend` builds 8,000 B snapshots from the appends; terminal output also travels as `codex.terminal.output`, outside history (`protocol-v2.md:159-164`) |
| Kilo | one shared `kilo serve` | `message.part.delta` appends | `message.part.updated` whole part snapshots | `session.*`, `todo`, `sync` frames | `httpagent` with Kilo's dialect: chunkbuf at 80 ms; one global SSE stream for every session, demuxed by the daemon |

### 2.3 Conversions and lossy points

| # | Where | What is converted or lost | Evidence |
| --- | --- | --- | --- |
| L1 | ACP adapter, content blocks | image, audio and embedded resource become placeholder text; a resource link becomes its name | `acpagent/session.go:3002-3021` |
| L2 | ACP adapter, tool content | flattened to text plus diffs; `rawInput` and `rawOutput` only as a short fallback; `locations` dropped | `acpagent/session.go:3123-3131`, `:2043-2082` |
| L3 | Session manager | tool text cut to 8,000 B for the phone; the whole comes back by `session.tool_output` | `output/output.go:26`; `protocol-v1.md:1442-1450` |
| L4 | Codex and grok adapters | native appends turned into growing snapshots | `codex/session.go:2597`; `acpagent/session.go:3085-3105` |
| L5 | ACP adapter | a child session's updates dropped, unless an extension carries them | `acpagent/session.go:1989-1995` |
| L6 | ACP adapter | `_meta` reaches a registered handler only on `session_info_update`, `compaction_update` and a prompt's result; on a tool call or a chunk it is not read | `acpagent/extensions.go:20-38`; `gobble.go:96-98` |
| L7 | Three coalescers | latency added three times; a gobble chunk is re-cut on the daemon's boundaries | F2 |
| L8 | Session manager | each event encoded at broadcast, per history page, and per `history.json` rewrite | F5 |
| L9 | Store | up to 5 s of events unflushed; an unclean restart mints a new epoch, and every client drops its cached `seq` | `manager.go:889-895`; `protocol-v2.md:194-205` |

## 3. Measurements

The scripts are in this session's scratch directory, `<scratch>/jsonl-streams/` (§10). All are stdlib-only and
deterministic, apart from the timings.

### 3.1 Hop 1, from the committed captures

| Fixture | Frames | Bytes | CRLF lines | Longest line | Deflate per line, takeover | One deflate stream |
| --- | --- | --- | --- | --- | --- | --- |
| gobble 0.4.0 (ACP) | 312 | 118,835 | 0 | 6,332 | 14% | 11% |
| grok 1.0.70 (ACP) | 18 | 23,935 | 0 | 5,772 | 21% | 20% |
| OpenCode 2.2.3 (ACP) | 53 | 180,627 | 0 | 81,292 | 15% | 14% |
| Codex 0.167.0 (app-server) | 29 | 10,632 | 0 | 1,396 | 24% | 21% |
| Kilo 7.8.18 (SSE) | 108 | 49,101 | 0 | 1,199 | 9% | 7% |

- **gobble's stream is mostly envelope.** `agent_message_chunk` is 254 of 312 frames and 54% of the bytes. A chunk frame
  averages 253 B, of which 61.7 B is text (24%). The rest is the JSON-RPC and ACP envelope with the 36-character session
  id, repeated in every frame.
- **Kilo is the same shape:** `message.part.delta` is 59 frames and 42% of the bytes. Its `sync` frames are another 27%.
- **No capture holds a CRLF line**, and the longest line is 81 KiB, an OpenCode `session/new` answer. Both line readers'
  limits (32 MiB and 10 MiB) are far above that.
- **One deflate stream beats per-message deflate by only 1 to 3 points.** So a "JSONL plus deflate stream" gains little
  over today's per-message deflate with context takeover.

### 3.2 Hop 3, today's frames against JSONL shapes

Inputs:

- 880 phone events from `scripts/gen-transcript-fixture.py` at 40 turns: a real grok session's 22-event turn shape;
- 288 events projected from the gobble capture, one per `session/update`. The projection is an approximation of acpagent's
  conversion, with no coalescing.

Deflate is RFC 7692's: `BestSpeed`, context takeover, the 128 B threshold. Overhead is 2 to 4 B of WebSocket header and
22 B of TLS 1.3 record per message; the relay adds an outer header and an outer record. TCP and IP headers are not
counted; with `TCP_NODELAY`, a message alone in its segment pays another 40 to 52 B.

**Grok-shaped turns, 880 events:**

| Encoding | Messages | Raw JSON | Deflated payload | Wire, direct | vs today | Wire, relay | vs today |
| --- | --- | --- | --- | --- | --- | --- | --- |
| A. Today: one message per event, v1 envelope | 880 | 296,108 | 25,484 | 46,608 | — | 67,732 | — |
| B. JSONL, 4 bare events per message | 220 | 259,148 | 22,987 | 28,325 | −39% | 33,783 | −50% |
| B. JSONL, 16 per message | 55 | 259,148 | 20,179 | 21,609 | −54% | 23,039 | −66% |
| B. JSONL, 22 per message (one turn) | 40 | 259,148 | 19,142 | 20,182 | −57% | 21,222 | −69% |
| C. JSONL byte stream, a flush per event, no WebSocket | 880 | 259,148 | 24,684 | 44,044 | −6% | 65,168 | −4% |
| D. One message per event, compact header (0250 M6) | 880 | 196,668 | 45,812 | 66,936 | +44% | 88,302 | +30% |
| D2. As D, threshold 0 | 880 | 196,668 | 22,182 | 43,306 | −7% | 64,430 | −5% |
| E. Compact header, JSONL, 16 per message | 55 | 197,548 | 18,917 | 20,347 | −56% | 21,777 | −68% |

**The gobble capture, projected, 288 events:**

| Encoding | Messages | Wire, direct | vs today | Wire, relay |
| --- | --- | --- | --- | --- |
| A. Today | 288 | 24,396 | — | 31,330 |
| B. JSONL, 16 per message | 18 | 14,599 | −40% | 15,067 |
| C. JSONL byte stream | 288 | 22,900 | −6% | 29,834 |
| D. Compact header | 288 | 40,262 | +65% | 47,504 |
| E. Compact header, JSONL, 16 per message | 18 | 13,946 | −43% | 14,414 |

**What the numbers say.**

- **The overhead is per message, not per byte.** Today's direct stream carries 25,484 B of deflated payload in
  46,608 B, so 24 B per event of record and header. Through the relay, 48 B.
- **JSONL framing alone is worth 6%,** and that is the envelope wrapper (43 B raw) going. Batching is worth 54% to 57%
  direct and 66% to 69% through the relay.
- **These are upper bounds for live streaming.** The daemon already coalesces text into one event per 80 ms, so in a
  steady stream the outbound queue rarely holds more than one frame. Batching pays in bursts:
  - a session's opening snapshots (commands, config, modes, plans);
  - parallel tool fan-out (0042 measured five calls producing six commits);
  - a slow link, mobile radio or the relay, where frames queue up.

  So batching should be opportunistic: write whatever is queued as one message, and never wait to fill one.
- **The compact header is a trap under per-message deflate.** 320 of the 880 compact frames fall under 128 B, so they
  go out raw and outside the window (D). With the threshold off it saves 7% (D2). Once events are batched it adds only 2
  points (E against B). 0250's record M6 should be dropped.

### 3.3 Tool output: replace-whole snapshots against appends

A command prints lines of about 60 B, and an update leaves every 80 ms. Deflate as above.

| Run | Shape | Frames | Raw | Deflated |
| --- | --- | --- | --- | --- |
| 200 lines (14,780 B) | hop 1, ACP replace-whole, unclipped | 25 | 200,703 | 7,732 |
| | hop 3, today's snapshot, clipped to 8,000 B | 25 | 158,739 | 5,961 |
| | append delta | 25 | 16,805 | 2,442 |
| 2,000 lines (147,800 B) | hop 1, ACP replace-whole, unclipped | 125 | 9,467,215 | 1,035,708 |
| | hop 3, today's snapshot, clipped | 125 | 1,024,867 | 40,660 |
| | append delta | 125 | 158,925 | 21,019 |

- **Hop 1 has no compression.** A gobble or ACP agent that streamed tool output by ACP's rule ("Replace the content
  collection", acp-go-sdk2 0052 F1) would send 64 times the output over the pipe, and the daemon would parse all of it.
- **The daemon's ring, history pages and `history.json` hold the raw bytes.** 125 snapshots of 8,000 B is 1 MB per
  tool call; appends are 159 KB.
- **On the wire, deflate hides most of it,** but appends still halve it (40,660 B against 21,019 B).
- **The 8,000 B cut stops being needed** for live output: the phone can keep the tail itself. `session.tool_output` stays
  for the whole.

### 3.4 CPU

The Go benchmark encodes the 880 events through a verbatim copy of `internal/event` (Apple M1 Pro, Go 1.27.4, `-count 3`,
medians):

| Step, per event | Today | Alternative | Change |
| --- | --- | --- | --- |
| Encode: envelope in two passes (`NewEnvelope`, then `json.Marshal`) | 2,675 ns, 7 allocs | one-pass envelope 2,030 ns, 4 allocs; bare JSONL line 1,767 ns, 3 allocs | −24%; −34% |
| Deflate, `BestSpeed` | 2,606 ns per message (sync flush each) | 810 ns per event in 16-line batches | −69% |

The Dart benchmark is the Dart VM, JIT, on this Mac; it is not an AOT phone, so the costs are relative:

| Step, per event | µs |
| --- | --- |
| Today's frame: `jsonDecode`, then the envelope | 1.54 |
| A bare JSONL line, `jsonDecode` | 1.13 |
| A 16-line batch, `LineSplitter`, then `jsonDecode` per line | 1.53 |
| A 16-line batch from bytes, LF scan, fused UTF-8 and JSON decoder | 1.25 |

At 100 events a second, today's daemon side costs about 0.5 ms of CPU per second, and the phone's decode about 0.15 ms
(several times that on a phone). Neither is a reason to change the wire. What batching does cut is the number of messages
that wake the phone's event loop, enter `_onMessage`, and pay a TLS record and a radio transmission: 880 messages
become 55 at 16 per message.

## 4. JSONL streams, honestly

### 4.1 What the term means

JSONL (NDJSON) is a framing: one JSON value per line, separated by LF. It defines no schema, no merge rule, no ordering
beyond the byte order of a single writer, no negotiation, no flow control, and no compression. pi states the rules this
fleet already follows (`<gitrepos>/pi/packages/coding-agent/docs/json.md:15-19`, `rpc.md:52-56`):

- split on LF only;
- strip an optional CR before it;
- never split on U+2028 or U+2029, which are legal inside JSON strings;
- read continuously, or the writer stalls.

ACP's own remote transport reached the same split. On the network, a WebSocket carries "one text frame each"; inside
the process, the SDK presents the connection "one JSON-RPC message a line, as stdio carries it"
(`<gitrepos>/acp-go-sdk2/README.md:1384-1401`). That is the model this report recommends: JSONL is the unit and the
in-process abstraction, and the network keeps its own framing.

### 4.2 What JSONL would mean at each hop

| Hop | Today | "JSONL streams" there | Worth it? |
| --- | --- | --- | --- |
| H1a, H1b ACP and Codex stdio | JSONL already | nothing to change | — |
| H1b Codex over WebSocket | one message per frame | nothing: Codex chooses the framing | — |
| H1c Kilo | SSE `data:` lines | SSE is line-framed JSON already; Kilo has no JSONL mode | no |
| H2 the ring | structs | canonical lines in the ring, with a small index (type, key, seq, size, class) | **yes** (F5) |
| H2 durable transcript | one document, rewritten whole | append-only `history.jsonl`, compacted on budget | **yes** (§1) |
| H3 phone | one message per event | several lines per WebSocket message, opportunistically | **yes** (§3.2) |
| H3 phone, without WebSocket | — | a raw JSONL byte stream over TLS | **no**: −6%, and it loses close codes (4001), ping liveness, message atomicity and the relay's per-message splice |
| H4c phone cache | reduced items, rewritten whole | canonical lines plus the keyed state, appended | **yes**: the cache becomes a replay of the wire, and plans are kept (0250 G1) |
| Corpus and captures | `frames.jsonl` | `events.jsonl` for the 0251 corpus | already the plan |

### 4.3 The concerns, one by one

| Concern | What JSONL does | What it does not do | What does it instead |
| --- | --- | --- | --- |
| Deltas | carries a delta line as easily as a full one | define a delta, or its base | the schema's ops and keys (§5.3) |
| State | — | know what the current state is | the keyed state per session (owner's ruling, §7) |
| Replay | an append-only file replays by reading it | say where to start, or what was evicted | `seq`, `first_seq` and `latest_seq` (v2 P3), and in-band keyframes |
| Eviction | an append-only log compacts by rewriting, in the background | keep the current state through eviction | the keyed state, which is not in the ring |
| Negotiation | — | anything | 0251 D8's `wire` offer, with features `batch` and `tool.append` |
| Ordering | byte order of one writer | order across writers | the daemon's single `writeLoop` per connection, as today |
| Backpressure | a pipe blocks its writer | anything on a WebSocket | today's bounded queue, plus conflation: a queued snapshot of a key is replaced by a newer one before it is written |
| Compression | a deflate stream over the lines | — | keep permessage-deflate: one stream is only 1 to 3 points better (§3.1); a batched message clears the 128 B threshold anyway |
| Resumability | byte offsets in a file | resume a socket | v2 `resume_token` and `seq`, unchanged |
| Partial lines | a crash leaves a last line without LF | — | the writer truncates its own unfinished line, as gobble does (`gobble-cli:session/jsonl/doc.go`); one shared reader (F6) |
| Windows CRLF | strip one CR before LF | — | already done by acp-go-sdk2 and Codex's reader; no capture holds one |
| Binary | nothing: base64 costs +33% | — | keep binary out of events; chunked blobs by id, as Codex's surface does (`max_binary_chunk_bytes`, `protocol-v2.md:67-74`) |
| Unicode separators | legal in strings | protect a reader that splits on them | Go's encoder escapes U+2028 and U+2029, and Dart's `jsonEncode` does not; Dart's `LineSplitter` splits on LF, CR and CRLF only. State the rule in the schema, and add a corpus line holding both characters raw |

### 4.4 Verdict

JSONL is the right *unit*: one canonical event per line, encoded once, then stored, batched, sent, persisted, captured
and replayed as the same bytes. It is the wrong *transport* for the phone hop, where the WebSocket already gives
message atomicity, liveness, close codes and a relay that splices per message.

"Efficient, effective, performant, flexible and robust" comes from four things, and JSONL is the enabler of two:

- **batching,** which JSONL makes natural: measured −54% direct and −66% through the relay, as an upper bound;
- **append-only logs,** which JSONL makes natural: write amplification gone, and an unflushed window near zero;
- **append-only deltas at the source,** which need the schema;
- **an eviction-proof keyed state,** which needs the schema and the owner's ruling.

## 5. A canonical event schema across every provider

### 5.1 Principles

- **Build on 0251, not beside it.** Its extract-first schema (D1 to D7) is the canonical schema's first revision.
  Renaming today's fields would churn 73 Dart factories for nothing, so existing names stay. New shapes follow ACP.
- **One line, one event, one op.** Each type declares exactly one op and, where keyed, its key path. The generator
  emits the fold for both languages from that.
- **Linear streams.** Anything that grows while a turn runs travels as appends. Only bounded keyed state (plans,
  commands, config, modes, sub-agents) travels as snapshots, and those become keyframes plus deltas.
- **Gobble maps natively; the others map in.** "Native" means a field-for-field projection of gobble's ACP output with
  nothing flattened, plus two negotiated capabilities. It does not mean a private protocol.

### 5.2 The line

```json
{"seq":4123,"session_id":"<id>","timestamp":"2026-11-29T10:00:01.123456789Z","type":"tool_output","tool_id":"call_7Hk2","append":"ok  pkg/sub0001  0.012s\n"}
```

- Keyed types add `key` (the key's value) and `ver`, a per-key version counted by the daemon from 1 and never reused
  within an epoch.
- The timestamp stays the daemon's string, sent verbatim and never re-formatted by Dart. Go's RFC 3339 trims trailing
  zeros and keeps nanoseconds, where Dart's `DateTime` keeps microseconds and prints fixed widths. A Dart re-encode
  therefore never equals Go's, which is one of the review's format findings.
- No float takes part in anything compared across languages. Go prints `1.0` as `1`, while Dart's `jsonDecode` and
  `jsonEncode` keep `1.0`. A `usage` cost stays as sent, and it never enters a hash.
- A WebSocket message carries either today's single envelope or, with the feature `batch`, a `{"v":2,"type":"events"}`
  header line followed by event lines. The header is not JSON-wrapped around the lines, so the receiver splits on LF
  and decodes line by line.

### 5.3 The op vocabulary

0251's merge vocabulary (`replace`, `replace-by-key`, `upsert`, `absent-keeps`) did not match how the reducers actually
merge (the review's finding). The op set below is read from the code:

| Op | Meaning | Today's types | Evidence of today's rule |
| --- | --- | --- | --- |
| `append` | concatenate onto the open item | `assistant_message_chunk`, `thought_chunk`, new `tool_output` | chunk folding (`transcripts_notifier.dart`, `_foldChunks`) |
| `upsert` | create the item by key, or update its present fields; absent keeps | `tool_call`, `tool_call_update` (key `tool_id`), `session_mode` | "replace the card detail with non-empty incoming text" (`protocol-v1.md:1472-1473`); absent-keeps (`:2322-2325`) |
| `replace` | the whole value for the key | `plan` (singleton), `identified_plan` (key `plan_id`), `available_commands`, `remote_commands`, `session_config`, `subagents`, `approval_summary` | `protocol-v1.md:2316-2325`; 0192 D3 |
| `remove` | drop the key | `transcript_remove`, `plan_removed` | tombstones (`retention.go:67-70`) |
| `set` | a session singleton | `session_title`, `session_goal`, `collaboration_mode`, `session_capabilities`, `usage_update` | — |
| `point` | a one-off transcript row, not merged | `notice`, `agent_notice`, `error`, `engine_result`, `user_message`, `artifact` | — |
| `status` | a state-machine transition | `session_status`, `turn_complete`, `permission_*`, `question_*` | `event.IsControl` (`event.go:204-274`) |

The `x-mcr-merge` keyword becomes `x-mcr-op` with these seven values, plus `x-mcr-key` for the key path. Delivery and
retention stay separate keywords, as in 0251 D2.

### 5.4 Each provider, mapped in

| Provider | Maps natively | Needs a daemon mapping | What is lost |
| --- | --- | --- | --- |
| gobble | ACP chunks, tool calls, plan, modes, config, usage, compaction, session info: field for field | `_gobble/retry` and `_meta.gobble` compaction to notices (as today) | nothing, once content blocks and locations are carried (L1, L2) |
| grok | the same ACP shapes | `_x.ai/*` usage and session notifications to `usage_update`; terminal output to `tool_output` appends | nothing: Magic owns grok's terminals, so it sees each byte as it arrives and can append, not snapshot |
| OpenCode | the same ACP shapes | `opencode/session/child_update` to a child scope (`parent_tool_id`), instead of dropping it | nothing |
| Codex | — | `item/agentMessage/delta` to `append`; `item/commandExecution/outputDelta` to `tool_output`; `item/started` and `item/completed` to `upsert`; `turn/plan/updated` to `replace`; Codex-only items stay `codex_*` types | the appends' own granularity is kept: the snapshot conversion (L4) goes |
| Kilo | — | `message.part.delta` to `append`; `message.part.updated` tool parts to `upsert`, with output growth turned into `tool_output` when the new text extends the old; `sync` stays internal | part boundaries, unless the line carries `part_id` |

### 5.5 Where gobble emits canonical events directly

| Way | What | Verdict |
| --- | --- | --- |
| a. Negotiated `_meta.gobble` capabilities on standard ACP | The client offers `clientCapabilities._meta.gobble.toolOutputAppend: true`. gobble then sends a running tool's new output as a `tool_call_update` with no `content` (ACP allows omitting unchanged fields) and `_meta.gobble.append: "<new text>"`. Its initialize answer declares `_meta.gobble.coalesce: {"ms":50,"maxBytes":4096}`. A standard client sees valid ACP. | **Recommended.** It follows gobble's existing extension contract (`gobble-cli:acpext/doc.go`), costs nothing for other clients, and gives the daemon appends to pass straight through. |
| b. A gobble-native mode (`gobble acp --wire mcr`) emitting canonical lines | A second protocol beside ACP | Rejected: two protocols to test in gobble, and the schema would then live in two repositories. |
| c. Byte-splicing gobble's JSON into the daemon's line | The daemon prefixes `seq` and the session id onto gobble's bytes, skipping a decode | Rejected: it saves about 2 µs per event (§3.4) and gives up the daemon's validation of what it relays. |

**The import-cycle constraint.** gobble must not import this repository, which already imports gobble's `acpext` module.
So the canonical types gobble needs are ACP's (it already has them) plus `acpext` names for the two capabilities. The
canonical schema itself stays in this repository, generated by `scripts/wiregen.py` per the owner's ruling. Nothing
crosses back.

## 6. Gobble's native optimization, end to end

| Point | Change | Why |
| --- | --- | --- |
| gobble `agent` | a `ToolOutput{Call, Text}` event as a tool writes, for `bash` first | F1: today nothing streams until `ToolEnd` |
| gobble `acpserver` | with `toolOutputAppend`: appends in `_meta.gobble`; without it: coalesced replace-whole snapshots through acp-go-sdk2's producer (0052) | standard clients keep working; Magic gets linear output |
| gobble `acpserver` | declare its coalescing window in initialize `_meta.gobble` | F2: the daemon can skip its own 80 ms for gobble |
| gobble `acpserver` | set ACP's `messageId` on chunks (Magic already reads it: `NativeMessageID`, `acpagent/session.go:2016`) | precise transcript replacement and removal |
| gobble `acpext` | the names: `MetaToolOutputAppend`, `MetaAppend`, `MetaCoalesce` | one contract, imported by both sides |
| acp-go-sdk2 (optional) | an append mode for the snapshot producer, behind a `_meta` key the caller names, agent-neutral | lets any agent offer appends; gobble can do without it |
| daemon, gobble's Spec | offer `toolOutputAppend`; read `coalesce`; pass appends through as `tool_output`, which needs a `tool_call_update` source for `MetaHandler` (L6) | no snapshot is rebuilt |
| daemon, ACP adapter | carry content blocks (as ACP's shapes, bounded), `locations`, and child scopes, behind a feature where meaning changes | L1, L2, L5 |
| daemon, session manager | encode each event once, at stamping; ring, broadcast, history page and `history.jsonl` share the bytes | F5 |
| daemon, ws | batch queued lines into one message (feature `batch`); conflate queued snapshots by key | §3.2 |
| relay | nothing | it splices opaque bytes |
| phone | decode lines; apply `tool_output` appends; generated fold; the cache as lines plus keyed state | §5 |

**Re-encodings that disappear on gobble's path:**

- the daemon's second coalescing pass;
- the snapshot that terminal output is rebuilt into;
- the two-pass envelope;
- the history page's re-marshal;
- the whole-file transcript rewrite.

Left are one decode of gobble's line and one encode of the canonical line. Both are cheap and both are needed: the
daemon stamps `seq` and validates.

## 7. Integration with 0251

### 7.1 Keep, change, drop

| 0251 | Disposition |
| --- | --- |
| D1 one schema file | **Keep.** It becomes the canonical schema |
| D2 `x-mcr-*` keywords | **Change:** `x-mcr-merge` becomes `x-mcr-op` plus `x-mcr-key` (§5.3) |
| D3 extract first | **Keep** |
| D4 the generator | **Keep**, as `scripts/wiregen.py` on Python 3.12 (owner's ruling), its tests beside it, run by `make test-scripts` |
| D5 Dart class by class | **Keep** |
| D6 the corpus | **Keep**, as JSONL (`events.jsonl`, `state.json`, `deltas.jsonl`) |
| D7 validation at the edges | **Change** inbound to observe and count first (owner's ruling) |
| D8 negotiation | **Keep;** add features `batch` and `tool.append` |
| D9 fan-out per feature set | **Change:** per event, at most two shared buffers, keyframe and delta, chosen per connection by the version it holds (B1) |
| D10 state document, a fold of the ring | **Change:** read from the keyed state; delivered in-band on the event stream (B2, B3) |
| D11 deltas with `base_seq` and `state_hash` | **Change:** `base_ver`; drop `state_hash` for a CRC-32 of the snapshot's content strings as UTF-8, or nothing at all (format finding) |
| D12 ring and `history.json` full events | **Change:** the ring holds canonical lines; the durable transcript becomes `history.jsonl` (record R2) |
| D13 fuzzing | **Keep** |
| D14 the measurement script | **Keep;** add §3's transport and tool-stream measurements |
| O1 compact headers | **Drop** (F7, §3.2 E against B) |
| O2 CBOR, O8 zstd | **Stay rejected** |
| O3 an `events` batch frame | **Reverse:** in scope, as feature `batch` (§3.2) |

### 7.2 The Blocking findings

The findings are named as the coordinator relayed them. The review's own text was not available to this report, so each
is restated below as this report reads it against 0251's decisions.

| # | Finding | Does JSONL resolve it? | Resolution |
| --- | --- | --- | --- |
| B1 | Shared bytes against per-connection deltas: D9 shares one buffer per feature set, but D11's `base_seq` is "last sent on this connection", so two connections need different bytes | No | Make deltas connection-independent. A delta is against the key's previous **version** in the keyed state, so its bytes are the same for every recipient. A connection holding version `n−1` gets the shared delta; any other gets the shared keyframe. That is at most two encodes per event |
| B2 | `session.state` races live deltas: the answer can be older or newer than deltas already in flight | No | Deliver the keyframe **in-band**: a heal request puts the key's keyframe into that connection's ordered queue, so it lands between deltas in order. The phone applies a delta only when `base_ver` equals what it holds, and drops older versions |
| B3 | The ring evicts state: D10 folds the ring, so an evicted snapshot cannot be folded | No | The owner's ruling: a keyed state per session, beside the ring, holding the current version of every key. It is persisted with the transcript, and the ring may evict any snapshot |
| B4 | The base content is evicted: a delta's base is no longer in the ring to verify or replay | No | Deltas never enter the ring or the durable transcript, only the wire. The base is the keyed state's previous version, which the daemon keeps until the next version is sent. Replay serves keyframes |
| B5 | An import cycle: `internal/wire` and `internal/event` need each other | No | Generate into the leaf: `internal/event/types_gen.go` (tables, ops, bounds) in package `event`, which imports nothing of this module. Validators and the fold go in `internal/wire`, which imports `event` and never the reverse |
| — | Go and Dart canonical number and time formats differ | No | No cross-language hash over re-encoded JSON (§5.2). Versions detect gaps; the corpus and fuzzing catch apply bugs |
| — | The merge vocabulary mismatches the reducers | No | §5.3's seven ops, read from the code |

## 8. Risks, migration and phasing

### 8.1 Small records

| # | Repository | Title | Scope | Depends on |
| --- | --- | --- | --- | --- |
| R1 | magic-cli-remote | 0251 Amendment A: keyed state, versions and in-band keyframes | B1 to B5, the number-and-time finding and the merge-vocabulary finding as rows; `x-mcr-op`; the owner's three rulings as rows | — |
| R2 | magic-cli-remote | The durable transcript as an append-only JSONL log, and lines encoded once | `history.jsonl` (append each event, compact on budget, truncate an unfinished last line, a one-time import of `history.json`); the ring holds lines; history pages concatenate them | R1's keyed state (persisted beside it) |
| R3 | magic-cli-remote | One JSONL reader | `internal/jsonl`: LF split, CR strip, a size cap, one rule for a last line without LF; used by Codex's transport, the history log, wirecap and the corpus | — |
| R4 | magic-cli-remote | Batched event frames and snapshot conflation | feature `batch`; opportunistic draining in `writeLoop`; conflation by key; the phone's line decoder | 0251 P6 (negotiation) |
| R5 | magic-cli-remote | Tool output as appends, end to end | `tool_output` (`append`); Codex and grok native; ACP and Kilo snapshots turned into appends when the text extends; the phone keeps the tail; feature `tool.append` | R1, R4 |
| G1 | gobble-cli | Stream a running tool's output | `agent.ToolOutput`; standard snapshots, or `_meta.gobble` appends when offered; the `acpext` names | — |
| G2 | gobble-cli | Declare the coalescing window, and set chunk `messageId` | `_meta.gobble.coalesce`; `messageId` | — |
| R6 | magic-cli-remote | Gobble's native path | offer `toolOutputAppend`; skip re-coalescing for a declared window; pass appends through | R5, G1, G2 |
| R7 | magic-cli-remote | Codex notification opt-out | `optOutNotificationMethods` for the methods Magic discards, listed from the Codex captures | — |
| R8 | magic-cli-remote (phone) | The phone cache as lines plus keyed state | replaces reduced-item snapshots; closes 0250 G1 | R1, R2 |
| A1 | acp-go-sdk2 (optional) | An append mode for the tool-call snapshot producer | agent-neutral, under a caller-named `_meta` key | G1 shows the need |

0251's P1 to P5 (extraction, generator, Dart, validation) can run beside R2 and R3: they change no byte on the wire.

### 8.2 Risks

| Risk | Mitigation |
| --- | --- |
| Batching adds latency | Opportunistic only: write what is queued, never wait. A test pins that a lone event is written at once |
| A batched message breaks the 1 MiB frame cap | Cap a batch below `max_frame_bytes`; a line too large for a batch goes alone, as today |
| An old phone receives a batch | Only with `batch` negotiated (0251 N1: no offer means today's bytes) |
| `history.jsonl` import loses a saved session | A one-time import, validated by `Store.LoadHistory`'s existing checks; the old file is kept until the next successful compaction |
| Appends diverge from the snapshot the agent meant | The `tool_call_update` at a tool's end still carries the whole content, as a keyframe; the phone replaces its tail with it |
| Kilo or ACP "extends" detection is wrong | A prefix test on bytes; anything else sends a snapshot. A corpus case per provider |
| gobble's `_meta` capability drifts | `acpext` names, imported by both; a pin test in Magic like `TestFixtureShapesAreAcpexts` |
| Owner's no-compatibility rule against negotiation | The APK ships only on a tag, so a newer daemon with an older phone is a normal case (0251 drivers); features are the minimum |
| Live measurements missing | §3 is from captures and generated shapes. R4's first row measures queue depth on a live session; no stored transcript was read |

## 9. Options for the owner

**A. Recommended: canonical events, with JSONL where it pays.**

- R1 amends 0251 so its review can pass. Then R2 and R3, then R4, then R5 with G1, G2 and R6 for gobble. R7 and R8 follow.
- WebSocket, relay and deflate stay as they are.
- Cost:
  - one amendment and about eight small records, across two repositories (three if A1 is wanted);
  - the phone gains a line decoder, `tool_output`, and a cache format;
  - each record is one decision, so the review passes stay small.
- First records: R1, then R2 and R3 in parallel.

**B. ACP all the way to the phone.**

- The phone speaks ACP over the WebSocket, in the shape of ACP's remote transport RFD, with `_mcr/*` extensions for
  sessions, ownership, history, resume, receipts and push.
- The daemon relays gobble, grok and OpenCode verbatim, and translates Codex and Kilo into ACP.
- Gobble is native by construction.
- Cost:
  - a Dart ACP client, which does not exist;
  - a rewrite of the phone's protocol layer (`models.dart`, 3,205 lines) and reducer;
  - every phone-specific surface re-expressed as an extension;
  - ACP's replace-whole tool snapshots still need an extension;
  - 0251's work largely set aside;
  - the largest option, with the longest wait.
- First record: a MADR choosing the phone's ACP profile and its `_mcr/*` extensions.

**C. JSONL framing only.**

- R1, R2, R3 and R4, and nothing provider-side.
- Cost: the smallest. It leaves gobble without live tool output (F1), Codex's appends turned into snapshots (F3), the
  flattening (F4), and triple coalescing (F2). It does not meet "all providers optimized" or gobble's native optimization.
- First records: R1, then R2.

## 10. Method and evidence

- **Scripts**, all in `<scratch>/jsonl-streams/` and not committed. Under the owner's rule that a script worth running
  twice belongs in the repository, R4 and R5 would commit the measurements as `scripts/measure_wire.py` cases (0251 D14).
  - `fixtures_survey.py`: the hop 1 survey over the committed captures (§3.1). Run as
    `python3 -I fixtures_survey.py <repository root>`.
  - `measure_transport.py`: hop 3 encodings (§3.2). Run as `python3 -I measure_transport.py grok-turns.json <gobble
    frames.jsonl> .`. Its input `grok-turns.json` is `scripts/gen-transcript-fixture.py` at 40 turns.
  - `measure_tool_stream.py`: tool output shapes (§3.3).
  - `gobench/`: the Go benchmark, a module holding verbatim copies of `internal/event/event.go` and `codex.go`;
    `go test -run '^$' -bench . -benchmem -count 3`.
  - `dartbench/bench.dart`: the Dart benchmark, `dart run dartbench/bench.dart today-frames.jsonl bare-events.jsonl`.
  - Two probes behind §4.3 and §5.2. `dartbench/splitter.dart` shows `LineSplitter` cutting `a U+2028 b U+2029 c LF d
    CR e CRLF f` into 4 lines, and `jsonEncode` leaving U+2028 raw. `gobench/probe_test.go` shows Go writing
    `"x y z"`, escaped even with HTML escaping off, and `1.0` as `1`.
- **Deflate** is zlib at level 1 (`BestSpeed`), the level coder/websocket writes with (`websocket:compress.go:155`): raw deflate,
  sync flush, the 4-byte tail stripped, the 128 B threshold applied as in `websocket:write.go:110`.
- **The gobble projection is approximate.** It is one phone event per `session/update`, without the daemon's coalescing.
  Its relative results agree with the grok-shaped stream's.
- **Not measured:**
  - live traffic or queue depth;
  - phone AOT decode cost;
  - TCP and IP header bytes;
  - the phone's negotiated deflate parameters (0251 row D6 checks them).

  No live run was made, no provider was called, and no stored transcript or credential was read.

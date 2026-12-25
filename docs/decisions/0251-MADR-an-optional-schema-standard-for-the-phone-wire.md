---
status: accepted
date: 2026-12-24
decision-makers: Project Owner
consulted: "0250-REPORT-markdown-path-and-an-optional-schema-standard-for-the-phone-wire.md, read in full; this repository at 5ace3995 (master) with the uncommitted 0249 work, read-only; (Amendment A, 2026-11-29) 0252-REPORT-jsonl-streams-and-a-canonical-event-schema-across-providers.md, read in full, and the coordinator's summary of the missing-cases review (verdict NOT YET; the review's own text was not available)"
informed: "the cross-repository coordinator, which relayed the owner's ruling"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# An optional schema standard for the phone wire

Associated plan: [0251-PLAN-an-optional-schema-standard-for-the-phone-wire.md](0251-PLAN-an-optional-schema-standard-for-the-phone-wire.md).
Source report: [0250-REPORT-markdown-path-and-an-optional-schema-standard-for-the-phone-wire.md](../reports/0250-REPORT-markdown-path-and-an-optional-schema-standard-for-the-phone-wire.md)
(cited below as "the report", by section).

**Amended 2026-11-29 (Amendment A, record pass 2).** Report 0252 and five owner rulings reshape this record: the
canonical event, a keyed state per session, per-key versions and in-band keyframes. Text below that Amendment A
changes is struck or annotated in place, never rewritten; the amendment is at the end, under More Information.

**Amended 2026-12-05 (Amendment AD).** The owner retired every row and decision whose only purpose is compatibility
with older phones, daemons or saved data, negotiation included: phone and daemon are expected to match versions. They
are struck or annotated in place, citing row W35; the amendment is the last one, under More Information.

**Pointer, 2026-12-08 (generator: contract import and keywords; added at the request of
`0246-MADR-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`, the owner's ruling "One generator
(Recommended)", row S74).** `scripts/wiregen.py` also imports the `$defs` of a sibling module's contract schema into
`schema/mcremote-wire.schema.json`, as `authcontract.*` defs, from the directory `go mod download -json` names for the
pinned `authcontract` module (its path fixed in the generator; 2026-12-08, 0246 P1 pass 2, replacing `go list -m -f
'{{.Dir}}'`, which exits 0 with an empty directory when the module is not extracted); it copies that module's golden vectors, emits the contract's Dart types into
`wire_gen.dart`, and writes no Go struct, validator type or alias for an imported def (0246 S90). Its accepted
keywords gain `x-open-enum`, `x-nullable` and `x-enum-labels`, read on imported defs only, beside the `x-mcr-*` set
(0246 D9's list is the import's own: a keyword outside it is refused by name). It also gains
`--check-rev <the parent's schema>`, the rule stated in this record's PLAN after its phase table (0246 S73). No
decision of this record changes; the schema's `rev` does not move for the import (new defs only), and its hash does.

## Context and Problem Statement

The owner's ruling on the report's options, by AskUserQuestion on 2026-11-29, quoted exactly with its label:

> **"C: schema first"**. Option text: "Build the schema standard before any plan UX; largest change, longest wait for
> visible improvement."

Separately, for
[0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md](0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md)
(v0.27.0), the owner chose **"Option 1: remove 'file' end to end now"**. The `file` plan kind and `plan_uri` are
retired there, not here. The report's option C had paired "schema first" with option 2 in 0249; that half of option C
is set aside by the second ruling. This record therefore starts from a tree with no `file` kind.

This record is the report's records M3 (one schema, extracted from Go), M4 (negotiate wire features) and M5 (keyed
snapshots as self-verifying deltas), report §5.1. M5 depends on M2's `session.state` request (report §4.5, "heal via
`session.state`"), so that part of M2 is in scope; the rest of M2 is Decision needed DN4.

### What the wire is today [observed 2026-11-29 at 5ace3995]

* **Written twice, by hand.** Go: `internal/event/event.go` (911 lines; `type Event struct` at `:652`, one flat struct
  of 44 fields) and `internal/protocol/messages.go` (1,399 lines). Dart: `apps/mobile/lib/data/protocol/models.dart`
  (3,208 lines; `class SessionEvent` at `:2755`, `SessionEvent.fromJson` at `:3048`). Nothing ties the two languages
  together; `TestEventTypesAreDocumented` (`internal/protocol/doc_coverage_test.go:44`) ties Go to the guide's prose.
* **Semantics in switches.** Delivery is `event.IsControl` (`internal/event/event.go:204`), retention is
  `event.ClassOf` (`internal/event/retention.go:57-117`), and the phone's batchable set is a third list
  (`transcripts_notifier.dart:56-71`, per the report §4.1). Eviction runs `ClassOf` in three hand-copied loops:
  `internal/session/manager.go:380-394` (`enforceHistoryBudgetLocked`), `:667-675` (`trimToLocked`) and
  `internal/session/store.go:381-391` (`boundHistoryByClass`). Each class is per *type*, so no loop can tell a
  superseded plan snapshot from the current one (report G3).
* **A precedent for one source read by both languages.** `internal/protocol/op_timeouts.json`, mirrored by
  `internal/ws/op_timeout_test.go:19` and read by `apps/mobile/test/op_timeout_ladder_test.dart:18-22` from
  `../../internal/protocol/op_timeouts.json`.
* **A precedent for a negotiated, additive v2 surface.** `AuthPayload.CodexSurfaceVersion`
  (`internal/protocol/messages.go:201-203`), offered also on `pair.claim` (`messages.go:316-325`), answered in
  `Caps.CodexSurface` (`messages.go:277`); the phone sends it at `mcremote_client.dart:2040-2041` and `:2266-2267` and
  parses it at `models.dart:113`. "Clients must tolerate unknown keys in `caps`" (`docs/guides/protocol-v2.md:110`).
  "Resume failure is not an auth failure" (`messages.go:207-208`) is the precedent for an optional field that cannot
  fail auth.
* **Fan-out.** `Server.BroadcastEvent` (`internal/ws/server.go:342`) marshals one envelope and shares the bytes
  (`writeBytes`, `server.go:3694-3697`, "marshal once, fan out"). Session events go to the owning device only; a legacy
  empty owner fans out to all authed clients (`server.go:335-341`).
* **History.** `SessionHistoryResultPayload` (`messages.go:657-671`) carries full events; the default page is 200
  events (`kHistoryFetchLimit`, `chat_models.dart:75`) under a ~512 KiB budget (`docs/guides/protocol-v1.md:887-890`).
  `history.json` is `{"events":[...]}` (`internal/session/store.go:231-234`); a shape failure is already warned by name
  and the transcript dropped (`store.go:331-348`, MADR 0141 F3).
* **Compression.** The daemon accepts permessage-deflate with context takeover (`internal/ws/server.go:571`). The phone's
  default is read from the API, not measured (report §4.5).
* **No generator, no fuzzing, no plant tool.** No Dart codegen dependency in `apps/mobile/pubspec.yaml` (no
  `build_runner`, `json_serializable` or `freezed`). No `func Fuzz` in any Go file. `tools/` holds only `vendor-icons`;
  `go-llmprovider-sdk` has a `tools/plant.py`.
* **Python rules disagree on the floor.** `AGENTS.md` ("Tests of the Python scripts") puts scripts and their `unittest`
  files in `scripts/`, run by `make test-scripts` (`Makefile:667`), written for Python 3.9. The report proposes
  `tools/wiregen.py` at 3.12 (report §4.2). DN2 asks.

### The measured case for deltas (report §4.5)

* Items plan, 17 updates: full JSON 1,001 B mean raw. A positional delta frame is about 233 B raw, −77% (the measure
  that matters for the ring, `history.json` and the 512 KiB page budget). Deflated with 40 KiB between frames, steady
  state falls from about 395 B to about 166 B per update, −58%.
* Markdown plan, 2,465 B, 11 updates: deflated, interleaved, from about 547 B to about 226 B per update, −59%.
* JSON Patch costs 21% more than positional raw and 14% more deflated. CBOR is 4% larger than JSON once deflated
  (6,994 B against 6,713 B).
* The measurements are synthetic in shape, anchored to the measured 716 B stable-plan mean
  (`internal/session/history_fixture_test.go:45`) and the gobble 0.4.0 capture. The PLAN re-measures on a local real
  `history.json`, never committed (report §5.2).

## Decision Drivers

* The owner's ruling, "C: schema first", and the 0249 ruling, quoted above.
* ~~Absent means today, byte for byte (0068 U1, `docs/guides/protocol-v2.md` compatibility matrix).~~ *(2026-11-29, Amendment C: restated: absent means today's meaning; additive keys are allowed (D8), and rows SC8 and PP10 are N1's only
  exceptions, by rulings W7 and W10.)* *(2026-12-05, Amendment AD: retired, row W35; phone and daemon match versions, AD105.)*
* ~~No backward-compatibility engineering beyond negotiation: the owner is the only user, but the APK ships only on a tag
  (report §4.3), so a newer daemon with an older phone is a normal case (0192 Amendment 1).~~ *(2026-12-05, Amendment AD:
  retired, row W35: no backward-compatibility engineering at all; a newer daemon with an older phone is a mismatch,
  AD105.)*
* The report's option C cost line: one record with several decisions makes a third build pass likelier. Phases must be
  small enough to pass review in two passes.
* ~~No byte on the wire changes until a feature is negotiated.~~ *(2026-11-29, Amendment C: restated: no meaning changes until a feature is
  negotiated; the only unnegotiated byte changes are SC8's and PP10's additive keys.)* *(2026-12-05, Amendment AD: retired, row W35; nothing is negotiated, AD106.)*

## Considered Options

* One JSON Schema as the wire's source, extracted from today's Go types first, with run-time features negotiated on
  `auth` and keyed snapshots sent as keyframes plus self-verifying deltas.
* Lockstep: the daemon requires the phone's schema revision and answers `upgrade_required`.
* Binary framing (CBOR) with a schema, no deltas.
* Hand-kept types in both languages, with a shared golden corpus only.

## Decision Outcome

Chosen option (proposed): "One JSON Schema as the wire's source, extracted from today's Go types first, with run-time
features negotiated on `auth` and keyed snapshots sent as keyframes plus self-verifying deltas", because it is the
owner's option C, it ~~changes no byte~~ changes no meaning *(Amendment C)* for a peer that offers nothing, and it is the only option that cuts the measured
plan bytes (report §4.5) while making the hand-kept semantic switches impossible to drift. *(2026-12-05, Amendment AD: "with run-time
features negotiated on `auth`" is retired, row W35: features are always on and phone and daemon match versions,
AD105 and AD106; the rest of the option stands.)*

### The decisions

* **D1. One schema file is the wire's source.** `schema/mcremote-wire.schema.json`, dialect and revision scheme per
  DN1. It describes every event type in `event.Types()`, the `event` envelope, and the request and response payloads in
  `internal/protocol/messages.go`.
* **D2. Semantics as `x-mcr-*` keywords** (report §4.2): `x-mcr-merge` (`replace`, `replace-by-key:<field>`,
  `upsert:<field>`, `absent-keeps`), `x-mcr-delivery` (`control`, `droppable`), `x-mcr-retention` (`anchor`, `content`,
  `progress`, `telemetry`, and `superseded-first` if DN4 takes it), `x-mcr-feature`, `x-mcr-bound`, `x-mcr-open` (an
  enum that is open on receipt). `x-mcr-redact` is reserved in the generator's vocabulary and assigned to no field here
  (DN8). *(2026-11-29, Amendment A: `x-mcr-merge` is superseded by `x-mcr-op` and `x-mcr-key`; `x-mcr-batch` is added; AD2.)*
* **D3. Extract first.** A Go test reflects `event.Event` and the protocol payload types (JSON tags, `omitempty`, Go
  types, doc comments) into the schema and fails when the committed schema differs. Only the `x-mcr-*` keywords are
  hand-written. Whether Go is later generated from the schema is DN6.
* **D4. A stdlib Python generator** (location and Python floor per DN2) emits, for Go: the semantic tables that replace
  the bodies of `IsControl` and `ClassOf`, the validators, and the bound constants; for Dart (approach per DN3): types,
  `fromJson`/`toJson`, validators and the same tables. It supports only the subset the wire uses (objects, `oneOf` with
  a `const` discriminator, open and closed enums, arrays, maps, `$ref`, the `x-mcr-*` keywords) and refuses anything
  else by schema path. It runs `gofmt` and `dart format` through argument lists. Its output is deterministic, and a gate
  fails when committed output differs from a fresh run. *(2026-11-29, Amendment A: DN2 ruled, AD3; the Go tables go to
  `internal/event/semantics_gen.go`, AD4; CI and formatter rules, AD5.)*
* **D5. Dart moves class by class behind the `SessionEvent` facade**, each swap proven by the corpus to change nothing.
* **D6. A shared golden corpus**, `testdata/wire-corpus/<case>/` (`events.jsonl`, `state.json`, `deltas.jsonl`), run by
  a Go test and a Dart test that must agree byte for byte, after the op-timeout precedent.
* **D7. Validation at the edges** (report §4.4). Open on receipt, closed on send: an unknown enum value or event type
  received is kept (an `Unknown` arm), one sent is an error in tests and debug builds. Daemon outbound validation runs in
  tests and `make debug` builds only. Phone inbound validation runs in debug and profile builds; a violation is counted
  in diagnostics and never throws. Daemon inbound request validation is DN7. `history.json` and phone-cache loads
  validate each event; a violating event is kept and warned once per file with its `seq` (data is never dropped for
  shape alone; the existing whole-file warnings at `store.go:331-348` stay). *(2026-11-29, Amendment A: "and phone-cache loads
  validate each event" is wrong: the cache holds reduced `ChatItem`s, not events; struck by AD7. Inbound per DN7's
  ruling and debug-build behaviour, AD6.)* *(2026-12-05, Amendment AD: the per-event check of `history.json` is
  retired with V5, row W35, AD109.)*
* *(2026-12-05, Amendment AD: retired, row W35, AD105.)* **~~D8. Optional negotiation on protocol v2.~~** `auth` and `pair.claim` may carry
  `wire: {"schema": "mcremote-wire", "rev": <n>, "features": [<id>...]}`. On a v2 connection `auth_ok` and `pair_ok`
  answer `caps.wire: {"rev": <n>, "schema_sha256": "<hex>", "features": [<intersection>]}`. Features, not versions:
  `rev` and `schema_sha256` are diagnostics. A missing, malformed or oversized offer (not an object, a non-string id,
  more than 32 ids, an id over 64 bytes, a `schema` other than `mcremote-wire`) is treated as absent, and auth proceeds.
  A v1 connection never gets features. The feature set is per connection, renegotiated on every auth, resume included.
  Only a change of meaning needs a feature; an additive field does not.
* **D9. Fan-out per feature set.** `BroadcastEvent` marshals once per distinct feature set among its recipients (one
  set for one phone) and shares bytes within a set. *(2026-11-29, Amendment A: superseded by AD9.)*
* **D10. A materialized `state` document** (feature `keyframe`). The daemon folds the ring with the generated merge
  rules into the session's keyed state: plans and their order, modes, config, commands, remote commands, sub-agents,
  goal, usage and capabilities. A new request `session.state {session_id}` returns it, with `session.history`'s owner
  check; an unknown or never-active session returns an empty state, as history returns an empty list
  (`messages.go:650-653`). With `keyframe` negotiated, `session.history_result` also carries `state` as of the page's
  first event. The phone sends `session.state` only when `caps.wire.features` lists `keyframe`. *(2026-11-29, Amendment A: "folds the ring" is
  superseded by the keyed state, AD10; delivery, atomicity and budgets by AD11, AD14, AD15.)* *(2026-12-05, Amendment AD: not a feature: `session.state`
  and history `state` serve every connection, and the phone sends `session.state` whenever it needs it, AD106.)*
* **D11. Keyed snapshots as keyframe plus delta** (~~feature `delta.keyed`~~ *(2026-12-05, Amendment AD: not a feature,
  AD106)*), for every type whose `x-mcr-merge` is
  `replace` or `replace-by-key`: `identified_plan` and `plan` first, then `subagents`, `approval_summary`,
  `available_commands`, `remote_commands` and `session_config`.
  * The first frame per key on a connection, and the first after a removal or a `session.state` heal, is the full event.
    The daemon tracks per connection the `seq` of the last frame it sent per key.
  * Later frames are deltas: the event's own `seq`, `base_seq` (the `seq` of the last frame of that key sent on this
    connection), the ops, and `state_hash` (the first eight hex digits of the SHA-256 of the canonical JSON of the
    resulting snapshot; a divergence check, not a security property).
  * *(2026-11-29, Amendment A: `base_seq` is superseded by `base_ver`, AD1 and AD11; bases by AD12; the hash by AD13; the heal by
    AD11 and AD14.)*
  * Item lists use positional ops; Markdown uses line splices `[at, delete, [insert...]]`. JSON Patch is not used
    (report §4.5).
  * The canonical JSON is a generator-owned encoder in both languages (sorted keys, no insignificant whitespace, no
    HTML escaping, one fixed escape set), not either language's default encoder.
  * A delta larger than its full event is sent as the full event. An unchanged snapshot is a delta with no ops. A
    removal (`plan_removed`) is always a full event and clears the key's tracking.
  * On an unknown `base_seq` or a `state_hash` mismatch the phone discards the delta, sends one `session.state` for that
    session (single-flight), applies the result as a keyframe and counts the heal in diagnostics.
* **D12. Deltas are a per-connection encoding only.** The ring and `history.json` hold full events; history pages carry
  full events. `history.json` gains an additive `schema_rev`; an older daemon ignores it. *(2026-11-29, Amendment A: `history.json` also
  gains the keyed state, additively, AD10.)* *(2026-12-05, Amendment AD: "an older daemon ignores it" is retired, row W35,
  AD109.)*
* **D13. Fuzzing.** Go fuzzes the delta law, `apply(a, diff(a, b)) == b` with a matching `state_hash`, over arbitrary
  entry lists and Markdown (`FuzzKeyedDelta`), and fuzzes delta application on malformed ops (`FuzzDeltaApply`): no
  panic, bounded memory, a heal signal. The Dart side replays the minimized fuzz inputs committed under `testdata/`.
* **D14. The report's measurement script is committed** as `scripts/measure_wire.py` with tests, and the PLAN records a
  re-measurement on a local real `history.json` that is never committed.

### State table

Every row's test is named; "plant" is one production change on a scratch clone, caught only by that row's test. Rows
tied to an open decision are `open` until the owner rules.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W1 | Owner ruling, AskUserQuestion 2026-11-29: **"C: schema first"** | This record (schema, generator, negotiation, `session.state`, deltas) lands before any plan UX record | none (scope) | none |
| W2 | Owner ruling for 0249: **"Option 1: remove 'file' end to end now"** | The base has no `PlanKindFile` or `PlanURI`; the schema's `plan_kind` is `items`, `markdown`, open | PLAN step P0.1 re-grounds; stops if either name remains in `internal/` | none |
| S1 | Committed schema versus `event.Event` and every protocol payload type (fields, tags, `omitempty`, types), and every `event.Types()` entry has a variant | Equal; any difference fails with the field's path | `TestWireSchemaMatchesGoTypes` (new) | change one JSON tag in `internal/event/event.go` |
| S2 | `x-mcr-delivery` per type versus `IsControl` | Equal for every type | `TestDeliveryKeywordMatchesIsControl` (new) | remove `TypeIdentifiedPlan` from `IsControl` |
| S3 | `x-mcr-retention` per type versus `ClassOf` | Equal for every type | `TestRetentionKeywordMatchesClassOf` (new) | move `TypePlan` to `ClassTelemetry` |
| S4 | Every event type carries exactly one `x-mcr-merge`, matching the documented rule (`plan` replace, `identified_plan` replace-by-key `plan_id`, `session_mode` absent-keeps; `docs/guides/protocol-v1.md:2322-2325`) | ~~Present and equal~~ *(2026-11-29, Amendment A: superseded by row S4a.)* | `TestMergeKeywordsMatchTheGuide` (new) | set `identified_plan` to `replace` in the schema |
| S5 | ~~`x-mcr-bound` versus Go constants (`maxPlanContent`, `internal/provider/acpagent/plans.go`)~~ *(2026-11-29, Amendment A: location corrected, row S5a.)* | Equal | `TestBoundKeywordsMatchConstants` (new) | change `maxPlanContent` by one |
| G1 | The generator run twice, and committed output versus a fresh run | Byte-identical | `wiregen_test.py` determinism case; the `wiregen-check` make target | hand-edit one line of the generated Go table |
| G2 | A schema construct outside the subset (`allOf`, `patternProperties`, an unknown `x-mcr-*`) | Generator exits non-zero naming the schema path | `wiregen_test.py` refusal cases | skip unknown constructs silently |
| G3 | `gofmt` or `dart format` missing or failing | Generator exits non-zero naming the tool | `wiregen_test.py` with the subprocess call patched | ignore the formatter's exit code |
| G4 | `IsControl` and `ClassOf` bodies replaced by the generated tables | Same answer for every type as the switch frozen at P1 | S2, S3 (now against `testdata/wire-semantics-p1.json`), `TestClassOfIsExhaustive` (existing) | flip one entry in the generated delivery table |
| G5 | The phone's batchable set generated from the schema | ~~Equal to today's set (`transcripts_notifier.dart:56-71`)~~ *(2026-11-29, Amendment A: superseded by row G5a.)* | `wire_tables_test.dart` (new) | drop `plan` from the generated set |
| D1 | Every corpus frame parsed by the generated Dart parser and by today's `SessionEvent.fromJson` | Equal values, before each swap | `wire_gen_parity_test.dart` (new) | the generated parser drops one field |
| D2 | Each corpus case folded by the Dart reducer after a swap | Equals `state.json` | `wire_corpus_test.dart` (new); existing `flutter test` unchanged | fold `identified_plan` as a merge |
| D3 | ~~An unknown enum value received (a `plan_kind: file` from a v0.26 `history.json`)~~ *(2026-12-05, Amendment AD: retired, W35.)* | Kept as an open value; no panel drawn | generated open-enum test; `identified_plans_test.dart` as 0249 leaves it | generated enum parser throws on an unknown value |
| D4 | ~~An unknown event type received~~ *(2026-12-05, Amendment AD: retired, W35.)* | The `Unknown` arm; ignored as today | `wire_gen_parity_test.dart` case | throw on an unknown type |
| D5 | Each corpus frame serialized by Go and by generated Dart `toJson` | Equals the corpus frame byte for byte in both languages (so Go to Dart to Go round-trips) | `TestCorpusRoundTrip` (new); `wire_corpus_test.dart` | rename one key in a generated `toJson` |
| D6 | The phone's WebSocket dial with no compression argument (`mcremote_client.dart:1155-1162`) | Offers `permessage-deflate` | `ws_compression_test.dart` (new; a local `HttpServer` records `Sec-WebSocket-Extensions`) | pass `CompressionOptions.compressionOff` |
| M1 | `scripts/measure_wire.py` on its fixture | The report's §4.5 totals for the fixture | `scripts/measure_wire_test.py` (new) | off-by-one in the frame total |
| V1 | A client request that fails its generated validator | ~~**open: DN7**~~ *(2026-11-29, Amendment A: decided, row AV1.)* | `TestInboundRequestValidation` (new) | per DN7 |
| V2 | An outbound event that fails its validator, in a test or debug build | ~~A test failure naming the type and field~~ *(2026-11-29, Amendment A: superseded by row V2a.)* | `TestEmitValidatesAgainstSchema` (new) | `plans.go` emits `plan_kind: "Markdown"` |
| V3 | A release build | No outbound validation runs | `TestOutboundValidationOffInRelease` (new; build-tag check) | enable it without the tag |
| V4 | A phone inbound violation | Debug and profile: counted in diagnostics, no throw; release: not validated | `wire_validation_test.dart` (new) | throw on a violation |
| V5 | A `history.json` event that fails its validator | Kept; one warning per file naming the first `seq` | `TestLoadHistoryKeepsInvalidEventAndWarns` (new) | drop the invalid event |
| N1 | `auth` with no `wire` (an old phone, or any v1 client) | ~~`auth_ok` and every later frame byte-identical to today's goldens~~ *(2026-11-29, Amendment C: superseded by row N1a.)* | `TestNoWireOfferIsByteIdentical` (new, one golden per feature) | always emit `caps.wire` |
| N2 | A new phone and an old daemon (`caps` without `wire`) | No feature on; no `session.state` sent; today's reducer path | `wire_negotiation_test.dart` (new) | the phone enables its own offer |
| N3 | ~~Both new~~ *(2026-12-05, Amendment AD: retired, W35.)* | `caps.wire.features` is the intersection | `TestWireFeaturesIntersect` (new) | answer the daemon's whole list |
| N4 | ~~The offer names a feature the daemon lacks~~ *(2026-12-05, Amendment AD: retired, W35.)* | Left out of the answer; no error | `TestWireFeaturesIntersect` case | echo unknown ids |
| N5 | ~~A malformed or oversized offer (D8's list)~~ *(2026-12-05, Amendment AD: retired, W35.)* | Treated as absent; auth succeeds | `TestMalformedWireOfferIsAbsent` (new) | answer `bad_payload` |
| N6 | `wire` on a connection that negotiated v1 | Ignored; no caps, no features | `TestWireOfferIgnoredOnV1` (new) | enable features on v1 |
| N7 | ~~`pair.claim` carrying `wire`~~ *(2026-12-05, Amendment AD: retired, W35.)* | `pair_ok` carries the same `caps.wire` as `auth_ok` would | `TestPairClaimNegotiatesWire` (new) | ignore the offer on `pair.claim` |
| N8 | ~~Peers' `rev` differ~~ *(2026-12-05, Amendment AD: retired, W35.)* | Features still intersect; `rev` and `schema_sha256` shown in diagnostics only | `TestWireFeaturesIntersect` case | disable features on a `rev` mismatch |
| N9 | One broadcast with recipients of two feature sets (legacy empty owner) | ~~Each recipient gets its set's encoding; one marshal per set~~ *(2026-11-29, Amendment A: superseded by row X15.)* | `TestBroadcastEncodesPerFeatureSet` (new) | send the first set's bytes to all |
| N10 | A v2 resume within the window | Features renegotiated on the new `auth`; per-key tracking starts empty | `TestResumeResetsKeyTracking` (new) | carry tracking across connections |
| K1 | `session.state` for an owned session | ~~The generated fold of the ring, in plan order~~ *(2026-11-29, Amendment A: superseded by rows K1a and K8.)* | `TestSessionStateEqualsFold` (new) | the fold loses plan order |
| K2 | Every corpus case folded by Go and by Dart | Byte-identical to `state.json` in both | `TestCorpusFold` (new); `wire_corpus_test.dart` | Go fold treats `session_mode` as replace |
| K3 | `session.state` for an unknown session, or one another device owns | ~~Empty state; the same refusal `session.history` gives~~ *(2026-11-29, Amendment A: split into rows K3a and K3b.)* | `TestSessionStateUnknownAndForeign` (new) | answer for any session |
| K4 | `session.history_result` with `keyframe` negotiated, and without | ~~With: `state` as of the page's first event. Without: no `state`, byte-identical~~ *(2026-11-29, Amendment A: superseded by rows K4a and X16.)* | `TestHistoryPageCarriesState` (new) | `state` as of the page's last event |
| K5 | A cold open whose plan was last updated before the newest 200 events | The phone shows the current plan from `state` | `cold_open_state_test.dart` (new) | the phone ignores `state` |
| K6 | Eviction under budget with superseded and current snapshots of one key | ~~**open: DN4.** If taken: superseded snapshots go before telemetry, the current one ranks as content, a removal stays an anchor, in all three loops~~ *(2026-11-29, Amendment A: out of scope, row O11.)* | `TestEvictSupersededFirst` (new; `manager.go:380`, `:667`, `store.go:381`) | rank the current snapshot as progress |
| K7 | `history.json` written during a delta session, and read by an older daemon | ~~Full events only, with `schema_rev`; the older daemon loads it~~ *(2026-11-29, Amendment A: superseded by row K7a.)* | `TestHistoryFileHoldsFullEvents` (new) | write a delta into the file |
| X1 | The first frame of a key on a connection, after a removal, or after a heal | The full event | `TestFirstFramePerKeyIsKeyframe` (new) | delta for an unsent key |
| X2 | A later snapshot of the same key with `delta.keyed` | ~~A delta: own `seq`, `base_seq`, ops, `state_hash`~~ *(2026-11-29, Amendment A: superseded by row X2a.)* | `TestPlanDeltaShape` (new; corpus `deltas.jsonl`) | `base_seq` taken from the previous ring event of any type |
| X3 | Items and Markdown changes | Positional ops; line splices | corpus `deltas.jsonl` in Go and Dart | off-by-one in a splice index |
| X4 | Arbitrary entry lists and Markdown (CRLF, no trailing newline, empty, non-BMP) | `apply(a, diff(a, b)) == b`; hash matches | `FuzzKeyedDelta` (new; Dart replays the minimized inputs) | the diff drops a last line with no newline |
| X5 | Snapshot text with `<`, `&`, U+2028, non-BMP | ~~Same `state_hash` in Go and Dart~~ *(2026-11-29, Amendment A: superseded by rows X5a and X5b.)* | corpus case `canonical-escapes` | Go hashes `encoding/json`'s default output |
| X6 | An unknown `base_seq` or a hash mismatch at the phone | ~~Delta discarded; one `session.state`; keyframe applied; heal counted~~ *(2026-11-29, Amendment A: superseded by row X6a.)* | `delta_heal_test.dart` (new) | apply the delta anyway |
| X7 | A delta that would be larger than its full event | The full event is sent | `TestDeltaFallsBackToFull` (new) | always send a delta |
| X8 | An unchanged snapshot (two identical `available_commands`) | A delta with no ops | `TestUnchangedSnapshotIsEmptyDelta` (new) | send the full event |
| X9 | `plan_removed` | Always the full event; tracking for the key cleared | `TestRemovalIsFullAndClearsKey` (new) | encode the removal as a delta |
| X10 | ~~A connection without `delta.keyed`~~ *(2026-12-05, Amendment AD: retired, W35.)* | Never a delta | `TestNoDeltaWithoutFeature` (new) | send deltas to every connection |
| X11 | The ring during a delta session | Full events only | `TestRingHoldsFullEventsUnderDeltas` (new) | store the delta in the ring |
| X12 | Malformed delta ops (indexes out of range, negative counts, oversize inserts) | No panic, bounded memory, a heal signal | `FuzzDeltaApply` (new) | drop the bounds check |
| X13 | An unclean daemon restart (new epoch; `seq` may regress, `protocol-v2.md` P3) | ~~Every key's first frame is a keyframe; the phone drops cached bases~~ *(2026-11-29, Amendment C: superseded by row X13a.)* | `TestEpochChangeResetsKeys` (new) | keep bases across epochs |
| X14 | `subagents`, `approval_summary`, `available_commands`, `remote_commands`, `session_config` | Same delta law, one corpus case each | corpus cases per type in Go and Dart | positional ops applied to `session_config`'s keyed map |
| O1 | Compact headers (report M6) | ~~Out of scope: a record of its own, only if P9's measurements justify it~~ *(2026-11-29, Amendment A: dropped, 0252 F7.)* | none | none |
| O2 | Binary framing (CBOR) | Rejected: 4% larger deflated (report §4.5) | none | none |
| O3 | An `events` batch frame | ~~Out of scope: 6 to 18 B a frame (report §4.5)~~ *(2026-11-29, Amendment A: follow-on record R4.)* | none | none |
| O4 | `plan_path` and the plan UX (report M1) | ~~**open: DN8**~~ *(2026-11-29, Amendment B: `plan_path` decided, rows PP1 to PP12; the rest of M1's UX out, row O13.)* | none | none |
| O5 | Plans in the phone cache (report G1) | ~~**open: DN4**~~ *(2026-11-29, Amendment A: follow-on record R8.)* | none | none |
| O6 | A relative-path plan refused whole (report G4) | Out of scope: a separate ruling (report §5.2) | none | none |
| O7 | "Open on host" | Not proposed (report §2.5) | none | none |
| O8 | zstd | Out of scope: needs a native plugin for a gain deflate mostly gives (report §4.5) | none | none |
| O9 | Generating Go types from the schema | ~~**open: DN6**~~ *(2026-11-29, Amendment B: decided, rows GF1 to GF6.)* | none | none |
| O10 | The relay | No change: it splices TLS bytes opaquely (`protocol-v2.md` compatibility matrix) | existing relay tests | none |

Rows: 65 (W2, S5, G5, D6, M1, V5, N10, K7, X14, O10). Open: V1, K6, O4, O5, O9. *(2026-11-29, Amendment A: 17 rows above are
 struck and replaced; the live count and open rows are in the amendment.)*

### Version skew and saved sessions

*(2026-12-05, Amendment AD: this section and its table are retired, row W35. Phone and daemon match versions (AD105);
saved data written under another schema is the PLAN's case SD (AD109).)*

| Phone | Daemon | Result | Rows |
| --- | --- | --- | --- |
| Old (no `wire`) | New | Today's bytes exactly | N1, X10 |
| New | Old (no `caps.wire`) | No features; the phone never sends `session.state` | N2 |
| New | New | Intersection; deltas only with `delta.keyed` | N3, X1-X14 |
| v1 client | New | Unchanged v1 | N6 |
| Any | New, after a rollback to old | Next auth gets no `caps.wire`; the phone falls back | N2 |

Saved sessions: `history.json` never holds a delta or a `state` document (D12, K7), so an older daemon reads a newer file and
a newer daemon reads an older one (no `schema_rev` reads as unknown). A v0.26 file's `file` plans decode as an open value
the phone does not draw (D3). The phone cache's format changes only if DN4 takes G1.

### Consequences

* Good, because the hand-kept switches (`IsControl`, `ClassOf`, the batchable set) become generated tables that cannot
  drift from one schema.
* ~~Good, because a peer that offers nothing sees no change, so the daemon and the APK can ship on their own schedules.~~
  *(2026-11-29, Amendment C: no change of meaning; it sees SC8's and PP10's additive keys.)* *(2026-12-05, Amendment AD:
  retired; the daemon, mcrelay and the APK ship together, AD105.)*
* Good, because plan updates cost about 77% fewer raw bytes in the ring, `history.json` and history pages, and a
  divergence heals in one round trip.
* Neutral, because the visible plan improvements (report M1) wait for this record, as the owner's option text says.
* Bad, because a generator and a corpus become maintained code in this tree.
* Bad, because the phone gains a second state path (keyframe plus delta) beside full events, kept honest by the corpus
  and the fuzzed law.

### Confirmation

The PLAN's gates per phase: the pre-add wrapper, `go test ./...` and `-race` through `run-heavy` or `run-on-host`,
`make test-scripts`, the Flutter trio, `make check-records`, markdownlint over these records, the generator check, and
each row's plant caught by its own test.

## Pros and Cons of the Options

### Schema, extracted first, with negotiated features and deltas (chosen, proposed)

* Good, because no byte changes until a feature is negotiated, and extraction keeps Go the truth until DN6. *(2026-12-05,
  Amendment AD: nothing is negotiated, AD106.)*
* Good, because the measured savings are in the raw bytes the ring and pages hold.
* Bad, because it is the largest of the report's options and needs nine phases.

### Lockstep on the schema revision

* Good, because there is one code path.
* Bad, because every daemon update locks the phone out until the next APK tag (report §4.3). *(2026-12-05, Amendment AD: the cost the
  owner's ruling accepts, row W35: phone and daemon are expected to match versions, AD105.)*

### CBOR with a schema

* Good, because raw frames are 13% smaller.
* Bad, because deflated frames are 4% larger, and it costs the wire-capture tools and readable goldens (report §4.5).

### A shared corpus only

* Good, because it is small.
* Bad, because the switches and both type sets stay hand-kept, and nothing cuts the snapshot bytes.

## More Information

### Decisions needed

Each has three options, recommended first. None is decided here.

* **DN1. Schema dialect and revision.** (1) JSON Schema 2020-12, `$id` ending in an integer revision; the same dialect as
  acp-go-sdk2's schema (report §4.8). (2) Draft-07 with an integer revision: wider tool support, but a second dialect in
  the fleet. (3) 2020-12 with the revision tied to release tags: readable, but the revision moves on releases with no
  wire change.
* *(2026-11-29, Amendment A: ruled, row W5.)* **DN2. Where the generator lives, and its Python floor.** (1) `scripts/wiregen.py` with `scripts/wiregen_test.py`,
  Python 3.9 as `AGENTS.md` requires, run by `make test-scripts`: no new harness. (2) `tools/wiregen.py` at 3.12 as the
  report proposes, with its own make target: newer language, a second test harness. (3) A Go program `cmd/wiregen`: one
  language for the daemon side, against the owner's Python-for-tooling rule.
* **DN3. Dart code generation.** (1) The generator writes plain Dart: no new dependency, no `build_runner`. (2) The
  generator writes annotated classes for `json_serializable` and `build_runner`: two new dev dependencies and a build
  step in CI. (3) No Dart generation: Dart stays hand-written and only the corpus and generated conformance tests bind
  it; smallest change, and the 73 factories stay hand-kept.
* *(2026-11-29, Amendment A: settled by path A and DN9; dropped, see the amendment.)* **DN4. How much of report M2 joins this record.** (1) `session.state` (needed by deltas), the history `state` keyframe
  and `superseded-first` retention (K4 to K6) join; plans in the phone cache (G1) stay in M2. (2) Only `session.state`
  joins; K4 to K6 and G1 stay in M2. (3) All of M2 joins, the phone cache included: closes G1 to G3 at once, one more
  phase.
* **DN5. Plant tooling.** (1) P0 ports `go-llmprovider-sdk`'s `tools/plant.py` into this repository with its tests. (2) A
  small record of its own adds it before P0. (3) Plants by hand on a scratch clone, each diff recorded in the PLAN; this
  needs an exception to the program rule that names `tools/plant.py`.
* **DN6. Generating Go types.** (1) Not in this record: Go types stay hand-written, the extraction test (S1) is the
  drift gate, and only tables, validators and bounds are generated. (2) A final phase here flips the source and
  replaces the flat `Event` with per-type structs: the largest churn in the tree. (3) Never: extraction stays permanent.
* *(2026-11-29, Amendment A: ruled, row W6.)* **DN7. Daemon inbound request validation.** (1) Observe: a violation is counted and logged in release, refused in
  tests and debug builds; a later record enforces once the count is zero. (2) Enforce now with `bad_payload`: a request
  accepted today, such as `session.history`'s bare `session_id` fallback (`internal/ws/server.go:1914-1926`), may be
  refused. (3) Tests only.
* **DN8. `plan_path`.** (1) Not here: report M1 follows this record and uses `x-mcr-redact`. (2) Here, as an additive
  field in P8, with the phone display left to M1. (3) Here with M1's phone display: against "before any plan UX".

### Rollout and rollback

Each phase ships in the next daemon release and the next APK tag, in any order (version skew table). P1 to P5 change no
byte on the wire. P6 adds `caps.wire` only for an offering peer. Rollback is a revert of the phase's commit; a peer then
sees no `caps.wire` and uses today's path, and `history.json` needs no migration either way. *(2026-11-29, Amendment
A: these phase numbers are the PLAN's original ones; the amended phases are in the PLAN's Amendment A, where no byte
changes before P7 and `history.json`'s additive `state` arrives in P8.)* *(2026-12-05, Amendment AD: "in any order" is retired: the
daemon, mcrelay and the APK ship together, AD105.)*

### Amendment A, 2026-11-29 (record pass 2): canonical events, a keyed state, versions and in-band keyframes

**Why.** The missing-cases review of this record returned NOT YET, with 5 Blocking and 10 Important findings. The
review's own text was not available to this amendment; each finding is answered as the coordinator relayed it and as
[0252-REPORT-jsonl-streams-and-a-canonical-event-schema-across-providers.md](../reports/0252-REPORT-jsonl-streams-and-a-canonical-event-schema-across-providers.md)
(cited as "0252", by section) reads it (0252 §7.2). The owner then commissioned 0252 and ruled on it.

#### The owner's rulings

AskUserQuestion, 2026-11-29, quoted exactly with their labels and option text:

* On 0252: **"A: canonical events, JSONL where it pays (Recommended)"**. Option text: "Amend 0251 for its five
  blockers; then an append-only transcript log, one shared JSONL reader, batched frames, tool output as appends, and two
  gobble records (live tool output, declared coalescing). ~8 small records in 2 repos; WebSocket/relay/deflate
  unchanged."
* DN9, state through eviction: **"A keyed state per session, eviction-proof (Recommended)"**. Option text: "Updated on
  every append, never evicted, saved additively in history.json."
* DN2, the generator: **"scripts/wiregen.py at 3.12; update AGENTS.md (Recommended)"**.
* DN7, inbound validation: **"Observe and count first (Recommended)"**.
* Earlier, and unchanged: **"C: schema first"** (row W1), and for 0249 **"Option 1: remove 'file' end to end now"**
  (row W2).

#### Scope: this record and the follow-on records

This record is 0252's R1 (0252 §8.1): the canonical schema, the generator, validation, negotiation, the keyed state,
in-band keyframes and keyed deltas. 0252's other records follow, each a record of its own with its own number, taken
from `scripts/check_records.py --next` when written (gobble's from gobble-cli's own tooling). 0252's A1 (acp-go-sdk2) is
not proposed: the ruling's option text names two repositories.

| Order | 0252 id | Repository | Proposed title | Depends on |
| --- | --- | --- | --- | --- |
| 1 | R1 | magic-cli-remote | This record | — |
| 2 | R3 | magic-cli-remote | One JSONL reader for every line stream | nothing; may run beside this record's P0 to P6 |
| 2 | G1 | gobble-cli | Stream a running tool's output | nothing |
| 2 | G2 | gobble-cli | Declare the coalescing window and set chunk message ids | nothing |
| 2 | R7 | magic-cli-remote | Opt out of the Codex notifications Magic discards | nothing |
| 3 | R2 | magic-cli-remote | The durable transcript as an append-only JSONL log, with lines encoded once | this record's P8 (keyed state, persisted beside the log) |
| 4 | R4 | magic-cli-remote | Batched event frames and snapshot conflation | this record's P7 (negotiation) |
| 5 | R5 | magic-cli-remote | Tool output as appends, end to end | this record, R4 |
| 6 | R6 | magic-cli-remote | Gobble's native path: appends passed through, one coalescing window | R5, G1, G2 |
| 7 | R8 | magic-cli-remote (phone) | The phone cache as lines plus the keyed state | this record, R2 |

So `batch` and `tool.append` are reserved feature names here, answered by R4 and R5; the ring holding lines and
`history.jsonl` are R2's; the phone cache is R8's.

#### The amended decisions

* *(2026-11-29, Amendment C: `ver` is the event's own `seq`, AD26.)* **AD1. The canonical line.** One event is one JSON line: the envelope (`seq`, `session_id`, `timestamp`, `type`), and
  for a keyed type `key` (the key's value) and `ver` (a per-key version counted from 1 by the daemon, never reused within
  an epoch; 0252 §5.2). The timestamp is the daemon's string, sent verbatim and never re-formatted by Dart. No float
  takes part in anything compared or hashed across languages. Existing field names stay (0252 §5.1). The daemon holds
  `key` and `ver` on every keyed event, but sends them only to a connection that negotiated `keyframe`; any other
  connection, and any history page it reads, gets today's bytes (N1, K4a). *(2026-12-05, Amendment AD: retired in part, row W35: `key` goes to every connection, AD106.)*
* *(2026-11-29, Amendment C: `plan_removed` is a field, not a type, so ops take `x-mcr-op-when`, and `collaboration_mode` is
  `upsert`, AD27.)* **AD2. Ops, keys, batching and open enums.** `x-mcr-merge` is replaced by `x-mcr-op`, one of `append`, `upsert`,
  `replace`, `remove`, `set`, `point`, `status`, and `x-mcr-key` for the key path, assigned per 0252 §5.3's table except
  `session_config` (DN10). The generated fold, in Go (`internal/wire`) and in Dart, is the only merge code for keyed
  types. `x-mcr-batch` marks the types the phone batches, replacing the list in `_isBatchableEvent`
  (`apps/mobile/lib/state/transcripts_notifier.dart:56-71`). `x-mcr-open` marks exactly the enums the daemon relays from
  an agent: the event `type` discriminator, `plan_kind`, plan entry `status` and `priority`, tool `kind` and `status`,
  `notice_severity` and config option `kind`. Enums the daemon defines itself (error codes, envelope `type`) are closed. *(2026-12-05, Amendment AD: the event `type`
  discriminator and `plan_kind` are daemon-defined and close, AD111.)*
* **AD3. The generator (DN2 ruled).** `scripts/wiregen.py` on Python 3.12, its tests `scripts/wiregen_test.py`, run by
  `make test-scripts`. `AGENTS.md`'s "Tests of the Python scripts" names the 3.12 floor for `wiregen`.
* **AD4. No import cycle (B5).** The delivery, retention, op and bound tables are generated into
  `internal/event/semantics_gen.go`, in package `event`, which imports nothing of this module. Validators, the fold,
  diff and apply, and the hash encoder are in `internal/wire`, which imports `event` and never the reverse. Tests of
  `internal/wire` are an external package (`wire_test`).
* **AD5. The generator in CI and on Windows (I6).** `make wiregen-check` runs in CI in the `go` job
  (`.github/workflows/ci.yml:42`) and the `flutter` job (`:379`). `dart format --language-version` takes the lower bound
  of `apps/mobile/pubspec.yaml`'s `environment.sdk` (`^3.12.2`, so 3.12). Output is written with LF on every host.
  Formatters are found with `shutil.which`, which finds `dart.bat` on Windows.
* **AD6. Validation behaviour (DN7 ruled; debug builds).** Inbound requests: release and debug daemons dispatch
  unchanged, count each violation per type and field, and log at warn at most once a minute per type and field; a test
  build fails. Outbound events: a test build fails; a debug build logs at error and counts, and sends the frame; a
  release build does not validate. The phone: debug and profile builds count; release does not validate.
* **AD7. The phone cache (I7).** The cache holds reduced `ChatItem`s, not events (`transcript_cache.dart:314-347`,
  0252 §2.1 H4c), so D7's "phone-cache loads validate each event" is struck. The cache's format does not change in this
  record; its existing fixtures must load and re-save byte-identical through every Dart swap (row C1). *(2026-12-05,
  Amendment AD: the frozen format and row C1 are retired, row W35, AD109; that the cache holds `ChatItem`s stands.)*
* *(2026-12-05, Amendment AD: retired, row W35, AD106.)* **~~AD8. Features in this record.~~** `keyframe` and `delta.keyed`. `delta.keyed` requires `keyframe`: an offer of
  `delta.keyed` without `keyframe` is answered without `delta.keyed` (N11). The test-only feature of P7 is registered
  only under a test build tag and never exists in a release build (N12).
* **AD9. Fan-out (B1; supersedes D9).** A full frame is encoded once and its bytes shared by every recipient that
  receives the full frame. A delta is chosen per connection from the version that connection holds; since a delta's
  bytes depend only on (`key`, `base_ver`, `ver`), recipients holding the same base may share it, but no connection
  receives a delta built for a base it does not hold (X15). An event has at most three encodings, each made at most
  once and shared: today's form (no `keyframe`), the canonical full line (`keyframe`), and a delta. *(2026-12-05, Amendment AD: two encodings, the full
  line and a delta; "today's form" is retired, AD106.)*
* **AD10. The keyed state per session (B3; DN9 ruled; supersedes "folds the ring" in D10).** Beside the ring, each
  session holds every keyed type's current snapshot with its `ver` and `seq`, updated on every append under the lock that
  stamps `seq`, never evicted. It is saved additively in `history.json` as `state`, beside `events` and `schema_rev`. An
  older daemon ignores `state`; a newer daemon reading a file without it rebuilds the state from `events`, as complete as
  those events are (K7a, K8). *(2026-12-05, Amendment AD: "an older daemon ignores `state`" and the rebuild from `events` are retired,
  row W35; a file written under another schema is the PLAN's case SD, AD109.)*
* **AD11. Atomic state, in-band keyframes, no regress (B2).** `session.state` answers and history-page `state` carry
  `as_of_seq` and, per key, `seq` and `ver`, taken atomically under the same lock as stamping and encoding. A heal
  request is not answered with state out of band: the daemon puts the key's keyframe into that connection's ordered
  outbound queue, so it lands in order between live frames. The phone applies a keyframe or `state` entry only when its
  `ver` is above the one it holds, and never lowers a held `ver`. A history page never sets a delta base. `base_seq` in
  D11 is superseded by `base_ver`.
* **AD12. Bases (B4).** The keyed state keeps one previous version per key, the only possible delta base. A connection
  whose held `ver` is not `ver − 1`, or a key whose previous version is gone, gets the full frame (X17). Previous versions
  are dropped first when a session's keyed state exceeds `keyedStateBudgetBytes`, 1 MiB (X17m).
* **AD13. `state_hash` (I1).** Kept, as the first eight hex digits of a SHA-256. Rationale: versions catch a missed or
  reordered frame, but only a hash catches a wrong apply at the right version (a diff or apply bug, or the two folds
  disagreeing on live data the corpus never held); 32 bits suffice because the peer is honest and the check is once per
  delta. Input: the keyed snapshot's payload, not the envelope, with keys sorted, no insignificant whitespace, only `"`,
  `\` and U+0000 to U+001F escaped (U+2028 and U+2029 raw); numbers and timestamps as the exact text received; invalid
  UTF-8 replaced with U+FFFD before hashing, as Go's encoder does on send. Dart keeps a second, separate encoder for Go's
  wire form (HTML escapes, U+2028 and U+2029 escaped, Go's RFC 3339 trimming; 0252 §4.3, §5.2) for the round trip of D5.
* **AD14. Budgets and heal rate (I4).** `state` counts toward the history page's ~512 KiB budget. A `state` larger than
  the budget is omitted with `state_omitted: "too_large"`, `session.state` answers `session_state_failed` with reason
  `too_large`, and the connection's held versions are cleared so every key's next frame is full (K9). The phone keeps
  one heal in flight per key; the daemon serves at most 8 heals per connection in 60 s, then sends only full frames on
  that connection and logs once (X18).
* **AD15. Errors and timeouts (I5).** K3 splits into K3a and K3b. `session_state_failed` is registered in
  `protocol.ErrorCodes()` and documented (`TestErrorCodesAreDocumented`, `internal/protocol/doc_coverage_test.go:80`).
  `session.state` gets an `op_timeouts.json` entry of 30000 ms, as `session.history` has (`op_timeouts.json:14`), with
  the phone's ladder.
* **AD16. Corpus and goldens validate (I9).** Every corpus frame and every existing golden holding phone frames
  validates against its variant (S6).
* **AD17. Minors.** The relay's inner dial negotiates as a direct connection does (N13). `maxPlanContent` is at
  `internal/provider/acpagent/plans.go:21` (S5a). Go's native fuzz corpus is not read by Dart: a Go test exports the
  minimized inputs to `testdata/wire-corpus/fuzz-replay.jsonl`, one `{"a":…,"b":…}` object per line, with a lone-CR case,
  and Dart replays it (X4a). The `state_hash` rationale is AD13; debug-build behaviour is AD6; `x-mcr-batch` and the
  `x-mcr-open` fields are AD2; the test-only feature is AD8.

#### Amended and new rows

Superseded rows above are struck in place: S4, S5, G5, V1, V2, N9, K1, K3, K4, K6, K7, X2, X5, X6, O1, O3, O5 (17).

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W3 | Owner ruling on 0252: **"A: canonical events, JSONL where it pays (Recommended)"**, option text above | This record is 0252's R1; the follow-on records are in the table above; WebSocket, relay and deflate unchanged | none (scope) | none |
| W4 | Owner ruling on DN9: **"A keyed state per session, eviction-proof (Recommended)"**, "Updated on every append, never evicted, saved additively in history.json." | AD10 | K8, K7a | theirs |
| W5 | Owner ruling on DN2: **"scripts/wiregen.py at 3.12; update AGENTS.md (Recommended)"** | AD3 | `make test-scripts` runs `scripts/wiregen_test.py` | none |
| W6 | Owner ruling on DN7: **"Observe and count first (Recommended)"** | AD6 | AV1 | AV1's |
| A1 | A keyed type's event | ~~Carries `key` and `ver`; `ver` counts from 1 per key and is never reused within an epoch~~ *(2026-11-29, Amendment C: superseded by row A1a.)* | `TestCanonicalLineShape` (new, `wire_test`) | reuse `ver` 1 after a removal |
| S4a | Every event type | One `x-mcr-op` and, where keyed, `x-mcr-key`, each matching the phone reducer's rule (`session_config` per DN10) | `TestOpKeywordsMatchTheReducers` (new); `wire_tables_test.dart` | set `identified_plan` to `upsert` |
| S5a | `x-mcr-bound` versus `maxPlanContent` (`internal/provider/acpagent/plans.go:21`) | ~~Equal~~ *(2026-11-29, Amendment C: superseded by row S5b.)* | `TestBoundKeywordsMatchConstants` (new) | change `maxPlanContent` by one |
| S6 | Every corpus frame and every existing golden holding phone frames | Validates against its variant | `TestCorpusAndGoldensValidate` (new) | narrow `plan_kind`'s enum to `items` |
| S7 | `x-mcr-open` | Exactly AD2's agent-relayed enums are open; the rest closed | `TestOpenEnumsAreAgentRelayed` (new) | mark `plan_kind` closed |
| G5a | The phone's batchable set | Generated from `x-mcr-batch`; equal to `_isBatchableEvent` | `wire_tables_test.dart` (new) | drop `x-mcr-batch` from `plan` |
| G6 | `make wiregen-check` in CI | ~~Runs in the `go` and `flutter` jobs and fails on drift~~ *(2026-11-29, Amendment C: superseded by row G6a.)* | `TestWorkflowRunsWiregenCheck` (new; reads `ci.yml`) | remove the step from the `flutter` job |
| G7 | The generator's formatter and newline handling | `--language-version` from `pubspec.yaml`; LF output; `shutil.which` finds `dart.bat` | `wiregen_test.py` cases (patched `shutil.which`, a CRLF host newline) | write with the platform newline |
| C1 | The phone cache's existing fixtures, through every Dart swap | Load and re-save byte-identical | `transcript_cache_fixture_test.dart` (new) | a generated enum's `toJson` changes a stored value's case |
| AV1 | A client request failing its validator | AD6: dispatched unchanged, counted, logged at most once a minute per type and field; a test build fails | `TestInboundRequestValidation` (new) | refuse with `bad_payload` |
| V2a | An outbound event failing its validator | AD6: a test fails naming type and field; debug logs, counts and sends; release does not validate | `TestEmitValidatesAgainstSchema` (new) | panic in a debug build |
| N11 | ~~An offer of `delta.keyed` without `keyframe`~~ *(2026-12-05, Amendment AD: retired, W35.)* | `delta.keyed` left out of the answer | `TestWireFeaturesIntersect` case | answer `delta.keyed` alone |
| N12 | A release build | The test-only feature is not registered | `TestTestFeatureAbsentInRelease` (new; build-tag check) | register it without the tag |
| N13 | A connection through the relay (`relayhost` inner dial) | ~~Negotiates `caps.wire` as a direct connection does~~ *(2026-11-29, Amendment C: superseded by row N13a.)* | `TestRelayCarriesWireNegotiation` (new) | answer `caps.wire` only on the direct listener |
| X15 | One event; recipients holding different versions | The full frame encoded once and shared; a delta only to a connection holding `ver − 1` | `TestBroadcastFullSharedDeltaPerBase` (new) | send the delta to every `delta.keyed` connection |
| K8 | Every snapshot of a key evicted from the ring | The keyed state still holds its snapshot, `ver` and `seq`; `session.state` and a reload from `history.json` return it | `TestStateSurvivesEviction` (new) | rebuild the state from the ring |
| K1a | `session.state` for an owned session | The keyed state, in plan order | `TestSessionStateEqualsKeyedState` (new) | lose plan order |
| K7a | `history.json` saved, then read by an older daemon and by a newer one | `events` plus additive `state` and `schema_rev`; the older loads `events`; the newer, reading an old file, rebuilds state from `events` | `TestHistoryFileCarriesKeyedState` (new) | omit `state` on save |
| K3a | `session.state` for an unknown or never-active session | Empty state, `as_of_seq` 0 | `TestSessionStateUnknown` (new) | answer an error |
| K3b | `session.state` for another device's session | The refusal `session.history` gives today | `TestSessionStateForeign` (new) | answer for any session |
| K4a | `session.history_result` with `keyframe`, and without | With: `state` (`as_of_seq`, per-key `seq` and `ver`) taken when the page is taken. Without: no `state`, byte-identical | `TestHistoryPageCarriesState` (new) | omit per-key `ver` |
| X16 | A history page or heal racing live frames | Taken atomically with stamping; the phone never lowers a held `ver`; a page never sets a delta base | `TestStateAtomicWithStamping` (new; under `-race`); `history_state_no_regress_test.dart`, `inband_keyframe_order_test.dart` (new) | one per test: take the snapshot outside the lock; apply a lower `ver`; set a base from a page |
| X17 | A connection holding a `ver` other than `ver − 1`, or a key without a previous version | The full frame | `TestDeltaNeedsHeldBase` (new) | diff against an empty base |
| X17m | A session's keyed state past 1 MiB | Previous versions dropped first; current versions kept | `TestKeyedStateMemoryBound` (new) | never drop previous versions |
| X2a | A later snapshot with `delta.keyed` and the base held | ~~A delta line: envelope, `key`, `ver`, `base_ver`, ops, `state_hash`~~ *(2026-11-29, Amendment C: superseded by row X2b.)* | `TestPlanDeltaShape` (new; corpus `deltas.jsonl`) | `base_ver` from another key |
| X4a | Fuzz inputs replayed by Dart | Exported to `fuzz-replay.jsonl` with a lone-CR case; Dart's result equals Go's | `TestExportFuzzReplay` (new); `fuzz_replay_test.dart` (new) | Dart splits on a lone CR |
| X5a | `<`, `&`, raw U+2028 and U+2029, non-BMP, `1`, `1.0`, 2^53+1, timestamps with trailing zeros | Same `state_hash` in Go and Dart (AD13) | corpus case `canonical-hash` | Dart hashes `jsonEncode`'s output |
| X5b | A snapshot string with invalid UTF-8 on the daemon | U+FFFD before hashing; equals the phone's hash of what it received | corpus case `invalid-utf8`; `TestHashReplacesInvalidUTF8` (new) | hash the raw bytes |
| X5c | Dart's round trip of a Go frame | Uses the Go-wire-form encoder, not the hash encoder | `wire_corpus_test.dart` round-trip case | use the hash encoder |
| X6a | An unknown `base_ver` or a hash mismatch at the phone | Delta dropped; one heal per key in flight; the keyframe arrives in-band; heal counted | `delta_heal_test.dart`; `TestHealIsInBand` (new) | answer the heal in the reply payload |
| X18 | More than 8 heals on one connection in 60 s | Full frames only on that connection; one log line | `TestHealRateBound` (new) | no bound |
| K9 | A `state` larger than the page budget | AD14: omitted with `state_omitted`; `session_state_failed` (`too_large`); held versions cleared | `TestStatePastPageBudget` (new) | send the oversize `state` |
| E1 | `session_state_failed` and `session.state` | Registered and documented; an `op_timeouts.json` entry with the phone's ladder | `TestErrorCodesAreDocumented` (existing); `op_timeout_test.go`, `op_timeout_ladder_test.dart` (existing) | remove the `op_timeouts.json` entry |
| K10 | `session_config` in the fold and deltas | ~~**open: DN10**~~ *(2026-11-29, Amendment B: decided, rows SC1 to SC14.)* | `TestSessionConfigFold` (new) | per DN10 |
| O11 | `superseded-first` retention | Out of scope: unnecessary once the keyed state never evicts (0252 §7.2 B3); a follow-up if eviction pressure is measured | none | none |
| O12 | 0252's R2 to R8, G1 and G2 | Follow-on records, table above | none | none |

Rows now: 88 live (65 − 17 struck + 40 above). Open: K10 (DN10), O4 (DN8), O9 (DN6). *(2026-11-29, Amendment B: all three
decided; the count is in Amendment B.)*

#### Residual decisions

DN4 is settled by path A and DN9, and dropped: the keyed state, `session.state`, in-band keyframes and history `state`
are in (AD10, AD11); the phone cache is R8's; `superseded-first` is out (O11). DN1, DN3, DN5, DN6 and DN8 stand,
re-grounded below; DN10 is new. Three options each, recommended first.

* *(2026-11-29, Amendment B: ruled, row W7.)* **DN10 (review I2). The merge rule for `session_config`.** The guide says "A full list replaces the current option
  list; a single-option update merges by `id`" (`docs/guides/protocol-v1.md:2032-2033`), but no field tells a full list
  from a single update. The phone always merges by `id` and never removes an option
  (`apps/mobile/lib/data/chat/transcript_reducer.dart:181-197`). 0252 §5.3 lists it under `replace`. (1) The phone's
  behaviour: `upsert`, key `id` within `config_options`, the guide corrected; no behaviour change, and an option an
  agent drops stays on the phone (a follow-up). (2) The guide's: a new field marking a full list; a wire change and a
  new phone rule inside this record. (3) Exclude `session_config` from the generated fold and deltas; its reducer stays
  hand-kept until a record rules it.
* *(2026-11-29, Amendment B: ruled, row W8.)* **DN1. Dialect and revision.** 0252 does not choose; acp-go-sdk2's schema is 2020-12 (0250 §4.8). (1) 2020-12 with an
  integer revision. (2) Draft-07 with an integer revision. (3) 2020-12 with the revision tied to release tags.
* *(2026-11-29, Amendment B: ruled, row W9.)* **DN3. Dart code generation.** 0252 does not choose. AD13 needs the Dart decoder to keep the received text of numbers
  and timestamps: plain generated Dart can; `json_serializable` needs custom converters. (1) Plain generated Dart, no
  new dependency. (2) `json_serializable` and `build_runner`. (3) No Dart generation; corpus and conformance tests only.
* *(2026-11-29, Amendment B: ruled, row W11.)* **DN5. Plant tooling.** Unchanged by path A. (1) Port `go-llmprovider-sdk`'s `tools/plant.py` in P0. (2) A small record
  of its own first. (3) Plants by hand, each diff in the PLAN, with an exception to the program rule.
* *(2026-11-29, Amendment B: ruled, row W10.)* **DN6. Generating Go types.** 0252 keeps today's names (§5.1) and puts lines in the ring in R2; neither needs the
  flip. (1) Not in this record; S1 stays the drift gate. (2) A final phase here. (3) Never.
* *(2026-11-29, Amendment B: ruled, row W10.)* **DN8. `plan_path`.** None of path A's records carries it. (1) A record of its own after path A's records. (2) A final
  phase of this record. (3) With R5.

### Amendment B, 2026-11-29: the residual decisions ruled

#### The owner's rulings

AskUserQuestion, 2026-11-29, quoted exactly with their labels and option text:

* DN10, the `session_config` merge rule: **"Full-list replace everywhere"**. Option text: "Change the phone and the
  legacy wire too (a new full-list marker); cleanest end state, most version-skew risk." Not the recommendation; the
  owner asked for the pros and cons and chose it knowingly.
* DN1: **"2020-12 with an integer revision (Recommended)"**.
* DN3: **"Plain generated Dart, no build_runner (Recommended)"**.
* DN6 and DN8, the scope: **"Both as final phases of 0251"**. Option text: "One larger record." Not the recommendation.
* DN5, the plant tool: the owner asked "why isn't the plants tooling implemented in the go-shared repo which exists to
  house shared go tooling?" and ruled **"House it in go-shared now; consumers use that (Recommended)"**.

No decision is left open. The records stay `proposed` until the owner approves the plan.

#### What ACP says about config option updates [verified 2026-11-29]

ACP's own update carries the complete list. acp-go-sdk2 `v1.38.0` (checkout at `89083a5`, one commit past the tag;
`git diff --stat v1.38.0 -- types_gen.go schema/` is empty): `ConfigOptionUpdate.ConfigOptions` is "The full set of
configuration options and their current values." (`types_gen.go:2571-2572`), and so are the `config_option_update`
session update (`:15725-15726`) and the `session/set_config_option` response (`:17480-17481`); the same words are in
`schema/schema.json:3507` and `:4531`. The spec page
([Session Config Options](https://agentclientprotocol.com/protocol/v1/session-config-options)) says the set response
"**MUST** respond with the complete list of all configuration options and their current values", and the notification
"also contains the complete configuration state". It does not say in words that an omitted option is removed; a
complete state implies it, and this record decides it (SC4).

Today only two producers emit `session_config`: `acpagent`'s `emitConfigOptions` (`internal/provider/acpagent/session.go:2503`),
which maps ACP's complete list but drops an empty one (`:2541-2543`), and the fake's `SetConfigOption`
(`internal/provider/fake/fake.go:239-254`), which echoes one option. The phone cache stores no config options
(`apps/mobile/lib/data/chat/transcript_cache.dart:326-340`).

#### The amended decisions

* *(2026-12-05, Amendment AD: the marker is retired, row W35; an absent `config_options` still means the empty list,
  AD107.)* **~~AD18. The full-list marker (DN10).~~** `session_config` gains `config_options_full: true` on the legacy wire, with no
  feature negotiation (the ruling's "legacy wire too"). With the marker, `config_options` is the complete list, and an
  absent `config_options` key means the empty list.
* **AD19. The bridge always sends the full list.** The session manager holds `session_config` in the keyed state
  (AD10). A provider's update is complete by default; a provider that sends one option marks it partial with an
  internal field (`ConfigOptionsPartial`, `json:"-"`), which only the fake sets. A partial update merges by `id` into the
  keyed state; a complete one replaces it. Either way the bridge emits the whole current list with the marker. An ACP
  update with no options is a complete, empty state: `emitConfigOptions` stops dropping it, and the bridge sends the
  marker with no `config_options`. *(2026-12-05, Amendment AD: with no marker, AD107.)*
* *(2026-11-29, Amendment C: `x-mcr-op-unmarked` is superseded by `x-mcr-op-when`, AD27; nil against empty, AD28.)* *(2026-12-05, Amendment AD: the unmarked merge is retired, row W35; the phone replaces with every frame, AD107.)*
  **AD20. The phone replaces.** With the marker, the phone replaces its option list with the frame's (empty included),
  so an option the agent removed disappears. Without the marker (an old bridge, or a replayed `history.json` an old
  bridge wrote), it merges by `id` as today and never drops an option. The generated fold in Go and Dart carries the
  same two rules: `x-mcr-op: replace`, and `x-mcr-op-unmarked: upsert:id` keyed on `config_options_full`.
* *(2026-12-05, Amendment AD: retired, row W35, AD107.)* **~~AD21. Skew, saved sessions, the cache.~~** An old phone ignores the unknown key and merges a full list as today, so a
  removed option lingers there, as it does today. A saved `history.json` replays each frame by its own rule, in `seq`
  order. An older daemon reading a newer `history.json` drops the unknown marker and serves unmarked frames, so a new
  phone merges them: today's behaviour, not a failure. The phone cache holds no config options and does not change.
* **AD22. Go types generated (DN6).** Final phases: `scripts/wiregen.py` generates the `Event` carrier and its
  sub-structs into `internal/event/types_gen.go`, byte-identical on the wire, with `Bytes`; then the protocol payload
  structs; then a typed constructor per event type that sets that type's fields and checks its `required` set; then
  every producer uses the constructors, and no hand-built `event.Event` literal remains outside generated code and
  tests. The flat struct stays as the generated carrier that the ring, the encoders and history share; what is replaced
  is its hand-written definition and hand-built literals. From the first of these phases the schema is the source, and
  S1's extraction test gives way to the generated-equals-committed check (GF2).
* **AD23. `plan_path` (DN8), from 0250's M1 (§2.5).** The daemon computes a display path lexically from the agent's
  `path` on a `markdown` plan: `filepath.Clean`, then the first rule that applies.
  * Under the session's `cwd`: `filepath.Rel` with forward slashes; `plan_path_root: "workspace"`.
  * Under the daemon user's home: `~/` plus the relative path; `plan_path_root: "home"`.
  * Anywhere else: the base name only; `plan_path_root: "outside"`.
  * A `Rel` result starting with `..` falls through to the next rule. The daemon never reads, stats or resolves the
    file. A result over 512 bytes falls back to the base name; a base name over 512 bytes sends no `plan_path`. The
    field carries `x-mcr-redact: display-path`. It is additive, so it needs no feature. The raw path is never carried
    or logged.
  * 0250's "another ACP session root" rule is dropped: Magic records no additional session roots (a `git grep -i
    additionalDirectories -- 'internal/*.go'` finds nothing).
  * The phone shows `plan_path` under a Markdown plan's title with a copy action, today's `file` panel row
    (`plan_document_panel.dart:93-115`, per 0250) kept for the `markdown` kind. *(2026-11-29, Amendment C: 0249's diff deletes that row, so P25 builds it fresh, AD30.)* The rest of M1 (heading titles,
    task-box progress, full screen, revision diffs, "Plans (n)", tool links, `session.plan_content`) is out (O13).
* **AD24. Plants (DN5).** P0 ports nothing. Plants use go-shared's `scripts/plant.py` from the sibling checkout
  (`<gitrepos>/go/go-shared`), added by a go-shared record being drafted now, to be named here when it has a number.
  That record is a dependency of P0.
* **AD25. Dialect and Dart (DN1, DN3).** JSON Schema 2020-12, `$id` ending in an integer revision. Dart is plain code
  written by the generator, with no new dependency and no `build_runner`; its decoder keeps the received text of numbers
  and timestamps for AD13.

#### New rows

Struck above: K10, O4, O9 (3).

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W7 | Owner ruling on DN10: **"Full-list replace everywhere"**, option text above | AD18 to AD21 | SC1 to SC14 | theirs |
| W8 | Owner ruling on DN1: **"2020-12 with an integer revision (Recommended)"** | AD25 | S1 (`$schema` and `$id` checked) | set `$schema` to draft-07 |
| W9 | Owner ruling on DN3: **"Plain generated Dart, no build_runner (Recommended)"** | AD25 | `wire_gen_parity_test.dart`; `pubspec.yaml` gains no dependency (`TestPubspecHasNoCodegenDependency`, new) | add `build_runner` to `dev_dependencies` |
| W10 | Owner ruling on DN6 and DN8: **"Both as final phases of 0251"**, "One larger record." | AD22, AD23 | GF1 to GF6, PP1 to PP12 | theirs |
| W11 | Owner ruling on DN5: **"House it in go-shared now; consumers use that (Recommended)"** | AD24 | P0 checks go-shared's `scripts/plant.py` exists and its own tests pass | none |
| SC1 | A `session_config` the new bridge emits | The complete list from the keyed state, with `config_options_full: true` | `TestSessionConfigAlwaysFullWithMarker` (new) | emit the provider's list unmerged |
| SC2 | A partial update (the fake's `SetConfigOption`) | Merged by `id` into the keyed state; the full list emitted | `TestPartialConfigMergedIntoFullList` (new) | replace the list with the partial |
| SC3 | An ACP `config_option_update`, `session/new` or `session/set_config_option` answer | Complete: replaces the keyed state's list | `TestACPConfigUpdateIsComplete` (new) | mark ACP updates partial |
| SC4 | An option absent from a complete list | Removed in the keyed state and on a new phone | `TestFullListRemovesOption` (new); `session_config_replace_test.dart` (new) | keep absent options |
| SC5 | A complete list with no options | The marker with no `config_options`; the phone's list empties | `TestEmptyFullListClears` (new); `session_config_replace_test.dart` case | keep the early return at `session.go:2541` |
| SC6 | A marked frame at a new phone | The list replaced whole | `session_config_replace_test.dart` | upsert on a marked frame |
| SC7 | ~~An unmarked frame at a new phone (an old bridge, or replay of an old bridge's `history.json`)~~ *(2026-12-05, Amendment AD: retired, W35.)* | Merged by `id`, as today; no option dropped | `session_config_legacy_merge_test.dart` (new) | replace on an unmarked frame |
| SC8 | ~~A new bridge and an old phone~~ *(2026-12-05, Amendment AD: retired, W35.)* | Today's frame plus one additive key; the old phone merges as today | `TestSessionConfigMarkerIsAdditive` (new, golden); `unknown_key_tolerance_test.dart` (new; the parser ignores unknown keys) | Go: rename `config_options`; Dart: `fromJson` throws on an unknown key |
| SC9 | ~~A saved session mixing unmarked and marked frames~~ *(2026-12-05, Amendment AD: retired, W35.)* | Each frame by its own rule, in `seq` order; Go and Dart folds equal | corpus case `session-config-skew` in both languages | fold every frame as replace |
| SC10 | ~~A newer `history.json` read by an older daemon~~ *(2026-12-05, Amendment AD: retired, W35.)* | The marker is dropped on decode; frames served unmarked; the phone merges | `TestUnmarkedReadOfMarkedHistory` (new; decodes into a struct without the field) | none: the outcome is the older daemon's, pinned by the test |
| SC11 | The phone cache | Holds no config options; unchanged; C1's fixtures still re-save byte-identical | C1 | C1's |
| SC12 | The guide's merge sentence (`protocol-v1.md:2032-2033`) | Replaced: marked frames replace, unmarked merge by `id` | `TestEventTypesAreDocumented` (existing); docs row | none |
| SC13 | `session_config` deltas (X14) | The full list is the snapshot; positional ops | X14 | X14's |
| SC14 | `session_config` in the generated fold | ~~`x-mcr-op: replace` with `x-mcr-op-unmarked: upsert:id`~~ *(2026-11-29, Amendment C: superseded by row S8.)* | `TestSessionConfigFold` (new) | drop `x-mcr-op-unmarked` |
| PP1 | A plan `path` under the session's `cwd` | Relative, forward slashes; root `workspace` | `TestPlanPathDisplay` (new, table) | send the raw path |
| PP2 | A `path` under the home directory, outside `cwd` | `~/` plus relative; root `home` | `TestPlanPathDisplay` case | drop the `~/` |
| PP3 | A `path` anywhere else | Base name; root `outside` | `TestPlanPathDisplay` case | send the cleaned full path |
| PP4 | A `Rel` result starting with `..` | Falls through to the next rule | `TestPlanPathDisplay` case | accept a `..` result |
| PP5 | A Windows path on a Windows daemon | The host's `filepath` rules; forward slashes | `TestPlanPathDisplay` Windows cases (run on the Windows laptop) | use `path` instead of `filepath` |
| PP6 | A path that does not exist, or is a symlink | Same lexical result; no file access | `TestPlanPathIsLexical` (new) | `filepath.EvalSymlinks` |
| PP7 | A display path over 512 bytes; a base name over 512 bytes | The base name; no `plan_path` | `TestPlanPathDisplay` cases | cut mid-rune |
| PP8 | Any corpus or golden value of a `display-path` field | Never absolute (`/`, a drive letter, `\\`) | `TestDisplayPathsAreNotAbsolute` (new, generated) | emit the absolute path |
| PP9 | A `markdown` plan with no `path` | No `plan_path` key; byte-identical to today | `TestPlanPathDisplay` case | send an empty `plan_path` |
| PP10 | ~~An old phone~~ *(2026-12-05, Amendment AD: retired, W35.)* | Ignores the additive keys | `TestPlanPathIsAdditive` (new, golden) | rename `plan_content` |
| PP11 | A new phone, `markdown` plan with `plan_path` | Shown under the title with a copy action | `plan_path_panel_test.dart` (new) | hide the row |
| PP12 | The raw `path` | Never carried or logged | `TestPlanPathRawNeverLogged` (new) | log the raw path |
| GF1 | The generated `Event` and sub-structs | Field for field and tag for tag the hand-written ones; every golden byte-identical | `TestGeneratedEventMatchesGoldens` (new); existing goldens | drop one `omitempty` in the generator |
| GF2 | The schema as source | `make wiregen-check` replaces S1's extraction | E-gen | hand-edit `types_gen.go` |
| GF3 | `event.Bytes` after the flip | Counts every string field, generated | `TestBytesCountsEveryField` (new, reflection) | omit one field from generated `Bytes` |
| GF4 | The generated protocol payload structs | Byte-identical on the wire | `TestGeneratedPayloadsMatchGoldens` (new) | drop one `omitempty` |
| GF5 | A typed constructor per event type | Sets only its type's fields and checks its `required` set | `TestConstructorsSetRequired` (new) | omit a required field |
| GF6 | After the last producer moves | No `event.Event{` literal outside generated code and tests | `TestNoHandBuiltEventLiterals` (new; a `go/ast` scan) | add a literal in a provider |
| O13 | The rest of 0250's M1 UX | Out of scope: the ruling names only the plan path; a record of its own | none | none |
| O14 | 0250's "another ACP session root" rule | Out of scope: Magic records no additional roots | none | none |

*(2026-12-06, a pointer on GF4 (the PLAN's P18) added at the request of
`0246-MADR-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`, whose case M5 the owner ruled that
day, "Note on 0251 + gate (Recommended)". When the protocol payload structs are generated, the two that carry a
secret, `AuthAnswerPayload` (0246's) and `SetCredentialPayload`, embed the contract's types as they are
(`authcontract.Answer`, not a generated mirror of it) and keep their `String`, `GoString` and `LogValue` masking
methods in a hand-written file beside the generated one. 0246's state table holds a gate that fails on a generated
mirror of `Answer`. No decision of this record changes.)*

Rows now: 124 live (88 − 3 struck + 39 above). Open: none. *(2026-11-29, Amendment C: the count is in Amendment C.)*

### Amendment C, 2026-11-29: the version is `seq`, and the delta check's findings

The owner approved record pass 4 ("Approve pass 4, then a delta check (Recommended)"). The delta check of Amendments A
and B returned NOT YET with one new Blocking finding, the `ver` counter; all five original Blocking findings are closed.
The reviewer's findings are answered as the coordinator relayed them.

#### The owner's ruling

AskUserQuestion, 2026-11-29, quoted exactly: the `ver` counter, **"Use the event's own sequence number
(Recommended)"**. Option text: "The version is the event's per-session sequence number: never reused, saved with the
events, identical after a rebuild. No separate counter to lose."

#### The amended decisions

* **AD26. The version is `seq` (Blocking; ruled).** A keyed event's version is its own per-session `seq`. No `ver`
  field is sent and no separate counter exists. Every `ver` in AD1, AD9, AD11, AD12, AD14 and in rows K4a, K8, X15, X16
  and X17 reads as the key's latest `seq`, `ver − 1` as the key's previous `seq`, and `base_ver` as `base_seq`. The
  per-key entry of a `state` document carries `seq` only. Because `seq` is saved with the events, a state rebuilt from
  `history.json` has the versions the phone already holds. On an epoch change (`seq` may regress, `protocol-v2.md` P3)
  the phone drops every held `seq` (X13a). After a rollback and upgrade under the same epoch, where the older daemon
  rewrote `history.json` without `state`, the rebuilt state's versions are the surviving events' `seq`s: a keyframe
  newer than what the phone holds is accepted, an older one is ignored because the phone holds newer content, and the
  ~~first delta on a rebuilt base heals once~~ next frame of a rebuilt key is full, since a rebuilt state holds no
  previous version (X17) (X19). *(2026-11-29, Amendment D: wording corrected.)*
* **AD27. Conditional ops and the corrected table (I2).** `plan_removed` is a field of `identified_plan`
  (`internal/event/event.go:807`), not a type. `x-mcr-op-unmarked` is generalised to `x-mcr-op-when`, a map from a
  boolean field to the op that applies when it is true: `identified_plan` is `replace` with
  `x-mcr-op-when: {"plan_removed": "remove"}`, and `session_config` is `upsert` (key `id`) with
  `x-mcr-op-when: {"config_options_full": "replace"}` (S8). `collaboration_mode` is `upsert`, not `set`: the phone keeps
  the old list and id when they are absent, as for `session_mode` (`apps/mobile/lib/data/chat/transcript_reducer.dart:165-178`;
  S4b).
* **AD28. Nil against empty (DN10, Important).** Only a non-nil list is a complete state. `emitConfigOptions` is called
  with a nil list when the agent has no config (`internal/provider/acpagent/acpagent.go:1170`, `:1196`) or a
  `session/set_config_option` reply omits the list (`internal/provider/acpagent/session.go:1191`). A nil list emits
  nothing and changes nothing. A non-nil list, empty or with no option Magic can map, is a complete state and emits the
  marker (SC5). Both early returns change: `session.go:2504` (`len(opts) == 0`) becomes `opts == nil`, and `:2541`
  (`len(out) == 0`) no longer returns (SC5a).
* **AD29. Go-only fields (DN10).** A schema property with `x-mcr-go-only: true` is generated in Go with `json:"-"`,
  left out of Dart and of the validators, and extracted from a `json:"-"` field by S1. `ConfigOptionsPartial` is the
  first (S9). GF1 compares it as a Go-only field.
* **AD30. `plan_path` hardening (Important).** The base-name rule splits on both `/` and `\`, so a Windows-shaped path
  on a POSIX daemon (`C:\x\y.md`, not absolute there) yields `y.md`; a result that still holds a drive letter
  (`^[A-Za-z]:`) sends no `plan_path` (PP8a). A relative `path` is refused by acp-go-sdk2's host rule before Magic sees
  it (0250 §2.1); if one reaches `plans.go`, it takes the base-name rule (PP13). A path equal to `cwd` or to the home
  directory sends no `plan_path`, rather than `.` or `~` (PP14). 0249's diff deletes the `file` panel row that AD23
  calls kept, so P25 builds the row fresh.
* **AD31. CI proves the generator check ran (I6).** The `go` job has no Flutter (`.github/workflows/ci.yml:91`) and the
  `flutter` job has no Go (`:391`). `make wiregen-check` splits into `wiregen-check-go` (Go output; `gofmt`) in the `go`
  job and `wiregen-check-dart` (Dart output; `dart format`) in the `flutter` job. Each half prints how many files it
  compared and fails when that number is zero, so a step that runs nothing fails (G6a).
* **AD32. Minors.** S5a's test cannot read the unexported `maxPlanContent` from `internal/wire`: it moves into package
  `acpagent`, and from P2 `plans.go` uses the generated bound constant (S5b). N13 tests D6's deflate offer on the inner
  relay dial (`apps/mobile/lib/data/ws/mcremote_client.dart:1271`), not the relay's `caps.wire` (N13a).
* *(2026-12-05, Amendment AD: retired, row W35, AD105.)* **~~AD33. The no-byte-change rule, restated.~~** A peer that offers nothing gets today's meaning, and today's bytes
  except for two unnegotiated additive keys the owner's rulings require: `config_options_full` (SC8, W7) and
  `plan_path`/`plan_path_root` (PP10, W10). They are N1's only exceptions, and N1's goldens change in exactly two
  phases: P11 (`session_config`) and P24 (`plan_path`), in Amendment C's numbering.
* **AD34. The base for the Go flip.** P0 requires 0249 committed and `internal/event/event.go` clean at its base, so GF1
  never compares against a moving file (W2a). There are 222 `event.Event{` literals in 45 non-test files
  (`git grep -c` at this writing), so the producer moves are split per producer (PLAN Amendment C).

#### New rows

Struck above: N1, X13, A1, S5a, G6, N13, X2a, SC14 (8).

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W12 | Owner ruling on the `ver` counter: **"Use the event's own sequence number (Recommended)"**, option text above | AD26 | A1a, X2b, X13a, X19 | theirs |
| W2a | P0's base | 0249 committed; `internal/event/event.go` clean | P0's exit: `git status --porcelain -- internal/event/event.go` prints nothing; `git grep -n PlanKindFile -- internal` exits 1 | none |
| A1a | A keyed type's event | Its version is its `seq`; no `ver` field on the wire | `TestCanonicalLineShape` (new, `wire_test`) | version keys with a separate counter from 1 |
| X2b | A later snapshot with `delta.keyed` and the base held | A delta line: envelope, `key`, `base_seq` (the key's previous `seq`), ops, `state_hash` | `TestPlanDeltaShape` (new; corpus `deltas.jsonl`) | `base_seq` from another key |
| X13a | An epoch change | Every key's first frame is a keyframe; the phone drops every held `seq` and base | `TestEpochChangeResetsKeys` (new); `epoch_drops_held_seq_test.dart` (new) | keep held `seq`s across epochs |
| X19 | ~~Rollback then upgrade under one epoch; the older daemon rewrote `history.json` without `state`~~ *(2026-12-05, Amendment AD: retired, W35.)* | The rebuilt state's versions are the surviving events' `seq`s; the phone accepts every later keyframe; ~~a delta on a rebuilt base heals once~~ the next frame of a rebuilt key is full (X17) *(2026-11-29, Amendment D: wording corrected.)* | `TestRollbackUpgradeKeepsVersions` (new); `rollback_keyframe_test.dart` (new) | rebuild versions from a fresh counter |
| S8 | `x-mcr-op-when` | `identified_plan` with `plan_removed` folds as `remove`; `session_config` with the marker as `replace`, without as `upsert` | `TestOpWhenFolds` (new; corpus cases in Go and Dart) | the generator ignores `x-mcr-op-when` |
| S4b | `collaboration_mode` with an absent list or id | Folds as `upsert`: the old list and id kept | `TestOpKeywordsMatchTheReducers` case; corpus case `collaboration-absent-keeps` | mark it `set` |
| S5b | The schema's plan bound against `maxPlanContent`, then the generated constant | Equal; `plans.go` uses the generated constant from P2 | `TestBoundKeywordsMatchConstants` (new, package `acpagent`) | change `maxPlanContent` by one |
| S9 | `ConfigOptionsPartial` (`json:"-"`) | In the schema as `x-mcr-go-only`; generated in Go only; extracted by S1; compared by GF1 | `TestWireSchemaMatchesGoTypes` case; `wiregen_test.py` case | generate it with a JSON tag |
| G6a | `wiregen-check-go` in the `go` job and `wiregen-check-dart` in the `flutter` job | Each prints its compared-file count and fails on zero or on drift | `TestWorkflowRunsWiregenCheck` (both jobs); `wiregen_test.py` zero-files case | `--dart` compares nothing and exits 0 |
| N13a | The phone's inner WebSocket dial through the relay (`mcremote_client.dart:1271`) | Offers `permessage-deflate` | `ws_compression_test.dart` relay case (new) | pass `CompressionOptions.compressionOff` on the inner dial only |
| N1a | `auth` with no `wire` | ~~Today's bytes, except SC8's and PP10's additive keys; goldens change only in P11 and P24~~ *(2026-12-05, Amendment AC: retired, not built, AD102.)* | `TestNoWireOfferIsByteIdentical` (one golden per feature) | always emit `caps.wire` |
| SC5a | `emitConfigOptions` with a nil list (no config, or a reply without the list) | Emits nothing; the keyed state's list unchanged | `TestNilConfigOptionsChangeNothing` (new) | treat nil as empty |
| PP8a | A Windows-shaped path on a POSIX daemon (`C:\x\y.md`) | Base name split on `/` and `\`: `y.md`; a result with a drive letter sends nothing | `TestPlanPathDisplay` cases | split on `/` only |
| PP13 | A relative `path` reaching `plans.go` | The base-name rule; root `outside` | `TestPlanPathDisplay` case | join it to `cwd` |
| PP14 | A `path` equal to `cwd` or to the home directory | No `plan_path` | `TestPlanPathDisplay` cases | send `.` or `~` |

Rows now: 133 live (124 − 8 struck + 17 above). Open: none. *(2026-11-29, Amendment D: 134 with row CL1.)*

### Amendment D, 2026-11-29: accepted

The final delta check returned APPROVABLE. The owner's ruling, AskUserQuestion, 2026-11-29, quoted exactly: **"Approve; build after 0249 commits (Recommended)"**. Option text: "P0 begins once 0249 is in and go-shared's plant tool exists; one full review per phase, then delta checks." This record is `accepted`.

The reviewer's two mechanical notes:

* X19's outcome reads "the next frame of a rebuilt key is full", not "heals once": a rebuilt state holds no
  previous version, so X17 sends the full frame. Struck and corrected in place.
* A `/clear` clears the keyed state with the history, as today: the session manager saves an empty history
  (`internal/session/manager.go:1356-1360`), and AD10's saved `state` goes with it. `seq` continues past the cleared
  events (`manager.go:1352`, `priorSeq`), so the next live frames carry higher `seq`s and the phone accepts them.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| CL1 | A `/clear` of a session with keyed state | The keyed state empties with the history, and the saved `history.json` holds no `state`; the next keyed frames carry `seq`s above every earlier one, and the phone accepts them as keyframes | `TestClearEmptiesKeyedState` (new); `clear_keyframe_test.dart` (new) | keep the keyed state across `/clear` |

Rows now: 134 live (133 + CL1). Open: none.

### Amendment E, 2026-12-01: re-grounded at `cee7de74` before P1

The owner started the build, quoted exactly: "yes, start 0251". The PLAN's P0 re-grounded every line this record cites
at `cee7de74` (`master`), which carries 0249 (v0.27.0) and 0253. No decision changes. The facts below correct what
this record asserts; the original text stands and is read through this list.

* **Moved or miscounted lines.** `internal/event/event.go` is 910 lines, not 911, and `type Event struct` is at
  `:651`. `apps/mobile/lib/data/protocol/models.dart` is 3,205 lines, and `SessionEvent.fromJson` is at `:3046`.
  `make test-scripts` is at `Makefile:682`, not `:667`. In `.github/workflows/ci.yml` the `flutter` job starts at
  `:384`, not `:379`, and Flutter is set up at `:395-399`, not `:391`; the `go` job (`:42`) and its Go setup (`:91`)
  are unchanged. The `ci.yml` lines were already off when this record was drafted, because the file has not changed
  since `5ace3995`.
* **Lines that hold.** Every other cited line holds at `cee7de74`. They include `IsControl` (`event.go:204`),
  `plan_removed` (`:807`), `ClassOf` (`retention.go:57-117`), the three eviction loops, `maxPlanContent`
  (`plans.go:21`), `emitConfigOptions` and both of its early returns (`session.go:2503`, `:2504`, `:2541-2543`), the nil
  callers (`acpagent.go:1170`, `:1196`; `session.go:1191`), the `/clear` path (`manager.go:1352-1360`), the dial sites
  (`mcremote_client.dart:1155`, `:1271`), and both guide merge sentences. `enforceHistoryBudgetLocked` is declared at
  `manager.go:361`, and `:380-394` is its loop.
* **Literals.** `git grep -c 'event\.Event{'` over non-test Go files still finds 222 literals in 45 files, split per
  producer as AD34 says.
* **W2 and W2a hold.** `git grep -n PlanKindFile -- internal` and `git grep -n PlanURI -- internal` each exit 1.
  `internal/event/event.go` is clean, and its last commit is `e76732ba` (0249, tagged v0.27.0).
* **The gobble fixture.** 0249 replaced `internal/provider/gobble/testdata/wire/0.4.0/` with `0.12.0/`, and gobble
  0.12.0 is the supported minimum. The 0.4.0 figures in "The measured case for deltas" are history and stand. Any phase
  that seeds the corpus from a gobble capture uses `0.12.0/frames.jsonl`.
* **AD24's go-shared record** is go-shared 0004 (`0004-MADR-house-the-plant-tool.md`). Its `scripts/plant.py` at
  go-shared `9b49120` judges plants that run Go tests. The tool still refuses command plants (go-shared 0004-PLAN
  P2a) and race or host plants (P2b), with "command plants are built in 0004-PLAN P2a".
* **0253** removed the linux/arm64 and windows/arm64 build targets. No line this record cites is affected.

The missing-cases review of P1 and P2 is in the PLAN (execution record, 2026-12-01). Any case the owner rules there
becomes a row here.

### Amendment F, 2026-12-01: the missing-cases review of P0 to P2, ruled

The owner ruled on all fifteen cases of the PLAN's missing-cases review (execution record, 2026-12-01), one by one,
as the coordinator relayed them. Each ruling is quoted exactly below with the case it answers.

* P0-1: **"Rebuild it in P16 where M1 is used (Recommended)"**.
* P1-1: **"A go/ast scan finds them, with a plant (Recommended)"**.
* P1-2: **"Name each shape in the schema, with cases (Recommended)"**.
* P1-3: **"S6 in P3 is the oracle, plus a plant (Recommended)"**.
* P1-4: **"P1 writes a freeze file from today's switches (Recommended)"**.
* P1-5: **"A shared testdata/wire-ops.json oracle (Recommended)"**.
* P2-1: **"A new row G4u with its own test (Recommended)"**.
* P2-2: **"Point it at the generated table (Recommended)"**.
* P2-3: **"A behavioural cut test against the bound (Recommended)"**.
* P2-4: **"Add the Dart half in P4 (Recommended)"**.
* P2-5: **"working-directory '.' plus a YAML-parser test (Recommended)"**.
* P2-6, in the owner's own words: **"Python 3.14 is on all hosts. 3.12 is a floor. 3.14 is used."** This corrects
  the case's premise. The scripts run on `python3`, which is 3.14 on this Mac, on the Linux machine and on the Windows
  laptop. Re-verified on 2026-12-01: `python3 --version` printed `Python 3.14.10` on all three, and `go version` printed
  go1.27.4 on all three.
* P2-7: **"Subprocess runs at two hash seeds plus one -I run (Recommended)"**.
* P2-8: **"Add the check to ci-windows"**. The Windows laptop runs the generator check too, and not only the Go tests.
  A CR line ending and a Go version mismatch fail the check on every host.
* P2-9: **"Wait for go-shared P2a (Recommended)"**. P2 may build, but its exit waits for go-shared 0004-PLAN P2a's
  command-plant support.

#### The amended decisions

* **AD35. Payload discovery (P1-1).** A `go/ast` scan of `internal/protocol`'s non-test files names every exported
  struct type whose name ends in `Payload`. With `Envelope`, these are the protocol roots. S1's reflected list of roots
  must equal the scan, and every type a root reaches has a `$defs` entry.
* **AD36. Shapes outside the first subset (P1-2).** The schema names each shape the Go types already use, as follows.
  * `json.RawMessage` is `{"x-mcr-raw": true}`: any JSON value.
  * A `map[string]T` is `"type": "object"` with `additionalProperties` set to `T`'s schema.
  * A `map[string]*string` value is `"type": ["string", "null"]`.
  * `time.Time` is `"type": "string"` with `"format": "date-time"`.
  * A field's omission is `x-mcr-omit`: `"empty"` for `omitempty`, `"zero"` for `omitzero`, and absent when the tag
    has neither.
  * *(2026-12-05, Amendment AD: retired, row W35, AD110.)* ~~A field whose Go type has a custom `UnmarshalJSON`
    accepting a second shape carries `x-mcr-legacy`: the list of the extra shapes it accepts. The first is
    `QuestionRespondPayload.answers`, which also accepts the pre-0109 ordered array.~~

  The generator (P2) accepts these shapes and refuses a malformed form of each by schema path (G2s).
* **AD37. Variants in P1 (P1-3).** Each event variant is closed (`"additionalProperties": false`) and has no
  `required` until P3. Its properties are a subset of `event.Event`'s, and P1 assigns them from the producers and the
  guide. S6 (P3) is the oracle that checks the assignment (S6v).
* **AD38. The freeze (P1-4).** `testdata/wire-semantics-p1.json` holds today's delivery (`control` or `droppable`) and
  retention class for every `event.Types()` entry. P1 writes it from the live `IsControl` and `ClassOf`, and from P2 it
  is the reference for S2, S3 and G4.
* **AD39. The op oracle (P1-5).** `testdata/wire-ops.json` holds, per event type, the op, the key path where the type
  is keyed, and the line that shows today's rule, as `path:line` with an anchor string that must appear on that line.
  The Go half of S4a compares the schema with it in P1, and the Dart half compares the reducer with it in P5.
* **AD40. Python (P2-6).** The floor is 3.12, and 3.14 is what runs. Below 3.12, `scripts/wiregen.py` refuses with exit
  2 and a message naming the floor and the version found, and a named test pins that refusal.
* **AD41. Line endings and the Go version (P2-8).** `make wiregen-check-go` and `make wiregen-check-dart` fail on any
  CR in a compared file, naming the file. `make wiregen-check-go` also fails when `go version` differs from `go.mod`'s
  `go` line in major or minor. `make ci-windows` runs `wiregen-check-go` from P2 and `wiregen-check-dart` from P4.
* **AD42. Plants that one test alone catches.** go-shared's `plant.py` counts a plant caught only when every failure is
  the row's. So S2's and S3's plants become schema edits, because an `IsControl` or `ClassOf` edit also fails G4f.
  Likewise, G4f's plant is an edit of the freeze file. Row S2 reads "flip `identified_plan`'s `x-mcr-delivery` in the
  schema", and row S3 reads "move `plan`'s `x-mcr-retention` to `telemetry` in the schema". The PLAN's frame (step 4)
  allows this swap.

#### New rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| M1a | P0-1 ruled: `measure_wire.py` is rebuilt in P16, from 0250 §4.5's method | M1 moves from P0 to P16; its outcome, test and plant are unchanged | `scripts/measure_wire_test.py` (new, P16) | M1's |
| S1p | Every exported `…Payload` struct in `internal/protocol`'s non-test files, and `Envelope` (AD35) | Each is in S1's reflected root list and has a `$defs` entry; a struct the scan finds and the list lacks fails, naming it | `TestWireSchemaCoversEveryPayload` (new) | add `type ProbePayload struct{ X string }` to `messages.go` |
| S1s | Each AD36 shape | The schema names the shape exactly as AD36 says, checked field by field against the Go type | `TestWireSchemaMatchesGoTypes` (AD36 cases) | change `RetryAt`'s tag from `omitzero` to `omitempty` in `event.go` |
| S1v | Every event variant in P1 (AD37) | Closed, no `required`, and properties a subset of `event.Event`'s | `TestWireSchemaVariantsAreClosed` (new) | give `plan`'s variant a property `event.Event` lacks |
| S6v | P3: a golden frame's field missing from its variant | S6 fails, naming the variant and the field | `TestCorpusAndGoldensValidate` (P3) | drop `entries` from `plan`'s variant |
| G4f | `testdata/wire-semantics-p1.json` against the live `IsControl` and `ClassOf` (AD38) | Equal for every type; `-update` rewrites it from the switches | `TestSemanticsFreezeMatchesSwitches` (new) | flip `plan`'s delivery in the freeze file |
| S4o | `testdata/wire-ops.json` (AD39) | Every type has an entry; each cited `path:line` exists and holds its anchor; the schema's `x-mcr-op` and `x-mcr-key` equal it | `TestOpKeywordsMatchTheReducers`; `TestWireOpsCitationsHold` (new) | move one entry's cited line by ten |
| G4u | P2: a type outside `Types()` | `IsControl` false and `ClassOf` `ClassTelemetry`, from the generated tables | `TestUnknownTypeDefaults` (new, P2) | the generated lookup defaults to control |
| G4x | P2: `TestClassOfIsExhaustive` after `ClassOf` reads a table | It scans the generated retention table in `semantics_gen.go` and the schema's variants; a declared type without an entry fails | `TestClassOfIsExhaustive` (rewritten, P2) | drop one type's `x-mcr-retention` and regenerate |
| S5c | P2: `capPlanContent` against the schema's plan bound | Keeps exactly the bound, cuts the bound plus one; the test reads the bound from the schema JSON | `TestPlanCutAtSchemaBound` (new, P2, package `acpagent`) | `plans.go` keeps a private literal one above the bound |
| G6d | P4: `wiregen-check-dart` and its `flutter` job step | Added in P4 with the first Dart output, not in P2 | `TestWorkflowRunsWiregenCheck` `flutter` case (P4) | remove the step from the `flutter` job |
| G6w | P2 and P4: the workflow test | Parses `ci.yml` with `go.yaml.in/yaml/v3`; asserts each step's job, effective working directory (`.` for the `flutter` step, set by `working-directory: '.'`) and `run` | `TestWorkflowRunsWiregenCheck` | P2: move the step to another job; P4: drop the step's `working-directory` |
| G2s | P2: a malformed form of each AD36 shape | The generator exits non-zero naming the schema path | `wiregen_test.py` refusal cases | accept `x-mcr-omit: "never"` |
| PY1 | P2: `scripts/wiregen.py` under Python below 3.12 (AD40) | Exit 2 with "wiregen needs Python 3.12 or later; this is 3.x" | `wiregen_test.py` `test_refuses_python_below_floor` (version patched) | lower the floor to (3, 9) |
| G1s | P2: the generator's determinism | Two subprocess runs with `PYTHONHASHSEED` 1 and 2, and one `python3 -I` run, give identical bytes | `wiregen_test.py` `test_output_independent_of_hash_seed` | emit definitions in set order |
| G8 | P2: a CR in a compared file, or a Go version mismatch (AD41) | `wiregen-check-*` fails naming the file, or naming both versions | `wiregen_test.py` CR and Go-version cases | normalise CRLF before comparing |
| G8w | P2: `make ci-windows` | Runs `wiregen-check-go` (and `wiregen-check-dart` from P4) on the Windows laptop | the Windows laptop's `make ci-windows` output shows the check and its compared-file count | remove the call from `scripts/ci-windows-local.ps1` |
| W13 | P2-9 ruled | P2's exit (its Python plants) waits for go-shared 0004-PLAN P2a | none | none |

Rows now: 152 live (134 + 18; M1a moves M1, which stays one row). Open: none.

### Amendment G, 2026-12-01: `[]byte` as a base64 string

P1 pass 1 stopped when `TestWireSchemaMatchesGoTypes` found a shape that AD36 does not name: `provider.TerminalOutput.data`
(`internal/provider/provider.go:1187`) is a `[]byte`. `encoding/json` writes it as a base64 string, and it reaches the
wire through `CodexExecutionReadResultPayload` (`internal/protocol/messages.go:527`) and `CodexTerminalOutputPayload`
(`:589`). The owner's ruling, as the coordinator relayed it on 2026-12-01, quoted exactly: **"Name it as a base64 string
(Recommended)"**. Option text: "`{"type":"string","contentEncoding":"base64"}` with a schema case, a refusal case and a
plant; the wire is unchanged."

* **AD43.** AD36 gains one shape: a `[]byte` field is `{"type": "string", "contentEncoding": "base64"}`. The
  extractor produces it, and S1 compares `contentEncoding` as a structural keyword. The generator (P2) accepts it, and
  refuses any other `contentEncoding` value by schema path (a G2s case).

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| S1b | A `[]byte` field (`provider.TerminalOutput.data`) | The schema names it `{"type": "string", "contentEncoding": "base64"}`; S1 compares it with the Go type | `TestWireSchemaMatchesGoTypes` (AD43 case) | change `TerminalOutput.Data` to `string` |
| G2b | P2: `contentEncoding` with a value other than `base64` | The generator exits non-zero naming the schema path | `wiregen_test.py` refusal case | accept any `contentEncoding` |

Rows now: 154 live. Open: none.

### Amendment H, 2026-12-01: P1's review, folded into its rows

P1's `code-reviewer` pass returned FIX REQUIRED, with 0 Blocker, 5 Important and 4 Minor findings. The fixes below stay
inside existing rows. The two cases that would need a new decision are put to the owner in the PLAN's execution record,
and no row is opened here until the owner rules.

* **S7, the closed half (AD2).** The schema held no closed enum, so "the rest closed" could not fail. AD2 names the
  enums the daemon defines itself, the error codes and the envelope `type`, and both now carry `x-mcr-open: false`. S7
  also checks each one's values against its Go registry: `protocol.ErrorCodes()`, and the `Type…` constants of
  `internal/protocol` (found by a `go/ast` scan). Its added plants are "envelope `type` marked open" and "one error code
  dropped".
* **S1v.** An inline variant property (one that carries an enum) must equal its `event.Event` field in every structural
  keyword, and not only in `type`. Its added plant is "`plan_kind` loses `x-mcr-omit`".
* **AD37's assignment.** `agent_session_id` is added to every variant. The scan did not find it because `acpagent`
  (`internal/provider/acpagent/session.go:1771-1772`) and `codex` (`internal/provider/codex/session.go:2554-2556`) stamp
  it in a shared emit helper on every non-chunk event, and the scan saw only literals. S6v's P3 corpus must hold an
  `acpagent` or `codex` frame of each keyed type, so that a field set in a helper is checked.
* **Row G4f's wording.** The flag is `-update-freeze`, not `-update`.
* **Not a finding.** The review reported the `tool_kind` enum as holding six values. It holds all ten that `event.go:675-676`
  documents, which a read of the schema file confirms. The finding was a misreading and needs no fix.

### Amendment I, 2026-12-01: nullable fields, and the phone merges `diagnostics_changed`

The owner's rulings, as the coordinator relayed them on 2026-12-01, quoted exactly:

* P1-6: **"Type them `[T, "null"]` in the schema (Recommended)"**. Option text: "The schema matches today's wire
  exactly; a schema case and a plant."
* P1-7: **"Make the phone merge it"**. Option text: "New phone behaviour; outside this record's intent." So
  `diagnostics_changed` keeps op `point` in the schema and in `testdata/wire-ops.json`, which stay as built, and the
  phone gains a merge rule for it. This is not the recommendation; the owner chose it knowingly.
* The changelog: **"No entry for P1; amend the PLAN line (Recommended)"**. Option text: "The changelog gets an entry
  when negotiation or validation becomes visible (P8/P9)."

#### The amended decisions

* **AD44. Nullable fields (P1-6).** A field whose Go type can be nil (a slice, a map or a pointer) and whose tag has
  neither `omitempty` nor `omitzero` encodes as `null` when it is nil. The schema types such a field as `[T, "null"]`.
  A `json.RawMessage` field is already any JSON value (`x-mcr-raw`), `null` included. A nil-able field whose schema
  would be a `$ref` has no `[T, "null"]` form; none is reached today, and the extractor refuses one by name.
* **AD45. The phone merges `diagnostics_changed` (P1-7).** The reducer folds the event into the session's transcript
  state as `diagnosticsChangedSeq`, the event's `seq`, which is never lowered and draws no transcript row. While the
  diagnostics sheet (`apps/mobile/lib/features/chat/diagnostics_sheet.dart`) is open for that session, it reloads its
  report once when `diagnosticsChangedSeq` rises. A closed sheet already loads on open, and that stays as it is. The
  op stays `point`, so for this one type S4a's Dart half checks the rule in row DC1, not `point`'s general meaning ("a
  one-off transcript row, not merged", 0252 §5.3).
  * *(2026-12-01, delta review.)* S4a's Dart half runs in P5, before DC1 lands. At P5 it asserts today's rule for
    this type: the reducer leaves the transcript unchanged. P6 changes that assertion to DC1, and re-cites the type's
    `testdata/wire-ops.json` entry from `internal/event/event.go:87` to the reducer line that merges it.

#### New rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| S1n | A nil-able field with no `omitempty` or `omitzero` (AD44), for example `DevicesListResultPayload.devices`, which `internal/ws/server.go:1656` sends as a zero value | The schema types it `[T, "null"]`. A real frame, the zero `DevicesListResultPayload` marshalled, holds `"devices":null`, and the schema allows it | `TestWireSchemaMatchesGoTypes` (AD44 case and its real-frame case) | type `DevicesListResultPayload.devices` back to `"array"` in the schema |
| DC1 | P6: a `diagnostics_changed` frame for a session (AD45) | `diagnosticsChangedSeq` takes the frame's `seq` and is never lowered; no transcript row; an open diagnostics sheet for that session reloads once. *(2026-12-01, delta review: negative cases named.)* A frame for another session, or one whose `seq` is equal or lower, changes nothing and reloads nothing | `diagnostics_changed_merge_test.dart` (new; reducer cases, sheet cases, negative cases) | reducer: the reducer ignores `diagnostics_changed`; sheet: the sheet reloads on any session's frame |
| W14 | The changelog ruling | P1 has no `CHANGELOG.md` entry; the first entry comes when negotiation or validation becomes visible (P8/P9) | none (scope) | none |

Rows now: 157 live (154 + 3). Open: none.

### Amendment J, 2026-12-01: nullability by Go type, and the relay's join plane in scope

The owner's rulings, as the coordinator relayed them on 2026-12-01, quoted exactly:

* On the 9 nil-able fields that today's daemon never sends as `null` (the PLAN's P1 pass 3): **"Keep typing by Go
  type (Recommended)"**. Option text: "Safe if a future builder leaves one nil; the 9 are listed in the PLAN; no extra
  pass." AD44 stands as written.
* On the relay's control frames: **"In scope, added in a later phase"**. Option text: "A new row and phase for relay
  frames." The join-plane frames of `internal/relay/protocol.go` (its `Envelope`, its `…Payload` structs, and its
  `Type…` constants) come into the schema's scope. Row O10 ("the relay: no change; it splices TLS bytes opaquely")
  still holds for the spliced session traffic, but no longer covers the join plane.

#### The amended decisions

* **AD46. The relay's join plane.** The schema describes the join-plane `Envelope` and every `…Payload` struct in
  `internal/relay`'s non-test files, extracted from Go by the same rules (AD36, AD43, AD44), as `relay.*` defs. The
  join plane's `type` is a closed enum, checked against `internal/relay`'s `Type…` constants as S7 checks
  `protocol.Envelope.type`. Whether mcrelay validates join-plane frames at run time is not decided here; it is the
  PLAN's open question RQ1.

#### New rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W15 | Owner ruling: **"Keep typing by Go type (Recommended)"** | AD44 unchanged; the 9 never-null fields stay nullable | none (scope) | none |
| W16 | Owner ruling: **"In scope, added in a later phase"** | AD46; PLAN phase P8a | RL1 | RL1's |
| RL1 | P8a: the relay join plane's `Envelope` and every `…Payload` struct in `internal/relay`'s non-test files (a `go/ast` scan), and its `Type…` constants | Each struct has a `relay.*` def that extraction reproduces; a struct the scan finds and the root list lacks fails, naming it; the join plane's `type` enum is closed and equals the constants | `TestWireSchemaCoversRelayFrames` (new, `internal/wire`) | add `type ProbePayload struct{ X string }` to `internal/relay/protocol.go`; and, separately, add a `Type…` constant to it |

Rows now: 160 live (157 + 3). Open: none in this record; the PLAN's RQ1 decides only how far P8a goes.

### Amendment K, 2026-12-01: P8a's questions ruled (the relay enforces; the phone's join frame is generated)

The owner's rulings, as the coordinator relayed them on 2026-12-01, quoted exactly:

* RQ1: **"Enforce"**. Option text: "Invalid join frames are refused; stricter, can break an old phone." This was not the
  recommendation.
* RQ2: **"Yes, in P8a (Recommended)"**. Option text: "Generated encoder replaces the hand-built frame; a parity test
  against today's bytes."

#### The amended decisions

* **AD47. The relay refuses an invalid join-plane frame.** mcrelay runs the generated validator on a join-plane frame
  before it acts on it. A frame that fails is refused the way mcrelay already refuses an undecodable payload: an `error`
  envelope with `code: "bad_payload"` and a message naming the frame type and the failing field path, then a close with
  1008 (`StatusPolicyViolation`), reason `bad_payload`. That is today's shape at `internal/relay/server.go:581-582`,
  `:700-701` and `:832-833`. The refusal adds no new code and no new frame type. Which frames this covers, and whether
  the phone treats the refusal as permanent, are the PLAN's open questions RQ3 and RQ4.
* **AD48. The phone's join frame is generated.** The generated Dart encoder replaces the hand-built `join` frame in
  `apps/mobile/lib/data/ws/relay_transport.dart:134-139`. Its bytes equal today's frame, keys in today's order:
  `{"v":1,"type":"join","id":"join-1","payload":{"host_id":"…"}}`.

#### New rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W17 | Owner ruling on RQ1: **"Enforce"** | AD47 | RL2 to RL4 | theirs |
| W18 | Owner ruling on RQ2: **"Yes, in P8a (Recommended)"** | AD48 | RL5 | RL5's |
| RL2 | P8a: a join-plane frame that fails its generated validator (an unknown key, a wrong type, a missing `host_id`, a `type` outside the closed enum) | Refused (AD47): an `error` envelope with code `bad_payload` and a message naming the type and the field, then close 1008 `bad_payload`; the frame never reaches the hub | `TestRelayRefusesInvalidJoinPlaneFrames` (new, `internal/relay`, one case per failure kind) | skip the validator and dispatch the frame |
| RL3 | P8a: the phone receives that refusal | Today's path (`relay_transport.dart:153-170`, `mcremote_client.dart:2409-2426`): connection state `error`, `lastErrorCode` `bad_payload`, `lastError` "relay join failed: <message>"; permanence per RQ4 | `relay_join_refusal_test.dart` (new; a fake relay sends the refusal) | the phone maps `bad_payload` to `join_failed` |
| RL4 | P8a: today's phone `join` frame (and today's host `register` and `tunnel` frames) at an enforcing relay | Accepted: each validates, so an old phone or host is not refused (the ruling's "can break an old phone" does not occur for today's frames) | `TestRelayAcceptsTodaysJoinPlaneFrames` (new; goldens of today's three frames) | the schema requires a key today's `join` frame lacks |
| RL5 | P8a: the generated Dart `join` encoder (AD48) | Byte-identical to today's hand-built frame, keys in today's order | `relay_join_parity_test.dart` (new) | the generated encoder writes `payload` before `id` |

Rows now: 166 live (160 + 6). Open: none in this record; the PLAN's RQ3 and RQ4 decide P8a's coverage and the
phone's retry.

### Amendment L, 2026-12-01: P2-10, RQ3, RQ4 and the six P2 readings ruled

The owner's rulings, as the coordinator relayed them on 2026-12-01, quoted exactly:

* P2-10: **"Into each variant's schema description (Recommended)"**. Option text: "The generator emits it as a comment
  on the table entry; a G1 case and a plant; 42 lines moved by hand."
* RQ3: **"All three: join, register, tunnel (Recommended)"**. Option text: "Every relay control frame is checked;
  existing phones and hosts still validate (row RL4)."
* RQ4: **"Retry once, then permanent"**. Option text: "One retry in case of a transient fault." This was not the
  recommendation, which was permanent at once.
* The six readings in the PLAN's P2 re-ground: **"Accept all six (Recommended)"**. Option text: "Recorded as rows before
  P2's code. Note: (3) can use go-shared's new multi-row tags once P2a lands."

#### The amended decisions

* **AD49. The rationale comments (P2-10).** The reason a type is control or droppable, and why it ranks in its class,
  moves from the bodies of `IsControl` (`event.go:204-274`) and `ClassOf` (`retention.go:57-117`) into the
  `description` of that type's variant. The generator emits each description as a comment on that type's entries in
  `internal/event/semantics_gen.go`. The MADR citations move with the text.
* **AD47, amended (RQ3).** The relay enforces on all three inbound join-plane frames: `register`, `join` and `tunnel`.
* **AD50. The phone's retry (RQ4).** On `bad_payload` in answer to its `join`, the phone retries the connection once.
  If the retry is refused the same way, the failure is permanent: auto-reconnect stops, and the connection shows
  `error` with "relay join failed: <message>". Any other join error keeps today's handling.
* **AD51. The six readings, as rows.**
  * S5b's comparison test retires in P2, replaced by S5c's.
  * `-update-freeze` is removed in P2.
  * The freeze test serves G4f and G4. Its failures stay untagged until go-shared 0004-PLAN P2a ships multi-row tags
    (its row S66), and then they take the tag `[G4f,G4]`.
  * G4x's plant removes a telemetry-class type from the generated retention table.
  * P2 has no `CHANGELOG.md` entry.
  * G8w's plant is a host plant and waits for go-shared P2b.

#### New rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W19 | The rulings above, quoted exactly | AD47 (amended), AD49 to AD51 | the rows below | theirs |
| G1c | P2: each variant's `description` (AD49) | Emitted as a comment on that type's entries in `semantics_gen.go`, deterministically; a variant with no `description` is refused by name | `wiregen_test.py` description cases; `TestSemanticsCommentsFromSchema` (new, `internal/wire`: every `event.Types()` entry's description appears in `semantics_gen.go`) | the generator drops one variant's comment |
| RL6 | P8a: a `bad_payload` answer to the phone's `join` (AD50) | One retry; a second `bad_payload` makes the failure permanent: auto-reconnect off, state `error`, `lastError` "relay join failed: <message>"; a first refusal followed by a success connects | `relay_join_refusal_test.dart` (RL3's file; cases: refused twice; refused once then accepted) | the phone treats the first `bad_payload` as permanent |
| R5b | P2: S5b's `TestBoundKeywordsMatchConstants` | Retired; S5c's behavioural test replaces it (AD51) | `TestPlanCutAtSchemaBound` | S5c's |
| RG4 | P2: the freeze, from P2 on | No `-update-freeze`; the freeze test compares the live, generated `IsControl` and `ClassOf` with the freeze for every type (G4); untagged until go-shared P2a, then `[G4f,G4]` | `TestSemanticsFreezeMatchesSwitches` | flip one entry in the generated delivery table |

Rows now: 171 live (166 + 5). Open: none.

### Amendment M, 2026-12-01: P2 held uncommitted; gofmt from GOROOT

The owner's rulings, as the coordinator relayed them on 2026-12-01, quoted exactly:

* **"Hold P2 uncommitted until go-shared P2a lands"**. Option text: "Exit met before commit; P3 waits; a large
  uncommitted tree sits meanwhile."
* FU-4: **"Use $(go env GOROOT)/bin/gofmt (Recommended)"**. Option text: "Formatter always matches the checked Go;
  AD41 amended; a case and plant."

* **AD41, amended.** `scripts/wiregen.py` formats Go with the `gofmt` of the Go it checks:
  `$(go env GOROOT)/bin/gofmt` (`gofmt.exe` on Windows), found through `go env GOROOT`, never the first `gofmt` on
  `PATH`. A missing `go`, or a GOROOT without `bin/gofmt`, fails by name. The `go version` check against `go.mod`
  stands, so the formatter's version is the checked version.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W20 | The two rulings above | P2 stays uncommitted until its exit is met; AD41 amended | none (scope) | none |
| G8g | P2: a `gofmt` first on `PATH` that is not the one in `go env GOROOT` | The generator runs `<GOROOT>/bin/gofmt`; the `PATH` one is never called; a GOROOT without `gofmt` fails naming the path | `wiregen_test.py` `test_gofmt_from_goroot_not_path`, `test_goroot_without_gofmt` | format with `shutil.which("gofmt")` |

Rows now: 173 live (171 + 2). Open: none.

### Amendment N, 2026-12-02: P3's seven cases ruled

The owner's rulings on the PLAN's P3 cases, as the coordinator relayed them on 2026-12-02, quoted exactly with their
option text:

* P3-1: **"Generate the validators now"**. Option text: "Pulls part of P8 forward." This was not the recommendation.
* P3-2: **"Drive the real producers, scrub ids/paths/times (Recommended)"**. Option text: "An -update test feeds
  acpagent the gobble capture, codex its captures, the session manager for remote_commands; gives S6v a producer
  oracle."
* P3-3: **"Use its real producer, the session manager (Recommended)"**. Option text: "No extra work; the review's
  requirement is met in spirit."
* P3-4: **"Validate those two tests' inline frames too (Recommended)"**. Option text: "A small hook in two tests."
* P3-5: **"Derive them from the corpus now (Recommended)"**. Option text: "A field present in every producer frame of
  a variant becomes required; pinned by the corpus test."
* P3-6: **"A bare event, validated against the event union (Recommended)"**. Option text: "Simplest; the envelope
  stays unchecked until P8."
* P3-7: **"A corpus file containing CR fails by name (Recommended)"**. Option text: "Same rule as G8; a clear failure,
  no hidden normalising."

#### The amended decisions

* **AD52. The Go validators are generated in P3 (P3-1).** `scripts/wiregen.py` generates
  `internal/wire/validate_gen.go`: one checker per `$defs` entry, and `ValidateEvent` for the event union, with D7's
  two directions. On send, a closed or open enum must hold a listed value, and an unknown event type fails. On
  receipt, an open enum and the union accept any string. Each violation names its JSON path. The Dart validators
  arrive with P4's Dart target, as D4 pairs them. From P8, nothing moves to P3 except D4's validator generation, which
  had no row: AV1, V2a, V3, V4 and V5 each wire validation into an edge, so all five stay in P8.
* **AD53. The corpus comes from the real producers (P3-2, P3-3).** An `-update` test drives each producer and writes
  `testdata/wire-corpus/<case>/events.jsonl`, one bare event per line (AD56):
  * `acpagent`, fed the gobble 0.12.0 capture through `acptest`;
  * `codex`, fed its captures;
  * the session manager, for `remote_commands`.

  Without `-update`, the same test regenerates the frames and fails when the committed corpus differs. The scrub
  replaces every id, path and time with a deterministic placeholder before writing.
* **AD54. The two tests' inline frames (P3-4).** `internal/event/event_test.go` and
  `internal/session/historylog_test.go` pass their inline phone frames through `ValidateEvent`.
* **AD55. `required` from the corpus (P3-5).** A field present in every corpus frame of a variant is in that variant's
  `required`. The corpus test derives the lists and fails when the schema's differ. This replaces S1v's "no
  `required`" check (AD37).
* **AD56. A corpus line is a bare event (P3-6),** validated against the event union. The envelope is unchecked until
  P8.
* **AD57. CR in a corpus file (P3-7)** fails by name, as G8 does.

#### New rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W21 | The seven rulings above | AD52 to AD57 | the rows below | theirs |
| GV1 | P3: the generated validators (AD52) | One checker per `$defs` entry; `ValidateEvent` dispatches on `type`; `make wiregen-check-go` now compares two files | `wiregen_test.py` validator cases; `TestCorpusAndGoldensValidate` | the generator drops one def's checker |
| GV2 | P3: a frame that breaks the schema in one way (an unknown property, a wrong type, a closed-enum value outside its list, a missing required field, a bound exceeded, a timestamp that is not RFC 3339, invalid base64) | One violation naming the JSON path and the rule | `TestValidatorRejects` (new, `internal/wire`, one case per kind) | one plant per kind: the generated check for that kind removed |
| GV3 | P3: direction (D7) | Send: an open enum's unlisted value and an unknown event type fail. Receive: both pass | `TestValidatorDirections` (new) | an open enum treated as closed on receipt |
| S6c | P3: the corpus against its producers (AD53) | Regenerating the corpus from the producers gives the committed bytes; `-update` rewrites it | `TestCorpusMatchesProducers` (new, one per producer package) | a corpus line edited by hand |
| S6s | P3: the scrub (AD53) | No corpus line holds a real id, path or time: the identifier scan and the home-path guard pass over `testdata/wire-corpus/`, and a scrub test checks each placeholder kind | `TestCorpusScrubbed` (new) | the scrub keeps the session's `cwd` |
| S6r | P3: `required` (AD55) | Each variant's `required` equals the fields present in every corpus frame of that type | `TestRequiredFromCorpus` (new) | add a field to one variant's `required` |
| S6i | P3: the two tests' inline frames (AD54) | Each validates on send | the two tests' new hook | one inline frame given an unknown key |
| D5c | P3: a CR in a corpus file (AD57) | `TestCorpusRoundTrip` fails naming the file | `TestCorpusRoundTrip` CR case | strip CR before comparing |

D5's Go-half plant reorders a corpus frame's keys. A JSON tag change would also fail S1 in the same package.

Rows now: 182 live (173 + 9). Open: none.

### Amendment O, 2026-12-02: test-written inputs for the types the captures lack

The owner's ruling, as the coordinator relayed it on 2026-12-02, quoted exactly: **"Drive the real producers with
test-written inputs (Recommended)"**. Option text: "The producers still make every phone frame (keeping the producer
oracle); inputs built from the SDK's own types, as plans_test.go already does; ~25 input fixtures, each reviewed
against its protocol."

* **AD58. Input-driven corpus cases.** A type that no capture produces is driven through its real producer, using an
  input the corpus test builds from the SDK's or the provider's own types. Each input names its protocol source: the
  ACP spec section or `acp-go-sdk2` type, or the codex app-server schema type. Each corpus case records its provenance,
  `capture` (which capture) or `input` (which source). AD53 is unchanged otherwise.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W22 | The ruling above | AD58 | S6p, S6t | theirs |
| S6p | P3: every corpus case | Declares its provenance; an `input` case names a non-empty protocol source | `TestCorpusProvenance` (new) | drop one case's `source` |
| S6t | P3: the corpus as a whole | Holds at least one frame of every `event.Types()` entry that has a producer, and of each keyed type a frame from `acpagent` or `codex` (the session manager for `remote_commands`, AD53) | `TestCorpusCoversEveryType` (new) | delete the `plan` case |

Rows now: 185 live (182 + 3). Open: none.

### Amendment P, 2026-12-02: `artifact` exempt

The owner's ruling, as the coordinator relayed it on 2026-12-02, quoted exactly: **"Exempt it now, plus a separate
record to restore or retire it (Recommended)"**. Option text: "S6t names the exemption; a new record decides whether
OpenCode's producer comes back or the type is removed."

* **AD59.** `artifact` is the one type S6t exempts, and the test names it with the reason "no producer (MADR 0112
  A3's OpenCode FilePart and tool-attachment path is absent)". Its variant stays as P1 drew it, and S6, S6v and S6r do
  not check it. A separate record, outside 0251 and drafted by the coordinator, decides whether to restore OpenCode's
  producer or retire the type. It is a follow-up, not part of this record. *(Superseded by Amendment U,
  2026-12-03: `artifact` has a producer and no exemption.)*

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W23 | The ruling above | AD59 | S6x | S6x's |
| S6x | P3: S6t's exemption list | ~~Exactly `artifact`, with its reason; any other type missing from the corpus fails S6t~~ superseded by Amendment U | `TestCorpusCoversEveryType` | exempt a second type |

Rows now: 187 live (185 + 2). Open: none.

### Amendment Q, 2026-12-02: acpagent maps ACP tool status to the guide's vocabulary

P3's corpus check (S6) found `acpagent` passing ACP's `ToolCallStatus` through unchanged. So a running ACP tool
reached the phone as `in_progress`, outside the guide's `tool_status` vocabulary, `pending`, `running`, `completed`
and `failed` (`docs/guides/protocol-v1.md`, the `tool_status` table, lines 1457 to 1470). That vocabulary exists
because codex's `in_progress` once drifted unseen (MADR 0035 D2). The phone shows a spinner only for `running` or
`pending`.

The owner's ruling, as the coordinator relayed it on 2026-12-02, quoted exactly: **"Fix in P3: map in_progress to
running in acpagent (Recommended)"**. Option text: "A new P3 row with a test and plant; the corpus frame regenerates as
`running`; small producer change."

* **AD60. The mapping.** `acpagent` maps every `acp-go-sdk2` `ToolCallStatus` value (`types_gen.go`, v1.38.0) on
  both `tool_call` and `tool_call_update`:

  | ACP `ToolCallStatus` | `tool_status` sent |
  | --- | --- |
  | `pending` | `pending` |
  | `in_progress` | `running` |
  | `completed` | `completed` |
  | `failed` | `failed` |
  | empty, or absent on an update | empty: the key is omitted, and the phone keeps the card's state |
  | any other value | empty, as above |

  The last row is not acpagent's choice. `acp-go-sdk2` decodes an unknown `ToolCallStatus` to empty before acpagent
  sees it (`types_gen.go:15198-15201` for a tool call, and the same for an update). TS1 pins that behaviour through the
  real decoder.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W24 | The ruling above | AD60 | TS1 | TS1's |
| TS1 | P3: an ACP `tool_call` or `tool_call_update` with each status of AD60's table, and with an empty and an unknown one | The `tool_status` AD60 maps it to, on both event types; the corpus frame from the gobble capture carries `running` and S6 is green on every frame | `TestToolStatusMapsToTheGuideVocabulary` (new, `acpagent`, one case per row of the table); `TestCorpusAndGoldensValidate` | put back the pass-through (`string(tc.Status)`) |

Rows now: 189 live (187 + 2). Open: none.

### Amendment R, 2026-12-02: the inline frames, ruled

AD55's corpus-derived `required` lists make `agent_session_id` required on `plan` and `identified_plan`. So
`TestPlanEventsEncoding`'s hand-built frames, which lack it, cannot validate on send. Separately, the v0.26 history in
`TestAV026FilePlanInHistoryStillLoads` is out of schema on purpose. The owner's ruling, as the coordinator relayed it
on 2026-12-02, quoted exactly: **"Fix the encoding frames; check the v0.26 history on receipt for its known violations
(Recommended)"**. Option text: "Encoding test gains agent_session_id and validates clean on send; the old-history test
asserts exactly its expected violations. Changes one existing test."

* **AD54, amended.**
  * `TestPlanEventsEncoding`'s frames gain `agent_session_id`, and each validates on send with no violation.
  * The v0.26 history's frames are validated on receipt, and the test asserts exactly their known violations:
    * each notice lacks `session_id` and `timestamp`;
    * the `file` plan lacks `agent_session_id` and `timestamp`, and holds the unknown property `plan_uri`.

    On receipt the open `plan_kind` accepts `file`.
* **Row S6i is replaced by S6i-a and S6i-b.**

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W25 | The ruling above | AD54 amended | S6i-a, S6i-b | theirs |
| S6i-a | P3: `TestPlanEventsEncoding`'s five frames | Each validates on send with no violation | `TestPlanEventsEncoding` (its validation step) | one frame drops `agent_session_id`, from both the event and its expected encoding |
| S6i-b | ~~P3: the v0.26 history in `TestAV026FilePlanInHistoryStillLoads`~~ *(2026-12-05, Amendment AD: retired, W35.)* | Validated on receipt, it yields exactly the known violations above, no more and no fewer | `TestAV026FilePlanInHistoryStillLoads` (its validation step) | add a second unknown property to the `file` plan |

Rows now: 192 live (189 − S6i + 3). Open: none.

### Amendment S, 2026-12-02: the codex goal's tokens, and `required` decided by the Go tags

P3's review found two problems.

* `internal/provider/codex/goal.go:22` read the goal's usage as `tokenUsage`. Upstream's `ThreadGoal` has
  `tokens_used`, sent as `tokensUsed` (`codex-rs/app-server-protocol/src/protocol/v2/thread.rs:876-890`), so against
  real codex `token_usage` was always 0.
* AD55's derived `required` made optional fields required wherever a type had few corpus frames.

The owner's rulings, as the coordinator relayed them on 2026-12-02, quoted exactly:

* **"Fix goal.go in P3, with a test and plant (Recommended)"**. Option text: "Like the spinner fix: one field rename,
  corpus fixture regenerates, CHANGELOG entry."
* **"Required only if the Go field has no omitempty/omitzero AND every frame has it (Recommended)"**.

#### The amended decisions

* **AD61. The codex goal's fields.** `engineGoal` reads upstream's `ThreadGoal` as it is defined:
  * `tokensUsed` becomes `token_usage`.
  * `tokenBudget` is `number | null` upstream. A null decodes to 0, and `token_budget` (an `omitempty` field) is then
    left out, which reads as "no budget".
  * `timeUsedSeconds`, `createdAt` and `updatedAt` are not carried. `event.Goal` has no field for them, and adding one
    is a wire change beyond the ruling's one rename.

  The `codex-goal` fixture is written from upstream's `ThreadGoal`, with every field it defines. `codex-permission`
  gains the fields upstream's `CommandExecutionRequestApprovalParams` always sends (`kind`, `startedAtMs`,
  `environmentId`). `codex-plan` gains `explanation` (`TurnPlanUpdatedNotification`, which always serialises it,
  null when empty), and the goal notification gains `turnId` (`ThreadGoalUpdatedNotification`, null).
* **AD55, amended.** A variant field is required only when its `event.Event` field's Go tag has neither `omitempty`
  nor `omitzero` (no `x-mcr-omit` in the schema) and every corpus frame of the type holds it. The Go tags decide
  optionality; the corpus confirms presence.

  It follows that every variant requires only `session_id`, `timestamp` and `type`, the three `event.Event` fields
  with no omit tag. Two Amendment R rows follow:
  * **S6i-b.** The `file` plan in the v0.26 history no longer lacks a required `agent_session_id`; its known
    violations are the missing `timestamp` and the unknown `plan_uri`.
  * **S6i-a.** Its plant can no longer be a dropped `agent_session_id`. It becomes a plan entry whose `priority` is
    outside the vocabulary, in both the event and its expected encoding.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W26 | The two rulings above | AD61; AD55 amended | CG1, CG2, S6r2 | theirs |
| CG1 | P3: a codex `thread/goal/updated` whose `ThreadGoal` holds `tokensUsed` | The `session_goal` event's `token_usage` equals it | `TestGoalReadsUpstreamThreadGoal` (new, `codex`) | read `tokenUsage` again |
| CG2 | P3: a `ThreadGoal` whose `tokenBudget` is null | No `token_budget` key on the event; the rest is carried | `TestGoalReadsUpstreamThreadGoal` null-budget case | treat a null budget as an error |
| S6r2 | P3: a field marked `omitempty` or `omitzero` in Go that every corpus frame of its type holds | Not required; S6r checks the amended rule in Go and in the derivation | `wiregen_test.py` `test_omitempty_field_present_everywhere_is_not_required`; `TestRequiredFromCorpus` | the derivation ignores `x-mcr-omit` |

Rows now: 196 live (192 + 4). Open: none.

**CG1's plant, ruled 2026-12-02.** The owner's ruling, quoted exactly: **"Record it as caught by its row plus the
corpus row, by design (Recommended)"**. Option text: "One MADR line with this run's failure lines as evidence; P3
closes." CG1's plant (`goal.go` reading `tokenUsage` again) is caught by CG1 and S6c together, by design, because
the `codex-goal` case records the producer's own output. The plant run's two failure lines:
`goalwire_test.go:35: [CG1] goal {Objective:Ship the schema Status:active TokenBudget:100000 TokenUsage:0}; want
tokensUsed 2500 as token_usage, budget 100000` and `corpus_test.go:173: [S6c] codex-goal/events.jsonl differs from
what the producer makes now; run its tests with -update-corpus`.

### Amendment T, 2026-12-02: P4's eight cases, ruled

P4's re-ground (PLAN, "P4 re-ground and missing-cases review") found eight open cases. The owner's rulings, as the
coordinator relayed them on 2026-12-02, quoted exactly, each with its option text:

1. **"Build it in P13 with its tests (Recommended)"**. "P4's round-trip break becomes 'encode with jsonEncode'
   instead."
2. **"Record each object's Go field order in the schema (x-mcr-order) (Recommended)"**. "Extracted from Go and checked
   by the extraction test; the generator follows it."
3. **"Build that decoder in P4 (Recommended)"**. "The round trip holds for every number, not just today's."
4. **"Generate toSessionEvent() now"**. "Pulls P5's work forward."
5. **"Sealed WireEvent + WireUnknown; open enums as String constants (Recommended)"**. "wire_gen.dart; nullable as T?;
   base64 as String; raw as Object?; legacy names accepted on receipt. New values never break an old phone."
6. **"Count it as caught by both rows by design, as with CG1 (Recommended)"**. "Same rule you used for the goal-token
   break."
7. **"Add the Flutter SDK's bin to the laptop's user PATH, scripted over ssh (Recommended)"**. "One host change; every
   tool finds it."
8. **"Fail when `flutter --version` differs from CI's pinned version (Recommended)"**. "Same rule as the Go half."

#### The amended decisions

* **AD62. The hash encoder moves to P13.** It is built there with X5a and X5b, its only correctness rows. AD13 stands.
  X5c's plant becomes "encode with `jsonEncode`".
* **AD63. `x-mcr-order`.** Every object def extracted from a Go struct carries `x-mcr-order`: its JSON keys in Go
  declaration order, which is the order `encoding/json` writes them. The extraction test (S1) compares it with Go. The
  generator refuses a def whose `x-mcr-order` is not exactly its property names. A variant has none of its own: its
  keys follow `event.Event`'s order. No def that a variant reaches has map-typed properties today; when one does, its
  keys are written sorted, as Go writes map keys.
* **AD64. The Dart decoder keeps number text.** `wire_gen.dart` holds its own JSON decoder. It keeps every number as
  the text received (`WireNumber`) and every object's key order. An `integer` field reads as an `int` from that text,
  and a `number` field keeps its `WireNumber` and is written back as the same text. A `date-time` field keeps the
  string received, with a `DateTime` getter. Strings are written in Go's wire form, as Go's `encoding/json` writes
  them:
  * `"` and `\` escaped;
  * `\b`, `\f`, `\n`, `\r` and `\t` written as named escapes, and other controls as `\u00xx`;
  * `<`, `>` and `&` written as `<`, `>` and `&`;
  * U+2028 and U+2029 escaped;
  * a lone surrogate written as `�`.

  A field Go may omit is left out only when null, that is, when it was not received. Go writes a pointer field
  holding `0` or `""` (`event.QuestionItem.min`, `event.Usage.cost_usd`), so emptiness is no test. A field Go never
  omits is always written: as its zero value when null, or as `null` when its type is `[T, "null"]`, as Go writes a
  nil pointer or slice. A `date-time` field also has a `DateTime?` getter, `<name>Time`.
* **AD65. `toSessionEvent()` now.** Every generated event class has `toSessionEvent()`.
  * **The map.** `scripts/wiregen.py` maps each wire key to its `SessionEvent` parameter and each nested def to its
    hand-written class. `entries` goes to `plan` and `truncated` to `toolTruncated`. `event.Capabilities` goes to
    `SessionCapabilities`, `event.Goal` to `SessionGoal`, `event.Artifact` to `ArtifactInfo` and `event.CodexPayload`
    to `CodexEventPayload`. Six wire keys that `SessionEvent` does not carry are listed by name: `approvals_reviewer`,
    `device_id`, `option_id`, `remove_turns`, `steer_message` and `title_generated`. The generator fails on any
    `event.Event` property that is neither mapped nor listed.
  * **Nested objects.** Each is built by its hand-written `fromJson` from the generated value's plain JSON. Today's
    defaults hold: absent lists `[]`, absent bools `false`, `seq` and the remove range `0`, timestamps through
    `DateTime.tryParse`.
  * **D1's comparison.** Every `SessionEvent` field is compared. The list of fields is checked against
    `SessionEvent`'s constructor, so a new field fails until it is compared. For each nested object, the generated
    value's plain JSON must equal the frame's own subtree.
  * **Rows moved to P4.**
    * D3's generated half: an unknown enum value is kept as its `String`.
    * D5's Dart half for every type: the keyed types from P5 and the rest from P6. It is the same corpus round trip
      as X5c.
  * **What P5 keeps.**
    * S4a and S4b (Dart);
    * G5a;
    * D2 for the keyed types;
    * the swap itself: `SessionEvent.fromJson` routes the nine keyed-snapshot types through the generated parser and
      `toSessionEvent()`;
    * D3's `identified_plans_test.dart` half.
  * **What P6 keeps.** D2 for the rest, DC1, and the swap of every other type.
* **AD66. The Dart shapes.**
  * The output is `apps/mobile/lib/data/protocol/wire_gen.dart`.
  * `sealed class WireEvent`, with one final class per variant and `WireUnknown`. `WireUnknown` keeps an unknown type
    and its decoded object, and `toSessionEvent()` gives what `SessionEvent.fromJson` gives for it today, which the reducer
    ignores (D4).
  * Every enum is a `String`, with an `abstract final class` of its values as constants, so a new value never breaks
    an old phone. *(2026-12-05, Amendment AD: reads "an agent's new value never breaks the phone", AD114.)*
  * `[T, "null"]` becomes `T?`, base64 is a `String`, and `x-mcr-raw` is an `Object?`.
  * *(2026-12-05, Amendment AD: retired, row W35, AD110.)* ~~An `x-mcr-legacy` shape is accepted on receipt. No event
    def has one today; P7's payloads do, and P7 builds the reading. Until then the generator refuses a def holding
    one, naming its path.~~
* **AD67. Plants that the corpus also catches.** A plant that changes what the generated parser or encoder makes,
  for a value the corpus holds, is caught by its own row and by X5c together, by design, as with CG1. D1's plant is
  the first such plant.
* **AD68. The laptop's Flutter on PATH, checked and repaired.** *(Corrected 2026-12-02, ruling below.)* Case 7's
  premise was wrong. The Flutter SDK's `bin` was already on the laptop's user `Path`. The exit 127 came from
  `run-heavy`, which starts a program without a shell: "cannot start flutter: [WinError 2] The system cannot find
  the file specified". Windows does not launch `flutter.bat` from a bare `flutter`.
  * `scripts/windows-flutter-path.py` is a check-and-repair. Over ssh, it confirms the folder is on the Windows user
    `Path` and adds it only when it is missing. It is idempotent, and it takes the ssh target and the SDK folder as
    arguments; no host name or real path is written in the repository.
  * The proof is `run-on-host --need windows -- flutter.bat --version`.
  * `scripts/ci-windows-local.ps1` runs `wiregen-check-dart` inside Git Bash, where `shutil.which` finds
    `dart.bat` (G8w).
  * `run-heavy`'s gap with `.bat` and `.cmd` is a follow-up on the dotfiles ledger, outside this record.
* **AD69. The Dart check pins Flutter.** `wiregen.py --check --dart` and `wiregen.py --dart` fail when the first
  line of `flutter --version` that starts `Flutter` and a space (a notice may come above it) names a version other than `.github/workflows/ci.yml`'s `FLUTTER_VERSION`. This is the
  same rule the Go half applies to `go.mod`.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W27 | The eight rulings above | AD62 to AD69 | the rows below; X5c, D1, D3, D5 as amended | theirs |
| OR1 | P4: every object def extracted from a Go struct | Carries `x-mcr-order` equal to Go's declaration order; the generator refuses one that is not exactly its properties | `TestWireSchemaMatchesGoTypes`; `wiregen_test.py` order cases | swap two keys in `event.PlanEntry`'s `x-mcr-order` |
| NT1 | P4: a frame holding `0.1`, `1e-7`, `1e+21`, `9007199254740993`, `-0` and `0.0012358900000000001` in its `number` fields | The Dart round trip writes each number's text unchanged | `wire_corpus_test.dart` number case | parse numbers with `double.parse` and write `toString()` |
| WP1 | P4: the Windows laptop, checked by `scripts/windows-flutter-path.py` | The script reports the folder on the user `Path` and changes nothing on a second run; `run-on-host --need windows -- flutter.bat --version` exits 0 and names CI's pin | the run's output; `windows_flutter_path_test.py` | the script writes the machine `Path` instead of the user's |
| DV1 | P4: `wiregen.py --dart` with a Flutter version other than CI's pin | Exits 1 naming both versions; nothing is written | `wiregen_test.py` Flutter pin cases | skip the comparison |
| X5c | *(amended, AD62)* Dart's round trip of a Go frame | Uses the Go-wire-form encoder | `wire_corpus_test.dart` round-trip case | encode with `jsonEncode` |
| D1 | *(amended, AD65)* Every corpus frame through the generated parser and `toSessionEvent()`, and through `SessionEvent.fromJson` | Every `SessionEvent` field equal; each nested object's plain JSON equal to the frame's subtree | `wire_gen_parity_test.dart` | the generated parser drops one field (caught with X5c, AD67) |

Rows now: 201 live (196 + 5; X5c and D1 amended in place). Open: none.

**AD68's premise, ruled 2026-12-02.** The owner's ruling, quoted exactly: **"Keep the script as a check-and-repair,
fix the record, prove with flutter.bat; note run-heavy as a follow-up (Recommended)"**. Option text: "Record edits
only; P4 continues; run-heavy's .bat/.cmd gap goes on the dotfiles ledger." AD68 and WP1 are corrected in place.

**AD67 extended, ruled 2026-12-03.** The owner's ruling, quoted exactly: **"Yes, record both as caught by their row
plus the named others (Recommended)"**. Option text: "Same as CG1 and the earlier P4 ruling; failure sets recorded in
the PLAN; P4 closes." Two more plants count as caught by their own row plus the rows named here, by design. In each,
two rows check the same encoder or decoder:

* `x5c-json-encode` (X5c) is caught by X5c and NT1.
* `nt1-number-field-as-double` (NT1) is caught by NT1, D1 and X5c.

### Amendment U, 2026-12-03: `artifact` has a producer; S6t exempts nothing

[0254-MADR-restore-or-retire-the-artifact-event.md](0254-MADR-restore-or-retire-the-artifact-event.md) (accepted)
restored `artifact`'s producer: `acpagent` turns an image block in an ACP tool call's content into an artifact event.
Its owner ruling R2, quoted exactly with its option text: "After 0251's current phase commits, before its P16
(Recommended)"; "0254's builder writes 0251's amendment lifting the exemption; no file conflicts." Written by the
0254 builder, after 0251 P4 (`9aad31d5`) and before 0251 P16.

* **AD59 is superseded.** `artifact` has a corpus case of its own, `acpagent-artifact` (provenance `input`), and
  S6, S6v and S6r check its frames as they check every other type's. `--derive-required` gave `variant.artifact` a
  `required` list.
* **S6t exempts nothing.** `internal/wire/corpus_test.go`'s `exempt` map is empty and its count check requires zero.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W23, superseded | 0254 MADR rows A19 and A25 | AD59 no longer holds | S6x as amended | S6x's |
| S6x, amended | P3: S6t's exemption list | Empty: every `event.Types()` entry has a corpus frame, `artifact` from `acpagent-artifact` | `TestCorpusCoversEveryType` | delete `acpagent-artifact/events.jsonl` on a copy (fails "no corpus frame of artifact"); exempt a type (fails "1 exemptions") |

Rows now: ~~187~~ 199 live (two amended; W23 superseded). Open: none. *(Corrected 2026-12-03 by Amendment V,
which counted the rows with `scripts/count_record_rows.py`.)*

### Amendment V, 2026-12-03: P5's cases, ruled

P5's re-ground (PLAN, "P5 re-ground and missing-cases review") found five open cases and one wrong count. The owner's
rulings, as the coordinator relayed them on 2026-12-03, quoted exactly with their option text:

1. **"Move the four app call sites onto the exact-text decoder now"**. "Pulls P13's client work forward."
2. **"Stay lenient (never throws on receipt), pinned by a test (Recommended)"**. "Matches the record's 'open on
   receipt, never throws'."
3. **"Fold each corpus case through both parsers; require equal transcript state (Recommended)"**. "Proves the swap
   changes nothing, without P10's files."
4. **"Generate the op/key/batch tables in Dart and test each swapped type's merge rule through the reducer
   (Recommended)"**. "Includes 'absent list keeps the old one' and 'diagnostics_changed leaves the transcript
   unchanged'; other types follow in P6."
5. **"The app reads the generated batchable set; a test pins it to today's nine (Recommended)"**. "One source of
   truth."

The sixth case was a fact to correct, not a ruling. Amendment U's "Rows now: 187 live" is wrong.
`scripts/count_record_rows.py`, new, counts this MADR's decision rows:

* rows are keyed by id, and a later row amends an earlier one;
* a row is dead when any of its cells is struck, when it says it is superseded, when prose replaces it, or when it
  is listed under "Struck above" or "Superseded rows above are struck in place";
* a row whose test is retired but whose outcome still holds stays live. S5b is one: R5b retired its test, and S5c's
  test replaced it.

On 2026-12-03, before this amendment, it counted 229 row ids, 199 live and 30 dead. S5, struck in its Condition cell,
was missed by the first version of the counter, which gave 200; the review caught it. Amendment T left 201, and
Amendment U superseded W23. Amendment U's count is corrected here.

#### The amended decisions

* **AD70. The phone decodes events with the exact-text decoder (ruling 1).**
  * **The frame.** `McremoteClient._onMessage` decodes each text frame once, with `wireDecode`. `Envelope.fromJson`
    reads its plain form (`wirePlain`), so every other reader is unchanged. The `Envelope` keeps its payload's
    decoded tree as `wirePayload`.
  * **The four call sites** build each event from that tree:
    * the live event at `mcremote_client.dart:2984`;
    * the history page at `:3519-3521`;
    * the earlier page at `:3578-3580`;
    * the pending asks at `:3614`.

    Each calls `sessionEventFromWire` in the hand-written `apps/mobile/lib/data/protocol/wire_frames.dart`. It
    sends the nine keyed-snapshot types through `WireEvent.fromWire(...).toSessionEvent()`, and every other type
    through `SessionEvent.fromJson` of the plain form, until P6.
  * **`SessionEvent.fromJson` stays the hand-written parser.** It is D1's and D2's oracle until P6 retires it. AD65's
    "behind `SessionEvent.fromJson`" now means behind this facade.
  * **Fallback.** When `wireDecode` refuses a frame, `_onMessage` decodes it with `jsonDecode`, as today, with no
    `wirePayload`. Its events go through `SessionEvent.fromJson`, and a debug line names the frame type. A probe found
    no text that `jsonDecode` accepts and `wireDecode` refuses: 24 forms, including leading zeros, `1.`, `+1`, `NaN`,
    a BOM, raw controls, U+2028, `\/` and trailing commas. So the fallback is tested through an injected decoder.
    The one difference the review found was nesting: `wireDecode` is recursive, and at depth 10,000 it overflowed
    the stack where `jsonDecode` did not. It now refuses nesting deeper than 1,000 (`wireMaxDepth`) with a
    `FormatException`, so such a frame takes the fallback.
  * **What moves from P13.** No P13 row moves whole. P5 takes the receive side of AD25 and AD64: the phone now holds
    each number's received text. P13 keeps X3, X4, X4a, X5a, X5b and X12, the hash encoder (AD62) and the hash over
    the kept text.
* **AD71. Lenient on receipt (ruling 2).** For a swapped type, a field of the wrong type reads as null and the rest of
  the frame is kept; the facade never throws on receipt. `SessionEvent.fromJson` throws on such a field, and those
  frames were lost; that is the behaviour change.
* **AD72. D2 at P5 (ruling 3).** For each corpus case, all its frames are folded through `applySessionEvent` twice,
  starting from an empty `SessionTranscript`: once from `SessionEvent.fromJson`, once from `sessionEventFromWire`.
  The two states must be equal. The comparison covers every field of `SessionTranscript`; the field list is checked
  against its constructor, and items are compared by their `toJson`. `state.json` stays with K2 in P10.
* **AD73. S4a's Dart half (ruling 4).** `wire_gen.dart` gains `wireOps`, `wireKeys` and `wireBatchable`, generated
  from `x-mcr-op`, `x-mcr-key` and `x-mcr-batch`. `wire_tables_test.dart` drives `applySessionEvent` with two frames
  for each of the nine swapped types, and asserts the fold that type's generated op names:
  * `replace` drops the old value;
  * a keyed `replace` keeps other keys;
  * `upsert` by key keeps other keys;
  * `upsert` without a key keeps the fields the second frame leaves out (S4b: an absent list keeps the old one).

  `diagnostics_changed` leaves the transcript unchanged, as DC1's entry asks of P5. P6 adds the other types.
* **AD74. G5a (ruling 5).** `_isBatchableEvent` reads `wireBatchable`, and `wire_tables_test.dart` pins
  `wireBatchable` to today's nine types.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W28 | The five rulings above | AD70 to AD74 | the rows below | theirs |
| CS1 | P5: a live `event` frame of a swapped type, holding `seq` and a field of the wrong type | The client emits one event: `seq` kept from the exact-text tree, the bad field null | `wire_frames_test.dart` live case (a local TLS daemon) | the call site parses with `SessionEvent.fromJson` again |
| CS2 | P5: a `session.history` page holding such an event | The page holds it, as CS1 | `wire_frames_test.dart` history case | the same, at `:3519` |
| CS3 | P5: an earlier history page (`before_seq`) holding such an event | The same | `wire_frames_test.dart` earlier-page case | the same, at `:3578` |
| CS4 | P5: `session.pending_asks` holding a `permission_request` with `seq` | The event keeps its `seq` | `wire_frames_test.dart` pending-asks case | the same, at `:3614` |
| FB1 | P5: a frame `wireDecode` refuses | Decoded as today with `jsonDecode`; its events read by `SessionEvent.fromJson` | `wire_frames_test.dart` fallback case (injected decoder) | drop the fallback |
| LN1 | P5: a swapped type with a field of the wrong type | No throw; that field null, the rest kept | `wire_frames_test.dart` lenient case | the facade rethrows |
| D2 | *(amended, AD72)* Each corpus case folded through `applySessionEvent` from both parsers | Equal transcript state | `wire_corpus_test.dart` fold case | fold `identified_plan` as a merge (by the generated path) |
| S4a | *(Dart half defined, AD73)* Each of the nine swapped types | The reducer folds as `wireOps` and `wireKeys` say; `diagnostics_changed` leaves the transcript unchanged | `wire_tables_test.dart` | set `identified_plan`'s generated op to `upsert` |
| G5a | *(amended, AD74)* The phone's batchable set | `_isBatchableEvent` reads `wireBatchable`, pinned to today's nine | `wire_tables_test.dart` | drop `plan` from the generated set |
| RC1 | The live-row count | `scripts/count_record_rows.py` counts as described; "Rows now" states its number | `count_record_rows_test.py` | count an amended id twice |

Rows now: 207 live (199 + 8 new; D2, S4a and G5a amended in place), by `scripts/count_record_rows.py`. Open: none.

### Amendment W, 2026-12-04: P6's two cases, ruled

P6's re-ground (PLAN, "P6 re-ground and missing-cases review") found two open cases. The owner's rulings, as the
coordinator relayed them on 2026-12-04, quoted exactly with their option text:

1. **"Keep it as oracle and fallback; a later record retires it (Recommended)"**. "Every known type swaps now; two
   parsers remain for a while."
2. **"Define each rule's check through the reducer; test every type by its rule (Recommended)"**. "One scenario per
   type: append joins the row, set replaces, status changes in place, remove deletes, point adds one row (or a cited
   no-op)."

#### The amended decisions

* **AD75. Every known type through the generated parser; `SessionEvent.fromJson` kept (ruling 1).**
  `sessionEventFromWire` reads every type in `wireOps` through `WireEvent.fromWire(...).toSessionEvent()`.
  `SessionEvent.fromJson` stays, as:
  * D1's and D2's oracle;
  * ~~the reader for a type the build does not know (`WireUnknown`);~~ *(2026-12-05, Amendment AD: retired, AD111.)*
  * FB1's fallback for a frame the exact-text decoder refuses.

  AD70's "until P6 retires it" is superseded. Retiring it is a follow-up for a later record. AD71's leniency now
  covers every known type.
* **AD76. S4a's Dart half for every type (ruling 2).** Each of the 38 types has one scenario through
  `applySessionEvent`, and the fold it shows must be the one its generated op names:
  * `append`: a second chunk with the same native ids joins the first's row; there is one row.
  * `set`: the second value replaces the first, with no transcript row. `session_title` is folded by the sessions
    list, not the reducer, so its check runs there (`sessions_screen_test.dart`); through `applySessionEvent` it
    leaves the transcript unchanged. *(2026-12-04, review.)*
  * `status`: the same item's status changes in place, with no new row.
  * `remove`: the named rows are deleted.
  * `point`: each frame adds one row, or, for a type the reducer draws nothing for, leaves the transcript unchanged.
    The test names each such type with the reducer line that ignores it.
  * `replace` and `upsert`, keyed or not: as AD73.

  `diagnostics_changed` keeps op `point`, and its scenario is DC1's (AD45).

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W29 | The two rulings above | AD75, AD76 | SW1, S4a as amended, DC1 | theirs |
| SW1 | P6: a frame of any type in `wireOps` reaching `sessionEventFromWire` with its tree | Read by the generated parser; a type outside `wireOps` and a frame with no tree are read by `SessionEvent.fromJson` | `wire_frames_test.dart` swap cases | a known type read by `SessionEvent.fromJson` again |
| S4a | *(amended, AD76)* Every event type | The reducer folds it as its generated op says, by AD76's check for that op; `diagnostics_changed` by DC1 | `wire_tables_test.dart` | set `tool_call`'s generated op to `append` |
| RT1 | Follow-up, outside this record | A later record retires `SessionEvent.fromJson` | none (scope) | none |

Rows now: 210 live (207 + 3; S4a amended in place), by `scripts/count_record_rows.py`. Open: none.

### Amendment X, 2026-12-04: P7's three cases, ruled

P7's re-ground (PLAN, "P7 re-ground and missing-cases review") found three open cases. The owner's rulings, as the
coordinator relayed them on 2026-12-04, quoted exactly with their option text:

1. **"Generate Dart types for all, check them; swap no app readers yet (Recommended)"**. "Readers move with the
   feature that uses them (e.g. P9's auth); some types unused for now."
2. **"A Go test builds one value per payload type and writes them as fixtures (Recommended)"**. "84 hand-built
   values; Dart round-trips them byte for byte and checks against the hand-written classes."
3. **"Write golden cache fixtures now; the check reloads and re-saves them byte-identical (Recommended)"**. "One
   fixture set and a test; guards the cache format against any later change."

#### The amended decisions

* **AD77. Payload types (ruling 1).**
  * `wire_gen.dart` gains a class for every def a payload root reaches, with the decoder and Go-wire-form encoder
    P4 built. That covers the `protocol.*`, `provider.*`, `session.*` and `receipt.*` defs; an `event.Event` inside a
    payload is a `WireEvent`.
  * As Go writes them (AD64; the review): a list or map item Go can write as null stays null, and a raw field sent as
    JSON null is written back as null, apart from an absent one. A map's keys are sorted by their UTF-8 bytes (AD63),
    and an absent event is written as Go's zero event.
  * The generator lifts P4's two refusals. A map is written with its keys sorted (AD63)~~, and an `x-mcr-legacy`
    alternative is accepted on receipt (AD66)~~. *(2026-12-05, Amendment AD: the `x-mcr-legacy` half is retired,
    AD110.)*
  * No app reader moves in P7. A payload type moves when the feature that reads it does.
* **AD78. Payload fixtures (ruling 2).** A Go test in `internal/wire` builds one value of each of the 84
  `protocol.*Payload` roots and writes it to `testdata/wire-payloads/<def>.json`.
  * Without `-update-corpus`, it checks the committed bytes, as S6c does.
  * The fixtures go through the corpus scrub and the identifier checks (S6s): no home path, host or real id.
  * D5's Dart half round-trips each file byte for byte. D1 compares the generated parse with the hand-written class
    wherever one exists, field by field.
  * **How the values are built, ruled 2026-12-04.** The owner's ruling, quoted exactly: **"A schema-guided filler in
    the Go test, with hand overrides where a value must make sense (Recommended)"**. Option text: "Every field set
    deterministically; values are uniform rather than realistic." The evidence was the count: the 84 roots hold 318
    top-level fields and reach 69 nested defs with 434 more, so about 750 fields by hand.
    * The filler sets every field from its Go type and the schema: a string from the field name, the first listed
      value of an enum, 1 for numbers, true, one-element slices and maps, and non-nil pointers.
    * Hand overrides apply where a value must make sense. The one used: an `event.Event` inside a payload is a real
      `notice` frame, so the phone reads it as that variant. PL3 skips events, which the wire corpus checks (S6).
    * Every fixture must validate on send.
    * PL3 checks that no schema field is left unset.
* *(2026-12-05, Amendment AD: retired, row W35, AD109.)* **~~AD79. Cache fixtures (ruling 3).~~** `apps/mobile/test/fixtures/transcript_cache/` holds golden files written by
  today's cache writer, one transcript per `ChatItem` kind. C1 loads each one and re-saves it byte-identical. Its plant
  changes a stored field in `ChatItem.toJson`.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W30 | The three rulings above | AD77 to AD79 | PL1, PL2, D1 and D5 (payload cases), C1 | theirs |
| PL1 | P7: every `protocol.*Payload` root | Has a fixture that equals what Go marshals now; a root with none fails | `TestPayloadFixtures` (new) | hand-edit one fixture |
| PL2 | P7: the payload fixtures | Scrubbed: no home path, host or real id | `TestPayloadFixturesScrubbed` (new) | a fixture holding a home path |
| D5 | *(payload cases, AD78)* Each payload fixture | Dart's round trip equals the file byte for byte | `wire_payloads_test.dart` (new) | the encoder writes a map's keys unsorted |
| D1 | *(payload cases, AD78)* Each payload fixture with a hand-written class | Every field equal | `wire_payloads_test.dart` | the generated parser drops one payload field |
| PL3 | P7: each payload fixture, walked with its def | Every property of every object is present, and none is null, so no field goes untested | `TestPayloadFixturesSetEveryField` (new) | the filler leaves bools at false, which `omitempty` drops |
| C1 | ~~*(amended, AD79)* The cache's golden fixtures~~ *(2026-12-05, Amendment AD: retired, W35.)* | Load and re-save byte-identical | `transcript_cache_fixture_test.dart` (new) | a stored field renamed in `ChatItem.toJson` |

Rows now: 214 live (210 + 4; D1, D5 and C1 amended in place), by `scripts/count_record_rows.py`. Open: none.

**C1's finding, ruled 2026-12-04.** The owner's ruling, quoted exactly: **"Rebuild the number only when missing or
negative, so a stored 0 stays 0 (Recommended)"**. Option text: "One-line decoder change, a unit test, and the cache
check passes for every case."

The fault: a cached transcript with control state but no items was saved with `nextSeq` 0 and reloaded with 1,
because `decodeTranscriptCachePayload` (`apps/mobile/lib/data/chat/transcript_cache.dart:79-82`) rebuilt every
`nextSeq <= 0` from the items.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| NS1 | A cached transcript whose `nextSeq` is stored as 0, missing, or negative | A stored 0 loads as 0. A missing or negative value is rebuilt from the items, as before | `transcript_cache_fixture_test.dart` unit cases; C1's `control` fixture | rebuild on `<= 0` again |

Rows now: 215 live (214 + 1), by `scripts/count_record_rows.py`. Open: none.

**The P7 review's two questions, ruled 2026-12-04.** The owner's rulings, quoted exactly:

* I3: **"Number filled values 1, 2, 3… and add a zero-value fixture per payload (Recommended)"**. Option text: "84 more
  fixtures; catches swapped number fields and the null/zero paths; values no longer all '1'."
  * AD78 is amended: the filler numbers each number field from a counter, 1, 2, 3 in field order, instead of setting
    every one to 1.
  * Each root also has `testdata/wire-payloads/zero/<def>.json`, its zero value as Go marshals it. PL1 checks it and
    D5 round-trips it. The zero set is not validated on send: a zero value can hold an empty enum.
* Q1: **"Rebuild the number when missing, negative, or not above the highest item's (Recommended)"**. Option text: "A
  damaged file can't produce duplicate sequence numbers; the earlier rule widens." NS1 is amended: `nextSeq` is rebuilt
  when it is missing, negative, or not above the highest item seq. A stored 0 with no items still loads as 0.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| NS1 | *(amended)* A cached transcript whose `nextSeq` is missing, negative, or not above its highest item seq | Rebuilt from the items; a stored 0 with no items stays 0 | `transcript_cache_fixture_test.dart` unit cases; C1's `control` fixture | rebuild only when missing or negative |
| PL1 | *(amended)* Every `protocol.*Payload` root | Has a filled fixture and a zero-value fixture, each equal to what Go marshals now | `TestPayloadFixtures` | hand-edit one zero fixture |

Rows now: 215 live (NS1 and PL1 amended in place), by `scripts/count_record_rows.py`. Open: none.

### Amendment Y, 2026-12-04: P8's four cases, ruled

P8's re-ground (PLAN, "P8 re-ground and missing-cases review") found four open cases. The owner's rulings, as the
coordinator relayed them on 2026-12-04, quoted exactly with their option text:

1. **"A violation fails the test that caused it, unless that test declares it expects violations (Recommended)"**.
   "Deliberate tests opt in and keep checking their input is invalid."
2. **"A schema keyword on ~40 payload types; the generator emits the map; a test checks every handled type is mapped
   (Recommended)"**. "One source of truth; dispatch validates before the handler runs."
3. **"Generate them in P8 with a parity test against the Go validators (Recommended)"**. "Over the corpus, payload
   fixtures and a set of invalid frames."
4. **"A count per type and path, one line on the Recent errors screen in debug/profile builds; the first of each also
   recorded (Recommended)"**. "Visible on the device, not noisy."

#### The amended decisions

* **AD80. A test build fails the test that caused a violation (ruling 1).**
  * In a test binary (`testing.Testing()`), every inbound and outbound violation is recorded in `internal/wire` with
    its edge, type and path.
  * A test that drives an edge registers itself through the package's test setup (`wiretest.Track(t)`). At cleanup it
    fails, naming each violation recorded while it ran, unless it called `wire.ExpectViolations(t)`.
  * The deliberate `bad_payload` tests call `ExpectViolations`, and still assert their refusal.
  * Outside a test binary this hook does nothing.
* **AD81. `x-mcr-request` (ruling 2).**
  * A payload def lists, under `x-mcr-request`, the envelope `type` values that carry it.
  * The generator emits the map from request type to def, for Go and for Dart.
  * The server's dispatch validates `env.Payload` against the mapped def before the handler runs, and behaves by AD6.
  * A test fails when the dispatch handles a type the map lacks, or when the map names a type the dispatch does not
    handle.
* **AD82. Dart validators (ruling 3).** `wire_gen.dart` gains a checker per def, in D7's two directions, as the Go
  validators do. A parity test runs the Go and Dart validators over the wire corpus, both payload fixture sets and a
  committed set of invalid frames (`testdata/wire-invalid/`). Each frame must yield the same violation paths and rules
  in both languages.
* **AD83. The phone's count (ruling 4).** In debug and profile builds, the phone validates each received event and
  payload.
  * It keeps an in-memory count per type and path.
  * The Recent errors screen shows one line: the total, and the most frequent type and path.
  * The first violation of each type and path is recorded through `ErrorRecorder`.
  * A release build does not validate (V4).

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W31 | The four rulings above | AD80 to AD83 | TB1, RV1, DV2, PC1 and AV1, V2a, V3, V4, V5 | theirs |
| TB1 | A test that drives an edge which records a violation | Fails naming the violation, unless it called `wire.ExpectViolations(t)` | `TestViolationFailsItsTest` (new; a nested run) | drop the cleanup check |
| RV1 | Every request type the server's dispatch handles | Mapped by `x-mcr-request` to one payload def; the map names no other type | `TestRequestTypesMapped` (new) | remove one type's keyword |
| DV2 | The corpus, both payload fixture sets and `testdata/wire-invalid/` | Go and Dart give the same violation paths and rules for each | `TestInvalidFramesViolate` (Go) and `wire_validation_parity_test.dart` (new) | a Dart checker skips its required fields |
| PC1 | A phone violation in a debug or profile build | Counted per type and path; one line on Recent errors; the first of each recorded once | `wire_validation_test.dart` (new) | record every violation |

Rows now: 220 live (215 + 5), by `scripts/count_record_rows.py`. Open: none.

### Amendment Z, 2026-12-04: P8's first check, ruled

P8's first check (PLAN, "P8 first check") found that AD80's "the running test" is not always the test that caused a
violation: `ws.Server` and `session.Manager` goroutines outlive their test, because `httptest.Server.Close` does not
wait for a hijacked connection. It also found seven request types with no payload, and no map on the phone from a
received envelope type to its def. The owner's rulings, as the coordinator relayed them on 2026-12-04, quoted exactly
with their option text:

1. **"Each server/manager remembers the test that built it and charges it (Recommended)"**. "Exact; tracking goes into
   37 helpers and ~300 tests; a late violation fails the run naming its test."
2. **"One shared closed 'empty' payload type for all seven (Recommended)"**. "An absent or null payload is skipped;
   '{}' validates."
3. **"A response keyword on ~45 types, a generated map, and a coverage test (Recommended)"**. "Same pattern as the
   request map; a new row and a deliberate break."
4. On the 46 markdownlint findings in these records: **"Fix them in P8's records commit and add records to a lint gate
   (Recommended)"**. "Small cleanup; future record edits stay clean."

The three readings the first check took stand as readings: AV1's count is in memory; dispatch also checks the inbound
envelope; V5 checks in the Receive direction.

#### The amended decisions

* **AD84. The edge keeps its test (ruling 1; amends AD80).**
  * `wiretest.Track(t)` makes `t` the tracked test. In a test binary, `ws.New` and `session.NewManager*` keep the test
    tracked when they are built, and charge every violation they raise to it, on any goroutine and at any time.
  * Building an edge with no tracked test, in a test binary, panics naming `wiretest.Track`.
  * A violation charged to a test that has ended panics, naming that test and the violation, so the run fails.
  * `Track` goes into the test helpers that build an edge, and into each test that builds one inline.
* **AD85. `request.Empty` (ruling 2; amends AD81).** One hand-written def, `request.Empty`: an object with no
  properties, closed. It carries `x-mcr-request` for `ping`, `session.list`, `session.pending_asks`, `receipts.list`,
  `devices.list`, `codex.runtime.read` and `codex.doctor.run`. Dispatch skips an absent or `null` payload, and
  validates any other payload, `{}` included.
  * *(Corrected 2026-12-04, during step 1.)* The types are eight, not seven. `providers.list` decodes no payload
    either (`handleProvidersList`), and the phone sends it `payload: {}` (`mcremote_client.dart:3646`). The first
    check's scan missed it. It is mapped to `request.Empty` with the other seven, as the ruling's "all seven" means
    every payloadless type. RV1's outcome counts eight. Ruled 2026-12-04, quoted exactly: **"Yes, all eight use
    the shared empty type (Recommended)"**. Option text: "Same intent as your ruling; recorded as a fact
    correction."
* **AD86. `x-mcr-response` (ruling 3).** A payload def lists, under `x-mcr-response`, the envelope `type` values the
  daemon sends carrying it. The generator emits the map, for Go and for Dart. The phone validates a received payload
  against the mapped def (AD83). A test type-checks `internal/ws` and fails when an envelope type it sends with a schema
  def as payload is unmapped, or when the map names a type it never sends with that def. A payload whose Go type is not
  a schema def is outside the map.
* **AD87. The records lint gate (ruling 4).** `make markdownlint-records` runs the repository's markdownlint over the
  0251 records, and `make preflight` runs it. The 46 findings, and the 4 in P8's uncommitted entries, are fixed.
* **AD88. The readings.** AV1's count is in memory, per type and path, read by its test; nothing else shows it.
  Dispatch checks the inbound envelope against `protocol.Envelope`, Receive, as well as its payload: AD56's "unchecked
  until P8" ends here. V5 checks `history.json` events in the Receive direction.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W32 | The four rulings above | AD84 to AD88 | TB1, TB2, TB3, RV1, RS1, LG1, EN1 | theirs |
| TB1 | *(amended, AD84)* A violation from an edge built by a tracked test, raised while another test runs | Charged to the test that built the edge, which fails naming it unless it called `wire.ExpectViolations(t)` | `TestViolationFailsItsTest` (new; nested runs) | charge the test running when the violation is raised |
| TB2 | An edge built in a test binary with no tracked test | Panics naming `wiretest.Track` | `TestEdgeWithoutTrackPanics` (new) | build the edge silently |
| TB3 | A violation charged to a test that has ended | Panics naming that test and the violation | `TestLateViolationFailsTheRun` (new; a child process) | drop the late violation |
| RV1 | *(amended, AD85)* Every request type the server's dispatch handles | Mapped by `x-mcr-request` to one payload def, the eight payloadless types (AD85, corrected) to `request.Empty`; the map names no other type; an absent or `null` payload is skipped | `TestRequestTypesMapped` (new); `TestInboundRequestValidation` (new) | remove one type's keyword |
| RS1 | Every envelope type `internal/ws` sends with a schema def as payload | Mapped by `x-mcr-response` to that def; the map names no other pair | `TestResponseTypesMapped` (new) | remove one type's keyword |
| EN1 | An inbound envelope that fails `protocol.Envelope` | Counted and charged as AV1 | `TestInboundRequestValidation` envelope case | skip the envelope check |
| LG1 | A markdownlint finding in a 0251 record | `make markdownlint-records` fails; `make preflight` runs it | the target, run on a scratch clone with a planted finding | none: the plant is the test |

Rows now: 226 live (220 + 6; TB1 and RV1 amended in place), by `scripts/count_record_rows.py`. Open: none.

### Amendment AA, 2026-12-04: P8's review, ruled

P8's code review (PLAN, "P8 review") returned FIX REQUIRED with three open questions. The owner's rulings, as the
coordinator relayed them on 2026-12-04, quoted exactly with their option text:

1. On the Critical, the inbound count has no bound: **"Count by shape (unknown keys under their parent, unmapped types
   under one bucket), cap 256 per edge, one log line per frame (Recommended)"**. "Bounded memory and logs; a test
   proves the bound."
2. On the Important, late violations swallowed by `recover` (`net/http` `server.go:1960`, `internal/ws/server.go:1032`):
   **"Print the test name and violation, then exit the test binary with failure (Recommended)"**. "Can't be swallowed;
   the test extends through both paths."
3. On V5's warning, repeated on every load: **"Once per file per daemon run (Recommended)"**. "Visible, not repeated."

The review's two Minors are fixed within the record (AD92): a throwing recorder stops the rest of a frame's count
(`wire_validation.dart:124`), and the Recent errors line does not update while the screen is open.

#### The amended decisions

* **AD89. The count is bounded (ruling 1; amends AD6 and AD88).**
  * `wire.Report` counts each violation under a key by shape. An `unknown property` counts under its parent's path,
    without the key's name. An inbound frame whose type has no request def counts under the type `(unmapped)`.
  * An edge holds at most 256 keys. Once it does, a violation whose key is new counts under the type `(overflow)`,
    with an empty path.
  * Outside a test binary a frame logs at most one line: for the first of its violations whose key has not logged in
    the last minute. The line names the frame's type and that violation's path and rule, and how many violations the
    frame held. The type is cut at 64 bytes and the path at 256 (a reading, below).
  * Both edges count this way. In a test binary the tracked test is still charged every violation with its full path
    (AD80, AD84), so what a test sees is unchanged.
* **AD90. A late violation exits the test binary (ruling 2; amends AD84's third bullet).** In a test binary, a
  violation charged to a test that has ended is printed on standard error, naming that test and the violation, and the
  test binary exits with status 1 (`os.Exit(1)`). No `recover` swallows it: not `net/http`'s on the WebSocket read
  loop, nor `dispatchAsync`'s. TB3 runs through a bare goroutine, a `ws.Server` read loop and a `dispatchAsync`
  handler.
* *(2026-12-05, Amendment AD: retired, row W35, AD109.)* **~~AD91. V5 warns once per file per daemon run (ruling 3;
  amends V5).~~** A daemon opens one `session.Store`. The
  store remembers each session whose `history.json` has warned, and a later `LoadHistory` of that session in the same
  process neither checks nor warns again. A new process warns again.
* **AD92. The review's Minors (fixed within the record).**
  * A recorder that throws costs only its own record. The rest of the frame's violations are counted, and each
    failure is printed.
  * `WireValidation` notifies its listeners when a frame adds to the count. The Recent errors screen rebuilds its line
    when notified, so the line follows the count while the screen is open.

**Readings taken, not open** (the owner may overrule):

* The logged type is cut at 64 bytes, as the `unknown_type` reply already cuts it (`internal/ws/server.go`, the
  dispatch's `default` arm). The logged path is cut at 256 bytes. A cut value ends in `…`.
* The 256-key cap counts keys, not violations. A key already held keeps counting after the cap is reached.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W33 | The three rulings above, and the review's two Minors | AD89 to AD92 | AV1, AV2, TB3, V5, PC2, PC3 | theirs |
| AV1 | *(amended, AD89)* A client request failing its validator | AD6: dispatched unchanged; counted by shape (an unknown key under its parent, an unmapped type under `(unmapped)`); logged at most once per frame and once a minute per counted key; a test build fails | `TestInboundRequestValidation` (the shape); `TestCountsPerEdgeTypeAndPath` (the `(unmapped)` bucket, apart from EN1) | count an unknown key under its own path; count an unmapped type under its own name |
| AV2 | Frames carrying many distinct unknown keys, array indexes and unmapped types | Each edge holds at most 256 keys, the rest under `(overflow)`; each frame logs at most one line; the logged type and path are cut at 64 and 256 bytes | `TestCountIsBounded` (new) | drop the cap; log every violation of a frame; log the path uncut |
| TB3 | *(amended, AD90)* A violation charged to a test that has ended, on a bare goroutine, the WebSocket read loop or a `dispatchAsync` handler | Printed naming that test and the violation; the test binary exits with status 1 | `TestLateViolationFailsTheRun` (bare goroutine); `TestLateViolationFailsTheRunThroughServer` (new; read loop and `dispatchAsync`); each a child process | panic instead of exiting |
| V5 | ~~*(amended, AD91)* A `history.json` event that fails its validator~~ *(2026-12-05, Amendment AD: retired, W35.)* | Kept; one warning per file per daemon run, naming the first `seq`; a new store warns again | `TestLoadHistoryKeepsInvalidEventAndWarns` | warn on every load |
| PC2 | A recorder that throws, on a frame with several violations | Every violation counted; each failure printed; `observe` returns normally | `wire_validation_test.dart` throwing-recorder case | let the throw end the frame |
| PC3 | A violation counted while Recent errors is open | The line appears and follows the count without reopening the screen | `wire_validation_test.dart` live-line case | read the count once per build, unwatched |

Rows now: 230 live (226 + 4; AV1, TB3 and V5 amended in place), by `scripts/count_record_rows.py`. Open: none.

### Amendment AB, 2026-12-04: a report from an untracked edge exits too

The P8 fixes (PLAN, "P8 fixes") left one panic on a wire edge. In a test binary, a violation from an edge that no
tracked test built (a struct-literal `ws.Server`) panics in `charge`. The same `recover`s AD90 names could swallow
that panic. The owner's ruling, as the coordinator relayed it on 2026-12-04, quoted exactly with its option text:
**"Route it through the same print-and-exit path as late violations (Recommended)"**. "Small change; can't be
swallowed; one test expects exit 1."

The 64- and 256-byte cuts of Amendment AA's reading stand as a recorded reading.

* **AD93. A report from an untracked edge exits (amends AD84 and TB2).** In a test binary, a violation that no tracked
  test can be charged with is printed on standard error, naming `wiretest.Track(t)`, the edge, the type and the
  violation. The test binary then exits with status 1, as AD90's late violation does. Building an edge with no tracked
  test still panics on the test's own goroutine, where no `recover` stands.

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| TB2 | *(amended, AD93)* An edge built in a test binary with no tracked test; a violation from an edge no tracked test built | Building it panics naming `wiretest.Track`; the violation prints naming `wiretest.Track(t)` and exits the test binary with status 1 | `TestEdgeWithoutTrackPanics`; `TestUntrackedReportExits` (new; a child process) | build the edge silently; panic instead of exiting |

Rows now: 230 live (TB2 amended in place), by `scripts/count_record_rows.py`. Open: none.

### Amendment AC, 2026-12-05: P9's fourteen cases ruled; P8a joins P9; N1a retired

P9's re-ground (PLAN, "P9 re-ground and missing-cases review") put fourteen cases. The owner's rulings, as the
coordinator relayed them on 2026-12-05. Eleven take the recommended option, quoted here by its text in the PLAN entry.
The other three are quoted exactly, with their option text where one was given.

1. Case 1, phase order: **"Both in one phase"**. Option text: "A larger phase." P8a (the relay's enforcement) and P9
   (negotiation) are one phase. P8a's records-first review runs with this one, and its open cases go to the owner
   before code.
2. Case 2, the phone's offer: the recommended option, "Every v2 `auth` and `pair.claim` carries
   `wire: {"schema": "mcremote-wire", "rev": <n>, "features": []}`."
3. Case 3, the test-only feature: the recommended option, "A hand-written registry in `internal/wire`, where each
   feature has an id and the ids it requires."
4. Case 4, feature ids: the recommended option, "Hand-written on each side: Go's registry and Dart's offered list, each
   naming only what that side implements."
5. Case 5, `rev` and `schema_sha256`: the recommended option, "`wiregen.py` emits `SchemaRev` (the `$id`'s integer)
   and `SchemaSHA256` (the hex SHA-256 of the schema file, with line endings read as LF)".
6. Case 6, the empty answer: the recommended option, "`caps.wire` is present with `"features": []`, never `null`."
7. Case 7, N8's diagnostics: the recommended option, "Every build: one line on the phone's Recent errors screen".
8. Case 8, N10: the recommended option, "In P9, N10 tests renegotiation".
9. Case 9, N2: the recommended option, "In P9, N2 checks that the phone turns no feature on when `caps.wire` is absent,
   whatever it offered."
10. Case 10, N6: the recommended option, "An internal test in `package ws` (an `export_test.go` accessor for the
    connection's features) checks that the set is empty on v1."
11. Case 11, N1a's goldens, in the owner's own words: **"we do not need to design for backwards compatibility. always
    be forward-thinking and consider future-proof solutions."** None of the three options was taken.
12. Case 12, the phone's auth readers: **"Move the whole caps reader to generated types"**. Option text: "Wider
    change."
13. Case 13, N3's plant: the recommended option, "List N3's plant as caught by N3 and N11, by design (AD67), with both
    failure lines."
14. Case 14, hosts and skew: the recommended option, "As in P8".

#### The amended decisions

* **AD94. One phase (case 1).** P8a's rows (RL1 to RL6, under W16 to W19) and P9's are built as one phase, P9. Neither
  phase's rows change by the merge. The PLAN's phase table says so.
* *(2026-12-05, Amendment AD: retired, row W35, AD105.)* **~~AD95. The phone's offer (case 2; amends D8 for the phone).~~** Every v2 `auth` and `pair.claim` the phone sends
  carries `wire` with `schema` `mcremote-wire`, the phone's generated `rev`, and its offered features. In production
  the offered list is a constant, empty until a phase builds a feature the phone implements (P12 `keyframe`). The
  client takes the list as a constructor argument, so tests can offer the test-only ids.
* *(2026-12-05, Amendment AD: retired, row W35, AD105.)* **~~AD96. The feature registry (case 3; amends AD8's "test build tag").~~** A hand-written registry in `internal/wire`
  lists each feature with the ids it requires. An offer's answer is the offered ids the registry holds whose required
  ids are also in the answer. In a test binary (`inTestBinary`), and never otherwise, it also holds `test.base` and
  `test.dependent`, which requires `test.base`. AD8's "test build tag" reads "test binary". P14's registration of
  `delta.keyed` requiring `keyframe` adds that pair to N11's test.
* *(2026-12-05, Amendment AD: retired, row W35, AD105.)* **~~AD97. Feature ids (case 4).~~** Go's registry names what the daemon implements, and Dart's offered list what the
  phone implements. `docs/guides/protocol-v2.md` lists the ids. `x-mcr-feature` stays unused until a feature changes
  what a def means.
* **AD98. `rev` and `schema_sha256` (case 5).** `scripts/wiregen.py` emits `SchemaRev`, the integer that ends the
  schema's `$id`, and `SchemaSHA256`, the lowercase hex SHA-256 of the schema file's bytes with CRLF read as LF. Both
  go into `internal/wire/validate_gen.go` and `wire_gen.dart`. A Go test recomputes both from the file.
  *(2026-12-06, a pointer added at the request of
  `0246-MADR-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`, whose OPEN-3 the owner ruled
  that day, "Bump the schema rev at cut-over". The rule it asks of this record: a commit that cuts the phone wire over
  in one release, so that a phone and a daemon from either side of it must not talk, raises `SchemaRev` (the `$id`'s
  integer) in that same commit. The first such commit is 0246's P6. The hash alone still decides a refusal (AD117);
  the raised `rev` makes AD125's message name the side to update. 0246's state table holds it with a test that the
  cut-over commit raises `SchemaRev`. No decision of this record changes.)*
  *(2026-12-06, later, the owner's ruling "Every wire-breaking phase (Recommended)": the rule is wider than the cut-over. Any phase, of any record, that changes the phone wire in a way an older build cannot read raises `SchemaRev` in its own commit, so the refusal always names the right side; 0246's P6 is one such phase. The PLAN's dated line after its phase table defines "cannot read" and the per-phase check.)*
* *(2026-12-05, Amendment AD: retired, row W35, AD105.)* **~~AD99. The answer (case 6).~~** On a v2 connection whose `auth` or `pair.claim` carried a valid offer, `caps.wire` is
  `{"rev": SchemaRev, "schema_sha256": SchemaSHA256, "features": [...]}`. `features` is always a list, `[]` when
  nothing is common, never `null` or absent. No offer, or an invalid one (D8's list), gives no `caps.wire`.
* *(2026-12-05, Amendment AD: without the negotiated features, ND1 amended; N8 is retired.)* **AD100. Where `rev` and
  `schema_sha256` show (case 7; N8).** The phone's Recent errors screen shows one line in
  every build: the host's `rev` and the first 8 hex digits of its `schema_sha256`, the phone's own two, and the
  negotiated features, or "none". The daemon keeps the peer's offered `rev` on the connection and logs it at debug on
  auth. Neither changes what is negotiated.
* *(2026-12-05, Amendment AD: retired with N2, N2s, N6 and N10, row W35; N10t stays, AD106.)* **AD101. Three rows split
  or tested from inside (cases 8 to 10).** In P9, N10 tests renegotiation: each connection's
  features come from its own `auth`. The "tracking starts empty" half is row N10t, built in P14. N2 tests that no
  feature is on without `caps.wire`; its `session.state` half is row N2s, built in P12. N6 is read through an
  `export_test.go` accessor of the connection's feature set.
* **AD102. N1a retired (case 11).** N1a, "nothing changes for a client that offers nothing", is retired, not built.
  `TestNoWireOfferIsByteIdentical` is not written, and P11's and P24's "N1a's golden … gains" clauses fall with it.
  The decision driver "absent means today" (restated by Amendment C) no longer binds a new row. The rows and
  decisions whose only purpose is compatibility with older phones, daemons or stored data are not changed here. The
  PLAN's P9 deviation entry lists them, one line each, for the owner to rule on together. *(2026-12-05, Amendment AD: ruled, row W35.)*
* **AD103. The caps reader is generated (case 12; amends AD77 for `caps`).** `ServerCaps` is built from the generated
  `WireCaps` (`protocol.Caps`), with `caps.wire` read from its generated class. `ServerCaps` keeps its public fields,
  so its callers do not change. The values it gives an absent field today (`read_deadline_ms` 60000,
  `ping_interval_ms` 10000, `history_ring` 800, `max_frame_bytes` 1 MiB, false for the flags, and no caps below
  protocol 2) are kept. They are among the compatibility items the PLAN lists for the owner. *(2026-12-05, Amendment AD: the four numeric
  defaults are retired; an omitted field's meaning stays, AD112.)*
* *(2026-12-05, Amendment AD: N3's overlap is retired with N3; the hosts stand.)* **AD104. N3's overlap, and the hosts
  (cases 13 and 14).** N3's plant is caught by N3 and N11, by design (AD67).
  N4's and N8's cases offer every registered id, so N3's plant leaves them passing. The hosts are as in P8: Flutter
  runs on this Mac through `run-heavy` under `timeout -k 30 1800`, the Linux preflight runs through
  `run-on-host --need linux --race`, and the laptop runs `make ci-windows`. A phone built at P9 against a daemon built
  at P8 makes the daemon count the unknown `wire` key, under AD89's bound. That is accepted: no released daemon
  validates.

#### Amended and new rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W34 | The rulings above, quoted | AD94 to AD104 | the rows below | theirs |
| N2 | ~~*(amended, AD101)* A phone whose `auth_ok` or `pair_ok` has no `caps.wire`~~ *(2026-12-05, Amendment AD: retired, W35.)* | No feature on, whatever the phone offered | `wire_negotiation_test.dart` (new) | the phone enables its own offer |
| N2s | ~~P12: the same phone~~ *(2026-12-05, Amendment AD: retired, W35.)* | No `session.state` sent | named in P12's re-ground | send `session.state` without `keyframe` |
| N6 | ~~*(amended, AD101)* `wire` on a connection that negotiated v1~~ *(2026-12-05, Amendment AD: retired, W35.)* | Ignored: no `caps`, and the connection's feature set is empty | `TestWireOfferIgnoredOnV1` (an `export_test.go` accessor) | enable features on v1 |
| N10 | ~~*(amended, AD101)* A v2 resume `auth` on a new connection~~ *(2026-12-05, Amendment AD: retired, W35.)* | Its features come from its own offer: a different offer gets the new answer, no offer gets none | `TestResumeResetsKeyTracking` renamed `TestResumeRenegotiatesFeatures` | keep the device's previous features |
| N10t | P14: a resume within the window | Per-key tracking starts empty: each key's first frame is full | named in P14's re-ground | carry tracking across connections |
| N12 | ~~*(amended, AD96)* Outside a test binary~~ *(2026-12-05, Amendment AD: retired, W35.)* | Neither test-only id is registered | `TestTestFeatureAbsentInRelease` (`inTestBinary` set false) | register them always |
| NO1 | ~~AD95: the phone's v2 `auth` and `pair.claim`~~ *(2026-12-05, Amendment AD: retired, W35.)* | Each carries `wire` with `schema`, the generated `rev` and the offered list; the production list is empty | `wire_negotiation_test.dart` offer cases | leave `wire` off `pair.claim` |
| NR1 | AD98: `SchemaRev` and `SchemaSHA256` | Equal the `$id`'s integer and the LF-normalised file hash, in Go and Dart | `TestSchemaRevisionAndHash` (new, `internal/wire`); `wire_negotiation_test.dart` constant case | hash the file with CRLF kept |
| NE1 | ~~AD99: a valid offer with nothing in common~~ *(2026-12-05, Amendment AD: retired, W35.)* | `caps.wire` with `"features":[]` | `TestWireFeaturesIntersect` case | answer a nil slice (`null`) |
| ND1 | AD100: the Recent errors screen after a v2 connect | The line shows the host's and the phone's `rev` and hash prefix, and the features or "none" | `wire_negotiation_test.dart` widget case | leave the host's `rev` out |
| CR1 | AD103: `ServerCaps` from `WireCaps` | For each payload fixture and for a frame missing every optional field, every `ServerCaps` field equals today's reader's | `server_caps_test.dart` (new; today's reader kept in the test as the oracle) | drop `codex_surface` from the mapping |

Rows now: 237 live (230, plus the 8 new rows above, less N1a, struck in place; N2, N6, N10 and N12 amended in
place), by `scripts/count_record_rows.py`. Open: none among P9's rows. P8a's re-ground, in the PLAN's deviation
entry, puts its own cases to the owner before code.

### Amendment AD, 2026-12-05: compatibility retired; phone and daemon match versions

The P9 deviation entry (PLAN) listed, one line each, the rows and decisions whose only purpose is compatibility with
older phones, daemons or saved data (AD102). The owner's rulings, as the coordinator relayed them on 2026-12-05,
quoted exactly:

* In the owner's own words: **"we do not need to design for backwards compatibility. always be forward-thinking and
  consider future-proof solutions."**
* On every row that exists only for compatibility with older phones, daemons or saved data: **"Retire all of them,
  negotiation included; phone and daemon are expected to match versions (Recommended)"**. Option text: "Much simpler
  record; a mismatch fails clearly instead of degrading; P9 shrinks to almost nothing."

The list was verified against this record and the tree at `e50f0566` (PLAN, "Deviation entry, 2026-12-05:
compatibility retired"). Each retired item is struck or annotated in place, citing row W35. The check added items the
list did not name (the rest of the negotiation rows, AD111's two enums, `x-mcr-feature`), and kept three of its items
in part, because they also serve a current purpose (AD114).

**What the ruling replaces.** The Decision Outcome's "with run-time features negotiated on `auth`", and the decision
drivers "absent means today", "no backward-compatibility engineering beyond negotiation" and "no meaning changes until
a feature is negotiated", no longer hold. The considered option "Lockstep on the schema revision" names the cost the
ruling accepts: a daemon and an APK of different schemas do not work together. The rest of the chosen option stands:
one schema extracted from Go, the generated tables and validators, the keyed state, in-band keyframes and deltas.

#### The amended decisions

* **AD105. Versions match; a mismatch fails clearly.** The phone and the daemon are expected to run the same schema,
  and so is mcrelay, which ships from the same tree (AD113). There is no negotiation and no version-skew path. How a
  mismatch is detected and shown is not decided here: it is the PLAN's open case MM, with three options, and P9's code
  waits on it.
  * Retired: D8, AD8, AD33, AD95 to AD97, AD99, the version skew table and the rollout's "in any order".
  * Kept: `SchemaRev` and `SchemaSHA256` (AD98, NR1), which every option of case MM uses, and AD100's line without the
    features (ND1).
* **AD106. Features are always on.** `keyframe` and `delta.keyed` are no longer features.
  * From P12, `key` on every keyed event, `session.state` and history `state` go to every connection. From P14, a
    connection holding a key's previous `seq` gets a delta.
  * There is no feature registry and no `features` list in any frame. `x-mcr-feature` leaves the generator's vocabulary
    (CX6).
  * Amended: AD1 (`key` is sent to every connection), AD9 (two encodings, the full line and a delta), D10 (the phone
    sends `session.state` whenever it needs it), D11, K4a and X15. Retired: X10, N11 and N12.
  * N10t stays (P14: a resumed connection's tracking starts empty). A new connection holds nothing, whatever its
    version.
  * "Every connection" includes a protocol v1 connection. Whether the daemon keeps protocol v1 at all is follow-up F1
    (AD116), outside this record.
* **AD107. `session_config` is always the complete list, with no marker.**
  * AD18's marker exists to tell a new bridge's frames from an old bridge's (AD20, AD21). AD19's bridge sends only
    complete lists, so once versions match the marker carries nothing.
  * The bridge sends the complete list from the keyed state. An absent `config_options` means the empty list (AD18's
    second sentence stands). The phone replaces its list with every frame's.
  * `session_config`'s op is `replace`, with no `x-mcr-op-when` branch. `identified_plan`'s `plan_removed` branch stays
    (S8).
  * Kept: AD19's merge of the fake's single option into the keyed state (SC2; `ConfigOptionsPartial`, AD29) and AD28's
    nil rule (SC5a).
  * Retired: AD20's unmarked merge, AD21, and SC7 to SC10. Amended: SC1, SC4 to SC6, SC11, SC12 and S8.
  * W7's option text names "a new full-list marker". The marker goes under this later ruling, because its only job was
    telling frames of another version apart. The full-list replace that W7 chose stays.
* **AD108. `plan_path`.** PP10 is retired. AD23's rules stand.
* **AD109. Saved data.**
  * Retired: K7a's older-daemon reading, and its rebuild of `state` from `events` for a file without `state`; AD10's
    "an older daemon ignores `state`"; D12's "an older daemon ignores it"; X19 (rollback then upgrade); D7's per-event
    check of `history.json`, with V5 and AD91 (keep and warn); row D3 and S6i-b (v0.26 `file` plans); AD7's frozen
    format, AD79 and C1 (the phone cache's golden fixtures).
  * Kept: `history.json` holds `events`, `state` and `schema_rev` (W4's ruling; K7a amended). NS1 stays: it repairs a
    damaged cache's `nextSeq`, which is corruption, not age.
  * Open: what a daemon does with a `history.json` written under another schema, and what the phone does with a cache
    entry written under another schema. That is the PLAN's case SD, with three options. Its rows land in P10, which
    writes `state` and `schema_rev`.
* **AD110. No legacy request shape.** AD36's `x-mcr-legacy`, AD66's last bullet and AD77's "an `x-mcr-legacy`
  alternative is accepted on receipt" are retired. They are one mechanism, for one field.
  * `QuestionRespondPayload` accepts only `answers` keyed by question id. The pre-0109 ordered array is refused as an
    undecodable payload, `bad_payload` (`internal/ws/server.go:1809-1810`).
  * The phone sends only the keyed form (`apps/mobile/lib/data/ws/mcremote_client.dart:4238-4247`). CX1.
* **AD111. Two enums the list did not name close.** AD2 counts the event `type` discriminator and `plan_kind` among
  the enums "the daemon relays from an agent". Neither is.
  * Every event type is an `event.Type…` constant. `acpagent` maps an ACP plan to `items` or `markdown` and declines
    any other shape (`internal/provider/acpagent/plans.go:35-41`).
  * Their openness served only a newer daemon (row D4, an unknown type) and a v0.26 file (row D3, `plan_kind: file`).
  * Both become closed, `x-mcr-open: false` (`schema/mcremote-wire.schema.json:120` for the union, `:6052` for
    `plan_kind`). An unknown type or kind is a violation in both directions.
  * At the phone, `WireUnknown` and the facade's route of an unknown type to `SessionEvent.fromJson` go (AD75's second
    bullet). Such a frame is dropped before the reducer and counted (PC1) in debug and profile builds. This is a
    reading, not a ruling: today the reducer ignores such a frame, so what the user sees does not change. CX5.
    *(2026-12-08, Amendment AK, the owner's ruling "Count, still read (Recommended)": this holds for an unknown event
    type only. A `plan_kind` outside its list is counted and the event is still read; the reducer keeps it and draws
    no panel.)*
  * Retired: row D4. Amended: S7 and GV3. The agent-relayed enums stay open (AD114).
* **AD112. The caps reader has no compatibility defaults (amends AD103).**
  * The daemon always sends `read_deadline_ms`, `ping_interval_ms`, `history_ring` and `max_frame_bytes`: none has an
    omit tag (`internal/protocol/messages.go`, `Caps`), and `internal/ws/liveness.go:143-155` sets each one.
  * The generated reader gives them no default. A `caps` missing one is malformed, and `ServerCaps` is null, as it is
    today for a missing `protocol` (`apps/mobile/lib/data/protocol/models.dart:93`).
  * A field with `omitempty` keeps its wire meaning when absent (false, 0 or none). That is the field's encoding, not
    compatibility. The null below protocol 2 stays with v1 (F1). CR1 is amended.
* **AD113. The relay.**
  * RL4 keeps its test, with its reason restated: the frames the current phone and host send must validate, or the
    schema is wrong. Amendment K's "can break an old phone" stands, as the owner chose it.
  * Retired: `TunnelPayload.Secret`; the host's fallback to it when a `dial` has no `tunnel_token` (an older mcrelay);
    and the relay's opt-in acceptance of it (MADR 0017 D13, `allow_legacy_tunnel_secret`). A tunnel is claimed by its
    dial token only. A host given a `dial` with no token does not dial, and logs once naming the missing token. CX4.
  * mcrelay, the host and the phone come from one tree, and are expected to match versions too.
* **AD114. Mixed purpose: what goes and what stays.**
  * GF1 and GF4: the byte-identical check stays, as the guard that the generated Go structs reproduce the hand-written
    ones. "An old phone sees today's bytes" is no longer a reason for it.
  * The open enums (AD2's `x-mcr-open`, S7, AD66's string constants): the agent-relayed enums stay open, because an
    agent may send a value this build does not list. Only `type` and `plan_kind` close (AD111).
  * Amendment V (AD71, a field of the wrong type reads as null): stays. It absorbs a producer's bug as well as skew.
  * K7a and AD10: `state` and `schema_rev` in `history.json` stay. Only the older-daemon reading goes (AD109).
  * RL4 stays, restated (AD113). AD103's omitted-field meanings stay; its four defaults go (AD112).
  * Not compatibility, so untouched: AV1's observe-only behaviour (DN7's ruling leaves enforcement to a later record);
    FB1, and `SessionEvent.fromJson` as D1's and D2's oracle (RT1); NS1; N10t; N13a; X13a (an epoch change is a daemon
    restart, not a version).
* **AD115. The phases.**
  * P9 keeps NR1, ND1, CR1 and P8a's rows, and gains case MM's rows. Its negotiation goes.
  * A new phase, P9r, after P9 and before P10, removes the compatibility code that P1 to P8 built, and the Secret
    fallback (CX1 to CX6). 0254 and 0255 built none: 0254's option C, the only one with an older-daemon row (its C5),
    was not chosen, and 0255 is a version pin.
  * Rows vanish from P11 (SC7 to SC10), P12 (N2s), P14 (X10, N11's second case), P15 (X19) and P24 (PP10). Rows change
    in P10 (K7a, S8, case SD's rows), P11 (SC1, SC4 to SC6, SC11, SC12), P12 (K4a) and P14 (X15).
  * The PLAN's deviation entry has the list per phase, with each exit's changes.
* *(2026-12-05, Amendment AE: ruled. F1, F4 and F5 retire in a separate record after P9r, row FO1; F2 and F3 were
  examined, and their options are with the owner, AD122.)* **AD116. Found outside this record, not ruled.** These
  compatibility paths are older than 0251. None is retired
  here, because the ruling's question named 0251's rows. Each is listed for the owner:
  * F1, protocol v1: the phone offers `[1, 2]` (`apps/mobile/lib/data/protocol/models.dart:11`), `ServerCaps` is null
    below v2 (`:93`), and `TestV1AuthOKIsByteIdentical` (`internal/ws/negotiation_test.go:65`) pins v1;
  * F2, the Codex surface negotiation (`AuthPayload.CodexSurfaceVersion`; `internal/ws/liveness.go:174`);
  * F3, the empty-owner fan-out to every device (`internal/ws/server.go:342`, `:375`; `internal/session/store.go:45`);
  * F4, `session.history`'s bare `SessionIDPayload` fallback (`internal/ws/server.go:1932-1934`);
  * F5, the phone's migration of `tx_cache_v1_` entries (`apps/mobile/lib/data/chat/transcript_cache.dart:147`,
    `:237-260`).

#### Rows

Struck above: D3, D4, N2, N2s, N3, N4, N5, N6, N7, N8, N10, N11, N12, NO1, NE1, X10, SC7, SC8, SC9, SC10, PP10, X19, S6i-b, V5, C1 (25).

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W35 | The two rulings above, quoted | AD105 to AD116; the rows struck above | the rows below | theirs |
| K7a | *(amended, AD109)* `history.json` saved | `events`, `state` and `schema_rev`; a file written under another schema follows the PLAN's case SD | `TestHistoryFileCarriesKeyedState` (new) | omit `state` on save |
| K4a | *(amended, AD106)* `session.history_result`, on every connection | `state` (`as_of_seq`, per-key `seq`) taken when the page is taken | `TestHistoryPageCarriesState` (new) | omit per-key `seq` |
| X15 | *(amended, AD106)* One event; recipients holding different `seq`s for its key | The full line encoded once and shared; a delta only to a connection holding the key's previous `seq`; no third encoding | `TestBroadcastFullSharedDeltaPerBase` (new) | send the delta to every connection |
| ND1 | *(amended, AD105)* The Recent errors screen after a connect | One line in every build: the host's and the phone's `rev` and the first 8 hex digits of each `schema_sha256` | `wire_version_test.dart` (new) widget case | leave the host's `rev` out |
| CR1 | *(amended, AD112)* `ServerCaps` from `WireCaps` | For each payload fixture, every field equals today's reader's; a `caps` missing `read_deadline_ms`, `ping_interval_ms`, `history_ring` or `max_frame_bytes` gives null; an absent `omitempty` field gives false, 0 or none | `server_caps_test.dart` (new; today's reader kept in the test as the oracle for the fixtures) | default `read_deadline_ms` to 60000 again |
| RL4 | *(amended, AD113)* P9: the frames the current phone (`join`) and host (`register`, `tunnel`) send, at an enforcing relay | Accepted: each validates; a failure means the schema or the sender is wrong | `TestRelayAcceptsTodaysJoinPlaneFrames` (new; goldens of the three frames) | the schema requires a key today's `join` frame lacks |
| GV3 | *(amended, AD111)* P9r: direction (D7) | Send: an agent-relayed enum's unlisted value fails; Receive: it passes. An unknown event type, and a `plan_kind` outside its list, fail in both directions | `TestValidatorDirections` (amended) | accept an unknown type on receipt again |
| S7 | *(amended, AD111)* P9r: `x-mcr-open` | Exactly the agent-relayed enums are open: plan entry `status` and `priority`, tool `kind` and `status`, `notice_severity` and config option `kind`. The event union and `plan_kind` are closed, with the daemon-defined enums | `TestOpenEnumsAreAgentRelayed` (amended) | mark the event union open |
| S1s | *(amended, AD110)* P9r: each AD36 shape | As AD36 says, less `x-mcr-legacy`; `customJSON` names no `legacy` type | `TestWireSchemaMatchesGoTypes` (AD36 cases) | change `RetryAt`'s tag from `omitzero` to `omitempty` in `event.go` |
| SC1 | *(amended, AD107)* A `session_config` the bridge emits | The complete list from the keyed state, with no marker | `TestSessionConfigAlwaysFull` (new) | emit the provider's list unmerged |
| SC4 | *(amended, AD107)* An option absent from a complete list | Removed in the keyed state and on the phone | `TestFullListRemovesOption` (new); `session_config_replace_test.dart` (new) | keep absent options |
| SC5 | *(amended, AD107)* A complete list with no options | No `config_options` key; the phone's list empties | `TestEmptyFullListClears` (new); `session_config_replace_test.dart` case | keep the early return at `session.go:2541` |
| SC6 | *(amended, AD107)* Any `session_config` frame at the phone | The list replaced whole | `session_config_replace_test.dart` | upsert by `id` |
| SC11 | *(amended, AD109)* The phone cache | Out of scope: the cache stores no config options (`transcript_cache.dart:326-340`), so P11 cannot change it | none | none |
| SC12 | *(amended, AD107)* The guide's merge sentence (`protocol-v1.md:2032-2033`) | Replaced: every frame is the complete list and replaces | `TestEventTypesAreDocumented` (existing); docs row | none |
| S8 | *(amended, AD107)* `x-mcr-op-when` | `identified_plan` with `plan_removed` folds as `remove`; `session_config` has no `x-mcr-op-when` and folds as `replace` | `TestOpWhenFolds` (new; corpus cases in Go and Dart) | the generator ignores `x-mcr-op-when` |
| CX1 | P9r: a `question.respond` whose `answers` is the pre-0109 ordered array; a schema node carrying `x-mcr-legacy` | The daemon answers `bad_payload`; the schema, the generator, both validators and the Dart reader hold no alternative shape; the generator refuses `x-mcr-legacy` by path | `TestQuestionRespondPayloadRefusesOrderedArray` (renamed from `TestQuestionRespondPayloadKeyedAndLegacyCompatibility`); `wiregen_test.py` refusal case | put back the ordered-array branch of `QuestionRespondPayload.UnmarshalJSON` |
| CX2 | P9r: `Store.LoadHistory` of a `history.json` holding an event that fails the schema | Loaded with no schema check and no warning; `keepInvalidHistory` and `historyWarned` are gone; a file written under another schema follows the PLAN's case SD | `TestLoadHistoryRunsNoSchemaCheck` (new; replaces `TestLoadHistoryKeepsInvalidEventAndWarns`) | log a warning for a failing event |
| CX3 | P9r: the phone cache's golden fixtures | Removed, with C1's cases and `WIRE_UPDATE_FIXTURES`; NS1's unit cases stay and use no fixture | NS1's cases, in `transcript_cache_fixture_test.dart` renamed `transcript_cache_seq_test.dart`; `git grep -n transcript_cache/ -- apps/mobile AGENTS.md` exits 1 | none: a deletion |
| CX4 | P9r: a `tunnel` frame carrying `secret`; a `dial` with no `tunnel_token`, at the host | `TunnelPayload` has no `Secret`; the relay claims a tunnel by its dial token only, and refuses the frame with `secret` as `bad_payload` (an unknown property, RL2); `allow_legacy_tunnel_secret` is gone from the config, flags, environment, defaults and docs; the host does not dial the tunnel and logs once, naming the missing token | `TestTunnelClaimNeedsDialToken` (new, `internal/relay`); `TestHostRefusesDialWithoutToken` (new, `internal/relayhost`) | relay: accept the registration secret again; and, separately, host: send the secret when the token is empty |
| CX5 | P9r: an event of a type the build does not know, or a `plan_kind` outside `items` and `markdown`, at the phone | A Receive violation, counted (PC1) in debug and profile builds; an event of an unknown type is dropped before the reducer, and a `plan_kind` outside its list is counted and still read *(2026-12-08, Amendment AK)*; `WireUnknown` and the facade's route of an unknown type to `SessionEvent.fromJson` are gone. An agent-relayed enum's unlisted value is still kept as received | `wire_gen_parity_test.dart` CX5 cases (replacing D4's cases and D3's `plan_kind` half; D3's entry `status` half stays); `wire_frames_test.dart` unknown-type case; `identified_plans_test.dart`'s "a plan kind the phone does not know draws no panel", kept *(Amendment AK)* | route an unknown type to `SessionEvent.fromJson` again |
| CX6 | P9r: a schema node carrying `x-mcr-feature` | The generator refuses it by path, as any unknown keyword (G2) | `wiregen_test.py` refusal case | keep `x-mcr-feature` in the vocabulary |

Rows now: 219 live (237, less the 25 struck above, plus W35 and CX1 to CX6; K7a, K4a, X15, ND1, CR1, RL4, GV3, S7,
S1s, SC1, SC4, SC5, SC6, SC11, SC12 and S8 amended in place), by `scripts/count_record_rows.py`. Open: none in the
rows. The PLAN's cases MM and SD, and P8a's five cases, go to the owner before P9's code.

### Amendment AE, 2026-12-05: cases MM and SD, P8a's five cases, the readings and the older paths ruled

The owner's rulings on the PLAN's Amendment AD entry, as the coordinator relayed them on 2026-12-05, quoted exactly.
Where the coordinator relayed a label only, the option text is that option's text in the PLAN entry.

* Case MM: **"Phone sends the schema hash; daemon refuses any difference with a clear 'version mismatch' naming both
  versions (Recommended)"** (the PLAN's option 1).
* Case SD: **"Rename the file aside and start empty; drop and refetch the phone cache (Recommended)"** (option 1).
* P8a case 1: **"As above, and count refusals with a rate-limited warning"**. Option text: "More visibility." The count
  takes AV2's shape and cap rule.
* P8a cases 2 to 5: the recommended option of each.
* The four readings of the Amendment AD entry: accepted as written.
* F1, protocol v1: **"Retire v1: the phone offers v2 only; drop the v1 test and paths (Recommended)"**.
* F4, the bare history payload: **"Retire it; only the current request shape is accepted (Recommended)"**.
* F5, the `tx_cache_v1_` migration: **"Retire it; old entries are dropped with the rest of the stale cache
  (Recommended)"**.
* Where F1, F4 and F5 go: **"A separate record after 0251's retire phase (Recommended)"**.
* F2, the Codex surface negotiation: **"Look closer first"**. Option text: "Have the builder check whether it guards
  anything current."
* F3, the empty-owner fan-out: **"Look closer first: confirm it's only old data before removing (Recommended)"**.

#### The amended decisions

* **AD117. The version check (case MM).**
  * Every v2 `auth` and `pair.claim` the phone sends carries `wire: {"rev": SchemaRev, "schema_sha256": SchemaSHA256}`
    (AD98), a typed def on `AuthPayload` and `PairClaimPayload`.
  * The daemon compares the hash. A different hash, an absent `wire`, or one that does not decode is refused with
    `error` code `version_mismatch`, registered in `protocol.ErrorCodes()` and documented. Its message names both
    sides: `version mismatch: phone schema rev <n> (<8 hex>), host rev <m> (<8 hex>)`. An absent side reads `none`.
    *(2026-12-06, Amendment AG: the message gains a clause naming the side to update, AD125.)*
  * It is answered as `bad_version` is today (`internal/ws/server.go:1191-1195`): before the token is checked, and
    not a failed-auth strike. On `pair.claim` it comes before the pairing code is spent, so the code still works after
    the update. ~~This placement is a reading, recorded here; the owner may overrule it.~~ *(2026-12-05, Amendment
    AF: confirmed by the owner, row W37.)*
  * On a match, `auth_ok` and `pair_ok` carry `caps.wire: {"rev", "schema_sha256"}`, which ND1's line shows.
  * The phone treats `version_mismatch` as permanent. Auto-reconnect stops, and the connection shows "Phone and host
    run different versions" with both revisions and the side to update: the lower `rev`, or both when the `rev`s are
    equal. *(2026-12-06, Amendment AG: the daemon's message names the side; the phone shows it, AD125.)* An APK built before P9 sends no `wire`, so it is refused, and shows the message as its generic error.
* **AD118. Saved data of another schema (case SD).**
  * `history.json` carries `schema_rev` and `schema_sha256` beside `events` and `state` (K7a amended).
  * On load, a file whose `schema_sha256` differs from the daemon's, or is missing (every file written before P10),
    is renamed in the session's directory to `history.<rev>-<hash8>.json.bak`, or `history.unstamped.json.bak` when it
    has no stamp, and is never read again. One warning names both stamps. The session starts with an empty transcript
    and keyed state.
  * `seq` continues past the session record's `last_seq` (`internal/session/store.go:67-69`, read at
    `internal/session/manager.go:1353`), as it does after `/clear` (CL1), so the phone accepts the next frames.
  * Each phone cache entry carries the phone's `SchemaSHA256`. An entry with another stamp or none is dropped, and the
    transcript is refilled from `session.history`.
* **AD119. mcrelay validates and counts (P8a case 1).** mcrelay calls `internal/wire`'s pure `Decode` and `Validate`
  on the `relay.*` defs and refuses as AD47 says. It never reports to the daemon's tracker or count, so relay tests
  need neither `wiretest.Track` nor `ExpectViolations`. It counts each refusal in its own bounded count, with AV2's
  shape and cap rule:
  * an unknown property counts under its parent's path, and an unmapped type under `(unmapped)`;
  * mcrelay holds at most 256 keys, and a violation whose key is new after that counts under `(overflow)`;
  * a frame logs at most one warning, for its first violation whose key has not logged in the last minute, naming the
    type, the path and the rule and how many violations the frame held; the type is cut at 64 bytes and the path at
    256;
  * no value is ever logged.
* **AD120. P8a cases 2 to 5.**
  * Case 2: the relay's and `relayhost`'s tests validate every join-plane frame they send, as V2a does for events. A
    test that sends an invalid frame on purpose opts out. The phone checks nothing on the join plane.
  * Case 3: the three frames the current phone and host send are RL4's goldens, under `internal/relay/testdata/`, with
    placeholders for `register`'s `secret` and `tunnel`'s `token`. The `relay.*` payloads join
    `testdata/wire-payloads/` (the filler, PL1 to PL3, and D5's Dart round trip). The wire corpus stays session events.
  * Case 4: RL6's one retry counts per dial episode. It is reset by `join_ok` and by a connect the user starts, and
    held in `mcremote_client` beside `_handshakeFailures`.
  * Case 5: the refusal's message is `invalid <type> payload: <path>: <rule>`, for the first violation only, never
    with a value. The close reason stays `bad_payload`.
* **AD121. The readings are ruled.** CX5 drops a frame of an unknown type before the reducer. AD106's "every
  connection" includes protocol v1 until F1's record retires v1. AD107's marker is retired. AD112's null `caps` for a
  missing always-sent field stands.
* *(2026-12-05, Amendment AF: F2 and F3 ruled; F2's opt-in and F3's pre-ownership set-aside join F1's separate record,
  and the directed-release leak is its own record, 0256, built before P9, AD123.)* **AD122. The older paths (amends
  AD116).**
  * F1, F4 and F5 are ruled for retirement, in a separate record after P9r. They are not part of 0251 (row FO1).
  * F2 was examined. Only its phone-side opt-in is compatibility. The phone always offers `codex_surface_version` 1
    (`apps/mobile/lib/data/ws/mcremote_client.dart:2053`, `:2279`), so the daemon's gates on it never refuse the
    current phone: `internal/ws/server.go:1208-1209` and `:1393-1394` (set), `internal/ws/liveness.go:174` (the caps
    block), `internal/ws/codex_handlers.go:116-124` (the seven operations of `:43-85`, refused with `permission_denied`) and
    `internal/ws/codex_execution.go:371` (terminal output). Neither do the phone's fallbacks for a null
    `codex_surface`: `apps/mobile/lib/data/protocol/models.dart:137` (an unknown version), `chat_screen.dart:2641-2644`
    and `provider_detail_screen.dart:210-220`. The `codex_surface` block's content is current: `operations` and
    `experimental` come from the running Codex engine's own negotiation (`internal/ws/liveness.go:175-185`, MADR 0163
    D16), and tell the phone what that engine supports. The opt-in dates from `2ca5f5a9` (2026-08-25).
  * F3 was examined, and it is not only old data. An open release (MADR 0078 D2) is a current state:
    `Manager.Release` with no target persists the session with an empty owner (`internal/session/manager.go:2160-2196`),
    and any device may claim it (`visibleTo`, `:2044-2052`). `BroadcastEvent` sends an unowned session's events to
    every authed device (`internal/ws/server.go:342`, `:375`), and so does the Codex terminal output
    (`internal/ws/codex_execution.go:369-374`). That serves the open release.
  * F3 also has a finding that is not compatibility. During a directed release (`PendingHandoffTo` set), `visibleTo`
    shows the session to the target only, but both fan-outs send its events to every device.
  * The old-data half of F3 is a record written before ownership (`55c5a7ec`, 2026-07-20). It has no owner and no
    `handoff_nonce`, while every release persists a nonce (`internal/session/store.go:53`; `manager.go:2186`), so the
    two can be told apart. No session created today gets an empty owner: `Create` takes the requesting device's id
    (`internal/ws/server.go:1608`; `internal/session/commands.go:1525`), and an authed connection always has one
    (`server.go:1510`, or `dev` with no token, `:639`).
  * F2's and F3's options are in the PLAN, for the owner.

#### Rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W36 | The rulings above, quoted | AD117 to AD122 | the rows below | theirs |
| VM1 | P9: the phone's v2 `auth` and `pair.claim` | Each carries `wire` with the generated `rev` and `schema_sha256` | `wire_version_test.dart` offer cases | leave `wire` off `pair.claim` |
| VM2 | P9: an `auth` or `pair.claim` whose `schema_sha256` differs, or whose `wire` is absent or does not decode | `error` `version_mismatch` naming both sides (`none` for an absent one); before the token check; no failed-auth strike; on `pair.claim` the pairing code is not spent | `TestVersionMismatchRefused` (new, `internal/ws`; one case each: different, absent, undecodable, `pair.claim` keeps its code; *(2026-12-06, Amendment AG: plus VM4's three side cases, AD125)*) | accept an absent `wire` |
| VM3 | P9: a matching `schema_sha256` | `auth_ok` and `pair_ok` carry `caps.wire` with the daemon's `rev` and `schema_sha256` | `TestVersionMatchCaps` (new) | leave `caps.wire` off `pair_ok` |
| VM4 | *(amended, AD125)* P9: the phone receives `version_mismatch` | Permanent: auto-reconnect stops; state `error`; the phone shows "Phone and host run different versions", then the daemon's message *(2026-12-06, Amendment AG: the message names both revisions and the side; the side cases moved to `TestVersionMismatchRefused`)* | `wire_version_test.dart` refusal cases (permanent, and the message is shown) | treat `version_mismatch` as transient |
| VM5 | P9: the code `version_mismatch` | Registered in `protocol.ErrorCodes()` and documented | `TestErrorCodesAreDocumented` (existing) | leave it out of the guide |
| SD1 | P10: a `history.json` whose `schema_sha256` differs or is missing, loaded | Renamed to `history.<rev>-<hash8>.json.bak` (`history.unstamped.json.bak` without a stamp) and never read again; one warning naming both stamps; empty transcript and keyed state; `seq` continues past the record's `last_seq` | `TestHistoryOfAnotherSchemaSetAside` (new, `internal/session`) | load the file anyway |
| SD2 | P10: a phone cache entry whose stamp differs or is missing | Dropped; the transcript refilled from `session.history` | `transcript_cache_stamp_test.dart` (new) | keep the entry |
| K7a | *(amended, AD118)* `history.json` saved | `events`, `state`, `schema_rev` and `schema_sha256` | `TestHistoryFileCarriesKeyedState` (new) | omit `schema_sha256` on save |
| RL2 | *(amended, AD120)* P9: a join-plane frame that fails its generated validator | Refused: an `error` envelope `bad_payload` with `invalid <type> payload: <path>: <rule>` for the first violation, never a value; close 1008 `bad_payload`; the frame never reaches the hub | `TestRelayRefusesInvalidJoinPlaneFrames` (new, one case per failure kind; a `register` case asserts the secret is absent from the message) | skip the validator and dispatch the frame; and, separately, put the value in the message |
| RL6 | *(amended, AD120)* P9: a `bad_payload` answer to the phone's `join` | One retry per dial episode, reset by `join_ok` and by a connect the user starts; a second `bad_payload` in the episode is permanent | `relay_join_refusal_test.dart` (refused twice; refused once then accepted; refused, user reconnect, refused once) | reset the count on every dial |
| RL7 | P9: refusals at mcrelay | Counted with AV2's shape and cap rule (AD119): at most 256 keys, then `(overflow)`; one warning per frame, at most once a minute per key; type cut at 64 bytes, path at 256; no value logged | `TestRelayRefusalCountIsBounded` (new, `internal/relay`) | drop the cap; and, separately, log every violation of a frame |
| RL8 | P9: every join-plane frame the relay or the host sends in a test | Validates on send; a test sending an invalid frame on purpose opts out | the relay's and `relayhost`'s test hook (new) | the relay sends `join_ok` with an unknown key |
| RL9 | P9: the `relay.*` payloads | Fixtures in `testdata/wire-payloads/`, filled and zero (PL1 to PL3), round-tripped by Dart (D5) | `TestPayloadFixtures`; `wire_payloads_test.dart` | hand-edit one relay fixture |
| FO1 | F1, F4 and F5 | Out of scope: ruled for retirement in a separate record after P9r | none | none |

Rows now: 231 live (219, plus W36, VM1 to VM5, SD1, SD2, RL7, RL8, RL9 and FO1; K7a, RL2 and RL6 amended in place), by
`scripts/count_record_rows.py`. Open: none in the rows. F2's and F3's options are with the owner and change no 0251
phase.

### Amendment AF, 2026-12-05: F2 and F3 ruled; the directed-release leak gets its own record

The owner's rulings, as the coordinator relayed them on 2026-12-05, quoted exactly with their option text:

* F2: **"Retire the opt-in only, in the separate F1 record; keep the engine-derived content (Recommended)"**. Option
  text: "~9 call sites and tests."
* F3: **"In the separate record: keep open-release fan-out, send a directed release's events only to its target, set
  aside pre-ownership records (Recommended)"**. Option text: "Fixes the leak; sessions older than 2026-07-20 leave
  every list."
* When the leak is fixed: **"Now, as its own small record ahead of 0251's remaining phases (Recommended)"**. Option
  text: "Don't wait for the retirement record."
* The MM placement reading (AD117): **"Accept (Recommended)"**. Option text: "A mismatched phone isn't penalised or
  made to waste a pairing code."

#### The amended decisions

* **AD123. The separate records.**
  * The retirement record after P9r (row FO1) takes F1, F4 and F5, and now also F2's opt-in and F3's pre-ownership
    set-aside. For F2, the daemon always sends `codex_surface` on v2 with the engine's operations, the phone stops
    sending `codex_surface_version`, and the gates on it go. For F3, a record with no owner and no `handoff_nonce` is
    set aside on load, with a warning. The open-release fan-out stays. None of this is 0251's.
  * The directed-release leak is carved out of that record into its own,
    [0256-MADR-send-a-directed-release-only-to-its-target.md](0256-MADR-send-a-directed-release-only-to-its-target.md),
    built before 0251's P9. Its decided outcome: a directed release's events go to its target only, and an open
    release still goes to every device. Drafting it found that `authorize` also ignores the release's target, so a
    non-target can read a directed release and take it by first touch. 0256 closes that too, from 0078 D2 and D3.
* **AD124. AD117's placement is the owner's.** `version_mismatch` is answered as `bad_version` is: before the token
  check, with no failed-auth strike, and on `pair.claim` before the pairing code is spent.

#### Rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W37 | The four rulings above, quoted | AD123, AD124 | FO1, VM2 | theirs |
| FO1 | *(amended, AD123)* F1, F4 and F5; F2's opt-in; F3's pre-ownership set-aside | Out of scope: ruled for retirement in a separate record after P9r. The directed-release leak is 0256's, built before P9 | none | none |

Rows now: 232 live (231 plus W37; FO1 amended in place), by `scripts/count_record_rows.py`. Open: none.

### Amendment AG, 2026-12-06: the daemon names the side; smoke-protocol sends `wire`

The P9 re-ground at `f947dd39` (the PLAN's entry of that date) stopped on two open cases. The owner's rulings, 2026-12-06,
quoted exactly:

* Case P9-1 (how the phone learns the host's `rev` on a refusal, VM4): **"Daemon names the side (Recommended)"**.
  Option text: the daemon's `version_mismatch` message becomes `version mismatch: phone schema rev <n> (<8 hex>), host
  rev <m> (<8 hex>); update <the phone|the host|both>`; the phone shows "Phone and host run different versions", then
  the daemon's message; `TestVersionMismatchRefused` gains VM4's three side cases (lower phone `rev`, lower host `rev`,
  equal `rev`s); VM4's Dart cases check permanence and that the message is shown.
* Case P9-2 (`scripts/smoke-protocol/main.go:135` sends `auth` without `wire`): **"Send wire, with row VM6
  (Recommended)"**. Option text: smoke-protocol sends `wire` from `internal/wire`'s `SchemaRev` and `SchemaSHA256`; new
  row VM6: the frame its `auth` builder returns carries `wire`, tested by a new `scripts/smoke-protocol` unit test;
  plant: drop `wire`; `make live-supervisors` proves it at acceptance.

#### The amended decisions

* **AD125. The refusal names the side (case P9-1).** AD117's message gains a clause:
  `version mismatch: phone schema rev <n> (<8 hex>), host rev <m> (<8 hex>); update <the phone|the host|both>`. The
  daemon holds both `rev`s, so it names the side: the phone when its `rev` is lower, the host when the host's is lower,
  both when they are equal. An absent `wire` reads `none` for the phone and names the phone. The phone shows "Phone and
  host run different versions", then the daemon's message, and keeps the refusal permanent. VM4's side outcomes move to
  `TestVersionMismatchRefused`; VM4's Dart cases check permanence and that the message is shown. No wire type changes:
  `ErrorPayload` keeps `message` and `code`.
* **AD126. `smoke-protocol` is a client (case P9-2).** `scripts/smoke-protocol/main.go` sends `auth` with `wire` from
  `internal/wire`'s `SchemaRev` and `SchemaSHA256`, so VM2 does not refuse it. `make live-supervisors` builds and runs it,
  and proves the change at acceptance. Row VM6 pins the builder.

#### Rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W38 | The two rulings above, quoted | AD125, AD126 | VM2, VM4, VM6 | theirs |
| VM2 | *(amended, AD125)* the refusal's message | Adds `; update <the phone\|the host\|both>`: the side with the lower `rev`, both when equal | `TestVersionMismatchRefused` side cases (lower phone `rev`, lower host `rev`, equal `rev`s) | name the wrong side |
| VM4 | *(amended, AD125)* the phone receives `version_mismatch` | Permanent; shows "Phone and host run different versions", then the daemon's message | `wire_version_test.dart` refusal cases (permanent, message shown) | treat `version_mismatch` as transient |
| VM6 | P9: the frame `scripts/smoke-protocol`'s `auth` builder returns | Carries `wire` with `SchemaRev` and `SchemaSHA256` from `internal/wire` | a new unit test in `scripts/smoke-protocol` (`main_test.go`) | drop `wire` from the builder |

Rows now: 234 live (232, plus W38 and VM6; VM2 and VM4 amended in place), by `scripts/count_record_rows.py`. Open: none.

### Amendment AH, 2026-12-06: the missing-case review of Amendment AG

A missing-case review of Amendment AG found two missing cases and three ambiguous rows. The owner's rulings,
2026-12-06, quoted exactly:

* Undecodable `wire` (a wrong JSON type): **"version_mismatch on both (Recommended)"**. Both `handleAuth` and
  `handlePairClaim` decode `wire` on its own, before the version check. An undecodable `wire` counts as `none`: refused
  `version_mismatch`, naming the phone. A payload that is not an object at all stays `bad_payload`. Evidence:
  `handlePairClaim` returns `pair_error` `bad_payload` on any decode error (`internal/ws/server.go:1375-1378`); `auth`
  discards its decode error (`:1262`).
* A `wire` that decodes but is invalid (`schema_sha256` not 64 lowercase hex, or `rev` absent or below 1, such as
  `{"rev":99,"schema_sha256":""}` or `{"rev":3}`): **"Invalid counts as none (Recommended)"**. It is treated as `none`:
  `version_mismatch` naming the phone; no unchecked client bytes go into the message or the log.
* VM4's two permanent sets: **"Both sets, in handshakeErrorFrom (Recommended)"**. `version_mismatch` joins both
  permanent sets in `mc_exception.dart` (auth `:109-115`, pair `:117-124`); the heading "Phone and host run different
  versions" and the daemon's message are built in `handshakeErrorFrom` (`:151-182`).
* The `wire` tag: **"Required everywhere (Recommended)"**. No `omitempty` on `wire` in `AuthPayload`,
  `PairClaimPayload` and `Caps`.

#### The amended decisions

* **AD127. An undecodable `wire` is `none` (VM7).** Each handler decodes `wire` by itself, before the version check, so
  a wrong type inside `wire` cannot fail the whole payload. `auth` no longer relies on its ignored decode error for
  this, and `pair.claim` no longer reaches its `bad_payload` return for it. The answer is `version_mismatch` naming the
  phone (AD125). A payload that is not a JSON object stays `bad_payload` on `pair.claim`, as today.
* **AD128. An invalid `wire` is `none` (VM8).** One validity check: `wire.schema_sha256` is exactly 64 lowercase hex
  digits and `wire.rev` is present and at least 1. A `wire` that decodes but fails it is `none`. For an invalid or
  undecodable `wire`, the message and the log carry only the daemon's own values and `none`, never the client's bytes.
  *(2026-12-06, pass 3: scoped.)* A valid but different `wire` keeps AD117 and AD125's message, with the phone's `rev`
  and hash prefix.
* **AD129. VM2 holds whatever versions are offered (VM9).** Reading 1 of the PLAN's re-ground entry: VM2 has no
  protocol qualifier, so an `auth` offering `protocols: [1]` with no `wire` is refused too.
* **AD130. The phone's refusal is built in `handshakeErrorFrom` (VM4).** `version_mismatch` joins both permanent sets,
  so an `error` refusal (auth) and a `pair_error` refusal (pair) are each permanent. The heading and the daemon's
  message are built there, and `lastErrorCode` is `version_mismatch`.
* **AD131. `wire` is always sent (VM10).** `AuthPayload`, `PairClaimPayload` and `Caps` carry `wire` with no
  `omitempty`. CR1's always-sent list gains `wire`, with a case. The inbound report (`server.go:848-851`) then counts
  each `auth` that lacks `wire`.
* **AD132. VM6's builder is extracted.** `scripts/smoke-protocol` has no separate `auth` builder: the payload is inline
  (`main.go:135`) and the frame is built in `requestWithEvents` (`:387-403`). A small extraction of the builder is part
  of P9.

#### Rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W39 | The four rulings above, quoted | AD127 to AD132 | VM2, VM4, VM6, VM7 to VM10, CR1 | theirs |
| VM7 | P9: an `auth` or `pair.claim` whose `wire` is not decodable (wrong JSON type); and a `pair.claim` payload that is not an object | `version_mismatch` naming the phone, on `error` for `auth` and `pair_error` for `pair.claim`, the pairing code unspent; a non-object `pair.claim` stays `bad_payload` | `TestVersionMismatchRefused` (VM2's undecodable case on `auth`; a new `pair.claim` undecodable case; a non-object `pair.claim` case) | `pair.claim` answers `bad_payload` for an undecodable `wire` |
| VM8 | P9: a `wire` that decodes but is invalid: `schema_sha256` empty, short, upper-case or non-hex, or `rev` absent or below 1 | Treated as `none`: `version_mismatch` naming the phone; no client byte in the message or the log | `TestVersionMismatchRefused` (cases `{"rev":99,"schema_sha256":""}` and `{"rev":3}` assert the message reads `none` and names the phone; a case with a 64-character non-hex or upper-case `schema_sha256` asserts neither the refusal message nor the daemon's log line contains any of the client's bytes; one validity check) | accept an empty `schema_sha256`; check the length only |
| VM9 | P9, reading 1: an `auth` with `protocols: [1]` and no `wire` | Refused `version_mismatch`; VM2 holds whatever versions are offered | `TestVersionMismatchRefused` case `protocols:[1]` | check only when v2 is negotiated |
| VM10 | *(amended CR1, AD131)* P9: `AuthPayload`, `PairClaimPayload` and `Caps` | `wire` has no `omitempty`; always sent; the inbound report counts each `auth` lacking `wire` | `server_caps_test.dart` (CR1's always-sent case with `wire`); `TestAuthWithoutWireIsCounted` (new, `internal/ws`); `TestWireSchemaMatchesGoTypes` (`internal/wire/schema_test.go:458`) catches the plant, since the tag becomes `x-mcr-omit` (`:366-369`). `wire` is a value struct, not a pointer (the extractor refuses a nil-able field without `omitempty`, `:374`), so an absent and a zero `wire` both read `rev` 0, which is `none` under VM8 | put `omitempty` back on `Caps.wire` |
| CR1 | *(amended, AD131)* `ServerCaps` from `WireCaps` | As before, and `wire` joins the always-sent list: a `caps` missing it gives null | `server_caps_test.dart` (the always-sent case includes `wire`) | default `wire` to a made-up rev |
| VM4 | *(amended, AD130)* the phone receives `version_mismatch` | Permanent in both sets; heading and the daemon's message built in `handshakeErrorFrom`; `lastErrorCode` `version_mismatch` | `wire_version_test.dart` (an `error` refusal and a `pair_error` refusal, each checking permanence, `lastErrorCode` and `lastError`) | leave `version_mismatch` out of the pair set |
| VM6 | *(amended, AD132)* the frame `scripts/smoke-protocol`'s `auth` builder returns | Unchanged; the builder is extracted from `main.go:135` and `requestWithEvents` (`:387-403`) so it can be tested | `scripts/smoke-protocol/main_test.go` | drop `wire` from the builder |

Rows now: 239 live (234, plus W39 and VM7 to VM10; VM4, VM6 and CR1 amended in place), by
`scripts/count_record_rows.py`. Open: none.

### Amendment AI, 2026-12-06: P9's code-review findings ruled

Two code reviews of the P9 build approved it with no Critical finding. Their findings put four cases to the owner,
2026-12-06, quoted exactly:

* The version refusal's log line (`internal/ws/version.go`, `versionRefusal`, called at `internal/ws/server.go:1286`
  and `:1407`) is written on every refusal, so a client that retries logs without bound: **"Fix in P9 via the limiter
  (Recommended)"**.
* mcrelay's refusal log carries `first.Path`, which holds a client-chosen key name when the violation is an unknown
  property: **"Log the counted path (Recommended)"**.
* `pair.claim` decodes the whole payload once and accepts the error only when it is a wrong type inside `wire`, so
  with `wire` wrong and another field wrong too, the answer depends on which key the decoder met first:
  **"Decode the rest first (Recommended)"**.
* RL4's schema-side plant fails the three join cases of RL2 and nine real-flow tests as well: **"Both"** (keep the
  schema-side plant and record its overlap by design, AD67; add a golden-side plant that fails RL4 alone).

The coordinator also named a fifth, record-only fix: CR1's test column names `codex_runtime_test.dart` as the test
that catches the "drop `codex_surface`" plant, because `server_caps_test.dart` compares `null` with `null` for the
fixture's `codex_surface` (the fixture's version is not the one the phone speaks).

#### The amended decisions

* **AD133. The version refusal logs through the auth limiter (VM11).** `versionRefusal` logs through
  `logAuthRejection` (`internal/ws/authlog.go`, MADR 0201 D1), keyed by `(code, remote host)`: one line a minute for
  each, with the number suppressed. The line carries the daemon's own values and `none`, as AD128 says; when the
  phone's `wire` was valid it carries the phone's rev and hash prefix, never the bytes of an invalid one.
* **AD134. mcrelay logs the counted path (RL10).** The warning names `countPath(first)`, the parent path of an
  unknown property, so no client-chosen key name reaches the log. The count (AD119) and the refusal message to the
  client are unchanged: the message still names the key to the client that sent it.
* **AD135. `pair.claim` decodes the rest first (VM12).** The payload is decoded with `wire` set aside. A type error in
  any other field is `bad_payload`, whatever the key order, with no failed-claim strike; VM7 then applies to `wire`
  alone, read on its own.
* **RL4's plants.** Two plants, both for the one row. The schema-side plant ("the schema requires a key today's `join`
  frame lacks", made by mapping `join` to a def that needs `session_id`) also fails RL2's three join cases and nine
  real-flow tests of `internal/relay` (`TestE2EHostClientPhoneSplice`, `TestE2EPhaseESecurity`,
  `TestE2EShutdownDrainsSplices`, `TestE2ESpliceIdleTimeout`, `TestE2ETunnelRejectsWrongToken`,
  `TestPostAuthSpliceKeepsFullLimit`, `TestRelayRegisterJoinSplice`, `TestSpliceCarriesTwoMiBUnderDefaults`,
  `TestJoinPlaneSendsAreChecked`). That overlap is by design (AD67 and its 2026-12-03 extension): an enforcing relay
  makes every flow depend on the def. The golden-side plant changes a golden's key and fails RL4's test alone.

#### Rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W40 | The four rulings above, quoted, and the CR1 record fix | AD133 to AD135; RL4 and CR1 amended | VM11, VM12, RL10, RL4, CR1 | theirs |
| VM11 | P9: N version refusals from one remote host in a minute | One log line through the auth limiter, with the suppressed count; only the daemon's values, `none` and a valid phone stamp | `TestVersionRefusalLogIsLimited` (new, `internal/ws`) | log with `s.log.Warn` directly |
| RL10 | P9: a join-plane frame whose violation is an unknown key with an odd name | The relay's log line names the counted parent path; the key's name is absent from the log | the `[RL10]` subtest of `TestRelayRefusalCountIsBounded` (`internal/relay/validate_internal_test.go`) *(2026-12-06, Amendment AJ: corrected, the first text named a test that does not exist)* | log `first.Path` |
| VM12 | P9: a `pair.claim` payload with a wrong type in a field other than `wire`, and `wire` wrong or not, in either key order | `bad_payload`, no failed-claim strike; VM7 applies to `wire` alone | `TestVersionMismatchRefused` (cases `{"wire":5,"code":123}` and `{"code":123,"wire":5}`, and a following valid claim) | today's single decode |
| RL4 | *(amended, AD67, row W40)* the frames the current phone and host send, at an enforcing relay | Unchanged | `TestRelayAcceptsTodaysJoinPlaneFrames` | schema side: map `join` to a def needing `session_id` (overlap by design, listed in AD135's entry above); golden side: change a golden's key (RL4 alone) |
| CR1 | *(amended, row W40)* `ServerCaps` from `WireCaps` | Unchanged | `server_caps_test.dart`; `codex_runtime_test.dart` ("parses exact version and limits") catches the "drop `codex_surface`" plant | default `wire` to a made-up rev; drop `codex_surface` from the mapping |

Rows now: 243 live (239, plus W40, VM11, RL10 and VM12; RL4 and CR1 amended in place), by
`scripts/count_record_rows.py`. Open: none.

### Amendment AJ, 2026-12-06: the delta review found VM11 half built

The delta review of pass 2 found that VM11's limiter line is not the only log line of an auth version refusal:
`writeError` (`internal/ws/server.go:3749-3754`) writes an unlimited INFO "ws error frame" line with the client's
`req_id` on each one. This was a third build pass on P9, so it was put to the owner as a deviation. The owner's
rulings, 2026-12-06, quoted exactly:

* **"Pass 3: frame without the log (Recommended)"**. The auth version refusal is sent without `writeError`'s log: its
  frame is built directly, as `writeAuthError` builds its frame, so the limiter line from `versionRefusal` is the only
  log line.
* **"Any case (Recommended)"**. `decodePairClaim` sets aside every key equal to "wire" case-insensitively
  (`strings.EqualFold`), as Go's struct decode matches keys.

#### The amended decisions

* **AD136. The limiter line is the refusal's only log line (VM11, amends AD133).** The `error` frame of an auth
  `version_mismatch` is built and written without `writeError`'s log. This is a stated exception to MADR 0069 D7
  ("phone-visible errors are operator-visible"): the limiter line, one a minute for each (code, remote host) with the
  suppressed count, is the operator-visible record, and it carries no client-chosen byte (the `req_id` that
  `writeError` logs is one). `pair.claim`'s refusal already logs nothing beyond the limiter (`writePairError`).
* **AD137. Any case of `wire` is set aside (VM12, amends AD135).** `"WIRE"` and `"Wire"` are the `wire` field to Go's
  decoder, so a wrong type under either is a `version_mismatch` naming the phone, as the daemon's own `wire` read
  gives, and no strike.
* Overlaps by design (AD67): VM8's "check the length only" plant also fails VM11's no-client-byte check, tagged
  `[VM11,VM8]`; VM7's plant also fails VM12's `WIRE`/`Wire` cases, tagged `[VM12,VM7]`; VM11's "drop the suppressed
  count" plant also fails the existing `TestAuthRejectionsFromOneAddressAreThrottled` (MADR 0201 D1).
* Review minors, no decision: VM11's test sends the invalid frame first, so the client-bytes assertion can fail, and
  moves the limiter past its window with the server clock to assert the suppressed count; row RL10 names its real
  test.

#### Rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W41 | The two rulings above, quoted | AD136, AD137 | VM11, VM12 | theirs |
| VM11 | *(amended, AD136)* N version refusals from one remote host in a minute, on `auth` and `pair.claim` | Exactly one log line at any level that holds `code=version_mismatch` or `version mismatch`: the limiter's; after the window, the next line carries `suppressed=<n>`; only the daemon's values, `none` and a valid phone stamp | `TestVersionRefusalLogIsLimited` (counts every such line, at any level; invalid frame first) and `TestVersionRefusalCountsSuppressed` (`internal/ws`, internal test: the server clock `s.now` moved past `authLogWindow`, the next line carries `suppressed=7`) | log with `s.log.Warn` directly; route the auth refusal through `writeError` again |
| VM12 | *(amended, AD137)* a `pair.claim` payload with a wrong type in a field other than `wire`, and `wire` wrong or not, in either key order; and a `wire` key in another case | `bad_payload` and no strike for the first; `"WIRE":5` and `"Wire":5` are a `version_mismatch` naming the phone, no strike | `TestVersionMismatchRefused` (the VM12 cases, and `"WIRE":5`, `"Wire":5`) | today's single decode; delete the exact key `wire` only |

Rows now: 244 live (243, plus W41; VM11 and VM12 amended in place), by `scripts/count_record_rows.py`. Open: none.

### Amendment AK, 2026-12-08: P9r's three rulings

P9r's build put three cases to the owner. Rulings, quoted exactly:

* **AD138. `plan_kind` is counted and still read (amends AD111, row CX5).** The owner chose **"Count, still read
  (Recommended)"**. An unknown event `type` is dropped before the reducer and counted. A `plan_kind` outside `items`
  and `markdown` is a counted Receive violation, and the event is still read: an unknown kind still reaches the
  reducer's `_applyIdentifiedPlan` (`transcript_reducer.dart:1174`), is kept, and draws no panel. A v0.26 history
  holding `plan_kind: "file"` replays until P10 decides saved data. The guard test "a plan kind the phone does not know
  draws no panel" (`identified_plans_test.dart`, MADR 0249 AR5a) stays, under CX5.
* **AD139. The exit grep is an exact-path allowlist (amends P9r's exit).** The owner chose **"Allowlist exact files
  (Recommended)"**. The check `git grep -n -w -e x-mcr-legacy -e x-mcr-feature -e AllowLegacyTunnelSecret -e
  WireUnknown -- . ':!docs/decisions' ':!CHANGELOG.md'` also excludes, each by its path, `scripts/wiregen_test.py` and
  `internal/wire/schema_test.go` (the refusal tests name the keywords) and
  `docs/reports/0250-REPORT-markdown-path-and-an-optional-schema-standard-for-the-phone-wire.md`, and exits 1 with no
  other match. It is word-bounded (`-w`), so `TestWireUnknownMethodIsMethodNotFound`
  (`internal/provider/acpagent/wireanswers_test.go`, older than P9r) is not a match and is not an allowlist entry.
* **AD140. The unknown-type message is plain (amends row CX5, GV3).** The owner chose **"Plain message, fixtures gone
  (Recommended)"**. An unknown event type's violation reads `unknown event type`, with no quoted type, in both
  directions. The fixtures `unknown-event-type-quoted.json` and `unknown-event-type-escapes.json` (they tested the
  quoting of the removed `unknownType`) are deleted; `unknown-event-type-receive.json` and
  `unknown-event-type-send.json` list the plain message.

No row is added or struck: CX5, GV3 and S7 are amended in place. 244 live rows.

### Amendment AL, 2026-12-09: P10's code review ruled (holds, backup names, a generated fold)

P10's review put three cases to the owner. Rulings, quoted exactly:

* **AD141. Hold releases from P10 (I1).** The owner chose **"Hold releases from P10 (Recommended)"**. No daemon or phone
  release is cut from P10's commit until the release that carries 0251's last schema-changing phase and
  [0257-PLAN-prompt-cards-for-gobbles-live-prompt-queue.md](0257-PLAN-prompt-cards-for-gobbles-live-prompt-queue.md)'s P2
  and P3. P10's commit changes the schema hash, so the first daemon built from it sets aside every saved transcript
  (AD118) and the first phone drops every cached entry. A hotfix before then ships from a branch off `19b91e6f`, the
  P9r commit. 0257's rollout sentence "P1 ships with any daemon release" carries a dated note saying so.
* **AD142. Unique backup names; a failed rename saves nothing (I2; amends AD118).** The owner chose **"Unique names;
  skip saves on failure (Recommended)"**.
  * A history file written under another schema is renamed to `history.<rev>-<hash8>.json.bak`
    (`history.unstamped.json.bak` with no stamp). When that name is taken, it takes `history.<stamp>.<n>.json.bak` for the
    first free `n`. The name is claimed by creating it with `O_EXCL`, so an existing backup is never replaced. A rollback
    and upgrade cycle (A, B, A, B) therefore keeps every file it sets aside.
  * When the rename fails, `history.json` stays where it is, the warning says it stays and is not overwritten, and the
    session is marked stale: `SaveHistory` returns an error and writes nothing over the file until a load sets it aside.
    The next load tries the rename again. The session in memory carries on.
* **AD143. The fold is generated (amends AD2's wording, as AD2 and PLAN's Amendment A record it).** The owner chose
  **"Generate the fold"**. `scripts/wiregen.py` emits the keyed-state fold in Go (`internal/wire/fold_gen.go`) and in Dart
  (the tail of `wire_gen.dart`): which types are keyed, the key field, the op an event folds as (with
  `x-mcr-op-when`) and the merge of an upsert. The hand-written `state.go` and `wire_state.dart` keep only what the record
  puts outside the fold: the slots, `seq` as the version, the previous snapshot and the budget, the canonical encoder and
  the state document. The generator refuses a keyed type whose key path is not one field, or whose conditional op is one the
  state does not hold. Shared vectors in `testdata/wire-fold-vectors.json` are folded by both languages to the same bytes.
  * **The first upsert.** Null, an empty list and an empty object are absent in an upsert's merge even when nothing is
    held, so the first `session_mode` with `modes: []` holds no `modes`. The Go fold used to keep them and the Dart fold
    dropped them. The rule is row S4b's and AD2's (an upsert "creates the item by key, or updates its present fields;
    absent keeps", `docs/reports/0252-REPORT-jsonl-streams-and-a-canonical-event-schema-across-providers.md` §5.3), and the
    reducer's own (`transcript_reducer.dart:140-143`, `ev.modes.isNotEmpty ? ev.modes : current.modes`, which with nothing
    held gives an empty list either way): an empty value is never a present field.

Findings, not rulings:

* **Cost cannot be NaN or infinite today.** `usage_update`'s `CostUSD` has no producer: `git grep CostUSD` finds no
  assignment outside tests, and `provider.go:1383`'s `CostUSD` belongs to `AgentSessionUsage`, a different type.
  `SessionCost.Amount` has two producers: `acpagent/convert.go:30` returns nil for a negative, NaN or infinite amount,
  and `grok/notifications.go:226` divides an `int64` tick count by the constant `usdTicksPerUSD`
  (`grok/ops.go:248`). So no producer can make the keyed state's marshal fail. The error is still returned, not hidden:
  `appendHistoryLocked` returns it and the two callers (`manager.go` pump, `commands.go` `emitEventLocked`) log it through
  the manager's logger, with the event kept in the ring and the state as it was (K8e).
* **CL1's phone half has no production caller yet.** `WireState.clear` is exercised by `clear_keyframe_test.dart` only;
  nothing in the app folds a `WireState` until P12 (`session.state`, in-band keyframes) and P15 (the phone's apply and
  heal). P12 and P15 each carry a note to call `clear` where the phone sees `/clear`, and P15's exit re-runs CL1's Dart plant
  against that call site.

#### Rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| W42 | The three rulings above, quoted | AD141 to AD143 | REL1, SD3, SD4, FG1, FG2 | theirs |
| REL1 | A release from P10's commit before the release that carries 0251's last schema-changing phase and 0257 P2 and P3 | None is cut; a hotfix ships from a branch off `19b91e6f` | none (release rule, in the PLAN and 0257's rollout) | none |
| SD3 | A history file of another schema whose backup name is taken, over a rollback and upgrade cycle (A, B, A, B) | Each file is set aside under a new name, `history.<stamp>.<n>.json.bak`, made exclusively; all four are on disk, none replaced | `TestRollbackCycleKeepsBothBackups` (new, `internal/session`) | overwrite the existing backup |
| SD4 | The rename aside fails | The file stays, the warning says so, `SaveHistory` writes nothing over it and returns an error, and the next load tries again and, once it succeeds, saving works | `TestSetAsideFailureLeavesTheFileAlone` (new; replaces `TestSetAsideFailureStartsEmpty`) | save over the file after a failed rename |
| FG1 | The schema's keyed types, their keys, ops and `x-mcr-op-when` | The generator emits the fold in Go and Dart; a key path that is not one field, or a conditional op the state does not hold, is refused by type; `--check` covers `fold_gen.go` | `FoldEmitter` cases in `scripts/wiregen_test.py` (new) | the generator drops the conditional op |
| FG2 | The shared vectors, including the first upsert with null, an empty list and an empty object | Both folds give each vector's state document byte for byte; the first upsert holds none of the empty fields | `TestFoldVectors` (new, `internal/wire`); `wire_fold_vectors_test.dart` (new) | the Go merge keeps an empty value; the Dart merge keeps an empty value |
| K8e | An event the keyed state cannot encode | The event stays in the ring, the state is as it was, the error is returned to the caller and logged through the manager's logger | `TestKeyedFoldErrorIsReturned` (new, `internal/session`) | drop the returned error |

Rows now: 251 live (244, plus W42, REL1, SD3, SD4, FG1, FG2 and K8e; SD1's wording is amended in place by SD3 and SD4),
by `scripts/count_record_rows.py`. Open: none.

Pointer note, 2026-12-08 (no status change): 0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md adds optional members to `permission_request`, `question_request`, `permission.respond` and the resolved events, builds after this record's PLAN is complete (its AR4, G5), raises `SchemaRev` in its P2 (R10, superseding its W7), and ships in the release of this record's last schema-changing phase (its AR6, G7).

### Amendment AM, 2026-12-10: P10's delta review minors (a stored event's fold error, two branches, two vectors)

P10's pass-2 delta review returned five Minor items; the owner ruled **"Pass 3 now, then commit"** (option text: "A fresh
builder fixes all five items, adds plants, then a delta review, then all three full gates again"). No ruling changes
here: the rows below pin behaviour AD142 and AD143 already describe.

* **AD144. A stored event's fold error is logged (K8e, extended).** `emitStoredEvent` (`commands.go`) folded a daemon
  event into the state saved for a session that is not live and dropped the error (`_, _ = state.Apply`). It now folds
  through the function the live path uses and logs the error through the manager's logger, as `emitEventLocked` does. The
  event is still saved and sent and the state is as it was.
* **AD145. The two one-line branches are rows (SD4's branches).** A backup name that cannot be claimed for a reason other
  than being taken (`moveAside`'s failed `OpenFile`) is a failed set-aside like a failed rename: the file stays, nothing is
  saved over it, no empty file is left, the next load tries again. A stale session whose `history.json` is gone is no
  longer stale: the next load clears the mark and saving works. `Store` gains a `claim` seam beside `rename`, so the first
  is tested on every operating system without a read-only directory.
* **AD146. Two more fold vectors (FG2).** `testdata/wire-fold-vectors.json` gains "a replace keyed by approval_group_id
  holds one slot per group, and an absent key is a slot of its own" (a key field other than `plan_id`, and the empty key
  of a keyed type that omits it) and "an upsert replaces a field it carries whole and keeps the rest, for
  collaboration_mode too" (the second upsert type, and a non-empty list that replaces the held one).
* **AD147. An empty backup name is reused (amends AD142).** A crash between `moveAside`'s `O_EXCL` claim and the rename
  leaves an empty `history.<stamp>[.<n>].json.bak`. The owner ruled, 2026-12-10, **"Reuse an empty backup name
  (Recommended)"** (option text: "moveAside treats an existing 0-byte backup as free and renames over it (an empty backup
  holds no data, and the store lock serialises it). Cost: a few lines, one row, a test and a plant in this pass; the
  first time a backup name is overwritten, only when empty"). A backup with any content is never replaced (SD3 stands).

#### Rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| K8f | A keyed event for a session that is not live whose keyed state cannot be encoded | The event is saved and sent, the state is as it was, and the error is logged through the manager's logger | `TestStoredKeyedFoldErrorIsLogged` (new, `internal/session`) | drop the error again |
| SD5 | The backup name cannot be claimed for a reason other than being taken | As SD4: the file stays, the warning says so, `SaveHistory` writes nothing over it and no empty file is left; the next load tries again and, once it succeeds, saving works | `TestBackupClaimFailureLeavesTheFileAlone` (new, `internal/session`) | ignore the claim's error |
| SD6 | A session marked stale whose `history.json` is then gone | The next load clears the mark and saving works | `TestStaleClearsWhenTheFileIsGone` (new, `internal/session`) | leave the mark when the file is gone |
| FG3 | A keyed replace whose key is not `plan_id`, and one with no key field | One slot per `approval_group_id`; an event with none is the one slot of the empty key; both folds give the same bytes | the vector "a replace keyed by approval_group_id holds one slot per group, and an absent key is a slot of its own" (`TestFoldVectors`, `wire_fold_vectors_test.dart`) | the key table drops `approval_group_id` (Go and Dart) |
| FG4 | A second upsert type; an upsert event carrying a non-empty list while a list is held | The list is replaced whole and what the event leaves out is kept; both folds give the same bytes | the vector "an upsert replaces a field it carries whole and keeps the rest, for collaboration_mode too" (same tests) | `collaboration_mode` folds as a replace (Go and Dart) |
| SD7 | The backup name is taken by a 0-byte file (a crash between the claim and the rename), and, separately, by a file with content | The empty file is renamed over and its name used; a file with content is never replaced and the next free `<n>` is taken (SD3) | `TestEmptyBackupNameIsReused` (new, `internal/session`) | treat any existing backup as free |

Rows now: 257 live (251, plus K8f, SD5, SD6, FG3, FG4 and SD7), by `scripts/count_record_rows.py`. Open: none.

### Amendment AN, 2026-12-24: P11's missing-case review (one open row)

**Status.** This record went back to `proposed` on this date because row SC5b was open. The owner ruled SC5b the same
day (row SC5b below), so it is `accepted` again. Every earlier decision stands, and phases P0 to P10 are unaffected. The owner's ruling of
2026-12-24, "Close P10, fix M1-M3, then P11 (Recommended)", is recorded in the PLAN (P10 close-out, P10f, and P11's
re-ground). It adds no row: M1 and M2 are tests of rows SD7 and K8f, and M3 corrects two cited lines.

**What was found.** P11's re-ground at `ec5d6b6a` (the PLAN's entry "P11 re-ground and missing-case review") holds every
cited line, with moves only. One case that the rows do not decide:

* AD28 says a nil config-option list "emits nothing and changes nothing", and SC5a pins that for the keyed state. The
  ACP provider also keeps its own copy of the list, which its model, thinking and mode reads use
  (`selectOption(s.configOptions, …)`, `internal/provider/acpagent/session_meta.go:101-112` and
  `internal/provider/acpagent/session.go:2177-2179`). `recordConfigOptions` (`session_meta.go:98-99`) assigns the list it
  is given, so a `session/set_config_option` answer without the list (`session.go:1190`) or a `config_option_update`
  without one (`session.go:2178`) empties that copy, while the keyed state and the phone keep the list. ACP says both
  messages carry the complete list (the spec page quoted under "The amended decisions" above), so only an agent that
  breaks the spec sends a nil one; AD28 already decides how the bridge treats it.

**Decided readings, no new decision** (the PLAN's R-a to R-e): `x-mcr-key` leaves `variant.session_config` with AD107's
`replace` (AD143 refuses a key path that is not one field); the merged list is what the ring and `history.json` store
(SC1); a merged partial keeps held options in place and appends a new id (SC2, the reducer's present rule); `/clear`
empties the list with the keyed state and the relaunched agent sends a new one (CL1); the rev judgment is P11's
reviewer's, under the PLAN's rev rule.

#### Rows

| Row | Condition | Outcome | Test | Plant |
| --- | --- | --- | --- | --- |
| SC5b | A nil list reaches the ACP provider's own copy (`recordConfigOptions`, `session_meta.go:98-99`, from a `session/set_config_option` answer or a `config_option_update` without the list) | decided (owner, 2026-12-24: "Nil leaves the provider copy (Recommended)"): AD28 extends to the provider's copy. `recordConfigOptions` returns without assigning when the list is nil, so `s.configOptions` keeps its value; a non-nil empty list still replaces it; the set path still fails as today ("the answer carries no … option") | `TestNilConfigOptionsKeepProviderCopy` (new, `internal/provider/acpagent`): records a list, records nil through both callers' path (set answer and `config_option_update`), asserts the copy and `selectOption` reads unchanged, and that a non-nil empty list replaces it | plant: `recordConfigOptions` assigns the nil list again (`s.configOptions = opts` unguarded); the test must fail |

**The owner's options for SC5b** (recommended first; the owner chose option 1, 2026-12-24: "Nil leaves the provider copy
(Recommended)". Options 2 and 3 are not taken):

1. **Extend AD28 to the provider's copy.** `recordConfigOptions` keeps `s.configOptions` when the list is nil; the set
   path still fails as it does today ("the answer carries no … option"). Test `TestNilConfigOptionsKeepProviderCopy`
   (new, `internal/provider/acpagent`); plant: record the nil list. Cost: one guard, one test and one plant inside P11.
2. **Out of scope for 0251; a follow-up.** Cost: after a nil answer or update, the daemon's model, thinking and mode reads
   see no option while the phone shows the list, and P11 ships with that disagreement.
3. **Treat nil as empty everywhere (reverses AD28 and SC5a).** A nil list empties the keyed state, the phone's list and
   the provider's copy alike. Cost: reverses an owner-decided row; an agent that omits the list in a set answer blanks
   the phone's options until its next complete list.

Rows now: 258 live (257, plus SC5b). Open: none. AD28 now reads: a nil list changes nothing in the keyed state, the
phone's list or the ACP provider's own copy (2026-12-24 extension, row SC5b).

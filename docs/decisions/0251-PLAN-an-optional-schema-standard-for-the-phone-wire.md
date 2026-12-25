---
status: in-progress
date: 2026-12-24
associated-madr: "0251-MADR-an-optional-schema-standard-for-the-phone-wire.md"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Implement an optional schema standard for the phone wire

Associated MADR: [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)

**Approved 2026-11-29.** The owner's ruling, AskUserQuestion, quoted exactly: **"Approve; build after 0249 commits (Recommended)"**. Option text: "P0 begins once 0249 is in and go-shared's plant tool exists; one full review per phase, then delta checks." The MADR is `accepted`.
This plan stays `proposed` and becomes `in-progress` when P0 starts, after 0249 is committed and go-shared 0004's
plant tool exists. Phase numbers are Amendment C's.

**Amended 2026-11-29 (Amendment A, record pass 2).** The MADR's Amendment A reshapes this plan. Scope, phases P0 to P9
and Verification below are superseded where Amendment A, at the end, says so; they are kept as written.

## Goal

One schema describes the daemon-to-phone wire; the semantic tables in Go and Dart are generated from it; a peer can
negotiate the `keyframe` and `delta.keyed` features; keyed snapshots travel as keyframes plus self-verifying deltas; and
a peer that offers nothing receives today's bytes exactly. Every decided row of the MADR's state table is tested and its
plant caught. *(2026-12-05, MADR Amendment AD: nothing is negotiated and no peer of another version is served; phone
and daemon match versions. P9 to P25 are re-planned in the last deviation entry.)*

## Scope

**In.** `schema/mcremote-wire.schema.json`; the generator and its tests (location per MADR DN2); a new Go package
`internal/wire` (generated tables, validators, bounds, canonical encoder, fold, delta diff and apply, tests);
`internal/event/event.go` and `internal/event/retention.go` (switch bodies replaced by generated tables);
`internal/protocol/messages.go` (`wire` offer, `caps.wire`, `session.state`, `state` on history pages);
`internal/ws/server.go` (negotiation, per-feature-set fan-out, per-connection key tracking, `session.state`);
`internal/session/manager.go` and `internal/session/store.go` (fold access, `schema_rev`, and K6 if DN4 takes it);
`apps/mobile/lib/data/protocol/` (generated Dart, `SessionEvent` facade swaps), `apps/mobile/lib/data/ws/mcremote_client.dart`
(offer, caps, `session.state`), the transcript reducer and notifier (delta apply, heal, generated batchable set);
`testdata/wire-corpus/`; `scripts/measure_wire.py` and its test; `Makefile` (`wiregen`, `wiregen-check`, fuzz target);
the docs listed per phase; these two records.

**Out.** Everything the MADR marks out of scope (O1 to O3, O6 to O8, O10), and the open rows until the owner rules
(V1, K6, O4, O5, O9). Production behaviour that no row names.

**Depends on.** 0249's removal of the `file` kind (MADR W2) at the base. The owner's rulings on DN1 to DN8 before P0.

*(2026-11-29, Amendment A: the scope is restated in Amendment A; DN2, DN4 and DN7 are no longer open.)*

## Implementation Steps

*(2026-11-29, Amendment A: phases P0 to P9 below are superseded by Amendment A's P0 to P12; the frame of six steps
stands.)*

Every phase follows the same frame:

1. Re-ground the phase's cited lines at the phase's base; a moved line is updated in this PLAN as a dated note.
2. Red: a test of existing behaviour fails at the base on its assertion (not a build error); a test of new API takes
   its red from its plant.
3. Build.
4. Plants: each row's plant is one production change on a scratch clone, applied with `tools/plant.py` (or the DN5
   method), caught only by that row's test; the failing line is quoted in the execution record. A plant caught by a
   second test is replaced by another plant for the same row and the swap recorded.
5. Docs: every doc the phase makes false or incomplete, `CHANGELOG.md` `[Unreleased]`, and doc comments; return docs
   rows (`path:line — fixed` or `— open: <reason>`).
6. Gates (Verification, below). Stage nothing: the coordinator stages, the owner commits.

Exit criterion for every phase: no blocker, every row of the phase tested, every plant caught. A third build pass of a
phase is a deviation: stop and prompt.

### P0. Re-ground and tooling

* P0.1 Confirm the base carries 0249's removal: `git grep -n PlanKindFile -- internal` and `git grep -n PlanURI --
  internal` find nothing (W2). If either finds a line, stop.
* P0.2 Re-ground every line the MADR cites, including those it takes from the report (`transcripts_notifier.dart:56-71`,
  `mcremote_client.dart:1155-1162`, `plans.go` `maxPlanContent`).
* P0.3 Plant tooling per DN5 (recommended: port `tools/plant.py` with its tests).
* P0.4 Commit the report's measurement script as `scripts/measure_wire.py` with `scripts/measure_wire_test.py` (row M1).
  Its source is the report's session scratch copy (`<scratch>/mcr-plans/measure_wire.py`); if that copy is gone, stop
  and ask.

Rows: W2, M1.

### P1. Extract the schema (no wire change)

* Write `schema/mcremote-wire.schema.json` from `event.Event`, every `event.Types()` variant, and the payload types in
  `internal/protocol/messages.go`, with the `x-mcr-*` keywords hand-written (MADR D2, D3).
* `internal/wire` tests: `TestWireSchemaMatchesGoTypes`, `TestDeliveryKeywordMatchesIsControl`,
  `TestRetentionKeywordMatchesClassOf`, `TestMergeKeywordsMatchTheGuide`, `TestBoundKeywordsMatchConstants`.
* Freeze today's delivery and retention answers as `testdata/wire-semantics-p1.json` for G4.
* Docs: `docs/architecture.md` (the schema as the wire's description); `docs/guides/protocol-v1.md` (a pointer to the
  schema).

Rows: S1 to S5.

### P2. Generator, Go target, corpus seed

* The generator (MADR D4) with its `unittest` file: determinism, subset refusal, formatter failures.
* Generated Go: delivery and retention tables, validators, bound constants, in `internal/wire/types_gen.go`.
  `IsControl` and `ClassOf` keep their signatures and read the tables.
* `make wiregen` (write) and `make wiregen-check` (fresh run into a temporary directory, diffed against the committed
  files; non-zero on a difference), added to `make preflight`.
* Seed `testdata/wire-corpus/` with one case per event type from existing goldens and
  `internal/provider/gobble/testdata/wire/0.4.0/frames.jsonl`, placeholders only (`AGENTS.md` placeholder rule).
  `TestCorpusRoundTrip` (Go half of D5).
* Docs: `AGENTS.md` gains the generator command beside the pre-add rule; `CHANGELOG.md`.

Rows: G1 to G4, D5 (Go half).

### P3. Dart target: event types

* Generated `apps/mobile/lib/data/protocol/wire_gen.dart` per DN3: event types, open enums with an `Unknown` arm, the
  batchable set, the canonical encoder.
* `wire_gen_parity_test.dart` before each swap; swap event classes behind `SessionEvent` (`models.dart:2755`), keyed
  snapshot types first.
* `wire_corpus_test.dart` reads `../../testdata/wire-corpus/` (the op-timeout precedent); `wire_tables_test.dart`;
  `ws_compression_test.dart`.
* Docs: `apps/mobile/docs/` where the model layer is described; `CHANGELOG.md`.

Rows: G5, D1 to D4, D5 (Dart half), D6.

### P4. Dart target: request and response payloads

* Generate and swap the remaining payload classes of `models.dart`, with D1's parity test and D5's round trip extended
  to every payload type in the corpus.

Rows: D1, D5 (payload cases).

### P5. Validation at the edges

* Daemon outbound: validators in the session manager's emit path under the test build and `make debug`'s
  `debugpprof` tag only (`Makefile:186-192`).
* Daemon inbound: per DN7 (V1 stays open until then; P5 lands V2 to V5 if DN7 is not yet ruled, and records V1 as
  held).
* Phone inbound: debug and profile builds count violations in diagnostics.
* `Store.LoadHistory` (`internal/session/store.go:331-349`): per-event validation, keep and warn once (V5).
* Docs: `docs/guides/protocol-v1.md` (open on receipt, closed on send); `CHANGELOG.md`.

Rows: V1 (per DN7), V2 to V5.

### P6. Negotiate wire features

* `AuthPayload.Wire` and `PairClaimPayload.Wire` decoded from `json.RawMessage`, so a malformed offer cannot fail auth
  (N5); `Caps.Wire`. A feature registry in `internal/wire`; P6 registers a test-only feature, and real features register
  in P7 and P8.
* `BroadcastEvent` groups recipients by feature set (N9). Per-connection key tracking starts empty on every auth (N10).
* Phone: offer on `auth` and `pair.claim` beside `codex_surface_version` (`mcremote_client.dart:2040-2041`,
  `:2266-2267`); parse `caps.wire` beside `codex_surface` (`models.dart:113`).
* Docs: `docs/guides/protocol-v2.md` gains a "Wire features" section and compatibility rows; `CHANGELOG.md`.

Rows: N1 to N10.

### P7. The state document

* The generated fold (`x-mcr-merge`) in Go and Dart; `session.state` request and result types; `state` on
  `session.history_result` under `keyframe`; `history.json` `schema_rev`.
* K4 to K6 per DN4; if DN4 picks option 2, P7 carries K1 to K3 and K7 only.
* Register feature `keyframe`.
* Docs: `docs/guides/protocol-v1.md` (`session.state`, history `state`, durable transcript); `protocol-v2.md` feature
  list; `CHANGELOG.md`.

Rows: K1 to K3, K7; K4 to K6 per DN4.

### P8. Deltas for plans

* `internal/wire` diff and apply (positional ops, line splices), canonical encoder, `state_hash`; daemon per-connection
  encoding for `plan` and `identified_plan`; phone apply and heal.
* `FuzzKeyedDelta` and `FuzzDeltaApply`, each run with a bounded `-fuzztime` through `run-heavy`; minimized inputs
  committed under `testdata/fuzz/` and replayed by Dart.
* Register feature `delta.keyed`.
* Docs: `docs/guides/protocol-v2.md` (delta frame, heal, fallbacks); `docs/guides/protocol-v1.md` plan sections;
  `CHANGELOG.md`.

Rows: X1 to X13.

### P9. Deltas for the other keyed types, and re-measurement

* `subagents`, `approval_summary`, `available_commands`, `remote_commands`, `session_config`, one corpus case each.
* Re-run `scripts/measure_wire.py` against a local real `history.json` (never committed, `history_fixture_test.go:24-27`)
  and record the totals in this PLAN's execution record; state whether O1 (compact headers) is worth a record.
* Docs: final pass over `docs/architecture.md`, both protocol guides and `CHANGELOG.md`.

Rows: X14.

## Verification

| Gate | Where |
| --- | --- |
| `make pre-add-check FILES="<changed .go files>"` | this Mac |
| `go build ./...`, `go vet ./...`, `make vet-tags` | this Mac |
| `go test ./internal/wire/...` (single package) | this Mac |
| `go test -count=1 ./...` | `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- go test -count=1 ./...` |
| `go test -race ./...` | the Linux machine, `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux --race` |
| `go test -run=^$ -fuzz=FuzzKeyedDelta -fuzztime=60s ./internal/wire` and the same for `FuzzDeltaApply` (P8 onward) | `run-heavy`, one at a time |
| `make test-scripts` | this Mac |
| `make wiregen-check` (P2 onward) | this Mac |
| `flutter analyze`, `flutter test`, `dart format --output=none --set-exit-if-changed .` in `apps/mobile` (P3 onward) | `run-heavy` |
| `make check-records`; `markdownlint-cli2` naming these two records explicitly (their filenames are excluded by the docs globs) | this Mac |
| `python3 ~/.global-git-hooks/github-disclosure.py redact` (dry run) on a scratch clone with new files added intent-to-add | this Mac |

## Rollout and Rollback

* P0 to P5 change no byte on the wire (N1's goldens hold from P1 onward). P6 answers `caps.wire` only to an offering
  peer. P7 to P9 change frames only on connections that negotiated the feature.
* The daemon and the APK ship independently (the MADR's version skew table). An old phone on a new daemon gets today's
  bytes; a new phone on an old daemon finds no `caps.wire` and uses today's path.
* Rollback is a revert of the phase's commit. `history.json` holds full events throughout, so neither direction needs a
  migration; a `schema_rev` key left by a newer daemon is ignored by an older one.
* If DN4 takes the phone cache (G1), its new keys are additive and an older APK ignores them.

## Execution record

None yet. The plan is `proposed`; it waits on the MADR's acceptance, the owner's rulings on DN1 to DN8, and the
owner's `proceed`. *(2026-11-29, Amendment A: now on DN1, DN3, DN5, DN6, DN8 and DN10.)*

## Amendment A, 2026-11-29: phases P0 to P12 (proposed; waits on the MADR's residual decisions and the owner's approval)

*(2026-11-29, Amendment B: the phase list below is renumbered and extended by Amendment B, at the end; the phase bodies stand except where
Amendment B's mapping says otherwise.)*

The MADR's Amendment A records why: the review's 5 Blocking and 10 Important findings as the coordinator relayed them,
0252, and the owner's rulings (rows W3 to W6). The review asked for the phases to be split; its own proposed split was not
available to this amendment, so the split below is this plan's, made so that each phase holds one subject and passes
review in two passes. Phase numbers below replace the original P0 to P9.

### Scope, restated

**In.** As the original Scope, with: `internal/event/semantics_gen.go` (generated tables, MADR AD4); the generator at
`scripts/wiregen.py` and `scripts/wiregen_test.py` (AD3); `AGENTS.md` (the generator's 3.12 floor and command);
`.github/workflows/ci.yml` (`make wiregen-check` in the `go` and `flutter` jobs, AD5); the keyed state in
`internal/session` (AD10); `internal/protocol/op_timeouts.json` and `protocol.ErrorCodes()` (AD15);
`testdata/wire-corpus/fuzz-replay.jsonl` (AD17).

**Out.** Rows O2, O4, O6 to O12, and the open rows K10 (DN10), O4 (DN8), O9 (DN6) until ruled. 0252's R2 to R8, G1 and
G2 (row O12): no ring of lines, no `history.jsonl`, no `batch` or `tool.append`, no phone cache change.

### Exit commands

Every phase ends with the commands it lists, each with its exit code captured to a file in `<scratch>/0251-pN/` before
anything reads the output. Shared commands, named once:

| Name | Command | Where | Passes on |
| --- | --- | --- | --- |
| E-pre | `make pre-add-check FILES="<the phase's .go files>"` | this Mac | exit 0 |
| E-vet | `go build ./...`, then `go vet ./...`, then `make vet-tags` | this Mac | exit 0 each |
| E-test | `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- go test -count=1 ./...` | `run-heavy` | exit 0 |
| E-race | `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux --race -- go test -race ./...` | the Linux machine | exit 0, and not a fallback to this Mac |
| E-py | `make test-scripts` | this Mac | exit 0 |
| E-gen | `make wiregen-check` | this Mac | exit 0 |
| E-dart | from `apps/mobile`: `run-heavy -- flutter analyze`, then `run-heavy -- flutter test`, then `dart format --output=none --set-exit-if-changed .` | `run-heavy` | exit 0 each |
| E-rec | `make check-records`, then `markdownlint-cli2 --no-globs "docs/decisions/0251-*.md"` | this Mac | exit 0 each, and "Linting: 2 files" |
| E-plant | per row: the plant applied on a scratch clone with the DN5 tool, then the row's own test command | scratch clone | the row's test exits non-zero on its assertion, and no other test in the package fails |

### P0. Re-ground and tooling

* Confirm 0249's removal (W2) and re-ground every line the MADR and its Amendment A cite.
* ~~Plant tooling per DN5.~~ *(2026-11-29, Amendment B: no port; P0 consumes go-shared's `scripts/plant.py`, row W11.)*
  `scripts/measure_wire.py` and its test (M1), from the 0250 report's scratch copy; if that copy
  is gone, stop and ask.
* Rows: W2, M1.
* Exit: `git grep -n PlanKindFile -- internal` and `git grep -n PlanURI -- internal`, each exit 1 (no match); the DN5
  tool's own tests, exit 0; E-py; E-rec; E-plant for M1.

### P1. Extract the schema

* `schema/mcremote-wire.schema.json` with `x-mcr-op`, `x-mcr-key`, `x-mcr-delivery`, `x-mcr-retention`, `x-mcr-batch`,
  `x-mcr-bound`, `x-mcr-open` hand-written; the tests in package `wire_test`. No generator, no wire change.
* Rows: S1, S2, S3, S4a (Go half), S5a, S7.
* Exit: `go test -count=1 -run 'TestWireSchemaMatchesGoTypes|TestDeliveryKeywordMatchesIsControl|TestRetentionKeywordMatchesClassOf|TestOpKeywordsMatchTheReducers|TestBoundKeywordsMatchConstants|TestOpenEnumsAreAgentRelayed' ./internal/wire/`,
  exit 0; E-pre; E-vet; E-test; E-race; E-rec; E-plant for each row.
* Docs: `docs/architecture.md`; a pointer in `docs/guides/protocol-v1.md`; ~~`CHANGELOG.md`~~. *(2026-12-01, the owner's
  ruling, row W14: no `CHANGELOG.md` entry for P1; the first comes when negotiation or validation becomes visible.)*

### P2. The generator and the Go tables

* `scripts/wiregen.py` (3.12) and `scripts/wiregen_test.py`; generated `internal/event/semantics_gen.go`; `IsControl`
  and `ClassOf` read its tables; `make wiregen` and `make wiregen-check`; the check added to the `go` and `flutter` CI
  jobs; `AGENTS.md` updated (W5).
* Rows: W5, G1, G2, G3, G4, G6, G7.
* Exit: E-py (runs `wiregen_test.py`); E-gen; `go test -count=1 -run 'TestDeliveryKeywordMatchesIsControl|TestRetentionKeywordMatchesClassOf|TestWorkflowRunsWiregenCheck' ./internal/wire/`
  and `go test -count=1 -run TestClassOfIsExhaustive ./internal/event/`, exit 0; E-pre; E-vet; E-test; E-race; E-rec;
  E-plant for each row.
* Docs: `AGENTS.md`; `CHANGELOG.md`.

### P3. The corpus

* Seed `testdata/wire-corpus/` (one case per event type, placeholders only); the Go round trip; every corpus frame and
  every existing golden holding phone frames validated.
* Rows: S6, D5 (Go half).
* Exit: `go test -count=1 -run 'TestCorpusAndGoldensValidate|TestCorpusRoundTrip' ./internal/wire/`, exit 0; E-pre;
  E-vet; E-test; E-race; E-rec; E-plant for each row.

### P4. Dart: event types

* Generated `wire_gen.dart` per DN3: event types, open enums, the batchable set, the hash encoder and the Go-wire-form
  encoder (AD13); swaps behind `SessionEvent`, keyed types first.
* Rows: S4a (Dart half), G5a, D1, D2, D3, D4, D5 (Dart half), D6, X5c.
* Exit: from `apps/mobile`, `run-heavy -- flutter test test/wire_gen_parity_test.dart test/wire_corpus_test.dart test/wire_tables_test.dart test/ws_compression_test.dart`,
  exit 0; E-gen; E-dart; E-rec; E-plant for each row.
* Docs: `apps/mobile/docs/` where the model layer is described; `CHANGELOG.md`.

### P5. Dart: payload types, and the cache

* The remaining payload classes, with D1 and D5 extended; the cache fixture test (AD7).
* Rows: D1 and D5 (payload cases), C1.
* Exit: from `apps/mobile`, `run-heavy -- flutter test test/wire_gen_parity_test.dart test/wire_corpus_test.dart test/transcript_cache_fixture_test.dart`,
  exit 0; E-gen; E-dart; E-rec; E-plant for each row.

### P6. Validation at the edges

* AD6's behaviour in each build; `Store.LoadHistory` keeps and warns (V5).
* Rows: AV1, V2a, V3, V4, V5.
* Exit: `go test -count=1 -run 'TestInboundRequestValidation|TestEmitValidatesAgainstSchema|TestOutboundValidationOffInRelease|TestLoadHistoryKeepsInvalidEventAndWarns' ./internal/...`,
  exit 0; from `apps/mobile`, `run-heavy -- flutter test test/wire_validation_test.dart`, exit 0; E-pre; E-vet; E-test;
  E-race; E-dart; E-rec; E-plant for each row.
* Docs: `docs/guides/protocol-v1.md` (open on receipt, closed on send); `CHANGELOG.md`.

### P7. Negotiation

* The `wire` offer on `auth` and `pair.claim` (decoded from raw JSON), `caps.wire`, the feature registry with the
  test-only feature under a test build tag, per-connection key tracking reset on every auth; the phone's offer and caps.
* Rows: N1 to N8, N10 to N13.
* Exit: `go test -count=1 -run 'TestNoWireOfferIsByteIdentical|TestWireFeaturesIntersect|TestMalformedWireOfferIsAbsent|TestWireOfferIgnoredOnV1|TestPairClaimNegotiatesWire|TestResumeResetsKeyTracking|TestTestFeatureAbsentInRelease|TestRelayCarriesWireNegotiation' ./internal/...`,
  exit 0; from `apps/mobile`, `run-heavy -- flutter test test/wire_negotiation_test.dart`, exit 0; E-pre; E-vet; E-test;
  E-race; E-dart; E-rec; E-plant for each row.
* Docs: `docs/guides/protocol-v2.md` gains "Wire features" and compatibility rows; `CHANGELOG.md`.

### P8. The keyed state

* AD10: the keyed state beside the ring, `key` and `ver` on keyed events, `history.json`'s additive `state` and
  `schema_rev`, the memory bound; the generated fold in Go and Dart; `session_config` per DN10.
* Rows: W4, A1, K2, K7a, K8, X17m, K10 (per DN10).
* Exit: `go test -count=1 -run 'TestCanonicalLineShape|TestCorpusFold|TestHistoryFileCarriesKeyedState|TestStateSurvivesEviction|TestKeyedStateMemoryBound' ./internal/...`,
  exit 0; from `apps/mobile`, `run-heavy -- flutter test test/wire_corpus_test.dart`, exit 0; E-pre; E-vet; E-test;
  E-race; E-dart; E-rec; E-plant for each row.
* Docs: `docs/guides/protocol-v1.md` (`key`, `ver`; the durable transcript's `state`); `docs/architecture.md`;
  `CHANGELOG.md`.

### P9. `session.state`, in-band keyframes, history `state`

* AD11, AD14 (budget part), AD15; register feature `keyframe`.
* Rows: K1a, K3a, K3b, K4a, K5, K9, X16, E1.
* Exit: `go test -count=1 -run 'TestSessionStateEqualsKeyedState|TestSessionStateUnknown|TestSessionStateForeign|TestHistoryPageCarriesState|TestStatePastPageBudget|TestStateAtomicWithStamping|TestErrorCodesAreDocumented|TestOpTimeout' ./internal/...`,
  exit 0; from `apps/mobile`, `run-heavy -- flutter test test/cold_open_state_test.dart test/history_state_no_regress_test.dart test/inband_keyframe_order_test.dart test/op_timeout_ladder_test.dart`,
  exit 0; E-pre; E-vet; E-test; E-race (X16's test is meaningful only under `-race`); E-dart; E-rec; E-plant for each row.
* Docs: `docs/guides/protocol-v1.md` (`session.state`, `session_state_failed`, history `state`); `protocol-v2.md`
  feature list; `CHANGELOG.md`.

### P10. The delta core

* Diff and apply (positional ops, line splices) and `state_hash` in `internal/wire` and Dart, not yet wired to any
  connection; the two fuzzers; the replay export.
* Rows: X3, X4, X4a, X5a, X5b, X12.
* Exit: `go test -count=1 -run 'TestExportFuzzReplay|TestHashReplacesInvalidUTF8|TestCorpus' ./internal/wire/`, exit 0;
  `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- go test -run=^$ -fuzz=FuzzKeyedDelta -fuzztime=60s ./internal/wire`,
  then the same for `FuzzDeltaApply`, one at a time, exit 0 each; from `apps/mobile`,
  `run-heavy -- flutter test test/fuzz_replay_test.dart test/wire_corpus_test.dart`, exit 0; E-pre; E-vet; E-test;
  E-race; E-dart; E-rec; E-plant for each row.

### P11. Plan deltas on the wire

* The daemon's per-connection choice of full frame or delta for `plan` and `identified_plan` (AD9, AD12), the in-band
  heal and its rate bound (AD11, AD14), the phone's apply and heal; register feature `delta.keyed`.
* Rows: X1, X2a, X6a, X7, X8, X9, X10, X11, X13, X15, X17, X18.
* Exit: `go test -count=1 -run 'TestFirstFramePerKeyIsKeyframe|TestPlanDeltaShape|TestHealIsInBand|TestDeltaFallsBackToFull|TestUnchangedSnapshotIsEmptyDelta|TestRemovalIsFullAndClearsKey|TestNoDeltaWithoutFeature|TestRingHoldsFullEventsUnderDeltas|TestEpochChangeResetsKeys|TestBroadcastFullSharedDeltaPerBase|TestDeltaNeedsHeldBase|TestHealRateBound' ./internal/...`,
  exit 0; from `apps/mobile`, `run-heavy -- flutter test test/delta_heal_test.dart`, exit 0; E-pre; E-vet; E-test;
  E-race; E-dart; E-rec; E-plant for each row.
* Docs: `docs/guides/protocol-v2.md` (delta line, heal, fallbacks); the plan sections of `protocol-v1.md`;
  `CHANGELOG.md`.

### P12. The other keyed types, and re-measurement

* `subagents`, `approval_summary`, `available_commands`, `remote_commands`, and `session_config` per DN10; one corpus
  case each. Re-run `scripts/measure_wire.py` on a local real `history.json` (never committed) and record the totals.
* Rows: X14.
* Exit: `go test -count=1 -run TestCorpus ./internal/wire/`, exit 0; from `apps/mobile`,
  `run-heavy -- flutter test test/wire_corpus_test.dart`, exit 0; E-pre; E-vet; E-test; E-race; E-dart; E-rec; E-plant.
* Docs: final pass over `docs/architecture.md`, both protocol guides and `CHANGELOG.md`.

### Rollout and rollback, amended

* P0 to P6 change no byte on the wire. P7 answers `caps.wire` only to an offering peer. P8 holds `key` and `ver` in the
  daemon and adds `state` to `history.json`, which an older daemon ignores; no frame changes. P9 to P12 change frames
  only for a connection that negotiated `keyframe` or `delta.keyed` (MADR AD1, AD9).
* Rollback is a revert of the phase's commit. A `history.json` written with `state` loads in an older daemon, which
  ignores `state` and `schema_rev`.

### Execution record, Amendment A

None yet.

## Amendment B, 2026-11-29: phases P0 to P19 (proposed; waits on the owner's approval)

*(2026-11-29, Amendment C: the phase list below is split and renumbered by Amendment C, at the end; the bodies stand except where
Amendment C's mapping says otherwise.)*

The MADR's Amendment B records the owner's rulings on every residual decision (rows W7 to W11). No decision is open.
This amendment renumbers Amendment A's phases, inserts the `session_config` phase, and adds the final phases for DN6
and DN8. Each new phase holds one subject, and each phase passes on its listed exit commands (Amendment A's shared
names, with E-plant now using go-shared's `scripts/plant.py`).

### The phase list

| Phase | Subject | Source | Rows |
| --- | --- | --- | --- |
| P0 | Re-ground; go-shared's plant tool present; the measurement script | Amendment A P0, port step struck | W2, W11, M1 |
| P1 | Extract the schema (2020-12, integer revision) | A P1 | S1 to S3, S4a, S5a, S7, W8 |
| P2 | The generator and the Go tables | A P2 | W5, G1 to G4, G6, G7 |
| P3 | The corpus | A P3 | S6, D5 (Go) |
| P4 | Dart: event types, plain generated code | A P4 | S4a (Dart), G5a, D1 to D4, D5 (Dart), D6, X5c, W9 |
| P5 | Dart: payload types, and the cache | A P5 | D1, D5 (payloads), C1 |
| P6 | Validation at the edges | A P6 | AV1, V2a, V3 to V5 |
| P7 | Negotiation | A P7 | N1 to N8, N10 to N13 |
| P8 | The keyed state | A P8, without K10 | W4, A1, K2, K7a, K8, X17m |
| P9 | `session_config` full-list replace | new (DN10) | W7, SC1 to SC12, SC14 |
| P10 | `session.state`, in-band keyframes, history `state` | A P9 | K1a, K3a, K3b, K4a, K5, K9, X16, E1 |
| P11 | The delta core | A P10 | X3, X4, X4a, X5a, X5b, X12 |
| P12 | Plan deltas on the wire | A P11 | X1, X2a, X6a, X7 to X11, X13, X15, X17, X18 |
| P13 | The other keyed types, and re-measurement | A P12 | X14, SC13 |
| P14 | Go: the `Event` carrier generated | new (DN6) | W10, GF1, GF2, GF3 |
| P15 | Go: protocol payload structs generated | new (DN6) | GF4 |
| P16 | Go: typed constructors; `acpagent` and the fake use them | new (DN6) | GF5 |
| P17 | Go: every other producer moves; no hand-built literals | new (DN6) | GF6 |
| P18 | `plan_path` in the daemon | new (DN8) | PP1 to PP10, PP12 |
| P19 | `plan_path` on the phone | new (DN8) | PP11 |

Amendment A's phase bodies P1 to P12 stand under their new numbers above; the body of Amendment A's P8 loses K10, and
P0's plant step is replaced as below.

### P0, amended

* Depends on the go-shared record that adds `scripts/plant.py` (being drafted; to be named here when it has a number).
* Exit, added to Amendment A's: `python3 <gitrepos>/go/go-shared/scripts/plant.py --help`, exit 0, and go-shared's own
  test of it, exit 0. If go-shared has no `scripts/plant.py` at P0's base, stop.

### P9. `session_config` full-list replace

* `config_options_full` in the schema and on `event.Event`; `ConfigOptionsPartial` (`json:"-"`) set only by the fake;
  the session manager merges a partial update into the keyed state and emits the full list with the marker;
  `emitConfigOptions` (`internal/provider/acpagent/session.go:2503`) stops dropping an empty list; the phone replaces on
  a marked frame and merges on an unmarked one; the generated fold's `x-mcr-op-unmarked`.
* Exit: `go test -count=1 -run 'TestSessionConfigAlwaysFullWithMarker|TestPartialConfigMergedIntoFullList|TestACPConfigUpdateIsComplete|TestFullListRemovesOption|TestEmptyFullListClears|TestSessionConfigMarkerIsAdditive|TestUnmarkedReadOfMarkedHistory|TestSessionConfigFold|TestCorpusFold|TestEventTypesAreDocumented' ./internal/...`,
  exit 0; from `apps/mobile`, `run-heavy -- flutter test test/session_config_replace_test.dart test/session_config_legacy_merge_test.dart test/unknown_key_tolerance_test.dart test/wire_corpus_test.dart test/transcript_cache_fixture_test.dart`,
  exit 0; E-pre; E-vet; E-test; E-race; E-gen; E-dart; E-rec; E-plant for each row.
* Docs: `docs/guides/protocol-v1.md` (`session_config`: the marker, replace, legacy merge, the empty list);
  `CHANGELOG.md`.

### P14. Go: the `Event` carrier generated

* `scripts/wiregen.py` emits `Event`, its sub-structs and `Bytes` into `internal/event/types_gen.go`; the hand-written
  definitions leave `event.go` and `retention.go`; S1 gives way to E-gen (GF2).
* Exit: `go test -count=1 -run 'TestGeneratedEventMatchesGoldens|TestBytesCountsEveryField' ./internal/event/ ./internal/wire/`,
  exit 0; E-gen; E-pre; E-vet; E-test; E-race; E-rec; E-plant for each row.
* Docs: `AGENTS.md` (event types are generated; edit the schema); `docs/architecture.md`; `CHANGELOG.md`.

### P15. Go: protocol payload structs generated

* The payload structs of `internal/protocol/messages.go` generated into `internal/protocol/types_gen.go`.
* Exit: `go test -count=1 -run TestGeneratedPayloadsMatchGoldens ./internal/protocol/`, exit 0; E-gen; E-pre; E-vet;
  E-test; E-race; E-rec; E-plant.

### P16. Go: typed constructors, first producers

* One generated constructor per event type; `internal/provider/acpagent` and `internal/provider/fake` build events only
  through them.
* Exit: `go test -count=1 -run TestConstructorsSetRequired ./internal/event/`, exit 0; E-gen; E-pre; E-vet; E-test;
  E-race; E-rec; E-plant.

### P17. Go: every other producer moves

* `codex`, `httpagent` (Kilo), `opencode`, the session manager and any other site build events through the
  constructors.
* Exit: `go test -count=1 -run TestNoHandBuiltEventLiterals ./internal/event/`, exit 0; E-gen; E-pre; E-vet; E-test;
  E-race; E-rec; E-plant.

### P18. `plan_path` in the daemon

* MADR AD23's lexical rules in `internal/provider/acpagent/plans.go`; `plan_path` and `plan_path_root` in the schema with
  `x-mcr-redact: display-path` and `x-mcr-bound: 512`; the generated redaction test.
* Exit: `go test -count=1 -run 'TestPlanPathDisplay|TestPlanPathIsLexical|TestDisplayPathsAreNotAbsolute|TestPlanPathIsAdditive|TestPlanPathRawNeverLogged' ./internal/...`,
  exit 0; the Windows cases, `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need windows -- go test -count=1 -run TestPlanPathDisplay ./internal/provider/acpagent/`,
  exit 0 and not a fallback to this Mac; E-gen; E-pre; E-vet; E-test; E-race; E-rec; E-plant for each row.
* Docs: `docs/guides/protocol-v1.md` (the `identified_plan` section: `plan_path`, `plan_path_root`, and that the raw path
  is never carried); `CHANGELOG.md`.

### P19. `plan_path` on the phone

* The display-path row with a copy action under a Markdown plan's title.
* Exit: from `apps/mobile`, `run-heavy -- flutter test test/plan_path_panel_test.dart`, exit 0; E-gen; E-dart; E-rec;
  E-plant.
* Docs: `apps/mobile/docs/` where the plan panels are described; `CHANGELOG.md`.

### Rollout and rollback, Amendment B

* P9 changes the legacy wire by one additive key on `session_config`, unnegotiated (the ruling). An old phone ignores
  it and merges as today; a new phone behind an old daemon sees no marker and merges as today (MADR AD21).
* P14 to P17 change no byte on the wire (GF1, GF4). P18 adds two keys an old phone ignores; P19 is phone-only.
* Rollback is a revert of the phase's commit. Reverting P9 leaves `history.json` files with marked frames, which the
  older code decodes without the marker (SC10).

### Execution record, Amendment B

None yet.

## Amendment C, 2026-11-29: phases P0 to P25 (proposed; record pass 4 approved, a delta check follows)

The MADR's Amendment C records the owner's ruling on the version (`seq`, row W12) and the delta check's findings. This
amendment splits Amendment B's P4, P12 and P17 and renumbers. Amendment A's shared exit commands stand, with
`make wiregen-check` replaced by its two halves: **E-gen-go** `make wiregen-check-go` and **E-gen-dart**
`make wiregen-check-dart`, each passing on exit 0 with a non-zero compared-file count in its output. E-gen, where a body
above names it, means both.

### The phase list

| Phase | Subject | From Amendment B | Rows |
| --- | --- | --- | --- |
| P0 | Re-ground on a base with 0249 committed and `event.go` clean; go-shared's plant tool; the measurement script | P0 | W2, W2a, W11, M1 |
| P1 | Extract the schema | P1 | S1 to S3, S4a, S4b, S5b (test half), S7, W8 |
| P2 | The generator, the Go tables, the split check in CI | P2 | W5, G1 to G4, G6a, G7, S5b (constant half) |
| P3 | The corpus | P3 | S6, D5 (Go) |
| P4 | Dart: generated types and both encoders, parity only | P4, part 1 | W9, D1 (events), D4, D6, N13a, X5c |
| P5 | Dart: swap the keyed-snapshot event classes | P4, part 2 | S4a and S4b (Dart), G5a, D2, D3, D5 (Dart, keyed) |
| P6 | Dart: swap the remaining event classes | P4, part 3 | D2, D5 (Dart, the rest) |
| P7 | Dart: payload types, and the cache | P5 | D1 (payloads), D5 (payloads), C1 |
| P8 | Validation at the edges | P6 | AV1, V2a, V3 to V5 |
| P8a | The relay's join-plane frames *(added 2026-12-01, MADR Amendment J; merged into P9 2026-12-05, MADR AD94)* | new | W16, RL1; validation per RQ1 |
| P9 | ~~Negotiation~~ Version match, `rev` and hash, the caps reader *(with P8a from 2026-12-05, MADR AD94; re-planned 2026-12-05, MADR Amendment AD)* | P7 | ~~N1a, N2 to N8, N10 to N12~~ NR1, ND1, CR1, case MM's rows; P8a's W16 to W19, RL1 to RL6 |
| P9r | Retire the compatibility code already built *(added 2026-12-05, MADR Amendment AD)* | new | CX1 to CX6, S1s, S7, GV3 |
| P10 | The keyed state, versions as `seq` | P8 | W4, W12, A1a, K2, K7a, K8, X17m, S8 *(K7a and S8 amended, case SD's rows added, 2026-12-05)* |
| P11 | `session_config` full-list replace | P9 | W7, SC1 to SC6, ~~SC7 to SC10,~~ SC11, SC12, SC5a, S9 *(SC7 to SC10 retired, the rest amended, 2026-12-05)* |
| P12 | `session.state`, in-band keyframes, history `state` | P10 | K1a, K3a, K3b, K4a, K5, K9, X16, E1 *(K4a amended: every page carries `state`, 2026-12-05)* |
| P13 | The delta core | P11 | X3, X4, X4a, X5a, X5b, X12 |
| P14 | Plan deltas: the daemon's encoding | P12, part 1 | X1, X2b, X7 to X9, ~~X10,~~ X11, X13a (Go), X15, X17, N10t *(X10 retired, X15 amended, 2026-12-05)* |
| P15 | Plan deltas: the phone's apply and heal | P12, part 2 | X6a, X13a (Dart), X18, ~~X19~~ *(retired 2026-12-05)* |
| P16 | The other keyed types, and re-measurement | P13 | X14, SC13 |
| P17 | Go: the `Event` carrier generated | P14 | W10, GF1, GF2, GF3 |
| P18 | Go: protocol payload structs generated | P15 | GF4 |
| P19 | Go: typed constructors; the fake uses them | P16, part 1 | GF5 |
| P20 | Go: `acpagent` (with `acptest`), `grok` and `opencode` move | P16, part 2 | GF6 (these packages) |
| P21 | Go: `codex` moves | P17, part 1 | GF6 (this package) |
| P22 | Go: `httpagent` and `kilo` move | P17, part 2 | GF6 (these packages) |
| P23 | Go: `session`, `chunkbuf` and `sessionutil` move; no literal remains | P17, part 3 | GF6 (all) |
| P24 | `plan_path` in the daemon | P18 | PP1 to PP9, ~~PP10,~~ PP8a, PP12, PP13, PP14 *(PP10 retired 2026-12-05)* |
| P25 | `plan_path` on the phone, the row built fresh | P19 | PP11 |

*(2026-12-06, a rule added at the request of `0246-MADR-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`, the owner's ruling "Every wire-breaking phase (Recommended)"; the MADR's note under AD98.)* Every phase, this plan's and any other record's, that changes `schema/mcremote-wire.schema.json` in a way an older build cannot read raises `SchemaRev` (the `$id`'s integer) in the same commit. **Cannot read** means, against the parent commit's schema: a def, a property, an enum value of a closed enum, a request or response type, or an `x-mcr-request` or `x-mcr-response` mapping removed or renamed; a property added to a `required` list; a property's `type` or `format` changed; `additionalProperties` narrowed. A new optional property, a new def, a new type, or a new value of an `x-open-enum` enum does not count. A change that keeps the shape but changes what a member means is named by the phase's reviewer, who records the judgment in the phase's entry. The check: `python3 scripts/wiregen.py --check-rev <the parent's schema>` (new), run in each phase's gates, fails when the hash changed, the change meets the list above, and `SchemaRev` did not rise; `scripts/wiregen_test.py` holds it, seen failing on a removed property with `rev` unchanged. *(2026-12-07, record pass 4 of 0246: the list also holds a value added to a closed enum (an enum without `x-open-enum`), which an older build refuses. The check is built by 0246's P1 (`0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`, its entry "Record pass 4, 2026-12-07"), the first of 0246's P1 and this plan's next phase to run under 0246's OPEN-5 ruling, with its test and plant there; this plan's later phases only run it.)* *(2026-12-08, 0246 P1 pass 2, the owner's ruling "Grow rule + check now (Recommended)": the list also holds a raised `x-mcr-bound`, an arm added to a closed `oneOf` (one without `x-mcr-open`), a `const` added or changed, an enum dropped from a closed enum, and `additionalProperties` narrowed from any value (absent or `true`) to a schema, each with its case in `scripts/wiregen_test.py`'s `RevRule.BREAKING`; `--check-rev` holds them.)* *(2026-12-07: built by 0246 P1, which runs before P9r (owner, 2026-12-07:
"Accept; P1 before P9r (Recommended)"); P9r and every later phase of this plan run it in their gates.)*

The literals per producer at this writing (`git grep -c 'event\.Event{'`, non-test files): `acpagent` 55 with
`acptest`, `grok` 2, `opencode` 3, `codex` 68, `httpagent` 22, `kilo` 32, `session` 18, `chunkbuf` 7, `sessionutil` 1,
the fake 14; `internal/ws` has none. `opencode`'s three ride with `acpagent`, whose ACP path they share, rather than
taking a phase of their own. `TestNoHandBuiltEventLiterals` takes the list of moved packages, and P20 to P23 each add
theirs; P23 empties the list of exceptions.

Phases P1, P3, P7, P8, P12, P13 and P16 to P18 keep their bodies and exits under their new numbers, with the rows above.
The rest change as follows.

### P0, amended again

* Exit, added: `git status --porcelain -- internal/event/event.go`, empty output (W2a); `git log --oneline -1 -- internal/event/event.go`
  names 0249's commit or a later one. Otherwise stop.

### P2, amended

* `make wiregen-check` becomes `wiregen-check-go` and `wiregen-check-dart`; the `go` job (`.github/workflows/ci.yml:42`,
  Go set up at `:91`) runs the first, and the `flutter` job (`:379`, Flutter set up at `:391`) the second (G6a).
  `plans.go` uses the generated plan bound (S5b).
* Exit: E-py (with `wiregen_test.py`'s zero-files case); E-gen-go; `go test -count=1 -run 'TestWorkflowRunsWiregenCheck|TestDeliveryKeywordMatchesIsControl|TestRetentionKeywordMatchesClassOf' ./internal/wire/`
  and `go test -count=1 -run TestBoundKeywordsMatchConstants ./internal/provider/acpagent/`, exit 0; E-pre; E-vet;
  E-test; E-race; E-rec; E-plant for each row.

### P4. Dart: generated types and both encoders, parity only

* `wire_gen.dart` with every event type, the hash encoder and the Go-wire-form encoder; no class swapped yet.
* Exit: from `apps/mobile`, `run-heavy -- flutter test test/wire_gen_parity_test.dart test/ws_compression_test.dart test/wire_corpus_test.dart`,
  exit 0; E-gen-dart; E-dart; E-rec; E-plant for each row.

### P5. Dart: swap the keyed-snapshot event classes

* `plan`, `identified_plan`, `session_config`, `available_commands`, `remote_commands`, `subagents`,
  `approval_summary`, `session_mode`, `collaboration_mode` behind `SessionEvent`; the generated batchable set.
* Exit: from `apps/mobile`, `run-heavy -- flutter test test/wire_gen_parity_test.dart test/wire_corpus_test.dart test/wire_tables_test.dart test/identified_plans_test.dart`,
  exit 0; E-gen-dart; E-dart; E-rec; E-plant for each row.

### P6. Dart: swap the remaining event classes

* Every other event class behind `SessionEvent`.
* Exit: from `apps/mobile`, `run-heavy -- flutter test test/wire_gen_parity_test.dart test/wire_corpus_test.dart`,
  exit 0; E-gen-dart; E-dart; E-rec; E-plant for each row.
* *(2026-12-01, MADR Amendment I, row DC1: P6 adds the phone's merge of `diagnostics_changed`, AD45.)*
  * Why P6 and not P5: P5 swaps only the keyed-snapshot classes, and `diagnostics_changed` is not keyed. Its class
    swaps here, so its new reducer rule lands with the class it reads.
  * The exit adds `test/diagnostics_changed_merge_test.dart` to the `flutter test` list, and E-plant for DC1.
  * Docs: `apps/mobile/docs/` where the diagnostics sheet is described, `docs/guides/protocol-v1.md`'s
    `diagnostics_changed` paragraph (a client now reloads an open report), and a `CHANGELOG.md` entry, because the
    app's behaviour changes.

### P9. Negotiation, amended

* N13 is replaced by N13a, which moved to P4. N1a's goldens are today's at this phase.
* Exit: Amendment A's P7 exit, without `TestRelayCarriesWireNegotiation`.

### P10. The keyed state, amended

* Versions are `seq` (AD26); `x-mcr-op-when` in the generated fold (S8).
* Exit, added to Amendment A's P8 exit: `go test -count=1 -run 'TestOpWhenFolds|TestCanonicalLineShape' ./internal/wire/`, exit 0.

### P11. `session_config`, amended

* AD28's nil rule and both early returns (`session.go:2504`, `:2541`); `x-mcr-go-only` for `ConfigOptionsPartial`
  (AD29); ~~N1a's golden for `session_config` gains `config_options_full`~~. *(2026-12-05: retired with N1a, MADR AD102; the
  marker itself is retired, AD107.)*
* Exit, added to Amendment B's P9 exit: `go test -count=1 -run 'TestNilConfigOptionsChangeNothing|TestWireSchemaMatchesGoTypes|TestNoWireOfferIsByteIdentical' ./internal/...`,
  exit 0; E-py (`wiregen_test.py`'s go-only case).

### P12, carry-forward note *(2026-12-09, MADR Amendment AL)*

* CL1's phone half, `WireState.clear` (`apps/mobile/lib/data/protocol/wire_state.dart`), has no production caller yet: nothing in the app folds a `WireState` until this phase. P12 builds the phone's `session.state` read and calls `clear` where the phone sees `/clear`, and re-runs `clear_keyframe_test.dart` and CL1's Dart plant against that call site.

### P14. Plan deltas: the daemon's encoding

* The per-connection choice of full frame or delta for `plan` and `identified_plan`, keyed by `seq`; register
  `delta.keyed`.
* Exit: `go test -count=1 -run 'TestFirstFramePerKeyIsKeyframe|TestPlanDeltaShape|TestDeltaFallsBackToFull|TestUnchangedSnapshotIsEmptyDelta|TestRemovalIsFullAndClearsKey|TestNoDeltaWithoutFeature|TestRingHoldsFullEventsUnderDeltas|TestEpochChangeResetsKeys|TestBroadcastFullSharedDeltaPerBase|TestDeltaNeedsHeldBase' ./internal/...`,
  exit 0; E-pre; E-vet; E-test; E-race; E-rec; E-plant for each row.

### P15. Plan deltas: the phone's apply and heal

* The phone's apply, the in-band heal and its rate bound, the epoch reset of held `seq`s, the rollback cycle.
* Exit: `go test -count=1 -run 'TestHealIsInBand|TestHealRateBound|TestRollbackUpgradeKeepsVersions' ./internal/...`,
  exit 0; from `apps/mobile`, `run-heavy -- flutter test test/delta_heal_test.dart test/epoch_drops_held_seq_test.dart test/rollback_keyframe_test.dart`,
  exit 0; E-pre; E-vet; E-test; E-race; E-dart; E-rec; E-plant for each row.
* Docs: `docs/guides/protocol-v2.md` (delta line, heal, fallbacks, epochs); `CHANGELOG.md`.

### P15, carry-forward note *(2026-12-09, MADR Amendment AL)*

* P15's apply and heal path folds the phone's `WireState` and resets it on an epoch change and on `/clear`. P15's exit includes a test that drives the production call site (not `WireState.clear` alone) and the CL1 Dart plant against it.

### P19 to P23. The producer moves

* P19: the constructors, and the fake. Exit: `go test -count=1 -run TestConstructorsSetRequired ./internal/event/` and
  `go test -count=1 ./internal/provider/fake/`, exit 0; E-gen-go; E-pre; E-vet; E-test; E-race; E-rec; E-plant.
* P20: `acpagent`, `acptest`, `grok`, `opencode`. Exit: `go test -count=1 -run TestNoHandBuiltEventLiterals ./internal/event/`
  and `go test -count=1 ./internal/provider/acpagent/... ./internal/provider/grok/... ./internal/provider/opencode/...`,
  exit 0; E-pre; E-vet; E-test; E-race; E-rec; E-plant.
* P21: `codex`. Exit: as P20 with `./internal/provider/codex/...`.
* P22: `httpagent`, `kilo`. Exit: as P20 with `./internal/provider/httpagent/... ./internal/provider/kilo/...`.
* P23: `session`, `chunkbuf`, `sessionutil`; the exception list is empty. Exit: as P20 with
  `./internal/session/... ./internal/chunkbuf/... ./internal/provider/sessionutil/...`.

### P24. `plan_path` in the daemon, amended

* AD30's base-name split on `/` and `\`, the drive-letter refusal, the relative and equal-to-`cwd`-or-home cases; N1a's
  `identified_plan` golden gains `plan_path` and `plan_path_root`.
* Exit: Amendment B's P18 exit, with the new cases inside `TestPlanPathDisplay`, and `TestNoWireOfferIsByteIdentical`.

### P25. `plan_path` on the phone, amended

* The display-path row is built fresh, since 0249 deletes the `file` panel row (MADR AD30).
* Exit: Amendment B's P19 exit.

### Rollout and rollback, Amendment C

* As Amendment B, renumbered: the unnegotiated additive keys arrive in P11 (`config_options_full`) and P24
  (`plan_path`, `plan_path_root`); P17 to P23 change no byte on the wire.
* Because versions are `seq`, a rollback that loses `state` loses no version: the next upgrade rebuilds the same ones
  from the events (X19).

### Amendment D, 2026-11-29

* P10 gains row CL1 (MADR Amendment D). Exit, added to P10's: `go test -count=1 -run TestClearEmptiesKeyedState ./internal/session/`, exit 0; from `apps/mobile`, `run-heavy -- flutter test test/clear_keyframe_test.dart`, exit 0; E-plant for CL1.
* X19's outcome wording is corrected in the MADR; P15's exit is unchanged.

### Execution record, Amendment C

#### 2026-12-01: build started; P0 pass 1 (re-ground), stopped before P1 for the owner's rulings

The owner's ruling, quoted exactly: "yes, start 0251". The MADR is `accepted` (Amendment D: "Approve; build after 0249
commits (Recommended)"), and this plan is approved under the same ruling (the header above). The plan is now
`in-progress`. No code has been written. Before any code, the build needs the records committed on their own, and the
owner's rulings on the open cases below.

**Re-ground at `cee7de74` (`master`).** Every cited line was checked by a scratch script (not committed): for each
citation, it looked for a known substring inside the cited range and printed where the substring is now if it was
not there. 62 citations were checked and 13 were reported out of range. Read by hand, 5 of the 13 were real moves
and 8 were false alarms where the substring did not match. Every finding is recorded in the MADR's Amendment E.

* W2: `git grep -n PlanKindFile -- internal` exit 1; `git grep -n PlanURI -- internal` exit 1.
* W2a: `git status --porcelain -- internal/event/event.go` prints nothing; `git log --oneline -1 -- internal/event/event.go`
  prints `e76732ba chore(deps): move sibling library pins to current releases` (tagged v0.27.0).
* W11: go-shared `scripts/plant.py` is present at `9b49120`, built through go-shared 0004-PLAN P1b. It refuses
  command plants (P2a) and race or host plants (P2b), so P0's exit runs `--self-test` and not `--full`.
* Phase bodies that name moved lines: P2's `ci.yml:379` reads `:384`, and `:391` reads `:395-399`. Any corpus seed
  from a gobble capture uses `internal/provider/gobble/testdata/wire/0.12.0/frames.jsonl` (0.4.0 was removed by 0249).
* Host facts on 2026-12-01: this Mac's `python3` is 3.14 and its `/usr/bin/python3` is 3.9.6. Flutter is 3.47.9 with
  Dart 3.13.7, which matches `ci.yml:33`'s `FLUTTER_VERSION`. Go is 1.27.4, which matches `go.mod:3`. CI's `make
  test-scripts` uses "the runner's own python3" on `ubuntu-latest` (`ci.yml:179-183`). `make ci-windows` runs no
  Python (`scripts/ci-windows-local.ps1`).

**P0 is blocked (P0 says "stop and ask").** The 0250 report's scratch copy of `measure_wire.py`
(`<scratch>/mcr-plans/`, 0250 §7) is gone. A bounded search of the temporary directories and the agent data directory
did not find it. Case P0-1 below asks what to do.

#### 2026-12-01: missing-cases review of P0 to P2 (open; owner rulings needed before P1)

Each case below is a condition that P0's, P1's or P2's text implies but no row, test or plant covers, a test that
could pass with its rule removed, or a host assumption. Each offers three options, recommended first, with the cost
of each. A ruled case becomes a MADR row and goes into its phase's exit.

* **P0-1. `measure_wire.py` is gone (row M1).** (1) Move M1 to P16, where the re-measurement uses it, and rebuild the
  script there from 0250 §4.5's method, taking M1's fixture totals from that section. P1 to P15 do not need the script.
  (2) Rebuild it now in P0. This delays P1 by one script and its test. (3) Drop M1 and record P16's numbers by hand.
  This loses a checked total.
* **P1-1. S1's "every protocol payload type" has no list to check against.** `internal/protocol/messages.go` has 84
  `…Payload` structs, and nothing maps an envelope type (`:63-…`) to its payload. A list typed into the test passes when
  someone adds a payload. (1) A `go/ast` scan of `internal/protocol` for every exported `…Payload` struct and every type
  each one reaches, including types from other packages such as `provider.QuestionAnswers`. Each needs a schema
  definition. Plant: add an unlisted payload struct. Cost: one scan helper. (2) A type-to-payload registry in
  `messages.go`. This is production code in a phase that promises no wire change. (3) A hand list in the test, with a
  doc comment. This is the vacuous form.
* **P1-2. The Go types use shapes outside D4's subset.** They are `json.RawMessage` (`messages.go:184`, `:1306`),
  string-keyed maps (`:195`, `:314`, `:504`, `:617`, `:868`, `:917`), nullable map values (`map[string]*string`,
  `:546`), `time.Time`, `omitzero` beside `omitempty` (`event.go:738`), and `QuestionRespondPayload`'s custom
  `UnmarshalJSON`, which also accepts the pre-0109 ordered array (`messages.go:1333`). That last one is a `oneOf` with
  no `const` discriminator. (1) Name each shape in the subset: an any-JSON value as `x-mcr-raw`, maps as
  `additionalProperties`, `["string","null"]` values, `format: date-time`, and an `x-mcr-omit: empty|zero` keyword that S1
  checks per field. The legacy answers shape gets an explicit `x-mcr-legacy` `oneOf`. Each shape gets an S1 case and a
  G2 refusal case for its malformed form. Cost: about six keywords and twelve cases across P1 and P2. (2) Leave these
  payloads out of the schema for now. S1 is then not "every", and AV1 cannot see them. (3) Change the Go types to fit
  the subset. This changes the wire, against W1 and N1a.
* **P1-3. Per-variant fields have no oracle in P1.** `Event` is one flat struct, so S1 can check only the union of its
  fields. A variant with a wrong field or a wrong `required` passes until S6 in P3. (1) Mark P1's variants closed with an
  empty `required`. S6 in P3 is the oracle, with an added plant that drops a field a golden uses from its variant.
  Cost: the variants stay unchecked for two phases. (2) Pull S6's goldens check into P1. Cost: P3's row moves, and P1
  grows. (3) Rely on GF5 (P19). That leaves the variants unchecked for 18 phases.
* **P1-4. G4 has no freeze file.** Amendment A's P1 body dropped the original step "freeze today's delivery and
  retention answers as `testdata/wire-semantics-p1.json`". Once P2 points `IsControl` and `ClassOf` at tables generated
  from the schema, S2 and S3 compare the schema with itself, and they pass with any rule removed. (1) In P1, a test
  writes the freeze from the live switches when run with `-update`, and otherwise fails unless the freeze equals the
  switches. In P2, the schema and the generated tables are both compared with the freeze. P2's plant: flip one entry in
  the schema and regenerate. Cost: one file and one test. (2) P2 keeps the old switches as test-only copies, which
  means two copies of the switches. (3) Rely on `wiregen-check`. That catches drift between the schema and the
  generated output, but not a wrong schema.
* **P2-1. Unknown types have no row.** `IsControl` defaults to `false` (`event.go:271-272`), and `ClassOf` defaults to
  `ClassTelemetry` (`retention.go:116`). (1) A new row G4u: a type outside `Types()` gets `false` and telemetry from the
  generated tables. Plant: make the lookup default to control. Cost: one test. (2) Fold the case into S2 and S3 as a
  synthetic type. (3) Mark it out of scope. Today's default would then be unpinned.
* **P2-2. `TestClassOfIsExhaustive` breaks in P2.** It scans `ClassOf`'s switch source for every declared constant
  (`retention_test.go:78`). After P2, `ClassOf`'s body is a table read and the test fails, yet G4 lists it as existing
  and passing. (1) Point the scan at the generated table in `semantics_gen.go` and at the schema's variants, so it keeps
  its meaning (a new unclassified type fails). Plant: drop one type's `x-mcr-retention`. Cost: rewrite one test. (2)
  Make the generator emit switches, so the scan's target only moves file. (3) Replace the scan with S3 against the P1-4
  freeze. This needs P1-4's option 1.
* **P1-5. S4a's Go half has no Go oracle.** The reducer rules live in Dart (`transcript_reducer.dart`) and in the guide,
  so a Go test can only compare the schema with a literal it holds. (1) A committed `testdata/wire-ops.json`, each entry
  citing its reducer or guide line. The Go half checks the schema against it in P1, and P5's Dart half checks the
  reducer against the same file. Cost: one file. (2) The Go test parses the guide's merge sentences. That is brittle.
  (3) Drop the Go half, leaving S4a unpinned until P5.
* **P2-3. S5b's constant half is a tautology.** Once `plans.go` uses the generated constant, comparing the schema's
  bound with `maxPlanContent` repeats G1, and the plant "change `maxPlanContent` by one" no longer exists. (1) Make S5b
  behavioural: the test reads the bound from the schema JSON and asserts that `capPlanContent` keeps exactly the bound
  and cuts the bound plus one. Plant: `plans.go` keeps a private literal that is one too high. Cost: one test. (2) A
  `go/ast` check that `plans.go` references the generated constant. That checks structure, not behaviour. (3) Keep the
  test as written, which is vacuous after P2.
* **P2-4. G6a's Dart half compares nothing in P2.** No Dart output exists until P4, and G6a fails a zero count, so
  `wiregen-check-dart` in the `flutter` job fails from P2. (1) P2 adds only the Go half. The Dart half, its CI step and
  `TestWorkflowRunsWiregenCheck`'s `flutter` case arrive in P4, which is G6a split by phase. Cost: none. (2) P2
  generates one Dart file now (the semantic tables), which pulls part of P4 and P5 forward. (3) Allow a zero count until
  P4 behind a flag. That loosens the check.
* **P2-5. The `flutter` job runs in `apps/mobile`, and the workflow test can pass vacuously.** The job's
  `defaults.run.working-directory` is `apps/mobile` (`ci.yml:388-390`), where `make` finds no Makefile. A substring
  check on `ci.yml` also passes on a commented-out step. (1) The step sets `working-directory: .`. The test parses
  `ci.yml` with `go.yaml.in/yaml/v3` (already required, `go.mod:22`) and asserts the step's job, its effective directory
  and its `run`. Plants: move the step to the wrong job; drop the `working-directory`. Cost: one parser use. (2) The step
  runs `make -C ../.. wiregen-check-dart`, with the same parsed test. (3) A substring test. That is the vacuous form.
* **P2-6. Python version on the hosts that run `make test-scripts`.** `wiregen` is 3.12 (AD3), but `make test-scripts`
  (`Makefile:682-683`) imports every `scripts/*_test.py` under the first `python3` on `PATH`. On this Mac that is 3.14,
  but stock macOS has 3.9.6. On CI it is the runner's (`ubuntu-latest`). On the Linux machine (`make preflight`) it is
  not yet checked, and the Windows laptop runs none. Below 3.12, 3.12-only syntax fails at import, and the run fails
  without naming the floor. (1) `wiregen_test.py` stays parseable on 3.9. Below 3.12, it fails one named test, "wiregen
  needs Python 3.12; this is 3.x", without importing `wiregen`, so there is no skip. `wiregen.py` refuses with exit 2
  like `plant.py`. P2's exit records each gate host's `python3 --version`. Plant: lower the version check. Cost: small,
  and a 3.9 host fails loudly. (2) Raise `AGENTS.md`'s floor to 3.12 for every script. That is broader than this record.
  (3) The Makefile runs `wiregen_test.py` under an explicit `python3.12` or later and fails when there is none.
  *(2026-12-01, the owner's correction: the premise is wrong. `python3` is 3.14 on this Mac, on the Linux machine and
  on the Windows laptop; the 3.9.6 interpreter is only `/usr/bin/python3` here, and nothing runs it. See the deviation
  entry below.)*
* **P2-7. G1 can pass with output that depends on the hash seed.** Two runs in one process share `PYTHONHASHSEED`, so
  output that iterates a set of strings looks deterministic. `python3 -I` ignores `PYTHONHASHSEED` (it implies `-E`).
  (1) G1 runs the generator as two subprocesses with `PYTHONHASHSEED` set to 1 and to 2 (not `-I`), and once with
  `-I`, and compares the bytes. Plant: emit the definitions in set order. Cost: one test. (2) One subprocess run
  compared with the committed output, which may miss the bug. (3) An in-process run twice, which is vacuous for this bug.
* **P2-8. Line endings and the formatter version on other hosts.** `eol=lf` binds at checkout, so a stale Windows tree
  can hold CRLF (`retention_test.go`'s comment; MADR 0147 F8). Generated Go is formatted by the host's `gofmt`. (1)
  `wiregen-check` fails on a CR with "CRLF in <file>: re-checkout", without normalising, and refuses when `go version`
  differs from `go.mod`'s `go` line in major or minor. Go tests read the schema and `ci.yml` through parsers. The Windows
  laptop's gates (`make ci-windows`) run the Go tests only, and the record says so. Cost: two checks. (2) Normalise CRLF
  before comparing. That hides a committed CRLF. (3) Add `wiregen-check` to `make ci-windows`. That needs Python on
  Windows, which no gate there has.
* **P2-9. P2's Python plants cannot run on go-shared's tool yet.** G1, G2, G3, G7 and G6a's zero-files case are
  `wiregen_test.py` tests. `plant.py` at `9b49120` refuses command plants until go-shared 0004-PLAN P2a. (1) P2's plant
  step waits for go-shared P2a. P1's Go plants are unaffected. Cost: P2's exit waits on another stream. (2) Run the
  Python plants by hand on a scratch clone, each diff and failing line recorded here. This is an exception to AD24 and
  needs the owner's ruling. (3) Wrap each Python row in a Go test that runs `python3`. That adds Go tests that only
  shell out.

#### Deviation entry, 2026-12-01: the fifteen cases ruled; P0, P1, P2, P3, P4 and P16 amended

The records were committed at `027c89af`. The owner ruled on every case, one by one. The rulings are quoted exactly
in the MADR's Amendment F, which adds decisions AD35 to AD42 and rows M1a, S1p, S1s, S1v, S6v, G4f, S4o, G4u, G4x,
S5c, G6d, G6w, G2s, PY1, G1s, G8, G8w and W13. Host facts, re-verified on 2026-12-01: `python3 --version` printed
`Python 3.14.10`, and `go version` printed go1.27.4, on this Mac, on the Linux machine and on the Windows laptop.

| Phase | Change | Files added to the phase |
| --- | --- | --- |
| P0 | ~~M1~~ moves to P16 (M1a). Rows: W2, W2a, W11. | none |
| P1 | Adds S1p, S1s, S1v, G4f and S4o. S2's and S3's plants become schema edits (AD42). Exit adds `TestWireSchemaCoversEveryPayload`, `TestWireSchemaVariantsAreClosed`, `TestSemanticsFreezeMatchesSwitches` and `TestWireOpsCitationsHold` to the `-run` list. | `testdata/wire-semantics-p1.json`, `testdata/wire-ops.json` |
| P2 | Adds G4u, G4x, S5c, G6w (`go` job), G2s, PY1, G1s, G8, G8w and W13. G6a's Dart half moves to P4 (G6d). The exit's plant step for the Python rows waits for go-shared 0004-PLAN P2a (W13). | `scripts/ci-windows-local.ps1` |
| P3 | Adds S6v. | none |
| P4 | Adds G6d and G6w (the `flutter` step, `working-directory: '.'`). | `.github/workflows/ci.yml` |
| P16 | Adds M1a: rebuild `scripts/measure_wire.py` and its test, then re-measure. | `scripts/measure_wire.py`, `scripts/measure_wire_test.py` |

P1's exit command is now `go test -count=1 -run 'TestWireSchemaMatchesGoTypes|TestWireSchemaCoversEveryPayload|TestWireSchemaVariantsAreClosed|TestDeliveryKeywordMatchesIsControl|TestRetentionKeywordMatchesClassOf|TestSemanticsFreezeMatchesSwitches|TestOpKeywordsMatchTheReducers|TestWireOpsCitationsHold|TestOpenEnumsAreAgentRelayed' ./internal/wire/`
and `go test -count=1 -run TestBoundKeywordsMatchConstants ./internal/provider/acpagent/`, with E-pre, E-vet and
E-rec. The heavy gates are named by the coordinator's brief:
`~/.agents/skills/available-dev-hosts/scripts/run-heavy -- make preflight` on this Mac,
`run-on-host --need linux --race -- make preflight`, and `run-on-host --need windows --race -- make ci-windows`, one
run per host. E-plant runs go-shared's `scripts/plant.py` at `9b49120` from its sibling checkout.

#### P0 pass 1, 2026-12-01 (without M1)

* W2 and W2a were already recorded above. Exit 1 for both `git grep` calls; `event.go` is clean at `e76732ba`.
* W11: `python3 <go-shared>/scripts/plant.py --help` exit 0. `plant.py --self-test` through `run-heavy` exit 0:
  "126 checks, 126 passed, 0 failed" over 243 case runs, in 190.8 s.
* E-py: `make test-scripts` exit 0 (`Ran 57 tests`, `OK`).

#### P1 pass 1, 2026-12-01: stopped on a shape outside AD36

**Red first.** `internal/wire/schema_test.go`, `internal/wire/semantics_test.go` and
`internal/provider/acpagent/bound_test.go` were written before any schema existed. `go test -count=1 ./internal/wire/`
exited 1, with all nine tests failing because `schema/mcremote-wire.schema.json` did not exist (a `t.Fatalf` on the
read, not a build error). `TestBoundKeywordsMatchConstants` exited 1 the same way.

**Built so far.**

* `testdata/wire-semantics-p1.json` was written with `-update-freeze` from the live `IsControl` and `ClassOf`.
* `schema/mcremote-wire.schema.json` holds 183 `$defs`: 144 extracted structs, 38 variants and the union. A scratch
  authoring script, not committed, drafted it from the extractor's output.
* Each variant's properties are the envelope plus the fields its producers set. A scratch `go/ast` scan of the
  composite literals found those fields, with additions from the reducer for fields set outside a literal. S6 checks
  the result in P3 (AD37).
* `testdata/wire-ops.json` cites the reducer for 36 types. It cites `sessions_screen.dart:203` for `session_title`,
  and `event.go:87` for `diagnostics_changed`, which no phone reducer handles and which is recorded as `point`.

**Stopped: a shape outside the rows.** `TestWireSchemaMatchesGoTypes` fails on one line, and every other P1 test
passes:

```text
schema_test.go:414: [S1s] provider.TerminalOutput.data: []byte encodes as base64, a shape the schema does not name
```

`provider.TerminalOutput` (`internal/provider/provider.go:1183-1189`) has `Data []byte` with the tag `json:"data"`.
It reaches the wire through `protocol.CodexExecutionReadResultPayload`'s `output` field (`messages.go:529`) and
`protocol.CodexTerminalOutputPayload` (`:591`). `encoding/json` writes a `[]byte` as a base64 string. AD36's list
names no such shape, and the brief says to stop on anything new outside the rows. The options, recommended first:

1. Name it as AD36 names the others: `{"type": "string", "contentEncoding": "base64"}`, which is standard 2020-12. Add
   an S1s case, a G2s refusal case for a malformed form, and the plant "change `Data` to `string`". Cost: one keyword
   and two cases.
2. Leave `TerminalOutput` out of the schema with an exclusion that S1 names. Cost: the Codex terminal payloads go
   unvalidated, and AV1 cannot see them.
3. Change `Data` to a `string` field. This changes the wire, against W1 and N1a.

Not yet run, pending the ruling: the plants, E-pre, E-vet, the three heavy gates, the docs rows and the review.

#### Deviation entry, 2026-12-01: option 1 ruled (MADR Amendment G)

The owner ruled, quoted exactly: "Name it as a base64 string (Recommended)". This added rows S1b (P1) and G2b (P2).
`[]byte` now extracts as `{"type": "string", "contentEncoding": "base64"}`, and `contentEncoding` is a structural
keyword for S1. Red: with the extractor changed and the schema not yet changed, `TestWireSchemaMatchesGoTypes`
failed with `$defs.provider.TerminalOutput.properties.data is {}, Go says {"contentEncoding":"base64","type":"string"}`.

#### P1 pass 2, 2026-12-01

**Plant tags.** go-shared's `plant.py` counts a failure tagged with another row against a plant. So the two tests that
serve several rows leave their failures untagged: `TestWireSchemaMatchesGoTypes` (S1, S1s, S1b, W8) and
`TestOpKeywordsMatchTheReducers` (S4a, S4b, S4o). Single-row tests keep their `[row]` tags.

**Plants, before the review.** `plant.py` at go-shared `9b49120` reported "plants: 14 run, 14 caught, 0 not
caught", one plant for each P1 row.

**The review.** One `code-reviewer` pass returned FIX REQUIRED: 0 Blocker, 5 Important, 4 Minor. It was handled as
follows; the record-level detail is in the MADR's Amendment H.

* **Fixed in its row.**
  * `agent_session_id` was added to every variant (AD37's assignment).
  * S7's closed half: the envelope `type` and the error `code` are closed enums, checked against their Go registries.
  * S1v compares every structural keyword of an inline property.
  * A single-value type assertion in S7 that could panic.
  * G4f's flag name.
  * This execution record.
* **Not a finding.** The `tool_kind` enum already lists all ten values.
* **Put to the owner.** Two cases, P1-6 and P1-7, below.
* **No entry.** `CHANGELOG.md` gets none: by its own rule an entry is "a change a user, operator or the app can see",
  and P1 changes no byte and no behaviour.

**Plants, after the fixes.** The run reported "plants: 25 run, 25 caught, 0 not caught". The plants and their failing
lines:

| Row | Plant | Failing line |
| --- | --- | --- |
| S1 | `native_part_id` tag renamed | `$defs.event.Event.properties.native_part is missing` |
| S1 | stale def added | `$defs.event.Bogus describes no Go type that a root reaches` |
| S1 | `event.Event` opened | `$defs.event.Event is {"additionalProperties":true,…} outside its properties` |
| S1s | `omitzero` to `omitempty` | `…retry_at is {…"x-mcr-omit":"zero"}, Go says {…"x-mcr-omit":"empty"}` |
| S1s | `,string` tag option | `event.Event.limit_window_minutes: tag option "string" has no schema shape` |
| S1s | `CodexPayload.MarshalJSON` renamed | `event.CodexPayload is in customJSON but has no MarshalJSON or UnmarshalJSON any more` |
| S1s | `x-mcr-legacy` renamed | `$defs.protocol.QuestionRespondPayload accepts a legacy shape (customJSON) but no property carries x-mcr-legacy` |
| S1b | `Data` to `string` | `…TerminalOutput.properties.data is {"contentEncoding":"base64","type":"string"}, Go says {"type":"string"}` |
| W8 | `$schema` to draft-07 | `$schema is http://json-schema.org/draft-07/schema#, want …2020-12/schema` |
| S1p | `ProbePayload` added | `[S1p] protocol.ProbePayload is a payload struct missing from protocolRoots` |
| S1v | foreign property | `[S1v] $defs.variant.plan.properties.bogus_field is not a property of event.Event` |
| S1v | `required` added | `[S1v] $defs.variant.plan has a required list before P3` |
| S1v | inline `x-mcr-omit` dropped | `[S1v] …plan_kind is {"type":"string"} outside its enum, event.Event says {…"x-mcr-omit":"empty"}` |
| S2 | `identified_plan` delivery flipped | `[S2] identified_plan: x-mcr-delivery is "droppable", IsControl says "control"` |
| S3 | `plan` retention moved | `[S3] plan: x-mcr-retention is "telemetry", ClassOf says "progress"` |
| G4f | freeze entry flipped | `[G4f] …: plan is {Delivery:droppable …}, the switches say {Delivery:control …}` |
| S4a | op to `upsert` | `identified_plan: x-mcr-op is "upsert", the oracle says "replace" (…:1153)` |
| S4a | key to `id` | `identified_plan: x-mcr-key is "id", the oracle says "plan_id" (…:1153)` |
| S4b | `collaboration_mode` to `set` | `collaboration_mode: x-mcr-op is "set", the oracle says "upsert" (…:166)` |
| S4o | cite moved by ten | `[S4o] plan: …transcript_reducer.dart:82 does not hold "ev.type == 'plan'"` |
| S4o | cited file missing | `[S4o] session_status: open …transcript_reducer_gone.dart: no such file or directory` |
| S5b | `maxPlanContent` plus one | `[S5b] the schema bounds plan_content at 32768 bytes, maxPlanContent is 32769` |
| S7 | `plan_kind` closed | `[S7] open enums are …` |
| S7 | envelope `type` opened | `[S7] open enums are …` |
| S7 | error code dropped | `[S7] $defs/protocol.ErrorPayload/properties/code lacks "bad_json", which Go declares` |

**Branch audit.** Every branch the P1 tests add is either reached by one of the plants above, by the red runs, or by
the `-update-freeze` run (G4f's rewrite branch), or it is a guard that fails loudly on a broken input and has no plant.
The guards are:

* the JSON parse and missing-`$defs`, union, `oneOf`, arm and duplicate-arm checks;
* the extractor's non-string map key, anonymous struct, unhandled kind and duplicate key;
* embedded-struct promotion. No reached type embeds a struct, so it is a refusal and not a promotion;
* the scan floors (fewer than 20 payloads, or fewer than 20 envelope types) and parse errors;
* S1v's not-an-object, wrong-`$ref` and wrong-`const` checks;
* G4f's missing and extra entries;
* S4a's missing entry, unknown op and extra oracle entry;
* S4o's malformed cite and out-of-range line;
* S7's enum without `x-mcr-open`, union not open, unexpected closed enum, and a value Go does not declare.

**Exit.**

* The P1 exit command: 9 of 9 tests pass, and `TestBoundKeywordsMatchConstants` passes.
* E-pre: `go-precheck: 3 file(s) clean (gofmt, golangci-lint, govulncheck)`.
* E-vet: `go build ./...`, `go vet ./...` and `make vet-tags` exit 0.
* `make check-records` exit 0.

**Gates, after the fixes, one run per host.**

* `run-heavy -- make preflight` on this Mac exit 0 ("preflight passed").
* `run-on-host --need linux --race -- make preflight` exit 0, on the Linux machine with `go test -race`.
* `run-on-host --need windows --race -- make ci-windows` exit 0 ("ALL SELECTED CHECKS PASSED").

`make ci-windows` runs `go test ./...` without `-race` (its A6 step). The first Linux run, before the fixes, exited 2
on "no space left on device" in that host's Go build cache. The host was not cleaned by this build; it had space again
when the second run started.

**Docs rows.**

* `docs/architecture.md` — fixed: a paragraph on the schema under Protocol, and `schema/` and `testdata/` in the
  repository map.
* `docs/guides/protocol-v1.md` — fixed: a pointer to the schema under the transport notes.
* `CHANGELOG.md` — no entry (see above).

**Open cases for the owner (P1's review).** Neither blocks P1's rows. Each would add a row.

* **P1-6. Nullable slices, maps and pointers.** `encoding/json` writes `null` for a nil slice, map or pointer field
  whose tag has no `omitempty`. One example is `CodexSurfaceCaps.operations` (`internal/protocol/messages.go:225`);
  the review counted 20 such properties. The schema types each one as non-null. AD36 decided `null` only for
  `map[string]*string` values. P3's corpus validation and P8's validators will meet this.
  1. Name it: such a field is `"type": [<type>, "null"]` when its Go type can be nil and the tag has no `omitempty`.
     Add an S1s case and a plant. Cost: one rule in the extractor.
  2. Treat `null` as absent at validation time, with the schema unchanged. Cost: validation then differs from the
     schema.
  3. Make the Go encoders never write `null`. This changes the wire.
* **P1-7. `diagnostics_changed`'s op.** It is recorded as `point`, but 0252 §5.3 defines `point` as "a one-off
  transcript row, not merged". This event is a marker with no payload, and no phone reducer handles it. The review
  agreed that `point` is wrong in meaning.
  1. An AD2 exception row: `point` here means "not merged, no row; the phone ignores it". Cite
     `docs/guides/protocol-v1.md`'s `diagnostics_changed` paragraph, and have P5's Dart half assert that the reducer
     ignores the type. Cost: one row.
  2. An eighth op, `signal`. Cost: a new value in AD2's vocabulary.
  3. `set`. There is no state to set.
* **Variant method (S6v).** The review judged the scan sound for P1 once `agent_session_id` was added. Fields that no
  producer sets (`native_part_id` and `replace` on the chunk types, and native ids on `transcript_remove`) are allowed,
  because no variant has `required`. S6v checks only for missing fields.

#### Deviation entry, 2026-12-01: P1-6, P1-7 and the changelog ruled (MADR Amendment I); P1 pass 3

* **P1-6.** Row S1n joins P1 (AD44).
* **P1-7.** Row DC1 joins P6 (AD45); the note is under P6's body.
* **The changelog.** Row W14 strikes `CHANGELOG.md` from P1's docs line.
* **Known limitation (go-shared follow-up, logged by the coordinator).** go-shared's `plant.py` at `9b49120` counts a
  failure tagged with one row against a plant for another. So `TestWireSchemaMatchesGoTypes` (S1, S1s, S1b, S1n, W8)
  and `TestOpKeywordsMatchTheReducers` (S4a, S4b, S4o) leave their failures untagged, and for them a plant shows only
  that the test caught the break, not which row's check did. This build does not work around it any further.

#### P1 pass 3, 2026-12-01 (S1n)

**Red first.** With the AD44 rule added to the extractor and the schema not yet changed, `TestWireSchemaMatchesGoTypes`
failed on 22 properties. One of them was `$defs.protocol.DevicesListResultPayload.properties.devices has type "array";
the frame {"devices":null} needs null`. After the 22 were widened to `[T, "null"]`, the package passes.

**The 24 nil-able fields with no `omitempty`.**

* Two are `json.RawMessage` (`PermissionReceiptRequestPayload.statement`, `receipt.Statement.predicate`). They are
  already any JSON value, so they are unchanged.
* The other 22 are typed nullable, because the rule follows the Go type.

**Which of the 22 can really encode as `null` today.** A read-only audit of every producer path answered this, and
this record spot-checked three of its citations. 13 can: the field is left nil on a reachable path, cited by file:line.

* `AgentSessionsResultPayload.sessions`, through Codex's empty thread list.
* `CodexSurfaceCaps.operations`, through `codex/capabilities.go`'s nil returns.
* `DevicesListResultPayload.devices`, through the zero payload at `ws/server.go:1656`.
* `ModelsResultPayload.options`, through a nil catalog.
* `ReceiptsListResultPayload.entries`, when receipts are off.
* `WorkspaceSearchResultPayload.matches`, through OpenCode with zero matches.
* `NativeThreadPage.threads`.
* `Project.roots`.
* `ProjectPage.projects`.
* `TerminalOutput.data`, through `append([]byte(nil), …)` on an empty chunk, at `codex/execution.go:111`.
* `ThreadDeletePreview.descendant_ids`.
* `ThreadSectionPage.sections`.
* `ChainLink.prev_sha256`, on a device's first receipt, by design.

9 cannot today, because every builder sets them non-nil:

* `ProjectsResultPayload.projects`. No provider serves it yet.
* `ProvidersResultPayload.providers`.
* `ResumedPayload.sessions`.
* `SessionHistoryResultPayload.events`.
* `SessionListResultPayload.sessions`.
* `SessionPendingAsksResultPayload.events`.
* `WorkspaceListResultPayload.entries`.
* `ResourceDescriptor.digest`, unless a stored receipt line was edited by hand.
* `Statement.subject`, with the same exception.

The schema still types these 9 nullable. AD44 follows the Go type, because extraction cannot see the producers. So
for these 9 the schema admits `null` where today's daemon never sends it. This is recorded for the owner, because the
ruling's option text says "matches today's wire exactly".

**Plants.** `plant.py` at go-shared `9b49120` reported "plants: 26 run, 26 caught, 0 not caught": pass 2's 25, plus
S1n. S1n's failing line was `$defs.protocol.DevicesListResultPayload.properties.devices is
{"items":…,"type":"array"}, Go says {…"type":["array","null"]}`.

**Exit.** E-pre printed `go-precheck: 3 file(s) clean (gofmt, golangci-lint, govulncheck)`, and `go vet ./...` exited
0.

**Gates, one run per host, all exit 0.**

* `run-heavy -- make preflight` on this Mac: "preflight passed".
* `run-on-host --need linux --race -- make preflight`: "preflight passed", with `go test -race`.
* `run-on-host --need windows --race -- make ci-windows`: "ALL SELECTED CHECKS PASSED".

**Delta review (`code-reviewer`).** FIX REQUIRED: 0 Blocker, 2 Important, 4 Minor. The code was judged correct and
sufficient.

* Its own probe marshalled every reached struct's zero value. 24 properties encode `null`: 22 are typed nullable and
  2 are `x-mcr-raw`. There were no mismatches in either direction.
* **Important, fixed in the record.**
  * DC1's check before P6. At P5, S4a's Dart half asserts today's rule: the reducer leaves the transcript unchanged.
    P6 switches the assertion to DC1 and re-cites the entry.
  * DC1's sheet plant and its negative cases (another session's frame; an equal or lower `seq`).
* **Minor, fixed.** The `codex` cite in Amendment H.
* **Left open, outside the rows, for the owner or coordinator.** Each would change code after the gates:
  * The extractor skips an unexported embedded struct before its refusal can run (`schema_test.go:316` runs before
    `:324`). No such struct is reached today.
  * A nil slice inside a map value encodes `null`, and AD44 does not cover it. The only reached instance is the
    inbound `provider.QuestionAnswers`.
  * S1v's doc comment still says "the same JSON type".
* **The reviewer's question.** The relay's own control frames (`internal/relay/protocol.go:19-29`) are outside the
  closed envelope `type` enum. Are they in this schema's scope?

#### Deviation entry, 2026-12-01: two more rulings (MADR Amendment J); P1 built, awaiting commit

**Rulings.** "Keep typing by Go type (Recommended)" (row W15) and "In scope, added in a later phase" (row W16).

**P8a. The relay's join-plane frames (new phase, after P8).**

* Why after P8:
  * It needs P2's generator and P3's corpus. The `relay.*` defs and the join plane's closed `type` enum must go through
    the same generated tables and checks as the protocol defs, and the corpus gains join-plane frames.
  * Whether mcrelay validates join-plane frames at run time (RQ1) can only be built on P8's validation behaviour
    (AD6).
  * No earlier phase needs the relay frames, and no later phase depends on them, so P8a delays nothing.
* Body: extend S1's extraction roots and S1p's `go/ast` scan to `internal/relay`'s `Envelope` and `…Payload` structs,
  and add the join plane's closed `type` enum. That is row RL1, tested by `TestWireSchemaCoversRelayFrames`, with
  both of its plants. Corpus frames use placeholders for `secret` and `tunnel_token`.
* Exit: `go test -count=1 -run TestWireSchemaCoversRelayFrames ./internal/wire/`, exit 0; E-gen; E-pre; E-vet;
  E-test; E-race; E-rec; E-plant for RL1. Further tests follow RQ1's and RQ2's rulings.
* Docs: `docs/guides/config-mcrelay.md` or `docs/guides/ops-mcrelay.md`, wherever the join plane is described (a
  pointer to the schema), and `docs/architecture.md`.

**Open questions for the owner. P8a's scope beyond RL1 waits on these; nothing before P8a does.**

* **RQ1. Does mcrelay validate join-plane frames at run time?**
  1. Observe and count, as AV1 does for the daemon: dispatch unchanged, count each violation, log at most once a
     minute, and fail a test build. Cost: one counter and one log path in mcrelay, which today has no generated code.
  2. Enforce: answer a malformed frame with `register_error`, `join_error` or `tunnel_error`. Cost: a phone or host
     accepted today may be refused, and it is a behaviour change at the relay.
  3. No run-time validation: the schema, corpus and tests only. Cost: none at run time; a bad frame is caught only in
     tests.
* **RQ2. Does the phone's join-plane client move to generated Dart?** The phone builds `join` frames by hand in
  `apps/mobile/lib/data/ws/relay_transport.dart` (`'type': 'join'` at `:136`).
  1. Yes, in P8a, after P7's payload types, with a parity test. Cost: one more swap.
  2. No: the corpus and a Dart conformance test only. Cost: the join frames stay hand-kept.
  3. A later record. Cost: the phone's join frames stay unchecked until then.

**Follow-ups from P1's delta review (code minors, not P1 rows).**

* **FU-1.** The extractor skips an unexported embedded struct before it can refuse it (`internal/wire/schema_test.go`,
  the `IsExported` check runs before the `Anonymous` check). `encoding/json` promotes such a struct's exported fields.
  None is reached today.
* **FU-2.** A nil slice inside a map value encodes `null`, and AD44 covers fields only. The one reached instance is the
  inbound `provider.QuestionAnswers` (`map[string][]string`).
* **FU-3.** `TestWireSchemaVariantsAreClosed`'s doc comment still says "an inline schema of the same JSON type",
  although S1v now compares every structural keyword.

**P1 state: built, awaiting commit.** The coordinator gates it and the owner commits.

| Pass | Built | Why another pass |
| --- | --- | --- |
| 1 | The tests (red first), the schema, the freeze and the op oracle | Stopped on `[]byte`, a shape outside AD36 (ruled as AD43) |
| 2 | S1b; the plant-tag change; 14/14, then 25/25 plants; the gates; one full review, with its in-row fixes | The review's Important findings, folded into rows (Amendment H); two cases put to the owner |
| 3 | S1n (AD44); the DC1 and W14 records; 26/26 plants; the gates on all three hosts; a delta review | None. The delta review's record gaps are fixed; its code minors are FU-1 to FU-3 |

P1 was committed and pushed as `80d42cf6`.

#### Deviation entry, 2026-12-01: RQ1 and RQ2 ruled (MADR Amendment K); P8a amended

* P8a adds rows W17, W18 and RL2 to RL5. The exit adds `TestRelayRefusesInvalidJoinPlaneFrames` and
  `TestRelayAcceptsTodaysJoinPlaneFrames` (`./internal/relay/`), and `relay_join_refusal_test.dart` and
  `relay_join_parity_test.dart` (from `apps/mobile`), with E-dart and E-plant for each row. P8a now comes after P7 as
  well as P8, because the generated Dart encoder needs P7's payload types.
* Files added to P8a: `internal/relay/server.go` (the validator call before dispatch);
  `apps/mobile/lib/data/ws/relay_transport.dart` (the generated encoder); `docs/guides/ops-mcrelay.md` (the
  refusal); and a `CHANGELOG.md` entry, because mcrelay's behaviour changes.

**Open questions for the owner. They decide P8a's coverage; nothing before P8a waits on them.**

* **RQ3. Which join-plane frames does the relay enforce?** The ruling says "join frames", and the join plane also
  carries the host's `register` and `tunnel` (`internal/relay/protocol.go:19-29`).
  1. All three inbound frames, `register`, `join` and `tunnel`: one rule for every peer. Cost: a malformed host frame
     is refused too, and an older mcremote must still validate (RL4 covers today's).
  2. Only the phone's `join`. Cost: the hosts' frames stay decode-only.
  3. `join` and `tunnel`, but not `register`, which carries the long-lived secret and already fails closed on a
     mismatch. Cost: a split rule.
* **RQ4. Is the refusal permanent at the phone?** Today `bad_payload` is not permanent (`relay_transport.dart:168`),
  so a phone whose own frame fails validation retries, hits the same refusal each time, and is capped only by the
  parked-error limit.
  1. A new phone treats `bad_payload` on `join` as permanent: it stops reconnecting and shows the message. Cost: one
     code in `permanent:`'s list.
  2. Keep it non-permanent, as today. Cost: a retry loop up to the cap.
  3. The relay sends a distinct code, for example `invalid_frame`, and the phone treats that as permanent. Cost: a new
     code on the join plane.

#### P2 re-ground and missing-cases review, 2026-12-01: stopped before code on one open case

**Re-ground at `80d42cf6`.** Nothing that P2 cites has changed since `cee7de74`, and every line holds:

* `ci.yml:42` (`go` job) and `:91` (Go setup);
* `Makefile:682-683` (`test-scripts`) and `:448` (`preflight`);
* `event.go:204` (`IsControl`) and `retention.go:57` (`ClassOf`);
* `plans.go:21` (`maxPlanContent`);
* `AGENTS.md:53` (the Python floor).

`.golangci.yml` sets `exclusions: generated: lax` (`:108`, `:141`), so a generated file with the standard header is
excluded from lint findings.

**Readings this review takes as decided, so a reviewer can check them.** Each follows from a ruled text.

* *S5b's comparison test retires in P2.* P2-3's ruled option reads "Make S5b behavioural", and S5c's test replaces it.
  If both stayed, the plant "change `maxPlanContent` by one" would fail both, so neither would be caught alone.
* *The freeze stops being rewritable in P2.* AD38 makes `testdata/wire-semantics-p1.json` the reference "from P2".
  Rewriting it from generated tables with `-update-freeze` would be circular, so the flag is removed.
* *The freeze test serves G4 too.* After P2, `TestSemanticsFreezeMatchesSwitches` compares the live, generated
  `IsControl` and `ClassOf` with the freeze, which is G4's outcome. S2 and S3 compare the schema keywords with the
  freeze. The freeze test serves rows G4f and G4, so its failures go untagged (the known limitation).
* *G4x's plant swap.* Under G2, a variant without `x-mcr-retention` is refused, so "drop one type's `x-mcr-retention`
  and regenerate" cannot be built. The plant instead removes one telemetry-class type from the generated retention
  table. Its `ClassOf` default stays telemetry, so only the exhaustiveness scan fails.
* *No `CHANGELOG.md` entry in P2.* W14's ruled option text says entries start "when negotiation or validation becomes
  visible (P8/P9)", and P2 changes no behaviour.
* *Plants that wait.* G8w's plant (remove the call from `scripts/ci-windows-local.ps1`) is judged on the Windows
  laptop's gate output, which is a host plant (go-shared 0004-PLAN P2b). Like the Python plants (W13), it is built,
  recorded and marked waiting.

**Open case, P2-10. Where the rationale comments of `IsControl` and `ClassOf` go.** G4 replaces both switch bodies
with generated tables. Those bodies hold the only written reason for each type's class: 31 comment lines in
`IsControl` (`event.go:204-274`) and 11 in `ClassOf` (`retention.go:57-117`). They are citations of MADRs 0020, 0051,
0188, 0190, 0192 and 0208. No row says where they go, and a table cannot hold them.

1. Move each comment into its variant's `description` in the schema, and have the generator emit it as a comment on
   that type's table entry. The reasons then live beside the keyword they justify, and a new type is written down
   once. Cost: hand-moving 42 lines, a G1 case that comments are emitted deterministically, and a plant that drops
   one.
2. Keep them as one comment block above `IsControl` and `ClassOf`, which then read the tables. Cost: the reasons sit
   apart from the data they explain, and they can drift from it.
3. Drop them and point to the MADRs. Cost: the per-type reasoning is lost from the code.

P2 has not started. No code has been written.

#### Deviation entry, 2026-12-01: P2-10, RQ3, RQ4 and the six readings ruled (MADR Amendment L)

* P2 adds rows G1c, R5b and RG4.
  * Its exit adds `TestSemanticsCommentsFromSchema` to the `./internal/wire/` run, and replaces
    `TestBoundKeywordsMatchConstants` with `TestPlanCutAtSchemaBound`.
  * Files added to P2: `schema/mcremote-wire.schema.json` (the descriptions); `internal/event/event.go` and
    `internal/event/retention.go` (the bodies become table reads); `internal/event/retention_test.go`
    (`TestClassOfIsExhaustive`, G4x); `internal/provider/acpagent/plans.go` and `plans_test.go` (S5b and S5c);
    `scripts/ci-windows-local.ps1` (G8w); `AGENTS.md` (W5).
* P8a adds RL6. RQ3 and RQ4 are closed.
* When go-shared 0004-PLAN P2a lands, the freeze test's failures take the tag `[G4f,G4]` (RG4).

#### P2 pass 1, 2026-12-01: built; the exit waits for go-shared P2a (W13)

**Red first.**

* `scripts/wiregen_test.py` was written before `wiregen.py` existed and failed on its import.
* `go test ./internal/event/` failed to build: `undefined: semantics`.
* In `go test ./internal/wire/`, `TestSemanticsCommentsFromSchema` failed (no generated file), and
  `TestWorkflowRunsWiregenCheck` failed with `ci.yml runs "make wiregen-check-go" in 0 steps`.
* G4u's and S5c's tests describe behaviour that stays the same, so they took their red from their plants.

**Built.**

* `scripts/wiregen.py` (3.12 floor, standard library only) and its tests (45, all pass).
* `internal/event/semantics_gen.go`. `IsControl` and `ClassOf` now read its table. The switch bodies' 42 rationale
  comment lines moved word for word into the variants' `description` (AD49), assigned per label. A group header goes
  to every label in its `case`. "Mode and config …" and "Approval summaries and the sub-agent set …" each cover the
  two types they name.
* `plans.go` uses `event.BoundIdentifiedPlanPlanContent`.
* `make wiregen` and `make wiregen-check-go`, the second also in `make preflight`; the CI `go` job step; and
  `ci-windows-local.ps1` step A5b.
* S2 and S3 now check against the freeze, and `-update-freeze` is gone. `bound_test.go` is deleted (R5b), and
  `plancut_test.go` adds S5c.

**Plants (Go), go-shared `plant.py` at `9b49120`.**

* The plants ran from a clean clone at that commit. The sibling checkout was dirty, because go-shared P2a is in
  progress there, and its first run printed `9b49120-dirty`.
* "plants: 33 run, 33 caught, 0 not caught": P1's 26, with G4f's plant swapped, plus G4u (two), G4x, G1c (two), G6w,
  S5c and RG4.
* G4f's P1 plant edited the freeze file. That now also fails S2 and S3, which compare the schema with the freeze. So
  G4f's plant flips `plan`'s delivery in the generated table, the same test as RG4 (frame step 4).
* G4u's own tests are `TestUnknownTypeDefaults` together with the existing `TestIsControlUnknownType`
  (`event_test.go:135`), which already pinned the `IsControl` half.

**Waiting for go-shared P2a (W13), command plants, built and recorded.** Each is a one-line edit of
`scripts/wiregen.py` (G1 edits the generated file instead). The command is `python3 -m unittest
scripts/wiregen_test.py`, or `python3 scripts/wiregen.py --check --go` for G1, and the test named after each row is
the `want`:

| Row | Plant | `want` |
| --- | --- | --- |
| G1 | hand-edit the generated file | `differs from a fresh run` |
| G1s | iterate `set(variants)` | `test_output_independent_of_hash_seed` |
| G1c | drop the comment line | `test_description_emitted_as_comment` |
| G2 | skip unknown keywords | `test_all_of` |
| G2s | accept `x-mcr-omit: "never"` | `test_omit_value` |
| G2b | accept any `contentEncoding` | `test_content_encoding` |
| G3 | ignore the formatter's exit code | `test_gofmt_failing` |
| G7 | write `os.linesep` | `test_output_is_lf_on_a_crlf_host` |
| G8 | normalise CRLF before comparing | `test_cr_fails_naming_the_file` |
| PY1 | floor `(3, 9)` | `test_refuses_python_below_floor` |
| G6a | pass on zero files | `test_zero_files_fails` |

* Each of these was applied to a copy outside the tree for a quick check before it is judged. G1s's case
  (sixteen variants) and G7's case failed there as intended.
* **G8w waits for go-shared P2b.** Its plant, removing A5b from `ci-windows-local.ps1`, is a host plant.

**Branch audit.** Every branch of `wiregen.py` is reached by a test (45 cases) or is a refusal guard that a test hits.
The guards no test hits are:

* the `$ref` that does not start with `#/`;
* an `x-mcr-key` that is not a string, and an `x-mcr-batch` that is not a boolean;
* `properties`, `required` or `enum` of the wrong type, and `const` that is not a string;
* the `OSError` from running a formatter;
* a `go version` line that cannot be parsed.

In the Go tests, every branch is reached by a plant above or by a red run, except the parse and floor guards of
`entryComments` and `TestClassOfIsExhaustive`'s schema read.

**The review (`code-reviewer`).** FIX REQUIRED: 0 Blocker, 2 Important, 5 Minor. It found the moved comments
faithful and on the right types, and all 38 types answering as before. All fixes below stay within their rows.

* **Important, G7.** The CRLF case passed with the rule removed, because a text-mode write ignores `os.linesep` on
  POSIX. Output is now written as bytes, and the plant is "convert to `os.linesep`".
* **Important, G1c.** The test matched descriptions anywhere in the file, and three pairs of codex descriptions are
  identical. It now uses `go/ast` to require each map entry's own comment to equal its description, with an added
  plant that drops `codex_warning`'s comment.
* **Minor, fixed.**
  * A non-object `properties/type` is now refused by path, not with a traceback.
  * `x-mcr-bound` is refused outside a variant's direct property.
  * The `-I` subprocess gets `-B`, so it writes no bytecode into the tree.
  * Two `AGENTS.md` sentences were made true.
* **FU-4, not fixed: a gap in AD41's wording, for the owner.** G8 compares `go version` with `go.mod`, but the
  formatter is whichever `gofmt` is first on `PATH`. Go's toolchain switching moves only the `go` command, so an older
  `gofmt` passes the guard. A fix would format with `$(go env GOROOT)/bin/gofmt`.

**Gates, after the fixes.**

* `run-heavy -- make preflight` on this Mac: exit 0, "wiregen: compared 1 file(s)", "preflight passed".
* `run-on-host --need linux --race -- make preflight`: exit 0, "preflight passed", with `go test -race`.
* `run-on-host --need windows --race -- make ci-windows`: exit 0. "PASS  A5b wire schema generator check (Go)" ran
  on Python 3.14.10, "wiregen: compared 1 file(s)", and "ALL SELECTED CHECKS PASSED".
* Before the fixes, all three gates also passed.

**Docs rows.**

* `AGENTS.md` — fixed: wiregen's 3.12 floor, the generated file, and where the reasons live (W5).
* `docs/architecture.md` — fixed: the generated table and the check.
* `CHANGELOG.md` — no entry (AD51).

**P2's state.** Built; the gates pass on all three hosts; it awaits go-shared P2a. The exit (W13) is not met until the eleven
waiting plants are judged.

#### Deviation entry, 2026-12-01: P2 held uncommitted; gofmt from GOROOT (MADR Amendment M)

* **Held.** P2 stays in the working tree, uncommitted, until go-shared 0004-PLAN P2a lands and its plants are judged.
  P3 does not start (row W20).
* **G8g.** `format_go` runs `$(go env GOROOT)/bin/gofmt` (AD41, amended). Its plant, "format with
  `shutil.which("gofmt")`", is a waiting command plant, so G8g joins the eleven: twelve command plants, plus G8w's
  host plant.
* **The waiting plants files.** They were rebuilt from the table above, because pass 1's scratch copies were deleted
  at hand-back. They are outside the repository, at `/tmp/0251-p2-waiting-plants/` (`plants-python.json` for the
  twelve command plants, `plants-host.json` for G8w). If that directory is gone when go-shared P2a lands, rebuild them
  from the table above and the G8g row.

#### P2 exit, 2026-12-02: plants judged; G8w waits for go-shared P2b

go-shared 0004-PLAN P2a landed as `e4deec5`, and the hold (W20) is lifted. Every run below used `plant.py` from a
clean clone of go-shared at `e4deec5`.

* **The 12 command plants.** The run reported "plants: 12 run, 12 caught, 0 not caught": G1, G1s, G1c, G2, G2s, G2b,
  G3, G7, G8, G8g, PY1 and G6a. Each plant's `want` is its own case's failure line.
  * **Caught alone.** Each plant's `forbid` list holds the FAIL and ERROR lines of every case serving another row,
    so plant.py fails a plant that breaks another row. Which rows each case serves is mapped in the generating
    script, `/tmp/0251-p2-waiting-plants/build.py`, which asserts the map covers every case in `wiregen_test.py`.
    The run with the `forbid` lists also reported 12 of 12.
* **RG4.** `TestSemanticsFreezeMatchesSwitches` now tags its failures `[G4f,G4]` (go-shared 0004 S66). G4f's plant
  (flip `plan`'s delivery in the generated table) and G4's plant (move `plan`'s class) were both caught:
  "plants: 2 run, 2 caught".
* **G8w waits for go-shared 0004-PLAN P2b** (host plants), as ruled. Its plant is in
  `/tmp/0251-p2-waiting-plants/plants-host.json`.
* **Gates since the last gating.** `semantics_test.go` changed (the tag), so all three hosts ran again, and every run
  exited 0:
  * `make wiregen-check-go`: "compared 1 file(s)".
  * `make test-scripts`.
  * `go test ./internal/event/ ./internal/wire/` and `TestPlanCutAtSchemaBound`.
  * `run-heavy -- make preflight` on this Mac: "preflight passed".
  * `run-on-host --need linux --race -- make preflight`: "preflight passed".
  * `run-on-host --need windows --race -- make ci-windows`: "PASS  A5b", "ALL SELECTED CHECKS PASSED".

**P2's state: built, plants judged, G8w waiting.** It is ready for the coordinator to gate and commit. G8w is judged
when go-shared P2b lands.

P2 was committed and pushed as `163397fc`, after the coordinator's clean-clone gate: `make check-records`,
`make wiregen-check-go`, `make test-scripts`, `make preflight` (including 1,544 Flutter tests), and the home-path
guard. G8w still waits for go-shared P2b.

#### P3 re-ground and missing-cases review, 2026-12-02: stopped before code on open cases

**Re-ground at `163397fc`.**

* `internal/provider/gobble/testdata/wire/0.12.0/frames.jsonl` exists (MADR Amendment E). These are ACP frames from gobble, not
  phone frames.
* `testdata/wire-corpus/` does not exist yet.
* `internal/provider/acpagent/acptest` is a fixture ACP agent. `internal/provider/codex/testdata/` holds captures for
  0.147.0, 0.149.1 and 0.167.0.
* Which packages emit each keyed type today (non-test code):
  * `remote_commands`: only `internal/session`.
  * `session_config`: `acpagent`, the fake and `internal/session`.
  * `collaboration_mode`: `codex` and `internal/session`.
  * `identified_plan`: only `acpagent`.
  * `plan`, `subagents` and `approval_summary`: `acpagent` and `codex`, and `kilo` too.
  * `available_commands`: `acpagent`, `kilo` and `internal/session`.
  * `session_mode`: every provider.
* No committed golden file holds a phone event frame. The only phone frames in the tree are inline literals in
  `internal/event/event_test.go` and `internal/session/historylog_test.go`.

**Open cases.** Each offers three options, recommended first, with cost.

* **P3-1. What validates a frame against its variant (S6)?** P2 generated tables only. The generated validators
  belong to P8 (AD4, AD6).
  1. A test-only interpreter of the schema's subset in `internal/wire`'s tests, about 200 lines. P8's generated
     validators must later agree with it over the same corpus. Cost: two validators until P8.
  2. Generate the Go validators now, which pulls part of P8 into P3. Cost: P3 grows by the validator generator.
  3. A third-party JSON Schema library. Cost: a new dependency, and it ignores the `x-mcr-*` shapes.
* **P3-2. Where corpus frames come from.**
  1. A test with `-update` drives the real producers and commits the frames as goldens:
     * `acpagent`, fed the gobble 0.12.0 capture through `acptest`;
     * `codex`, fed its captures;
     * the session manager, for `remote_commands`.
     The test also scrubs ids, paths and times to placeholders. Cost: one generator test per producer. These frames
     are the S6v oracle that the P1 review asked for.
  2. Hand-written placeholder frames, one per type. Cost: they test the schema against the author, not against
     producers.
  3. Option 1, with hand-written frames only where no driver reaches a type. Cost: two sources.
* **P3-3. `remote_commands` has no `acpagent` or `codex` producer.** The P1 review's requirement cannot be met for
  it.
  1. Take its frames from the session manager, which is its producer. Cost: none beyond P3-2's option 1.
  2. A hand-written frame. Cost: no producer checks it.
  3. Exempt the type, with the reason recorded. Cost: S6v cannot see its fields.
* **P3-4. "Every existing golden holding phone frames" names an empty set.**
  1. S6 covers the corpus, plus the inline frames of `event_test.go` and `historylog_test.go`, which a test feeds
     through the validator. Cost: a hook in two tests.
  2. S6 covers the corpus only, and the record says why. Cost: the inline frames stay unchecked.
  3. Move those inline frames into corpus files. Cost: churn in two existing tests.
* **P3-5. `required` lists (AD37: "no `required` until P3").**
  1. Still none in P3, so S6v checks only for fields missing from a variant. `required` arrives with GF5's typed
     constructors (P19). Cost: a field required on the wire is unpinned until P19.
  2. Derive each variant's `required` from the corpus now. Cost: every frame of a type must then carry those fields.
  3. Hand-write them now. Cost: no oracle.
* **P3-6. What a corpus line is.** The schema has no map from an envelope `type` to its payload def (P1-1 ruled out
  a registry).
  1. A corpus line is a bare event, validated against the event union. Envelopes come later. Cost: the envelope
     around an event is unchecked.
  2. A new keyword, `x-mcr-payload`, on the envelope `type` enum, mapping each type to its payload. Cost: a new
     keyword, and a map that someone must keep current.
  3. Validate envelopes of type `event` only, with their payload as an event. Cost: a special case.
* **P3-7. A CRLF checkout on Windows and the byte round trip (D5).** `make ci-windows` runs `go test ./...`.
  1. A corpus file containing a CR fails by name, as G8 does for generated files. Cost: none.
  2. Strip CRs before comparing. Cost: it hides a CRLF commit.
  3. Skip the round trip on Windows. That is a workaround and is not offered for use.

**Not open, decided by the frame.** D5's Go-half plant cannot be a JSON tag change, because that also fails S1 in
the same package. It edits a corpus frame's key order instead, which only the round trip catches.

No code has been written for P3.

#### Deviation entry, 2026-12-02: P3's seven cases ruled (MADR Amendment N); P3 and P8 amended

* **P3 adds rows W21, GV1 to GV3, S6c, S6s, S6r, S6i and D5c**, on top of S6, S6v and D5 (Go half).
  * Files added to P3: `scripts/wiregen.py` and its tests (the validator target); `internal/wire/validate_gen.go`;
    the corpus generator tests in `internal/provider/gobble` (or `acpagent`), `internal/provider/codex` and
    `internal/session`; `testdata/wire-corpus/`; the `required` lists in the schema; the hooks in
    `internal/event/event_test.go` and `internal/session/historylog_test.go`.
  * Exit adds `TestValidatorRejects`, `TestValidatorDirections`, `TestCorpusMatchesProducers`, `TestCorpusScrubbed`,
    `TestRequiredFromCorpus`, E-gen-go (now two files), and E-plant for each row.
* **P8 keeps AV1, V2a, V3, V4 and V5.** No P8 row moves (AD52): what moves is D4's validator generation, which had no
  row. P8 now wires the P3 validators into the edges.

#### P3 stopped before code, 2026-12-02: the captures do not hold most event types

AD53 drives the producers with the captures. Those captures produce only some of the 38 event types:

* The gobble 0.12.0 capture holds 198 `session/update` notifications: `agent_message_chunk` (176), `usage_update` (8),
  `compaction_update` (3), and two or fewer of each of `available_commands_update`, `current_mode_update`,
  `config_option_update`, `tool_call`, `tool_call_update`, `session_info_update` and `user_message_chunk`.
* The codex captures (0.166.0, 0.167.0) hold thread, turn and item lifecycle, an `agentMessage` delta, token usage and
  MCP status. They hold no `turn/plan/updated` and no collaboration notification.

So no capture yields these keyed types: `plan`, `identified_plan`, `subagents`, `approval_summary`,
`collaboration_mode`. Nor these others: `permission_request`, `permission_resolved`, `question_request`,
`question_resolved`, `agent_notice`, `engine_result`, `artifact`, `transcript_remove`, `diagnostics_changed`,
`session_goal`, `thought_chunk`, and most `codex_*` types. D6 asks for one case per event type, and the P1 review
asks for an `acpagent` or `codex` frame of each keyed type. Neither can be met from the captures. This is new, so P3
stops.

The options, recommended first:

1. Drive the same real producers with inputs written in the tests for the types the captures lack. Existing tests
   already build such inputs from the SDK's own types (`internal/provider/acpagent/plans_test.go`). The producer still
   makes every phone frame, so S6v and S6r keep a producer oracle. Cost: input fixtures for about 25 types, each
   reviewed against its protocol.
2. Record new captures that exercise those types, through live runs with environment API keys. Cost: live runs; some
   types (approval summaries, sub-agents, codex plans) need staged scenarios, and some may not appear at all.
3. A corpus of only the types the captures produce. The other types join when a capture holds them, and S6v and S6r
   cover only the captured types. Cost: D6 and the P1 review's requirement stay unmet for about 25 types.

#### Deviation entry, 2026-12-02: option 1 ruled (MADR Amendment O); P3 stopped again on `artifact`

**The ruling.** "Drive the real producers with test-written inputs (Recommended)". P3 adds rows W22, S6p and S6t,
and its exit adds `TestCorpusProvenance` and `TestCorpusCoversEveryType`.

**A type with no producer.** A scan of non-test code for each `event.Type…` constant finds an emitter for 37 of the
38 types, across `acpagent`, `codex`, `kilo`, `opencode`, `httpagent`, the fake and `internal/session`.
`TypeArtifact` has none. It is declared at `internal/event/event.go:92` and listed in `Types()` (`:175`), but no
non-test file builds an `artifact` event. So no real producer can make its frame. This is new, so P3 stops before
code.

The options, recommended first:

1. Exempt `artifact` from the corpus, with the reason written in S6t's test: it has no producer. Its variant stays as
   P1 drew it, unchecked by S6, S6v and S6r until a producer exists. Cost: one type unchecked, named in the test.
2. A hand-written `artifact` frame, marked `input` with the source "no producer; drawn from `event.Artifact`". Cost: it
   tests the schema against its author, which AD58's ruling set out to avoid.
3. A separate record that either restores a producer (MADR 0112 A3 names OpenCode's assistant `FilePart` and tool
   attachments) or retires the type. P3 meanwhile takes option 1. Cost: a new record.

#### Deviation entry, 2026-12-02: option 3 ruled (MADR Amendment P)

* P3 adds rows W23 and S6x. S6t's test names `artifact` as its one exemption, with the reason "no producer (MADR 0112
  A3's OpenCode FilePart and tool-attachment path is absent)". S6x's plant exempts a second type, and S6t must then
  fail.
* **Follow-up outside 0251:** a separate record decides whether to restore `artifact`'s producer or retire the type.
  The coordinator drafts it.
* P3 is built for the other 37 types.

#### P3 pass 1, 2026-12-02: built to the corpus check, then stopped: a producer breaks the guide's tool vocabulary

**Red first.**

* The validator cases in `wiregen_test.py` failed on the missing `go_validators`: 7 errors and 1 failure.
* `TestValidatorRejects` and `TestValidatorDirections` did not build until `validate.go` existed.
* The corpus consumers failed until the producers had written the corpus.

**Built (uncommitted).**

* The Go validators: `go_validators` in `scripts/wiregen.py` (54 Python cases now) generates
  `internal/wire/validate_gen.go`, one checker per `$defs` entry. Its rules are in `internal/wire/validate.go`, and
  `make wiregen-check-go` now compares two files.
* The corpus helper, `internal/wire/corpus`: it scrubs, writes under `-update-corpus`, and otherwise checks.
* Producer corpus tests in `acpagent`, `codex`, `session` and `httpagent`: 26 cases under `testdata/wire-corpus/`,
  covering all 37 types except `artifact`.
  * Three cases are capture-driven: gobble 0.12.0 through `acpagent`, codex 0.167.0, and the grok 1.0.70 usage
    answer through the session manager.
  * The other 23 are input-driven, each naming its protocol source in `case.json`.
  * Coalescing is off (`stream_coalesce_ms: 0`). The session cases wait for the create-time events, so every run
    gives the same bytes. `go test -race -count=8` and `-count=10` were stable.
* The derived `required` lists: 37 variants. S1v's "no `required`" check is retired, as AD55 says, along with its plant.
* The consumer tests in `internal/wire/corpus_test.go`: S6/S6v/GV1, D5/D5c, S6r, S6p, S6t/S6x and S6s.
* Not done yet: the inline-frame hooks (S6i), the plants, the gates, the docs and the review.

**Stopped: a real producer breaks the guide's tool vocabulary.** S6 fails on one frame, and every other corpus frame
validates:

```text
[S6,S6v,GV1] acpagent-gobble-0.12.0:9 (tool_call_update): /status: not one of the enum
```

* gobble sent `"status":"in_progress"` on a `tool_call_update` (capture line 17). `acpagent` passes ACP's
  `ToolCallStatus` through unchanged, on both `tool_call` (`internal/provider/acpagent/session.go:2053`) and
  `tool_call_update` (`:2059-2062`, `:2079`).
* The guide defines `tool_status` as exactly `pending`, `running`, `completed` and `failed` (`protocol-v1.md:1457-1470`),
  because codex's `in_progress` once drifted unseen (MADR 0035 D2). The phone shows a spinner only for `running` or
  `pending`.
* So every ACP agent's running tool reaches the phone as `in_progress`. This is new, and outside 0251's rows.

The options, recommended first:

1. Map ACP's `in_progress` to `running` in `acpagent`, as MADR 0035 D2 intended, with a test and a plant. Add it to
   P3 as a row. Cost: one producer change; the corpus frame regenerates as `running`.
2. A separate record for the fix. Meanwhile, S6 names this one frame as a known violation. Cost: an exception in S6
   until that record lands.
3. Add `in_progress` to the schema's tool-status enum. Cost: the schema then contradicts the guide and hides the bug.

#### Deviation entry, 2026-12-02: option 1 ruled (MADR Amendment Q); P3 pass 2, stopped on the inline frames (S6i)

**TS1, built.**

* **Red first.** `TestToolStatusMapsToTheGuideVocabulary` failed: `ACP status "in_progress" became "in_progress"; want
  "running"`, on both event types.
* `internal/provider/acpagent/toolstatus.go` maps the four `acp-go-sdk2` values. Both emit sites call it
  (`session.go:2053`, `:2062`).
* The test now passes for each of AD60's rows, on `tool_call` and on `tool_call_update`.
* AD60's last row was corrected before any code relied on it. `acp-go-sdk2` decodes an unknown status to empty, so an
  unknown status becomes empty, not passed through.
* `CHANGELOG.md` has an `[Unreleased]` "Fixed" entry, because the phone now shows the spinner.

**Corpus changes this pass.**

* The capture-driven case moved to `internal/provider/gobble/corpus_test.go`. The existing
  `TestNoProviderIsNamedInAcpagent` forbids naming a provider in `acpagent`, and the case named gobble.
* It now runs one real prompt turn through gobble's Spec. It adds `user_message`, `session_status`, a `notice` and
  `turn_complete` from acpagent.
* `scripts/wiregen.py --derive-required` now derives the required lists (AD55), with a test (57 Python cases). The
  lists were re-derived.
* `go test ./internal/wire/` passes: S6 is green on every frame, and the S6r, S6p, S6t/S6x, S6s, D5/D5c, GV2 and GV3
  tests all pass.
* Runs under `-race` with `-count=6` were stable.

**Stopped: S6i's frames cannot validate on send.** AD54 has the inline frames of `internal/event/event_test.go` and
`internal/session/historylog_test.go` validated, and row S6i says "each validates on send". The frames show that
neither part can hold:

* `TestPlanEventsEncoding` (`event_test.go:168-195`) pins exact encodings of hand-built `plan` and `identified_plan`
  events without `agent_session_id`. AD55's corpus-derived `required` lists make that field required, because every
  producer frame stamps it. So all five frames fail on `missing required property`.
* `TestAV026FilePlanInHistoryStillLoads` (`historylog_test.go:155-160`) is a v0.26 history built to be out of
  today's schema. It has a `file` plan with `plan_uri`, which 0249 removed, and notices with no `session_id` or
  `timestamp`. The test exists to prove such a history still loads.

The options, recommended first:

1. Assert the exact violations of each inline frame, so the hook pins how each fails. For the encoding frames that is
   the missing `agent_session_id`; for the v0.26 history, the unknown `plan_uri`, the `file` kind on send, and the
   missing fields. Cost: the hook asserts expected violations, not none.
2. Add `agent_session_id` to the encoding test's frames so they validate on send. Validate the v0.26 history on
   receipt, asserting only its expected violations. Cost: an existing encoding test changes its frames.
3. Drop the hook for the v0.26 history, which tests tolerance, and keep it for the encoding frames under option 2.
   Cost: S6i then covers one test, not two.

Not done yet: S6i, the plants, the branch audit, the gates, the corpus identifier scan, the docs rows and the review.

#### Deviation entry, 2026-12-02: option 2 ruled (MADR Amendment R); P3 pass 3

* **P3 has stopped four times on genuine findings**, each put to the owner before building on:
  1. Most event types are in no capture (Amendment O).
  2. `artifact` has no producer (Amendment P).
  3. acpagent passed ACP's `in_progress` through (Amendment Q).
  4. The inline frames cannot validate on send (Amendment R).
* **S6i is replaced by S6i-a and S6i-b.** Each has a plant: an encoding frame that drops `agent_session_id`, and one
  extra violation in the v0.26 history.
* Files added to P3: `internal/event/event_test.go` (the frames gain `agent_session_id`, and a validation step) and
  `internal/session/historylog_test.go` (a validation step on receipt).

#### P3 pass 3, 2026-12-02: built through the review, then stopped on two of the review's findings (P3's fifth stop)

**Built.**

* S6i-a and S6i-b, with TS1's plant. The `acpagent-plan` case gained a plan clear (an empty plan). Before it, the
  derived `required` made `entries` required, so the encoding test's clear frame failed. The corpus input fixed it,
  and AD58 covers that input.
* The CR rule moved into the round-trip test alone, so D5c's plant fails only that test.
* `TestScrubPlaceholders` was added for the scrub itself.
* `checker.null` was removed. It was unused, and lint failed on it.
* Docs: `AGENTS.md`, `docs/architecture.md` and `protocol-v1.md`'s `tool_status` text.

**Checks.**

* **Plants**, through `plant.py` at go-shared `e4deec5`: "24 run, 24 caught" (Go) and "2 run, 2 caught" (Python),
  each alone. The Python plants forbid every other row's failure lines.
* **E-pre:** 17 Go files clean.
* **Home-path guard and identifier scan,** on a scratch clone with every P3 file added: the guard passed, and the
  disclosure scan would edit 0 files. A planted non-placeholder path in a corpus file failed the guard.
* **The Windows laptop's `make ci-windows`** first failed: `TestScrubPlaceholders` did not scrub `/work/proj`, because
  `filepath.Clean` gives `\work\proj` on Windows. The scrub now matches each root as given, cleaned and with forward
  slashes. A targeted rerun on the laptop then passed.
* **Not yet rerun on the fixed tree:** the Mac and Linux `make preflight` (queued or running at this entry) and the
  Windows laptop's full `make ci-windows`.

**The review (`code-reviewer`, one pass).** FIX REQUIRED: 0 Blocker, 2 Important, 5 Minor.

* **Fixtures spot-checked against upstream: 14.** Valid: `acpagent-thought`, `-agent-notice`, `-plan`,
  `-identified-plan`, `-approvals`, `codex-question`, `-items`, `-activity`, `-rate-limit`, `-subagents` and
  `-warnings`. Missing fields: `codex-permission` and `codex-plan`. Invalid: `codex-goal`.
* **Fixed in row.**
  * A replacer in `TestCorpusScrubbed` was a no-op. It now unescapes `<` and `>`.
  * The `AGENTS.md` regeneration command named packages that do not define `-update-corpus`. It now names the five
    that do.
* **Open, for the owner. Both are new and outside the rows:**
  1. **`codex-goal` mirrors a producer bug.** Upstream's `ThreadGoal` (codex `app-server-protocol` v2, `thread.rs`
     ThreadGoal, and the pinned `testdata/0.167.0/manifest.json`) has `tokensUsed`, not `tokenUsage`. But
     `internal/provider/codex/goal.go:22` reads `json:"tokenUsage"`, so against real codex `token_usage` is always 0.
     Options:
     1. Fix `goal.go` to read `tokensUsed`, with a test and a plant, as a P3 row like TS1. The fixture is then written
        from upstream's `ThreadGoal`. Cost: one producer change.
     2. Fix the fixture only, which then yields `token_usage` 0, and give the producer fix a separate record. Cost:
        the corpus records the bug until that record lands.
     3. Leave both. Cost: the fixture claims a shape codex never sends.
  2. **AD55's derived `required` is only as good as each type's sample.** Most types have one corpus frame. So
     `variant.error` requires `error_kind` and `retry_at`, though codex's "engine lost" errors (`session.go:2190-2193`,
     `:2236-2239`) carry neither. `variant.agent_notice` requires `notice_description`, which ACP makes optional.
     `variant.session_title` requires `title_generated`, an `omitempty` bool. Those real frames would fail on send
     once P8 validates. Options:
     1. Amend AD55 so a field is required only when its Go tag has neither `omitempty` nor `omitzero` and every
        corpus frame of the type has it. Cost: one rule in the derivation and a test.
     2. Keep AD55, and add a minimal corpus frame for each producer path that omits an optional field. Cost: more
        inputs, and the risk of missing a path.
     3. Drop `required` until P19's typed constructors, as P3-5's first option had it. Cost: reverses a ruling.
* **Minors left for a later pass:**
  * `codex-permission` lacks `startedAtMs` and `codex-plan` lacks `explanation`. Neither changes the output.
  * On receipt, `d_event` accepts an object with no `type`.
  * The scrub matches ids by field name, so a non-UUID id in `text`, `codex.key` or `subagents[].id` from a future
    capture would pass S6s. The current corpus is clean.

#### Deviation entry, 2026-12-02: both review findings ruled (MADR Amendment S); P3 pass 4

The owner's rulings, as the coordinator relayed them, quoted exactly:

1. **"Fix goal.go in P3, with a test and plant (Recommended)"**. Option text: "Like the spinner fix: one field rename,
   corpus fixture regenerates, CHANGELOG entry."
2. **"Required only if the Go field has no omitempty/omitzero AND every frame has it (Recommended)"**.

P3's stop count is now **5**: the re-ground, the captures, `artifact`, the tool vocabulary, and this review.

| Step | Row | Work |
| --- | --- | --- |
| 1 | CG1, CG2 | `TestGoalReadsUpstreamThreadGoal` (new, `internal/provider/codex/goalwire_test.go`), red first: `token_usage` was 0. `engineGoal.TokenUsage` reads `tokensUsed`; `TestGoalDecodeStatusesAndAdditive`'s input follows. |
| 2 | AD61 | The `codex-goal` input is upstream's `ThreadGoal` whole. `codex-permission` gains `kind`, `startedAtMs` and `environmentId`, and `codex-plan` gains `explanation`, from upstream's TypeScript. The two minors in the review entry above are closed. |
| 3 | S6r2 | `wiregen_test.py` `test_omitempty_field_present_everywhere_is_not_required` (red first: five fields came back required). `derive_required` skips a field whose variant property, or what it refs, holds `x-mcr-omit`. `TestRequiredFromCorpus` applies the same rule through `omittable` (red first on 36 variants). |
| 4 | S6r, GV2 | The corpus, the `required` lists and `make wiregen` are regenerated. Every variant now requires `session_id`, `timestamp` and `type` only, because every other `event.Event` field is `omitempty`. GV2's "missing required" case deleted `tool_name`, which is now optional, so it deletes `session_id`; the assertion is unchanged. |
| 4a | S6i-a, S6i-b | Windows `make ci-windows` failed one test: `TestAV026FilePlanInHistoryStillLoads` [S6i-b] no longer saw `1 /agent_session_id missing required property`, which the amended rule no longer requires. That expected line is removed (MADR Amendment S). The S6i-a plant (a dropped `agent_session_id`) is replaced by an out-of-vocabulary `priority`. |
| 4b | review | The delta review passed with two Minors, both fixed. The goal inputs gain upstream's `turnId` (null), and `TestRequiredFromCorpus`'s comment states the amended rule. |
| 5 | docs | `CHANGELOG.md` `[Unreleased]` Fixed entry for the goal's tokens; `docs/architecture.md` states the amended rule. |

**Recorded follow-ups, not built.** On receipt, `d_event` accepts an object with no `type`. The scrub matches ids
by field name, so a non-UUID id in `text`, `codex.key` or `subagents[].id` from a future capture would pass S6s.

**Plants, 2026-12-02.** Python: 3 run, 3 caught (`s6r2-py-omit-ignored` caught alone by
`test_omitempty_field_present_everywhere_is_not_required`). Go: 26 run, 25 caught. CG2, the new S6i-a plant and
every earlier plant are caught alone.

**Open deviation, for the owner: CG1's plant cannot be caught alone.** `cg1-token-usage` (goal.go reads
`tokenUsage` again) fails `TestGoalReadsUpstreamThreadGoal` [CG1], and also
`TestCorpusMatchesProducers/codex-goal` (`internal/wire/corpus/corpus.go:104`, "[S6c] codex-goal/events.jsonl differs
from what the producer makes now"). This is new to this pass. Every CG1 plant changes what the producer emits,
and the `codex-goal` case records exactly that output, so S6c always fires as well. Options:

1. **(Recommended)** Record that CG1's plant is caught by CG1 and S6c, and that the S6c failure is by design (the
   corpus mirrors the producer). This run's two failure lines are the evidence. Cost: one MADR line; plant.py's
   verdict for this plant stays "not caught alone", and the PLAN says why.
2. Give go-shared's `plant.py` a per-plant list of rows that may also fail, under go-shared's own record, and rerun.
   Cost: a cross-repo record and a wait before P3 closes.
3. Leave CG1 with no plant. Cost: the row loses its proof; the fleet rule needs a plant.

**Ruled, 2026-12-02: option 1.** The owner's ruling, quoted exactly: "Record it as caught by its row plus the corpus
row, by design (Recommended)". CG1's plant counts as caught by CG1 and S6c together (MADR Amendment S, "CG1's
plant"). A second plant.py run on a scratch base, the same plant judged under row S6c, printed the CG1 line the
first run did not show; both lines are in the MADR.

**P3 state: built, plants judged.** Python 3 of 3 and Go 26 of 26, CG1 counted under the ruling above. Gates:
`make ci-windows` and `make preflight` on the Mac and Linux all pass. The delta review passed, and its two Minors are
fixed.

**P3 committed, 2026-12-02: master `6cd60e5e`.** The coordinator's clean-clone gate passed: check-records,
wiregen-check-go, test-scripts, preflight with 1,544 Flutter tests, and the home-path guard. GitHub's macOS runners
were short, and the owner ruled, quoted exactly: **"Commit P3 now; keep rerunning darwin CI (Recommended)"**. The
coordinator reruns the darwin CI jobs.

#### P4 re-ground and missing-cases review, 2026-12-02: stopped before code on open cases

Re-grounded at `6cd60e5e`. Unchanged: the dial sites at `apps/mobile/lib/data/ws/mcremote_client.dart:1155` and
`:1271`; local TLS and relay dial harnesses exist (`test/cert_pinning_test.dart`, `test/relay_inner_tls_test.dart`);
Flutter 3.47.9 (Dart 3.13.7) on CI, this Mac and the Linux machine. Open, for the owner:

1. **The Dart hash encoder has no row until P13.** X5a and X5b, its only correctness rows, are P13's; in P4 it would be
   used only as X5c's plant. Options: (1, recommended) build it in P13 with X5a and X5b; X5c's plant becomes "encode
   with `jsonEncode`"; (2) build it in P4, untested until P13; (3) build it in P4 with X5a and X5b pulled forward.
2. **The schema loses Go's key order.** `properties` is written sorted, but Go emits declaration order, and X5c's round
   trip must equal the corpus bytes. Options: (1, recommended) the extraction records each object's Go field order as
   `x-mcr-order`, checked by the extraction test, and the Go-wire-form encoder follows it; (2) X5c compares decoded
   values, so escapes and order go unchecked; (3) the encoder hard-codes order per class, outside the schema.
3. **Number text.** AD25's decoder keeps received number text, which needs a tokenizer of its own, because
   `jsonDecode` does not keep it. The corpus has Go floats such as `0.0012358900000000001`, and Go writes exponents as
   `1e-07`. Options: (1, recommended) build the text-keeping decoder in P4, so X5c's byte round trip holds for any
   float; (2) use `jsonDecode` in P4 and the tokenizer in P13, with X5c passing on today's corpus values only; (3) drop
   the number half of AD25.
4. **D1's "equal values" has no comparison.** `SessionEvent` (`models.dart:2755`) has no `==` and normalises: absent
   lists become `[]`, absent bools `false`, timestamps `DateTime`. Comparing re-encoded JSON would be vacuous once X5c
   holds. Options: (1, recommended) a test-side table from wire field to `SessionEvent` getter, checked complete against
   the schema, applying the hand parser's normalisations; (2) generate a `toSessionEvent()` adapter now, which pulls
   P5's swap forward; (3) compare only the fields both share by name.
5. **The Dart type shapes are undecided.** Open questions: the output path; a sealed class per variant with an
   `Unknown` arm; open enums as `String` or as an enum with an unknown value; `[T, "null"]` as `T?`; base64 as `String`;
   `x-mcr-raw` as `Object?`; `x-mcr-legacy` read on receipt. Options: (1, recommended)
   `apps/mobile/lib/data/protocol/wire_gen.dart`, sealed `WireEvent` with `WireUnknown`, open enums as `String` with
   generated constants, the rest as listed; (2) Dart enums with an `unknown` value; (3) one flat class like
   `SessionEvent`.
6. **D1's plant is caught by X5c too.** A generated parser that drops a field also breaks the byte round trip.
   Options: (1, recommended) count it as caught by D1 plus X5c, by design, as with CG1; (2) the plant drops a field the
   corpus never holds, which is weaker; (3) run each row's test file alone, so the overlap is not seen.
7. **The Windows laptop has Dart, but not on the ssh PATH.** G8w runs `wiregen-check-dart` there from P4. Flutter
   3.47.9 is under the user's SDK folder; `flutter` and `dart` exit 127 over `run-on-host`. Options: (1, recommended)
   add the SDK's `bin` to the laptop's user PATH, scripted over ssh; (2) `ci-windows-local.ps1` finds it from
   `FLUTTER_ROOT` or a documented default; (3) leave the Dart half to CI's `flutter-windows` job, amending G8w.
8. **No Dart version check.** `dart format` output can change between SDKs, and the Go half fails on a version
   mismatch. Options: (1, recommended) `wiregen-check-dart` fails when `flutter --version` differs from `ci.yml`'s
   `FLUTTER_VERSION`; (2) no check; (3) warn only.

Not open: D6 and N13a assert today's behaviour, so they pass at once; their plants (`compressionOff`) prove them. W9's
`TestPubspecHasNoCodegenDependency` goes in `internal/wire`.

#### Deviation entry, 2026-12-02: the eight P4 cases ruled (MADR Amendment T); P4 amended

The owner's rulings, as the coordinator relayed them, quoted exactly:

1. "Build it in P13 with its tests (Recommended)". "P4's round-trip break becomes 'encode with jsonEncode' instead."
2. "Record each object's Go field order in the schema (x-mcr-order) (Recommended)". "Extracted from Go and checked by
   the extraction test; the generator follows it."
3. "Build that decoder in P4 (Recommended)". "The round trip holds for every number, not just today's."
4. "Generate toSessionEvent() now". "Pulls P5's work forward."
5. "Sealed WireEvent + WireUnknown; open enums as String constants (Recommended)". "wire_gen.dart; nullable as T?;
   base64 as String; raw as Object?; legacy names accepted on receipt. New values never break an old phone."
6. "Count it as caught by both rows by design, as with CG1 (Recommended)". "Same rule you used for the goal-token
   break."
7. "Add the Flutter SDK's bin to the laptop's user PATH, scripted over ssh (Recommended)". "One host change; every
   tool finds it."
8. "Fail when `flutter --version` differs from CI's pinned version (Recommended)". "Same rule as the Go half."

**Rows moved by ruling 4 (MADR AD65).**

* Into P4: D3's generated half, and D5's Dart half for every type (P5's keyed types, P6's rest).
* P5 keeps:
  * S4a and S4b (Dart);
  * G5a;
  * D2 for the keyed types;
  * D3's `identified_plans_test.dart` half;
  * the swap of the nine keyed-snapshot types behind `SessionEvent.fromJson`.
* P6 keeps D2 for the rest, DC1, and the swap of every other type.

**P4, amended.** Rows: W9, D1, D3 (generated half), D4, D5 (Dart, every type), D6, N13a, X5c, G6d, G6w, G8w (Dart
half), OR1, NT1, WP1, DV1.

| Step | Rows | Work |
| --- | --- | --- |
| 1 | WP1 | `scripts/windows-flutter-path.py` and its test; run once against the laptop; prove `flutter --version` over `run-on-host --need windows` |
| 2 | OR1 | Extraction emits `x-mcr-order` (S1 compares it); `wiregen.py` validates it; the schema regenerated |
| 3 | DV1 | `wiregen.py`'s Dart target checks `flutter --version` against `ci.yml`'s `FLUTTER_VERSION` |
| 4 | AD64 to AD66 | The Dart emitter: the decoder, the classes, the Go-wire-form encoder and `toSessionEvent()`, written to `apps/mobile/lib/data/protocol/wire_gen.dart` |
| 5 | D1, D3, D4, X5c, D5, NT1 | `wire_gen_parity_test.dart` and `wire_corpus_test.dart`, red first against an emitter stub |
| 6 | D6, N13a | `ws_compression_test.dart`: the direct dial and the relay's inner dial offer `permessage-deflate` |
| 7 | W9, G6d, G6w, G8w | `TestPubspecHasNoCodegenDependency`; `make wiregen-check-dart` in the `flutter` job (`working-directory: '.'`), in `make preflight` and in `ci-windows-local.ps1` |
| 8 | docs | `AGENTS.md`'s generated-code note, `docs/architecture.md`, and `apps/mobile/docs/` where the protocol models are described |

Exit: from `apps/mobile`, `run-heavy -- flutter test test/wire_gen_parity_test.dart test/ws_compression_test.dart test/wire_corpus_test.dart`,
exit 0; E-gen-go; E-gen-dart; E-dart; E-py; E-rec; E-plant for each row (D1 under AD67); `make ci-windows` on the
laptop, now with the Dart half; `make preflight` on this Mac and the Linux machine; one `code-reviewer` pass.

#### P4 step 1, 2026-12-02: stopped; case 7's premise was wrong

`scripts/windows-flutter-path.py` and its test (7 cases) are written. Run against the laptop twice, it printed
"already on the user Path; nothing changed" both times. The SDK `bin` was on the user `Path` before P4: the
registry value is `REG_SZ`, and a plain ssh session's PATH holds it.

The 127 that case 7 reported came from `run-heavy`: "cannot start flutter: [WinError 2] The system cannot find
the file specified". run-heavy starts the program without a shell, and Windows `CreateProcess` does not resolve
`flutter.bat` from a bare `flutter`. With a shell or the file's full name, it works:

* `run-on-host --need windows -- flutter.bat --version` exits 0 and prints "Flutter 3.47.9";
* `run-on-host --need windows -- sh -c 'flutter --version'` exits 0 and prints "Flutter 3.47.9".

G8w is not affected: `ci-windows-local.ps1` runs the generator inside Git Bash, and `shutil.which` honours
PATHEXT. Options, for the owner:

1. **(Recommended)** Keep the script as an idempotent check-and-repair for a rebuilt laptop. Amend AD68 and WP1: the
   proof is `run-on-host --need windows -- flutter.bat --version`, and the case 7 premise is corrected. Cost: record
   edits only.
2. Delete the script, since no host change is needed. WP1 becomes the `flutter.bat` proof alone. Cost: no repair
   tool if the laptop is rebuilt.
3. Make `run-heavy` resolve `.bat` and `.cmd` through PATHEXT on Windows, under the available-dev-hosts record, so
   a bare `flutter` works. Cost: a change and record in another repository; P4 waits for it or takes option 1 meanwhile.

**Ruled, 2026-12-02: option 1.** "Keep the script as a check-and-repair, fix the record, prove with flutter.bat; note
run-heavy as a follow-up (Recommended)". AD68 and WP1 are corrected (MADR Amendment T). WP1's proof,
`run-on-host --need windows -- flutter.bat --version`, exited 0 with "Flutter 3.47.9" above. The coordinator puts the
`run-heavy` follow-up on the dotfiles ledger. P4 continues at step 2.

#### P4 note, 2026-12-02: a Dart test run hung the Mac's heavy queue

The run-heavy job `0251-p4-dt` ran `flutter test --coverage` over P4's three test files. It started at 20:22 and
failed at once: "FileSystemException: writeFrom failed ... output.dill (OS Error: No space left on device, errno =
28)", then "The Dart compiler exited unexpectedly". The disk was full; this was not a P4 compile error. The Flutter
tool did not exit, sat at 0% CPU with no `flutter_tester`, and held the queue for 2 h 40 min with six entries
waiting. The coordinator found it; its one process was stopped. The disk had 223 GiB free when it was checked
afterwards.

From now on, every Flutter test command P4 queues runs under `timeout -k 30 1800`. plant.py's Dart plants are
already bounded: 900 s each, and 900 s for setup.

#### P4 built, 2026-12-02: passes 1 and 2, plants, the branch audit, the review and the gates

**Pass 1 (steps 2 to 8).**

* `x-mcr-order`: the extraction emits it and S1 compares it; it was red on 144 defs and the schema was filled from
  Go's order. The generator validates it.
* DV1's pin check.
* The Dart emitter: `wire_gen.dart`, 4,400 lines, analyzed clean.
* The three Dart test files and the Go tests for W9, G6d and G6w (G6d red first). The Python cases for OR1 were red
  first.
* The Dart parity and corpus tests were written after the emitter; each was seen to fail through its plant.
* `ws_compression_test.dart` asserts today's behaviour, so it passed at once; its plants prove it.
* `IOWebSocketChannel.connect` takes no `compression` argument. So the D6 and N13a plants dial through
  `WebSocket.connect(..., compression: CompressionOptions.compressionOff)`, which is the record's plant in
  substance.
* Go's own encoder confirmed the escape test's expected text. Go writes a received `\ud800` back as U+FFFD; the Dart
  encoder writes a lone surrogate as `�` (AD64).

**Branch audit.** Python: tests were added for every untaken branch of the new generator code.

* Raw and nullable fields, and unsupported shapes refused by path.
* Enum-constant collisions.
* A non-list `x-mcr-order`.
* A `ci.yml` without `FLUTTER_VERSION`, and unreadable `flutter --version` output.

Dart: coverage of `wire_gen.dart` over the two test files left the following unhit, now covered by synthetic
frames and a runtime test:

* the decoder's `null` literal, end-of-input and bad-character paths, and upper-case hex;
* `WireNumber`'s equality, hash and `toString`;
* the encoder's refusal of a non-wire value;
* four nested defs no corpus frame holds: `Artifact`, `AttachmentInfo`, `SessionMode` and `ToolDiff`;
* the `artifact` event;
* each class's "not an object" path.

After that every line was hit. Pass 2 added the `DateTime` getters, which the parity test now reads for every
frame.

**Review (code-reviewer): FIX REQUIRED, 5 Important and 2 Minor, fixed in pass 2.**

1. A `[T, "null"]` field Go always writes was written as T's zero. It is now written as `null`, as Go writes a nil
   pointer or slice. AD64 is amended in place.
2. AD64's `DateTime` getter was missing. It is generated as `<name>Time`.
3. No frame held a pointer field at `0`, or QuestionItem's typed fields, or `limit_window_minutes`. An `[X5c]` case
   and two synthetic D1 frames now hold them.
4. NT1's 2^53+1 was in an integer field. It is now in `cost_usd` and `amount` too.
5. `windows-flutter-path.py` did not import on Python 3.9 (`list[str] | None`). It now has
   `from __future__ import annotations`; `make test-scripts` passes on 3.9 and on 3.14.

Minors:

* AD69 now says "the first line that starts `Flutter` and a space".
* AD66: the generator refuses `x-mcr-legacy` until P7 builds its reading.

Recorded follow-ups, not built:

* A Go `uint64` above 2^63-1 (`seq`) reads as null in Dart.
* On a wrongly typed field, `SessionEvent.fromJson` throws where the generated parser gives null. P5's swap must
  decide which it keeps.
* `make wiregen` with no flags needs the pinned Flutter on every host, by AD69.

**Plants** (go-shared `plant.py` at `e4deec5`):

* Go: 4 of 4 caught alone (OR1, G6d, G6w, W9).
* Python: 7 of 7 caught alone (OR1 twice, DV1, WP1, and three W27 plants for the pass 2 fixes).
* Dart: 9 of 10 caught under their forbid lists (D1, D3, D4, X5c twice, NT1, D6, N13a). The tenth,
  `nt1-number-field-as-double` (every `number` field read as a double), is caught by NT1 and also fails D1 and X5c,
  because their frames hold number fields.
* By AD67, D1's plant is also caught by X5c.

**Open, for the owner: three plants overlap beyond AD67's D1 case.**

* `x5c-json-encode` (X5c's own plant) also fails NT1: `[NT1] every number keeps its text [E]`.
* `nt1-number-field-as-double` also fails D1 and X5c.
* Each overlap is the same encoder or decoder checked by two rows.

**The hang.** See the note above. Every Flutter run P4 queued after it ran under `timeout -k 30 1800`.

**Gates.**

* `make ci-windows` on the laptop: passed twice, after pass 1 and after pass 2, with A5c (the Dart half) comparing
  1 file.
* `make preflight` on the Linux machine: passed after pass 2, with the Dart check.
* `make preflight` on this Mac: passed at the end, under `timeout`; Flutter ran 1,837 tests, all passing, with 3
  skipped.
* The pass 2 parity tweak (the `DateTime` getter check) is test-only, and the Mac preflight runs it.

**Ruled, 2026-12-03.** The owner's ruling, quoted exactly: "Yes, record both as caught by their row plus the named
others (Recommended)". AD67 is extended (MADR Amendment T). The failure sets:

* `x5c-json-encode`:
  * `[X5c,D5] acpagent-agent-notice: each frame round-trips byte for byte [E]` (its own row);
  * `[NT1] every number keeps its text [E]`: the run that forbade NT1 stopped on this line.
* `nt1-number-field-as-double`:
  * `[NT1] every number keeps its text [E]` (its own row; caught once D1 was allowed);
  * a `toSessionEvent() equals SessionEvent.fromJson [E]` line (D1): the full run's forbid hit it, through the
    synthetic question frame's `"min":1`;
  * X5c, by its frames with number fields.

**The hang's cause.** The disk was full, which was transient: the Mac had 223 GB free after the stop and 373 GB on
the coordinator's check.

**P4 state: built, plants judged.**

* Go: 4 of 4 caught.
* Python: 7 of 7 caught.
* Dart: 10 of 10 caught under AD67 as extended.
* Gates as recorded above.

**P4 committed, 2026-12-03: master `9aad31d5`.** The coordinator's clean-clone gate passed: records, the Go and Dart
drift checks, test-scripts, preflight with 1,837 Flutter tests, and the home-path guard. P5 waits for 0254, which
restores `artifact` and supersedes AD59 and S6x, then starts with its re-ground on top of 0254.

#### P5 re-ground and missing-cases review, 2026-12-03: stopped before code on open cases

Re-grounded at `95a286fa`, which has 0254 (Amendment U) and 0255 on top of P4.

What still holds:

* `_isBatchableEvent` (`apps/mobile/lib/state/transcripts_notifier.dart:56-71`) lists the nine types the schema
  marks `x-mcr-batch`.
* `TestOpKeywordsMatchTheReducers` and `testdata/wire-ops.json` are unchanged.
* `identified_plans_test.dart` exists.
* 0254 changed seven lines of `wire_gen.dart` (the `artifact` frame) and none of P5's code.

The app parses events at `mcremote_client.dart:2984`, `:3519-3521`, `:3578-3580` and `:3614`, each from a
`jsonDecode` map. Open, for the owner:

1. **The swap's input.** `SessionEvent.fromJson` receives `jsonDecode` maps, where numbers are `num`. The generated
   readers take `WireNumber`, so a swapped type would lose every number (`seq`, counts). Options:
   1. **(Recommended)** The generated readers also accept a `num`. Text-keeping holds wherever `wireDecode` was used,
      and P13, which needs exact text for the hash, moves the client onto `wireDecode`. Cost: one reader change.
   2. Move the client onto `wireDecode` now, at the four call sites. Cost: P13's client work pulled forward.
   3. Re-encode each map and decode it with `wireDecode`. Cost: a second parse per frame.
2. **A wrongly typed field.** `SessionEvent.fromJson` throws (`as String?`), but the generated parser gives null for
   that one field. Options:
   1. **(Recommended)** Lenient. A swapped type keeps the rest of the frame, as D7's "open on receipt, never throws"
      says, and a test pins it. Cost: a behaviour change on malformed frames.
   2. Keep today's throw for swapped types. Cost: generated code that throws, against D7.
   3. Lenient, but counted in diagnostics. Cost: P8's counter pulled forward.
3. **D2 has no oracle.** D2 compares the Dart reducer's fold with `state.json`, but no corpus case has a
   `state.json`; K2 and the fold arrive in P10. Options:
   1. **(Recommended)** At P5, D2 folds each corpus case through the reducer twice, by the hand parser and by the
      swapped path, and the two transcript states must be equal (D5's "the swap changes nothing"). `state.json`
      stays with K2 in P10.
   2. Write the `state.json` files now. Cost: P10's Go fold pulled forward.
   3. Move D2 to P10. Cost: the swap lands with only D1's per-event parity.
4. **S4a's Dart half (`wire_tables_test.dart`) has no defined check.** Comparing a generated op table with
   `testdata/wire-ops.json` would repeat the Go half. Options:
   1. **(Recommended)** Generate `wireOps`, `wireKeys` and `wireBatchable` in `wire_gen.dart`. For each of the nine
      swapped types, drive `TranscriptsNotifier` with two frames and assert the fold the op names: `replace` drops
      the old list; `upsert` by key keeps others; S4b's absent list keeps the old one. Also assert DC1's "transcript
      unchanged" for `diagnostics_changed`. The other types get theirs in P6. Cost: a behavioural test per type.
   2. Compare the generated table with `wire-ops.json`. Cost: a duplicate of the Go half.
   3. Move S4a's Dart half to P10.
5. **G5a's shape.** Options:
   1. **(Recommended)** `_isBatchableEvent` reads the generated `wireBatchable`, and `wire_tables_test.dart` pins it
      to today's nine types.
   2. Keep the hand-written switch and test it against the generated set, which needs `@visibleForTesting`.
   3. Both.
6. **The row count.** Amendment U says "Rows now: 187 live", but Amendment T left 201 and U amends two in place.
   Options:
   1. **(Recommended)** Correct the count to 201 with a dated note.
   2. Recount every live row.
   3. Leave it.

Not open:

* D3's `identified_plans_test.dart` half passes today; after the swap it runs through the generated path.
* Plants on op or batch keywords edit `wire_gen.dart`'s generated tables directly, because a schema-only plant never
  reaches the Dart test.
* Every Flutter run goes under `timeout -k 30 1800`.
* The Mac, Linux and laptop hosts are as in P4.

#### Deviation entry, 2026-12-03: P5's cases ruled (MADR Amendment V); P5 amended

The owner's rulings, quoted exactly:

1. "Move the four app call sites onto the exact-text decoder now". "Pulls P13's client work forward."
2. "Stay lenient (never throws on receipt), pinned by a test (Recommended)".
3. "Fold each corpus case through both parsers; require equal transcript state (Recommended)".
4. "Generate the op/key/batch tables in Dart and test each swapped type's merge rule through the reducer
   (Recommended)".
5. "The app reads the generated batchable set; a test pins it to today's nine (Recommended)".

**The sixth case** was a fact. `scripts/count_record_rows.py` (new, with `count_record_rows_test.py`) counted 199
live rows before Amendment V and 207 after it. (Its first version gave 200 and 208; the review found that it missed
S5, struck in its Condition cell.) Amendment U's "187" is corrected in place.

**From P13** (MADR AD70): no row moves whole. P5 takes the receive side of AD25 and AD64: the four call sites decode
with `wireDecode`. P13 keeps X3, X4, X4a, X5a, X5b, X12, the hash encoder and the hash.

**P5, amended.** Rows: W28, CS1 to CS4, FB1, LN1, D2, S4a and S4b (Dart), G5a, D3 (`identified_plans_test.dart`
half), RC1.

| Step | Rows | Work |
| --- | --- | --- |
| 1 | RC1 | The counter and its test (done with this entry) |
| 2 | S4a, G5a | `wireOps`, `wireKeys` and `wireBatchable` generated; `_isBatchableEvent` reads `wireBatchable` |
| 3 | AD70, LN1, FB1 | `wire_frames.dart`: `decodeFrame` (with its fallback) and `sessionEventFromWire`; `Envelope.wirePayload` |
| 4 | CS1 to CS4 | The four call sites move onto the facade |
| 5 | all | `wire_frames_test.dart`, `wire_tables_test.dart`, and D2's fold case in `wire_corpus_test.dart`, red first |
| 6 | docs | `AGENTS.md` and `docs/architecture.md`'s generated-code notes; `apps/mobile/docs/architecture.md`; `CHANGELOG.md` (a malformed field of the nine keyed types no longer loses its event) |

Exit: from `apps/mobile`, `run-heavy -- timeout -k 30 1800 flutter test` over `test/wire_gen_parity_test.dart`,
`test/wire_corpus_test.dart`, `test/wire_tables_test.dart`, `test/wire_frames_test.dart`,
`test/identified_plans_test.dart` and `test/ws_compression_test.dart`, exit 0. Then:

* E-gen-go, E-gen-dart, E-dart, E-py and E-rec;
* E-plant for each row, with by-design overlaps cited per AD67 and its 2026-12-03 extension;
* `make ci-windows` on the laptop;
* `make preflight` on this Mac and on the Linux machine, under `timeout`;
* one `code-reviewer` pass.

#### P5 built, 2026-12-04: the build, the branch audit, the review, the plants and the gates

**Build.** Steps 1 to 6 as tabled.

* The new tests were red first: they would not compile against the missing tables, facade and helpers.
* The S4a scenarios infer each type's fold from the reducer and compare it with `wireOps` and `wireKeys`.
* The call-site tests drive a local TLS daemon. They prove the call site through `wireTreeReads`, and AD71 through
  the lenient frame.

**Branch audit.** Coverage of the changed code, run on the Linux machine:

* `wire_frames.dart`: every line hit.
* The client's four sites and `Envelope`: every new branch hit, after two tests were added (a live event sent as
  the bare payload; an envelope with no tree or no object payload).
* The lines still unhit there are older code: the `else if (e is Map)` arms and error paths.

**Review (code-reviewer): FIX REQUIRED, 1 Critical, 2 Important and 3 Minor; all fixed.**

* **Critical.** The row counter missed a strike in a Condition cell (S5). It now treats any struck cell, and the
  "Superseded rows above are struck in place" list, as dead, with a test case for each. The counts are 199 before
  Amendment V and 207 after; both statements are corrected.
* **Important.**
  * CS1 to CS3 now serve the frame with a wrong-typed field, so AD71 is shown at each call site.
  * The `replace` scenarios' second frames now leave the list out, so `replace` is told apart from an unkeyed
    upsert. `approval_summary` keeps a shorter list instead: its reducer ignores an empty list.
* **Minor.**
  * `AGENTS.md` names the tables and `wire_frames.dart`.
  * G5a's test name now says what it checks; that the app reads `wireBatchable` rests on the code at
    `transcripts_notifier.dart:60`.
  * A frame that is not an object has a test.
* **Open questions, settled.**
  * S5b stays live: R5b retired its test, not its outcome.
  * Nesting: `wireDecode` overflowed the stack at depth 10,000 where `jsonDecode` did not. It now refuses depth
    above 1,000 with a `FormatException`, so the frame takes the fallback, with a test and a plant (AD70 amended).

**Plants** (go-shared `plant.py` at `e4deec5`, every Flutter command under `timeout -k 30 1800`): 14 of 14 caught.

* Python: RC1 twice and G5a.
* Dart: CS1 to CS4, FB1 twice, LN1, D2, S4a, S4b and G5a.
* LN1's plant (the facade reads a swapped type with `SessionEvent.fromJson`) is caught by LN1 and also fails CS1 to
  CS3. Those serve the same lenient frame through the same facade: a by-design overlap, as AD67 and its 2026-12-03
  extension rule for one code path checked by two rows.

**Gates.**

* `make ci-windows` on the laptop: passed.
* `make preflight` on the Linux machine: passed under `timeout`; Flutter ran 1,899 tests, all passing.
* `make preflight` on this Mac: passed under `timeout`; Flutter ran 1,896 tests, all passing, with 3 skipped.

**P5 state: built, plants judged.**

**P5 committed, 2026-12-04: master `7890d88a`.** The coordinator's clean-clone gate passed: check-records, the Go and
Dart drift checks, test-scripts, preflight with 1,896 Flutter tests, and both guards.

#### P6 re-ground and missing-cases review, 2026-12-04: stopped before code on open cases

Re-grounded at `7890d88a`. The facade (`wire_frames.dart`) sends nine types through the generated parser.

P6's scope, from MADR AD65 and Amendment V:

* the other 29 types move onto the generated parser;
* D2 for them;
* DC1, with AD45's reducer merge and sheet reload;
* S4a's Dart half for the other types.

`DiagnosticsSheet` (`lib/features/chat/diagnostics_sheet.dart`) loads its report in `initState`, and nothing in the
app reads `diagnostics_changed` today. `SessionEvent.fromJson` is used 37 times across 10 test files, and in `lib`
by the facade, `WireUnknown` and FB1's fallback. Open, for the owner:

1. **`SessionEvent.fromJson` after P6.** AD70 says it is "D1's and D2's oracle until P6 retires it". Once every type
   is swapped, though, the facade, `WireUnknown` and the fallback still read plain maps through it. The generated
   readers take only `WireNumber`, so they cannot read a plain map. Options:
   1. **(Recommended)** Keep it. It stays D1's and D2's oracle and the reader for the fallback and for unknown types.
      P6 swaps every known type at the facade, and a later record retires it. Cost: two parsers stay in the code.
   2. Retire it now. The generated readers also accept `num`, so plain maps work. D1 and D2 move to frozen golden
      dumps, and the 37 test uses are rewritten. Cost: a large test rewrite, and the live oracle is lost.
   3. Retire it from `lib` but keep a frozen copy under `test/` as the oracle. Cost: the copy can drift from the app,
      though nothing in the app uses it.
2. **S4a's Dart half has no observable rule for five ops.** AD73 defines a check only for `replace` and `upsert`.
   The other 29 types use five more ops:
   * `append`: `assistant_message_chunk`, `thought_chunk`;
   * keyed `upsert`: `tool_call`, `tool_call_update`, the six `codex_*` types, `compaction`;
   * `status`: the permission and question requests and their resolutions, `session_status`, `turn_complete`;
   * `set`: `session_capabilities`, `session_goal`, `session_title`, `usage_update`;
   * `remove`: `transcript_remove`;
   * `point`: the rest, with `diagnostics_changed` checked under DC1.

   Options:
   1. **(Recommended)** Define each op's check against the reducer, and test every type by it:
      * `append`: a second chunk joins the first's row.
      * `set`: the second value replaces the first, with no row.
      * `status`: the same item's status changes, with no new row.
      * `remove`: the named rows go.
      * `point`: each frame adds one row, or leaves the transcript unchanged for a type the reducer draws nothing
        for. Each such type is named and cited.
      * Keyed `upsert`: as in P5.

      Cost: a scenario per type.
   2. Check only that the generated table equals `testdata/wire-ops.json` for these types. Cost: it repeats the Go
      half.
   3. Move them to a later phase. Cost: S4a's Dart half stays partial.

Not open:

* DC1 is decided (AD45; its reducer, sheet and negative cases are named). The sheet is a `ConsumerStatefulWidget`,
  so a widget test with a fake report source can watch it reload.
* The `testdata/wire-ops.json` entry for `diagnostics_changed` is re-cited to the merging reducer line, as AD45's
  review note asks.
* D2 over the whole corpus needs no new test, because the fold case already runs every case.
* CHANGELOG: AD71's leniency now covers every type, and DC1 changes the sheet's behaviour. Both entries are planned.
* The hosts are as in P5, with a timeout on every Flutter run.

#### Deviation entry, 2026-12-04: P6's cases ruled (MADR Amendment W); P6 amended

Rulings, quoted exactly:

1. "Keep it as oracle and fallback; a later record retires it (Recommended)".
2. "Define each rule's check through the reducer; test every type by its rule (Recommended)".

**Follow-up (RT1):** a later record retires `SessionEvent.fromJson`. Until then it is D1 and D2's oracle, the
unknown-type reader and FB1's fallback.

**P6, amended.** Rows: W29, SW1, S4a (every type, AD76), DC1, D2 (all types, through the existing fold).

| Step | Rows | Work |
| --- | --- | --- |
| 1 | SW1 | The facade reads every type in `wireOps` through the generated parser |
| 2 | DC1 | `SessionTranscript.diagnosticsChangedSeq`, the reducer merge, and the sheet reload; `testdata/wire-ops.json` re-cited |
| 3 | S4a | A scenario per type in `wire_tables_test.dart` |
| 4 | all | `diagnostics_changed_merge_test.dart`, and the swap cases in `wire_frames_test.dart`, red first |
| 5 | docs | `docs/guides/protocol-v1.md`'s `diagnostics_changed` paragraph, `apps/mobile/docs/`, the architecture notes, `CHANGELOG.md` |

Exit: the P5 test set, plus `test/diagnostics_changed_merge_test.dart`, under `timeout -k 30 1800`, exit 0. Then
E-gen-go, E-gen-dart, E-dart, E-py and E-rec; E-plant for each row; `make ci-windows`; and `make preflight` on the
Mac and on Linux, both under `timeout`. Then one `code-reviewer` pass.

#### P6 built, 2026-12-04: the build, the branch audit, the review, the plants and the gates

**Build.**

* The new tests were red first: DC1's merge and sheet tests and S4a's `diagnostics_changed` case did not compile
  without `diagnosticsChangedSeq`, and SW1's case failed on the hand parser.
* Every type in `wireOps` now goes through the generated parser.
* DC1 is in the reducer, in `SessionTranscript` and in the sheet. `testdata/wire-ops.json` cites the reducer line
  for `diagnostics_changed`.
* `wire_tables_test.dart` has a scenario for every type, and a test that the scenarios cover every key of `wireOps`.
* The reducer appends in place when a transcript owns its list (`growableItems`). Every count is therefore taken
  before the next frame; a count read afterwards would have made the "no new row" checks vacuous.
* The insert into the reducer moved 35 of the oracle's cites. The new `scripts/recite_wire_ops.py`, with its test,
  moves them. It starts from the committed oracle and follows each cited line through a diff of the cited file
  against HEAD, so a second run changes nothing. It refuses a cite it cannot follow. Re-deriving from HEAD gave the
  same 35 moves the oracle holds.

**Branch audit.** Coverage on the Linux machine: every changed line of `wire_frames.dart`, the reducer's DC1 arm and
the sheet's listener is hit. The tool's Python branches each have a test: an unreadable file, no committed copy, an
edited entry, a repeated anchor, and an unfollowable cite.

**Review (code-reviewer): FIX REQUIRED, 2 Important and 3 Minor; all fixed.**

* **Important.**
  * The protocol guide and the CHANGELOG said a provider emits `diagnostics_changed`. None does: no dialect
    implements `EngineEventNeedsDiagnostics`. The guide again says no provider emits it today, and that the phone is
    ready for it. The CHANGELOG bullet for the sheet is removed, because nothing visible changes yet.
  * `session_title`'s `set` was a cited no-op. Its set is now tested where it is folded, the sessions list
    (`sessions_screen_test.dart`), and AD76 says so.
* **Minor.**
  * A stale line cite in a test comment is gone.
  * The tool's rule for a repeated anchor could have picked the wrong line. It now follows the line by diff.
  * The CHANGELOG's leniency entry now says "of a type it knows".
* **Open questions, settled as follow-ups, not built.**
  * A history rebuild or a cache restore starts `diagnosticsChangedSeq` again from the retained events. DC1's "never
    lowered" holds within the reducer, and a later rise reloads an open sheet once, which does no harm.
  * A reload that lands during the sheet's skill refresh clears `_busy` early. This is older code, and DC1 adds one
    more way to reach it.

**Plants** (go-shared `plant.py` at `e4deec5`, every Flutter command under `timeout -k 30 1800`):

* Python: 2 of 2 caught, both S4o.
* Dart: 5 of 5 caught alone: SW1, S4a twice (`tool_call` and `session_title`), and DC1 twice (reducer and sheet).

**Gates.**

* `make ci-windows` on the laptop: passed.
* `make preflight` on the Linux machine: passed under `timeout`; Flutter ran 1,936 tests, all passing.
* `make preflight` on this Mac: passed under `timeout`.

**P6 state: built, plants judged.**

**P6 committed, 2026-12-04: master `5649e7a0`.** The coordinator's clean-clone gate passed: check-records, the Go and
Dart drift checks, test-scripts, preflight with 1,933 Flutter tests, and both guards.

#### P7 re-ground and missing-cases review, 2026-12-04: stopped before code on open cases

Re-grounded at `5649e7a0`. P7, per Amendment C's table and Amendment A's body, covers "the remaining payload classes,
with D1 and D5 extended; the cache fixture test (AD7)". Its rows are D1 and D5 (payload cases) and C1.

What the tree holds:

* The schema has 116 `protocol.*` and `provider.*` defs. Their shapes include 8 maps, 1 `x-mcr-legacy`, 2
  `x-mcr-raw`, 1 base64 and 19 nullable fields; AD63, AD64 and AD66 decide how each is written.
* The app reads payloads two ways: hand-written classes for some (`SessionMeta`, `DeviceInfo`, `SessionDiagnostics`
  and others in `models.dart`), and inline map reads in `mcremote_client.dart` for the rest.
* `testdata/wire-corpus/` holds event frames only; there is no payload corpus.
* The transcript cache has tests but no stored fixtures. It writes and reads `ChatItem`s by their hand-written
  `toJson`, which no generated code touches (AD7).

Open, for the owner:

1. **How far P7 goes with payloads.** Options:
   1. **(Recommended)** Generate Dart types for every payload def, with the decoder and encoder P4 built. Check them
      against the hand-written classes where those exist, and round-trip them against Go's bytes. Swap no reader in
      P7: the client's readers move with the feature that uses them (P9's negotiation for `auth`). Cost: types the app
      does not read yet.
   2. Generate them and swap every client reader now: the hand classes and the inline map reads at once. Cost: a large
      client change with no corpus behind most of it.
   3. Generate only the payloads the phone receives, not the requests it sends. Cost: P9 generates the rest.
2. **D1's and D5's payload cases have no corpus.** Options:
   1. **(Recommended)** A Go test writes `testdata/wire-payloads/<def>.json`: each payload root marshalled from a value
      built in the test, named for its def, checked like S6c (regenerated with `-update-corpus`). D5's Dart half
      round-trips each file byte for byte. D1 compares the generated parse with the hand-written class wherever one
      exists. Cost: a value per root; there are 84 `protocol.*Payload` roots.
   2. Drive the real `internal/ws` handlers to emit each payload, as P3 drove the producers. Cost: one handler setup
      per payload type, much larger.
   3. Synthetic payloads in the Dart tests only. Cost: D5's "byte for byte in both languages" is not met.
3. **C1 is vacuous as written.** There are no cache fixtures, and the cache never passes through generated code. So
   C1's plant ("a generated enum's `toJson` changes a stored value's case") cannot be made. Options:
   1. **(Recommended)** Write the cache's fixtures now from today's writer, as goldens: one transcript per `ChatItem`
      kind. C1 loads and re-saves them byte-identical. The plant changes a stored field in `ChatItem.toJson`. C1 then
      guards the cache format against every later swap. Cost: a fixture set and one test.
   2. Strike C1: AD7 already keeps the cache format, and no generated code reaches it. Cost: no guard if a later
      phase moves the cache onto generated types.
   3. Keep C1 for the phase that moves the cache, which no phase plans. Cost: a row with no phase.

Not open:

* The shapes are decided: maps written with sorted keys (AD63), legacy accepted on receipt (AD66), raw as `Object?`,
  base64 as `String`, nullable as `T?` written as `null`.
* The generator's refusals of maps and of `x-mcr-legacy` are lifted in P7.
* The hosts are as in P6, with a timeout on every Flutter run.

#### Deviation entry, 2026-12-04: P7's cases ruled (MADR Amendment X); one question before code

Rulings, quoted exactly:

1. "Generate Dart types for all, check them; swap no app readers yet (Recommended)".
2. "A Go test builds one value per payload type and writes them as fixtures (Recommended)".
3. "Write golden cache fixtures now; the check reloads and re-saves them byte-identical (Recommended)".

**Open, for the owner: how the 84 values are built.** Ruling 2's option text says "84 hand-built values". Counted
on the schema, the 84 roots hold 318 top-level fields and reach 69 nested defs with 434 more, so about 750 fields typed
by hand. Options:

1. **(Recommended)** A schema-guided filler in the Go test builds each value. It sets every field to a deterministic
   value of its Go type: a string from the field name, 1 for numbers, true, one-element slices and maps, and non-nil
   pointers. Where the schema lists an enum, it takes the first listed value, so every fixture validates on send.
   Hand overrides apply only where a value must make sense, such as a fixed time or an id shape the scrub knows. Cost:
   the values are uniform rather than realistic, but every field is set, which hand-building would not guarantee.
2. Hand-build all 84, as the option text says. Cost: about 750 typed fields, and a field a value leaves out goes
   untested.
3. Hand-build the payloads the phone receives, and fill the requests it sends. Cost: two methods in one test.

**Ruled, 2026-12-04: option 1.** "A schema-guided filler in the Go test, with hand overrides where a value must make
sense (Recommended)". The roughly 750-field count is the evidence. PL3 (every field set) is added, with a plant.
P7 builds under the standing brief.

#### P7 build, 2026-12-04: stopped on a C1 finding

**Built so far, all green except the one C1 case below.**

* `internal/wire/payloads_test.go`: the schema-guided filler, PL1, PL2 and PL3. All 84 fixtures under
  `testdata/wire-payloads/` are written. Each validates on send, has no leak, and sets every field; no hand override
  was needed.
* `corpus.Updating()` exposes `-update-corpus` to `internal/wire`.
* The Dart target, rebuilt on a recursive `Shape`, generates every reached `protocol.*` and `provider.*` def.
  * Maps are written with sorted keys, and the ordered-list legacy form is read by index.
  * `event.Event` inside a payload is a `WireEvent`.
  * Every class implements `WireValue`.
  * `wirePayloadReaders` maps each of the 84 roots to its reader.
  * `wire_gen.dart` is about 10,000 lines and analyzes clean.
* `wire_payloads_test.dart` (generated once, by a throwaway script, from the hand classes' constructors): D5 round
  trips all 84 fixtures byte for byte. D1 compares 16 hand-written classes field by field with their generated
  types; `AuthMethod.configuredKnown` is named as skipped, because the hand parser derives it.
* The generator tests cover maps, the legacy form, the other legacy shapes it refuses, the registry, and events in
  payloads. 87 pass.
* `transcript_cache_fixture_test.dart` (C1): golden fixtures for every `ChatItem` kind and for the control state,
  written by the cache's own writer.

**The finding.** C1's `control` fixture, a transcript holding modes, collaboration modes and a goal but no items, is
saved with `"nextSeq":0` and does not re-save byte-identical: it reloads with `nextSeq` 1. The cause is
`decodeTranscriptCachePayload` (`apps/mobile/lib/data/chat/transcript_cache.dart:79-82`): "if (nextSeq <= 0)" it
rebuilds the value from the items, which gives 1 for an empty list. It is older behaviour, outside this record's
rows. It is harmless in use, because `nextSeq` only has to exceed the items' seqs, but it is exactly the drift C1
exists to catch. Options:

1. **(Recommended)** Rebuild `nextSeq` only when the stored value is missing or negative, so a stored 0 stays 0. A
   unit case and C1's `control` fixture pin it, and the CHANGELOG has no entry, because nothing visible changes.
   Cost: a one-line change to the cache decoder.
2. Leave the decoder, and change the `control` fixture to hold one item as well. Cost: C1 then skips the one case
   that does not round-trip.
3. Leave both, and record the `control` case as a known exception to C1. Cost: C1's claim has an exception.

**Ruled, 2026-12-04: option 1 (row NS1).** "Rebuild the number only when missing or negative, so a stored 0 stays 0
(Recommended)". The fix is made red first, with unit cases and a plant, and C1's `control` fixture pins it.

#### P7 review, 2026-12-04: fixed within the record; two questions for the owner

**Review (code-reviewer): FIX REQUIRED, 3 Important, 3 Minor and 3 open questions.**

Fixed under AD63, AD64 and AD66 as written, and recorded in AD77 and AD78:

* I1: a null map or list item Go writes, such as `CodexExecutionWritePayload.env`'s `map[string]*string`, is kept as
  null, and a raw field sent as JSON null is written back. Before, both were dropped.
* I2, as the hand override the filler ruling allows: an event inside a payload is a real `notice` frame, and PL3
  skips events.
* M1: map keys sort by code point, which is Go's UTF-8 byte order.
* M2: PL2's replacer now unescapes.
* M3: an absent event is written as Go's zero event.
* Q2: the reach follows property refs.
* Q3: AD77 names every def family it reaches.
* Each fix has a test: generator cases, and `wire_payloads_edges_test.dart` for a null map value, a raw null,
  Unicode key order and a prefix key.

Plants so far:

* Python: 4 of 4 caught.
* Go: PL1 caught alone. PL2's plant fails [PL2] and [PL1], and PL3's fails [PL3] (137 lines) and [PL1] (36), by
  design: PL1 checks that each fixture equals the filler's output.
* The 7 Dart plants are queued.

The coverage run passed 442 tests on Linux under WSL. The lines still unhit are the null and zero arms of always-written
fields, and a few time getters.

**Open, for the owner.**

1. **I3: uniform fixtures leave paths untested.** Every number is 1, every map has one key, and no fixture holds a
   null or a zero value. So swapped numeric keys and the null and zero arms of always-written fields go untested.
   Options:
   1. **(Recommended)** Two additions to the filler ruling's values. Numbers come from a counter, 1, 2, 3 in
      field order, so swapped keys show. Each root also gets a zero-value fixture,
      `testdata/wire-payloads/zero/<def>.json`: Go marshals the root's zero value, and D5 round-trips it. The zero
      set covers the null and zero arms. Cost: 84 more fixtures, and the filled values are less uniform than the
      ruling's "1 for numbers".
   2. Only the zero-value set. Cost: swapped numeric keys stay untested.
   3. Leave them as they are; the hand-written edge tests cover keys. Cost: the null and zero arms stay untested.
2. **Q1: a stored `nextSeq` of 0 with items.** NS1 now loads it as 0, where it used to be rebuilt. The reducer would
   then stamp a new item with seq 0, the same seq an older item holds. Today's writer raises `nextSeq` with every
   item, so no saved file holds this; it could only come from a hand-edited or damaged file. Options:
   1. **(Recommended)** Rebuild `nextSeq` when it is missing, negative, or not above the highest item seq. A stored
      0 with no items stays 0, and a unit case pins the items case. Cost: NS1's rule widens from "missing or
      negative".
   2. Leave it, since nothing writes such a file, and pin today's load with a unit case. Cost: a damaged file could
      give two items one seq.
   3. Rebuild only for a stored 0 with items. Cost: a narrower special case than option 1.

**Ruled, 2026-12-04.**

* I3: "Number filled values 1, 2, 3… and add a zero-value fixture per payload (Recommended)".
* Q1: "Rebuild the number when missing, negative, or not above the highest item's (Recommended)".

AD78 and NS1 are amended, and PL1 covers the zero set. Both are built red first, with plants. Then every P7 plant
runs on the final tree, and the three host gates run once.

#### P7 built, 2026-12-04: I3 and Q1, every plant on the final tree, and the gates

**I3.**

* The filler numbers its values from a counter, and each root has a zero-value fixture
  (`testdata/wire-payloads/zero/`, 84 files) that PL1 checks and D5 round-trips. The zero set found no bug.
* PL2 allows Go's zero time (`0001-01-01T00:00:00Z`), which the zero set holds and which is not a real time.

**Q1.** NS1 is widened, red first: `nextSeq` is rebuilt when it is missing, negative, or not above the highest item seq.
The rebuilt value is unchanged: one past the highest item seq, and 1 when there are none.

**A raw field sent as JSON null.** The first Dart plant for it was not caught. Both raw fields the generated code
holds today are always written, so null and the marker come out the same, and that Dart test was vacuous for today's
schema. The check now sits where the behaviour lives:

* a generator case for an omitted raw field (`_raw`, `?`);
* a runtime case for the marker in `wireEncode` and `wirePlain`.

**Plants** (go-shared `plant.py` at `e4deec5`, Flutter under `timeout`), all run on the final tree:

* Python: 5 of 5 caught.
* Dart: 9 of 9 caught: D1 twice (a dropped field, swapped numbers), D5 four times, C1, NS1 twice. Where a plant also
  fails a second row, that is by design under AD67 and its extensions: D1 with D5, and NS1 with C1's `control`
  fixture.
* Go: PL1 twice, caught alone. PL2's plant also fails [PL1], and PL3's also fails [PL1], by design: PL1 checks the
  filler's output.

**Gates.**

* `make ci-windows` on the laptop: passed.
* `make preflight` on the Linux machine: passed under `timeout`, on the final tree.
* `make preflight` on this Mac: passed under `timeout`, 2,139 Flutter tests with 3 skipped.

**P7 state: built, plants judged.**

**P7 committed, 2026-12-04: master `fd04aabd`.** The coordinator's clean-clone gate passed: 191 files tracked,
check-records, the Go and Dart drift checks, test-scripts, preflight with 2,139 Flutter tests, and both guards.

#### P8 re-ground and missing-cases review, 2026-12-04: stopped before code on open cases

Re-grounded at `fd04aabd`. P8 covers AV1, V2a, V3, V4 and V5 (AD6, AD52):

* inbound requests are checked;
* outbound events are checked;
* release builds do not validate;
* the phone counts what it receives;
* `history.json` keeps an invalid event and warns.

What the tree holds:

* The Go validators exist (`internal/wire/validate_gen.go`, P3).
* The debug build is `make debug`, tag `debugpprof`, as in `internal/debugserve`.
* `Store.LoadHistory` is at `internal/session/store.go:314`, and outbound events pass through `Manager.emitEvent` and
  its siblings (`internal/session/commands.go:1582-1681`).
* The phone's diagnostics sink is `ErrorRecorder`, shown by the Recent errors screen.
* No code uses `testing.Testing()`.
* About 26 tests send invalid requests on purpose (`bad_payload` cases in `internal/ws` and `internal/relay`).

Open, for the owner:

1. **How "a test build fails" (AD6) works.** Inbound requests and outbound events both fail a test build, but many
   tests send invalid requests on purpose, and some build odd events on purpose. Options:
   1. **(Recommended)** In a test binary (`testing.Testing()`), each violation is recorded in `internal/wire`. A shared
      helper fails the test that caused it, unless that test called `wire.ExpectViolations(t)` first. The deliberate
      `bad_payload` tests make that call. Cost: a call in each such test, and a helper the server's test setup
      installs.
   2. A test build panics on a violation, and the deliberate tests run with validation switched off. Cost: those
      tests stop checking that the frame is invalid.
   3. Fail only through a dedicated test that sends the corpus and the fixtures through the real edges, with no
      enforcement in other tests. Cost: AD6's "a test build fails" holds for those frames only.
2. **Which validator checks an inbound request.** The schema has a def for every payload but no map from an envelope
   `type` to its payload def, and the server decodes payloads in many handlers. Options:
   1. **(Recommended)** A schema keyword, `x-mcr-request`, names the envelope types each payload def carries. The
      generator emits the map. The server's dispatch validates `env.Payload` against it before the handler runs, and
      a test checks that every type the dispatch handles is in the map. Cost: one keyword on about 40 defs.
   2. A hand-written map in `internal/wire`, checked against the dispatch. Cost: the map lives outside the schema.
   3. Validate inside each handler, against the struct it decodes into. Cost: one change per handler, easy to miss.
3. **The Dart validators were never built.** AD52 said they "arrive with P4's Dart target"; P4 did not build them,
   and V4 needs them. Options:
   1. **(Recommended)** Generate them in P8, alongside the Go ones. A parity test runs both over the wire corpus,
      the payload fixtures and a set of invalid frames, and requires the same violation paths. Cost: a second
      validator emitter.
   2. V4 counts only what the generated parser already notices: unknown types, and fields of the wrong type that read
      as null. Cost: not the schema's validation.
   3. Leave V4 for a later phase. Cost: the phone half of AD6 waits.
4. **Where the phone counts violations.** "Counted in diagnostics" (AD6, V4) names no surface. Options:
   1. **(Recommended)** An in-memory count per type and path, shown as one line on the Recent errors screen in debug
      and profile builds. The first violation of each type and path is also recorded through `ErrorRecorder`.
      Cost: a small counter and one UI line.
   2. Record every violation through `ErrorRecorder`. Cost: a busy log.
   3. A debug log line only. Cost: not visible on the device.

Not open:

* The debug build is the `debugpprof` tag (V3: a release build lacks it).
* V5's warning once per file naming the first `seq` is decided.
* The CHANGELOG gets its first entry for validation (W14).
* `docs/guides/protocol-v1.md` gains "open on receipt, closed on send".
* Every Flutter run goes under a timeout; non-race Linux runs go through `run-on-host --need linux` with no `--race`.

#### Deviation entry, 2026-12-04: P8's cases ruled (MADR Amendment Y); P8 amended

The rulings are quoted in Amendment Y. P8's rows: W31, TB1, RV1, DV2, PC1, AV1, V2a, V3, V4 and V5.

| Step | Rows | Work |
| --- | --- | --- |
| 1 | RV1 | `x-mcr-request` on each request payload def (the generator validates it); the Go and Dart maps generated; `TestRequestTypesMapped` against the server's dispatch table, red first |
| 2 | TB1, AV1 | `internal/wire`: the violation sink, `ExpectViolations`, and a `wiretest` helper for `Track`. Dispatch validates by the map: test builds record, release and debug count per type and path and warn at most once a minute; tag the `bad_payload` tests with `ExpectViolations` |
| 3 | V2a, V3 | Outbound: `Manager.emitEvent` and its siblings validate. A test build records; a `debugpprof` build logs at error, counts and sends; a release build skips it. `TestOutboundValidationOffInRelease` checks the build tags |
| 4 | V5 | `Store.LoadHistory` keeps an invalid event and warns once per file with the first `seq` |
| 5 | DV2 | The Dart checker emitter, with `testdata/wire-invalid/` (one frame per rule); the parity test in Go (writes each side's paths) and in Dart |
| 6 | V4, PC1 | The phone validates received events and payloads in debug and profile builds; the counter; the Recent errors line; the first violation of each type and path through `ErrorRecorder` |
| 7 | docs | `docs/guides/protocol-v1.md` ("open on receipt, closed on send"); `CHANGELOG.md` (validation's first entry, W14); `AGENTS.md` (`ExpectViolations`, `x-mcr-request`) |

Exit:

* `go test -count=1 -run 'TestInboundRequestValidation|TestEmitValidatesAgainstSchema|TestOutboundValidationOffInRelease|TestLoadHistoryKeepsInvalidEventAndWarns|TestViolationFailsItsTest|TestRequestTypesMapped|TestInvalidFramesViolate' ./internal/...`,
  exit 0.
* From `apps/mobile`, under `timeout`, `flutter test test/wire_validation_test.dart test/wire_validation_parity_test.dart`,
  exit 0.
* E-gen-go, E-gen-dart, E-pre, E-vet, E-test, E-race, E-dart, E-py and E-rec.
* E-plant for each row.
* `make ci-windows` on the laptop, and `make preflight` on this Mac and on the Linux machine, under `timeout`.
* One `code-reviewer` pass.

Non-race Linux runs go through `run-on-host --need linux` with no `--race`.

**Hand-off.** The agent that built P3 to P7 recorded these rulings and this plan, and stopped before code: its context
was near its limit, and P8 is large. A fresh agent builds P8 from this entry and Amendment Y.

#### P8 first check, 2026-12-04: stopped before code on three open cases

Re-grounded at `fd04aabd`. The coordinator's brief asked, before step 2, whether AD80 can charge a violation raised on
a server goroutine to the right test. No code was written.

**The first check: what was found.**

* No test in the module calls `t.Parallel()`. `git grep -n 'Parallel' -- '*.go'` finds two lines, neither a call:
  a string in `internal/cli/service/task_compare_test.go:154` and a comment in
  `internal/provider/httpagent/provider_test.go:72`. So at any instant one test runs per package binary.
* The edges are built in `internal/ws` and `internal/session`; the only other caller is the live-tagged
  `internal/provider/grok/live_silent_test.go:42`. A source scan finds 128 of `internal/ws`'s 195 tests and 169 of
  `internal/session`'s 243 building a `ws.Server` or `session.Manager`, inline or through one of 37 helpers. There is
  no shared setup: `internal/ws` alone has 23 separate `ws.New` calls, and neither package has a `TestMain`.
* Server goroutines outlive their test.
  * `ws.Server` has no `Close` that waits for its goroutines, and `session.Manager` has no shutdown.
  * The tests stop with `httptest.Server.Close`, which forgets a hijacked connection
    (`net/http/httptest/server.go:634-641`). So neither the WebSocket read loop, nor `dispatchAsync`'s goroutines
    (`internal/ws/server.go:961`), nor the provider pump (`internal/session/manager.go:1760`) is waited for.
  * A violation such a goroutine raises after its test ends is charged, under "the running test", to whichever test
    runs next.

So "the running test" is unique, but it is not always the test that caused the violation. And AD80's "the package's
test setup" does not exist as one place.

**Open, for the owner.**

1. **How AD80 finds the test that caused a violation.** Options:
   1. **(Recommended)** The edge keeps its test.
      * In a test binary, `ws.New` and `session.NewManager*` keep the test tracked when they are built, and charge
        every violation they raise to it, on any goroutine and at any time. A straggler is charged to its own test,
        and this stays exact if tests ever run in parallel.
      * `wiretest.Track(t)` goes into the 37 helpers and the inline constructions, about 300 tests, one line each.
      * Building an edge with no tracked test, in a test binary, panics naming the missing call.
      * A violation raised after its test has ended fails the package's run, naming that test.
      * Cost: about 300 one-line edits, and a hook in two constructors.
   2. AD80 as written: the test running when the violation is raised. Track is in the same places, and a `TestMain`
      in each package fails the run on a violation raised while no test is tracked. Cost: a straggler can fail the
      next test, a wrong and flaky failure.
   3. Track only the deliberate tests (`ExpectViolations`). Any other violation fails the package's run through a
      `TestMain`, naming the edge, type and path, but not the test. Cost: ruling 1's "fails the test that caused it"
      becomes "fails the package".
2. **Request types that carry no payload.** RV1 maps every handled type to one payload def. Seven types decode no
   payload: `ping`, `session.list`, `session.pending_asks`, `receipts.list` and `devices.list` ignore it, and
   `codex.runtime.read` and `codex.doctor.run` refuse anything but none, `null` or `{}` (`decodeCodexGlobal`,
   `internal/ws/codex_handlers.go`). The phone sends `payload: {}` for four of them (`mcremote_client.dart:3123`,
   `:3373`, `:3412`, `:3616`) and none for the codex two. Options:
   1. **(Recommended)** One hand-written def, `request.Empty`: an object with no properties, closed. It carries
      `x-mcr-request` for the seven. Dispatch validates a present payload against it, and skips an absent or `null`
      one. RV1 then holds as written. Cost: a def outside extraction, like the event union's.
   2. The map gives these seven no def, and dispatch skips them. The test requires each handled type either to be
      mapped or to be on that list. Cost: a second list beside the keyword.
   3. Leave them out of the map, and have the test name them as exceptions. Cost: RV1's "every request type" gets
      seven exceptions, held in a test.
3. **The phone has no map from a received envelope type to its payload def.** AD83 validates "each received event and
   payload". Events are checked against the event union. But `wirePayloadReaders` (`wire_gen.dart:568`) is keyed by
   def name, and nothing maps `auth_ok`, `session.list_result` and the other received types to a def. Options:
   1. **(Recommended)** `x-mcr-response`, a sibling of `x-mcr-request`, on each def the daemon sends as a payload.
      The generator emits that map too. A Go test fails when an envelope type `internal/ws` sends with a payload def
      is unmapped, or when the map names a type it never sends. Cost: a second keyword on about 45 defs, and a
      second scan test, with a row and a plant.
   2. The phone validates events only; response payloads wait. Cost: AD83's "and payload" is narrowed.
   3. A hand-written Dart map from response type to def. Cost: a hand-kept list, with no Go check.

**Readings taken, not open** (the owner may overrule):

* AV1's count is in memory, read by its test; no new surface shows it (AD6 names none).
* Dispatch checks the inbound envelope (`protocol.Envelope`, Receive) as well as its payload. AD56 left the envelope
  "unchecked until P8".
* V5 checks `history.json` events in the Receive direction: the daemon is reading the file, and D3 keeps an unknown
  open value.

**Found in passing:** `markdownlint-cli2 --no-globs "docs/decisions/0251-*.md"` (v0.23.2) exits 1 on the committed
records: 46 MD032 and MD038 findings at `fd04aabd` (42 in the PLAN, 4 in the MADR), and 4 more in the uncommitted P8
entries above this one. The repository's config skips `*MADR*` and `*PLAN*` files by glob, so no gate has run it. E-rec's lint step
fails at HEAD. This entry adds no finding.

**P8 state: not started.** No source, test, schema or generated file is changed.

#### Deviation entry, 2026-12-04: the first check's cases ruled (MADR Amendment Z); P8 amended

The rulings are quoted in Amendment Z (AD84 to AD88). P8's rows are now W31, W32, TB1 to TB3, RV1, RS1, EN1, LG1,
DV2, PC1, AV1, V2a, V3, V4 and V5. The step table above changes as follows:

| Step | Rows | Work, added to the step above |
| --- | --- | --- |
| 1 | RV1, RS1 | `request.Empty` (hand-written, like the event union) carrying the seven payloadless types; `x-mcr-response` on each def `internal/ws` sends; both maps generated for Go and Dart; `TestResponseTypesMapped` type-checks `internal/ws` |
| 2 | TB1 to TB3, AV1, EN1 | `ws.New` and `session.NewManager*` keep the test tracked when built (AD84); `Track` in the edge-building helpers and inline tests; dispatch checks the envelope and skips an absent or `null` payload |
| 7 | LG1 | `make markdownlint-records` in `make preflight`; the 50 findings fixed (done with this entry) |

The 50 findings are fixed by blank lines around lists and one code span reworded in each record (`` `Flutter` and a
space ``). `markdownlint-cli2@0.24.0`, the version `make markdownlint-docs` pins, now exits 0 on both records.

The exit adds `TestEdgeWithoutTrackPanics`, `TestLateViolationFailsTheRun` and `TestResponseTypesMapped` to the Go
`-run` list, and `make markdownlint-records`. `make preflight` runs `go test -race`, so its Linux run takes `--race`.

**AD85 corrected, ruled 2026-12-04.** Step 1 found an eighth payloadless type, `providers.list`. The owner's ruling,
quoted exactly: **"Yes, all eight use the shared empty type (Recommended)"**. Option text: "Same intent as your ruling;
recorded as a fact correction." AD85 and RV1 say eight.

#### P8 build, 2026-12-04: steps 1 to 7, pass 1

Steps 1, 2 to 4 and 5 to 6 were built by three agents in turn, with no file shared between those running at once.

**Step 1 (RV1, RS1).**

* The schema gains `request.Empty`, `x-mcr-request` on 43 defs and `x-mcr-response` on 34. That maps 56 request types
  (8 of them to `request.Empty`) and 38 response types.
* `wiregen.py` checks both keywords. It refuses a malformed list, a type named twice, a keyword below the top level,
  and a type two defs name. It emits `requestDefs` and `responseDefs` in Go (`wire.RequestDef`, `ResponseDef`,
  `RequestTypes`, `ResponseTypes`) and `wireRequestDefs` and `wireResponseDefs` in Dart.
* `internal/ws/envelope_map_test.go` holds both tests. `TestRequestTypesMapped` reads the dispatch switch and
  `codexPhoneOperations`. `TestResponseTypesMapped` type-checks the package from `go list -export` data, in about
  4 s.
* Red: 56 lines like `[RV1] the dispatch handles "agent_sessions.list", but no def's x-mcr-request names it`, and 44
  `[RS1]` lines. Python: 10 failures and 1 error in `EnvelopeMaps`.

**Steps 2 to 4 (TB1 to TB3, AV1, EN1, V2a, V3, V5).**

* New files:
  * `internal/wire/violations.go`: the tracker, `ExpectViolations`, and counts per edge, type and path;
  * `debug_on.go` and `debug_off.go` (the `debugpprof` split);
  * `internal/wire/wiretest`;
  * `internal/session/outbound_validation.go` and `history_validation.go`.
* `ws.New` and `NewManagerWithLimits` keep the tracked test. Dispatch reports after the auth gate. All three
  `onEvent` sites check outbound events, and `LoadHistory` keeps an invalid event and warns once per file.
* The tracking rule (AD84's detail): subtests nest. `Track` of the tracked test is a no-op. `Track` of a test that is
  not a subtest of the tracked one fails it, so tests running at once cannot be tracked silently. A struct-literal
  `Server` has no tracker, so its first violation panics.
* `wiretest.Track(t)` is in 119 functions: `internal/ws` (20 files), `internal/session` (45), the grok live test and 4
  `internal/daemon` tests. The construction panic (TB2) shows none is missing: the whole `./internal/...` suite
  passes.
* The 5 deliberate bad-frame tests call `expectBadFrames(t)`. It opts them in, and fails a test that raised no
  violation.
* Two tests changed:
  * `TestAV026FilePlanInHistoryStillLoads` now expects exactly V5's one warning (`first_seq=1 events=3`);
  * `TestDurableHistorySurvivesManagerRestart` built a `turn_complete` with `text`, an invalid test frame, now fixed.
    No producer bug was found.
* Red, on the build: `[V2a] emitEventLocked: no outbound violation naming the type and field was charged: []` (and
  the pump's and `emitStoredEvent`'s); `[V5] 0 schema warnings, want one per file`; `[AV1] an invalid payload is
  dispatched unchanged: charged []`; `[EN1] … charged []`; `[TB2] session.NewManager: the panic does not name
  wiretest.Track: ""`.
* Red for TB1, TB3 and V3, which were written after their code. Each was shown red on a scratch clone at
  `fd04aabd`, holding only the test, a stub of the `wire` API with no behaviour, and the real `wiretest.go`:
  * TB1, exit 1: `violations_test.go:78: [TB1] the test that built the edge was not failed naming the violation: []`.
  * TB3, exit 1: `violations_test.go:183: [TB3] the run passed with a violation raised after its test ended:`.
  * V3, exit 1, with the tagged files set to validate in release:
    `outbound_tags_test.go:68: [V3] debug_off.go sets debugBuild = true, want false`. Without them it failed on the
    missing file instead.

**Steps 5 and 6 (DV2, V4, PC1).**

* `wiregen.py` writes a Dart checker per def (`wireValidate`, `wireValidateEvent`, `WireViolation`,
  `WireDirection`). It has the same paths and rule strings as Go: UTF-8 byte bounds, Go's date-time and base64
  leniency, and `strconv.Quote`'s escapes.
* `testdata/wire-invalid/`: 42 frames. Each names its def, its direction and its exact violations. The Go test
  (`TestInvalidFramesViolate`) and the Dart test (`wire_validation_parity_test.dart`) are each held to those
  expectations, and to zero violations on send over the corpus and both payload sets. Every rule Go words appears in
  some frame.
* The phone: `wire_validation.dart` validates in debug and profile builds only. `mcremote_client.dart` checks each
  decoded frame. `wireValidationProvider` records the first of each type and path through `ErrorRecorder`, and the
  Recent errors screen shows one line. A recorded entry names the type, path and rule, never a value.
* Red: 12 `AttributeError: … no attribute 'dart_validators'`; `[DV2] open ../../testdata/wire-invalid: no such file
  or directory`; the Dart test failed to load `wire_validation.dart`.

**Step 7.** `docs/guides/protocol-v1.md` gains "open on receipt, closed on send". `CHANGELOG.md` gets its first
validation entries (W14). `AGENTS.md` gets a P8 paragraph. LG1's gate is in place.

**Plants** (go-shared `plant.py` at `e4deec5`, every Flutter run under `timeout -k 30 1800`):

* Step 1: 3 of 3 caught alone: RV1, RS1, and a generator refusal. RS1's line is `[RS1] server.go:1396 sends
  "pair_error" with protocol.ErrorPayload, but no def's x-mcr-response names it`.
* Steps 2 to 4: 9 run; TB1, TB2, TB3, AV1, V2a twice and V3 caught alone. Two also fail a second row, by design under
  AD67 and its extensions (ruled 2026-12-04: **"Yes, by design, with their failure lines (Recommended)"**, "Same rule
  as earlier phases."):
  * EN1's plant (skip the envelope check) also fails `TestProxyBoundaryRejectsRawCodexJSONRPCInjection`:
    `[TB1] a test that sends invalid frames on purpose raised no schema violation`. That test's only violation is the
    envelope.
  * V5's plant (drop the invalid event) also fails `TestAV026FilePlanInHistoryStillLoads`:
    `historylog_test.go:167: loaded 0 of 3 events`. 0249's AR5b and V5 both keep history events.
* Steps 5 and 6: 6 of 6 caught alone: DV2 three times (a Dart checker skips required, Go's base64 alphabet, the
  generator), PC1, and V4 twice (rethrow; release validates).
* LG1: on a scratch copy with one blank line removed before a list, `make markdownlint-records` exits 2 with
  `MD032/blanks-around-lists` at line 2619.

**Branch audit.**

* Step 1: 11 breaks, all caught.
* Steps 2 to 4: 29 breaks, all caught. Three tests were added on the way: `TestCheckRequestEdges`,
  `TestCheckRequestUnmappedType` and `TestReleaseBranchesCountAndLog`. Unreachable error arms were removed.
* Steps 5 and 6: 67 breaks; 65 caught on the first run. Two generator branches were missed, the string-literal strip
  in `_dart_used` and a property ref to a whole def. Each got a unit case, and both are now caught.

**Checks on the build.**

* `make pre-add-check` on the changed Go files, `go build ./...`, `go vet ./...`, `make vet-tags`: exit 0.
* `run-heavy -- go test -count=1 ./internal/...`: exit 0.
* `make wiregen-check-go`, `make wiregen-check-dart`, `make test-scripts`: exit 0.
* From `apps/mobile`: `dart format`, `flutter analyze` and the full `flutter test` (2,158 passed, 3 skipped): exit 0.

**Not done in this entry:** the review and the host gates, recorded below.

#### P8 review, 2026-12-04: stopped on two findings that change decided mechanisms

The identifier guards pass on a scratch clone with the 42 `testdata/wire-invalid/` files tracked (exit 0 each).

**Review (code-reviewer): FIX REQUIRED, 1 Critical, 1 Important, 2 Minor, 3 open questions.**

* **Critical: the inbound count has no bound.** It is keyed by edge, type and path (`internal/wire/violations.go:257`),
  and an unknown property's path holds the client's key. Dispatch reports before authentication for `auth` and
  `pair.claim` (`internal/ws/server.go:765-772`). So one 1 MiB unauthenticated frame with about 100,000 distinct keys
  adds about 100,000 permanent map entries and as many warn lines, in release, on every frame. After auth, a made-up
  `type` adds keys too. AD6 and AD88 set no limit.
* **Important: a late violation does not fail the run on the edges it comes from.** AD84's panic (`violations.go:294`)
  is recovered on the WebSocket read loop by `net/http` (`server.go:1960`, "http: panic serving") and in
  `dispatchAsync` (`internal/ws/server.go:1032`). Only the provider pump lets it through. `TestLateViolationFailsTheRun`
  raises it on a bare goroutine, so it does not show this.
* **Minor.** `wire_validation.dart:124`: a throwing recorder stops the rest of a frame's count. The Recent errors line
  is read once per build.
* **Open questions.**
  * V5 warns on every `LoadHistory` of a file, so an old transcript warns on each load.
  * `TestReleaseBranchesCountAndLog` swaps `inTestBinary` and `clock` without a lock. `-race` has not yet run over
    `./internal/wire`.
  * The reviewer could not see the plant runs; they are in this PLAN.

**Open, for the owner.**

1. **The inbound count's bound.** Options:
   1. **(Recommended)** Count by shape. An unknown property counts under its parent path, and the key name is left out.
      A type with no request def counts under one `(unmapped)` type. After 256 distinct keys per edge, the rest go to
      `(overflow)`. At most one warn line per frame. A test sends many distinct keys and types, and asserts the count
      stays bounded. Cost: the count no longer names the stray key; the log line names the first.
   2. Check only after authentication (skip `auth` and `pair.claim`), with option 1's cap. Cost: the two frames a
      stranger can send go unchecked.
   3. A cap alone, with paths as they are. Cost: a peer can fill the cap and hide real violations.
2. **How a late violation fails the run (AD84; the ruled outcome is unchanged).** Options:
   1. **(Recommended)** The late violation is printed with its test's name, then `os.Exit(1)`, which no `recover`
      swallows. TB3 is extended through a `ws.Server` read loop and a `dispatchAsync` handler. Cost: the run stops at
      once.
   2. A late violation is kept in a list, and a `TestMain` in each edge package (`ws`, `session`, `daemon`, the grok
      live test) fails the run after `m.Run`, naming each one. Cost: four `TestMain`s; the failure comes at the end.
   3. Keep the panic, and skip the two `recover`s in a test binary. Cost: production recover paths depend on the build.
3. **V5's "one warning per file".** Options:
   1. **(Recommended)** Once per file per daemon run: a later load of the same file in the same process does not warn
      again. Cost: a small set of warned files.
   2. Once per load, as built. Cost: an old transcript warns on every load.
   3. Never again for a file once warned, kept on disk. Cost: a new file format field.

**P8 state: built, review open.** The minors wait with the fixes. The host gates have not run: the fixes change code.

#### Deviation entry, 2026-12-04: the review's questions ruled (MADR Amendment AA); P8 amended

The rulings are quoted in Amendment AA (AD89 to AD92), with their option text:

1. **"Count by shape (unknown keys under their parent, unmapped types under one bucket), cap 256 per edge, one log line
   per frame (Recommended)"**. "Bounded memory and logs; a test proves the bound."
2. **"Print the test name and violation, then exit the test binary with failure (Recommended)"**. "Can't be swallowed;
   the test extends through both paths."
3. **"Once per file per daemon run (Recommended)"**. "Visible, not repeated."

P8's rows gain W33, AV2, PC2 and PC3; AV1, TB3 and V5 are amended. The fixes, in order, each red first and each with
its plant:

| Fix | Rows | Work |
| --- | --- | --- |
| F1 | AV1, AV2 | `internal/wire/violations.go`: the count key by shape, the `(unmapped)` bucket, the 256-key cap with `(overflow)`, one log line per frame with the type and path cut; `TestCountIsBounded`; `TestInboundRequestValidation` counts by shape and gains an unmapped case |
| F2 | TB3 | `charge` prints and calls `os.Exit(1)` for a test that has ended; `TestLateViolationFailsTheRun` wants exit status 1; `TestLateViolationFailsTheRunThroughServer` runs the read loop and a `dispatchAsync` handler in child processes |
| F3 | V5 | `session.Store` remembers the sessions that warned; the V5 test loads twice from one store, then from a new one |
| F4 | PC2 | `WireValidation._count` catches a recorder's throw per violation |
| F5 | PC3 | `WireValidation` is a `ChangeNotifier`; Recent errors listens for its line |

Exit, added to P8's: `TestCountIsBounded` and `TestLateViolationFailsTheRunThroughServer` join the Go `-run` list.
Then the plants above, P8's plants that touch the changed code, a branch audit of the new branches, and one delta
`code-reviewer` pass on the fixes alone. Last, `make preflight` on this Mac and on the Linux machine, and
`make ci-windows` on the laptop.

#### P8 fixes, 2026-12-04: F1 to F5, pass 2

The review's findings are fixed by Amendment AA's rulings (AD89 to AD92). Each fix went red first, on this tree,
before its code.

**Red.**

* F1 (AV1, AV2): `count_bound_test.go:98: [AV2] one inbound frame of session.list with 1000 violations logged 1000
  lines, want at most 1`, and `[AV2] cut split a rune: "aé"`. `inbound_validation_test.go:141: [AV1] an invalid payload
  is dispatched unchanged: the count under session.list "/payload" rose by 0, want 1`, the same for the `(unmapped)`
  bucket, and `violations_release_test.go:62: [AV1] counted 0, want 2`.
* F2 (TB3): `violations_test.go:184: [TB3] the child exited with status 2, want 1` (the panic, on a bare goroutine).
  `late_violation_test.go:72: [TB3] the run passed with a violation raised after its test ended`, for the read loop and
  for `dispatchAsync`. The read loop's child printed `http: panic serving …` (`net/http/server.go:1963`), then `PASS`.
  The `dispatchAsync` child printed `ERROR ws async handler panic`, then `PASS`.
* F3 (V5): `history_validation_test.go:79: [V5] the second load in one daemon run warned 1 times, want 0`.
* F4 (PC2): `[PC2] a recorder that throws costs only its own record [E]`, with one key counted of two.
* F5 (PC3): `[PC3] the line follows the count while the screen is open [E]`, with `Found 0 widgets with text "1 wire
  violation; most often plan /entries (1)"`.

**The code.**

* `internal/wire/violations.go`: `countType`, `countPath` and `cut`; `Report` counts by shape. An edge holds at most
  256 keys, then counts under `(overflow)`, and a frame logs at most one line. `charge` prints and calls `os.Exit(1)`
  for a test that has ended. `validate.go`'s unknown-property rule is now a named constant.
* `internal/session`: `Store.historyWarned`, read and written under `s.mu`.
* The phone: `WireValidation` is a `ChangeNotifier`, `_recordFirst` catches a recorder's throw, and Recent errors wraps
  its line in a `ListenableBuilder`. The provider disposes the notifier.
* Tests added or changed:
  * `TestCountIsBounded`, `TestCountPathWithoutParent` and `TestCutKeepsRunes` are new.
  * `TestLateViolationFailsTheRunThroughServer` is new, with a test hook, `ReportFromAsyncHandlerForTest`.
  * `WantLateViolationExit` in `wiretest` holds all three TB3 cases to exit status 1.
  * `[V4] a check that throws never reaches the frame` keeps `observe`'s own catch covered, now that a recorder's
    throw no longer reaches it.
* Docs: `AGENTS.md`, the CHANGELOG entry and `docs/guides/protocol-v1.md` say what AD89 to AD91 changed.

**Made during the plants, so that each plant fails its own row alone.**

* EN1's case now sends `"token":null`, an envelope field of the wrong type, not an unknown key. The `(unmapped)` bucket
  moved to `TestCountsPerEdgeTypeAndPath`: an unmapped type has only envelope violations. AV1's Test cell names both.
* `TestCountIsBounded`'s cap loop charges a local tracker, as a test binary does, so V2a's logging plant does not
  reach it.
* The read-loop child of TB3 sends a payload violation, so TB3 does not lean on EN1's envelope check.

**Plants** (go-shared `plant.py` at `e4deec5` from a clean clone; Flutter under `timeout -k 30 1800`). Of the ten fix
plants, all ten were caught alone on the final tree:

* AV1: an unknown key counted under its own path; an unmapped type counted under its own name.
* AV2: the cap dropped; every violation of a frame logged; the path logged uncut.
* TB3: a panic instead of the exit (`late_violation_test.go:78`). V5: a warning on every load.
* PC2: the throw ends the frame. PC3: the count read unwatched; never notify.

P8's plants on the changed code were rerun:

* Caught alone: TB1, TB2, TB3 (drop the late violation), AV1 (refuse with `bad_payload`), V2a (panic in a debug
  build), V3, PC1, and V4 twice.
* V5's drop plant fails `TestAV026FilePlanInHistoryStillLoads` as before (`historylog_test.go:167: loaded 0 of 3
  events`). That overlap was ruled by design under AD67 in P8's build.
* EN1's plant: it fails only `TestProxyBoundaryRejectsRawCodexJSONRPCInjection` (`[TB1] a test that sends invalid frames
  on purpose raised no schema violation`), the overlap ruled by design under AD67 in P8's build. A first rerun
  also failed TB3's read-loop child, whose frame was an envelope key; that child now sends a payload violation,
  and the overlap is gone.

**Branch audit.** 19 breaks of the new branches. Every break failed a test.b01 and b03 (every inbound type unmapped, every path
trimmed) fail AV1's tests and AV2's. b13 (log with nothing due) panics in `TestCountIsBounded` as well as in AV1's.
b09 (the `keys` map not made) panics with `counts.mu` held, and the run times out. Each is a failure, so each break
is caught.

**Review.** `code-reviewer`, a delta pass on the fixes alone: APPROVE, with no findings. A second delta pass on the
three test changes above also returned APPROVE. It noted that AV1's Test cell named one test, and that cell now names
both. The reviewer noted, without making it a finding, that under AD90 a leaked goroutine from an earlier test that
raises a violation now ends the whole test binary.

**Checks.** `make pre-add-check` on the changed Go files, `go vet`, `dart format`, and `flutter analyze` (no issues)
all exited 0. So did `run-heavy -- go test -count=1 ./internal/wire/... ./internal/ws ./internal/session
./internal/daemon`, `make wiregen-check-go`, `make wiregen-check-dart` and `make markdownlint-records`. The identifier
guards `TestTrackedFilesUseOnlyPlaceholderHomes` and `TestCommittedFixturesCarryNoIdentifiers` passed on a scratch
clone with every file staged (exit 0 each).

**Gates on the final tree.**

* This Mac: `run-heavy -- timeout -k 60 5400 make preflight`, exit 0 (`preflight passed`).
* Linux (the Linux machine): `run-on-host --need linux --race -- make preflight`, remote status 0, exit 0. No data race;
  `-race` ran over `./internal/wire`, the earlier review's open question.
* Windows (the laptop): `run-on-host --need windows -- make ci-windows`, `ALL SELECTED CHECKS PASSED`, exit 0.

Each run started after the last code change. An earlier Linux and Windows pair, run before TB3's frame change,
also passed.

**Not done:** TB2's report from an edge no tracked test built (a struct-literal `Server`) still panics. That panic
could be swallowed by the same recovers. AD90 covers late violations only, so this is left as a follow-up.

**P8 state: built, reviewed and gated.** The coordinator stages and commits; nothing is staged.

#### Deviation entry, 2026-12-04: the untracked report ruled (MADR Amendment AB); F6

The owner ruled on the follow-up above, quoted exactly: **"Route it through the same print-and-exit path as late
violations (Recommended)"**. Option text: "Small change; can't be swallowed; one test expects exit 1." AD93 amends
TB2. The work is F6: `charge`'s `tr == nil` branch prints and calls `os.Exit(1)`. `TestEdgeWithoutTrackPanics` keeps
the construction panics, and `TestUntrackedReportExits` runs the report in a child process. Exit: F6's red and
its plant, a rerun of the TB plants and TB2's test, then one `make preflight` on this Mac and one `--race` preflight on
the Linux machine, with no new review, as the coordinator directed.

#### F6 built, 2026-12-04: pass 1

* Red, before the code: `violations_test.go:176: [TB2] the run passed with a violation no live tracked test could be
  charged with`. The child's own `recover` swallowed the panic, as an edge's would.
* The code: `charge` calls `failRun` (print, then `os.Exit(1)`) in both of its cases. The TB3 helper became
  `wiretest.WantViolationExit`, which takes the row it tags.
* Plants (go-shared `plant.py` at `e4deec5`): 5 run, 5 caught alone. TB2's new plant, panic instead of exiting, is
  caught by `TestUntrackedReportExits`. The four reruns are TB1, TB2 (build the edge silently), and TB3 twice.
* Checks: `make pre-add-check` on the four changed Go files and `go vet` exited 0, as did `go test -count=1
  ./internal/wire/...` and `TestLateViolationFailsTheRunThroughServer`.
* Gates, each started after the change:
  * this Mac, `run-heavy -- timeout -k 60 5400 make preflight`, exit 0 (`preflight passed`);
  * the Linux machine, `run-on-host --need linux --race -- make preflight`, remote status 0, exit 0.
* The coordinator directed that there be no new review, and none was run. Windows was not rerun.

The follow-up in the P8 fixes entry is closed by AD93. **P8 state: built and gated.** Nothing is staged.

#### P9 re-ground and missing-cases review, 2026-12-05: stopped before code on open cases

Re-grounded at `d892f8a2` (P8) and read again at `e50f0566`. Since P8 the tree has changed only by 0254's records,
its docs and one `live_opencode`-tagged test file (`git diff --stat d892f8a2 HEAD` over `internal`, `apps`, `schema`,
`scripts`, `testdata` and `Makefile`). P9 is Negotiation: Amendment C's table, Amendment A's P7 body, and "P9.
Negotiation, amended". Its rows are N1a, N2 to N8 and N10 to N12. N9 is superseded by X15 (P14), and N13 by N13a,
built in P4. `TestRelayCarriesWireNegotiation` left the exit with N13. AD77 (Amendment X) gives P9 one more job: "A payload type moves when the feature that reads it does", and the
P7 ruling's option text names "P9's auth". No code was written.

**Re-ground.**

* `internal/protocol/messages.go`: `AuthPayload` `:199-213`, `Caps` `:235-278`, `AuthOKPayload` `:281-307`,
  `PairClaimPayload` `:318-325`, `PairOKPayload` `:328-340`. None has a `wire` field.
* `internal/ws/server.go`:
  * the `client` struct is at `:133`, with `negotiated` at `:180` and `codexSurfaceVersion` at `:183`;
  * dispatch reports `auth` and `pair.claim` before the auth gate (`:765-772`; cases `:778`, `:780`);
  * `handleAuth` is at `:1181`, ignores a decode error (`:1183`), sets the Codex surface (`:1208`) and the caps
    (`:1221`);
  * `handlePairClaim` is at `:1279`, negotiates at `:1390-1400` and sets the caps at `:1398`;
  * `BroadcastEvent` is at `:348`.
* `internal/ws/liveness.go`: `caps` `:143-155`, `capsFor` `:158-196`.
* The phone:
  * the offers sit beside `codex_surface_version`: `pair.claim` at `mcremote_client.dart:2052-2053` (was
    `:2040-2041`) and `auth` at `:2278-2279` (was `:2266-2267`);
  * `ServerCaps.tryParse` is in `models.dart`, with `codex_surface` read at `:113` (unchanged). It supplies
    defaults for absent fields (`read_deadline_ms ?? 60000`, `history_ring ?? 800`, `max_frame_bytes ?? 1 << 20`);
  * `kSupportedProtocols` is at `models.dart:11`;
  * the generated `WireCaps` class (from `protocol.Caps`) is at `wire_gen.dart:2565`, read by no app code.
* Tests already there: `internal/ws/negotiation_test.go` holds `TestV1AuthOKIsByteIdentical` (`:65`),
  `TestV2NegotiationAndCaps` (`:114`) and `TestPairOKCarriesDisplayName` (`:306`). None asserts that `caps.wire` is
  absent, so N1a's plant fails only N1a's test. Phone fake-daemon harnesses exist (`ws_compression_test.dart`,
  `wire_validation_test.dart`).
* Fixtures that change when fields are added: `testdata/wire-payloads/protocol.AuthPayload.json`,
  `protocol.AuthOKPayload.json`, `protocol.PairClaimPayload.json` and `protocol.PairOKPayload.json`. PL3 requires
  every field set, so they regenerate with `-update-corpus` (AGENTS.md).
* The schema's revision is the `$id`'s last segment, `/1`. No Go or Dart constant carries a revision or a
  `schema_sha256` today. `x-mcr-feature` is a reserved generator keyword (`wiregen.py:49`) that no def uses.
* `internal/wire` already tells a test binary apart (`inTestBinary`, `testing.Testing`; P8).
* Docs to change: `docs/guides/protocol-v2.md`, "Capability block" (`:49`) and "Compatibility matrix" (`:241`).
* P8a is not built: the schema has no `relay.*` def, and `internal/relay` calls no validator.

**Open, for the owner.** Each case has three options, with the recommended one first.

1. **Phase order: P8a before P9.** Amendment C's table puts P8a after P8 and before P9, and it is unbuilt. Neither
   phase uses the other: P8a touches `internal/relay` and `relay_transport.dart`, and P9 touches `auth`, `pair.claim`
   and `caps`.
   1. Build P9 now and P8a after it, recorded as an order change. Cost: none in code; the table's order changes.
   2. Build P8a first. Cost: P9 waits a phase.
   3. Build both in one phase. Cost: a phase with two subjects, against the plan's one-subject rule.
2. **What the phone offers in P9.** `keyframe` arrives in P12 and `delta.keyed` in P14. A phone must never offer a
   feature it cannot handle: an APK ships on a tag, and a later daemon would honour the offer.
   1. Every v2 `auth` and `pair.claim` carries `wire: {"schema": "mcremote-wire", "rev": <n>, "features": []}`. The
      offered list is a constant, empty until P12, which the client takes as a constructor argument so that tests can
      offer the test-only ids. Cost: a new phone's `auth` gains one key, and a new daemon answers `caps.wire` with an
      empty list.
   2. Send no `wire` until P12. Cost: N2's, N3's and N8's phone halves have nothing to test in P9.
   3. Send it in debug builds only. Cost: debug and release differ on the wire.
3. **The test-only feature and N12.** AD8 says the test-only feature is "registered only under a test build tag". But
   `go test` sets no tag. N11 needs a feature that requires another, and no real pair exists before P14.
   1. A hand-written registry in `internal/wire`, where each feature has an id and the ids it requires. In a test binary
      (`inTestBinary`) two features register: `test.base`, and `test.dependent`, which requires `test.base`. N11 is
      tested on that pair; P14 adds `delta.keyed` requiring `keyframe` as a second N11 case. N12's test sets
      `inTestBinary` false and finds neither id; its plant registers them always. Cost: AD8's and N12's "build tag"
      become "test binary", amended in the MADR.
   2. A real build tag, `wiretest`, passed by every gate that runs these tests (`make test`, `make preflight`,
      `make ci-windows`, CI). Cost: four gates and CI change, and a plain `go test ./internal/ws/` skips the cases.
   3. The test-only ids live in `internal/wire`'s `_test.go` files. Cost: `internal/ws` cannot reach them, so N3 to
      N11 test a pure function, not the edge.
4. **Where feature ids live.**
   1. Hand-written on each side: Go's registry and Dart's offered list, each naming only what that side implements.
      `protocol-v2.md` lists the ids. `x-mcr-feature` stays unused until a feature changes what a def means (P12). Cost:
      two lists; N2's and N3's tests keep each honest.
   2. A top-level schema keyword listing ids and dependencies, generated into both languages. Cost: generator work, and
      a generated list says what exists, not what a side implements.
   3. Go only; the phone reads `caps.wire`. Cost: the phone cannot offer.
5. **`rev` and `schema_sha256`.** D8 needs both, and neither exists.
   1. `wiregen.py` emits `SchemaRev` (the `$id`'s integer) and `SchemaSHA256` (the hex SHA-256 of the schema file, with
      line endings read as LF) into `internal/wire/validate_gen.go` and `wire_gen.dart`. A Go test recomputes both from
      the file. Cost: none new; every schema edit already changes both generated files.
   2. Hand-kept constants. Cost: they drift.
   3. `rev` only. Cost: D8's `schema_sha256` is dropped.
6. **An offer with nothing in common.**
   1. `caps.wire` is present with `"features": []`, never `null`. The field has no `omitempty` and is built as an empty,
      non-nil slice (AD44: a nil slice encodes `null`). A test case pins `[]`. Cost: one constructor rule.
   2. Omit `caps.wire`. Cost: the phone cannot see the host's `rev` (N8).
   3. Omit `features` only. Cost: a third shape to read.
7. **Where `rev` and `schema_sha256` show (N8, "diagnostics only").**
   1. Every build: one line on the phone's Recent errors screen with the host's `rev`, the first 8 hex digits of its
      `schema_sha256`, the phone's own two, and the negotiated features. The daemon keeps the peer's `rev` on the
      connection and logs it at debug on auth. Cost: one UI line, one debug log, and a widget test.
   2. The Settings host detail. Cost: a screen that is not otherwise about diagnostics.
   3. Logs only. Cost: nothing on the device.
8. **N10's tracking half is vacuous in P9.** "Per-key tracking starts empty", but tracking arrives in P14.
   1. In P9, N10 tests renegotiation: a resume `auth` on a new connection with a different offer gets the new
      intersection, and one with no offer gets none. The plant keeps the device's previous features. The tracking half
      moves to P14 (X1 after a resume). Cost: N10 is split, amended in the MADR.
   2. Build an empty tracking map in P9 that nothing writes. Cost: a test of a map nothing uses.
   3. Move all of N10 to P14. Cost: renegotiation stays untested until then.
9. **N2's `session.state` half is vacuous in P9.** `session.state` arrives in P12.
   1. In P9, N2 checks that the phone turns no feature on when `caps.wire` is absent, whatever it offered. The
      `session.state` half moves to P12's K rows. Cost: N2 is split.
   2. Keep all of N2 for P12. Cost: the phone's fallback stays untested in P9.
   3. A stub `session.state` sender in P9. Cost: code for a feature not built.
10. **N6 cannot be seen on the wire.** A v1 `auth_ok` has no `caps`, so a feature set enabled on v1 shows in no frame.
    1. An internal test in `package ws` (an `export_test.go` accessor for the connection's features) checks that the
       set is empty on v1. Plant: set it on v1. Cost: one test-file accessor.
    2. Wait for a feature with visible behaviour (P12). Cost: N6 stays untested until then.
    3. Make the test-only feature change a frame. Cost: production behaviour for a test feature.
11. **N1a's goldens.** "One golden per feature". P11 and P24 change the `session_config` and `identified_plan`
    goldens, so the goldens include event frames.
    1. `TestNoWireOfferIsByteIdentical` (`internal/ws`): a v2 `auth_ok` and `pair_ok` with no offer have no `wire`
       key, and their key sets equal today's. One corpus frame per event type, sent by `BroadcastEvent` to a no-offer
       v2 connection, is byte-equal to its corpus line. The corpus is the golden; no new files. Cost: a corpus loop in
       a ws test.
    2. `auth_ok` and `pair_ok` only; events wait for P12. Cost: P11's golden has no test to land in.
    3. New files under `testdata/wire-goldens/`. Cost: a second copy of the corpus.
12. **The phone's auth readers (AD77).**
    1. Only `caps.wire` goes through generated code, the new def's class. `ServerCaps.tryParse` and the rest of
       `auth_ok` keep their hand-written readers and defaults. A later record moves them, beside RT1. Cost: AD77's
       "moves with the feature" read narrowly, and recorded so.
    2. Move `ServerCaps` onto `WireCaps`, with the defaults in a wrapper. Cost: a reader with no corpus behind its
       defaults changes.
    3. Hand-parse `caps.wire`. Cost: against AD77.
13. **The plant that overlaps: N3's "answer the daemon's whole list".** N11's case offers `test.dependent` without
    `test.base`, so any break of the intersection fails N11 too. N4's and N8's cases offer every registered id, so the
    whole list equals their answers and they pass.
    1. List N3's plant as caught by N3 and N11, by design (AD67), with both failure lines. Cost: none.
    2. Replace N3's plant with "drop the last common id". Cost: N4's and N8's cases then fail too, which is worse.
    3. Give N11 its own negotiation path. Cost: two code paths for one rule.
14. **Host and version-skew assumptions.**
    1. As in P8: the Flutter runs go on this Mac through `run-heavy` under `timeout -k 30 1800`; the Linux preflight
       runs through `run-on-host --need linux --race`; the laptop runs `make ci-windows` (it calls `flutter.bat`). A
       phone built at P9 paired with a daemon built at P8 makes the daemon count the unknown `wire` key and warn at most
       once a minute (AD89). No released daemon validates (v0.27.0 predates P8), so this is accepted. Cost: none; the
       heavy queue is shared and can run late (the P3 preflight of 0254 waited 10 minutes).
    2. Ship P8 and P9 in one release, as a stated rule. Cost: a release constraint.
    3. Have P8's daemon tolerate `wire` early. Cost: a change to a committed phase.

**Not open.**

* The offer is `json.RawMessage` on `AuthPayload` and `PairClaimPayload` (Amendment A's P7 body, "decoded from raw
  JSON"). It is extracted as `x-mcr-raw`, so a malformed offer is no schema violation. N5's test needs no
  `ExpectViolations`. D8's limits (an object, string ids, at most 32 ids, each at most 64 bytes, `schema` equal to
  `mcremote-wire`) are applied by the decoder. Any failure means no offer, and auth goes on.
* `caps.wire` is a typed def. Outbound validation (V2a) and the phone's check (V4) cover it.
* Every new test that builds a `ws.Server` calls `wiretest.Track(t)` (AD84). No test runs in parallel.
* Docs: `protocol-v2.md` gains a "Wire features" section and compatibility rows; `CHANGELOG.md` gets an entry.

**P9 state: not started.** No source, test, schema or generated file has changed.

#### Deviation entry, 2026-12-05: P9's cases ruled (MADR Amendment AC); P8a joins P9; P8a's re-ground stopped before code

The rulings are quoted in Amendment AC (AD94 to AD104). Eleven cases take the recommended option. Case 1 is "Both in
one phase", case 11 retires N1a in the owner's words, and case 12 is "Move the whole caps reader to generated types".

**P9, amended.** P9 is now negotiation and the relay's join plane together (AD94).

* **Rows.** P9's rows are W34, N2, N3 to N8, N10, N11, N12, NO1, NR1, NE1, ND1 and CR1. P8a's are W16 to W19 and RL1
  to RL6. N1a is retired (AD102). N2s moves to P12 and N10t to P14.
* **Falls with N1a.** `TestNoWireOfferIsByteIdentical` leaves the exits of Amendment C's P11 and P24, and so do "N1a's
  golden … gains" in their bodies.
* **Files added.** `internal/wire` (the registry, `SchemaRev`, `SchemaSHA256`); `scripts/wiregen.py` and its test;
  `internal/protocol/messages.go` (`AuthPayload.Wire`, `PairClaimPayload.Wire`, `Caps.Wire`); `internal/ws`
  (`server.go`, `liveness.go`, an `export_test.go`); the four auth and pair payload fixtures, regenerated. On the
  phone: `models.dart` (`ServerCaps` from `WireCaps`), `mcremote_client.dart` (the offer), and the Recent errors line.
  P8a's files are as Amendment K's deviation entry lists them.

*(2026-12-05, MADR Amendment AD: the rows above, this step table and the exit below are superseded by the next
entry's P9.)*

| Step | Rows | Work |
| --- | --- | --- |
| 1 | NR1 | `wiregen.py` emits `SchemaRev` and `SchemaSHA256` in Go and Dart; `TestSchemaRevisionAndHash` |
| 2 | N3 to N8, N11, N12, NE1 | the registry and its test-only pair; `wire` decoded from raw JSON with D8's limits; `caps.wire` on `auth_ok` and `pair_ok`; the daemon's debug log of the peer's `rev` |
| 3 | N6, N10 | the connection's feature set, renegotiated on every `auth`; the `export_test.go` accessor |
| 4 | NO1, N2, ND1, CR1 | the phone's offer; `ServerCaps` from `WireCaps`; the negotiated set; the Recent errors line |
| 5 | RL1 to RL6 | P8a, once its cases below are ruled |
| 6 | docs | `protocol-v2.md` ("Wire features", the capability block, the compatibility matrix); `ops-mcrelay.md` (the refusal); `CHANGELOG.md` |

Exit:

* `go test -count=1 -run 'TestWireFeaturesIntersect|TestMalformedWireOfferIsAbsent|TestWireOfferIgnoredOnV1|TestPairClaimNegotiatesWire|TestResumeRenegotiatesFeatures|TestTestFeatureAbsentInRelease|TestSchemaRevisionAndHash' ./internal/...`,
  exit 0.
* P8a's `TestWireSchemaCoversRelayFrames`, `TestRelayRefusesInvalidJoinPlaneFrames` and
  `TestRelayAcceptsTodaysJoinPlaneFrames`, exit 0.
* From `apps/mobile`, under `timeout -k 30 1800`: `flutter test test/wire_negotiation_test.dart
  test/server_caps_test.dart test/relay_join_refusal_test.dart test/relay_join_parity_test.dart`, exit 0.
* E-gen-go, E-gen-dart, E-pre, E-vet, E-test, E-race, E-dart, E-py and E-rec.
* E-plant for each row. N3's plant is caught by N3 and N11, by design (AD104).
* A branch audit of the new branches.
* `make preflight` on this Mac and, through `run-on-host --need linux --race`, on the Linux machine; `make ci-windows`
  on the laptop; non-race Linux runs through `run-on-host --need linux`.
* One `code-reviewer` pass.

**P8a re-ground, at `e50f0566`.**

* `internal/relay/protocol.go`:
  * the `Type…` constants are at `:18-30` (cited as `:19-29`);
  * `Envelope` is at `:33-38`, with `Payload json.RawMessage`;
  * the payloads are at `:41-81`: `RegisterPayload`, `JoinPayload`, `SessionPayload`, `TunnelPayload` (whose `Secret`
    is a "legacy fallback", `:67-68`) and `ErrorPayload`.
* `internal/relay/server.go`: the refusals at `:581-582`, `:700-701` and `:832-833` hold. Each handler already refuses
  a wrong first type (`:575`, `:694`, `:826`) and an invalid `host_id` (`:588`, `:707`).
* The host builds `register` and `tunnel` from these structs (`internal/relayhost/client.go:176`, `:257`).
* The phone:
  * the hand-built `join` frame is at `relay_transport.dart:133-140` (cited as `:134-139`);
  * its error mapping is at `:152-171`, with `permanent:` at `:168`;
  * a handshake failure goes through `_failHandshake` (`mcremote_client.dart:2421-2439`, cited as `:2409-2426`), which
    counts `_handshakeFailures` and stops auto-reconnect when the failure is permanent.
* `internal/wire` imports no other package of this module (`go list -deps`), so mcrelay can link it. Its validator,
  `wire.Validate(def, v, dir)`, is pure; the tracker and the count are separate calls.
* The schema has no `relay.*` def. The wire corpus and `testdata/wire-payloads/` hold no join-plane frame or payload.
* `internal/relay`'s `server_test.go` and `server_lifecycle_test.go` send `bad_payload` frames on purpose.

**Open, for the owner: P8a's cases.** No code is written until these are ruled. Recommended first.

1. **How mcrelay validates.**
   1. It calls `internal/wire`'s pure `Decode` and `Validate` on the `relay.*` defs, then refuses. It never reports to
      the tracker or the count, so relay tests need neither `wiretest.Track` nor `ExpectViolations`. Cost: mcrelay
      links `internal/wire`.
   2. As option 1, and it also counts each refusal by type and path (AD89's shape) and warns at most once a minute.
      Cost: a second count surface, at the relay.
   3. A separate generated validator inside `internal/relay`. Cost: a second Go emitter.
2. **Join-plane frames outside the relay's inbound check.** That is the relay's own sends (`register_ok`, `join_ok`,
   `dial`, `tunnel_ok`, the errors), the host's `register` and `tunnel`, and what the phone receives.
   1. Tests only: the relay's and `relayhost`'s tests validate every frame they send, as V2a does for events. The
      phone checks nothing on the join plane. Cost: a test hook in two packages.
   2. Nothing beyond RL1 to RL6. Cost: outbound join-plane frames go unchecked.
   3. As option 1, plus V4's debug-build check of what the phone receives on the join plane. Cost: a second phone
      check path.
3. **Corpus and fixtures for `relay.*`.** RL1 says "corpus frames use placeholders for `secret` and `tunnel_token`".
   AD78's fixtures cover only `protocol.*Payload`.
   1. Today's three join-plane frames are RL4's goldens, under `internal/relay/testdata/`, with placeholders. The relay
      payloads join `testdata/wire-payloads/` (the filler, PL1 to PL3, and D5's Dart round trip). The wire corpus stays
      session events, so RL4's plant fails RL4 alone. Cost: RL1's "corpus frames" read as "goldens".
   2. A join-plane case under `testdata/wire-corpus/`, validated by S6. Cost: RL4's plant also fails S6, an overlap to
      rule by design, and the corpus coverage tests must skip relay types.
   3. Goldens only, no payload fixtures. Cost: the generated Dart relay classes are round-tripped only through
      `join`'s encoder (RL5).
4. **RL6's one retry: what it counts per.**
   1. Per dial episode: reset by `join_ok` and by a connect the user starts, and held in `mcremote_client` beside
      `_handshakeFailures`. Cost: one counter.
   2. Per host, for the app's life. Cost: a later transient refusal never retries.
   3. Per relay transport. Cost: the transport is rebuilt on every dial, so the second refusal never turns permanent,
      and RL6's test would be vacuous.
5. **The refusal's message (RL2, "naming the type and the field").**
   1. `invalid <type> payload: <path>: <rule>`, for the first violation only, and never a value: `register` carries
      `secret`, and `tunnel` carries `token`. The close reason stays `bad_payload`. Cost: the message text changes.
   2. Keep today's message, and log the path. Cost: RL2's message does not name the field.
   3. Every violation in the message. Cost: an unbounded message, which needs a cut.

**For the owner, unchanged: rows and decisions of 0251 whose only purpose is compatibility (case 11).** One line each.
*(Ruled 2026-12-05, MADR Amendment AD; verified in the next entry.)*

* The driver "absent means today" (Amendment C), and the version-skew table: both exist for an older peer.
* D8, AD1 and K4a: "without `keyframe`, today's bytes". Features are negotiated, not always on, so that an old phone
  keeps working. This is the largest item.
* N2 and N2s (a new phone and an old daemon): ruled today as case 9, but they serve only an older daemon.
* N6: a v1 client. The phone speaks v2; v1 serves older clients.
* AD18 to AD21 and SC7 to SC10, with `x-mcr-op-when`'s unmarked branch:
  * `session_config`'s marker is sent unnegotiated on the legacy wire;
  * the phone merges unmarked frames for old bridges;
  * a saved session can mix marked and unmarked frames;
  * an older daemon can read a newer `history.json`.
* PP10: an old phone ignores the `plan_path` keys (a golden test).
* K7a and AD10's additive `state` and `schema_rev`, which an older daemon ignores; and X19, a rollback then an upgrade.
* D3 and S6i-b: v0.26 `history.json` `file` plans kept as open values, and validated with their known violations.
* V5 (with AD91): a `history.json` event that fails validation is kept and warned, for data an older daemon wrote.
* AD36's `x-mcr-legacy`, for `QuestionRespondPayload.answers`' pre-0109 array; and AD66 and AD77's "legacy names
  accepted on receipt".
* AD7, and C1 with AD79: the phone cache's format is frozen, and its golden fixtures re-save byte-identical.
* AD103's `ServerCaps` values for absent fields, which serve older daemons.
* RL4: today's phone and host frames are accepted at the enforcing relay, "so an old phone or host is not refused".
  Beside it is `TunnelPayload.Secret` (`protocol.go:67-68`), the legacy fallback, which is not a 0251 row.
* Mixed purpose, so not compatibility only:
  * GF1 and GF4 (generated Go structs byte-identical on the wire) also guard the refactor;
  * the open enums (AD2's `x-mcr-open`, S7, AD66's "a new value never breaks an old phone") also cover values an
    agent relays;
  * Amendment V (a field of an unexpected type is left empty) also absorbs a producer's bug.

**P9 state: not started.** P9's rows are decided, and P8a's five cases wait on the owner. No source, test, schema or
generated file has changed.

#### Deviation entry, 2026-12-05: compatibility retired (MADR Amendment AD); P9 collapses; P9r retires built compatibility code

The owner's two rulings are quoted in MADR Amendment AD (row W35): no design for backwards compatibility, and "Retire
all of them, negotiation included; phone and daemon are expected to match versions (Recommended)". This entry verifies
the list above, re-plans P9 to P25 and adds P9r. It puts two new cases (MM and SD) and P8a's five to the owner. No
code was written. Where an earlier phase body or exit names a test of a row struck here, this entry wins.

**The list, verified at `e50f0566`.** One line each. "Retired" means struck in the MADR, citing W35.

| Item | Verdict | Why |
| --- | --- | --- |
| The driver "absent means today", and the version-skew table | retired | they exist only for a peer of another version |
| D8, AD1, K4a | D8 retired; AD1 and K4a amended (always sent) | "Without `keyframe`, today's bytes" is negotiation |
| N2, N2s | retired | an older daemon |
| N6 | retired | a v1 client. Protocol v1 itself is older than 0251 (F1) |
| AD18 to AD21, SC7 to SC10, `x-mcr-op-when`'s `session_config` branch | AD18's marker, AD20's unmarked merge, AD21, SC7 to SC10 and the branch retired; AD19's partial merge and AD20's replace kept (AD107) | old bridges, old phones, mixed saved sessions and old daemons; the marker only told those frames apart |
| PP10 | retired | an old phone |
| K7a, AD10's additive `state` and `schema_rev`, X19 | X19 retired; K7a and AD10 kept in part | `state` and `schema_rev` stay (W4); the older-daemon reading and the rebuild from `events` go |
| D3, S6i-b | retired | a v0.26 file |
| V5 with AD91 | retired | data that another version wrote |
| AD36's `x-mcr-legacy`; AD66's and AD77's "legacy names accepted on receipt" | retired | one mechanism, the pre-0109 ordered `answers` array; the phone sends only the keyed form (`mcremote_client.dart:4238-4247`) |
| AD7, C1, AD79 | retired; AD7's fact (the cache holds `ChatItem`s) stands | an older cache on upgrade |
| AD103's `ServerCaps` defaults | the four numeric defaults retired; the omitted-field meanings kept | the daemon always sends `read_deadline_ms`, `ping_interval_ms`, `history_ring` and `max_frame_bytes` (no omit tag; `liveness.go:143-155`) |
| RL4 | kept, reason restated | the frames the current phone and host send must validate: a check of the schema, not of age |
| `TunnelPayload.Secret` fallback (`protocol.go:61-68`) | retired | an older host (the relay's opt-in, MADR 0017 D13) and an older mcrelay (the host's fallback, `relayhost/client.go:251-260`) |
| Added: N3, N4, N5, N7, N8, N10, N11, N12, NO1, NE1, X10 | retired | "negotiation included" |
| Added: D4, and the open event `type` and `plan_kind` | D4 retired; both enums close | daemon-defined (`acpagent/plans.go:35-41` maps two kinds and declines the rest); their openness served only skew |
| Added: `x-mcr-feature` | leaves the vocabulary | negotiation |
| Added: D12's "an older daemon ignores it", the driver "no backward-compatibility engineering beyond negotiation", AD33, the rollout's "in any order" | retired | skew |
| Mixed: GF1, GF4 | kept | the guard that the generated Go structs reproduce the hand-written ones |
| Mixed: the open enums (AD2, S7, AD66) | the agent-relayed enums stay open; `type` and `plan_kind` close | an agent may send an unlisted value |
| Mixed: Amendment V (AD71) | kept | a producer's bug, as well as skew |
| Not compatibility: AV1, FB1, `SessionEvent.fromJson` as oracle (RT1), NS1, N10t, N13a, X13a | kept | each serves a current case |
| 0254, 0255 | nothing to retire | 0254's option C, with its older-daemon row C5, was not chosen; 0255 is a version pin |
| Older than 0251: F1 to F5 (MADR AD116) | listed, not ruled | the question named 0251's rows |

**Re-plan, P9 onward.**

| Phase | Vanishes | Changes | Exit changes |
| --- | --- | --- | --- |
| P9 | the feature registry and its test-only pair; the offer's D8 limits; `features`; the `export_test.go` accessor; rows N2 to N8, N10 to N12, NO1 and NE1 | NR1 kept; ND1 (no features) and CR1 (no defaults) amended; RL4 restated; case MM's rows added | drops `TestWireFeaturesIntersect`, `TestMalformedWireOfferIsAbsent`, `TestWireOfferIgnoredOnV1`, `TestPairClaimNegotiatesWire`, `TestResumeRenegotiatesFeatures` and `TestTestFeatureAbsentInRelease`; `wire_negotiation_test.dart` becomes `wire_version_test.dart` (ND1, and case MM's phone half) |
| P9r | new | CX1 to CX6; S1s, S7 and GV3 amended | below |
| P10 | K7a's older-daemon and rebuild-from-`events` cases | K7a (`events`, `state`, `schema_rev`); S8 (no `session_config` branch); case SD's rows | `TestHistoryFileCarriesKeyedState`'s cases change; case SD's tests added |
| P11 | SC7 to SC10; the marker; the unmarked merge | SC1, SC4 to SC6, SC11 and SC12 amended; `session_config`'s op is `replace` | drops `TestSessionConfigMarkerIsAdditive`, `TestUnmarkedReadOfMarkedHistory`, `TestNoWireOfferIsByteIdentical`, `session_config_legacy_merge_test.dart`, `unknown_key_tolerance_test.dart` and `transcript_cache_fixture_test.dart`; `TestSessionConfigAlwaysFullWithMarker` becomes `TestSessionConfigAlwaysFull` |
| P12 | the `keyframe` registration; N2s | K4a (every page carries `state`); `key` on every keyed event to every connection (AD1); the phone sends `session.state` with no feature check | test names unchanged |
| P13 | nothing | nothing | unchanged |
| P14 | the `delta.keyed` registration; X10; N11's second case | X15 (two encodings); N10t stays | drops `TestNoDeltaWithoutFeature` |
| P15 | X19 | nothing | drops `TestRollbackUpgradeKeepsVersions` and `rollback_keyframe_test.dart` |
| P16 to P23 | nothing | GF1's and GF4's reason only | unchanged |
| P24 | PP10 | nothing | drops `TestPlanPathIsAdditive` and `TestNoWireOfferIsByteIdentical` |
| P25 | nothing | nothing | unchanged |

Rollout, amended: from P9, the daemon, mcrelay and the APK ship together from one tag, and a rollback reverts all
three. A reverted phase is not a skew path.

**P9, amended again.** Version match, `rev` and hash, the caps reader, and P8a. The registry, the feature lists and
the offer's limits are gone.

| Step | Rows | Work |
| --- | --- | --- |
| 1 | NR1 | `wiregen.py` emits `SchemaRev` and `SchemaSHA256` in Go and Dart; `TestSchemaRevisionAndHash` |
| 2 | case MM's rows | the mismatch check and what each side shows, per the ruling *(2026-12-06: the daemon's message names the side, and `TestVersionMismatchRefused` has VM4's three side cases; the phone's Dart cases check permanence and the message; see the entry "P9 decided, ready to build")* |
| 3 | CR1, ND1 | `ServerCaps` from `WireCaps`, with no default for the four always-sent fields; the Recent errors line |
| 4 | RL1 to RL6 *(2026-12-06: RL1 to RL9, per Amendment AE, AD119 and AD120)* | P8a, once its cases below are ruled |
| 5 *(2026-12-06: new, VM6)* | VM6 | `scripts/smoke-protocol/main.go` sends `wire` from `internal/wire`; `scripts/smoke-protocol/main_test.go` pins the frame |
| 6 | docs | `protocol-v2.md`: the capability block (`caps.wire` as case MM rules), and "Compatibility matrix" (`:241`) replaced by "phone and daemon match versions"; `ops-mcrelay.md` (the refusal); `CHANGELOG.md` |

Files: `internal/wire` (`SchemaRev`, `SchemaSHA256`, no registry); `scripts/wiregen.py` and its test;
`internal/protocol/messages.go` and `internal/ws` as case MM needs, with no `export_test.go`; the payload fixtures of
any changed def, regenerated; *(2026-12-06)* `scripts/smoke-protocol/main.go` and `scripts/smoke-protocol/main_test.go` (new). On the phone: `models.dart` (`ServerCaps` from `WireCaps`), `mcremote_client.dart` (as
case MM needs), and the Recent errors line. P8a's files are as Amendment K's deviation entry lists them.

Exit:

* `go test -count=1 -run 'TestSchemaRevisionAndHash|TestWireSchemaMatchesGoTypes' ./internal/wire/` and `go test -count=1 -run 'TestAuthWithoutWireIsCounted' ./internal/ws/` *(2026-12-06, pass 3)*, plus case MM's Go tests, exit 0. *(2026-12-06: and `go test -count=1 ./scripts/smoke-protocol/`, exit 0; `make live-supervisors` at acceptance.)*
* P8a's `TestWireSchemaCoversRelayFrames`, `TestRelayRefusesInvalidJoinPlaneFrames` and
  `TestRelayAcceptsTodaysJoinPlaneFrames`, exit 0.
* From `apps/mobile`, under `timeout -k 30 1800` through `run-heavy`: `flutter test test/wire_version_test.dart
  test/server_caps_test.dart test/relay_join_refusal_test.dart test/relay_join_parity_test.dart`, exit 0.
* E-gen-go, E-gen-dart, E-pre, E-vet, E-test, E-race, E-dart, E-py and E-rec; E-plant for each row; a branch audit.
* `make preflight` on this Mac and, through `run-on-host --need linux --race`, on the Linux machine; `make ci-windows`
  on the laptop. One `code-reviewer` pass.

*(2026-12-07, the owner's ruling "Accept; P1 before P9r (Recommended)": P9r waits for
`0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`'s P1, which builds
`scripts/wiregen.py --check-rev`; P9r's gates run it (the rev rule after the phase table).)*

**P9r. Retire the compatibility code already built (new).**

* **Why after P9.** CX4's refusal of a `tunnel` carrying `secret` rests on P9's closed `relay.*` variants (RL2). CX5
  drops the phone's tolerance of an unknown type, which is safe only once case MM's check stops a peer of another
  schema.
* **Why before P10.** So that P10 to P25 build on a tree with no skew path.
* **Rows.** CX1 to CX6; S1s, S7 and GV3, as amended.

What it removes, at `e50f0566`:

| Row | Where |
| --- | --- |
| CX1 | `internal/protocol/messages.go:1333-1364` (`QuestionRespondPayload.UnmarshalJSON`); `internal/protocol/question_test.go:10-28` (the legacy case; the test renamed); `schema/mcremote-wire.schema.json:3209-3219`; `internal/wire/schema_test.go:50`, `:69-71` (`customJSON`'s `legacy` entry), `:490` and `:556-576` (`checkLegacy`); `internal/wire/validate.go:229-244` (`either`) and its one generated call, `validate_gen.go:2693`; `scripts/wiregen.py:48`, `:241-247`, `:425-427`, `:649`, `:818-821`, `:1377`, `:1460-1537` (`legacy_ordered`), `:1712` and `:1891`; `scripts/wiregen_test.py:69`, `:435-436`, `:672` and `:746`; the generated `wire_gen.dart:365`, `:4162`, `:10277-10286` and `:13216`; `docs/guides/protocol-v1.md:1258` and `docs/guides/protocol-v2.md:173` |
| CX2 | `internal/session/history_validation.go` (the whole file); `internal/session/store.go:77-80` and `:353`; `internal/session/history_validation_test.go` (the whole file, replaced by CX2's test) |
| CX3 | `apps/mobile/test/transcript_cache_fixture_test.dart:1-165` and `:192-203` (C1's cases; NS1's, `:166-190`, stay, and the file is renamed); `apps/mobile/test/fixtures/transcript_cache/` (nine files); `AGENTS.md:55` (the cache-fixture sentence) |
| CX4 | `internal/relay/protocol.go:61` and `:66-68`; `internal/relayhost/client.go:251-260`; `internal/relay/hub.go:33-34`, `:71`, `:86`, `:257-259` and `:282-290`; `internal/relay/server.go:118` and `:848-849`; `internal/relay/config.go:177-180`; `internal/relay/cli.go:181` and `:324`; `internal/relay/fileconfig.go:28-30`, `:264`, `:513`, `:538` and `:806`; `internal/cli/service/defaults_mcrelay.yaml:59-61`; the tests `internal/relay/hub_test.go:177-197`, `internal/relay/fileconfig_test.go:254-261` and `:435-457`, and `internal/relay/e2e_test.go:275-279`; the docs `docs/guides/config-mcrelay.md:73`, `:168`, `:199` and `:356`, `docs/guides/ops-mcrelay.md:45` and `:59`, and `README.md:1383` |
| CX5 | `schema/mcremote-wire.schema.json:120` (the union's `x-mcr-open`) and `:6052` (`plan_kind`'s); `internal/wire/validate.go:221-226` (`unknownType`, now both directions) and Dart's (`wire_gen.dart:10270-10275`); `scripts/wiregen.py:1825-1860` and the generated `wire_gen.dart:403-487` (`WireUnknown`); `apps/mobile/lib/data/protocol/wire_frames.dart:50-65` (the facade's unknown-type route); the tests `internal/wire/validate_test.go:80-99` (GV3), `internal/wire/semantics_test.go:281-290` (S7), `apps/mobile/test/wire_gen_parity_test.dart:145-160` (D3: its `plan_kind` half goes, its entry `status` half stays) and `:177-199` (D4), `apps/mobile/test/identified_plans_test.dart:58-66` and `:245-262` (the v0.26 case), and `internal/session/historylog_test.go:154-215` (`TestAV026FilePlanInHistoryStillLoads`, 0249's AR5b, with S6i-b's step) |
| CX6 | `scripts/wiregen.py:48-49` |

Steps, in the frame's order:

1. Re-ground every line above at P9r's base. For CX5, confirm that every `Type` set in non-test Go is an `event.Type…`
   constant, and that `plans.go` still declines an unknown plan shape.
2. Red: each new or renamed test fails at the base on its assertion.
3. Remove. Run `make wiregen`. Regenerate the payload fixtures only if a payload def changed
   (`go test ./internal/wire/ -run TestPayloadFixtures -update-corpus`), and review the result.
4. Plants: one per row, as the MADR's rows give them. CX3's deletion has none.
5. Docs: as the table above; `AGENTS.md` (the cache fixtures go); `CHANGELOG.md` (`question.respond` refuses the
   ordered array; mcrelay drops `allow_legacy_tunnel_secret`; the host needs a dial token).
6. Gates.

Exit:

* `go test -count=1 -run TestQuestionRespondPayloadRefusesOrderedArray ./internal/protocol/`;
  `-run TestLoadHistoryRunsNoSchemaCheck ./internal/session/`; `-run TestTunnelClaimNeedsDialToken ./internal/relay/`;
  `-run TestHostRefusesDialWithoutToken ./internal/relayhost/`;
  `-run 'TestValidatorDirections|TestOpenEnumsAreAgentRelayed|TestWireSchemaMatchesGoTypes' ./internal/wire/`; each
  exit 0.
* From `apps/mobile`, under `timeout -k 30 1800` through `run-heavy`: `flutter test test/wire_gen_parity_test.dart
  test/wire_frames_test.dart test/transcript_cache_seq_test.dart test/identified_plans_test.dart`, exit 0.
* `git grep -n -e x-mcr-legacy -e x-mcr-feature -e AllowLegacyTunnelSecret -e WireUnknown -- . ':!docs/decisions'
  ':!CHANGELOG.md'`, exit 1.
* E-py, E-gen-go, E-gen-dart, E-pre, E-vet, E-test, E-race, E-dart and E-rec; E-plant for each row; a branch audit.
* `make preflight` on this Mac and, through `run-on-host --need linux --race`, on the Linux machine; `make ci-windows`
  on the laptop. One `code-reviewer` pass.

**Open, for the owner.** No code is written until these are ruled. Three options each, the recommended one first.

* **Case MM. How a mismatch is detected and shown.** Today nothing compares versions. The schema's `rev` is the
  `$id`'s integer (`/1`), and `SchemaSHA256` arrives in P9 (NR1).
  1. **The daemon refuses on the schema hash.** Every v2 `auth` and `pair.claim` the phone sends carries
     `wire: {"rev": SchemaRev, "schema_sha256": SchemaSHA256}`. The daemon compares the hash. When it differs, or
     `wire` is absent, the daemon answers `error` with a new code, `version_mismatch`, whose message names both `rev`s
     and 8-digit hash prefixes, then closes as a failed `auth` closes today. `pair.claim` is checked before the
     pairing code is spent. On a match, `auth_ok` and `pair_ok` carry `caps.wire: {"rev", "schema_sha256"}` for ND1's
     line. The phone treats `version_mismatch` as permanent: auto-reconnect stops, and the connection shows "Phone and
     host run different versions", with both revisions and which side to update (the lower `rev`; both, when the
     `rev`s are equal). An APK built before P9 sends no `wire`, so it is refused too, and shows the message as its
     generic auth error. Cost: a new error code (`protocol.ErrorCodes()`, the docs, `TestErrorCodesAreDocumented`) and
     its permanent mapping on the phone. It is the strictest option: any edit of the schema file, a `description`
     included, changes the hash. A daemon and an APK built from commits with different schema files refuse each
     other, dev builds included.
  2. **The daemon refuses on `rev`, and a gate forces the bump.** The refusal and the display are as option 1, but the
     daemon compares `rev`, and the hash is shown only. `wiregen.py --check` fails when the schema's shape hash (the
     canonical schema without `description` keys) differs from the one committed beside its `rev` in a lock file,
     unless `rev` was bumped. Cost: a lock file, a canonical form in the generator, and a bump on every shape change.
     A description-only edit refuses nothing.
  3. **The phone checks; the daemon refuses nothing.** The daemon sends `caps.wire: {"rev", "schema_sha256"}` on
     every v2 `auth_ok` and `pair_ok`. The phone compares the hash, and on a difference or an absent `caps.wire` it
     closes, stops reconnecting, and shows option 1's message. Cost: an APK built before P9 ignores `caps.wire`, so it
     runs mismatched and degrades, which is the case the ruling names. There is no new error code. The daemon accepts
     any client and logs nothing.
* **Case SD. Saved data written under another schema.** Retiring K7a's older-daemon reading, X19, V5, D3 and C1 leaves
  this open. Every `history.json` on disk today has no `schema_rev`, and no cache entry has a schema stamp. The
  comparison is the one case MM picks (the hash, or `rev`).
  1. **Set it aside.** `history.json` carries the schema stamp beside `schema_rev`. On load, a file whose stamp differs
     or is missing is renamed to `history.<rev>-<hash8>.json.bak` in the session's directory and never read again. One
     warning names both stamps, and the session starts with an empty transcript and keyed state. Cache entries gain the
     stamp; the phone drops an entry of another stamp and refills it from `session.history`. Cost: the first daemon at
     P10 sets aside every existing transcript, since none carries a stamp. The old files stay on disk for recovery by
     hand.
  2. **Delete it.** As option 1, but the file of another stamp is deleted. Cost: transcripts are lost on every
     schema change, with no way back.
  3. **Keep loading it, best effort.** A file of another schema loads as today, and V5's keep-and-warn and `plan_kind`'s
     openness stay, for saved data only. Cost: the saved-data compatibility code stays, against the ruling's "saved
     data"; CX2 and the `plan_kind` half of CX5 do not land.
* **P8a's five cases, re-examined.** None of them was created by compatibility alone, so none is dropped. Case 3's
  wording changes with RL4's restatement. The cases, restated:
  1. **How mcrelay validates.**
     1. It calls `internal/wire`'s pure `Decode` and `Validate` on the `relay.*` defs, then refuses. It never reports
        to the tracker or the count, so relay tests need neither `wiretest.Track` nor `ExpectViolations`. Cost:
        mcrelay links `internal/wire`.
     2. As option 1, and it also counts each refusal by type and path (AD89's shape) and warns at most once a minute.
        Cost: a second count surface, at the relay.
     3. A separate generated validator inside `internal/relay`. Cost: a second Go emitter.
  2. **Join-plane frames outside the relay's inbound check** (the relay's own sends, the host's `register` and
     `tunnel`, and what the phone receives).
     1. Tests only: the relay's and `relayhost`'s tests validate every frame they send, as V2a does for events. The
        phone checks nothing on the join plane. Cost: a test hook in two packages.
     2. Nothing beyond RL1 to RL6. Cost: outbound join-plane frames go unchecked.
     3. As option 1, plus V4's debug-build check of what the phone receives on the join plane. Cost: a second phone
        check path.
  3. **Corpus and fixtures for `relay.*`.**
     1. The three frames the current phone and host send are RL4's goldens, under `internal/relay/testdata/`, with
        placeholders for `register`'s `secret` and `tunnel`'s `token`. The relay payloads join `testdata/wire-payloads/`
        (the filler, PL1 to PL3, and D5's Dart round trip). The wire corpus stays session events, so RL4's plant fails
        RL4 alone. Cost: RL1's "corpus frames" read as "goldens".
     2. A join-plane case under `testdata/wire-corpus/`, validated by S6. Cost: RL4's plant also fails S6, an overlap
        to rule by design, and the corpus coverage tests must skip relay types.
     3. Goldens only, no payload fixtures. Cost: the generated Dart relay classes are round-tripped only through
        `join`'s encoder (RL5).
  4. **What RL6's one retry counts per.**
     1. Per dial episode: reset by `join_ok` and by a connect the user starts, and held in `mcremote_client` beside
        `_handshakeFailures`. Cost: one counter.
     2. Per host, for the app's life. Cost: a later transient refusal never retries.
     3. Per relay transport. Cost: the transport is rebuilt on every dial, so the second refusal never turns
        permanent, and RL6's test would be vacuous.
  5. **The refusal's message** (RL2, "naming the type and the field").
     1. `invalid <type> payload: <path>: <rule>`, for the first violation only, and never a value: `register` carries
        `secret`, and `tunnel` carries `token`. The close reason stays `bad_payload`. Cost: the message text changes.
     2. Keep today's message, and log the path. Cost: RL2's message does not name the field.
     3. Every violation in the message. Cost: an unbounded message, which needs a cut.

**Readings taken, not ruled** (the owner may overrule): CX5 drops a frame of an unknown type before the reducer, where
today the reducer ignores it; AD106's "every connection" includes protocol v1 until F1 is ruled; AD107 retires the
marker that W7's option text named; CR1 gives a `caps` missing an always-sent field null, as for a missing `protocol`.

**P9 state: not started.** P9's code waits on case MM and P8a's five cases. P9r is planned, and its rows are decided.
P10's case SD rows wait on case SD. No source, test, schema or generated file has changed.

#### Deviation entry, 2026-12-05: cases MM and SD, P8a's five, the readings and the older paths ruled (MADR Amendment AE)

The rulings are quoted in MADR Amendment AE (row W36). Cases MM and SD, P8a's cases 2 to 5, and the four readings take
the recommended option. P8a's case 1 takes option 2, with AV2's shape and cap rule. F1, F4 and F5 are ruled for
retirement in a separate record after P9r (row FO1), so they stay out of every 0251 phase. F2 and F3 were examined
read-only; their options are below. No code was written.

**P9, rows.** NR1, ND1, CR1, VM1 to VM5; P8a's W16 to W19, RL1, RL2 (amended), RL3 to RL5, RL6 (amended) and RL7 to
RL9. The steps of the Amendment AD entry stand, with step 2 as VM1 to VM5 (AD117) and step 4 as RL1 to RL9 (AD119,
AD120). Files added: `internal/protocol` (the `wire` def on `AuthPayload` and `PairClaimPayload`, `caps.wire`, and
`version_mismatch` in `ErrorCodes()`); `internal/relay` (the validator call, the bounded count, the send hook in its
tests, and `testdata/` goldens); `internal/relayhost` (the send hook in its tests); the `relay.*` payload fixtures;
`docs/guides/protocol-v1.md` (`version_mismatch`).

P9's exit, as the Amendment AD entry gives it, with:

* the Go run: `go test -count=1 -run 'TestSchemaRevisionAndHash|TestVersionMismatchRefused|TestVersionMatchCaps|TestErrorCodesAreDocumented|TestPayloadFixtures' ./internal/...`,
  exit 0;
* P8a's: `go test -count=1 -run 'TestWireSchemaCoversRelayFrames' ./internal/wire/` and
  `go test -count=1 -run 'TestRelayRefusesInvalidJoinPlaneFrames|TestRelayAcceptsTodaysJoinPlaneFrames|TestRelayRefusalCountIsBounded' ./internal/relay/`,
  exit 0;
* the Flutter list, plus `test/wire_payloads_test.dart`.

**P10, rows added.** SD1, SD2, K7a (amended). Files added: `internal/session` (the stamp, the rename aside, the
warning); `apps/mobile/lib/data/chat/transcript_cache.dart` (the entry stamp). Exit, added:
`go test -count=1 -run 'TestHistoryOfAnotherSchemaSetAside|TestHistoryFileCarriesKeyedState' ./internal/session/`,
exit 0; from `apps/mobile`, `flutter test test/transcript_cache_stamp_test.dart` through `run-heavy` under
`timeout -k 30 1800`, exit 0; E-plant for SD1 and SD2.

**F2, the Codex surface negotiation: verdict, mixed.**

* The opt-in is compatibility only. The phone always sends `codex_surface_version: 1` (`mcremote_client.dart:2053`,
  `:2279`), so none of these refuses the current phone:
  * the daemon's gates: `server.go:1208-1209` and `:1393-1394` (set), `liveness.go:174` (the caps block),
    `codex_handlers.go:116-124` (seven operations, `:43-85`, refused with `permission_denied`) and
    `codex_execution.go:371` (terminal output);
  * the phone's fallbacks for a null `codex_surface`: `models.dart:137` (an unknown version), `chat_screen.dart:2641-2644`
    and `provider_detail_screen.dart:210-220`.
* The block's content is current. `operations` and `experimental` come from the running Codex engine's own negotiation
  (`liveness.go:175-185`, MADR 0163 D16), so the phone learns what that engine supports.
* History: the opt-in came with `2ca5f5a9` (2026-08-25, "add protocol v2 codex surface").

Options, the recommended one first:

1. Retire the opt-in only, in F1's separate record. The daemon always sends `codex_surface` on v2, with the engine's
   operations. The phone stops sending `codex_surface_version`. The seven gates and the terminal-output gate go, and
   so do the phone's null fallbacks. Cost: about nine call sites and their tests, in a record already touching auth.
2. Retire the opt-in in 0251's P9, which already moves the caps reader (CR1). Cost: widens P9, a phase with two
   subjects already.
3. Keep it. Cost: a negotiated path stays, against the ruling.

**F3, the empty-owner fan-out: verdict, not only old data.**

* An open release (MADR 0078 D2) is current. `Manager.Release` with no target persists the session with an empty owner
  (`manager.go:2160-2196`), and any device may claim it (`visibleTo`, `:2044-2052`).
* Both fan-outs send an unowned session's events to every authed device: `BroadcastEvent` (`server.go:342`, `:375`)
  and the Codex terminal output (`codex_execution.go:369-374`). The empty-owner path serves that state.
* Finding, not compatibility: during a directed release (`PendingHandoffTo` set), `visibleTo` shows the session to the
  target only, yet both fan-outs send its events to every device.
* The old-data half is a record written before ownership (`55c5a7ec`, 2026-07-20): no owner and no `handoff_nonce`.
  Every release persists a nonce (`store.go:53`; `manager.go:2186`), so the two can be told apart.
* No session created today gets an empty owner. `Create` takes the requesting device's id (`server.go:1608`;
  `commands.go:1525`), and an authed connection always has one (`server.go:1510`, or `dev` with no token, `:639`).

Options, the recommended one first:

1. In F1's separate record: keep the empty-owner fan-out for open releases; send a directed release's events to its
   target only, as `visibleTo` does; and set aside a pre-ownership record (no owner, no nonce) on load, with a warning.
   Cost: one fan-out change with its test, and sessions older than 2026-07-20 leave every list.
2. Fix only the directed-release fan-out, and leave pre-ownership records claimable. Cost: the old-data path stays.
3. Change nothing. Cost: a directed release's events still reach every device.

**Readings recorded with the rulings** (AD117; the owner may overrule): `version_mismatch` is answered as `bad_version`
is (before the token check, no failed-auth strike), and on `pair.claim` before the code is spent.

**State.** P9 and P9r are decided and ready to build, P9 first. P10's case SD rows are decided. F2 and F3 wait on the
owner and change no 0251 phase. No source, test, schema or generated file has changed.

#### Deviation entry, 2026-12-05: F2, F3 and the leak's timing ruled (MADR Amendment AF); 0256 before P9

The rulings are quoted in MADR Amendment AF (row W37).

* F2's opt-in and F3's pre-ownership set-aside join F1, F4 and F5 in the separate retirement record after P9r (FO1).
  No 0251 phase changes.
* The directed-release leak is its own record,
  [0256-PLAN-send-a-directed-release-only-to-its-target.md](0256-PLAN-send-a-directed-release-only-to-its-target.md).
  It is built before P9, once the owner approves it. P9 does not wait on its OD1.
* AD117's placement of `version_mismatch` is confirmed (AD124). VM2 stands as written.

**State.** P9, P9r and P10's case SD rows are decided. The next build is 0256's P1, then 0251's P9. No source, test,
schema or generated file has changed.

#### P9 re-ground at `f947dd39`, 2026-12-06: stopped before code on two open cases

0256 landed after the entries above were written (`b0f72699`, `f947dd39`). `git diff --stat e50f0566 f947dd39` shows
that, of the files P9 cites, only `internal/ws/server.go` changed (and `docs/guides/protocol-v1.md`, which the docs step
edits). `internal/protocol`, `internal/ws/liveness.go`, `internal/wire`, `internal/relay`, `internal/relayhost`,
`scripts`, `schema`, `testdata`, `apps/mobile`, `protocol-v2.md` and `ops-mcrelay.md` are unchanged. No code was
written.

**Citations moved by 0256, in `internal/ws/server.go`.** These are citation changes only. No row's outcome changes.

| What | At `e50f0566` | At `f947dd39` |
| --- | --- | --- |
| the `client` struct; `negotiated`; `codexSurfaceVersion` | `:133`; `:180`; `:183` | `:139`; `:186`; `:189` |
| the auth gate, then the inbound report (`auth` and `pair.claim` pass the gate) | `:765-772` | `:844-851` |
| dispatch's `auth` and `pair.claim` cases | `:778`, `:780` | `:857`, `:859` |
| `handleAuth`; its ignored decode error | `:1181`; `:1183` | `:1260`; `:1262` |
| `bad_version` on `auth` (AD117 cites `:1191-1195`) | `:1191-1195` | `:1267-1274`, before the failed-auth cap (`:1275`) and the token (`:1280`) |
| the Codex surface set; the caps set, on `auth` | `:1208`; `:1221` | `:1287`; `:1300` |
| `handlePairClaim` | `:1279` | `:1358` |
| `bad_version` on `pair.claim` | not cited | `:1383-1389`, before the client-key check (`:1395`) and `Take` (`:1401`) |
| negotiation and caps on `pair.claim` | `:1390-1400`, caps `:1398` | `:1469-1479`, caps `:1477` |
| `BroadcastEvent` | `:348` | `:358` |

**Holding at `f947dd39`.**

* `internal/protocol/messages.go`: `AuthPayload` `:199-213`, `Caps` `:235-278`, `AuthOKPayload` `:281-307`,
  `PairClaimPayload` `:318-325`, `PairOKPayload` `:328-340`. `ErrorPayload` (`:343-346`) carries `message` and `code`
  only.
* `internal/protocol/errors.go`: `ErrBadVersion` at `:24`; `ErrorCodes()` at `:281`.
* `internal/ws/liveness.go:143-155`.
* The P8a re-ground above holds: none of its files changed.
* The phone's `auth` and `pair.claim` payloads are at `mcremote_client.dart:2052-2053` and `:2278-2279`, and
  `_failHandshake` at `:2421-2439`. In `mc_exception.dart`, the permanent sets are at `:109-124`, and
  `handshakeErrorFrom` (`:142-191`) maps `error`, `auth_error` and `pair_error` envelopes alike.
* 0256 added `internal/ws/export_test.go`. P9 adds nothing to it.

**Clients that send `auth` or `pair.claim`.** VM2 refuses each of them unless it sends `wire`.

* The phone. VM1 covers it.
* About 45 builders in `internal/ws`'s tests (`protocol.AuthPayload{…}` and `protocol.PairClaimPayload{…}`). They are
  test code, and "`internal/ws` as case MM needs" covers them.
* `scripts/smoke-protocol/main.go:135` (`auth` with `protocols` `[2, 1]` and no `wire`). `make live-supervisors` builds
  and runs it (`scripts/live_supervisors.py:41`, `:90`, through
  `internal/cli/service/live_supervisors_linux_test.go:31`, `:44`). No row covers it, and it has no test of its own.
  This is case P9-2 below.
* No other non-test Go, Python or Dart sender exists (`git grep` for `TypeAuth`, `TypePairClaim` and the type strings).

**Readings, taken from the ruled text** (the owner may overrule them):

1. VM2 applies to every `auth` and `pair.claim`, whatever versions are offered, because VM2 has no protocol qualifier.
   A v1 `auth_ok` carries no `caps`, so it has no `caps.wire`. `TestV1AuthOKIsByteIdentical`, F1's pin, sends `wire`,
   and its `auth_ok` bytes do not change.
2. The order follows `bad_version`'s place. An offer with no mutual version stays `bad_version`. Then comes
   `version_mismatch`, then the failed-auth cap and the token. On `pair.claim`, the check comes after the decode and
   empty-code checks, before the client-key check and `Take`.
3. The envelope is `bad_version`'s: `error` on `auth`, `pair_error` on `pair.claim`. The phone maps both
   (`mc_exception.dart:151-182`).
4. The daemon closes neither connection. Neither `writeAuthError` nor `bad_version` closes today
   (`server.go:3684-3714`), so case MM option 1's "closes as a failed `auth` closes today" agrees with AD117's "as
   `bad_version` is". The phone tears the socket down on a permanent code (`_failHandshake`).
5. NR1's plant, "hash the file with CRLF kept", cannot fail `TestSchemaRevisionAndHash`. `.gitattributes` keeps every
   text file LF on every platform, so the file the generator reads never holds a CR. NR1's tests therefore add a
   `wiregen_test.py` case: CRLF bytes in, the LF hash out. `scripts/wiregen_test.py` is already among P9's files.

**Open, for the owner.** No code is written until these are ruled. Three options each, the recommended one first.

1. **Case P9-1. How the phone learns the host's `rev` on a refusal (VM4).** VM4's outcome names "the side to update:
   the lower `rev`, or both when the `rev`s are equal" (AD117). On a refusal the phone receives only `ErrorPayload`'s
   `message` and `code` (`messages.go:343-346`), so the host's `rev` exists only inside AD117's message text.
   1. The daemon names the side. It holds both `rev`s, so its message becomes `version mismatch: phone schema rev <n>
      (<8 hex>), host rev <m> (<8 hex>); update <the phone|the host|both>`. The phone shows "Phone and host run
      different versions", then the daemon's message. `TestVersionMismatchRefused` gains VM4's three side cases (lower
      phone `rev`, lower host `rev`, equal `rev`s). VM4's Dart cases check permanence and that the message is shown.
      An APK built before P9, which sends no `wire`, then shows "update the phone" in its generic error. Cost: AD117's
      message gains a clause, and VM4's side cases move from the phone to the daemon's test.
   2. The phone parses `host rev <m>` out of AD117's message. Cost: a message's text becomes a contract between two
      languages. A Go test pins the format and a Dart test the parse.
   3. A typed field: `ErrorPayload` gains an `omitempty` `wire` with the host's `rev` and `schema_sha256`, set only for
      `version_mismatch`. Cost: the generic error def changes, with every fixture that holds it and the Dart reader,
      and an APK built before P9 still cannot show the side.
2. **Case P9-2. `scripts/smoke-protocol`, a second client in the tree.** After P9 its `auth` is refused, so
   `make live-supervisors` fails at its protocol smoke step.
   1. `smoke-protocol` sends `wire` from `internal/wire`'s `SchemaRev` and `SchemaSHA256` (it is in this module). A
      new row, VM6: the frame its `auth` builder returns carries `wire`, tested by a new `scripts/smoke-protocol`
      unit test; plant: drop `wire`. Cost: one file and one test file join P9, and `make live-supervisors` proves the
      change at acceptance.
   2. The same change with no row. Cost: nothing tests it before a live run, against one tested row per change.
   3. Retire `smoke-protocol`, with `scripts/smoke-protocol.sh`, `scripts/smoke-ws.sh` and its step in
      `make live-supervisors`. Cost: the live target loses its end-to-end protocol check, and the work is outside
      P9's subject.

**P9 state: not started.** It waits on cases P9-1 and P9-2. Apart from this entry and the plan's date, no file has
changed.

#### P9 decided, ready to build, 2026-12-06: cases P9-1 and P9-2 ruled

Amendment AG in the MADR records the rulings as AD125, AD126 and rows W38, VM6 (VM2 and VM4 amended). The owner's
rulings, quoted exactly:

* Case P9-1: **"Daemon names the side (Recommended)"**. The daemon's `version_mismatch` message becomes `version
  mismatch: phone schema rev <n> (<8 hex>), host rev <m> (<8 hex>); update <the phone|the host|both>`; the phone shows
  "Phone and host run different versions", then the daemon's message; `TestVersionMismatchRefused` gains VM4's three
  side cases (lower phone `rev`, lower host `rev`, equal `rev`s); VM4's Dart cases check permanence and that the
  message is shown.
* Case P9-2: **"Send wire, with row VM6 (Recommended)"**. `smoke-protocol` sends `wire` from `internal/wire`'s
  `SchemaRev` and `SchemaSHA256`; new row VM6: the frame its `auth` builder returns carries `wire`, tested by a new
  `scripts/smoke-protocol` unit test; plant: drop `wire`; `make live-supervisors` proves it at acceptance.

**P9's amended scope.** Files: add `scripts/smoke-protocol/main.go` and `scripts/smoke-protocol/main_test.go` (new).
Steps: step 2 gains the side clause in the daemon (`internal/ws`) and VM4's three side cases in
`TestVersionMismatchRefused`, and the phone's `wire_version_test.dart` cases check permanence and that the daemon's
message is shown; a new step 5 is VM6; the docs step is now step 6 and records the clause in `protocol-v2.md` and
`ops-mcrelay.md`. Exit: `go test -count=1 ./scripts/smoke-protocol/` exit 0, and `make live-supervisors` at acceptance.
E-plant for VM6: drop `wire` from the builder and see the unit test fail.

The readings above (1 to 5) stand; the open list above is closed. Nothing else in the entry changes.

**P9 state: decided, ready to build.** No open case. No source, test, schema or generated file has changed.

#### P9 amended by the missing-case review, 2026-12-06 (MADR Amendment AH)

**P9 record pass 3, 2026-12-06: record failure** — three blockers from the delta review; fixes only. The owner chose
"Fix the three, confirm, build (Recommended)". The fixes: VM8's test column gains a non-hex and an upper-case case that
assert no client byte in the message or the log (plant also "check the length only"); VM10's test column names
`TestWireSchemaMatchesGoTypes` and notes that `wire` is a value struct, so absent and zero both read `rev` 0, `none`
under VM8; AD128's no-client-bytes clause is scoped to an invalid or undecodable `wire`.

A missing-case review of Amendment AG found two missing cases and three ambiguous rows. The MADR's Amendment AH records
the owner's rulings, quoted exactly there, as AD127 to AD132 and rows W39, VM7 to VM10 (CR1, VM4 and VM6 amended).

**Steps, amended.**

* Step 2 (Go): `handleAuth` and `handlePairClaim` decode `wire` on its own, before the version check; an undecodable
  or invalid `wire` (not 64 lowercase hex, or `rev` absent or below 1) counts as `none` and is refused
  `version_mismatch` naming the phone, with no client byte in the message or the log (VM7, VM8). A `pair.claim` payload
  that is not an object stays `bad_payload`. The check applies whatever versions are offered (VM9). `AuthPayload`,
  `PairClaimPayload` and `Caps` carry `wire` with no `omitempty` (VM10); the inbound report (`server.go:848-851`) counts
  each `auth` lacking `wire`.
* Step 2 (phone): `version_mismatch` joins both permanent sets in `mc_exception.dart` (`:109-115`, `:117-124`); the
  heading and the daemon's message are built in `handshakeErrorFrom` (`:151-182`).
* Step 3: CR1's always-sent list gains `wire`, with a case.
* Step 5 (VM6): first extract `scripts/smoke-protocol`'s `auth` builder from `main.go:135` and `requestWithEvents`
  (`:387-403`), then send `wire` and test the frame.

**Tests, one to one with the rows.**

| Row | Test | Plant |
| --- | --- | --- |
| VM7 | `TestVersionMismatchRefused`: an undecodable `wire` on `auth`; a new one on `pair.claim` (code unspent); a non-object `pair.claim` stays `bad_payload` | `pair.claim` answers `bad_payload` for an undecodable `wire` |
| VM8 | `TestVersionMismatchRefused`: `{"rev":99,"schema_sha256":""}` and `{"rev":3}` assert `none` and the phone named; a 64-character non-hex or upper-case `schema_sha256` asserts no client byte in the refusal message or the daemon's log line | accept an empty `schema_sha256`; check the length only |
| VM9 | `TestVersionMismatchRefused`: `protocols:[1]` with no `wire`, refused (reading 1) | check only when v2 is negotiated |
| VM10, CR1 | `TestAuthWithoutWireIsCounted` (new, `internal/ws`); `TestWireSchemaMatchesGoTypes` (`schema_test.go:458`; `wire` is a value struct, so absent and zero both read `rev` 0, `none` under VM8); `server_caps_test.dart` always-sent case with `wire` | put `omitempty` back on `Caps.wire` |
| VM4 | `wire_version_test.dart`: an `error` refusal and a `pair_error` refusal, each checking permanence, `lastErrorCode` and `lastError` | leave `version_mismatch` out of the pair set |
| VM6 | `scripts/smoke-protocol/main_test.go` | drop `wire` from the builder |

**Files, amended.** The Go side adds nothing beyond `internal/protocol/messages.go` and `internal/ws`, already listed;
`mc_exception.dart` joins the phone's files (`models.dart`, `mcremote_client.dart`); `scripts/smoke-protocol/main.go`
now includes the builder extraction.

**Follow-ups, not rows.**

* AD117's "the pairing code still works after the update" holds only within the code's 5-minute lifetime
  (`connect_screen.dart:585`).
* `writePairError` (`server.go:1484-1489`) logs no refusal, as `bad_version` already does not.
* `make live-supervisors` is heavy. Its acceptance brief must name `run-heavy` or `run-on-host`.

**P9 state: decided, ready to build.** No open case. No source, test, schema or generated file has changed.

#### P9 build pass 2, 2026-12-06: review findings ruled (MADR Amendment AI)

Two code reviews approved the P9 build with no Critical finding. The owner's rulings, quoted exactly in MADR
Amendment AI (row W40): **"Fix in P9 via the limiter (Recommended)"**, **"Log the counted path (Recommended)"**,
**"Decode the rest first (Recommended)"** and, for RL4's plants, **"Both"**. The CR1 test column names
`codex_runtime_test.dart` for the "drop `codex_surface`" plant.

* New rows: VM11 (the version refusal logs through the auth limiter), RL10 (mcrelay logs the counted path) and VM12
  (`pair.claim` decodes the rest first). RL4 gains a golden-side plant, and its schema-side plant is recorded as an
  overlap by design. 243 live rows.
* Files added to P9: `internal/ws/authlog.go` (extra log attributes); `internal/ws/version.go` and `server.go` (the
  limiter call, the decode order); `internal/relay/validate.go` (the logged path).
* Review fixes outside the rows: the comment on test order in `internal/relay/a_send_hook_test.go`, the path-cut
  assertion in `validate_internal_test.go`, a test for `CheckSend`'s marshal error, and the branch-audit citations.
  Docs step: `AGENTS.md` gains the relay send hook.
* Not in this pass, for follow-ups: the test-only `authFrame` builder in `scripts/smoke-protocol/main.go`, and the
  Recent errors version line, which does not refresh on a connect while the screen is open.

**P9 state after pass 2:** built through the rows above; the full gates wait.

#### P9 build pass 3, 2026-12-06: deviation — the delta review found ruling VM11 half built; the owner chose "Pass 3: frame without the log (Recommended)"

Evidence: `internal/ws/server.go:3749-3754`, `writeError`, logs an unlimited INFO "ws error frame" line with the
client's `req_id` for each auth version refusal, so VM11's limiter line (`internal/ws/version.go`) was not the only
log line, and the test counted only WARN lines. Pre-existing: `writeError` does this for every unauthenticated error.
A third build pass on one phase is a deviation, put to the owner. Rulings, quoted exactly in MADR Amendment AJ (row
W41): **"Pass 3: frame without the log (Recommended)"** and **"Any case (Recommended)"**.

* VM11 (amended, AD136): the auth version refusal's `error` frame is built without `writeError`'s log, a stated
  exception to MADR 0069 D7; the test counts every line holding `code=version_mismatch` or `version mismatch` at any
  level and the suppressed count after the window. New plant: route the refusal through `writeError` again.
* VM12 (amended, AD137): `decodePairClaim` sets aside every key equal to "wire" under `strings.EqualFold`; cases
  `"WIRE":5` and `"Wire":5`; new plant: delete the exact key only.
* Minors: VM11's test sends the invalid frame first; row RL10 names its real test, the `[RL10]` subtest of
  `TestRelayRefusalCountIsBounded`. 244 live rows.
* Follow-up, not changed: `writeError` logs the client's `req_id` unbounded for every unauthenticated error
  (pre-existing, `bad_version` for one).

**P9 state after pass 3:** built; the full gates wait.

#### P9 build pass 4, 2026-12-06: deviation — `make lint` (goconst) failed gate 1 on internal/relay/validate.go:38-39; fix: named constants, no behaviour change

Evidence: gate 1 (`make preflight` on the Mac) failed at `make lint`, on every GOOS, with two findings
(`relay.SessionPayload` and `relay.ErrorPayload` each four times in `sendDefs`); a re-run of `make lint` alone gave the
same two. The file is new in this phase, so the failure is not pre-existing. The owner chose "Constants, re-plant,
gates (Recommended)": `defSession` and `defError` name the two defs, and the plants that touch `validate.go` and the
three gates run again. `make lint` is clean on 4 passes. The re-run plants (RL2 x2, RL4 both sides, RL7 x2, RL8, RL10)
are caught as before (RL4's schema side is the recorded overlap); no anchor moved.

#### P9 gates, 2026-12-06

| Command | Host | Exit | Result line |
| --- | --- | --- | --- |
| `run-heavy -- timeout -k 60 5400 make preflight` | the Mac | 0 | "preflight passed" (Flutter: "All tests passed!", 2195 passed) |
| `run-on-host --need linux --race -- make preflight` | the Linux machine (not WSL; no fallback line) | 0 | "preflight passed" (Flutter: "All tests passed!", 2198 passed) |
| `run-on-host --need windows -- make ci-windows` | the Windows laptop | 0 | "ci-windows-local: ALL SELECTED CHECKS PASSED" |

`make live-supervisors` is not part of these gates (acceptance only).

#### P9r execution, 2026-12-08: built; the full gates wait

Built from `0a2e5c26` with the P9 code and 0246 P1 and 0257 P1 in the tree. Rulings, quoted in MADR Amendment AK:
**"Count, still read (Recommended)"** (a `plan_kind` outside its list is counted and the event is read; only an
unknown event type is dropped), **"Allowlist exact files (Recommended)"** (the exit grep), **"Plain message, fixtures
gone (Recommended)"**. Each is a deviation from the PLAN's text above: CX5's "frame dropped" narrows to the type; the exit
grep below replaces the one in P9r's Exit; the unknown-type violation carries no quoted type.

* **Rows.** CX1 to CX6 and the amended S1s, S7 and GV3, as P9r lists them. Added by the build, inside those rows:
  `scripts/wiregen.py` refuses `x-mcr-open` on a union ("a union is closed", CX5); the Dart facade
  `sessionEventFromWire` and `WireEvent.fromWire` and `decode` return null for an unknown type (CX5); the host's
  once-only log for a dial with no `tunnel_token` (CX4). Removed beyond the P9r table: `testdata/wire-invalid/` files
  `legacy-neither-shape`, `unknown-event-type-quoted` and `-escapes`, with the other three `legacy-*`/`-accepted`
  files renamed (AD140); `deploy/systemd`, `configs/mcrelay.example.yaml` and `README.md` lines naming
  `allow_legacy_tunnel_secret`. SchemaRev rose 1 to 2: `--check-rev` against the parent's schema exited 1 ("an open enum
  was closed", `plan_kind`) at rev 1 and 0 at rev 2; the closed union, the removed `x-mcr-legacy` and the removed
  `relay.TunnelPayload.secret` are also on the rev rule's list.
* **Red lines** (each test failed at the base on its own assertion): CX1 `TestQuestionRespondPayloadRefusesOrderedArray`
  ("the ordered array decoded as {... Answers:map[0:[yes] 1:[no]]...}, want an error"); CX2
  `TestLoadHistoryRunsNoSchemaCheck` (a WARN "history event fails the wire schema; kept"); CX4 relay
  `TestTunnelClaimNeedsDialToken` ("relay.TunnelPayload has a Secret field", and `unknown_session` where `bad_payload`
  was wanted); CX4 host `TestHostRefusesDialWithoutToken` ("opened /v1/tunnel 2 times", no log); GV3
  `TestValidatorDirections` ("violations []; want exactly one at /type"); `scripts/wiregen_test.py` (6 failures).
  Not red at the base: S7, S1s and the Dart CX5 cases, written alongside the change; their proof is the plants.
* **Plants**, by `go-shared` `plant.py` at `e4deec5`, through `run-heavy`: 13 run, 13 caught on the second run (the
  first run caught 7: the others failed because a second row's test also failed, fixed by tag `[CX2]` on
  `TestAGoodHistoryLoadsQuietly`, tag `[DV2,GV3]` on a receive-direction fixture, and a hash edit on schema plants).

| Row | Plant | Caught by |
| --- | --- | --- |
| CX1 | put back `QuestionRespondPayload.UnmarshalJSON`'s ordered branch | `question_test.go:28` `[CX1] the ordered array decoded as` |
| CX1 | the generator accepts `x-mcr-legacy` | `test_legacy_shape_is_refused_by_path` |
| CX6 | the generator accepts `x-mcr-feature` | `test_feature_keyword_is_refused_by_path` |
| CX5 | the generator accepts an open union | `test_an_open_union_is_refused` |
| CX2 | `LoadHistory` logs a warning | `history_load_test.go:30` |
| CX4 | `TunnelPayload.Secret` again | `tunnel_claim_test.go:17` |
| CX4 | the hub claims with an empty token | `hub_test.go:184` `[CX4]` |
| CX4 | the host dials with no token | `dial_token_test.go` "opened /v1/tunnel 2 times" |
| S1s | an `x-mcr-legacy` node in the schema | `schema_test.go:496` `[S1s]` |
| S7 | the event union marked open | `semantics_test.go:296` `[S7]` (the generator also refuses it, `wiregen.py:313-314`, but the Go test is what the plant run saw) |
| S7 | `plan_kind` marked open | `semantics_test.go:367` `[S7]` |
| GV3 | accept an unknown type on receipt | `validate_test.go:99` `[GV3]` |
| CX5 | route an unknown type to `SessionEvent.fromJson` again | `wire_frames_test.dart` `[CX5] dropped before the reducer` |
| CX5 | rewrite an unknown `plan_kind` in the reducer (pass 2, new) | `identified_plans_test.dart` "Actual: 'items'" |

* **S1s's own plant** (`RetryAt` `omitzero` to `omitempty`): `plant.py` does not count it caught, because the corpus
  tests `[D5,D5c]` also fail (`TestCorpusRoundTrip`), so what ran instead is the `x-mcr-legacy` node above, which is the
  part P9r amended. The row's own plant does fail the row: `go test -run TestWireSchemaMatchesGoTypes ./internal/wire/`
  on a scratch copy with the tag changed fails with `schema_test.go:485: $defs.event.Event.properties.retry_at is
  {"format":"date-time","type":"string","x-mcr-omit":"zero"}, Go says {... "x-mcr-omit":"empty"}`. This is the
  plant's state at P9r's base too, not a regression.
* **Branch audit.** `sessionEventFromWire` (`wire_frames.dart`): the null arm of
  `WireEvent.fromWire(wire)?.toSessionEvent()` is unreachable: `wireOps` (`wiregen.py:2439`) and the union cases
  (`wiregen.py:2364-2376`) are built from one `variants` list. The probe `probe_union.py` (scratch, stdlib) read the
  generated `wire_gen.dart` and found 38 `wireOps` types, 38 union arms, and an empty difference both ways;
  `wire_tables_test.dart` `[S4a]` holds it. Reachable and tested: an unknown type with a tree, and with none
  (`wire_frames_test.dart` `[CX5]`), the live event stream (`wire_validation_test.dart` `[CX5]`), a forward and a
  backward history page (`session_history_paging_test.dart` `[CX5]`).
* **Pass 2 (code review findings).** The guard "a plan kind the phone does not know draws no panel"
  (`identified_plans_test.dart`) is restored under CX5, with the plant above. The CHANGELOG says an `ExecStart` still
  passing `--allow-legacy-tunnel-secret` no longer starts `mcrelay serve`. `TestHostRefusesDialWithoutToken` waits on
  the fake relay's signal after its second dial write, not a sleep; `GOMAXPROCS=2 go test -race -count=50` of it
  passed on the Mac (`run-heavy`) and on the Linux machine (`run-on-host --need linux --race`).
* **Exit grep, amended (AD139):** `git grep -n -w -e x-mcr-legacy -e x-mcr-feature -e AllowLegacyTunnelSecret -e
  WireUnknown -- . ':!docs/decisions' ':!CHANGELOG.md' ':!scripts/wiregen_test.py' ':!internal/wire/schema_test.go'
  ':!docs/reports/0250-REPORT-markdown-path-and-an-optional-schema-standard-for-the-phone-wire.md'` exits 1 on the tree.
* **Fast checks, all exit 0:** `go test` of `internal/wire`, `protocol`, `relay`, `relayhost`, `cli`, `scripts`, `ws`
  and `session`; `go vet ./...`; `gofmt -l`; `scripts/wiregen_test.py` (166); `wiregen.py --check`; `--check-rev` against
  the parent's schema; `flutter analyze`; the Flutter suite (2195 before the last test additions, then the changed
  files); `make check-records`; `make markdownlint-docs` and `-records`. The three full gates have not run.

#### P9r build pass 3, 2026-12-08: deviation — the host test could pass with a host that logs on every dial

Evidence: `internal/relayhost/dial_token_test.go` closed its signal once the fake relay had written the second dial,
and the test then cancelled, so the host might never have read the second dial; "logged once" proved nothing about it.
A third build pass on one phase is a deviation, put to the owner. The owner's ruling, quoted exactly: **"Fix the test,
then commit (Recommended)"** (the commit waits for the three gates; nothing is staged here).

* The fake relay now sends three dials: `s1` and `s2` with no `tunnel_token`, then `s3` with one. The host reads dials
  in order, so its first `/v1/tunnel` is its answer to `s3`, proof that `s1` and `s2` were handled. The test waits for
  that, then asserts exactly one tunnel hit and exactly one `tunnel_token` log line.
* New plant: the host logs on every dial (`noTokenOnce.Do` removed). Caught: `dial_token_test.go:108` "the host logged
  the missing token 2 times for two dials without one, want once". The earlier plant (the host dials with no token)
  is caught too: "/v1/tunnel was reached 2 times for three dials ... want 1".
* `GOMAXPROCS=2 go test -race -count=50 -run TestHostRefusesDialWithoutToken ./internal/relayhost/` passed on the Mac
  (`run-heavy`) and on the Linux machine (`run-on-host --need linux --race`). `go test ./internal/relayhost/`, `gofmt`,
  `go vet` and `golangci-lint run ./internal/relayhost/...` are clean.
* Correction: the base commit in the P9r execution entry is `0a2e5c26`, not `5a707cd7`.

#### P9r review and gates, 2026-12-08

* **Review.** The coordinator's code review of pass 1 found three Important and two Minor issues, closed in pass 2
  under the owner's three rulings (AD138-AD140); a delta review approved pass 2 except one test gap, closed by pass 3
  under the owner's ruling.
* **Full gates (exit codes, on the pass-2 tree).** `make pre-add-check` 0 on the macOS host through `run-heavy`
  (1125 files clean; a non-failing `lstat` line for the deleted `history_validation_test.go`); `make preflight` 0
  through `run-heavy` ("All tests passed!", "preflight passed"); `go test -race -count=1 ./...` 0 on the Linux host
  through `run-on-host --need linux --race`; `make ci-windows` 0 on the Windows host through `run-on-host --need
  windows`. Pass 3 changed one test in `internal/relayhost` only; its package tests, lint and the `-race -count=50`
  runs on both hosts above cover it. The build ran on a mainstream model at medium effort, the reviews on the review
  agent, the gates on a lightweight model; the coordinator read each gate's exit status and tail before committing.

#### P10 execution, 2026-12-08: built; the full gates wait

Built from `19b91e6f` (P9r) by a mainstream-class build at medium effort. Nothing is staged, committed or pushed. The
owner's "proceed" (2026-12-08) runs 0251's phases in order after P9r.

* **Re-ground.** Every cited line holds as a fact; four citations moved, none changes a decision: `manager.go` `e.seq++`
  is `:354`; `priorLastSeq = rec.LastSeq` `:1334`, `priorSeq := priorLastSeq` `:1367` and the `/clear` branch
  (`resetHistory`) `:1375-1379` (the MADR cites `:1352-1360`); `store.go:69` holds `LastSeq`; the cache's `_save`
  payload is `transcript_cache.dart:320-345` (no config options, so SC11 stands). `schema_rev` and `state` were not in
  `history.json` before this phase.
* **Rows built.** W4, W12, A1a, K2, K7a (amended: `events`, `state`, `schema_rev`, `schema_sha256`), K8, X17m, S8
  (amended: `identified_plan`'s `plan_removed` only; `session_config` has no conditional op), SD1, SD2 and CL1.
  * Go: `internal/wire/state.go` (the keyed state `State`, `Apply`, `Doc`, `StateFromDoc`, `FoldLines`, `CanonicalLine`,
    `Canonical`); `internal/session` (`entry.keyed` folded in `appendHistoryLocked` under the lock that stamps `seq`;
    `Store.SaveHistory` takes the state, `LoadHistoryState`, the stamp and the rename aside; `Manager.KeyedState`;
    `/clear` and the non-live event path); `scripts/wiregen.py` (`x-mcr-op-when` checked, `event.OpWhenOf`, Dart
    `wireOpWhen`); the schema (`identified_plan` gains `x-mcr-op-when: {plan_removed: remove}`); 27 corpus
    `state.json` files.
  * Dart: `lib/data/protocol/wire_state.dart` (the same fold over `wireOps`, `wireKeys`, `wireOpWhen`, and the canonical
    encoder); `transcript_cache.dart` (the `schemaSha256` stamp, written and checked).
  * Readings taken where the record is silent (the owner may overrule): (1) a type is keyed when its `x-mcr-op` is
    `replace` or `set`, or `upsert` with no key path (the nine P5 types minus `session_config`, plus goal, usage,
    capabilities and title; D10's list); `session_config` is `upsert` by option id until P11 makes it `replace`, and
    then joins the state with no code change. (2) The fold is hand-written code over generated tables (`semantics_gen.go`,
    `wire_gen.dart`), not emitted code. (3) `state.json` and `history.json`'s `state` are one canonical document:
    `{"as_of_seq":N,"entries":[{"event":<whole event>,"key":<only when the type has a key path>,"seq":N,"type":T}]}`,
    entries in first-appearance order; a corpus line carries no `seq`, so line `i` is seq `i+1`. (4) The state keeps the
    previous snapshot per key in memory only (the delta base, AD12); it is not saved. (5) `wire_state.dart` has no
    production caller until P12.
* **Red lines.** `scripts/wiregen_test.py`'s `OpWhen` class, run against `HEAD`'s `wiregen.py` and schema on a scratch
  copy, fails 7 tests and errors 1 (`test_an_empty_map_is_refused`, `test_an_unknown_op_is_refused`,
  `test_the_types_own_op_is_refused`, `test_a_property_that_is_not_boolean_is_refused`,
  `test_a_missing_property_is_refused`, `test_go_table_holds_the_conditional_op`, `test_the_real_schema_marks_identified_plan`;
  error `test_dart_table_holds_the_conditional_op`, no `wireOpWhen`). `TestCorpusFold` failed on its own assertion, 27
  times, with the new code in and no `state.json` ("[K2] acpagent-agent-notice has no state.json ..."), before
  `-update-corpus` wrote them. The other new Go tests and the new Dart tests are not red at the base on an assertion:
  they fail there by compile error (`wire.State`, `Manager.KeyedState`, `wire_state.dart` do not exist), so they rely on
  the plants. Existing tests that read unstamped data went red when the stamp check landed and their fixtures were
  stamped (SD1, SD2 make an unstamped file or entry a miss): Go `TestLoadHistoryRunsNoSchemaCheck` and
  `TestAGoodHistoryLoadsQuietly`; Dart `transcript_cache_isolate_test.dart` (2), `transcript_cache_seq_test.dart` (3) and
  `transcript_cache_test.dart` "legacy prefs entries migrate to files exactly once" (the migration moves a blob
  verbatim, so the fixture carries today's stamp; an unstamped migrated entry is now a cache miss, which
  `transcript_cache_stamp_test.dart` asserts).
* **Plants** (go-shared `plant.py` at `e4deec5`, through `run-heavy`; 14 run, 14 caught on the second run; the first
  stopped at its setup check because the Dart plants' `want` text `[K2]` is also in a passing test's name, so the four
  Dart `want`s became text only a failure prints):

| Row | Plant | Caught by |
| --- | --- | --- |
| A1a | `CanonicalLine` adds a `ver` | `state_test.go:45` `[A1a] canonical line` |
| K2 | the Go fold treats `upsert` as `replace` | `state_test.go:135` `[K2] merged session_mode` |
| K2 | the Go canonical string escapes `<` | `state_test.go:176` `[K2,S8]` state.json differs |
| S8 | the Go fold ignores `x-mcr-op-when` | `state_test.go:110` `[S8] a removed plan is still in the state` |
| S8 | the generator ignores `x-mcr-op-when` | `wiregen_test.py` `test_go_table_holds_the_conditional_op` |
| X17m | previous versions are never dropped | `state_test.go:211` `[X17m] the state holds 2048980 bytes` |
| K7a | `SaveHistory` omits `state` | `keyed_state_test.go:106` `[K7a] history.json has no "state"` |
| K8 | the state is rebuilt from the ring | `keyed_state_test.go:80` `[K8] the keyed state lost the evicted plan` |
| SD1 | load the file anyway | `keyed_state_test.go:152` `[SD1] a file of another schema was read` |
| CL1 | keep the state across `/clear` | `keyed_state_test.go:231` `[CL1] the keyed state kept the plan across /clear` |
| K2 | the Dart fold treats `upsert` as `replace` | `wire_state_test.dart` `Expected:` the merged `session_mode` |
| S8 | the Dart fold ignores `x-mcr-op-when` | `wire_state_test.dart` `[S8] a removal of an unknown plan changes nothing` |
| SD2 | the cache keeps an entry of another stamp | `transcript_cache_stamp_test.dart` `[SD2] another schema stamp is a miss` |
| CL1 | the Dart `clear()` does nothing | `clear_keyframe_test.dart` `[CL1] the keyed state must not survive /clear` |

  W4 and W12 are the owner's rulings, tested through K8, K7a and A1a. SD1's second clause (seq continues past
  `last_seq`) is `TestSetAsideSessionContinuesPastLastSeq`, run in the same package as the plant above.

* **Branch audit.** Reachable and tested: an older or equal `seq` (`TestVersionNeverGoesDown`, `wire_state_test.dart`),
  a removal of an unknown key (`TestOpWhenFolds`), an empty list, an empty object and a null in an upsert
  (`TestUpsertTreatsEmptyAsAbsent`), a document refusal of each kind (`TestFoldRefusals`), a state that does not parse in
  a stamped file (`TestUnreadableStateKeepsTheEvents`), a rename that fails (`TestSetAsideFailureStartsEmpty`), a keyed
  event for a session that is not live (`TestStoredEventFoldsIntoSavedState`), a manager with no store
  (`TestKeyedStateWithoutAStoreIsEmpty`), `previous` dropped oldest first and a current never (`TestKeyedStateMemoryBound`).
  **Not reachable, with the evidence and the probe:** `Apply`'s `a %s event folds as %q` refusal
  (`state.go:149`) needs a keyed type whose op, or whose `x-mcr-op-when` op, is `append`, `point` or `status`; the only
  `x-mcr-op-when` in the schema is `schema/mcremote-wire.schema.json:6770` (`remove`), and
  `TestKeyedFoldHandlesEveryOp` checks every keyed type and every conditional op against the four ops `Apply` folds, so
  a schema that breaks this fails that test before the branch runs. `Apply`'s `a held snapshot is a JSON object`
  (`state.go:134`) needs a held snapshot that is not an object: `put` stores `Canonical` of an object and
  `StateFromDoc` refuses any other `event`; `TestSnapsAreObjects` decodes every snapshot the whole corpus folds to and
  finds objects only. The session's `keyed state not updated` log (`manager.go`, `foldKeyedLocked`) needs `json.Marshal`
  of a keyed event to fail; the one payload with a failing `MarshalJSON` is `CodexPayload` (`event/codex.go:32`), carried
  only by `codex_*` types, which are `upsert` with a key path and so not keyed; `TestKeyedFoldHandlesEveryOp` asserts no
  keyed type starts with `codex_`. Dart: `WireState.apply`'s final `return false` (an op the state does not hold) is
  unreachable on the same ground (`wireOps` and `wireOpWhen` are generated from the schema the Go probe reads); the
  non-object and no-type paths are tested.
* **Repeated race runs** (the tests that wait on a goroutine or an event: `TestHistoryFileCarriesKeyedState`,
  `TestHistoryOfAnotherSchemaSetAside`, `TestSetAsideSessionContinuesPastLastSeq`, `TestClearEmptiesKeyedState`,
  `TestStoredEventFoldsIntoSavedState`, `TestStateSurvivesEviction`, `TestUnreadableStateKeepsTheEvents`,
  `TestSetAsideFailureStartsEmpty`, `TestKeyedStateWithoutAStoreIsEmpty`, `TestEmptyStateIsNotSaved`; no wall-clock
  deadline decides one: each blocks on the daemon's delivery of the event): `env GOMAXPROCS=2 go test -race -count=50
  -run '<those>' ./internal/session/` exit 0 on the Linux machine (`run-on-host --need linux --race`, 32 s) and exit 0 on
  the Mac (`run-heavy`, 31 s).
* **Docs.** `docs/guides/protocol-v1.md:39` fixed (it still said an event that fails its check is kept and warned, which
  P9r's CX2 removed); the durable-transcript bullets gain the keyed state, the stamp and the rename aside;
  `docs/architecture.md` (a keyed-state paragraph after the op tables); `apps/mobile/docs/architecture.md` (the cache
  stamp, `wire_state.dart`); `CHANGELOG.md` `[Unreleased]` Changed; `AGENTS.md` (the `state.json` regeneration command).
  Open: none.
* **Rev decision.** The schema changes by one keyword on one variant. `python3 scripts/wiregen.py --check-rev` against
  `HEAD`'s schema exits 0 at rev 2: a new `x-mcr-op-when` is not on the rule's list (no def, property, enum value,
  mapping or type changed), and it changes what no peer reads (the daemon and the phone fold it only locally). `SchemaRev`
  is not raised; `SchemaSHA256` changes, so the first daemon and phone built from this commit refuse a build of
  another hash (`version_mismatch`) and set aside saved data as above. **0257 AR6:** P10 is schema-changing by hash
  and not by rev. It is not 0251's last schema-changing phase (P11 changes `session_config`'s op; P24 adds `plan_path`
  keys), so 0257's wire phases do not ride its release.
* **Fast checks.** `go vet ./internal/... ./cmd/... ./scripts/...` 0; `gofmt -l` empty; `go test -count=1` of
  `internal/wire/...`, `event`, `protocol`, `scripts/...` 0, and of `session`, `ws`, `relay`, `relayhost`, `cli` 0 (through
  `run-heavy`); the plan's exit commands each 0 (`-run 'TestCanonicalLineShape|TestCorpusFold|TestHistoryFileCarriesKeyedState|TestStateSurvivesEviction|TestKeyedStateMemoryBound' ./internal/...`,
  `-run 'TestOpWhenFolds|TestCanonicalLineShape' ./internal/wire/`,
  `-run 'TestHistoryOfAnotherSchemaSetAside|TestHistoryFileCarriesKeyedState' ./internal/session/`,
  `-run TestClearEmptiesKeyedState ./internal/session/`); `scripts/wiregen_test.py` 0 (176 tests); `wiregen.py --check` 0
  (98 files); `--check-rev` 0; `flutter analyze` of the changed Dart files 0; `dart format --set-exit-if-changed` 0;
  `flutter test` (under `timeout -k 30 1800`, `run-heavy`) of `wire_corpus`, `wire_state`, `clear_keyframe`,
  `transcript_cache_stamp`, the four other transcript-cache files and `wire_tables` 178 passed, and of
  `history_replay` and `transcripts_container` 23 passed; `make check-records` 0; `make markdownlint-docs` 0 and
  `markdownlint-records` 0. The three full gates have not run.

#### P10 build pass 2, 2026-12-09: deviation, code review: three owner rulings and the fixes (MADR Amendment AL)

The coordinator's code review of pass 1 returned FIX REQUIRED. Three cases went to the owner. Rulings, quoted exactly,
recorded in MADR Amendment AL (rows W42, REL1, SD3, SD4, FG1, FG2, K8e):

* **I1, "Hold releases from P10 (Recommended)".** No daemon or phone release is cut from P10's commit until the release
  that carries 0251's last schema-changing phase and 0257 P2 and P3. A hotfix before then ships from a branch off
  `19b91e6f`. `0257-PLAN-prompt-cards-for-gobbles-live-prompt-queue.md`'s "P1 ships with any daemon release" carries a
  dated note saying P1 rides that release.
* **I2, "Unique names; skip saves on failure (Recommended)".** `history.json` of another schema is set aside as
  `history.<stamp>.json.bak`, or `history.<stamp>.<n>.json.bak` for the first free `n`; the name is claimed with `O_EXCL`
  and an existing backup is never replaced. A failed rename leaves the file, `SaveHistory` returns an error and writes
  nothing over it, and the next load tries again (`Store.stale`, the `rename` and stamp seams in `internal/session/store.go`).
* **Fold, "Generate the fold".** `scripts/wiregen.py` emits the keyed-state fold: `internal/wire/fold_gen.go` and the
  tail of `wire_gen.dart` (`Keyed`/`wireKeyed`, the key field, the effective op with `x-mcr-op-when`, the upsert merge);
  `state.go` and `wire_state.dart` keep the slots, the budget, the canonical encoder and the state document. The
  generator refuses a keyed type whose key path is not one field or whose conditional op the state does not hold, and
  `--check` compares `fold_gen.go` (99 files). This supersedes pass 1's reading (2), "the fold is hand-written code over
  generated tables".
  * **The first-upsert rule, decided.** Pass 1's Go fold kept `null`, `[]` and `{}` on an upsert with nothing held and the
    Dart fold dropped them. Both now drop them (an empty value is never a present field), by row S4b and AD2's "absent
    keeps", 0252 §5.3, and the reducer's `ev.modes.isNotEmpty ? ev.modes : current.modes`
    (`transcript_reducer.dart:140-143`); the corpus `state.json` files did not change. The shared vectors
    `testdata/wire-fold-vectors.json` (6 cases, including this one) are folded by `TestFoldVectors` and
    `wire_fold_vectors_test.dart`.

**Fixes.**

* **I3.** goconst (`state.go`): the op and envelope-member names are constants (`opRemove`, `opReplace`, `opSet`,
  `opUpsert`, `keyField`, `seqField`, `sessionIDField`, `timestampField`, `typeField`). `make pre-add-check` over the 15
  touched Go files exits 0 (gofmt, golangci-lint on linux, darwin, windows and every opt-in tag, govulncheck); it now
  belongs to this phase's fast checks. `foldKeyedLocked` and `appendHistoryLocked` return the error and the two call sites
  (`manager.go` pump, `commands.go` `emitEventLocked`) log it through `m.log`; no global `slog` remains.
* **CHANGELOG.** "on first start the daemon renames each such `history.json`" now reads "on each session's first load",
  and says a taken name is never overwritten and a failed rename leaves the file.
* **CL1's phone half.** `WireState.clear` has no production caller yet. Carry-forward notes are in P12's and P15's
  sections above ("P12, carry-forward note", "P15, carry-forward note"); P12 calls it where the phone sees `/clear`, and
  P15's exit drives that call site.
* **The NaN and infinity question.** Traced: `usage_update`'s `CostUSD` (`event.go:439`) is assigned nowhere outside tests
  (`git grep CostUSD`; `provider.go:1383` is `AgentSessionUsage`'s). `SessionCost.Amount` (`event.go:453`) has two
  producers: `acpagent/convert.go:30` returns nil for a negative, NaN or infinite amount, and
  `grok/notifications.go:226` is an `int64` tick count divided by the constant `usdTicksPerUSD` (`grok/ops.go:248`).
  No producer can send a value `json.Marshal` refuses, so the fold's marshal error is not reachable today. Decided per the
  record: the error is still returned and logged, the event stays in the ring and the state as it was (row K8e,
  `TestKeyedFoldErrorIsReturned`, with a NaN standing for it).

**Red lines.** `FoldEmitter` cases in `scripts/wiregen_test.py` and `TestFoldVectors` have no base to fail on (`fold_rules`,
`fold_gen.go` and the vectors are new): they fail there by compile error or missing function, and rely on the plants.
`TestRollbackCycleKeepsBothBackups` and `TestSetAsideFailureLeavesTheFileAlone` use the store's new seams, so they fail
at the base by compile error; the SD3 and SD4 plants are their red (the SD3 plant's failure line shows the first backup
replaced by `a2`). The pass-1 `TestSetAsideFailureStartsEmpty` is replaced by the second.

**Plants, pass 2** (`plant.py` at `e4deec5`, through `run-heavy`; 21 run, 20 caught on the first run and the 21st, FG2's Go
plant, caught on its own after `TestUpsertTreatsEmptyAsAbsent` took the `[FG2,K2]` tag): the thirteen pass-1 plants that
still apply, re-anchored (the Go `S8` plant is now in `fold_gen.go`, the Dart `S8` plant in `wire_gen.dart`), and:

| Row | Plant | Caught by |
| --- | --- | --- |
| SD3 | create the backup without `O_EXCL` (truncate) | `keyed_state_test.go:347` `[SD1,SD3] history.1-aaaaaaaa.json.bak does not hold a1's file` |
| SD4 | `SaveHistory` ignores the stale mark | `keyed_state_test.go:279` `[SD1,SD4] SaveHistory wrote over a file of another schema` |
| K8e | `foldKeyedLocked` drops the error | `keyed_state_test.go:367` `[K8e] error = <nil>` |
| FG1 | the generator drops the conditional op from the Go rules | `wiregen_test.py` `[S8] the Go fold must carry x-mcr-op-when` |
| FG1 | the generator allows a conditional op the state does not hold | `wiregen_test.py` `GenError not raised` |
| FG2 | the Go merge keeps an empty value | `state_test.go` `TestFoldVectors` `[FG2,K2,S8]` and `TestUpsertTreatsEmptyAsAbsent` `[FG2,K2]` |
| FG2 | the Dart merge keeps an empty value | `wire_fold_vectors_test.dart` `Expected:` the first-upsert document |

**Branch audit (new branches).** `moveAside`: a free name, a taken name (`history.<stamp>.<n>`, `TestRollbackCycleKeepsBothBackups`
reaches n = 1), a failed `OpenFile` that is not `ErrExist` (not reached: it needs a session directory that cannot be
written, which `SaveHistory`'s `MkdirAll` and the earlier `ReadFile` have just done; evidence `store.go` `moveAside`, probe:
none other than the injected `rename`, so the branch is a plain return of the OS error) and a failed rename (the
seam, `TestSetAsideFailureLeavesTheFileAlone`, which also asserts no empty reservation is left). `stale`: set, cleared by a
successful retry (same test), by a load of a file that is gone or of the right stamp (`LoadHistoryState`; the
file-gone arm is not tested: the same one-line `delete`), and by `Delete`. `foldMerge`/`foldEmpty` and the Dart twins: held
and not held, each empty kind, a present value (the vectors). The generator: a refused key path and a refused op (tests).
`appendHistoryLocked`'s two log sites run only on a fold error, which no producer can cause (the NaN trace above); the
returned error is tested at `entry` level.

**Repeated race runs.** The twelve session tests that wait on a goroutine or an event, or that changed (`TestHistoryFileCarriesKeyedState`,
`TestHistoryOfAnotherSchemaSetAside`, `TestSetAsideSessionContinuesPastLastSeq`, `TestClearEmptiesKeyedState`,
`TestStoredEventFoldsIntoSavedState`, `TestStateSurvivesEviction`, `TestUnreadableStateKeepsTheEvents`,
`TestSetAsideFailureLeavesTheFileAlone`, `TestRollbackCycleKeepsBothBackups`, `TestKeyedFoldErrorIsReturned`,
`TestKeyedStateWithoutAStoreIsEmpty`, `TestEmptyStateIsNotSaved`): `env GOMAXPROCS=2 go test -race -count=50` exit 0 on the
Linux machine (`run-on-host --need linux --race`) and exit 0 on the Mac (`run-heavy`). No wall-clock deadline decides any
of them: the daemon's delivery is awaited on a channel, and the rename failure is injected, not timed.

**Docs, pass 2.** `docs/guides/protocol-v1.md` (backup names, a failed rename), `docs/architecture.md` and
`apps/mobile/docs/architecture.md` (the generated fold, the vectors), `CHANGELOG.md` (first load; names; a failed rename),
`0257-PLAN` rollout note, this record's P12 and P15 notes. Open: none.

**Fast checks, pass 2.** `make pre-add-check` (15 files) 0; `golangci-lint run` of `internal/wire`, `session`, `event`,
`ws` 0; `go vet`, `gofmt -l` clean; `go test -count=1` of `internal/wire/...`, `event`, `protocol`, `scripts/...`,
`session` 0; `scripts/wiregen_test.py` 0 (182 tests); `wiregen.py --check` 0 (99 files); `--check-rev` against `HEAD`'s
schema 0 (rev 2: the schema did not change in pass 2); `flutter test` (`timeout -k 30 1800`, `run-heavy`) of the corpus,
state, fold-vector, clear, cache and `history_replay`/`transcripts_container` files 208 passed; `flutter analyze` and
`dart format` of the changed Dart files clean. The three full gates have not run.

#### P10 build pass 3, 2026-12-10: deviation, delta-review minors (MADR Amendment AM)

A third build pass on one phase is a deviation. The owner approved it, 2026-12-09, on the pass-2 delta review's Minor
items, quoted: **"Pass 3 now, then commit"** (option text: "A fresh builder fixes all five items, adds plants, then a
delta review, then all three full gates again (Mac preflight, Linux race, Windows)"). Rows K8f, SD5, SD6, FG3 and FG4
and AD144 to AD146 are in MADR Amendment AM. The pass-2 delta review's report is not on disk; the items below are from
the coordinator's ledger, each located in the code first.

1. **A stored event's fold error is dropped.** `internal/session/commands.go`, `emitStoredEvent`: `_, _ = state.Apply`
   and the marshal error discarded. Fix: one `foldKeyed` function (`manager.go`) used by `foldKeyedLocked` and this path;
   the error is logged. Row K8f.
2. **An empty backup after a crash between the claim and the rename.** `internal/session/store.go`, `moveAside`. No row
   decides it, so nothing is built: it is a question to the owner (Amendment AM, "Open").
3. **Two more fold vectors.** FG3 and FG4, in `testdata/wire-fold-vectors.json`, folded by `TestFoldVectors` and
   `wire_fold_vectors_test.dart`.
4. **`moveAside`'s failed `OpenFile` that is not `ErrExist`** (`store.go`), through a `claim` seam. Row SD5.
5. **`stale`'s file-gone arm** (`store.go`, `LoadHistoryState`). Row SD6.

Also: the 12 P10 lines of `CHANGELOG.md` that the `v0.28.0` release commented out ("Do not worry about the changelog.
Just comment the lines for now.") are live again: the two comment lines removed, no other CHANGELOG change
(`git diff` hunk `@@ -69,0 +70,12 @@`).

**Fixes.**

* **Item 1 (K8f).** `foldKeyed(state, ev)` (`manager.go`) is the one fold; `foldKeyedLocked` calls it and
  `emitStoredEvent` (`commands.go`) now logs its error through `m.log` ("keyed state not updated", with the session id)
  where it was `_, _ = state.Apply`. The `wire` import left `commands.go`.
* **Item 2.** First reported as a question; the owner ruled it, 2026-12-10, quoted: **"Reuse an empty backup name
  (Recommended)"** (see "Item 2, ruled" below; MADR AD147, row SD7).
* **Item 3 (FG3, FG4).** Two vectors added to `testdata/wire-fold-vectors.json` (8 cases now; the thresholds in
  `TestFoldVectors` and `wire_fold_vectors_test.dart` are 8). FG3, "a replace keyed by approval_group_id holds one slot
  per group, and an absent key is a slot of its own": five `approval_summary` events, groups `g1`, `g2`, `g1` again and two
  with none; the document holds `g1` at seq 3, `g2` at seq 2 and one keyless slot at seq 5 (the latest). FG4, "an upsert
  replaces a field it carries whole and keeps the rest, for collaboration_mode too": a held two-item
  `collaboration_modes` and `current_collaboration_mode_id`, then an event with a one-item list and no id; the document
  holds the one-item list and the held id. The docs were written by `-update-corpus` and read by hand against these rules;
  the Dart fold gives the same bytes.
* **Items 4 and 5 (SD5, SD6).** `Store.claim` (`claimFile`, the `O_EXCL` create) is a seam beside `rename`, used by
  `moveAside`. `TestBackupClaimFailureLeavesTheFileAlone` fails the claim: nothing is renamed, the file and its directory
  are untouched, a save is refused, and the retry sets it aside. `TestStaleClearsWhenTheFileIsGone` marks a session stale,
  removes the file, and loads and saves.
* **Tags.** plant.py counts a failure tagged with another row against a plant, so assertions that rest on a sibling row
  carry its tag: `[K7a,K8f]`, `[SD1,SD5]`, `[SD4,SD5]`, `[SD1,SD4,SD6]` (the new tests), `[FG3,K2,S8]` (`TestCorpusFold`:
  the corpus has an `approval_summary` case) and `[FG2,FG4,K2]` (`TestUpsertTreatsEmptyAsAbsent` uses
  `collaboration_mode`). `TestFoldVectors` is `[FG2,FG3,FG4,K2,S8]`. The "wrote over" check in the SD5 test is a `Fatal`,
  so a plant that lets a save through gives one line, not the later ones.

**Red lines.** The fixes were written before the tests (a breach of the order, recorded here), so the base is not run for
K8f and SD5. K8f: the plant "drop the error again" is the red, `keyed_state_test.go:455` `[K8f] the fold error was not
logged`. SD5: it fails at the base by compile error (no `claim`); its plant gives `:368` `[SD5] renamed ... history.json
to ... history.unstamped.json.bak though the claim failed`. SD6: the branch already worked, so the test is green at the
base; its plant is the red, `:421` `[SD6] the session is still stale after its file is gone`. *(2026-12-24, delta review
M3: at `b1815e31` and at HEAD `ec5d6b6a` the K8f line is `:489` and the SD6 line `:455`; the item-2 test inserted
above them moved both.)* The vectors were red with
empty docs: `state_test.go:64` `[FG2,K2,S8] a replace keyed by approval_group_id holds one slot per group ...` with the
fold's document under `got` and nothing under `want`, and the same for the collaboration_mode vector, before
`-update-corpus`.

**Plants, pass 3** (`plant.py` at `e4deec5`, through `run-heavy`; the P10 plants file is not on disk from pass 2, so it was
rebuilt from this entry's tables in the session scratch directory and is not committed): 28 run = the 14 pass-1 plants,
the 7 of pass 2 and 7 new, one per row below. Run 1 caught 23 (K7a, SD1, SD4, FG3 Go and FG4 Go failed another row's
tag), run 2 caught 26, run 3 caught 27 and the 28th, SD4's, was caught on its own (`--only`) after the SD5 test's
"wrote over" check became a `Fatal`: `keyed_state_test.go:279` `[SD1,SD4] SaveHistory wrote over a file of another schema
that could not be set aside`. Final: 28 run, 28 caught.

| Row | Plant | Caught by |
| --- | --- | --- |
| K8f | `emitStoredEvent` drops the fold error again | `keyed_state_test.go` ~~`:455`~~ `:489` `[K8f] the fold error was not logged` *(line corrected 2026-12-24, delta review M3)* |
| SD5 | ignore the claim's error | `keyed_state_test.go:368` `[SD5] renamed ... though the claim failed` |
| SD6 | leave the stale mark when the file is gone | `keyed_state_test.go` ~~`:421`~~ `:455` `[SD6] the session is still stale after its file is gone` *(line corrected 2026-12-24, delta review M3)* |
| FG3 | the Go key table drops `approval_group_id` | `TestFoldVectors` `[FG2,FG3,FG4,K2,S8]` (and `TestCorpusFold` `[FG3,K2,S8]`) |
| FG3 | the Dart key table drops `approval_group_id` | `wire_fold_vectors_test.dart` `Expected:` the first vector's document |
| FG4 | the Go table folds `collaboration_mode` as a replace | `TestUpsertTreatsEmptyAsAbsent` `[FG2,FG4,K2]` and `TestFoldVectors` |
| FG4 | the Dart table folds `collaboration_mode` as a replace | `wire_fold_vectors_test.dart` `Expected:` the second vector's document |

**Branch audit, pass 3.** `moveAside`'s failed `OpenFile` that is not `ErrExist` (SD5) and `stale`'s file-gone arm (SD6)
are tested, which closes pass 2's two "not reached" notes. `emitStoredEvent`'s log site runs only on a fold error, so
K8f uses the same NaN as K8e. Nothing else is new.

**Repeated race runs.** The pass-2 twelve session tests and the three new ones (`TestBackupClaimFailureLeavesTheFileAlone`,
`TestStaleClearsWhenTheFileIsGone`, `TestStoredKeyedFoldErrorIsLogged`; none waits on a goroutine, timer or event, so they
are in the run for completeness): `env GOMAXPROCS=2 go test -race -count=50` exit 0 on the Linux machine
(`run-on-host --need linux --race`) and exit 0 on the Mac (`run-heavy`). No wall-clock deadline decides any of them.

**Docs, pass 3.** `docs/guides/protocol-v1.md` (a backup name that cannot be created leaves the file; a stale session
whose file is gone saves again), `docs/architecture.md` (the vectors' cases). `apps/mobile/docs/architecture.md` and
`CHANGELOG.md` (beyond the two comment lines) needed no change. Open: the one question above.

**Fast checks, pass 3.** `make pre-add-check` (the five Go files) 0 (run again after the last test edit, 0);
`golangci-lint run` of `internal/session/...` and `internal/wire/...` 0; `go vet`, `gofmt -l` clean;
`go test -count=1` of `internal/wire/...`, `event`, `protocol`, `scripts`, `session`, `ws` 0; `scripts/wiregen_test.py` 0
(182 tests); `wiregen.py --check` 0 (99 files); `--check-rev` against `HEAD`'s schema 0 (the schema did not change);
`flutter test` (`timeout -k 30 1800`, `run-heavy`) of the fold-vector, corpus, state, clear, cache-stamp and tables files
152 passed; `flutter analyze` and `dart format` of `wire_fold_vectors_test.dart` clean; `make check-records` 0;
`make markdownlint-docs` 0 and `markdownlint-records` 0. The three full gates have not run.

**Item 2, ruled (2026-12-10).** The owner ruled, quoted: **"Reuse an empty backup name (Recommended)"** (option text:
"moveAside treats an existing 0-byte backup as free and renames over it (an empty backup holds no data, and the store
lock serialises it). Cost: a few lines, one row, a test and a plant in this pass; the first time a backup name is
overwritten, only when empty"). MADR AD147, row SD7.

* **Fix.** `moveAside` (`store.go`): on `ErrExist` it stats the name; a regular 0-byte file is renamed over and its name
  used (a failed rename is returned, the stale path of SD4), anything else takes the next name as before.
* **Test, red first.** `TestEmptyBackupNameIsReused` before the code: `keyed_state_test.go:415` `[SD7] the empty backup name
  was not reused: err=<nil> ""`, `:418` `[SD7] the file skipped an empty backup name`, `:427` `[SD3,SD7] a backup with
  content was replaced`, `:430` `[SD3,SD7] the second file did not take the next free name`. It does not wait on a
  goroutine, timer or event, so no repeated race run was made for it. Tags `[SD1,SD3,SD7]` on the rollback test and
  `[SD1,SD7]` on the SD7 test's load check.
* **Plant.** SD7, "treat any existing backup as free" (`fi.Size() == 0` to `>= 0`): caught by `keyed_state_test.go:427`
  `[SD3,SD7] a backup with content was replaced`.
* **Plants, whole set, after the last test edit: 29 run, 29 caught, 0 not caught.** The Mac's `run-heavy` queue held
  another repository's plant run for over 55 minutes, and the coordinator cancelled this run's queued ticket at the
  owner's request. The set ran on the Linux machine instead (`run-heavy` there, a copy of this working tree with its 65
  uncommitted paths in a scratch directory, plant.py at `e4deec5`), exit 0. The scratch copy was deleted.
* **Fast checks, that machine, on the same copy.** `make pre-add-check` (five Go files) 0; `golangci-lint run` of
  `internal/session/...` and `internal/wire/...` 0; `go vet` 0, `gofmt -l` clean; `go test -count=1` of `internal/wire/...`,
  `session`, `ws`, `event`, `protocol` 0.
* **Docs.** `docs/guides/protocol-v1.md` (a 0-byte backup is renamed over; one with content never). `CHANGELOG.md` is
  unchanged by instruction ("A name already taken is never overwritten" now reads slightly stronger than a 0-byte name,
  a follow-up for the release notes).

#### P10 close-out, 2026-12-24 (record pass; nothing built)

The owner's ruling of 2026-12-24, quoted exactly: **"Close P10, fix M1-M3, then P11 (Recommended)"**. This entry closes
P10's record; P10f below carries the review's minors; P11's re-ground and missing-case review follow.

* **Commit.** P10, passes 1 to 3 and item 2, is the owner's `b1815e31` "feat(wire): fold keyed state and stamp history
  with schema hash" (2026-12-11), on top of P9r's `19b91e6f`. Nothing in `internal/session/` has changed since
  (`git log b1815e31..ec5d6b6a -- internal/session/` is empty).
* **Delta review.** [0251-REPORT-p10-delta-review.md](../reports/0251-REPORT-p10-delta-review.md): APPROVE, 0 Blocker,
  0 Important, 3 Minor (M1 to M3), reviewing `b1815e31` at `e28b3283`. Every pass-3 item and item 2 is FIXED at the line
  and test the report names.
* **The three full gates.** Each pass above ends "The three full gates have not run". They ran on 2026-12-11 as
  [0258-PLAN-move-to-go-1-27-5-and-the-x-modules-it-needs.md](0258-PLAN-move-to-go-1-27-5-and-the-x-modules-it-needs.md)
  Phase 1's gates, on `c2f0e7a5` (which holds `b1815e31`) with that phase's changes; that PLAN's step 8 says "These runs
  also serve as 0251 P10's gates", and its row R17 the same. Its "Gates (R17)" table, lines 270 to 272:
  `run-heavy -- make preflight` on the macOS machine, exit 0, "preflight passed"; `run-on-host --need linux --race --
  make preflight` on the Linux machine, exit 0, "preflight passed", `go test -race ./...` included; `run-on-host --need
  windows -- make ci-windows` on the Windows laptop, exit 0, "ALL SELECTED CHECKS PASSED".
* **CI.** Run 48994713505 on `e5bbbae` (which holds `b1815e31`): `success`, 9 of 9 jobs (0258-PLAN, "Phase 2"). Master's
  latest run, 51653842150 on `ec5d6b6a`, is `success`.
* **Release.** P10's commit ships in no release until AD141 and row REL1 allow it (MADR Amendment AL); the owner's
  "Hold everything" of 2026-12-12 stands (0258-MADR R29). A v0.28.1 hotfix off `19b91e6f`, which AD141 allows, is
  recorded in the 0258 pair (its Amendment C and Phase 4); it carries none of P10.
* **Open after this entry:** M1 and M2 (P10f, below), and the CHANGELOG wording follow-up the report names. M3 is
  fixed by this record pass: the pass-3 plants table and its red-lines paragraph above carry the corrected lines
  (`:489` for K8f, `:455` for SD6), each annotated with this date.

P10 is done in code and gated. Its record closes when P10f is committed.

#### P10f, 2026-12-24: the delta review's minors (approved with the ruling above; one commit, before P11)

A follow-up of P10, not a new phase: it adds no row and changes no production behaviour. It runs as its own commit
before P11's build, so P11's base has none of P10's minors open.

1. **Re-ground.** `internal/session/store.go:406-436` (`moveAside`; the 0-byte arm's failed rename at `:419-421`),
   `internal/session/manager.go:379-392` (`foldKeyed`), `internal/session/commands.go:1633-1684` (`emitStoredEvent`; the
   fold at `:1660`, the save at `:1663`), `internal/session/keyed_state_test.go:403-433` (`TestEmptyBackupNameIsReused`)
   and `:463-493` (`TestStoredKeyedFoldErrorIsLogged`), at HEAD `ec5d6b6a`. A moved line is a dated note here.
2. **M1, SD7's untested arm (`store.go:419-421`).** The 0-byte backup's rename fails. Outcome, already decided (AD147:
   "a failed rename is returned, the stale path of SD4"): `LoadHistory` sets nothing aside, `history.json` keeps its
   bytes, `SaveHistory` returns an error and writes nothing over it, the 0-byte backup is still there and still 0 bytes,
   and once the `rename` seam is restored the next load renames into that same name (no `.1` name is made). Test: a
   second case of `TestEmptyBackupNameIsReused` (or a sibling test beside it) using the `rename` seam, tagged
   `[SD4,SD7]`. It tests existing behaviour, so it is green at the base and its plant is its red, as SD6's was.
   **Plant:** in the 0-byte arm, return `name, nil` when the rename fails. Must be caught by the new case's
   "wrote over" assertion and by no other test's tag.
3. **M2, K8f's state check cannot fail for its reason (`keyed_state_test.go:491`).** The NaN that makes the fold fail
   also makes `saveHistoryLocked`'s marshal fail (`commands.go:1663`), so `mgr.KeyedState("stored2")` rereads the good
   event's save whatever the fold did to the in-memory state. Fix: (a) a direct test of `foldKeyed`
   (`TestFoldKeyedErrorLeavesTheSlots`, `internal/session`), the one fold both paths call since AD144: a state holding
   the good `usage_update`, then the NaN event; `foldKeyed` returns the error and every slot (type, key, `seq`, snapshot
   bytes) is as before; tag `[K8e,K8f]`. (b) The `:491` assertion keeps its check and its message is corrected to what it
   proves: the failed save wrote nothing over the earlier state. **Plant:** ~~in `foldKeyed`, on a marshal error, apply
   a stand-in snapshot (`{}`) before returning the error~~ *(amended 2026-12-24, pass 2: see the deviation below)* in
   `foldKeyed`'s error arm, apply a typed stand-in, `state.Apply(ev.Seq, []byte("{\"type\":\"usage_update\"}"))`,
   before returning the error. Must be caught by `TestFoldKeyedErrorLeavesTheSlots`.
4. **The CHANGELOG wording (the report's "Follow-ups").** `CHANGELOG.md:20`, under `## [Unreleased]`: "A name already
   taken is never overwritten" becomes "A backup with content is never overwritten; an empty one, left by a crash
   between claiming the name and the rename, is reused". No test (a text change).
5. **Gates.** `make pre-add-check FILES="internal/session/keyed_state_test.go"` (and any other changed Go file), exit 0;
   `go test -count=1 ./internal/session/`, exit 0; the two plants through go-shared's `plant.py` (on a scratch copy),
   2 run, 2 caught; `make check-records`, `make markdownlint-docs` and `make markdownlint-records`, exit 0. Neither new
   test waits on a goroutine, timer or event, so no repeated race run is due. The three full gates run with P11's
   gates, before the next push.

Exit: no blocker; M1 and M2 tested; both plants caught; the owner commits. Then this PLAN names the commit and P10's
record is closed.

**Deviation, 2026-12-24, P10f pass 2 (M2's plant).** Found in pass 1: step 3's plant, applying `{}` in `foldKeyed`'s
error arm, is a no-op, because `State.Apply` (`internal/wire/state.go:67-80`) ignores an event with no `type`; no test
could fail on it ("nothing failed"). The owner's ruling, quoted exactly: **"Use the typed stand-in (Recommended)"**.
The plant now applies a typed event, `state.Apply(ev.Seq, []byte("{\"type\":\"usage_update\"}"))`, in the error arm.
No file is added to the phase's scope; no MADR decision or row changes.

#### P10f execution, 2026-12-24, pass 2 (built; the owner commits)

* **Changes.** `internal/session/keyed_state_test.go` (M1's second case, tagged `[SD4,SD7]`; M2's
  `TestFoldKeyedErrorLeavesTheSlots`, tagged `[K8e,K8f]`; the `:491` message corrected), `CHANGELOG.md` (the wording of
  step 4, wrapped to the 200-column limit), and this PLAN. No production file changed.
* **Plants** (go-shared `plant.py`, plants file in the session scratch area): `plants: 2 run, 2 caught, 0 not caught`,
  exit 0. M1: `keyed_state_test.go:458: [SD4,SD7] SaveHistory wrote over a file whose empty backup could not be renamed
  over`. M2 (typed): `keyed_state_test.go:567: [K8e,K8f] slot 0 changed by a failed fold: usage_update/@4 ..., was
  usage_update/@3 ...`. Pass 1's `{}` plant: "nothing failed", the reason for the deviation.
* **Gates.** `go test -count=1 ./internal/session/` exit 0; `gofmt -l internal/session` empty; `make pre-add-check
  FILES="internal/session/keyed_state_test.go"` exit 0; `make check-records` exit 0; `make markdownlint-records` exit 0;
  `make markdownlint-docs` exit 0 after the CHANGELOG line was wrapped (first run: MD013 at `CHANGELOG.md:20`, 201 of
  200); `run-heavy -- make lint` exit 0 (4 passes, 0 issues; GOOS host, linux, windows and the tag pass);
  `run-heavy -- make preflight` on the macOS machine exit 0, "preflight passed" (`go test -race ./...` and 2,254 Flutter
  tests included). The Linux and Windows runs are the ones that wait for P11's gates, before the next push.
* **Not done.** No commit, no staging (owner). No repeated race run (neither test waits on a goroutine, timer or event).
* **Code review (2026-12-24): fix required, one Important, applied.** Step 4's CHANGELOG text, spliced in as written,
  put the colon after "is reused", so the entry said an empty backup moves to an `.<n>` name. The code renames into the
  same empty name (`store.go:418-422`) and both SD7 tests check that no `.1` name is made. `CHANGELOG.md:20-22` now
  reads: a backup with content is never overwritten, the file takes the `.<n>` name; an empty one is reused. Two Minor
  findings are follow-ups: the doc comment of `TestStoredKeyedFoldErrorIsLogged` (`keyed_state_test.go:503-506`) still
  says the NaN event "is still saved", and `store.go:373` and the CHANGELOG cite list predate AD147/SD7.

**P10 is closed in the record** once the owner commits P10f: its exit criteria (M1 and M2 tested, both plants caught,
no blocker, gates green) are met; M3 was fixed in the close-out entry above.

#### P11 re-ground and missing-case review, 2026-12-24 (records only; not built)

Re-grounded at HEAD `ec5d6b6a` against the rows P11 builds (W7, SC1 to SC6, SC11, SC12, SC5a, S9; MADR Amendments B,
C and AD) and the re-plan above (P11's exit drops `TestSessionConfigMarkerIsAdditive`, `TestUnmarkedReadOfMarkedHistory`,
`TestNoWireOfferIsByteIdentical`, `session_config_legacy_merge_test.dart`, `unknown_key_tolerance_test.dart` and
`transcript_cache_fixture_test.dart`; `TestSessionConfigAlwaysFullWithMarker` becomes `TestSessionConfigAlwaysFull`).

**Cited lines.**

| Cited | Where it is at `ec5d6b6a` | Note |
| --- | --- | --- |
| `acpagent/session.go:2503`, `emitConfigOptions` (Amendment B's P9; MADR "Today only two producers") | `:2505` | moved 2 lines; body unchanged |
| `session.go:2504`, `len(opts) == 0` (AD28) | `:2506` | moved |
| `session.go:2541`, `len(out) == 0` (AD28; SC5's plant) | `:2543-2545` | moved |
| `acpagent.go:1170`, `:1196`, nil callers (AD28) | `:1170`, `:1196` | hold |
| `session.go:1191`, the `session/set_config_option` answer (AD28) | `:1191`; `recordConfigOptions` of the same list at `:1190` | holds; see SC5b below |
| ACP `config_option_update` (SC3) | `session.go:2181`; `recordConfigOptions` at `:2178` | not cited by line before |
| `fake.go:239-254`, `SetConfigOption` (SC2) | `:239-256`, the one-option emit at `:254` | holds |
| Producers of `session_config` | `git grep TypeSessionConfig` outside tests: `session.go:2547` and `fake.go:254` only | holds |
| `transcript_cache.dart:326-340`, no config options (SC11) | the file names no config option (0 matches) | SC11 stays out of scope |
| `protocol-v1.md:2032-2033`, the merge sentence (SC12) | `:2157-2158` | moved 125 lines |
| The phone's merge (SC6) | `transcript_reducer.dart:188-205`; an empty list keeps the current one at `:192` | P11 replaces it |
| `variant.session_config` in the schema | `schema/mcremote-wire.schema.json:7146-7147`: `x-mcr-key: config_options[].id`, `x-mcr-op: upsert` | P11 changes both (reading R-a) |
| The manager's `session_config` re-resolve (0208 D1) | `internal/session/manager.go:1619-1623` | not cited; reads the event after the merge |
| P11's existing exit tests | `TestEventTypesAreDocumented` (`internal/protocol/doc_coverage_test.go:44`), `TestWireSchemaMatchesGoTypes` (`internal/wire/schema_test.go:463`), `TestCorpusFold` (`internal/wire/state_test.go:229`) | the other exit tests are new; `ConfigOptionsPartial` does not exist yet |

**Readings, decided by rows already in the record** (each is a note for P11's build, not a new decision):

* **R-a. `x-mcr-key` leaves `variant.session_config`.** AD107 makes the op `replace`, one list per session. A keyed type
  whose key path is not one field is refused by the generator (AD143, FG1), and `config_options[].id` is not one field,
  so the key goes with the op change; the generated `wireKeys` row goes with it. P10's reading (1), "then joins the
  state with no code change", now reads "with that one schema edit".
* **R-b. The merged list is what is stored.** SC1 has the bridge emit only the complete list, and the ring and
  `history.json` hold what is emitted, so a history page and a replay replace correctly. SC2's test asserts the ring
  entry and the saved `history.json` entry, not only the live frame.
* **R-c. The order of a merged partial (SC2).** A held option is replaced where it stands; a new id is appended, as the
  reducer does today (`transcript_reducer.dart:193-200`).
* **R-d. `/clear`.** P11 makes `session_config` keyed, so CL1 now empties it. `/clear` relaunches the agent
  (`commands.go:1566-1574`, `manager.go:1408-1418`) and an ACP agent's `session/new` answer sends a complete list again
  (`acpagent.go:1196`); the fake sends none until `SetConfigOption`. No CL1 case changes.
* **R-e. The rev decision.** The op change and the dropped `x-mcr-key` remove no def, property, enum value or type,
  so `--check-rev` does not require a raise; whether they change what a member means is the reviewer's judgment under
  the rev rule above, recorded in P11's entry. `ConfigOptionsPartial` is `x-mcr-go-only` (AD29) and never on the wire.

**Missing case, open (MADR Amendment AN, row SC5b).** AD28 says a nil list "emits nothing and changes nothing", and SC5a
pins the keyed state. The provider's own copy is not covered: `recordConfigOptions` (`session_meta.go:98-99`) assigns
`s.configOptions = opts`, so a `session/set_config_option` answer without the list (`session.go:1190`) or a
`config_option_update` without one (`:2178`) wipes it. The daemon's model, thinking and mode reads
(`selectOption(s.configOptions, …)`, `session_meta.go:101-112`, `session.go:2177-2179`) then find no option while the
keyed state and the phone keep the list. The owner's options are in the MADR's Amendment AN. P11 does not build until
it is ruled.

**SC5b ruled, 2026-12-24 (decided row).** The owner chose **"Nil leaves the provider copy (Recommended)"**. P11 adds one
guard, one test and one plant:

* **Guard.** `recordConfigOptions` (`internal/provider/acpagent/session_meta.go:98-99`) returns without assigning when the
  list is nil, so `s.configOptions` keeps its value for both callers (`session.go:1190`, the `session/set_config_option`
  answer, and `:2178`, the `config_option_update`). A non-nil empty list still replaces the copy. The set path still fails
  as today when the answer carries no option.
* **Test.** `TestNilConfigOptionsKeepProviderCopy` (new, `internal/provider/acpagent`): records a list, then a nil list
  by each caller's path, asserts the copy and the `selectOption` model, thinking and mode reads are unchanged, and that a
  non-nil empty list replaces it.
* **Plant.** `recordConfigOptions` assigns the nil list again (the guard removed); the test above must fail. P11's exit
  names both: no blocker, every decided row tested (SC5b included), plants caught.

**Status.** P11 is not built. Its build brief follows the owner's word to build; SC5b is no longer open and the MADR is
`accepted`.

---
status: in-progress
date: 2026-12-01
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
plant caught.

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
* Docs: `docs/architecture.md`; a pointer in `docs/guides/protocol-v1.md`; `CHANGELOG.md`.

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
| P9 | Negotiation | P7 | N1a, N2 to N8, N10 to N12 |
| P10 | The keyed state, versions as `seq` | P8 | W4, W12, A1a, K2, K7a, K8, X17m, S8 |
| P11 | `session_config` full-list replace | P9 | W7, SC1 to SC12, SC5a, S9 |
| P12 | `session.state`, in-band keyframes, history `state` | P10 | K1a, K3a, K3b, K4a, K5, K9, X16, E1 |
| P13 | The delta core | P11 | X3, X4, X4a, X5a, X5b, X12 |
| P14 | Plan deltas: the daemon's encoding | P12, part 1 | X1, X2b, X7 to X11, X13a (Go), X15, X17 |
| P15 | Plan deltas: the phone's apply and heal | P12, part 2 | X6a, X13a (Dart), X18, X19 |
| P16 | The other keyed types, and re-measurement | P13 | X14, SC13 |
| P17 | Go: the `Event` carrier generated | P14 | W10, GF1, GF2, GF3 |
| P18 | Go: protocol payload structs generated | P15 | GF4 |
| P19 | Go: typed constructors; the fake uses them | P16, part 1 | GF5 |
| P20 | Go: `acpagent` (with `acptest`), `grok` and `opencode` move | P16, part 2 | GF6 (these packages) |
| P21 | Go: `codex` moves | P17, part 1 | GF6 (this package) |
| P22 | Go: `httpagent` and `kilo` move | P17, part 2 | GF6 (these packages) |
| P23 | Go: `session`, `chunkbuf` and `sessionutil` move; no literal remains | P17, part 3 | GF6 (all) |
| P24 | `plan_path` in the daemon | P18 | PP1 to PP10, PP8a, PP12, PP13, PP14 |
| P25 | `plan_path` on the phone, the row built fresh | P19 | PP11 |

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

### P9. Negotiation, amended

* N13 is replaced by N13a, which moved to P4. N1a's goldens are today's at this phase.
* Exit: Amendment A's P7 exit, without `TestRelayCarriesWireNegotiation`.

### P10. The keyed state, amended

* Versions are `seq` (AD26); `x-mcr-op-when` in the generated fold (S8).
* Exit, added to Amendment A's P8 exit: `go test -count=1 -run 'TestOpWhenFolds|TestCanonicalLineShape' ./internal/wire/`, exit 0.

### P11. `session_config`, amended

* AD28's nil rule and both early returns (`session.go:2504`, `:2541`); `x-mcr-go-only` for `ConfigOptionsPartial`
  (AD29); N1a's golden for `session_config` gains `config_options_full`.
* Exit, added to Amendment B's P9 exit: `go test -count=1 -run 'TestNilConfigOptionsChangeNothing|TestWireSchemaMatchesGoTypes|TestNoWireOfferIsByteIdentical' ./internal/...`,
  exit 0; E-py (`wiregen_test.py`'s go-only case).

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

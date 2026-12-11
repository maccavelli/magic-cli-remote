---
status: in-progress
date: 2026-12-08
associated-madr: "0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Implement prompt cards on the phone for gobble's live prompt queue

Associated MADR: [0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md](0257-MADR-prompt-cards-for-gobbles-live-prompt-queue.md)

**Approved 2026-12-08.** The owner's ruling, quoted exactly: "Accept; build P1 when free (Recommended)". `accepted` here means approved and not
started, as `0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md` uses it; it moves to
`in-progress` at P0. The order: P0 and P1 once `0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`'s
P1 is committed, since the two share this tree; P2 onward under AR4's gates G1 to G5 and G8, and P2 and P3 ship in
the release G7 names. Text below that reads "nothing below starts" or "the pair is `proposed`" is kept as written
then.

**Proposed 2026-12-08.** Nothing below starts before the owner rules OQ1 to OQ4, accepts the MADR and approves this
PLAN, whole or by phase. The phase order below is OQ4's first option; another ruling reorders it in P0.
*(2026-12-08, Amendment A: OQ1 to OQ6 and three findings ruled, the MADR's Amendment A; this PLAN's Amendment A, at the end,
adds their tests and gates. The path rows are renamed Q1 to Q12 below.)*

## Goal

When this plan is complete:

* Magic offers gobble's prompt queue and reads every member gobble exposes, through neutral Spec hooks, with
  `acpagent` naming no provider (MADR D8, D9);
* the wire carries `prompt`, `scope`, the decision layout, `reason_allowed`, `reason`, `reply_text` and
  `prompt_queue` as new optional members, `SchemaRev` unchanged (D1 to D7, D20); *(2026-12-08, Amendment A: `SchemaRev` raised in P2,
  R10)*
* in a session whose agent answered the offer, the phone shows a chip and popup cards: the permission grid or list,
  the decision card with "Other…" and its field, the reason field after a Reject, the asker, the order, the user's
  typed words as a reply (D10 to D17);
* a gobble prompt waits until it is answered (D18);
* every decided row of the MADR is tested and its plant caught; every other provider's frames and UI are unchanged.

## Scope

**In.** `internal/provider/gobble` (Spec, section, fixtures, tests); `internal/provider/acpagent` (`acpagent.go`,
`session.go`, `elicitation.go`, `extensions.go`, `sessioncaps.go`, tests; and `acptest` where a fake needs the new
members); `internal/event/event.go` (until 0251's P17 generates it); `internal/protocol/messages.go`;
`internal/ws/server.go`; `internal/session` (`pending_asks`, receipts); `schema/mcremote-wire.schema.json` and what
`make wiregen` writes; `testdata/wire-corpus/` and `testdata/wire-payloads/` (gobble's and the payloads' entries);
`go.mod` and `go.sum` (acpext only); the shipped configs' gobble blocks *(2026-12-08, Amendment A: and the setup seed, AR5)*; `apps/mobile/lib` (the chat screen, the
reducer, the models, the notification service, the client's `respondPermission`, new card widgets) and its tests;
`docs/guides/protocol-v1.md` (and `protocol-v2.md` where it lists members), `docs/guides/config.md`, the mobile user
guide's prompts section; `CHANGELOG.md`; these two records; pointer notes in 0179, 0246 and 0251.

**Out.** The MADR's X1 to X8 *(2026-12-08, Amendment A: X1 to X9)*. Any provider but gobble, beyond the shared `acpagent` paths the rows name. gobble-cli,
changed only through its own records. `docs/README.md`'s index rows (the coordinator adds them).

## Entry gates

| Gate | Condition | Phases it holds |
| --- | --- | --- |
| G1 | gobble-cli 0086's P1 tagged `acpext/v0.8.0`, or the next free minor tag, served by the proxy | P2 onward |
| G2 | A gobble release carrying 0086's P4 (decisions) and P5 (the offer answered, `_meta.gobble.prompt`), pinning this repository's acp-go-sdk2 tag (0179 D14 gate 3) | P2 onward |
| G3 | The coordinator's word that gobble's 0086 P8 passed (its row R7: "magic-cli-remote's follow-up can start") | P2 onward |
| G4 | `0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md` P1 committed, so `scripts/wiregen.py --check-rev` exists | P2 onward |
| G5 | OQ4's ruling *(2026-12-08, Amendment A: ruled, AR4)*: under its first option, `0251-PLAN-an-optional-schema-standard-for-the-phone-wire.md` is `complete`; P2 to P4 serialised with 0246's P2 to P7 by the coordinator, one phase at a time | P2 onward |
| G6 | The MADR `accepted`, OQ1 to OQ4 ruled, this PLAN approved *(2026-12-08: met)* | every phase |
| G9 | *(2026-12-08, at approval:)* `0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`'s P1 committed: the two builds share the tree | P0, P1 |
| G7 | *(2026-12-08, Amendment A:)* P2 and P3 ship in the release that carries 0251's last schema-changing phase, so each session's history is set aside once in all (AR6) | the release of P2 and P3 |
| G8 | *(2026-12-08, Amendment A:)* 0246's P6 committed, so its `SchemaRev` raise comes before P2's (R10) | P2 onward |

No release of the daemon or the phone between P2's commit and P3's: the schema hash pairs them (MADR D20). *(2026-12-08, Amendment A: and G7.)*

## Rules for every phase

* **Re-ground first.** Every line the MADR cites that the phase touches is read again at the phase's base and the
  differences recorded before any code.
* **Red first.** Each new test fails at the base on its own assertion, or, for a guard, from its plant.
* **Plants** on a scratch clone, never the tree, with go-shared's `scripts/plant.py`; each caught by its own row's
  test only; the failing line quoted in the execution record.
* **Pre-add.** `make pre-add-check FILES="<the phase's .go files>"`; `dart format` on each staged `.dart` file.
* **Exit.** No blocker; every row of the phase tested; every plant caught; the gates below with host and exit code;
  `code-reviewer` within two passes. A third build pass is a deviation: stop and ask.
* **Heavy runs** one at a time per host: `run-heavy` on the Mac, `run-on-host` for the others.
* **Outputs.** Every command's exit code is written to a file in `<scratch>/0257-pN/` before its output is read.
* **Staging.** Nothing is staged by the builder; the coordinator stages, the owner commits.

## Gates

| Id | Command | Pass |
| --- | --- | --- |
| E1 | `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- timeout -k 60 5400 make preflight` (the Mac) | exit 0, "preflight passed" |
| E2 | `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux --race -- go test -race -count=1 ./...` *(2026-12-08, Amendment A: was `make preflight`; E1's `make preflight` already runs `-race` on the Mac, as 0246's C4 accepts)* | exit 0, on the Linux machine, not a fallback |
| E3 | `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need windows -- make ci-windows` | exit 0, "ci-windows-local: ALL SELECTED CHECKS PASSED" |
| E4 | from `apps/mobile`: `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- timeout -k 30 1800 flutter test` | exit 0, "All tests passed!" |
| E5 | `python3 scripts/wiregen.py --check-rev <the parent commit's schema>`; `make wiregen-check-go`; `make wiregen-check-dart` | each exit 0; the two checks with a non-zero compared-file count |
| E6 | `make check-records`; `npx --yes markdownlint-cli2@0.24.0 --no-globs docs/decisions/0257-*.md` | exit 0; "Linting: 2 files", 0 issues |

E1, E2 and E4 are heavy: never two on one host at once. E5 runs in each phase that touches the schema (P2, P3).

## Implementation Steps

### P0. Records and re-ground

**Needs.** G6.

1. Record the owner's rulings of OQ1 to OQ4 as rows in a dated amendment of the MADR; set it `accepted`; set this
   PLAN `in-progress`; reorder the phases here if OQ4 is not its first option.
2. Re-ground the MADR's "What this repository does today" at the base; record each moved line.
3. Read gobble's acpext tag (G1): confirm where `_meta.gobble.prompt` sits on an elicitation (the form's `_meta`,
   `elicitation.go:60`'s `f.Meta`, or the request's) from acpext's golden frames, and the Go names of `PromptMeta`,
   `PromptOrigin`, `BatchSlot` and the offer's members. A difference from the MADR's D9 is a deviation.
   *(2026-12-08, Amendment A: and gobble's bounds for a reason and for "Other…" text, M17.)*
4. Pointer notes, records only: 0179 (D13's bump, D12 item 9, D15), 0246 (R3, the shared files), 0251 (W7, the
   order). The coordinator adds the index rows.

**Gates.** E6. **Exit.** The notes in; the rulings recorded. **Size.** S.

### P1. gobble's prompts wait

**Needs.** G6. Under OQ4's first option it needs nothing else: it changes no schema and no wire.

**Files.** `internal/provider/gobble/section.go`, `section_test.go`; *(2026-12-08, Amendment A: `internal/cli/service/defaults_mcremote.yaml`
(`:71-73`) and its test, AR5)* a new `internal/provider/gobble/prompt_wait_test.go`;
the gobble blocks of `configs/config.example.yaml`, `config.prod.example.yaml` and `config.mesh-grok.yaml`;
`docs/guides/config.md` (`providers.gobble.permission_timeout_seconds`, `:123`, and the environment table);
`CHANGELOG.md`.

| Row | Test | Red at the base because | Plant |
| --- | --- | --- | --- |
| T1 | `TestGobbleDefaultWaitsForever` | the default is 120 | the default 120 |
| ~~T2~~ AR5 | ~~`TestGobbleSectionRefusesPermissionTimeout`~~ *(2026-12-08, Amendment A: T2 superseded)* `TestGobbleTimeoutReadAsZeroWithOneWarning` (file and environment cases, two sessions, one warning); `TestSeedHasNoGobbleTimeout` | the value is honoured and the seed holds 120 | the value honoured; a warning per session |
| T3 | grok's, opencode's, kilo's and codex's section tests | guards | none |
| L8 | `TestGobblePromptWaitsWithoutTimeout` (gobble's Spec on `acptest`, a permission and a form, a fake clock moved 24 h; both pending, no `timed_out`) | the 120 s timer fires | a 120 s timer armed in the gobble config |

**Gates.** E1, E2, E3, E6. **Docs.** `config.md`, `CHANGELOG.md`. **Size.** S.

### P2. The contract and the daemon

**Needs.** P1; G1 to G5 *(2026-12-08, Amendment A: and G8)*.

**Steps.**

1. `go get github.com/maccavelli/gobble-cli/acpext@<G1's tag>`, `go mod tidy`; only acpext moves. The owner
   recaptures the release fixtures with 0249's capture driver from G2's release into
   `internal/provider/gobble/testdata/wire/<version>/`, with a scenario that raises a tool permission and an
   `ask_user` decision, scanned for identifiers before commit (0179 D13). `KnownGoodVersion` becomes that version.
2. `acpagent`: `Spec.PromptInfo`, `Spec.RejectReasonMeta`, `InitializeMeta` given the agent capabilities' `_meta`,
   `InitializeInfo.PromptQueue` (D8). `RequestPermission` and `CreateElicitation` call the hook and copy its result
   onto the event; `RespondPermission` takes `reason` and checks the option id (D4, D7); the response's `_meta` from
   `RejectReasonMeta`; `reply_text` on the resolved events (D5); `prompt_queue` on `session_capabilities` (D6). If
   OQ3 rules its first option, the shutdown path of D19 joins this step. *(2026-12-08, Amendment A: it did: AR3 and L11.)*
3. `internal/provider/gobble`: the offer, the answer, `_meta.gobble.prompt`'s mapping, the options' scopes, the
   decision layout, the title prefix, the reason's `_meta` (D9).
4. The wire: `event.PromptInfo`, `PermissionOption.scope`, the three `QuestionItem` members, `reason_allowed`,
   `reply_text`, `Capabilities.prompt_queue`, `PermissionRespondPayload.reason`, in the schema (each with
   `x-mcr-order`, bounds as `maxLength` and `maxItems`) and, while 0251's P17 has not run, in Go by hand; `make
   wiregen`; then the corpus (`go test ./internal/provider/acpagent/ ./internal/provider/gobble/ -run
   TestCorpusMatchesProducers -update-corpus`, `python3 scripts/wiregen.py --derive-required`, `make wiregen`) and the
   payload fixtures (`go test ./internal/wire/ -run TestPayloadFixtures -update-corpus`). The phone's generated
   reader changes with them; the phone's UI is P3's.
5. `internal/ws`: `reason`'s bound; `internal/session`: `pending_asks` keeps `prompt`; the receipt omits the reason.

**Tests.**

| Row | Test | Red at the base because | Plant |
| --- | --- | --- | --- |
| W1 | `TestPromptInfoHookFillsEvents` (`acpagent`, a `vendor.a` Spec); `TestWireSchemaMatchesGoTypes` | new | `prompt` dropped in `RequestPermission` |
| W2 | `TestGobbleOptionScopes` | new | `allow_project` to `session` |
| W3, M6 | `TestGobbleDecisionLayout`, `…/other_shapes` | new | `other_field` set to the choice's id; the layout on any two-field form |
| W4 | `TestRejectReasonReachesAgent`; `TestGobbleRejectReasonMeta` | new | the reason not passed |
| W5, M12 (daemon), M13 | `TestReasonReplyText`, `…/whitespace`; `TestDecisionReplyText`, `…/empty` | new | `reply_text` from the choice field; whitespace sent |
| W6, N4 | `TestGobblePromptQueueAnswerSetsCapability`, `…/absent`, `…/false`, `…/malformed` | new | the capability from the offer; a malformed answer taken as true |
| ~~W7~~ R10 | *(2026-12-08, Amendment A: W7 superseded)* `TestPromptQueueRaisedSchemaRev` (`internal/wire`); E5's `--check-rev` | the rev is the parent's | the rev left unchanged |
| W8, Q3 | `TestCorpusMatchesProducers` (non-gobble corpora unchanged) | a guard | `prompt: {}` emitted with no hook |
| W9 | `TestGobblePromptInfoFromMeta/oversized` | new | the cut removed |
| N1 | `TestNoProviderIsNamedInAcpagent` | a guard | `_meta.gobble` in `acpagent/session.go` |
| N2 | `TestNoPromptInfoWithoutHook` | new | a default hook reading `_meta.*.prompt` |
| N3 | `TestGobbleOffersPromptQueue`; `CheckClientCapabilities`'s tests | new | the offer dropped |
| N5 | `TestPromptMetaKeyNotDeclined` | new | every `_meta` declined |
| N6 | `TestGobbleRankAgreesWithAcpextVectors` (reads `testdata/prompt_order.vectors.json` from the pinned acpext module's directory) | new | the `seq` comparison reversed |
| N7 | `TestGobbleTitlePrefixStripped` | new | the prefix kept |
| N8 | `TestOnlyThisPackageImportsAcpext` (`gobble_test.go:384`) | a guard | acpext imported in `acpagent` |
| N9, R4 | `TestGobbleFixturePromptFramesDecode` | new | an unknown member accepted |
| M1 to M5 | `TestGobblePromptInfoFromMeta/absent`, `…/wrong_type`, `…/unknown_words`, `…/bad_batch`, `…/out_of_range` | new | as the MADR's rows |
| M8 | `TestPermissionRespondReasonBounds` (`internal/ws`) | new | the bound at 20000 |
| M9 | `TestReasonRefusedOnAllowOption` | new | the reason sent with an allow |
| M10 | `TestReasonRefusedWithoutHook` | new | the reason dropped silently |
| M11 | `TestUnknownOptionIDRefused` | today any id passes | the id passed to the agent |
| M14 | `TestElicitationRefusesABadAnswerAndKeepsTheForm` (`elicitation_test.go:225`) | a guard | the first value taken |
| Q5 (daemon) | `TestPendingAsksCarryPromptInfo` (`internal/session`) | new | `PendingAsks` strips `prompt` |
| L1 (daemon) | `TestCancelResolvesQueuedPrompts` | new | the waiters left pending |
| L3 | `TestGobbleReaskCarriesAttempt` (`acptest` re-sends an `ask_id` with `attempt` 2 after a reload) | new | `attempt` dropped |
| L5 | `TestWithdrawnPromptResolvesCancelled` | new | the withdrawal ignored |
| L4, AR3 | `TestShutdownLeavesQueuedPromptsOpen` *(2026-12-08, Amendment A: OQ3 ruled)* | new | `session/close` sent at shutdown |
| R8 | `TestReceiptOmitsReason` | new | the reason in the Statement |
| R9 | 0251's case SD tests, run as they stand | guards | none: 0251's rule |
| Q4, Q10, Q11, Q12, L2, T3 | their existing suites (Q4: `codex`, `kilo`, `httpagent`; L2: `TestCloseUnblocksPendingPermission`, `TestCloseSendsSessionClose`, `TestCloseClosesAPendingPermissionCard`) | guards | none |

**Gates.** E1, E2, E3, E5, E6. **Docs.** `protocol-v1.md` (`permission_request`, `question_request`, the two resolved
events, `permission.respond`, `session_capabilities`; and a section "Queued prompts" stating D1's `rank` rule
agent-neutrally), `protocol-v2.md` where it lists members, `CHANGELOG.md`. **Size.** L (about 600 lines of Go, 900 of
tests). It may split at step 4 (P2a the daemon, P2b the wire) if the review asks; no release between them.

### P3. The phone

**Needs.** P2.

**Files.** `apps/mobile/lib/data/chat/chat_models.dart` (a ranked view of the waiting prompts beside the two maps),
`transcript_reducer.dart` (`reply_text` bubbles, deduplicated by prompt id), `apps/mobile/lib/features/chat/chat_screen.dart`
(the chip and the card flow for `prompt_queue` sessions; today's sheets untouched for the rest), new
`prompt_chip.dart`, `prompt_card.dart`, `permission_card.dart`, `decision_card.dart` in `features/chat/`, the client's
`respondPermission` (`reason`), `notification_service.dart` (the asker in the title); their tests. After the reducer
changes, `python3 scripts/recite_wire_ops.py`.

| Row | Test | Red at the base because | Plant |
| --- | --- | --- | --- |
| Q1, U3, M15 | `prompt_queue_order_test.dart`, `…/same_ask_id` | new | permissions first; the comparison reversed; prompts keyed by `ask_id` |
| Q2 | `prompt_cards_gate_test.dart` (no `prompt_queue`: today's sheet) | new | cards without the capability |
| U1 | `prompt_chip_test.dart` | new | the count of permissions only |
| U2, AR1 | `prompt_card_flow_test.dart` `auto_open`, `no_auto_open_over_open_card` *(2026-12-08, Amendment A: OQ1 ruled)* | new | the card opened only on a tap |
| U4 to U7, U22, U23, Q5 (phone), Q7, Q8, Q9, L1 (phone), L6, L9 | `prompt_card_flow_test.dart` `pager`, `arrival_while_shown`, `withdrawn_while_shown`, `advance`, `close_leaves_waiting`, `plain_text`, `reconnect`, `other_device`, `already_answered`, `other_session`, `stop`, `respond_failed`, `cold_start` | new | as the MADR's rows |
| U8 to U11, U19 | `permission_card_test.dart` `grid`, `grid_partial`, `list`, `details`, `reject_reason`, `always_confirm` | new | as the MADR's rows |
| U12 to U17, M7, M12 (phone), M16 | `decision_card_test.dart` `layout`, `other_text`, `decline`, `asker`, `asked_again`, `priority_badge`, `recommended_not_first`, `other_empty_disabled`, `other_bound` | new | as the MADR's rows |
| U18 | `prompt_reply_bubble_test.dart` | new | a second bubble on replay |
| U20, L7 | `permission_loop_test.dart`; `transcript_reducer_test.dart` | guards | none |
| U21, AR2 | `permission_card_test.dart` `approve_all_alike`, `not_alike`, `one_alone` *(2026-12-08, Amendment A: OQ2 ruled)* | new | alike by tool alone |
| A1 to A6 | `prompt_card_a11y_test.dart` `semantics`, `focus_order`, `tap_targets`, `large_text`, `narrow`, `contrast`, `announce` | new | as the MADR's rows |
| NT1 | `prompt_notification_test.dart` | new | inline Allow to an allow-always option; *(2026-12-08, Amendment A: inline Deny to `reject_always`)* |

**Gates.** E1, E2, E3, E4, E5, E6. **Docs.** The mobile user guide's prompts section (the chip, the cards, closing
leaves waiting, the reason and "Other…"); `CHANGELOG.md`. **Size.** L (about 1,200 lines of Dart, 1,500 of tests).

### P4. Acceptance

**Needs.** P3, and one release of the daemon and the phone carrying P2 and P3.

1. `make live-gobble` gains `TestLiveGobblePromptQueue`: a tool permission answered Reject with a reason, and a
   decision answered "Other…" with text, through G2's release; the reason and the text reach gobble's tool result,
   and `reply_text` is on the resolved events. It spends quota: on the owner's word.
2. The owner's run on an Android phone (and an iPhone where one is paired): a root and two background minions
   asking at once; the chip, the order, the asker; a grid answer, a list answer, a decision with "Other…"; a card
   closed and reopened; a second phone answering one; gobble killed and the prompt asked again after a load.
3. The MADR's Confirmation checked; both records' statuses updated.

**Gates.** E1, E2, E3, E4 on the release commit. **Exit.** Both runs pass as written, their frames quoted with
identifiers redacted. **Size.** S.

## Verification

* Every decided row of the MADR is tested in exactly one phase (the row map); out-of-scope rows have none.
* Each phase: its rows' tests with their output, its plants caught, its gates with host and exit code.
* The records: E6 seen failing on a planted break on a scratch copy before it is trusted.

### Row map

| Phase | Rows |
| --- | --- |
| P0 | O1 to O5, R2 and AR4 (recorded), R3, R5, R6 (entry gates and notes) |
| P1 | T1, T2 (superseded), T3, L8, AR5 |
| P2 | W1 to W9, N1 to N9, M1 to M6, M8 to M11, M12 (daemon), M13, M14, Q3, Q4, Q5 (daemon), Q10 to Q12, L1 (daemon), L2 to L5, R1, R4, R7 to R9; R10, L10, L11, AR3, N10, W11, M17 (daemon), Q13 (daemon), U27 (daemon) |
| P3 | Q1, Q2, Q5 (phone), Q7 to Q9, U1 to U23, AR1, AR2, U24 to U27, Q13 (phone), M17 (phone), A1 to A6, M7, M12 (phone), M15, M16, L1 (phone), L6, L7, L9, NT1 |
| P4 | O2's and O3's live check; Q6 (through the relay, if the phone pairs through it) |
| release | AR6 (G7) |
| none | X1 to X9 |

## Rollout and Rollback

P1 ships with any daemon release *(2026-12-09, 0251 Amendment AL, AD141, the owner's ruling "Hold releases from P10 (Recommended)": no daemon or phone release is cut from 0251's P10 commit until the release that carries 0251's last schema-changing phase and this plan's P2 and P3, so P1 rides that release; a hotfix before then ships from a branch off `19b91e6f`)*: a gobble prompt then waits instead of being cancelled at 120 s, and a config with a
non-zero gobble timeout must drop the key *(2026-12-08, Amendment A: superseded by AR5: the value is read as 0, with one warning)*. P2 and P3 ship together: an older phone meets the new daemon's
`version_mismatch` and is told which side to update (0251 AD125). *(2026-12-08, Amendment A: only because P2 raises `SchemaRev`, R10; with
equal revisions AD125's message says "both", which this sentence did not allow for.)* Once 0251's P10 is built, the release carrying P2 changes the
schema hash, so each session's `history.json` written before it is set aside on first load and the transcript starts
empty (0251 AD118, case SD; MADR row R9); a rollback sets aside what P2's release wrote the same way. *(2026-12-08, Amendment A: that release is 0251's last schema-changing one, AR6
and G7, so the set-aside happens once.)* Rollback is
reverting the phase's commit; P2's and P3's together.

## Amendment A, 2026-12-08 (record pass 2)

**Why.** The MADR's Amendment A: the owner ruled OQ1 to OQ6, R10, L10 and U26, and the review added rows. This
amendment adds their tests to the phases and the gates G7 and G8. Steps above are annotated in place, not rewritten.

### P1, amended

**Files.** Also `internal/cli/service/defaults_mcremote.yaml` (the gobble block's `permission_timeout_seconds`,
`:71-73`, removed) and the gobble blocks of the example configs (the key removed, not set to 0).

| Row | Test | Red at the base because | Plant |
| --- | --- | --- | --- |
| AR5 | `TestGobbleTimeoutReadAsZeroWithOneWarning`; `TestSeedHasNoGobbleTimeout` (`internal/cli/service`) | the value is honoured; the seed holds 120 | the value honoured; a warning per session |

### P0, amended

Step 3 also checks X9's premise in the fixture G2's release yields (P2 step 1's recapture, read before P2 starts): that gobble sends a tool call's diff (`tool_call` or `tool_call_update` content) before it sends that call's `session/request_permission`. If it does not, an edit permission's card shows only the path: P0 stops, and the case goes to the owner as a missing row, not an out-of-scope one.

### P2, amended

**Needs.** Also G8 (0246's P6 committed). **Steps.** Step 2 gains the stall watchdog's pause (L10) and the shutdown
path (AR3, L11); step 4 gains `reason_max_bytes`, the text item's `max_bytes` (M17) and `x-mcr-open: true` on `kind`,
`priority` and `scope` (W11), and raises `SchemaRev` (R10).

| Row | Test | Red at the base because | Plant |
| --- | --- | --- | --- |
| R10 | `TestPromptQueueRaisedSchemaRev`; E5's `--check-rev` | the rev is the parent's | the rev left unchanged |
| L10 | `TestStallWatchPausesWhileAskPending` | the watchdog fires during an ask | the watchdog ignores pending asks |
| AR3 | `TestShutdownLeavesQueuedPromptsOpen` | shutdown answers and closes today | `session/close` sent at shutdown |
| L11 | `TestShutdownResolvesPromptsOnTheWire` (`acpagent`: the resolved event emitted; no permission or elicitation response reaches the agent); `TestShutdownSavesResolvedPrompts` (`internal/session`: the resolved event in `history.json` before the daemon exits) | new path | no resolved event at shutdown; and, separately, the waiter answered cancelled to the agent |
| M17 (daemon) | `TestGobbleBoundsFromHook` | new | the 2000-character bound kept |
| N10 | `TestGobblePromptTitleFallback` | new | the title ignored when the request names none |
| W11 | `TestOpenEnumsAreAgentRelayed` (extended) | the new enums are not listed | `scope` left closed |
| Q13 (daemon) | `TestSessionCapabilitiesReachLateDevice` (`internal/ws`) | new | `prompt_queue` sent only live at create |
| U27 (daemon) | `TestGobbleOptionScopes/repeated` | new | scopes set on a repeated call |

### P3, amended

| Row | Test | Red at the base because | Plant |
| --- | --- | --- | --- |
| AR1 | `prompt_card_flow_test.dart` `auto_open`, `no_auto_open_over_open_card` | new | the card opened only on a tap |
| AR2 | `permission_card_test.dart` `approve_all_alike`, `not_alike`, `one_alone` | new | alike by tool name alone |
| U24 | `permission_card_test.dart` `reason_dropped_on_allow` | new | the reason sent with the allow |
| U25 | `prompt_card_flow_test.dart` `swept_after_always` | new | the late Select shows a failure |
| U26 | `prompt_card_flow_test.dart` `batch_counter`; `prompt_chip_test.dart` `grouped` | new | the counter over every waiting prompt; the chip flat |
| U27 (phone) | `permission_card_test.dart` `repeated_list` | new | the grid drawn for a repeated call |
| Q13 (phone) | `prompt_card_flow_test.dart` `late_attach` | new | cards only on a device present at create |
| M17 (phone) | `permission_card_test.dart` `reason_bytes`; `decision_card_test.dart` `other_bytes` | new | the fields count characters, not bytes |
| U15 | `permission_card_test.dart` `asker`, beside `decision_card_test.dart` `asker` | new | a minion shown as "Agent" |
| U19 | `permission_card_test.dart` `always_confirm` (Session, Project and Everywhere cells each confirm; Once does not) | new | the Session cell skips the dialog |

### Release

G7: the release that carries P2 and P3 is the one that carries 0251's last schema-changing phase; no release between
that phase's commit and P3's. P4's live runs use that release.

### Exit, restated

Every decided row of the MADR's state table and of its Amendment A in exactly one phase (the row map, as annotated);
X1 to X9 none.

## Amendment B, 2026-12-08 (P0 deviations ruled by the owner)

**Why.** The MADR's Amendment B: X9's premise failed, and L8's fake clock had no seam. The owner ruled "Carry rawInput; show as
details (Recommended)" and "Add a clock seam". Steps above are annotated, not rewritten.

### P1, amended (file list)

**Files.** Also `internal/provider/acpagent/config.go` (`Config.NewTimer`, `Timer`, `Config.timer`), `session.go` (`awaitDecision`'s
timer, `:2754`) and `extensions.go` (`awaitQuestion`'s timer, `:154`), and a new `internal/provider/acpagent/timer_test.go`.

| Row | Test | Red at the base because | Plant |
| --- | --- | --- | --- |
| AL8 | `TestConfigNewTimerArmsTheAsksTimer` (`acpagent`: a fake timer armed with the configured timeout for a permission and for a form; fired, each resolves cancelled with `timed_out`; with timeout 0 no timer is armed) | `Config` has no `NewTimer` | the ask waits call `time.NewTimer` directly |
| L8 | `TestGobblePromptWaitsWithoutTimeout` on the seam: gobble's default config, a permission and a form pending, a fake clock moved 24 h, both still pending and answerable, no `timed_out`; a 120 s control on the same clock times out | there is no clock to move | a 120 s timer armed in the gobble config |

The seam is an enabler, not a behaviour change: it was added before its test, with every existing `acpagent` test as its guard.

### P2, amended (file list and tests)

**Files.** Also `internal/event/event.go`, `internal/protocol`, the schema and `apps/mobile`'s generated reader: `permission_request`
gains `raw_input` (at most 16384 bytes) and `raw_input_cut`; `internal/provider/acpagent/session.go`'s `RequestPermission` copies
the request's `toolCall.rawInput` as compact JSON text, cut on a rune boundary.

| Row | Test | Red at the base because | Plant |
| --- | --- | --- | --- |
| RI1 to RI4 | `TestPermissionRawInputCarried`, `…/oversize`, `…/non_object`, `…/absent`; `TestWireSchemaMatchesGoTypes` | new | `raw_input` dropped; the cut removed; a non-object dropped |
| RI2 | `…/oversize` counts bytes (a 20000-byte object, a 6000-rune CJK string); the schema bound is characters, the daemon's cut is bytes | new | the bytes counted as characters |
| RI6, RI8 | `TestPermissionRawInputOnlyWhenOptedIn`; `TestGobbleCarriesRawInput`; `TestCorpusMatchesProducers` (the non-gobble corpora unchanged) | new; a guard | the opt-in flag ignored; gobble not setting it |
| RI7 | `TestReceiptOmitsRawInput` (`internal/session`) | new | `raw_input` put in the Statement |
| RI9 (daemon) | `TestStoredPermissionRequestHoldsNoRawInput` (`internal/session`: `history.json` and replay hold none; `pending_asks` has it) | new | the member persisted |

### P3, amended (tests)

| Row | Test | Red at the base because | Plant |
| --- | --- | --- | --- |
| RI4, RI5 | `permission_card_test.dart` `details_absent`, `details_toggle`, `details_cut` | new | the toggle drawn with nothing behind it; open at card open; the cut mark dropped |
| RI6 | `prompt_cards_gate_test.dart` `no_details_in_sheet` | new | the Details drawn in today's sheet |
| RI7 | `prompt_notification_test.dart` (extended) | new | `raw_input` in a notification |
| RI9 (phone) | `transcript_cache_test.dart` `no_raw_input_stored`; `permission_card_test.dart` `details_after_replay_absent` | new | the member cached |
| A7 | `prompt_card_a11y_test.dart` `details` (label, expanded state, text scale 2.0, 48 dp target) | new | the toggle unlabelled; the text clipped |

### Row map, amended

P1 also holds AL8 and L8; P2 holds X9's successors RI1 to RI4, RI6 and RI8 (daemon), RI7 (daemon), RI9 (daemon) and AL8's guard; P3 holds RI4 to RI6
(phone), RI7 (phone), RI9 (phone) and A7; X9 none (superseded). The Amendment B rows RI8, RI9 and A7 were ruled or fixed on 2026-12-08 after P1's build; P1 is
unaffected. Exit, restated: X1 to X8 none.

## Execution record

### P0 (2026-12-08)

* **Re-ground at `00f47197`** (the MADR cited `eaeb0d65`; `git diff eaeb0d65 00f47197` over the Go files the MADR cites). No Go
  file the MADR cites changed: `acpagent`, `event`, `ws`, `session`, `gobble`, `internal/protocol/messages.go` and the mobile `lib`
  files are as cited, so every cited line number holds, including P1's (`section.go:26`, `defaults_mcremote.yaml:73`).
  Moved: `go.mod` (0246 P1 added `go-llmprovider-sdk/authcontract v0.1.0` at `:13`): `acpext v0.6.0` is now `:16` (was `:15`);
  `acp-go-sdk2 v1.38.0` stays `:11`. The schema grew by 502 lines: `variant.permission_request` `:6825` (was `:6332`),
  `variant.permission_resolved` `:6876` (`:6383`), `variant.question_request` `:6961` (`:6468`), `variant.question_resolved` `:7012`
  (`:6519`), `$id` `:7734` (`:7241`). No decision changes.
* **Step 3, acpext's golden frames (G1).** Not read: G1 is unmet (acpext is at `v0.6.0`, the queue's tag is not out), so the D9
  shape question stays P2's entry check.
* **X9's premise check (P0 amended): failed.** The 0.12.0 fixture holds no permission (`meta.json`: "no permission was asked"); gobble's
  source shows it sends no diff before it asks (the diff is built from `tool.Result.Diffs` after the call ran). Reported to the
  owner as a missing row; ruled "Carry rawInput; show as details (Recommended)"; recorded as the MADR's Amendment B and this
  amendment's rows RI1 to RI7. L8's clock: ruled "Add a clock seam"; row AL8.
* **Pointer notes** added to `0179`, `0246` and `0251` (records only).
* This PLAN is `in-progress`.

### P1 (2026-12-08), pass 1

* **Built.** `internal/provider/gobble/section.go` (default 0; `Validate` reads any value as 0 and keeps it; `New` writes one
  warning naming the key and this record); `internal/provider/acpagent` `config.go`, `session.go`, `extensions.go` (the AL8
  seam, added before its test, with the whole package as its guard); the key left out of the seed and the three example
  configs; docs: `docs/guides/config.md` (the gobble row and the environment table), `README.md` (a `providers.gobble` row in
  the key list, which had none), `CHANGELOG.md`. Architecture and the mobile guide name no gobble timeout.
* **Red at the base plus the AL8 seam** (the gobble tests cannot compile at `00f47197`: `Config.NewTimer` is new; saved:
  `0257p1/red-gobble.txt`, `red-seed.txt`): `TestGobbleDefaultWaitsForever` "default
  permission_timeout_seconds = 120, want 0"; `TestGobbleTimeoutReadAsZeroWithOneWarning` file, environment, file_and_environment
  and absent "the loaded value = 120/300, want 0" (zero_in_file passes: a guard); `TestGobblePromptWaitsWithoutTimeout/default_config`
  "2 timers armed for gobble's asks, want none" with both asks cancelled at 2m0s; `TestSeedHasNoGobbleTimeout` four files
  "providers.gobble.permission_timeout_seconds = 120". The L8 control passes at the base, as it should. `TestConfigNewTimerArmsTheAsksTimer`
  could not be red first: its seam is its enabler (above).
* **Plants** (go-shared `plant.py` at `e4deec5`, through `run-heavy`; failure lines are tagged with their rows): `default-120` (T1) caught;
  `value-honoured` (AR5) caught; `warning-twice` (AR5) caught, "2 warnings about the key, want 1"; `key-back-in-seed` (AR5) caught;
  `timer-armed-in-gobble-config` (L8) caught, "after 24 h: notice ... question timed out after 2m0s"; `seam-bypassed` (AL8) caught,
  "0 timers armed, want 1". 6 run, 6 caught (five in the first run; the sixth, after its test's own failure line was tagged, in a second).
* **Variations from the rows as written.** L8 uses the seam's fake clock, as amended. AR5's "a warning per session" is planted as a second
  warning at provider build, since the warning is written once when the provider is built, not per session.
* **Fast checks.** `go vet` and `gofmt -l` clean; `go test -count=1` over `gobble`, `acpagent`, `cli/service`, `registered`, `config`, `grok`,
  `opencode`, `kilo` and `codex` pass; `make check-records` (`python3 scripts/check_records.py --check-all`) exit 0; markdownlint 0.24.0
  over the two 0257 records, and over README, CHANGELOG and config.md: 0 issues. Not run, by instruction: E1 to E4 (the three full
  gates and Flutter). Nothing is staged.

### P1 (2026-12-08), pass 2 (code review: pass with notes, no Critical or Important)

* **Records first.** MADR Amendment B gained RI8 and RI9 (the owner's rulings, "Only agents that opt in (Recommended)" and "Live only,
  never stored (Recommended)") and A7, and restated RI1, RI2 and RI6 (W8 stands unamended); this PLAN's P2 and P3 amended tables carry their
  tests. They are P2 and P3 rows: P1's code is unaffected.
* **Review notes, all five taken.** (1) The L8 control now waits for both the permission's and the form's timed-out resolution
  (`question_resolved` with `TimedOut`). (2) `TestConfigNewTimerArmsTheAsksTimer` asserts each wait stops its timer exactly once.
  (3) `askBoth`'s doc comment named `waitStart`. (4) The red-at-base bullet above now says "base plus the AL8 seam". (5) `config.md`
  said a notification stays actionable "until the turn ends"; a turn cannot end while an ask holds the agent, and Magic cancels an ask only
  on Stop (`internal/provider/acpagent/session.go:1256-1289`) or when the agent ends its request's context (the `ctx.Done` case,
  `:2775`), so it now says "until the prompt is answered or cancelled (Stop, or gobble withdrawing the request)".
* **Plants, pass 2** (`run-heavy`, `plant.py` at `e4deec5`): `seam-bypassed` (AL8) caught again with the stop assertion in
  place, "0 timers armed, want 1"; `timer-never-stopped` (AL8, `defer t.Stop()` replaced in both ask waits) caught, "the permission wait
  stopped its timer 0 times, want 1"; `control-form-not-timed-out` (L8, the form wait's timer set to 48 h) caught, "timed out resolutions
  map[permission_resolved:true] ... want the permission's and the form's". 3 run, 3 caught. The six pass-1 plants stand: their edits and their
  tests' failure lines are unchanged.
* **Checks.** Touched tests pass under `-race`; `go vet` clean; `make pre-add-check` over the eight Go files: gofmt, golangci-lint and
  govulncheck clean. Records and markdownlint results are in the hand-back. E1 to E4 not run; nothing staged.

#### P1 review and gates, 2026-12-08

* **Review.** The coordinator's code review of P0 and P1 passed with four Minor notes, all taken in pass 2. A changes-only check of
  Amendment B found two missing rows, ruled by the owner as RI8 and RI9, plus A7 and the RI2 wording, all recorded before P2.
* **Full gates (exit codes, on the pass-2 tree).** `make pre-add-check` 0 on the macOS host through `run-heavy` (1121 files clean);
  `make preflight` 0 through `run-heavy` ("preflight passed"); `go test -race -count=1 ./...` 0 on the Linux host through
  `run-on-host --need linux --race`; `make ci-windows` 0 on the Windows host through `run-on-host --need windows`. The build ran on a
  mainstream model at medium effort, the reviews on the review agent and a strongest-tier record reviewer, the gates on a lightweight
  model; the coordinator read each gate's exit status and tail before committing.

### P1 (2026-12-08), pass 3: deviation, CI red on master at `5a707cd7`

**Found.** CI failed in `TestGobblePromptWaitsWithoutTimeout`, and the same two tests passed on the builder's host in passes 1 and 2.
Linux, "Test (race, all packages)": `control_120s_times_out`, `prompt_wait_test.go:150`, "timed out resolutions map[permission_resolved:true] within 5s, want
the permission's and the form's". macOS, "Test (race, darwin, cgo-free)": `default_config`, `prompt_wait_test.go:99`, "acptest: no question_request event
within 5s". Both are the test's, not the product's. Pre-existing: no; they are P1's own tests, passing here under load-free runs.

**Diagnosis.** Two races in the test, one per failure. (1) `askBoth` waited with `acptest.Next(permission)` and then `acptest.Next(question)`
(`prompt_wait_test.go:98-99` before the fix). The two requests are handled on separate goroutines, so their events reach the stream in either
order, and `Next` discards every event it is not looking for: with the form's request first, the second wait never sees it. (2) A wait emits its
request and then arms its timer (`internal/provider/acpagent/session.go:2752-2757`, `extensions.go:150-157`), so a test that moves the fake clock
when it sees the request can move it before the form's timer exists; the timer is then armed at now+120 s and never fires. The 5 s of
`acptest.Next` and of the control's own deadline turned each into a failure after five wall-clock seconds.

**Owner's ruling**, quoted exactly: **"Make the test deterministic (Recommended)"**. Resolution, in `internal/provider/gobble/prompt_wait_test.go` only:
`collect` reads the event stream once and keeps every event until each wanted type has been seen, so arrival order does not matter; the
fake clock counts a timer's deadline from the start of the test, so a timer armed after the clock has passed it fires at once, whichever of
"arm" and "advance" comes first; the default case answers both asks after moving the clock, and checks the settled state after the answers
reached the agent (no timer armed, no notice, no cancelled or timed-out resolution), with no sleep; every wait is bounded by the test binary's own
deadline (`t.Deadline()`, ten seconds short of it, ten minutes with none), not a fixed five seconds. `acptest.AnswerTo`'s own 5 s budget still
bounds the agent receiving an answer that was already sent (`internal/provider/acpagent/acptest`, not in this pass's scope).

**Proof.** `GOMAXPROCS=2 go test -race -count=50 -run TestGobblePromptWaitsWithoutTimeout ./internal/provider/gobble/`: on the Linux host through
`run-on-host --need linux --race`, `ok`, status 0; on the Mac through `run-heavy`, `ok`, status 0. Plants re-run (5 run, 5 caught): L8
`timer-armed-in-gobble-config` (caught in `default_config`, "answering the form after 24 h: unknown or expired question"), T1 `default-120`,
AL8 `seam-bypassed`, AL8 `timer-never-stopped`, and L8 `control-form-not-timed-out` (caught by the control's wait for the form's timed-out
resolution). `gofmt`, `go vet` and `make pre-add-check` over the file: clean. The earlier failing form was not reproduced here before the fix; the
diagnosis rests on the two code paths above and on CI's two failure lines. Not run, by instruction: E1 to E4. Nothing is staged.

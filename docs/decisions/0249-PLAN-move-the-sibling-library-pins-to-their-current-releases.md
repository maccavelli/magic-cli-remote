---
status: in-progress
date: 2026-11-29
associated-madr: "0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Implement moving the sibling library pins to their current releases

Associated MADR: [0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md](0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md)

## Goal

`go.mod` requires the newest tag of every `github.com/maccavelli/*` module, `ci.yml`'s two
go-selfupdate-lib workflow refs match it, and every row of the MADR's state table is tested or recorded
out of scope.

## Scope

**In.** `go.mod`, `go.sum`, `.github/workflows/ci.yml` (lines 777 and 798 only),
`internal/provider/gobble/gobble_test.go` (one expected string), `internal/provider/gobble/errorlimit_test.go`
(one new test), `CHANGELOG.md` (`[Unreleased]`), `docs/README.md` (the generated records index), and
these two records.

**Out.** Production Go source (MADR D3). Third-party requirements beyond `go mod tidy`. Adopting acpext's new
fields (MADR R8). `.golangci.yml` and lint configuration (`0131-PLAN-replace-golint-with-golangci-lint.md`
owns them). The release (a separate brief).

## Implementation Steps

1. **Re-ground.** At HEAD, confirm the MADR's cited lines: `errorlimit.go:46`, `:55`; `gobble_test.go:227`,
   `:242`, `:247`; `ci.yml:777`, `:798`; `spec_test.go:138`; `sdk_boundary_test.go:24-26`. Re-read each
   module's newest tag (`go list -m -versions`).
2. **Red (R4).** Add `TestErrorLimitReadsSnakeCaseRateLimited` to `errorlimit_test.go`. On a scratch clone at
   the base, with only that test added, it fails on its assertion (`ok false`).
3. **Bump (R1).** `go get` the four modules at their tags, then `go mod tidy`. Move `ci.yml:777` and `:798`
   to `1dffdc9dee24a7534513dc51c9039408be37c09b # go-selfupdate-lib v1.26.3`.
4. **The broken test (R6).** `TestRetryNoticesAndNoCompactionNotification` expects
   `"gobble is retrying (attempt 2 of 5) in 4s: rate_limited."`.
5. **Plant (R4).** On a scratch clone of the result, change one production line,
   `errorlimit.go:46`'s `acpext.KindRateLimited` to the literal `"rate-limited"`. Only R4's test may fail.
6. **Docs.** `CHANGELOG.md` `[Unreleased]`; regenerate the records index with
   `python3 scripts/check_records.py --write-index`; search `README.md`, `docs/` and `apps/mobile/docs/`
   for the old versions and the changed vocabulary.
7. **Gates.** As below. Stage nothing; the coordinator stages, the owner commits.

## Verification

| Gate | Where |
| --- | --- |
| `make pre-add-check FILES="<changed .go files>"` | this Mac |
| `go build ./...`, `go vet ./...`, `make vet-tags` | this Mac |
| `go test -count=1 ./...` | `run-heavy` |
| `go test -race ./...` | the Linux machine, `run-on-host --need linux --race` |
| `make check-records`, `make markdownlint-docs` | this Mac |
| `python3 ~/.global-git-hooks/github-disclosure.py redact` (dry run) | this Mac |

Exit criterion: no blocker, every decided row tested, the plant caught.

## Rollout and Rollback

Ships with the next release tag. Rollback is a revert of the commit; it would restore the lost rate-limit
reading's defect (MADR consequence 1).

## Execution record

### Pass 1, 2026-11-27, from 5ace3995 (master; the tree already carried an uncommitted change to `0131-PLAN-replace-golint-with-golangci-lint.md`, not this plan's, left untouched)

1. **Re-ground.** The MADR's cited lines hold at 5ace3995. Newest tags: `go list -m -versions` and
   `git ls-remote --tags` agree (MADR, "The pins").
2. **Red (R4).** Scratch clone at 5ace3995 with only the new test: exit 1,
   `errorlimit_test.go:98: limit = {Scope: WindowMinutes:0 Provider: Code: ProviderMessage:} ok false, want {Scope: WindowMinutes:0 Provider:openai Code:rate_limit_exceeded ProviderMessage:Rate limit reached for requests} ok true`.
3. **Bump (R1).** `go get` and `go mod tidy`: exit 0; `go.mod` changes the four lines only, `go.sum` their
   lines only. Before the workflow move, `TestWorkflowPinsMatchGoMod` failed:
   `spec_test.go:186: build-selfupdate-release.yml@e62d77cd… is commented "# go-selfupdate-lib v1.26.2"; want "# go-selfupdate-lib v1.26.3"`
   (and the same for the publish workflow). `ci.yml:777`, `:798` moved.
4. **The broken test (R6).** Before the edit, at the bumped pins: `gobble_test.go:247: notices = ["gobble is retrying (attempt 2 of 5) in 4s: rate_limited." …], want [… "rate-limited." …]`. After: the package passes.
5. **Plant (R4).** Scratch clone of the result, `errorlimit.go:46` `acpext.KindRateLimited` → `"rate-limited"`:
   `go test ./internal/provider/gobble/` exit 1, only `--- FAIL: TestErrorLimitReadsSnakeCaseRateLimited`
   with the line quoted in step 2. Caught. (This repository has no `tools/plant.py`; the plant was one
   exact-string replacement by a scratch script on the scratch clone.)
6. **Docs.** `CHANGELOG.md` `[Unreleased]`: one `Changed` entry (the pins) and one `Fixed` entry (the reading).
   `docs/README.md`: two index rows from `--write-index`. Searched `README.md`, `docs/README.md`,
   `docs/architecture.md`, `docs/guides/`, `apps/mobile/README.md`, `apps/mobile/docs/` for the old versions,
   `rate-limited`, `empty_reply` and gobble's version statements. Found `docs/guides/config.md:117`, `:241`
   ("gobble 0.4.0 is the supported minimum"), held open with MADR R7.
7. **Gates.**

| Gate | Host | Exit |
| --- | --- | --- |
| `make pre-add-check FILES="internal/provider/gobble/errorlimit_test.go internal/provider/gobble/gobble_test.go"` | this Mac | 0 ("2 file(s) clean (gofmt, golangci-lint, govulncheck)") |
| `go build ./...`, `go vet ./...`, `make vet-tags` | this Mac | 0, 0, 0 |
| `run-heavy -- go test -count=1 ./...` | this Mac | 0 |
| `run-on-host --need linux --race -- go test -race -count=1 ./...` | the Linux machine | 0 (no data race) |
| `make check-records`, `make markdownlint-docs` | this Mac | 0, 0 ("0 issues") |
| `github-disclosure.py redact` (dry run) | this Mac | 0 ("would edit 0 file(s)") |

**Not run: `make preflight`.** It runs `./bin/mcremote version` (`Makefile:477`), and this brief forbids
running a built mcremote binary. Held for the coordinator.

**Open: MADR R7.** Status stays `in-progress` until it is ruled.

**Deviation 1, 2026-11-27.** The owner ruled R7: "Raise it to current gobble (Recommended)", to v0.12.0
(MADR R7). The coordinator also ruled that preflight's `./bin/mcremote version` may run on ~~all three hosts~~ *(2026-11-29, corrected under Deviation 5: preflight runs on this Mac and the Linux machine; the Windows laptop runs `make ci-windows` and the race suite)*. Its
other hard rules stand: never restart or signal the daemon, and never touch its config. This adds to scope
`internal/provider/gobble/gobble.go:24`, its test, `docs/guides/config.md:117`, `:241` and a `CHANGELOG.md`
entry. **Held before any edit:** `KnownGoodVersion` names the release fixture (`fixture_test.go:25`, `:319`),
which exists only for 0.4.0. Moving the constant fails those tests until a live 0.12.0 capture exists
(MADR, "R7's test"). That capture needs a key and a gobble 0.12.0 that is not tagged yet. Nothing in R7's scope
has been changed. Preflight and the re-run gates wait for the final tree.

**Deviation 2, 2026-11-27.** The owner ruled: "Record it live after v0.12.0 (Recommended)" (see MADR, "R7's test").
The order, after gobble v0.12.0 is published:

1. `make live-gobble` on this Mac against the released binary, with an environment key used by name only and only allowlisted output reported.
2. Commit the fixture as `testdata/wire/0.12.0/`.
3. Raise `KnownGoodVersion` and the minimum, then update its test, `docs/guides/config.md:117`, `:241` and `CHANGELOG.md`.
4. Run the gates, including `make preflight` on ~~all three hosts~~ *(2026-11-29, corrected under Deviation 5: preflight runs on this Mac and the Linux machine; the Windows laptop runs `make ci-windows` and the race suite)*.

Paused here until that release.

## Amendment A, 2026-11-29: phase A (proposed; waits on MADR AQ1, AQ2 and the owner's approval)

*(2026-11-29, record pass 2: AQ1 and AQ2 are ruled and every row is decided; the phase is ready for the owner's
approval. "Revision, record pass 2" below supersedes the Scope, Steps and Verification that follow this note, which are
kept as written.)*

Executes MADR "Amendment A". Nothing below has been run against the shared tree. The tree at the start of this
amendment carries Pass 1's uncommitted change and the uncommitted P5 close-out in
`0131-PLAN-replace-golint-with-golangci-lint.md`, which is not this plan's and is left untouched.

### Scope

**In.** `go.mod`, `go.sum`; `internal/provider/acpagent/plans.go`, `plans_test.go`, `acpagent.go:1403-1404`,
`advertise_test.go:68-69`, `session.go:2126-2134` (directives and the doc comments beside them only);
`scripts/check_staticcheck_ignored.py:48-49` (the two bounds); `CHANGELOG.md`; these two records; and, only under
AQ1 option 1, `internal/event/event.go`, `event_test.go`, `retention.go:149`, `docs/guides/protocol-v1.md:1549`,
`:2353-2354`, and the phone's `models.dart`, `transcript_reducer.dart`, `chat_screen.dart`, `plan_document_panel.dart` and
`identified_plans_test.dart`; under AQ1 option 3, the same set less the removals plus the phone's markdown panel.
A dated note on `0192-MADR` records that its `file` shape is gone (AD3).

**Out.** R7 (held, Deviation 2). Adopting v1.37.0 and v1.38.0's new API (MADR AR9). The tag and its push (the owner's).

### Steps

1. **Re-ground.** At HEAD, re-read the MADR's cited lines (`plans.go:40-44`, `plans_test.go:103`, `:212`, `:219`, the
   nine directive sites, `check_staticcheck_ignored.py:48-49`, `.golangci.yml:74-76`, `ci.yml:548-551`, `:637`, `:689`,
   `CHANGELOG.md:171-172`) and each module's newest tag. Ask again whether gobble v0.12.0 is tagged.
2. **Red (AR4).** On a scratch clone at the base, add the `TestIdentifiedPlanDeclines` case for a raw `"type":"file"`
   frame. It fails on its assertion: the base emits a `file` event and declines nothing.
3. **Red (AR3, AR5)** per AQ1's ruling, on the same scratch clone: each new or changed assertion fails at the base on its
   assertion, or, for new API, takes its red from its plant (step 8).
4. **Bump (AR1).** `go get github.com/maccavelli/acp-go-sdk2@v1.38.0 github.com/maccavelli/go-llmprovider-sdk@v1.35.0`,
   `go mod tidy`; `go.mod` changes the two lines only.
5. **The forced change (AD2, AD3, AD4).** Remove `plans.go`'s `File` case and the "file" subtest of
   `TestIdentifiedPlanUpdates`; set `TestPlanUpdateContentVariantsArePinned`'s shapes to AD4; apply AQ1's ruling.
6. **Directives (AR7).** Remove the eight pairs; correct the "unstable" doc comments beside them; set `BOUND_NOLINT = 1` and
   `BOUND_IGNORED` to the count `make staticcheck` reports.
7. **Release prep (AR12)** per AQ2's ruling: cut `[v0.27.0]` in `CHANGELOG.md` with its compare links; correct Pass 1's
   `[Unreleased]` entry, which names go-llmprovider-sdk v1.34.0 and says acp-go-sdk2 "stays at v1.36.0", and add the
   `file`-plan entry. Re-check the five Android secret and variable names with `gh secret list` and `gh variable list`
   (names only).
8. **Plants**, each one production change on a scratch clone of the result, caught only by its own row's test:
   AR4, `plans.go`: emit an `identified_plan` event for an unknown `file` shape instead of declining it; AR3 and AR5 per
   AQ1; AR7, restore one removed `//nolint:staticcheck` at `session.go`'s plan case (caught by `make lint`'s
   `nolintlint`, `allow-unused: false`). This repository has no `tools/plant.py`; each plant is one exact-string replacement
   by a scratch script.
9. **Docs.** `CHANGELOG.md`; `docs/guides/protocol-v1.md` per AQ1; `docs/architecture.md` and `README.md` searched for
   plan kinds, `plan_uri`, acp-go-sdk2's version and "unstable" plan wording; `apps/mobile/docs/` per AQ1.
10. **Gates.** Below. Stage nothing.

### Verification

| Gate | Where |
| --- | --- |
| `make pre-add-check FILES="<changed .go files>"` | this Mac |
| `go build ./...`, `go vet ./...`, `make vet-tags` | this Mac |
| `go test -count=1 ./...` | `run-heavy` |
| `make preflight` | this Mac, the Linux machine ~~and the Windows laptop~~, through `run-on-host` *(2026-11-29, corrected under Deviation 5: preflight runs on this Mac and the Linux machine; the Windows laptop runs `make ci-windows` and the race suite)* |
| `go test -race -count=1 ./...` | the Linux machine, `run-on-host --need linux --race` |
| `make lint`, `make staticcheck`, `make test-scripts` | this Mac |
| `make check-records`, `make markdownlint-docs` | a scratch copy of the final tree |
| `flutter analyze`, `flutter test` (AQ1 options 1 and 3 only) | through `run-heavy` |
| `github-disclosure.py redact` (dry run) after `git add -N` of new files, on a scratch clone | this Mac |

Exit criterion: no blocker, every decided row of Amendment A tested, every plant caught.

### Revision, record pass 2, 2026-11-29 (ready for approval)

*(2026-11-29, approval: the owner's ruling, relayed by the coordinator, quoted exactly: "Approve; do phase A
(Recommended)"; its option text: "Build with tests and plants incl. the Flutter gates; review, my gate, staged for your
commit. Phase B after gobble v0.12.0." Phase A is in progress; phase B waits for gobble v0.12.0.)*

The owner's rulings, quoted with their option text in the MADR: AQ1 option 1 (rows AR3, AR5), AQ2 "After gobble
v0.12.0 + live capture (Recommended)" (AR13) and the rehearsal (AR15). The review's findings are rows AR3b, AR5a, AR5b
and AR14.

**Phase A (now): the pin bump.** In scope:

* `go.mod`, `go.sum`.
* `internal/provider/acpagent/plans.go`, `plans_test.go`, `conformance_test.go:137-170`, `acpagent.go:1383-1387`,
  `:1402-1404`, `advertise_test.go:68-69`, `session.go:2126-2134` (directives and the doc comments beside them only).
* `internal/event/event.go:40`, `:331-333`, `:798-807`, `event_test.go:188-206`, `retention.go:149`; one new test in
  `internal/session` (AR5b).
* `scripts/check_staticcheck_ignored.py:45-49` (the comment and the two bounds).
* `docs/guides/protocol-v1.md:1549`, `:2329-2330`, `:2353-2354`.
* The phone: `apps/mobile/lib/data/chat/chat_models.dart:586-604`, `lib/data/protocol/models.dart:2775`, `:2881`,
  `:3125`, `lib/data/chat/transcript_reducer.dart:1171`, `:1185`, `lib/features/chat/chat_screen.dart:222`,
  `lib/features/widgets/plan_document_panel.dart:31` and the helpers only its file view uses,
  `test/identified_plans_test.dart`.
* `CHANGELOG.md` `[Unreleased]` only; these two records; a dated note on `0192-MADR` that its `file` shape is gone.

Out of phase A: release prep (AD6), R7 and the tag (AD8); new SDK API (AR9).

Steps:

1. **Re-ground** the cited lines at HEAD and each module's newest tag, as step 1 above, plus the lines this revision adds.
2. **Red at the base**, on a scratch clone, each failing on its assertion: AR4 (a raw `"type":"file"` frame, expected
   declined; the base emits a `file` event), AR3b (relative and foreign-OS `path`, expected refused; the base emits a
   markdown event), AR14 (a `tool_call` with `session` content in `TestSubagentUpdatesStopAtTheSDK`, expected refused
   count 4; the base refuses 3). AR3, AR5a and AR5b pass at the base by design; their red is their plant (step 8).
3. **Bump (AR1)**, as step 4 above.
4. **The forced change (AD2a, AD3, AD4)**, as step 5 above.
5. **Remove `file` end to end (AD7, AD7a)** across the Go, protocol-doc and phone files above; add AR3's subtest, AR5a's
   Dart test and AR5b's Go test.
6. **Directives (AR7)**: remove the eight pairs; correct the unstable wording at `acpagent.go:1383-1387`, `:1402` and
   `protocol-v1.md:2329-2330`; set `BOUND_NOLINT = 1` and `BOUND_IGNORED` to the largest count `make staticcheck` reports
   across linux, darwin and windows; rewrite the bounds' comment to name the one pair, both counts and this amendment.
7. **Docs and changelog**: `[Unreleased]` corrects Pass 1's entry (go-llmprovider-sdk v1.35.0, acp-go-sdk2 v1.38.0) and
   adds the `file`-plan removal under `Changed`; search `README.md`, `docs/architecture.md`, `docs/guides/` and
   `apps/mobile/docs/` for plan kinds, `plan_uri`, acp-go-sdk2's version and unstable plan wording.
8. **Plants**, one production change each on a scratch clone of the result, each caught only by its own row's test:
   AR4, emit an event for the unknown `file` shape instead of declining it; AR3, in the markdown case leave
   `plan_content` empty when `path` is set; AR5a, draw `PlanDocumentPanel` for any kind but `items`; AR5b, refuse an
   unknown `plan_kind` in `LoadHistory`; AR7, restore one `//nolint:staticcheck` (caught by `make lint`), then, separately,
   one `//lint:ignore SA1019` (caught by `make staticcheck`). AR3b and AR14 are the SDK's behaviour, not mcremote's
   code, so their red is step 2's at the base and no plant applies.
9. **Gates**: Verification above, with the Flutter row in force (AQ1 option 1). Stage nothing.

**Phase B (after gobble v0.12.0 ships): R7, then release prep.** In order:

1. Deviation 2's steps 1 to 3: the live capture, `testdata/wire/0.12.0/`, the minimum raised. The capture's `meta.json`
   note records the acp-go-sdk2 version in the released gobble's `go.mod` (v1.36.0 at gobble-cli `4749f8f`, `go.mod:15`).
2. Step 7 above (release prep, AD6): cut `[v0.27.0]` with its compare links, and re-check the five Android names.
3. The gates, including `make preflight` on ~~all three hosts~~ *(2026-11-29, corrected under Deviation 5: preflight runs on this Mac and the Linux machine; the Windows laptop runs `make ci-windows` and the race suite)*. The coordinator stages and the owner commits and pushes.
4. **Rehearsal (AR15, AD9):** the coordinator runs `gh workflow run` for `ci.yml` on the pushed commit and reports the
   conclusions of the signed `android-apk` job and the `build` job. Both pass before the owner tags `v0.27.0`.

### Execution record, Amendment A

**Investigation, 2026-11-29, read-only on the shared tree.** The scratch clone (this tree's uncommitted state applied to
5ace3995) with the two pins moved: `go build ./...` exit 1 at `plans.go:40:9: c.File undefined`; with the `File` case
and the two test references removed there, `go vet ./...` exit 0, and the tests of the seven packages that import
acp-go-sdk2, plus `internal/event`, exit 1 only on `TestPlanUpdateContentVariantsArePinned` (MADR, Amendment A).

**Breach, 2026-11-29.** One read-only `for` loop over five `git ls-remote --tags` calls ran in this investigation, against
the brief's "no shell loops". It wrote nothing. Later re-reads use one command per call.

#### Phase A, pass 1, 2026-11-29, from 5ace3995 with Pass 1's uncommitted change

1. **Re-ground.** HEAD 5ace3995; the cited lines hold. Newest tags unchanged (acp-go-sdk2 v1.38.0, go-llmprovider-sdk
   v1.35.0); gobble v0.12.0 is not tagged. *(2026-11-29, later the same day: gobble v0.12.0 is tagged and published,
   peeled commit `c447458`, its release CI green and 7 assets, and `acpext/v0.6.0` exists, so phase B's precondition is
   met. Its `go.mod` requires acp-go-sdk2 v1.36.0 (`:15`), go-llmprovider-sdk v1.35.0 and acpext v0.6.0. See MADR
   Amendment B.)*
2. **Red at the base** (scratch clone, the new tests only, `go test ./internal/provider/acpagent/`, exit 1), each on its
   assertion:
   * AR4: `plans_test.go:190: emitted 1 identified and 0 stable plan(s); want identified false`.
   * AR3b: `plans_test.go:259: identified plans shown = ["relative:markdown:# Plan" "foreign:markdown:# Plan" "here:markdown:# Plan"], want ["here:markdown:# Plan"] …`
     and `plans_test.go:262: the SDK refused 0 message(s), want the 2 plans whose path is not absolute here`.
   * AR14: `conformance_test.go:163: a tool call with session content reached Magic as tool_call` and
     `conformance_test.go:174: the SDK refused 3 message(s), want the 3 subagent updates and the tool call with session content`.
   * AR3 passed at the base, as the MADR records (v1.36.0 ignores `path`). AR6's red is the investigation's
     `plans_test.go:212` lines above.
3. **Bump.** `go get` and `go mod tidy` exit 0; `go.mod` moved the two lines only.
4. **Change.** `plans.go` (the `File` case gone, comment), `session.go`, `acpagent.go`, `advertise_test.go` (eight
   directive pairs gone, unstable wording corrected), `event.go`, `retention.go`, `event_test.go` (the `file` kind and
   `PlanURI` gone), `historylog_test.go` (AR5b), `check_staticcheck_ignored.py` (`BOUND_NOLINT = 1`, `BOUND_IGNORED = 1`,
   comment); the phone's `models.dart`, `chat_models.dart`, `transcript_reducer.dart`, `chat_screen.dart`,
   `plan_document_panel.dart` and `identified_plans_test.dart` (AR5a); `protocol-v1.md`; `CHANGELOG.md`; a dated note on
   `0192-MADR-show-an-agents-identified-plans-on-the-phone.md`.
5. **Green.** `go test -count=1 ./internal/provider/acpagent/ ./internal/event/` 0; the new and changed tests by name all
   PASS; `TestAV026FilePlanInHistoryStillLoads` PASS; `flutter test test/identified_plans_test.dart` "All tests passed!".
6. **Plants** (a scratch script, one exact-string replacement in one production file of a scratch clone of the result,
   restored after; each caught only by its own row's test):

| Row | Plant | Run | Caught by |
| --- | --- | --- | --- |
| AR4 | `plans.go`: emit an event for the unknown `file` shape | `go test ./internal/provider/acpagent/`, exit 1 | only `TestIdentifiedPlanDeclines/file_plan`: `plans_test.go:176: emitted 1 identified and 0 stable plan(s); want identified false` |
| AR3 | `plans.go`: leave `plan_content` empty when `path` is set | same, exit 1 | only `TestIdentifiedPlanUpdates/markdown_with_path`: `plans_test.go:107: markdown plan with a path = id "p4" kind "markdown" content ""` |
| AR5b | `store.go`: refuse an unknown `plan_kind` in `LoadHistory` | `go test ./internal/session/`, exit 1 | only `TestAV026FilePlanInHistoryStillLoads`: `historylog_test.go:164: loaded 0 of 3 events: []` |
| AR5a | `chat_screen.dart`: draw `PlanDocumentPanel` for any non-empty kind | `run-heavy -- flutter test` (whole suite), exit 1 | only "panel a plan kind the phone does not know draws no panel" (`+1543 ~3 -1`): `Expected: no matching candidates`, `Actual: … "Plan: gamma"` |
| AR7 | `session.go`: restore one `//nolint:staticcheck` | `make lint`, exit 2 | `session.go:2126:28: directive … is unused for linter "staticcheck" (nolintlint)` |
| AR7 | `session.go`: restore one `//lint:ignore SA1019` | `make staticcheck`, exit 2 | each GOOS: `session.go:2126:2: this linter directive didn't match anything` and `unpaired suppression (0131-PLAN, Q5 A)` |

**Step 7, gates.**

| Gate | Host | Exit |
| --- | --- | --- |
| `make pre-add-check FILES="<12 changed .go files>"` | this Mac | 0 ("12 file(s) clean (gofmt, golangci-lint, govulncheck)") |
| `go build ./...`, `go vet ./...`, `make vet-tags` | this Mac | 0, 0, 0 |
| `make lint` | this Mac | 0 ("0 issues", 4 passes) |
| `make staticcheck` | this Mac, GOOS linux, darwin, windows | 0; each "1 ignored finding(s) … 1 //nolint:staticcheck directive(s), each paired" |
| `make test-scripts` | this Mac | 0 (55 tests) |
| `run-heavy -- go test -count=1 ./...` | this Mac | 0 |
| `run-on-host --need linux --race -- go test -race -count=1 ./...` | the Linux machine | 0 |
| `run-on-host --need darwin -- make preflight` | this Mac | 0 (`dart format` 0 changed, `flutter analyze` no issues, `flutter test` +1544 ~3) |
| `run-on-host --need linux -- make preflight` | WSL on the Windows laptop | 75, nothing ran: "the copy into Ubuntu-24.04 … failed" |
| `run-on-host --need linux --race -- make preflight` | the Linux machine | 2 at `staticcheck`: `Exec format error: './bin/tools/staticcheck-v0.8.2-go1.27.4'`; every step before it passed |
| `run-on-host --need windows -- make preflight`, twice | the Windows laptop | 75 both, nothing ran: the copy failed ("The server may need to be upgraded"; then `LinkOutsideDestinationError` on `apps/mobile/linux/flutter/ephemeral/.plugin_symlinks/…`) |

**Deviation 3, 2026-11-29 (test placement, AR3b).** The MADR names "new case in `TestIdentifiedPlanDeclines`". That test
delivers frames to Magic's handler with `json.Unmarshal`, under the SDK, so it cannot see the SDK's refusal. AR3b is
`TestMarkdownPlanPathMustBeAbsoluteHere`, beside it in `plans_test.go`, over a real connection, with the same assertions
(no event, refused count). Its control plan is compared by ID and kind only; the content is AR3's, so AR3's plant fails
AR3's test alone.

**Breach, 2026-11-29.** The darwin and the first linux `make preflight` ran without `run-on-host --race`, though preflight
runs `go test -race`. Both went through `run-on-host`; the darwin one ran here under the queue.

**Stop, 2026-11-29: the Windows preflight failed twice, and the Linux preflight cannot pass from this tree.** Both
copies carry gitignored artefacts already in the tree: a darwin `bin/tools/staticcheck-v0.8.2-go1.27.4` (2026-11-18),
which the Makefile keys on version and Go only (`Makefile:642-644`), and Flutter's
`apps/mobile/linux/flutter/ephemeral/.plugin_symlinks` (2026-10-30), absolute symlinks the Windows extraction refuses.
0131's P5 preflights passed on 2026-11-19. Held for the owner; phase A stays in progress.

**Deviation 4, 2026-11-29 (MADR Amendment B).** The owner's ruling, relayed by the coordinator, quoted exactly: "A 0249
amendment, landing with phase A (Recommended)"; its option text: "Key the cached tool by OS and architecture; one row,
test and plant; ships with the pin bump." It adds to phase A's scope `Makefile` (the staticcheck cache key, its comment,
a phony `print-staticcheck-bin` target) and `internal/toolcache_test.go` (MADR AR16). The Windows preflight waits for
the dotfiles `run-on-host` fix (its record 0037, in review) and is not run in pass 2.

*(2026-11-29, resolution of pass 2's stop: the owner's ruling, relayed by the coordinator, quoted exactly: "I install
v2.15.0 there over ssh (Recommended)". The coordinator installed golangci-lint v2.15.0 on the Linux machine (`go install
…/v2/cmd/golangci-lint@v2.15.0`, built with go1.27.4) and kept the old binary beside it as `golangci-lint.v2.14.0.bak`.
The rerun, `run-on-host --need linux --race -- make preflight` from the tree, ran on the Linux machine and exited 255:
"ssh exited 255 after the command started: the connection dropped, or the command itself exited 255". It dropped during
`go test -race`, after 30 packages had passed and with no FAIL, data race or panic in the output. Every step before it
passed, including `staticcheck`, built for linux, and `golangci-lint` ("lint: clean on 4 pass(es)"). Not retried, as
the coordinator directed. Held for the owner.)*

*(2026-11-29, the one rerun the coordinator authorised after the 255, with the Linux machine idle (load 0.08, 5 GB free,
no OOM or kill events): `run-on-host --need linux --race -- make preflight` from the tree ran on the Linux machine and
exited 2, with no drop. Every Go step passed: `staticcheck`, `golangci-lint` ("lint: clean on 4 pass(es)"), `go test -race`
(52 packages ok, no FAIL or data race), and the release build. Then `flutter analyze` failed:
`Target of URI doesn't exist: 'package:flutter/material.dart'` and the like throughout `lib/`. The copy carried the
gitignored `apps/mobile/.dart_tool/package_config.json` (2026-10-30), whose 138 `rootUri` entries name this Mac's pub cache.
That is the same class as the staticcheck cache, a host-specific ignored artefact copied with the tree, and it is
outside this repository's tracked files. Not retried. Held for the owner.)*

*(2026-11-29, resolution of the `.dart_tool` failure: dotfiles record 0037 is live, so `run-on-host` copies only tracked
and untracked-unignored files (`selection=git`, 5,080 files from this tree). No `bin/tools/staticcheck-*`, `.dart_tool` or
`.plugin_symlinks` travels. One rerun on each host, from the tree:*

* *The Linux machine, `run-on-host --need linux --race -- make preflight` (rsync), exit 2. Every Go step passed again:
  staticcheck, lint ("clean on 4 pass(es)"), `go test -race` (52 packages ok), the release build, the Flutter pin and pub
  advisories. Then `dart format --set-exit-if-changed` failed with "Formatted 232 files (49 changed)", preceded by
  "Package resolution error when reading analysis_options.yaml … package:flutter_lints/flutter.yaml". On a clean copy
  `Makefile:483` runs `dart format` before anything has run `pub get`: `flutter analyze` and `flutter test`, which resolve
  packages, come after it. CI runs `flutter pub get` before `dart format` (`ci.yml:398`, `:418`). With no package
  resolution the formatter cannot read the project's settings or language version, and it reformats.*
* *The Windows laptop, `run-on-host --need windows --race -- make preflight` (scp+tar), exit 2 at `lint`:
  `golangci-lint.EXE is v2.14.0, the repository pins v2.15.0`. Every step before it passed, `staticcheck` among them,
  built there as `bin/tools/staticcheck-v0.8.2-go1.27.4-windows-amd64.exe` (AR16's `.exe` on Windows).*

*Neither failure is in this phase's code. Both are held for the owner, and phase A is not complete.)*

*(2026-11-29, resolution of the Windows lint stop, a host fix and not a repository change: the owner's ruling, quoted
exactly: "I install v2.15.0 on the laptop over ssh (Recommended)". The coordinator installed golangci-lint v2.15.0 on the
Windows laptop ("golangci-lint has version 2.15.0 built with go1.27.4") and kept the old binary beside it as
`golangci-lint.v2.14.0.bak.exe`.)*

**Deviation 5, 2026-11-29 (MADR Amendment C; phase A pass 3, authorised by the owner's ruling).** The owner's ruling,
quoted exactly: "A 0249 row: preflight fetches packages first (Recommended)"; its option text: "Preflight runs `flutter
pub get` before `dart format`, as CI does; test and plant; lands with phase A." It adds to phase A's scope the preflight
recipe in `Makefile`, `internal/preflightorder_test.go` (MADR AR17) and `AGENTS.md:33`.

#### Phase A, pass 3, 2026-11-29

1. **Red (AR17).** `TestPreflightFetchesPackagesBeforeFormatting`, which ~~reads `make -n preflight`~~ *(2026-11-29, pass 4: `make -n preflight MAKE=true`. Plain `make -n` still runs the recipe lines that name `$(MAKE)`, and so it built `bin/mcremote` and `bin/mcrelay`; PLAN Deviation 6)*, against the old
   recipe: `go test ./internal/` exit 1,
   `preflightorder_test.go:34: make -n preflight: flutter pub get at line -1, dart format at line 62; want pub get first, as CI does`.
2. **Change.** `Makefile:483-485`: a `flutter pub get` step in `apps/mobile` before `dart format`, with a comment citing
   CI's order. Green: the test PASS; `make -n preflight` prints `cd apps/mobile && flutter pub get` on the line before
   `cd apps/mobile && dart format`.
3. **Plant (AR17)**, on a scratch clone, never in the tree: the `flutter pub get` line removed, which is the old order.
   `go test ./internal/` exit 1, and only `--- FAIL: TestPreflightFetchesPackagesBeforeFormatting`, with
   `preflightorder_test.go:34: make -n preflight: flutter pub get at line -1, dart format at line 67; want pub get first, as CI does`.
   Caught.
4. **Docs.** `AGENTS.md:33` now names the order. `README.md:1581-1582` ("mirrors the go + flutter CI jobs") stays true.
   No changelog entry: preflight is a developer gate, which no user, operator or app sees (0248-MADR D3).
5. **Gates.** `make pre-add-check FILES="internal/preflightorder_test.go internal/toolcache_test.go"` 0;
   `make markdownlint-docs` 0. Then one rerun on each host, from the tree, with `selection=git` (5,081 files):

| Gate | Host | Exit |
| --- | --- | --- |
| `run-on-host --need linux --race -- make preflight` (rsync) | the Linux machine | 0: "lint: clean on 4 pass(es)", `go test -race` ok, "Got dependencies!", "Formatted 232 files (0 changed)", `flutter analyze` "No issues found!", `flutter test` "+1547: All tests passed!", "✅ preflight passed" |
| `run-on-host --need windows --race -- make preflight` (scp+tar) | the Windows laptop | 2 at "install/restart tests": `FAIL D1 install-binary.sh exited non-zero`, with `…/bin-darwin/bash: error while loading shared libraries: ?: cannot open shared object file`. Every step before it passed: lint clean, `go test -race` 50 packages ok, no FAIL |

**Stop, 2026-11-29: `make preflight` does not run on Windows past `scripts/install-binary_test.sh`.** The test's POSIX
fake service manager cannot start `bash` under MINGW. This is not new to this phase: this repository's Windows gate is
`make ci-windows` plus the race suite through `run-on-host --race` (`0131-PLAN-replace-golint-with-golangci-lint.md`
P3 to P5), and `docs/guides/ops-windows-install.md:448` lists flutter `preflight` as omitted locally on Windows. Not
retried. Held for the owner; phase A is not complete.

**Correction under Deviation 5, 2026-11-29 (the Windows gate).** The owner's ruling, relayed by the coordinator, quoted
exactly: "Use the repo's Windows gate (Recommended)"; its option text: "Run `make ci-windows` on the laptop once; a dated
PLAN correction says preflight runs on Mac and Linux, Windows uses ci-windows plus race." This PLAN's "preflight on all
three hosts" (Deviation 1, Deviation 2 step 4, phase A's Verification table, phase B step 3; each struck and annotated in
place) was wrong. It came from the coordinator's brief, not from this repository. The established gate is the one
`0131-PLAN-replace-golint-with-golangci-lint.md` used in P3 to P5 and `docs/guides/ops-windows-install.md:448` records:
`make preflight` on this Mac and the Linux machine, and on the Windows laptop `make ci-windows` plus the race suite. The
Windows race run is the `go test -race` inside pass 3's Windows preflight: 50 packages ok, no FAIL.

| Gate | Host | Exit |
| --- | --- | --- |
| `run-on-host --need windows -- make ci-windows` (scp+tar, `selection=git`, 5,081 files) | the Windows laptop | 0: "ci-windows-local: ALL SELECTED CHECKS PASSED" |

With this, phase A's gates are met on all three hosts, with one gap. Preflight passed on the Linux machine with pass 3's
recipe. On this Mac it passed in pass 2, before the `flutter pub get` step existed, and has not been rerun since.
`make ci-windows` and the race suite passed on the Windows laptop. Phase A waits for the code review, the coordinator's
gate and the owner's commit. Phase B (R7, then release prep) is next.

**Deviation 6, 2026-11-29 (phase A pass 4).** The owner's ruling, relayed by the coordinator, quoted exactly: "Pass 4: run
`make -n preflight MAKE=true` (Recommended)"; its option text: "The reviewer checked it: the order still shows, no binary
is touched. Fix the comment, the record's test text and a stale `Makefile:651` reference; add a check that the test
writes nothing; delta review only." The pass-3 delta review found that `preflightorder_test.go:14-16` claimed `make -n`
"runs none of them". GNU make runs a recipe line that names `$(MAKE)` even under `-n`, so `Makefile:475-476`
(`$(MAKE) --no-print-directory build >/dev/null`) and the build recipe it calls really built `bin/mcremote` and
`bin/mcrelay` during the test. Pass 4 changes only that test, its comment and these records: the test runs
`make -n preflight MAKE=true` and fails if the run changes `bin/` (names, size and modification time, before and after).
MADR AR17's test cell and pass 3 step 1 are annotated in place, and MADR `:460`'s `Makefile:651` is corrected to `:654`.

#### Phase A, pass 4, 2026-11-29

1. **Change.** `internal/preflightorder_test.go`: `make -C .. --no-print-directory -n preflight MAKE=true`; a snapshot of
   every file under `bin/` (names, size and modification time) before and after, failing on any difference; and the comment
   corrected. No production file changed.
2. **Green.** `go test -count=1 -v -run TestPreflightFetchesPackagesBeforeFormatting ./internal/` exit 0 (PASS, 0.34 s);
   `bin/mcremote` and `bin/mcrelay` kept their modification time. `make pre-add-check FILES="internal/preflightorder_test.go"` 0.
3. **Plant (the no-write assertion)**, on a scratch clone: `MAKE=true` dropped from the test's arguments. Exit 1:
   `preflightorder_test.go:80: make -C .. --no-print-directory -n preflight changed [../bin/mcrelay ../bin/mcremote]; the dry run must write nothing`.
   Caught. Restored, the clone's run is `ok`. *(2026-11-29, pass 5: this proved only the create case; the clone had no
   `bin/`, so the dry run's build created it. Deviation 7.)*
4. **Plant (AR17's order), again with the new test**, on the same clone: the `flutter pub get` line removed, exit 1:
   `preflightorder_test.go:95: make -C .. --no-print-directory -n preflight MAKE=true: flutter pub get at line -1, dart format at line 48; want pub get first, as CI does`.
   Caught. Restored.
5. **Not rerun here.** Nothing heavy, as the coordinator directed: the coordinator's clean-copy gate runs the Mac
   preflight next, which closes pass 3's Mac-preflight gap.

**Deviation 7, 2026-11-29 (phase A pass 5).** The owner's ruling, relayed by the coordinator, quoted exactly: "Pass 5: add
the output check, keep bin/ (Recommended)"; its option text: "Require every echoed nested-make line to start with
`true`; keep the bin/ check for the create case; re-plant with bin/ already built; fix two record nits; delta review."
The pass-4 delta review found the `bin/` snapshot blind when `bin/` is current: `go build -o` does not rewrite an
up-to-date target that already carries the expected build ID (go1.27.4 `cmd/go/internal/work/buildid.go:484-494`), so
with `MAKE=true` dropped and `bin/` built from the current tree, the real build runs, writes only GOCACHE, and the
test passed. The pass-4 option text, which came from the coordinator, specified that check. Pass 5 keeps it for the
create case and adds an output check: under `-n` make echoes each nested-make line it runs, and every echoed line
that invokes a sub-make with `--no-print-directory` (preflight reaches them at `Makefile:444`, `:445`, `:463-466`,
`:471` and `:475-476`) must run `true`, never a make binary. Both plants run on a scratch clone whose `bin/` was first
built there with `make build`.

#### Phase A, pass 5, 2026-11-29

1. **Change.** `internal/preflightorder_test.go`:
   * `subMakeCommands` takes, from each echoed line holding `--no-print-directory` (after a space), the field just before it, which is
     the command that runs the sub-make. `isMakeBinary` matches that command by its base name (`make`, `gmake`, `*-make`,
     with or without `.exe`, after either slash), never by an absolute path.
   * The test requires at least `minSubMakes = 8` such lines and every one to be `true`. ~~a make binary fails with its
     own message.~~ *(2026-11-29, after the pass-5 review: a make name `isMakeBinary` knows fails with the make-binary
     message. One it does not know, such as `gnumake`, `make-4.4` or `bmake`, still fails, through the `cmd != "true"`
     arm, but with the generic "want `true`" message. See Follow-ups.)*
   * The `bin/` snapshot stays, and the comment now names both checks. No production file changed.
2. **Green.** `go test -count=1 -v -run TestPreflightFetchesPackagesBeforeFormatting ./internal/` exit 0 (PASS, 0.30 s),
   with `bin/mcremote` and `bin/mcrelay` keeping their modification time (1796004072).
   `make pre-add-check FILES="internal/preflightorder_test.go"` 0.
3. **Plants**, on a fresh scratch clone of the tree, whose `bin/` was first built with `make build` (exit 0;
   `bin/mcremote` size 28047858, mtime 1796007132; `bin/mcrelay` size 21321730, mtime 1796007133):
   * **(a) `MAKE=true` dropped:** exit 1. The output check failed on all eight lines:
     ``preflightorder_test.go:123: make -C .. --no-print-directory -n preflight ran a sub-make with "<make path>"; the dry run must run `true` instead, never a make binary``.
     On this Mac the `bin/` check fired too (`:114 … changed [../bin/mcrelay ../bin/mcremote]`; mtime 1796007142
     afterwards): the build rewrote the binaries ~~even though they were current~~. So this Mac cannot show the `bin/`
     check's blind case alone, but the output check fails on its own lines. Caught. Restored.
     *(2026-11-29, after the pass-5 review: the binaries are not shown to have been current, and why the build rewrote
     them is unknown. The suggested cause, `Makefile:15`'s COMMIT gaining `-dirty` after `make build`, does not hold. The
     scratch clone was already dirty when `make build` ran: it carries this tree's uncommitted diff, `git status
     --porcelain` lists 31 entries, and `git describe --dirty --always` prints `v0.26.0-23-g5ace3995-dirty`. The plant
     edited `internal/preflightorder_test.go`, which is untracked in the clone, and `git diff-index` ignores untracked
     files. So the stamp was the same at both builds.)*
   * **(b) The old order** (the `flutter pub get` line removed): exit 1, only
     `preflightorder_test.go:142: make -C .. --no-print-directory -n preflight MAKE=true: flutter pub get at line -1, dart format at line 48; want pub get first, as CI does`;
     `bin/` unchanged (mtime 1796007142). Caught. Restored, the clone's run is `ok`.

#### Phase A, pass 2, 2026-11-29

1. **Red (AR16).** `TestStaticcheckCacheIsKeyedByHostPlatform` against the old key, `go test ./internal/`, exit 1:
   `toolcache_test.go:41: linux/amd64: cached staticcheck = "bin/tools/staticcheck-v0.8.2-go1.27.4", want bin/tools/staticcheck-…-linux-amd64`
   and `toolcache_test.go:37: linux/amd64 and linux/arm64 share the cached staticcheck …`.
2. **Change.** `Makefile:645-647`: the stem is `bin/tools/staticcheck-$(STATICCHECK_VERSION)-$(STATICCHECK_GO)-$(HOST_GOOS)-$(HOST_GOARCH)`;
   `print-staticcheck-bin` added to the target list and `.PHONY`. Green: the test PASS; `make print-staticcheck-bin
   HOST_GOOS=windows HOST_GOARCH=amd64` prints `bin/tools/staticcheck-v0.8.2-go1.27.4-windows-amd64.exe`.
3. **Plant (AR16).** The old key restored in a scratch clone of the result: `go test ./internal/` exit 1, only
   `--- FAIL: TestStaticcheckCacheIsKeyedByHostPlatform`, with the lines in step 1. Caught.
4. **Same class.** None found besides staticcheck (MADR Amendment B, "Same class, audited").

| Gate | Host | Exit |
| --- | --- | --- |
| `make test-scripts` | this Mac | 0 |
| `make staticcheck` | this Mac, GOOS linux, darwin, windows | 0; rebuilt as `staticcheck-v0.8.2-go1.27.4-darwin-arm64`; each GOOS 1 ignored, 1 nolint |
| `make pre-add-check FILES="<13 changed .go files>"` | this Mac | 0 ("13 file(s) clean") |
| `run-heavy -- make preflight` | this Mac | 0 (`flutter test` +1544 ~3) |
| `run-on-host --need linux --race -- make preflight` | the Linux machine | 2 at `lint`: `golangci-lint is v2.14.0, the repository pins v2.15.0`. Every step before it passed, `staticcheck` among them, built for linux there (`go install … staticcheck@v0.8.2`, each GOOS 1 ignored, 1 nolint) |
| Windows preflight | not run | waits for dotfiles record 0037 |

**Stop, 2026-11-29: the Linux machine's golangci-lint is v2.14.0** (`~/.local/bin`), not the pinned v2.15.0 that
`scripts/lint.py` requires. Host state, outside this repository. Held for the owner.

**Deviation 9, 2026-11-29 (hotfix after commit `e76732ba`).** CI went red on `e76732ba` in every Go job (run
46344923424) and in Docs (run 46344922899), with
`homepaths_test.go:231: docs/decisions/0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md:298: home path account "…" is not a placeholder: write <user>, or, if it is not a real account, add it to placeholderHomes`.
The MADR's record pass 2 wrote the foreign-OS example as `/home/` followed by an ellipsis, and the guard reads `…` as an account name.
**Fix:** the example is `/home/<user>/…`, with the same meaning. **Why the local gates missed it:**
`TestTrackedFilesUseOnlyPlaceholderHomes` reads only tracked files. The MADR was untracked in every tree and clone
that ran the gates, until the owner's commit. **Proof:** a clone at `e76732ba` with both 0249 records and the two
phase B test files copied in and `git add`ed: `go test -count=1 -run '^TestTrackedFilesUseOnlyPlaceholderHomes$'
./internal/` exit 0. With the ellipsis put back after `/home/` at `:298`, exit 1 with the CI line above. No other home path in the
two records or the two test files fails the guard.

## Follow-ups

Found during phase A and outside its rows; recorded, not built.

* `0249-MADR-move-the-sibling-library-pins-to-their-current-releases.md:455` says `bin/mcremote` and `bin/mcrelay` "are rebuilt every time, because `build` is phony". The pass-4 delta review showed `go build -o` leaves an up-to-date target unwritten, so "rebuilt every time" overstates it. Found 2026-11-29 (Deviation 7).
* `internal/provider/grok/live_plan_test.go:17` and `live_subagentsessions_test.go:16` still call the plan capability and subagent sessions unstable; ACP schema 1.35.0 made them stable. Outside AD5's named sites. Found 2026-11-29.
* `internal/preflightorder_test.go`'s `isMakeBinary` names `make`, `gmake` and `*-make` only. Widen it to `gnumake`, `make-N.N` (such as `make-4.4`) and `bmake`, which today fail only through the generic "want `true`" arm. Found 2026-11-29 (pass-5 review).
* `internal/preflightorder_test.go`: `minSubMakes` is a floor (`>=`), so a ninth sub-make can land while the comment's list of eight goes stale. `subMakeCommands` uses `strings.Cut`, so it reads only the first `--no-print-directory` on a line. Found 2026-11-29 (pass-5 review).

---
status: accepted
date: 2026-11-29
decision-makers: Project Owner
consulted: "this repository at 5ace3995 (master), read-only; the CHANGELOG.md of go-llmprovider-sdk v1.30.0 to v1.34.0; git diff and git log between the pinned and newest tags of go-llmprovider-sdk, gobble-cli's acpext, go-selfupdate-lib and go-tui-lib, in local clones; go list -m -versions and git ls-remote --tags for each module; a scratch clone of this repository with the pins moved, built and tested; (Amendment A, 2026-11-29) the CHANGELOG.md of acp-go-sdk2 v1.37.0 and v1.38.0 and of go-llmprovider-sdk v1.35.0, and a scratch clone of this tree with those two pins moved"
informed: "the cross-repository coordinator, which relayed the owner's instruction"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Move the sibling library pins to their current releases

## Context and Problem Statement

The owner's instruction, relayed by the cross-repository coordinator on 2026-11-27, quoted exactly:

> "bump magic cli remote to current pins"

Read as: move every `github.com/maccavelli/*` requirement in `go.mod` to its newest released tag, with
`go mod tidy`, and move every pin outside `go.mod` that this repository's records tie to one of those
requirements. Third-party requirements change only as far as `go mod tidy` requires.

### The pins [observed 2026-11-27; `go list -m -versions` through the default proxy, cross-checked with `git ls-remote --tags`]

| Module | Pinned at 5ace3995 | Newest tag | Peeled commit of the newest tag |
| --- | --- | --- | --- |
| `github.com/maccavelli/acp-go-sdk2` | v1.36.0 | v1.36.0 | unchanged; no move |
| `github.com/maccavelli/go-llmprovider-sdk` | v1.29.0 | **v1.34.0** | `bc3a82fb…` (124 commits after v1.29.0) |
| `github.com/maccavelli/go-selfupdate-lib` | v1.26.2 | **v1.26.3** | `1dffdc9dee24a7534513dc51c9039408be37c09b` |
| `github.com/maccavelli/go-tui-lib/v2` | v2.12.0 | **v2.12.1** | `6ac83559…` |
| `github.com/maccavelli/gobble-cli/acpext` | v0.4.0 | **v0.6.0** (tag `acpext/v0.6.0`) | `ba8f6235…` |

`go get` of the four moves followed by `go mod tidy` changes only those four lines of `go.mod` and their
`go.sum` lines. No third-party requirement moves, and `go.mod`'s `go 1.27.4` line stays: every new tag's
own `go` line is at or below it (go-tui-lib `go 1.27.4`, acpext `go 1.27.4`, go-selfupdate-lib
`go 1.26.11` with `toolchain go1.27.4`).

gobble-cli `v0.11.0`, the newest gobble, requires `acp-go-sdk2 v1.36.0`, `go-selfupdate-lib v1.26.3`,
`go-tui-lib/v2 v2.12.1` and `acpext v0.6.0`, so after this move Magic and gobble share every sibling pin
but the SDK, which gobble takes at v1.33.0 and which this module's gobble package may not import at all
(`0179-MADR-gobble-native-acp-provider.md` D16).

### What each move changes for mcremote

**go-llmprovider-sdk v1.29.0 → v1.34.0.** Only `internal/provider/grok` imports the SDK, and its production
code may use only `llmprovider.ProviderGrok`, `catalog.Static`, `catalog.SortByRank` and `catalog.LabelName`
(`internal/provider/grok/sdk_boundary_test.go:24-26`;
`0235-MADR-save-the-last-live-model-catalog-and-take-groks-fallback-from-the-sdk.md` D4, D5). Each still exists at v1.34.0:
the scratch clone builds. The files that hold the grok list, its rank and its labels
(`llmprovider/catalog/models_catalog.go`, `model_ranking.go`, `canonical.go`) are byte-identical at the
two tags (`git diff --stat v1.29.0 v1.34.0` prints nothing for them), and `TestStaticModelsFloor` and
`TestTheFloorIsInTheKnownGoodCapture` pass at v1.34.0.

The SDK's removals and breaking items in the range, from its CHANGELOG:

* v1.33.0 `### Removed` (its 0093-MADR D6, D10): `catalog.LookupMetadata`, `catalog.LookupMetadataWith`,
  `catalog.CachedMetadataWith`, `catalog.OptionsFromEnv`, `llmprovider.WithModelMetadataURL`,
  `llmprovider.WithoutModelMetadata`, `(*llmprovider.Settings).ModelMetadataURL` and
  `(*llmprovider.Settings).ModelMetadataDisabled`, and the download of `models.opencode.ai/api.json`
  with its variables `LLMPROVIDER_MODELS_METADATA_URL` and `LLMPROVIDER_DISABLE_MODELS_METADATA`. A
  `git grep` of this tree for each name and both variables finds them only in
  `docs/reports/0183-REPORT-go-llmprovider-sdk-catalog-parity-assessment.md`, a dated report that is not
  changed. No Go file uses them.
* v1.31.0 `### Deprecated`: `AuthMethod.Interactive`, `HeadlessOK`, `auth.LoginDeviceOAuth` and
  `auth.OAuthFlowOptions.NotifyDevice`, which keep their behaviour until v2. Not used here.
* v1.30.0 `### Changed`: a revocation's unsupported error text. Not used here.
* v1.32.0 to v1.34.0 change sign-in, request and Responses-stream behaviour of providers' clients.
  mcremote builds no SDK client, so none reaches it.

**gobble-cli `acpext` v0.4.0 → v0.6.0.** Only `internal/provider/gobble` imports acpext
(`TestOnlyThisPackageImportsAcpext`). The changes (`git diff acpext/v0.4.0 acpext/v0.6.0 -- acpext`):

* **The wire vocabulary of `ErrorKind` and `RetryCause` moves to the auth contract's snake_case**
  (gobble-cli `c1e9100`, its 0051-MADR D6): `rate-limited` → `rate_limited`, `not-permitted` →
  `not_permitted`, `context-overflow` → `context_overflow`, `empty_reply` → `empty_answer`; the
  constant `RetryEmpty` is removed; `KindDenied`, `KindExpired`, `KindInvalidRequest` and
  `KindInvalidProvider` are added. gobble sends this vocabulary from `v0.7.0` on (`git tag --contains
  c1e9100`).
* `ErrorData` gains `Consent` and `OutputLimitNote`; the package gains `AuthenticateMeta`,
  `MetaMethods` and `MetaStep`. `AuthProviders()`'s list is unchanged.

mcremote uses `acpext.KindQuota`, `acpext.KindRateLimited` and `acpext.LimitPlan` in one place,
`errorLimitAt` (`internal/provider/gobble/errorlimit.go:46`, `:55`), and `RetryRateLimited` only in a test.
It does not use `RetryEmpty`. Two consequences:

1. **At 5ace3995, a current gobble's rate-limit failure that names no limit scope is not read as a
   limit.** `errorLimitAt` compares `d.Kind` with v0.4.0's `"rate-limited"`, and gobble `v0.7.0` and later
   send `"rate_limited"`. Such a failure falls back to the text's reading (`agenterr.Present`), losing the
   provider, code, provider's words and reset from gobble's data
   (`0243-MADR-show-exactly-which-usage-limit-an-agent-hit-and-when-it-lifts.md` D3, D7). A test of that case
   fails at 5ace3995 on its assertion (PLAN, step 3). Moving the pin restores the reading, with no source
   change.
2. **A retry notice names the cause as gobble sent it** (`internal/provider/gobble/notify.go:21-23`, A1),
   so the text the phone shows for a rate-limited retry is "…: rate_limited." with gobble `v0.7.0` and
   later, whatever this pin is. `TestRetryNoticesAndNoCompactionNotification`
   (`internal/provider/gobble/gobble_test.go:227`) builds its notice from `acpext.RetryRateLimited` and
   expects the text "rate-limited."; at v0.6.0 the constant is `rate_limited`, so the test fails at
   `gobble_test.go:247` with `notices = ["gobble is retrying (attempt 2 of 5) in 4s: rate_limited." …]`.
   mcremote's behaviour, naming the cause as sent, does not change. Only the expected text does.

**go-selfupdate-lib v1.26.2 → v1.26.3.** Its CHANGELOG and diff: the Go toolchain moves to 1.27.4 and its
floor to 1.26.11 (its 0045-MADR), and test executables are written under the fork lock (its 0044-MADR,
`internal/testproc`, test-only). No exported API changes; its two reusable workflows,
`build-selfupdate-release.yml` and `publish-selfupdate-release.yml`, are byte-identical at the two tags
(`git diff --stat` prints nothing). `.github/workflows/ci.yml:777` and `:798` call them at
`e62d77cd… # go-selfupdate-lib v1.26.2`; `TestWorkflowPinsMatchGoMod`
(`internal/updateclient/spec_test.go:138`) ties those comments to `go.mod`, and fails once `go.mod` moves.
This repository's records move the two workflow refs with the module
(`0217-MADR-update-every-pin-to-its-current-release.md` F3j; commit `3c3d64d7`), so they are pins.

**go-tui-lib/v2 v2.12.0 → v2.12.1.** Its diff outside `docs/` is the `go` line (1.27.2 → 1.27.4) in its
`go.mod`, `go.work` and two test-data templates. Nothing reaches mcremote.

## Decision Drivers

* The owner's instruction, quoted above.
* No backward-compatibility engineering: the owner is this fleet's only user, so no shim keeps reading
  acpext v0.4.0's spellings.
* Behaviour stays as recorded; a test the move breaks changes only by a row below.

## Considered Options

* Move all four pins, with the two workflow refs, and change only what the move forces.
* Move all four and also adopt the new acpext fields (`Consent`, `OutputLimitNote`, `AuthenticateMeta`).
* Move only the pins with no test fallout (SDK, go-tui-lib).

## Decision Outcome

Chosen option: "Move all four pins, with the two workflow refs, and change only what the move forces",
because it is the instruction, it fixes the gobble rate-limit reading that 5ace3995 lost, and adopting new
API is a record of its own (`0217-MADR-update-every-pin-to-its-current-release.md` D5).

### The decisions

* **D1.** `go.mod` requires `go-llmprovider-sdk v1.34.0`, `go-selfupdate-lib v1.26.3`, `go-tui-lib/v2 v2.12.1`
  and `gobble-cli/acpext v0.6.0`, then `go mod tidy`. `acp-go-sdk2` stays at v1.36.0, its newest tag.
  *(2026-11-29: superseded in part by Amendment A, below: acp-go-sdk2 v1.38.0 and go-llmprovider-sdk v1.35.0 are now
  the newest tags. The sentence above is kept as written.)*
* **D2.** `ci.yml`'s two reusable-workflow refs move to `1dffdc9dee24a7534513dc51c9039408be37c09b # go-selfupdate-lib v1.26.3`.
* **D3.** No production source changes. `errorLimitAt` keeps comparing with acpext's constants, which now
  carry gobble's wire values. *(2026-11-29: Amendment A's move of acp-go-sdk2 removes a type that
  `internal/provider/acpagent/plans.go` uses, so it forces production changes there; see AD2 to AD4. D3 still holds for
  the four moves above.)*
* **D4.** `TestRetryNoticesAndNoCompactionNotification` expects "rate_limited.", the value gobble sends.
* **D5.** A new test pins that a `rate_limited` failure with no limit scope is read as a limit.
* **D6.** The CHANGELOG's `[Unreleased]` records the fixed reading (a user can see it: the phone's limit
  banner) and the library moves.

### State table

| Row | Input or state | Outcome | Test |
| --- | --- | --- | --- |
| R1 | Owner ruling, 2026-11-27: "bump magic cli remote to current pins" | D1, D2: every maccavelli pin on its newest tag | `go list -m` shows the four versions; `TestWorkflowPinsMatchGoMod` |
| R2 | SDK v1.34.0: grok's static floor, rank and labels | unchanged from v1.29.0 | `TestStaticModelsFloor`, `TestTheFloorIsInTheKnownGoodCapture` (existing) |
| R3 | SDK v1.33.0's eight removed names and two variables | not used by any Go file; build passes | `go build ./...`, `make vet-tags` |
| R4 | gobble failure with `kind: rate_limited` and no `limit` | read as a limit: provider, code, provider's words, reset from data | `TestErrorLimitReadsSnakeCaseRateLimited` (new; red at 5ace3995, plant below) |
| R5 | gobble failure with `kind: quota` or a `limit` scope | unchanged | `TestErrorLimitFromRecordedFrames`, `TestErrorLimitEdges` (existing) |
| R6 | gobble retry notice with cause `rate_limited` | the notice names it as sent: "…: rate_limited." | `TestRetryNoticesAndNoCompactionNotification` (expected text changed, D4) |
| R7 | gobble `v0.4.0` to `v0.6.x`, sending `rate-limited` with no `limit` | *(2026-11-27, owner ruling, relayed by the coordinator: "Raise it to current gobble (Recommended)". Current gobble is v0.12.0, not yet tagged. Outcome: `KnownGoodVersion` and the supported minimum become `"0.12.0"`; `docs/guides/config.md:117`, `:241` follow. Test: `fixture_test.go:25`, `:319` (the release fixture is named for `KnownGoodVersion`). Held: see More Information, "R7's test, 2026-11-27".)* ~~**open.** As built, the text's reading applies, as for any failure without data. But `KnownGoodVersion` is `"0.4.0"`, "the supported minimum" (`internal/provider/gobble/gobble.go:20-24`, `0179-MADR-gobble-native-acp-provider.md` D5, A2), and `docs/guides/config.md:117`, `:241` say so. Whether the minimum moves is the owner's ruling (see More Information, "Open question")~~ | ~~blocked: needs a 0.12.0 capture~~ *(2026-11-30: met. The capture is `testdata/wire/0.12.0/` (PLAN, "Phase B, the claude capture"), `KnownGoodVersion` is `"0.12.0"`, and `fixture_test.go`'s tests pass against it)* |
| R8 | acpext's new `Consent`, `OutputLimitNote`, `AuthenticateMeta`, `MetaMethods`, `MetaStep`, four new kinds | out of scope: decoded and ignored; adopting them is a record of its own (0217 D5) | none |
| R9 | `RetryEmpty` removed | not used; build passes | `go build ./...` |
| R10 | go-selfupdate-lib v1.26.3, go-tui-lib v2.12.1 | no API or behaviour change reaches mcremote | `go test ./...` |

### Consequences

* Good, because every sibling pin is current and Magic shares gobble `v0.11.0`'s acp-go-sdk2, selfupdate,
  tui-lib and acpext pins.
* Good, because a current gobble's rate-limit failures carry their structured limit to the phone again.
* Neutral, because a gobble from `v0.4.0` to `v0.6.x` loses that reading for `rate-limited` failures
  without a scope, while `v0.4.0` stays the recorded supported minimum until R7 is ruled.
* Bad, because the release workflows now name a commit whose workflow files are the same as before, a
  churn that only `TestWorkflowPinsMatchGoMod`'s rule requires.

### Confirmation

The PLAN's gates: the pre-add wrapper, `go test -count=1 ./...`, `-race` on the Linux machine, the records
and markdown checks, and R4's plant caught by its own test.

## Pros and Cons of the Options

### Move all four, change only what the move forces (chosen)

* Good, because it is the instruction, with the smallest change.
* Bad, because one test's expected text changes.

### Move all four and adopt the new acpext fields

* Good, because the phone could show a consent's id or an output-limit note.
* Bad, because it is new behaviour no record decides, outside "bump to current pins".

### Move only the pins with no test fallout

* Good, because no test changes.
* Bad, because it is not the instruction, and it leaves the rate-limit reading broken against a current gobble.

## More Information

### Open question (R7), 2026-11-27

The owner decided the bump. Row R7 is the one consequence no record decides, so this record is `proposed`
until it is ruled. The options, recommended first:

1. **Raise gobble's supported minimum and `KnownGoodVersion` to the gobble this was checked against** under an
   amendment here: one production constant, its test, and `docs/guides/config.md:117`, `:241`. Cost: a
   check of the current gobble's wire against this provider (the 0179 A2 premise) before the constant moves.
2. **Keep `v0.4.0` as the minimum and document the degraded reading** for `v0.4.0` to `v0.6.x` in
   `docs/guides/config.md`. Cost: a doc row only; the guide carries a version-specific caveat.
3. **Read both spellings** in `errorLimitAt`. Cost: a compatibility shim and its test, which the owner's
   no-compatibility rule argues against.

*(2026-11-27: the owner chose option 1, "Raise it to current gobble (Recommended)" (row R7). The decision is
made, so this record is `accepted`; R7's test is held, below.)*

### R7's test, 2026-11-27

`KnownGoodVersion` also names the release fixture: `fixture_test.go:25` reads
`testdata/wire/<KnownGoodVersion>/frames.jsonl`, and `:319` requires its `meta.json` to say that version. The
only fixture is `testdata/wire/0.4.0/`, a live capture of gobble 0.4.0 made with `make live-gobble`, which
runs a gobble binary against a real upstream with a key and spends quota (`live_gobble_test.go:5-13`,
`:57-60`; `0179-MADR-gobble-native-acp-provider.md` D12). So setting `"0.12.0"` makes the fixture tests fail
until a 0.12.0 capture exists, and gobble 0.12.0 is not yet tagged.

Read-only wire check, gobble-cli `main` at `68cc159` (its working tree also carries the uncommitted SDK
bump in `go.mod`, `go.sum` and docs): `acpext/` there is identical to `acpext/v0.6.0`; every
`ErrorData.Kind` and `RetryCause` gobble writes is the SDK's own snake_case kind, converted
(`acpserver/prompt.go:108`, `:295`; `acpserver/authsignin.go:109`, `:120`; `acpserver/auth.go:239`), and no
non-test Go file writes a kebab-case spelling. That matches what R4 and R6 test. The 0.4.0 fixture holds
no error or retry frame (its only `"kind"` is a tool call's `"read"`), so it never tested those
vocabularies. What this check cannot show is the rest of the wire at 0.12.0 (initialize's
`_meta.gobble`, session updates, compaction), which is what the fixture pins.

*(2026-11-27, owner ruling, relayed by the coordinator: "Record it live after v0.12.0 (Recommended)". Outcome:
once gobble v0.12.0 is published, `make live-gobble` runs on this Mac against the released v0.12.0 binary,
with an API key from the environment, used by name only and never read or printed, and with only allowlisted
output reported. The capture is committed as `testdata/wire/0.12.0/`. Then the minimum is raised, followed by
its test, `docs/guides/config.md` and `CHANGELOG.md`. Test: `fixture_test.go:25`, `:319` against the 0.12.0
capture. Nothing runs live before the release.)*

### Amendment A, 2026-11-29: acp-go-sdk2 v1.38.0, go-llmprovider-sdk v1.35.0, and release prep for v0.27.0

The owner's words of 2026-11-29, relayed by the cross-repository coordinator, quoted exactly:

> "Also bump magic cli remote to current pins"

and, of the release:

> "Also once ci is green tag magic cli remote for a new release"

The tag is the owner's to push (`0205-MADR-do-not-sign-release-manifests-while-releases-stay-immutable-on-github.md`).
This record is `proposed` again until AQ1 and AQ2 below are ruled; D1 to D6 and R1 to R10 stand as accepted.
*(2026-11-29, record pass 2: the owner ruled AQ1, AQ2 and the release rehearsal (rows AR3, AR5, AR13, AR15), and the
missing-cases review's findings are rows AR3b, AR5a, AR5b and AR14. Every row of this amendment is decided. The record
stays `proposed` until the owner accepts the amendment.)*
*(2026-11-29, approval: the owner's ruling, relayed by the coordinator, quoted exactly: "Approve; do phase A
(Recommended)"; its option text: "Build with tests and plants incl. the Flutter gates; review, my gate, staged for your
commit. Phase B after gobble v0.12.0." Amendment A is accepted, and so is this record.)*

#### The pins, re-read [observed 2026-11-29; `go list -m -versions`, cross-checked with `git ls-remote --tags`]

| Module | In this tree (uncommitted, from D1) | Newest tag |
| --- | --- | --- |
| `github.com/maccavelli/acp-go-sdk2` | v1.36.0 | **v1.38.0** (2026-11-29) |
| `github.com/maccavelli/go-llmprovider-sdk` | v1.34.0 | **v1.35.0** (2026-11-28) |
| `github.com/maccavelli/go-selfupdate-lib` | v1.26.3 | v1.26.3; no move |
| `github.com/maccavelli/go-tui-lib/v2` | v2.12.1 | v2.12.1; no move |
| `github.com/maccavelli/gobble-cli/acpext` | v0.6.0 | v0.6.0 (tag `acpext/v0.6.0`); no move |

gobble's newest tag is `v0.11.0`; `v0.12.0` is not yet tagged. On a scratch clone of this tree, `go get` of the two
moves and `go mod tidy` change only those two `go.mod` lines; `go.sum` gains the two modules' lines and the
`go-llmprovider-sdk/authcontract` module's, and no third-party line moves. `go.mod`'s `go 1.27.4` stays: acp-go-sdk2
v1.38.0 says `go 1.26.11`, `toolchain go1.27.4`, and the SDK `go 1.27.4`.

#### What the two moves change for mcremote

**acp-go-sdk2 v1.36.0 → v1.38.0.** v1.37.0 removed 17 names, "an accepted break of the `v1` promise" (its CHANGELOG,
0059-MADR), when ACP schema 1.35.0 made subagents and plan operations stable. A `git grep` of this tree's Go files for
each name:

* `PlanUpdateContent.File` and `PlanUpdateContentFile`: used. `internal/provider/acpagent/plans.go:40-42` maps a `file`
  plan onto an `identified_plan` event of kind `file` with `plan_uri` (`0192-MADR` D1), and `plans_test.go:103` and
  `:219` test it. The scratch build fails at `plans.go:40:9: c.File undefined`. The SDK's migration: "a plan held in a
  file, a `PlanFile` before, is a `markdown` plan whose new `Path` names the file". v1.38.0's `PlanMarkdown.Path`
  (`types_gen.go:11208-11213`): "'content' is the plan to display whether or not 'path' is set. Clients can use 'path'
  to open the file." A `{"type":"file"}` plan now decodes into `PlanUpdateContent.Unknown`.
* `NewPlanUpdateContentFile`, `PlanFile`, the nine idle-state `Usage` fields, and the four `SenderSessionId` and
  `RecipientSessionId` fields of `SessionMessageChunk` and `SessionUpdateSessionMessageChunk`: not used. ~~mcremote
  declines `subagent_update` and `session_message_chunk` by name (`sessionupdate_test.go:90`, `:92`).~~
  *(2026-11-29, record pass 2, corrected: mcremote advertises no `subagents` capability, so the SDK refuses
  `subagent_update`, `session_message` and `session_message_chunk` before mcremote's handler runs (`0207-MADR` D26;
  `TestSubagentUpdatesStopAtTheSDK`, `internal/provider/acpagent/conformance_test.go:137-170`, which expects 3 refused).
  `sessionupdate_test.go:90-92` drive the handler directly, under the SDK, so they show its fallback, not what an
  agent's frame reaches.)*
* *(2026-11-29, record pass 2, added.)* v1.37.0 moved `ToolCallContent.Session` to stable and refuses a tool call's
  `session` content unless the client advertised `subagents` (its CHANGELOG, v1.37.0). mcremote does not advertise it,
  so a `tool_call` or `tool_call_update` carrying `session` content is refused whole by the SDK: no tool event, and the
  turn-end notice of refused updates (`session.go:693-716`, `noticeRefusedUpdates`) counts it.
* *(2026-11-29, record pass 2, added.)* v1.38.0's `PlanMarkdown.Validate` checks `path` with the host's `filepath.IsAbs`
  (`types_gen.go:11250-11262`), so a `markdown` plan whose `path` is relative, or absolute only on another OS (`C:\…`
  on Linux or macOS, `/home/<user>/…` on Windows), fails validation and the SDK refuses the whole update.

Promotion to stable drops the deprecation notice from the plan and subagent types, so eight of this tree's nine
`//lint:ignore SA1019` and `//lint:file-ignore SA1019` directives, with their paired `//nolint:staticcheck`
(`0131-PLAN-replace-golint-with-golangci-lint.md` Q5 A), now silence nothing: `acpagent.go:1403-1404`,
`advertise_test.go:68-69`, `plans.go:1`, `:4`, `plans_test.go:1`, `:4`, `session.go:2126-2134`. golangci-lint's
`nolintlint` runs with `allow-unused: false` (`.golangci.yml:74-76`), so the stale `//nolint` fail `make lint`. The ninth,
`turnusage.go:26-27` on `PromptResponse.Usage`, stays: v1.38.0 still marks it unstable (`types_gen.go:11925-11928`).
`scripts/check_staticcheck_ignored.py:48-49` bounds the directives at `BOUND_NOLINT = 9` and `BOUND_IGNORED = 56`, and
says "A count below the bound passes and says so: lower the bound then." *(2026-11-29, record pass 2, added:
`make staticcheck` runs staticcheck and that script once each for GOOS linux, darwin and windows (`Makefile:655-662`),
and the bounds' comment at `check_staticcheck_ignored.py:45-47` names the nine directives and "the 56 findings
staticcheck reports ignored on each GOOS". The doc comments that call the plan capability or `plan_update` unstable are
`internal/provider/acpagent/acpagent.go:1383-1387`, `:1402` and `docs/guides/protocol-v1.md:2329-2330`.)*

With the `File` case removed on the scratch clone, every package that imports acp-go-sdk2 builds, vets and passes its
tests but one: `TestPlanUpdateContentVariantsArePinned` fails,
`plans_test.go:212: acp.PlanUpdateContent fields = [Items:- Markdown:- Unknown:-]` and
`plans_test.go:212: acp.PlanUpdateContentMarkdown fields = [Meta:_meta,omitempty Content:content Path:path,omitempty PlanId:planId Type:type]`.

v1.38.0's other changes (`StateUpdateIdle.Error` and `.Extra`, the `allOf` generator work, `RuleMinItems` on absent
arrays) reach no type mcremote reads.

**go-llmprovider-sdk v1.34.0 → v1.35.0.** It adds `Event.ItemKey`, `EffortNone` and `EffortMinimal`, and changes reasoning
and Gemini error handling of the SDK's clients. mcremote builds no SDK client. The grok list, rank and labels files are
byte-identical at the two tags (`git diff --stat v1.34.0 v1.35.0` prints nothing for them), and `internal/provider/grok`'s
tests pass on the scratch clone.

**gobble's minimum.** R7 stands as ruled and held: `KnownGoodVersion` and the supported minimum become `"0.12.0"` only
after the live 0.12.0 capture (Deviation 2 of the PLAN). This amendment does not change that order. *(2026-11-29,
record pass 2, added: the capture is of gobble 0.12.0's wire, built with whatever acp-go-sdk2 gobble 0.12.0 requires,
not this repository's v1.38.0. gobble-cli `main` at `4749f8f` requires `acp-go-sdk2 v1.36.0` (its `go.mod:15`). The
capture's `meta.json` note records the acp-go-sdk2 version in the released gobble's `go.mod`.)*

**Release prep for v0.27.0.** The last tag is `v0.26.0`. A release binary is stamped with its tag and nothing else
(`README.md:339-348`), and the APK's `versionName` is the tag without its `v` (`ci.yml:637`), so no version string in
source moves. `CHANGELOG.md` has `[Unreleased]` and `[v0.26.0]` with compare links at its foot (`:171-172`). The tag build's
`android-apk` job reads the secrets `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and
`ANDROID_KEY_PASSWORD` (`ci.yml:548-551`) and the variable `ANDROID_RELEASE_CERT_SHA256` (`:689`). `gh secret list` and
`gh variable list` (names only) show all five set. `0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md`'s
"no release until P6" does not bind: 0246 is `proposed` and not started. *(2026-12-08, 0246 P0: it binds from 0246's P2.
0246 is `accepted` (2026-12-07) and its P1, which changes no daemon or app behaviour, does not stop a release; from
P2 until P6 is committed no release is tagged, so no build carries two vocabularies (0246-PLAN C5).)*

#### The decisions

* **AD1.** `go.mod` requires `acp-go-sdk2 v1.38.0` and `go-llmprovider-sdk v1.35.0`, then `go mod tidy`. The other three
  stay as D1 set them.
* **AD2.** A `markdown` plan is mapped as before, from its `content`. What happens to its `path` is AQ1.
* **AD3.** A `file` plan is declined by name, `plan_update.file`, with no `identified_plan` event, as any plan shape the
  SDK does not decode (`plans.go:44`, `0192-MADR` D1). No shim reads the old shape (Decision Drivers).
* **AD4.** `TestPlanUpdateContentVariantsArePinned` pins v1.38.0's shapes: `PlanUpdateContent` is `Items`, `Markdown`,
  `Unknown`; `PlanUpdateContentMarkdown` gains `Path:path,omitempty`; the `PlanUpdateContentFile` row is removed.
* **AD5.** The eight stale SA1019 directives and their eight `//nolint:staticcheck` partners are removed, and the doc
  comments beside them that call these types unstable say they are stable at schema 1.35.0. `BOUND_NOLINT` becomes 1, and
  `BOUND_IGNORED` the count `check_staticcheck_ignored.py` reports on the final tree. *(2026-11-29, record pass 2,
  added: the bound holds on each of linux, darwin and windows, as `make staticcheck` runs it; `BOUND_IGNORED` is the
  largest of the three counts, and the comment at `check_staticcheck_ignored.py:45-47` names the one remaining pair, the
  new counts and this amendment. The unstable wording at `acpagent.go:1383-1387`, `:1402` and
  `docs/guides/protocol-v1.md:2329-2330` is corrected with them.)*
* **AD6.** Release prep stops short of the tag: `CHANGELOG.md`'s `[Unreleased]` becomes `[v0.27.0] - <date>` under a new
  empty `[Unreleased]`, with its compare links, dated the day the change is staged and corrected in the same change if the
  owner tags on another day. No source version string moves. The secrets are checked by name only. When the tag is
  prepared relative to R7 is AQ2.

*(2026-11-29, record pass 2, added.)*

* **AD2a** (AQ1 ruled). A `markdown` plan's `path` is decoded and not carried: the event is kind `markdown` with
  `plan_content` from `content`, as for a plan without one.
* **AD7** (AQ1 ruled, option 1). The `file` kind is removed end to end in v0.27.0. Go: the `File` case of `plans.go`;
  `event.PlanKindFile`, the `PlanURI` field and its `plan_uri` tag, and their mentions in `event.go:40`, `:798-801` and
  `retention.go:149`. Protocol: `docs/guides/protocol-v1.md:1549` drops `plan_uri`, `:2353-2354` drop the `file` shape,
  and the section says a client ignores a `plan_kind` it does not know. Phone: `IdentifiedPlan.uri` and its doc comment
  (`apps/mobile/lib/data/chat/chat_models.dart:586-604`), `SessionEvent.planUri` (`models.dart:2775`, `:2881`, `:3125`),
  the reducer's `uri` (`transcript_reducer.dart:1171`, `:1185`), the `file` branch of `chat_screen.dart:222`, and the
  file view of `plan_document_panel.dart` (`:31` and the helpers only it uses).
* **AD7a.** A `plan_kind` the phone does not know, `file` from a v0.26 daemon among them, draws no panel and throws
  nothing; the reducer keeps it as it keeps any identified plan, and no panel is chosen for it. A daemon's saved
  history (`internal/session/store.go:314`, `LoadHistory`) that holds a v0.26 `file` event still loads: the decoder
  drops the unknown `plan_uri`, the event keeps `plan_kind` `file`, and it is replayed as stored, to the same no-panel
  outcome. No migration rewrites saved history (Decision Drivers).
* **AD8** (AQ2 ruled). The pin bump (AD1 to AD7) is built now. Release prep (AD6), the minimum raise to 0.12.0 (R7) and
  the tag come after gobble v0.12.0 ships and the live capture passes (PLAN Deviation 2).
* **AD9** (the rehearsal, owner ruled). After the owner pushes the release-prep commit, the coordinator dispatches the
  release rehearsal (`gh workflow run` on that commit, `ci.yml:766-788`), and the signed `android-apk` job and the
  `build` job must pass before the owner tags.
* **AD10.** A `tool_call` or `tool_call_update` with `session` content, and a `markdown` plan whose `path` the host does
  not hold absolute, are refused by the SDK before mcremote's handler. mcremote adds no code for either; the refused
  update counts toward the turn-end notice.

#### State table

| Row | Input or state | Outcome | Test |
| --- | --- | --- | --- |
| AR1 | Owner ruling, 2026-11-29: "Also bump magic cli remote to current pins" | AD1: acp-go-sdk2 v1.38.0, go-llmprovider-sdk v1.35.0; the other three unchanged | `go list -m` shows the five versions; `TestWorkflowPinsMatchGoMod` (existing, unchanged) |
| AR2 | A `markdown` plan without `path` | unchanged: kind `markdown`, `plan_content` from `content` | `TestIdentifiedPlanUpdates` "markdown" (existing) |
| AR3 | A `markdown` plan with `path` | ~~**open**, AQ1~~ *(pass 2: owner ruling, 2026-11-29: "Option 1: remove 'file' end to end now" (option text: "Go, protocol doc and phone panel drop 'file' in v0.27.0 (adds Flutter work to the pin bump)."))* AD2a: kind `markdown`, `plan_content` from `content`, the path not carried | new subtest of `TestIdentifiedPlanUpdates` with an absolute host path, built from a raw frame. It passes at the base, where v1.36.0 ignores the unknown `path` key (`types_gen.go:11374-11389` at v1.36.0), so its red is its plant: in `plans.go`'s markdown case, leave `plan_content` empty when `path` is set (the old file-plan reading) |
| AR3b | *(pass 2)* A `markdown` plan whose `path` is relative, or absolute only on another OS | AD10: the SDK refuses the whole update; no event; the refused-update notice counts it | ~~new case in `TestIdentifiedPlanDeclines`~~ *(2026-11-29, PLAN Deviation 3: `TestMarkdownPlanPathMustBeAbsoluteHere`, over a real connection, since `TestIdentifiedPlanDeclines` bypasses the SDK)* from raw frames (a relative path on every host; `C:\plan.md` off Windows, `/home/<user>/PLAN.md` on Windows), expecting no event and the SDK's refused count up by one each; red at the base, which emits a markdown event |
| AR4 | A plan with `"type":"file"` | AD3: declined as `plan_update.file`, no event | new case in `TestIdentifiedPlanDeclines`, built from a raw frame; `TestIdentifiedPlanUpdates` "file" removed. Red at the base, where it is read as a file plan; plant: map the unknown `file` shape to an event instead of declining it |
| AR5 | The `file` kind on the phone's wire: `event.PlanKindFile`, `plan_uri`, ~~`protocol-v1.md:2353`~~ `docs/guides/protocol-v1.md:2353`, the phone's file panel | ~~**open**, AQ1~~ *(pass 2: owner ruling, 2026-11-29: "Option 1: remove 'file' end to end now" (option text: "Go, protocol doc and phone panel drop 'file' in v0.27.0 (adds Flutter work to the pin bump)."))* AD7: removed end to end | `event_test.go:188-206` lose the `file` row and constant; `identified_plans_test.dart`'s file case becomes AR5a's; `flutter analyze` finds no `planUri` or `uri` use left |
| AR5a | *(pass 2)* A v0.26 daemon sends `plan_kind` `file` (with `plan_uri`) to a v0.27 phone | AD7a: kept by the reducer, no panel drawn, nothing thrown | new test in `identified_plans_test.dart`: an unknown `plan_kind` draws no panel and does not throw; red from its plant (draw `PlanDocumentPanel` for any non-`items` kind) |
| AR5b | *(pass 2)* A daemon's saved v0.26 history holds a `file` event | AD7a: `LoadHistory` loads it with `plan_kind` `file`, `plan_uri` dropped, the events around it intact; replayed as stored | new test in `internal/session` loading a `history.json` with such an event; red from its plant (refuse an unknown kind in `LoadHistory`) |
| AR6 | The SDK's plan type shapes | AD4 | `TestPlanUpdateContentVariantsArePinned` (expected shapes changed) |
| AR7 | The eight stale SA1019 directives and `//nolint` partners; the ninth on turn usage | AD5: eight pairs removed, the ninth kept; bounds lowered *(pass 2: and held on linux, darwin and windows)* | `make lint`, `make staticcheck` (`check_staticcheck_ignored.py`, each GOOS), `make test-scripts`. *(pass 2)* Plants: restore one `//nolint:staticcheck`, caught by `make lint`; restore one `//lint:ignore SA1019`, caught by `make staticcheck` |
| AR8 | v1.37.0's other removed names | not used; build passes | `go build ./...`, `make vet-tags` |
| AR9 | v1.38.0's additions (`StateUpdateIdle.Error`, `.Extra`; v1.37.0's `SubagentUpdate.Cwd`, `SessionMessage` ids, `ToolSessionRef`) | out of scope: ~~mcremote declines those updates~~ *(pass 2: the SDK refuses those updates, D26)* and mcremote adopts no new API (`0217-MADR-update-every-pin-to-its-current-release.md` D5) | none |
| AR10 | go-llmprovider-sdk v1.35.0 | grok's floor, rank and labels unchanged; no client built | `TestStaticModelsFloor`, `TestTheFloorIsInTheKnownGoodCapture` (existing) |
| AR11 | gobble minimum 0.12.0 | R7, held until the live 0.12.0 capture; unchanged here | R7's tests |
| AR12 | Owner ruling, 2026-11-29: "Also once ci is green tag magic cli remote for a new release" | AD6: prep short of the tag; the owner tags *(pass 2: after AD8's order; AD9's rehearsal passes first)* | `make check-records`, `make markdownlint-docs`; CI green on the staged commit |
| AR13 | When v0.27.0 is cut relative to R7 | ~~**open**, AQ2~~ *(pass 2: owner ruling, 2026-11-29: "After gobble v0.12.0 + live capture (Recommended)" (option text: "Build the pin bump now; release prep, the minimum raise to 0.12.0 and the tag come after gobble v0.12.0 ships and the live capture passes."))* AD8 | PLAN order: Deviation 2's capture and R7 before step 7 |
| AR14 | *(pass 2)* A `tool_call` or `tool_call_update` with `session` content | AD10: refused by the SDK; no tool event; the refused-update notice counts it | `TestSubagentUpdatesStopAtTheSDK` gains the frame before its barrier and expects a refused count of 4; red at the base, which refuses 3 |
| AR15 | *(pass 2)* The release rehearsal, owner ruling, 2026-11-29: "I trigger it after your push (Recommended)" (option text: "I run `gh workflow run` for the rehearsal on the pushed commit and confirm the signed APK and builds pass before you tag.") | AD9: the coordinator dispatches it on the pushed commit; signed `android-apk` and `build` pass before the tag | the rehearsal run's job conclusions, reported by the coordinator |
| AR16 | *(Amendment B)* A tree copied between hosts carries another platform's cached staticcheck | AD11 (see Amendment B) | `TestStaticcheckCacheIsKeyedByHostPlatform` |
| AR17 | *(Amendment C)* Owner ruling, 2026-11-29: "A 0249 row: preflight fetches packages first (Recommended)"; `make preflight` on a copy whose `apps/mobile` has never resolved its packages (no `.dart_tool/`) | AD12: preflight runs `flutter pub get` in `apps/mobile` before `dart format`, as CI does (`ci.yml:398`, `:418`), so the formatter reads the project's settings and language version | `TestPreflightFetchesPackagesBeforeFormatting` (`internal/preflightorder_test.go`, new; ~~reads `make -n preflight`~~ *(2026-11-29, pass 4: `make -n preflight MAKE=true`. Plain `make -n` still runs the recipe lines that name `$(MAKE)`, and so it built `bin/mcremote` and `bin/mcrelay`; PLAN Deviation 6)* *(2026-11-29, pass 5: and every echoed sub-make line, `--no-print-directory`, must run `true`, never a make binary; the `bin/` check stays for the create case; PLAN Deviation 7)*): red on the old order; plant: the old order on a copy |
| AR18 | *(Amendment D)* Owner ruling, 2026-11-29: "Commit the capture script, build-tagged (Recommended)"; a gobble release to capture | AD13: `TestCaptureGobbleRelease`, behind `//go:build capture_gobble`, runs 0179 P3's capture steps into `MCREMOTE_WIRE_CAPTURE_DIR` | the fixture tests (`fixture_test.go`) against its output; plant: the 0.4.0 fixture without its load phase fails `TestFixtureCompactionIsTheStandardUpdate` (`:209`) |
| AR19 | *(Amendment D)* An untagged build, test or CI run | AD14: the driver neither compiles nor runs | `TestCaptureDriverNeedsItsTag` (untagged; `go list` shows the file ignored without the tag and compiled with it); plant: the build line dropped |
| AR20 | *(Amendment D)* A tagged run without `OPENCODE_API_KEY` set, or without `MCREMOTE_WIRE_CAPTURE_DIR` | AD15: the driver refuses before it starts gobble, naming what is missing, never a value | `TestCaptureRefusesWithoutKeyOrDir` (tagged, offline, a fake environment); plant: the key check removed |
| AR21 | *(Amendment D)* gobble refuses `session/set_config_option` for the capture's model | AD16: the driver stops before any prompt | `TestCaptureStopsWhenTheModelSwitchIsRefused` (tagged, offline, a fake session); plant: the driver goes on after the refusal |
| AR22 | *(Amendment D)* The capture's completeness: every step 0179 P3 recorded, the load's replay among them | AD13 | the fixture tests against the new capture once taken; AR18's plant shows they catch a capture with no load |
| AR23 | *(Amendment E)* C1: the dispatch environment holds other providers' keys (`KILO_API_KEY`, `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GEMINI_API_KEY`, `XAI_API_KEY`, `TOGETHER_API_KEY`, `HF_TOKEN`) and may hold `GOBBLE_{CONFIG,DATA,STATE,CACHE}_DIR`, which override `GOBBLE_HOME` | AD17: the process environment during each phase is an allowlist: the system variables a child needs, `HOME`, `GOBBLE_HOME`, the capture variables, and in phase 1 `OPENCODE_API_KEY` alone. No other key and no `GOBBLE_*_DIR` survives | `TestCaptureChildEnvironmentIsAllowlisted` (decoy keys and directories in a fake parent environment) |
| AR24 | *(Amendment E)* C2: phase 2 on phase 1's provider, whose `auth status` is cached for 15 s | AD18: phase 2 starts on a fresh `New(...)` | `TestCaptureNoCredentialPhaseUsesAFreshProvider` (a fake provider factory) |
| AR25 | *(Amendment E)* I1: `Prompt` returns before `session/prompt` is written, so rename and fork can run before the turn | AD19: the driver waits for the turn's first assistant or thought chunk, then renames and forks, then reads the rest of the turn, counting both parts | `TestCaptureMidTurnWaitsForTheFirstChunk` (a fake session that records how much of the turn was read at each call) |
| AR26 | *(Amendment E)* I2: `<dir>/gobble/frames.jsonl` already exists (wirecap appends) | AD20: the driver refuses to start, naming the file | `TestCaptureRefusesAnExistingCapture` |
| AR27 | *(Amendment E)* M2: meta.json's note needs gobble's full version and the capture host tag | AD21: the run logs gobble's whole `--version` output on one line, its commit included, and the host tag | `TestCaptureGobbleVersionNote` |
| AR28 | *(Amendment E)* I3: a credential value reaches the frames | AD22: after the run the driver searches `frames.jsonl`, in process, for the value of each credential variable in the parent environment (a name ending `_API_KEY`, `_TOKEN`, `_SECRET`, `_PASSWORD` or `_KEY`; values of 8 bytes or more), and fails naming only the variable | `TestCaptureFindsCredentialValuesInFrames` |
| AR29 | *(Amendment E)* M1: phase 2's `GOBBLE_HOME` outside the redacted home | AD23: phase 2's `GOBBLE_HOME` is a directory under the scratch `HOME` | `TestCaptureNoCredentialPhaseUsesAFreshProvider` (its `GOBBLE_HOME` assertion) |
| AR30 | *(Amendment E)* M3: a run cut short, or past its time | AD24: one deadline context bounds every call and turn; on any error each session is closed with a fresh, bounded context (Close kills the agent and returns once it is reaped), and each provider is shut down, so no paid turn finishes later and no process outlives the scratch home | `TestCaptureClosesWithAFreshContextWhenCut` |
| AR31 | *(Amendment F)* F1: the run fails or stops early, after gobble wrote frames | AD25: the credential scan runs on every exit path (a `defer` around both phases); on a hit the driver removes `frames.jsonl` and fails naming only the variable | `TestCaptureScansTheFramesOnEveryExit` |
| AR32 | *(Amendment F)* F2: gobble v0.12.0 retries a paid call by default (`retry.enabled` true, `maxRetries` 3, `retryAfterCut` true, an empty reply's two more runs) | AD26: the capture's `settings.yaml` sets `retry.enabled: false`, `retry.maxRetries: 0`, `retry.retryAfterCut: false` and `retry.offlineWaitMs: 0`; a retry notice in any turn stops the run | `TestCaptureSettingsTurnRetriesOff`, `TestCaptureStopsOnARetryNotice` |
| AR33 | *(Amendment F)* F3: a turn ends with stop reason `error` (a 402 or a 429) or sends an error event | AD27: the run stops there and sends no further prompt | `TestCaptureStopsOnAnErroredTurn` |
| AR34 | *(Amendment F)* A proxy is set (`HTTP_PROXY`, `HTTPS_PROXY` or `ALL_PROXY`, any case), whose URL may carry a credential | AD28: the child keeps the proxy variables only when they are set, and the frames scan includes their values | `TestCaptureHandlesProxyVariables` |
| AR35 | *(Amendment G)* Owner ruling, 2026-11-30: "Use the free model instead"; the paid capture ended at its first model call with HTTP 402, `limit` `credits` | AD29: `captureModel` is `opencode-zen/deepseek-v4.1-flash-free`, and the scratch settings' `defaultModel` follows it. A free-usage 429, or any other errored turn, stops the run by AD27, with no rerun, and is reported. The fixture's `meta.json` note names the free model | `TestCaptureSettingsTurnRetriesOff` (its `defaultModel` line, now the free id) |
| AR36 | *(Amendment H)* Owner rulings, 2026-11-30: "Use another provider whose key is set", then "claude / claude-haiku-5-5, ~$0.005 (Recommended)"; the free model ended at its first call with HTTP 429, `limit` `free_tier` | AD30: `captureKeyEnv` is `ANTHROPIC_API_KEY` and `captureModel` `claude/claude-haiku-5-5`; the settings' `defaultProvider` follows. `OPENCODE_API_KEY` is now an ordinary credential the child never receives. The fixture's `meta.json` note names claude and `claude-haiku-5-5`, and says the fixture comes from a different provider than 0.4.0's (opencode-zen) | `TestCaptureChildEnvironmentIsAllowlisted` (`OPENCODE_API_KEY` among the decoys), `TestCaptureSettingsTurnRetriesOff` (its provider and model lines) |
| AR37 | *(Amendment I)* Owner ruling, 2026-11-30: "Yes, fix all four in phase B (Recommended)"; the shipped configs (`internal/cli/service/defaults_mcremote.yaml`, embedded by `setup.go:42`, and `configs/config.example.yaml`, `config.mesh-grok.yaml`, `config.prod.example.yaml`) state gobble's minimum as 0.4.0 and its MCP transport "(http, as of 0.4.0)" | AD31: each states `Supported minimum: gobble 0.12.0`, worded as `docs/guides/config.md:117`, and "(http, as of 0.12.0)", which the 0.12.0 capture's `initialize` answers show (`mcpCapabilities` `{http: true}`) | `TestShippedConfigsStateGobblesMinimum` (~~`internal/provider/registered/configfiles_test.go`~~ *(2026-11-30, corrected: the test is in `internal/provider/registered/gobbleminimum_test.go`)*): every shipped config's stated minimum and transport note equal `gobble.KnownGoodVersion`; red on the 0.4.0 notes, plant: 0.4.0 back in one file |
| AR38 | *(Amendment I)* Owner ruling, 2026-11-30: "Delete it"; `internal/provider/gobble/testdata/wire/0.4.0/`, which no test reads since `KnownGoodVersion` is 0.12.0 | AD32: the directory is deleted; no test, doc or live record text names it, and the dated records that do stay as history | the gobble package's tests and `TestCommittedFixturesCarryNoIdentifiers` pass without it; a `git grep` finds the path only in dated records |

#### Open questions, 2026-11-29

**AQ1. A markdown plan's `path`, and the phone's `file` kind.** Options, recommended first:

1. **Show the content, ignore the path, and remove the `file` kind end to end:** `event.PlanKindFile` and `PlanURI`,
   `plan_uri` in `protocol-v1.md`, and the phone's file panel and `planUri` (`plan_document_panel.dart:31`,
   `chat_screen.dart:222`, `models.dart:2881`, `:3125`, `transcript_reducer.dart:1171`). Cost: Go, Dart and protocol-doc
   changes beyond `plans.go`, `event_test.go:188-206` and `identified_plans_test.dart` change, and the Flutter gates join
   the build. Nothing can produce the kind once the SDK cannot decode it, and keeping it is compatibility for no user.
2. **Show the content, ignore the path, change only `plans.go`:** the `file` kind, `plan_uri` and the phone's panel stay,
   now unreachable, and `protocol-v1.md` says no agent sends it. Cost: the smallest change, but dead wire and dead phone
   code stay.
3. **Show the content and carry the path** as `plan_uri` (`file://` plus the path) on the `markdown` event, and have the
   phone show it under the plan. Cost: new phone behaviour beyond the bump, which 0217 D5 says is a record of its own; the
   phone cannot open a file on the daemon's host (~~`protocol-v1.md:2354`~~ `docs/guides/protocol-v1.md:2354`).

*(2026-11-29, record pass 2: owner ruling, 2026-11-29: "Option 1: remove 'file' end to end now" (option text: "Go, protocol doc and phone panel drop 'file' in v0.27.0 (adds Flutter work to the pin bump)."). Scope as AD7, with AR5a and AR5b. The owner also chose "C: schema first" for the follow-on work in report 0250; that standard is a record of its own and does not widen this one.)*

**AQ2. v0.27.0 and R7.** Options, recommended first:

1. **Prepare v0.27.0 after R7 closes:** gobble v0.12.0 released, the live capture committed, the minimum raised, then the
   CHANGELOG section cut and the owner tags. Cost: the tag waits on gobble's release and one live run.
2. **Prepare v0.27.0 now, with R7 open:** the CHANGELOG states gobble 0.4.0 is still the supported minimum and that gobble
   0.4.0 to 0.6.x lose the structured rate-limit reading; R7 ships in the next tag. Cost: one release carries a known
   caveat, and a second tag follows soon.
3. **Prepare v0.27.0 now, and move R7 to its own record** that ships with whatever release follows it. Cost: as 2, plus a
   record split; R7's ruling is re-recorded there.

*(2026-11-29, record pass 2: owner ruling, 2026-11-29: "After gobble v0.12.0 + live capture (Recommended)" (option text: "Build the pin bump now; release prep, the minimum raise to 0.12.0 and the tag come after gobble v0.12.0 ships and the live capture passes."). AD8.)*

### Amendment B, 2026-11-29: key the cached staticcheck by platform; gobble v0.12.0 is out

The owner's ruling, relayed by the cross-repository coordinator, quoted exactly: "A 0249 amendment, landing with phase A
(Recommended)"; its option text: "Key the cached tool by OS and architecture; one row, test and plant; ships with the pin
bump."

**The finding.** Phase A's Linux preflight, run from this tree through `run-on-host --need linux --race`, failed at
`staticcheck` with `Exec format error: './bin/tools/staticcheck-v0.8.2-go1.27.4'` (PLAN, phase A pass 1). `Makefile:642-644`
named the cached build by staticcheck's version and the Go version only, so the darwin build this Mac left in the
gitignored `bin/tools/` (2026-11-18), copied with the tree, was taken as up to date on Linux and run there.

**Same class, audited.** Every tool the Makefiles and scripts cache or install: `bin/tools/staticcheck-*` is the only one
cached inside the tree. golangci-lint (`scripts/lint.py:38`, `GOLANGCI_LINT`, `PATH` or `GOPATH/bin`) and govulncheck
(`scripts/vulncheck.sh:31`, `PATH`) come from the host and are not copied. markdownlint runs through `npx`, from the
host's npm cache. `bin/mcremote` and `bin/mcrelay` are rebuilt every time, because `build` is phony (`Makefile:158`).
`GNUmakefile` and `make/ci-windows.mk` cache no tool.

* **AD11.** The cached staticcheck is named for the platform it is built for as well:
  `bin/tools/staticcheck-<version>-<go>-<HOST_GOOS>-<HOST_GOARCH>[.exe]`. `HOST_GOOS` and `HOST_GOARCH` are what its recipe
  already builds it for (`GOOS=$(HOST_GOOS) GOARCH=$(HOST_GOARCH)`, ~~`Makefile:651`~~ `Makefile:654` after this change, *(2026-11-29, pass 4: corrected)*); on every fleet host they equal
  `go env GOHOSTOS` and `GOHOSTARCH` (this Mac: darwin, arm64). A Windows build keeps its `.exe`. A new phony target,
  `print-staticcheck-bin`, prints the path for the test.

| Row | Input or state | Outcome | Test |
| --- | --- | --- | --- |
| AR16 | Owner ruling, 2026-11-29: "A 0249 amendment, landing with phase A (Recommended)"; a tree copied between hosts carries another platform's cached staticcheck | AD11: each platform's cache has its own name, so the copy builds its own; `.exe` on Windows only | `TestStaticcheckCacheIsKeyedByHostPlatform` (`internal/toolcache_test.go`, new; runs the real Makefile as `internal/identity_test.go` does): red on the old key, plant the old key |

**Audit finding, gobble v0.12.0.** gobble-cli `v0.12.0` is tagged and published on 2026-11-29 (peeled commit `c447458`,
its release CI green, 7 assets), and `acpext/v0.6.0` exists, so phase B's precondition (AD8; PLAN Deviation 2) is met.
gobble v0.12.0's `go.mod` requires acp-go-sdk2 v1.36.0 (`:15`), go-llmprovider-sdk v1.35.0 (`:16`) and acpext v0.6.0
(`:20`); the live capture records that acp-go-sdk2 version. The statements above that v0.12.0 is not yet tagged were
true when written and are kept.

### Amendment C, 2026-11-29: preflight fetches the phone's packages before formatting

The owner's ruling, relayed by the cross-repository coordinator, quoted exactly: "A 0249 row: preflight fetches packages
first (Recommended)"; its option text: "Preflight runs `flutter pub get` before `dart format`, as CI does; test and plant;
lands with phase A."

**The finding.** dotfiles record 0037 copies only tracked and untracked-unignored files, so `apps/mobile/.dart_tool/`
no longer travels. On that clean copy, phase A's Linux preflight failed at `dart format --set-exit-if-changed` with
"Formatted 232 files (49 changed)", after "Package resolution error when reading analysis_options.yaml …
package:flutter_lints/flutter.yaml" (PLAN Deviation 4). The preflight recipe runs `dart format` (`Makefile:483`) before
`flutter analyze` and `flutter test`, which resolve packages themselves. CI runs `flutter pub get` first (`ci.yml:398`),
then formats (`:418`). Without package resolution the formatter cannot read the project's settings or language version.

* **AD12.** `make preflight` runs `flutter pub get` in `apps/mobile` as its own step, immediately before `dart format`, in
  CI's order. `flutter pub get` may rewrite `pubspec.lock`, as `flutter analyze`'s implicit resolve already could in
  preflight. CI's lockfile reproducibility check (`ci.yml:400-413`, 0127-MADR D7 gate 1) stays in CI and is not added to
  preflight. Row AR17 in the state table above.

**A host fix, not a repository change.** The owner's ruling, quoted exactly: "I install v2.15.0 on the laptop over ssh
(Recommended)". The coordinator installed golangci-lint v2.15.0 on the Windows laptop ("golangci-lint has version 2.15.0
built with go1.27.4"), keeping the old binary beside it as `golangci-lint.v2.14.0.bak.exe`. No row: this repository's pin
(`scripts/lint.py`) did not change.

### Amendment D, 2026-11-29: a committed capture driver for gobble releases

The owner's ruling, relayed by the cross-repository coordinator, quoted exactly: "Commit the capture script, build-tagged (Recommended)"; its option text: "Rebuild 0179's capture as a committed test behind a `capture_gobble` build tag (never runs in CI), with a 0249 row and review; one paid capture (~37k input tokens); reusable for every future gobble release."

**The finding** (PLAN, phase B pass 1). `make live-gobble` cannot produce the fixture R7 needs. Its `TestLiveGobbleSession` records into a `t.TempDir()` that is removed when the test ends (`live_gobble_test.go:228-229`). It sends no `session/load` and has no no-credential phase. The 0.4.0 fixture came from a scratch driver that was never committed (`0179-PLAN-gobble-native-acp-provider.md:920-933`) and no longer exists.

* **AD13.** `internal/provider/gobble/capture_gobble_test.go`, behind `//go:build capture_gobble`, holds `TestCaptureGobbleRelease`. It runs 0179 P3's capture steps, as that PLAN records them, through `gobble.New` and `provider.Session`, in a scratch `HOME` and `GOBBLE_HOME`. That home's `settings.yaml` sets `opencode-zen`, `deepseek-v4.1-flash` and `compaction.keepRecentTokens: 1000`.
  * The model `opencode-zen/deepseek-v4.1-flash` is set by `session/set_config_option`, with thought level `low`.
  * `/model` and `/thinking`, then a turn reading `notes.txt`.
  * Rename and Fork while idle, then each again mid-turn.
  * A counting turn, three prose turns and `/compact`.
  * A close, then `session/load` of the same session on a new agent process.
  * A second phase with no key and an empty `GOBBLE_HOME`, where `Start` must fail `ErrACPAuthRequired`.

  `MCREMOTE_WIRE_CAPTURE_DIR` receives the frames, and the run logs the frame count and the capture host tag. `meta.json` and the redaction scan stay steps of the PLAN, as in 0179 P3.
* **AD14.** Without the tag the driver is neither compiled nor run, so `go test ./...`, the race suite, preflight and CI
  never run it. Once tracked, `make vet-tags` and `make lint` find its tag (`scripts/vet_build_tags.py:52-61` reads tags
  from `git ls-files`), so they compile, vet and lint it under `capture_gobble`. Nothing runs it but the command in its
  header.
* **AD15.** Tagged, it refuses to start unless `OPENCODE_API_KEY` is set (tested for presence only, never read out, printed or compared) and `MCREMOTE_WIRE_CAPTURE_DIR` names a directory.
* **AD16.** If gobble refuses the model switch, the driver stops before any prompt, as 0179 P3's rerun required after its first run reached a paid default.

### Amendment E, 2026-11-30: the capture driver's review (phase B pass 3)

The owner's ruling, relayed by the cross-repository coordinator, quoted exactly: "Pass 3: all eight (Recommended)"; its option text: "In-row fixes plus the key-in-frames check, the temp home under the redacted home, and a time limit; each with a test or plant; delta review; then the one paid capture." The driver's review blocked it before any paid run. Its eight findings are rows AR23 to AR30 above, decided as AD17 to AD24, each with an offline test and a plant. The reviewer's open question, whether macOS could hand gobble `/private/var/...` paths that escape redaction, is answered in the PLAN's pass 3 record.

### Amendment F, 2026-11-30: the capture driver's second review (phase B pass 4)

The owner's ruling, relayed by the cross-repository coordinator, quoted exactly: "Pass 4: all three plus the proxy scan (Recommended)"; its option text: "Scan on every exit path and quarantine on a hit; turn retries off in the capture's settings; stop on any errored turn; include proxy variables in the scan. Each with an offline test and plant; delta review; then the one paid capture." The pass-3 delta review blocked the driver before any paid run. Its findings are rows AR31 to AR34 above, decided as AD25 to AD28, each with an offline test and a plant.

### Amendment G, 2026-11-30: the capture runs on the free model

The owner's ruling, relayed by the cross-repository coordinator, quoted exactly: "Use the free model instead"; its option text: "One-constant change to `deepseek-v4.1-flash-free`, with review; 0179's earlier run hit a free-usage 429 on that model, so it may fail the same way." The paid capture ended at its first model call with HTTP 402, `limit` `credits` (PLAN, "Phase B, the paid capture"). AD29 is row AR35 above. gobble 0.12.0 lists the free id in its own model option: the scratch partial capture's `session/new` and `set_config_option` answers (frames 7 to 9) list `opencode-zen/deepseek-v4.1-flash-free` among 70 and 71 values. Neither gobble's source at `v0.12.0` nor go-llmprovider-sdk `v1.35.0` names it, because OpenCode Zen's list is fetched live.

### Amendment H, 2026-11-30: the capture runs on claude-haiku-5-5

The owner's rulings, relayed by the cross-repository coordinator, quoted exactly: "Use another provider whose key is set" (its option text: "A driver pass (model, allowlist, settings) with row, plant, review and a spend ruling; the fixture then comes from a different provider than 0.4.0's."), and then the spend ruling for one run: "claude / claude-haiku-5-5, ~$0.005 (Recommended)"; its option text: "First-party Anthropic API via ANTHROPIC_API_KEY; the SDK's cheap fast alias; 1M context." The free model's run ended at its first model call with HTTP 429 (PLAN, "Phase B, the free-model capture"). AD30 is row AR36 above. AD29's free-model constant is superseded; its row stays as written.

### Amendment I, 2026-11-30: the shipped configs follow the minimum, and the 0.4.0 fixture goes

The owner's rulings, relayed by the cross-repository coordinator, quoted exactly: "Yes, fix all four in phase B (Recommended)"; its option text: "A scope amendment: the minimum and the '(http, as of …)' notes move to 0.12.0 in defaults_mcremote.yaml and the three configs/*.yaml examples, plus a test that ties the embedded default's stated minimum to KnownGoodVersion (with a plant); delta review, then my gate." And, of the 0.4.0 fixture: "Delete it". The phase B code review passed 0249's rows and found these. AD31 and AD32 are rows AR37 and AR38 above.

* Plan: [0249-PLAN-move-the-sibling-library-pins-to-their-current-releases.md](0249-PLAN-move-the-sibling-library-pins-to-their-current-releases.md)
* Prior pin record: [0217-MADR-update-every-pin-to-its-current-release.md](0217-MADR-update-every-pin-to-its-current-release.md)
* The limit reading: [0243-MADR-show-exactly-which-usage-limit-an-agent-hit-and-when-it-lifts.md](0243-MADR-show-exactly-which-usage-limit-an-agent-hit-and-when-it-lifts.md)
* gobble's provider: [0179-MADR-gobble-native-acp-provider.md](0179-MADR-gobble-native-acp-provider.md)

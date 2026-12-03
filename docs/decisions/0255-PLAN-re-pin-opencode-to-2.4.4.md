---
status: complete
date: 2026-12-03
associated-madr: "0255-MADR-re-pin-opencode-to-2.4.4.md"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Implement re-pinning OpenCode to 2.4.4

Associated MADR: [0255-MADR-re-pin-opencode-to-2.4.4.md](0255-MADR-re-pin-opencode-to-2.4.4.md)

Written for option A with the recommended answers to Q1 to Q5, which the owner
gave on 2026-12-03 (the MADR's rulings R1 to R6). The MADR is `accepted` and
this plan is approved, quoted exactly: "Approve; build now (Recommended)",
option text "The 0254 builder builds 0255, then resumes 0254." `accepted` here
means approved and not started; it moves to `in-progress` at P0, after the
coordinator commits the records.

## Goal

`KnownGoodVersion` is 2.4.4, backed by a recording made at 2.4.4 by a
committed capture test, every test that read or imitated 2.2.3 checked
against it, and F2's label defect fixed. Every test below maps to one decided
row of the MADR's state table (P2 to P14, P18, P19). Then
[0254-PLAN-restore-or-retire-the-artifact-event.md](0254-PLAN-restore-or-retire-the-artifact-event.md)
resumes.

## Scope

In:

* `internal/provider/opencode/capture_opencode_test.go` (new, `capture_opencode`
  tag for the run; its offline tests untagged in
  `capture_opencode_offline_test.go`), modelled on
  `internal/provider/gobble/capture_gobble_test.go`.
* `internal/provider/opencode/testdata/capture/pixel.png` (a 1×1 PNG, shared
  with 0254's live pin).
* `internal/provider/opencode/testdata/wire/2.4.4/frames.jsonl` and
  `meta.json`.
* `internal/provider/opencode/version.go`; `version_test.go` (new,
  `TestKnownGoodVersionHasFixture`, `TestEngineVersionAtThePinLogsInfo`).
* `acp_frames_test.go`, `acp_spec_test.go` (read 2.4.4); `acp_auth_test.go`,
  `acp_catalog_test.go`, `acp_revert_test.go`, `acp_surfaces_test.go`,
  `control/control_test.go` (fake answers, AD7); the comments in `acp.go:53`,
  `commandtable.go:14`, `live_acp_auth_test.go:67`, `live_v2_gates_test.go:586`.
* `internal/provider/opencode/acp_catalog.go` (F2) and its test.
* `Makefile`: a `capture-opencode` target, as gobble's run is documented.
* Docs: `CHANGELOG.md`; a pointer in the capture test's header; 0214's MADR
  amendment A gets an annotation that the pin moved under this record.

Out: `MinVersion` (2.1.0) and the user docs that name it (P18); F3, F4, F9
(P15 to P17); the other providers' pins; 0254's work.

## Implementation Steps

Heavy runs: `pick-host`, then `run-on-host` or `run-heavy`, one per host at a
time; every Flutter run under a timeout. Plants on a scratch copy. Live and
capture runs: environment API keys only, free models, no key value printed.

### P0. Re-ground and pre-flight (no code)

1. Re-read every line the MADR cites at HEAD; record moves.
2. `opencode --version` on this Mac: `opencode v2.4.4`, else stop.
3. A no-prompt catalog listing in an isolated home (as 0214 P9 did): the free
   model is in 2.4.4's model option, else stop (P5).

Exit: the cites hold or are re-cited; the model is listed.

### P1. The capture test, offline first

1. Write `capture_opencode_offline_test.go`: `TestCaptureEnvironment` (P3),
   `TestCaptureRefusesWithoutAnEmptyDir` (P4), each red first on a stub.
2. Write `capture_opencode_test.go` (`capture_opencode` tag):
   `TestCaptureOpencodeRelease` runs AD2's five turns through the Spec, checks
   the version (P2), the model (P5) and each stop reason (P6), and leaves the
   frames in `$MCREMOTE_WIRE_CAPTURE_DIR/opencode/`.
3. Add `make capture-opencode`, which runs it with `-tags capture_opencode
   -count=1 -timeout 1800s` and refuses without the capture directory.

Exit: `go test ./internal/provider/opencode/ -run 'TestCapture'` (untagged)
passes; `go vet -tags capture_opencode ./internal/provider/opencode/`; plants
for P3 and P4 caught.

### P2. Record, scrub, re-pin

1. Run `make capture-opencode` once on this Mac, with
   `MCREMOTE_WIRE_CAPTURE_DIR` an empty scratch directory. A second failure of
   the same step stops the phase.
2. Scrub per AD4: wirecap's redaction, then the review; record the counts by
   placeholder. Copy to `testdata/wire/2.4.4/`, write `meta.json`.
3. `KnownGoodVersion = "2.4.4"`, the comment citing the recording and this
   record; `version_test.go` (P9, P10, P14).
4. Point `acp_frames_test.go` and `acp_spec_test.go` at 2.4.4 (P11); update the
   fake answers and comments (P12). A test that fails on the new recording is
   recorded with its F row; a failure no F row explains is a deviation.
5. `TestRecordingCoversTheScript` (P7).

Exit: `go test ./internal/provider/opencode/... ./internal/wirecap/` passes;
`TestCommittedFixturesCarryNoIdentifiers` passes (P8, plant: the account name
in a copy); plants for P7, P9, P10, P14 caught.

### P3. F2, docs, gates

1. `acpModelsFromOption` drops a leading `"<anything> / "` as well as
   `"<vendor>/"`; `TestModelLabelDropsEitherVendorPrefix` (P13), red first.
2. Docs: `CHANGELOG.md`; 0214 amendment A's annotation.
3. Gates: this Mac `run-heavy -- timeout -k 60 5400 make preflight`; Linux
   `run-on-host --need linux --race -- make preflight`; Windows `make
   ci-windows` on the laptop. The opencode live tests (`make live-opencode`)
   on this Mac, free model.
4. `make check-records`; markdownlint on scratch copies of the records.
5. One `code-reviewer` pass over P1 to P3.

Exit: no blocker; every row tested; plants caught. Then stage for the owner,
and 0254's P0 resumes after the commit (P19).

## Verification

* Rows P2 to P14: the tests named above, each seen failing on its plant,
  with the failure text in the execution record.
* P18: review of README, `docs/guides/config.md` and the example configs
  (they name 2.1.0).
* P19: 0254's PLAN records the commit that releases its gate.

## Rollout and Rollback

* Rollout: the daemon's version log reads "engine version" instead of the
  drift warning on 2.4.4 hosts; the picker's labels lose the provider prefix.
* Rollback: revert the phase commits. 2.2.3's recording is untouched, so the
  old constant and tests are restored whole.

## Execution record

Built from master `2075464e` on 2026-12-03. Nothing is staged or committed.

### P0, pass 1

* Cites re-read at HEAD; code unchanged since `9aad31d5`, every line as the MADR gives it.
* `opencode --version`: `opencode v2.4.4` on this Mac; also on the Linux host and the Windows laptop
  (`run-on-host … -- sh -c 'opencode --version'`, exit 0 each).
* No-prompt catalog probe (scratch script, isolated home, no credential): `agentInfo.version` 2.4.4,
  initialize `_meta` keys `steering`, 10 model options, the free model offered.

### P1, pass 1

* Red first, at HEAD with the new tests in place:
  `acp_catalog_test.go:58: [P13] option 0 = "OpenCode Zen / DeepSeek V4.1 Flash Free" in "opencode", want "DeepSeek V4.1 Flash Free" in "opencode"`;
  `capture_opencode_offline_test.go:393: [P7] open testdata/wire/2.4.4/frames.jsonl: no such file or directory`;
  `version_test.go:77: [P10] meta = {… Version:2.2.3 Source:MCREMOTE_WIRE_CAPTURE_DIR … Frames:53} …`.
  P2, P3, P4 and the scrub were written with their tests; their plants below are their failing evidence.
* `go vet` plain, `-tags capture_opencode`, and with `live_opencode` too: exit 0.

### P2, passes 1 and 2

* `KnownGoodVersion` moved to 2.4.4 before the capture, which records only the release the pin names.
* Capture pass 1 (`make capture-opencode`, this Mac, free model, no credential): all five turns ended
  `end_turn` (59.9 s); the post-run check then failed, `[P7] the recording lacks: no a thought chunk`,
  a decoding bug in `recordingCovers` (a chunk's `content` is one block, not a list). Fixed; the same
  142 frames pass `TestRecordingCoversTheScript`. These frames are the fixture.
* Capture pass 2, into a scratch directory only, to see the test green: `--- PASS:
  TestCaptureOpencodeRelease (33.15s)`, 118 frames. Not committed.
* Scrub and review (AD4), counts by placeholder: the account name replaced 5 times with `<user>` (the
  `ls -la` tool result); `/home/user` 26; account name, host names, real home path, `/Users/` paths,
  Windows user paths, email addresses, credential values: 0 each. The review script was seen failing
  on a planted copy (account name 2, home path 1, exit 1).
* Tests moved to 2.4.4 (AD6): line positions of initialize, session/new and set_config_option are
  unchanged (1, 2, 4); prompt results 4 → 5 (AD2's fifth turn); child_update frames 7; the child's id and
  title are the new recording's. Fake answers moved to 2.4.4 (AD7) in five files. Comments that name
  2.2.3 behaviour stay as dated history (`acp_auth_test.go:24, 184`, `acp.go:53`, `commandtable.go:14`,
  `live_acp_auth_test.go:67`, `live_v2_gates_test.go:586`).

### P3, pass 1 (incomplete)

* F2 fixed; `make pre-add-check` over the 12 Go files: clean. golangci-lint with `capture_opencode` and
  `live_opencode` on linux and darwin: 0 issues. `make check-records`, `make markdownlint-docs`: exit 0.
* Plants, go-shared `plant.py` at `e4deec5`, final run: `plants: 11 run, 11 caught, 0 not caught`.
  * P2 `[P2] "opencode v2.4.3\n" was accepted for 2.4.4`
  * P3 `[P3] OPENAI_API_KEY reached the engine's environment`
  * P4 `[P4] not empty: accepted "<tmp>/001"`
  * P7 `[P7] the recording lacks: no a tool_call_update with an image block`
  * P8, scrub made a no-op: `[P8] scrub = … ; want both replaced`; P8, an email address in the fixture:
    `fixtures_test.go:105: line 1: email address "planted.person@corp-mail.net"` (Deviation 3)
  * P9 `[P9] KnownGoodVersion is "2.4.3" but its recording is unreadable`
  * P10 `[P10] meta = {… Frames:141} with 142 frames on disk; want …`
  * P11 `acp_frames_test.go:195: the recording holds 4 prompt results, want 5`
  * P13 `[P13] option 0 = "OpenCode Zen / …" in "opencode", want "DeepSeek V4.1 Flash Free" in "opencode"`
  * P14 `[P14,P9] the recording's engine is not the Spec's pin: … engine version differs from known-good pin`
  * **Overlap, by design:** P9's plant (the constant) also fails `TestEngineVersionAtThePinLogsInfo`,
    whose failures are tagged `[P14,P9]`: the pin and its recording disagreeing is P9's case, as with
    0251's ruled overlaps ("Count it as caught by both rows by design, as with CG1"). P14's own plant
    moves only the Spec's pin (`KnownGoodVersion: MinVersion` in `acp.go`), which P9's test does not see.
* Gates: Windows `make ci-windows` and Linux `make preflight` (`run-on-host --need linux --race`) each
  failed on one test only, `internal/testexec`'s `TestNoTestResolvesABareBinaryName`:
  `capture_opencode_test.go:138: exec.Command("git") resolves a bare binary name from PATH` (Deviation 1).
  This Mac's `make preflight` was queued behind other sessions' runs and had not started.
* Code review (`code-reviewer`): FIX REQUIRED. Fixed in this pass: the session is now closed on every
  path; the scrub writes `frames.scrubbed.jsonl` instead of truncating the file wirecap may hold open;
  the `" / "` rule runs only when the `"<vendor>/"` prefix did not (a test case added); `recordingCovers`
  also requires an `execute` tool call; environment names compare case-insensitively, with TEMP and TMP;
  row tags corrected. Open: Deviations 1 to 3.
* Not done: `make live-opencode`; the three gates' re-runs; staging.

#### Deviation 1, 2026-12-03 (resolved, MADR Amendment A, D1): the capture runs git by its bare name

`TestNoTestResolvesABareBinaryName` (MADR 0147 D11) exempts only `live_*`-tagged files; the capture's
project setup calls `exec.Command("git", …)`. Owner decision pending.

*Resolved:* "Drop git from the capture project and re-capture once (Recommended)". The project is no
longer a git repository; files added to scope: none.

#### Deviation 2, 2026-12-03 (resolved, MADR Amendment A, D2): what the recording carries, and F3

* The model option lists 8 "Ollama / …" models served by the capturing Mac's local Ollama
  (`packages/core/src/plugin/provider/ollama.ts:48` at v2.4.4 probes `127.0.0.1:11434`); the 2.2.3
  recording also mentions Ollama twice.
* One thought chunk holds the model's own abbreviation of the project's macOS temporary path, with the
  first per-user segment under `/var/folders/` and the rest elided, split across chunks, so wirecap's
  per-frame replacement cannot match it.
* MADR F3 says an isolated home lists no skills; the recorded `available_commands_update` lists `init`,
  `review`, `goal`, `automation`, `compact`, `opencode`, `report` and `browser`.

Owner decision pending.

*Resolved:* "Re-capture with Ollama hidden, add a temp-path check (Recommended)". F3 amended in the
MADR; rows P20 and P21 added. Built:

* The isolated home's `opencode.json` is `{"disabled_providers":["ollama"]}`. Evidence, a no-prompt
  probe (scratch script) of three `session/new` answers 25 s apart, this Mac, 2026-12-03: without the
  file, Ollama options 0, 8, 8 (the first before discovery finished) and again 8, 8, 8; with it, 0, 0, 0.
  The owner's Ollama was not touched.
* `captureTraces` counts temporary paths and Ollama models; the capture fails and keeps nothing when
  any is found. Red on the old recording: `[P20] the recording holds a local Ollama model 32 time(s)`,
  `[P21] the recording holds a temporary path 3 time(s)`.

#### Deviation 3, 2026-12-03 (resolved, MADR Amendment A, D3): P8's plant

Row P8's plant, "plant the account name in a copy", is not caught by `TestCommittedFixturesCarryNoIdentifiers`,
which checks email addresses, Windows paths and this host's name only. Run instead: the scrub made a no-op
(caught by `TestCaptureScrubReplacesTheAccountName`, `[P8]`) and an email address in the fixture (caught by
the guard). Owner decision pending.

*Resolved:* "Accept those two breaks; amend the row (Recommended)". Row P8 amended in the MADR.

#### Deviation 4, 2026-12-03 (resolved, MADR Amendment B): the re-capture found a temporary path

The one re-capture the owner allowed (D1, D2: no git, Ollama hidden) ran all five turns `end_turn`
(28.9 s; scrub 4) and then failed its own check: `capture_opencode_test.go:228: [P21] the frames hold a
temporary path 2 time(s); the recording is not kept`. Both are in one child-session text chunk, "The
exact first line of", a backtick, then the project's real path under `/private/var/folders/` (its per-user
segments not repeated here), which the next chunk continues, so wirecap's per-frame replacement cannot
match it. No Ollama option was found. The committed recording is still pass 1's, which
`TestRecordingCarriesNoLocalTraces` now fails. Owner decision pending.

*Resolved:* "Run the capture in a fixed neutral path (e.g. /tmp/mcremote-opencode-capture); check flags
only identifying temp paths (Recommended)". Rows P21 (amended) and P22 in the MADR. Built: the home is
`/tmp/mcremote-opencode-capture`, refused when it exists, made by the capture with the engine's `TMPDIR`
inside it, and removed at its end; `/tmp/` is flagged unless it is that home or a piece of its name that
ends its JSON string.

### P2, pass 3: the re-capture in the fixed home

* `make capture-opencode`, this Mac, free model, no credential, Ollama hidden, no git: `--- PASS:
  TestCaptureOpencodeRelease (33.05s)`; five turns `end_turn`; scrub 4; 131 frames; the fixed home was
  gone afterwards (`ls`: no such file). This recording replaces pass 1's as the fixture.
* Review (AD4) of the new recording: account name, host names, real home path, `/Users/` paths,
  Windows user paths, email addresses, credential values 0 each; `<user>` 4, `/home/user` 24; no
  Ollama mention; `captureTraces` clean.
* Re-pointed: child_update frames 7 → 10 (four arrive after the subagent's turn, F10); session id and the
  child's id from the new recording; the child's title is unchanged ("Read first line of README").
  `meta.json`: 131 frames, the fixed home in `redacted`.
* Plants, `plant.py` at `e4deec5`, on the final tree: `plants: 17 run, 17 caught, 0 not caught` (the
  14 above, re-anchored, plus P20's two and P21's three); P22's, after its retag:
  `CAUGHT p22-existing-home [P22]: … an existing /tmp/mcremote-opencode-capture was accepted`. New
  failure lines: P20 `[P20] the recording holds a local Ollama model 1 time(s)` and `[P20] the capture's
  opencode.json disables [olla], not ollama`; P21 `[P21] the recording holds a temporary path 1
  time(s)` (a `/private/var/folders/` piece, and another `/tmp/x`, each planted) and `[P21] a temporary
  path missed in {"text":"/private/tmp/mcremote-opencode-capturex/y"}`.
* `make pre-add-check` over the 12 Go files: clean. golangci-lint with `capture_opencode` and
  `live_opencode` on linux and windows: 0 issues. `internal/testexec`: ok.

### P3, pass 2

* Delta code review (`code-reviewer`): FIX REQUIRED, no Critical. Fixed: the header and the Makefile
  name `frames.scrubbed.jsonl` as the fixture and say `frames.jsonl` is raw; the home is made by one
  `os.Mkdir` (`captureMakeHome`), which refuses any existing entry, a symlink included, with its removal
  registered at once; the home's name followed by punctuation (a backtick, a period) is the home.
  `TestCaptureRefusesAnExistingHome` now runs on real paths, a symlink among them. Not changed, as the
  review's open questions: a path split right after `/tmp/` or inside `/var/fo…` passes `captureTraces`
  (the AD4 review covers split pieces, and the fixed home leaves only its own name to echo); the Windows
  patterns are case-sensitive (the capture runs on macOS only).
* Plants re-run: `plants: 17 run, 17 caught, 0 not caught`; P22's plant is now `os.MkdirAll` for
  `os.Mkdir` (`[P22] an existing home was accepted`).
* `make pre-add-check` on the two capture files: clean; golangci-lint with the capture tag: 0 issues.
* `make live-opencode`, this Mac, free model, no credential: 2 failures, both of the installed 2.4.4
  engine, not of this change (the live helpers drive `opencode` directly): Deviation 5.
* Gates: Windows `make ci-windows` passed on the tree before this pass (`ci-windows-local: ALL SELECTED
  CHECKS PASSED`) and was re-run on the final tree; Linux `make preflight` and this Mac's fresh
  `make preflight` are recorded with their results below.

#### Deviation 5, 2026-12-03 (resolved, MADR Amendment C): two live pins fail on OpenCode 2.4.4

* `TestLiveV2IntegrationsWaitForActivation`: `live_acp_auth_test.go:78: the list is empty:
  {"location":{"directory":"<the test's temporary home>/warm"},"data":[]}`. 2.2.3 listed integrations once
  plugins had activated in a location; 2.4.4 answered an empty list. `acp_auth.go` reads that list first
  for every auth operation (`live_acp_auth_test.go:57-69`).
* `TestLiveV2ServeStdioLease`: `live_v2_gates_test.go:573: SIGTERM: exit 143, want 130`. 2.4.4's
  `serve --stdio` exits 143 on SIGTERM where 2.2.3 exited 130.

Both live tests pin 2.2.3 behaviour that 0255's MADR does not list among F1 to F11. Owner decision pending.

*Resolved:* "Probe first (race or real change?), then fix both inside 0255 (Recommended)". Facts F12
and F13, rows P23 to P25, in the MADR. Files added to scope: `acp_auth.go`, `acp_auth_test.go`,
`live_acp_auth_test.go`, `live_v2_gates_test.go`.

### P3, pass 3: the probe, the sign-in fix, the live pins

* Probe (scratch script, `opencode serve --stdio`, isolated home, no credential), two new locations,
  samples at 0, 2, 5, 10, 20 and 40 s: list `n=0` at 0 s, `n=335` from 2 s on, in both; `integration.get`
  404 then 200 in the first, 200 in the second. A change, not noise: 2.4.4's list no longer waits for
  activation (F12, `packages/server/src/handlers/integration.ts:53-56`, commit `bcaf561d94`).
* Sign-in, red first on the fake engine with two empty lists before activation:
  `acp_auth_test.go:257: [P23] set right after the control plane starts: opencode has no provider "vendor"`,
  and the same for status ("status lists no vendor") and the catalog ("the catalog lists no vendor").
  So on 2.4.4 a phone sign-in made in the first seconds after the control plane starts in a location
  failed, and the provider list was empty; later it worked. Fixed: `list` reads an empty list again
  every 250 ms for up to 10 s. Green.
* Live pins re-pinned: `TestLiveV2ServeStdioLease` wants 143 (F13); `TestLiveV2IntegrationsWaitForActivation`
  reads the list until it fills. Run on 2.4.4: `--- PASS` both, "the list filled on read 2".
* Plants: `plants: 18 run, 18 caught, 0 not caught`, P23's `[P23] set right after the control plane
  starts: opencode has no provider "vendor"` among them. `make pre-add-check` on the four files: clean.
* `make live-opencode` on that tree: `ok … 76.074s`, every live test passing (11 `TestLiveV2…`).
* Delta review (`code-reviewer`): FIX REQUIRED, no Critical. The 10 s counted from the request, and the
  first list can start the control plane, so a cold start could use them up. Fixed: the 10 s count from
  the first empty answer; the settle time is a field tests shorten. Red first, with the field honoured
  and the clock unchanged: `acp_auth_test.go:279: [P23] a sign-in after a slow cold start: opencode has
  no provider "vendor"`. New subtests: a slow cold start, and a list that stays empty (the empty list
  stands, "no provider", after re-reads). Also fixed: a loose list in the CHANGELOG, a broken comment.
  Not changed: an operator config that leaves the list empty for good costs every auth operation 10 s;
  remembering an activation is a follow-up (MADR row P23).
* Plants: `plants: 19 run, 19 caught, 0 not caught`, with `p23-settle-from-the-request` (the clock back
  at the request): `[P23] a sign-in after a slow cold start: opencode has no provider "vendor"`.
  `make pre-add-check` on the three files: clean; `go test -race -run TestACPAuth -count=3`: ok.

### Gates on the final tree, and the commit

* `make live-opencode`, this Mac: `ok … 73.345s`, 11 `TestLiveV2…` passing.
* Windows `make ci-windows` (laptop, `run-on-host`): exit 0, "ALL SELECTED CHECKS PASSED".
* Linux `make preflight` (`run-on-host --need linux --race`): exit 0, "preflight passed".
* This Mac, `run-heavy -- timeout -k 60 5400 make preflight`: exit 0 twice ("preflight passed", 530 s
  and 349 s), both started after the last change.
* Committed and pushed by the coordinator: master `ebbd3a8f`, after its clean-clone gate
  (check-records, test-scripts, preflight with 1,837 Flutter tests, the home-path guard, and
  `TestCommittedFixturesCarryNoIdentifiers`).

Every decided row is tested and its plant caught (P5, P6 and P12 have no plant, as the MADR says; P24
and P25 were seen failing on 2.4.4 before their re-pin); P18's review: the README, `docs/guides/config.md`
and the example configs still name the floor 2.1.0. P19: 0254's PLAN records `ebbd3a8f` as the commit
that releases its gate. This plan is complete.

---
status: accepted
date: 2026-12-03
decision-makers: Project Owner
consulted: "0214-MADR-run-opencode-v2-over-acp-with-a-lease-bound-http-control-plane.md (amendment A, A1) and its PLAN's P2 Deviation 2 (G1's capture); 0226-MADR-re-pin-the-agent-clis-to-the-installed-releases.md (the re-pin precedent); 0254-MADR-restore-or-retire-the-artifact-event.md Amendment C; this repository at 9aad31d5 (master), read-only; OpenCode's source (anomalyco/opencode) at tags v2.2.3 (082ac6281f) and v2.4.4 (5b84793fac), read-only; `opencode --version` on the three fleet hosts, 2026-12-03"
informed: "the cross-repository coordinator; the 0254 builder, whose P0 waits for this record"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Re-pin OpenCode to 2.4.4

Plan: [0255-PLAN-re-pin-opencode-to-2.4.4.md](0255-PLAN-re-pin-opencode-to-2.4.4.md).

## Context and Problem Statement

[0254-PLAN-restore-or-retire-the-artifact-event.md](0254-PLAN-restore-or-retire-the-artifact-event.md)
P0 found that no fleet host still runs OpenCode 2.2.3, the provider's
`KnownGoodVersion`. The owner upgraded every host to 2.4.4 and ruled that
0254 probes and pins against 2.4.4. The 0254 drafter judged the constant could
stay at 2.2.3; the owner ruled otherwise, quoted exactly: **"Move it under its
own record before 0254 continues"**. This is that record. 0254 waits until it
commits.

The pin is evidence, not a gate. `KnownGoodVersion` names the release whose
wire shapes were recorded and checked; a different engine only logs a warning
(`internal/provider/acpagent/version.go:41-55`). Moving it honestly means
recording 2.4.4's frames, re-checking every test that reads 2.2.3's, and
handling what changed in between.

### Where 2.2.3 is pinned today, at `9aad31d5`

A repository-wide `git grep -F '2.2.3'`, outside `docs/decisions`,
`docs/reports`, `*.jsonl`, `go.sum` and the Flutter lockfile, finds 31 lines in
17 files. Classified:

| Kind | Place | What it says |
| :--- | :--- | :--- |
| the pin | `internal/provider/opencode/version.go:8-10` | `KnownGoodVersion = "2.2.3"`, citing G1's recording |
| the pin's use | `internal/provider/opencode/acp.go:88` | the Spec's `KnownGoodVersion`, which `acpagent/version.go:41-55` compares at initialize |
| the recording | `internal/provider/opencode/testdata/wire/2.2.3/frames.jsonl` (53 frames), `meta.json:3` | G1, run 3 (0214 PLAN P2 Deviation 2): four turns on the free model |
| tests reading the recording | `acp_frames_test.go:5, 55`; `acp_spec_test.go:4, 92, 147, 150-151, 157-158` | open `testdata/wire/2.2.3/frames.jsonl`; assert G1's initialize names 2.2.3 |
| tests with hand-written 2.2.3 answers | `acp_auth_test.go:24, 184, 518`; `acp_catalog_test.go:114`; `acp_revert_test.go:359`; `acp_surfaces_test.go:401`; `control/control_test.go:147, 306-307, 826` | a fake engine's `initialize` or `/api/info` answer naming 2.2.3, and comments on 2.2.3 behaviour |
| comments | `acp.go:53`; `commandtable.go:14`; `live_acp_auth_test.go:67`; `live_v2_gates_test.go:586` | describe what 2.2.3 did |
| not a pin | `internal/cli/doctor_engines_test.go:90, 127`; `acpagent/version_test.go:115`; `acpagent/testdata/vendor/meta.json:5` | sample version strings and a hand-written fixture's provenance note |
| not a pin | `docs/README.md:436` | the title of `0220-REPORT-opencode-v2-parity-assessment.md` |

No user-facing document names 2.2.3: the README, `docs/guides/config.md:150`
and the three example configs name the floor, `MinVersion` 2.1.0, which does
not move. No opencode test ties the recording's directory to the constant,
as `codex/version_test.go:51-88` and `grok/version_test.go:18-50` do for
theirs.

### How 2.2.3 was recorded

G1 ran on 2026-11-01 from a scratch-only harness (`g1/zz_g1capture_test.go`
in a scratch copy of the tree, then removed), driving `opencode acp` through
`acpagent` with `MCREMOTE_WIRE_CAPTURE_DIR` set, so `internal/wirecap` wrote
every frame and replaced the isolated home with `/home/user`. Run 3 set the
free model `opencode/deepseek-v4.1-flash-free` with `session/set_config_option`
and ran four turns: text and thinking, `ls -la`, the question tool (one
`elicitation/create`, answered), and a task subagent (seven
`opencode/session/child_update` notifications). The operator's account name
appeared in 7 places (the shell's startup errors and the `ls` listing) and was
replaced by hand with `<user>` (0214 PLAN, P3 C6).
`internal/wirecap/fixtures_test.go:65` (`TestCommittedFixturesCarryNoIdentifiers`)
guards every committed `testdata/wire/*/frames.jsonl`. The harness itself was
not kept, so nothing in the tree can re-run it. gobble's capture is the
committed precedent: `internal/provider/gobble/capture_gobble_test.go`, behind
the `capture_gobble` tag, run only on the owner's word.

### What changed in the ACP layer, 2.2.3 to 2.4.4

`git diff v2.2.3 v2.4.4 -- packages/cli/src/acp/` touches 14 files (+477,
-110; commits from `9c68159b92` to `0af090a73d`). `tool.ts`, the image path
0254 restores, is byte-identical. What a recording at 2.4.4 will show
differently, and what it means for Magic:

| # | Change (v2.4.4 file:line) | Effect on Magic |
| :--- | :--- | :--- |
| F1 | `initialize` adds `_meta: {steering: {supported: true}}` (`service.ts:153`); `agentInfo.version` is 2.4.4 | none; the version check reads `agentInfo.version` |
| F2 | the model option's display name is `"<provider name> / <model name>"` (`config-option.ts:36`), not `"<providerID>/<model name>"` (v2.2.3 `:34`) | **a defect**: `acpModelsFromOption` strips only `"<vendor>/"` (`internal/provider/opencode/acp_catalog.go:26-33`), so the phone's picker would label models "OpenCode Zen / …" inside the vendor group |
| F3 | `available_commands_update` also lists skills that no command claims (`config-option.ts:77`) | the phone shows them as agent commands; ~~an isolated home has none~~ an isolated home is not empty of them: the 2.4.4 recording lists `init`, `review`, `goal`, `automation`, `compact`, `opencode`, `report` and `browser` (Amendment A) |
| F4 | `session/close` deletes a session that was never prompted (`service.ts:252`) | `acpagent` sends `session/close` at teardown (`acpagent/session.go:1432-1449`), so an unprompted Magic session is gone from the engine afterwards |
| F5 | a rename now arrives as `session_info_update` with `title` (`sessions.ts:85`) | already handled; `acpagent` reads `session_info_update` |
| F6 | a permission request drops `allow_always` when the engine cannot save it (`permission.ts:70`) | `acpagent`'s auto-allow takes `allow_once` first (`acpagent/session.go:2808`); no change |
| F7 | `usage_update.cost` includes subagents' spend (`turn.ts:393`) | the number grows; the field is unchanged |
| F8 | error `data` may carry `status`, `retryAfterMs` (`error.ts:52`) and `directory` (`:10`) | ignored fields; no change |
| F9 | a new `_session/steering` request (`agent.ts:122`) | Magic does not call it; out of scope |
| F10 | background shells and children: a turn woken by a background shell streams; a child's updates are projected only for the turn that started it (`translate.ts:150, 400`) | can add frames after a turn ends; the capture records whatever arrives |
| F11 | an `execute` tool's completed update carries no rebuilt diffs (`permission.ts:91`); an added file's preview keeps its text as given | fewer `diff` blocks; no change |

## Decision Drivers

* A pin is a claim that the recorded shapes were checked at that release
  (`scripts/capture-wire/main.go:5-7`): it moves with a recording, never alone.
* The owner's ruling: move the constant before 0254 continues.
* Environment API keys only and free models for every live run; no key value
  is ever printed.
* A capture that cannot be re-run leaves the next re-pin where this one starts.
* The precedent of 0226: each re-pin gets its own capture, keeps the old one
  as history, and fixes in the same record what the new release breaks.

## Considered Options

* **A. Re-pin with a committed capture test.** A `capture_opencode`-tagged
  test, modelled on gobble's, re-runs G1's script plus an image turn against
  the installed OpenCode, writes `testdata/wire/2.4.4/`, and the constant, the
  tests and F2 follow.
* **B. Re-pin with a scratch harness, as G1 was.** The same script from a
  harness that is not committed.
* **C. Move the constant only.** Change `KnownGoodVersion` and the comments;
  no new recording.

## Decision Outcome

Chosen option: **"A. Re-pin with a committed capture test"**, because it is the
only option that leaves the evidence re-producible, it feeds 0254 a real 2.4.4
image frame, and it finds F2-like changes by recording rather than by reading.
C is what `capture-wire`'s comment calls "a claim that nothing changed"; B
repeats the gap G1 left. The owner chose it on 2026-12-03 (R1 below); B and C
stay as considered options, not chosen.

### Owner rulings, 2026-12-03

Relayed by the coordinator, each quoted exactly with its option text.

| # | Question | Ruling | Option text | Effect |
| :--- | :--- | :--- | :--- | :--- |
| R1 | Q1, how the recording is made | "A committed capture test, like gobble's (Recommended)" | "Re-runnable for the next version; env API keys, free model, scrubbed and identifier-checked." | option A; AD1, AD4 |
| R2 | Q2, what the script covers | "The four standard turns plus an image-reading turn (Recommended)" | "Also gives 0254 a real captured artifact frame." | AD2; row P7 |
| R3 | Q3, F2 | "Fix the label parsing in 0255 (Recommended)" | "A row, test and plant; the picker stays clean." | AD8; row P13 |
| R4 | Q4, the old recording | "Keep it as history; move the tests to 2.4.4 (Recommended)" | "As kilo, codex and grok did." | AD3, AD6; row P11 |
| R5 | Q5, F4 | "A follow-up record to decide it (Recommended)" | "0255 records the behaviour; no change now." | row P15 out of scope; follow-up below |
| R6 | the PLAN | "Approve; build now (Recommended)" | "The 0254 builder builds 0255, then resumes 0254." | the PLAN is approved; row P19 |

### Decisions inside option A

* **AD1. The capture.** `internal/provider/opencode/capture_opencode_test.go`
  behind the `capture_opencode` build tag, like
  `gobble/capture_gobble_test.go`. It runs only when
  `MCREMOTE_WIRE_CAPTURE_DIR` names an empty directory, in the isolated home
  `newV2Home` builds (credential-shaped variables removed;
  `MCREMOTE_LIVE_OPENCODE_CREDENTIAL` may keep one, unset by default), through
  the provider's Spec, so `acpagent` and `wirecap` see every frame. The binary
  is `opencode` on `PATH`, or the path `MCREMOTE_CAPTURE_OPENCODE_BIN` names,
  as gobble's capture allows. Model:
  `opencode/deepseek-v4.1-flash-free` unless `MCREMOTE_LIVE_OPENCODE_MODEL`
  names another free one.
* **AD2. The script.** G1's four turns in order (text and thinking; `ls -la`;
  the question tool, answered; a task subagent), then a fifth: the `read` tool
  on a committed 1×1 PNG (0254's fixture). Each turn must end `end_turn`.
* **AD3. The fixture.** `testdata/wire/2.4.4/frames.jsonl` and a `meta.json`
  in 2.2.3's shape (provider, version, kind, source naming the capture test,
  `captured_at`, `capture_host` from wirecap's key, frame count, `redacted`,
  `note`). `testdata/wire/2.2.3/` stays as history, as kilo's, codex's and
  grok's older captures do.
* **AD4. The scrub.** wirecap's own redaction, then a review of every frame
  for the operator's account name, the hostnames and home paths, replaced
  with `<user>`, `/home/<user>` or removed; then
  `TestCommittedFixturesCarryNoIdentifiers`. The review is recorded as counts
  by placeholder, never quoting a value.
* **AD5. The constant.** `KnownGoodVersion = "2.4.4"`, its comment citing the
  new recording and this record. A new `TestKnownGoodVersionHasFixture` holds
  the constant, the directory and the recording's `initialize` answer equal,
  as codex's and grok's tests do.
* **AD6. Tests that read the recording** (`acp_frames_test.go`,
  `acp_spec_test.go`) read `testdata/wire/2.4.4/frames.jsonl`. A test whose
  frame the new recording lacks fails and is a deviation, never a skip.
* **AD7. Hand-written fake answers** naming 2.2.3 (`acp_auth_test.go`,
  `acp_catalog_test.go`, `acp_revert_test.go`, `acp_surfaces_test.go`,
  `control/control_test.go`) name 2.4.4 where they stand for the current
  engine. Comments that describe a 2.2.3 behaviour are re-checked against
  2.4.4's source and either re-dated or kept as history with their version.
* **AD8. F2, the model label.** `acpModelsFromOption` drops a leading
  `"<anything> / "` as well as `"<vendor>/"`, so the label is the model's name
  under either release. In this record (R3).
* **AD9. 0254's gate.** This record's last phase commits; then 0254's P0
  resumes, and its live pin and probe run against the new pin.

### Consequences

* Good, because the pin cites a recording at the release every host runs.
* Good, because the capture can be re-run at the next release.
* Good, because F2 is fixed before a phone shows it.
* Neutral, because 2.2.3's recording stays and costs 180 KB.
* Bad, because a free-model run can fail on quota or on a model leaving the
  catalog; the PLAN stops on either.
* Bad, because 0254 waits for it.

### Confirmation

* Every decided row below passes its test, each new test seen failing on its
  plant on a scratch copy.
* The capture ran once on this Mac against 2.4.4, the scrub is recorded, and
  `TestCommittedFixturesCarryNoIdentifiers` passes.
* `make preflight` passes on this Mac, the Linux host and `make ci-windows`
  on the Windows laptop; the opencode live tests pass on this Mac.

### State table

Status: `decided`, `out of scope`, or `open`.

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| P1 | the owner's ruling on 0254's R6 | the constant moves under this record, before 0254 continues | — | — | decided (owner, 2026-12-03) |
| P2 | `opencode --version` on the host that captures | `opencode v2.4.4`, else the capture refuses to start | `TestCaptureOpencodeRelease` (capture tag) | point `MCREMOTE_CAPTURE_OPENCODE_BIN` at a stub printing 2.4.3 | decided |
| P3 | the capture's environment | the isolated home; every credential-shaped variable removed but the one `MCREMOTE_LIVE_OPENCODE_CREDENTIAL` names; no key value logged | `TestCaptureEnvironment` (offline, like gobble's) | keep `OPENAI_API_KEY` | decided |
| P4 | `MCREMOTE_WIRE_CAPTURE_DIR` unset, blank, or not empty | refused before opencode starts | `TestCaptureRefusesWithoutAnEmptyDir` (offline) | accept a non-empty dir | decided |
| P5 | the free model is not in 2.4.4's model option | the capture stops naming the model; the PLAN stops | `TestCaptureOpencodeRelease` | — | decided |
| P6 | a turn ends other than `end_turn`, or the quota answers `-32603` | the capture fails; nothing is written as a fixture | `TestCaptureOpencodeRelease` | — | decided |
| P7 | the recording's contents | five turns' frames: G1's four plus the image turn, including one `tool_call_update` with an `image` block | `TestRecordingCoversTheScript` (offline, reads the fixture) | delete the image frame on a copy | decided |
| P8 | identifiers in the recording | none: `TestCommittedFixturesCarryNoIdentifiers` passes; the review's counts are in the PLAN | `TestCommittedFixturesCarryNoIdentifiers` (existing); `TestCaptureScrubReplacesTheAccountName` (new) | ~~plant the account name in a copy~~ the scrub made a no-op; an email address in a copy of the fixture (Amendment A, D3) | decided |
| P9 | `KnownGoodVersion`, the fixture directory and the recording's `initialize` version | all 2.4.4 | `TestKnownGoodVersionHasFixture` (new) | set the constant to 2.4.3 | decided |
| P10 | `meta.json` | names 2.4.4, the frame count on disk and the capture test | `TestKnownGoodVersionHasFixture` | off-by-one frame count | decided |
| P11 | `acp_frames_test.go`, `acp_spec_test.go` on the new recording | pass; each change of expectation cited to an F row | the files' existing tests | point them back at 2.2.3 with 2.4.4 expectations | decided |
| P12 | hand-written fake answers (AD7) | name 2.4.4 where they stand for the current engine | the files' existing tests | — | decided |
| P13 | the model option's names at 2.4.4 (F2) | the label is the model's name, under the vendor group, for both name forms | `TestModelLabelDropsEitherVendorPrefix` (new) | remove the new prefix rule | decided (R3) |
| P14 | the engine logs at initialize on 2.4.4 | the info line "engine version", no warning | `TestEngineVersionAtThePinLogsInfo` (new, offline, the recording's initialize) | pin 2.4.3 | decided |
| P15 | an unprompted session closed (F4) | the engine removes it; recorded here, no change now | — | — | ~~open (Q5)~~ out of scope: a follow-up record decides Magic's behaviour (R5) |
| P16 | skills in `available_commands_update` (F3) | forwarded like any agent command | covered by the existing command tests | — | out of scope: no change to Magic |
| P17 | `_session/steering` (F9) | not used | — | — | out of scope: Magic has no steering feature |
| P18 | user docs | unchanged: they name the floor 2.1.0, not the pin | review | — | decided |
| P19 | 0254 | resumes at P0 after this record's last commit; its pin runs against `KnownGoodVersion` 2.4.4 | 0254's own rows | — | decided |

## Pros and Cons of the Options

### A. Re-pin with a committed capture test

* Good, because the evidence can be re-made by anyone with the tag.
* Good, because it records an image frame for 0254.
* Bad, because one more tagged test file to keep current.

### B. Re-pin with a scratch harness

* Good, because nothing new is committed but the fixture.
* Bad, because the next re-pin starts from nothing again, as this one does.

### C. Move the constant only

* Good, because it is a one-line change.
* Bad, because the pin would cite a 2.2.3 recording, and F2 would reach the
  phone unnoticed.

## More Information

### Missing-cases review (the drafter's own pass, 2026-12-03)

Checked: the host's version (P2); credentials and their absence (P3); the
capture directory's states (P4); the free model leaving the catalog (P5);
quota and failed turns (P6); the script's coverage (P7); identifiers (P8); the
constant, directory and recording agreeing (P9, P10); every test that reads or
imitates 2.2.3 (P11, P12); the label change (P13); the version log (P14); the
close behaviour (P15); skills and steering (P16, P17); docs (P18); 0254
(P19). Windows and Linux do not capture: the recording is made once, on this
Mac, and the other hosts run the offline tests over it. A capture interrupted
mid-run leaves a partial directory that P4 refuses to reuse. ~~One row is open
(P15).~~ No row is open: P15 became a follow-up (R5).

### Owner decisions as put (ruled 2026-12-03)

Each had three options, the recommended one first. The owner took the
recommended option each time; the rulings are rows R1 to R6 under Decision
Outcome.

* **Q1. How the recording is made.**
  1. *A committed `capture_opencode` test, like gobble's (recommended).* Cost:
     one tagged test file and its offline tests.
  2. *A scratch harness, as G1.* Cost: nothing kept; the next re-pin repeats
     the work.
  3. *Turn capture on during the existing live tests.* Cost: a mixed
     recording of whatever those tests do, with no script.
* **Q2. What the script covers.**
  1. *G1's four turns plus an image `read` turn (recommended).* Cost: one
     more free-model turn; 0254's corpus case can cite a capture.
  2. *G1's four turns only.* Cost: 0254 keeps an `input`-provenance frame.
  3. *Also a rename and a steering request.* Cost: two more turns, for F5 and
     F9, which Magic does not act on.
* **Q3. F2, the model label.**
  1. *Fix `acpModelsFromOption` in this record (recommended).* Cost: one rule
     and one test.
  2. *Leave labels as 2.4.4 sends them.* Cost: the picker shows "OpenCode Zen
     / …" under the vendor's own heading.
  3. *A separate record.* Cost: the pin moves with a known phone defect.
* **Q4. The old recording.**
  1. *Keep `testdata/wire/2.2.3/` as history; tests move to 2.4.4
     (recommended).* Cost: 180 KB kept.
  2. *Delete it.* Cost: the history of what 2.2.3 sent goes.
  3. *Keep the tests on 2.2.3 and use 2.4.4 only for the pin test.* Cost: the
     tests check a release no host runs.
* **Q5. F4, unprompted sessions removed on close (row P15).**
  1. *Note it as a follow-up record; pin nothing now (recommended).* Cost:
     how Magic's session list treats such a session stays unverified.
  2. *Add a live pin of the removal in this record.* Cost: one more live test,
     and the follow-up still decides Magic's behaviour.
  3. *Stop sending `session/close` for unprompted sessions.* Cost: a change to
     `acpagent` for every ACP agent, on one agent's behaviour.

### Follow-ups, out of scope

* F4's effect on Magic's session list (row P15, R5): OpenCode 2.4.4 deletes a
  never-prompted session on `session/close` (`service.ts:252`), and
  `acpagent` sends `session/close` at teardown
  (`acpagent/session.go:1432-1449`). A record of its own decides what Magic
  does about it.
* Steering (F9), if Magic ever offers it.

### Amendment A, 2026-12-03: the capture's project, local traces, and P8's plant (PLAN Deviations 1 to 3)

The owner's rulings, quoted exactly with their option text:

| # | Ruling | Option text | Effect |
| :--- | :--- | :--- | :--- |
| D1 | "Drop git from the capture project and re-capture once (Recommended)" | "Nothing in the script needs git; ~40 s of free-model turns; the fixture changes once." | the capture's project is not a git repository; the repository guard `TestNoTestResolvesABareBinaryName` passes |
| D2 | "Re-capture with Ollama hidden, add a temp-path check (Recommended)" | "Done in the same re-capture as the git fix; ~1 h; your local model list stays out of the repo." | rows P20 and P21 |
| D3 | "Accept those two breaks; amend the row (Recommended)" | "One row edit." | row P8's plant, as struck and amended above |

F3's statement that an isolated home lists no skills is corrected above: the recording lists eight
commands. Magic is unchanged by it (row P16).

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| P20 | the capturing host runs a local Ollama | the isolated home's `opencode.json` sets `disabled_providers: ["ollama"]` (a `provider.use` deny policy, `packages/core/src/config/normalize.ts:464-471` at v2.4.4); a no-prompt probe on 2026-12-03 saw 8 Ollama options without it and 0 with it, across three samples 25 s apart; the owner's Ollama is not touched. A recording that still lists one is not kept | `TestRecordingCarriesNoLocalTraces`, `TestCaptureTracesFindsLocalPaths`, `TestCaptureConfigHidesOllama` (new); the capture | an Ollama option in a copy of the fixture; the config disabling another provider | decided |
| P21 | a frame holds a temporary path (~~`/var/folders/`, `/tmp/`, `/private/var/`, a Windows `AppData\Local\Temp` or `%TEMP%`~~ as amended by Amendment B), whole or split across chunks | the capture fails and keeps no recording; the committed recording holds none | `TestRecordingCarriesNoLocalTraces`, `TestCaptureTracesFindsLocalPaths` (new); the capture | a `/var/folders/` fragment in a copy of the fixture | decided |

### Amendment B, 2026-12-03: a fixed neutral capture home (PLAN Deviation 4)

The re-capture under Amendment A found the project's real temporary path in a child session's text,
split across chunks, so wirecap could not redact it. The owner's ruling, quoted exactly: "Run the
capture in a fixed neutral path (e.g. /tmp/mcremote-opencode-capture); check flags only identifying
temp paths (Recommended)". Option text: "Any echoed path is a known non-identifying string; narrows the
/tmp/ part of the check; re-capture once."

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| P21, amended | a frame holds an identifying temporary path: `/var/folders/` (so `/private/var/folders/`), a Windows user `AppData\Local\Temp` in any spelling, `%TEMP%` or `%TMP%`, or a `/tmp/` path that is not the fixed capture home `/tmp/mcremote-opencode-capture` (a piece of the home's name that ends its JSON string counts as the home) | the capture fails and keeps no recording; the committed recording holds none | `TestRecordingCarriesNoLocalTraces`, `TestCaptureTracesFindsLocalPaths` | a `/var/folders/` fragment, and another `/tmp/x` path, each in a copy of the fixture; a name that only starts with the home's | decided |
| P22 | the capture's home | the fixed path `/tmp/mcremote-opencode-capture`, made by the capture and removed when it ends, with the engine's `TMPDIR` inside it; a capture refuses to start when the path exists, so two runs never share it | `TestCaptureRefusesAnExistingHome` (new) | accept an existing home | decided |

### Amendment C, 2026-12-03: two engine changes the live pins found (PLAN Deviation 5)

`make live-opencode` on 2.4.4 failed two live pins of 2.2.3 behaviour. The owner's ruling, quoted
exactly: "Probe first (race or real change?), then fix both inside 0255 (Recommended)". Option text:
"One live probe, then re-pin the two live tests and fix the sign-in order if needed, with tests; ~1–2 h;
0255 lands with live-opencode green."

Two facts added to the table under Context:

| # | Change (v2.4.4 file:line) | Effect on Magic |
| :--- | :--- | :--- |
| F12 | `GET /api/integration` no longer waits for plugin activation: 2.2.3's handler began with `yield* Plugin.awaitActivation`, 2.4.4's does not (`packages/server/src/handlers/integration.ts:53-56`; commit `bcaf561d94`, "stop waiting for plugins in request handlers"). A probe on this Mac (isolated home, no credential): a new location's first list answered `n=0`, and from 2 s on `n=335`, in two locations; `integration.get` answered 404 then 200 | **a defect**: `acp_auth.go`'s list-first order took the empty list as the answer, so in that window a phone sign-in failed ("opencode has no provider") and status and the catalog listed no vendor |
| F13 | `opencode` exits 143 on SIGTERM where 2.2.3 exited 130: it remembers a SIGTERM and maps the runtime's 130 to 143 (`packages/cli/src/index.ts:119-122, 190`; commit `a950fa2741`) | none in Magic; the live pin of `serve --stdio`'s exit code |

| # | Condition | Outcome | Test | Plant | Status |
| :--- | :--- | :--- | :--- | :--- | :--- |
| P23 | an auth operation (sign-in, status, catalog) while a location's lists answer empty (F12) | the list is read again every 250 ms until it is not empty, for up to 10 s ~~;~~ counted from the first empty answer, so a control plane's cold start does not use them up (delta review, 2026-12-03); then the operation runs on the full list. An empty list after 10 s stands, and costs every operation those 10 s (a follow-up decides whether to remember an activation) | `TestACPAuthWaitsForAnActivatedList` (new; subtests for a slow cold start and a list that stays empty) | stop re-reading an empty list; start the 10 s at the request | decided |
| P24 | `serve --stdio` gets SIGTERM (F13) | exit 143 | `TestLiveV2ServeStdioLease` (live, re-pinned) | — (seen failing on 2.4.4 at 130) | decided |
| P25 | a new location's integration list on 2.4.4 (F12) | empty at first, then full within 10 s | `TestLiveV2IntegrationsWaitForActivation` (live, re-pinned) | — (seen failing on 2.4.4: "the list is empty") | decided |

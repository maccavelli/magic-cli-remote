---
status: accepted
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

Not started.

---
status: complete
date: 2026-11-30
associated-madr: "0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Implement removing the linux/arm64 and windows/arm64 build targets

Associated MADR: [0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md](0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md)

## Goal

Publish `mcremote` and `mcrelay` for linux/amd64, darwin/arm64 and
windows/amd64 only. Remove the `Go (linux/arm64)` CI leg and
`scripts/test-linux-arm64.sh`, and keep windows/arm64 absent. Make the spec,
the CI legs, the build-policy probes and the README's platform table agree,
each held there by a test. Do all of it before 0249 Phase B cuts `v0.27.0`.
Every test below maps to a decided row of the MADR's state table (S1 to S35).

## Ordering note

This change lands **before** step 2 of 0249 Phase B, the release prep that cuts
`[v0.27.0]` in `CHANGELOG.md`
([0249-PLAN-move-the-sibling-library-pins-to-their-current-releases.md](0249-PLAN-move-the-sibling-library-pins-to-their-current-releases.md),
"Phase B", steps 2 to 4). The owner ruled so in the MADR's Q2. The ordering
works like this:

* Phase B waits for this PLAN's Phase 1 commit. Its CHANGELOG cut then takes
  this record's `[Unreleased]` entry into `[v0.27.0]`.
* Its rehearsal runs on a commit that includes this change, and serves as
  this PLAN's Phase 2 build-side evidence.
* If Phase B reaches step 2 before Phase 1 is committed, stop and prompt. Do
  not reorder the other stream.

## Scope

Files changed, and the rows they serve:

| File | Change | Rows |
| :--- | :--- | :--- |
| `internal/updateclient/selfupdate-release.json` | remove `{"os": "linux", "arch": "arm64"}` (line 9) | S1 |
| `internal/updateclient/spec.go` | comment at `:10-14` names linux/arm64 and this record | S3 |
| `internal/updateclient/spec_test.go` | `frozenPlatforms` at three, with its comment; new `TestNativeCILegsMatchTheReleaseTargets`, `TestBuildMetadataProbesMatchTheSpec`, `TestREADMEPlatformsMatchTheSpec`, `TestSelectorRefusesARemovedPlatform`, `TestHostIsAReleaseTarget`, and a helper `requireReleaseHost(t)` | S1-S3, S5, S8, S9, S15, S17, S22 |
| `internal/updateclient/managed_test.go`, `command_test.go`, `live_replacefirst_test.go` | `requireReleaseHost(t)` at the top of `runUpdateAt`, `runCommandContext` and the fake-release setup at `live_replacefirst_test.go:113` | S17 |
| `.github/workflows/ci.yml` | remove the `:216` leg; reword the comments at `:204-206`, `:221-223` and `:265-269` | S4 |
| `scripts/verify-build-metadata.sh` | remove the `:24` probe and its `:52` loop entry; extend the `:27-28` note | S8 |
| `scripts/test-linux-arm64.sh` | delete | S18 |
| `scripts/live_supervisors.py` | `goarch` refuses `aarch64` with a message naming this record; docstring `:1-17` | S19, S21 |
| `scripts/live_supervisors_test.py` | new; `unittest`, standard library only, `engine` patched | S19 |
| `Makefile` | the `live-supervisors` comment at `:414-418` | S21 |
| `README.md` | `:36-39`, `:216-237`, `:329`, `:1509`, `:1514`, and the S14 note | S14, S22, S23 |
| `docs/guides/ops-linux-install.md` | `:126-135`, `:452-465` | S21, S24 |
| `CHANGELOG.md` | a `Removed` entry under `[Unreleased]` | S26 |
| `docs/README.md` | the two 0253 index rows (written with the records) | S27 |

These are not touched:

* the 0249 records and anything 0249 Phase B owns;
* the untracked 0250, 0251 and 0252 records;
* `internal/toolcache_test.go` and `internal/updateclient/legacy_test.go`;
* `ci-flakes.tsv`;
* `test/supervisors/`;
* 0097 and 0116 (S28, S30 to S34);
* the follow-ups in the MADR's "Follow-ups, out of scope".

## Implementation Steps

### Phase 1: the change, in one commit

1. **Re-ground (read only).** Check every `path:line` the MADR cites at the
   current HEAD and record any drift in the execution record before editing.
   Confirm three things:
   * 0249 Phase B has not reached step 2;
   * `git status` shows the other streams' files as the MADR describes them;
   * nothing invokes `scripts/test-linux-arm64.sh`. The only hit of `git grep
     test-linux-arm64` outside `docs/decisions/` should be the script itself.
2. **Red-first tests.** Before any production edit, set `frozenPlatforms`
   (`spec_test.go:18-23`) to the three targets, then write the tests below.
   The three consistency tests (S5, S8, S22) compare against `frozenPlatforms`,
   not the live spec. `TestReleaseSpecServesEachProduct` holds the two equal,
   so each test answers for one place only. Run `go test -count=1
   ./internal/updateclient/` and `python3 -m unittest
   scripts/live_supervisors_test.py` with only these edits in place, and
   record the output.

   | Test | Row | What it checks | Expected before step 3 |
   | :--- | :--- | :--- | :--- |
   | `TestReleaseSpecServesEachProduct` (existing, `frozenPlatforms` at three) | S1, S2, S15 | the spec's targets equal `frozenPlatforms` | FAIL: `spec.Targets()` has four |
   | `TestNativeCILegsMatchTheReleaseTargets` | S5 | Parses `ci.yml`'s `go-native` `strategy.matrix.include`. The legs' labels equal `frozenPlatforms` minus linux/amd64, each once. Each label has its expected runner (`windows/amd64` `windows-latest`, `darwin/arm64` `macos-15`) | FAIL: an extra `linux/arm64` leg |
   | `TestBuildMetadataProbesMatchTheSpec` | S8 | The `build_one <os> <arch>` lines of `scripts/verify-build-metadata.sh` equal `frozenPlatforms` | FAIL: an extra `linux arm64` probe |
   | `TestREADMEPlatformsMatchTheSpec` | S22 | The rows of `README.md`'s "Supported platforms" table with Tier `1` or `2` equal `frozenPlatforms` | FAIL: an extra `linux/arm64` Tier 1 row |
   | `TestSelectorRefusesARemovedPlatform` | S9 | Builds the selector with `spec.AssetSelector()` from the embedded spec, as `client.go:81-89` does, over a release holding assets for all five platforms. linux/arm64 and windows/arm64 must give `errors.Is(err, selfupdate.ErrUnsupportedPlatform)`, and the three targets must be selected | FAIL: linux/arm64 is selected |
   | `TestHostIsAReleaseTarget` | S17 | `hostPlatform` (`client_test.go:49`) is in `spec.Targets()`, the list the fake releases use. Otherwise one `t.Fatalf` naming `0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md` and the targets | passes on this Mac; its red is plant P3 |
   | `test_goarch_refuses_an_arm64_image` | S19 | `goarch`, given an image whose `uname -m` is `aarch64`, raises, naming 0253 and "linux/amd64 host". `x86_64` still gives `amd64` | FAIL: `aarch64` maps to `arm64` |
3. **Production edits.**
   * `selfupdate-release.json`: drop line 9.
   * `spec.go` and `spec_test.go`: the comments.
   * `ci.yml`: drop the `:216` leg and reword the three comments (S4).
   * `verify-build-metadata.sh`: drop `:24`, drop the linux/arm64 entry at
     `:52`, and extend the note at `:27-28`.
   * `git rm scripts/test-linux-arm64.sh`.
   * `live_supervisors.py`: `goarch` returns `amd64` for `x86_64`. For
     `aarch64` it raises `RuntimeError` naming this record and saying to run
     on a linux/amd64 host. Update the docstring to match.
   * `requireReleaseHost(t)`: it calls `t.Skip` with a message pointing to
     `TestHostIsAReleaseTarget` when `hostPlatform` is not in
     `spec.Targets()`. Call it from the three fake-release helpers.
   * The `Makefile` comment at `:414-418`.

   Then rerun step 2's commands. Every listed test passes.
4. **Docs step (S14, S21 to S26).**
   * `README.md`:
     * `:36-39`: arm64 is macOS only.
     * The platform table: `linux/arm64` becomes "— | **retired** after
       v0.26.0", linking the MADR.
     * A sentence under the table: installed linux/arm64 copies can no longer
       update, and the `latest/download/…-linux-arm64` URLs 404 from v0.27.0.
     * `:329`: the cross-compile example becomes `GOOS=windows GOARCH=amd64`.
     * `:1509`: two `go-native` legs.
     * `:1514`: three build platforms.
   * `docs/guides/ops-linux-install.md`:
     * `:126-135`: linux/amd64 only; linux/arm64 joins the refused list.
     * `:452-465`: the live supervisors run on a linux/amd64 host, and an
       arm64 host, Apple Silicon included, is refused.
   * `CHANGELOG.md` `[Unreleased]`, a `### Removed` entry as row S26 words it,
     naming v0.26.0 as the last release with the binaries.
   * The `ops-windows-install.md` and `docs/architecture.md` text stays as it
     is (S25).
5. **Plants.** Run each plant on its own fresh `git clone` of the working
   result, with the changed files copied in, never on the shared tree. Each
   is one exact-string replacement made by a short Python call, which asserts
   that the anchor appears exactly once before it replaces it. Run the named
   test, record the failure line, then discard the clone.

   | Plant | Edit | Caught by (expected failure) |
   | :--- | :--- | :--- |
   | P1 | restore `{"os": "linux", "arch": "arm64"},` in the spec | `TestReleaseSpecServesEachProduct` (`want the frozen matrix`) and `TestSelectorRefusesARemovedPlatform` (linux/arm64 selected); nothing else |
   | P2 | add `{"os": "windows", "arch": "arm64"},` to the spec | `TestReleaseSpecServesEachProduct` and `TestSelectorRefusesARemovedPlatform` (windows/arm64 selected); nothing else |
   | P3 | remove darwin/arm64 from the spec (the host's platform on this Mac) | `TestHostIsAReleaseTarget`, naming 0253. `runUpdateAt`, `runCommandContext` and the replace-first setup report `SKIP`, not `FAIL`. `TestReleaseSpecServesEachProduct` also fails (spec against `frozenPlatforms`), and so does `TestSelectorRefusesARemovedPlatform` (darwin/arm64 is no longer selected). Any other failure is a missed helper: stop and prompt |
   | P4 | restore the `ubuntu-24.04-arm` / `linux/arm64` leg in `ci.yml` | `TestNativeCILegsMatchTheReleaseTargets` |
   | P5 | add `- { runner: windows-11-arm, label: windows/arm64, shell: bash }` | `TestNativeCILegsMatchTheReleaseTargets` |
   | P6 | delete the darwin/arm64 leg | `TestNativeCILegsMatchTheReleaseTargets` |
   | P7 | darwin/arm64 leg with `runner: ubuntu-latest` | `TestNativeCILegsMatchTheReleaseTargets` (wrong runner) |
   | P8 | restore `build_one linux arm64 …` (`verify-build-metadata.sh:24`) | `TestBuildMetadataProbesMatchTheSpec` |
   | P9 | restore the linux/arm64 Tier 1 row at `README.md:221` | `TestREADMEPlatformsMatchTheSpec` |
   | P10 | restore `"aarch64": "arm64"` in `goarch` | `test_goarch_refuses_an_arm64_image` |

6. **Gates.** See Verification. Every heavy run goes through the
   `available-dev-hosts` skill's `run-heavy` or `run-on-host`, one at a time
   per host.
7. **Review and staging.**
   * The `code-reviewer` agent reviews the staged diff.
   * A third build pass on this phase is a deviation: stop and prompt.
   * The coordinator stages only the Scope files. The owner commits with
     `git commit --no-edit` and pushes.
   * Phase 1's exit criterion is all of: no blocker; every decided row's test
     green; P1 to P10 each caught as listed.

### Phase 2: confirmation at release (rides on 0249 Phase B)

1. 0249 Phase B's `workflow_dispatch` rehearsal runs on a commit that includes
   Phase 1. Record four results:
   * the `build` job's staged names, exactly the 10 in S6;
   * the identity jobs, six, none on `ubuntu-24.04-arm` (S7);
   * the `go-native` legs, two;
   * the generated `install.sh`'s asset rows, with no `linux arm64` (S12).
2. After the owner tags `v0.27.0`:
   * Record `publish`'s staged-set check against `platforms-json`, which runs
     there for the first time (S6).
   * Record `gh release view v0.27.0 --json assets` listing the 10 names.
3. Set this PLAN to `complete` when both are recorded. Phase 2's exit criterion
   is all of: both runs green; the 10 names; the six identity jobs.

## Verification

| Gate | Where | Command |
| :--- | :--- | :--- |
| Package tests | this Mac (single package) | `go test -count=1 ./internal/updateclient/` |
| Script tests | this Mac | `make test-scripts` |
| Build policy | this Mac | `make verify-build-metadata` |
| Records and links | this Mac | `make check-records` |
| Docs lint | this Mac | `make markdownlint-docs` |
| Pre-add | this Mac | `make pre-add-check FILES="<the staged Go files>"` |
| Preflight | this Mac | `run-heavy -- make preflight` (queued) |
| Preflight | the Linux machine | `run-on-host --need linux --race -- make preflight`, after this Mac's run exits |
| Live supervisors, all three kinds | the Linux machine | `run-on-host --need linux -- make live-supervisors`, after that host's preflight exits (S20). `--need linux` may also place it on a WSL distro. If the run lands where Podman is missing, or the `RUN-ON-HOST-RESULT` line shows it ran anywhere but the Linux machine, it does not count: stop and prompt |
| Windows gates | the Windows laptop | `run-on-host --need windows -- make ci-windows` |
| Refusal on arm64 | this Mac | `make live-supervisors KINDS=runit` exits ~~1~~ 2 with the 0253 message once the container image is built, before any Go binary is built (S19). *(2026-11-30, pass 2: `make` exits 2 when its recipe fails, and the script returns 1 inside it; see the execution record's step 6 rows)* |

Each run's output goes to a scratch file, and its exit status is captured
before any filter. The execution record quotes the failing and passing lines,
not a summary. No suite runs twice on one host at once.

## Follow-ups from execution

These are out of row and not built. They were recorded from the phase 1 code
review, 2026-11-30.

* **(a) The consistency tests read one layout.**
  `TestBuildMetadataProbesMatchTheSpec` matches `build_one` only at column 0
  (`spec_test.go:381`). `TestREADMEPlatformsMatchTheSpec` reads only
  backticked target cells whose tier is exactly `1` or `2` (`:405`). A target
  re-added in another layout would pass both.
* **(b) Only go-native is read.** `TestNativeCILegsMatchTheReleaseTargets`
  reads only `go-native`'s matrix, while the MADR's wording is broader ("a CI
  leg"). An arm64 runner added to another job would not be caught.
* **(c) A filtered run on linux/arm64 looks green.** On a linux/arm64 host,
  `go test -run TestUpdateX ./internal/updateclient/` gives only SKIPs and
  exit 0, because the filter does not select `TestHostIsAReleaseTarget`.
* **(d) A container-engine capability.** Give `pick-host` and `run-on-host` a
  Podman capability, so the live supervisors need not use `--race` to stay off
  WSL (Deviation 1).

## Rollout and Rollback

* **Rollout:** this PLAN's Phase 1 commit, then 0249 Phase B, then the `v0.27.0`
  tag.
* **Rollback before the tag:** revert the Phase 1 commit. linux/arm64 comes back
  in the spec, CI and docs, and Phase B's rehearsal runs again.
* **Rollback after the tag:** v0.27.0 is immutable and stays without the two
  assets. Restoring linux/arm64 is a new record and a new release. The places
  are the ones the MADR's last note lists, and the S5, S8 and S22 tests name
  each one.

## Execution record

**Approval, 2026-11-29.** The owner's ruling, relayed by the coordinator,
quoted exactly: "Approve; do phase 1 (Recommended)". Option text: "A builder
starts now, beside the 0249 capture fixes (disjoint files); staged for your
commit; phase B's release prep waits for it."

#### Phase 1, pass 1, 2026-11-29, from `b7db891a`

**Step 1, re-ground.** HEAD is `b7db891a`. `CHANGELOG.md` has no `[v0.27.0]`
section (`:10` is `[Unreleased]`, `:84` is `[v0.26.0]`), so 0249 Phase B has
not reached step 2. `git status` shows the 0249 records modified, and the 0250
to 0252 records and the two `internal/provider/gobble/capture_*_test.go` files
untracked, as the MADR describes. `git grep -n test-linux-arm64` outside
`docs/decisions/` finds nothing, so nothing invokes the script. Every line
the MADR cites was re-read at `b7db891a` while the MADR was being accepted.

**Step 2, red first.** These ran with `frozenPlatforms` at three and the new
tests in place, before any production edit.
`go test -count=1 ./internal/updateclient/` exited 1, and each listed test
failed with the expected line:

```text
--- FAIL: TestReleaseSpecServesEachProduct
    spec_test.go:84: spec.Targets() = [{linux amd64} {linux arm64} {darwin arm64} {windows amd64}], want the frozen matrix [{linux amd64} {darwin arm64} {windows amd64}]
--- FAIL: TestNativeCILegsMatchTheReleaseTargets
    spec_test.go:353: go-native leg "linux/arm64" (runner "ubuntu-24.04-arm") is not a release target other than linux/amd64 [darwin/arm64 windows/amd64] (0253-MADR-…)
--- FAIL: TestBuildMetadataProbesMatchTheSpec
    spec_test.go:386: verify-build-metadata.sh probes [darwin/arm64 linux/amd64 linux/arm64 windows/amd64], want the release targets [darwin/arm64 linux/amd64 windows/amd64] (0253-MADR-…)
--- FAIL: TestREADMEPlatformsMatchTheSpec
    spec_test.go:419: README.md's Tier 1 and 2 targets are [darwin/arm64 linux/amd64 linux/arm64 windows/amd64], want the release targets [darwin/arm64 linux/amd64 windows/amd64] (0253-MADR-…)
--- FAIL: TestSelectorRefusesARemovedPlatform
    spec_test.go:453: Select(mcremote, linux/arm64) = "mcremote-linux-arm64", <nil>; want ErrUnsupportedPlatform (0253-MADR-…)
```

`TestHostIsAReleaseTarget` passed on this Mac, as planned; its red is P3.
`python3 -m unittest scripts/live_supervisors_test.py` exited 1 with
`FAIL: test_goarch_refuses_an_arm64_image` /
`AssertionError: RuntimeError not raised`.

**Steps 3 and 4, edits and docs.** These were made as the Scope table lists.
The README edit is a docs step, so `TestREADMEPlatformsMatchTheSpec` went
green after step 4, not step 3. After both steps, the package exited 0, the
Python tests exited 0, and `-v` showed each of the six Go tests named in
step 2 as `--- PASS`. `live_supervisors.py`'s `main` catches the `goarch`
refusal and returns 1 after printing it, so a refused run exits through
`make`'s error, not with a traceback.

**Step 5, plants.** A scratch clone of `b7db891a` got this change as a patch
and the new files, all `git add`ed. Its package run was green, and so was
`TestTrackedFilesUseOnlyPlaceholderHomes` (exit 0). Each plant then ran on its
own copy of that clone, with the whole package run (`-v`). No other test
failed in any plant.

| Plant | Exit | Failing tests, and the line |
| :--- | :--- | :--- |
| P1 restore linux/arm64 in the spec | 1 | `TestReleaseSpecServesEachProduct` (`want the frozen matrix`), `TestSelectorRefusesARemovedPlatform` (`Select(mcremote, linux/arm64) = "mcremote-linux-arm64", <nil>; want ErrUnsupportedPlatform`) |
| P2 add windows/arm64 to the spec | 1 | `TestReleaseSpecServesEachProduct`, `TestSelectorRefusesARemovedPlatform` (`Select(mcremote, windows/arm64) = "mcremote-windows-arm64.exe", <nil>; want ErrUnsupportedPlatform`) |
| P3 remove darwin/arm64 from the spec | 1 | 3 FAIL, 39 SKIP. `TestHostIsAReleaseTarget` (`this host, darwin/arm64, is not a release target (0253-MADR-…)`), plus `TestReleaseSpecServesEachProduct` and `TestSelectorRefusesARemovedPlatform`, as planned. Every update test skipped, for example `command_test.go:144: darwin/arm64 is not a release target (0253-MADR-…); TestHostIsAReleaseTarget reports it` |
| P4 restore the linux/arm64 leg | 1 | `TestNativeCILegsMatchTheReleaseTargets` (`go-native leg "linux/arm64" (runner "ubuntu-24.04-arm") is not a release target …`) |
| P5 add a windows-11-arm leg | 1 | `TestNativeCILegsMatchTheReleaseTargets` (`go-native leg "windows/arm64" (runner "windows-11-arm") is not a release target …`) |
| P6 delete the darwin leg | 1 | `TestNativeCILegsMatchTheReleaseTargets` (`release target darwin/arm64 has no go-native leg`) |
| P7 darwin leg on ubuntu-latest | 1 | `TestNativeCILegsMatchTheReleaseTargets` (`go-native leg darwin/arm64 runs on "ubuntu-latest", want "macos-15"`) |
| P8 restore the linux/arm64 probe | 1 | `TestBuildMetadataProbesMatchTheSpec` (`probes [darwin/arm64 linux/amd64 linux/arm64 windows/amd64], want …`) |
| P9 restore README's linux/arm64 Tier 1 row | 1 | `TestREADMEPlatformsMatchTheSpec` (`Tier 1 and 2 targets are [darwin/arm64 linux/amd64 linux/arm64 windows/amd64], want …`) |
| P10 restore the `aarch64` mapping in `goarch` | 1 | `test_goarch_refuses_an_arm64_image` (`AssertionError: RuntimeError not raised`) |

After the plants, the wording of `TestHostIsAReleaseTarget`'s message was
tidied ("…(0253-MADR-…); the release ships […]"). The check itself did not
change.

**Step 6, gates.**

| Gate | Where | Exit |
| :--- | :--- | :--- |
| `go test -count=1 ./internal/updateclient/` | this Mac | 0 |
| `make test-scripts` | this Mac | 0 |
| `make verify-build-metadata` | this Mac | 0 |
| `make check-records` | this Mac | 0 |
| `make markdownlint-docs` | this Mac | 0 |
| `make pre-add-check FILES=<the five Go files>` | this Mac | 0 (`go-precheck: 5 file(s) clean (gofmt, golangci-lint, govulncheck)`) |
| `run-heavy -- make preflight` | this Mac | 0 (`✅ preflight passed`, elapsed 198 s) |
| `run-on-host --need linux --race -- make preflight` | the Linux machine | 0 (`✅ preflight passed`, elapsed 908 s) |
| `run-on-host --need windows -- make ci-windows` | the Windows laptop, native | 0 (`ci-windows-local: ALL SELECTED CHECKS PASSED`) |
| `run-on-host --need linux -- make live-supervisors` | a WSL distro (`Ubuntu-24.04`) on the Windows laptop, not the Linux machine | 2 (`FileNotFoundError: [Errno 2] No such file or directory: 'podman'`). **Does not count** (S20 open) |
| `make live-supervisors KINDS=runit` (the S19 refusal) | this Mac | 2, before the refusal could be reached: `podman build -t mcremote-live-runit: exit 125`, `unable to connect to Podman socket: … connection refused`. **Not observed**; only `test_goarch_refuses_an_arm64_image` covers S19 |

**Stopped at step 6, 2026-11-29**, under the stop rule. The live supervisors
run landed on a WSL distro without Podman, which the Verification table says
does not count. S20 has no passing run, and the refusal on this Mac could not
reach the container engine. Step 7 (review and staging) has not started.

**Rule breaches, pass 1, reported to the coordinator.** Two commands broke the
"one command at a time" shell rule. One `for` loop copied the scratch base
into ten plant directories. One gate call chained four `make` and `go test`
runs with `;`, each with its own captured exit status. Both ran only in
scratch clones or on the read-only gates. Neither touched the shared tree.

**Deviation 1, 2026-11-30 (S20, the live supervisors host).** The owner's
ruling, relayed by the coordinator, quoted exactly: "Run it with --race to stay
off WSL (Recommended)". Option text: "Lands on the Linux machine today;
recorded as a dated deviation noting the flag is used only to exclude WSL; a
follow-up for a proper capability flag."

* The Verification row for the live supervisors becomes
  `run-on-host --need linux --race -- make live-supervisors`.
* `--race` is used **only** to keep the run off WSL distros, which are not
  admitted for race runs. `make live-supervisors` runs no race detector.
* Follow-up, outside this PLAN: give `pick-host` and `run-on-host` a Podman
  (container-engine) capability, so a run that needs Podman can ask for it
  directly.

The step 6 row for the WSL run is struck as not counting. Its replacement is
below.

**Step 6, continued, 2026-11-30.**

| Gate | Where | Exit |
| :--- | :--- | :--- |
| `run-on-host --need linux --race -- make live-supervisors` | the Linux machine (`run-on-host: remote status 2` on it, not WSL) | 2, `FileNotFoundError: [Errno 2] No such file or directory: 'podman'`, `make: *** [Makefile:423: live-supervisors] Error 1`. A read-only check there found neither `podman` nor `docker` on `PATH`, and no `/usr/bin/podman` or `/usr/local/bin/podman`. S20 is still open |
| The S19 refusal on this Mac | — | **Not run**: "podman socket connection refused". Read-only cause: `podman machine list` reports `podman-machine-default` "Currently running", and its `vfkit` VM process is up. But no `gvproxy` process exists, and nothing listens on the connection's forwarded SSH port. The client's socket therefore has nothing to reach. Podman was not started or reconfigured. S19's row test, `test_goarch_refuses_an_arm64_image`, passed and caught its plant (P10) |

**Stopped again, 2026-11-30**, under the stop rule. The Linux machine has no
container engine, so `make live-supervisors` cannot run there either. S20
needs an owner ruling. Step 7 waits for the coordinator's `code-reviewer`
review.

**Deviation 2, 2026-11-30 (S20, a container engine on the Linux machine).**
The owner's ruling, relayed by the coordinator, quoted exactly: "Install
Podman on the Linux machine (Recommended)". Option text: "I install it over
ssh (your package manager, rootless), show `podman --version`, then rerun the
live run there; if sudo needs your password, I give you one command to run."

This is a host fix, with no change to this repository. The coordinator
installed Podman on the Linux machine from its distribution's packages.
Afterwards `podman --version` reports 5.7.0, and `podman info` shows
rootless=true, cgroup v2 and arch amd64. The user has a subuid entry.

**S20 run, 2026-11-30.** The command was
`run-on-host --need linux --race -- make live-supervisors`, and it ran on the
Linux machine (`run-on-host: remote status 0`). The wrapper exited 0 with
these lines:

```text
built mcremote, smoke-protocol, probeagent and live.test for linux/amd64
--- PASS: TestLiveRunit (60.74s)
--- PASS: TestLiveS6 (59.59s)
--- PASS: TestLiveOpenRC (62.13s)
live supervisors: runit, s6, openrc; failed: none
```

S20 is decided and passing.

#### Phase 1, pass 2, 2026-11-30 (text only, after the code review)

The coordinator's `code-reviewer` pass returned PASS WITH NOTES, with 0
Critical and 0 Important findings. Pass 2 changes text only. No code
behaviour changes.

* **S19 and S21 wording.** `scripts/live_supervisors.py:8`,
  `docs/guides/ops-linux-install.md:464-466` and the `Makefile` comment said
  an arm64 image "is refused before anything is built". In fact
  `engine("build", ...)` builds the container image before `goarch(image)`
  runs. All three now say the image is refused after the container image is
  built, before any Go binary is cross-compiled or any test runs. The guide
  also states the cost of that image build on a Mac.
* **Verification, the "Refusal on arm64" row**, amended below with a dated
  note: `make` exits 2, not 1, when its recipe fails.
* **Follow-ups, out of row and not built.** These are added to "Follow-ups
  from execution", below.

#### Phase 2, confirmation at release, 2026-11-30

The facts below are as the coordinator gave them, and were read back with `gh run view`, `gh release view` and the
released `install.sh` (read-only).

1. **The rehearsal**, `workflow_dispatch` run 46493147065 on `5e61a57d`, which includes Phase 1, all green:
   * `build` staged exactly the 10 names in S6;
   * six identity jobs, `mcremote` and `mcrelay` on linux/amd64, darwin/arm64 and windows/amd64, none on
     `ubuntu-24.04-arm` (S7);
   * two `go-native` legs, `Go (darwin/arm64)` and `Go (windows/amd64)`;
   * the generated `install.sh`'s asset rows hold no `linux arm64`. The released `install.sh` lists only `linux amd64`
     for Linux (S12).
2. **After the owner tagged `v0.27.0`** on `5e61a57d`:
   * The tag run, 46499898293 attempt 2, succeeded; attempt 1 lost its `Go (darwin/arm64)` runner and was rerun.
   * `publish` checked the staged set against `platforms-json` (`linux/amd64`, `darwin/arm64`, `windows/amd64`),
     which runs there for the first time (S6).
   * `gh release view v0.27.0 --json assets` lists the 10 names: `install.ps1`, `install.sh`,
     `magic-cli-remote-v0.27.0-arm64.apk`, `mcrelay-darwin-arm64`, `mcrelay-linux-amd64`, `mcrelay-windows-amd64.exe`,
     `mcremote-darwin-arm64`, `mcremote-linux-amd64`, `mcremote-windows-amd64.exe` and `SHA256SUMS`.
3. **Exit criterion met:** both runs green, the 10 names, the six identity jobs. This PLAN is `complete`.

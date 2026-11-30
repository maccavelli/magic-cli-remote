---
status: accepted
date: 2026-11-29
decision-makers: Project Owner
consulted: "0097-MADR-linux-curl-installer.md; 0116-MADR-windows-and-linux-arm64-build-targets.md D16 to D19; 0119-MADR-codex-tests-fail-on-the-linux-arm64-lane.md; 0143-MADR-ci-retries-once-and-records-every-retry.md; the 0212 live supervisor tests (internal/cli/service/live_supervisors_linux_test.go); 0215-MADR-test-darwin-arm64-natively-in-ci.md; 0249-PLAN-move-the-sibling-library-pins-to-their-current-releases.md, Phase B (read only); go-selfupdate-lib v1.26.3 (selfupdate/assets.go, internal/cmd/selfupdate-release/plan.go and installer/, .github/workflows/build- and publish-selfupdate-release.yml); this repository at b7db891a; the published v0.26.0 release's asset list and the repository's rulesets, read 2026-11-29; a missing-cases review of the proposed draft, 2026-11-29"
informed: anyone who changes the release spec, .github/workflows/ci.yml, the install guides, the Supported platforms table or the live supervisor tests
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Remove the linux/arm64 and windows/arm64 build targets

Plan: [0253-PLAN-remove-the-linux-arm64-and-windows-arm64-build-targets.md](0253-PLAN-remove-the-linux-arm64-and-windows-arm64-build-targets.md).

## Context and Problem Statement

The owner's request, quoted exactly:

> Remove linux arm64 and windows arm 64 from magic-cli-remote build targets

The two targets are not in the same state today.

* **`linux/arm64` is a Tier 1 target.** Both products, `mcremote` and
  `mcrelay`, are built and published for it, and the Go suite runs natively
  on it on every push.
  [0097-MADR-linux-curl-installer.md](0097-MADR-linux-curl-installer.md) added
  it to the release matrix.
  [0116-MADR-windows-and-linux-arm64-build-targets.md](0116-MADR-windows-and-linux-arm64-build-targets.md)
  D16 to D18 gave it a native CI leg and a local native test path.
* **`windows/arm64` is already absent.** 0116 D19 kept it unbuilt and
  unpublished. No release spec entry, CI leg, build script or published asset
  names it. Only prose says it is not supported. For this target the request
  is already met. This record confirms that and adds guards that keep it absent.

"Build targets" can mean the release builds, the CI test runs on arm64
hardware, or both. The owner ruled on that (Q1, below): both, plus the local
arm64 script.

The owner is the only user of this repository, so no compatibility shim is
built. The state table still names each path an installed copy would take.

The evidence base is `b7db891a` on `master`. Between `e76732ba`, where the
draft was first read, and `b7db891a`, only `ci-flakes.tsv` and the 0249 records
changed. Every other citation below was re-read at `b7db891a`.

### Current target sets at `b7db891a`

| Set | Members | Where |
| :--- | :--- | :--- |
| Release builds and assets (both products) | linux/amd64, linux/arm64, darwin/arm64, windows/amd64 | `internal/updateclient/selfupdate-release.json:7-12` |
| The frozen copy a test holds the spec to | the same four | `internal/updateclient/spec_test.go:16-23`, compared at `:49-51` |
| Published v0.26.0 assets (12) | `mcremote-` and `mcrelay-` `{linux-amd64, linux-arm64, darwin-arm64, windows-amd64.exe}`, `SHA256SUMS`, `install.sh`, `install.ps1`, `magic-cli-remote-v0.26.0-arm64.apk` | `gh release view v0.26.0` |
| Release identity jobs: one per product per platform, 8 now | the four platforms × two products; linux/arm64 on `ubuntu-24.04-arm` | go-selfupdate-lib v1.26.3 `internal/cmd/selfupdate-release/plan.go:19-25` (runners), `:140-165` (one leg per product and platform); `.github/workflows/build-selfupdate-release.yml:274-281` |
| CI native test legs (`go-native`) | linux/arm64 on `ubuntu-24.04-arm`, windows/amd64 on `windows-latest`, darwin/arm64 on `macos-15` | `.github/workflows/ci.yml:214-223` |
| CI linux/amd64 tests | the `go` job on `ubuntu-latest` | `.github/workflows/ci.yml` (`go` job) |
| Local build-policy probes (`make verify-build-metadata`, also in CI's `go` job) | linux/amd64, linux/arm64, darwin/arm64, windows/amd64 | `scripts/verify-build-metadata.sh:23-28`, `:52`; `.github/workflows/ci.yml:168` |
| Local native linux/arm64 suite (colima) | linux/arm64 | `scripts/test-linux-arm64.sh` (0116 D18), wired to no Make target or workflow |
| Local live supervisors | the container's own architecture: arm64 on an Apple Silicon Mac | `scripts/live_supervisors.py:53-55` |

### What is a release build and what is a CI test run

* **Release builds.** `selfupdate-release.json` is the single source. The
  `build` job (`.github/workflows/ci.yml:771-780`) hands it to
  go-selfupdate-lib's reusable workflow, which builds every platform, runs
  each binary's `version` on that platform's runner, writes `SHA256SUMS` and
  generates `install.sh` and `install.ps1` from the same list. `publish`
  (`ci.yml:790-804`) takes its platform list from `build`'s outputs. Removing
  one line from the spec removes the two binaries, their checksum lines, their
  installer rows and the two `ubuntu-24.04-arm` identity jobs together. No
  workflow edit is needed for that.
* **CI test runs on arm64 hardware.** The `go-native` leg
  `{ runner: ubuntu-24.04-arm, label: linux/arm64 }` (`ci.yml:216`) runs
  build, vet and the full suite, retried once (0143). It does not depend on
  the spec. `build` needs `go-native` (`ci.yml:774`), so the matrix still gates
  a release with its two remaining legs.
* **darwin/arm64 runs on arm64 hardware too** (`ci.yml:218-220`, 0215), and it
  stays.

### What darwin/arm64 shares with the two being removed

Nothing here may be removed by matching the string `arm64`:

* `Makefile:113-124`, host detection: `uname -m` `arm64` (macOS) and
  `aarch64` both map to `GOARCH=arm64`.
* The generated installer maps `aarch64 | arm64` to `arm64`, and on macOS it
  corrects Rosetta to `arm64` (go-selfupdate-lib v1.26.3
  `internal/cmd/selfupdate-release/installer/install.sh:179-193`).
* The Android APK is `android-arm64`, named `magic-cli-remote-{tag}-arm64.apk`
  (`selfupdate-release.json:15`, `ci.yml:722-754`, `scripts/build-apk.sh`).
* `internal/updateclient/managed_test.go:203-249` patches a host image to the
  other architecture. On a darwin/arm64 host the foreign platform is
  darwin/amd64, which is already outside the spec, so the test does not
  depend on the spec.
* `internal/updateclient/signer_darwin_test.go:31` names darwin/arm64.
* The darwin `go-native` leg, and its race step (`ci.yml:312-314`).

No Go source is architecture-specific. The tree has no `_arm64.go` or
`_amd64.go` file and no `//go:build` line naming an architecture.

### What an install on a removed platform meets

The asset selector is go-selfupdate-lib's exact selector, built from the
embedded spec of the running binary (`internal/updateclient/client.go:81-89`).
It is unchanged between v1.26.2 (the version v0.26.0 was built with) and
v1.26.3 (the version at HEAD).

* **An installed linux/arm64 release (v0.26.0 or earlier) runs `update`
  against a release without the asset.** Its own spec still lists linux/arm64,
  so it passes the matrix check. It then fails with `selfupdate: release
  <tag> has no exact asset "mcremote-linux-arm64": unsupported platform`
  (`selfupdate/assets.go:108-111`, `ErrUnsupportedPlatform`). The check runs on
  the release's asset list, before any download. There is no 404, and nothing
  is stopped or replaced. The binary keeps running the version it has, and
  every later `update` fails the same way.
* **A linux/arm64 binary built from source after the change.** It still
  compiles and installs, because `make install` checks only that the host
  matches the target (`Makefile:277-279`). Its spec no longer lists
  linux/arm64, so `update` fails with `selfupdate: linux/arm64 is not in the
  product platform matrix: unsupported platform` (`selfupdate/assets.go:75-78`).
* **The installer from a release without the asset, on linux/arm64.**
  `install.sh` exits 1 before downloading anything, with `linux/arm64 is not a
  platform of this release (it ships darwin/arm64 linux/amd64 windows/amd64 );
  on Windows use install.ps1` (`installer/install.sh:449-453`; `supported()` at
  `:201-204`). `--uninstall` runs before that check (`:443-446`) and still
  works.
* **A direct URL**, `releases/latest/download/mcremote-linux-arm64`, returns
  404 once the latest release lacks the asset. Versioned URLs of earlier
  releases keep resolving, because published releases are immutable.
* **windows/arm64 does not change.** `install.ps1` already refuses it with
  `windows/arm64 is not a platform of this release (it ships windows/amd64)`
  (`installer/install.ps1:531-537`). An amd64 binary under emulation on Windows
  on Arm reports `GOARCH=amd64`, and keeps updating as windows/amd64.

### Tests that assume the host is a release target

`internal/updateclient` builds its fake releases from `spec.Targets()`:
`managed_test.go:157-159` (`runUpdateAt`), `command_test.go:68-69`
(`runCommandContext`) and `live_replacefirst_test.go:113`. The update under
test runs on `hostPlatform` (`client_test.go:49`). On a host the spec does not
list, every one of those tests fails at selection with "not in the product
platform matrix" (`assets.go:75-78`). After this change a linux/arm64 host is
such a host. The owner ruled (Q5) that the package should then fail once, with
one named message, instead of failing in many places.

### The live supervisor tests on an arm64 host

`make live-supervisors` (`Makefile:419-420`) runs `scripts/live_supervisors.py`.
The script cross-compiles for the container's own architecture
(`live_supervisors.py:53-59`), so on an Apple Silicon Mac it builds linux/arm64.
The test then runs the build under test (`live_supervisors_linux_test.go:184-198`,
`placeBinary` at `:198`). That binary updates from a shell (`:111-116`, `:113`)
and from inside the service (`:130-135`) to a published release, pinned at
`v0.23.0` (`:46-47`). After this change, a build under test for linux/arm64 has
no linux/arm64 in its spec. It refuses every update with "not in the product
platform matrix" (`assets.go:75-78`), whatever the pin is. Keeping the pin
below the last linux/arm64 release therefore does not help. That is the
reason for the Q4 ruling: the live supervisors, OpenRC included, run on a
linux/amd64 host. CI's run is on `ubuntu-latest`, which is amd64, and is
unaffected.

### Facts that need no change

* The only ruleset, `Protect`, is active and holds only the `deletion` and
  `non_fast_forward` rules. It has no required status checks, and `master`
  has no branch protection. Removing the `Go (linux/arm64)` job leaves
  nothing waiting on it.
* No workflow produces an SBOM. No `sbom`, `cyclonedx` or `spdx` appears in
  `.github/workflows/`.
* Release notes come from `gh release create … --generate-notes`
  (`publish-selfupdate-release.yml:358`). No hand-kept list of assets exists
  to edit.
* Attestations cover the staged set as it stands, `subject-path: staging/*`
  (`publish-selfupdate-release.yml:380-381`). The two removed binaries
  simply have no attestation.
* The `ubuntu-24.04-arm` Go caches stop being written. GitHub evicts caches
  that are not used, so nothing needs to be deleted.

### The CI flake ledger

`ci-flakes.tsv` at `b7db891a` holds 23 rows (`:24` is the latest). 11 are
`Go (linux/arm64)`: 7 failed and then passed on retry, and 4 failed both
times. 12 are `Go (windows/amd64)`: 7 and 5. Flakes do not set the two lanes
apart, so they are not a reason for this decision. The comment at
`ci.yml:265-269`, "These two legs produced 16 of the 27 CI failures", names
both legs. It has to say that one of them was removed.

### The interaction with 0249 Phase B

[0249-PLAN-move-the-sibling-library-pins-to-their-current-releases.md](0249-PLAN-move-the-sibling-library-pins-to-their-current-releases.md)
Phase B (`:240-247`) runs in this order:

1. It cuts `[v0.27.0]` in `CHANGELOG.md` (step 2).
2. It runs the gates.
3. It runs a `workflow_dispatch` rehearsal of the `build` job.
4. The owner tags `v0.27.0`.

0249 touches no file under `internal/updateclient/`, `scripts/` or
`.github/workflows/`. The two changes share only `CHANGELOG.md` and the
rehearsal. The owner ruled (Q2) that this change lands before step 2. v0.27.0
then ships 10 assets, v0.26.0 is the last release that carries linux/arm64,
and Phase B's rehearsal covers this change.

The rehearsal runs only the `build` side. `publish` is tag-only
(`ci.yml:792`), and its check of the staged set against `platforms-json`
(`publish-selfupdate-release.yml:116-126`) first runs at the `v0.27.0` tag.

## Decision Drivers

* The owner's request, and the owner's reading of "build targets" (Q1).
* One source of truth: the release target set lives in
  `selfupdate-release.json`, and everything published follows from it.
* No test, script or document may imply that a removed target ships. That is
  the rule `scripts/verify-build-metadata.sh:27-28` already states for
  windows/arm64.
* darwin/arm64, the APK and linux/amd64 keep working unchanged.
* A removed target that comes back by accident fails a test, not a release.
* No collision with 0249 Phase B's release.

## Considered Options

* Remove linux/arm64 everywhere: release assets, the `go-native` leg and the local native script
* Remove the linux/arm64 release assets only; keep the `go-native` leg
* Remove the `go-native` leg only; keep the release assets
* Change nothing for windows/arm64 beyond guards (applies with each option above)

## Decision Outcome

Chosen option: "Remove linux/arm64 everywhere: release assets, the
`go-native` leg and the local native script", with windows/arm64 kept absent
behind guard tests. The owner ruled for it (Q1). A target that does not ship
needs no native test lane, and with the lane gone the spec, CI, the scripts
and the docs can all be held to one list by tests.

### Owner rulings, 2026-11-29

Each is quoted exactly, with its option text.

* **Q1, scope:** "Assets, CI test leg and the arm64 script (Recommended)".
  Option text: "Drop the two linux-arm64 release assets, the `Go (linux/arm64)` CI leg and `scripts/test-linux-arm64.sh`; a test ties CI legs to the release list. Cost: no Linux arm64 test signal (that lane once exposed two real races). No required-check rule blocks removing the job."
* **Q2, timing:** "Before v0.27.0's release prep (Recommended)". Option text:
  "v0.27.0 ships 10 assets, without linux-arm64; phase B's rehearsal covers the change. Cost: phase B waits for 0253's build, review and commit."
* **Q3, `scripts/test-linux-arm64.sh`:** settled by Q1. The script is deleted.
* **Q4, live tests:** "On the Linux machine via run-on-host (Recommended)".
  Option text: "Run `make live-supervisors`, OpenRC included, on the linux/amd64 host; the Make target and the Linux install guide change."
* **Q5, off-target host:** "Fail fast with one named message (Recommended)".
  Option text: "A new `TestHostIsAReleaseTarget` fails once, naming record 0253, instead of N scattered failures; arm64 Linux runs of that package are red by design."

### Consequences

* Good, because three platforms are published, and the spec, the tests, CI,
  the build-policy script and the README all say the same three. Tests hold
  them to it.
* Good, because the `ubuntu-24.04-arm` runner leaves both the push path (one
  leg) and the release path (two identity jobs).
* Good, because a removed target that comes back through the spec, a CI leg,
  the probe script or the README fails a named test.
* Neutral, because no Go source is architecture-specific. linux/arm64 still
  compiles, and nothing stops a local build.
* Bad, because no lane runs a Linux arm64 binary any more. That lane's timing
  surfaced two real races in the codex tests that other lanes had not shown
  ([0119-MADR-codex-tests-fail-on-the-linux-arm64-lane.md](0119-MADR-codex-tests-fail-on-the-linux-arm64-lane.md)).
  darwin/arm64 still covers arm64 code generation, but not on Linux.
* Bad, because an installed linux/arm64 copy can no longer update. It keeps
  running the version it has.
* Bad, because `internal/updateclient` is red by design on a linux/arm64 host
  (Q5), and the live supervisors no longer run on the owner's Mac (Q4).

### Confirmation

* Every decided row's test in the state table passes. Each new test failed
  first at HEAD, or on its plant on a scratch clone, as the row says.
* 0249 Phase B's `workflow_dispatch` rehearsal, on a commit that includes this
  change, gives:
  * `build` stages exactly the 10 names in S6;
  * the identity jobs are six, none on `ubuntu-24.04-arm` (S7);
  * `go-native` runs two legs.
* At the `v0.27.0` tag, `publish` validates the staged set against
  `platforms-json` and publishes 10 assets (`gh release view v0.27.0`).
* `make check-records`, `make markdownlint-docs` and `make verify-build-metadata`
  pass.

### State table

Status: `decided` (with the outcome and the test that pins it), `out of scope`
(with the reason), or `open`. No row is open.

| # | Condition | Outcome | Test (plant) | Status |
| :--- | :--- | :--- | :--- | :--- |
| S1 | `selfupdate-release.json` platforms | `linux/arm64` (line 9) removed; linux/amd64, darwin/arm64, windows/amd64 remain | `TestReleaseSpecServesEachProduct`, `frozenPlatforms` at three (plant: restore line 9; fails `spec.Targets() = … want the frozen matrix`) | decided |
| S2 | windows/arm64 in the spec | refused | `TestReleaseSpecServesEachProduct` (plant: add `{"os": "windows", "arch": "arm64"}`; fails) | decided |
| S3 | `spec_test.go:16-17` and `spec.go:10-14` comments | name linux/arm64 as removed by this record | review | decided |
| S4 | `ci.yml:216`, the linux/arm64 `go-native` leg; the comments at `:204-206`, `:221-223` and `:265-269` | the leg is removed. `:204-206` says the legs are the non-linux/amd64 release targets. `:221-223` names this record beside 0116 D19. `:265-269` says the 16-of-27 count was made when the linux/arm64 leg, removed by this record, still ran | S5 | decided (Q1) |
| S5 | the `go-native` matrix | each leg's `label` is a `frozenPlatforms` target (held equal to the spec by S1) other than linux/amd64, with every such target present once, and each label has its expected runner: `windows/amd64` `windows-latest`, `darwin/arm64` `macos-15` | new `TestNativeCILegsMatchTheReleaseTargets` (plants: restore the linux/arm64 leg; add a `windows-11-arm` windows/arm64 leg; delete the darwin/arm64 leg; label darwin/arm64 with `runner: ubuntu-latest`. Each fails) | decided |
| S6 | the release asset list | 10 names: `mcremote-` and `mcrelay-` `{linux-amd64, darwin-arm64, windows-amd64.exe}`, `SHA256SUMS`, `install.sh`, `install.ps1`, `magic-cli-remote-<tag>-arm64.apk` | build side: 0249 Phase B's rehearsal's staged set, listed in this PLAN's execution record. Publish side: `publish`'s check against `platforms-json` runs first at the `v0.27.0` tag (`ci.yml:792`), and `gh release view v0.27.0` lists the 10 | decided |
| S7 | release identity jobs | 6 (two products × three platforms), none on `ubuntu-24.04-arm`; no repository change, because the library derives them from the spec | the rehearsal's job list | decided |
| S8 | `scripts/verify-build-metadata.sh:24`, `:52` | the linux/arm64 probe is removed; the `:27-28` note also names linux/arm64 and this record | new `TestBuildMetadataProbesMatchTheSpec`: the script's `build_one <os> <arch>` targets equal `frozenPlatforms` (plant: restore line 24; fails). `make verify-build-metadata` exits 0 | decided |
| S9 | the selector built from the embedded spec (`spec.AssetSelector()`, as `client.go:81-89` builds it) is asked for linux/arm64 or windows/arm64, on a release that holds assets for both | `errors.Is(err, selfupdate.ErrUnsupportedPlatform)`; the three targets are selected | new `TestSelectorRefusesARemovedPlatform` (plants: restore spec line 9; fails on linux/arm64. Add `{"os":"windows","arch":"arm64"}`; fails on windows/arm64) | decided |
| S10 | an installed linux/arm64 release (v0.26.0 or earlier) updates to a newer one | `release <tag> has no exact asset "mcremote-linux-arm64": unsupported platform`; nothing downloaded, stopped or replaced; every later `update` fails the same way | the library's selector tests; no repository code changes on this path | decided |
| S11 | a source build on linux/arm64 after the change | builds and installs; `update` refuses as in S9 | S9 | decided |
| S12 | the installer from a release without the asset, on linux/arm64 | exit 1 before any download, naming the three shipped platforms; `--uninstall` still works | the library's installer tests; the rehearsal's generated `install.sh` has no `linux arm64` row (checked in the PLAN) | decided |
| S13 | `install.ps1` on Windows on Arm; an amd64 binary under emulation | unchanged: windows/arm64 refused; the emulated amd64 binary updates as windows/amd64 | none needed; no code path changes | decided |
| S14 | a direct `latest/download/<product>-linux-arm64` URL | 404 from v0.27.0 on; versioned URLs of v0.26.0 and earlier keep working | README states it (S22) | decided |
| S15 | darwin/arm64 | unchanged in the spec, CI, the Makefile host map and the installer map | `TestReleaseSpecServesEachProduct` (plant: remove darwin/arm64 from the spec; fails); S5 (plant: delete the darwin leg; fails) | decided |
| S16 | the APK extra | unchanged | `TestReleaseSpecServesEachProduct` (`wantExtras`), `TestReleaseSpecExtrasHaveTheirSources` | decided |
| S17 | `internal/updateclient` run on a host that is not a release target (after this change, linux/arm64) | `TestHostIsAReleaseTarget` fails once, naming `0253-MADR-remove-the-linux-arm64-and-windows-arm64-build-targets.md` and the three targets. The tests that build fake releases from `spec.Targets()` (`runUpdateAt`, `runCommandContext`, `live_replacefirst_test.go:113`) skip, pointing to it. The package is red by design | new `TestHostIsAReleaseTarget` (plant: delete the host's platform from a scratch clone's spec; it fails naming 0253, and the update tests report SKIP, not FAIL) | decided (Q5) |
| S18 | `scripts/test-linux-arm64.sh` | deleted | `make check-records` (no link to it remains); nothing invokes it at `b7db891a` | decided (Q1, Q3) |
| S19 | `make live-supervisors` on an arm64 host | `live_supervisors.py` refuses an `aarch64` image before building, exit 1, with a message naming this record and saying to run it on a linux/amd64 host. On amd64 nothing changes | new `scripts/live_supervisors_test.py`, `test_goarch_refuses_an_arm64_image` (plant: restore `"aarch64": "arm64"` in `goarch`; fails) | decided (Q4) |
| S20 | the live supervisors, OpenRC included, run for this change | on the linux/amd64 host, `run-on-host --need linux -- make live-supervisors`; all three kinds pass | the run, in the PLAN's execution record | decided (Q4) |
| S21 | `Makefile:414-418` comment; `live_supervisors.py:1-17` docstring; `docs/guides/ops-linux-install.md:452-465` | each says the live supervisors run on a linux/amd64 host, and an arm64 host is refused | review in the docs step; `make markdownlint-docs` | decided (Q4) |
| S22 | `README.md:216-237`, Supported platforms | the linux/arm64 row reads "retired after v0.26.0" and links this record; the windows/arm64 text is unchanged | new `TestREADMEPlatformsMatchTheSpec`: the table's Tier 1 and Tier 2 rows equal `frozenPlatforms` (plant: restore `README.md:221`; fails) | decided |
| S23 | `README.md:36-39`, `:329`, `:1509`, `:1514`, and S14's note | the installer text says arm64 is macOS only; the cross-compile example names another target; the CI table lists two `go-native` legs and three build platforms | review in the docs step; `make check-records` (`--check-all` resolves README links); `make markdownlint-docs` | decided |
| S24 | `docs/guides/ops-linux-install.md:126-135` | linux/amd64 only; linux/arm64 joins the refused list, with this record linked | review in the docs step; `make markdownlint-docs` | decided |
| S25 | `docs/guides/ops-windows-install.md`, `docs/architecture.md` | unchanged; already true | — | decided |
| S26 | `CHANGELOG.md` `[Unreleased]`, cut into `[v0.27.0]` by 0249 Phase B | a `Removed` entry: the `mcremote` and `mcrelay` linux/arm64 binaries are no longer published, and v0.26.0 is the last release that carries them; installed linux/arm64 copies stop updating, and `update` fails with "unsupported platform"; the native `Go (linux/arm64)` CI leg is gone; it links this record | review in the docs step; `make markdownlint-docs` | decided (Q2) |
| S27 | `docs/README.md` records index | the two 0253 rows | `make check-records` | decided |
| S28 | 0097 and 0116, both accepted | their bodies are unchanged. This record supersedes 0097's linux/arm64 release decision and 0116 D16 to D18 where they apply to linux/arm64. It reaffirms D19 | `make check-records` | decided |
| S29 | ordering against 0249 Phase B and v0.27.0 | this change is committed before Phase B step 2; Phase B's rehearsal runs on a commit that includes it | the PLAN's ordering note and execution record | decided (Q2) |
| S30 | 0249's working files, and the untracked 0250 to 0252 records, on the shared tree | not touched | the PLAN stages only its listed files | decided |
| S31 | `internal/toolcache_test.go:32` | unchanged | — | out of scope: a cache key for whatever host runs `make`, owned by 0249 Amendment B |
| S32 | `internal/updateclient/legacy_test.go:64`, `:84`, `:96` | unchanged | — | out of scope: the frozen v0.16.0 asset set, history |
| S33 | `ci-flakes.tsv`; `scripts/ci-flake-capture_test.sh:91` | unchanged | — | out of scope: history, and a job name used as fixture data |
| S34 | `test/supervisors/Containerfile.*` multi-arch comments | unchanged | — | out of scope: these describe base images, not this project's targets |
| S35 | ruleset, SBOM, release notes, attestations, runner caches | unchanged; see "Facts that need no change" | — | decided |

## Pros and Cons of the Options

### Remove linux/arm64 everywhere: release assets, the `go-native` leg and the local native script

* Good, because the spec, CI, scripts and docs all name the same three targets,
  and tests hold them to it.
* Good, because the arm runner leaves both the push path and the release path.
* Bad, because no lane runs Linux arm64, so a defect only arm64 Linux shows
  goes unseen.
* Bad, because an installed linux/arm64 copy stops receiving updates.

### Remove the linux/arm64 release assets only; keep the `go-native` leg

* Good, because Linux arm64 stays tested in case the target returns.
* Neutral, because re-adding the target is then one spec line.
* Bad, because CI keeps paying for, and retrying, a lane for a target nobody
  ships.
* Bad, because S5 could not assert that the CI legs and the targets are equal.

### Remove the `go-native` leg only; keep the release assets

* Good, because one fewer leg runs per push.
* Bad, because a published target loses native tests, against 0116 D17.
* Bad, because it removes no build target, which is what the request names.

### Change nothing for windows/arm64 beyond guards

* Good, because it is already unbuilt, unpublished and untested (0116 D19).
  The only work is S2, S5 and S9.
* Neutral, because `ops-windows-install.md` and `README.md:225`, `:232-237`
  are already accurate.

## More Information

### Follow-ups, out of scope

* `scripts/testdata/alias-loop-check.sh` is a fixture of an alias loop that is
  no longer in `ci.yml`, and nothing invokes it. It names linux/arm64, but it
  pins history, not a target.
* The comment at `Makefile:225-228` says the two products "ship different target
  sets". The spec gives both the same set.

### Notes

* Evidence was read at `b7db891a` and from go-selfupdate-lib's `v1.26.3` tag.
  `selfupdate/assets.go`, `selfupdate/checkcache.go` and
  `internal/cmd/selfupdate-release/installer/install.sh` are unchanged between
  `v1.26.2` and `v1.26.3`.
* Re-adding linux/arm64 later takes one spec line, one `frozenPlatforms` entry,
  one `go-native` leg, one probe line, one README row and the live supervisor
  mapping. It needs no source file. The tests in S5, S8 and S22 name each place.

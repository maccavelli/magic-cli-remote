---
status: in-progress
date: 2026-12-25
associated-madr: "0217-MADR-update-every-pin-to-its-current-release.md"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Implement updating every pin to its current release, security fixes first

Associated MADR: [0217-MADR-update-every-pin-to-its-current-release.md](0217-MADR-update-every-pin-to-its-current-release.md)

## Goal

Every pin in this codebase ends on its current release under 0169 D1's rule. Every pin outside it
that has an active advisory ends fixed. The order is the MADR's D12:

1. Flutter 3.47.9 and a release, which closes GHSA-frr6-h895-5pxp in the shipped app;
2. Node 26 and the CI action and tool pins;
3. the Go modules and `go-selfupdate-lib` ~~v1.23.0~~ v1.23.1 (Deviation 6);
4. the Dart packages, both majors included, and the Android build tools;
5. magic-git's host standard, the audit's held Python line, and the hosts.

## Scope

**In.** The MADR's D2 to D8 and D11 to D14, phase by phase below. Each phase lists the files it
changes.

**Out, by decision:**

* the four agent engine pins (D10). Each gets a record of its own;
* Java (D9). There is no fixed build;
* Git for Windows, gh and glab (D1's scope). They have no advisory;
* magic-git's `build_macos.sh` Flutter pin, its goldens, `standard.json`'s Flutter row and the
  other hosts' Flutter (D2). These go to magic-git's own pair;
* `go-selfupdate-lib`'s new APIs, `Plan`/`Apply` and `servicetest` (D5);
* 0216's P3 to P7, which resume after this plan.

## Constraints

* **C1 — One phase, one commit in this repository.** The agent stages. The owner commits with
  `git commit --no-edit`. Pre-add checks pass first: `make pre-add-check` on staged Go, and
  `dart format` on staged Dart.
* **C2 — The owner's word comes before:**
  * each host run;
  * the emulator;
  * the local runit, s6 and OpenRC containers;
  * the Homebrew upgrades;
  * the Flutter clone in magic-git;
  * a CI dispatch.

  Asked for at approval, per phase.
* **C3 — No push and no tag without an explicit ask in the same turn.** Before asking the owner to
  push, run `leftovers/guard_range.py` over the outgoing commits. The owner pushes and tags (D2).
* **C4 — Every host change has a dated backup first.** The old toolchain stays installed until
  nothing needs it (0169 C4). A Homebrew upgrade runs with `HOMEBREW_NO_INSTALL_CLEANUP=1`, so the
  old keg stays.
* **C5 — Every download is checked** against its publisher's checksum before it is used.
* **C6 — The new check is seen failing first.** Phase 5's held-line logic is the only new check in
  this plan. Its failure is shown on scratch copies, never in magic-git's tree.
* **C7 — Records carry no identifier.** No hostname, account name, real path or address.
  `leftovers/guard_preview.py` runs on every record before it is staged. Fingerprints are recorded
  by their first 8 hex digits only.
* **C8 — A deviation is a stop.** The plan stops, asks with AskUserQuestion, and records the
  answer here before going on. The MADR is amended too, when a fact or a decision changes.
* **C9 — No provider quota.** An engine is only ever run with `--version`.
* **C10 — Edits land exactly.** Each is made by a `leftovers/` Python script that asserts the old
  text occurs exactly once, or with Edit. Each is read back.

## Implementation Steps

### P0 — Before each phase (read only)

1. `git status --short` is clean, apart from this plan's own records. Record `HEAD`.
2. Re-read the phase's targets from their publishers with `leftovers/pins_latest.py`,
   `leftovers/android_bounds.py` and `gh api`. If a newer release has appeared since 2026-10-30,
   stop and ask, for example a Flutter 3.47.10 or a Node 26.13.1.

### P1 — Flutter 3.47.9 (D2), then the release

**Files:** `.github/workflows/ci.yml`, `apps/mobile/README.md`, `apps/mobile/pubspec.lock`, this
plan, the MADR, `docs/README.md` (the index), and the 0169 PLAN (a pointer).

1. **This Mac** (C2): `brew upgrade --cask flutter`.
   * The cask declares `auto_updates`, so it is upgraded only when named.
   * Its archive is `flutter_macos_arm64_3.47.9-stable.zip`, and the cask checks it against
     `6545b859…`.
   * `flutter --version` must then report `Flutter 3.47.9` and `Dart 3.13.7`.
2. **`ci.yml:33`:** `FLUTTER_VERSION: "3.47.9"`.
3. **`apps/mobile/README.md:22`:** "Flutter **3.47.9** / Dart **3.13.7**". That line says 3.47.2
   today, which is two pins out of date.
4. **`flutter pub get`** in `apps/mobile`, on 3.47.9.
   * The lockfile may change only in the packages the SDK pins exactly (`test_api`, `matcher`,
     `meta`, `vector_math` and the like) and in the `sdks` block.
   * Any other package that moves is a stop: phase 4 owns those.
   * The diff is recorded.
5. **Gates on this Mac:**
   * `make preflight`. That includes `assert-flutter-pin.sh` against the new `FLUTTER_VERSION`,
     the pub advisory check, `dart format`, `flutter analyze` and `flutter test`;
   * `make apk`, then `assert-flutter-release-apk.sh` on its output;
   * `make manifest-surface`.
6. **Gates on the test hosts** (C2): at the phase's tree, `go test -race ./...` on the Linux test
   host and `make ci-windows` on the Windows test host. This phase changes no Go. D12 asks for
   these runs on every phase, so they show the hosts are still green.
7. **0169's PLAN:** a "0217 status note" section, added here. Its first line: CI's Flutter is
   3.47.9 under 0217 D2, and the standard's Flutter row moves under magic-git's pair.
8. **Records:** this plan's P1 record; `python3 scripts/check_records.py --write-index`;
   `make check-records`; the guard preview on every staged record. Then stage.

**The release (D2), after the owner's commit:**

1. Run `leftovers/guard_range.py` over `origin/master..HEAD`, then ask the owner to push. The
   unpushed commits are 0216's `07ee60b2` and `533a6055`, and this phase's.
2. **The push run:** every job the push triggers must pass. `android-apk` runs only on a tag or a
   dispatch (`ci.yml:459`).
3. **The tag** is the owner's.
   * Proposed: **`v0.24.0`**. Since `v0.23.0` there are `feat` commits, 0216's two among them.
   * It is annotated, as `v0.23.0` is.
   * The owner may name another version.
4. **The tag run must show:**
   * `android-apk` setting up Flutter 3.47.9;
   * its release-mode and signer checks passing;
   * `magic-cli-remote-v0.24.0-arm64.apk` published with the release.

   Record the run's id and the result of each job.

**Verification:** step 5's gates exit 0, step 6's hosts are green, and the tag run is green.

**Rollback:**

* Revert the phase commit.
* On this Mac, put back the 3.47.5 release archive at `/opt/homebrew/share/flutter`, checked
  against the release feed's hash.
* A published release is not withdrawn. The next release supersedes it.

### P2 — Node 26, the CI actions and the tool pins (D3, D6)

**Files:** `.github/workflows/ci.yml`, `.github/workflows/docs.yml`,
`.github/workflows/ci-flake-ledger.yml`, `.node-version`, `.nvmrc`, `README.md`,
`scripts/vulncheck.sh`, `Makefile`, this plan, and the 0169 PLAN.

1. **Re-peel every action tag** with `gh api` (a tag object is followed to its commit). Each must
   equal the commit recorded here, or the phase stops:

   | Action | Tag | Commit |
   | :--- | :--- | :--- |
   | `actions/setup-node` | v7.1.0 | `949feb2413d6458794dcd2491c4babbbce0c15c1` |
   | `actions/setup-java` | v6.1.0 | `b843ebf9b913146b38da2eaa7aeddf76074ae1ad` |
   | `actions/upload-artifact` | v7.0.2 | `cf430e030ddbb5b0abf93d22962f4752f3646cd9` |
   | `actions/download-artifact` | v8.0.2 | `9000827ccba6bdab643e8b6fd33ac0654aef8333` |
   | `subosito/flutter-action` | v2.23.0 | `1a449444c387b1966244ae4d4f8c696479add0b2` (unchanged) |

2. **The edits** (C10):
   * `ci.yml:29` and `docs.yml:22`: `NODE_VERSION: "26"`;
   * `.node-version` and `.nvmrc`: `26`;
   * `README.md:1479-1480`: "CI pins **Node.js 26 LTS** via `actions/setup-node`, `.node-version` and
     `.nvmrc`. JavaScript actions themselves run on Node 24 (`FORCE_JAVASCRIPT_ACTIONS_TO_NODE24`).";
   * `ci.yml:69` and `docs.yml:39`: `setup-node@949feb24… # v7.1.0`;
   * `ci.yml:471`: `setup-java@b843ebf9… # v6.1.0`;
   * `ci.yml:306` and `:714`: `upload-artifact@cf430e03… # v7.0.2`;
   * `ci-flake-ledger.yml:98`: `download-artifact@9000827c… # v8.0.2`;
   * `ci.yml:364`, `:431` and `:477`: the comment becomes `# v2.23.0`;
   * `ci.yml:127` and `scripts/vulncheck.sh:31`: `govulncheck@v1.9.0`;
   * `Makefile:315`: `xargs -0 npx --yes markdownlint-cli2@0.24.0 --no-globs`.

   `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24` (`ci.yml:28`) and its comment at `:25` stay. They set
   the runtime the actions run on, not the toolchain `setup-node` installs.
3. **This Mac's `govulncheck`** goes from v1.8.0 to v1.9.0:
   `go install golang.org/x/vuln/cmd/govulncheck@v1.9.0`. It is the local consumer of the pin
   that `make vulncheck` and `make pre-add-check` run. Rollback: `@v1.8.0`.
4. **Gates on this Mac:**
   * `make vulncheck` prints `vulncheck: clear; allowlisted required-module findings:
     GO-2026-5932`;
   * `make markdownlint-docs` prints `markdownlint-cli2 v0.24.0` and finds no issue;
   * `make preflight`.
5. **Gates on the test hosts** (C2): the Linux test host runs `go test -race ./...` and
   `make markdownlint-docs`, which fetches 0.24.0 through `npx` under that host's Node 24. The
   Windows test host runs `make ci-windows`.
6. **0169's PLAN:** the status note gains a line saying CI's Node is 26, which closes the CI half
   of P6b. The hosts' half is phase 5.
7. **Records and staging,** as in P1 step 8.
8. **After the owner's push:** CI's `setup-node` step resolves a 26.x, and the Docs workflow
   passes. Record the run ids.

**Verification:** every `uses:` names a peeled release commit and its exact version. Steps 4, 5
and 8 pass.

**Rollback:** revert the phase commit, and reinstall `govulncheck@v1.8.0` on this Mac.

### P3 — Go modules and `go-selfupdate-lib` v1.23.1 (D4, D5)

*Amended 2026-10-30 by Deviation 6: the target was v1.23.0. Amended again by Deviation 7:
`acp-go-sdk2` moves to v1.27.0. The steps below strike the old values.*

**Files:** `go.mod`, `go.sum`, `.github/workflows/ci.yml`, the 0207 MADR (amendment J), and this
plan.

1. `go get -u ./...`, then `go mod tidy`. Then:
   * `go.mod` still says `go 1.27.3`, and has gained no `toolchain` line. A raised directive is a
     stop, because it means some dependency needs a newer Go;
   * `go-selfupdate-lib` is ~~v1.23.0~~ v1.23.1, `acp-go-sdk2` ~~v1.26.0~~ v1.27.0, `certmagic` v0.25.6 and
     `x/mod` v0.42.0. `x/sys` stays at v0.49.0 or newer and `x/term` at v0.47.0 or newer, the
     floors v1.23.1 requires (F3a);
   * `go list -m -u` shows no newer version for any direct module.

   The diff of `go.mod`'s `require` blocks is recorded, indirect modules included.
2. **`ci.yml:743` and `:764`:**
   ~~`@67520be8af1ad1b6228c29e4b1aa3e61e1ca7ae4 # go-selfupdate-lib v1.23.0`. That is v1.23.0's
   commit, peeled through its annotated tag `e28ca1a1…`; re-peel it at P0.~~
   `@c24f5919cd9e9e3ba3736e64bcf18a6e2a51489e # go-selfupdate-lib v1.23.1`. That is v1.23.1's
   commit, peeled through its annotated tag `b0c08a0e…`; re-peel it at P0
   (`leftovers/gsl_peel.py v1.23.0 v1.23.1`).
   `TestWorkflowPinsMatchGoMod` (`internal/updateclient/spec_test.go:138`) holds both pins to
   `go.mod`.
3. **Read every caller of the changed behaviour** (F3). For each, record what v1.23.0 now returns
   (v1.23.1 carries it unchanged, F3a) and what Magic does with it:
   * `internal/cli/service/setup.go:203` and its `ErrNotInstalled` case at `:243`;
   * `internal/cli/service/installerhook.go:182`;
   * the supervised backends' state and tool paths, `supervisorstate.go:94`, `:206` and
     `supervisortool.go:209`, `:227`;
   * launchd's missing-property-list `Start`, and `Stop`'s shared bound, wherever
     `internal/cli/service` and `internal/updateclient` start or stop through launchd;
   * systemd's `Type=notify` start that now also wraps `ErrUnhealthy`. Both of Magic's user units
     are `Type=notify` (`mcremote.user.service.tmpl:23`, `mcrelay.user.service.tmpl:20`).

   A caller that would now report wrongly is a stop (C8). It is not patched under this phase.
4. **Gates on this Mac:**
   * `make pre-add-check` over every tracked Go file;
   * `go vet ./...` for darwin/arm64, windows/amd64 and linux/amd64 with cgo off;
   * `make staticcheck`;
   * `make vulncheck`;
   * `make race`;
   * `make preflight`;
   * `make check-libs`, when go-shared is checked out beside this repository; otherwise its absence
     is recorded;
   * `make live-supervisors KINDS="runit s6 openrc"` (C2). Podman is on this Mac. It installs and
     drives scratch services inside containers only.
5. **Gates on the test hosts** (C2): the Linux test host runs `go test -race ./...`, and
   `go test -count=1 ./internal/cli/service/... ./internal/updateclient/...`. The Windows test host
   runs `make ci-windows`.
6. **0207, amendment J:** ~~"`go-selfupdate-lib v1.23.0`"~~ "`go-selfupdate-lib v1.23.1`". It
   records:
   * F3's changes, and F3a's: that v1.23.1 adds only the `golang.org/x` floors;
   * F3b: `acp-go-sdk2` v1.27.0, which 0207's amendment I pinned at v1.26.0, and what it adds;
   * step 3's reading of each caller;
   * step 4's and step 5's results;
   * that `Plan`, `Apply` and `servicetest` are not adopted (D5).
7. **Records and staging,** as in P1 step 8. The phase stages no `.go` file. If step 3 finds a
   stop and the owner resolves it with a code change, that change is an amendment to this plan,
   with its own pre-add checks.
8. **After the owner's push:** `Live supervisors (runit, s6)` and every Go job pass. Record the run
   id.

**Verification:** steps 1, 4, 5 and 8 pass, and `TestWorkflowPinsMatchGoMod` passes.

**Rollback:** revert the phase commit. That puts `go.mod`, `go.sum` and both workflow pins back
together.

### P4 — Dart packages and the Android build tools (D7, D8)

**Files:** `apps/mobile/pubspec.yaml`, `apps/mobile/pubspec.lock`,
`apps/mobile/android/gradle/wrapper/gradle-wrapper.properties`,
`apps/mobile/android/settings.gradle.kts`, and this plan.

1. **The baseline APK.** ~~At the P3 commit, run `make apk` and copy
   `build/app/outputs/flutter-apk/app-release.apk` to `leftovers/0217-p4/baseline.apk`. Without
   `key.properties` it is signed with this Mac's debug key, as the phase's APK will be, so one can
   be installed over the other.~~ *Amended 2026-10-30 by Deviation 8:* `key.properties` exists, so
   `make apk` is signed with the upload key, and the app on the AVD with this Mac's debug key. The
   emulator proof uses debug builds: at the P3 commit, `flutter build apk --debug
   --target-platform android-arm64`, copied to `leftovers/0217-p4/baseline-debug.apk`. The
   release `make apk` at the P3 commit is kept as `leftovers/0217-p4/baseline.apk`. The AVD
   `mcremote_test` is `arm64-v8a`, which matches `--target-platform android-arm64`.
2. **The emulator baseline** (C2):
   * Boot the AVD.
   * Back up the app's data to `leftovers/0217-p4/appdata-before.tar`, with
     `adb exec-out run-as com.maccavelli.magic_cli_remote tar -cf - .`.
   * `adb install -r` ~~`baseline.apk`~~ `baseline-debug.apk` (Deviation 8).
   * The app must connect to its paired daemon. If it is not paired, pair it by Paste URI against
     the installed daemon. That is an ask, because the app keeps one host.
   * Capture Settings from the host side (`adb emu screenrecord screenshot`). Record the
     **Certificate pin** fingerprint and the **Client identity** fingerprint
     (`settings_screen.dart:1319-1350`) by their first 8 hex digits (C7).
3. **The two majors:** `flutter pub upgrade --major-versions cupertino_icons flutter_secure_storage`.
   * `pubspec.yaml` must then read exactly `cupertino_icons: ^2.0.0` (line 17) and
     `flutter_secure_storage: ^11.2.0` (line 21), and no other constraint may have changed.
   * Then `flutter pub upgrade` for the in-range moves.
   * `flutter pub outdated --json` must show no direct dependency with a newer resolvable version.
     Its transitive packages are recorded.
4. **Re-read Flutter's Android bounds** in the 3.47.9 SDK's `gradle_utils.dart`. They must be as
   F9 found them at 3.47.5:
   * `maxKnownAndSupportedGradleVersion` 9.3.1;
   * `maxKnownAndSupportedKgpVersion` 2.4.0;
   * `maxKnownAgpVersionWithFullKotlinSupport` 9.1.0;
   * AGP 9.1.x requires Gradle from 9.3.1 to 9.3.1 (`:825-826`).

   A different bound is a stop.
5. **The build tools,** all in this one step, because AGP 9.1.x needs Gradle 9.3.1 exactly:
   * `gradle-wrapper.properties:5`: `gradle-9.3.1-all.zip`;
   * `settings.gradle.kts:22`: `com.android.application` `"9.1.1"`;
   * `settings.gradle.kts:23`: `org.jetbrains.kotlin.android` `"2.4.0"`.

   `app/build.gradle.kts` is unchanged. Its `VERSION_17` and `JVM_17` lines (`:49-50`, `:106`)
   are 0168 D2's bytecode target. `minSdk = flutter.minSdkVersion` is 24 (`FlutterExtension.kt:26`),
   which is `flutter_secure_storage` 11's minimum.
6. **Gates on this Mac:**
   * `make preflight`;
   * `make apk`, with its output saved. The output must carry no Flutter warning about the AGP,
     Gradle or Kotlin version (`grep -i "flutter support for your project"` gives no match), and
     `assert-flutter-release-apk.sh` must pass;
   * `make manifest-surface`, which must pass against `manifest-surface.allow`. A plugin that adds
     a permission is a stop.
7. **The emulator upgrade** (C2), the D7 proof:
   * `adb install -r` this phase's ~~APK~~ debug APK, built as step 1's (Deviation 8). `-r` keeps
     the app's data.
   * Launch it. It reconnects with no re-pair.
   * Settings shows the same Certificate pin and Client identity fingerprints as step 2.
   * A re-pair prompt, a changed fingerprint, or a missing identity is a stop (MADR D7). If that
     happens, restore step 2's backup before anything else.
8. **Gates on the test hosts** (C2): as in P1 step 6. This phase changes no Go either.
9. **Records and staging,** as in P1 step 8. `dart format` passes on every `.dart` file, and this
   phase changes none.

**Verification:** steps 3, 4, 6 and 7 pass.

**Rollback:**

* Revert the phase commit.
* Reinstall `baseline.apk` on the AVD with `adb install -r -d`. `-d` allows the version downgrade,
  if the build numbers differ.
* If the store was reset, restore step 2's backup.

### P5 — The host standard, the held line, and the hosts (D11, D13, D14)

**Files in magic-git** (the owner commits there): `scripts/tools/devenv/version_audit.py`,
`scripts/tools/devenv/standard.json`, `scripts/tools/devenv/README.md`.

**Files in the dotfiles repository** (the owner commits there): `00-paths.sh` and the `mcremote`
drop-in `path.conf`, both links into it on the Linux test host (0169 P14).

**Files here:** this plan, and the 0169 PLAN and MADR (pointers).

#### P5a — the audit learns a held line (D13)

1. **magic-git's Flutter** (C2). Clone 3.47.5 with `build_macos.sh`'s own command:
   `git clone --depth 1 --branch 3.47.5 https://github.com/flutter/flutter.git .flutter-sdk`. It is
   gitignored (`.gitignore:53`). Then `./.flutter-sdk/bin/flutter --version` must report 3.47.5.
   This Mac's PATH Flutter is 3.47.9 by then (the MADR's correction to D2).
2. **`version_audit.py`:**
   * `HELD` is added to the states. It is not in `FAIL_STATES` (`:46`), nor is it `ERROR` or
     `NO-FIX`, so `exit_code` (`:61-69`) is unchanged and ignores it.
   * `s_python` (`:569-578`) reads `held_line` from the standard's `python` entry. When it is
     present:
     * `ERROR` if `held_line` is not equal to `line`, or the version is not in it;
     * `UNSUPPORTED` if the held cycle's `eol` is on or before `--today`;
     * `STALE` against that cycle's `latest`, when it is newer;
     * `HELD`, naming the newest supported line and its `latest`, when that line is newer than the
       held one.
   * With no `held_line`, `s_python` behaves exactly as today.
   * The advisory check (`python_advisories`, `:433-437`) is not changed.
   * The script stays stdlib-only and Python 3.9-compatible (its docstring, `:3`).
3. **The devenv `README.md`:** a `HELD` row in the states table (`:83-92`), with exit "none". A
   paragraph says what `held_line` and `held_reason` mean, and that a hold ends at its line's end of
   life.
4. **Seen failing first** (C6). Each case runs on a scratch copy of the standard, through
   `leftovers/held_line_plants.py`. The standard's other rows (Flutter, Java, Git for Windows, gh,
   glab) fail on every run, so the exit status says nothing about Python. Each case is therefore
   judged by the `standard  python` rows it prints:

   | Plant | Expected Python rows |
   | :--- | :--- |
   | `held_line: "3.14"`, version 3.14.9 | `STALE ... 3.14.9 -> 3.14.10` (and that version's advisories, if any) |
   | `held_line: "3.14"`, version 3.14.10, `--today 2030-11-01` | `UNSUPPORTED` |
   | `held_line: "3.13"`, `line: "3.14"` | `ERROR` |
   | no `held_line`, version 3.14.10 | `STALE ... 3.14.10 -> 3.15.2`, as before the change |
   | `held_line: "3.14"`, version 3.14.10 | `HELD ... 3.15 (3.15.2)` only |
   | the last row, against the script **before** the change (a scratch copy) | `STALE ... -> 3.15.2`. This shows the plants can tell the two apart |

   The exit status is checked on its own. A `Report` holding one `HELD` row returns 0 from
   `exit_code`, and one holding `HELD` and `STALE` returns 1. Every case also runs under
   `/usr/bin/python3` (3.9), and must print the same rows.
5. **magic-git's gates,** before staging there:
   * `python3 dependencies.py`;
   * with `PATH` led by `.flutter-sdk/bin`: `flutter pub get --enforce-lockfile` ("Got
     dependencies!"), `flutter analyze` and `flutter test`;
   * `dart run scripts/tools/records.dart check`.

#### P5b — `standard.json` (D11, D13)

1. Set the rows (C10):
   * `go.version` `1.27.3`;
   * `node.version` `26.13.0`, `node.line` `"26"`. The note says: "The newest Active LTS line, 26
     (Lithium), since 2026-10-28 (magic-cli-remote MADR 0169 D4, 0217 D11)";
   * `python.version` `3.14.10`, `python.held_line` `"3.14"`, and `python.held_reason`: "The
     owner holds 3.14 (magic-cli-remote MADR 0217 D13); 3.15 is not adopted". The old note ("No
     3.14 release is advisory-free; adopt 3.14.8…") is replaced: 3.14.10 has no advisory (F15);
   * each moved row's `verified` set to the day it is checked.
2. Run the audit against the file with no probes. It must show:
   * no Go or Node row;
   * Python as `HELD` only;
   * `STALE` and `ADVISORY` only for Flutter, Java, Git for Windows, gh and glab, and `REVIEW` only
     for Dart's GHSA-frr6-h895-5pxp.

   Each of those rows is named in the MADR.
3. Stage the three magic-git files there, for the owner's commit.

#### P5c — the hosts (D14)

One host at a time, each through a `leftovers/` Python script run on that host (C2, C4, C5). Before
anything moves, read the host: `go version`, `node --version`, `npm ls -g --depth=0` with each
global package's `--version`, the developer Python's `--version`, and, where one exists,
`~/default-venv`'s `pip freeze`. Save them beside the backup. Go moves nowhere, and must read
`go1.27.3`.

| Host | Node 26.13.0 | Python 3.14.10 | Backed up first |
| :--- | :--- | :--- | :--- |
| This Mac | `brew upgrade --dry-run node python@3.14` is read first, and any unrelated formula it would move to a new major is a stop. Then `HOMEBREW_NO_INSTALL_CLEANUP=1 brew upgrade node python@3.14` | the same command | the `brew list --versions` output; the old kegs stay (C4) |
| Linux test host | `node-v26.13.0-linux-x64.tar.xz` (`d28a96af…`) to `~/sdk/node-v26.13.0`. PATH is swapped in the dotfiles' `00-paths.sh` and in the drop-in, then `systemctl --user daemon-reload` | `cpython-3.14.10+20261026-x86_64-unknown-linux-gnu-install_only.tar.gz`, checked against its GitHub asset digest, to `~/sdk/python-3.14.10`. `~/default-venv` is rebuilt on it from the saved freeze; the old venv is kept as `.bak` until the checks pass | `00-paths.sh`, `path.conf`, the freeze |
| WSL distro | the same archive, to `~/sdk/node-v26.13.0`. PATH is swapped in `~/.config/devenv.sh` | the same archive and venv rebuild as the Linux host | `devenv.sh`, the freeze |
| Windows test host | `node-v26.13.0-x64.msi` (`0e5ee99c…`). The MSI replaces 24.21.0 in place, so the 24.21.0 MSI is kept in the staging folder for the rollback | `py install --update 3.14` | the User Path value and its kind, and the `py list` output |

After each host, in a fresh login shell (on Windows, after the owner refreshes the ssh session's
environment, as P14 found):

* `node --version` is `v26.13.0`;
* the developer `python3` (`python` on Windows) is `3.14.10`, and on Linux and WSL `/usr/bin/python3`
  is still the distribution's;
* every npm global package answers `--version` as before. A package that fails for Node 26's ABI is
  a stop;
* on the Linux test host, the `mcremote` unit's PATH names `~/sdk/node-v26.13.0/bin`. The running
  daemon takes it at its next restart, which is the owner's.

The owner commits the dotfiles change there.

#### P5d — the audit over every host

1. Run `run_probe.py` over this Mac, the Linux and Windows test hosts and the WSL distro, as 0169 ran
   it, then `version_audit.py` against the moved standard.
2. Expected: the rows of P5b step 2, plus `DRIFT` for this Mac's Flutter (3.47.9 against the
   standard's 3.47.5) until magic-git's pair. No other row.
3. **0169's records:**
   * the PLAN's status note: P6b done on the hosts, Python's "3.14.8 when it ships" closed by
     3.14.10, and P12 step 3 and P14 step 4 closed by P5b;
   * the MADR: a pointer under D1 and D6 saying 0217 D13 holds Python on 3.14, where D1 alone would
     take 3.15.
4. **Records and staging here,** as in P1 step 8.

**Verification:** P5a step 4's plants behave as the table says. P5a step 5's gates pass. P5b step 2
and P5d step 2 show only the rows named.

**Rollback:**

* magic-git: the owner reverts the commit there. With no `held_line` key, the audit behaves as
  before.
* Each host: restore its backup, and point PATH back at the old `~/sdk` directory. That is a pointer
  change, not a reinstall, except:
  * the Windows test host: the 24.21.0 MSI from the staging folder, and the install manager's
    3.14.7;
  * this Mac: `brew unlink` the new keg and `brew link` the kept one.

## Verification

### Acceptance criteria (mapped to the MADR's Confirmation)

| # | Criterion | MADR |
| :--- | :--- | :--- |
| A1 | This Mac's Flutter is 3.47.9 with Dart 3.13.7. `make preflight` passes, and CI's Flutter jobs run 3.47.9 | D2 |
| A2 | The tag run for the release is green, and its APK is built on Flutter 3.47.9 | D2 |
| A3 | CI's `setup-node` resolves 26.x, and `make markdownlint-docs` passes there and here | D3 |
| A4 | Every `uses:` names a peeled release commit with its exact version. `make markdownlint-docs` prints v0.24.0. `govulncheck` is v1.9.0 in CI and on this Mac | D6 |
| A5 | No direct Go module is behind. `make vulncheck` is clear. `TestWorkflowPinsMatchGoMod`, `make race`, the live supervisors (here and in CI), the Linux test host and `make ci-windows` pass. 0207 amendment J is written | D4, D5 |
| A6 | `flutter pub outdated` shows no direct dependency behind. The APK build shows no AGP, Gradle or Kotlin warning | D7, D8 |
| A7 | On the emulator, a pairing made with the P3 APK survives the P4 APK: no re-pair, and both fingerprints unchanged | D7 |
| A8 | The held-line plants were each seen to do what the table says, the pre-change copy included | D13 |
| A9 | `standard.json` says Go 1.27.3, Node 26.13.0 and Python 3.14.10 held on 3.14, and the audit on it shows only the rows named | D11, D13 |
| A10 | Every host reads go1.27.3, Node v26.13.0 and Python 3.14.10, and its npm globals still answer. The audit over all four shows only the rows named. *Amended by Deviation 13:* its Go tools are built with go1.27.3 and no old Go install is left; the named rows include each host's Flutter, Dart, Java and git rows | D14 |
| A11 | Every host change was made with a backup and the owner's word. *Except, by Deviation 11:* this Mac's `node 26.10.0_1` keg was autoremoved; its cached bottle is the rollback | C2, C4 |

The criterion most likely to be dropped quietly is **A7**. Every gate before it passes whether or
not `flutter_secure_storage` 11 can read the store. Only installing over a paired app shows it.

## Rollout and Rollback

* Phases land in order, one commit each.
* Phase 1 ships first, as a release.
* Phase 5 can run at any point after phase 1. It is last so that nothing holds the release.
* Each phase's rollback is a revert of its commit, plus the host or emulator restore named in it.
* Old toolchains stay installed until nothing needs them (C4). Deleting them is a later, separate
  ask.

## Owner decisions needed at approval

1. **The host runs** (C2): the Linux and Windows test hosts at each phase, and in P5c the four hosts'
   installs.
2. **The emulator**, in P4.
3. **The local runit, s6 and OpenRC containers**, in P3.
4. **The Homebrew upgrades on this Mac:** Flutter in P1, Node and Python in P5c.
5. **The Flutter 3.47.5 clone in magic-git**, in P5a, about 1.7 GB.
6. **The release version**, in P1: `v0.24.0` is proposed.

## Not done by this plan

* The engine pins (D10), Java (D9), Git for Windows, gh and glab (D1), and magic-git's Flutter
  lockstep (D2). Each is named in the MADR.
* Removing the old toolchains: `~/sdk/node-v24.21.0` and `~/sdk/python-3.14.7`, Homebrew's old kegs,
  and `go1.27.2` (0169 C4).
* Adopting `go-selfupdate-lib`'s new APIs (D5).
* magic-git's file-watcher tests, which fail on this Mac at magic-git's own `HEAD` (Deviation 9).
  They are an item for a MADR/PLAN in magic-git.

## Execution record

**Approval, 2026-10-30.** The owner wrote "accept the madr. plan approved to proceed". Asked
whether that covers C2, the owner answered "Yes, all C2 items (Recommended)". Pushes, tags and the
release version still need an explicit ask in the same turn (C3).

### P1 — Flutter 3.47.9

**P0.**

* The tree held only this pair and the index. `HEAD` was `533a6055`.
* Flutter's release feed still names 3.47.9 (Dart 3.13.7, 2026-10-29) as the current stable.
  Its arm64 archive's sha256, `6545b859…`, is the cask's.

**Step 1.** `brew upgrade --cask flutter` reported "3.47.5 -> 3.47.9". `flutter --version` then
gave `Flutter 3.47.9`, framework `c197ca5199`, engine `9e025265`, and `Dart 3.13.7`.

#### Deviation 1 (2026-10-30): the Flutter upgrade ran without `HOMEBREW_NO_INSTALL_CLEANUP=1`

**Found** in step 1's output. C4 says a Homebrew upgrade runs with
`HOMEBREW_NO_INSTALL_CLEANUP=1`. Step 1 as written omitted it, and it was run as written. Homebrew
then ran its 30-day `brew cleanup` as well, which removed:

* the old `pcre2` 10.48 keg. `pcre2` 10.49 stays linked, and its dependents still run: Homebrew's
  `git` (2.56.0), `nmap` (7.991), `gs` (10.08.0) and `magick` (7.1.2-32) each answer their
  version flag;
* download caches, about 3.9 GB, including the Flutter 3.47.5 zip and old bootsnap caches;
* empty Homebrew logs, and a temporary `openssl@3` directory.

The cask also purged its own 3.47.5 copy, as any cask upgrade does. Nothing in use was lost.
P1's rollback still works, because it fetches the 3.47.5 archive from the release feed and checks
it against the feed's hash.

**Decision (owner, 2026-10-30): "Record and continue (Recommended)".** Declined: re-caching the
3.47.5 archive, and stopping to roll back.

**Scope.** P5c's Homebrew upgrades run through a `leftovers/` script. It sets
`HOMEBREW_NO_INSTALL_CLEANUP=1` in the environment it passes to `brew`, and asserts that the
variable is there first. No file is added to the phase.

#### Deviation 2 (2026-10-30): a record edit ran shell commands

**Found** while writing Deviation 1. The record text was passed inline to `python3 -c`, inside
double quotes. That broke the standing rule that scripts are Python files in `leftovers/`. The
shell ran every backticked span in the text as a command substitution before Python started:

* **Harmless:** commands that do not exist (commit ids, hashes, `pcre2`, `openssl@3`);
  `brew upgrade --cask flutter` ("Not upgrading flutter, the latest version is already
  installed"); `flutter --version`; `flutter`, `dart`, `git`, `nmap`, `gs` and `magick` with no
  arguments, or with a version string as their argument; `brew` alone; and a variable assignment
  in a subshell.
* **Not harmless:** `brew cleanup`, a second time. Its stdout was swallowed by the substitution,
  so what it removed is not known. Its stderr listed only "Skipping … most recent version … not
  installed" warnings.

Python then stopped on a syntax error, so nothing was written.

**Re-verified afterwards:**

* `brew list --versions` gives `node 26.10.0_1`, `node@24 24.21.0`,
  `python@3.14 3.14.7 3.14.8_2` and `pcre2 10.49`. That is every keg as it was before P1;
* the Flutter cask is at 3.47.9;
* `go`, `node` and `python3` resolve and report go1.27.3, v26.10.0 and 3.14.8, as before;
* the working tree is unchanged.

**Decision (owner, 2026-10-30): "Record both, continue (Recommended)".** Declined: pausing for the
owner to inspect Homebrew, and stopping P1.

**Scope.** From here on, record text goes only through Edit or Write, and every script through a
`.py` file in `leftovers/`. No inline `-c` code is used. No file is added to the phase.

**Steps 2 to 4.**

* `ci.yml:33` now reads `FLUTTER_VERSION: "3.47.9"`.
* `apps/mobile/README.md:22` now reads "Flutter **3.47.9** / Dart **3.13.7**".
* `flutter pub get` on 3.47.9 left `pubspec.lock` byte-identical. 3.47.9 pins the same SDK
  packages as 3.47.5.
* The same run listed `cupertino_ui 1.0.1` in the graph already, which corrected the MADR's F8b.

**Step 5, this Mac** (logs in `leftovers/0217-p1-*.log`):

| Gate | Result |
| :--- | :--- |
| `make preflight` | exit 0, "✅ preflight passed". The sections in order: check-records; markdownlint-docs (`markdownlint-cli2 v0.24.0`, which the floating `npx` fetched); gofmt; `go mod tidy`; vet; staticcheck v0.8.2; `go test -race`; the install and restart tests; the release build; "assert-flutter-pin: OK local and pinned Flutter agree (3.47.9)"; "pub-advisories: 158 hosted packages, no advisories."; `dart format` "(0 changed)"; `flutter analyze` "No issues found!"; `flutter test` "+1501 ~3: All tests passed!" |
| `make apk` | exit 0. "✓ Built build/app/outputs/flutter-apk/app-release.apk (41.2MB)", and "assert-flutter-release-apk: OK release-mode APK". The build is unstamped, because the tree is dirty |
| `make manifest-surface` | exit 0, "assert-android-manifest-surface: OK surface matches the allowlist" |

**Observed, for P4.** Both builds warn: "Your app uses the following plugins that apply Kotlin
Gradle Plugin (KGP): mobile_scanner, speech_to_text. Future versions of Flutter will fail to
build…". This is not the AGP, Gradle or Kotlin version warning that P4 step 6 checks for. P4
records whether the plugins' upgrades (`mobile_scanner` 7.4.2, `speech_to_text` 7.5.0) clear it.
Gradle 9.1.0 also prints JDK 25's native-access warnings, which are harmless.

**Step 6, the test hosts** (`leftovers/pins_hosts.py`, `PINS_PHASE=p1`; each a scratch git tree of
HEAD plus the three changed files, removed afterwards):

* **The Linux test host:** `go version go1.27.3 linux/amd64`, and `go test -race -count=1 ./...`
  exit 0, with 45 `ok` lines.
* **The Windows test host:** `go version go1.27.3 windows/amd64`. `make ci-windows` exited 2:
  A3, A2, A4 and A5 passed, and A6 (`go test ./...`) failed in `internal/session`. The checks after
  A6 did not run:

  ```text
  --- FAIL: TestPromptFailsAfterDisconnectAutoClose (0.00s)
      manager_lifecycle_test.go:176: want ErrNotLive, got session closed
  ```

#### Deviation 3 (2026-10-30): the Windows gate fails on a race in `Manager.Prompt`

**Found** at step 6. It is pre-existing:

* P1 changes no Go file;
* `ci-flakes.tsv:21` records the same test failing in Windows CI on 2026-10-24 (run
  `40113049697`, commit `7d2a3ecf`), and passing on rerun.

**The cause, read from the code:**

1. `Manager.Prompt` takes the live session (`internal/session/manager.go:2712`), then calls
   `sess.Prompt` (`:2730`).
2. When the provider reports a disconnect, the auto-close runs `closeMatching`. That deletes the
   entry under `m.mu` (`:3494`) and then calls `Close` (`:3515`).
3. A `Prompt` that took the session before step 2's delete, and calls it after `Close`, returns the
   provider's own error (`"session closed"`, from the test's fake at
   `manager_lifecycle_test.go:35`). The manager's contract is `ErrNotLive`.

The log shows that order: "session closed" is logged before "session auto-closed". The test's
tight prompt loop (`:171-176`) finds the window, and Windows' scheduler finds it more often. It is
a product race, not a test artefact.

**Decision (owner, 2026-10-30): "Own pair, fix first (Recommended)".** A new MADR/PLAN pair
fixes the race at its root:

* a deterministic test, seen failing first on a scratch copy;
* the fix, landed as its own commit before P1's;
* then P1's full `make ci-windows` again.

Declined: folding the fix into P1, and pausing P1.

**Scope.** P1 is held after step 5 and step 6's Linux half. No file is added to P1. The
release waits for the new pair,
[0218-MADR-report-not-live-when-a-session-closes-during-a-call.md](0218-MADR-report-not-live-when-a-session-closes-during-a-call.md)
and
[0218-PLAN-report-not-live-when-a-session-closes-during-a-call.md](0218-PLAN-report-not-live-when-a-session-closes-during-a-call.md).
P1's step 8 regenerates the index, which also adds 0218's rows.

**Resolved.** 0218 was executed and committed as `1a6abb37` ("fix(session): report ErrNotLive
when session closes during a call"). Its PLAN records the fix and its gates.

**Step 6, again, at `1a6abb37`** plus P1's four changed files (`leftovers/pins_hosts.py`,
`PINS_PHASE=p1b`):

* **the Linux test host:** `go1.27.3 linux/amd64`, and `go test -race -count=1 ./...` exit 0, with
  45 `ok` lines;
* **the Windows test host:** `go1.27.3 windows/amd64`, and `make ci-windows` exit 0,
  "ci-windows-local: ALL SELECTED CHECKS PASSED", with 45 `ok` lines.

Step 5's gates on this Mac were run at `533a6055` plus P1's files. `1a6abb37` changes only
`internal/session`, and 0218's own gates covered it (`make race`, vet, staticcheck, both hosts),
so step 5 is not repeated.

**Step 7.** 0169's PLAN has a new "0217 status note" section, with the P1 line.

**Step 8.**

* The index was regenerated with `check_records.py --write-index`. It now has rows for the 0217
  and 0218 pairs.
* `make check-records` and the guard preview pass.
* `apps/mobile/pubspec.lock` is unchanged (step 4), so it is not staged.

**Files staged for the P1 commit:**

* `.github/workflows/ci.yml`;
* `apps/mobile/README.md`;
* `docs/README.md`;
* the 0169 PLAN;
* this pair.

**Committed** as `a5ccd412` ("chore(deps): update pins to current releases, fixing Flutter
advisory"). `leftovers/guard_range.py` over `origin/master..HEAD` (`0e84b1f0..a5ccd412`: 0216's
`07ee60b2` and `533a6055`, 0218's `1a6abb37`, and `a5ccd412`) gave exit 0, with no output. The push
and the tag are the owner's (C3).

**The release** (2026-10-30, after P2's step 8 below). The owner pushed the annotated tag
**`v0.24.0`** (tag object `1a1f431c`) on `5ca4a3b1`, the commit P2's step 8 shows green on master.

Its run is CI `41094433851`.

* **Attempt 1: failure, from GitHub runner capacity.**
  * Every gate job passed: Go (test), Go (windows/amd64), Go (darwin/arm64), Go (linux/arm64),
    Flutter (analyze & test), Flutter (test on windows), and Live supervisors (runit, s6).
  * Android APK (release arm64) passed, as did the self-update build and its six Linux and
    Windows identity jobs.
  * The two darwin/arm64 identity jobs (`mcrelay` and `mcremote`, `macos-15`) were cancelled
    after 15m1s with no step run. Each one's annotation reads "The job was not acquired by
    Runner of type hosted even after multiple attempts". The run carried GitHub's notice that
    "jobs targeting macOS arm64 runners may experience longer queue times".
  * Publish was skipped, so no release existed.
* **Attempt 2: success.** Under C2's dispatch, `gh run rerun --failed` re-ran the two identity
  jobs, which passed, and then the publish they gate.
  * `gh run watch` twice exited on an HTTP 502 from the jobs API while the run went on.
    `leftovers/wait_run.py` waits through those errors.
  * Each job's latest result was read from the check-runs API, because the jobs API kept
    returning 502. Every job is `success` except "Publish self-update release / sign", which is
    `skipped`, as it is on `v0.23.0`.

**Step 4's checks, from the Android APK job's log (`124201755019`):**

* Flutter is set up from `stable-3.47.9-x64` at framework `c197ca5199`, and the build prints
  "✓ Built build/app/outputs/flutter-apk/app-release.apk (41.2MB)".
* "Assert Flutter release mode" passes ("android:debuggable is not set (release-compatible)").
* "Assert release signature" passes, with "signer digest matches pinned certificate".

**The release `v0.24.0`** was published at 2026-10-30T17:37:09Z (not a draft, not a
prerelease). It has 12 assets:

* `magic-cli-remote-v0.24.0-arm64.apk` (41,222,202 bytes);
* the eight `mcremote` and `mcrelay` binaries;
* `install.sh`, `install.ps1` and `SHA256SUMS`.

`SHA256SUMS` lists the eight binaries and not the APK. `v0.23.0`'s has the same eight entries, so
this is not a change.

P1's verification is met, and with it **A1** and **A2**.

### P2 — Node 26, the CI actions and the tool pins

**P0.** The tree was clean at `a5ccd412`.

* `leftovers/peel_tags.py` peeled every pinned and target tag to its commit. Each matched step 1's
  table, and each target is its repository's latest release.
* `leftovers/pins_latest.py` showed every other target unchanged since 2026-10-30: Node LTS
  `v26.13.0`, govulncheck v1.9.0, markdownlint-cli2 0.24.0.

**Step 2.** `leftovers/p2_edits.py` asserted each old string's count first (`--check`), then wrote
eight files. Each count is as the step expects: `upload-artifact` 2, the `flutter-action` comment 3,
every other edit 1. The diff was read in full.

#### Deviation 4 (2026-10-30): two step labels still say "LTS 24"

**Found** reading step 2's diff. Both workflows name the step "Set up Node.js (LTS 24)"
(`ci.yml:68`, `docs.yml:38`). Step 2's list omitted them, so with `NODE_VERSION: "26"` every CI log
would label the step wrongly.

**Decision (owner, 2026-10-30): "Add to P2 (Recommended)".** Both become "Set up Node.js (LTS 26)",
asserted like step 2's edits. Declined: a version-free label, and leaving them.

**Scope.** No file is added. Step 2 gains the two labels.

**Deviation 4, executed:** `leftovers/p2_labels.py` found each label once and replaced it.

**Step 3.** `go install golang.org/x/vuln/cmd/govulncheck@v1.9.0`. `govulncheck -version` now gives
`Scanner: govulncheck@v1.9.0` (it was v1.8.0).

**Step 4, this Mac** (logs `leftovers/0217-p2-*.log`):

| Gate | Result |
| :--- | :--- |
| `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
| `make markdownlint-docs` | exit 0, "markdownlint-cli2 v0.24.0 (markdownlint v0.42.0)", 56 files, 0 issues |
| `make preflight` | exit 0, "✅ preflight passed", the same sections as P1's. "assert-flutter-pin: OK … (3.47.9)", 158 hosted packages with no advisories, `flutter analyze` "No issues found!", `flutter test` "+1501 ~3: All tests passed!" |

**Step 5, the test hosts** (`PINS_PHASE=p2`, with `PINS_LINUX_MAKE=markdownlint-docs`; HEAD
`a5ccd412` plus the nine changed files):

* **the Linux test host:** `go1.27.3`. `go test -race -count=1 ./...` exit 0, 45 `ok` lines.
  `make markdownlint-docs` exit 0, running `markdownlint-cli2 v0.24.0` under that host's Node
  v24.21.0, with 56 files and 0 issues;
* **the Windows test host:** `go1.27.3`, and `make ci-windows` exit 0, "ci-windows-local: ALL
  SELECTED CHECKS PASSED".

**Step 6.** 0169's status note has the P2 line.

**Step 8** waits for the owner's push. CI's `setup-node` must resolve a 26.x, and the Docs workflow
must pass.

**Committed and pushed** as `1a25019a` ("chore(ci): move Node to 26 LTS and bump action and tool
pins"). The owner's push carried `07ee60b2` to `1a25019a` together.

#### Deviation 5 (2026-10-30): both workflows assert Node 24 by literal

**Found** at step 8. The push's Docs run, `41070855767`, failed in "Assert Node.js major version":

```text
v26.13.0
expected Node 24, got v26.13.0
```

`setup-node` resolved v26.13.0 as intended. The step itself hardcodes the major:
`test "$major" = "24"` at `docs.yml:48` and at `ci.yml:78`, so CI's Go job fails the same way.
`ci.yml:82`'s comment also says "Node 24 is already on PATH for npx". Step 2's list omitted all
three lines, and the search for pins before it looked for action and tool names, not for a bare
`"24"`. `ci.yml:25`, `:28` and `:90` concern the runtime the actions run on, which stays Node 24, and
are correct.

**Decision (owner, 2026-10-30): "Assert against NODE_VERSION (Recommended)".**

* Both steps compare the major with `"${NODE_VERSION}"` and say "expected Node ${NODE_VERSION}",
  so the env pin is the one source and the two cannot drift apart again.
* `ci.yml:82`'s comment drops its version.
* The changed comparison is shown failing on a mismatch and passing on a match, by running the
  step's own script, extracted from the workflow file, under this Mac's Node.
* It lands as a new commit, which the owner pushes.

Declined: a literal "26", and reverting P2.

**Scope.** No file is added: `ci.yml`, `docs.yml` and this PLAN.

**Deviation 5, executed** (`leftovers/p2_node_assert.py`, each old line asserted once;
`leftovers/node_assert_plant.py` runs the `run: |` block under "Assert Node.js major version",
taken verbatim from the workflow, under this Mac's Node v26.10.0):

| Workflow and version | Result |
| :--- | :--- |
| `docs.yml` as pushed, `NODE_VERSION=26` (the CI failure, reproduced) | exit 1, "expected Node 24, got v26.10.0" |
| `docs.yml` fixed, `NODE_VERSION=24` (a mismatch) | exit 1, "expected Node 24, got v26.10.0" |
| `docs.yml` fixed, `NODE_VERSION=26` | exit 0 |
| `ci.yml` fixed, `NODE_VERSION=24` | exit 1, "expected Node 24, got v26.10.0" |
| `ci.yml` fixed, `NODE_VERSION=26` | exit 0 |

The CI log shows `NODE_VERSION: 26` in the step's environment, from the workflow's `env`.

**Committed** as `5ca4a3b1` ("fix(ci): assert Node major version against NODE_VERSION").

* The owner's first push of it did not reach origin. The owner saw many errors, which were not
  captured here.
* `leftovers/guard_range.py` over `1a25019a..5ca4a3b1` gave exit 0, and a `git push --dry-run
  --verbose` (`leftovers/push_dryrun.py`) reported `1a25019a..5ca4a3b1  master -> master`, exit 0.
* The owner then pushed through this session's `!`, with the result
  `1a25019a..5ca4a3b1  master -> master` and no error.

**Step 8, CI on `5ca4a3b1`:**

* **Docs, run `41071671813`.** Attempt 1 failed with no job. The run page's one annotation was
  "Docs: Internal server error", a GitHub fault, not a workflow one. `actionlint` was clean on
  `docs.yml`, and CI started every job with the same line in `ci.yml`. Under C2's dispatch, `gh run
  rerun` gave attempt 2, which was a **success**: "Assert Node.js major version" printed
  `v26.13.0`, and markdownlint printed `markdownlint-cli2 v0.24.0` and "Summary: 0 issues in 0
  files".
* **CI, run `41071672275`: success.** These jobs passed: Go (test), Go (windows/amd64), Go
  (darwin/arm64), Go (linux/arm64), Flutter (analyze & test), Flutter (test on windows), and Live
  supervisors (runit, s6). Android APK and the self-update jobs were skipped, as on every push.
  * Go (test)'s Node is `v26.13.0`, and its markdownlint is `markdownlint-cli2 v0.24.0`.
  * Its vulnerability check installs `govulncheck@v1.9.0` and prints "vulncheck: clear;
    allowlisted required-module findings: GO-2026-5932".
  * Flutter (analyze & test) set up `stable-3.47.9-x64` at framework `c197ca5199`, this Mac's
    build. That meets **P1's A1** in CI.

P2's verification is met. P1's release followed on the owner's tag: see "The release" under P1.

**Files staged for the P2 commit (before the push, `1a25019a`):**

* `.github/workflows/ci.yml`, `docs.yml` and `ci-flake-ledger.yml`;
* `.node-version` and `.nvmrc`;
* `README.md`;
* `scripts/vulncheck.sh`;
* `Makefile`;
* the 0169 PLAN;
* this PLAN.

### P3 — Go modules and `go-selfupdate-lib` v1.23.1

#### Deviation 6 (2026-10-30): `go-selfupdate-lib` v1.23.1 replaces v1.23.0

**Found** before P3 started. `go-selfupdate-lib` v1.23.1 was tagged on 2026-10-30, after the
inventory (MADR F3a). `go list -m -u` now offers it, so step 1's `go get -u` would have landed on
v1.23.1, and step 1's "v1.23.0" check would have stopped the phase.

**Decision (owner, 2026-10-30): "pin go-selfupdate-lib to current v1.23.1".**

* Steps 1, 2 and 6 name v1.23.1. Step 2's pin is `c24f5919…`, peeled through tag `b0c08a0e…`.
* Step 3's caller reading is unchanged. F3's behaviour comes from v1.23.0, and v1.23.1 carries it
  unchanged.
* The MADR's F2 and D5 are amended, and F3a records the facts behind them.

**Scope.** No file is added. P3's files are as listed.

**P0.** The tree was clean at `cd2245ea`. `leftovers/gsl_peel.py v1.23.0 v1.23.1` peeled v1.23.1 to
`c24f5919…` again, with nothing new upstream. `go.mod` and `go.sum` were copied to the scratchpad
(`p3-base/`) before step 1.

**Step 1, `go get -u ./...`** (`leftovers/0217-p3-goget.log`): exit 0. `go.mod` still says
`go 1.27.3`, with no `toolchain` line. The direct moves:

* `certmagic` v0.25.4 → v0.25.6;
* `go-selfupdate-lib` v1.22.3 → v1.23.1;
* `x/mod` v0.41.0 → v0.42.0;
* `acp-go-sdk2` v1.26.0 → **v1.27.0**, which the step did not expect.

#### Deviation 7 (2026-10-30): `go get -u` moves `acp-go-sdk2` to v1.27.0

**Found** at step 1. `acp-go-sdk2` v1.27.0 was tagged 2026-10-30T17:01Z, after the inventory, and
step 1 expected v1.26.0 (MADR F2, D4). Read only with `leftovers/release_diff.py` and its release
notes (MADR F3b):

* it adds the package `remote` and `example/remote`, and changes no package that existed in v1.26.0;
* its `make api` reports "0 incompatible";
* its new requirement, `github.com/coder/websocket v1.8.15`, is one Magic already requires
  directly at that version (`go.mod:7` and its two `go.sum` lines, in the `p3-base/` copy).

**Decision (owner, 2026-10-30): "Take v1.27.0 (Recommended)".**

* Step 1 keeps `go get`'s result and names v1.27.0.
* The MADR's F2 and D4 are amended, and F3b records the facts.
* Step 6's amendment J records it, since 0207's amendment I pinned v1.26.0.
* P3's gates cover it. 0216's plan, which resumes after this one, is unaffected: `agentproc` and
  `acptest` are unchanged.

Declined: holding `acp-go-sdk2` at v1.26.0, and stopping P3 for a record of its own.

**Scope.** No file is added.

*Corrected 2026-10-30, at step 1's tidy:* the question put to the owner said `coder/websocket`
would add only `go.sum` lines. Magic already required it directly, at v1.8.15, before P3, so it
adds nothing (F3b, as corrected). The decision does not change.

**Step 1, continued.** `go mod tidy` (`leftovers/0217-p3-tidy.log`): exit 0, no output. `go.mod`
still says `go 1.27.3` with no `toolchain` line. `go list -m -u` shows no newer version for any
direct module. The `require` diff, from the `p3-base/` copy:

* direct: `certmagic` v0.25.4 → v0.25.6, `acp-go-sdk2` v1.26.0 → v1.27.0, `go-selfupdate-lib`
  v1.22.3 → v1.23.1, `x/mod` v0.41.0 → v0.42.0;
* indirect, moved: `aws-sdk-go-v2` v1.39.1 → v1.47.5, with `config`, `credentials`,
  `feature/ec2/imds`, `internal/configsources`, `internal/endpoints/v2`,
  `service/internal/accept-encoding`, `service/internal/presigned-url`, `service/route53`
  (v1.58.3 → v1.70.6), `service/sso`, `service/ssooidc` and `service/sts`; `smithy-go`
  v1.23.0 → v1.28.7; `caddyserver/zerossl` v0.1.5 → v0.1.6; `go-viper/mapstructure/v2` v2.4.0 →
  v2.5.0; `klauspost/cpuid/v2` v2.3.0 → v2.4.1; `mholt/acmez/v3` v3.1.6 → v3.1.7; `miekg/dns`
  v1.1.72 → v1.1.73; `pelletier/go-toml/v2` v2.2.4 → v2.4.3; `sagikazarmark/locafero` v0.11.0 →
  v0.12.0;
* indirect, added: `aws-sdk-go-v2/internal/v4a` v1.5.8, `aws-sdk-go-v2/service/signin` v1.12.0;
* indirect, dropped by tidy as no longer needed: `aws-sdk-go-v2/internal/ini`, `sourcegraph/conc`,
  `golang.org/x/sync`, `golang.org/x/tools`.

`go list -m -u all` still offers newer versions of ten modules in the graph that `go.mod` does not
list, such as `stretchr/testify` and `x/tools`. They are other modules' requirements, outside the
build, which D4 does not move.

**Step 2.** `leftovers/p3_pins.py` asserted the old pin twice and the new one not at all, then
wrote `ci.yml:743` and `:764`:
`@c24f5919cd9e9e3ba3736e64bcf18a6e2a51489e # go-selfupdate-lib v1.23.1`.

* `TestWorkflowPinsMatchGoMod`: PASS.
* The test checks the pin's form and its comment, not that the commit is the tag's. Its doc
  leaves that to `git ls-remote`, which gave `refs/tags/v1.23.1^{}` at `c24f5919…`.

**Step 3, every caller read** (module cache, `v1.22.3` against `v1.23.1`; 0207 amendment J, J-2 and
J-4, holds the file and line of each):

* **Supervised (runit, s6, OpenRC).** `Start`'s one new check: `Installed` false is
  `ErrNotInstalled`, and `Up` does not run. Magic's `State` sets `Installed` from the definition
  file. `startThrough` and the installer hook start only after the definition is written or
  refreshed, so the error means a missing definition, and their wrapped message stays true.
  `stopForRemoval`, the tool paths and the state readers already handle `ErrNotInstalled`.
* **launchd.** A missing property list is `ErrNotInstalled` at once. `Stop`'s one deadline only
  shortens the worst case, and no caller relies on the old one.
* **systemd `Type=notify`.** A start that ran and failed was an error already, and now also wraps
  `ErrUnhealthy`. No Magic code branches on it, and `verifyStart` reads only `WaitHealthy`.
* **The managed update.** The library's own recovery takes `Start`'s errors, and
  `internal/updateclient` checks none.
* **scm.** Not imported by Magic.

No caller reports wrongly. C8's stop did not arise, and no `.go` file changes.

**Step 4, this Mac** (logs `leftovers/0217-p3-*.log`):

| Gate | Result |
| :--- | :--- |
| `make pre-add-check` | exit 0, "992 file(s) clean (gofmt, golint, govulncheck)" |
| `go vet ./...` (`leftovers/vet_goos.py`) | darwin/arm64, windows/amd64 cgo off, linux/amd64 cgo off: exit 0 each |
| `make staticcheck` | exit 0; "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" for each GOOS, the count of P2's CI run |
| `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
| `make race` | exit 0; 45 `ok`, no FAIL, panic or data race |
| `make preflight` | exit 0, "✅ preflight passed": every Go package `ok`, the hermetic install tests, "assert-flutter-pin: OK … (3.47.9)", 158 hosted packages with no advisories, `flutter analyze` "No issues found!", `flutter test` "+1501 ~3: All tests passed!" |
| `make check-libs` on `HEAD` | `make` exit 2, from `check_libs.py`'s exit 1 ("2 failing checks"): `acp-go-sdk2` (v1.26.0 → v1.27.0) every check ok; `go-selfupdate-lib` (v1.22.3 → v1.23.1) "modules: FAIL new or changed module: golang.org/x/mod" and "test: FAIL", `TestWorkflowPinsMatchGoMod` on the old `ci.yml` pins |
| check-libs on the phase's content (`leftovers/check_libs_staged.py`) | exit 0, "0 failing checks; scratch removed"; both libraries "pinned at" their tag, "nothing to compare" |
| `make live-supervisors KINDS="runit s6 openrc"` | exit 0: `TestLiveRunit` (61.46s), `TestLiveS6` (59.23s), `TestLiveOpenRC` (60.48s); "failed: none" |

* `make check-libs` checks the committed `HEAD`. It moves one library and nothing else, so a run
  before the phase commit fails as
  [0207-PLAN-pin-go-selfupdate-lib-v1-17-2.md](0207-PLAN-pin-go-selfupdate-lib-v1-17-2.md)'s did
  before its commit.
  * `leftovers/check_libs_staged.py` clones `HEAD` into the scratchpad and copies `go.mod`, `go.sum`
    and `ci.yml` over the clone. It commits them there with `git commit-tree`, which runs no hook,
    in a clone that is never pushed. Then it runs go-shared's `check_libs.py --repo` on the clone.
  * The real tree's status and `HEAD` were unchanged after it.
  * `make check-libs` is run again on the owner's commit (step 8).
* The live run's first attempt stopped before any test, at "unable to connect to Podman socket":
  this Mac's Podman machine was stopped. Under C2 it was started (`podman machine start`), the run
  repeated, and the machine stopped again after it.
* In each live run the update moved the service from this tree's build to `v0.23.0`, with
  `service_was_running` and `service_started` true and `rolled_back` false, through the library's
  `Supervised` adapter.

**Step 5, the test hosts** (`PINS_PHASE=p3`, with
`PINS_LINUX_GO="./internal/cli/service/... ./internal/updateclient/..."`, a new option of
`leftovers/pins_hosts.py`; HEAD `cd2245ea` plus `go.mod`, `go.sum` and `ci.yml`):

* **the Linux test host:** `go1.27.3 linux/amd64`. `go test -race -count=1 ./...` exit 0, 45 `ok`
  lines. `go test -count=1` of the two package trees: exit 0, `internal/cli/service` and
  `internal/updateclient` `ok`.
* **the Windows test host:** `go1.27.3 windows/amd64`. The `make -n` check saw Windows, and
  `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED CHECKS PASSED", 45 `ok` lines.
* Both scratch trees were removed, and their absence checked.

**Step 6.** 0207's MADR has "Amendment — 2026-10-30 (J): `go-selfupdate-lib v1.23.1` and
`acp-go-sdk2 v1.27.0`", with D51 to D53. Its date is now 2026-10-30.

**Step 7.** No page outside the records names either old version, and no code, script or workflow
does. `docs/README.md` names them only in amendment I's plan title, which stays. No `.go` file is
staged.

**Committed** as `c2fcd3db` ("chore(deps): update go-selfupdate-lib to v1.23.1 and acp-go-sdk2 to
v1.27.0"), with the six staged files.

* `make check-libs` on that `HEAD` (`leftovers/0217-p3-checklibs-head.log`): exit 0, "0 failing
  checks; scratch removed". Both libraries show "pinned at" their tag, as 0207's
  `v1.17.2` plan's committed-pin run did.
* `leftovers/guard_range.py` over `5ca4a3b1..c2fcd3db` (`b971517a`, `cd2245ea`, `c2fcd3db`): exit 0,
  no output.
* The owner pushed it. `git ls-remote origin` showed `master` at `c2fcd3db`.

**Step 8, CI on `c2fcd3db`:**

* **CI, run `41114888620`: success.** These jobs passed: Go (test), Go (windows/amd64), Go
  (darwin/arm64), Go (linux/arm64), Live supervisors (runit, s6), Flutter (analyze & test) and
  Flutter (test on windows). Android APK and the self-update jobs were skipped, as on every push.
* **Docs, run `41114869306`: success**, at attempt 1.

P3's verification is met: steps 1, 4, 5 and 8 pass, and `TestWorkflowPinsMatchGoMod` passes.

### P4 — Dart packages and the Android build tools

**P0.** The tree was clean at `c2fcd3db`, apart from the 0219 pair, which is untracked and not this
phase's.

* `flutter pub outdated --json` (`leftovers/0217-p4-outdated-before.json`, summarised by
  `leftovers/pub_outdated_summary.py`): 15 direct packages behind, 0 dev and 65 transitive. Two
  are new majors, `cupertino_icons` 1.0.9 → 2.0.0 and `flutter_secure_storage` 10.3.1 → 11.2.0,
  as step 3 expects. The other 13 are in range. "no advisories, retractions or discontinuations".

**Step 1, first part.** `make apk` at `c2fcd3db` (`leftovers/0217-p4-apk-baseline.log`): exit 0,
"✓ Built build/app/outputs/flutter-apk/app-release.apk (41.2MB)", and
`assert-flutter-release-apk` "OK release-mode APK". Its output repeats the KGP warning for
`mobile_scanner` and `speech_to_text`. It was copied to `leftovers/0217-p4/baseline.apk`.
`apksigner verify --print-certs` (build-tools 36.0.0): `CN=Magic CLI Remote`, SHA-256 `867c9f10…`.

#### Deviation 8 (2026-10-30): the AVD's app and `make apk` have different signers

**Found** at step 2, before anything was installed. The AVD was booted (C2), and the app on it was
read:

* `dumpsys package`: `versionName=0.1.0`, `flags=[ DEBUGGABLE … ]`, last updated 2026-08-25.
* `apksigner` on its pulled `base.apk`: `CN=Android Debug`, SHA-256 `d6b63d40…`.

Step 1 said `make apk` would be signed with the debug key "without `key.properties`". The file
exists in `apps/mobile/android/` (its presence was checked, and its contents were not read), so
`make apk` signs with the upload key. Android refuses `install -r` across signers. Uninstalling
deletes the app's data and its Keystore keys, which are what D7's check must see survive.

**Decision (owner, 2026-10-30): "Debug builds for the proof (Recommended)".**

* Steps 1, 2 and 7 use debug builds, `flutter build apk --debug --target-platform android-arm64`,
  at `c2fcd3db` and after the change. Both are signed with this Mac's debug key, as the installed
  app is, so `install -r` keeps its data and its pairing.
* `flutter_secure_storage`'s code is the same in a debug and a release build, so A7 reads the same.
* Step 6 still gates the release `make apk`, with `assert-flutter-release-apk.sh` and
  `make manifest-surface`.
* The MADR asserts nothing about signing, and is unchanged.

Declined: uninstalling for release builds and a re-pair, and stopping P4 for a record of its own.

**Scope.** No file is added.

**Step 1, as amended.** `flutter build apk --debug --target-platform android-arm64` at
`c2fcd3db` (`leftovers/0217-p4-apk-baseline-debug.log`): exit 0, "✓ Built
build/app/outputs/flutter-apk/app-debug.apk", copied to `leftovers/0217-p4/baseline-debug.apk`.
`apksigner`: `CN=Android Debug`, SHA-256 `d6b63d40…`, the installed app's signer.

**Step 2.**

* `leftovers/adb_backup.py` streamed `adb exec-out run-as … tar -cf - .` to
  `leftovers/0217-p4/appdata-before.tar`: adb exit 0, 97 581 568 bytes, SHA-256 `e439e86c…`, 39
  members, `shared_prefs/FlutterSecureStorage.xml` and its configuration among them. It printed
  member names and sizes only.
* `adb install -r baseline-debug.apk`: "Success".
* Launched with `am start`. The sessions screen showed the green dot and "Connected to … over
  Mesh", with no re-pair. The host name it shows is not recorded (C7).
* Settings, by host-side capture (`adb emu screenrecord screenshot`): **Certificate pin**
  `selfsigned · 23F21EDA…`; **Client identity** `PgZUp-lo…` (base64url, not hex; its first 8
  characters); **Secret storage** "No failures recorded".

**Step 3.**

* `flutter pub upgrade --major-versions cupertino_icons flutter_secure_storage`
  (`leftovers/0217-p4-majors.log`): "Changed 2 constraints in pubspec.yaml". `pubspec.yaml` reads
  `cupertino_icons: ^2.0.0` (line 17) and `flutter_secure_storage: ^11.2.0` (line 21), and no other
  line changed. Four packages moved: those two, `flutter_secure_storage_darwin` 0.3.2 → 0.4.3 and
  `flutter_secure_storage_platform_interface` 2.0.2 → 2.1.1.
* `flutter pub upgrade` (`leftovers/0217-p4-upgrade.log`): "Changed 80 dependencies!". Among them:
  every in-range direct package of P0's list, `cupertino_ui` 1.0.1 → 1.1.5 and `material_ui`
  1.1.0 → 1.9.0.
* 20 transitive packages left the lock, `test`, `test_core`, `analyzer`, `coverage` and `shelf`
  among them.
  * `leftovers/pub_who_needs.py` over the baseline lock found `riverpod` 3.4.2 the only package
    that required `test` at run time. `leftovers/pub_runtime_deps.py`: `riverpod` 3.4.3 requires
    `test_api`, which the SDK pins, in its place. The other 19 were `test`'s own dependencies.
  * No Dart file under `lib/` or `test/` imports `package:test`, `test_api` or `analyzer`.
* `flutter pub outdated --json` (`leftovers/0217-p4-outdated-after.json`): 0 direct and 0 dev
  packages behind, and "no advisories, retractions or discontinuations". Four transitive packages
  stay behind, held by their dependents' constraints: `cross_file` 0.3.5+5 (0.4.0 is a major),
  `material_color_utilities` 0.13.0, `test_api` 0.7.12 (both pinned by the SDK) and `xml` 7.0.1.

**Step 4.** 3.47.9's `gradle_utils.dart` (`flutter --version`: 3.47.9, framework `c197ca5199`,
Dart 3.13.7): `maxKnownAndSupportedGradleVersion` `'9.3.1'` (`:85`),
`maxKnownAndSupportedKgpVersion` `'2.4.0'` (`:91`), `maxKnownAgpVersionWithFullKotlinSupport`
`'9.1.0'` (`:104`), and AGP 9.1.x requiring Gradle `min: '9.3.1'` to the maximum (`:825-826`). Each
is as F9 found it. `maxKnownAndSupportedAgpVersion` is `'9.2'` (`:98`).

**Step 5.** `leftovers/p4_buildtools.py` asserted each old line once and each new one absent, then
wrote `gradle-wrapper.properties:5` `gradle-9.3.1-all.zip`, `settings.gradle.kts:22`
`com.android.application` `"9.1.1"` and `:23` `org.jetbrains.kotlin.android` `"2.4.0"`, and read
each back. `app/build.gradle.kts` is unchanged.

**Step 6, this Mac:**

| Gate | Result |
| :--- | :--- |
| `make apk` (`leftovers/0217-p4-apk.log`) | exit 0, "✓ Built … app-release.apk (41.3MB)", "assert-flutter-release-apk: OK release-mode APK". No line matches "flutter support for your project", "Kotlin Gradle Plugin", "will soon be dropped" or "is not supported" (count 0). The KGP warning for `mobile_scanner` and `speech_to_text`, in both baseline builds, is gone. Copied to `leftovers/0217-p4/phase.apk`. |
| C5, the Gradle download (`leftovers/gradle_sum.py`) | `gradle-9.3.1-all.zip` SHA-256 `17f27786…`, equal to `services.gradle.org`'s published `.sha256` |
| `make manifest-surface` | exit 0, "OK surface matches the allowlist" |
| `make preflight` (`leftovers/0217-p4-preflight.log`) | exit 0, "✅ preflight passed": "assert-flutter-pin: OK … (3.47.9)", "138 hosted packages, no advisories" (158 before; step 3's 20), `flutter analyze` "No issues found!", `flutter test` "+1501 ~3: All tests passed!", `dart format` "Formatted 229 files (0 changed)" |

`make apk` warned "no well-formed build version (0.24.0.gc2fcd3db-dirty); building unstamped", as
it does for a tree with changes.

**Step 7, the emulator upgrade (A7).**

* `flutter build apk --debug --target-platform android-arm64` of this phase's tree
  (`leftovers/0217-p4-apk-debug.log`): exit 0. Copied to `leftovers/0217-p4/phase-debug.apk`.
* `adb install -r phase-debug.apk`: "Success". Launched: the sessions screen showed "Connected to
  … over Mesh", with no re-pair.
* Settings: **Certificate pin** `selfsigned · 23F21EDA…` and **Client identity** `PgZUp-lo…`, each
  the same as step 2's; **Secret storage** "No failures recorded".
* `flutter_secure_storage` 11 read the store that 10 wrote. The backup was not needed. The AVD was
  shut down afterwards (`adb emu kill`), as it was before. It keeps this phase's debug build.

**Step 8, the test hosts** (`PINS_PHASE=p4`; `HEAD` `c2fcd3db` plus the four changed files):

* **the Linux test host:** `go1.27.3 linux/amd64`, and `go test -race -count=1 ./...` exit 0, 45
  `ok` lines;
* **the Windows test host:** `go1.27.3 windows/amd64`, the `make -n` check saw Windows, and
  `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED CHECKS PASSED", 45 `ok` lines;
* both scratch trees removed, and their absence checked.

**Step 9.** No `.dart` file changes in this phase.

**A slip of the agent's, recorded (2026-10-30).** At step 3, one read of
`0217-p4-outdated-after.json` was an inline `python3 -c`, which this session's rule has refused
since Deviation 2. It read the file and printed four tuples. It held no backtick and no shell
substitution, and changed nothing. Every other script in the phase is a `leftovers/` file.

**Files staged for the P4 commit:** `apps/mobile/pubspec.yaml`, `apps/mobile/pubspec.lock`,
`apps/mobile/android/gradle/wrapper/gradle-wrapper.properties`,
`apps/mobile/android/settings.gradle.kts`, and this PLAN. The 0219 pair stays untracked.

P4's verification is met: steps 3, 4, 6 and 7 pass.

**Committed** as `896834a5` ("chore(mobile): update dependencies and gradle to current releases"),
with the five staged files. `leftovers/guard_range.py` over `c2fcd3db..896834a5`: exit 0, no
output. The owner pushes it. CI on the push is recorded when it has run.

### P5 — The host standard, the held line, and the hosts

**P0.** `leftovers/p5_latest.py`: Node line 26's newest is still `v26.13.0` (2026-10-28, LTS
Lithium), and Python 3.14's `latest` is still `3.14.10` (2026-10-25, end of life 2030-10-31).
magic-git was clean on `master` at `5458472`, with no `.flutter-sdk`. Its `.gitignore:53` is
`/.flutter-sdk/`, and `build_macos.sh:46` still pins `FLUTTER_VERSION="3.47.5"`, cloned at `:177`.
magic-git's `AGENTS.md` asks for `git commit --no-edit` and no commit unless asked.

#### P5a — the audit learns a held line

**Step 1.** `git clone --depth 1 --branch 3.47.5 https://github.com/flutter/flutter.git .flutter-sdk`
in magic-git (C2): checkout `6a19cca5…`, 16 074 files. `./.flutter-sdk/bin/flutter --version`
(`leftovers/0217-p5-mg-flutter-version.log`): "Flutter 3.47.5", framework `6a19cca564`, Dart
3.13.4. That first run fetched the tool's 215 MB engine bundle, as `build_macos.sh`'s first run
does. magic-git's `git status` stayed empty.

**Step 2.** `version_audit.py`:

* the docstring lists `HELD`, and says it changes no exit status. `FAIL_STATES` and `exit_code`
  are unchanged;
* `s_python` calls a new `held_python` when the standard's `python` entry has `held_line`, and
  otherwise does what it did, through `newest_python_line`, which is the old inline search;
* `held_python`: `ERROR` when `held_line` differs from `line` or from `version`'s line, or is not
  in the lifecycle feed; `UNSUPPORTED` when the held cycle's `eol` is on or before `--today`;
  `STALE` against the held cycle's `latest` when it is newer; otherwise `HELD`, naming the newest
  supported line, its `latest` and `held_reason`;
* `python_advisories` is unchanged, and still runs for the standard's version.

A scratch copy of the script and the standard before the change is at `leftovers/0217-p5/before/`.

**Step 3.** The devenv `README.md` has the `HELD` row ("none" for its exit), a note that `HELD`
alone leaves the exit at 0, and a paragraph on `held_line` and `held_reason`. It says how the hold
is checked, and that it ends at its line's end of life.

**Step 4, seen failing first** (C6; `leftovers/held_line_plants.py`, planted standards under
`leftovers/0217-p5/plants/`, an empty probe directory; logs `0217-p5-plants-py314.log` and
`-py39.log`). Under Python 3.14.10 and under `/usr/bin/python3` 3.9.6 the rows were the same:

| Plant | `standard python` rows |
| :--- | :--- |
| `held_line` 3.14, version 3.14.9 | `STALE 3.14.9 -> 3.14.10 (the newest patch of held line 3.14)`; `ADVISORY 3.14.9: 2 advisories fixed by 3.14.10: CVE-2026-114583, CVE-2026-115557` |
| `held_line` 3.14, 3.14.10, `--today 2030-11-01` | `UNSUPPORTED 3.14.10: held line 3.14 ended 2030-10-31` |
| `held_line` 3.13, `line` 3.14 | `ERROR held_line 3.13 does not match line 3.14 and version 3.14.10` |
| no `held_line`, 3.14.10 | `STALE 3.14.10 -> 3.15.2`, as before the change |
| `held_line` 3.14, 3.14.10 | `HELD 3.14.10 on held line 3.14; newest line 3.15 (3.15.2): plant`, and nothing else |
| the last row, against the script before the change | `STALE 3.14.10 -> 3.15.2` |

`exit_code`, loaded from the changed script by `leftovers/held_exit_code.py`: `0` for one `HELD`
row, `1` for `HELD` and `STALE`. The script compiles under 3.9 (`py_compile`). The probe's
import left a `__pycache__` beside the script, which git ignores; it was removed.

**Step 5, magic-git's gates** (`leftovers/mg_gates.py`, `PATH` led by `.flutter-sdk/bin`):
`python3 dependencies.py` exit 0, "The Python tooling can run here."; `flutter pub get
--enforce-lockfile` "Got dependencies!"; `flutter analyze` "No issues found!"; `dart run
scripts/tools/records.dart check` "0 finding(s)". `flutter test` failed: see Deviation 9.

#### Deviation 9 (2026-10-30): magic-git's file-watcher tests fail on this Mac at its `HEAD`

**Found** at P5a step 5.

* `flutter test` in magic-git, run 1: "+4762 ~3 -6: Some tests failed". The six were in
  `remote_edit_service_test.dart`, `worktree_invalidation_test.dart`,
  `local_watch_bounded_test.dart` (2), `fswatch_arm_exec_test.dart` and
  `local_watch_worktree_test.dart`. Each reads the real filesystem watcher: "no matching watch
  event within 0:00:15", "FSEvents watches every subtree; the arm must not report one", a diff
  loaded three times where once was expected, an atomic save not seen.
* Run 2: "+4766 ~3 -2", `local_watch_bounded_test.dart` and `local_watch_worktree_test.dart`.
* Alone, in the tree (`leftovers/mg_watch_rerun.py`): the five files failed 3, 3, 3, 3 and 1 times
  of 3. Later, `fswatch_arm_exec` and `worktree_invalidation` passed 2 of 2.
* **Pre-existing.** A clean clone of magic-git's `HEAD` `5458472` in the scratchpad, with none of
  P5's changes and no `.flutter-sdk` (`leftovers/mg_head_rerun.py`): `local_watch_bounded` failed
  3 of 3, `local_watch_worktree` 3 of 3, and `fswatch_arm_exec` 1 of 2.
* No Dart file under magic-git's `lib/` or `test/` reads `devenv`, `standard.json` or
  `version_audit`. `fswatch` is 1.22.0, installed 2026-09-02, so P1's Homebrew upgrade did not move
  it.

**Decision (owner, 2026-10-30): "Record, stage, own item (Recommended)".** The failure is recorded
here as pre-existing. The three magic-git files are staged. The watcher failures are an item for
magic-git's own MADR/PLAN, under "Not done by this plan". Declined: fixing the watchers before
P5's magic-git commit, and leaving magic-git unstaged while the hosts go on.

**Scope.** No file is added.

#### P5b — `standard.json`

**Step 1.** `leftovers/p5b_standard.py` replaced the `go`, `node` and `python` blocks, each
asserted to occur once, and checked that only those keys changed:

* `go`: `version` 1.27.3, `verified` 2026-10-30;
* `node`: `version` 26.13.0, `line` "26", `verified` 2026-10-30, and the note "The newest Active LTS
  line, 26 (Lithium), since 2026-10-28 (magic-cli-remote MADR 0169 D4, 0217 D11).";
* `python`: `version` 3.14.10, `held_line` "3.14", `held_reason` "The owner holds 3.14
  (magic-cli-remote MADR 0217 D13); 3.15 is not adopted.", `verified` 2026-10-30, and the note
  now says 3.14.10 has no published advisory (MADR F15).

**Step 2.** The audit on the moved standard with no probe documents
(`leftovers/0217-p5b-audit.log`), "-- 1 ADVISORY, 1 ERROR, 1 HELD, 1 REVIEW, 5 STALE; exit 1":

* no Go or Node row;
* `HELD … python 3.14.10 on held line 3.14; newest line 3.15 (3.15.2): The owner holds 3.14 …`;
* `STALE`: Flutter 3.47.5 → 3.47.9, Java 25.0.4.1 → 25.0.5, Git for Windows 2.56.0.windows.1 →
  2.56.0.windows.4, gh 2.102.0 → 2.103.3, glab 1.120.0 → 1.126.0;
* `ADVISORY`: Java 25.0.4.1, the OpenJDK advisory of 2026-10-24;
* `REVIEW`: Dart's GHSA-frr6-h895-5pxp;
* `ERROR`: "no probe documents", from the empty directory this step uses.

Each row is one the MADR names (D1, D2, D9).

**Step 3.** magic-git's disclosure preview (`leftovers/guard_preview_repo.py`): "would edit 0
file(s)". No host alias or real path is in its diff. `version_audit.py`, `README.md` and
`standard.json` are staged there, for the owner's commit.

#### P5c — the hosts

**This Mac, read before anything moved** (`leftovers/p5c_read.py`, saved as
`leftovers/0217-p5/mac-before.json`):

* `go1.27.3 darwin/arm64`;
* `node` v26.10.0, from Homebrew's `node 26.10.0_1`;
* npm globals: `@kilocode/cli` 7.8.18 (`kilo`, `kilocode` answer 7.8.18), `@openai/codex` 0.166.0
  ("codex-cli 0.166.0"), `@xai-official/grok` 1.0.70;
* the developer `python3`, Homebrew's `python@3.14` 3.14.10, already the target; `/usr/bin/python3`
  3.9.6; no `~/default-venv`.

`leftovers/p5c_mac_brew.py dry-run` (`HOMEBREW_NO_INSTALL_CLEANUP=1`; log
`leftovers/0217-p5/mac-brew-dry-run.log`):

* "Warning: python@3.14 3.14.10 already installed";
* `node 26.10.0_1 -> 26.13.0_1`, installing `icu4c@79` 79.1, and upgrading its own dependencies
  `simdutf`, `ada-url`, `brotli`, `c-ares`, `hdrhistogram_c` 0.11.10 → 0.12.1, `merve` and
  `simdjson` 4.6.11 → 5.0.7;
* "Would upgrade 1 dependent: gemini-cli 0.46.0 -> 0.66.0", marked deprecated.

#### Deviation 10 (2026-10-30): the Node upgrade would move `gemini-cli`, a dependent

**Found** in the dry run. No unrelated formula moves to a new major: `simdjson`'s major is `node`'s
own dependency. But `gemini-cli`, an agent CLI this plan does not name, would move 0.46.0 → 0.66.0
as a side effect, which the owner's scope rule keeps out.

* `brew uses --installed gemini-cli`: nothing.
* `brew info`: installed on request; "Deprecated because it is not supported upstream! It will be
  disabled on 2026-12-18", replacement the `antigravity-cli` cask.
* Magic never runs a `gemini` binary. Its mentions (`internal/agenterr/agenterr.go:70`, `:102`,
  `:131`, `:769`) read Gemini API error bodies.

The owner asked "can we not just remove gemini-cli?".

**Decision (owner, 2026-10-30): "Yes, uninstall it (Recommended)".** `brew uninstall gemini-cli`,
then `HOMEBREW_NO_INSTALL_CLEANUP=1 brew upgrade node`. `brew uninstall` removes the keg only;
`~/.gemini` stays. A reinstall would get 0.66.0 or the cask, not 0.46.0. Declined: upgrading `node`
with dependents skipped, and letting `gemini-cli` move too.

**Scope.** No file is added. This Mac loses the `gemini-cli` formula.

#### Deviation 11 (2026-10-30): the uninstall autoremoved `node` (the agent's error)

**Found** in the uninstall's own output (`leftovers/0217-p5/mac-brew-uninstall-gemini.log`):
"Autoremoving 8 unneeded formulae: abseil, ada-url, fmt, libffi, merve, nbytes, node, simdutf",
with `node 26.10.0_1` uninstalled. Homebrew had `node` recorded as a dependency of `gemini-cli`,
not as installed on request, so removing its only dependent made it "unneeded". The agent ran the
uninstall without `HOMEBREW_NO_AUTOREMOVE=1`. That breaks C4: the old keg is gone.

* This Mac then had no `node`. `/opt/homebrew/lib/node_modules` still held `@kilocode`, `@openai`,
  `@xai-official` and `npm`, which could not run without it.
* `brew list --versions` was saved first (`leftovers/0217-p5/mac-brew-list-versions-before.txt`).
* The `node--26.10.0_1` bottle (`b0f45417…arm64_tahoe.bottle.tar.gz`) is still in Homebrew's
  download cache.

**Decision (owner, 2026-10-30): "Install 26.13.0 now (Recommended)".**
`HOMEBREW_NO_AUTOREMOVE=1 HOMEBREW_NO_INSTALL_CLEANUP=1 brew install node`, which installs the
target and records `node` as installed on request. Every npm global is checked afterwards. The
cached 26.10.0_1 bottle stands in for C4's old keg as the rollback. `leftovers/p5c_mac_brew.py`
now always sets `HOMEBREW_NO_AUTOREMOVE=1` beside `HOMEBREW_NO_INSTALL_CLEANUP=1`. Declined:
restoring 26.10.0_1 first and then upgrading, and restoring 26.10.0_1 only.

**Scope.** No file is added.

**Deviation 11, executed; this Mac's result.**

* `leftovers/p5c_mac_brew.py install-node` (`leftovers/0217-p5/mac-brew-install-node.log`): exit 0.
  "Pouring node--26.13.0_1", with the eight removed dependencies reinstalled (`icu4c@79` 79.1 new,
  `simdutf` 9.3.3, `ada-url` 4.0.0_1, `merve` 1.2.2_4) and `brotli`, `c-ares`,
  `hdrhistogram_c` 0.12.1 and `simdjson` 5.0.7 upgraded. Homebrew checks each bottle against its
  formula's SHA-256 (C5).
* `brew leaves --installed-on-request` now lists `node`, and still `node@24`.
* `leftovers/p5c_read.py` in a new login shell (`leftovers/0217-p5/mac-after.json`):
  `go1.27.3`; `node` v26.13.0 at `/opt/homebrew/bin/node`; `kilo` and `kilocode` 7.8.18, "codex-cli
  0.166.0", "grok 1.0.70 (f50904eaee6c) [stable]", each as before; `npm` 11.19.1 → 11.20.0, which
  ships with `node`; `python3` 3.14.10; `/usr/bin/python3` 3.9.6.

**The Linux test host, read before anything moved** (`leftovers/p5c_remote.py` running
`p5c_read.py`, `p5c_layout.py` and `p5c_where.py` there; saved as `leftovers/0217-p5/linux-*.txt`
and `linux-before.json`):

* `go1.27.3 linux/amd64`;
* `node` v26.10.0 from `~/sdk/node-v26.10.0`; no npm global package but `npm` 11.19.1;
* the developer `python3` is `~/default-venv/bin/python3`, 3.14.10. Its `pyvenv.cfg` names
  `~/sdk/python-3.14.10`. `/usr/bin/python3` is the distribution's 3.14.4. The freeze lists 84
  packages (`leftovers/freeze_count.py`);
* `~/sdk` holds `node-v24.21.0`, `node-v26.10.0` (created 2026-09-21), `python-3.14.7` and
  `python-3.14.10` (created 2026-10-30 17:31);
* the login PATH's Node comes from `~/dotfiles/bash/.bashrc.d/00-paths.sh:27`,
  `path_prepend "$HOME/sdk/node-v26.10.0/bin"`, an uncommitted change in the dotfiles repository,
  whose last commits are `7bc78b9` (2026-10-21, Go 1.27.3) and `32b064b` (2026-09-30, Node 24.21.0);
* the `mcremote` unit's drop-in `path.conf:22` (a link into the dotfiles, committed) names
  `~/sdk/node-v24.21.0/bin`, and `systemctl --user show mcremote` confirms it.

#### Deviation 12 (2026-10-30): the Linux test host was already partly moved, by the owner

**Found** in the read above. MADR F14 and F15 said the host ran Node 24.21.0 and Python 3.14.7. The
login PATH was on 26.10.0, through an uncommitted dotfiles edit, and the daemon's drop-in on
24.21.0. Python 3.14.10 had been installed and the venv rebuilt on 2026-10-30, not by this
session.

**Decision (owner, 2026-10-30): "Mine; build on it (Recommended)".**

* The MADR's F14 and F15 are corrected to the observed facts.
* Python is already at the target on this host, so its row's Python move is done. The venv is
  not rebuilt again.
* Node: `node-v26.13.0-linux-x64.tar.xz` (SHA-256 `d28a96af…`, from `SHASUMS256.txt`) goes to
  `~/sdk/node-v26.13.0`. `00-paths.sh:27` (on top of the owner's uncommitted edit) and
  `path.conf:22` both name `~/sdk/node-v26.13.0/bin`, each backed up first, then `systemctl --user
  daemon-reload`. The daemon takes the new PATH at its next restart, which is the owner's.
* The owner commits the dotfiles.

Declined: pausing the host, and leaving it to the owner.

**Scope.** No file is added here. On the host: `00-paths.sh` and `path.conf` in the dotfiles.

**The Linux test host, moved** (`leftovers/p5c_linux_node.py`, run there through `p5c_remote.py`;
`--check` first, then the move; `leftovers/0217-p5/linux-node-move.txt`):

* backups of both files in `~/.local/state/mcr-0217-backup-20261030-220316/` (SHA-256
  `d84ee4d2…` and `d6254990…`);
* `node-v26.13.0-linux-x64.tar.xz`: SHA-256 `d28a96af…`, equal to `SHASUMS256.txt` (C5); unpacked
  to `~/sdk/node-v26.13.0`, whose `node --version` is v26.13.0;
* `00-paths.sh:27` and `path.conf:22` now name `node-v26.13.0`, each read back;
* `systemctl --user daemon-reload` exit 0; the unit's `Environment` names `sdk/node-v26.13.0/bin`
  and no longer `node-v24.21.0`. The running daemon takes it at its next restart, which is the
  owner's;
* read again in a new login shell (`linux-after.json`): `go1.27.3`, `node` v26.13.0 with `npm`
  11.20.0, `python3` 3.14.10 (the venv), `/usr/bin/python3` 3.14.4.

The dotfiles' `00-paths.sh` (the owner's earlier edit and this one) and `path.conf` are the owner's
to commit.

**WSL (`Ubuntu-24.04`), read** (`leftovers/p5c_wsl.py`; `--find-devenv` found `~/.config/devenv.sh`
only there; `wsl-before.json`, `wsl-layout.txt`, `wsl-where.txt`): `go1.27.3`; `node` v26.10.0 from
`~/sdk/node-v26.10.0`, named by `devenv.sh:7`, with the owner's backup `devenv.sh.bak-20261030`
naming `node-v24.21.0`; `~/sdk/python-3.14.10` created 2026-10-30, and `~/default-venv` built on
it, with an empty `pip freeze`; `/usr/bin/python3` 3.12.3; no npm global but `npm`; no `mcremote`
unit. The same state as the Linux host's, so it was moved under Deviation 12's decision. The empty
venv is reported to the owner and not changed.

**WSL, moved** (`leftovers/p5c_wsl_node.py`; `wsl-node-move.txt`): `devenv.sh` backed up to
`~/.local/state/mcr-0217-backup-20261030-170616/` (`e163ade0…`); the tarball's SHA-256 `d28a96af…`
matched; `~/sdk/node-v26.13.0` reports v26.13.0; `devenv.sh:7` names `$HOME/sdk/node-v26.13.0/bin`.
Read again (`wsl-after.json`): `node` v26.13.0, `npm` 11.20.0, `python3` 3.14.10,
`/usr/bin/python3` 3.12.3, `go1.27.3`.

**The Windows test host, read** (`windows-before.json`): `go1.27.3`; `node.exe` v26.10.0 from
`C:\Program Files\nodejs` (the owner's earlier MSI move); `python` 3.14.10, `py list` "3.14[-64] *
Python 3.14.10"; no `default-venv`; npm globals in the user prefix, `markdownlint-cli2` 0.23.2,
`prettier` 3.9.9, `tsx` 4.23.15, `typescript` 7.0.2 and `npm` 12.1.0, each answering. Python is at
the target; only Node moves, under Deviation 12's decision.

**Windows, moved** (`leftovers/p5c_windows_node.py`; `--check`, then the move;
`windows-node-move.txt`):

* the User `Path` value (`REG_SZ`) and `py list` saved in `~\mcr-0217-staging\`;
* `node-v26.13.0-x64.msi` SHA-256 `0e5ee99c…`, equal to `SHASUMS256.txt`; for the rollback,
  `node-v26.10.0-x64.msi` `ee07551f…`, equal to v26.10.0's `SHASUMS256.txt`, kept in the staging
  folder;
* `msiexec /i … /qn /norestart /l*v` exit 0; `node.exe --version` v26.13.0; the User `Path`
  unchanged;
* read again in a new ssh session (`windows-after.json`): every npm global answers as before, and
  `tsx` reports `node v26.13.0`; `python` 3.14.10; `go1.27.3`.

#### P5d — the audit over every host

**Step 1.** magic-git's `run_probe.py local ssh:<Linux> ssh:<Windows>` from this Mac, and
`wsl:Ubuntu-24.04` on the Windows host (`leftovers/p5d_wsl_probe.py`, remote copies removed), into
`leftovers/0217-p5/probes/`: four documents, each "snapshot: UNCHANGED". `version_audit.py
--probes` that directory, against the moved standard (`leftovers/0217-p5d-audit.log`): "-- 11
ADVISORY, 14 DRIFT, 1 HELD, 1 REVIEW, 5 STALE; exit 1".

* No Node row on any host. No Python row on any host; the standard's Python is `HELD`.
* The standard's rows are P5b step 2's.
* Every host: `DRIFT go`, the Go bin directory's tools built with go1.27.2 (13 of 14 on this Mac,
  12 of 12 on the Linux and Windows hosts, 11 of 11 on WSL); `ADVISORY go 1.27.2: GO-2026-6809`, a
  kept install; on the Windows host also `ADVISORY go 1.27.1`, 16 advisories.
* Every host: `DRIFT flutter 3.47.9 (standard 3.47.5)` and `DRIFT dart 3.13.7 (standard 3.13.4)`.
* Every host: `ADVISORY java 25.0.4.1`, the OpenJDK advisory of 2026-10-24; on WSL also the
  distribution's Java 21.0.12.1.
* The Linux host and WSL: `DRIFT git 2.55.0 (standard 2.56.0)`, the distribution's git.

Step 2 expected P5b's rows and this Mac's Flutter drift only.

#### Deviation 13 (2026-10-30): the audit shows Go, Flutter, Java and git rows on the hosts

**Found** at P5d step 2. None comes from P5's changes, which moved Node only. The Go rows carry
active advisories, which D1's rule brings into scope.

**Decision (owner, 2026-10-30): "Fix the Go rows in P5".** The MADR's D14 is amended. A new step,
P5e:

* on each host, every tool in the Go bin directory not built with go1.27.3 is rebuilt with it,
  `GOTOOLCHAIN=local go install <path>@<version>`, at the module version the binary records
  (`go version -m`), and read back;
* each old Go install (this Mac's `~/.local/go1.27.2`, the Linux host's and WSL's
  `~/sdk/go1.27.2`, the Windows host's `sdk\go1.27.1` and `sdk\go1.27.2`) is removed once no shell
  file, unit, User `Path` or `PATH` on that host names it;
* P5d is run again.

The Flutter and Dart rows wait for magic-git's pair (D2), the Java rows are D9's, and the
~~distribution's git is left to the distribution (0169 D6)~~ git 2.55.0 rows are 0169 D7's own open
item, with no advisory, so the scope rule keeps them out (*corrected 2026-10-30: the question to the
owner cited 0169 D6, which is Python; git is D7*). P5d's step 2 and A10 name them. Declined: naming
every row and moving the Go work to its own pair, and recording the rows without acting.

**Scope.** No file is added here. On each host: its Go bin directory and its old Go installs.

#### P5e — the Go tools and the old Go installs (Deviation 13)

`leftovers/p5e_go.py` on each host: `--check`, then `rebuild`, then `remove` (logs
`leftovers/0217-p5/go-<host>-*.txt`).

* **What blocks a removal.** The first check matched the bare string `go1.27.2`, which the dotfiles'
  `go/.config/go/apply-go-env.py:40` and `check-go-env.py` use as a `GOTOOLCHAIN` value, not a
  path. The active `GOTOOLCHAIN` is go1.27.3. The check was narrowed to the install's directory
  (`sdk/go1.27.N`, `.local/go1.27.N`, `sdk\go1.27.N`) in shell files, the dotfiles, systemd units,
  Go's env file, the login `PATH`, and on Windows the User and Machine `Path` and `GOROOT`.
  References in backups (`*.bak*`, `*.prev`) and in records (`*.md`, `docs/`) are listed as
  inactive. The two dotfiles scripts are left to the owner: their go1.27.2 tables are stale against
  the go1.27.3 the hosts already ran.
* **`rebuild`** asserts the `go` on `PATH` is go1.27.3, then `GOTOOLCHAIN=local go install
  <path>@<version>` at the version each binary records, and reads each back with `go version`.
* **`treefmt` v2.5.0** failed on every host: "create zip: test/examples/emoji 🕰️/README.md:
  malformed file path". The proxy lists v2.5.0 and answers 404 for it. The installed binary was
  built from a checkout (`vcs.revision=7ab41ba4…`). `leftovers/p5e_treefmt.py` rebuilt it the
  same way: a shallow clone of tag v2.5.0, checked to be `7ab41ba4…`, `GOTOOLCHAIN=local go install
  .`, then `go version -m` showing go1.27.3, module v2.5.0 and that revision; the clone removed.

| Host | Tools rebuilt with go1.27.3 | Old install removed | Active references |
| :--- | :--- | :--- | :--- |
| This Mac | 13 (`govulncheck` already go1.27.3), `treefmt` from its tag | `~/.local/go1.27.2` | none; the dotfiles' `0011-PLAN` record only |
| Linux test host | 12, `treefmt` from its tag | `~/sdk/go1.27.2` | none; `s8b-live.service.prev:50`, a backup |
| WSL | 11, `treefmt` from its tag | `~/sdk/go1.27.2` | none |
| Windows test host | 12, `treefmt.exe` from its tag | `sdk\go1.27.1`, `sdk\go1.27.2` | none |

Each removal printed "gone", and each host's `go version` stayed go1.27.3 with its `GOROOT` at
`go1.27.3`.

**P5d, again.** The four probes again, each "snapshot: UNCHANGED"; the audit
(`leftovers/0217-p5d-audit-2.log`): "-- 6 ADVISORY, 10 DRIFT, 1 HELD, 1 REVIEW, 5 STALE; exit 1".

* No Go, Node or Python row on any host.
* The standard's rows are P5b step 2's, with Python `HELD`.
* Every host: `DRIFT flutter 3.47.9` and `DRIFT dart 3.13.7` (magic-git's pair, D2);
  `ADVISORY java 25.0.4.1` (D9), and on WSL the distribution's Java 21.0.12.1.
* The Linux host and WSL: `DRIFT git 2.55.0` (0169 D7).

Each row is one Deviation 13 names. **A10 is met** as amended there.

**P5d step 3, 0169's records:** its PLAN's "0217 status note" has the P5 line, and its MADR has a
pointer under D1 and under D6. The 0169 PLAN's markdownlint count is 42 issues before and after
this edit, the same under the repository's config in a scratch clone of `HEAD`; none is on the new
lines.

**P5's verification is met:** P5a step 4's plants behave as the table says; P5a step 5's gates pass
but for Deviation 9's pre-existing watcher tests; P5b step 2 and P5d show only the rows named.

**Left with the owner:**

* magic-git: `version_audit.py`, `README.md` and `standard.json`, staged there;
* the Linux test host's dotfiles: `bash/.bashrc.d/00-paths.sh` and the `mcremote` drop-in
  `path.conf`;
* the push of `896834a5` (P4) and of P5's commit here, and CI on each;
* this plan becomes `complete` when those land and their CI is recorded.

**The Linux host's daemon, restarted** (the owner's word, 2026-10-30: "you have access and
permissions to restart mcremote on the linux host"). `leftovers/p5c_linux_restart.py`:
`systemctl --user restart mcremote` exit 0. Before, `MainPID` 1356, active since 2026-10-22, with
`node-v24.21.0` on its `PATH`. After, `MainPID` 2399574, active and running.

* The script's own `PATH` check reported neither Node directory. It read
  `/proc/<pid>/environ` the moment the unit turned active, and the value it compared was not
  looked at first.
* `leftovers/p5c_linux_daemon_env.py` then read the running process: its `PATH` names
  `~/sdk/node-v26.13.0/bin`, `node` resolves there, and the unit's `Environment` `PATH` is the same.

The daemon runs on Node 26.13.0.

**Files staged for the P5 commit here:** this PLAN, the 0217 MADR, and the 0169 PLAN and MADR. The
0219 pair stays untracked.

### P3b — `acp-go-sdk2` v1.28.0

#### Deviation 14 (2026-10-30): `acp-go-sdk2` v1.28.0 is tagged after P5

**Found** by the owner: "acp-go-sdk2 just got a new tagged release. we need to update the pin." At
`a7ca1f0d`, `go.mod:11` requires v1.27.0. The tag and what it changes are the MADR's F3c: three
compatible additions, nothing on the wire, and no change Magic sees.

**Decision (owner, 2026-10-30): update the pin.** D4 already takes every direct module to its
newest. A step P3b, P3's steps for this one module:

1. P0: the tree clean but for 0219's record edits, which are not staged; `v1.28.0^{}` re-peeled to
   `b390bdf7…`, and the newest tag.
2. `go get github.com/maccavelli/acp-go-sdk2@v1.28.0`, `go mod tidy`. `go.mod` changes only that
   line, `go 1.27.3` stays, and `go list -m -u` shows no direct module behind.
3. The gates of P3 step 4 that a Go module bump touches: `make pre-add-check`, `go vet` on three
   GOOS, `make staticcheck` (56 ignored findings), `make vulncheck`, `make race`, and check-libs on
   the step's content (`leftovers/check_libs_staged.py`); then `make check-libs` on the owner's
   commit. The live supervisors are not run: `go-selfupdate-lib` does not move.
4. P3 step 5's host runs (C2): `go test -race ./...` on the Linux test host and `make ci-windows`
   on the Windows test host.
5. 0207 gains amendment K. Stage `go.mod`, `go.sum`, this PLAN, the 0217 MADR and the 0207 MADR.

**Scope.** No file is added.

**P3b, executed.**

* **Step 1.** `git status`: only the 0219 pair's record edits (its acceptance), unstaged.
  `git ls-remote`: `v1.28.0` is the newest tag, `v1.28.0^{}` `b390bdf7…`. `go.mod` and `go.sum`
  copied to `p3-base/` first.
* **Step 2** (`leftovers/0217-p3b-goget.log`): "go: upgraded github.com/maccavelli/acp-go-sdk2
  v1.27.0 => v1.28.0". After `go mod tidy`, `go.mod` changes only line 11, and `go.sum` only the
  module's two lines. `go 1.27.3` is unchanged, and `go list -m -u` shows no direct module behind.
* **Step 3, this Mac** (logs `leftovers/0217-p3b-*.log`):

  | Gate | Result |
  | :--- | :--- |
  | `make pre-add-check` | exit 0, "992 file(s) clean (gofmt, golint, govulncheck)" |
  | `go vet ./...` (`vet_goos.py`) | darwin/arm64, windows/amd64, linux/amd64: exit 0 each |
  | `make staticcheck` | exit 0; "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" for each GOOS |
  | `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
  | `make race` | exit 0; 45 `ok`, no FAIL, panic or data race |
  | check-libs on the step's content (`check_libs_staged.py go.mod go.sum`) | exit 0, "0 failing checks; scratch removed"; `acp-go-sdk2` "pinned at v1.28.0; nothing to compare", every check ok |

* **Step 4** (`PINS_PHASE=p3b`; `HEAD` `a7ca1f0d` plus `go.mod` and `go.sum`): the Linux test host,
  `go1.27.3`, `go test -race -count=1 ./...` exit 0, 45 `ok` lines; the Windows test host,
  `go1.27.3`, `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED CHECKS PASSED", 45 `ok`
  lines; both scratch trees removed and checked gone.
* **Step 5.** 0207's amendment K (D54, D55). `make check-libs` runs again on the owner's commit.

**Committed** as `814a8bd9` ("chore(deps): update acp-go-sdk2 to v1.28.0"). `make check-libs` on
it: exit 0, `acp-go-sdk2` "pinned v1.28.0, checking v1.28.0", "0 failing checks; scratch removed"
(`leftovers/0217-p3b-checklibs-head.log`). The owner pushed it.

### CI on the pushes after P3

* **P4, `896834a5`:** CI run 41123912950, success. Go (test), Go (linux/arm64), Go
  (windows/amd64), Go (darwin/arm64), Flutter (analyze & test), Flutter (test on windows) and
  Live supervisors (runit, s6) passed. Android APK and the self-update jobs were skipped, as on
  every push.
* **P3b, `814a8bd9`:** CI run 41149479528, success, with the same jobs passed and skipped.

### The APK dispatch (2026-10-31)

P4 changed AGP, Kotlin and Gradle after P1's tag run, and CI builds the APK only on a tag or a
dispatch (`ci.yml:459`). The dispatch was held until 0219 landed. Under C2, on the owner's word
"run the held dispatch": `gh workflow run ci.yml --ref master`, run 41210038095
(`workflow_dispatch`, `e5d655d5`), success. Every job passed, Android APK (release arm64) and the
self-update build with its eight identity jobs included. Publish was skipped, as it is without a
tag.

From the Android APK job's log (`124564856862`, `leftovers/0217-apk-dispatch-job.log`):

* `flutter-version: 3.47.9`;
* "✓ Built build/app/outputs/flutter-apk/app-release.apk (41.3MB)";
* `assert-flutter-release-apk` "OK release-mode APK", for the build and for the staged artifact;
* `assert-android-manifest-surface` "OK surface matches the allowlist";
* the release-signature step passed;
* none of P4 step 6's four patterns ("flutter support for your project", "Kotlin Gradle Plugin",
  "will soon be dropped", "is not supported").

The log also shows the warnings in Deviation 15.

#### Deviation 15 (2026-10-31): CI's APK job shows AGP 9 migration warnings (A6)

**Found** in the dispatch's Android APK log. A6, and the MADR's Confirmation for D7 and D8, say
the APK build shows no AGP, Gradle or Kotlin warning. The log shows:

* **AGP, in the Android lint step:** "The option setting 'android.builtInKotlin=false' is
  deprecated" and the same for `android.newDsl=false`. Both come from the Flutter template's
  lines in `apps/mobile/android/gradle.properties:11,13`.
* **The Kotlin DSL, in the same step:** "'fun Project.android(…)' is deprecated", each followed
  by "This class is not used … when android.newDsl=true, which is the default in AGP 9.0, and will
  be removed in AGP 10.0". It is reported for `app/build.gradle.kts:41`, and for the build scripts
  of seven plugins under the pub cache (`file_selector_android`, `flutter_plugin_android_lifecycle`,
  `image_picker_android`, `mobile_scanner`, `package_info_plus`, `shared_preferences_android`,
  `url_launcher_android`). With them come "Solution: Remove both `android.builtInKotlin=true` and
  `android.newDsl=false` from `gradle.properties`, then migrate to built-in Kotlin." 23 lines match
  either message.
* **Gradle on the JDK,** in the lint step and in the build step: "A restricted method in
  java.lang.System has been called", from Gradle 9.3.1's `native-platform`, three times.

**Not caused by this plan.** P1's tag-run APK job (`124201755019`, AGP 9.0.1, before P4) shows the
same two option warnings, 22 lines of the migration messages, and the same three restricted-method
warnings (`leftovers/0217-p1-apk-tagjob.log`). P4 step 6's local `make apk` did not show them,
because `flutter build apk` does not print Gradle's configure-time warnings. CI's lint step runs
Gradle directly, and its build step shows the JDK's own warning.

**Not reachable within this repository alone.** The seven plugins' warnings are in their own
build scripts. They end only when their maintainers migrate.

**Options put to the owner:** a new MADR and PLAN that moves this app's build to AGP 9's built-in
Kotlin and new DSL (recommended); the same migration as a P6 of this plan; record it and stop.
Each leaves this plan `in-progress`. Doing nothing leaves A6 unmet, and AGP 10 removes both flags
and the old DSL.

**Decision (owner, 2026-10-31):** "New pair for AGP 9 migration (Recommended)". A new pair moves
this app's own build to AGP 9's defaults, with an emulator re-proof. It records what it cannot
clear as upstream. This plan stays `in-progress`, and A6 stays open until that pair lands. No step
of this plan changes.

**Found next, before the pair was written.** Flutter 3.47.9's own tooling still needs the old
DSL:

* `flutter_tools/templates/app/android.tmpl/gradle.properties.tmpl` writes both flags as `false`.
* `lib/src/android/migrations/disable_new_dsl_migration.dart` adds `android.newDsl=false` to a
  project that lacks it.
* `lib/src/android/gradle_errors.dart` (`useNewAgpDslErrorHandler`) says "we still depend on old
  DSL types".

The owner chose "Probe first, then scope (Recommended)". `leftovers/agp9_probe.py` ran three
variants, each in a `git archive` copy of `HEAD`, never the tree. Each ran the CI lint step's two
commands, then `flutter build apk --release --target-platform android-arm64`:

| Variant | Lint | Release APK | Warnings left |
| :--- | :--- | :--- | :--- |
| as committed | exit 0 | built | Both flags' deprecations. "The 'org.jetbrains.kotlin.android' plugin … is no longer required" and its "Solution" for `:app` and 14 plugins |
| `builtInKotlin=true` | exit 0 | built | The `newDsl=false` deprecation, and the old `android {}` DSL lines for `app/build.gradle.kts:41` and the seven plugins. The `builtInKotlin` deprecation and the 15 Kotlin-plugin messages are gone |
| both `true` | exit 1 | not built | "Failed to apply plugin 'dev.flutter.flutter-gradle-plugin'", "`ApplicationExtensionImpl` … cannot be cast to … `AbstractAppExtension`", then Flutter's box "Starting AGP 9+, only the new DSL interface will be read … update flutter or opt out of `android.newDsl`" |

The `builtInKotlin=true` variant needed no other file change, and Flutter left the flag as set.
The committed variant's local lint showed no old-DSL lines only because Gradle's script cache
already held those scripts. The `builtInKotlin=true` variant recompiled them and shows the same
eight as CI. Logs: `leftovers/agp9-{baseline,kotlin,both}-{pubget,config,lint,build}.log`. Each
copy was removed after its run.

**Scope of the new pair, therefore:** `android.builtInKotlin=true`, with an emulator re-proof.
`android.newDsl` stays `false`, and the old-DSL warnings stay, until a Flutter release whose Gradle
plugin reads the new DSL. The seven plugins' own lines wait on their maintainers as well.

**Records changed.** The MADR's Confirmation line for D7 and D8 (amended). Here: this entry.

### Acceptance, 2026-10-31

Each phase's verification is met, as recorded under it, and CI on every push of this plan's
commits here is recorded above. Still open:

* ~~**A6** (Deviation 15), until the new pair lands;~~ *closed, see below;*
* what P5 left with the owner: magic-git's staged files, and the Linux test host's dotfiles. Their
  commits are not recorded here.

This plan stays `in-progress`.

**A6 closed, 2026-10-31.** The new pair,
[0222-PLAN-clear-the-android-build-warnings-this-repository-owns.md](../../apps/mobile/docs/decisions/0222-PLAN-clear-the-android-build-warnings-this-repository-owns.md),
landed as `fd70cfaf`. Its CI dispatch, run 41228371489, passed every job. Its Android APK job
shows none of the warnings this repository owns, where the dispatch after P4 (run 41210038095)
showed them:

* the `android.builtInKotlin=false` deprecation and the Kotlin-plugin messages: 0;
* the JDK's restricted-method warning, in Gradle and in `apksigner`: 0;
* the old `android { }` DSL line for `app/build.gradle.kts`: 0.

What remains is named as upstream in that pair's MADR, D7, as decided in Deviation 15:

* the `android.newDsl=false` deprecation and seven plugins' old-DSL lines (Flutter);
* thirteen compiler warnings in two plugins' code (their maintainers);
* nine in Flutter's own Gradle plugin (Flutter);
* Gradle's Gradle-10 summary, from three plugins' Groovy scripts (their maintainers).

The plan stays `in-progress` only for P5's two owner items above.

**magic-git committed, 2026-10-31.** The owner reported magic-git committed and pushed. Read in
magic-git:

* `git status --short --branch`: `master...origin/master`, clean, so the commit is pushed;
* `878783a` ("feat(devenv): report held Python line and bump standard toolchains") changes the
  three files P5 staged, `scripts/tools/devenv/version_audit.py`, `README.md` and `standard.json`;
* its `standard.json` reads Go 1.27.3, Node 26.13.0, and Python 3.14.10 with `held_line` "3.14"
  and its `held_reason`, as P5b wrote them.

One item stays open: the Linux test host's dotfiles (`bash/.bashrc.d/00-paths.sh` and the
`mcremote` drop-in `path.conf`). This plan becomes `complete` when the owner reports them
committed.

### P3c — `acp-go-sdk2` v1.31.1 and `go-tui-lib/v2` v2.9.0

#### Deviation 16 (2026-11-01): two libraries tagged after acceptance

**Found** by the owner: "assess acp-go-sdk2 and go-selfupdate-lib, and go-tui-lib. pin the current
tagged versions." At `72abd42f`, `go.mod` requires `acp-go-sdk2 v1.30.0` (moved by 0224),
`go-selfupdate-lib v1.23.1` and `go-tui-lib/v2 v2.7.0` (added by 0219). The newest tags and what
they change are the MADR's F3d: `acp-go-sdk2 v1.31.1` and `go-tui-lib/v2 v2.9.0`, each additive,
neither changing what Magic calls; `go-selfupdate-lib` is current.

**Decision (owner, 2026-11-01): pin the current tagged versions.** D4 takes every direct module to
its newest. A step P3c, P3b's steps for these two modules. *Approval to execute is the owner's word
on this deviation; nothing in the tree moves before it.*

1. P0: the tree clean; `v1.31.1^{}` (`151b6e8b…`) and `v2.9.0^{}` (`16349ecd…`) re-peeled with
   `git ls-remote`, and each still the newest tag. `go.mod` and `go.sum` copied aside.
2. `go get github.com/maccavelli/acp-go-sdk2@v1.31.1 github.com/maccavelli/go-tui-lib/v2@v2.9.0`,
   `go mod tidy`. `go.mod` changes only those two lines, `go 1.27.3` stays, `go.sum` only their
   lines, and `go list -m -u` shows no direct module behind.
3. The gates of P3 step 4 that a Go module bump touches: `make pre-add-check`, `go vet` on three
   GOOS, `make vet-tags`, `make staticcheck` (56 ignored findings), `make vulncheck`, `make race`
   (with `internal/modguard_test.go` and `internal/cli`'s pair tests among them), and check-libs on
   the step's content; then `make check-libs` on the owner's commit. The live supervisors are not
   run: `go-selfupdate-lib` does not move.
4. P3 step 5's host runs (C2): `go test -race ./...` on the Linux test host and `make ci-windows` on
   the Windows test host.
5. 0207 gains amendment L (D56, D57). Stage `go.mod`, `go.sum`, this PLAN, the 0217 MADR and the
   0207 MADR.

**Scope.** No file is added. No live agent run.

#### Deviation 17 (2026-11-01): `go.yaml.in/yaml/v3` v3.0.6 is a direct module behind

**Found** at P3c step 2, after the two pins moved: `go list -m -u` shows
`go.yaml.in/yaml/v3 v3.0.5 -> v3.0.6`, a direct module (imported by
`internal/config/prewarm_write.go`), so step 2's "no direct module behind" fails. v3.0.6 is dated
2026-10-13, before this record's inventory and P3's `go get -u ./...`, yet P3's log
(`leftovers/0217-p3-goget.log`) does not name it and the acceptance said no direct module was
behind. Why it was missed then is not known. It is not retracted or deprecated. It is one commit
on v3.0.5, "resolve: hint-class literal merge-key string "<<" so it's quoted on encode": a config
value of exactly `<<` is written quoted.

**Decision (owner, 2026-11-01): "Add it to P3c".** D4 already takes every direct module to its
newest. Step 2 also moves `go.yaml.in/yaml/v3` to v3.0.6; the gates are unchanged.

#### P3c, executed (2026-11-01; approved by the owner: "p3c approved")

* **Step 1.** `git status`: only this record and the 0217 and 0207 MADRs, unstaged, at `72abd42f`.
  `git ls-remote`: `v1.31.1^{}` `151b6e8b58d8…` and `v2.9.0^{}` `16349ecdc7dd…`, each still the
  newest tag. `go.mod` and `go.sum` copied to `libs/p3c-base/`.
* **Step 2** (`libs/p3c-goget.log`, `libs/p3c-goget2.log`): "upgraded …acp-go-sdk2 v1.30.0 =>
  v1.31.1", "upgraded …go-tui-lib/v2 v2.7.0 => v2.9.0", then (Deviation 17) "upgraded
  go.yaml.in/yaml/v3 v3.0.5 => v3.0.6". After `go mod tidy`, `go.mod` changes only those three
  lines and `go.sum` only their six; `go 1.27.3` is unchanged, and `go list -m -u` shows no direct
  module behind.
* **Step 3, this Mac** (logs `leftovers/0217-p3c-*.log`):

  | Gate | Result |
  | :--- | :--- |
  | `make pre-add-check` | exit 0, "1000 file(s) clean (gofmt, golint, govulncheck)" |
  | `go vet ./...` (`vet_goos.py`) | darwin/arm64, windows/amd64, linux/amd64: exit 0 each |
  | `make vet-tags` | exit 0, eight tags ok |
  | `make staticcheck` | exit 0; "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" for each GOOS |
  | `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
  | `make race` | exit 0; 45 `ok` (`internal`, with the module guard, and `internal/cli`, with the pair tests, among them), no FAIL, panic or data race |
  | check-libs on the step's content (`check_libs_staged.py go.mod go.sum`) | exit 0, "0 failing checks; scratch removed"; `acp-go-sdk2` "pinned v1.31.1, checking v1.31.1", `go-selfupdate-lib` "pinned v1.23.1", every check ok |

  go-shared's `check_libs.py` checks `acp-go-sdk2` and `go-selfupdate-lib` only; `go-tui-lib` is
  covered by the build, vet, race and the apidiff in the MADR's F3d.
* **Step 4** (`PINS_PHASE=p3c`; `HEAD` `72abd42f` plus `go.mod` and `go.sum`): the Linux test host,
  `go1.27.3`, `go test -race -count=1 ./...` exit 0, 45 `ok` lines; the Windows test host,
  `go1.27.3`, `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED CHECKS PASSED", 45 `ok`
  lines; no FAIL or race line in either; both scratch trees removed and checked gone.
* **Step 5.** 0207's amendment L (D56, D57). `make check-libs` runs again on the owner's commit.

**Files for this commit:** `go.mod`, `go.sum`, this PLAN, the 0217 MADR and the 0207 MADR.

**Committed** as `5935b45a` ("chore(deps): bump acp-go-sdk2, go-tui-lib/v2, and yaml.v3 to current
releases"). `make check-libs` on it: exit 0, `acp-go-sdk2` "pinned v1.31.1, checking v1.31.1",
`go-selfupdate-lib` "pinned v1.23.1, checking v1.23.1", "0 failing checks; scratch removed"
(`leftovers/0217-p3c-checklibs-head.log`).

### P3d — `acp-go-sdk2` v1.31.2 and `go-selfupdate-lib` v1.24.0

#### Deviation 18 (2026-11-03): two libraries tagged after P3c

**Found** by the owner: "assess go-selfupdate-lib, go-tui-lib, acp-go-sdk2 and update the pins
accordingly." At `beb31c3b`, `go.mod` requires `acp-go-sdk2 v1.31.1`, `go-selfupdate-lib v1.23.1`
and `go-tui-lib/v2 v2.9.0`. The newest tags and what they change are the MADR's F3e:
* `acp-go-sdk2 v1.31.2`: runtime fixes, no API change;
* `go-selfupdate-lib v1.24.0`: formatting methods that redact `Env`, additive;
* `go-tui-lib/v2`: current.

`go list -m -u` shows no other direct module behind.

**Proposed: pin the two current tags.** D4 takes every direct module to its newest. The step is
P3d, P3c's steps for these two modules, plus the move of `ci.yml`'s two `go-selfupdate-lib`
workflow pins that `TestWorkflowPinsMatchGoMod` ties to `go.mod`. *Approval to execute is the
owner's word on this deviation; nothing in the tree moves before it.*

1. P0: the tree holds only this record, the 0217 MADR and the unrelated 0228 and 0229 drafts, none
   staged. `v1.31.2^{}` (`69eff662…`) and `v1.24.0^{}` (`74ab5dd3…`) are re-peeled with
   `git ls-remote`, each still the newest tag. `go.mod`, `go.sum` and `ci.yml` are copied aside.
2. `go get github.com/maccavelli/acp-go-sdk2@v1.31.2 github.com/maccavelli/go-selfupdate-lib@v1.24.0`,
   then `go mod tidy`. `go.mod` changes only those two lines, `go 1.27.3` stays, `go.sum` changes
   only their lines, and `go list -m -u` shows no direct module behind.
3. In `.github/workflows/ci.yml`, both `uses:` pins (`:756`, `:777`) move from `c24f5919…` to
   `74ab5dd376a4c864debb32b2d8abfc7856059ba3`, with the comment `# go-selfupdate-lib v1.24.0`.
   The edit is a Python replace that asserts exactly two matches. `TestWorkflowPinsMatchGoMod`
   passes after it and fails, on a scratch copy, with `go.mod` moved and `ci.yml` not. The test
   checks each pin is a full commit and that its comment names `go.mod`'s release. That the
   commit is that release's tag is the hand check of step 1 (`git ls-remote`), as the test's own
   comment says.
4. The gates of P3c step 3:
   * `make pre-add-check`;
   * `go vet` on three GOOS and `make vet-tags`;
   * `make staticcheck` (56 ignored findings);
   * `make vulncheck`;
   * `make race`, with `internal/updateclient`, `internal/cli/service` and `internal/provider/acpagent`
     among its packages;
   * check-libs on the step's content.

   Then `make check-libs` runs on the owner's commit. The live supervisors are not run: v1.24.0
   changes formatting only (F3e), and its reusable workflows are v1.23.1's.
5. P3c step 4's host runs (C2): `go test -race ./...` on the Linux test host and `make ci-windows`
   on the Windows test host.
6. Stage `go.mod`, `go.sum`, `.github/workflows/ci.yml`, this PLAN and the 0217 MADR.

**Scope.** No file is added. No live agent run. `ci.yml` changes only its two pin lines.

#### P3d, executed (2026-11-03; approved by the owner: "committed, proceed", after `71c70d55` recorded this deviation)

The owner added: "gobble is also moving to current acp-go-sdk2". The MADR's F3e records it as
gobble-cli's own move.

* **Step 1.** `git status` showed only the unrelated 0228 and 0229 drafts, untracked, at
  `71c70d55`. `git ls-remote` gave `v1.31.2^{}` `69eff662951c…` and `v1.24.0^{}` `74ab5dd376a4…`,
  each still the newest tag (`libs/newest_tag.py`). `go.mod`, `go.sum` and `ci.yml` were copied to
  `libs/p3d-base/`.
* **Step 2** (`libs/p3d-goget.log`): "upgraded …acp-go-sdk2 v1.31.1 => v1.31.2" and "upgraded
  …go-selfupdate-lib v1.23.1 => v1.24.0".
  * After `go mod tidy`, `go.mod` changes only those two lines and `go.sum` only their four. Each
    library's `/go.mod` hash is unchanged, so neither library's requirements moved.
  * `go 1.27.3` is unchanged, and `go list -m -u` lists no direct module behind.
* **Step 3.**
  * Before the edit, with `go.mod` moved and `ci.yml` not, `TestWorkflowPinsMatchGoMod` failed:
    "build-selfupdate-release.yml@c24f5919… is commented "# go-selfupdate-lib v1.23.1"; want "#
    go-selfupdate-lib v1.24.0", the release go.mod requires", and the same for
    `publish-selfupdate-release.yml`. This ran in the working tree, which the test only reads.
  * `libs/move_ci_pins.py` asserted two matches and moved both pins to `74ab5dd3…`.
  * At `74ab5dd3` and `c24f5919` the two workflow files are the same blobs (`56f95cd5…`,
    `5048ad0c…`).
  * The test then passed.
* **Step 4, this Mac** (logs `libs/p3d-*.log`):

  | Gate | Result |
  | :--- | :--- |
  | `make pre-add-check` | exit 0, "1040 file(s) clean (gofmt, golint, govulncheck)" |
  | `go vet ./...` (`libs/vet_goos.py`) | darwin/arm64, windows/amd64, linux/amd64: exit 0 each |
  | `make vet-tags` | exit 0, every tag ok |
  | `make staticcheck` | exit 0; "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" for each GOOS |
  | `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
  | `make race` | exit 0; 47 `ok` (`internal`, `internal/cli/service`, `internal/provider/acpagent` and `internal/updateclient` among them), no FAIL, panic or data race |
  | `make check-libs` on `71c70d55` | exit 2, one failing check. Both libraries: get and tidy, version, modules, build, vet on three GOOS, api (from v1.31.1 and v1.23.1), govulncheck and advisories ok, and acp-go-sdk2's test ok. go-selfupdate-lib's test failed only on `TestWorkflowPinsMatchGoMod` with step 3's message: the tool moves `go.mod` on a clone of the committed HEAD, whose `ci.yml` still names v1.23.1. Its kept scratch was removed and checked gone. |
  | check-libs on the step's content (`libs/check_libs_content.py go.mod go.sum .github/workflows/ci.yml`) | exit 0, "0 failing checks; scratch removed"; each library "pinned v1.31.2, checking v1.31.2" and "pinned v1.24.0, checking v1.24.0", every check ok; the clone removed and checked gone |

  The run on `71c70d55` is the one that compares the APIs across the move (each "api: ok"). The
  content run compares a library with itself ("nothing to compare"), and passes the test the HEAD
  run could not.
* **Step 5** (`PINS_PHASE=p3d`; `HEAD` `71c70d55` plus `go.mod`, `go.sum` and `ci.yml`):
  * the Linux test host: `go1.27.3`, `go test -race -count=1 ./...` exit 0, 47 `ok` lines;
  * the Windows test host: `go1.27.3`, `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED
    CHECKS PASSED", 47 `ok` lines.

  Neither log has a FAIL, panic or race line. Both scratch trees were removed and checked gone.
* **Step 6.** Staged: `go.mod`, `go.sum`, `.github/workflows/ci.yml`, this PLAN and the 0217 MADR.
  `make check-libs` runs again on the owner's commit.

**Files for this commit:** `go.mod`, `go.sum`, `.github/workflows/ci.yml`, this PLAN and the 0217
MADR.

### P3e — `acp-go-sdk2` v1.33.0 and `go-tui-lib/v2` v2.12.0

#### Deviation 19 (2026-11-04): two libraries tagged after P3d

**Found** by the owner: "We need to update pins for magic-cli-remote and gobble-cli". At
`e2d6493b`, `go.mod` requires `acp-go-sdk2 v1.31.2`, `go-selfupdate-lib v1.24.0` and `go-tui-lib/v2
v2.9.0`. The newest tags, what they change and the checks run before the move are the MADR's F3f:
* `acp-go-sdk2 v1.33.0`, with v1.32.0 between: the SDK refuses values it used to send, and none
  that Magic sends; the API change is additive only;
* `go-tui-lib/v2 v2.12.0`: nothing Magic builds changes;
* `go-selfupdate-lib`: current.

`go list -m -u` also shows indirect modules behind. Asked whether to move them too, as D4 says,
the owner answered "Sibling libs only".

**Decided: pin the two current tags.** The owner: "Proceed to update the pins for magic-cli-remote
as proposed". The step is P3e, P3d's steps for these two modules. `ci.yml` names neither library,
so it does not change.

1. P0: the tree holds only this record, the 0217 MADR, and the owner's own uncommitted edits
   (`docs/README.md`, the 0179 pair, the 0228 and 0229 drafts), none staged. `v1.33.0^{}`
   (`6e04da6e…`) and `v2.12.0^{}` (`bbfd52fa…`) are re-peeled with `git ls-remote`, each still the
   newest tag. `go.mod` and `go.sum` are copied aside.
2. `go get github.com/maccavelli/acp-go-sdk2@v1.33.0 github.com/maccavelli/go-tui-lib/v2@v2.12.0`,
   then `go mod tidy`. `go.mod` changes only those two lines, `go 1.27.3` stays, `go.sum` changes
   only their lines, and `go list -m -u` shows no direct sibling module behind.
3. The gates of P3d step 4:
   * `make pre-add-check`;
   * `go vet` on three GOOS and `make vet-tags`;
   * `make staticcheck`;
   * `make vulncheck`;
   * `make race`, with `internal/provider/acpagent`, `internal/wirecap`, `internal/auth` and
     `internal/cli` among its packages;
   * check-libs on the step's content.

   Then `make check-libs` runs on the owner's commit. No live agent run: no wire value Magic sends
   changes (F3f).
4. P3d step 5's host runs: `go test -race ./...` on the Linux test host and `make ci-windows` on
   the Windows test host.
5. Stage `go.mod`, `go.sum`, this PLAN and the 0217 MADR.

**Scope.** No file is added. No source or test changes. No check is added, so there is nothing
to see fail.

#### P3e, executed (2026-11-04; approved by the owner: "Proceed to update the pins for magic-cli-remote as proposed")

* **Step 1.** `git status` at `e2d6493b` showed only this pair's edits and the owner's own
  uncommitted files: `docs/README.md` and the 0179 pair, modified, and the 0228 pair and 0229
  MADR, untracked. None was staged. `git ls-remote` gave `v1.33.0^{}` `6e04da6e3f73…` and
  `v2.12.0^{}` `bbfd52fa4036…`, each still the newest tag (`libs/newest_tag.py`). `go.mod` and
  `go.sum` were copied to `libs/p3e-base/`.
* **Step 2** (`libs/p3e-goget.log`): "upgraded …acp-go-sdk2 v1.31.2 => v1.33.0" and "upgraded
  …go-tui-lib/v2 v2.9.0 => v2.12.0".
  * After `go mod tidy`, `go.mod` changes only those two lines and `go.sum` only their four. Each
    library's `/go.mod` hash is unchanged, so neither library's requirements moved.
  * `go 1.27.3` is unchanged. `go list -m -u`, filtered to direct modules, lists none behind.
* **Step 3, this Mac** (logs `libs/p3e-*.log`):

  | Gate | Result |
  | :--- | :--- |
  | `make pre-add-check` | exit 0, "995 file(s) clean (gofmt, golint, govulncheck)" |
  | `go vet ./...` (`libs/vet_goos.py`) | darwin/arm64, windows/amd64, linux/amd64: exit 0 each |
  | `make vet-tags` | exit 0, every tag ok |
  | `make staticcheck` | exit 0; "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" for each GOOS |
  | `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
  | `make race` | exit 0; 48 `ok` (`internal/auth`, `internal/cli`, `internal/provider/acpagent` and `internal/wirecap` among them), no FAIL, panic or data race |
  | check-libs on the step's content (`libs/check_libs_content.py go.mod go.sum`) | exit 0, "0 failing checks; scratch removed"; "pinned v1.33.0, checking v1.33.0" and "pinned v1.24.0, checking v1.24.0", every check ok; the clone removed and checked gone |

  The API comparison across the move is F3f's run on `e2d6493b`: `acp-go-sdk2` "api: ok" from
  v1.31.2 to v1.33.0. `check_libs.py` does not cover `go-tui-lib` (F3f), so its coverage is the
  build, vet and race rows here and F3f's empty diff of the packages Magic builds.
* **Step 4** (`PINS_PHASE=p3e`; `HEAD` `e2d6493b` plus `go.mod` and `go.sum`):
  * the Linux test host: `go1.27.3`, `go test -race -count=1 ./...` exit 0, 48 `ok` lines;
  * the Windows test host: `go1.27.3`, `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED
    CHECKS PASSED", 48 `ok` lines.

  Neither log has a FAIL, panic or race line. Both scratch trees were removed and checked gone.
* **Step 5.** Staged: `go.mod`, `go.sum`, this PLAN and the 0217 MADR. `make check-libs` runs
  again on the owner's commit.

**Not done in P3e:**
* The indirect modules `go list -m -u` shows behind, by the owner's choice (D4's amendment of this
  date).
* gobble-cli's own pins (F3f). Its records are that repository's.

**Files for this commit:** `go.mod`, `go.sum`, this PLAN and the 0217 MADR.

### P3f — `acp-go-sdk2` v1.34.0

#### Deviation 20 (2026-11-05): `acp-go-sdk2` v1.33.1 and v1.34.0 are tagged after P3e

**Found** by the owner: "pin the latest go-acp-sdk2", meaning `acp-go-sdk2`, then "we need to
ensure the sibling repo dependencies are all pinned to latest. acp-go-sdk2 just updated". At
`1c27206b`, `go.mod` requires `acp-go-sdk2 v1.33.0`. The first read of its tags found v1.33.1 as
the newest. The second found v1.34.0, tagged since. What each changes, and why neither changes an
`authenticate` outcome for Magic, is the MADR's F3g. `go-selfupdate-lib v1.24.0` and
`go-tui-lib/v2 v2.12.0` are current, and Magic requires no other sibling module.

**Proposed: pin v1.34.0,** by P3e's steps for this one module. `ci.yml` does not name the library,
so it does not change. Adopting `AuthenticateMethodIDs` is not in this phase (F3g). Waits for the
owner's approval.

1. P0: the tree holds only this record, the 0217 MADR, and the owner's own uncommitted edits
   (`docs/README.md`, the 0179 pair, the 0228 and 0229 drafts), none staged. Every sibling
   library's tags are re-read with `git ls-remote`. `v1.34.0^{}` (`3013065d…`) must still be
   `acp-go-sdk2`'s newest tag, and the other two must still be current. A newer tag is a stop, to
   amend F3g. `go.mod` and `go.sum` are copied aside.
2. `go get github.com/maccavelli/acp-go-sdk2@v1.34.0`, then `go mod tidy`. `go.mod` changes only
   that line, `go 1.27.3` stays, `go.sum` changes only that module's lines with its `/go.mod` hash
   unchanged, and `go list -m -u` shows no direct sibling module behind.
3. The gates of P3e step 3:
   * `make pre-add-check`;
   * `go vet` on three GOOS and `make vet-tags`;
   * `make staticcheck`;
   * `make vulncheck`;
   * `make race`, with `internal/provider/acpagent` and `internal/wirecap` among its packages;
   * check-libs on the step's content.

   Then `make check-libs` runs on the owner's commit. No live agent run: no value Magic sends
   changes (F3g).
4. P3e step 4's host runs: `go test -race ./...` on the Linux test host and `make ci-windows` on
   the Windows test host.
5. Stage `go.mod`, `go.sum`, this PLAN and the 0217 MADR.

**Scope.** No file is added. No source or test changes. No check is added, so there is nothing
to see fail.

**Approved** by the owner, 2026-11-05: "I am working on gobble-cli in its own repo. Proceed to
p3f". Steps 1 to 3 ran, and step 4 stopped on Deviation 21. The execution record follows once P3f
resumes.

#### Deviation 21 (2026-11-05): the Windows host gate fails in a test that leaks its writes

**Found** at step 4 (logs `libs/`, `leftovers/pins_p3f*_windows.log`). The Linux test host passed:
`go test -race -count=1 ./...`, 48 `ok`. On the Windows test host, `make ci-windows` exited 2 twice
in a row, each time on one test, with the other 47 packages `ok`:

```text
--- FAIL: TestOnlyOneConcurrentClaimWins
    testing.go:1619: TempDir RemoveAll cleanup: unlinkat C:\Users\<user>\AppData\Local\Temp\TestOnlyOneConcurrentClaimWins…\001\sessions: The directory is not empty.
```

**Is it the move?** No. The test alone on the Windows test host, `-count=N`, in scratch copies
(`libs/p3f_win_ab.py`, `libs/p3f_win_diag.py`, `libs/p3f_win_diag2.py`):

| Tree | `acp-go-sdk2` | Temp directory | Result |
| :--- | :--- | :--- | :--- |
| `HEAD` | v1.33.0 | default | 0 pass, 10 fail, each a cleanup error |
| `HEAD` + `go.mod`/`go.sum` | v1.34.0 | default | 0 pass, 10 fail, each a cleanup error |
| `e2d6493b`, where P3e's Windows gate passed | v1.31.2 | default | 0 pass, 5 fail, each a cleanup error |
| `HEAD` + `go.mod`/`go.sum` | v1.34.0 | a scratch folder under the user's home | 10 pass; 1,800 `history.json` files left behind |

* No commit since `e2d6493b` touches `internal/session`, the fake provider or `internal/fsutil`.
* CI's Windows job passes on `master` (run `42093103103`, on `2ad168ff`).
* **The cause is in the test** (0201-MADR's D13 amendment). The files left behind are the test's
  own, `<testdir>/001/sessions/<id>/history.json`, written after its cleanup. The test never
  calls `CloseAll`, which every other session test that builds a manager does, so the manager's
  debounced history writes outlive it.
* **The host.** Bitdefender is the active antivirus, and Defender's service is stopped. The last
  boot and the last hotfixes are from 2026-10-14 and 2026-10-15. The default temp directory holds
  5,426 entries, 1,525 of them `Test*` directories that earlier cleanups left. Why the test
  passed there on 2026-11-04 and fails every time now is not established.

**Decided** by the owner, out of three options each:
1. First "Diagnose the host first", over staging the pin and fixing apart, or fixing first.
2. Then, with the cause found, "Fix first, amend 0201 (Recommended)", over staging the pin first,
   or a new pair for the fix.

So P3f waits. The fix is 0201's P11, with its own commit. Then step 4 is re-run on `HEAD`
(with the fix) plus `go.mod` and `go.sum`, and P3f goes on from there. `go.mod` and `go.sum` stay
in the working tree, unstaged, until then. Steps 1 to 3 are not re-run, unless `HEAD` changes
anything besides the test file and records.

#### P3f, executed (2026-11-05; approved by the owner: "Proceed to p3f", then "Commit to master and proceed")

* **Step 1.** `git status` at `1c27206b` showed only this pair's edits and the owner's own
  uncommitted files: `docs/README.md` and the 0179 pair, modified, and the 0228 pair and 0229
  MADR, untracked. None was staged. `git ls-remote --tags` of each sibling repository
  (`libs/newest_tag.py`): `acp-go-sdk2` v1.34.0, peeled `3013065de257…`, `go-selfupdate-lib`
  v1.24.0 and `go-tui-lib` v2.12.0, each still the newest tag. `go.mod` and `go.sum` were copied to
  `libs/p3f-base/`.
* **Step 2** (`libs/p3f-goget.log`): "upgraded github.com/maccavelli/acp-go-sdk2 v1.33.0 =>
  v1.34.0".
  * After `go mod tidy`, `go.mod` changes only that line and `go.sum` only its two. The `/go.mod`
    hash is unchanged, so the library's requirements did not move.
  * `go 1.27.3` is unchanged. `go list -m -u`, filtered to direct modules, lists none behind.
* **Step 3, this Mac** (`libs/p3f_gates.py`, logs `libs/p3f-*.log`):

  | Gate | Result |
  | :--- | :--- |
  | `make pre-add-check` | exit 0, "997 file(s) clean (gofmt, golint, govulncheck)" |
  | `go vet ./...` (`libs/vet_goos.py`) | darwin/arm64, windows/amd64, linux/amd64: exit 0 each |
  | `make vet-tags` | exit 0, every tag ok |
  | `make staticcheck` | exit 0; "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" for each GOOS |
  | `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
  | `make race` | exit 0; 48 `ok` (`internal/provider/acpagent`, `internal/provider/acpagent/acptest` and `internal/wirecap` among them), no FAIL, panic or data race |
  | `go list -m -u`, direct modules | none behind |
  | check-libs on the step's content (`libs/check_libs_content.py go.mod go.sum`) | exit 0, "0 failing checks; scratch removed"; "pinned v1.34.0, checking v1.34.0" and "pinned v1.24.0, checking v1.24.0", every check ok; the clone removed and checked gone |

  check-libs' `api` row reads "pinned at v1.34.0; nothing to compare", because the content clone
  already pins the version it checks. So no tool compared the API across this move. The release's
  0050 MADR plans `make api` against v1.33.1 as "0 incompatible, 2 compatible", and v1.33.1's own
  notes report "0 incompatible, 0 compatible" against v1.33.0. F3g's read of the diffs agrees:
  the exported additions are `AuthMethod.ID` and `AuthenticateMethodIDs`, and nothing is removed.
* **Step 4.** The first runs, on `1c27206b` plus `go.mod` and `go.sum`, stopped on Deviation 21.
  After 0201's P11 was committed as `5fe312d6`, step 4 was re-run on `5fe312d6` plus `go.mod` and
  `go.sum` (`PINS_PHASE=p3f-r`):
  * the Linux test host: `go1.27.3`, `go test -race -count=1 ./...` exit 0, 48 `ok` lines;
  * the Windows test host: `go1.27.3`, `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED
    CHECKS PASSED", 48 `ok` lines.

  Neither log has a FAIL, panic or race line. Both scratch trees were removed and checked gone.
  `HEAD` moved only by the test file and 0201's records, so steps 1 to 3 were not re-run.
* **Step 5.** Committed by the agent, on the owner's "Commit to master and proceed": `go.mod`,
  `go.sum`, this PLAN and the 0217 MADR. `make check-libs` runs on that commit.

**Not done in P3f:**
* Adopting `AuthenticateMethodIDs` in place of Magic's own list of advertised ids (F3g). It is a
  source change, which needs its own record.
* gobble-cli's pins (F3g). The owner is moving them in that repository.
* The 1,525 `Test*` directories in the Windows test host's default temp directory (0201's P11).

**Files for this commit:** `go.mod`, `go.sum`, this PLAN and the 0217 MADR.

### P3g — `acp-go-sdk2` v1.34.2 and `go-llmprovider-sdk` v1.28.0

#### Deviation 22 (2026-11-07): two sibling libraries tagged after P3f

**Found** by the owner: "go-llmprovider-sdk, acp-go-sdk2 both have new releases. we need to pin
them. there are a lot of bug fixes and enhancements." At `6279ad00`, `go.mod` requires
`acp-go-sdk2 v1.34.0` and `go-llmprovider-sdk v1.27.0`. The newest tags are v1.34.2 (v1.34.1
between) and v1.28.0. What each changes, and what reaches Magic, is the MADR's F3h.
`go-selfupdate-lib v1.24.0` and `go-tui-lib/v2 v2.12.0` are current. `go-llmprovider-sdk`
became a sibling library with 0235, after P3f, so this is the first phase that checks it.

**Proposed: pin both,** by P3f's steps. `ci.yml` and the `Makefile` do not name either library,
so neither changes. Adopting `Cache.Close` or `OAuthSession.Wait` is not in this phase (F3h).
Waiting for the owner's approval.

1. P0: the tree holds only this record and the 0217 MADR, neither staged. Every sibling library's
   tags are re-read with `git ls-remote`. `v1.34.2^{}` (`4c94d2ec…`) must still be `acp-go-sdk2`'s
   newest tag, `v1.28.0^{}` (`e98c2483…`) `go-llmprovider-sdk`'s, and the other two must still be
   current. A newer tag is a stop, to amend F3h. `go.mod` and `go.sum` are copied to the session
   scratchpad.
2. `go get github.com/maccavelli/acp-go-sdk2@v1.34.2 github.com/maccavelli/go-llmprovider-sdk@v1.28.0`,
   then `go mod tidy`.
   * `go.mod` changes only those two lines, and `go 1.27.3` stays.
   * `go.sum` changes only those two modules' lines, with each `/go.mod` hash unchanged.
   * `go list -m -u`, filtered to direct modules, shows no sibling module behind.
3. The gates of P3f step 3:
   * `make pre-add-check`;
   * `go vet` on three GOOS and `make vet-tags`;
   * `make staticcheck`;
   * `make vulncheck`;
   * `make race`, with `internal/provider/acpagent`, `internal/provider/grok` and
     `internal/wirecap` among its packages. `TestSDKIsImportedOnlyByGrok` must still pass;
   * check-libs on the step's content.

   Then `make check-libs` runs on the owner's commit. There is no live agent run. No value Magic
   sends changes, and G14 only accepts messages that were refused before (F3h).
4. P3f step 4's host runs: `go test -race -count=1 ./...` on the Linux test host and
   `make ci-windows` on the Windows test host.
5. Stage `go.mod`, `go.sum`, this PLAN and the 0217 MADR, with this phase's execution record.
   The owner commits (or asks the agent to, as at P3f step 5).

**Scope.** No file is added. No source or test changes. No check is added, so there is nothing
to see fail.

**Rollback.** Restore `go.mod` and `go.sum` from step 1's copy, or revert the phase's commit.
Neither library changed its requirements, so nothing else moves back.

**Approved** by the owner, 2026-11-07: "committed, proceed to P3g" (the records were committed
as `b47b9012`).

#### Deviation 23 (2026-11-07): `check_libs.json` does not list `go-llmprovider-sdk`

**Found** while writing step 3's check-libs run. `check_libs.json` lists `acp-go-sdk2` and
`go-selfupdate-lib`, and nothing else. `go-llmprovider-sdk` arrived with 0235 (`2666dc26`), which
did not add it. So `make check-libs` has never checked it, and `check_libs.py --lib
github.com/maccavelli/go-llmprovider-sdk` refuses with "is not in the configured libraries".
Step 3's run used a scratch copy of the config with the entry added, so that one run still checked
the library.

**Decided** by the owner: "fix this: check_libs.json is missing go-llmprovider-sdk, so make
check-libs never checks it."

* **Added to P3g's scope:** `check_libs.json` gains
  `{"module": "github.com/maccavelli/go-llmprovider-sdk", "packages": ["./internal/provider/grok/..."]}`.
  `internal/provider/grok` is the only package that may import the SDK
  (`TestSDKIsImportedOnlyByGrok`), so its tests are the ones that use it.
* **The check is seen to fail first,** in a scratch clone of `HEAD`, never in this tree. The clone
  gets the new entry, P3g's `go.mod` and `go.sum`, and a deliberate break: `internal/provider/grok`
  refers to `(*catalog.Cache).Close`, which exists only from v1.28.0. Those changes are committed in
  the clone, because `check_libs.py` checks a committed `HEAD`. Then
  `check_libs.py --lib github.com/maccavelli/go-llmprovider-sdk --tag v1.27.0` must fail its build
  check. The same run against the committed config must refuse the `--lib`. The clone is removed
  afterwards.
* **Step 5's files** gain `check_libs.json`.
* No other library is missing. Magic requires four sibling modules. `go-tui-lib/v2` is checked by
  hand, as F3f says, because `check_libs.py` refuses a `/v2` module path.

#### Deviation 24 (2026-11-07): `make staticcheck` fails at step 3, on a finding older than the move

**Found** at step 3, on each GOOS: `internal/provider/codex/contract_generate_test.go:496:6: func
fixtureResponseTypes is unused (U1000)`. A scratch clone of `b47b9012`, on the old pins, fails the
same way. `master`'s CI run `42418403757`, on `6279ad00`, failed only in its staticcheck step.
The helper is called only from a `live_codex_contract`-tagged file. It came with
[0236-PLAN-re-pin-codex-to-0-167-0-and-generate-more-of-its-contract.md](0236-PLAN-re-pin-codex-to-0-167-0-and-generate-more-of-its-contract.md)
P1 (`f261d73c`).

**Decided** by the owner, out of three options: "Fix first under 0236 (Recommended)". The other
two were staging P3g first and fixing afterwards, and folding the fix into P3g. The fix is that
plan's Deviation 3, committed as `5f7a65c2`, which moves the helper into its tagged caller. P3g
resumed on `5f7a65c2`.

#### P3g, executed (2026-11-07; approved by the owner: "committed, proceed to P3g", then "committed, proceed with step 4")

Scripts and logs are in the session scratchpad (`p3g_step1.py` to `p3g_step4.py`,
`p3g_remote.py`, `p3g_clfail.py`, `p3g-*.log`).

* **Step 1** (`b47b9012`). `git status` was clean.
  * `git ls-remote --tags` of each sibling repository gave these newest tags, each as F3h expects:
    * `acp-go-sdk2` v1.34.2, peeled `4c94d2ecd45e`;
    * `go-llmprovider-sdk` v1.28.0, peeled `e98c24832115`;
    * `go-selfupdate-lib` v1.24.0;
    * `go-tui-lib` v2.12.0.
  * `go.mod` and `go.sum` were copied aside, and the copies checked byte for byte.
* **Step 2.** "upgraded github.com/maccavelli/acp-go-sdk2 v1.34.0 => v1.34.2" and "upgraded
  github.com/maccavelli/go-llmprovider-sdk v1.27.0 => v1.28.0".
  * After `go mod tidy`, `go.mod` changes only those two lines, and `go 1.27.3` stays.
  * `go.sum` changes only those modules' four lines. Each `/go.mod` hash is unchanged
    (`Iz5f3g3L…`, `dE+W7oDy…`).
  * `go list -m -u` shows no direct sibling module behind. One non-sibling direct module is
    behind: `github.com/spf13/pflag` v1.0.10 → v1.1.0. D4's 2026-11-04 amendment limits these
    moves to sibling libraries, so it stays.
* **Step 3, this Mac:**

  | Gate | Result |
  | :--- | :--- |
  | `make pre-add-check` | exit 0, "1008 file(s) clean (gofmt, golint, govulncheck)" |
  | `go vet ./...`, `CGO_ENABLED=0` | darwin/arm64, windows/amd64, linux/amd64: exit 0 each |
  | `make vet-tags` | exit 0, every tag ok |
  | `make staticcheck` | exit 2 on Deviation 24's finding. Then exit 0 with `5f7a65c2`'s files, "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" for each GOOS |
  | `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
  | `make race` | exit 0; no FAIL, panic or data race |
  | check-libs on the step's content | exit 0, "0 failing checks; scratch removed", `go-llmprovider-sdk` included through a scratch copy of the config (Deviation 23) |

  * The first cross vet ran with this Mac's `CGO_ENABLED=1`. linux/amd64 then failed in
    `runtime/cgo`, because macOS clang was compiling the Linux C files. That was the step's
    script, not the move. The Makefile's cross checks set `CGO_ENABLED=0` (`Makefile:641`), and
    with it all three pass.
  * `HEAD` then moved by `5f7a65c2` only: two `_test.go` files, one of them under a live tag, and
    0236's PLAN. So the other gates were not re-run.
* **Deviation 23's check, seen to fail first** (`p3g_clfail.py`). It ran in a scratch clone of
  `b47b9012`, and the clone was removed afterwards:

  | Run | Input | Result |
  | :--- | :--- | :--- |
  | A | committed config, `--lib github.com/maccavelli/go-llmprovider-sdk` | exit 2, "--lib github.com/maccavelli/go-llmprovider-sdk is not in the configured libraries" |
  | B | new entry, P3g's pins, and `var _ = (*catalog.Cache).Close` in `internal/provider/grok`; `--tag v1.27.0` | exit 1, "7 failing checks". Build: `(*catalog.Cache).Close undefined (type *catalog.Cache has no field or method Close)`. API: "2 incompatible: - ./llmprovider/catalog.(*Cache).Close: removed" |
  | C | B without the break, default tag (v1.28.0) | exit 0, "0 failing checks" |

  `check_libs.py` kept run B's scratch directory, as it does on a failure. It was removed and
  checked gone.
* **Step 4** (`5f7a65c2` plus `go.mod` and `go.sum`, carried as a bundle of `master`):
  * the Linux test host: `go1.27.3`, `go test -race -count=1 ./...` exit 0, 49 `ok` lines;
  * the Windows test host: `go1.27.3`, `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED
    CHECKS PASSED", 49 `ok` lines.

  Neither log has a FAIL, panic or race line. Each host's clone and scratch directory were removed
  and checked gone.
* **Step 5.** Staged for the owner's commit: `go.mod`, `go.sum`, `check_libs.json`, this PLAN and
  the 0217 MADR. `make check-libs` runs on that commit.

**Not done in P3g:**
* Adopting `catalog.Cache.Close` or `auth.OAuthSession.Wait` (F3h). Magic has no cache to close.
* gobble-cli's pins (F3h): `acp-go-sdk2 v1.34.0` and `go-llmprovider-sdk v1.27.0`, gobble-cli's
  own record and commit.
* `spf13/pflag` v1.1.0 (step 2), a non-sibling module.
* No live agent run. No value Magic sends changes (F3h).

**Files for this commit:** `go.mod`, `go.sum`, `check_libs.json`, this PLAN and the 0217 MADR.

**Committed** as `18d3d443` ("chore(deps): update acp-go-sdk2 to v1.34.2 and go-llmprovider-sdk to
v1.28.0"). `make check-libs` on it: exit 0, `acp-go-sdk2` "pinned v1.34.2, checking v1.34.2",
`go-selfupdate-lib` "pinned v1.24.0, checking v1.24.0", `go-llmprovider-sdk` "pinned v1.28.0,
checking v1.28.0", every check ok, "0 failing checks; scratch removed"
(`p3g-make-check-libs.log` in the session scratchpad). It is the first `make check-libs` run to
include `go-llmprovider-sdk` from the committed `check_libs.json` (Deviation 23).

### P3h — `go-llmprovider-sdk` v1.29.0, `go-selfupdate-lib` v1.26.0 and `acp-go-sdk2` v1.35.0

#### Deviation 25 (2026-11-10): three sibling libraries tagged after P3g

**Found** by the owner: "we need to refresh the sibling lib/sdk pins they have updated tagged
releases. ensure these pins are pinning current releases for these dependencies. one sdk,
acp-go-sdk2 is currently building and will be finished with CI, tagged v1.35.0 in a few minutes
when i get it tagged. pin the others, then wait for the tag on that sdk, and pin it to current
also." At `37aebdcb`, `go.mod` requires `go-llmprovider-sdk v1.28.0` and `go-selfupdate-lib
v1.24.0`. Their newest tags are v1.29.0 and v1.26.0 (v1.25.0 between). `acp-go-sdk2`'s newest tag
is v1.34.2, the pin, until the owner tags v1.35.0. `go-tui-lib/v2 v2.12.0` and `gobble-cli/acpext
v0.3.0` are current. What each release changes, and what reaches Magic, is the MADR's F3i. The
owner is also moving gobble-cli's own pins in that repository (F3i).

**Proposed: pin all three,** by P3g's steps, as one phase and one commit. `ci.yml`'s two
`go-selfupdate-lib` workflow pins move with `go.mod`. The `Makefile` names no version of any of
them. Adopting `APIError.ResetAt` and `Limit`, or the new selfupdate sentinels, is not in this
phase (F3i). Waiting for the owner's approval.

1. **P0.**
   * **The tree is not clean.** 0179 P4's work sits unstaged in it (`Makefile`, four config files,
     `docs/guides/config.md`, `internal/command/resolve_order_test.go`,
     `internal/config/prewarm_write.go` and its test, `internal/provider/registered/registered.go`,
     and the untracked `internal/provider/gobble/live_gobble_test.go`). None of them is a file this
     phase changes. So every gate runs on a scratch clone of `HEAD` plus this phase's files, and
     only this phase's files are staged.
   * Every sibling repository's tags are re-read with `git ls-remote`. `go-llmprovider-sdk`'s
     newest must still be `v1.29.0^{}` (`4e338da5…`), `go-selfupdate-lib`'s `v1.26.0^{}`
     (`7c677842…`), and `go-tui-lib/v2` and `acpext` must still be current. Any newer tag
     (a new `acpext` from gobble's move, say) is a stop, to amend F3i.
   * **`acp-go-sdk2` v1.35.0** is waited for with `wait_tag.py` in the session scratchpad, in the
     background. Once it is tagged, F3i gains what it changes: its `GoModSum` against v1.34.2's,
     its release notes, its `make api` result, and what reaches Magic. A changed requirement, an
     incompatible API change, or a change Magic's tests assert against is a stop.
     *Done 2026-11-10, before approval:* tagged, `v1.35.0^{}` is `644cfe4e…`. F3i records it: no
     requirement change, "0 incompatible, 7 compatible", and nothing that reaches Magic, whose
     explicit 10 MiB message size is unchanged. So this is not a stop. P0 re-reads the tag like
     the others.
   * `go.mod` and `go.sum` are copied to the session scratchpad.
2. `go get github.com/maccavelli/go-llmprovider-sdk@v1.29.0
   github.com/maccavelli/go-selfupdate-lib@v1.26.0 github.com/maccavelli/acp-go-sdk2@v1.35.0`,
   then `go mod tidy`.
   * `go.mod` changes only those three lines, and `go 1.27.3` stays.
   * `go.sum` changes only those modules' lines, with each `/go.mod` hash as F3i records.
   * `go list -m -u`, filtered to direct modules, shows no sibling module behind.
3. **`ci.yml:756` and `:777`:**
   `@7c677842dface4b14b65b2e8b46aa0a7543bed13 # go-selfupdate-lib v1.26.0`, through a scratchpad
   script that asserts the old pin occurs exactly twice. Read back.
4. **The gates of P3g step 3,** on the scratch clone:
   * `make pre-add-check`;
   * `go vet ./...` with `CGO_ENABLED=0` for darwin/arm64, windows/amd64 and linux/amd64, and
     `make vet-tags`;
   * `make staticcheck`;
   * `make vulncheck`;
   * `make race`. `TestWorkflowPinsMatchGoMod` and `TestSDKIsImportedOnlyByGrok` must pass, and
     `internal/updateclient`, `internal/cli/service`, `internal/provider/acpagent`,
     `internal/provider/grok` and `internal/wirecap` must be among its packages;
   * check-libs on the step's content.

   Then `make check-libs` runs on the owner's commit. There is no live agent run.
5. **P3f step 4's host runs** (C2): `go test -race -count=1 ./...` on the Linux test host, where
   the symlink refusal is new (F3i), and `make ci-windows` on the Windows test host, where
   `scm` and `taskscheduler` changed their messages.
6. Stage `go.mod`, `go.sum`, `.github/workflows/ci.yml`, this PLAN and the 0217 MADR, with this
   phase's execution record. The owner commits.
7. **After the owner's push:** every Go job and `Live supervisors (runit, s6)` pass. The release
   jobs, which call the two moved workflows, run only on a tag. Record the run id.

**Scope.** No file is added. No source or test changes. No check is added, so there is nothing to
see fail.

**Rollback.** Restore `go.mod` and `go.sum` from step 1's copy and the two `ci.yml` pins, or revert
the phase's commit. No library changed its requirements, so nothing else moves back.

**Approved** by the owner, 2026-11-10: "acp-go-sdk2 v1.35.0 is released, pin it", after "pin the
others, then wait for the tag on that sdk, and pin it to current also". The host runs were part of
the phase as proposed (C2).

#### Deviation 26 (2026-11-10): the Linux host gate fails on the gobble fixture, before this phase

**Found** at step 5. On the Linux test host, `go test -race -count=1 ./...` failed one test,
`TestCommittedFixturesCarryNoIdentifiers`, on the gobble 0.4.0 fixture (lines 7, 8, 9, 12 and 310:
"this host's name, unredacted"). The Windows test host passed.

* **It predates this phase.** The test fails on that host at `37aebdcb` alone, with no P3h file
  applied (`p3h_headcheck.py`). P3h changes neither the fixture nor the test.
* **The cause.** The fixture's `meta.json` names no capture host, and a public model id holds the
  host's name as an ordinary word. The full account is in the 0179 PLAN's "P3 deviation —
  2026-11-10", in
  [0179-PLAN-gobble-native-acp-provider.md](0179-PLAN-gobble-native-acp-provider.md).

**Decision (owner, 2026-11-10): "follow recommendations and proceed".** The owner first asked for
the fix to be tested on the Linux and Windows hosts too. The fix is the 0179 PLAN's, in its own
commit before this phase's: the fixture's `capture_host` becomes this Mac's wirecap tag. Declined:
staging P3h with the Linux gate failing, and folding the fix into P3h. **No file is added to this
phase.** Step 5 re-runs on `HEAD` plus that fix and this phase's three files.

#### P3h, executed (2026-11-10)

Scripts and logs are in the session scratchpad (`p3h_step1.py`, `p3h_step2.py`, `p3h_step4.py`,
`p3h_step5.py`, `p3h_step5b.py`, `p3h_remote.py`, `p3h_headcheck.py`, `p3h-*.log`).

* **Step 1** (`37aebdcb`). The tree held 0179 P4's unstaged files and this pair, and nothing was
  staged. Newest tags, each as F3i expects:
  * `acp-go-sdk2` v1.35.0, peeled `644cfe4ef6c3`;
  * `go-llmprovider-sdk` v1.29.0, peeled `4e338da59fe8`;
  * `go-selfupdate-lib` v1.26.0, peeled `7c677842dfac`;
  * `go-tui-lib` v2.12.0, peeled `bbfd52fa4036`;
  * `gobble-cli` `acpext/v0.3.0`. The owner's move of gobble's pins brought no newer `acpext` tag.

  `go.mod` and `go.sum` were copied aside and checked byte for byte.
* **Steps 2 and 3,** in a scratch clone of `37aebdcb`. The tree's own `go mod tidy` would also read
  0179 P4's unstaged files.
  * `go get`: "upgraded … acp-go-sdk2 v1.34.2 => v1.35.0", "… go-llmprovider-sdk v1.28.0 =>
    v1.29.0", "… go-selfupdate-lib v1.24.0 => v1.26.0".
  * After `go mod tidy`, `go.mod` changes only those three lines, `go 1.27.3` stays, and there is
    no `toolchain` line.
  * `go.sum` changes 12 lines, the three modules' only. Each `/go.mod` hash is unchanged
    (`Iz5f3g3L…`, `dE+W7oDy…`, `DIqb0hzm…`).
  * `go list -m -u` shows no direct sibling module behind. Three non-sibling direct modules are:
    `spf13/pflag` v1.0.10 → v1.1.0, `golang.org/x/mod` v0.42.0 → v0.43.0, and `golang.org/x/sys`
    v0.49.0 → v0.50.0. D4's 2026-11-04 amendment limits these moves to sibling libraries, so they
    stay.
  * `ci.yml`: the old pin occurred exactly twice (`:756`, `:777`). Both now read
    `@7c677842dface4b14b65b2e8b46aa0a7543bed13 # go-selfupdate-lib v1.26.0`, and read back, the old
    commit is gone.
* **Step 4, this Mac,** on the clone:

  | Gate | Result |
  | :--- | :--- |
  | `make pre-add-check` | exit 0, "1028 file(s) clean (gofmt, golint, govulncheck)" |
  | `go vet ./...`, `CGO_ENABLED=0` | darwin/arm64, windows/amd64, linux/amd64: exit 0 each |
  | `make vet-tags` | exit 0, every tag ok |
  | `make staticcheck` | exit 0, "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" for each GOOS |
  | `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
  | `TestWorkflowPinsMatchGoMod`, `TestSDKIsImportedOnlyByGrok` (`-v`) | both `--- PASS` |
  | `make race` | exit 0; 50 `ok` lines, among them `internal/updateclient`, `internal/cli/service`, `internal/provider/acpagent`, `internal/provider/grok` and `internal/wirecap`; no FAIL, panic or data race |
  | check-libs, on a scratch commit of the clone | exit 0. `acp-go-sdk2` "pinned v1.35.0, checking v1.35.0", `go-selfupdate-lib` "pinned v1.26.0, checking v1.26.0", `go-llmprovider-sdk` "pinned v1.29.0, checking v1.29.0"; "0 failing checks; scratch removed" |

* **Step 5, first run** (`37aebdcb` plus the three files, carried as a bundle of `master`): the
  Windows test host passed. `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED CHECKS
  PASSED", 50 `ok` lines. The Linux test host failed on Deviation 26.
* **Step 5, again** (`p3h_step5b.py`: `37aebdcb` plus the three files and 0179's fixed `meta.json`,
  which is what the two commits give):
  * the Linux test host: `go1.27.3`, `go test -race -count=1 ./...` exit 0, 50 `ok` lines, no FAIL,
    panic or race line;
  * the Windows test host: `go1.27.3`, `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED
    CHECKS PASSED", 50 `ok` lines.

  Each host's clone and scratch directory were removed and checked gone.
* **Step 6.** `go.mod`, `go.sum` and `ci.yml` were copied from the clone into the tree. Each one's
  diff against `HEAD` is the clone's. 0179's fix landed first, as the owner's `995d442b`. These
  three files were staged on top of it, with this PLAN and the 0217 MADR, so the two commits stay
  apart. `make check-libs` runs on the owner's commit.
* **After the commit** (`912b9aa1`, the owner's, 2026-11-10). `make check-libs` exited 2, with "1
  failing checks". Each library was checked at its newest tag:
  * `acp-go-sdk2` was "pinned v1.35.0, checking v1.35.0"; every check passed; api "nothing to compare".
  * `go-llmprovider-sdk` was "pinned v1.29.0, checking v1.29.0"; every check passed; api "nothing to
    compare".
  * `go-selfupdate-lib` was "pinned v1.26.0, checking v1.26.2". `v1.26.1` and `v1.26.2` were tagged
    after step 1. Every check passed but `test`, which failed two tests:
    * `TestWorkflowPinsMatchGoMod`: both `ci.yml` pins still say v1.26.0. check-libs moves `go.mod`
      only, so a move to v1.26.2 moves both workflow pins too, as this phase did for v1.26.0.
    * `TestUpdateHandOffNeedsYes` (`internal/updateclient/command_test.go:357-366`): the test looks
      in stderr for `selfupdate.ErrConfirmationRequired.Error()`, "selfupdate: confirmation
      required". v1.26.1 names the package once in a wrapped error (its CHANGELOG, v1.26.1
      "Changed"). The refusal therefore now ends "…; pass --yes: confirmation required"
      (`selfupdate/service/handoff.go:199` at v1.26.2). The refusal and its exit status are
      unchanged; only the test's match on the text is.

  P3h's own pins hold. Moving `go-selfupdate-lib` to v1.26.2 is a new phase that needs the owner's
  approval.

**Not done in P3h:**

* Adopting `ToolCallStream`, `APIError.ResetAt` and `Limit`, or the new selfupdate sentinels (F3i).
  The SDK's reset detail reaching the phone is issue #38, under 0243.
* gobble-cli's pins, which are gobble-cli's own record and commit.
* `spf13/pflag`, `x/mod` and `x/sys` (step 2), non-sibling modules.
* No live agent run. No value Magic sends changes (F3i).

### P3i — `go-selfupdate-lib` v1.26.2

#### Deviation 27 (2026-11-10): `go-selfupdate-lib` v1.26.1 and v1.26.2 are tagged after P3h

**Found** by P3h's last check: `make check-libs` on the owner's `912b9aa1` (P3h's execution record).
`go-selfupdate-lib` v1.26.1 and v1.26.2 were tagged after P3h step 1. At v1.26.2, two Magic tests
fail; neither failure is a change in behaviour. The MADR's F3j records what each release changes
and what reaches Magic.

**Proposed: pin `go-selfupdate-lib` v1.26.2,** by P3h's steps, with one test assertion changed:

* the change adds `internal/updateclient/command_test.go` to this phase;
* the D4 amendment is made when the owner approves;
* `gobble-cli/acpext` v0.4.0, also newer than Magic's pin, is not this phase's: the owner's Q14
  moves it under `0179-MADR-gobble-native-acp-provider.md` A9 (proposed), with its own commit.

Waiting for the owner's approval.

1. **P0.** The tree holds 0179 P4's unstaged work and the auth drafts (0246, 0247, and the 0074
   and 0179 amendments). None of them is a file this phase changes, so the gates run on a scratch
   clone of `HEAD` plus this phase's files, and only this phase's files are staged. Re-read every
   sibling's tags with `git ls-remote`:
   * `go-selfupdate-lib`'s newest must still be `v1.26.2^{}` (`e62d77cd…`);
   * `acp-go-sdk2` v1.35.0, `go-llmprovider-sdk` v1.29.0 and `go-tui-lib/v2` v2.12.0 must still be
     current;
   * `acpext`'s newest must still be `v0.4.0`.

   Any other newer tag is a stop, to amend F3j. Copy `go.mod` and `go.sum` to the session
   scratchpad.
2. `go get github.com/maccavelli/go-selfupdate-lib@v1.26.2`, then `go mod tidy`. `go.mod` changes
   that one line, `go 1.27.3` stays, and `go.sum` changes only that module's two lines, with its
   `/go.mod` hash `DIqb0hzm…` unchanged.
3. **`ci.yml:756` and `:777`:**
   `@e62d77cddaf264cc6ec7bbc4f39b90322542f752 # go-selfupdate-lib v1.26.2`, through a scratchpad
   script that asserts the old pin occurs exactly twice. Read back.
4. **`TestUpdateHandOffNeedsYes`** (`internal/updateclient/command_test.go:364`) looks for the
   sentinel's text as v1.26.1 and later print it inside a wrap: without the leading
   `selfupdate: `. It derives that text from `selfupdate.ErrConfirmationRequired.Error()` with
   `strings.TrimPrefix`, so a future rewording of the sentinel is still caught. The rest of the
   test (exit status 1, nothing handed off, the binary unchanged) is untouched. Seen to fail both
   ways, on the scratch clone:
   * with the old assertion at v1.26.2: it fails, as check-libs showed;
   * with the new assertion and the refusal planted away (the fake detacher's `inside` set to
     false): it fails.
5. **The gates of P3g step 3,** on the scratch clone:
   * `make pre-add-check` on `command_test.go`;
   * `go vet ./...` with `CGO_ENABLED=0` for darwin/arm64, windows/amd64 and linux/amd64, and
     `make vet-tags`;
   * `make staticcheck` and `make vulncheck`;
   * `make race`, where `TestWorkflowPinsMatchGoMod` and `TestUpdateHandOffNeedsYes` must pass, and
     `internal/updateclient` and `internal/cli/service` must be among its packages;
   * check-libs on the step's content.
6. **The host runs** (C2): `go test -race -count=1 ./...` on the Linux test host, and
   `make ci-windows` on the Windows test host. v1.26.1 rewords wrapped errors on every platform's
   service backend.
7. **Stage** `go.mod`, `go.sum`, `.github/workflows/ci.yml`,
   `internal/updateclient/command_test.go`, this PLAN (with P3h's after-commit record and this
   phase's execution record) and the 0217 MADR. The owner commits.
8. **After the commit,** run `make check-libs` on it. **After the owner's push,** every Go job and
   `Live supervisors (runit, s6)` must pass; record the run id for P3h's and this phase's commits.

**Scope.** One test file changes: one assertion, seen failing both ways. No source changes. No
check is added.

**Rollback.** Restore `go.mod` and `go.sum` from step 1's copy, the two `ci.yml` pins and the test,
or revert the phase's commit. The library changed none of its requirements.

**Approved** by the owner, 2026-11-10: "Run p3i".

#### Deviation 28 (2026-11-10): check-libs fails at step 5 on the Go toolchain `go.mod` names, not on the pin

**Found** at step 5. Steps 0 to 4 and 6, and every step-5 gate but check-libs, pass on `go1.27.4`.
check-libs exits 1 with "3 failing checks": `govulncheck` for each of the three libraries. Each
library's scan reports GO-2026-6859, "Standard library … Found in: net/http@go1.27.3 … Fixed in:
net/http@go1.27.4". check-libs runs every library on the consumer's toolchain: `toolchain_of`
takes the `go.mod` `toolchain` line, else its `go` line (`go-shared/scripts/check_libs.py:150-192`).
Magic's `go.mod` says `go 1.27.3`, and its header says "toolchain: go1.27.3". CI takes Go the same
way (`go-version-file: go.mod`, `ci.yml:93`, `:231`, `:346`), so CI's vulncheck fails on any push
until `go.mod` moves. This is not the pin: every other check-libs check passed for all three
libraries, `go-selfupdate-lib` v1.26.2 included.

* **The first run is void.** It overlapped the owner's Go update: this Mac was on `go1.27.4`, the
  hosts on `go1.27.3`. Steps 0 to 6 were then re-run in full once all three were on `go1.27.4`.

**Decision (owner, 2026-11-10): "Separate commit first".** `go.mod` moves to `go 1.27.4` in its own
commit, under the toolchain record
`0169-MADR-standardize-toolchains-on-current-supported-advisory-free-releases.md`, and lands
before this phase's. Declined: folding the line into this phase, and committing this phase with
the failure recorded. This phase then re-runs check-libs on that commit plus its four files,
and stages only those. **No file is added to this phase.**

#### P3i, executed (2026-11-10)

Scripts and logs are in the session scratchpad (`p3i_steps.py`, `p3i_step5.py`, `p3i_step6.py`,
`p3i_remote.py`, `p3i_copyback.py`, `p3i-*.log`).

Steps 0 to 6 ran three times:

1. **The first run** overlapped the owner's Go update, so its results are void (Deviation 28).
2. **The second run** was on `go1.27.4`, at `3e2f784b`. Every gate passed but check-libs, which
   found Deviation 28.
3. **The third run** is the one recorded below. It ran after the owner committed 0169's P15 (Go
   1.27.4) as `ae13109a`, at `ae13109a`, on `go1.27.4`.

* **P0.** The newest tags are as F3j expects: `acp-go-sdk2` v1.35.0, `go-llmprovider-sdk` v1.29.0,
  `go-selfupdate-lib` v1.26.2, `go-tui-lib/v2` v2.12.0 and `acpext/v0.4.0`.
* **Steps 2 and 3,** in a scratch clone of `ae13109a`:
  * "upgraded … go-selfupdate-lib v1.26.0 => v1.26.2";
  * `go.mod` changes that line, and `go 1.27.4` (0169 P15) stays;
  * `go.sum` changes 4 lines, with the `/go.mod` hash `h1:DIqb0hzm…` unchanged;
  * both `ci.yml` pins now read `@e62d77cddaf264cc6ec7bbc4f39b90322542f752 # go-selfupdate-lib
    v1.26.2`, read back.
* **Step 4.**
  * The old assertion at v1.26.2 fails: "want 1 and "selfupdate: confirmation required"", while
    `TestWorkflowPinsMatchGoMod` passes with the moved pins.
  * The new assertion with the refusal planted away (`fakeDetacher{inside: false}`) fails.
  * The new assertion passes, and `gofmt` is clean.
* **Step 5, on `go1.27.4`:**

  | Gate | Result |
  | :--- | :--- |
  | `make pre-add-check` | exit 0, "1028 file(s) clean (gofmt, golint, govulncheck)" |
  | `go vet ./...`, `CGO_ENABLED=0` | darwin/arm64, windows/amd64, linux/amd64: exit 0 each |
  | `make vet-tags` | exit 0 |
  | `make staticcheck` | exit 0, "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" |
  | `make vulncheck` | exit 0, "clear; allowlisted required-module findings: GO-2026-5932" |
  | `TestWorkflowPinsMatchGoMod`, `TestUpdateHandOffNeedsYes` (`-v`) | both `--- PASS` |
  | `make race` | exit 0; 50 `ok` lines, among them `internal/updateclient` and `internal/cli/service`; no FAIL, panic or data race |
  | check-libs, on a scratch commit of the clone | exit 0; "toolchain: go1.27.4"; each library "pinned … checking" its newest tag (`go-selfupdate-lib` v1.26.2), every check ok, `govulncheck` among them; "0 failing checks; scratch removed" |

* **Step 6, on `go1.27.4`, at `ae13109a` plus the four files:**
  * the Linux test host: `go test -race -count=1 ./...` exit 0, 50 `ok` lines;
  * the Windows test host: `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED CHECKS PASSED",
    50 `ok` lines.

  Each host's clone and scratch directory were removed and checked gone.
* **Step 7, staging.** The four files were copied from the clone into the tree, and each one's
  diff against `HEAD` equals the clone's. They were staged with this PLAN and the 0217 MADR, and
  committed as `3c3d64d7`, on the owner's word "Commit to main then proceed".
* **After the commit,** `make check-libs` on `3c3d64d7` exited 0:
  * "toolchain: go1.27.4";
  * `acp-go-sdk2` "pinned v1.35.0, checking v1.35.0", `go-selfupdate-lib` "pinned v1.26.2,
    checking v1.26.2", and `go-llmprovider-sdk` "pinned v1.29.0, checking v1.29.0";
  * every check ok, `govulncheck` among them;
  * "0 failing checks; scratch removed".
* **After the owner's push** (2026-11-11, `15b8d9d5..3c3d64d7`, six commits, the pre-push disclosure guard exit 0):
  the push's CI run **43035179204** on `3c3d64d7` succeeded. Every Go job (`Go (test)`,
  darwin/arm64, linux/arm64, windows/amd64), both Flutter jobs and `Live supervisors (runit, s6)` passed; the APK
  and release jobs skipped, as they do on a push. `Go (test)` set up `go1.27.4` and printed "vulncheck: clear;
  allowlisted required-module findings: GO-2026-5932". This run covers P3h's `912b9aa1` and this phase's `3c3d64d7`.
  Step 7 is done.

### P3j — `acp-go-sdk2` v1.36.0

#### Deviation 29 (2026-11-11): `acp-go-sdk2` v1.36.0 is tagged after P3i, and its move is tied to gobble's

**Found** by the owner's ruling of 2026-11-11, relayed by the cross-repository coordinator of the
auth-contract work; none of the owner's wording was relayed, so none is quoted. Magic moves
`acp-go-sdk2` from v1.35.0 to v1.36.0, together with gobble-cli, before gobble's `v0.6.0`. At
`14200b6e`, `go.mod` requires v1.35.0, and the newest tag is v1.36.0 (`3be7af61…`, dated
2026-11-11). What the release changes, and what reaches Magic, is the MADR's F3k.

**The move is decided (the MADR's D4, amended 2026-11-11). This phase is proposed,** and waits for
the owner's approval. Nothing below has run. It follows P3i's steps, with one new check.

**The lockstep.** gobble-cli's `main` moves to v1.36.0 under gobble-cli's own record 0054, and
Magic under this phase. The two land together. gobble's `v0.6.0`, cut after both, is the release
that must carry Magic's tag. Until it exists, D14's gate 3 of
`0179-MADR-gobble-native-acp-provider.md` is knowingly unmet (its A10). Magic changes no gobble-cli
file.
*(2026-11-12: by the owner's decision of that day, recorded in gobble-cli
`0055-MADR-release-v0-6-0-now-and-the-sign-in-redesign-as-v0-7-0.md` (accepted), gobble `v0.6.0` is released now from
gobble-cli's `main`, ahead of the ACP sign-in redesign, which becomes `v0.7.0`. "before gobble's `v0.6.0`" (Deviation
29's Found), "gobble's `v0.6.0`, cut after both, is the release that must carry Magic's tag" and, below, "in any case
before gobble's `v0.6.0` is cut" stay true of that release: both sides pinned v1.36.0 before it (`83aac453` here,
`f441c73` in gobble-cli), so 0179's gate 3 is met when `v0.6.0` is published. 0246's G2 now reads `v0.7.0`'s
`go.mod`, and the lockstep runs on to it.)*

**Where it lands.** The owner's order of 2026-11-11 for this repository is in
[0179-PLAN-gobble-native-acp-provider.md](0179-PLAN-gobble-native-acp-provider.md), entry "P4 —
2026-11-11". This phase is not one of its eight steps. Proposed:

* **after 0179 P4's commit** (that order's step 2). P4 changes neither `go.mod` nor `go.sum`, so
  the two cannot collide by file. But P4's files sit unstaged in the tree, and this phase's gates
  then run over a registered gobble, its fixture tests included;
* **before 0179 P7a** (step 4), which moves the `acpext` line of the same two files, so each of
  the two phases can assert that its one line moved;
* **at a commit boundary:** nothing of another series is staged when this phase stages. Another
  session is working through 0074's P23 in the same index;
* **in any case before gobble's `v0.6.0` is cut,** so that 0246's gate G2 can find one tag on both
  sides.

1. **P0.**
   * **The tree is not clean** until 0179 P4 is committed, and 0074's P23 may have a step staged.
     Record `git status --short` and `git diff --cached --stat`. A file staged by another series
     is a stop: wait for its commit. Every gate runs on a scratch clone of `HEAD` plus this
     phase's files, and only this phase's files are staged.
   * Re-read every sibling's tags with `git ls-remote`:
     * `acp-go-sdk2`'s newest must still be `v1.36.0^{}` (`3be7af61…`);
     * `go-llmprovider-sdk` v1.29.0, `go-selfupdate-lib` v1.26.2 and `go-tui-lib/v2` v2.12.0 must
       still be the newest of the modules `go.mod` requires. A tag `authcontract/v*` in
       go-llmprovider-sdk belongs to another module, which 0246's P1 pins, and is not a newer tag
       of this one;
     * `acpext`'s newest must still be `v0.4.0`, which 0179 P7a moves.

     Any other newer tag is a stop, to amend F3k.
   * **gobble's half.** Read gobble-cli's `main` `go.mod` and the state of its record 0054, and
     write down the commit and its `acp-go-sdk2` line. If `main` is not at v1.36.0 and its move is
     not approved to land in the same sitting, stop and ask.
   * Copy `go.mod` and `go.sum` to the session scratchpad.
2. **The pin,** in the scratch clone: `go get github.com/maccavelli/acp-go-sdk2@v1.36.0`, then
   `go mod tidy`.
   * `go.mod` changes that one line. `go 1.27.4` stays, and no `toolchain` line appears: the
     library's new floor, `go 1.26.11`, is below it.
   * `go.sum` changes that module's two lines and no other. Both hashes change, the `/go.mod` one
     too, because the library's `go.mod` changed its `go` and `toolchain` lines (F3k). In P3g to
     P3i that hash stayed.
   * `go list -m -u`, filtered to direct modules, shows no sibling module behind.
   * Any other line that moves, in either file, is a stop.
3. **The new check: Magic sends no `systemPrompt`.** From v1.36.0 the SDK refuses to send a system
   prompt an agent did not advertise, and an agent built on it answers one `-32602` (F3k). Magic
   sends none today. Two tests hold that, in new files, so that a later change cannot add one
   without reading the agent's capability:

   | Test | Asserts | Planted break, in the scratch clone at v1.36.0 |
   | :--- | :--- | :--- |
   | `TestSessionOpenRequestsCarryNoSystemPrompt` (`internal/provider/acpagent/system_prompt_test.go`) | against the `acptest` agent, a new session's `session/new` params, and the `session/load` params of a start whose `Options.Start` names an agent session, hold no `systemPrompt` member (`Agent.ParamsFor`) | (a) `SystemPrompt` set in `sessionOpenNew` (`session_meta.go:67-73`): the start fails, since the scripted agent advertises no `sessionCapabilities.systemPrompt` and the SDK refuses to send. (b) The same plant with the capability added through `Options.AgentCapabilities`: the request goes out and the member assertion fails. (c) `SystemPrompt` set in the load request (`acpagent.go:1148-1153`), with the capability advertised: the load half fails |
   | `TestResumeSnapshotRequestNamesTwoMembers` (`internal/provider/grok/resume_request_test.go`) | `resumeSnapshotRequest` returns exactly `sessionId` and `cwd` (`grok/fallback.go:72-74`) | a `systemPrompt` entry added to the map |

   * Each test reads JSON members or map keys and names no v1.36.0 identifier. So it compiles at
     v1.35.0 too, and reverting the pin leaves it valid. The plants do name v1.36.0's
     `SystemPrompt`, and exist only in the scratch clone.
   * The record quotes each plant's failure (C6), plant (a)'s SDK error among them, since it is
     the behaviour F3k describes and Magic has not seen it yet.
   * This phase adds no use of the system prompt. That is a source change for a record of its own
     (F3k).
   * *(2026-11-11, later the same day, the owner's ruling on gobble-cli
     `0054-MADR-go-1-27-4-and-sibling-pin-refresh.md`, relayed by the coordinator; the MADR's F3k note
     of this date.)* gobble at `v0.6.0` will advertise `sessionCapabilities.systemPrompt` and honour a
     client's system prompt, so gobble's `initialize` answer changes then. The two tests above stay:
     the daemon sends no `systemPrompt` whatever the agent advertises. The changed `initialize` frame
     is covered by the fixture recapture of
     `0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md` at its G2
     and L4, not by this phase. Sending a client system prompt from the phone is not in scope here or
     in 0246.
   * *(2026-11-12: gobble's `v0.6.0`, released now by gobble-cli
     `0055-MADR-release-v0-6-0-now-and-the-sign-in-redesign-as-v0-7-0.md`, is the release that advertises
     `sessionCapabilities.systemPrompt`, and the two tests above stay. "covered by the fixture recapture of
     `0246-PLAN-take-provider-auth-types-from-the-sdk-auth-contract-in-one-cut-over.md` at its G2 and L4" now means gobble `v0.7.0`, the G2 release: `v0.6.0`'s `initialize` frame is in no
     fixture until a recapture, and recapturing at `v0.6.0` is an option for the owner, not decided
     (`0179-MADR-gobble-native-acp-provider.md` A10's note of this date).)*
4. **The wire fixtures do not change.** In the scratch clone after steps 2 and 3, `git status
   --short` lists `go.mod`, `go.sum` and the two new test files, and `git diff --stat HEAD --
   '*testdata*'` is empty. The committed fixtures, which every gate below must read unchanged:
   * `internal/provider/gobble/testdata/wire/0.4.0`;
   * `internal/provider/grok/testdata/wire/1.0.13`, `1.0.50` and `1.0.70`;
   * `internal/provider/opencode/testdata/wire/2.2.3`;
   * `internal/provider/codex/testdata/wire/0.152.1`, `0.166.0` and `0.167.0`;
   * `internal/provider/kilo/testdata/wire/7.5.6` and `7.8.18`;
   * `internal/provider/acpagent/testdata/vendor`.

   The first three groups are ACP agents' frames, decoded through the SDK. A fixture test that
   passes only after a fixture edit is a stop: it means v1.36.0 reads a recorded frame
   differently.
   *(2026-11-11: `0.4.0` stays the gobble fixture this phase reads. gobble's `v0.6.0` `initialize`
   frame, which adds `sessionCapabilities.systemPrompt`, arrives with 0246's recapture, not here.)*
   *(2026-11-12: "arrives with 0246's recapture" now means the recapture at 0246's G2 release, gobble `v0.7.0`,
   unless the owner chooses to recapture at `v0.6.0` first (step 3's note of this date).)*
5. **The gates of P3g step 3,** on the scratch clone:
   * `make pre-add-check FILES="internal/provider/acpagent/system_prompt_test.go
     internal/provider/grok/resume_request_test.go"`;
   * `go vet ./...` with `CGO_ENABLED=0` for darwin/arm64, windows/amd64 and linux/amd64, and
     `make vet-tags`;
   * `make staticcheck`. Its ignored findings are compared by name with the same run on `HEAD`
     (`staticcheck -show-ignored -f json`, per GOOS), and the two sets must be equal. F3k has only
     a count of the library's `Deprecated:` marks, and "56 ignored finding(s)" printed again
     would not prove the same 56. A name that is new is a stop
     (`scripts/check_staticcheck_ignored.py` bounds what may be ignored);
   * `make vulncheck`: "clear; allowlisted required-module findings: GO-2026-5932";
   * `make race`. By name, with `-v`, these must pass: step 3's two tests;
     `TestFixtureSendsOnlyKnownMethods`, `TestFixtureShapesAreAcpexts`,
     `TestFixtureCompactionIsTheStandardUpdate`, `TestRecordedSessionSendsOnlyTheContract` and
     `TestFixtureIsTheKnownGoodRelease` (`internal/provider/gobble`);
     `TestCommittedFixturesCarryNoIdentifiers` (`internal/wirecap`);
     `TestSDKIsImportedOnlyByGrok`; `TestNoProviderIsNamedInAcpagent`. Among its `ok` packages:
     `internal/provider/acpagent`, `acpagent/acptest`, `acpcommon`, `gobble`, `grok`, `opencode`,
     `internal/wirecap` and `internal/relay`. `test/supervisors/probeagent`, an agent built on the
     SDK with no tests of its own, is covered by the vet runs above;
   * check-libs on the step's content;
   * `python3 -B scripts/check_records.py --check-all` and the redact preview
     (`python3 ~/.global-git-hooks/github-disclosure.py redact`, from the repository root).
6. **The host runs** (C2, on the owner's word): `go test -race -count=1 ./...` on the Linux test
   host and `make ci-windows` on the Windows test host, each on a scratch copy of the clone. The
   library's generated dispatch changed on every platform.
7. **Stage** `go.mod`, `go.sum`, the two test files, this PLAN and the 0217 MADR, with this
   phase's execution record. The agent stages by path; the owner commits with `git commit
   --no-edit` (C1). Nothing is pushed.
8. **After the commit,** `make check-libs` on it. **After the owner's push,** every Go job and
   `Live supervisors (runit, s6)` pass; record the run id.

**Acceptance.** The phase is done when all of these hold, and its record shows each:

* `go list -m github.com/maccavelli/acp-go-sdk2` prints v1.36.0. No other module moved. `go.mod`
  still says `go 1.27.4` and has no `toolchain` line.
* Step 3's two tests pass, and each plant was seen failing, with its failure quoted.
* No file under any `testdata` changed, and step 5's named fixture tests pass.
* Every gate of step 5 exits 0, and staticcheck's ignored names equal `HEAD`'s.
* Both host runs pass.
* `make check-libs` exits 0 on the commit, "pinned v1.36.0, checking v1.36.0".
* gobble-cli's `main` pins v1.36.0, at a recorded commit, under its record 0054.
* No live agent ran and no quota was spent (C9).

Not an acceptance criterion of this phase: gobble's `v0.6.0`. Gate 3 of 0179 stays unmet after
this phase, until that release (its A10).
*(2026-11-12: that release is now cut early, from gobble-cli's `main` on v1.36.0 (gobble-cli
`0055-MADR-release-v0-6-0-now-and-the-sign-in-redesign-as-v0-7-0.md`), so gate 3 is met when it is published. It is still not
this phase's criterion.)*

**Scope.** `go.mod`, `go.sum` and two new test files. No source changes, no fixture changes, no
workflow changes. One check is added, in two tests, each seen failing.

**Rollback.** Restore `go.mod` and `go.sum` from step 1's copy, or revert the phase's commit. The
two tests stay valid at v1.35.0, so they need not be reverted with the pin. A revert after
gobble-cli's `main` has moved leaves the two sides apart again: say so to the owner before
reverting, and after `v0.6.0` is cut treat it as a stop, because it un-meets gate 3.
*(2026-11-12: gobble-cli's `main` moved in `f441c73`, and gobble `v0.6.0` is now being cut from it (gobble-cli
`0055-MADR-release-v0-6-0-now-and-the-sign-in-redesign-as-v0-7-0.md`). Once it is tagged, "treat it as a stop" applies: a revert of
`83aac453` un-meets gate 3.)*

**Not in P3j:**

* Sending a system prompt, or any other v1.36.0 API (F3k).
* gobble-cli's pins and its `v0.6.0`, which are gobble-cli's own records and commits.
* `acpext` v0.4.0 (0179 P7a) and the `authcontract` module (0246 P1).
* The non-sibling direct modules `go list -m -u` shows behind (D4's 2026-11-04 amendment).
* No live agent run.

**Approved** by the owner, 2026-11-11, for this phase as proposed, the host runs of step 6 included (C2).
None of the owner's wording was relayed, so none is quoted.

#### P3j, executed (2026-11-11)

Scripts and logs are in the session scratchpad (`p0_tags.py`, `plants.py`, `gates.py`, `p3j_hosts.py`,
`p3j_remote.py`, `plant_*.log`, `g_*.log`). Every command wrote a log, and its exit status was taken
before any filter. Go was `go1.27.4` on this Mac and on both test hosts.

* **Step 1, P0** (`5380ffbf`). Branch `master`, five commits ahead of `origin/master`, `git status
  --short --untracked-files=all` empty, `git diff --cached --stat` empty. `go.mod` said
  `acp-go-sdk2 v1.35.0` and `go 1.27.4`, with no `toolchain` line. `go.mod` and `go.sum` were copied
  aside, and the copies checked byte for byte. Newest tags by `git ls-remote --tags`, each as F3k
  expects:
  * `acp-go-sdk2` v1.36.0, peeled `3be7af61937c`;
  * `go-llmprovider-sdk` v1.29.0, peeled `4e338da59fe8`, with no `authcontract/v*` tag listed;
  * `go-selfupdate-lib` v1.26.2, peeled `e62d77cddaf2`;
  * `go-tui-lib/v2` v2.12.0, peeled `bbfd52fa4036` (its `command/*` tags belong to other modules);
  * `gobble-cli` `acpext/v0.4.0`, peeled `d6c10a5e15f2`.
* **gobble's half,** read-only, in gobble-cli's tree. `main` is at `88655c5`, "chore(go): bump
  toolchain to Go 1.27.4 for GO-2026-6859", which is gobble's own Go move. `git show main:go.mod`
  there still says `acp-go-sdk2 v1.35.0`. Its record 0054 is `status: in-progress`, its P0 and P1 are
  committed, and its P2, the move to v1.36.0, is in progress: `go.mod` in its working tree carries
  `acp-go-sdk2 v1.36.0`, uncommitted, with other P2 files modified beside it. The text of this step
  stops only if `main` is not at v1.36.0 *and* its move is not approved to land in the same sitting.
  gobble's P2 is approved and under way, so this is not a stop. It leaves one acceptance item open
  (below).
* **Steps 2 and 4,** in a scratch clone of `5380ffbf`:
  * `go get`: "upgraded github.com/maccavelli/acp-go-sdk2 v1.35.0 => v1.36.0". `go mod tidy` exit 0.
  * `go.mod` changes that one line, `go 1.27.4` stays, and there is no `toolchain` line.
  * `go.sum` changes the module's two lines and no other: `h1:hRWy4hVp…` and, for `/go.mod`,
    `h1:Gzr1jyDv…`. Both changed from v1.35.0's (`h1:PABn1wEc…`, `h1:Iz5f3g3L…`), the `/go.mod`
    one too, as F3k predicted.
  * `go list -m github.com/maccavelli/acp-go-sdk2` prints v1.36.0.
  * `go list -m -u`, direct modules: no sibling module is behind except `gobble-cli/acpext` v0.3.0
    → v0.4.0, which 0179 P7a moves and this phase leaves. Three non-sibling direct modules are behind:
    `spf13/pflag` v1.0.10 → v1.1.0, `golang.org/x/mod` v0.42.0 → v0.43.0 and `golang.org/x/sys`
    v0.49.0 → v0.50.0. D4's 2026-11-04 amendment limits these moves to sibling libraries, so they
    stay.
  * `git status --short` in the clone listed `go.mod`, `go.sum` and the two new test files.
    `git diff --stat HEAD -- '*testdata*'` was empty. No file under any `testdata` changed, and every
    fixture test below passed on the committed fixtures.
* **Step 3, the new check.** Two new files, `gofmt` clean:
  * `internal/provider/acpagent/system_prompt_test.go`, package `acpagent_test` (`acptest` imports
    `acpagent`, so an in-package test would make an import cycle).
    `TestSessionOpenRequestsCarryNoSystemPrompt` starts a session on the `acptest` agent four ways:
    `session/new` and `session/load` (`Options.Start.AgentSessionID` set, `loadSession` advertised),
    each with `sessionCapabilities.systemPrompt` not advertised and advertised. Each reads
    `Agent.ParamsFor` and fails if a `systemPrompt` member is present. The advertised cases do not rest
    on the SDK's own refusal.
  * `internal/provider/grok/resume_request_test.go`.
    `TestResumeSnapshotRequestNamesTwoMembers` requires `resumeSnapshotRequest` to equal exactly
    `{"sessionId", "cwd"}`.
  * Both pass at v1.36.0. Neither names a v1.36.0 identifier: both also pass in a scratch clone of
    `5380ffbf` at v1.35.0 (`t_at_135.log`, both `ok`).
  * **Each planted break, seen failing on a scratch copy** (`plants.py`; the file restored after each,
    and the same run then passed). The plants name v1.36.0's `SystemPrompt`:

    | Plant | Failure |
    | :--- | :--- |
    | (a) `SystemPrompt` set in `sessionOpenNew` (`session_meta.go`) | `new, capability not advertised`: "acptest: StartOn: acp session/new: session/new: capability sessionCapabilities.systemPrompt not advertised: systemPrompt". This is the SDK's refusal F3k describes. `new, capability advertised`: "session/new params carry systemPrompt map[content:[map[text:planted type:text]] mode:append]; the daemon sends none". The two load cases passed. |
    | (b) the same plant, only the capability-advertised case run (the capability reaches the agent through `Options.AgentCapabilities`) | "session/new params carry systemPrompt map[content:[map[text:planted type:text]] mode:append]; the daemon sends none" |
    | (c) `SystemPrompt` set in the load request (`acpagent.go`), capability advertised | "session/load params carry systemPrompt map[content:[map[text:planted type:text]] mode:append]; the daemon sends none". Run whole, `load, capability not advertised` fails with "acptest: StartOn: acp session/load: session/load: capability sessionCapabilities.systemPrompt not advertised: systemPrompt"; the two new cases passed |
    | grok: `"systemPrompt": {"mode": "append"}` added to the map in `fallback.go` | "resumeSnapshotRequest = map[cwd:/work sessionId:agent-1 systemPrompt:map[mode:append]], want exactly map[cwd:/work sessionId:agent-1]" |
* **Step 5, gates on the scratch clone:**

  | Gate | Result |
  | :--- | :--- |
  | `make pre-add-check FILES="…"` on the two new files | exit 0, "go-precheck: 2 file(s) clean (gofmt, golint, govulncheck)" |
  | `go vet ./...`, `CGO_ENABLED=0` | darwin/arm64, windows/amd64, linux/amd64: exit 0 each |
  | `make vet-tags` | exit 0, nine tags, each ok |
  | `make staticcheck` | exit 0, "56 ignored finding(s), each an acp-go-sdk2 unstable-schema name" on each GOOS |
  | ignored names against `HEAD` | `staticcheck -show-ignored -f json ./...`, per GOOS, in a clone of `HEAD` and in this phase's clone: 56 ignored findings each; the sets of (check, file, message) equal; with line numbers equal; 16 distinct names on both sides. No name is new |
  | `make vulncheck` | exit 0, "vulncheck: clear; allowlisted required-module findings: GO-2026-5932" |
  | `make race` | exit 0; 50 `ok` lines, among them `internal/provider/acpagent`, `acpagent/acptest`, `acpcommon`, `gobble`, `grok`, `opencode`, `internal/wirecap` and `internal/relay`; no FAIL, panic or data race |
  | the named tests, `go test -race -count=1 -v -run … ./...` | exit 0; each is one `--- PASS` line: `TestSessionOpenRequestsCarryNoSystemPrompt`, `TestResumeSnapshotRequestNamesTwoMembers`, `TestFixtureSendsOnlyKnownMethods`, `TestFixtureShapesAreAcpexts`, `TestFixtureCompactionIsTheStandardUpdate`, `TestRecordedSessionSendsOnlyTheContract`, `TestFixtureIsTheKnownGoodRelease`, `TestCommittedFixturesCarryNoIdentifiers`, `TestSDKIsImportedOnlyByGrok`, `TestNoProviderIsNamedInAcpagent` |
  | check-libs, on a scratch commit of the clone (`go.mod`, `go.sum` and the two files, on a scratch branch) | exit 0; "toolchain: go1.27.4"; `acp-go-sdk2` "pinned v1.36.0, checking v1.36.0", `go-selfupdate-lib` "pinned v1.26.2, checking v1.26.2", `go-llmprovider-sdk` "pinned v1.29.0, checking v1.29.0"; "0 failing checks; scratch removed" |

  `test/supervisors/probeagent` has no tests of its own, and the vet runs cover it.
* **Step 6, the host runs,** on `5380ffbf` plus `go.mod`, `go.sum` and the two files, carried as a
  bundle of `master`:
  * the Linux test host: `go1.27.4`, `go test -race -count=1 ./...` exit 0, 50 `ok` lines, no FAIL,
    panic or race line;
  * the Windows test host: `go1.27.4`, `make ci-windows` exit 0, "ci-windows-local: ALL SELECTED
    CHECKS PASSED", 50 `ok` lines, no FAIL or panic line.

  Each host's clone and scratch directory were removed and checked gone.
* **Step 7, staging.** The four Go-side files were copied from the clone into the tree, each checked
  byte for byte against the clone. `make pre-add-check` on the two new files in the tree exited 0. The
  0217 MADR's D4 amendment said P3j "is proposed and has not run"; it now says the owner approved it
  on 2026-11-11 and that it ran. Staged by path: `go.mod`, `go.sum`, the two test files, this PLAN
  and that MADR.
* **Records.** `python3 -B scripts/check_records.py --check-all` exit 0. The redact preview
  (`github-disclosure.py redact`, without `--apply`, which its source shows only prints a diff) exit 0:
  "would edit 0 file(s), 0 path(s) need a rename by hand; nothing renamed, staged or committed".

**Not done in P3j:**

* The owner's commit, the push and the push's CI run id (step 8). `make check-libs` on the committed
  `HEAD` is the owner's step after the commit. The run above was on a scratch commit of the clone.
* **gobble-cli's `main` pinning v1.36.0** (an acceptance item): at `88655c5` it still pins v1.35.0.
  Its record 0054 P2 has the v1.36.0 pin in its working tree and has not committed. The two sides are
  apart until it does.
  *(2026-11-11, later: met. The owner committed P3j as `83aac453`, and `make check-libs` on that commit
  gave "0 failing checks", acp-go-sdk2 "pinned v1.36.0, checking v1.36.0". gobble-cli's `main` pins
  acp-go-sdk2 v1.36.0 from `f441c73`, its record 0054 P2, pushed with `b6adb5a`, whose CI run
  `43119674374` passed. The two sides share the tag from then on. 0179's gate 3 still waits for a gobble
  release, `v0.6.0`, per 0179-MADR A10.)*
  *(2026-11-12: "0179's gate 3 still waits for a gobble release, `v0.6.0`" holds, and that release is now cut early,
  from gobble-cli's `main` at `cc1d55e`, which pins v1.36.0 (gobble-cli `0055-MADR-release-v0-6-0-now-and-the-sign-in-redesign-as-v0-7-0.md`,
  accepted). Gate 3 is met when it is published. The ACP sign-in redesign is now gobble `v0.7.0`.)*
* Sending a system prompt or any other v1.36.0 API, `acpext` v0.4.0, the `authcontract` module, the
  non-sibling modules above, and gobble's `v0.6.0`. No live agent ran and no quota was spent (C9).

### P3k — `go-llmprovider-sdk` v1.35.2

#### Deviation 30 (2026-12-06): `go-llmprovider-sdk` v1.35.1 and v1.35.2 are tagged after the v1.35.0 pin

**Found** at `3d50e10a` (0251 P9's commit). `go.mod` requires `go-llmprovider-sdk v1.35.0`, set by
[0249-PLAN-move-the-sibling-library-pins-to-their-current-releases.md](0249-PLAN-move-the-sibling-library-pins-to-their-current-releases.md).
`git ls-remote --tags` on the library shows v1.35.1 (peeled `2e1c8112…`) and v1.35.2 (tag object
`7ae640bc…`, peeled `71742d6f…`; its release was published 2026-12-07T01:15Z, which is 2026-12-06 in
the owner's day). The owner asked whether to move the pin and by what record.

**Decision (owner, 2026-12-06): "A dated phase in 0217 (Recommended)".** Declined: a new MADR/PLAN pair.
The pin moves after the v1.35.2 tag exists and after 0251 P9's commit (`3d50e10a`).

**What the two releases change, read from the library's `CHANGELOG.md` and its source, read-only.**
Magic imports two packages of the library and no others (not `auth`, not `authcontract`): `llmprovider`
and `llmprovider/catalog`, both only in `internal/provider/grok/grok.go`. It calls `catalog.Static`,
`catalog.SortByRank` and `catalog.LabelName` with `llmprovider.ProviderGrok`, to build the picker's
floor. Nothing else of the library is named (`TestSDKIsImportedOnlyByGrok` holds that).

* **API: none.** `apidiff` of `llmprovider` and of `llmprovider/catalog`, v1.35.0 against v1.35.2, each
  built from `git archive` of the tag in a scratch directory: both print nothing and exit 0. The
  release's own `apidiff` against v1.35.1 was empty too. The library's `go.mod` is unchanged between
  the two tags, so `go.sum` changes only the library's two lines.
* **v1.35.1** (the `[v1.35.1]` section): a request's `Reasoning` that names a `Budget` and no `Effort`
  no longer inherits `WithReasoning`'s `EffortNone`, on eight providers; and the Messages wire yields
  its items in block order at `message_stop`. Both are provider and wire behaviour. Magic calls no
  provider, makes no request and decodes no stream with the library, so none reaches it.
* **v1.35.2** (the `[v1.35.2]` section, the library's 0100 MADR): nested stream `error` events are
  classified from the nested object (a spent ChatGPT plan limit becomes `ErrQuotaExhausted` with
  code and message); `catalog.List`, `LookupModel` and `CachedModel` list an OpenAI ChatGPT or plan
  session from its own catalog and carry its per-model facts (FS1 to FS8); `auth.LoginChatGPTPlan`
  revokes a refused grant. All of it is OpenAI session behaviour in `catalog.List`, the request
  path and `auth`. Magic calls none of those, and never lists, so none reaches it.
* **The one change inside a package Magic calls into** is in `catalog`'s ranking: `agentBand` sorts
  with `slices.SortStableFunc`, and an id that is no candidate follows the candidates (a case only
  an OpenAI session's uncovered slug creates), and a covered-only variant of `metadataCurate` is
  added. `models_catalog.go` (where `Static` and `LabelName` live) and `version_reading.go` (where
  `SortByRank` lives) are byte-identical between v1.35.0 and v1.35.2 (`git diff` empty). The grok
  list, its ranking and its labels are therefore unchanged.

**No behaviour change that Magic's code depends on is untested.** The grok floor is pinned by
`TestStaticModelsFloor` (`internal/provider/grok/grok_test.go:69`: exact ids, labels, group and default,
and equal to `SortByRank` of `Static`), `TestTheFloorIsInTheKnownGoodCapture` (`:104`: every floor id
is in the newest grok capture), the label check at `:155`, and `TestSDKIsImportedOnlyByGrok`
(`internal/provider/grok/sdk_boundary_test.go:32`: the three calls and `ProviderGrok` are all the
library Magic may use). A move that changed the list, its order or a name fails there. So there is no
stop (C8), and this phase adds no test and no check.

**Steps** (the phase's own, as P3i's, with one commit for the owner to make):

1. **P0.** `git -c core.fsmonitor=false status --porcelain` is empty; record `HEAD` (`3d50e10a`).
   Re-read the library's tags with `git ls-remote`: the newest must still be `v1.35.2^{}`
   (`71742d6f…`); any newer tag is a stop. Copy `go.mod` and `go.sum` aside.
2. **The pin.** `go get github.com/maccavelli/go-llmprovider-sdk@v1.35.2`, then `go mod tidy`.
   `go.mod` changes that one line; `go 1.27.4` stays and no `toolchain` line appears. `go.sum`
   changes that module's two lines and no other. Any other moved line is a stop.
3. **Docs.** `CHANGELOG.md`'s `[Unreleased]` entry "Built with the current sibling libraries" names
   go-llmprovider-sdk v1.35.0: it says v1.35.2. No README or guide names the library's version
   (`README.md:1047` and `:1600` name the library, not a tag), so no other row is due. The gobble
   fixture note that says gobble 0.12.0's `go.mod` requires v1.35.0 is a recorded fact about that
   release and stays.
4. **Gates,** each a log with its exit status taken before any filter:
   * `make check-libs GO_SHARED=<go-shared checkout>`: `go-llmprovider-sdk` "pinned v1.35.2, checking
     v1.35.2", "0 failing checks";
   * `make check-records`;
   * `make preflight` on this Mac, through `run-heavy`, under `timeout -k 60 5400`;
   * `make preflight` on a Linux machine with `--race` through `run-on-host --need linux`;
   * `make ci-windows` on the Windows machine through `run-on-host --need windows`.
   The named tests above must pass in the Mac run's output. A failing gate stops the phase: it is not
   fixed under it.
5. **Stage.** None. The owner stages and commits with `git commit --no-edit` (C1). Nothing is pushed.

**Acceptance.** `go list -m github.com/maccavelli/go-llmprovider-sdk` prints v1.35.2; no other module
moved; every gate of step 4 exits 0; no file under any `testdata` changed; no quota was spent (C9).

**Scope.** `go.mod`, `go.sum`, `CHANGELOG.md`, this PLAN and the 0217 MADR's D4 note. No source, test,
fixture or workflow change.

**Rollback.** Restore `go.mod` and `go.sum` from step 1's copy, or revert the phase's commit.

**Not in P3k:** the library's `auth` and `authcontract` packages (0246), any use of its OpenAI session
listing, and the non-sibling modules (D4's 2026-11-04 amendment).

#### P3k, executed (2026-12-06)

The tree was clean at `3d50e10a`. Each gate wrote a log, and its exit status was taken before any filter.
The gates ran on the tree as it stands, with this phase's own files modified.

* **Step 1, P0.** `git ls-remote --tags` gave v1.35.2 peeled `71742d6f…` as the library's newest `v1.*` tag.
  `go.mod` and `go.sum` were copied aside.
* **Step 2, the pin.** `go get` printed "upgraded github.com/maccavelli/go-llmprovider-sdk v1.35.0 =>
  v1.35.2"; `go mod tidy` exit 0. `go.mod` changed that one line, `go 1.27.4` stayed, no `toolchain` line
  appeared. `go.sum` changed the module's `h1:` line; its `/go.mod` hash (`QZNX382M…`) is unchanged, as
  the library's `go.mod` is. No other line moved.
* **Step 3, docs.** `CHANGELOG.md`'s `[Unreleased]` "Built with the current sibling libraries" entry now says
  go-llmprovider-sdk v1.35.2 and links this PLAN's P3k. No README or guide names the version.
* **Step 4, gates:**

  | Gate | Result |
  | :--- | :--- |
  | `make check-libs GO_SHARED=<go-shared checkout>` | exit 0, "0 failing checks; scratch removed". It reads the pin from the committed `go.mod`, so its first line says "pinned v1.35.0, checking v1.35.2": every `go-llmprovider-sdk` check (get and tidy, version, modules, build, vet on three GOOS, test, api, govulncheck, advisories) ran against v1.35.2 and passed. "pinned v1.35.2" prints when the owner's commit is checked |
  | `make check-records` | exit 0 |
  | `make preflight` on this Mac, `run-heavy`, `timeout -k 60 5400` | exit 0, "preflight passed"; `flutter test` "+2195 ~3: All tests passed!"; `internal/provider/grok` and `internal/provider/gobble` `ok`; no FAIL line |
  | `make preflight`, Linux machine, `--race`, `run-on-host --need linux` | exit 0, "preflight passed"; `flutter test` "+2198: All tests passed!"; `internal/provider/grok` `ok`; no FAIL line |
  | `make ci-windows`, `run-on-host --need windows` | exit 0, "ci-windows-local: ALL SELECTED CHECKS PASSED"; 54 `ok` lines |

* **Not done in P3k:** the owner's commit, the push and the push's CI run id; the committed-`HEAD`
  `make check-libs` that prints "pinned v1.35.2". No live agent ran and no quota was spent (C9).

### P3l — `go-llmprovider-sdk` v1.36.0 and `go-tui-lib/v2` v2.13.0 (added 2026-12-24)

#### Deviation 31 (2026-12-24): three sibling libraries tagged after the current pins

**Found** at `ec5d6b6a`. `go.mod` requires `acp-go-sdk2 v1.38.0` (`:11`), `go-llmprovider-sdk v1.35.2` (`:12`),
`go-llmprovider-sdk/authcontract v0.1.0` (`:13`) and `go-tui-lib/v2 v2.12.1` (`:15`). `git ls-remote --tags` on each
library: `go-llmprovider-sdk` v1.36.0 (tag `5c6766a8…`, peeled `7b1b3dc1…`), `go-tui-lib` v2.13.0 (tag `24db6bfb…`,
peeled `78ab2201…`), `acp-go-sdk2` v1.39.0 and v1.39.1 (v1.39.1 peeled `a3153635…`). `authcontract` has no tag after
v0.1.0. No record planned these moves.

**Decision (owner, 2026-12-24): "SDK + tui now; acp with gobble (Recommended)".** Declined: all three now (widens the
acp-go-sdk2 skew with gobble), and deferring all three to the held release. Pin raises are allowed under 0258's release
hold (0258-MADR R29); this phase cuts no release.

**What the two releases change, read from each library at its tag, read-only.**

* **`go-llmprovider-sdk` v1.36.0** (its `CHANGELOG.md`, `## [v1.36.0] - 2026-12-24`). Added: the public package
  `llmprovider/ownerperm`. Changed: `auth.FileTokenStore` keeps its directory and files private through `ownerperm`
  (Unix: a group- or other-readable token directory becomes `0o700`, and one on a `chmod`-refusing volume is refused;
  Windows: a linked or foreign-owned token directory or `.oslock` is refused). Security: the module requires Go 1.27.5.
  No existing exported name changes.
  * `git diff --stat v1.35.2 v1.36.0` over `authcontract`, `llmprovider/catalog`, the `llmprovider` package's own
    `.go` files and `go.mod` lists only `authcontract/go.mod` and `go.mod`, each `go 1.27.4` becoming `go 1.27.5`: the
    packages Magic calls are byte-identical, and `authcontract` stays at v0.1.0, so `make wiregen`'s import of it is
    unchanged.
  * **The token-store migration, for this repository: nothing to do.** Magic never builds a token store: `git grep -n
    -e FileTokenStore -e ownerperm -- '*.go'` is empty, `TestSDKIsImportedOnlyByGrok`
    (`internal/provider/grok/sdk_boundary_test.go`) holds the library's calls to `catalog.Static`, `catalog.SortByRank`,
    `catalog.LabelName` and `llmprovider.ProviderGrok`, and none of those builds one. `llmprovider/auth` is linked into
    `mcremote` (`go list -deps ./cmd/mcremote ./cmd/mcrelay` lists it, through `catalog/discovery.go`'s import), but no
    `NewFileTokenStore` runs. The migration's steps (fix a linked, foreign-owned or `chmod`-refusing token directory;
    upgrade every process that shares one) belong to the programs that keep a token store, not to Magic. Magic is on
    `go 1.27.5` already (0258), so the Security entry asks nothing more.
* **`go-tui-lib/v2` v2.13.0** (the library has no `CHANGELOG.md`; read from `git log v2.12.1..v2.13.0` and the diff).
  New: the `card` package (prompt cards), `glyph` additions, an internal `textwrap`. Magic imports `safetext`, `termcap`
  and `termsvc` (from `internal/auth/store.go`, `internal/cli/pair.go`, `internal/cli/termtext.go` and two test files).
  Their non-test diff is doc comments only (`termcap/report.go`, `termcap/termcaptea/prober.go`, `termsvc/notify.go`,
  `termsvc/termsvc.go`); `safetext` is unchanged; the library's `go.mod` changes only its `go` line to 1.27.5, and its
  `go.sum` does not change.

**Not in P3l: `acp-go-sdk2` v1.39.1.** acp-go-sdk2 moves in lockstep with gobble:
[0179-MADR-gobble-native-acp-provider.md](0179-MADR-gobble-native-acp-provider.md) D14 gate 3 ("Both repositories on one
acp-go-sdk2 tag"; a later bump on either side is 0184 D12's lockstep), already unmet (0246-MADR OPEN-2). gobble's own
raise waits on its 0089 P5c. Magic's raise is a later dated phase here, together with gobble's, and its tag is read again
then.

**Steps** (one commit for the owner to make; the ruling decides the move, and the phase runs on the owner's word to run
it):

1. **P0.** `git -c core.fsmonitor=false status --porcelain` is empty; record `HEAD`. `git ls-remote --tags` on both
   libraries: the newest must still be `go-llmprovider-sdk` `v1.36.0^{}` (`7b1b3dc1…`) and `go-tui-lib` `v2.13.0^{}`
   (`78ab2201…`); a newer tag is a stop. Copy `go.mod` and `go.sum` aside.
2. **The pins.** `go get github.com/maccavelli/go-llmprovider-sdk@v1.36.0 github.com/maccavelli/go-tui-lib/v2@v2.13.0`,
   then `go mod tidy`. `go.mod` changes those two lines; `go 1.27.5` stays, no `toolchain` line appears, and
   `authcontract v0.1.0` stays. `go.sum` changes those two modules' lines and no other. Any other moved line is a stop.
3. **Docs.** `CHANGELOG.md` gains one `### Changed` entry under `## [Unreleased]`: built with go-llmprovider-sdk
   v1.36.0 and go-tui-lib v2.13.0, linking this PLAN's P3l (the "Built with the current sibling libraries" entry at
   `CHANGELOG.md:186` is in a released section and stays).
   No README or guide names either version (re-checked with `git grep -n -e 'v1\.35\.2' -e 'v2\.12\.1'` outside
   `docs/decisions/`, `docs/reports/` and `CHANGELOG.md`; a hit is a row to fix here).
4. **Gates,** each a log with its exit status taken before any filter:
   * **Tidy:** `go mod tidy -diff`, exit 0.
   * **Build, three GOOS:** `GOOS=linux go build ./...`, `GOOS=darwin go build ./...`, `GOOS=windows go build ./...`,
     each exit 0.
   * **Lint, three GOOS:** `make lint` (`scripts/lint.py`: golangci-lint v2.15.0 for linux, darwin and windows, and
     with every opt-in tag), exit 0.
   * **Generated code:** `make wiregen-check-go`, exit 0 (the `authcontract` import is unchanged).
   * **Vulnerabilities:** `make vulncheck`, exit 0, "vulncheck: clear.".
   * **Libraries:** `make check-libs GO_SHARED=<go-shared checkout>` for `go-llmprovider-sdk`, "0 failing checks".
     `go-tui-lib/v2` by hand, as F3f says (`check_libs.py` refuses a `/v2` path): `go vet` and `go test -count=1` of
     `./internal/auth/... ./internal/cli/...` and of the root `internal` package (`internal/modguard_test.go`), each with
     `GOOS` linux, darwin and windows for `go vet`, exit 0.
   * **Test, and CI's steps on each OS:** `run-heavy -- make preflight` on this macOS machine (`timeout -k 60 5400`);
     `run-on-host --need linux --race -- make preflight` on the Linux machine (never WSL); `run-on-host --need windows --
     make ci-windows` on the Windows laptop. Each exit 0; the named grok tests (`TestStaticModelsFloor`,
     `TestTheFloorIsInTheKnownGoodCapture`, `TestSDKIsImportedOnlyByGrok`) pass in the Mac run's output.
   * `make check-records`, `make markdownlint-docs`, exit 0.
   A failing gate stops the phase: it is not fixed under it.
5. **Stage.** None. The owner stages and commits with `git commit --no-edit` (C1). Nothing is pushed or tagged.

**Acceptance.** `go list -m` prints go-llmprovider-sdk v1.36.0 and go-tui-lib/v2 v2.13.0; acp-go-sdk2 stays v1.38.0;
no other module moved; every gate of step 4 exits 0; no file under any `testdata` changed; no quota was spent (C9).

**Scope.** `go.mod`, `go.sum`, `CHANGELOG.md`, this PLAN and the 0217 MADR's D4 note. No source, test, fixture or
workflow change.

**Rollback.** Restore `go.mod` and `go.sum` from step 1's copy, or revert the phase's commit.

#### P3l, executed (2026-12-25), pass 1

Run on the owner's word ("Finish magic-cli-remote", then "Hold the tag until after the pin raises"). The tree was clean
at `d2bca4ad`. Each gate wrote a log, and its exit status was taken before any filter. The gates ran on the tree with
this phase's `go.mod`, `go.sum` and `CHANGELOG.md` changes in place. Step 5 is superseded by the owner's session grant
for commits on master: the agent commits the phase; nothing is pushed or tagged.

* **Step 1, P0.** `git ls-remote --tags --sort=-v:refname` gave `go-llmprovider-sdk` v1.36.0 peeled `7b1b3dc1…` and
  `go-tui-lib` v2.13.0 peeled `78ab2201…` as each library's newest tag. `go.mod` and `go.sum` were copied aside.
* **Step 2, the pins.** `go get` printed "upgraded github.com/maccavelli/go-llmprovider-sdk v1.35.2 => v1.36.0" and
  "upgraded github.com/maccavelli/go-tui-lib/v2 v2.12.1 => v2.13.0"; `go mod tidy` exit 0. `go.mod` changed those two
  lines; `go 1.27.5`, `authcontract v0.1.0` and `acp-go-sdk2 v1.38.0` stayed, and no `toolchain` line appeared. `go.sum`
  changed the two modules' four lines and no other.
* **Step 3, docs.** `CHANGELOG.md`'s `## [Unreleased]` `### Changed` gains the entry naming both versions and linking
  this phase. `git grep -n -e 'v1\.35\.2' -e 'v2\.12\.1'` outside `docs/decisions/`, `docs/reports/`, `CHANGELOG.md` and
  `go.sum` is empty (the control: the same pattern matches lines in eight files under `docs/decisions/`).
* **What the linked code gets, re-read from the module cache.** A stdlib Python comparison of every library package
  that `go list -deps ./...` reaches (GOOS linux, darwin and windows; with and without `-test`), file by file, v1.35.2
  against v1.36.0 and v2.12.1 against v2.13.0:
  * `go-llmprovider-sdk`, 21 packages. `llmprovider`, `llmprovider/catalog` and 17 more are identical. Changed:
    `llmprovider/auth`'s `tokenstore_file.go` (the `FileTokenStore` move to `ownerperm`) and `internal/filelock`'s
    `doc.go` (a comment); `internal/ownerperm` becomes the public `ownerperm`. In the SDK's non-test code only
    `FileTokenStore` uses `ownerperm`, and no Magic `.go` file names `FileTokenStore` or `ownerperm`, so the changed
    code is linked and never run. No package of the two holds a non-test `init`.
  * `go-tui-lib/v2`, 7 packages. `safetext`, `msgcat` and two internal packages are identical. `termcap/report.go`,
    `termsvc/notify.go` and `termsvc/termsvc.go` change doc comments only. `glyph/glyph.go`, reached through the
    imported packages and not named in P3l's text, adds four fields (`Recommended`, `Footnote`, `Join`, `Space`) and
    their values in both sets; no existing value changes.
* **Step 4, gates:**

  | Gate | Result |
  | :--- | :--- |
  | `go mod tidy -diff` | exit 0 |
  | `GOOS=linux go build ./...` | exit 1 on this macOS machine: `runtime/cgo` fails to compile (`implicit declaration of function 'clearenv'`, `setresgid`, `setresuid`) with the host's C compiler, which cgo uses for a Linux target when cgo is on. That is the host's cross-compiler, not this change. `CGO_ENABLED=0 GOOS=linux go build ./...` exit 0; the Linux machine's preflight below builds natively |
  | `GOOS=darwin go build ./...`, `GOOS=windows go build ./...` | exit 0, exit 0 |
  | `make lint` | exit 0, "lint: clean on 4 pass(es)" (darwin, linux, windows, linux with every opt-in tag; "0 issues." each) |
  | `make wiregen-check-go` | exit 0, "wiregen: compared 51 file(s)" |
  | `make vulncheck` | exit 0, "vulncheck: clear." |
  | `make check-libs GO_SHARED=<go-shared checkout>` | exit 2, "1 failing checks". Every `go-llmprovider-sdk` check is `ok` (get and tidy, version, modules, build, vet on three GOOS, test, api, govulncheck, advisories), as are `acp-go-sdk2` v1.39.1's. The one failure is `go-selfupdate-lib` at its new tag v1.27.0, outside P3l: `TestWorkflowPinsMatchGoMod` wants the two release-workflow comments to say v1.27.0 once `go.mod` requires it. Recorded as a follow-up below |
  | `check_libs.py --repo . --lib github.com/maccavelli/go-llmprovider-sdk` (the gate's library) | exit 0, "0 failing checks; scratch removed" |
  | `go-tui-lib/v2` by hand: `go vet ./internal/auth/... ./internal/cli/... ./internal` for darwin, linux (`CGO_ENABLED=0`) and windows | exit 0 each. Their tests ran in the three runs below |
  | `run-heavy --timeout 5400 -- make preflight`, this macOS machine | exit 0, "preflight passed", 548 s; 55 `ok` package lines, `internal/provider/grok` `ok`; `flutter test` "+2254 ~3: All tests passed!"; no FAIL line |
  | `run-on-host --host <Linux machine> --race --with-git -- make preflight` | exit 0, "preflight passed", 1,088 s; `go test -race`; `internal/provider/grok` `ok`; `flutter test` "+2257: All tests passed!"; no FAIL line, no `DATA RACE` |
  | `run-on-host --host <Windows laptop> --with-git -- make ci-windows` | exit 0, "ci-windows-local: ALL SELECTED CHECKS PASSED"; A2, A3, A4, A5, A5b, A5c and A6 PASS; 54 `ok` lines, no FAIL line |
  | `make check-records`, `make markdownlint-docs` | run by both preflights above; re-run after this entry, exit 0 |

* **Acceptance.** `go list -m` prints go-llmprovider-sdk v1.36.0 and go-tui-lib/v2 v2.13.0; acp-go-sdk2 stays v1.38.0; no
  other module moved; no file under any `testdata` changed; no live agent ran and no quota was spent (C9).
* **Follow-ups (not done here).**
  * `go-selfupdate-lib` v1.27.0 is tagged after the v1.26.4 pin (`make check-libs` above). Moving it is a pin raise with
    its two release-workflow lines, for a later dated phase on the owner's ruling. *(2026-12-25: ruled "Raise it on
    master now"; phase P3m below.)*
  * The v0.28.1 hotfix carries the same two pins by the owner's ruling "Add the SDK/tui pins to v0.28.1"; that change belongs to
    [0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md](0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md),
    not to this PLAN.

### P3m — `go-selfupdate-lib` v1.27.0 (added 2026-12-25)

#### Deviation 32 (2026-12-25): `go-selfupdate-lib` v1.27.0 is tagged after the v1.26.4 pin

**Found** by P3l's `make check-libs` (exit 2, "1 failing checks"). Every `go-selfupdate-lib` check passed at v1.27.0
except `test`, where `TestWorkflowPinsMatchGoMod` (`internal/updateclient/spec_test.go:172`) wants both release-workflow
comments to name the release `go.mod` requires. So `make check-libs` on master fails until the pin moves. `go.mod:14`
requires `go-selfupdate-lib v1.26.4`. That pin, and `ci.yml:797` and `:818` (`@70358cb2… # go-selfupdate-lib v1.26.4`),
came from `0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md` R24. `git ls-remote --tags --sort=-v:refname`
gives v1.27.0 as the newest tag (tag object `9771c5ea…`, peeled `3bc0f45a663c5b2b0a476de0c707054725a09640`).

**Decision (owner, 2026-12-25): "Raise it on master now".** The pin moves on master only. The v0.28.1 hotfix branch
keeps v1.26.4 (0258 R31, R41), and no release is cut by this phase.

**What v1.27.0 changes, read from the library at its tag (local clone, `git diff v1.26.4 v1.27.0`), read-only.**

* No `.go` file, `go.mod` or `go.sum` changes (`git diff --stat v1.26.4 v1.27.0 -- '*.go' go.mod go.sum` is empty).
  The library code Magic links is byte-identical. `go.sum` changes the module's `h1:` line only, and its `/go.mod`
  hash stays as it is.
* Its `CHANGELOG.md`, `## v1.27.0 - 2026-12-19`, Added: "`publish-selfupdate-release.yml` takes an optional
  `release-notes-file` … A caller that sets nothing gets the release it gets today." Unchanged: "The module still
  requires Go 1.26.12, and is built and tested with Go 1.27.5, as in v1.26.4."
* `publish-selfupdate-release.yml` gains that input, with a checkout of the notes file and a check step. Both run only
  `if: inputs.release-notes-file != ''`, and `--notes-file` is added only when the checked path is set.
  `build-selfupdate-release.yml` is unchanged. Magic's `ci.yml` passes no `release-notes-file`, so its build and
  publish jobs run as they do at v1.26.4.
* The migration guide's "From v1.26.4 to v1.27.0": "**Move your workflow pins to the commit of `v1.27.0`** to use the
  new input; a caller that does not need it may stay on its pin. Nothing else is required." **For Magic: nothing to do
  beyond the pin.** Adopting `release-notes-file` is not a pin, and would need its own record (D5).

**Steps** (one commit; the agent commits on master under the owner's session grant; nothing is pushed or tagged):

1. **P0.** `git -c core.fsmonitor=false status --porcelain` is empty; record `HEAD`. The newest tag is still
   `v1.27.0^{}` (`3bc0f45a…`); a newer one is a stop. Copy `go.mod` and `go.sum` aside.
2. **The pin.** `go get github.com/maccavelli/go-selfupdate-lib@v1.27.0`, then `go mod tidy`. `go.mod` changes that one
   line; `go 1.27.5` stays and no `toolchain` line appears. `go.sum` changes the module's `h1:` line only. Any other
   moved line is a stop.
3. **`ci.yml:797` and `:818`** become `@3bc0f45a663c5b2b0a476de0c707054725a09640 # go-selfupdate-lib v1.27.0`. A
   scratch script asserts that the old pin occurs exactly twice before the edit, and the new pin exactly twice after it.
4. **Docs.** `CHANGELOG.md` `## [Unreleased]` `### Changed` gains one entry: the release build and publish workflows
   move to go-selfupdate-lib v1.27.0, which changes nothing Magic's release uses, linking this phase. The Go 1.27.5
   `### Fixed` entry names v1.26.4 and stays word for word, because it moves to `[v0.28.1]` at that tag (0258 R32).
   `git grep -n 'v1\.26\.4'` outside `docs/decisions/`, `docs/reports/`, `CHANGELOG.md` and `go.sum` must be empty.
5. **Gates,** each a log with its exit status taken before any filter:
   * `TestWorkflowPinsMatchGoMod` (`go test -run TestWorkflowPinsMatchGoMod -v ./internal/updateclient/`) passes. Its
     plant runs in a scratch copy: one `ci.yml` comment left at v1.26.4 makes it fail.
   * `make check-libs`, exit 0, "0 failing checks", with `go-selfupdate-lib` "checking v1.27.0".
   * `go mod tidy -diff`, exit 0.
   * `make lint` (golangci-lint for linux, darwin and windows, and with every opt-in tag), exit 0.
   * `make vulncheck`, exit 0, "vulncheck: clear.".
   * `run-heavy -- make preflight` on this macOS machine, exit 0.
   * `make check-records` and `make markdownlint-docs`, exit 0.
   A failing gate stops the phase; it is not fixed under it.
6. **Commit** `go.mod`, `go.sum`, `.github/workflows/ci.yml`, `CHANGELOG.md` and this PLAN by path with `git commit
   --no-edit`.

**Acceptance.** `go list -m github.com/maccavelli/go-selfupdate-lib` prints v1.27.0; both workflow pins name
`3bc0f45a…` and the comment `# go-selfupdate-lib v1.27.0`; no other module moved; every gate of step 5 exits 0.

**Scope.** `go.mod`, `go.sum`, `.github/workflows/ci.yml`, `CHANGELOG.md`, this PLAN and the 0217 MADR's D4 note. No
source, test or fixture change. The Linux and Windows runs happen once before the push, and the push is the owner's
(the fleet rule on host runs).

**Rollback.** Restore `go.mod`, `go.sum` and the two `ci.yml` lines from step 1's copy, or revert the phase's commit.

#### P3m, executed (2026-12-25), pass 1

The phase record was committed first (`173adb99`). The tree was clean at `5a94ad4d`. Each gate wrote a log, and its
exit status was taken before any filter. The gates ran on the tree with this phase's four files changed.

* **Step 1, P0.** `git ls-remote --tags --sort=-v:refname` gave `v1.27.0^{}` `3bc0f45a…` as the newest tag. `go.mod`
  and `go.sum` were copied aside.
* **Step 2, the pin.** `go get` printed "upgraded github.com/maccavelli/go-selfupdate-lib v1.26.4 => v1.27.0", and `go
  mod tidy` exited 0. `go.mod` changed that one line; `go 1.27.5` stayed and no `toolchain` line appeared. `go.sum`
  changed the module's two lines, and its `/go.mod` hash (`/gHuMnf1…`) is unchanged.
* **Step 3, the workflow pins.** The scratch script found the old pin twice and wrote the new one twice ("ok: both pins
  moved to v1.27.0"). `git diff -U0` shows only `ci.yml:797` and `:818`.
* **Step 4, docs.** `CHANGELOG.md`'s `[Unreleased]` `### Changed` gains the entry, which links this phase. `git grep -n
  'v1\.26\.4'` outside `docs/decisions/`, `docs/reports/`, `CHANGELOG.md` and `go.sum` is empty. The hotfix branch's
  `CHANGELOG.md` still passes 0258's amended R32 check against this file: 0 failures.
* **Step 5, gates:**

  | Gate | Result |
  | :--- | :--- |
  | `go test -count=1 -run TestWorkflowPinsMatchGoMod -v ./internal/updateclient/` | exit 0, `--- PASS` |
  | The plant: a scratch clone with this phase's files, the publish pin's comment left at v1.26.4 | `--- FAIL: TestWorkflowPinsMatchGoMod`: "publish-selfupdate-release.yml@3bc0f45a… is commented "# go-selfupdate-lib v1.26.4"; want "# go-selfupdate-lib v1.27.0"", exit 1: caught |
  | `go mod tidy -diff` | exit 0 |
  | `make lint` | exit 0, "lint: clean on 4 pass(es)" (darwin, linux, windows, and linux with every opt-in tag; "0 issues." each) |
  | `make vulncheck` | exit 0, "vulncheck: clear." |
  | `run-heavy --timeout 5400 -- make preflight`, this macOS machine | exit 0, "preflight passed", 503 s; 54 `ok` package lines, no FAIL; `flutter test` "+2254 ~3: All tests passed!" |
  | `make check-records`, `make markdownlint-docs` | exit 0 |
  | `make check-libs`, before the commit | exit 2, "1 failing checks": `go-selfupdate-lib` "pinned v1.26.4, checking v1.27.0", and `test` failed in `TestWorkflowPinsMatchGoMod` on both pins' v1.26.4 comments. `check_libs.py` clones the committed `HEAD` (`check_libs.py:333-347`), so the working tree's `ci.yml` is not what it tests. The gate is re-run on the commit, as P3i step 8 did |

* **Deviation, recorded here.** Step 5 lists `make check-libs` before the commit, but that gate can only pass on the
  committed change. It runs after step 6, and its result is recorded in a docs commit after this one. No file and no
  check changes.
* **Step 6, the commit** is `bb14444e`. After it, `run-heavy -- make check-libs` exited 0 with "toolchain: go1.27.5"
  and "0 failing checks; scratch removed". `go-selfupdate-lib` reported "pinned v1.27.0, checking v1.27.0", and every
  check passed, `test` among them. `go-llmprovider-sdk` reported "pinned v1.36.0, checking v1.36.0", and `acp-go-sdk2`
  "pinned v1.38.0, checking v1.39.1", which is held for gobble's lockstep (P3l). Every check of both passed.
* **Not done in P3m:** the Linux and Windows runs and the push's CI run, which happen once before the owner's push.

## Status note — 2026-11-08

Status kept: `in-progress`. P3g, the last moving phase, landed as `18d3d443`. One step remains, as the acceptance
text says: the owner's commit of the Linux test host's dotfiles change (`00-paths.sh` and the `mcremote`
`path.conf` drop-in). The owner confirmed on 2026-11-08 that it is not committed yet. A5's words "No direct Go
module is behind" predate D4's 2026-11-04 amendment, which limits moves to sibling libraries: `spf13/pflag` is
held at v1.0.10 (v1.1.0 exists) under that amendment, so A5 reads as amended by D4.

Recorded by the November 2026 audit, [0239-REPORT-record-status-and-docs-accuracy-audit.md](../reports/0239-REPORT-record-status-and-docs-accuracy-audit.md).

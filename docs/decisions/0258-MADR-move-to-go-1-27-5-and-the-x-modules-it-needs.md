---
status: proposed
date: 2026-12-11
decision-makers: Project Owner
consulted: "0169-MADR-standardize-toolchains-on-current-supported-advisory-free-releases.md (D1); 0217-MADR-update-every-pin-to-its-current-release.md (F1); 0174-MADR-keep-dependencies-free-of-known-advisories.md; the coordinator's measurements of 2026-12-11"
informed: none
---
<!-- markdownlint-disable MD013 MD024 MD060 -->

# MADR 0258: Move this repository to Go 1.27.5 and to the `golang.org/x` modules that release needs

## Context and Problem Statement

A Go security release, go1.27.5, landed on 2026-12-11. The owner's words: "i had to update the go version and toolkits
to 1.27.5 due to a CVE vulnerability that just came out. i want the environment assessed, documentation updated, and
stable before we resume real coding work." The owner ruled the installed binaries are fixed by patch releases after the
pins land; tags and releases are the owner's.

This repository ships `mcremote` and `mcrelay`; the installed builds are v0.28.0 (built with go1.27.4), and `mcremote`
runs as a live service on the Linux machine. The coordinator measured, with `govulncheck -mode=binary` on those
installed binaries, standard-library advisories fixed in go1.27.5 (GO-2026-7037, -7038, -7039, -7049, -7051, -7052),
`golang.org/x/net` below v0.64.0 (GO-2026-7051, -7052) and `golang.org/x/crypto` v0.58.0 (GO-2026-5932, whose "Fixed
in" names only the pseudo-version `v0.58.1-0.20261009181718-2f1f834330b2`).

Every dev host already runs go1.27.5 with `GOTOOLCHAIN=go1.27.5` (the coordinator's evidence; this macOS machine
re-checked: `go version go1.27.5 darwin/arm64`). CI does not: it reads this repository's pins.

### What was observed (2026-12-11, HEAD `b1815e31`, tree clean)

**The pins.**

* `go.mod:3` is `go 1.27.4`. There is no `toolchain` line (`grep '^toolchain' go.mod` finds none). There is no
  `go.work`. The only other `go.mod` is the test fixture `internal/updateclient/testdata/fixture/go.mod:3`, `go 1.27.4`.
* CI chooses Go in four places in this repository, all `actions/setup-go` at `b7ad1dad31e06c5925ef5d2fc7ad053ef454303e` (v7.0.0) with
  `go-version-file: go.mod`: `.github/workflows/ci.yml:93` (job `go`, which also runs the docs lint), `:263` (the `Go (windows/amd64)` and
  `Go (darwin/arm64)` matrix legs, `runs-on` `windows-latest` and `macos-15`), `:379` (job `live-supervisors`) and
  `.github/workflows/docs.yml:59`. No job sets `GOTOOLCHAIN`, names a container image for Go, or has a floor job
  (`grep -i floor` over `.github/workflows/*.yml` finds nothing).
* **The release build and publish jobs choose Go in a fifth and sixth place, inside go-selfupdate-lib's reusable
  workflows.** `.github/workflows/ci.yml:797` (job `build`) and `:818` (job `publish`) call
  `build-selfupdate-release.yml` and `publish-selfupdate-release.yml` at go-selfupdate-lib v1.26.3 (commit
  `1dffdc9dee24a7534513dc51c9039408be37c09b`). Read at that commit in the library's checkout: the build workflow's
  `setup-go` step has `go-version-file: src/${{ inputs.module-dir }}/go.mod` (`build-selfupdate-release.yml:104-108`),
  the caller's `go.mod`, so the shipped `mcremote` and `mcrelay` take go1.27.5 from R1; the publish workflow's archive
  check builds the library's own tool with `go-version-file: .core-lib-release-tools/go.mod`
  (`publish-selfupdate-release.yml:306-326`), whose `go.mod` at v1.26.3 says `go 1.26.11` and `toolchain go1.27.4`, so
  that CI-side step runs on go1.27.4 until the pin moves. This repository passes no `sign` input, so the library's signer
  job does not run. The build job is the one place the fix reaches users. `go.mod:14` requires `go-selfupdate-lib
  v1.26.3` (`go.sum:96-97`); `CHANGELOG.md:168` names it as history.
* **What `go-version-file` reads, from the pinned action's own source** (`src/installer.ts`, `parseGoVersionFile`, at that
  commit): for a `go.mod`, when `GOTOOLCHAIN` is not `local` it matches `^toolchain go(1\.\d+...)` first and returns it;
  otherwise it matches `^go (\d+(\.\d+)*)`. `src/main.ts:181-190` then sets `GOTOOLCHAIN=local` for the job's steps.
  This `go.mod` has no `toolchain` line, so CI installs the version of the `go` line. A future `toolchain` line would
  win over the `go` line, and is therefore not added (row R2).
* Whether a library's consumers inherit its `go` line but not its `toolchain` line is not established from the installed
  SDK (`go help` has no toolchain topic; `$(go env GOROOT)/doc` does not carry the module reference), and it does not
  matter here: this repository is an application, with all packages under `internal/` and `cmd/`, and its own
  libraries are separate repositories. Recorded as a question closed by scope, not as a fact.

**Mentions of 1.27.4 outside `docs/decisions/` and `docs/reports/`** (`git grep -n '1\.27\.4'`, 21 lines in 15 files):

| Where | Class |
| --- | --- |
| `go.mod:3` | current state, must change |
| `internal/updateclient/testdata/fixture/go.mod:3` | test data, changes with its test (`client_test.go:90-106` builds it) |
| `README.md:300` | current state, must change |
| `docs/guides/standards/go/README.md:3,7,19` and the other eight guides' front matter (`cli`, `concurrency`, `config`, `core`, `logging`, `network`, `session`, `testing`, line 3 of each) | current state, must change |
| `CHANGELOG.md:308` ("The binaries build with Go 1.27.4, which fixes GO-2026-6859") | history, stays |
| `internal/provider/gobble/testdata/wire/0.12.0/meta.json:10` (the Go version gobble 0.12.0 was built with) | history, stays |
| `scripts/wiregen_test.py:105,118,925,945,946` | test data, changes with its test (mock `go version` output and a mock `go.mod`; `scripts/wiregen.py:2746-2755` compares only major and minor) |

**The `x/` modules.** `go.mod:66-67` has `golang.org/x/crypto v0.58.0 // indirect` and `golang.org/x/net v0.62.0 //
indirect`.

* `go mod why -m`: both are reached through `internal/certs` and `github.com/caddyserver/certmagic` (v0.25.6), the
  packages `golang.org/x/crypto/ocsp` and `golang.org/x/net/idna`. `go list -deps ./...` shows the crypto packages in
  the build are `cryptobyte`, `cryptobyte/asn1`, `ocsp` and the standard library's vendored copies; no
  `golang.org/x/crypto/openpgp` (`go list -deps -test ./...` finds none either; `go mod why -m
  golang.org/x/crypto/openpgp` answers "main module does not need module golang.org/x/crypto/openpgp"). The importer of
  `openpgp` named by the advisory is not in this module's graph, so there is nothing to drop or replace here;
  `scripts/vulncheck-allow.txt:6` already records the same reasoning (dated 2026-09-29).
* `govulncheck -show verbose ./...` at HEAD with go1.27.5, source mode, exit 3: **one called vulnerability**,
  GO-2026-7051 in `golang.org/x/net@v0.62.0` (fixed in v0.64.0), reached from `internal/daemon/daemon.go:523`
  (`http.Server.Serve`, to `idna.Profile.ToASCII`) and `internal/certs/acme.go:167` (`certmagic.NewCache`, to
  `idna.ToASCII`). Two more in modules required but not called: GO-2026-7052 (x/net) and GO-2026-5932 (x/crypto).
  A `go build ./cmd/mcremote` with go1.27.5 shows `go1.27.5` in `go version -m`; `govulncheck -mode=binary` on it still
  reports GO-2026-7051 until x/net moves.
* **Trial on a scratch copy of HEAD** (`git archive`, not the working tree): `go get golang.org/x/net@v0.64.0` and `go
  mod tidy` resolve to `x/net v0.64.0`, **`x/crypto v0.60.0`** (x/net v0.64.0 requires it), `x/sys v0.49.0` to `v0.50.0`
  (a direct requirement, `go.mod:25`), `x/term v0.47.0` to `v0.48.0` and `x/text v0.43.0` to `v0.44.0`; `go.sum` changes
  by 17 diff lines. `govulncheck -show verbose ./...` on that copy: "No vulnerabilities found", exit 0, with no module-level
  finding left, so GO-2026-5932 is gone at crypto v0.60.0; `govulncheck -mode=binary` on a binary built from it: "No
  vulnerabilities found".

**Which binaries the gates run.** `make preflight` ends its Go part with `./bin/mcremote version` and `./bin/mcrelay version`
(`Makefile:505-506` at HEAD, after the release-build step), which run the binaries it has just built in the build tree.
`mcremote`'s `main` runs `libservice.LoadHandOffEnvContext` and `cli.Execute` (`cmd/mcremote/main.go:21-37`); the
`version` command prints and exits. Neither touches the installed binary or the live service (row R19).

**Changelog and release.** `CHANGELOG.md` follows Keep a Changelog; `## [Unreleased]` (`CHANGELOG.md:10`) has `Added`,
`Changed`, `Removed` and `Fixed` sections, and the 1.27.4 move was entered under `Fixed` (line 308) with a link to its
record. Versions are the owner's `vX.Y.Z` tags; the latest is v0.28.0. HEAD is one commit past v0.28.0:
`b1815e31 feat(wire): fold keyed state and stamp history with schema hash`, the owner's commit of 0251 PLAN Phase 10,
whose delta review and three full gates had not run before it was committed. The owner ruled the number
(2026-12-11): "Number by content (Recommended)": this release is `v0.29.0`, because it ships the 0251 P10 work (a `feat`).
The owner tags.

**Gate.** `AGENTS.md` ("race" line 51) requires `make test` and `make race` / `go test -race ./...` before a commit; `make
preflight` (`Makefile:468-521`) is CI's order gate-for-gate and includes `go test -race ./...`. `make vulncheck` runs
`scripts/vulncheck.sh`, which fails on any called or imported finding and on a required-module finding not in
`scripts/vulncheck-allow.txt`. On Windows the gate is `make ci-windows`.

## Decision Drivers

* The CVE fixes are in go1.27.5 and in x/net v0.64.0; CI and the next release must build with them.
* One source of truth for the toolchain: the `go` line of `go.mod`, which CI reads (observed above).
* The owner's rulings: no backwards-compatibility engineering; tags and releases are the owner's; full semver pins.
* `mcremote` is a live service: nothing here starts a built binary beside it.
* The owner's rulings of 2026-12-11 (quoted in the rows that apply them): the release number, the sequencing of the
  go-selfupdate-lib v1.26.4 pin, the P10 review before release, and x/crypto as x/net resolves it.

## Considered Options

* **A. Pin go1.27.5 and take the `x/` modules the fix resolves, in one change** (chosen).
* **B. Pin go1.27.5 only.** Leaves GO-2026-7051 called from `daemon.Run`.
* **C. Pin go1.27.5 and add a `toolchain go1.27.5` line.** A second source that wins over the `go` line in CI.
* **D. Do nothing; rely on the hosts' `GOTOOLCHAIN` pin.** CI would still build with go1.27.4.

## Decision Outcome

Chosen option: "A", because it is the only option that makes CI, the dev hosts and the next release all build
with the fixed standard library and with no called advisory, from one `go` line, and because the trial shows the x/net
fix also clears GO-2026-5932 with no further step. B leaves a reachable advisory; C adds a pin that outranks the one
CI is documented to read; D leaves CI on a vulnerable standard library.

Every row is `decided` or `out of scope`; none is `open`. O1 and O2 were answered by the owner on 2026-12-11.

### State table

`decided` rows name the check that pins the outcome. `open` rows carry three options, recommended first, each with
its cost.

| Row | Input or condition | Status | Outcome and pinning check |
| --- | --- | --- | --- |
| R1 | `go.mod:3` | decided | `go 1.27.5`. Check: `go list -m -f '{{.GoVersion}}'` prints `1.27.5`; `go version -m` of a scratch-built `mcremote` and `mcrelay` shows `go1.27.5`; `go version -m` of the release assets of the tagged release (R25) shows `go1.27.5`. |
| R2 | `toolchain` line | decided | None added or kept. Check: `git grep -n '^toolchain' -- go.mod` is empty. CI's `go-version-file` then reads the `go` line (action source above). |
| R3 | `internal/updateclient/testdata/fixture/go.mod:3` | decided | `go 1.27.5`, so the repository has one patch version. Check: `go test ./internal/updateclient/` passes. |
| R4 | `go.work` | out of scope | None exists. |
| R5 | CI Go selection (`ci.yml:93,263,379`, `docs.yml:59`) | decided | No Go-selection edit: all four read `go.mod`. The only `.github` edit is the R24 pin move. Check: `git diff --stat -- .github` names `ci.yml` only and `git diff -U0 -- .github` holds only the two lines of R24; CI's "Set up Go" step on each job shows go 1.27.5. |
| R6 | Floor job | out of scope | None exists. |
| R7 | Windows (`windows-latest`), macOS (`macos-15`), Linux (`ubuntu-latest`) CI legs | decided | All three take go1.27.5 through R5; their own gates are the matrix legs and the docs/supervisors jobs. Check: CI on the owner's push. |
| R8 | `README.md:300` | decided | "Go 1.27.5 (module pins `go 1.27.5`)". Check: `git grep -n '1\.27\.4' -- README.md` is empty. |
| R9 | `docs/guides/standards/go/*.md` (nine files) | decided | `go_version` and the prose in `README.md` become 1.27.5; each file's `version` becomes `1.27.5-v<N+1>` and `last_updated` the build date. Check: `git grep -n '1\.27\.4' -- docs/guides` is empty; `make check-records` and `make markdownlint-docs` pass. |
| R10 | `CHANGELOG.md:308`, `meta.json:10` | decided | History; unchanged. Check: the diff of both files is empty. |
| R11 | `scripts/wiregen_test.py` (5 lines) | decided | The mock version strings become 1.27.5 together; the test's meaning (major.minor compared) does not change. Check: `make test-scripts` passes. |
| R12 | `golang.org/x/net` | decided | v0.64.0 (GO-2026-7051, -7052). Check: `govulncheck -show verbose ./...` has no x/net finding. |
| R13 | The other upgrades `go get` pulls with x/net (`x/crypto`, `x/sys`, `x/term`, `x/text`, indirect except `x/sys`) | decided | Accepted as the tidy result (the trial list above); no further `go get -u`. Check: the diff of `go.mod` names exactly those four lines, x/net and the go-selfupdate-lib line of R24; any other module is a deviation; `go mod tidy` then changes nothing. |
| R14 | `scripts/vulncheck-allow.txt:6` (GO-2026-5932) | decided | Removed in the same change, once `govulncheck` no longer reports it (the file's own rule: "remove it once it is no longer reported"); it stays only if the finding is still reported after the bump (then the PLAN stops: a deviation). Check: `make vulncheck` exits 0 with the line gone; `scripts/vulncheck_test.sh` passes (it uses its own fixture allowlist, line 33). |
| R15 | Importer of `x/crypto/openpgp` | decided | None in this module's graph; no code change (observed above). Check: `go list -deps -test ./... \| grep -c openpgp` prints 0. |
| R16 | Changelog | decided | One `### Fixed` entry under `[Unreleased]`: the binaries build with Go 1.27.5 and x/net v0.64.0, naming the advisories, linking this record, and noting the release workflows' move to go-selfupdate-lib v1.26.4 (R24). Moving it into a dated section is the owner's, at tagging. Check: the entry's link passes `make check-records`. |
| R17 | Gate | decided | `make preflight` runs `go test -race ./...` (`Makefile:495`) with no `race` word in its command, so `run-on-host` would not detect it (`run-on-host:921-940`), and `--need linux` includes WSL (`pick-host:540-541`). It is dispatched `run-on-host --need linux --race -- make preflight` for the Linux machine and `run-heavy -- make preflight` on this macOS machine; `make ci-windows` on the Windows laptop via `run-on-host --need windows`; `-race` never on WSL; one heavy run per host at a time. These gates also serve as 0251 P10's gates (R27). Check: exit 0 on each, log paths in the PLAN's execution record; each dispatch line shows `--race` or `run-heavy`. |
| R18 | `make vulncheck` / `govulncheck ./...` | decided | Exit 0, "No vulnerabilities found", and none of GO-2026-7037, -7038, -7039, -7049, -7051, -7052, -5932 in `-mode=binary` output of scratch builds of both binaries. |
| R19 | Live service | decided | `mcremote` runs as a live service on the Linux machine: no built binary is started, installed or run beside it. Scratch builds go to a scratch directory and are inspected with `go version -m` and `govulncheck -mode=binary` only. The one exception is the repository's own gate: `make preflight` runs `./bin/mcremote version` and `./bin/mcrelay version` from the build tree (observed above); they print and exit, and the gate is not edited or skipped. The Linux machine's run of `make preflight` happens in a scratch checkout, never in a tree whose `bin/` the service uses. Check: the PLAN's execution record lists every binary invocation, and each is one of those two `version` calls; the installed binary path and the service unit are not touched. |
| R20 | Working tree at the build | decided | The tree holds only the staged pair and `docs/README.md` at HEAD `b1815e31` (the owner's 0251 P10 work is committed there); the build phase checks `git -c core.fsmonitor=false status --porcelain` first, stages by path, and stops if a path it did not change is modified. |
| R21 | Rollback | decided | Revert the one commit; nothing is tagged or pushed by the build. |
| R24 | The release build and publish workflow pins (`ci.yml:797`, `:818`) and the go-selfupdate-lib requirement | decided | Owner ruling 2026-12-11: "Sequence it (Recommended)": the owner tags go-selfupdate-lib `v1.26.4` first. Before this application's tag, the build moves both `uses:` pins to the `v1.26.4` commit (the comment becomes `# go-selfupdate-lib v1.26.4`), `go.mod:14` to `github.com/maccavelli/go-selfupdate-lib v1.26.4` with `go mod tidy`, and any current-state doc naming v1.26.3 (the grep found only `CHANGELOG.md:168`, history, which stays). Check: `git ls-remote --tags` of the library shows `v1.26.4` before Phase 1 step 3; `git grep -n 'v1\.26\.3'` outside `docs/decisions/`, `docs/reports/` and `CHANGELOG.md` is empty; both workflow lines carry one and the same commit; `go list -m github.com/maccavelli/go-selfupdate-lib` prints v1.26.4; `go mod tidy -diff` exits 0. |
| R25 | The release build and publish jobs at the tag | decided | The build job takes go1.27.5 from R1 (observed above); the publish job's archive check runs on go-selfupdate-lib v1.26.4's own toolchain line (that library's record sets it). Check, on the owner's tag: the build job's "Set up Go" log shows go 1.27.5; `go version -m` of each downloaded release asset (`mcremote`, `mcrelay`, no execution) shows `go1.27.5` and `golang.org/x/net v0.64.0`, before the owner's update path replaces the installed binary; the publish job's archive-check "Set up Go" log shows go1.27.5 or newer. |
| R26 | Release number | decided | Owner ruling 2026-12-11: "Number by content (Recommended)": `v0.29.0`, because it ships the 0251 P10 work. The owner tags; the `Fixed` entry (R16) moves under `## [0.29.0] - <date>`. Check: `CHANGELOG.md` after the owner's move has that heading; the tag the owner pushes is `v0.29.0`. |
| R27 | Order of release steps | decided | Owner ruling 2026-12-11: "Accept all eight (Recommended)", item 1: "magic releases only after the 0251 P10 delta review and this build's gates (O2 option 1)". The review has not run; the tag waits for it. Check: Phase 3 step 1 records the review's record or report by full filename before any tag. |
| R22 | Dev hosts' go1.27.5 and `GOTOOLCHAIN` | out of scope | Already done by the owner; not a repository file. |
| R23 | Flutter, Dart, Node, and the Android build | out of scope | Not affected by a Go release. |
| O1 | What fixes GO-2026-5932 (`x/crypto`) | decided | Owner ruling 2026-12-11: "Accept all eight (Recommended)", item 8: "magic-cli-remote takes `golang.org/x/crypto v0.60.0` as the `x/net` v0.64.0 bump resolves it (O1 option 1)". Check: `go list -m golang.org/x/crypto` prints v0.60.0; `govulncheck -show verbose ./...` has no GO-2026-5932. |
| O2 | Release ordering against 0251 P10 | decided | Option 1, by R27. |

### O1. How `x/crypto` leaves GO-2026-5932 (answered: option 1)

The finding is at module level only: no package of `openpgp` is built (R15). Three ways to clear it:

1. **Take what the x/net fix resolves (`x/crypto v0.60.0`).** *Recommended.* Cost: none beyond R13; one `go get` and a
   `go mod tidy`. The trial shows GO-2026-5932 gone in source and binary mode, and the allowlist line is removed (R14).
2. **Also run `go get golang.org/x/crypto@latest` (and the other `x/` modules) after the x/net bump.** Cost: a larger,
   unrequested diff of indirect modules, outside what any advisory asks for; the next pin record would do it anyway.
3. **Pin the advisory's pseudo-version `v0.58.1-0.20261009181718-2f1f834330b2` explicitly.** Cost: a non-semver
   pin against the full-semver ruling, lower than what x/net v0.64.0 requires, so `go mod tidy` would raise it to v0.60.0
   regardless; it buys nothing here.

### O2. Does the release wait for 0251 P10? (answered: option 1)

HEAD is v0.28.0 plus the one P10 commit `b1815e31`. Whatever the release is, its binaries carry the pin change; the
question is whether they also carry P10, whose delta review and three full gates had not run when it was committed.
The build's three full gates (R17) run on a tree that contains P10, so they also serve as P10's gates.

1. **Release from master HEAD, after P10's delta review is done and the build's gates pass.** *Recommended.* Cost: the
   CVE fix waits for the P10 review; the release carries the P10 changes (the `Added` and `Changed` entries under
   `[Unreleased]`).
2. **Release from a branch cut at v0.28.0 carrying only the pin change.** Cost: a release branch and a tag not on
   master, a second changelog entry to keep in step, the build and the three gates run twice (branch and master),
   and P10 still needs its own review later. The fix ships as soon as its gates pass.
3. **Release from master HEAD now, without waiting for P10's review.** Cost: ships code whose review has not run; a
   defect in P10 reaches the installed `mcremote` in a security release.

## Consequences

* Good, because CI, the hosts and the release build with one fixed standard library, and the called advisory
  (GO-2026-7051) leaves `daemon.Run` and `certs.EnsureACME`.
* Good, because the allowlist entry that has stood since 2026-09-29 is retired.
* Bad, because four indirect modules move with x/net (R13), and the trial was on `go build`, not the full gate; the build
  phase runs the gate.
* Neutral, because the application ships binaries: the change needs a release, numbered `v0.29.0` by content (R26), that
  the owner tags after the go-selfupdate-lib v1.26.4 tag and the P10 review; this record does not tag.
* Bad, because the release waits on two owner steps (the library tag and the P10 review).

## Confirmation

The PLAN's phases check each row. CI on the owner's push is the final check; the tag's build and publish jobs are the
last (R25). If CI picks a different Go, the PLAN says
what to read and do.

## Pros and Cons of the Options

### A. go1.27.5 and the x/ modules together

* Good, because it clears every advisory in one reviewed change.
* Bad, because the diff touches `go.sum` and four indirect lines.

### B. go1.27.5 only

* Bad, because GO-2026-7051 stays called from the daemon and the binary scan stays dirty.

### C. Add a `toolchain` line

* Bad, because `go-version-file` would read it ahead of the `go` line, creating a second pin to keep in step.

### D. Rely on the hosts

* Bad, because CI and any release built there use go1.27.4.

## More Information

* The missing-case review of 2026-12-11 (blockers B1 to B3) is applied as R17, R24 to R27 and the line count.
* Evidence (this record's author, 2026-12-11): `go mod why -m`, `go mod graph`, `go list -deps`, `govulncheck` in source
  and binary mode at HEAD and on the scratch trial, the `setup-go` source quoted above.
* Earlier pin records: [0169-MADR-standardize-toolchains-on-current-supported-advisory-free-releases.md](0169-MADR-standardize-toolchains-on-current-supported-advisory-free-releases.md),
  [0217-MADR-update-every-pin-to-its-current-release.md](0217-MADR-update-every-pin-to-its-current-release.md),
  [0174-MADR-keep-dependencies-free-of-known-advisories.md](0174-MADR-keep-dependencies-free-of-known-advisories.md).
* Plan: [0258-PLAN-move-to-go-1-27-5-and-the-x-modules-it-needs.md](0258-PLAN-move-to-go-1-27-5-and-the-x-modules-it-needs.md).

---
status: accepted
date: 2026-12-25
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
| R14 | `scripts/vulncheck-allow.txt:6` (GO-2026-5932) | decided | Removed in the same change, once `govulncheck` no longer reports it (the file's own rule: "remove it once it is no longer reported"); it stays only if the finding is still reported after the bump (then the PLAN stops: a deviation). Check: `make vulncheck` exits 0 with the line gone; `scripts/vulncheck_test.sh` passes (it uses its own fixture allowlist, line 33). Amended 2026-12-11 (Amendment A, R28): the test is `scripts/vulncheck_test.py`, with its own fixture allowlists. |
| R15 | Importer of `x/crypto/openpgp` | decided | None in this module's graph; no code change (observed above). Check: `go list -deps -test ./... \| grep -c openpgp` prints 0. |
| R16 | Changelog | decided | One `### Fixed` entry under `[Unreleased]`: the binaries build with Go 1.27.5 and x/net v0.64.0, naming the advisories, linking this record, and noting the release workflows' move to go-selfupdate-lib v1.26.4 (R24). Moving it into a dated section is the owner's, at tagging. Check: the entry's link passes `make check-records`. |
| R17 | Gate | decided | `make preflight` runs `go test -race ./...` (`Makefile:495`) with no `race` word in its command, so `run-on-host` would not detect it (`run-on-host:921-940`), and `--need linux` includes WSL (`pick-host:540-541`). It is dispatched `run-on-host --need linux --race -- make preflight` for the Linux machine and `run-heavy -- make preflight` on this macOS machine; `make ci-windows` on the Windows laptop via `run-on-host --need windows`; `-race` never on WSL; one heavy run per host at a time. These gates also serve as 0251 P10's gates (R27). Check: exit 0 on each, log paths in the PLAN's execution record; each dispatch line shows `--race` or `run-heavy`. |
| R18 | `make vulncheck` / `govulncheck ./...` | decided | Exit 0, "No vulnerabilities found", and none of GO-2026-7037, -7038, -7039, -7049, -7051, -7052, -5932 in `-mode=binary` output of scratch builds of both binaries. |
| R19 | Live service | decided | `mcremote` runs as a live service on the Linux machine: no built binary is started, installed or run beside it. Scratch builds go to a scratch directory and are inspected with `go version -m` and `govulncheck -mode=binary` only. The one exception is the repository's own gate: `make preflight` runs `./bin/mcremote version` and `./bin/mcrelay version` from the build tree (observed above); they print and exit, and the gate is not edited or skipped. The Linux machine's run of `make preflight` happens in a scratch checkout, never in a tree whose `bin/` the service uses. Check: the PLAN's execution record lists every binary invocation, and each is one of those two `version` calls; the installed binary path and the service unit are not touched. |
| R20 | Working tree at the build | decided | The tree holds only the staged pair and `docs/README.md` at HEAD `b1815e31` (the owner's 0251 P10 work is committed there); the build phase checks `git -c core.fsmonitor=false status --porcelain` first, stages by path, and stops if a path it did not change is modified. |
| R21 | Rollback | decided | Revert the one commit; nothing is tagged or pushed by the build. |
| R24 | The release build and publish workflow pins (`ci.yml:797`, `:818`) and the go-selfupdate-lib requirement | decided | Owner ruling 2026-12-11: "Sequence it (Recommended)": the owner tags go-selfupdate-lib `v1.26.4` first. Before this application's tag, the build moves both `uses:` pins to the `v1.26.4` commit (the comment becomes `# go-selfupdate-lib v1.26.4`), `go.mod:14` to `github.com/maccavelli/go-selfupdate-lib v1.26.4` with `go mod tidy`, and any current-state doc naming v1.26.3 (the grep found only `CHANGELOG.md:168`, history, which stays). Check: `git ls-remote --tags` of the library shows `v1.26.4` before Phase 1 step 3; `git grep -n 'v1\.26\.3'` outside `docs/decisions/`, `docs/reports/` and `CHANGELOG.md` is empty; both workflow lines carry one and the same commit; `go list -m github.com/maccavelli/go-selfupdate-lib` prints v1.26.4; `go mod tidy -diff` exits 0. |
| R25 | The release build and publish jobs at the tag | decided | The build job takes go1.27.5 from R1 (observed above); the publish job's archive check runs on go-selfupdate-lib v1.26.4's own toolchain line (that library's record sets it). Check, on the owner's tag: the build job's "Set up Go" log shows go 1.27.5; `go version -m` of each downloaded release asset (`mcremote`, `mcrelay`, no execution) shows `go1.27.5` and `golang.org/x/net v0.64.0`, before the owner's update path replaces the installed binary; the publish job's archive-check "Set up Go" log shows go1.27.5 or newer. |
| R26 | Release number | decided | Owner ruling 2026-12-11: "Number by content (Recommended)": `v0.29.0`, because it ships the 0251 P10 work. The owner tags; the `Fixed` entry (R16) moves under `## [v0.29.0] - <date>` (the file's heading form, as `## [v0.27.0] - 2026-11-30`; corrected 2026-12-11, the first text wrote `[0.29.0]`). Check: `CHANGELOG.md` after the owner's move has that heading; the tag the owner pushes is `v0.29.0`. What else moves is in the PLAN's Phase 3 step 2: v0.28.0 was tagged (2026-12-08) without its own section, so `[Unreleased]` also holds its entries. *Annotated 2026-12-12 (Amendment B, R29): the release is held under 0251's AD141, and its number is set when that release is cut; `v0.29.0` is no longer promised. The text above stands as the 2026-12-11 ruling.* |
| R27 | Order of release steps | decided | Owner ruling 2026-12-11: "Accept all eight (Recommended)", item 1: "magic releases only after the 0251 P10 delta review and this build's gates (O2 option 1)". The review has not run; the tag waits for it. Check: Phase 3 step 1 records the review's record or report by full filename before any tag. |
| R22 | Dev hosts' go1.27.5 and `GOTOOLCHAIN` | out of scope | Already done by the owner; not a repository file. |
| R23 | Flutter, Dart, Node, and the Android build | out of scope | Not affected by a Go release. |
| O1 | What fixes GO-2026-5932 (`x/crypto`) | decided | Owner ruling 2026-12-11: "Accept all eight (Recommended)", item 8: "magic-cli-remote takes `golang.org/x/crypto v0.60.0` as the `x/net` v0.64.0 bump resolves it (O1 option 1)". Check: `go list -m golang.org/x/crypto` prints v0.60.0; `govulncheck -show verbose ./...` has no GO-2026-5932. |
| O2 | Release ordering against 0251 P10 | decided | Option 1, by R27. |
| R28 | The vulncheck gate on a fully clean module (Amendment A) | decided | Owner ruling 2026-12-11: "Port the gate to Python". `scripts/vulncheck.sh` and `scripts/vulncheck_test.sh` are replaced by `scripts/vulncheck.py` and `scripts/vulncheck_test.py`, wired into `make vulncheck` and `scripts/go-precheck.sh`; the gate accepts govulncheck's clean verbose report and keeps every other behaviour of the shell gate. Rows G1 to G22 of Amendment A (G20 to G22 from the follow-up pass). Check: `make test-scripts` runs `scripts/vulncheck_test.py` and passes; `make vulncheck` exits 0 on this tree. |
| R29 | Release hold (Amendment B) | decided | Owner ruling 2026-12-12, among three options (a v0.28.1 hotfix off v0.28.0; superseding AD141 and tagging v0.29.0; holding everything): "Hold everything". No release is cut until the release that [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](0251-MADR-an-optional-schema-standard-for-the-phone-wire.md) AD141 and row REL1 allow: the one carrying 0251's last schema-changing phase and 0257 P2 and P3. The installed binaries stay at v0.28.0, built with go1.27.4, until then; the owner accepts the exposure to GO-2026-7037, -7038, -7039, -7049, -7051 and -7052 for that period. This pins down R26 and R27 (annotated) and the PLAN's Phase 3 (blocked). Check: no `v0.29.0` heading or link in `CHANGELOG.md`, and the two post-tag entries sit under `## [Unreleased]`; no tag is pushed before that release. |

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

### Amendment A (2026-12-11): the vulncheck gate refused a clean module; ported to Python

**What was found.** With Phase 1 steps 1 to 6 applied, `govulncheck -show verbose ./...` exits 0 and ends with
"No vulnerabilities found." after its list of scanned modules, with no `=== Symbol Results ===`, `=== Package Results
===` or `=== Module Results ===` heading: govulncheck v1.9.0 prints those sections only when it has a finding to put in
one. `make vulncheck` then exited 2: `scripts/vulncheck.sh:51-56` refuses any output that lacks one of the three
headings ("refusing to pass blind"), and `scripts/vulncheck_test.sh:65-71` pins a bare "No vulnerabilities found." as
that refusal. Until this change a required-module finding (GO-2026-5932, allowlisted) was always reported, so the
module was never clean and the gate never met the clean report. R14 and R18 cannot be met with the shell gate as it was.

**Who calls the gate** (HEAD `c2f0e7a5`): `make vulncheck` (`Makefile:725-726`, `./scripts/vulncheck.sh`), which CI's
`go` job runs in its "Vulnerability check (govulncheck, every level)" step (`.github/workflows/ci.yml:126-137`), and
`scripts/go-precheck.sh:89-102` (`make pre-add-check`, the staging rule), which maps exit 2 to its own exit 2. `make
preflight` (`Makefile:468-517`) does not call it. `scripts/vulncheck_test.sh` is run by no make target and no CI step.
`make test-scripts` (`Makefile:705-706`, run by `make preflight` and by CI's `go` job) discovers every
`scripts/*_test.py`; the repository's convention for script tests is a `unittest` file beside the script, standard
library only, no network (`AGENTS.md`, "Tests of the Python scripts").

**Decision.** Owner ruling, 2026-12-11: **"Port the gate to Python"**. `scripts/vulncheck.sh` and
`scripts/vulncheck_test.sh` are deleted; `scripts/vulncheck.py` and `scripts/vulncheck_test.py` replace them (standard
library only; `subprocess` with an argument list, never `shell=True`; no `eval` or `exec`). `make vulncheck` and
`scripts/go-precheck.sh` call `python3 scripts/vulncheck.py`; CI's step is unchanged (it runs `make vulncheck`), so
`.github` keeps only the two R24 lines (R5). The test is run by `make test-scripts`, with no registration, which puts
the gate's test under `make preflight` and CI for the first time. The allowlist file and its semantics are unchanged:
one entry per line, tab-separated, the ID in the first field, `#` comments and blank lines ignored, an ID accepted only
at the required-module level; only its header comment's script name changes. The two environment variables keep their
meaning: `GO_VULNCHECK_INPUT` (read saved output instead of running govulncheck; the exit status is then taken as 0) and
`GO_VULNCHECK_ALLOW` (the allowlist path). Exit statuses keep their meaning: 0 clear, 1 a finding (or govulncheck failed),
2 govulncheck missing or its output unrecognised.

**The clean report** is recognised as: govulncheck exited 0; none of the three section headings; a line starting
"Govulncheck scanned the following" (the verbose report's scan banner); and "No vulnerabilities found." as the last
non-blank line. A bare "No vulnerabilities found." without the scan banner is not a `-show verbose` report and stays
refused (G10), so the case `vulncheck_test.sh:65-71` pinned keeps its outcome for that input.

**Python floor.** The ruling names Python 3.12 or later; `AGENTS.md` asks script code to stay within the syntax of the
oldest `python3` a developer's macOS ships (3.9). The script and its test use only syntax and library calls valid on
both, run under 3.12 or later on every gate host, and carry no version refusal (G19).

| Row | Input or condition | Status | Outcome and pinning check (`scripts/vulncheck_test.py`) |
| --- | --- | --- | --- |
| G1 | The clean verbose report, govulncheck exit 0, empty allowlist | decided | Exit 0, "vulncheck: clear.". Test `test_g01_clean_report_passes`; and `make vulncheck` on this tree. |
| G2 | The clean report with an allowlist entry | decided | Exit 0, and "\<ID\> is allowlisted but no longer reported" on stderr (the shell gate's warning, kept as a warning). Test `test_g02_clean_report_warns_stale_entry`. |
| G3 | Three sections, an allowlisted ID at the required level | decided | Exit 0, "allowlisted required-module findings: \<ID\>". Test `test_g03_allowlisted_required_passes`. |
| G4 | Three sections, no finding | decided | Exit 0, "vulncheck: clear."; a stale allowlist entry warns as G2. Test `test_g04_sections_without_findings_pass`. |
| G5 | A required-level finding not on the allowlist | decided | Exit 1, "\<ID\> affects a required module and is not in \<allowlist\>", and the report's last 30 lines on stderr. Tests `test_g05_required_not_allowlisted_fails`, `test_g05b_another_required_id_fails`. |
| G6 | An allowlisted ID at the imported or called level | decided | Exit 1, "\<ID\> is \<level\> by this module. It is allowlisted only as a required module …". Tests `test_g06_allowlisted_imported_fails`, `test_g06b_allowlisted_called_fails`. |
| G7 | An ID not on the allowlist at the called or imported level | decided | Exit 1, "\<ID\> is called by this module.". Test `test_g07_called_not_allowlisted_fails`. |
| G8 | The pre-change tree's real report (`c2f0e7a5`: GO-2026-7051 called; GO-2026-7052 and GO-2026-5932 required) with that tree's allowlist | decided | Exit 1 naming GO-2026-7051 (called) and GO-2026-7052 (required, not allowlisted); GO-2026-5932 accepted. Test `test_g08_pre_change_report_fails`; and the saved baseline log run through the gate. |
| G9 | Output with one or two of the three headings | decided | Exit 2, "refusing to pass blind". Tests `test_g09_partial_sections_refused` (one heading kept) and `test_g09b_two_of_three_sections_refused` (each one dropped in turn; added in the follow-up pass, review minor M2). |
| G10 | A bare "No vulnerabilities found." (no scan banner) | decided | Exit 2, "refusing to pass blind". Test `test_g10_bare_clean_line_refused`. |
| G11 | Empty output | decided | Exit 2. Test `test_g11_empty_output_refused`. |
| G12 | The clean report's shape with govulncheck exit 3 | decided | Exit 2: a "called vulnerabilities found" status with no section to name one contradicts itself. Test `test_g12_clean_shape_with_exit_3_refused`. |
| G13 | govulncheck not on `PATH` | decided | Exit 2, with the install line (`go install golang.org/x/vuln/cmd/govulncheck@v1.9.0`). Test `test_g13_govulncheck_missing`. |
| G14 | govulncheck exits other than 0 or 3 and its output names an unreachable database (`no such host`, `connection refused`, `timeout`, `dial tcp`, `proxy`, any case) | decided | Exit 0, "could not reach the vulnerability database; skipped." on stderr: the shell gate's offline rule, kept (`AGENTS.md`: "an unreachable vuln DB only warns"). Test `test_g14_unreachable_database_skips`. Narrowed by G20: the words must be on a database fetch error line. |
| G15 | govulncheck exits other than 0 or 3 for any other reason | decided | Exit 1, "govulncheck exited \<n\>", and its last 30 lines. Test `test_g15_govulncheck_failure_fails`. |
| G16 | How govulncheck is run | decided | `[<govulncheck path>, "-show", "verbose", "./..."]` with the repository root as working directory, stderr merged into the output, no shell. Test `test_g16_runs_govulncheck_verbose_at_root`. |
| G17 | The allowlist file absent, or holding comments, blank lines, CRLF line ends and extra fields | decided | Absent is an empty list; only the first tab-separated field of a non-comment line is an ID. Tests `test_g17_allowlist_parsing`, `test_g17b_absent_allowlist_is_empty`. |
| G18 | The script as `make vulncheck` runs it (a process, `GO_VULNCHECK_INPUT` and `GO_VULNCHECK_ALLOW` set) | decided | The same outcomes as the in-process cases. Tests `test_g18_script_process_clean`, `test_g18b_script_process_finding`. |
| G19 | Python version | decided | Valid on 3.9 syntax (`AGENTS.md`), run on 3.12 or later on the gate hosts; no version refusal. Check: `make test-scripts` passes on this macOS machine and the Linux machine in `make preflight`. |
| G20 | The unreachable-database skip (G14), made exact (follow-up pass, 2026-12-11) | decided | Owner ruling, 2026-12-11, on the two pre-existing false-negative paths the review found in the ported gate: "Fix both in 0258 now (Recommended)". The shell gate matched `proxy\|timeout\|…` against the whole output, so a real report (its advisory text says "ReverseProxy") or a module-fetch failure naming `proxy.golang.org … 404` exited 0 "skipped" (reproduced: `evaluate(PRE_CHANGE, rc=1)`). Now the skip needs a line of govulncheck's database fetch error, which `golang.org/x/vuln@v1.9.0` `internal/vulncheck/fetch.go:29` always writes as `fetching vulnerabilities: <cause>`, with a network word in that line; and any output holding a `Vulnerability #N:` line is never a skip. Everything else that exits other than 0 or 3 is G15. Test `test_g20_only_database_fetch_errors_skip` (four cases), and G14's test now feeds the real wording. |
| G21 | Exit 3 with all three sections and no finding the parser recognises (follow-up pass, 2026-12-11) | decided | Same owner ruling as G20. The gate returned exit 0 "clear" for it. Now exit 2, "refusing to pass blind", as G12 does for the clean shape: govulncheck says called vulnerabilities exist and the output names no called or imported finding and no allowlisted required one, so output and exit disagree. Tests `test_g21_exit_3_without_recognised_finding_refused` (no finding line; an unparsed shape), `test_g21b_exit_3_with_called_finding_fails` (the normal case still exits 1). |
| G22 | A relative `GO_VULNCHECK_INPUT` (follow-up pass, review minor M1) | decided | Resolved against the repository root, as `GO_VULNCHECK_ALLOW` is, not the caller's working directory. Test `test_g22_relative_input_resolves_against_repo_root`. |

### Amendment B (2026-12-12): the owner holds every release

**What was found.** The 0251 P10 delta review (`docs/reports/0251-REPORT-p10-delta-review.md`, verdict APPROVE, 0
Blocker, 0 Important, 3 Minor, reviewing `b1815e31` at HEAD `e28b3283`) noticed that tagging `v0.29.0` from master
would break 0251's AD141 (0251-MADR `:2607-2612`, row REL1 at `:2655`): no release is cut from P10's commit until the
release that carries 0251's last schema-changing phase and 0257 P2 and P3. R26 had numbered `v0.29.0` "because it ships
the 0251 P10 work".

**The ruling.** The owner chose among a v0.28.1 hotfix off v0.28.0, superseding AD141 and tagging v0.29.0, and holding
everything: "Hold everything" (R29).

**What changes.**

* R26 is annotated, not rewritten: the release is held under 0251's AD141, and its number is set when that release is
  cut.
* Phase 3 of the PLAN now waits on 0251's AD141: the release that carries 0251's last schema-changing phase and 0257 P2
  and P3. Its steps 1 to 4 are unchanged in substance and run at that release, under whatever number it takes.
* R27 stands for its content (the release waits for the P10 delta review and this build's gates); the review is
  recorded, so that condition is met, and AD141 is now the gate.
* The CVE exposure of R29 is the owner's, accepted for the period.

### Amendment C (2026-12-24): a v0.28.1 hotfix off v0.28.0, the hold kept

**Status.** This record went back to `proposed` on this date because row R31 was open. The owner ruled R31 the same day
(row R31 below), so it is `accepted` again. Rows R1 to R29 stand, and Phases 0 to 2 are done.

**The ruling.** The owner, 2026-12-24, choosing among keeping the hold and cutting a v0.28.1 hotfix, keeping the hold as
it is, and amending 0251's REL1 to release after 0251's P24 and P25 without 0257's P2 and P3: **"Keep hold + v0.28.1
hotfix (Recommended)"**. The option, as the coordinator's survey of 2026-12-24 put it: keep the hold and cut v0.28.1
off `19b91e6f` "with only 0258's pins, as AD141 allows"; cost "a branch, one cherry-pick, three gates, owner's tag;
closes six advisories".

**What it reverses.** On 2026-12-12 the owner chose among "a v0.28.1 hotfix off v0.28.0; superseding AD141 and tagging
v0.29.0; holding everything", and ruled **"Hold everything"** (R29, Amendment B), so the hotfix was declined. This
amendment reverses that one part. The rest of R29 stands: no release is cut from master, and the release that carries
0251's P10 work waits for the one
[0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
AD141 and row REL1 allow. AD141 itself provides the route: "A hotfix before then ships from a branch off `19b91e6f`, the
P9r commit." `19b91e6f2a4759b730161ff76aced80eaad1959c` is the commit the annotated tag `v0.28.0` points to
(`git rev-parse v0.28.0^{commit}`, 2026-12-24).

**What was observed (2026-12-24, HEAD `ec5d6b6a`).**

* The pin change is one commit, `e5bbbaee` "chore(deps): move to Go 1.27.5 and fix x/net advisories": 25 files, the
  two records of this pair among them. Between `19b91e6f` and `e5bbbaee`'s parent, only `CHANGELOG.md` and
  `scripts/wiregen_test.py` (P10's tests) differ among the 23 other paths (`git diff --stat`), so a cherry-pick onto
  `19b91e6f` meets the two records (absent there) and, at most, `CHANGELOG.md`.
* CI runs on a push to `master` and on a `v*` tag only (`.github/workflows/ci.yml:8-11` at `19b91e6f`), so a push of a
  hotfix branch runs nothing. `workflow_dispatch` runs every job on any ref and a rehearsal build, and the publish job
  skips a rehearsal (`ci.yml`, the build and publish jobs' comments and `if:` lines).
* At `19b91e6f`, `CHANGELOG.md`'s `## [Unreleased]` holds v0.28.0's 21 entries; master rebuilt the
  `## [v0.28.0] - 2026-12-08` section in `333735e0` (PLAN, "Phase 3 step 2").
* **The pins alone fail the gate.** With the Go and x-module pins alone, the module is clean, and govulncheck v1.9.0's
  clean report has no section headings, which the shell gate of `19b91e6f` (`scripts/vulncheck.sh`, unchanged up to
  `e5bbbaee`'s parent) refuses with exit 2 ("refusing to pass blind"; Amendment A). CI's `go` job runs `make vulncheck`
  (`ci.yml:131-137`), so a pins-only branch is red. This is row R31.

#### Rows

| Row | Input or condition | Status | Outcome and pinning check |
| --- | --- | --- | --- |
| R30 | The release hold and a hotfix (Amendment C) | decided | Owner ruling 2026-12-24, quoted above. R29 stands for master and for 0251's P10 work; `v0.28.1` is cut from branch `hotfix/v0.28.1` (created in the main tree with `git switch -c`, never a git worktree: 2026-12-24 correction, standing fleet rule) off `19b91e6f` and carries none of `b1815e31`. Check: `git merge-base --is-ancestor b1815e31 v0.28.1` exits 1; the tag's commit has `19b91e6f` as its parent. |
| R31 | What rides with the pins on the hotfix branch | decided | Owner ruling 2026-12-24: **"All of e5bbbaee but its records (Recommended)"** (option 1 below). The branch carries every change of `e5bbbaee` except this pair's two records: the Go and x-module pins (R1, R3, R12, R13), go-selfupdate-lib v1.26.4 and its two workflow lines (R24), the Python vulncheck gate (R28), the allowlist line (R14), `README.md` and the nine guides (R8, R9) and `scripts/wiregen_test.py` (R11): 23 paths, about 900 lines, already gated and green in CI on master; it also ships go-selfupdate-lib v1.26.4's library code. Check: PLAN Phase 4 step 3's path-and-line comparison against `git show --stat e5bbbaee`, seen failing on a planted copy; `make vulncheck` on the branch exits 0. *(Amended 2026-12-25, Amendment D: two more owner rulings add `scripts/wiregen.py`'s formatter encoding with its test in `scripts/wiregen_test.py`, and the untracking of `.gobble/settings.yaml` with master's `.gitignore` line; 26 paths in all. The comparison expects exactly those additions.)* *(Amended again 2026-12-25, Amendment E, R41: `go.mod` and `go.sum` also carry master's `eff48732` pin lines for go-llmprovider-sdk v1.36.0 and go-tui-lib/v2 v2.13.0 (2 and 4 lines), and `CHANGELOG.md` the pins entry (R32). The path count stays 26, as all three paths were already in it. The comparison expects `e5bbbaee`'s lines and `eff48732`'s lines in those two files, each in order, and nothing else.)* |
| R32 | The changelog | decided | Branch: `## [Unreleased]` empty, `## [v0.28.1] - <tag date>` with master's Go 1.27.5 `### Fixed` entry (R16's text), then `## [v0.28.0] - 2026-12-08` exactly as master has it, then the older sections, with compare links for `v0.28.1` and `v0.28.0`. Master, after the tag: the same `### Fixed` entry moves from `## [Unreleased]` into `## [v0.28.1] - <tag date>` above `## [v0.28.0]`, with its compare link; P10's entry stays under `[Unreleased]`. Check: a stdlib Python comparison shows the `[v0.28.0]` section identical in both files and the `Fixed` entry once in each; a planted copy with the entry left under `[Unreleased]` fails it. *(Amended 2026-12-25, Amendment E, R41: `## [v0.28.1]` also holds `### Changed` above `### Fixed`, with master's go-llmprovider-sdk v1.36.0 and go-tui-lib v2.13.0 entry word for word. Master's step-12 move takes that entry too, from `[Unreleased]`'s `### Changed` into `[v0.28.1]`'s. The check also wants the pins entry once in each file and in that place, and a planted copy without it fails.)* |
| R33 | CI before the tag | decided | A `workflow_dispatch` run of `ci.yml` on `hotfix/v0.28.1` (every job, rehearsal build, no publish). The owner tags only after every job of that run passes, `Go (darwin/arm64)` and the other macOS jobs included; a macOS job that did not run or did not pass blocks the tag. The tag's own CI run then builds and publishes. Check: the run id and each job's conclusion in the PLAN. |
| R34 | The wire | decided | The hotfix changes no schema or generated wire code, so v0.28.1's daemon and a v0.28.0 phone share `SchemaSHA256` and match, and no saved transcript is set aside. Check: `git diff 19b91e6f hotfix/v0.28.1 -- schema/ internal/event/semantics_gen.go internal/wire/ apps/mobile/lib/` is empty. |
| R35 | The six advisories | decided | Before: `govulncheck -mode=binary` of v0.28.0's release assets `mcremote` and `mcrelay` (downloaded, never run) reports GO-2026-7037, -7038, -7039, -7049, -7051 and -7052; `govulncheck -show verbose ./...` at `19b91e6f` reports GO-2026-7051 called and GO-2026-7052 and -5932 required. After: the branch's scratch builds and v0.28.1's release assets show `go1.27.5` and `golang.org/x/net v0.64.0` in `go version -m`, and `govulncheck -mode=binary` of each says "No vulnerabilities found"; `make vulncheck` on the branch says "vulncheck: clear.". *(Amended 2026-12-25, Amendment D: binary mode of both v0.28.0 assets names a seventh, GO-2026-5932 in `golang.org/x/crypto` v0.58.0, which source mode at `19b91e6f` lists only as required; the branch's x/crypto v0.60.0 closes it, and the after scans are clean of all seven.)* |
| R36 | The installed binaries and the live service | decided | R19 holds on the branch: no built binary is run beside the service; the gates' only binary calls are `make preflight`'s two `version` calls in a scratch checkout. After the owner's update to v0.28.1, `govulncheck -mode=binary` of the installed binary is clean (read-only). |
| R37 | Merging back | decided | The branch is not merged into master, which has carried `e5bbbaee` since 2026-12-12; only R32's changelog move lands on master. The tag keeps the commit; the branch stays until the owner removes it. |

**The owner's options for R31** (recommended first; the owner chose option 1 on 2026-12-24, options 2 and 3 are not taken):

1. **The pin commit's whole change, without this pair's records.** Everything `e5bbbaee` changes except the two 0258
   records: the Go and x-module pins (R1, R3, R12, R13), go-selfupdate-lib v1.26.4 and its two workflow lines (R24),
   the Python vulncheck gate (R28, G1 to G22), the allowlist line (R14), `README.md` and the nine guides (R8, R9) and
   `scripts/wiregen_test.py`'s mock versions (R11). Cost: about 900 changed lines rather than a few, most of them the
   gate port and its test, already reviewed, gated on three hosts and green in CI on master (run 48994713505); the
   hotfix also ships go-selfupdate-lib v1.26.4's library code, which master has carried since `e5bbbae`.
2. **The pins and the gate only.** R1, R3, R12, R13 and R28 (with R14), without go-selfupdate-lib v1.26.4 or the docs.
   Cost: the publish job's archive check stays on go-selfupdate-lib v1.26.3's go1.27.4 toolchain (R25 unmet for this
   release, CI-side only); the branch's guides and `README.md:300` still say 1.27.4; the change set is one no host has
   gated before.
3. **The pins only, with the shell gate taught the clean report on the branch.** Cost: a new gate change that exists
   only on the branch, with its own test and plant, unlike master's gate; the shell gate's two false-negative paths
   (G20, G21) stay on the branch.

### Amendment D (2026-12-25): two ruled additions to the hotfix branch, and a seventh advisory

**Status.** The record stays `accepted`. Both additions below are owner rulings made while PLAN Phase 4 ran, and
both are recorded as rows. R31 and R35 are annotated in place, and rows R38 to R40 are added.

**What was observed while Phase 4 ran.**

* **Windows wire generator (R38).** On the Windows laptop, `make ci-windows` on the branch failed A5b with
  `wiregen: gofmt failed (exit 2): <standard input>:131:48: illegal UTF-8 encoding` (and four more positions), and A5c
  with dart format's `FormatException: Unexpected extension byte (at offset 55621)`. On the same laptop, master's
  `make wiregen-check-go` fails the same way (`<standard input>:140:48: illegal UTF-8 encoding`), so the failure
  predates the hotfix. Cause: `scripts/wiregen.py`'s `run_formatter` pipes text to the formatter with
  `run(argv, input=text, capture_output=True, text=True, check=False)` and names no encoding. On Windows, Popen then
  encodes with the ANSI code page, and the formatters read their input as UTF-8. That call is `wiregen.py:1261` at
  `19b91e6f` and `:1487` on master. It is the only `run` call that sends text to a formatter (gofmt, dart format) or
  reads text back. The other text-mode calls (`go mod download -json`, `go env GOROOT`, `flutter --version` and
  `go version`) send no text in.
* **The pre-commit hook (R39).** The branch's commit was refused with `pre-commit: .gobble/settings.yaml is in the
  Git index. Remove it with git rm --cached to keep the local file.` The refusal comes from the global pre-commit hook.
  `19b91e6f` still tracks `.gobble/settings.yaml`. Master stopped tracking it in `9e26d284` (2026-12-13), which also
  added the line `.gobble/` to `.gitignore`. No commit could be made on the branch until this was resolved.
* **A seventh advisory (R40).** `govulncheck -mode=binary` of v0.28.0's `mcremote-darwin-arm64` and
  `mcrelay-darwin-arm64` assets reports seven advisories, not six. The seventh is GO-2026-5932, found in
  `golang.org/x/crypto@v0.58.0` and fixed in a later pseudo-version ("Your code is affected by 7 vulnerabilities from
  1 module and the Go standard library."). Source mode at `19b91e6f` lists it only among the required modules. The
  evidence is `<scratch>/before/vuln-mcremote.txt` and `<scratch>/before/vuln-mcrelay.txt` (binary mode) and
  `<scratch>/before/vuln-source.txt` (source mode), all kept in the session's scratch directory.

#### Rows (Amendment D)

| Row | Input or condition | Status | Outcome and pinning check |
| --- | --- | --- | --- |
| R38 | The wire generator's formatters on a host whose locale encoding is not UTF-8 | decided | Owner ruling 2026-12-25: **"Include the wiregen fix in the hotfix"**. On the branch, `run_formatter` passes `encoding="utf-8"`, so gofmt and dart format get and return UTF-8 on every host. The fix lands outside R31's "e5bbbaee only" rule. Check: `Formatters.test_gofmt_text_is_utf8_on_a_non_utf8_host` and `test_dart_format_text_is_utf8_on_a_non_utf8_host` in `scripts/wiregen_test.py` use a stand-in `run` that encodes as Popen does on a cp1252 host. Both fail with `illegal UTF-8 encoding` when the encoding is removed in a scratch copy. `make ci-windows` passes A5b and A5c on the Windows laptop. Master does not have the fix yet (PLAN follow-up). |
| R39 | `.gobble/settings.yaml` tracked at `19b91e6f` | decided | Owner ruling 2026-12-25: **"Untrack it + .gitignore line (Recommended)"**. In the branch's one commit, `git rm --cached .gobble/settings.yaml` removes the file from the index and leaves the local file in place. `.gitignore` gains `9e26d284`'s line `.gobble/`, so its blob equals master's at `9e26d284`. Check: the amended R31 comparison accepts exactly that `.gitignore` line and a whole-file removal. A planted extra `.gitignore` line fails it. |
| R40 | GO-2026-5932, seen only in binary mode | decided | It is counted among the advisories the hotfix closes. `golang.org/x/crypto` v0.60.0 (R13, in `e5bbbaee`) closes it, and the after scans of the branch's scratch builds say "No vulnerabilities found." This is R35's after check, unchanged. |

### Amendment E (2026-12-25): the two sibling pins on the hotfix, folded into its one commit

**Status.** The record stays `accepted`. Both rulings below are the owner's, and they are recorded as row R41. R31 and
R32 are annotated in place. R30 is unchanged.

**The rulings.** On 2026-12-25 the owner asked what v0.28.1 should carry, given that v0.29.0 is far off (0251 P11 to
P25, and 0257 P2 and P3 behind gobble). The owner ruled **"Add the SDK/tui pins to v0.28.1"**. These are the pins master
took in `eff48732` (0217 PLAN P3l): go-llmprovider-sdk v1.36.0 and go-tui-lib/v2 v2.13.0. A second commit on the pushed
branch would break R30's check, which says the tag's commit has `19b91e6f` as its parent. Asked how to resolve that,
the owner ruled **"Fold into one commit (force-push)"**.

**What was observed (2026-12-25).**

* The branch is `hotfix/v0.28.1` at `7cdb6a2c`, pushed (`git ls-remote origin hotfix/v0.28.1`). It is one commit on
  `19b91e6f` and changes 26 paths. Its tree equals that of `76f0c967`, the commit the PLAN's "Phase 4, pass 1" entry
  records (`git diff --stat 76f0c967 7cdb6a2c` is empty). Only the message was rewritten.
* No `.go` file differs between `19b91e6f` (v0.28.0) and `7cdb6a2c` (`git diff --stat 19b91e6f 7cdb6a2c -- '*.go'` is
  empty). The branch therefore imports exactly the library packages that v0.28.0 imports.
* The branch's `go.mod` and `go.sum` equal master's just before the pins (`git diff --stat hotfix/v0.28.1 eff48732~1 --
  go.mod go.sum` is empty). So `go get` of the two pins on the branch should give exactly `eff48732`'s change: 2 lines
  in `go.mod` and 4 in `go.sum`.
* What the two releases change in the packages the branch links was read from the module cache. It is the same as P3l
  found on master (stdlib Python comparison, file by file, of every library package that `go list -deps` reaches):
  * `llmprovider`, `llmprovider/catalog` and `safetext` are identical.
  * `termcap` and `termsvc` change doc comments only.
  * `llmprovider/auth`'s `tokenstore_file.go` changes: `FileTokenStore` moves to the now public `ownerperm`. The
    package is linked into `mcremote`, but no Magic code builds a token store, so the changed code never runs.
  * `glyph` gains four fields (`Recommended`, `Footnote`, `Join`, `Space`). No existing value changes.

#### Rows (Amendment E)

| Row | Input or condition | Status | Outcome and pinning check |
| --- | --- | --- | --- |
| R41 | The two sibling pins on the hotfix branch | decided | Owner rulings 2026-12-25: **"Add the SDK/tui pins to v0.28.1"** and, on R30, **"Fold into one commit (force-push)"**. The branch's one commit on `19b91e6f` also carries go-llmprovider-sdk v1.36.0 and go-tui-lib/v2 v2.13.0 (`go.mod` and `go.sum` exactly as in `eff48732`), and master's pins entry under `## [v0.28.1]`'s `### Changed` (R32). The commit is rebuilt with `git reset --soft 19b91e6f`, the pins, and one `git commit --no-edit`, without `--amend`, so R30 holds as written. The pushed `7cdb6a2c` is replaced by a force-push that the owner runs, leased on `7cdb6a2c`. Dispatch run 51803520018 on `7cdb6a2c` does not count for R33, which needs a new dispatch on the new commit. Check: `git rev-parse <new>^` prints `19b91e6f…` and `git rev-list --count 19b91e6f..<new>` prints 1; `git diff --quiet <new> eff48732 -- go.mod go.sum` exits 0; the amended R31 comparison and the amended R32 check pass, and each is seen failing on a planted copy; Phase 4 step 6's three gates and step 5's local checks pass on the new commit; `git merge-base --is-ancestor b1815e31 <new>` exits 1. |

## Consequences

* Good, because CI, the hosts and the release build with one fixed standard library, and the called advisory
  (GO-2026-7051) leaves `daemon.Run` and `certs.EnsureACME`.
* Good, because the allowlist entry that has stood since 2026-09-29 is retired.
* Bad, because four indirect modules move with x/net (R13), and the trial was on `go build`, not the full gate; the build
  phase runs the gate.
* Neutral, because the application ships binaries: the change needs a release, numbered `v0.29.0` by content (R26), that
  the owner tags after the go-selfupdate-lib v1.26.4 tag and the P10 review; this record does not tag. (Held under
  0251's AD141, Amendment B: the number is set when that release is cut.)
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

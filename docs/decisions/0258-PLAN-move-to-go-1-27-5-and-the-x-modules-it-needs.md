---
status: proposed
date: 2026-12-11
associated-madr: "0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md"
---
<!-- markdownlint-disable MD013 MD024 MD060 -->

# Implement moving this repository to Go 1.27.5 and the x modules it needs

Associated MADR: [0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md](0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md)

The plan is not approved. It waits for the MADR to be `accepted` (no row is open; O1 and O2 were answered on
2026-12-11) and for the owner's word (`proceed`, `execute the plan`, or `do phase N`).

Predecessors, from outside this repository: the owner tags go-selfupdate-lib `v1.26.4` before Phase 1 step 3 (MADR row
R24), and the 0251 P10 delta review runs before Phase 3's tag (row R27). Phases 0 to 2 may start once the library tag
exists; the tag may not be cut before the review.

## Goal

`mcremote` and `mcrelay` build with go1.27.5 and `golang.org/x/net` v0.64.0 (with the `x/` modules it pulls), from the
one `go` line of `go.mod`, with the release workflows on go-selfupdate-lib v1.26.4 and no advisory left from the MADR's
list, ready for the `v0.29.0` release the owner tags (rows R24 to R27).

## Scope

In: the MADR's decided rows R1 to R3, R5, R7 to R21, R24 to R27, O1 and O2. Out: R4, R6, R22, R23; any tag, push or release;
running a built binary; any file not named in a phase.

Constraints: one phase, one commit, the owner commits with `git commit --no-edit` and pushes; the agent stages by path.
Heavy runs go one at a time per host through `~/.agents/skills/available-dev-hosts/scripts/run-on-host` (host from
`pick-host`), or `run-heavy` on this macOS machine; `-race` never on WSL. `make preflight` carries `go test -race` with
no `race` word, so it is dispatched `run-on-host --need linux --race -- make preflight` (Linux machine) and
`run-heavy -- make preflight` (this macOS machine); the Windows laptop runs `run-on-host --need windows -- make
ci-windows`. Git commands use `git -c core.fsmonitor=false`. No built binary is started beside the live service; the only
binary calls are `make preflight`'s `./bin/mcremote version` and `./bin/mcrelay version` (row R19), run in a scratch
checkout on the Linux machine. A third build pass on one phase is a
deviation: stop and prompt.

## Implementation Steps

### Phase 0. Re-ground at HEAD (read-only)

1. `git -c core.fsmonitor=false status --porcelain` shows only the staged pair and `docs/README.md`; HEAD is `b1815e31`
   or the owner's newer commit; record it.
2. Re-check each cited line: `go.mod:3`, `:25`, `:66-67`; no `toolchain` line; `internal/updateclient/testdata/fixture/go.mod:3`;
   `.github/workflows/ci.yml:93,263,379` and `docs.yml:59` still `go-version-file: go.mod`; `README.md:300`;
   the nine `docs/guides/standards/go/*.md` front matter and `README.md:7,19`; `scripts/wiregen_test.py:105,118,925,945,946`;
   `scripts/vulncheck-allow.txt:6`; `CHANGELOG.md:10`, `:168` and `:308`; `.github/workflows/ci.yml:797` and `:818`;
   `go.mod:14`; `Makefile:495,505-506`. `git grep -n '1\.27\.4'` outside `docs/decisions/` and `docs/reports/` lists
   exactly the MADR's table (21 lines in 15 files). A moved line is a deviation, recorded here.
3. `go version` on every host to be used prints go1.27.5. Re-run `govulncheck -show verbose ./...` and save it.
4. Re-read the `setup-go` source at the pinned commit; confirm the `toolchain`-then-`go` order is unchanged.
5. Confirm the MADR is `accepted` with no open row.
6. Confirm go-selfupdate-lib's `v1.26.4` tag exists (`git ls-remote --tags https://github.com/maccavelli/go-selfupdate-lib`
   lists `refs/tags/v1.26.4` and its peeled commit); record that commit. If it does not exist, Phase 1 does not start (a
   deviation: the owner is asked for the tag).
7. Dependency-free reachability check of the plants' tool: the cached go1.27.4 runs as `GOTOOLCHAIN=local
   <GOMODCACHE>/golang.org/toolchain@v0.0.1-go1.27.4.darwin-arm64/bin/go version` (`GOMODCACHE` from `go env
   GOMODCACHE`) and prints `go1.27.4`. `GOTOOLCHAIN=go1.27.4` fails here only because a `golang.org/dl` wrapper
   shadows it; the plants use the cached path.

Exit: every cited line holds, or a deviation entry names it; nothing written.

### Phase 1. The pins, the modules, the docs (one commit)

Order, each step checked before the next:

1. `go.mod:3` and the fixture `go.mod:3` to `go 1.27.5` (R1, R3).
2. O1 option 1 (owner ruling: "magic-cli-remote takes `golang.org/x/crypto v0.60.0` as the `x/net` v0.64.0 bump resolves
   it"): `go get golang.org/x/net@v0.64.0`; then `go mod tidy`. `go list -m golang.org/x/crypto` prints v0.60.0.
3. R24: `go get github.com/maccavelli/go-selfupdate-lib@v1.26.4`; `go mod tidy`; both `uses:` lines at `ci.yml:797` and
   `:818` to the recorded `v1.26.4` commit, comment `# go-selfupdate-lib v1.26.4`. The resulting `go.mod` diff names
   exactly x/net, x/crypto, x/sys, x/term, x/text and go-selfupdate-lib (R13, R24); any other module is a deviation.
4. `scripts/vulncheck-allow.txt`: remove the GO-2026-5932 line when `govulncheck` no longer reports it (R14).
5. `README.md:300` (R8); the nine guides' `go_version`, `version` and `last_updated`, and `README.md:19` of the guide (R9);
   `scripts/wiregen_test.py` five lines (R11).
6. `CHANGELOG.md`: one `### Fixed` entry under `[Unreleased]` (R16); `CHANGELOG.md:168` and `:308` and `meta.json:10`
   untouched (R10, R24).
7. `docs/README.md`: the index rows for this pair (already added by the records stage; only a status note if needed).
8. Gates (R17, R18), each with its exit code and log path in the execution record:
   * `run-heavy -- make preflight` on this macOS machine, and `run-on-host --need linux --race -- make preflight` on the
     Linux machine in a scratch checkout (it includes `go test -race ./...`; the dispatch line shows `--race`; never
     WSL). These runs also serve as 0251 P10's gates;
   * `run-on-host --need windows -- make ci-windows` on the Windows laptop;
   * `make vulncheck` exits 0; `govulncheck -show verbose ./...` shows none of the MADR's advisories;
   * `go build -o <scratch dir>/mcremote ./cmd/mcremote` and the same for `mcrelay`; `go version -m` of each shows
     `go1.27.5` and `golang.org/x/net v0.64.0`; `govulncheck -mode=binary` of each is clean. No binary is run (R19);
   * `git -c core.fsmonitor=false diff --stat -- .github` names `ci.yml` only, and `git diff -U0 -- .github` holds only
     the two R24 lines (R5, R24);
   * `git grep -n '1\.27\.4'` outside records lists only `CHANGELOG.md:308` and `meta.json:10` (R10);
   * `git grep -n 'v1\.26\.3'` outside `docs/decisions/`, `docs/reports/` and `CHANGELOG.md` is empty (R24);
   * the list of binary invocations is only the two `version` calls of `make preflight` (R19).
9. Before staging, `git status --porcelain`; stage each changed file by path; `git diff --cached --stat` equals the list
   above and nothing else; `make check-records`, `make markdownlint-docs`, `make markdownlint-records` pass; the repository's
   pre-add check (`make pre-add-check`) passes for staged Go and script files.

Exit criterion: no blocker, every decided row checked (R1 to R3, R5, R8 to R21, R24), the plants caught (see Verification).
The agent stops; the owner commits.

### Phase 2. CI on the owner's push (the final check)

After the owner pushes, read each CI job's "Set up Go" step and the vulnerability step: go 1.27.5 on `go`,
`Go (windows/amd64)`, `Go (darwin/arm64)`, `live-supervisors` and the docs workflow (R5, R7). **If a job picks a
different Go:** read its "Set up Go" log for the version spec and the file read; check that `go.mod` has no `toolchain` line
(R2); check the pinned `setup-go` commit is unchanged; do not add a `GOTOOLCHAIN` override or edit the workflow without an
amendment to the pair; report the job, the version it picked and the log line.

Exit: every job green on go 1.27.5; or a deviation recorded and the owner prompted.

### Phase 3. The `v0.29.0` release (the owner's; only the checks are here)

Owner ruling on the release order, 2026-12-11: "magic releases only after the 0251 P10 delta review and this build's
gates (O2 option 1)".

1. Before any tag: record the 0251 P10 delta review (its record or report, by full filename) and the Phase 1 gate logs.
   Without both, stop; the owner is asked.
2. The owner moves the `Fixed` entry under `## [0.29.0] - <date>` (R26) and tags `v0.29.0` from master HEAD. The tag
   carries the P10 work and the go-selfupdate-lib v1.26.4 pins (R24).
3. After the tag, before the owner's update path replaces the installed binary (R25): read the build job's and the
   publish job's "Set up Go" logs (go 1.27.5; the archive check's toolchain); download the release archives and run `go
   version -m` on each extracted `mcremote` and `mcrelay` (never executing them): `go1.27.5` and `golang.org/x/net
   v0.64.0`; `govulncheck -mode=binary` of each is clean of the MADR's advisories. A failure is a deviation: the owner is
   told not to update the installed binary.
4. After the owner's update, `govulncheck -mode=binary` on the installed binary is clean (read-only; the binary is not run).

## Verification

* One check per decided row, as the MADR's table lists them.
* Plants (a new check is unused until seen to fail), run on a scratch copy of the tree:
  1. build a scratch copy with the cached go1.27.4 (`GOTOOLCHAIN=local <GOMODCACHE>/golang.org/toolchain@v0.0.1-go1.27.4.darwin-arm64/bin/go
     build -o <scratch dir>/mcremote ./cmd/mcremote`, the `GOMODCACHE` path from `go env GOMODCACHE`; setting `go 1.27.4`
     in `go.mod` alone changes nothing on a host pinned `GOTOOLCHAIN=go1.27.5`), run `govulncheck -mode=binary` on it: the
     standard-library findings reappear;
  2. restore `x/net v0.62.0` in the scratch copy: `make vulncheck` (or `scripts/vulncheck.sh`) fails with GO-2026-7051;
  3. add a `toolchain go1.27.4` line in the scratch copy: the `git grep '^toolchain'` check of R2 fails;
  4. leave one `1.27.4` in a guide's front matter in the scratch copy: the R9 grep fails;
  5. leave one workflow line on the v1.26.3 commit in the scratch copy: the R24 `git grep 'v1\.26\.3'` check or the
     both-lines-one-commit check fails.
  Each failure is recorded in the execution record with its output.
* Pre-existing failures, if any, are reported with evidence and not fixed here.

## Rollout and Rollback

Rollout is the owner's push and, in order, the go-selfupdate-lib tag, the P10 review, then the `v0.29.0` tag. Rollback before the push: revert the one commit. After the push and before a tag:
revert it on master by a new commit. After a tag: the owner decides; the installed binaries stay at v0.28.0 until then (R25 is checked before they are replaced).
Nothing in this plan restarts or touches the live service.

## Execution record

Not started.

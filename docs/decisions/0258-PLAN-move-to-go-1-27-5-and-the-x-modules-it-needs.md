---
status: proposed
date: 2026-12-11
associated-madr: "0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md"
---
<!-- markdownlint-disable MD013 MD024 MD060 -->

# Implement moving this repository to Go 1.27.5 and the x modules it needs

Associated MADR: [0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md](0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md)

The plan is not approved. It waits for the MADR to be `accepted` (rows O1 and O2 answered) and for the owner's word
(`proceed`, `execute the plan`, or `do phase N`).

## Goal

`mcremote` and `mcrelay` build with go1.27.5 and `golang.org/x/net` v0.64.0 (with the `x/` modules it pulls), from the
one `go` line of `go.mod`, with no advisory left from the MADR's list, ready for a patch release the owner tags.

## Scope

In: the MADR's decided rows R1 to R21, and O1 and O2 as answered. Out: R4, R6, R22, R23; any tag, push or release;
running a built binary; any file not named in a phase.

Constraints: one phase, one commit, the owner commits with `git commit --no-edit` and pushes; the agent stages by path.
Heavy runs go one at a time per host through `~/.agents/skills/available-dev-hosts/scripts/run-on-host` (host from
`pick-host`), or `run-heavy` on this macOS machine; `-race` never on WSL. A third build pass on one phase is a
deviation: stop and prompt.

## Implementation Steps

### Phase 0. Re-ground at HEAD (read-only)

1. `git -c core.fsmonitor=false status --porcelain` is empty; HEAD is `b1815e31` or the owner's newer commit; record it.
2. Re-check each cited line: `go.mod:3`, `:25`, `:66-67`; no `toolchain` line; `internal/updateclient/testdata/fixture/go.mod:3`;
   `.github/workflows/ci.yml:93,263,379` and `docs.yml:59` still `go-version-file: go.mod`; `README.md:300`;
   the nine `docs/guides/standards/go/*.md` front matter and `README.md:7,19`; `scripts/wiregen_test.py:105,118,925,945,946`;
   `scripts/vulncheck-allow.txt:6`; `CHANGELOG.md:10` and `:308`. `git grep -n '1\.27\.4'` outside `docs/decisions/` and
   `docs/reports/` lists exactly the MADR's table. A moved line is a deviation, recorded here.
3. `go version` on every host to be used prints go1.27.5. Re-run `govulncheck -show verbose ./...` and save it.
4. Re-read the `setup-go` source at the pinned commit; confirm the `toolchain`-then-`go` order is unchanged.
5. Confirm O1 and O2 are answered in the MADR and the MADR is `accepted`.

Exit: every cited line holds, or a deviation entry names it; nothing written.

### Phase 1. The pins, the modules, the docs (one commit)

Order, each step checked before the next:

1. `go.mod:3` and the fixture `go.mod:3` to `go 1.27.5` (R1, R3).
2. By O1: option 1: `go get golang.org/x/net@v0.64.0`; then `go mod tidy`. Options 2 and 3 as the MADR records them. The
   resulting `go.mod` diff names exactly x/net, x/crypto, x/sys, x/term and x/text (R13); any other module is a deviation.
3. `scripts/vulncheck-allow.txt`: remove the GO-2026-5932 line when `govulncheck` no longer reports it (R14).
4. `README.md:300` (R8); the nine guides' `go_version`, `version` and `last_updated`, and `README.md:19` of the guide (R9);
   `scripts/wiregen_test.py` five lines (R11).
5. `CHANGELOG.md`: one `### Fixed` entry under `[Unreleased]` (R16); `CHANGELOG.md:308` and `meta.json:10` untouched (R10).
6. `docs/README.md`: the index rows for this pair (already added by the records stage; only a status note if needed).
7. Gates (R17, R18), each with its exit code and log path in the execution record:
   * `make preflight` on the macOS machine and on the Linux machine (it includes `go test -race ./...`);
   * `make ci-windows` on the Windows laptop;
   * `make vulncheck` exits 0; `govulncheck -show verbose ./...` shows none of the MADR's advisories;
   * `go build -o <scratch dir>/mcremote ./cmd/mcremote` and the same for `mcrelay`; `go version -m` of each shows
     `go1.27.5` and `golang.org/x/net v0.64.0`; `govulncheck -mode=binary` of each is clean. No binary is run (R19);
   * `git -c core.fsmonitor=false diff --stat -- .github` is empty (R5);
   * `git grep -n '1\.27\.4'` outside records lists only `CHANGELOG.md:308` and `meta.json:10` (R10).
8. Before staging, `git status --porcelain`; stage each changed file by path; `git diff --cached --stat` equals the list
   above and nothing else; `make check-records`, `make markdownlint-docs`, `make markdownlint-records` pass; the repository's
   pre-add check (`make pre-add-check`) passes for staged Go and script files.

Exit criterion: no blocker, every decided row checked (R1 to R3, R5, R8 to R21), the plants caught (see Verification).
The agent stops; the owner commits.

### Phase 2. CI on the owner's push (the final check)

After the owner pushes, read each CI job's "Set up Go" step and the vulnerability step: go 1.27.5 on `go`,
`Go (windows/amd64)`, `Go (darwin/arm64)`, `live-supervisors` and the docs workflow (R5, R7). **If a job picks a
different Go:** read its "Set up Go" log for the version spec and the file read; check that `go.mod` has no `toolchain` line
(R2); check the pinned `setup-go` commit is unchanged; do not add a `GOTOOLCHAIN` override or edit the workflow without an
amendment to the pair; report the job, the version it picked and the log line.

Exit: every job green on go 1.27.5; or a deviation recorded and the owner prompted.

### Phase 3. The patch release (the owner's; only the preparation is here)

By O2: option 1 waits for P10's delta review (the owner's `0251` work) and the Phase 1 gates, then the release is cut
from master HEAD. Option 2 needs its own plan (a branch at v0.28.0 carrying the Phase 1 diff, the gates run on it). Option 3
tags master HEAD after Phase 2. The owner moves the `Fixed` entry under a dated heading and tags. After the tag: the
installed binaries are replaced by the owner's update path, and `govulncheck -mode=binary` on the installed binary is clean.

## Verification

* One check per decided row, as the MADR's table lists them.
* Plants (a new check is unused until seen to fail), run on a scratch copy of the tree:
  1. set `go 1.27.4` in a scratch `go.mod`, run `govulncheck` on a scratch build: the standard-library findings reappear;
  2. restore `x/net v0.62.0` in the scratch copy: `make vulncheck` (or `scripts/vulncheck.sh`) fails with GO-2026-7051;
  3. add a `toolchain go1.27.4` line in the scratch copy: the `git grep '^toolchain'` check of R2 fails;
  4. leave one `1.27.4` in a guide's front matter in the scratch copy: the R9 grep fails.
  Each failure is recorded in the execution record with its output.
* Pre-existing failures, if any, are reported with evidence and not fixed here.

## Rollout and Rollback

Rollout is the owner's push and tag. Rollback before the push: revert the one commit. After the push and before a tag:
revert it on master by a new commit. After a tag: the owner decides; the installed binaries stay at v0.28.0 until then.
Nothing in this plan restarts or touches the live service.

## Execution record

Not started.

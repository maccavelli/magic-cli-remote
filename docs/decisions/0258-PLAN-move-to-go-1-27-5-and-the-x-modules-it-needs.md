---
status: in-progress
date: 2026-12-25
associated-madr: "0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md"
---
<!-- markdownlint-disable MD013 MD024 MD060 -->

# Implement moving this repository to Go 1.27.5 and the x modules it needs

Associated MADR: [0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md](0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md)

~~The plan is not approved. It waits for the MADR to be `accepted` (no row is open; O1 and O2 were answered on
2026-12-11) and for the owner's word (`proceed`, `execute the plan`, or `do phase N`).~~ Approved by the owner on
2026-12-11 ("Approve all, in waves (Recommended)"); the MADR is `accepted`.

Predecessors, from outside this repository: the owner tags go-selfupdate-lib `v1.26.4` before Phase 1 step 3 (MADR row
R24), and the 0251 P10 delta review runs before Phase 3's tag (row R27). Phases 0 to 2 may start once the library tag
exists; the tag may not be cut before the review.

## Goal

`mcremote` and `mcrelay` build with go1.27.5 and `golang.org/x/net` v0.64.0 (with the `x/` modules it pulls), from the
one `go` line of `go.mod`, with the release workflows on go-selfupdate-lib v1.26.4 and no advisory left from the MADR's
list, ready for the `v0.29.0` release the owner tags (rows R24 to R27).

## Scope

In: the MADR's decided rows R1 to R3, R5, R7 to R21, R24 to R27, O1 and O2. Out: R4, R6, R22, R23; any tag, push or release;
running a built binary; any file not named in a phase. *(2026-12-24, MADR Amendment C: Phase 4 adds rows R30 to R37 and
the `v0.28.1` hotfix branch, its push and its tag, each on the owner's word; R31 is ruled, Phase 4 still waits for the owner's word to run.)*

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
7a. **Amendment A (2026-12-11), MADR row R28 and rows G1 to G19.** Owner ruling: "Port the gate to Python". In this
    order, each checked before the next:
    1. Write `scripts/vulncheck_test.py` (a `unittest` file, one test per row G1 to G18, named `test_gNN_…` as the MADR
       lists them). Red first: in a scratch copy of `scripts/` whose `vulncheck.py` is a stub with the same names and
       no behaviour (`main` returns 99, the helpers return empty values), `python3 -m unittest vulncheck_test` fails
       every test; the count of failing tests equals the count of tests.
    2. Write `scripts/vulncheck.py` (stdlib only; `subprocess.run` with an argument list; no `shell=True`, `eval` or
       `exec`; 3.9-valid syntax, G19). `python3 -m unittest vulncheck_test` in `scripts/` passes.
    3. Real reports: `GO_VULNCHECK_INPUT=<saved baseline log of c2f0e7a5> GO_VULNCHECK_ALLOW=<c2f0e7a5's
       vulncheck-allow.txt> python3 scripts/vulncheck.py` exits 1 naming GO-2026-7051 and GO-2026-7052 (G8); the
       same with the saved report of this tree and its allowlist exits 0 (G1).
    4. `git rm` is not used (the owner's staging rule is by path): delete `scripts/vulncheck.sh` and
       `scripts/vulncheck_test.sh` from the working tree, and stage the deletions by path in step 9.
    5. `Makefile:725-726`: the `vulncheck` recipe becomes `@PYTHONDONTWRITEBYTECODE=1 python3 scripts/vulncheck.py`
       (the form of the `wiregen` targets); its comment names the script.
    6. `scripts/go-precheck.sh:89-102`: the comment and the call name `scripts/vulncheck.py`, run as
       `python3 "$REPO_ROOT/scripts/vulncheck.py"`; the exit mapping (0, 2, other) is unchanged.
    7. `scripts/vulncheck-allow.txt:1`: the header names `scripts/vulncheck.py`; nothing else in the file changes.
    8. No edit to `.github/workflows/ci.yml` for the gate (its step runs `make vulncheck`); no registration for the
       test (`make test-scripts` discovers `scripts/*_test.py`); `.gitignore` already ignores `__pycache__/`.
    9. `git grep -n --untracked -e 'vulncheck\.sh$' -e 'vulncheck\.sh[^a-z]' -e 'vulncheck_test\.sh'` outside
       `docs/decisions/`, `docs/reports/`, `apps/mobile/docs/` and `CHANGELOG.md` is empty (the `[^a-z]` keeps
       `vulncheck.shutil` in the test out of the match).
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

Exit criterion: no blocker, every decided row checked (R1 to R3, R5, R8 to R21, R24; and R28 with G1 to G19, Amendment
A), the plants caught (see Verification).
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
2. The owner moves the `Fixed` entry under `## [v0.29.0] - <date>` (R26; the file's heading form, `CHANGELOG.md:149`
   `## [v0.27.0] - 2026-11-30`) and tags `v0.29.0` from master HEAD. The tag carries the P10 work and the
   go-selfupdate-lib v1.26.4 pins (R24). **The owner names the choice here:** v0.28.0 was tagged on 2026-12-08 without
   its own section (`git show v0.28.0:CHANGELOG.md` still has `## [Unreleased]` above `## [v0.27.0]`), so `[Unreleased]`
   holds v0.28.0's entries and the P10 entries as well as this build's `Fixed` entry. Either (a) reconstruct a
   `## [v0.28.0] - 2026-12-08` section from the tag (the entries that were already in `[Unreleased]` at the tag, i.e.
   the file at `v0.28.0`), leaving the later entries under `## [v0.29.0]`; or (b) put all of it under `## [v0.29.0]`.
   Option (a) keeps each release's notes true; (b) is one move but credits v0.29.0 with v0.28.0's changes.
3. After the tag, before the owner's update path replaces the installed binary (R25): read the build job's and the
   publish job's "Set up Go" logs (go 1.27.5; the archive check's toolchain); download the release archives and run `go
   version -m` on each extracted `mcremote` and `mcrelay` (never executing them): `go1.27.5` and `golang.org/x/net
   v0.64.0`; `govulncheck -mode=binary` of each is clean of the MADR's advisories. A failure is a deviation: the owner is
   told not to update the installed binary.
4. After the owner's update, `govulncheck -mode=binary` on the installed binary is clean (read-only; the binary is not run).

### Phase 4. The `v0.28.1` hotfix off `v0.28.0` (MADR Amendment C, rows R30 to R37; added 2026-12-24)

**Not approved to run.** It waits for the owner's word to run it. R31 is ruled (2026-12-24, "All of e5bbbaee but its
records (Recommended)"): the branch carries every change of `e5bbbaee` except this pair's two records, and the steps
below are written for it. Phase 3 stays blocked by R29; this phase does not touch master's release. *(2026-12-24
correction, standing fleet rule: git worktrees are not allowed, so the branch is made in the main tree and every
"scratch worktree" below is a scratch clone; see the execution entry "R31 ruled and the worktree correction".)*

Every heavy run goes through `run-heavy` (this macOS machine) or `run-on-host` (`pick-host`'s host), one per host at a
time. Git commands use `git -c core.fsmonitor=false`. No built binary is run beside the live service (R19, R36).

1. **Re-ground (read-only).** `git rev-parse v0.28.0^{commit}` prints `19b91e6f2a4759b730161ff76aced80eaad1959c`;
   `git ls-remote --tags origin 'v0.28.1*'` and `git ls-remote --heads origin hotfix/v0.28.1` print nothing (either one
   existing is a stop); master's tree is clean (the record edits of this pass are committed first, because `git switch`
   would carry uncommitted ones onto the branch; an unclean tree is a stop). `go version` prints go1.27.5 on the three gate hosts.
2. **Before (R35).** In a scratch directory: download v0.28.0's `mcremote` and `mcrelay` release archives for this
   machine's platform with `gh release download v0.28.0`, extract them, never run them; `go version -m` of each shows
   `go1.27.4`; `govulncheck -mode=binary` of each, exit status taken before any filter, names GO-2026-7037, -7038,
   -7039, -7049, -7051 and -7052. In a scratch clone checked out at `19b91e6f`: `govulncheck -show verbose ./...` names
   GO-2026-7051 (called), GO-2026-7052 and GO-2026-5932 (required). Both logs are kept and cited.
3. **The branch.** ~~`git worktree add <scratch>/mcr-hotfix -b hotfix/v0.28.1 19b91e6f`~~ (struck 2026-12-24: no git
   worktrees) `git switch -c hotfix/v0.28.1 19b91e6f` in the main tree (clean, step 1); step 8's push and the
   tag's CI come after, and after step 7 the main tree returns to master with `git switch master`. In the branch,
   `git cherry-pick --no-commit e5bbbaee` (so the branch carries every path of `e5bbbaee` except the two records,
   R31). The two 0258 records do not exist at `19b91e6f`: their
   modify/delete conflicts resolve as deleted (`git rm` of those two paths). `CHANGELOG.md`, if it conflicts, is
   resolved by step 4's text. A conflict in any other path is a stop. Then `git diff --cached --stat 19b91e6f` names
   exactly the 23 non-record paths of `e5bbbaee` (`git show --stat e5bbbaee`), and for each path but `CHANGELOG.md` the
   added and removed lines equal `e5bbbaee`'s for that path (a stdlib Python comparison in the scratch directory, which
   is first seen to fail on a copy with one line changed).
4. **The changelog (R32).** `## [Unreleased]` empty; `## [v0.28.1] - <tag date>` holding master's Go 1.27.5 `### Fixed`
   entry word for word; `## [v0.28.0] - 2026-12-08` copied from master's file (`333735e0`); the older sections
   unchanged; compare links for `v0.28.1` (from `v0.28.0`) and `v0.28.0`. The Python comparison of R32 passes, and is
   first seen to fail on a planted copy with the entry left under `[Unreleased]`.
5. **Local checks on the branch (main tree).** `go mod tidy -diff` exit 0; `go list -m golang.org/x/net golang.org/x/crypto
   github.com/maccavelli/go-selfupdate-lib` prints v0.64.0, v0.60.0, v1.26.4; `git grep -n '^toolchain' -- go.mod`
   empty; `make vulncheck` exit 0, "vulncheck: clear."; `make test-scripts` exit 0; R34's `git diff` empty; scratch
   builds `go build -o <scratch>/mcremote ./cmd/mcremote` and `./cmd/mcrelay`, `go version -m` of each shows `go1.27.5`
   and `golang.org/x/net v0.64.0`, `govulncheck -mode=binary` of each "No vulnerabilities found" (R35, after);
   `make pre-add-check` over the staged Go and script files exit 0; `make check-records` and `make markdownlint-docs`
   exit 0.
6. **The three gates, one heavy run per host, each with its exit code and log path recorded here:**
   `run-heavy -- make preflight` on this macOS machine on the branch in the main tree; `run-on-host --need linux --race -- make
   preflight` on the Linux machine in a scratch checkout of the branch (never WSL, never a tree the service uses);
   `run-on-host --need windows -- make ci-windows` on the Windows laptop. Any non-zero exit is a stop.
7. **Stage and commit.** Stage by path (the 23 paths and nothing else); `git diff --cached --stat` equals step 3's list.
   *(2026-12-25, MADR Amendment D, rows R38 and R39: the one commit holds 26 paths. These are the 23, plus
   `scripts/wiregen.py`, `.gitignore`, and the removal of `.gobble/settings.yaml` from the index. `scripts/wiregen_test.py`
   gains R38's two tests on top of `e5bbbaee`'s lines. The commit stays one commit, so R30's check, that the tag's commit
   has `19b91e6f` as its parent, holds. See the execution entry "Phase 4, pass 1".)* *(2026-12-25, MADR Amendment E,
   row R41: the one commit also carries go-llmprovider-sdk v1.36.0 and go-tui-lib/v2 v2.13.0 in `go.mod` and `go.sum`,
   and the pins entry in `CHANGELOG.md`. It is rebuilt with `git reset --soft 19b91e6f` and a new `git commit
   --no-edit`, and the owner force-pushes it over `7cdb6a2c`. See the execution entry "Phase 4, pass 2".)*
   The owner commits with `git commit --no-edit` on `hotfix/v0.28.1`; the main tree then returns to master
   (`git switch master`) and stays there, with steps 8 to 11 run from refs, not from a checkout of the branch. Before asking for the push,
   `python3 scripts/prepush_guard.py` (the disclosure guard) passes over the branch's one commit.
8. **Push, on the owner's word in that turn.** `git push origin hotfix/v0.28.1` (an unprotected branch). It runs no CI
   (R33).
9. **CI (R33).** `gh workflow run ci.yml --ref hotfix/v0.28.1`; read the run to its end. Every job's conclusion is
   `success`, including `Go (darwin/arm64)` and every other macOS job, and the build job's rehearsal; publish is
   skipped. A macOS job that did not run (no runner) is retried, not waived. Any failure is a stop, recorded here.
10. **The tag, on the owner's word in that turn,** only after step 9 is green: the owner tags `v0.28.1` on the branch's
    commit and pushes the tag. The tag's CI run builds and publishes; its build job's "Set up Go" log shows go 1.27.5
    and the publish job's archive check go 1.27.5 or newer (R25's checks, applied to this tag).
11. **After (R35, R36).** Download v0.28.1's `mcremote` and `mcrelay` archives into a scratch directory, never run them:
    `go version -m` shows `go1.27.5` and `golang.org/x/net v0.64.0`; `govulncheck -mode=binary` of each says "No
    vulnerabilities found". A failure: the owner is told not to update the installed binary. After the owner's update,
    `govulncheck -mode=binary` of the installed binary is clean (read-only).
12. **Master's changelog (R32, R37).** On master, the Go 1.27.5 `### Fixed` entry moves from `## [Unreleased]` into
    `## [v0.28.1] - <tag date>` above `## [v0.28.0]`, with its compare link; P10's entry stays under `[Unreleased]`. A
    docs-only commit by the owner. The branch is not merged.

Exit criterion: no blocker; R30 and R32 to R37 each checked as written; R35's before and after logs both recorded; the
two Python comparisons seen failing on their planted copies; the tag cut only after a green dispatch run with every macOS
job passed.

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
  6. (Amendment A) the stub gate of step 7a.1: every test of `scripts/vulncheck_test.py` fails;
  7. (Amendment A) in a scratch copy, remove the clean-report branch from `vulncheck.py`: G1 and G2 fail, and the
     scratch gate run on this tree's saved clean report exits 2;
  8. (Amendment A) in a scratch copy, accept an allowlisted ID at the called and imported levels: G6 fails (both tests);
  9. (Amendment A) in a scratch copy, drop the govulncheck exit-status check: G12 and G15 fail.
  Each failure is recorded in the execution record with its output.
* Pre-existing failures, if any, are reported with evidence and not fixed here.

## Rollout and Rollback

Rollout is the owner's push and, in order, the go-selfupdate-lib tag, the P10 review, then the `v0.29.0` tag. Rollback before the push: revert the one commit. After the push and before a tag:
revert it on master by a new commit. After a tag: the owner decides; the installed binaries stay at v0.28.0 until then (R25 is checked before they are replaced).
Nothing in this plan restarts or touches the live service.

## Execution record

### Phase 0 and Phase 1, pass 1 (2026-12-11)

HEAD `c2f0e7a5` (the owner's commit of this pair on top of `b1815e31`). Phase 0 steps 1, 2, 5, 6 and 7 were run;
**steps 3 and 4 were not** in this pass (done in pass 2, below). go-selfupdate-lib `v1.26.4` peels to
`70358cb2fdef26c66c2e7fb1d16d0829f44c409b`. Phase 1 steps 1 to 6 were applied as written: `go.mod` and the fixture
`go.mod` on `go 1.27.5`; x/net v0.64.0, x/crypto v0.60.0, x/sys v0.50.0, x/term v0.48.0, x/text v0.44.0,
go-selfupdate-lib v1.26.4; `go.sum`; both `ci.yml` pins (`:797`, `:818`) on the v1.26.4 commit; GO-2026-5932's line
removed from `scripts/vulncheck-allow.txt`; `README.md:300`, the nine guides, `scripts/wiregen_test.py`, the
`CHANGELOG.md` `### Fixed` entry. Baseline `govulncheck -show verbose ./...` before the bump: exit 3 (GO-2026-7051
called; GO-2026-7052 and GO-2026-5932 required). After: exit 0, "No vulnerabilities found."

Step 8 stopped: `make vulncheck` exited 2, "govulncheck output has no "=== Symbol Results ===" section; refusing to pass
blind." See the deviation below.

### Deviation, 2026-12-11: the vulncheck gate refused a clean module

Found: govulncheck v1.9.0 prints no section headings when the module has no finding at any level; the shell gate
(`scripts/vulncheck.sh:51-56`) required all three and its test pinned the bare clean line as a refusal
(`scripts/vulncheck_test.sh:65-71`). R14 and R18 could not be met. Owner ruling, 2026-12-11: **"Port the gate to
Python"**. Recorded as MADR Amendment A (row R28, rows G1 to G19) and step 7a above. Files added to Phase 1's scope:
`scripts/vulncheck.py` and `scripts/vulncheck_test.py` (new), `scripts/vulncheck.sh` and `scripts/vulncheck_test.sh`
(deleted), `Makefile` (the `vulncheck` recipe), `scripts/go-precheck.sh` (the call), `scripts/vulncheck-allow.txt`
(header line). A premise corrected while re-grounding: `make preflight` does not call the gate (`Makefile:468-517`);
it runs `make test-scripts`, which now runs the gate's test.

### Phase 0 steps 3-4 and Phase 1, pass 2 (2026-12-11)

* Phase 0 step 3: `go version` prints go1.27.5 on this macOS machine (`darwin/arm64`), the Linux machine
  (`linux/amd64`) and the Windows laptop (`windows/amd64`), each with `GOTOOLCHAIN=go1.27.5`. The baseline govulncheck
  report of pass 1 is the saved one.
* Phase 0 step 4: `actions/setup-go` at `b7ad1dad31e06c5925ef5d2fc7ad053ef454303e`, `src/installer.ts:645-666`
  (`parseGoVersionFile`): the `^toolchain go(...)` match is returned first when `GOTOOLCHAIN` is not `local`, then
  `^go (...)`. Unchanged.
* Tree re-checked: `go list -m -f '{{.GoVersion}}'` 1.27.5; `go list -m` go-selfupdate-lib v1.26.4, x/crypto v0.60.0;
  `go mod tidy -diff` exit 0; `go test ./internal/updateclient/` ok (R3); `go list -deps -test ./...` names no
  `openpgp` package (count 0, R15).
* Step 7a.1, red first: `scripts/vulncheck_test.py` against a stub `vulncheck.py` (same names, `main` returns 99) in
  a scratch directory: `Ran 22 tests`, `FAILED (failures=26)` (22 tests, 26 with subtests), every test FAIL, no
  ERROR.
* Step 7a.2, green: `python3 -m unittest -v vulncheck_test` in `scripts/`: `Ran 22 tests`, `OK`, under Python 3.14,
  3.12 and 3.9 (G19).
* Step 7a.3, real reports: the saved baseline report of `c2f0e7a5` with that commit's allowlist: exit 1, "GO-2026-7051
  is called by this module." and "GO-2026-7052 affects a required module and is not in …"; GO-2026-5932 accepted
  (G8). The saved report of this tree with its allowlist: exit 0, "vulncheck: clear." (G1).
* Steps 7a.4 to 7a.8 applied as written. Step 7a.9: the grep is empty (its pattern matches 10 lines of the MADR, the
  positive control).
* Step 8: `make vulncheck` exit 0, "vulncheck: clear."; `make test-scripts` `Ran 287 tests`, `OK`; `make
  pre-add-check FILES=cmd/mcremote/main.go` exit 0, "go-precheck: 1 file(s) clean (gofmt, golangci-lint,
  govulncheck)." (no Go file is staged; this run exercises the new call). Scratch builds of `mcremote` and `mcrelay`
  (`go build -o <scratch>/…`): `go version -m` shows `go1.27.5` and `golang.org/x/net v0.64.0` (mcremote also x/crypto
  v0.60.0); `govulncheck -mode=binary` of each exit 0, "No vulnerabilities found." (R1, R18). `git diff -U0 -- .github`
  holds only the two R24 lines, both on `70358cb2…` (R5, R24). `git grep '^toolchain' -- go.mod` empty (R2; control
  `^module` counts 1). `git grep '1\.27\.4' -- docs/guides` empty (R9). Outside the records `1.27.4` is only in
  `CHANGELOG.md` (now line 313) and `meta.json:10` (R10). `git grep 'v1\.26\.3'` outside the records and
  `CHANGELOG.md` empty (R24).
* Step 9: `make check-records` exit 0; `make markdownlint-docs` exit 0 (64 files, 0 issues); `make
  markdownlint-records` exit 0 (it lints only the 0251 records, `Makefile:317-320`; this pair is outside its list. A direct lint
  of the pair finds only MD004 (the `*` list marker both files use throughout): 42 findings in the staged pair before
  this pass, 51 after, the 9 new ones the bullets of this execution record; no other rule fires).

**Plants** (on scratch copies; the tree was not dirtied):

1. go1.27.4 build (`go 1.27.4` in the scratch `go.mod`, cached go1.27.4 toolchain): `govulncheck -mode=binary` exit 3,
   GO-2026-7037, -7038, -7039, -7049, -7051, -7052. Caught.
2. `go get golang.org/x/net@v0.62.0` (x/crypto went to v0.59.0 with it): `make vulncheck` "GO-2026-7051 is called by
   this module.", "GO-2026-7052 affects a required module …", script exit 1. The same copy through
   `scripts/go-precheck.sh cmd/mcremote/main.go`: exit 1. Caught.
3. `toolchain go1.27.4` added: `git grep -n '^toolchain' -- go.mod` finds `go.mod:5`. Caught.
4. `cli.md` `version: "1.27.4-v3"`: the R9 grep finds it. Caught.
5. `ci.yml:818` on `1dffdc9d…` `# go-selfupdate-lib v1.26.3`: the R24 grep finds it, and the pins name two commits.
   Caught.
6. The stub gate (step 7a.1): 22 of 22 tests fail. Caught.
7. Clean-report branch removed: `test_g01`, `test_g02`, `test_g16`, `test_g18` fail; the mutated gate on this tree's
   saved clean report exits 2, "refusing to pass blind". Caught.
8. Allowlisted ID accepted at called and imported: `test_g06`, `test_g06b` fail. Caught.
9. govulncheck's exit status ignored: `test_g12`, `test_g14`, `test_g15` fail. Caught.

Plants: 9 of 9 caught.

**Gates** (R17), one heavy run per host:

| Command | Host | Exit | Result |
| --- | --- | --- | --- |
| `run-heavy -- make preflight` | this macOS machine (work tree) | 0 | "preflight passed", 476 s after a 599 s queue wait; `test-scripts` `Ran 287 tests` OK; systemd units skipped (no `systemd-analyze`) |
| `run-on-host --need linux --race -- make preflight` | the Linux machine (`run-on-host` scratch copy, removed after) | 0 | "preflight passed", 1,280 s; `go test -race ./...` and `test-scripts` (`Ran 287 tests`) passed |
| `run-on-host --need windows -- make ci-windows` | the Windows laptop (scratch copy, removed after) | 0 | "ALL SELECTED CHECKS PASSED" (A2 to A6), 117 s |

The Linux and Windows copies were taken before this execution record was written; they differ from the staged tree
only in this file, and `make check-records` was re-run on the final text (exit 0).

**Binary invocations** (R19): `./bin/mcremote version` and `./bin/mcrelay version` from `make preflight`, once in the
work tree on this macOS machine and once in the scratch copy on the Linux machine; each printed
`0.28.0.gc2f0e7a5-dirty (local) c2f0e7a5e397-dirty` and exited. `make ci-windows` ran no binary (its checklist B, which
runs `version`, runs only with `-Smoke`). No other binary was run: the scratch builds were only read with `go version
-m` and `govulncheck -mode=binary`. The installed binaries and the service unit were not touched.

**Not done** (the owner's): the commit, the push, Phase 2 (CI on the push), the 0251 P10 delta review, the
`v0.29.0` tag and Phase 3, any install.

### Follow-up pass (2026-12-11): the code review's findings

Code review of the staged build: READY, with two pre-existing false-negative paths in the ported gate and four minors.
Owner ruling on the two, 2026-12-11: "Fix both in 0258 now (Recommended)". Recorded as MADR rows G20 and G21; M1 is
G22; M2 extends G9's tests. This pass changed only `scripts/vulncheck.py`, `scripts/vulncheck_test.py` and these two
records; it is script-only, so **no full gate rerun** (`make preflight` and `make ci-windows` of the pass above stand;
the Go tree and the workflows are unchanged).

* G20: the skip matches only a `fetching vulnerabilities: <cause>` line (govulncheck v1.9.0 `fetch.go:29`) with a
  network word, and never output holding a `Vulnerability #N:` line. G21: exit 3 with no called or imported finding and no
  allowlisted required one exits 2. M1: a relative `GO_VULNCHECK_INPUT` resolves against the repository root. M2:
  `test_g09b_two_of_three_sections_refused` drops each heading in turn.
* M3 (a graph-only change, recorded for completeness): `go.sum:161-170` also moves `golang.org/x/sync` from v0.24.0 to
  v0.25.0, a result of `go mod tidy`; `go.mod` does not name it (its diff has no `x/sync` line), and
  `go mod why -m golang.org/x/sync` reaches it only through certmagic, then `miekg/dns`'s test.
* M4: R26 and Phase 3 step 2 now use the file's heading form `## [v0.29.0] - <date>`, and step 2 names the v0.28.0
  `[Unreleased]` choice for the owner.
* Red first: the new and changed tests against the pass-1 gate (`git show :scripts/vulncheck.py` in a scratch directory)
  gave `Ran 27 tests`, `FAILED (failures=7)`: `test_g21_…` (both cases) `AssertionError: 0 != 2 : vulncheck: clear.`;
  `test_g22_…` `AssertionError: 2 != 0 : vulncheck: cannot read rel-in.txt: [Errno 2] No such file or directory`;
  `test_g20_…` (all four cases) `AssertionError: 0 != 1 : vulncheck: could not reach the vulnerability database; skipped.`
  Green on the new gate: `Ran 27 tests`, `OK`, under Python 3.14 and 3.12 (3.9 is not installed on this machine).
* Plants (the old behaviour restored in a scratch copy, the tests run): 5 of 5 caught. `len(present) >= 2` (the
  `test_g09b` subtests fail); whole-output proxy regex (`test_g20`); a finding no longer blocking the skip (`test_g20`);
  exit-3 check off (`test_g21`); relative input read from the cwd (`test_g22`).
* Checks: `make vulncheck` exit 0, `make test-scripts`, `make check-records`, `make markdownlint-docs`,
  `make markdownlint-records` (results in the hand-back; re-run after this entry).

### Phase 2, CI on the owner's push (2026-12-12)

The owner committed the build as `e5bbbae` and pushed it. CI run 48994713505 on `e5bbbae` ended `success`, 9 of 9
jobs; every Go job's setup step printed "Successfully set up Go version 1.27.5" (`Go (test)`, `Go (darwin/arm64)`,
`Go (windows/amd64)`, `Live supervisors (runit, s6)`), and the `Go (test)` job's "Vulnerability check (govulncheck,
every level)" step, now `scripts/vulncheck.py`, printed `vulncheck: clear.`. Phase 2 is met. Phase 3 (the owner's:
the 0251 P10 delta review, the CHANGELOG choice for v0.28.0, the `v0.29.0` tag and the install) remains, so this PLAN
stays `in-progress`.

### Phase 3 step 2, the CHANGELOG split (2026-12-12)

The owner ruled on 2026-12-12: "Rebuild v0.28.0 section (Recommended)", option (a). `CHANGELOG.md` now reads
`## [Unreleased]` (empty), `## [v0.29.0] - 2026-12-12`, `## [v0.28.0] - 2026-12-08`, then `## [v0.27.0]` and the older
sections, with the compare links for `v0.29.0` and `v0.28.0` added at the bottom.

* `## [v0.28.0] - 2026-12-08` holds the 21 entries that `git show v0.28.0:CHANGELOG.md` has under `## [Unreleased]`,
  unchanged and in the same subsections (Added 2, Changed 10, Removed 1, Fixed 8).
* `## [v0.29.0] - 2026-12-12` holds the 2 entries added after the tag: the `### Changed` state and schema-stamp entry
  (the 12 P10 lines, live since `b1815e31`; the tag's file has none of them and no `<!--` marker, so the release's
  comment-out was never committed) and the Go 1.27.5 `### Fixed` entry (`e5bbbae`).
* The date `2026-12-12` is a placeholder for the tag day; the owner changes it when tagging.
* Proof: `/private/tmp/claude-503/s/397804254749/scratchpad/prove.py`, output in
  `/private/tmp/claude-503/s/397804254749/scratchpad/proof-output.txt`: `RESULT: ALL PASS` (exit 0): each of the 21
  tag entries appears once in the new file, the v0.28.0 section equals the tag's `[Unreleased]` text, and everything
  from `## [v0.27.0]` down is identical to the tag apart from the link block. A planted edit to one entry in a scratch
  clone made it exit 1 with three FAIL lines
  (`/private/tmp/claude-503/s/397804254749/scratchpad/plant-output.txt`).
* Tagging `v0.29.0` is still the owner's step; nothing is committed, tagged or pushed.

**Annotated 2026-12-12 (the entry above stands as written; see the deviation below).** The owner held every release.
The `## [v0.28.0] - 2026-12-08` reconstruction stands. The two entries placed under `## [v0.29.0] - 2026-12-12` (P10's
state and schema-stamp entry, and the Go 1.27.5 `### Fixed` entry) went back under `## [Unreleased]`; the `## [v0.29.0]`
heading and its compare link are removed, and `[Unreleased]` compares from `v0.28.0`. The proof is
`/private/tmp/claude-503/s/397804254749/scratchpad/prove2.py`, output in
`/private/tmp/claude-503/s/397804254749/scratchpad/proof2-output.txt`: `RESULT: ALL PASS` (exit 0): the v0.28.0 section
equals the tag's `[Unreleased]` text, the two entries appear once each, under `[Unreleased]`, and everything from
`## [v0.27.0]` down is identical to the tag apart from the link block. A planted copy with the `## [v0.29.0]` heading
restored exited 1 with three FAIL lines (`plant2-output.txt` beside it).

### Deviation, 2026-12-12: Phase 3 is blocked by the owner's release hold

**Evidence.** The 0251 P10 delta review (`docs/reports/0251-REPORT-p10-delta-review.md`: APPROVE, 0 Blocker, 0
Important, 3 Minor, `b1815e31` at HEAD `e28b3283`) found that Phase 3's `v0.29.0` tag from master HEAD breaks 0251's
AD141 and row REL1 (0251-MADR `:2607-2612`, `:2655`). R26 had numbered `v0.29.0` "because it ships the 0251 P10 work".
This is not a failure of a step; it is a conflict between two records.

**Ruling.** The owner, 2026-12-12, choosing among a v0.28.1 hotfix off v0.28.0, superseding AD141 and tagging
v0.29.0, and holding everything: "Hold everything". Recorded as the MADR's R29 (Amendment B).

**Consequence for this PLAN.**

* Phase 3 is blocked until the release that 0251's AD141 and row REL1 allow: the one carrying 0251's last
  schema-changing phase and 0257's P2 and P3. Its step 1 (the P10 delta review is recorded) is met. Its step 2 (the
  tag) is not taken now and its number is set when that release is cut; the CHANGELOG choice (a) is already applied,
  with the held entries under `## [Unreleased]`. Steps 3 and 4 (the archive checks and the installed binary's scan) run
  at that release.
* The installed binaries stay at v0.28.0, built with go1.27.4. The owner accepts the exposure to GO-2026-7037, -7038,
  -7039, -7049, -7051 and -7052 for that period.
* Phases 0 to 2 are unaffected: the pins landed and CI passed on go 1.27.5.
* This PLAN stays `in-progress`, waiting on that release.
* The review's three minors (M1 to M3) are follow-ups of 0251 P10, recorded in the report, not work for this PLAN.
* Nothing is committed, tagged or pushed by this entry.

### Amendment C recorded, 2026-12-24: the v0.28.1 hotfix (records only)

The owner ruled **"Keep hold + v0.28.1 hotfix (Recommended)"** on 2026-12-24. This reverses the 2026-12-12 decline of
the hotfix option and keeps the rest of R29's hold (MADR Amendment C, R30). Phase 4 above holds the steps. Its premise,
"only 0258's pins", fails CI's vulncheck step on its own (MADR R31, open then; ruled in the entry below), so Phase 4 waited for that ruling. Phase 3
stays blocked. The 0251 P10 delta review's minors are now 0251-PLAN's step P10f, not work for this PLAN. Nothing is
built, staged, committed, tagged or pushed by this entry.

### R31 ruled and the worktree correction, 2026-12-24 (records only)

* **R31 (decided).** The owner ruled **"All of e5bbbaee but its records (Recommended)"**. The branch carries the pins, the
  Python vulncheck gate, go-selfupdate-lib v1.26.4 and the docs: every change of `e5bbbaee` except the two 0258 records
  (23 paths, about 900 lines, already gated and CI-green on master; it also ships go-selfupdate-lib v1.26.4's library
  code). Phase 4's steps 3 to 7 were already written for this option; the premise sentence is updated and the MADR is
  `accepted` again. Phase 4 is not run: it waits for the owner's word.
* **Correction (standing rule, not a new ruling).** Phase 4 step 3 created the branch with `git worktree add`, and git
  worktrees are not allowed in this fleet. Step 3 now creates it in the main tree, `git switch -c hotfix/v0.28.1
  19b91e6f`, and step 7 returns the tree to master after the commit. Step 2's scratch worktree is a scratch clone, and
  steps 5 and 6 run on the branch in the main tree. Step 1 adds a clean-tree stop, since the record edits of this pass
  must be committed before the switch.
* Nothing is built, staged, committed, tagged or pushed by this entry.

### Phase 4, pass 1 (2026-12-24 to 2026-12-25): steps 1 to 7; steps 8 to 12 wait for the owner

Run on the owner's word. Two owner rulings were made during the pass (MADR Amendment D, rows R38 and R39). Evidence
paths below are in the session's scratch directory, written `<scratch>`.

* **Step 2, before (R35, R40).** v0.28.0's `mcremote-darwin-arm64` and `mcrelay-darwin-arm64` were downloaded and
  never run. `go version -m` of each shows `go1.27.4`, `golang.org/x/net v0.62.0` and `golang.org/x/crypto v0.58.0`
  (`<scratch>/before/versions.txt`). `govulncheck -mode=binary` of each names GO-2026-7052, -7051, -7049, -7039, -7038,
  -7037 and **GO-2026-5932**: "Your code is affected by 7 vulnerabilities from 1 module and the Go standard library."
  (`<scratch>/before/vuln-mcremote.txt`, `<scratch>/before/vuln-mcrelay.txt`). Source mode at `19b91e6f`
  (`<scratch>/before/vuln-source.txt`) names GO-2026-7051 as affecting, and GO-2026-7052 and -5932 among the
  required modules only. The seventh advisory is row R40.
* **Step 3, the branch.** `git switch -c hotfix/v0.28.1 19b91e6f`, then `git cherry-pick --no-commit e5bbbaee`, with
  the two 0258 records resolved as deleted. The R31 comparison of the staged change against `e5bbbaee`'s patch reported
  23 paths, lines compared for 22 (all but `CHANGELOG.md`), and 0 failures.
* **Step 4, the changelog (R32).** The R32 comparison of the committed branch's `CHANGELOG.md` against master's reports
  0 failures. On a planted copy that leaves the entry under `[Unreleased]` it exits 1 with 2 FAIL lines (re-run
  2026-12-25).
* **Step 5, after (R35).** The branch's scratch builds show `go1.27.5`, `golang.org/x/net v0.64.0` and
  `golang.org/x/crypto v0.60.0` (`<scratch>/after/versions.txt`). `govulncheck -mode=binary` of each says "No
  vulnerabilities found." (`<scratch>/after/vuln-mcremote.txt`, `<scratch>/after/vuln-mcrelay.txt`). `make vulncheck`
  says "vulncheck: clear.". `make test-scripts` ran 276 tests, OK. `make markdownlint-docs` found 0 issues in 64 files.
* **Step 6, the gates, first run.**
  * This macOS machine, `run-heavy -- make preflight`: exit 0, "preflight passed", 651 s.
  * The Linux machine, `run-on-host --need linux --race -- make preflight`: exit 0, 996 s.
  * The Windows laptop, `make ci-windows`: exit 2. A5b failed with `wiregen: gofmt failed (exit 2): <standard
    input>:131:48: illegal UTF-8 encoding`, and A5c failed with dart format's `FormatException: Unexpected extension
    byte (at offset 55621)` ("2 CHECK(S) FAILED").
  * Master's `make wiregen-check-go` on the same laptop fails the same way (`<standard input>:140:48: illegal UTF-8
    encoding`, exit 2), so the failure predates the hotfix.
  * The stop was put to the owner, who ruled **"Include the wiregen fix in the hotfix"** (R38).
* **The fix (R38).** In `scripts/wiregen.py`, `run_formatter` now calls `run(argv, input=text, capture_output=True,
  text=True, encoding="utf-8", check=False)`. It is the file's only `run` call that passes text to or from gofmt or
  dart format. `scripts/wiregen_test.py` gains `cp1252_host_run`, a stand-in that encodes as Popen does on a cp1252
  host, and two tests: `test_gofmt_text_is_utf8_on_a_non_utf8_host` and `test_dart_format_text_is_utf8_on_a_non_utf8_host`.
  * The plant: in a scratch copy of `scripts/` without the encoding, both tests fail ("FAILED (errors=2)",
    `GenError: gofmt failed (exit 2): <standard input>:1:1: illegal UTF-8 encoding`, and the same for dart format).
  * `make test-scripts` ran 278 tests, OK. `make pre-add-check` on the changed files exited 0.
* **Step 6, the gates after the fix.**
  * The Windows laptop, `run-on-host --host <windows laptop> --with-git -- make ci-windows`: exit 0. A2, A3, A4, A5,
    A5b ("compared 50 file(s)"), A5c ("compared 48 file(s)") and A6 PASS: "ci-windows-local: ALL SELECTED CHECKS PASSED".
  * This macOS machine, `run-heavy -- make wiregen-check-go`: exit 0 (50 files). `run-heavy -- make wiregen-check-dart`:
    exit 0 (48 files).
  * The macOS and Linux preflights above were not re-run. The fix changes only a script, and the commands that run it
    (`make test-scripts` and the two wiregen checks) were re-run.
* **Step 7, the commit, refused.** `git commit --no-edit` exited 1: "pre-commit: .gobble/settings.yaml is in the Git
  index. Remove it with git rm --cached to keep the local file." This is the global pre-commit hook. `19b91e6f` tracks
  that file, and master stopped tracking it in `9e26d284`. The stop was put to the owner, who ruled **"Untrack it +
  .gitignore line (Recommended)"** (R39). `git rm --cached .gobble/settings.yaml` (the local file stays), and
  `.gitignore` gains `.gobble/`. The staged `.gitignore` blob equals `9e26d284:.gitignore` (`a6310129`).
* **R31, amended.** The comparison now expects 26 paths:
  * `e5bbbaee`'s 23;
  * `scripts/wiregen.py`, the one encoding line plus comment lines only;
  * `.gitignore`, the one line `+.gobble/`;
  * `.gobble/settings.yaml`, removed whole.

  `scripts/wiregen_test.py` must carry `e5bbbaee`'s 10 changed lines in order, with additions only besides them. On the
  staged change: 26 paths, lines compared for 22, 0 failures. Four plants are each caught (exit 1 with a FAIL line): an
  extra path, a wrong encoding, one of `e5bbbaee`'s test lines lost, and an extra `.gitignore` line. `make test-scripts`
  was re-run: 278 tests, OK. `make pre-add-check` on the changed files exited 0.
* **Step 7, the commit.** One commit, made by the agent on the unprotected branch: `76f0c967`, parent `19b91e6f`
  (R30), 26 paths changed from `19b91e6f`.
  * `git merge-base --is-ancestor b1815e31 hotfix/v0.28.1` exits 1 (R30).
  * R34's `git diff --quiet 19b91e6f hotfix/v0.28.1 -- schema/ internal/event/semantics_gen.go internal/wire/
    apps/mobile/lib/` exits 0.
  * The main tree is back on master, and its tree is clean.
  * The hook took the commit message from the cherry-pick: it is `e5bbbaee`'s, with git's `# Conflicts:` lines kept. It
    names neither R38 nor R39, and it says the commit adds MADR 0258, which the branch does not carry. It is not pushed.
    Whether it is rewritten before the push is the owner's call.
* **Not done; waiting for the owner.**
  * Step 7's `python3 scripts/prepush_guard.py` over the branch's commit.
  * Step 8, the push of `hotfix/v0.28.1`.
  * Step 9, the `workflow_dispatch` CI run (R33).
  * Step 10, the tag.
  * Step 11, the after scans of the published assets.
  * Step 12, master's changelog move.
* **Follow-ups.**
  * Master still has the bug R38 fixes: `scripts/wiregen.py:1487` names no encoding, so `make wiregen-check-go`
    fails on the Windows laptop. Master needs the same fix and test. It is not done here, because the branch is not
    merged (R37). *(2026-12-25: done on master. `run_formatter` now passes `encoding="utf-8"`, and master's
    `scripts/wiregen_test.py` gains `cp1252_host_run` and the two tests; both fail without the encoding and pass with
    it. `make test-scripts`, the two wiregen checks and the Windows laptop's `make ci-windows` (A5b and A5c PASS) exit
    0.)*
  * The branch's `CHANGELOG.md` heading reads `## [v0.28.1] - 2026-12-25`, a placeholder for the tag date. It must
    match the real tag date before the tag (R32), and master's step 12 uses the same date.
  * The branch's `CHANGELOG.md` entry links
    `docs/decisions/0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md`, which the branch does not carry (R31
    leaves the records out). The link resolves on master only, so it is dead in the branch's tree and in the v0.28.1
    source archive. The branch's macOS and Linux preflights (which run `check-records` and `markdownlint-docs`)
    passed with the link in place. Whether to keep it, point it at master's copy, or drop it is the owner's call
    before the tag.

### Phase 4, pass 2 (2026-12-25): R41, the two sibling pins folded into the one commit

Run on the owner's rulings **"Add the SDK/tui pins to v0.28.1"** and **"Fold into one commit (force-push)"** (MADR
Amendment E, row R41). R30 is unchanged.

**State before the pass.** `hotfix/v0.28.1` is `7cdb6a2c`, pushed. It is one commit on `19b91e6f` and changes 26 paths.
Its tree equals that of pass 1's `76f0c967`; only the message was rewritten. `workflow_dispatch` run 51803520018 on
`7cdb6a2c` concluded `failure`. Every Go, Flutter, APK and supervisor job passed, as did the build and five of the six
identity jobs. `Build self-update release / identity (mcrelay, darwin/arm64)` was `cancelled`, and publish was
skipped. That run is superseded: R33 needs a new dispatch on the new commit.

**Steps.**

1. `git switch hotfix/v0.28.1` (master clean, with this entry committed first).
2. `git reset --soft 19b91e6f`. The 26 paths stay staged, and the commit is rebuilt without `--amend`.
3. `go get github.com/maccavelli/go-llmprovider-sdk@v1.36.0 github.com/maccavelli/go-tui-lib/v2@v2.13.0` and `go mod
   tidy`. Then `git diff --quiet eff48732 -- go.mod go.sum` exits 0. `CHANGELOG.md`'s `## [v0.28.1]` gains `### Changed`
   above `### Fixed`, holding master's pins entry word for word.
4. Stage `go.mod`, `go.sum` and `CHANGELOG.md` by path; `git commit --no-edit`. The new commit's parent is `19b91e6f`,
   and `git rev-list --count 19b91e6f..HEAD` is 1.
5. Checks on the new commit:
   * the R31 comparison, amended for `eff48732`'s lines;
   * the R32 check, amended for the pins entry;
   * each of the two seen failing on planted copies;
   * R34's `git diff --quiet`;
   * `git merge-base --is-ancestor b1815e31 HEAD` exits 1;
   * `go mod tidy -diff` and `make vulncheck`;
   * scratch builds of both binaries, with `go version -m` and `govulncheck -mode=binary` (R35, after);
   * the three gates, one heavy run per host: `run-heavy -- make preflight` on this macOS machine, `run-on-host --host
     <Linux machine> --race --with-git -- make preflight`, and `run-on-host --host <Windows laptop> --with-git -- make
     ci-windows`.
6. `git switch master`. The owner then runs the force-push, leased on `7cdb6a2c`. Steps 8 to 12 of Phase 4 follow
   as written, on the new commit.

**Executed (2026-12-25).** The steps above were recorded in `92822209` before the switch. Logs and the comparison
scripts are in the session's scratch directory, written `<scratch>`.

* **Steps 1 to 4.** `git reset --soft 19b91e6f` left the 26 paths staged, and `git diff --cached --stat 7cdb6a2c` was
  empty. `go get` printed "upgraded github.com/maccavelli/go-llmprovider-sdk v1.35.2 => v1.36.0" and "upgraded
  github.com/maccavelli/go-tui-lib/v2 v2.12.1 => v2.13.0", and `go mod tidy` exited 0. `git diff --quiet eff48732 --
  go.mod go.sum` exits 0. `make pre-add-check` exited 0: "1126 file(s) clean (gofmt, golangci-lint, govulncheck)".
  The commit is **`a938bcb0`**, whose parent is `19b91e6f` (`git rev-list --count 19b91e6f..a938bcb0` prints 1). It
  changes 26 paths, +721 −364. The hook wrote the message from the staged diff, and it does not name R38's wiregen fix.
* **R31, amended (`compare_r31_e.py`).** "paths: e5bbbaee 25 (23 non-record), branch 26 (expected 26); lines compared
  for 22; 0 failure(s)". `go.mod` carries `e5bbbaee`'s 14 lines and `eff48732`'s 4, and `go.sum` 28 and 8, each in
  order. Seven plants are each caught with exit 1 and a FAIL line:
  * pass 1's four: an extra path, a wrong encoding, a lost test line, and an extra `.gitignore` line;
  * `7cdb6a2c`'s patch, which has no pins ("missing … go-llmprovider-sdk v1.36.0");
  * the llmprovider pin line lost;
  * an extra `go.sum` line.
* **R32, amended (`changelog_r32_e.py`).** 17 checks, 0 failures. Four plants are each caught with exit 1:
  `7cdb6a2c`'s file (no pins entry), the entry placed after `### Fixed`, the entry reworded, and the entry left
  under `[Unreleased]`.
* **R34.** `git diff --quiet 19b91e6f a938bcb0 -- schema/ internal/event/semantics_gen.go internal/wire/
  apps/mobile/lib/` exits 0.
* **R30.** `git merge-base --is-ancestor b1815e31 a938bcb0` exits 1, and neither 0258 record is in the tree.
* **Local checks.** `go mod tidy -diff` exited 0. `make vulncheck` exited 0 with "vulncheck: clear.".
* **R35, after.** Scratch builds of `mcremote` and `mcrelay` show `go1.27.5`, `golang.org/x/net v0.64.0` and
  `golang.org/x/crypto v0.60.0` in `go version -m`. `mcremote` also shows go-llmprovider-sdk v1.36.0 and go-tui-lib/v2
  v2.13.0. `govulncheck -mode=binary` of each exited 0 with "No vulnerabilities found.". Neither binary was run.
* **Disclosure guard.** `python3 scripts/prepush_guard.py hotfix/v0.28.1`, run on the branch, exited 0.
* **The three gates on `a938bcb0`.**

  | Host | Command | Result |
  | :--- | :--- | :--- |
  | This macOS machine | `run-heavy --timeout 5400 -- make preflight` | exit 0, "preflight passed", 486 s; 54 `ok` package lines, no FAIL; `flutter test` "+2199 ~3: All tests passed!" |
  | The Linux machine | `run-on-host --host <Linux machine> --race --with-git -- make preflight` | exit 0, "preflight passed", 994 s; `go test -race`, 54 `ok` lines, no FAIL, no `DATA RACE`; `flutter test` "+2202: All tests passed!" |
  | The Windows laptop | `run-on-host --host <Windows laptop> --with-git -- make ci-windows` | exit 0, "ci-windows-local: ALL SELECTED CHECKS PASSED"; A2, A3, A4, A5, A5b, A5c and A6 PASS; 54 `ok` lines, no FAIL |

* **Step 6.** The main tree is back on master. `hotfix/v0.28.1` is `a938bcb0` locally and `7cdb6a2c` on origin, one
  ahead and one behind.
* **Waiting for the owner.**
  * The force-push: `git push --force-with-lease=hotfix/v0.28.1:7cdb6a2cd69a7179d19c96c2497f839c26dcc53a origin
    hotfix/v0.28.1`.
  * Then Phase 4 steps 9 to 12 on `a938bcb0`: a new `workflow_dispatch` run (R33), the tag, the after scans, and
    master's changelog move, which now also takes the pins entry (R32).
  * The pass 1 follow-ups still open: the tag date in the `[v0.28.1]` heading, and the branch's dead link to the 0258
    MADR.

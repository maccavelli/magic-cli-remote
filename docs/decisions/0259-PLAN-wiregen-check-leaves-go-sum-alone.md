---
status: "complete"
date: 2026-12-24
associated-madr: "0259-MADR-wiregen-check-leaves-go-sum-alone.md"
---
# Implement: Keep wiregen.py --check from writing go.sum

Associated MADR: [0259-MADR-wiregen-check-leaves-go-sum-alone.md](0259-MADR-wiregen-check-leaves-go-sum-alone.md)

## Grounding Reference

The MADR above. Its cited lines are re-read at HEAD as step 1 before anything is built.

## Prerequisites

* The owner accepts the MADR, rules its open rows, and approves this plan.
* The owner says `proceed` or `do phase 1`.

## Goal

Land the decided rows of the MADR's state table, each with a test seen failing first. Open rows wait for the owner's ruling.

## Scope

Only the tool and its tests named in the MADR, and this repository's records index. Nothing else changes.

## Implementation Steps

1. Re-ground `module_download` at HEAD; add `check` awareness at its caller.
2. Write W1 and W2 tests first, red.
3. Implement.
4. Plant: drop the compare in a scratch copy and see W2 fail.

Exit criterion: no blocker, every decided row tested, plants caught.

## Verification

* `scripts/wiregen` tests exit 0.
* `python3 scripts/check_records.py --check-all` exits 0.

## Rollback

One commit per phase after the pre-add checks; revert the commit to roll back. No release or tag is involved.

## Completion Criteria

No blocker, every decided row tested, every plant caught, the repository's own gates exit 0, and each open row ruled and built or struck.

## Execution record

Pass 1, 2026-12-24 (owner: "Accept and build all 7 (Recommended)"; MADR accepted, no row open; the 0258-MADR R29 hold bars a release or tag, not a commit).

* Step 1, re-ground: `module_download` at `scripts/wiregen.py:1285` ran `go mod download -json` with no env and no go.sum check; its single caller is `prepare_import`, called from `main`. A probe on a scratch copy of go.mod and go.sum showed `GOFLAGS=-mod=readonly go mod download -json <module>` exits 0 and leaves go.sum byte-identical.
* Step 2, red: `CheckLeavesGoSumAlone` in `scripts/wiregen_test.py` (W1; W2 for an appended and a created go.sum; W3). Before the fix W1 and both W2 tests failed; W3 passes before and after, pinning generate mode.
* Step 3, fix: `module_download(..., check)` sets `GOFLAGS` to its existing value plus `-mod=readonly` in check mode, compares go.sum before and after, restores (or removes a created) file and raises GenError naming go.sum; `prepare_import` and `main` pass `args.check`. After: `python3 -B -m unittest scripts/wiregen_test.py` ran 186 tests, OK; `python3 scripts/wiregen.py --check --go` on the real tree compared 51 files, exit 0, go.sum untouched.
* Step 4, plants on a scratch copy of `scripts/`, each caught by the named test: compare dropped (both W2), restore dropped (W2 appended), unlink dropped (W2 created), readonly flag dropped (W1), flag applied in generate mode (W3).
* Not done: no release, tag or CHANGELOG entry (the hold; a script-only change).

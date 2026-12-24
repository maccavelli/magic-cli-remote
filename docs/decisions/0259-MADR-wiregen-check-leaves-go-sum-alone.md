---
status: "accepted"
date: 2026-12-24
decision-makers: owner
---
# Keep wiregen.py --check from writing go.sum

## Context and Problem Statement

The follow-up was filed under go-tui-lib, but `wiregen.py` lives here (`scripts/wiregen.py`, `module_download`, lines 1285-1304); go-tui-lib has no such script. `module_download` runs `go mod download -json` for the contract module; if go.sum lacked the module's hash, the `--check` run could write go.sum. It holds the hash today, so nothing is exposed now.

## Decision Drivers

* A silent wrong answer in a gate or tool is worse than a loud one.
* Each fix is small and needs a test seen failing first.
* Fleet records name no host, account or real path.

## Considered Options

* Run the download with `GOFLAGS=-mod=readonly` and compare go.sum before and after in check mode (recommended)
* Only compare go.sum before and after
* Leave as listed

## Decision Outcome

Chosen option: "Run the download with `GOFLAGS=-mod=readonly` and compare go.sum before and after in check mode", because set the flag and verify go.sum is unchanged; a changed go.sum in check mode is an error.

Accepted 2026-12-24 by the owner's ruling "Accept and build all 7 (Recommended)"; no row is open. The release hold (0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md R29, "Hold everything") forbids cutting a release or pushing a tag; this change is a script and a record, carries no release, and needs none.

### State table

| Row | Case | State | Outcome | Test |
| :--- | :--- | :--- | :--- | :--- |
| W1 | `--check`, go.sum complete | decided | no change, check proceeds | test with stub `run`: go.sum bytes identical |
| W2 | `--check`, download would write go.sum | decided | GenError naming go.sum; file restored | test with stub `run` that appends to go.sum |
| W3 | generate mode | decided | unchanged behaviour | existing generate tests stay green |

## Consequences

* Good, because each decided row has one test that fails on the unfixed tool.
* Bad, because an open row waits for the owner and its fix is not built until then.

# 0251 P10 delta review: the pass-3 fixes at `b1815e31`

Observed 2026-12-12, reviewing commit `b1815e31` at HEAD `e28b3283`. **This report decides nothing.** It records the
review of 0251's phase P10 after its third code-review pass, and the one finding that reached the owner. The owner's
ruling on that finding is quoted below.

Paths are repository-relative. `file:N` is a line and `file:N-M` a range.

Associated records:

- [0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](../decisions/0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
  (AD141 to AD147, row REL1);
- [0251-PLAN-an-optional-schema-standard-for-the-phone-wire.md](../decisions/0251-PLAN-an-optional-schema-standard-for-the-phone-wire.md);
- [0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md](../decisions/0258-MADR-move-to-go-1-27-5-and-the-x-modules-it-needs.md)
  (R26 and the 2026-12-12 amendment).

**Numbering.** This report takes 0251's number, the record it reviews. `python3 scripts/check_records.py --check-all`
accepts it (exit code in the hand-back).

## Verdict

**APPROVE. 0 Blocker, 0 Important, 3 Minor.**

## Each pass-3 item

Every item is FIXED, at the line and with the test named.

| Item | Decision | Fixed at | Test |
| --- | --- | --- | --- |
| K8f | AD144 | `commands.go:1660`, `foldKeyed` | `keyed_state_test.go:488` |
| SD5 | AD145 | `store.go:90`, `:108`, `:414` | `keyed_state_test.go:368-396` |
| SD6 | AD145 | `store.go:457-458` | `keyed_state_test.go:455` |
| FG3 | AD146 | `fold_gen.go:19`, with vector 7 | `state_test.go:45`, `:64`, `:263`; `wire_fold_vectors_test.dart:21`, `:25` |
| FG4 | AD146 | `fold_gen.go:21`, with vector 8 | `state_test.go:351` |
| SD7 | AD147 | `store.go:415-424` | `keyed_state_test.go:414-429` |
| CHANGELOG | | the P10 entry is un-commented | none (a text change) |

## Item 2: the empty backup is reused

A 0-byte backup is renamed over, and a backup with content never is. The race between the size check and the rename
is closed in-process, because `moveAside` runs only under `s.mu`. Symlinks are safe.

## Minors

- **M1.** The rename-failure arm at `store.go:419-420` is untested. Fix: one case in `TestEmptyBackupNameIsReused`
  using the `rename` seam.
- **M2.** `keyed_state_test.go:491` cannot fail for its stated reason. The NaN marshal failure at `commands.go:1663`
  rereads the earlier save, so K8f rests on K8e's test.
- **M3.** The plant table's line numbers are stale. K8f is cited at `:455` and is at `:489`; SD6 is cited at `:421`
  and is at `:455`.

## Follow-ups

M1, M2 and M3 are follow-ups of 0251 P10, not new work. Each closes inside 0251's P10 record when the owner next
amends it.

The CHANGELOG wording needs a follow-up too. The state entry under `## [Unreleased]` says "A name already taken is
never overwritten". That no longer holds for a 0-byte name, which AD147 renames over. The entry is corrected before
the release that carries it.

## The release-rule conflict, and the owner's ruling

This review noticed that tagging `v0.29.0` from master would break 0251's AD141 (the same record, row REL1): no
release is cut from P10's commit until the release that carries 0251's last schema-changing phase and 0257's P2 and
P3. 0258's R26 had numbered `v0.29.0` "because it ships the 0251 P10 work".

The owner chose among three options: a v0.28.1 hotfix off v0.28.0; superseding AD141 and tagging v0.29.0; or holding
everything. The ruling of 2026-12-12, quoted exactly: **"Hold everything"**.

No release is cut until the release that AD141 and row REL1 allow. The installed binaries stay at v0.28.0, built with
go1.27.4, until then. The owner accepts the exposure to GO-2026-7037, -7038, -7039, -7049, -7051 and -7052 for that
period. 0258's amendment of 2026-12-12 and its PLAN's deviation entry record the consequence.

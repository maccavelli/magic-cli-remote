---
status: proposed
date: 2026-12-05
associated-madr: "0256-MADR-send-a-directed-release-only-to-its-target.md"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Implement sending a directed release only to its target

Associated MADR: [0256-MADR-send-a-directed-release-only-to-its-target.md](0256-MADR-send-a-directed-release-only-to-its-target.md)

**Approved 2026-12-05.** The owner's ruling, quoted exactly: **"Approve; build now (Recommended)"**. Option text:
"Closes an access-control gap in today's code." OD1 is ruled too (MADR Amendment A, D7), so DR16 and DR18 are in P1.
The MADR is `accepted`. This plan becomes `in-progress` when P1 starts.

## Goal

Every path that decides who sees or acts on a session reads `visibleTo`. A directed release reaches only its target,
an open release reaches every device, a non-target is refused, and a first touch of a released session is a claim.
Every decided row of the MADR is tested and its plant caught.

## Scope

**In.** `internal/session/manager.go` (`Audience`, `authorize` in both branches, `PendingAsks`, the first-touch
claim); `internal/ws/server.go` (`BroadcastEvent`, `resumedFor`); `internal/ws/codex_execution.go`
(`BroadcastCodexTerminalOutput`); `ws.Server.DisconnectDevices` (`internal/ws/server.go:444`),
`internal/daemon/daemon.go` (the start-up sweep) and `OpenReleasesNaming` in the session manager (D7); their tests; `docs/guides/protocol-v1.md` (the handoff section, `:987-1010`);
`CHANGELOG.md`; these two records.

**Out.** DR15 (no revoke or expiry), and ~~DR16 until OD1 is ruled~~ *(2026-12-05: ruled; DR16 and DR18 are in)*.
Sessions owned by a revoked device (D7). The retirement of pre-ownership records (DR14),
which belongs to the separate record that 0251 AD122 names. The phone: it already drops a released session from its
view, and receives nothing new.

**Depends on.** Nothing open: the pair is approved and OD1 is ruled. It is built before 0251's P9 (the ruling, quoted
in the MADR).

## Implementation Steps

One phase, P1, in the frame 0251's PLAN uses.

1. **Re-ground** every line the MADR cites at the base. Count the `Authorize(…, true)` calls again; the MADR says
   twenty-two (twenty-one in `manager.go`, one in `execution.go`).
2. **Red.** Each new test fails at the base on its assertion. DR1, DR3, DR4, DR5, DR6, DR7 and DR8 fail today: they
   are the leak and the theft. DR2, DR9, DR10, DR13 and DR14 pass at the base; they pin behaviour that must not change,
   and take their red from their plants.
3. **Build.**
   * `Manager.Audience(sessionID) (owner, pending string, state OwnerState)`, from the live entry or the stored
     record. `OwnerState` and `OwnerOf` either call it or go, whichever leaves no second reader of ownership.
   * `BroadcastEvent`, `BroadcastCodexTerminalOutput` and `resumedFor` choose recipients with `visibleTo`.
   * `PendingAsks` filters with `visibleTo`.
   * `authorize` refuses a device that `visibleTo` refuses (a non-empty device id only, D5), in both branches. A
     claim on a record with a `HandoffNonce` does what `Claim` does (D3); a record without one keeps the plain stamp.
   * `Manager.OpenReleasesNaming(deviceIDs)` (D7), called from `ws.Server.DisconnectDevices`; and, at start in
     `internal/daemon`, a sweep that opens every directed release whose target is not in the auth store.
4. **Plants**, one per row, as the MADR's state table gives them, on a scratch clone with go-shared's
   `scripts/plant.py`. Each is caught only by its own row's test. DR10's has none (unchanged behaviour).
5. **Docs.** `protocol-v1.md`'s handoff section: a directed release's broadcasts reach its target only, an open
   release's reach every device, the releasing device gets none after a directed release, and a non-target's request
   is answered `session_forbidden`. `CHANGELOG.md`: the leak and the first-touch theft are fixed.
6. **Gates.**

## Verification

* `go test -count=1 -run 'TestDirectedReleaseEventsReachTargetOnly|TestOpenReleaseEventsReachEveryDevice|TestDirectedReleaseTerminalOutputTargetOnly|TestResumeWindowsFollowAudience|TestClaimedSessionEventsReachOwnerOnly|TestNoEventToNonTargetAfterRelease|TestRevokeOpensDirectedReleases' ./internal/ws/`,
  exit 0.
* `go test -count=1 -run TestStartOpensReleasesToMissingDevices ./internal/daemon/ ./internal/session/`, exit 0 (DR18;
  the test lives with the start-up wiring).
* `go test -count=1 -run 'TestPendingAsksFollowAudience|TestNonTargetReadsForbidden|TestNonTargetCannotClaimByFirstTouch|TestFirstTouchOfAReleaseIsAClaim|TestStoredDirectedReleaseRefusesNonTarget|TestEmptyDeviceIDKeepsAccess|TestPreOwnershipRecordUnchanged' ./internal/session/`,
  exit 0.
* `make pre-add-check FILES="<the phase's .go files>"`; `go build ./...`, `go vet ./...` and `make vet-tags`.
* `~/.agents/skills/available-dev-hosts/scripts/run-heavy -- go test -count=1 ./...`, exit 0.
* `~/.agents/skills/available-dev-hosts/scripts/run-on-host --need linux --race -- go test -race ./...`, exit 0 and
  not a fallback to this Mac (DR11's test means something only under `-race`).
* `make check-records`; `npx --yes markdownlint-cli2@0.24.0 --no-globs docs/decisions/0256-*.md`, "Linting: 2 files",
  0 issues.
* Each row's plant caught by its own test, with the failing line quoted in the execution record.
* One `code-reviewer` pass.

Every command's exit code is captured to a file in `<scratch>/0256-p1/` before anything reads its output. Stage
nothing: the coordinator stages, and the owner commits.

## Rollout and Rollback

The daemon alone changes, so no phone or relay release is needed. A device that was reading a directed release it is
not the target of loses that access at once, which is the fix. Rollback is a revert of the phase's commit. No stored
record changes shape, except that a claim by first touch clears `pending_handoff_to` and `handoff_nonce`, as
`session.claim` already does.

## Execution record

None yet. P1 is approved and ready to build (2026-12-05).

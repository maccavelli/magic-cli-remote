---
status: accepted
date: 2026-12-05
decision-makers: Project Owner
consulted: "0078-MADR-session-handoff-and-receipt-surfacing.md (D1 to D4, §5.1, §5.2), read in full where cited; 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md Amendment AE (AD122) and its PLAN's deviation entry that found the leak; this repository at e50f0566 (master), read-only"
informed: "the cross-repository coordinator, which relayed the owner's ruling"
---
<!-- markdownlint-disable MD004 MD013 MD024 MD060 -->

# Send a directed release only to its target

Plan: [0256-PLAN-send-a-directed-release-only-to-its-target.md](0256-PLAN-send-a-directed-release-only-to-its-target.md).

**Accepted 2026-12-05 (Amendment A).** The owner ruled OD1 and approved the plan. DR16 is decided; Amendment A, at
the end, records both rulings.

## Context and Problem Statement

[0078-MADR-session-handoff-and-receipt-surfacing.md](0078-MADR-session-handoff-and-receipt-surfacing.md) D2 says
that a release with a target "scopes visibility+claim to that device only". Listing honours that. Every other path
treats a directed release as an open one.

The owner's ruling, as the coordinator relayed it on 2026-12-05, quoted exactly with its option text:
**"Now, as its own small record ahead of 0251's remaining phases (Recommended)"**. Option text: "Don't wait for the
retirement record." It follows the F3 ruling recorded in
[0251-MADR-an-optional-schema-standard-for-the-phone-wire.md](0251-MADR-an-optional-schema-standard-for-the-phone-wire.md)
(Amendment AF), whose decided outcome for this leak is: a directed release's events go to its target only, and an
open release still goes to every device.

### What the tree does [observed at `e50f0566`]

* **The rule.** `visibleTo(owner, pendingHandoffTo, deviceID)` (`internal/session/manager.go:2044-2052`) gives an
  owned session to its owner, a directed release to its target, and an open release to every device. Only
  `ListSnapshot` and `ListFor` call it (`manager.go:2620`, `:2644`), and both skip it for an empty device id.
* **Live events.** `BroadcastEvent` reads the owner only (`internal/ws/server.go:361`, `OwnerState`) and sends an
  unowned session's events to every authed device (`:375`).
* **Codex terminal output.** `BroadcastCodexTerminalOutput` reads the owner only (`internal/ws/codex_execution.go:355`)
  and sends an unowned session's output to every device with the Codex surface (`:369-374`).
* **Resume.** `resumedFor` reads the owner only (`internal/ws/server.go:1266-1267`), so a non-target's resume gets the
  session's retained-seq window.
* **Pending asks.** `PendingAsks` keeps every unowned session's asks for every device (`manager.go:1913`).
* **Access.** `authorize` (`manager.go:2081-2148`) never reads `PendingHandoffTo`. For an empty owner it returns nil
  to any device on a read (claim false), and on a claim it stamps the caller as owner (`:2087-2104`; the disk branch,
  `:2128-2139`). So a non-target device can read a directed release's history (`HistoryFor`, `HistoryPageFor`,
  `HistoryPageBeforeFor`, `:2445`, `:2549`, `:2560`), its tool output (`tooloutput.go:19`), its model catalog
  (`:2980`) and its Codex execution and global reads (`codex_execution.go:148`, `codex_handlers.go:427`). And any
  operation that claims on first touch (`Prompt` `:2741`, `SetMode` `:2834`, `Cancel` `:2997`, `RespondPermission`
  `:3009`, and eighteen more `Authorize(…, true)` calls) makes the non-target the owner, around `Claim`'s target check
  (`:2236`). That breaks 0078's requirement 2, "No silent theft", as well as D2.
* **A first touch is not a claim.** When the target, or any device on an open release, takes a released session by
  first touch, `authorize` stamps the owner but leaves `PendingHandoffTo` and `HandoffNonce` set and fires no claim
  receipt. `Claim` clears both (`:2243-2244`, `:2257-2259`) and fires the receipt (`:2266-2268`, 0078 D4).
* **No revoke and no expiry.** Neither 0078 nor the code ends a directed release other than by its target's claim or
  the session's deletion. Revoking a device (`internal/auth/store.go:479`) touches no session.
* **The guide.** `docs/guides/protocol-v1.md:992-998` says the releasing device gets no broadcast after a release. That
  holds for neither kind today, and holds only for a directed release after this record.

## Decision Drivers

* 0078 D2 and D3, and its requirement 2, "No silent theft".
* The owner's ruling above: now, before 0251's remaining phases.
* One rule. Every path that decides who may see or act on a session reads the same predicate.

## Considered Options

* One audience rule: every fan-out and `authorize` read `visibleTo`, and a first touch of a released session runs
  `Claim`.
* Fix the two event fan-outs only.
* Gate a directed release in the WebSocket layer, leaving `authorize` as it is.

## Decision Outcome

Chosen option: "One audience rule", because it closes the event leak the ruling names, and the theft through
`authorize` that comes from the same unread field, in one place that 0078 D2 and D3 already decide.

### The decisions

* **D1. One predicate.** `visibleTo` decides every session's audience. `Manager` exposes the owner and the pending
  target together (`Audience(sessionID)`, with `OwnerState`'s reasons for a miss), and `BroadcastEvent`,
  `BroadcastCodexTerminalOutput`, `resumedFor` and `PendingAsks` use it. A directed release reaches its target only,
  an open release reaches every device, and an owned session reaches its owner.
* **D2. Access follows the predicate.** `authorize`, live and disk branches, refuses a device that `visibleTo`
  refuses, with the refusal an owned session gives a non-owner (`ErrForbidden`, `session_forbidden` on the wire). A
  read succeeds for a device that may see the session, and changes nothing.
* **D3. A first touch of a released session is a claim.** When `authorize` would stamp an owner on a session that
  carries a `HandoffNonce`, it does what `Claim` does, in the live and the disk branch alike: the owner is set,
  `PendingHandoffTo` and `HandoffNonce` are cleared, the record is persisted, and the claim receipt fires when receipts and handoffs are enabled (0078 D3, D4).
  A record without a nonce (written before ownership, `55c5a7ec`) keeps today's plain stamp. Its retirement is the
  separate record that 0251 AD122 names.
* **D4. Ordering.** An event's audience is read when it is broadcast. A frame broadcast before `Release` returns may
  still reach the previous owner, as a frame broadcast before any ownership change may today. No frame broadcast
  after `Release` returns reaches a device other than the target.
* **D5. No device id.** A caller with an empty device id (a daemon-internal path) keeps today's access, as `ListFor`
  does.
* **D6. The guide.** `protocol-v1.md`'s handoff section says who receives broadcasts for each kind of release, and
  that a non-target is refused.

### State table

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| DR1 | A live event of a directed release | Sent to the target only; not to the releasing device or any other | `TestDirectedReleaseEventsReachTargetOnly` (new, `internal/ws`) | `BroadcastEvent` reads the owner only again | decided |
| DR2 | A live event of an open release | Sent to every authed device, the releasing device included | `TestOpenReleaseEventsReachEveryDevice` (new) | send an open release's events to nobody | decided |
| DR3 | Codex terminal output of a directed release | Sent to the target only, when it has the Codex surface | `TestDirectedReleaseTerminalOutputTargetOnly` (new) | `BroadcastCodexTerminalOutput` reads the owner only again | decided |
| DR4 | A resume by a non-target, and by the target | The non-target gets no window for the session; the target gets its window | `TestResumeWindowsFollowAudience` (new) | `resumedFor` reads the owner only again | decided |
| DR5 | `session.pending_asks` with an ask pending on a directed release | Listed for the target only | `TestPendingAsksFollowAudience` (new, `internal/session`) | `PendingAsks` keeps every unowned session again | decided |
| DR6 | A non-target's read of a directed release: history pages, tool output, model catalog, Codex execution and global reads | `ErrForbidden` (`session_forbidden`), as for an owned session's non-owner | `TestNonTargetReadsForbidden` (new, one case per read) | `authorize` returns nil for any empty owner again | decided |
| DR7 | A non-target's operation that claims on first touch (`Prompt`, `SetMode`, `Cancel`, `RespondPermission`, and the rest) | `ErrForbidden`; the owner, `PendingHandoffTo` and `HandoffNonce` unchanged | `TestNonTargetCannotClaimByFirstTouch` (new) | drop the target check from the first-touch path | decided |
| DR8 | The target's first touch of a directed release, or any device's first touch of an open release | A claim (D3): owner set, `PendingHandoffTo` and `HandoffNonce` cleared, persisted, claim receipt fired when enabled | `TestFirstTouchOfAReleaseIsAClaim` (new; receipts on and off) | stamp the owner without clearing `PendingHandoffTo` | decided |
| DR9 | The target's `session.claim` | Owner set; every later event reaches the new owner only | `TestClaimedSessionEventsReachOwnerOnly` (new) | keep `PendingHandoffTo` after the claim | decided |
| DR10 | A non-target's `session.claim` | `session_forbidden`, as today | existing `Claim` tests (`manager.go:2236`) | none: unchanged behaviour | decided |
| DR11 | An event broadcast during and after `Release` (D4) | No event broadcast after `Release` returns reaches a non-target | `TestNoEventToNonTargetAfterRelease` (new; release, then broadcast, under `-race`) | cache the audience per session in `ws.Server` | decided |
| DR12 | A directed release that is not live (a stored record) | DR6 and DR7 hold in `authorize`'s disk branch | `TestStoredDirectedReleaseRefusesNonTarget` (new) | skip the check in the disk branch | decided |
| DR13 | A caller with an empty device id | Today's access (D5) | `TestEmptyDeviceIDKeepsAccess` (new) | refuse an empty device id | decided |
| DR14 | A record with no owner and no `HandoffNonce` (written before ownership) | Unchanged: any device sees it, and a first touch stamps the owner | `TestPreOwnershipRecordUnchanged` (new) | treat it as a directed release | decided |
| DR15 | Revoking or expiring a directed release | Out of scope: 0078 defines neither, and this record adds neither. A directed release ends only by its target's claim or the session's deletion | none | none | out of scope |
| DR16 | A directed release whose target is revoked, or never claims | ~~**open: OD1**~~ *(2026-12-05, Amendment A: decided, row DR16 below.)* | per OD1 | per OD1 | ~~open~~ decided |
| DR17 | The handoff section of `protocol-v1.md` (D6) | States each kind's audience and the refusal of a non-target | docs row; `TestErrorCodesAreDocumented` (existing) | none | decided |

Rows: 17 (DR1 to DR17). Open: DR16. *(2026-12-05, Amendment A: DR16 decided, DR18 added; the count is in
Amendment A.)*

### Consequences

* Good, because a directed release's transcript, asks and terminal output reach only the device the owner named.
* Good, because a non-target can no longer take a directed release by prompting it.
* Good, because a claim by first touch now clears the release and writes its receipt, as `session.claim` does.
* Bad, because a device that read an open release and then sees it narrowed to a target loses access mid-session. That
  is what D2 asks.
* ~~Neutral, because the stranded release (DR16) is not solved here until OD1 is ruled.~~ *(2026-12-05, Amendment A:
  ruled; revoking the target opens the release, D7.)*

### Confirmation

The PLAN's gates: the pre-add wrapper, `go test ./...` through `run-heavy`, `go test -race ./...` through
`run-on-host --need linux --race`, `make check-records`, markdownlint over this pair, and each row's plant caught by
its own test.

## Pros and Cons of the Options

### One audience rule (chosen)

* Good, because one predicate cannot drift between listing, fan-out and access.
* Good, because the theft through `authorize` closes with the leak.
* Bad, because `authorize`, the most-called check in the session manager, changes.

### The two event fan-outs only

* Good, because it is the smallest change.
* Bad, because history, asks, the resume window and first-touch theft stay open for a non-target.

### A gate in the WebSocket layer

* Good, because `internal/session` does not change.
* Bad, because the session manager's own check stays wrong, and every new WebSocket handler must remember the gate.

## More Information

### Decisions needed

* *(2026-12-05, Amendment A: ruled, option 1.)* **OD1. A directed release whose target never claims** (the target
  device is revoked, lost or replaced). Today the
  session is then reachable by no paired device. That is also true today of a session owned by a revoked device. Three
  options, the recommended one first:
  1. Revoking a device turns every directed release that names it into an open release: `PendingHandoffTo` is
     cleared and persisted, and one log line names the session. Cost: a hook from device revocation
     (`internal/auth/store.go:479`) into the session manager; sessions owned by the revoked device stay as they are.
  2. A new verb lets the releasing device cancel its directed release and own the session again. Cost: a new verb, a
     persisted `released_by` field, a receipt kind, and phone UI.
  3. Leave it. Cost: a release to a lost device strands the session, as an owned session of a revoked device is
     stranded today.

### Amendment A, 2026-12-05: OD1 ruled, and the plan approved

The owner's rulings, as the coordinator relayed them on 2026-12-05, quoted exactly with their option text:

* OD1: **"Revoking a device turns every directed release naming it into an open release (Recommended)"**. Option
  text: "Nothing gets stranded; a small hook from device revocation into the session manager."
* The plan: **"Approve; build now (Recommended)"**. Option text: "Closes an access-control gap in today's code."

This record is `accepted`.

* **D7. Revocation opens the releases that name the device.**
  * The daemon hears of every revocation through `ws.Server.DisconnectDevices` (`internal/ws/server.go:444`). The CLI's
    `pair revoke` and `pair prune` reach it over the admin socket (`internal/cli/pair.go:297`, `:337`;
    `internal/admin/admin.go:215-228`), and a re-pair's revocation of its twin rows calls it directly
    (`internal/ws/server.go:1356-1365`).
  * There, a new session-manager method, `OpenReleasesNaming(deviceIDs)`, clears `PendingHandoffTo` on every directed
    release that names one of the ids. It persists each record before changing the live entry, as `Release` does, and
    logs one line per session. `HandoffNonce` stays, so a later claim still links to the release receipt (0078 D4).
  * A revocation made while the daemon is down only removes the device row (`internal/auth/store.go:479`; the CLI
    warns, `pair.go:356-359`). So at start, once the session store and the auth store are open
    (`internal/daemon/daemon.go:319`), the daemon opens every directed release whose target is not a device in the auth
    store.
  * From then on the release is open: every device sees it and receives its events (DR2), and any device may claim it
    (DR8).
  * A session owned by a revoked device is unchanged. That case is outside this record.

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| W1 | The two rulings above, quoted | D7; this record accepted and its plan approved | DR16, DR18 | theirs | decided |
| DR16 | *(amended, D7)* A running daemon hears that a directed release's target is revoked (`pair revoke`, `pair prune`, or a re-pair's twin revocation) | The release becomes open: `PendingHandoffTo` is cleared and persisted, `HandoffNonce` is kept, and one log line names the session; every device then sees it and gets its events | `TestRevokeOpensDirectedReleases` (new, `internal/ws`; one case each through `DisconnectDevices` and a re-pair) | `DisconnectDevices` does not call the session manager | decided |
| DR18 | The daemon starts with a directed release whose target is not in the auth store | The release becomes open, as DR16 | `TestStartOpensReleasesToMissingDevices` (new, `internal/daemon` or `internal/session`, whichever holds the start-up wiring) | skip the start-up sweep | decided |

Rows now: 19 (DR1 to DR18 and W1; DR16 amended in place), by `scripts/count_record_rows.py`. Open: none.

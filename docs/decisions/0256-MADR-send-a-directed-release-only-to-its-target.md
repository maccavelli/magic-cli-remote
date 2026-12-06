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
the end, records both rulings. **Amendment B (2026-12-05)** adds D8 (`session.create` follows the predicate) and D9
(the release sweeps fail closed), rows W2 and DR19 to DR24. **Amendment C (2026-12-05)** adds D10 (test-only seams
for the concurrency guards) and D11 (`agent_sessions.list` follows the predicate), rows W3 and DR25 to DR38.
**Amendment D (2026-12-05)** records three review findings on pass 3 as rows W4 and DR39 to DR41. DR41 is open (OD2),
so the record is `proposed` again until it is ruled. Every decision above it stands as built. *(2026-12-05: OD2 ruled;
D12, rows W5 and DR42; the record is `accepted` again.)*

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

### Amendment B, 2026-12-05: `session.create` on a released session, and two error paths

P1's review found a path the survey above left out. `create` checks only the owner: the live check
(`internal/session/manager.go:1186`) and the stored check (`:1221`) both pass a session whose owner is empty. A
device that is not a directed release's target can send `session.create` with the session's id
(`internal/ws/server.go:1630`, `LocalSessionID: p.SessionID`). It can also send an `agent_session_id` that the
adoption step resolves to that session (`manager.go:1135-1150`). Either way the device becomes the owner, and the
transcript is reloaded for it (`:1355`). When the target resumes this way, the new record has no target and no
nonce, but no claim receipt fires. P1 also built two error paths that no row decided.

The owner's rulings, as the coordinator relayed them on 2026-12-05, quoted exactly with their option text:

* **"Refuse any device the visibility rule refuses, in both create checks and agent-session adoption; the target's
  resume counts as a claim (Recommended)"**. Option text: "Closes the hole consistently; small amendment, new rows,
  tests and breaks."
* **"Record them as rows, fail-closed as built (Recommended)"**. Option text: "Nothing opens on bad data; warnings
  say why."

* **D8. `create` follows the predicate.**
  * Both of `create`'s checks refuse a caller with a device id that `VisibleTo` refuses, live and stored, with
    `ErrForbidden` (`session_forbidden` on the wire), as an owned session's non-owner is refused today. Nothing
    changes: a live session is not closed, and no record is written.
  * The adoption step only resolves an id, so the same two checks cover a session found by `agent_session_id`.
  * A caller let in to a released session (the target of a directed release, or any device for an open release)
    claims it, as D3 does. The new record names the caller as owner and carries no target and no nonce, and the
    claim receipt fires with the release's nonce when receipts and handoffs are on.
  * A caller with no device id keeps today's behaviour (D5): it is let in, and no receipt fires.
* **D9. The release sweeps fail closed.**
  * At start, a device list that cannot be read opens nothing, and one warning says so.
  * A session store that cannot be listed still opens the live releases the sweep finds. The stored records it could
    not list stay directed, and one warning says so.

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| W2 | The two rulings above, quoted | D8 and D9 | DR19 to DR24 | theirs | decided |
| DR19 | A non-target's `session.create` naming a live directed release | `ErrForbidden`; the session stays live, and its owner, target and nonce are unchanged | `TestCreateRefusesNonTargetOfLiveRelease` (new, `internal/session`) | the live check reads the owner only again | decided |
| DR20 | A non-target's `session.create` naming a stored directed release | `ErrForbidden`; the record is unchanged | `TestCreateRefusesNonTargetOfStoredRelease` (new) | the stored check reads the owner only again | decided |
| DR21 | A non-target's `session.create` with an `agent_session_id` that resolves to a directed release, live or stored | `ErrForbidden`, as DR19 and DR20 | `TestAdoptionRefusesNonTarget` (new) | skip the checks for an adopted id | decided |
| DR22 | `session.create` naming a released session, from its target (a directed release, live or stored) or any device (an open release) | A claim: the caller owns it, the target and nonce are cleared and persisted, and the claim receipt fires when enabled (receipts on and off) | `TestResumeOfAReleaseIsAClaim` (new) | `create` fires no claim receipt | decided |
| DR23 | The daemon starts and cannot read the device list | No release is opened; one warning | `TestStartOpensReleasesToMissingDevices` ("without the device list") | go on with an empty device list | decided |
| DR24 | The session store cannot be listed when releases are opened | The live releases are opened; the unlisted stored records stay directed; one warning | `TestRevokeOpensDirectedReleases` ("records not listable") | open nothing when the listing fails | decided |

Rows now: 26 (DR1 to DR24, W1 and W2), by `scripts/count_record_rows.py`. Open: none.

### Amendment C, 2026-12-05: race seams for the concurrency guards, and `agent_sessions.list`

P1's pass-2 branch audit left ten breaks uncaught (the PLAN's pass-2 entry). Six were concurrency guards that only a
concurrent change can tell apart. A read-only check in the same pass found that `agent_sessions.list`
(`handleAgentSessionsList`, `internal/ws/server.go:3128`) ignores the device id. It returns every provider-native
session's id, cwd, title and preview to every device, directed releases included.

The owner's rulings, as the coordinator relayed them on 2026-12-05, quoted exactly with their option text where it
was relayed:

* On the ten uncaught breaks: **"Build a race-injection hook for the six concurrency guards"**. Option text: "A larger
  change."
* On the list: **"Fix it now as a 0256 amendment before committing (Recommended)"**. Option text: "Same rule (only
  visible sessions listed); one more small pass and gate round."
* On b51, which no seam can reach (below): **"Keep the guard as defence in depth; record b51 as reachable by no path,
  citing the lock invariant (Recommended)"**. No option text was relayed.
* On the list's rule: **"Show only sessions this device may see, as you ruled; add a CHANGELOG line
  (Recommended)"**. No option text was relayed.

* **D10. Test-only seams for the concurrency guards.**
  * Two package-level hooks in `internal/session`, each an `atomic.Pointer` to a function, as `afterHistorySnapshotHook`
    already is.
    * `beforeAutoCloseHook(id)` runs in `autoClose` just before `closeMatching`. At that point the entry is dying but
      still registered, and the pump has persisted its meta.
    * `releaseCandidatesHook()` runs in `openReleases` after the candidates are chosen and before any per-session lock
      is taken.
  * Both are nil in production, so each costs one atomic load. They add no exported API and are set only from
    internal test files.
  * b50's test needs no hook: it holds the per-session lock itself.
* **D11. `agent_sessions.list` follows the predicate.**
  * The handler passes the provider's list through a session-manager method, `VisibleAgentSessions`.
  * Each native session is matched to a daemon session the way adoption matches one: a live entry by agent session
    id, then a stored record by its agent session id, then by its aliases (`internal/session/store.go:153`).
  * A matched session is listed only when `VisibleTo` lets the device see it, read from the live entry or else the
    stored record, as `Audience` reads it.
  * A native session that no daemon session represents is listed, as today.
  * A caller with no device id gets the provider's whole list (D5, DR13).
  * When the session store cannot be listed, the request is answered `agent_sessions_list_failed`, and one warning
    says why. A stored record whose meta cannot be read is skipped by the listing, as adoption skips it; that is the
    pre-existing follow-up in the PLAN.

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| W3 | The four rulings above, quoted, and the re-check below | D10 and D11; DR25 to DR38; b51 recorded below | DR25 to DR38 | theirs | decided |
| DR25 | A directed release's target is revoked while its session is dying: the provider disconnected, and the auto-close has not run | The release opens in the dying entry's meta as well as on disk, so the close's final write keeps it open: the record ends with no target and the nonce kept | `TestOpenReleaseOfADyingSession` (new, `internal/session`, through `beforeAutoCloseHook`) | `openRelease` treats a dying entry as not live (b29) | decided |
| DR26 | Between the sweep's choice of candidates and its per-session lock, the target claims a live candidate and releases it to another device | Not opened: the sweep checks again under the lock. The release stays directed to the other device, live and stored, and the sweep opens 0 | `TestOpenReleaseRechecksALiveSessionUnderItsLock` (new, through `releaseCandidatesHook`) | drop the live check under the lock (b30) | decided |
| DR27 | In that window, the target claims a stored candidate by first touch | Not opened: the record stays the target's, and the sweep opens 0 | `TestOpenReleaseRechecksAStoredRecordUnderItsLock` (new, through `releaseCandidatesHook`) | drop the stored check under the lock (b34) | decided |
| DR28 | With no session store, a live candidate is closed in that window | Skipped: nothing is read from a store that is not there, and the sweep opens 0 | `TestOpenReleaseOfAClosedSessionWithNoStore` (new, through `releaseCandidatesHook`) | fall through to the store when there is none (b37) | decided |
| DR29 | A sweep runs while a create holds the per-session lock of a stored session that is not a directed release | The sweep does not wait on that lock, and still opens the release that qualifies | `TestOpenReleasesDoNotWaitOnUnrelatedLocks` (new; holds the lock itself) | every stored record is a candidate (b50) | decided |
| DR30 | `agent_sessions.list` from a device that is not a directed release's target, the releasing device included, with the release's native session in the provider's list: live, stored, or matched by an alias | Not listed. When two stored records carry the agent session id, the first in the store's listing decides, as adoption resolves it | `TestAgentSessionsListFollowsAudience` (new, `internal/ws`); `TestAgentSessionsListResolvesAsAdoptionDoes` (new, `internal/session`) | the filter ignores the pending target | decided |
| DR31 | The list from a directed release's target; from any device, for an open release; from the owner, for its own session; and a native session that no daemon session of its own provider represents, including one whose agent session id another provider's session also carries, and every native session on a server built with no session manager | Listed, as today | `TestAgentSessionsListFollowsAudience`; `TestAgentSessionsListMatchesWithinTheProvider` (new, `internal/session`); `TestWSAgentSessionsListIsDirectAndMetadataOnly` (existing, no session manager) | a native session with no daemon session is dropped | decided |
| DR32 | The list from a device that does not own a session another device owns | Not listed (`VisibleTo`) | `TestAgentSessionsListFollowsAudience` | only directed releases are filtered | decided |
| DR33 | `VisibleAgentSessions` with no device id | The provider's whole list (D5, DR13) | `TestAgentSessionsListEmptyDeviceUnfiltered` (new, `internal/session`) | filter an empty device id too | decided |
| DR34 | The list when the session store cannot be listed | `agent_sessions_list_failed`, no sessions, one warning | `TestAgentSessionsListFailsClosed` (new, `internal/ws`) | go on with the live sessions only | decided |
| DR35 | A resume naming a session whose transcript is on disk with no readable record (`meta.json` missing or corrupt) | No window for it: its owner is unknown, so it is not a session the device may see | `TestResumeSkipsAnOrphanTranscript` (new, `internal/ws`) | `resumedFor` drops its state check (b42) | decided |
| DR36 | `PendingAsks` asked while a session is dying (its provider disconnected, its auto-close not yet run), with an ask open | Its asks are not listed | `TestPendingAsksSkipADyingSession` (new, `internal/session`) | `PendingAsks` lists a dying entry's asks (b06) | decided |
| DR37 | The target's `session.create` naming a live directed release whose stored record is stale and still names the releasing owner, as a late debounced flush can leave it | Let in: the live entry decides, and the target owns the session | `TestCreateOfALiveReleaseIgnoresAStaleRecord` (new, `internal/ws`) | the stored check also runs when a live session is replaced (b54) | decided |
| DR38 | A revocation reaches `DisconnectDevices` on a server built with no session manager (`ws.New` sets none by default) | The devices are disconnected and no release sweep runs; no panic | `TestDisconnectDevicesWithoutSessionManager` (new, `internal/ws`) | the sweep runs with no session manager (b44) | decided |

Rows now: 41 (DR1 to DR38, W1 to W3), by `scripts/count_record_rows.py`. Open: none.

**The audit breaks that no test catches.**

* **b51**, `cur == e` on `openRelease`'s re-lookup (`internal/session/manager.go`), is reached by no path. It is kept
  as defence in depth, per the ruling above.
  * `openRelease` holds `lockCreate(id)` from its snapshot of the entry to its re-lookup.
  * The only line that registers an entry is in `create`. It runs under `lockCreate(opts.LocalSessionID)`, and
    `create` refuses a provider session whose id differs (`ErrSessionIDMismatch`).
  * So no other entry can take the id between the snapshot and the re-lookup. A seam that ran a real create there
    would deadlock on the lock, and a seam that wrote an entry would build a state no path produces.
  * A code comment at the re-check cites this invariant.
* **b06, b42, b44 and b54** were recorded in pass 2 as guards no test path reaches (b06, b44) or as equivalent
  mutants (b42, b54). The owner had an independent reviewer on another model re-check them (2026-12-05), and the
  re-check refuted all four:
  * b42: an orphan transcript has an unknown owner and a retained seq above 0, so without the state check a resume
    carries its window.
  * b06: the pump marks the entry dead and broadcasts the disconnect before the auto-close, so `PendingAsks` can run
    against a dying entry.
  * b54: the stale-write class in the follow-ups can leave the record naming the releasing owner while the live entry
    names the target.
  * b44: `ws.New` sets no session manager by default, and a revocation reaches `DisconnectDevices` through the admin
    socket or a re-pair on such a server.

  Each is now a row with its test: DR35, DR36, DR37 and DR38. b51 alone is reached by no path.

### Amendment D, 2026-12-05: three review findings on pass 3

Pass 3 was committed as `b0f72699`. Its `code-reviewer` pass approved it with three minor findings inside this record.
The lines below are cited at `b0f72699`.

The owner's choice, as the coordinator relayed it on 2026-12-05, quoted exactly: **"Commit pass 3 now; fix 1-3 right
after in a short 0256 amendment (delta review, re-gate) (Recommended)"**. No separate option text was relayed.

* **Finding 1: the list filter fails open on a second read.**
  * `VisibleAgentSessions` resolves a match to a daemon session id, then reads its audience again through `Audience`
    (`internal/session/manager.go:2106`), and it discards the state.
  * Suppose `store.List` (`:2078`) returned a stored-only directed release, and `Audience`'s `store.Get` then fails
    (the record is removed or becomes unreadable in between). The state is then `OwnerUnknown`, and
    `VisibleTo("", "", device)` is true, so a non-target is shown the release's title and preview. D11 says the list
    fails closed.
  * Decided here: the filter decides from what it already read. A live match uses the live entry's owner and target,
    read under `m.mu` with the match. A stored match uses the record that `List` returned. Nothing is read twice, so
    no second read can open a match.
  * A test-only hook, as D10's hooks are, runs between the listing and the filter, so the test can make the record
    unreadable in that window.
* **Finding 2: D11's match order is untested.** No test makes the three match sources disagree. Swapping the exact and
  alias lookups (`manager.go:2098-2104`) passes every test, and so would checking the stored records before the live
  entries.
* **Finding 3: the revocation sweep can outlast the admin socket's deadline.**
  * `DisconnectDevices` closes the revoked sockets and then runs `OpenReleasesNaming` before it returns
    (`internal/ws/server.go:488`). `openRelease` waits on `lockCreate(context.Background(), …)` (`manager.go:2491`).
    A create that holds a session's lock, inside a provider's start, can hold it for seconds.
  * The admin socket's connection has a 2 s deadline (`internal/admin/admin.go:177`, `:251`). When the sweep waits
    past it, the reply never reaches the CLI. `pair revoke` and `pair prune` then print "Warning: could not kick live
    sockets" (`internal/cli/pair.go:361`), although the sockets were closed and the sweep finishes.
  * A re-pair's twin revocation (`server.go:1380`) calls the same method inside `handlePairClaim`, so the pairing
    reply waits on the sweep too.
  * Which behaviour replaces this is the owner's choice: OD2, below.

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| W4 | The owner's choice above, quoted | DR39 to DR41 are built in a short pass after `b0f72699`, with a delta review and the three gates again | DR39 to DR41 | theirs | decided |
| DR39 | `agent_sessions.list` from a non-target, with a stored directed release that `List` returned but whose record cannot be read again afterwards | Not listed: the filter decides from the record `List` returned and never reads it again. The target is still shown it | `TestAgentSessionsListDecidesFromWhatItListed` (new, `internal/session`, through a hook between the listing and the filter) | the filter reads the audience again through `Audience` and ignores its state | decided |
| DR40 | The match sources disagree. A live entry carries agent session id X, and a stored record of another session also carries X. Or one record has X as its agent session id (released to B) while another has X as an alias (owned by C) | The live entry decides over any stored record, and an exact id over an alias. So C is shown X in the first case and not in the second | `TestAgentSessionsListMatchOrder` (new, `internal/session`) | the alias lookup runs before the exact one (and, as an audit break, the stored lookups before the live one) | decided |
| DR41 | A revocation's sweep waits on a session's per-session lock for longer than the admin socket's 2 s deadline (`pair revoke`, `pair prune`), or while a re-pair waits for its reply | **open: OD2** | per OD2 | per OD2 | open |

Rows now: 45 (DR1 to DR41, W1 to W4), by `scripts/count_record_rows.py`. Open: DR41 (OD2). This record is `proposed`
until OD2 is ruled. *(2026-12-05: ruled; DR41 is decided below, and the record is `accepted` again.)*

**OD2 ruled, 2026-12-05.** The owner's ruling, as the coordinator relayed it, quoted exactly: **"Reply first, then
sweep in the background; the server waits for it at shutdown (Recommended)"**. No separate option text was relayed.

* **D12. The revocation sweep runs after the reply.**
  * `DisconnectDevices` closes the revoked sockets first, as before. It then starts `OpenReleasesNaming` on a goroutine
    the server tracks, and returns the count without waiting for it.
  * A panic in that goroutine is logged and goes no further. Before, the sweep ran inside the admin connection's
    handler and the request dispatcher, which recover one.
  * At shutdown, `CloseClients` waits for any sweep in flight, for up to 5 s, before it returns. Every shutdown path
    calls `mgr.CloseAll` after `CloseClients`, so a sweep's writes land before the sessions close.
  * When the 5 s pass, the sweep is left behind with one warning. A revocation heard after shutdown began starts no
    sweep. Either way, those releases stay directed until DR18's start-up sweep opens them at the next start, which
    `TestStartOpensReleasesToMissingDevices` already pins.
  * **The drain can use up the shutdown's deadline, and nothing is lost when it does** (checked 2026-12-05, after the
    pass-4 review asked).
    * The drain can spend its 5 s inside the shutdown's own deadline: 5 s on the admin-error path
      (`internal/daemon/daemon.go:597-601`), 10 s on the graceful path, which the device-flow drain shares. If it does,
      `mgr.CloseAll` runs with an expired context.
    * What `CloseAll` skips: only its wait for creates that hold a per-session lock (`internal/session/manager.go:4026`).
      Such a create still meets the `shuttingDown` check after its provider starts, and closes its own process
      (`:1392`), with its own context.
    * Each `m.close` still cancels the session (`:3895`) and calls the provider's `Close` (`:3903`, `:3906`). It still
      saves the transcript and the meta, neither of which takes the context (`:3934`, `:3941`). The epoch is marked
      clean last (`:4052`).
    * What each provider's `Close` skips with an expired context. In each case only a wait or a courtesy request is
      skipped:
      * ACP: the bounded `session/close` request (`internal/provider/acpagent/session.go:1443`) and the wait of up to
        2 s for the killed process to exit (`:1566`). The kill itself, `killProc` (`:1541`), still runs.
      * Codex: the `thread/unsubscribe` request (`internal/provider/codex/session.go:986`). The engine itself is shut
        down by the provider's `Shutdown`, deferred at `daemon.go:270-276`.
      * The HTTP agent ignores the context (`internal/provider/httpagent/session.go:1342`).
    * Nothing is left unpersisted, and no process is left running.
  * DR16's tests, and DR24's subtest, used to read the result when `DisconnectDevices` returned. Now they wait for the
    sweep through a test-only `WaitSweeps` in `internal/ws/export_test.go`.

| Row | Condition | Outcome | Test | Plant | Status |
| --- | --- | --- | --- | --- | --- |
| W5 | OD2's ruling above, quoted | D12; DR41 decided, DR42 added | DR41, DR42 | theirs | decided |
| DR41 | *(decided, D12)* A revocation's sweep waits on a session's per-session lock for longer than the admin socket's 2 s deadline (`pair revoke`, `pair prune`), or while a re-pair waits for its reply | `DisconnectDevices` returns the count at once. The CLI prints "Kicked N live connection(s)." with no false warning, and the re-pair's reply does not wait. The release opens once the lock is free. A panic in the sweep is logged and does not end the daemon | `TestRevokeRepliesBeforeTheSweep` (new, `internal/ws`) | the sweep runs before `DisconnectDevices` returns | decided |
| DR42 | The daemon stops while a revocation sweep is in flight, or hears a revocation after its shutdown began | `CloseClients` waits for the sweep, up to 5 s. A sweep still waiting then is left, with one warning, and a revocation heard after shutdown began starts no sweep; DR18 opens those releases at the next start | `TestShutdownWaitsForTheRevocationSweep` (new, `internal/ws`; cases "waits", "bounded", "after shutdown") | `CloseClients` does not wait for the sweep | decided |

Rows now: 47 (DR1 to DR42, W1 to W5), by `scripts/count_record_rows.py`. Open: none.

**OD2. When the revocation sweep runs, relative to the reply.** Three options, the recommended one first:

1. **Reply first, then sweep in the background.**
   * How it works: `DisconnectDevices` closes the revoked sockets, starts the sweep on a goroutine the server tracks
     (waited for at shutdown), and returns the count at once.
   * What the CLI shows: `pair revoke` and `pair prune` always print "Kicked N live connection(s)." promptly, and the
     re-pair reply no longer waits. Each release opens moments later, with its log line, once its lock is free.
   * Cost:
     * The sweep becomes asynchronous, so DR16's tests wait for it (a test-only hook or wait) instead of reading the
       result on return.
     * A daemon stopped before the sweep finishes leaves those releases directed until its next start, when DR18's
       start-up sweep opens them.
     * One new row for the shutdown case.
2. **Bound the sweep's wait.**
   * How it works: the sweep takes each lock with a deadline (for example 1 s for the whole sweep). A release whose
     lock it cannot get in time stays directed, and one warning names it.
   * What the CLI shows: always a prompt "Kicked N live connection(s).", with no false warning.
   * Cost:
     * A release that misses the deadline stays directed until the next start-up sweep or the next revocation. That is
       the stranded state D7 exists to end, unless a retry is added, which is more machinery.
     * One new fail-closed row.
3. **Report the sweep separately, and wait for it.**
   * How it works: the disconnect ops get a longer admin deadline (for example 30 s), and the reply gains a
     `releases_opened` count.
   * What the CLI shows: "Kicked N live connection(s); opened M release(s).", or a distinct "still opening releases"
     note when even the longer deadline passes.
   * Cost:
     * An admin protocol field, plus CLI and guide changes.
     * `pair revoke` can block for up to the longer deadline while a provider starts.
     * The re-pair reply still waits on the sweep.

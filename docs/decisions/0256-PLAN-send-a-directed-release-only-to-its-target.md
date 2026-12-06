---
status: in-progress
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
`CHANGELOG.md`; these two records. *(2026-12-05, Amendment C: also `handleAgentSessionsList` in
`internal/ws/server.go`, `VisibleAgentSessions` and the two test hooks in `internal/session/manager.go`, the new
internal test file `internal/session/directed_release_race_test.go`, and `protocol-v1.md`'s `agent_sessions.list`
section and error table.)*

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

### P1, pass 1 (2026-12-05)

**Re-ground.** Base `d76d2526`; no file under `internal/` changed since the MADR's `e50f0566`, so every cited line
holds: `visibleTo` `manager.go:2044-2052`, `authorize` `:2081-2148`, `PendingAsks` `:1913`, `Claim`'s target check
`:2236`, `BroadcastEvent` `server.go:342`/`:375`, `resumedFor` `:1266`, `DisconnectDevices` `:444`, the re-pair's
`:1356-1365`, `BroadcastCodexTerminalOutput` `codex_execution.go:355`/`:369-374`, the start-up stores
`daemon.go:195`/`:211`. `Authorize(…, true)`: twenty-two, as the MADR says (twenty-one in `manager.go`, one in
`execution.go`).

**Red, at the base** (each new test written first; outputs in `<scratch>/0256-p1/red-*.txt`):

* `internal/session`, exit 1. DR5 `[DR5] device-c lists 1 asks of a release directed to device-b, want 0` (and
  device-a). DR6, every read: `[DR6] HistoryFor by a non-target of a directed release: <nil>, want ErrForbidden`
  (ToolOutput: `tool output not found`). DR7, every touch: `[DR7] Prompt by a non-target of a directed release:
  <nil>, want ErrForbidden`. DR8, both receipt settings: the first touch left `target` and `nonce` set, live and
  stored, and with receipts on no claim receipt came. DR12: `[DR12] HistoryFor by a non-target of a stored directed
  release: <nil>, want ErrForbidden`, and `Delete` deleted the record. DR13 and DR14 passed, as the PLAN predicted.
* `internal/ws`, exit 1. DR1 `[DR1] device a received "after-release": true, want false` (and c). DR3 the same for
  terminal output. DR4 `[DR4] device a's resume carries the directed release's window: true, want false` (and c).
  DR11 `device a received 5 events broadcast after Release returned, want 0` (and c). DR16 both cases: the target
  stayed set and no log line came. DR2 and DR9 passed, as predicted.
* `internal/daemon`, exit 1. DR18 `[DR18] to-missing after start: owner "", pending "device-revoked-while-down",
  nonce "nonce-missing"; want owner "", pending "", nonce "nonce-missing"`.
* DR11, DR12, DR16 and DR18 were not in step 2's list; all four failed at the base on their assertions.

**Build.** As step 3. `visibleTo` is exported as `VisibleTo` so `internal/ws` reads the same predicate;
`Manager.OwnerState` is gone and `OwnerOf` calls `Audience`, so `Audience` is the one reader of ownership. The claim
receipt is one helper, `claimReceipt`, used by `Claim` and both first-touch branches. D7 is
`OpenReleasesNaming` (from `DisconnectDevices`, after the sockets close) and `OpenReleasesNotNaming` (from
`daemon.Run`, right after the session manager is built), over one `openRelease` that takes the per-session lock and
persists before it changes the live entry. Tests added beyond the rows' first cases, each tagged with its row: DR3 an
unknown session's terminal output reaches nobody; DR13 an owned session's ask is not listed for an empty device id;
DR16 a write failure leaves the release directed, live and stored, and an unlistable store still opens the live
release; DR18 an owned record with a stale target, and a pre-ownership record, stay as they are, and a failed device
list opens nothing.

**Plants** (go-shared `plant.py` at `e4deec5`, a clean clone; each over its whole package):

* 15 run. 14 caught on the first run. DR2's was refused because it also failed DR16's after-revoke audience check.
  That check is DR2's rule, which D7 names ("every device sees it and receives its events (DR2)"), so the assertion
  now names both rows, by design under 0251's AD67; rerun alone, DR2's plant is caught:
  `[DR2] device a received "after-release": false, want true`.
* Two overlaps by design (AD67), each failure line tagged with both rows:
  * DR1's plant also fails DR11's non-target check: `[DR11,DR1] device a received 6 events broadcast after Release
    returned, want 0` (DR11's plant line; DR1's own is `[DR1] device a received "after-release": true, want false`).
    A non-target receiving a post-release event is DR1's leak.
  * DR2's plant also fails DR16's after-revoke check, `[DR16,DR2]`, as above.
* DR9's plant (in `Claim`) runs `internal/ws`, where DR9's test lives. In `internal/session` it would also fail the
  existing `TestClaimTransitions` (0078), which checks the same field.
* DR16's plant was rerun after the review fixes moved its line: caught.

**Review** (`code-reviewer`, one pass): FIX REQUIRED, 1 Critical, 3 Important.

* Important, fixed in their rows: `openRelease` now looks the live entry up again before writing it, as `Release`
  does (a data race with a close; DR16). `DisconnectDevices` closes the revoked sockets before the sweep, and the
  sweep picks candidates before it takes any per-session lock (DR16). `protocol-v1.md` no longer says a read claims
  (DR17). The three packages and the pre-add wrapper pass after the fixes.
* Critical, not fixed: see the deviation below.

#### Deviation, 2026-12-05: `session.create` with a released session's id

**Found.** `create` checks only `OwnerDeviceID` (`internal/session/manager.go:1186` live, `:1221` stored). A device
that is not a directed release's target can send `session.create` with the session's id
(`internal/ws/server.go:1630`, `LocalSessionID: p.SessionID`), or an `agent_session_id` that resolves to it
(`manager.go:1135-1150`), and becomes its owner with its history. The target's own resume this way drops the release
with no claim receipt. The MADR's survey left `create` out, and no row decides it. The `protocol-v1.md` and
`CHANGELOG.md` text written in this pass states the guarantee this path breaks.

**Waiting on the owner.** The phase stops here. The branch audit and the three gates run on the final tree, after the
ruling and the amendment.

Two error paths the MADR does not decide were built fail-closed and are put to the owner with it: a device list that
cannot be read at start opens nothing, and a session store that cannot be listed opens the live releases only. Both
log a warning, and both are tested (DR18, DR16).

**Ruled 2026-12-05** (MADR Amendment B). The owner's rulings, quoted exactly: **"Refuse any device the visibility
rule refuses, in both create checks and agent-session adoption; the target's resume counts as a claim
(Recommended)"** and **"Record them as rows, fail-closed as built (Recommended)"**. D8 and D9; rows W2 and DR19 to
DR24 are in P1. Files added to the phase's scope: none; `create` is in `internal/session/manager.go`, already in it.

### P1, pass 2 (2026-12-05)

**Red, at pass 1's tree** (`<scratch>/0256-p1/red2-session.txt`, exit 1): DR19 `[DR19] session.create of a live
release directed to device-b, from device-c: <nil>, want ErrForbidden`, and the session ended owned by device-c. DR20
the same for the stored record, which was taken and made live. DR21 both adoption paths, live and stored. DR22, receipts
on: `condition not met before timeout` (no claim receipt). DR23 and DR24 were built and tested in pass 1 (as DR18's
and DR16's subtests, now retagged), so their red comes from their plants.

**Build.** Both of `create`'s checks read `VisibleTo` (D8); adoption only resolves an id, so they cover it. A let-in
resume of a released session fires `claimReceipt` with the release's nonce after the record is persisted, and only for
a caller with a device id; a stored owned record with a stale nonce claims nothing. Delta-review fixes: `openRelease`
also writes a dying entry that is still registered, so its auto-close cannot put the target back on disk; the
CHANGELOG no longer says a release is never stranded; DR22 checks the receipt's subject names the release's nonce and
waits for in-flight receipts instead of sleeping, as does DR14's negative check; DR24's subtest calls
`OpenReleasesNaming` itself, not through `DisconnectDevices` (which is DR16's).

**Review.** Delta `code-reviewer` pass over Amendment B and pass 1's three Important fixes: PASS WITH NOTES, 0
Critical, 0 Important, 4 Minor. The four were the dying-entry write, the rollback below, DR22's strength and flake
risk, and the CHANGELOG. Three are fixed as above. The fourth, `create`'s rollback after a failed persist, can still
write the claim with no receipt through `closeMatching`'s final write; it is the class in the follow-ups.

**Plants, on the final tree** (go-shared `plant.py` at `e4deec5`, clean clone, each over its whole package): 21 run,
21 caught. Earlier runs in this pass:

* DR22's first definition did not compile (`releaseNonce` left unused), and DR24's anchor matched twice. Both are fixed
  in the plants file.
* DR13's plant was refused once only because `TestPumpNeverWaitsOnAHistoryFlush`, a timing test, failed under load
  (`chunk 16 reached clients 239.703667ms after`). It is caught on the final run.
* DR14's plant was narrowed to its row: a pre-ownership first touch in `authorize`'s two branches fires the receipt.
  Dropping the nonce gate inside the shared `claimReceipt` also made every owner's create sign, which broke the
  existing `TestHandoffReceiptsDualChains` (`A chain: broken=2`).

Overlaps by design (0251 AD67), each failure line tagged with both rows:

* DR1's plant also fails DR11 (`[DR11,DR1]`).
* DR2's plant also fails DR16's after-revoke check (`[DR16,DR2]`).
* DR19's and DR20's plants also fail DR21: adoption only resolves an id, then meets DR19's check (`[DR21,DR19]`) or
  DR20's (`[DR21,DR20]`). DR21's own plant is caught with `[DR21,DR20] session.create adopting "agent-stored"`.

**Branch audit** (command plants: break one branch, the package's suite must fail): 58 breaks, 48 caught. Three were
first missed and now have tests: b02 (`Audience` reading a stored record) is caught by DR1's stored-release case, and
b52 and b53 (`create`'s empty-device exemption, live and stored) by DR22's directed no-device case. Ten are not caught,
for three reasons:

* Only a concurrent change can tell them apart (six): b29 (skip a dying entry), b30 and b34 (the live and stored
  re-checks under the per-session lock, after the pre-filter the review asked for), b37 (no store and no live entry),
  b50 (the stored pre-filter; b49, the live one, is caught), and b51 (`cur == e` on the re-lookup).
* An equivalent mutant (two): b42 (`resumedFor`'s `state` check; `SeqBounds` of an unknown session is 0, so it is
  skipped anyway) and b54 (`create`'s stored check while replacing a live session, whose meta and record agree).
* A guard no test path reaches (two): b06 (`PendingAsks`' pre-existing `e.dead` skip, rewritten here) and b44
  (`DisconnectDevices`' nil-sessions guard; every `ws.Server` in the tests has a session manager).

**Gates, on the final tree.** `run-heavy -- timeout -k 60 5400 make preflight` on this Mac: exit 0, "preflight
passed". `run-on-host --need linux --race -- make preflight`: exit 0 on the Linux machine,
"preflight passed", no fallback line. `run-on-host --need windows -- make ci-windows`: exit 0 on the Windows laptop,
"ALL SELECTED CHECKS PASSED". Both gates ran before this pass's last two test edits too, each with exit 0. They were
rerun on the final tree.

#### Follow-ups (outside this record)

* A close or a debounced `FlushPersist` can write a session's earlier meta after a newer `persistNow` (pre-existing;
  it touches `Release`, `Claim`, the first-touch claim, `openRelease` and `create`'s rollback). One fix covers the
  class: a generation or compare-and-swap on `closeMatching`'s final write.
* `create`'s stored check runs only when `Store.Get` succeeds, so an unreadable or corrupt record skips it; adoption
  through `ResolveAgentSession` misses when `List` fails (pre-existing; it affects owned sessions too).
* `CanonicalCommandOptions` (`commands.go:190`) takes no device id.
* ~~`agent_sessions.list` (`handleAgentSessionsList`, `internal/ws/server.go`) ignores the device id and returns every
  provider-native session's id, cwd, title and preview to every device, directed releases included. Checked read-only;
  D8 closes the adoption path that id fed, but the listing itself still shows a directed release's title and preview
  to a non-target.~~ *(2026-12-05: pulled into this record by the owner, MADR Amendment C D11; built in pass 3.)*

#### Deviation, 2026-12-05: the ten uncaught breaks, and the list leak

**Found.** Pass 2's audit left ten breaks uncaught (above). Its read-only check found the `agent_sessions.list` leak
(the last follow-up above).

**Ruled 2026-12-05** (MADR Amendment C, quoted there in full). Race seams for the six concurrency guards (D10). The
list is fixed in this record (D11). b51, which no seam reaches, is kept and recorded as reached by no path. An
independent re-check of b06, b42, b44 and b54 refuted all four, so each gets a row and a test (DR35 to DR38). Files
added to the phase's scope: the Scope note above.

### P1, pass 3 (2026-12-05)

**Rows first.** Amendment C's rows W3 and DR25 to DR38 were written before any code. `count_record_rows.py`: 41 row
ids, 41 live.

**Red.**

* The list (DR30 to DR34), with `VisibleAgentSessions` stubbed to return its input (`<scratch>/0256-p1/p3-red-list.txt`,
  exit 1):
  * DR30: `[DR30] device a is shown native session "agent-stored": true, want false`, and the same for the live
    release, the alias match and device c.
  * DR32: `[DR32] device b is shown native session "<own>": true, want false` (and c).
  * DR34: `[DR34] agent_sessions.list with the records unlistable answered agent_sessions.list_result …, want error
    agent_sessions_list_failed`, and 0 warnings.
  * DR31 and DR33 pass at the stub. They pin behaviour that must not change, so their red comes from their plants.
* DR25 to DR29 and DR35 to DR38 test guards that are already correct, so their red is their plant.

**Build.**

* D10: two `atomic.Pointer` hooks in `internal/session/manager.go`, nil in production, set only from the new internal
  test file. `beforeAutoCloseHook` runs in `autoClose` before `closeMatching`, and `releaseCandidatesHook` runs in
  `openReleases` between choosing the candidates and taking the locks. DR29's test holds `lockCreate` itself. A
  comment at b51's `cur == e` re-check cites the lock invariant.
* D11: `Manager.VisibleAgentSessions`, called from `handleAgentSessionsList`. It matches each native session as
  adoption does and reads each matched session through `Audience`. To match the first record without a branch, the
  stored loop runs backwards, so the first record in the listing wins, as `Store.ResolveAgentSession` does.
* The full `internal/ws` run found that the handler panicked on a server built with no session manager, which
  `ws.New` allows: the existing `TestWSAgentSessionsListIsDirectAndMetadataOnly` timed out waiting for a reply. The
  handler now lists the provider's whole list there, since no daemon session represents any native one. DR31's
  outcome says this, and that existing test is cited in DR31's row.
* The `create` paths are unchanged.

**Plants, pass 3's own** (go-shared `plant.py` at `e4deec5`, a clean clone; `<scratch>/0256-p1/p3-plants-run2.txt`
and `p3-plants-dr31.txt`): 14 run, 14 caught, each by its own row.

* DR25: `[DR25] the record after the auto-close: owner "", pending "dev-b", …; want open with nonce …`.
* DR26: `[DR26] the sweep opened 1 releases, want 0`.
* DR27: `[DR27] the sweep opened 1 releases, want 0`.
* DR28: `[DR28] the sweep over a closed session with no store: panic: runtime error: invalid memory address or nil
  pointer dereference`.
* DR29: `[DR29] the sweep waited on the lock of a stored session that is not a directed release`.
* DR30: `[DR30] device a is shown native session "<live release>": true, want false`.
* DR31: `[DR31] the fake provider's native session "<id>" is hidden by another provider's session`.
* DR32: `[DR32] device b is shown native session "<own>": true, want false`.
* DR33: `[DR33] VisibleAgentSessions with no device id kept 1 of 4 native sessions, want all`.
* DR34: `[DR34] agent_sessions.list with the records unlistable answered agent_sessions.list_result
  {"provider":"fake","sessions":[{"id":"agent-free"}]}, want error agent_sessions_list_failed`.
* DR35: `[DR35] device c's resume carries an orphan transcript's window {FirstSeq:5 LatestSeq:5}, want none`.
* DR36: `[DR36] PendingAsks during the dying session's broadcast returned [{Type:permission_request … PermissionID:perm-1
  …}], want none`.
* DR37: `[DR37] the target's session.create of a live release with a stale record: owner "", session access forbidden:
  …; want owned by b`.
* DR38: `[DR38] DisconnectDevices on a server with no session manager: 0, panic: runtime error: invalid memory address
  or nil pointer dereference; want 0 and no panic`.

DR31's first run over `internal/ws` and `internal/session` was refused. Its plant also failed the existing
`TestWSProjectsListReturnsProjects/agent_sessions.list_carries_the_additive_fields`, which pins the same outcome: a
native session no daemon session represents is listed. So the plant runs over `internal/session`, where only DR31's own
test checks it, as DR9's plant did in pass 1.

**Plants, the whole record, on the final tree** (`<scratch>/0256-p1/p3-plants-final.txt`, through `run-heavy`): 35 run,
35 caught.

**Branch audit, on the final tree** (`<scratch>/0256-p1/p3-audit-final.txt`): 65 breaks, 64 caught.

* Pass 3 changed the audit in three ways:
  * It added b59 to b65, over the list filter: the handler's call and its nil-manager guard, both provider checks,
    the stored and alias lookups, and the first-record order.
  * The breaks whose catching test lives in another package now run that package.
  * b25's and b26's anchors were lengthened, since the list filter repeats their text.
* b64 (the last record wins) was first left uncaught. It is caught by `TestAgentSessionsListResolvesAsAdoptionDoes`,
  added to DR30's row.
* The one break not caught is b51, kept as defence in depth and reached by no path (MADR Amendment C).

**Other checks.**

* `make pre-add-check` over the phase's eight Go files: clean (gofmt, golangci-lint, govulncheck).
* `make check-records`, `make markdownlint-records` and `make markdownlint-docs` (64 files), and markdownlint over this
  pair: each exit 0 with 0 issues.
* The identifier guards, `go test ./internal/` and `go test ./internal/wirecap/`: ok.
* A scan of the new test files and this pair for user-home paths and host names: none.

**Gates, on the final tree.**

* `run-on-host --need windows -- make ci-windows`: exit 0 on the Windows laptop, "ALL SELECTED CHECKS PASSED".
* `run-on-host --need linux --race -- make preflight`:
  * The first run exited 2. The Linux machine's `/data` was full (100G of 100G), and every failure read "no space
    left on device".
  * Under the owner's ruling, the coordinator trimmed Go build-cache entries unused for more than a day, which left
    58G free.
  * The rerun exited 0 on the Linux machine, "preflight passed", with no fallback line.
* `run-heavy -- timeout -k 60 5400 make preflight` on this Mac: exit 0, "preflight passed". It ran from 19:07 to 19:13
  local time. During it, the only change to the tree was this execution record's own text, written as the audit's
  results came in, and the record checks were run again afterwards.

**Review.** The coordinator runs the `code-reviewer` pass over the final diff before the commit.

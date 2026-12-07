package protocol

// Error codes carried in an `error`, `auth_error` or `pair_error` frame's
// `code` field (MADR 0036 D4).
//
// This block is the registry: every code the daemon can put on the wire is
// named here, and TestErrorCodesAreDocumented asserts each one appears in
// docs/guides/protocol-v1.md. TestWSErrorCodesAreRegistered walks the internal/ws
// package with go/ast and asserts the converse — that no emit site invents a
// code this list does not know about. Adding a code therefore fails the build
// until it is both registered and documented.
//
// Codes are a stable client-facing contract: clients branch on them (a
// permanent `client_key_mismatch` means re-pair, a transient `rate_limited`
// means back off). Rename one only with a protocol version bump.
const (
	// --- envelope / routing, any request ---

	// ErrBadJSON is a frame that is not a decodable JSON envelope. It is the
	// one code returned with an empty request id, because the id could not be
	// parsed either.
	ErrBadJSON = "bad_json"
	// ErrBadVersion is an envelope whose `v` is not the supported version.
	ErrBadVersion = "bad_version"
	// ErrVersionMismatch is an auth or pair.claim whose `wire` schema hash is
	// not the daemon's, or that carries no usable `wire` (0251 P9, AD117). The
	// message names both sides and which to update. Permanent: retrying with
	// the same build cannot fix it.
	ErrVersionMismatch = "version_mismatch"
	// ErrUnauthorized is any request other than auth/pair.claim before the
	// socket has authenticated.
	ErrUnauthorized = "unauthorized"
	// ErrUnknownType is an envelope `type` the daemon does not handle.
	ErrUnknownType = "unknown_type"
	// ErrBadPayload is an undecodable or invalid payload (also used for
	// oversize fields and missing required ids).
	ErrBadPayload = "bad_payload"
	// ErrRateLimited is a transient throttle: too many failed auth or pair
	// attempts, or too many concurrent async requests. Retry after a delay.
	ErrRateLimited = "rate_limited"
	// ErrDeadlineExceeded means an async operation hit its server-side deadline
	// (MADR 0056 H-2). The work was cancelled; the client may reconcile via
	// session.list / history rather than assuming success.
	ErrDeadlineExceeded = "deadline_exceeded"
	// ErrRetryNoResult means a retried request matched a completed ledger
	// entry that captured no response frame, so the daemon cannot replay
	// the original answer. The operation itself is NOT known to have
	// failed — the client must re-read state rather than assume either
	// outcome (MADR 0095 D6).
	ErrRetryNoResult = "retry_no_result"
	// ErrSessionCancelTimeout means session.cancel did not finish within the
	// read loop's bound. The cancel was issued and may still complete; the
	// connection keeps serving (MADR 0201 D10).
	ErrSessionCancelTimeout = "session_cancel_timeout"

	// --- provider / catalog lookups ---

	// ErrUnknownProvider is a provider id the daemon has not registered.
	ErrUnknownProvider = "unknown_provider"
	// ErrProviderUnavailable is a registered provider whose engine is not ready.
	ErrProviderUnavailable = "provider_unavailable"
	// ErrUnsupported is a request the provider cannot serve (e.g. native
	// session discovery on a provider without it).
	ErrUnsupported = "unsupported"
	// ErrAgentSessionsListFailed is a failed provider-native session listing.
	ErrAgentSessionsListFailed = "agent_sessions_list_failed"
	// ErrProjectsListFailed is a failed engine project listing (MADR 0112 A1).
	ErrProjectsListFailed = "projects_list_failed"

	// --- session ownership and lifecycle, override any per-op code below ---

	// ErrSessionForbidden means another device owns the session.
	ErrSessionForbidden = "session_forbidden"
	// ErrSessionNotLive means the session is missing or no longer live; the
	// client must re-create it before interacting.
	ErrSessionNotLive = "session_not_live"
	// ErrSessionNotReleased means session.claim targeted a session whose owner
	// has not released it (MADR 0078). Not claimable until released.
	ErrSessionNotReleased = "session_not_released"
	// ErrSessionLimit means the per-daemon live-session cap is reached.
	ErrSessionLimit = "session_limit"
	// ErrShuttingDown means the daemon is stopping and accepted no new work.
	ErrShuttingDown = "shutting_down"
	// ErrTurnBusy means a turn is already active on this session (MADR 0020);
	// it is not a generic failure and the client should not retry blindly.
	ErrTurnBusy = "turn_busy"
	// ErrBadAgent is an agent name the provider rejects (unknown, hidden, or a
	// subagent that cannot be started top-level).
	ErrBadAgent = "bad_agent"
	// ErrPermissionDenied is an OS-level permission denial (EPERM/EACCES):
	// file modes, a provider sandbox policy, or macOS privacy protection
	// (TCC) blocking the daemon or an agent process (MADR 0069 D4). Not
	// retryable without operator action — a mode change, chmod, or a
	// privacy grant.
	ErrPermissionDenied = "permission_denied"
	// ErrPersistFailed means a security-critical durable write failed (session
	// create owner stamp or first-touch ownership claim). Fail closed; retry
	// after fixing disk, do not treat the mutation as successful (MADR 0056 H-4).
	ErrPersistFailed = "persist_failed"
	// ErrSessionListFailed means the durable session store could not be
	// enumerated. The list is not complete; clients must not prune local state.
	ErrSessionListFailed = "session_list_failed"

	// --- per-operation failures (fallback when none of the above applies) ---

	ErrSessionCreateFailed          = "session_create_failed"
	ErrSessionCloseFailed           = "session_close_failed"
	ErrSessionDeleteFailed          = "session_delete_failed"
	ErrSessionReleaseFailed         = "session_release_failed"
	ErrSessionClaimFailed           = "session_claim_failed"
	ErrSessionPromptFailed          = "session_prompt_failed"
	ErrSessionCancelFailed          = "session_cancel_failed"
	ErrSessionHistoryFailed         = "session_history_failed"
	ErrSessionSetModeFailed         = "session_set_mode_failed"
	ErrCollaborationModeUnsupported = "collaboration_mode_unsupported"
	ErrCollaborationModeInvalid     = "collaboration_mode_invalid"
	ErrSetCollaborationModeFailed   = "set_collaboration_mode_failed"
	ErrSessionSetConfigFailed       = "session_set_config_failed"
	ErrSessionForkFailed            = "session_fork_failed"
	ErrSessionRevertFailed          = "session_revert_failed"
	ErrSessionUnrevertFailed        = "session_unrevert_failed"
	ErrSessionDiffFailed            = "session_diff_failed"
	ErrSessionRenameFailed          = "session_rename_failed"
	ErrSessionDiagnosticsFailed     = "session_diagnostics_failed"
	ErrToolOutputNotFound           = "tool_output_not_found"
	ErrPermissionFailed             = "permission_failed"
	ErrQuestionFailed               = "question_failed"
	ErrReceiptsListFailed           = "receipts_list_failed"
	ErrDevicesListFailed            = "devices_list_failed"
	ErrDiagnosticFailed             = "diagnostic_failed"
	ErrCodexThreadsReadFailed       = "codex_threads_read_failed"
	ErrCodexThreadsWriteFailed      = "codex_threads_write_failed"
	ErrCodexExecutionReadFailed     = "codex_execution_read_failed"
	ErrCodexExecutionWriteFailed    = "codex_execution_write_failed"

	// ErrTerminalNotFound means the terminal a codex.execution.read or
	// codex.execution.write names does not exist: it ended, or the id is wrong.
	// The value is generic for historical reasons (it was sent as a bare
	// literal before it was registered) and changes only with a protocol
	// version bump (MADR 0241 D2).
	ErrTerminalNotFound = "not_found"

	// ErrQuestionInvalid refuses a question.respond answer that breaks the
	// form's rules. The form stays pending: correct the field and answer
	// again (MADR 0191 D3).
	ErrQuestionInvalid = "question_invalid"

	// Workspace validation codes (MADR 0112 A5). They are distinct so a client
	// can explain the refusal instead of showing one generic failure.
	ErrInvalidPath     = "invalid_path"
	ErrPathEscape      = "path_escape"
	ErrPathSymlink     = "path_symlink"
	ErrBinaryContent   = "binary_content"
	ErrResultTooLarge  = "result_too_large"
	ErrInvalidQuery    = "invalid_query"
	ErrWorkspaceFailed = "workspace_failed"

	// ErrInstanceBusy means a skill refresh was refused because work is in
	// flight in that project. The skill file is untouched; retry when idle.
	ErrInstanceBusy = "instance_busy"

	// ErrSessionRefreshSkillsFailed is a sanitized upstream failure while
	// recycling an instance or reloading its catalogs.
	ErrSessionRefreshSkillsFailed = "session_refresh_skills_failed"

	// ErrShareDisabled means remote share mutation is not permitted on this
	// host, or upstream forbids sharing for this session. Reading state stays
	// available.
	ErrShareDisabled = "share_disabled"
	// ErrSessionShareFailed is a sanitized upstream share failure.
	ErrSessionShareFailed = "session_share_failed"

	// ErrShellDisabled means remote command execution is not permitted here.
	ErrShellDisabled = "shell_disabled"
	// ErrInvalidCommand means the command failed validation before submission.
	ErrInvalidCommand = "invalid_command"
	// ErrSessionShellFailed is a sanitized upstream shell failure. It never
	// carries the command or its output.
	ErrSessionShellFailed = "session_shell_failed"

	ErrOutcomeUnknown    = "outcome_unknown"
	ErrNativeUnavailable = "native_unavailable"

	// --- remote provider auth (MADR 0074) ---

	// ErrProviderBusy means a credential change needs an engine restart but a
	// turn is in flight (D9). Transient by construction: retry after the turn.
	ErrProviderBusy = "provider_busy"
	// ErrConfirmRequired is the codex surface's code for an action sent
	// without the explicit confirmation it needs: a codex.threads.write
	// permanent, section or project deletion without its confirm phrase, an
	// unsandboxed codex.execution.write shell or spawn without "run
	// unsandboxed", or a select_environment without "change execution
	// environment". Provider auth never sends it. It once also meant codex
	// device auth, which deleted ~/.codex/auth.json at start; that flow is
	// gone (MADR 0074 D35).
	ErrConfirmRequired = "confirm_required"
	// ErrCredentialFailed is a failed credential write or clear. Distinct from
	// ErrAuthFailed, which is about the phone's own device auth — conflating
	// them would make a bad upstream key look like a pairing problem.
	ErrCredentialFailed = "credential_failed"
	// ErrMethodUnsupported means the chosen auth method cannot be driven from
	// the phone for this agent (MADR 0083 D2/D5) — pick another method.
	ErrMethodUnsupported = "method_unsupported"
	// ErrInvalidKey means the submitted credential failed validation before
	// any write happened (empty, oversized).
	ErrInvalidKey = "invalid_key"
	// ErrEngineUnavailable means the agent's engine did not answer the
	// credential operation in time — is it running on the host?
	ErrEngineUnavailable = "engine_unavailable"
	// ErrCredentialNotAccepted means the native write returned success but
	// the agent is not using the credential (MADR 0086 D1) — pick another
	// sign-in method rather than retrying the same key.
	ErrCredentialNotAccepted = "credential_not_accepted"
	// The five codes below are the credential coordinator's own outcomes
	// (MADR 0074 D36). Before, every one of them reached the phone as
	// credential_failed, so a busy provider, a conflict and a recovery state
	// all read as one failure with no next step.

	// ErrProviderAuthBusy means another credential transaction is already in
	// progress for this provider. Transient: retry when it ends.
	ErrProviderAuthBusy = "provider_auth_busy"
	// ErrCredentialConflict means the host's live credential changed during
	// the transaction, so nothing was replaced. Retry; the host's credential
	// is untouched.
	ErrCredentialConflict = "credential_conflict"
	// ErrUnsupportedBackend means the host keeps this credential somewhere
	// the daemon cannot protect (an OS keyring, say). Not retryable from the
	// phone; sign in on the host.
	ErrUnsupportedBackend = "unsupported_backend"
	// ErrRecoveryRequired means the provider's credential needs an operator
	// decision before another change is accepted: `mcremote auth-recovery`
	// on the host.
	ErrRecoveryRequired = "recovery_required"
	// ErrTooManySignIns means the per-device or daemon-wide cap of sign-ins in
	// progress is reached. Transient: finish or cancel one first.
	ErrTooManySignIns = "too_many_sign_ins"

	// --- prewarm control (MADR 0089 D7) ---

	// ErrConfigWriteFailed means the surgical `providers.<id>.prewarm` write
	// did not land: the daemon has no config file path, the file is missing or
	// empty, or the rename failed. Nothing was applied — the engine still
	// reflects the old value, so the client must not update its switch.
	ErrConfigWriteFailed = "config_write_failed"
	// ErrProviderNotReady means the flag was persisted but the engine could not
	// be started: the agent is not enabled on this daemon, so there is nothing
	// to pre-warm. Distinct from ErrProviderUnavailable, which is a registered
	// engine that failed to boot for a session request; this one is about the
	// prewarm toggle finding no engine to act on at all.
	ErrProviderNotReady = "provider_not_ready"

	// --- auth_error frames ---

	// ErrAuthFailed is the generic auth outcome; the detail is deliberately
	// withheld from the peer and logged instead.
	ErrAuthFailed = "auth_failed"
	// ErrInvalidToken is an unknown or revoked device token.
	ErrInvalidToken = "invalid_token"
	// ErrClientKeyRequired means enforcement is on and the socket presented no
	// client certificate. Permanent: re-pair, never retry.
	ErrClientKeyRequired = "client_key_required"
	// ErrClientKeyMismatch means the presented key is not the one enrolled for
	// this device. Permanent: re-pair, never retry.
	ErrClientKeyMismatch = "client_key_mismatch"
	// ErrAlreadyAuthed means the socket (or device) is already authenticated.
	// Emitted on both auth_error and pair_error.
	ErrAlreadyAuthed = "already_authed"

	// --- pair_error frames ---

	// ErrInvalidCode is a missing or unrecognised pair code.
	ErrInvalidCode = "invalid_code"
	// ErrExpired is a pair code past its TTL.
	ErrExpired = "expired"
	// ErrUnavailable means pairing is not configured on this daemon.
	ErrUnavailable = "unavailable"
	// ErrCreateFailed means the device store write failed during pairing.
	ErrCreateFailed = "create_failed"
)

// ErrorCodes returns every registered protocol error code.
//
// Order is stable (grouped as declared above) so test failures read
// predictably. Callers must not mutate the result.
func ErrorCodes() []string {
	return []string{
		ErrBadJSON,
		ErrBadVersion,
		ErrVersionMismatch,
		ErrUnauthorized,
		ErrUnknownType,
		ErrBadPayload,
		ErrRateLimited,
		ErrDeadlineExceeded,
		ErrRetryNoResult,
		ErrSessionCancelTimeout,

		ErrUnknownProvider,
		ErrProviderUnavailable,
		ErrUnsupported,
		ErrAgentSessionsListFailed,
		ErrProjectsListFailed,

		ErrSessionForbidden,
		ErrSessionNotLive,
		ErrSessionNotReleased,
		ErrSessionLimit,
		ErrShuttingDown,
		ErrTurnBusy,
		ErrBadAgent,
		ErrPermissionDenied,
		ErrPersistFailed,
		ErrSessionListFailed,

		ErrSessionCreateFailed,
		ErrSessionCloseFailed,
		ErrSessionDeleteFailed,
		ErrSessionReleaseFailed,
		ErrSessionClaimFailed,
		ErrSessionPromptFailed,
		ErrSessionCancelFailed,
		ErrSessionHistoryFailed,
		ErrSessionSetModeFailed,
		ErrCollaborationModeUnsupported,
		ErrCollaborationModeInvalid,
		ErrSetCollaborationModeFailed,
		ErrSessionSetConfigFailed,
		ErrSessionForkFailed,
		ErrSessionRevertFailed,
		ErrSessionUnrevertFailed,
		ErrSessionDiffFailed,
		ErrSessionRenameFailed,
		ErrSessionDiagnosticsFailed,
		ErrToolOutputNotFound,
		ErrPermissionFailed,
		ErrQuestionFailed,
		ErrQuestionInvalid,
		ErrReceiptsListFailed,
		ErrDevicesListFailed,
		ErrDiagnosticFailed,
		ErrCodexThreadsReadFailed,
		ErrCodexThreadsWriteFailed,
		ErrCodexExecutionReadFailed,
		ErrCodexExecutionWriteFailed,
		ErrTerminalNotFound,
		ErrInvalidPath,
		ErrPathEscape,
		ErrPathSymlink,
		ErrBinaryContent,
		ErrResultTooLarge,
		ErrInvalidQuery,
		ErrWorkspaceFailed,
		ErrInstanceBusy,
		ErrSessionRefreshSkillsFailed,
		ErrShareDisabled,
		ErrSessionShareFailed,
		ErrShellDisabled,
		ErrInvalidCommand,
		ErrSessionShellFailed,
		ErrOutcomeUnknown,
		ErrNativeUnavailable,

		ErrProviderBusy,
		ErrConfirmRequired,
		ErrCredentialFailed,
		ErrMethodUnsupported,
		ErrInvalidKey,
		ErrEngineUnavailable,
		ErrCredentialNotAccepted,
		ErrProviderAuthBusy,
		ErrCredentialConflict,
		ErrUnsupportedBackend,
		ErrRecoveryRequired,
		ErrTooManySignIns,

		ErrConfigWriteFailed,
		ErrProviderNotReady,

		ErrAuthFailed,
		ErrInvalidToken,
		ErrClientKeyRequired,
		ErrClientKeyMismatch,
		ErrAlreadyAuthed,

		ErrInvalidCode,
		ErrExpired,
		ErrUnavailable,
		ErrCreateFailed,
	}
}

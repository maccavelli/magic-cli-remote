/// Typed error from mcremote client handshakes and protocol responses.
class McException implements Exception {
  McException(
    this.message, {
    this.code,
    this.permanent = false,
    this.retryAfterMs,
  });

  final String message;

  /// Server or client error code (e.g. `invalid_token`, `expired`).
  final String? code;

  /// When true, auto-reconnect must not continue with these credentials.
  final bool permanent;

  /// Server hint (0068 P6): the earliest a retry can usefully happen —
  /// the rate-limit window remainder or a capacity estimate. Consumed as
  /// a floor on the next backoff delay, never as a promise of success.
  final int? retryAfterMs;

  bool get isInvalidToken => code == 'invalid_token';

  @override
  String toString() => message;
}

/// Human copy for session-operation failures, keyed on the daemon's stable
/// error codes. Falls back to the raw message (never "Exception: …" noise).
String friendlyOpError(Object e) {
  if (e is McException) {
    switch (e.code) {
      case 'session_limit':
        return 'The host is at its session limit — end one first.';
      case 'session_forbidden':
        return 'This session belongs to another device.';
      case 'session_not_live':
        return 'That session is no longer running on the host — start again from Sessions.';
      case 'rate_limited':
        return 'The host is rate-limiting requests — try again shortly.';
      case 'client_key_required':
      case 'client_key_mismatch':
        return 'The host now requires re-pairing this device.';
      // Provider-auth taxonomy (MADR 0083 D5): each code is one actionable
      // sentence; the daemon's raw text stays in its log, not on a toast.
      // MADR 0160 D13: a session whose agent the host no longer registers
      // (e.g. one started before that agent was removed) answers with
      // unknown_provider; say so instead of showing the bare code.
      case 'unknown_provider':
        return 'The agent for this session is no longer available on the '
            'host.';
      case 'method_unsupported':
        return 'This sign-in method can\'t be driven from the phone for '
            'this agent — try an API key instead.';
      case 'invalid_key':
        return 'That key doesn\'t look valid: ${e.message}';
      case 'engine_unavailable':
        return 'The agent\'s engine didn\'t answer — check it is running '
            'on the host.';
      case 'credential_not_accepted':
        return 'The host stored that value but the agent is not using it — '
            'this vendor needs a different sign-in, not an API key.';
      case 'provider_busy':
        return 'A turn is running on this agent — try again when it '
            'finishes.';
      // MADR 0074 D36: the credential coordinator's own outcomes, each its own
      // sentence. Before, all of them arrived as credential_failed.
      case 'provider_auth_busy':
        return 'Another sign-in change is in progress for this agent — try '
            'again in a moment.';
      case 'credential_conflict':
        return 'The host\'s sign-in changed while this was in progress, so '
            'nothing was replaced — try again.';
      case 'unsupported_backend':
        return 'The host keeps this sign-in where mcremote cannot protect it '
            '— sign in on the host.';
      case 'recovery_required':
        return 'This agent\'s sign-in needs recovery on the host first — run '
            'mcremote auth-recovery there.';
      case 'too_many_sign_ins':
        return 'Too many sign-ins are in progress — finish or cancel one '
            'first.';
      case 'unsupported':
        return 'This agent doesn\'t support that from the phone.';
      case 'credential_failed':
        return 'The host could not complete that: ${e.message}';
      // MADR 0095 D6: the retry matched a completed request whose response
      // the host could not replay. The operation is not known to have
      // failed, so the copy must not claim it did.
      case 'retry_no_result':
        return 'The host completed that request but could not confirm the '
            'result — pull to refresh.';
    }
    return e.message;
  }
  final s = e.toString();
  return s.startsWith('Exception: ') ? s.substring('Exception: '.length) : s;
}

/// Handshake failures that retrying with the same credentials cannot fix, so
/// auto-reconnect must stop rather than dial forever (`docs/guides/protocol-v1.md`,
/// "auth_error frames" / "pair_error frames").
///
/// Everything else is transient by default. Treating the whole set as
/// permanent meant one `rate_limited` pair claim, or a single daemon-side
/// store hiccup during an overnight reconnect, silently parked background
/// reconnection until the user next opened the app (MADR 0046 L-3).
const _permanentAuthCodes = <String>{
  'invalid_token',
  'client_key_required',
  'client_key_mismatch',
  'bad_version',
  'version_mismatch',
  'unauthorized',
};

const _permanentPairCodes = <String>{
  'invalid_code',
  'expired',
  'unavailable',
  'client_key_required',
  'bad_version',
  'version_mismatch',
  'unauthorized',
};

/// The text a refusal shows. A `version_mismatch` leads with the heading, then
/// the daemon's own message, which names both revisions and the side to update
/// (0251 AD125, AD130).
String _refusalText(String? code, String message) => code == 'version_mismatch'
    ? 'Phone and host run different versions: $message'
    : message;

bool _isPermanent(String? code, {required bool isPair}) =>
    code != null &&
    (isPair ? _permanentPairCodes : _permanentAuthCodes).contains(code);

/// True when [code] is a permanent verdict on **either** handshake — the union
/// of the pair and auth sets above.
///
/// Exposed for the transport-fallback classifier (`isTransportRetryable`,
/// MADR 0062 D10), which must not hop after a verdict that the other transport
/// would receive identically. The two questions stay separate: this set decides
/// whether *auto-reconnect* parks, and is deliberately narrow (MADR 0046 L-3);
/// the transport classifier layers its own, broader denylist on top.
bool isPermanentHandshakeCode(String? code) =>
    _isPermanent(code, isPair: false) || _isPermanent(code, isPair: true);

/// Map an auth/pair envelope into a typed exception, or null if success-shaped.
McException? handshakeErrorFrom(
  String expectedType,
  dynamic envelopeType,
  Map<String, dynamic>? payload, {
  required bool isPair,
}) {
  final type = envelopeType as String? ?? '';
  if (type == expectedType) return null;

  if (isPair && type == 'pair_error') {
    final code = payload?['code'] as String?;
    final msg = payload?['message'] as String? ?? 'pair claim failed';
    return McException(
      _refusalText(code, msg),
      code: code,
      permanent: _isPermanent(code, isPair: true),
    );
  }
  if (!isPair && type == 'auth_error') {
    final code = payload?['code'] as String? ?? 'auth_failed';
    final msg = payload?['message'] as String? ?? 'auth failed';
    return McException(
      _refusalText(code, msg),
      code: code,
      permanent: _isPermanent(code, isPair: false),
    );
  }
  // The daemon answers some handshake refusals with its generic `error`
  // envelope (over-limit auth, bad_version, unauthorized). It carries a real
  // message and code, so surface those instead of "unexpected auth response".
  if (type == 'error') {
    final code = payload?['code'] as String?;
    final msg =
        payload?['message'] as String? ??
        (isPair ? 'pair claim failed' : 'auth failed');
    return McException(
      _refusalText(code, msg),
      code: code ?? (isPair ? 'pair_failed' : 'auth_failed'),
      permanent: _isPermanent(code, isPair: isPair),
    );
  }

  return McException(
    isPair
        ? 'unexpected pair response: $type'
        : 'unexpected auth response: $type',
    code: isPair ? 'unexpected_pair_response' : 'unexpected_auth_response',
    permanent: true,
  );
}

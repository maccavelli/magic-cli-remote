/// mcremote protocol models (v1 envelope + negotiated v2, MADR 0068).
library;

import 'dart:convert';

import 'wire_gen.dart';

/// Protocol versions this client speaks (MADR 0068 D1).
const int kProtocolV1 = 1;
const int kProtocolV2 = 2;

/// The offer sent in auth/pair.claim, ascending.
const List<int> kSupportedProtocols = [kProtocolV1, kProtocolV2];

/// Additive Codex application surface understood by this client.
const int kCodexSurfaceVersion = 1;

/// WebSocket close code: a newer connection of this device authenticated
/// and the daemon replaced this one (MADR 0068 D3). Must not auto-reconnect.
const int kCloseReplaced = 4001;

/// The v2 capability/limit block from `auth_ok.caps` (MADR 0068 D1).
/// Null on v1 daemons — consumers fall back to the shipped constants.
class ServerCaps {
  const ServerCaps({
    required this.protocol,
    required this.readDeadlineMs,
    required this.pingIntervalMs,
    required this.wsPingResetsDeadline,
    required this.historyRing,
    required this.maxFrameBytes,
    this.historyBudgetBytes = 0,
    required this.tlsResumed,
    this.resumeWindowMs,
    this.epoch,
    this.receipts = false,
    this.providerAuth = false,
    this.providerAuthTransactions = false,
    this.codexSurface,
    required this.wire,
  });

  final int protocol;
  final int readDeadlineMs;
  final int pingIntervalMs;
  final bool wsPingResetsDeadline;

  /// Per-session ring size in **events**. Since MADR 0138 the daemon bounds
  /// retention by bytes, so this is a conservative estimate derived from that
  /// budget rather than a hard count. It stays an event count because that is
  /// what it has always meant and this client sizes its own buffers from it.
  final int historyRing;
  final int maxFrameBytes;

  /// The per-session retention budget the daemon actually enforces, in bytes
  /// (MADR 0138 Phase 2). Zero on a daemon that still bounds by event count.
  final int historyBudgetBytes;

  /// Whether this connection's TLS handshake resumed a prior session —
  /// the observable for the SecurityContext cache (0068 Q3/P5).
  final bool tlsResumed;

  /// Resume window; null until the daemon implements 0068 P4.
  final int? resumeWindowMs;

  /// Daemon seq-lineage id (MADR 0068 P3); null when the daemon has no
  /// session store.
  final String? epoch;

  /// Whether the daemon keeps signed receipts (MADR 0078 D7): the phone shows
  /// its receipts UI only when true. Absent/false on daemons without receipts
  /// configured.
  final bool receipts;

  /// Whether the daemon can report and change upstream provider credentials
  /// (MADR 0074 D6). Every auth affordance in the UI is gated on this: a
  /// daemon without it behaves exactly as it did before the feature existed.
  final bool providerAuth;

  /// Whether provider logins run inside a credential transaction with backup
  /// generations and an owned flow lifecycle (MADR 0074 D21/D27).
  ///
  /// Gates the truthful pending-login copy and the removal of Codex's
  /// destructive confirmation: an isolated login cannot sign the host out, so
  /// there is nothing to warn about — but only once the daemon says so.
  /// Absent on the wire (an older daemon) reads as false, which keeps the
  /// existing warning and the existing aggregate remove action.
  final bool providerAuthTransactions;

  final CodexSurfaceCaps? codexSurface;

  /// The schema revision and hash the daemon was built from (0251 P9,
  /// AD117). Always sent on a v2 connection that passed the version match.
  final WireSchemaStamp wire;

  /// Reads `auth_ok.caps` through the generated [WireCaps] (0251 P9, row
  /// CR1). The daemon always sends the four limits and `wire`, so a block
  /// missing one is not a caps block this phone can use: null, and no
  /// number is made up for a field the daemon would have sent. An omitted
  /// optional field reads false, 0 or none.
  static ServerCaps? tryParse(Object? raw) {
    if (raw is! Map) return null;
    final c = WireCaps.fromWire(wireDecode(jsonEncode(raw)));
    final protocol = c?.protocol;
    if (c == null || protocol == null || protocol < kProtocolV2) return null;
    final readDeadlineMs = c.readDeadlineMs;
    final pingIntervalMs = c.pingIntervalMs;
    final historyRing = c.historyRing;
    final maxFrameBytes = c.maxFrameBytes;
    final wire = c.wire;
    if (readDeadlineMs == null ||
        pingIntervalMs == null ||
        historyRing == null ||
        maxFrameBytes == null ||
        wire == null ||
        wire.rev == null ||
        wire.schemaSha256 == null) {
      return null;
    }
    return ServerCaps(
      protocol: protocol,
      readDeadlineMs: readDeadlineMs,
      pingIntervalMs: pingIntervalMs,
      wsPingResetsDeadline: c.wsPingResetsDeadline ?? false,
      historyRing: historyRing,
      historyBudgetBytes: c.historyBudgetBytes ?? 0,
      maxFrameBytes: maxFrameBytes,
      tlsResumed: c.tlsResumed ?? false,
      resumeWindowMs: c.resume?.windowMs,
      epoch: c.epoch,
      receipts: c.receipts ?? false,
      providerAuth: c.providerAuth ?? false,
      providerAuthTransactions: c.providerAuthTransactions ?? false,
      codexSurface: CodexSurfaceCaps.tryParse(raw['codex_surface']),
      wire: wire,
    );
  }
}

class CodexSurfaceCaps {
  const CodexSurfaceCaps({
    required this.version,
    required this.operations,
    required this.experimental,
    required this.maxPageSize,
    required this.maxTextBytes,
    required this.maxBinaryChunkBytes,
  });
  final int version;
  final List<String> operations;
  final List<String> experimental;
  final int maxPageSize;
  final int maxTextBytes;
  final int maxBinaryChunkBytes;

  static CodexSurfaceCaps? tryParse(Object? raw) {
    if (raw is! Map) return null;
    final m = Map<String, dynamic>.from(raw);
    if ((m['version'] as num?)?.toInt() != kCodexSurfaceVersion) return null;
    List<String> strings(Object? value) => value is List
        ? value.whereType<String>().toList(growable: false)
        : const [];
    return CodexSurfaceCaps(
      version: kCodexSurfaceVersion,
      operations: strings(m['operations']),
      experimental: strings(m['experimental']),
      maxPageSize: (m['max_page_size'] as num?)?.toInt() ?? 0,
      maxTextBytes: (m['max_text_bytes'] as num?)?.toInt() ?? 0,
      maxBinaryChunkBytes: (m['max_binary_chunk_bytes'] as num?)?.toInt() ?? 0,
    );
  }
}

class CodexRuntimeMcpServer {
  const CodexRuntimeMcpServer({
    required this.name,
    required this.status,
    this.error = '',
  });
  final String name;
  final String status;
  final String error;
  factory CodexRuntimeMcpServer.fromJson(Map<String, dynamic> json) =>
      CodexRuntimeMcpServer(
        name: json['name'] as String? ?? '',
        status: json['status'] as String? ?? '',
        error: json['error'] as String? ?? '',
      );
}

class CodexPermissionProfile {
  const CodexPermissionProfile({
    required this.id,
    required this.allowed,
    this.description = '',
    this.dangerous = false,
  });
  final String id;
  final String description;
  final bool allowed;
  final bool dangerous;
  bool get requiresConfirmation => dangerous;
  factory CodexPermissionProfile.fromJson(Map<String, dynamic> json) =>
      CodexPermissionProfile(
        id: json['id'] as String? ?? '',
        description: json['description'] as String? ?? '',
        allowed: json['allowed'] as bool? ?? false,
        dangerous: json['dangerous'] as bool? ?? false,
      );
}

class CodexRuntimeSnapshot {
  const CodexRuntimeSnapshot({
    this.codexVersion = '',
    this.transport = '',
    this.generation = 0,
    this.accountPlan = '',
    this.accountKind = '',
    this.primaryRateUsedPercent = 0,
    this.tokens = 0,
    this.contextWindow = 0,
    this.model = '',
    this.reasoningEfforts = const [],
    this.mcpServers = const [],
    this.permissionProfiles = const [],
    this.requestedProfileId = '',
    this.effectiveProfileId = '',
    this.requestedReviewer = '',
    this.effectiveReviewer = '',
    this.policyDetail = '',
  });
  final String codexVersion;
  final String transport;
  final int generation;
  final String accountPlan;
  final String accountKind;
  final int primaryRateUsedPercent;
  final int tokens;
  final int contextWindow;
  final String model;
  final List<String> reasoningEfforts;
  final List<CodexRuntimeMcpServer> mcpServers;
  final List<CodexPermissionProfile> permissionProfiles;
  final String requestedProfileId;
  final String effectiveProfileId;
  final String requestedReviewer;
  final String effectiveReviewer;
  final String policyDetail;

  factory CodexRuntimeSnapshot.fromJson(Map<String, dynamic> json) {
    final account = json['account'] is Map
        ? Map<String, dynamic>.from(json['account'] as Map)
        : const <String, dynamic>{};
    final rates = json['rate_limits'] is Map
        ? Map<String, dynamic>.from(json['rate_limits'] as Map)
        : const <String, dynamic>{};
    final primary = rates['primary'] is Map
        ? Map<String, dynamic>.from(rates['primary'] as Map)
        : const <String, dynamic>{};
    final usage = json['usage'] is Map
        ? Map<String, dynamic>.from(json['usage'] as Map)
        : const <String, dynamic>{};
    final model = json['model'] is Map
        ? Map<String, dynamic>.from(json['model'] as Map)
        : const <String, dynamic>{};
    final config = json['config'] is Map
        ? Map<String, dynamic>.from(json['config'] as Map)
        : const <String, dynamic>{};
    List<String> strings(Object? value) => value is List
        ? value.whereType<String>().toList(growable: false)
        : const [];
    return CodexRuntimeSnapshot(
      codexVersion: json['codex_version'] as String? ?? '',
      transport: json['transport'] as String? ?? '',
      generation: (json['generation'] as num?)?.toInt() ?? 0,
      accountPlan: account['plan'] as String? ?? '',
      accountKind: account['kind'] as String? ?? '',
      primaryRateUsedPercent: (primary['used_percent'] as num?)?.toInt() ?? 0,
      tokens: (usage['tokens'] as num?)?.toInt() ?? 0,
      contextWindow: (usage['context_window'] as num?)?.toInt() ?? 0,
      model: model['id'] as String? ?? '',
      reasoningEfforts: strings(model['reasoning_efforts']),
      mcpServers: _mapList(json['mcp_servers'], CodexRuntimeMcpServer.fromJson),
      permissionProfiles: _mapList(
        json['permission_profiles'],
        CodexPermissionProfile.fromJson,
      ),
      requestedProfileId: config['requested_profile_id'] as String? ?? '',
      effectiveProfileId: config['effective_profile_id'] as String? ?? '',
      requestedReviewer: config['requested_reviewer'] as String? ?? '',
      effectiveReviewer: config['effective_reviewer'] as String? ?? '',
      policyDetail: config['policy_detail'] as String? ?? '',
    );
  }
}

class CodexEventPayload {
  const CodexEventPayload({
    required this.key,
    required this.kind,
    this.status = '',
    this.title = '',
    this.text = '',
    this.fromModel = '',
    this.toModel = '',
    this.reason = '',
    this.values = const [],
    this.resolved = false,
  });
  final String key;
  final String kind;
  final String status;
  final String title;
  final String text;
  final String fromModel;
  final String toModel;
  final String reason;
  final List<String> values;
  final bool resolved;

  factory CodexEventPayload.fromJson(Map<String, dynamic> json) =>
      CodexEventPayload(
        key: json['key'] as String? ?? '',
        kind: json['kind'] as String? ?? '',
        status: json['status'] as String? ?? '',
        title: json['title'] as String? ?? '',
        text: json['text'] as String? ?? '',
        fromModel: json['from_model'] as String? ?? '',
        toModel: json['to_model'] as String? ?? '',
        reason: json['reason'] as String? ?? '',
        values: json['values'] is List
            ? (json['values'] as List).whereType<String>().toList(
                growable: false,
              )
            : const [],
        resolved: json['resolved'] == true,
      );
}

/// One paired device in the handoff-target roster (MADR 0078), from
/// `devices.list`. Identity fields only.
class DeviceInfo {
  const DeviceInfo({
    required this.deviceId,
    required this.name,
    this.isSelf = false,
  });

  final String deviceId;
  final String name;

  /// Whether this row is the calling device itself (excluded from a handoff
  /// picker).
  final bool isSelf;

  factory DeviceInfo.fromJson(Map<String, dynamic> json) => DeviceInfo(
    deviceId: json['device_id'] as String? ?? '',
    name: json['name'] as String? ?? '',
    isSelf: json['self'] == true,
  );
}

class Envelope {
  Envelope({
    this.v = 1,
    required this.type,
    this.id,
    this.payload,
    this.token,
    this.wirePayload,
  });

  final int v;
  final String type;
  final String? id;
  final Map<String, dynamic>? payload;
  final String? token;

  /// [payload] as the exact-text decoder read it, numbers kept as received
  /// (0251 MADR AD70). Null when the frame was decoded as plain JSON.
  final Map<String, Object?>? wirePayload;

  Map<String, dynamic> toJson() {
    final m = <String, dynamic>{'v': v, 'type': type};
    if (id != null && id!.isNotEmpty) m['id'] = id;
    if (payload != null) m['payload'] = payload;
    if (token != null) m['token'] = token;
    return m;
  }

  factory Envelope.fromJson(
    Map<String, dynamic> json, {
    Map<String, Object?>? wire,
  }) {
    Map<String, dynamic>? payload;
    final raw = json['payload'];
    if (raw is Map<String, dynamic>) {
      payload = raw;
    } else if (raw is Map) {
      payload = Map<String, dynamic>.from(raw);
    }
    // Missing v is treated as 1 for older peers; an explicit non-1 is rejected
    // by the connection layer (MADR 0056 M-2).
    final v = (json['v'] as num?)?.toInt() ?? 1;
    return Envelope(
      v: v,
      type: json['type'] as String? ?? '',
      id: json['id'] as String?,
      payload: payload,
      token: json['token'] as String?,
      wirePayload: switch (wire?['payload']) {
        final Map<String, Object?> p => p,
        _ => null,
      },
    );
  }
}

/// Retained-seq window for one session (MADR 0068 P3): a cached seq below
/// [first] means the ring truncated past it; one equal to [latest] means
/// the history walk can be skipped entirely.
class SeqBounds {
  const SeqBounds({required this.first, required this.latest});

  final int first;
  final int latest;
}

/// Result of `session.list` including completeness (MADR 0056 H-6).
///
/// [complete] is true only when the host marked the snapshot complete. Clients
/// must not destructively prune local transcripts/cache unless [complete] is
/// true.
class SessionListSnapshot {
  const SessionListSnapshot({
    required this.sessions,
    required this.complete,
    this.degraded = false,
    this.skipped = 0,
    this.epoch,
    this.seqs = const {},
  });

  final List<SessionMeta> sessions;
  final bool complete;
  final bool degraded;
  final int skipped;

  /// Daemon seq-lineage id (MADR 0068 P3); null on pre-P3 daemons. A change
  /// between snapshots means every cached seq is stale.
  final String? epoch;

  /// Per-session retained-seq windows; empty on pre-P3 daemons.
  final Map<String, SeqBounds> seqs;
}

/// Additive `session.diff_result` body (MADR 0080 D15). [summary] remains
/// authoritative for older clients; extra fields may be absent.
class SessionDiffResult {
  const SessionDiffResult({
    this.sessionId = '',
    this.summary = '',
    this.baseSha = '',
    this.scope = '',
    this.truncated = false,
  });

  final String sessionId;
  final String summary;
  final String baseSha;
  final String scope;
  final bool truncated;

  factory SessionDiffResult.fromJson(Map<String, dynamic> json) =>
      SessionDiffResult(
        sessionId: json['session_id'] as String? ?? '',
        summary: json['summary'] as String? ?? '',
        baseSha: json['base_sha'] as String? ?? '',
        scope: json['scope'] as String? ?? '',
        truncated: json['truncated'] == true,
      );
}

/// When a change to a session's thinking level takes effect (MADR 0123 D7).
///
/// The daemon reports this per session so the app can say what will happen
/// *before* the user picks a level. It replaces a hardcoded provider-name
/// check that went stale and refused grok's mid-session changes for two
/// releases while telling the user to start a new session (MADR 0123 F5) —
/// so nothing here may be inferred from a provider id ever again.
enum ThinkingMutability {
  /// The daemon did not say. Older daemons omit the field entirely.
  ///
  /// Treated as settable, deliberately: assume the provider can, and report
  /// the refusal if it cannot. Reading absence as [fixed] would put a
  /// confident, wrong statement in front of the user, which is the defect
  /// this whole field exists to remove (MADR 0123 C2).
  unknown,

  /// Applies to the turn in flight and every turn after.
  live,

  /// Accepted now, applied from the next message (codex carries effort on
  /// turn/start).
  nextTurn,

  /// Locked at spawn; changing it needs a new session.
  fixed;

  static ThinkingMutability fromWire(Object? raw) => switch (raw) {
    'live' => ThinkingMutability.live,
    'next_turn' => ThinkingMutability.nextTurn,
    'fixed' => ThinkingMutability.fixed,
    // Unrecognised values decode to unknown, not fixed: a newer daemon may
    // name a state this build has never heard of, and guessing "fixed" would
    // withhold a control that probably works.
    _ => ThinkingMutability.unknown,
  };

  /// Whether the app should offer the level for selection.
  bool get settable => this != ThinkingMutability.fixed;

  /// Whether the card should explain a delay or a lock rather than staying
  /// silent. [live] needs no explanation; the others do.
  bool get needsBanner =>
      this == ThinkingMutability.fixed || this == ThinkingMutability.nextTurn;
}

class SessionMeta {
  SessionMeta({
    required this.id,
    required this.provider,
    this.name = '',
    this.model = '',
    this.thinkingLevel = '',
    this.thinkingMutability = ThinkingMutability.unknown,
    this.permissionProfileId = '',
    this.approvalsReviewer = '',
    this.cwd,
    this.agentSessionId,
    this.ownerDeviceId,
    this.pendingHandoffTo,
    this.createdAt,
    this.updatedAt,
    this.status = 'idle',
    this.live = true,
  });

  final String id;
  final String provider;
  final String name;

  /// Agent model this session was last (re)started with; empty = provider
  /// default.
  final String model;

  /// Reasoning/thinking effort override for this session; empty = provider
  /// default (MADR 0052).
  final String thinkingLevel;

  /// When a change to [thinkingLevel] would take effect. Absent from an older
  /// daemon, which decodes to [ThinkingMutability.unknown] and is treated as
  /// settable (MADR 0123 D7, C2).
  final ThinkingMutability thinkingMutability;
  final String permissionProfileId;
  final String approvalsReviewer;
  final String? cwd;
  final String? agentSessionId;

  /// Owning paired device id when the host includes it. Null/empty means the
  /// session is unowned — a legacy session or one released for handoff, and
  /// therefore claimable by this device (MADR 0078).
  final String? ownerDeviceId;

  /// When a released session is targeted at one device (MADR 0078 D2), that
  /// device id. Null for an owned session or an open release. Only ever set
  /// while `ownerDeviceId` is empty.
  final String? pendingHandoffTo;
  final DateTime? createdAt;
  final DateTime? updatedAt;
  final String status;
  final bool live;

  factory SessionMeta.fromJson(Map<String, dynamic> json) {
    DateTime? created;
    final c = json['created_at'];
    if (c is String) created = DateTime.tryParse(c);
    DateTime? updated;
    final u = json['updated_at'];
    if (u is String) updated = DateTime.tryParse(u);
    return SessionMeta(
      id: json['id'] as String? ?? '',
      provider: json['provider'] as String? ?? '',
      name: json['name'] as String? ?? '',
      model: json['model'] as String? ?? '',
      thinkingLevel: json['thinking_level'] as String? ?? '',
      thinkingMutability: ThinkingMutability.fromWire(
        json['thinking_mutability'],
      ),
      permissionProfileId: json['permission_profile_id'] as String? ?? '',
      approvalsReviewer: json['approvals_reviewer'] as String? ?? '',
      cwd: json['cwd'] as String?,
      agentSessionId: json['agent_session_id'] as String?,
      ownerDeviceId: json['owner_device_id'] as String?,
      pendingHandoffTo: json['pending_handoff_to'] as String?,
      createdAt: created,
      updatedAt: updated,
      status: json['status'] as String? ?? 'idle',
      live: json['live'] as bool? ?? true,
    );
  }

  /// Whether this session is unowned and can be claimed by this device — a
  /// released or legacy session (MADR 0078). Owned sessions (by definition
  /// owned by this device, since the host only shows a device its own + the
  /// unowned) are not claimable.
  bool get isClaimable => ownerDeviceId == null || ownerDeviceId!.isEmpty;

  SessionMeta copyWith({
    String? status,
    bool? live,
    String? name,
    String? thinkingLevel,
  }) {
    return SessionMeta(
      id: id,
      provider: provider,
      name: name ?? this.name,
      model: model,
      thinkingLevel: thinkingLevel ?? this.thinkingLevel,
      // Carried, not defaulted: copyWith runs when the user picks a level, and
      // dropping this would blank the card's banner at the exact moment the
      // user is looking at it.
      thinkingMutability: thinkingMutability,
      permissionProfileId: permissionProfileId,
      approvalsReviewer: approvalsReviewer,
      cwd: cwd,
      agentSessionId: agentSessionId,
      ownerDeviceId: ownerDeviceId,
      pendingHandoffTo: pendingHandoffTo,
      createdAt: createdAt,
      updatedAt: updatedAt,
      status: status ?? this.status,
      live: live ?? this.live,
    );
  }
}

/// Live sessions first, then most recently touched (`updatedAt`, else
/// `createdAt`). Same order as `session.Manager.ListSnapshot` (0093 D4/D6)
/// so an old daemon's unsorted `session.list` still paints newest-first.
int compareSessionsRecency(SessionMeta a, SessionMeta b) {
  if (a.live != b.live) return a.live ? -1 : 1;
  final ta = a.updatedAt ?? a.createdAt;
  final tb = b.updatedAt ?? b.createdAt;
  if (ta != null && tb != null) {
    final c = tb.compareTo(ta);
    if (c != 0) return c;
  } else if (ta != null) {
    return -1;
  } else if (tb != null) {
    return 1;
  }
  return b.id.compareTo(a.id);
}

/// Newest `updatedAt` first. Native discovery has no live/closed bit.
int compareAgentSessionsRecency(AgentSessionMeta a, AgentSessionMeta b) {
  final ta = a.updatedAt;
  final tb = b.updatedAt;
  if (ta != null && tb != null) {
    final c = tb.compareTo(ta);
    if (c != 0) return c;
  } else if (ta != null) {
    return -1;
  } else if (tb != null) {
    return 1;
  }
  return b.id.compareTo(a.id);
}

/// Metadata-only provider-native session returned by `agent_sessions.list`.
/// Selecting it still creates a normal daemon-owned session through
/// `session.create` with `agent_session_id`.
class AgentSessionMeta {
  AgentSessionMeta({
    required this.id,
    this.cwd = '',
    this.title = '',
    this.updatedAt,
    this.modelId = '',
    this.thinkingLevel = '',
    this.agent = '',
    this.aggregate,
  });

  final String id;
  final String cwd;
  final String title;
  final DateTime? updatedAt;

  /// Full `provider/model` the session last used, or empty when the daemon
  /// reported none. Additive since MADR 0112 A1; an older daemon omits it.
  final String modelId;

  /// Reasoning-effort rung the session last used. OpenCode calls this a model
  /// "variant"; the daemon normalises it into the one thinking-level
  /// vocabulary the rest of the app already uses (MADR 0112 A14).
  final String thinkingLevel;

  /// Agent or mode the session last ran under.
  final String agent;

  /// Whole-session accounting, or null when the agent reported none.
  ///
  /// Null and a present-but-zero value mean different things and must render
  /// differently: "unknown" versus "free".
  final AgentSessionUsage? aggregate;

  String get displayName => title.isNotEmpty ? title : id;

  factory AgentSessionMeta.fromJson(Map<String, dynamic> json) {
    final updated = json['updated_at'];
    final agg = json['aggregate'];
    return AgentSessionMeta(
      id: json['id'] as String? ?? '',
      cwd: json['cwd'] as String? ?? '',
      title: json['title'] as String? ?? '',
      updatedAt: updated is String ? DateTime.tryParse(updated) : null,
      modelId: json['model_id'] as String? ?? '',
      thinkingLevel: json['thinking_level'] as String? ?? '',
      agent: json['agent'] as String? ?? '',
      aggregate: agg is Map
          ? AgentSessionUsage.fromJson(Map<String, dynamic>.from(agg))
          : null,
    );
  }
}

/// Whole-session token and cost accounting as the agent itself reports it.
///
/// This is a session total, not the per-turn figure carried by `usage_update`.
class AgentSessionUsage {
  const AgentSessionUsage({
    this.input = 0,
    this.output = 0,
    this.reasoning = 0,
    this.cacheRead = 0,
    this.cacheWrite = 0,
    this.costUsd,
  });

  final int input;
  final int output;
  final int reasoning;
  final int cacheRead;
  final int cacheWrite;

  /// Null when the agent reported no cost. Zero is a real, known value.
  final double? costUsd;

  int get totalTokens => input + output + reasoning + cacheRead + cacheWrite;

  factory AgentSessionUsage.fromJson(Map<String, dynamic> json) {
    int count(Object? v) {
      if (v is int) return v >= 0 ? v : 0;
      if (v is num) {
        final n = v.toDouble();
        if (n.isNaN || n.isInfinite || n <= 0) return 0;
        return n.toInt();
      }
      return 0;
    }

    final cost = json['cost_usd'];
    double? usd;
    if (cost is num) {
      final c = cost.toDouble();
      if (!c.isNaN && !c.isInfinite && c >= 0) usd = c;
    }
    return AgentSessionUsage(
      input: count(json['input']),
      output: count(json['output']),
      reasoning: count(json['reasoning']),
      cacheRead: count(json['cache_read']),
      cacheWrite: count(json['cache_write']),
      costUsd: usd,
    );
  }
}

/// One engine-known project root a new session can be started in.
///
/// Selecting a project copies [worktree] into the ordinary working-directory
/// field; it does not bypass the daemon's directory validation, and no session
/// is created by discovery (MADR 0112 A1).
class ProjectMeta {
  const ProjectMeta({required this.id, this.name = '', required this.worktree});

  final String id;
  final String name;
  final String worktree;

  /// Display label. The daemon already falls back to the worktree's base name,
  /// so this only covers a malformed row.
  String get displayName => name.isNotEmpty ? name : id;

  factory ProjectMeta.fromJson(Map<String, dynamic> json) {
    // `as String?` throws on a wrongly typed value, which would take down the
    // whole picker instead of dropping one row. Discovery data is
    // provider-controlled, so a single bad entry must degrade to an empty
    // field and be filtered out by the caller.
    String str(Object? v) => v is String ? v : '';
    return ProjectMeta(
      id: str(json['id']),
      name: str(json['name']),
      worktree: str(json['worktree']),
    );
  }
}

class CodexThreadMeta {
  CodexThreadMeta({
    required this.id,
    this.cwd = '',
    this.title = '',
    this.preview = '',
    this.nativeStatus = '',
    this.archived = false,
    this.pinned = false,
    this.sectionId = '',
    this.sectionName = '',
    this.sectionIcon = '',
    this.sectionColor = '',
    this.parentThreadId = '',
    this.forkedFromId = '',
    this.source = '',
    this.loaded = false,
    this.projectId = '',
    this.updatedAt,
  });

  final String id;
  final String cwd;
  final String title;
  final String preview;
  final String nativeStatus;
  final bool archived;
  final bool pinned;
  final String sectionId;
  final String sectionName;
  final String sectionIcon;
  final String sectionColor;
  final String parentThreadId;
  final String forkedFromId;
  final String source;
  final bool loaded;
  final String projectId;
  final DateTime? updatedAt;

  String get displayName =>
      title.isNotEmpty ? title : (preview.isNotEmpty ? preview : id);

  factory CodexThreadMeta.fromJson(Map<String, dynamic> json) =>
      CodexThreadMeta(
        id: json['id'] as String? ?? '',
        cwd: json['cwd'] as String? ?? '',
        title: json['title'] as String? ?? '',
        preview: json['preview'] as String? ?? '',
        nativeStatus: json['native_status'] as String? ?? '',
        archived: json['archived'] == true,
        pinned: json['pinned'] == true,
        sectionId: json['section_id'] as String? ?? '',
        sectionName: json['section_name'] as String? ?? '',
        sectionIcon: json['section_icon'] as String? ?? '',
        sectionColor: json['section_color'] as String? ?? '',
        parentThreadId: json['parent_thread_id'] as String? ?? '',
        forkedFromId: json['forked_from_id'] as String? ?? '',
        source: json['source'] as String? ?? '',
        loaded: json['loaded'] == true,
        projectId: json['project_id'] as String? ?? '',
        updatedAt: json['updated_at'] is String
            ? DateTime.tryParse(json['updated_at'] as String)
            : null,
      );
}

class CodexThreadsPage {
  CodexThreadsPage({
    this.threads = const [],
    this.nextCursor = '',
    this.backwardsCursor = '',
    this.source = '',
    this.limit = 0,
    this.truncated = false,
  });

  final List<CodexThreadMeta> threads;
  final String nextCursor;
  final String backwardsCursor;
  final String source;
  final int limit;
  final bool truncated;

  factory CodexThreadsPage.fromJson(Map<String, dynamic> json) {
    final raw = json['threads'];
    return CodexThreadsPage(
      threads: raw is List
          ? raw
                .whereType<Map<dynamic, dynamic>>()
                .map(
                  (e) => CodexThreadMeta.fromJson(Map<String, dynamic>.from(e)),
                )
                .where((e) => e.id.isNotEmpty)
                .toList(growable: false)
          : const [],
      nextCursor: json['next_cursor'] as String? ?? '',
      backwardsCursor: json['backwards_cursor'] as String? ?? '',
      source: json['source'] as String? ?? '',
      limit: (json['limit'] as num?)?.toInt() ?? 0,
      truncated: json['truncated'] == true,
    );
  }
}

class CodexThreadSection {
  const CodexThreadSection({
    required this.id,
    required this.name,
    this.icon = '',
    this.color = '',
  });

  final String id;
  final String name;
  final String icon;
  final String color;

  factory CodexThreadSection.fromJson(Map<String, dynamic> json) =>
      CodexThreadSection(
        id: json['id'] as String? ?? '',
        name: json['name'] as String? ?? '',
        icon: json['icon'] as String? ?? '',
        color: json['color'] as String? ?? '',
      );
}

class CodexProject {
  const CodexProject({
    required this.id,
    required this.name,
    this.roots = const [],
  });

  final String id;
  final String name;
  final List<String> roots;

  factory CodexProject.fromJson(Map<String, dynamic> json) => CodexProject(
    id: json['id'] as String? ?? '',
    name: json['name'] as String? ?? '',
    roots:
        (json['roots'] as List?)?.whereType<String>().toList(growable: false) ??
        const [],
  );
}

class CodexDeletePreview {
  const CodexDeletePreview({
    this.descendantIds = const [],
    this.hasLoadedDescendants = false,
  });

  final List<String> descendantIds;
  final bool hasLoadedDescendants;

  factory CodexDeletePreview.fromJson(Map<String, dynamic> json) =>
      CodexDeletePreview(
        descendantIds:
            (json['descendant_ids'] as List?)?.whereType<String>().toList(
              growable: false,
            ) ??
            const [],
        hasLoadedDescendants: json['has_loaded_descendants'] == true,
      );
}

class CodexThreadsSnapshot {
  const CodexThreadsSnapshot({
    this.threads = const [],
    this.sections = const [],
    this.projects = const [],
    this.source = '',
    this.hasMore = false,
    this.nextCursor = '',
  });

  final List<CodexThreadMeta> threads;
  final List<CodexThreadSection> sections;
  final List<CodexProject> projects;
  final String source;
  final bool hasMore;
  final String nextCursor;
}

/// One execution terminal in the daemon's registry (MADR 0109 D10/D11).
///
/// [label] is the authority label and is shown verbatim: a phone must never
/// paraphrase "UNSANDBOXED SHELL — FULL HOST ACCESS" into something calmer.
class CodexTerminalInfo {
  const CodexTerminalInfo({
    this.id = '',
    this.threadId = '',
    this.kind = '',
    this.label = '',
    this.command = '',
    this.cwd = '',
    this.tty = false,
    this.running = false,
    this.exitCode,
    this.native = false,
    this.auditClass = '',
  });

  final String id;
  final String threadId;
  final String kind;
  final String label;
  final String command;
  final String cwd;
  final bool tty;
  final bool running;
  final int? exitCode;
  final bool native;
  final String auditClass;

  /// True for the two authorities that bypass the Codex sandbox. The UI uses
  /// this to keep the warning attached to the terminal, not just to the
  /// confirmation that started it.
  bool get unsandboxed =>
      kind == 'thread_shell' || kind == 'process' || kind == 'background';

  factory CodexTerminalInfo.fromJson(Map<String, dynamic> json) =>
      CodexTerminalInfo(
        id: json['id'] as String? ?? '',
        threadId: json['thread_id'] as String? ?? '',
        kind: json['kind'] as String? ?? '',
        label: json['label'] as String? ?? '',
        command: json['command'] as String? ?? '',
        cwd: json['cwd'] as String? ?? '',
        tty: json['tty'] as bool? ?? false,
        running: json['running'] as bool? ?? false,
        exitCode: json['exit_code'] is int ? json['exit_code'] as int : null,
        native: json['native'] as bool? ?? false,
        auditClass: json['audit_class'] as String? ?? '',
      );
}

/// One sequence-numbered terminal chunk. [data] arrives base64-encoded
/// because the daemon sends raw bytes, which are not necessarily valid UTF-8.
class CodexTerminalOutput {
  const CodexTerminalOutput({
    this.terminalId = '',
    this.sequence = 0,
    this.stream = '',
    this.dataBase64 = '',
    this.capReached = false,
  });

  final String terminalId;
  final int sequence;
  final String stream;
  final String dataBase64;
  final bool capReached;

  /// Decoded text, lossy on invalid UTF-8 so a binary byte in a build log
  /// cannot throw partway through rendering a transcript.
  String get text {
    if (dataBase64.isEmpty) return '';
    try {
      return utf8.decode(base64.decode(dataBase64), allowMalformed: true);
    } on FormatException {
      return '';
    }
  }

  factory CodexTerminalOutput.fromJson(Map<String, dynamic> json) =>
      CodexTerminalOutput(
        terminalId: json['terminal_id'] as String? ?? '',
        sequence: json['sequence'] is int ? json['sequence'] as int : 0,
        stream: json['stream'] as String? ?? '',
        dataBase64: json['data'] as String? ?? '',
        capReached: json['cap_reached'] as bool? ?? false,
      );
}

/// A terminal's ordered output plus its sequence continuity.
///
/// [sequenceGap] means the daemon's bounded replay buffer already dropped the
/// position the client asked for. The UI must render a break rather than
/// splicing the chunks onto what it already has, because the missing bytes
/// are gone for good.
class CodexTerminalBuffer {
  const CodexTerminalBuffer({this.chunks = const [], this.sequenceGap = false});

  final List<CodexTerminalOutput> chunks;
  final bool sequenceGap;

  int get lastSequence => chunks.isEmpty ? 0 : chunks.last.sequence;

  /// Appends live chunks, dropping any at or below what is already held and
  /// reporting a gap when the incoming sequence skips ahead.
  CodexTerminalBuffer append(Iterable<CodexTerminalOutput> incoming) {
    var gap = sequenceGap;
    final next = List<CodexTerminalOutput>.from(chunks);
    for (final chunk in incoming) {
      if (next.isNotEmpty && chunk.sequence <= next.last.sequence) continue;
      if (next.isNotEmpty && chunk.sequence > next.last.sequence + 1) {
        gap = true;
      }
      next.add(chunk);
    }
    return CodexTerminalBuffer(chunks: next, sequenceGap: gap);
  }
}

/// One host-configured execution environment, as projected to the phone.
/// It deliberately has no exec-server URL, connect timeout, or credential.
class CodexExecutionEnvironment {
  const CodexExecutionEnvironment({
    this.id = '',
    this.runtimeWorkspaceRoots = const [],
  });

  final String id;
  final List<String> runtimeWorkspaceRoots;

  factory CodexExecutionEnvironment.fromJson(Map<String, dynamic> json) {
    final roots = json['runtime_workspace_roots'];
    return CodexExecutionEnvironment(
      id: json['id'] as String? ?? '',
      runtimeWorkspaceRoots: roots is List
          ? roots.whereType<String>().toList(growable: false)
          : const [],
    );
  }
}

/// Observational environment status. Reading it never triggers reconnection.
class CodexEnvironmentStatus {
  const CodexEnvironmentStatus({
    this.id = '',
    this.status = 'unknown',
    this.error = '',
  });

  final String id;
  final String status;
  final String error;

  bool get ready => status == 'ready';

  factory CodexEnvironmentStatus.fromJson(Map<String, dynamic> json) =>
      CodexEnvironmentStatus(
        id: json['id'] as String? ?? '',
        status: json['status'] as String? ?? 'unknown',
        error: json['error'] as String? ?? '',
      );
}

/// The bounded final result of one sandboxed `command/exec`.
class CodexExecResult {
  const CodexExecResult({
    this.exitCode = 0,
    this.stdout = '',
    this.stderr = '',
    this.label = '',
    this.auditClass = '',
  });

  final int exitCode;
  final String stdout;
  final String stderr;
  final String label;
  final String auditClass;

  factory CodexExecResult.fromJson(Map<String, dynamic> json) =>
      CodexExecResult(
        exitCode: json['exit_code'] is int ? json['exit_code'] as int : 0,
        stdout: json['stdout'] as String? ?? '',
        stderr: json['stderr'] as String? ?? '',
        label: json['label'] as String? ?? '',
        auditClass: json['audit_class'] as String? ?? '',
      );
}

/// Bounded, read-only project metadata returned by `session.diagnostics`.
/// It deliberately has no repository paths, patches, URLs, or credential data.
class SessionDiagnostics {
  SessionDiagnostics({
    this.branch = '',
    this.defaultBranch = '',
    this.vcs,
    this.mcp = const [],
    this.skills = const [],
    this.lsp = const [],
    this.formatters = const [],
  });

  final String branch;
  final String defaultBranch;
  final VcsStatusSummary? vcs;
  final List<McpServerStatus> mcp;

  /// What the engine can draw on (MADR 0112 A6). Metadata only: a skill's file
  /// location and instruction text, a language server's roots, and a
  /// formatter's executable never reach the phone.
  final List<SkillInfo> skills;
  final List<LspStatus> lsp;
  final List<FormatterInfo> formatters;

  factory SessionDiagnostics.fromJson(Map<String, dynamic> json) {
    final rawMcp = json['mcp'];
    return SessionDiagnostics(
      branch: json['branch'] as String? ?? '',
      defaultBranch: json['default_branch'] as String? ?? '',
      vcs: json['vcs'] is Map
          ? VcsStatusSummary.fromJson(
              Map<String, dynamic>.from(json['vcs'] as Map),
            )
          : null,
      mcp: rawMcp is List
          ? rawMcp
                .whereType<Map<dynamic, dynamic>>()
                .map(
                  (e) => McpServerStatus.fromJson(Map<String, dynamic>.from(e)),
                )
                .where((e) => e.name.isNotEmpty && e.state.isNotEmpty)
                .toList(growable: false)
          : const [],
      skills: _rows(json['skills'], SkillInfo.fromJson),
      lsp: _rows(json['lsp'], LspStatus.fromJson),
      formatters: _rows(json['formatters'], FormatterInfo.fromJson),
    );
  }
}

/// Decodes a bounded list of maps, skipping anything that is not one.
List<T> _rows<T>(Object? raw, T Function(Map<String, dynamic>) build) {
  if (raw is! List) return const [];
  return [
    for (final e in raw)
      if (e is Map) build(Map<String, dynamic>.from(e)),
  ];
}

/// A session's publication state (MADR 0112 A8).
///
/// [shared] is what the agent itself reports, independent of whether this
/// daemon may change it: a session shared from the desktop must stay visible.
class ShareState {
  const ShareState({this.shared = false, this.url = '', this.disabled = false});

  final bool shared;

  /// A daemon-validated https link, or empty. Shared with an empty url means
  /// the transcript is public but the link failed validation — which is still
  /// exposure, and must not read as private.
  final String url;

  /// True when upstream policy forbids sharing this session. Never overridden.
  final bool disabled;

  bool get hasLink => url.isNotEmpty;

  factory ShareState.fromJson(Map<String, dynamic> j) => ShareState(
    shared: j['shared'] == true,
    url: (j['url'] as String?) ?? '',
    disabled: j['disabled'] == true,
  );
}

/// A skill the engine discovered. Name and description only.
class SkillInfo {
  const SkillInfo({required this.name, this.description = ''});

  final String name;
  final String description;

  factory SkillInfo.fromJson(Map<String, dynamic> j) => SkillInfo(
    name: (j['name'] as String?) ?? '',
    description: (j['description'] as String?) ?? '',
  );
}

/// One language server's coarse state. Roots and executables are never sent.
class LspStatus {
  const LspStatus({required this.name, this.status = ''});

  final String name;
  final String status;

  factory LspStatus.fromJson(Map<String, dynamic> j) => LspStatus(
    name: (j['name'] as String?) ?? '',
    status: (j['status'] as String?) ?? '',
  );
}

/// One formatter's availability. Extensions are a count, not a list.
class FormatterInfo {
  const FormatterInfo({
    required this.name,
    this.enabled = false,
    this.extensions = 0,
  });

  final String name;
  final bool enabled;
  final int extensions;

  factory FormatterInfo.fromJson(Map<String, dynamic> j) => FormatterInfo(
    name: (j['name'] as String?) ?? '',
    enabled: j['enabled'] == true,
    extensions: (j['extensions'] as num?)?.toInt() ?? 0,
  );
}

class VcsStatusSummary {
  VcsStatusSummary({
    this.added = 0,
    this.modified = 0,
    this.deleted = 0,
    this.additions = 0,
    this.deletions = 0,
  });

  final int added;
  final int modified;
  final int deleted;
  final int additions;
  final int deletions;

  bool get isEmpty =>
      added == 0 &&
      modified == 0 &&
      deleted == 0 &&
      additions == 0 &&
      deletions == 0;

  factory VcsStatusSummary.fromJson(Map<String, dynamic> json) {
    int value(String key) => (json[key] as num?)?.toInt() ?? 0;
    return VcsStatusSummary(
      added: value('added'),
      modified: value('modified'),
      deleted: value('deleted'),
      additions: value('additions'),
      deletions: value('deletions'),
    );
  }
}

class McpServerStatus {
  McpServerStatus({required this.name, required this.state});

  final String name;
  final String state;

  factory McpServerStatus.fromJson(Map<String, dynamic> json) =>
      McpServerStatus(
        name: json['name'] as String? ?? '',
        state: json['state'] as String? ?? '',
      );
}

class ProviderInfo {
  ProviderInfo({
    required this.id,
    required this.ready,
    this.auth,
    this.prewarm,
  });

  final String id;
  final bool ready;

  /// Upstream credential state (MADR 0074 D4). Null on a daemon without the
  /// feature, or on a connection that did not negotiate `provider_auth` — in
  /// which case the UI shows exactly what it always did.
  final ProviderAuthInfo? auth;

  /// Host `providers.<id>.prewarm` (MADR 0089 D7). Null on an old daemon
  /// that omits the field — the phone then disables the switch.
  final bool? prewarm;

  factory ProviderInfo.fromJson(Map<String, dynamic> json) {
    bool? prewarm;
    if (json.containsKey('prewarm')) {
      prewarm = json['prewarm'] == true;
    }
    return ProviderInfo(
      id: json['id'] as String? ?? '',
      ready: json['ready'] as bool? ?? false,
      auth: ProviderAuthInfo.tryParse(json['auth']),
      prewarm: prewarm,
    );
  }
}

/// Auth status values (MADR 0074 D3). `quota` is distinct from `error` on
/// purpose: a rate-limited upstream needs waiting or switching, not a new key.
class AuthStatus {
  static const configured = 'configured';
  static const missing = 'missing';
  static const error = 'error';
  static const quota = 'quota';
}

/// Auth method types (MADR 0074 D5).
class AuthMethodType {
  static const apiKey = 'api_key';
  static const oauthDevice = 'oauth_device';
  static const oauthBrowser = 'oauth_browser';
}

/// One choice in a select input. Label and value differ ("Resource name" vs
/// "resourceName"), so submitting the label would send the wrong thing.
class AuthInputOption {
  const AuthInputOption({required this.value, this.label, this.hint});

  final String value;
  final String? label;
  final String? hint;

  String get display => (label != null && label!.isNotEmpty) ? label! : value;

  factory AuthInputOption.fromJson(Map<String, dynamic> j) => AuthInputOption(
    value: j['value'] as String? ?? '',
    label: j['label'] as String?,
    hint: j['hint'] as String?,
  );
}

/// Hides an input until another input holds a given value — Azure asks for
/// `resourceName` only when `endpointType` is `resourceName`. Without this the
/// form would show mutually exclusive fields side by side.
class AuthInputCondition {
  const AuthInputCondition({
    required this.key,
    required this.op,
    required this.value,
  });

  final String key;
  final String op;
  final String value;

  /// Whether the field should be visible given the current answers. An
  /// unrecognised operator shows the field: hiding something the user may
  /// need is worse than showing one field too many.
  bool satisfiedBy(Map<String, String> answers) {
    if (op != 'eq') return true;
    return (answers[key] ?? '') == value;
  }

  static AuthInputCondition? tryParse(Object? raw) {
    if (raw is! Map) return null;
    final m = Map<String, dynamic>.from(raw);
    final key = m['key'] as String?;
    if (key == null || key.isEmpty) return null;
    return AuthInputCondition(
      key: key,
      op: m['op'] as String? ?? 'eq',
      value: m['value'] as String? ?? '',
    );
  }
}

/// One field a method needs before it can run (MADR 0074 D5).
class AuthInput {
  const AuthInput({
    required this.key,
    required this.type,
    this.message,
    this.options = const [],
    this.placeholder,
    this.required = false,
    this.when,
  });

  final String key;
  final String type;
  final String? message;
  final List<AuthInputOption> options;
  final String? placeholder;
  final bool required;
  final AuthInputCondition? when;

  bool get isSelect => type == 'select';

  factory AuthInput.fromJson(Map<String, dynamic> j) => AuthInput(
    key: j['key'] as String? ?? '',
    type: j['type'] as String? ?? 'text',
    message: j['message'] as String?,
    options: ((j['options'] as List?) ?? const [])
        .whereType<Map<dynamic, dynamic>>()
        .map((o) => AuthInputOption.fromJson(Map<String, dynamic>.from(o)))
        .toList(),
    placeholder: j['placeholder'] as String?,
    required: j['required'] == true,
    when: AuthInputCondition.tryParse(j['when']),
  );
}

/// One way to authenticate an upstream.
class AuthMethod {
  const AuthMethod({
    required this.id,
    required this.type,
    required this.label,
    this.inputs = const [],
    this.available = true,
    this.reason = '',
    this.configured = false,
    this.configuredKnown = false,
  });

  final String id;
  final String type;
  final String label;
  final List<AuthInput> inputs;

  /// Whether the daemon on this host can drive the method (MADR 0083 D4).
  /// Absent on the wire — an old daemon — reads as true.
  final bool available;

  /// Why not, when [available] is false: `browser_only`, `device_unsupported`,
  /// `host_oauth`.
  final String reason;

  /// Whether this specific method currently holds a credential the daemon can
  /// see and remove (MADR 0074 P18 step 12).
  final bool configured;

  /// Whether the daemon reported per-method state at all.
  ///
  /// This is not the same question as [configured], and conflating them breaks
  /// older daemons: they send no `configured` key, which decodes as false and
  /// would otherwise look identical to "this method holds nothing". Only when
  /// the key is present may the UI reason about which method owns the
  /// credential.
  final bool configuredKnown;

  bool get isApiKey => type == AuthMethodType.apiKey;
  bool get isDeviceOAuth => type == AuthMethodType.oauthDevice;

  /// Browser OAuth needs a callback to the host's own loopback, which a phone
  /// browser cannot reach. Rendered but disabled until the tunnel workstream.
  bool get isBrowserOAuth => type == AuthMethodType.oauthBrowser;

  /// The client-side floor under [available]: an old daemon sends no
  /// annotation, but a browser method is still not drivable from here.
  bool get isUsable => available && !isBrowserOAuth;

  factory AuthMethod.fromJson(Map<String, dynamic> j) => AuthMethod(
    id: j['id'] as String? ?? '',
    type: j['type'] as String? ?? AuthMethodType.apiKey,
    label: j['label'] as String? ?? '',
    inputs: ((j['inputs'] as List?) ?? const [])
        .whereType<Map<dynamic, dynamic>>()
        .map((i) => AuthInput.fromJson(Map<String, dynamic>.from(i)))
        .toList(),
    available: j['available'] as bool? ?? true,
    configured: j['configured'] as bool? ?? false,
    configuredKnown: j.containsKey('configured'),
    reason: j['reason'] as String? ?? '',
  );
}

/// One model vendor reachable through an agent.
class UpstreamAuth {
  const UpstreamAuth({
    required this.id,
    required this.status,
    this.label,
    this.methods = const [],
  });

  final String id;
  final String status;
  final String? label;
  final List<AuthMethod> methods;

  String get display => (label != null && label!.isNotEmpty) ? label! : id;
  bool get isConfigured => status == AuthStatus.configured;

  /// Whether any advertised method can actually be driven from this phone
  /// against this host (MADR 0083 D4). No methods at all reads as usable —
  /// the long-tail plain-key path.
  bool get hasUsableMethod => methods.isEmpty || methods.any((m) => m.isUsable);

  /// Methods holding a removable credential (MADR 0074 P21 step 3).
  List<AuthMethod> get configuredMethods =>
      methods.where((m) => m.configured).toList();

  /// Whether the daemon reports per-method credential state. False for an
  /// older daemon, which keeps the aggregate remove action.
  bool get hasMethodState => methods.any((m) => m.configuredKnown);

  /// The upstream reports a credential but names no method that owns it, which
  /// means something outside the daemon's reach configured it — Grok's
  /// `XAI_API_KEY` is the real case. Offering a removal here would be a button
  /// that silently does nothing.
  ///
  /// Requires [hasMethodState]: without it, "no method is configured" only
  /// means the daemon never said.
  bool get isExternallyManaged =>
      isConfigured && hasMethodState && configuredMethods.isEmpty;

  factory UpstreamAuth.fromJson(Map<String, dynamic> j) => UpstreamAuth(
    id: j['id'] as String? ?? '',
    status: j['status'] as String? ?? AuthStatus.missing,
    label: j['label'] as String?,
    methods: ((j['methods'] as List?) ?? const [])
        .whereType<Map<dynamic, dynamic>>()
        .map((m) => AuthMethod.fromJson(Map<String, dynamic>.from(m)))
        .toList(),
  );
}

/// An agent's whole credential picture (MADR 0074 D4).
class ProviderAuthInfo {
  const ProviderAuthInfo({
    required this.status,
    this.activeUpstream,
    this.upstreams = const [],
    this.upstreamSwitchUnsupported = false,
    this.backupState,
    this.recoveryAvailable = false,
  });

  final String status;
  final String? activeUpstream;
  final List<UpstreamAuth> upstreams;

  /// True when the agent cannot switch its active upstream, so the phone
  /// offers no switch (MADR 0244 D4). An older daemon never sends it, which
  /// reads as false: today's "may switch".
  final bool upstreamSwitchUnsupported;

  /// The host's credential backup state, one of [BackupState] (MADR 0074
  /// D42). Null for an agent with no credential coordinator and from an older
  /// daemon, which send nothing.
  final String? backupState;

  /// True when the host holds a backup that `mcremote auth-recovery` can
  /// restore (MADR 0074 D42). Absent reads as false.
  final bool recoveryAvailable;

  static ProviderAuthInfo? tryParse(Object? raw) {
    if (raw is! Map) return null;
    final m = Map<String, dynamic>.from(raw);
    final backup = m['backup_state'];
    return ProviderAuthInfo(
      status: m['status'] as String? ?? AuthStatus.missing,
      activeUpstream: m['active_upstream'] as String?,
      upstreams: ((m['upstreams'] as List?) ?? const [])
          .whereType<Map<dynamic, dynamic>>()
          .map((u) => UpstreamAuth.fromJson(Map<String, dynamic>.from(u)))
          .toList(),
      upstreamSwitchUnsupported: m['upstream_switch_unsupported'] == true,
      backupState: backup is String && backup.isNotEmpty ? backup : null,
      recoveryAvailable: m['recovery_available'] == true,
    );
  }
}

/// Credential backup states the daemon reports on an agent's auth block
/// (MADR 0074 D24, D42). The set is the daemon's `provider.Backup*`.
class BackupState {
  static const unmanaged = 'unmanaged';
  static const current = 'current';
  static const pending = 'pending';
  static const loggedOut = 'logged_out';
  static const recoveryRequired = 'recovery_required';
  static const reauthRequired = 'reauth_required';
  static const unsupported = 'unsupported';
}

/// One page of an agent's full upstream catalog (MADR 0074 D16).
///
/// Separate from [ProviderAuthInfo] because the two answer different
/// questions: that one is what is configured and arrives with every provider
/// listing, this one is what *could* be configured — ~185 vendors for the
/// OpenCode-family agents — and is fetched only when the user goes looking for
/// a vendor to add.
class ProviderAuthCatalog {
  const ProviderAuthCatalog({
    required this.providerId,
    this.upstreams = const [],
    this.offset = 0,
    this.total = 0,
    this.truncated = false,
    this.source,
  });

  final String providerId;
  final List<UpstreamAuth> upstreams;
  final int offset;

  /// Entries matching the query across all pages, so the UI can say
  /// "showing 100 of 185" instead of implying the list is complete.
  final int total;

  /// More entries follow this page.
  final bool truncated;

  /// `engine` for a live read, `static` for a table pinned to a CLI version —
  /// a static list can be stale against a newer agent, and the UI says so.
  final String? source;

  bool get isStatic => source == 'static';

  factory ProviderAuthCatalog.fromJson(Map<String, dynamic> j) =>
      ProviderAuthCatalog(
        providerId: j['provider_id'] as String? ?? '',
        upstreams: ((j['upstreams'] as List?) ?? const [])
            .whereType<Map<dynamic, dynamic>>()
            .map((u) => UpstreamAuth.fromJson(Map<String, dynamic>.from(u)))
            .toList(),
        offset: (j['offset'] as num?)?.toInt() ?? 0,
        total: (j['total'] as num?)?.toInt() ?? 0,
        truncated: j['truncated'] == true,
        source: j['source'] as String?,
      );
}

class PermissionOption {
  PermissionOption({
    required this.optionId,
    required this.name,
    this.kind,
    this.description = '',
  });

  final String optionId;
  final String name;
  final String? kind;
  final String description;

  factory PermissionOption.fromJson(Map<String, dynamic> json) {
    return PermissionOption(
      optionId: json['option_id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      kind: json['kind'] as String?,
      description: json['description'] as String? ?? '',
    );
  }
}

/// One item in a multi-question form (`question_request`, MADR 0020 Sprint 1b).
class QuestionItem {
  QuestionItem({
    this.id = '',
    this.header = '',
    this.text = '',
    this.multiple = false,
    this.custom = false,
    this.secret = false,
    this.options = const [],
    this.kind = '',
    this.optional = false,
    this.defaults = const [],
    this.min,
    this.max,
    this.minLength,
    this.maxLength,
    this.minItems,
    this.maxItems,
    this.format = '',
    this.pattern = '',
  });

  final String id;
  final String header;
  final String text;
  final bool multiple;
  final bool custom;
  final bool secret;
  final List<PermissionOption> options;

  /// Typed-form fields (MADR 0191 D4), all absent on a provider that sends
  /// none: then every field is required free text or a choice, as before.
  ///
  /// [kind] is `number` or `integer` for a numeric field.
  final String kind;

  /// The field may be left empty.
  final bool optional;

  /// The prefilled value: one entry, or the selected option ids.
  final List<String> defaults;
  final double? min;
  final double? max;
  final int? minLength;
  final int? maxLength;
  final int? minItems;
  final int? maxItems;

  /// `email`, `uri`, `date` or `date-time`.
  final String format;

  /// A regular expression the text must match.
  final String pattern;

  bool get isNumeric => kind == 'number' || kind == 'integer';

  factory QuestionItem.fromJson(Map<String, dynamic> json) {
    final opts = <PermissionOption>[];
    final rawOpts = json['options'];
    if (rawOpts is List) {
      for (final o in rawOpts) {
        if (o is Map<String, dynamic>) {
          opts.add(PermissionOption.fromJson(o));
        } else if (o is Map) {
          opts.add(PermissionOption.fromJson(Map<String, dynamic>.from(o)));
        }
      }
    }
    return QuestionItem(
      id: json['id'] as String? ?? '',
      header: json['header'] as String? ?? '',
      text: json['text'] as String? ?? '',
      multiple: json['multiple'] == true,
      custom: json['custom'] == true,
      secret: json['secret'] == true,
      options: opts,
      kind: json['kind'] as String? ?? '',
      optional: json['optional'] == true,
      defaults: [
        for (final d in (json['default'] as List?) ?? const [])
          if (d is String) d,
      ],
      min: _asDouble(json['min']),
      max: _asDouble(json['max']),
      minLength: _asInt(json['min_length']),
      maxLength: _asInt(json['max_length']),
      minItems: _asInt(json['min_items']),
      maxItems: _asInt(json['max_items']),
      format: json['format'] as String? ?? '',
      pattern: json['pattern'] as String? ?? '',
    );
  }
}

int? _asInt(Object? v) => v is num && v.isFinite ? v.toInt() : null;

double? _asDouble(Object? v) => v is num && v.isFinite ? v.toDouble() : null;

class AvailableCommand {
  AvailableCommand({required this.name, this.description = '', this.hint = ''});

  final String name;
  final String description;
  final String hint;

  /// Text inserted into the composer when the user picks this command.
  String get insertText {
    final n = name.startsWith('/') ? name : '/$name';
    return '$n ';
  }

  factory AvailableCommand.fromJson(Map<String, dynamic> json) {
    var name = (json['name'] as String? ?? '').trim();
    if (name.startsWith('/')) name = name.substring(1);
    return AvailableCommand(
      name: name,
      description: json['description'] as String? ?? '',
      hint: json['hint'] as String? ?? '',
    );
  }
}

/// One canonical slash command the daemon offers in this session, carried by the
/// `remote_commands` event. Unavailable commands are still sent, with [reason],
/// so the composer can explain instead of silently hiding them.
class RemoteCommand {
  RemoteCommand({
    required this.name,
    this.hint = '',
    this.description = '',
    this.available = false,
    this.reason = '',
  });

  final String name;
  final String hint;
  final String description;
  final bool available;
  final String reason;

  /// The command as an autocomplete entry.
  AvailableCommand get asCommand =>
      AvailableCommand(name: name, description: description, hint: hint);

  factory RemoteCommand.fromJson(Map<String, dynamic> json) {
    var name = (json['name'] as String? ?? '').trim();
    if (name.startsWith('/')) name = name.substring(1);
    return RemoteCommand(
      name: name,
      hint: json['hint'] as String? ?? '',
      description: json['description'] as String? ?? '',
      available: json['available'] == true,
      reason: json['reason'] as String? ?? '',
    );
  }
}

/// One line of an agent plan (ACP `Plan` entry). Carried by the `plan` event.
class PlanEntry {
  PlanEntry({
    required this.content,
    this.status = 'pending',
    this.priority = 'medium',
  });

  final String content;

  /// One of `pending`, `in_progress`, `completed`.
  final String status;

  /// One of `high`, `medium`, `low`.
  final String priority;

  factory PlanEntry.fromJson(Map<String, dynamic> json) {
    return PlanEntry(
      content: json['content'] as String? ?? '',
      status: json['status'] as String? ?? 'pending',
      priority: json['priority'] as String? ?? 'medium',
    );
  }
}

/// One background sub-agent, carried by the `subagents` event.
///
/// Status only. A sub-agent's *output* never reaches the transcript — it
/// reports to the main agent over the engine's own channel and the parent's
/// reply carries the conclusion, so all the client needs is what is running
/// (MADR 0051 Part II).
class SubagentInfo {
  const SubagentInfo({
    required this.id,
    required this.name,
    this.task = '',
    this.status = 'running',
  });

  /// Provider-scoped and opaque: an OpenCode child session id, a grok
  /// `subagent_id`, or a codex agent thread id. Used only as a list key.
  final String id;

  /// The agent's role or kind — `general`, `explore`, …
  final String name;

  /// What it was asked to do; may be empty.
  final String task;

  /// One of `running`, `completed`, `failed`.
  final String status;

  bool get isRunning => status == 'running';

  factory SubagentInfo.fromJson(Map<String, dynamic> json) => SubagentInfo(
    id: json['id'] as String? ?? '',
    name: json['name'] as String? ?? 'subagent',
    task: json['task'] as String? ?? '',
    status: json['status'] as String? ?? 'running',
  );

  @override
  bool operator ==(Object other) =>
      other is SubagentInfo &&
      other.id == id &&
      other.name == name &&
      other.task == task &&
      other.status == status;

  @override
  int get hashCode => Object.hash(id, name, task, status);
}

/// One file change a tool reported (`diffs` on `tool_call` /
/// `tool_call_update`, MADR 0208 D11). [oldText] is empty for a new file.
class ToolDiff {
  const ToolDiff({
    required this.path,
    this.oldText = '',
    required this.newText,
  });

  final String path;
  final String oldText;
  final String newText;

  factory ToolDiff.fromJson(Map<String, dynamic> j) => ToolDiff(
    path: j['path'] as String? ?? '',
    oldText: j['old_text'] as String? ?? '',
    newText: j['new_text'] as String? ?? '',
  );

  Map<String, dynamic> toJson() => {
    'path': path,
    if (oldText.isNotEmpty) 'old_text': oldText,
    'new_text': newText,
  };

  @override
  bool operator ==(Object other) =>
      other is ToolDiff &&
      other.path == path &&
      other.oldText == oldText &&
      other.newText == newText;

  @override
  int get hashCode => Object.hash(path, oldText, newText);
}

/// The whole of a tool output the daemon cut (`session.tool_output_result`).
class ToolOutput {
  const ToolOutput({this.text = '', this.diffs = const []});

  final String text;
  final List<ToolDiff> diffs;

  factory ToolOutput.fromJson(Map<String, dynamic> j) => ToolOutput(
    text: j['text'] as String? ?? '',
    diffs: _mapList(j['diffs'], ToolDiff.fromJson),
  );
}

/// One auto-approved permission inside an `approval_summary` event.
///
/// Auto-approve must not mean invisible: the user has to be able to scroll back
/// and see what ran on their behalf. These are the rows of that audit
/// (MADR 0051 Part I).
class ApprovalItem {
  const ApprovalItem({required this.toolName, this.detail = '', this.time});

  /// `bash`, `file`, `shell`, `mcp`, …
  final String toolName;

  /// A human summary — a command, a path, a pattern list. Never raw tool JSON.
  final String detail;

  /// When the approval happened; null when the daemon omitted or malformed it.
  final DateTime? time;

  /// Collapsed label: `bash (git status)`, or just the tool name when the
  /// daemon had no detail to give.
  String get label => detail.isEmpty ? toolName : '$toolName ($detail)';

  factory ApprovalItem.fromJson(Map<String, dynamic> json) {
    final raw = json['time'];
    return ApprovalItem(
      toolName: json['tool_name'] as String? ?? 'permission',
      detail: json['detail'] as String? ?? '',
      time: raw is String && raw.isNotEmpty ? DateTime.tryParse(raw) : null,
    );
  }

  Map<String, dynamic> toJson() => {
    'tool_name': toolName,
    if (detail.isNotEmpty) 'detail': detail,
    if (time != null) 'time': time!.toIso8601String(),
  };
}

/// One row of a workspace directory listing (MADR 0112 A5).
///
/// [path] is always relative to the session's working directory; the daemon
/// strips upstream absolute paths, so the phone never learns the host layout.
class WorkspaceEntry {
  const WorkspaceEntry({
    required this.name,
    required this.path,
    this.dir = false,
    this.ignored = false,
  });

  final String name;
  final String path;
  final bool dir;
  final bool ignored;

  factory WorkspaceEntry.fromJson(Map<String, dynamic> j) => WorkspaceEntry(
    name: (j['name'] as String?) ?? '',
    path: (j['path'] as String?) ?? '',
    dir: j['dir'] == true,
    ignored: j['ignored'] == true,
  );
}

/// A bounded text view of one workspace file.
///
/// A viewer, not a byte-exact file API: OpenCode returns trimmed content, so
/// this must never be used as a transport for text meant to be written back.
class WorkspaceContent {
  const WorkspaceContent({
    required this.path,
    required this.text,
    this.bytes = 0,
  });

  final String path;
  final String text;
  final int bytes;

  factory WorkspaceContent.fromJson(Map<String, dynamic> j) => WorkspaceContent(
    path: (j['path'] as String?) ?? '',
    text: (j['text'] as String?) ?? '',
    bytes: (j['bytes'] as num?)?.toInt() ?? 0,
  );
}

/// One workspace search hit. [line] and [column] are 1-based when known.
class WorkspaceMatch {
  const WorkspaceMatch({
    required this.path,
    this.line = 0,
    this.column = 0,
    this.text = '',
  });

  final String path;
  final int line;
  final int column;
  final String text;

  factory WorkspaceMatch.fromJson(Map<String, dynamic> j) => WorkspaceMatch(
    path: (j['path'] as String?) ?? '',
    line: (j['line'] as num?)?.toInt() ?? 0,
    column: (j['column'] as num?)?.toInt() ?? 0,
    text: (j['text'] as String?) ?? '',
  );
}

/// A bounded workspace search result.
///
/// [cap] is the limit that actually applied and differs by kind: file search is
/// asked for 100, while text search is capped upstream at 10. Rendering the
/// wrong one would tell the user the search was broader than it was.
class WorkspaceSearchResult {
  const WorkspaceSearchResult({
    required this.kind,
    this.matches = const [],
    this.cap = 0,
    this.truncated = false,
  });

  final String kind;
  final List<WorkspaceMatch> matches;
  final int cap;
  final bool truncated;

  factory WorkspaceSearchResult.fromJson(Map<String, dynamic> j) =>
      WorkspaceSearchResult(
        kind: (j['kind'] as String?) ?? '',
        matches: [
          for (final m in (j['matches'] as List<dynamic>? ?? const []))
            if (m is Map) WorkspaceMatch.fromJson(Map<String, dynamic>.from(m)),
        ],
        cap: (j['cap'] as num?)?.toInt() ?? 0,
        truncated: j['truncated'] == true,
      );
}

/// A file the agent produced, carried on an `artifact` event (MADR 0112 A3).
///
/// At most one of [url] and [data] holds content, and both may be absent: an
/// artifact the daemon could not safely carry still reports its metadata with
/// [truncated] set, so the file is visible even when its content is not.
class ArtifactInfo {
  const ArtifactInfo({
    this.filename = '',
    this.mime = '',
    this.bytes = 0,
    this.url = '',
    this.data = '',
    this.truncated = false,
  });

  final String filename;
  final String mime;
  final int bytes;

  /// A daemon-validated https URL, or empty. Never http:, file: or any other
  /// scheme, and never carries userinfo.
  final String url;

  /// Bounded inline base64 content, or empty.
  final String data;

  /// True when the payload was withheld. Clients must not offer a truncated
  /// artifact as tappable — there is nothing to open.
  final bool truncated;

  bool get hasInlineData => data.isNotEmpty;
  bool get isOpenable => url.isNotEmpty && !truncated;

  /// True when the artifact is an image small enough to preview inline.
  bool get isInlineImage =>
      hasInlineData && mime.toLowerCase().startsWith('image/');

  factory ArtifactInfo.fromJson(Map<String, dynamic> j) => ArtifactInfo(
    filename: (j['filename'] as String?) ?? '',
    mime: (j['mime'] as String?) ?? '',
    bytes: (j['bytes'] as num?)?.toInt() ?? 0,
    url: (j['url'] as String?) ?? '',
    data: (j['data'] as String?) ?? '',
    truncated: j['truncated'] == true,
  );

  /// Cache form. Inline bytes are deliberately dropped: a transcript cache is a
  /// last-N snapshot, not a file store, and persisting artifact payloads would
  /// grow it without bound (MADR 0112, PLAN P5 step 3).
  Map<String, dynamic> toJson() => {
    if (filename.isNotEmpty) 'filename': filename,
    if (mime.isNotEmpty) 'mime': mime,
    if (bytes > 0) 'bytes': bytes,
    if (url.isNotEmpty) 'url': url,
    if (truncated || data.isNotEmpty) 'truncated': true,
  };
}

/// Token/context report carried on `usage_update` events (ACP usage_update):
/// [used] tokens currently in context out of a [size]-token window.
class Usage {
  const Usage({
    required this.used,
    required this.size,
    this.input = 0,
    this.output = 0,
    this.reasoning = 0,
    this.cacheRead = 0,
    this.cacheWrite = 0,
    this.costUsd,
    this.sessionCost,
  });

  final int used;
  final int size;

  /// Latest-turn token buckets (MADR 0112 A4). These describe the most recent
  /// assistant turn, never a cumulative session total — labelling a per-turn
  /// figure as a session total is the error the split avoids. Zero means the
  /// agent reported nothing for that bucket.
  final int input;
  final int output;
  final int reasoning;
  final int cacheRead;
  final int cacheWrite;

  /// Cost of the latest turn in USD, or null when the agent reported none.
  /// A present zero is a real value — a known-free turn — and the two must
  /// stay distinguishable in the UI.
  final double? costUsd;

  /// The agent's own running total for the whole session, in its currency
  /// (MADR 0189). Unlike [costUsd] it is cumulative, so it is never added to
  /// or compared with a turn's cost. Null when the agent reported none.
  final SessionCost? sessionCost;

  /// True when any bucket or cost was reported, so a client can decide whether
  /// an expandable breakdown is worth offering at all.
  bool get hasDetail =>
      input > 0 ||
      output > 0 ||
      reasoning > 0 ||
      cacheRead > 0 ||
      cacheWrite > 0 ||
      costUsd != null;

  /// Fraction of the context window in use, clamped to [0,1]. 0 when the
  /// agent did not report a window size.
  double get fraction => size > 0 ? (used / size).clamp(0.0, 1.0) : 0.0;

  factory Usage.fromJson(Map<String, dynamic> json) {
    return Usage(
      used: (json['used'] as num?)?.toInt() ?? 0,
      size: (json['size'] as num?)?.toInt() ?? 0,
      input: (json['input'] as num?)?.toInt() ?? 0,
      output: (json['output'] as num?)?.toInt() ?? 0,
      reasoning: (json['reasoning'] as num?)?.toInt() ?? 0,
      cacheRead: (json['cache_read'] as num?)?.toInt() ?? 0,
      cacheWrite: (json['cache_write'] as num?)?.toInt() ?? 0,
      costUsd: (json['cost_usd'] as num?)?.toDouble(),
      sessionCost: SessionCost.tryParse(json['session_cost']),
    );
  }

  /// This report with [cost] as its session cost. A report that omits the
  /// cost does not mean it was reset, so the reducer carries the last known
  /// one forward with this (MADR 0189 D3).
  Usage withSessionCost(SessionCost? cost) => Usage(
    used: used,
    size: size,
    input: input,
    output: output,
    reasoning: reasoning,
    cacheRead: cacheRead,
    cacheWrite: cacheWrite,
    costUsd: costUsd,
    sessionCost: cost,
  );

  // The session cost takes part, or a report whose only change is the cost
  // would be dropped as a no-op (MADR 0189 D3).
  @override
  bool operator ==(Object other) =>
      other is Usage &&
      other.used == used &&
      other.size == size &&
      other.sessionCost == sessionCost;

  @override
  int get hashCode => Object.hash(used, size, sessionCost);
}

/// An agent-reported cumulative session cost (MADR 0189). [currency] is an
/// upper-case three-letter code; the phone never converts between currencies.
class SessionCost {
  const SessionCost({required this.amount, required this.currency});

  final double amount;
  final String currency;

  static final _code = RegExp(r'^[A-Z]{3}$');

  /// Parses `session_cost`, or returns null for anything that cannot be shown
  /// honestly: a missing, negative or non-finite amount, or a currency that is
  /// not three ASCII letters. The daemon already checks both; this keeps a
  /// malformed frame from drawing a confident wrong number.
  static SessionCost? tryParse(Object? json) {
    if (json is! Map) return null;
    final amount = json['amount'];
    final currency = json['currency'];
    if (amount is! num || currency is! String) return null;
    final value = amount.toDouble();
    if (!value.isFinite || value < 0) return null;
    final code = currency.toUpperCase();
    if (!_code.hasMatch(code)) return null;
    return SessionCost(amount: value, currency: code);
  }

  /// The cost for display: four decimals under one unit and two from one up,
  /// as the daemon's `/context` writes it. USD reads as dollars; any other
  /// currency keeps its code (MADR 0189 D3).
  String get label {
    final figure = amount.toStringAsFixed(amount >= 1 ? 2 : 4);
    return currency == 'USD' ? '\$$figure' : '$figure $currency';
  }

  @override
  bool operator ==(Object other) =>
      other is SessionCost &&
      other.amount == amount &&
      other.currency == currency;

  @override
  int get hashCode => Object.hash(amount, currency);
}

/// A non-text prompt content block sent with a prompt (ACP image/audio).
/// [kind] is "image" or "audio"; [data] is base64-encoded; [mimeType] is the
/// media type (e.g. "image/png").
class PromptAttachment {
  const PromptAttachment({
    required this.kind,
    required this.mimeType,
    required this.data,
    this.filename = '',
  });

  final String kind;
  final String mimeType;
  final String data;

  /// Optional bare basename. Never a path: the daemon rejects any value
  /// carrying a separator, so a picker must strip directories before staging
  /// (MADR 0112 A2). Empty is valid and is omitted from the wire.
  final String filename;

  Map<String, dynamic> toJson() => {
    'kind': kind,
    'mime_type': mimeType,
    'data': data,
    if (filename.isNotEmpty) 'filename': filename,
  };
}

/// Descriptor for a non-text block sent with a prompt, carried on user_message
/// events (kind + media type; never the payload bytes).
class AttachmentInfo {
  const AttachmentInfo({required this.kind, this.mimeType = ''});

  final String kind;
  final String mimeType;

  factory AttachmentInfo.fromJson(Map<String, dynamic> json) {
    return AttachmentInfo(
      kind: json['kind'] as String? ?? '',
      mimeType: json['mime_type'] as String? ?? '',
    );
  }
}

/// Maps a JSON list to a typed list via [fromJson], tolerating both
/// `Map<String,dynamic>` and plain `Map` elements. Non-list input → empty.
List<T> _mapList<T>(dynamic raw, T Function(Map<String, dynamic>) fromJson) {
  if (raw is! List) return const [];
  final out = <T>[];
  for (final e in raw) {
    if (e is Map<String, dynamic>) {
      out.add(fromJson(e));
    } else if (e is Map) {
      out.add(fromJson(Map<String, dynamic>.from(e)));
    }
  }
  return out;
}

/// Agent capabilities negotiated at ACP initialize, carried on
/// `session_capabilities` events. Gates client UI (e.g. the image-attach
/// button hides when [image] is false).
class SessionCapabilities {
  const SessionCapabilities({
    required this.image,
    required this.audio,
    this.workspaceRead = false,
    this.skillRefresh = false,
    this.shareState = false,
    this.share = false,
    this.shell = false,
    required this.loadSession,
    required this.embeddedContext,
    required this.listSessions,
    required this.closeSession,
    required this.mcpHttp,
    required this.mcpSse,
    required this.mcpAcp,
  });

  final bool image;
  final bool audio;

  /// True when the session can inspect its own working directory read-only
  /// (MADR 0112 A5). The workspace affordance is hidden when false: a provider
  /// without the surface would only ever refuse.
  final bool workspaceRead;

  /// True when the session can recycle its idle engine instance so a newly
  /// authored skill becomes discoverable (MADR 0112 A10).
  final bool skillRefresh;

  /// Whether publication state can be read, and whether the operator
  /// additionally permits changing it. Separate on purpose: an existing public
  /// link stays visible even where mutation is forbidden (MADR 0112 A8).
  final bool shareState;
  final bool share;

  /// Whether the operator permits running a command directly in the session's
  /// working directory. No read-only half: a command either may be run or may
  /// not (MADR 0112 A9).
  final bool shell;
  final bool loadSession;
  final bool embeddedContext;
  final bool listSessions;
  final bool closeSession;
  final bool mcpHttp;
  final bool mcpSse;
  final bool mcpAcp;

  factory SessionCapabilities.fromJson(Map<String, dynamic> json) {
    return SessionCapabilities(
      image: json['image'] == true,
      audio: json['audio'] == true,
      workspaceRead: json['workspace_read'] == true,
      skillRefresh: json['skill_refresh'] == true,
      shareState: json['share_state'] == true,
      share: json['share'] == true,
      shell: json['shell'] == true,
      loadSession: json['load_session'] == true,
      embeddedContext: json['embedded_context'] == true,
      listSessions: json['list_sessions'] == true,
      closeSession: json['close_session'] == true,
      mcpHttp: json['mcp_http'] == true,
      mcpSse: json['mcp_sse'] == true,
      mcpAcp: json['mcp_acp'] == true,
    );
  }

  @override
  bool operator ==(Object other) =>
      other is SessionCapabilities &&
      other.image == image &&
      other.audio == audio &&
      other.workspaceRead == workspaceRead &&
      other.skillRefresh == skillRefresh &&
      other.shareState == shareState &&
      other.share == share &&
      other.shell == shell &&
      other.loadSession == loadSession &&
      other.embeddedContext == embeddedContext &&
      other.listSessions == listSessions &&
      other.closeSession == closeSession &&
      other.mcpHttp == mcpHttp &&
      other.mcpSse == mcpSse &&
      other.mcpAcp == mcpAcp;

  @override
  int get hashCode => Object.hash(
    image,
    audio,
    workspaceRead,
    skillRefresh,
    shareState,
    share,
    shell,
    loadSession,
    embeddedContext,
    listSessions,
    closeSession,
    mcpHttp,
    mcpSse,
    mcpAcp,
  );
}

/// One selectable agent operating mode (ACP SessionMode), carried on
/// `session_mode` events.
class SessionMode {
  const SessionMode({
    required this.id,
    required this.name,
    this.description = '',
    this.dangerous = false,
  });

  final String id;
  final String name;
  final String description;

  /// Whether this mode removes a safety control the user would otherwise
  /// have — today, one that answers permission requests without them.
  ///
  /// The daemon declares this; the UI never infers it from the mode id. Only
  /// the provider knows what a mode costs: a provider may ship an `auto` mode
  /// as its *default* (MADR 0069 D3), so id-matching would alarm on a
  /// perfectly normal state. Defaults to false, which is what every daemon
  /// predating the field sends.
  final bool dangerous;

  factory SessionMode.fromJson(Map<String, dynamic> json) {
    return SessionMode(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      description: json['description'] as String? ?? '',
      dangerous: json['dangerous'] as bool? ?? false,
    );
  }

  Map<String, dynamic> toJson() => {
    'id': id,
    'name': name,
    if (description.isNotEmpty) 'description': description,
    if (dangerous) 'dangerous': true,
  };

  // Value equality so the reducer can return the identical transcript when a
  // re-sent `session_mode` carries nothing new, the way `Usage` and
  // `SessionCapabilities` already do (MADR 0042 D8).
  @override
  // `dangerous` participates in equality: without it, a mode list that differs
  // *only* in that flag compares equal, the reducer discards the update as
  // "nothing new", and the chip never changes — silently defeating the whole
  // point of the flag.
  bool operator ==(Object other) =>
      other is SessionMode &&
      other.id == id &&
      other.name == name &&
      other.description == description &&
      other.dangerous == dangerous;

  @override
  int get hashCode => Object.hash(id, name, description, dangerous);
}

/// Bounded Codex thread-goal snapshot on `session_goal` (MADR 0080 D16).
class SessionGoal {
  const SessionGoal({
    this.objective = '',
    this.status = '',
    this.tokenBudget = 0,
    this.tokenUsage = 0,
  });

  final String objective;
  final String status;
  final int tokenBudget;
  final int tokenUsage;

  factory SessionGoal.fromJson(Map<String, dynamic> json) => SessionGoal(
    objective: json['objective'] as String? ?? '',
    status: json['status'] as String? ?? '',
    tokenBudget: (json['token_budget'] as num?)?.toInt() ?? 0,
    tokenUsage: (json['token_usage'] as num?)?.toInt() ?? 0,
  );

  Map<String, dynamic> toJson() => {
    'objective': objective,
    'status': status,
    if (tokenBudget > 0) 'token_budget': tokenBudget,
    if (tokenUsage > 0) 'token_usage': tokenUsage,
  };

  String get displayObjective {
    final runes = objective.runes.toList();
    if (runes.length <= 160) return objective;
    return '${String.fromCharCodes(runes.take(160))}…';
  }
}

/// One Codex (or compatible) collaboration preset on `collaboration_mode`.
/// Distinct from [SessionMode]: Plan is not an autonomy/permission mode.
class CollaborationMode {
  const CollaborationMode({
    required this.id,
    required this.name,
    this.description = '',
  });

  final String id;
  final String name;
  final String description;

  factory CollaborationMode.fromJson(Map<String, dynamic> json) {
    return CollaborationMode(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      description: json['description'] as String? ?? '',
    );
  }

  Map<String, dynamic> toJson() => {
    'id': id,
    'name': name,
    if (description.isNotEmpty) 'description': description,
  };

  @override
  bool operator ==(Object other) =>
      other is CollaborationMode &&
      other.id == id &&
      other.name == name &&
      other.description == description;

  @override
  int get hashCode => Object.hash(id, name, description);
}

/// One choice in a select-kind [ConfigOption].
class ConfigOptionValue {
  const ConfigOptionValue({
    required this.id,
    required this.name,
    this.group = '',
  });

  final String id;
  final String name;

  /// The group the agent listed this value under, in a grouped select; empty
  /// when the select is not grouped (MADR 0208 D3).
  final String group;

  factory ConfigOptionValue.fromJson(Map<String, dynamic> json) {
    return ConfigOptionValue(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      group: json['group'] as String? ?? '',
    );
  }

  @override
  bool operator ==(Object other) =>
      other is ConfigOptionValue &&
      other.id == id &&
      other.name == name &&
      other.group == group;

  @override
  int get hashCode => Object.hash(id, name, group);
}

/// One agent-defined session config option (ACP SessionConfigOption), carried
/// on `session_config` events. [kind] is "select" or "boolean".
class ConfigOption {
  const ConfigOption({
    required this.id,
    required this.name,
    required this.kind,
    this.description = '',
    this.category = '',
    this.currentValue = '',
    this.boolValue = false,
    this.values = const [],
  });

  final String id;
  final String name;
  final String kind;
  final String description;

  /// The agent's semantic category (`model`, `mode`, `thought_level`, or one
  /// the agent names), for layout only; empty when it gave none.
  final String category;

  /// Selected value id for a select option.
  final String currentValue;

  /// State for a boolean option.
  final bool boolValue;

  /// Choices for a select option.
  final List<ConfigOptionValue> values;

  bool get isBoolean => kind == 'boolean';

  factory ConfigOption.fromJson(Map<String, dynamic> json) {
    final vals = <ConfigOptionValue>[];
    final raw = json['values'];
    if (raw is List) {
      for (final v in raw) {
        if (v is Map) {
          vals.add(ConfigOptionValue.fromJson(Map<String, dynamic>.from(v)));
        }
      }
    }
    return ConfigOption(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      kind: json['kind'] as String? ?? 'select',
      description: json['description'] as String? ?? '',
      category: json['category'] as String? ?? '',
      currentValue: json['current_value'] as String? ?? '',
      boolValue: json['bool_value'] == true,
      values: vals,
    );
  }

  // See [SessionMode] — value equality lets `session_config` no-op cleanly.
  @override
  bool operator ==(Object other) =>
      other is ConfigOption &&
      other.id == id &&
      other.name == name &&
      other.kind == kind &&
      other.description == description &&
      other.category == category &&
      other.currentValue == currentValue &&
      other.boolValue == boolValue &&
      _listEquals(other.values, values);

  @override
  int get hashCode => Object.hash(
    id,
    name,
    kind,
    description,
    category,
    currentValue,
    boolValue,
    Object.hashAll(values),
  );
}

bool _listEquals<T>(List<T> a, List<T> b) {
  if (identical(a, b)) return true;
  if (a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (a[i] != b[i]) return false;
  }
  return true;
}

class SessionEvent {
  SessionEvent({
    required this.type,
    required this.sessionId,
    this.timestamp,
    this.status,
    this.title,
    this.noticeSeverity,
    this.noticeTitle,
    this.noticeDescription,
    this.resultMethod,
    this.compactionId,
    this.compactionStatus,
    this.compactionSummary,
    this.compactionError,
    this.compactionTruncated = false,
    this.planId,
    this.planKind,
    this.planContent,
    this.planTruncated = false,
    this.planRemoved = false,
    this.text,
    this.toolId,
    this.toolName,
    this.toolKind,
    this.toolTruncated = false,
    this.diffs = const [],
    this.error,
    this.errorKind,
    this.retryAt,
    this.limitScope,
    this.limitWindowMinutes,
    this.limitProvider,
    this.limitCode,
    this.permissionId,
    this.options = const [],
    this.questionId,
    this.questions = const [],
    this.allowDecline = false,
    this.commands = const [],
    this.remoteCommands = const [],
    this.plan = const [],
    this.subagents = const [],
    this.approvalGroupId,
    this.approvals = const [],
    this.agentSessionId,
    this.stopReason,
    this.usage,
    this.capabilities,
    this.modes = const [],
    this.currentModeId,
    this.collaborationModes = const [],
    this.currentCollaborationModeId,
    this.goal,
    this.configOptions = const [],
    this.attachments = const [],
    this.seq = 0,
    this.replay = false,
    this.timedOut = false,
    this.codex,
    this.nativeMessageId,
    this.nativePartId,
    this.removeFromSeq = 0,
    this.removeToSeq = 0,
    this.replace = false,
    this.artifact,
  });

  final String type;
  final String sessionId;

  /// On a `transcript_remove`, the range of host sequence numbers whose
  /// events' rows are removed: an undone turn, whose rows share no native id
  /// (0214 MADR, added at P6e). 0 when the tombstone names a native id instead.
  final int removeFromSeq;
  final int removeToSeq;

  /// The agent's own identity for a transcript-bearing event (MADR 0112 A3).
  /// Null when the provider supplies none; such rows keep the previous
  /// append-only behaviour and are never matched by identity.
  final String? nativeMessageId;
  final String? nativePartId;

  /// The file an `artifact` event carries; null on every other event.
  final ArtifactInfo? artifact;

  /// True when this is an authoritative full snapshot of the identified part —
  /// discard what is held for that identity and take this. False is an append
  /// delta. Replay and full `message.part.updated` frames are snapshots.
  final bool replace;

  final DateTime? timestamp;
  final String? status;
  final String? title;

  /// An agent's own notice, on `agent_notice` events (MADR 0188): `info`,
  /// `warning` or `error` as the agent sent it, its stand-alone title, and
  /// optional detail. Null on every other event.
  final String? noticeSeverity;
  final String? noticeTitle;
  final String? noticeDescription;

  /// The engine method whose answer is in [text], on `engine_result` events
  /// (MADR 0208 D12). Null on every other event.
  final String? resultMethod;

  /// One state of an agent's context compaction, on `compaction` events
  /// (MADR 0190): its ID, its status as the agent sent it, the summary text so
  /// far, its error, and whether the daemon cut the summary at its bound.
  /// Several events describe one compaction; the reducer folds them by ID.
  final String? compactionId;
  final String? compactionStatus;
  final String? compactionSummary;
  final String? compactionError;
  final bool compactionTruncated;

  /// One of an agent's identified plans, on `identified_plan` events (MADR
  /// 0192): its ID, its shape (`items` or `markdown`; the `file` shape left
  /// in v0.27, MADR 0249 Amendment A), a Markdown plan's text and whether the
  /// daemon cut it, and whether the agent removed the plan. An items plan's
  /// tasks arrive in [plan].
  final String? planId;
  final String? planKind;
  final String? planContent;
  final bool planTruncated;
  final bool planRemoved;
  final String? text;
  final String? toolId;
  final String? toolName;

  /// ACP tool-kind classification (`execute`, `edit`, `read`, `search`, …).
  /// Used to group actions in the transcript; null when the agent omitted it.
  final String? toolKind;

  /// The daemon cut this tool event's [text] or [diffs] for the phone
  /// (`truncated`, MADR 0208 D11); `session.tool_output` returns the whole.
  final bool toolTruncated;

  /// The file changes a tool reported, on `tool_call` / `tool_call_update`.
  final List<ToolDiff> diffs;
  final String? error;

  /// Daemon classification of an error event: `quota` (hard usage/credit
  /// limit) or `rate_limit` (transient throttling). Null for generic errors.
  final String? errorKind;

  /// When the quota/rate limit is expected to reset, if the provider's
  /// message said so.
  final DateTime? retryAt;

  /// Which limit a `quota` or `rate_limit` error hit, as far as the agent's
  /// error says (MADR 0243): `rate`, `window`, `daily`, `weekly`, `monthly`,
  /// `credits`, `free_tier` or `plan`, an open set; null when unknown.
  final String? limitScope;

  /// A `window` scope's stated length in minutes, such as 300.
  final int? limitWindowMinutes;

  /// The upstream the agent named, such as `opencode-zen`.
  final String? limitProvider;

  /// The provider's own error code, such as `FreeUsageLimitError`.
  final String? limitCode;
  final String? permissionId;
  final List<PermissionOption> options;

  /// Engine request id on `question_request` / `question_resolved`.
  final String? questionId;

  /// Multi-question form body on `question_request`.
  final List<QuestionItem> questions;

  /// The form's provider can return an explicit decline, so offer one beside
  /// cancel (`question_request`, MADR 0191 D3).
  final bool allowDecline;
  final List<AvailableCommand> commands;

  /// Canonical daemon commands on `remote_commands` events; empty otherwise.
  final List<RemoteCommand> remoteCommands;

  /// Full current plan, carried by the `plan` event (replace-semantics).
  final List<PlanEntry> plan;

  /// Full current sub-agent set, carried by the `subagents` event
  /// (replace-semantics — an event with none means *clear*, as with `plan`).
  final List<SubagentInfo> subagents;

  /// Stable upsert key on `approval_summary` events. Events sharing it replace
  /// one another — the client must NOT append, or it renders the same
  /// approvals again on every event (MADR 0051 Part I).
  final String? approvalGroupId;

  /// Every permission auto-approved so far this turn, on `approval_summary`
  /// events. Replace-semantics: each event carries the full list.
  final List<ApprovalItem> approvals;
  final String? agentSessionId;
  final String? stopReason;

  /// Token/context report on `usage_update` events; null on all others.
  final Usage? usage;

  /// Agent capabilities on `session_capabilities` events; null otherwise.
  final SessionCapabilities? capabilities;

  /// Available modes on `session_mode` events (empty on a current-only update).
  final List<SessionMode> modes;

  /// Active mode id on `session_mode` events; null otherwise.
  final String? currentModeId;

  /// Collaboration catalog on `collaboration_mode` events (empty on
  /// a current-only update).
  final List<CollaborationMode> collaborationModes;

  /// Active collaboration-mode id on `collaboration_mode` events.
  final String? currentCollaborationModeId;

  /// Current thread goal on `session_goal` events; null when cleared.
  final SessionGoal? goal;

  /// Config options on `session_config` events; empty otherwise.
  final List<ConfigOption> configOptions;

  /// Non-text attachment descriptors on `user_message` events; empty otherwise.
  final List<AttachmentInfo> attachments;

  /// Per-session monotonic sequence stamped by the daemon (0 = unstamped).
  /// Usable to dedupe the live-broadcast/history-replay overlap on reconnect.
  final int seq;

  /// True when the agent re-emitted this event while loading an existing
  /// conversation (session resume). Such events rebuild history; they must
  /// never be appended to a transcript that already has content.
  final bool replay;

  /// True when a permission resolution was caused by the daemon timeout.
  final bool timedOut;

  final CodexEventPayload? codex;

  /// This event with [text] replaced, every other field carried over.
  ///
  /// Used to fold a run of adjacent streaming chunks into one apply
  /// (TranscriptsNotifier), which is what keeps the reducer's per-chunk string
  /// copy from scaling with the number of chunks.
  SessionEvent withText(String text) => SessionEvent(
    type: type,
    sessionId: sessionId,
    timestamp: timestamp,
    status: status,
    title: title,
    text: text,
    toolId: toolId,
    toolName: toolName,
    toolKind: toolKind,
    toolTruncated: toolTruncated,
    diffs: diffs,
    error: error,
    errorKind: errorKind,
    retryAt: retryAt,
    limitScope: limitScope,
    limitWindowMinutes: limitWindowMinutes,
    limitProvider: limitProvider,
    limitCode: limitCode,
    permissionId: permissionId,
    options: options,
    questionId: questionId,
    questions: questions,
    commands: commands,
    remoteCommands: remoteCommands,
    plan: plan,
    subagents: subagents,
    approvalGroupId: approvalGroupId,
    approvals: approvals,
    agentSessionId: agentSessionId,
    stopReason: stopReason,
    usage: usage,
    capabilities: capabilities,
    modes: modes,
    currentModeId: currentModeId,
    collaborationModes: collaborationModes,
    currentCollaborationModeId: currentCollaborationModeId,
    configOptions: configOptions,
    attachments: attachments,
    seq: seq,
    replay: replay,
    codex: codex,
    removeFromSeq: removeFromSeq,
    removeToSeq: removeToSeq,
  );

  factory SessionEvent.fromJson(Map<String, dynamic> json) {
    DateTime? ts;
    final t = json['timestamp'];
    if (t is String) ts = DateTime.tryParse(t);
    DateTime? retryAt;
    final r = json['retry_at'];
    if (r is String) retryAt = DateTime.tryParse(r);

    final opts = <PermissionOption>[];
    final rawOpts = json['options'];
    if (rawOpts is List) {
      for (final o in rawOpts) {
        if (o is Map<String, dynamic>) {
          opts.add(PermissionOption.fromJson(o));
        } else if (o is Map) {
          opts.add(PermissionOption.fromJson(Map<String, dynamic>.from(o)));
        }
      }
    }

    final cmds = <AvailableCommand>[];
    final rawCmds = json['commands'];
    if (rawCmds is List) {
      for (final c in rawCmds) {
        if (c is Map<String, dynamic>) {
          cmds.add(AvailableCommand.fromJson(c));
        } else if (c is Map) {
          cmds.add(AvailableCommand.fromJson(Map<String, dynamic>.from(c)));
        }
      }
    }

    // `plan` events carry the full current plan under `entries`, mirroring how
    // `available_commands` carries `commands`.
    final plan = <PlanEntry>[];
    final rawPlan = json['entries'];
    if (rawPlan is List) {
      for (final e in rawPlan) {
        if (e is Map<String, dynamic>) {
          plan.add(PlanEntry.fromJson(e));
        } else if (e is Map) {
          plan.add(PlanEntry.fromJson(Map<String, dynamic>.from(e)));
        }
      }
    }

    final questions = <QuestionItem>[];
    final rawQuestions = json['questions'];
    if (rawQuestions is List) {
      for (final q in rawQuestions) {
        if (q is Map<String, dynamic>) {
          questions.add(QuestionItem.fromJson(q));
        } else if (q is Map) {
          questions.add(QuestionItem.fromJson(Map<String, dynamic>.from(q)));
        }
      }
    }

    return SessionEvent(
      type: json['type'] as String? ?? '',
      sessionId: json['session_id'] as String? ?? '',
      timestamp: ts,
      status: json['status'] as String?,
      title: json['title'] as String?,
      noticeSeverity: json['notice_severity'] as String?,
      noticeTitle: json['notice_title'] as String?,
      noticeDescription: json['notice_description'] as String?,
      resultMethod: json['result_method'] as String?,
      compactionId: json['compaction_id'] as String?,
      compactionStatus: json['compaction_status'] as String?,
      compactionSummary: json['compaction_summary'] as String?,
      compactionError: json['compaction_error'] as String?,
      compactionTruncated: json['compaction_truncated'] == true,
      planId: json['plan_id'] as String?,
      planKind: json['plan_kind'] as String?,
      planContent: json['plan_content'] as String?,
      planTruncated: json['plan_truncated'] == true,
      planRemoved: json['plan_removed'] == true,
      text: json['text'] as String?,
      toolId: json['tool_id'] as String?,
      toolName: json['tool_name'] as String?,
      toolKind: json['tool_kind'] as String?,
      toolTruncated: json['truncated'] == true,
      diffs: _mapList(json['diffs'], ToolDiff.fromJson),
      error: json['error'] as String?,
      errorKind: json['error_kind'] as String?,
      retryAt: retryAt,
      limitScope: json['limit_scope'] as String?,
      limitWindowMinutes: (json['limit_window_minutes'] as num?)?.toInt(),
      limitProvider: json['limit_provider'] as String?,
      limitCode: json['limit_code'] as String?,
      permissionId: json['permission_id'] as String?,
      options: opts,
      questionId: json['question_id'] as String?,
      questions: questions,
      allowDecline: json['allow_decline'] == true,
      commands: cmds,
      remoteCommands: _mapList(json['remote_commands'], RemoteCommand.fromJson),
      plan: plan,
      subagents: _mapList(json['subagents'], SubagentInfo.fromJson),
      approvalGroupId: json['approval_group_id'] as String?,
      approvals: _mapList(json['approvals'], ApprovalItem.fromJson),
      agentSessionId: json['agent_session_id'] as String?,
      stopReason: json['stop_reason'] as String?,
      usage: switch (json['usage']) {
        final Map<String, dynamic> u => Usage.fromJson(u),
        final Map<dynamic, dynamic> u => Usage.fromJson(
          Map<String, dynamic>.from(u),
        ),
        _ => null,
      },
      capabilities: switch (json['capabilities']) {
        final Map<String, dynamic> c => SessionCapabilities.fromJson(c),
        final Map<dynamic, dynamic> c => SessionCapabilities.fromJson(
          Map<String, dynamic>.from(c),
        ),
        _ => null,
      },
      modes: _mapList(json['modes'], SessionMode.fromJson),
      currentModeId: json['current_mode_id'] as String?,
      collaborationModes: _mapList(
        json['collaboration_modes'],
        CollaborationMode.fromJson,
      ),
      currentCollaborationModeId:
          json['current_collaboration_mode_id'] as String?,
      goal: switch (json['goal']) {
        final Map<String, dynamic> g => SessionGoal.fromJson(g),
        final Map<dynamic, dynamic> g => SessionGoal.fromJson(
          Map<String, dynamic>.from(g),
        ),
        _ => null,
      },
      configOptions: _mapList(json['config_options'], ConfigOption.fromJson),
      attachments: _mapList(json['attachments'], AttachmentInfo.fromJson),
      seq: (json['seq'] as num?)?.toInt() ?? 0,
      nativeMessageId: json['native_message_id'] as String?,
      nativePartId: json['native_part_id'] as String?,
      removeFromSeq: (json['remove_from_seq'] as num?)?.toInt() ?? 0,
      removeToSeq: (json['remove_to_seq'] as num?)?.toInt() ?? 0,
      replace: json['replace'] == true,
      artifact: switch (json['artifact']) {
        final Map<String, dynamic> m => ArtifactInfo.fromJson(m),
        final Map<dynamic, dynamic> m => ArtifactInfo.fromJson(
          Map<String, dynamic>.from(m),
        ),
        _ => null,
      },
      replay: json['replay'] == true,
      timedOut: json['timed_out'] == true,
      codex: switch (json['codex']) {
        final Map<String, dynamic> c => CodexEventPayload.fromJson(c),
        final Map<dynamic, dynamic> c => CodexEventPayload.fromJson(
          Map<String, dynamic>.from(c),
        ),
        _ => null,
      },
    );
  }
}

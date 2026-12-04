// Field-by-field dumps of SessionEvent and SessionTranscript for the wire
// parity tests (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md,
// D1 and D2). Each dump names every constructor parameter; the tests check
// that against the class's source, so a new field fails until it is compared.
import 'dart:io';

import 'package:magic_cli_remote/data/chat/chat_models.dart';
import 'package:magic_cli_remote/data/protocol/models.dart';

/// The `this.` parameters of [className]'s unnamed constructor in [path].
Set<String> constructorParams(String path, String className) {
  final src = File(path).readAsStringSync();
  final m = RegExp(
    '^  (?:const )?$className\\(\\{',
    multiLine: true,
  ).firstMatch(src);
  final start = m?.start ?? -1;
  if (start < 0) throw StateError('no $className({ in $path');
  return RegExp(r'this\.(\w+)')
      .allMatches(src.substring(start, src.indexOf('});', start)))
      .map((m) => m.group(1)!)
      .toSet();
}

/// Every SessionEvent field. A nested object is compared by presence or
/// length here, and by its plain JSON against the frame's subtree in D1.
Map<String, Object?> dumpEvent(SessionEvent e) => {
  'type': e.type,
  'sessionId': e.sessionId,
  'timestamp': e.timestamp,
  'status': e.status,
  'title': e.title,
  'noticeSeverity': e.noticeSeverity,
  'noticeTitle': e.noticeTitle,
  'noticeDescription': e.noticeDescription,
  'resultMethod': e.resultMethod,
  'compactionId': e.compactionId,
  'compactionStatus': e.compactionStatus,
  'compactionSummary': e.compactionSummary,
  'compactionError': e.compactionError,
  'compactionTruncated': e.compactionTruncated,
  'planId': e.planId,
  'planKind': e.planKind,
  'planContent': e.planContent,
  'planTruncated': e.planTruncated,
  'planRemoved': e.planRemoved,
  'text': e.text,
  'toolId': e.toolId,
  'toolName': e.toolName,
  'toolKind': e.toolKind,
  'toolTruncated': e.toolTruncated,
  'diffs': e.diffs.length,
  'error': e.error,
  'errorKind': e.errorKind,
  'retryAt': e.retryAt,
  'limitScope': e.limitScope,
  'limitWindowMinutes': e.limitWindowMinutes,
  'limitProvider': e.limitProvider,
  'limitCode': e.limitCode,
  'permissionId': e.permissionId,
  'options': e.options.length,
  'questionId': e.questionId,
  'questions': e.questions.length,
  'allowDecline': e.allowDecline,
  'commands': e.commands.length,
  'remoteCommands': e.remoteCommands.length,
  'plan': e.plan.length,
  'subagents': e.subagents.length,
  'approvalGroupId': e.approvalGroupId,
  'approvals': e.approvals.length,
  'agentSessionId': e.agentSessionId,
  'stopReason': e.stopReason,
  'usage': e.usage != null,
  'capabilities': e.capabilities != null,
  'modes': e.modes.length,
  'currentModeId': e.currentModeId,
  'collaborationModes': e.collaborationModes.length,
  'currentCollaborationModeId': e.currentCollaborationModeId,
  'goal': e.goal != null,
  'configOptions': e.configOptions.length,
  'attachments': e.attachments.length,
  'seq': e.seq,
  'replay': e.replay,
  'timedOut': e.timedOut,
  'codex': e.codex != null,
  'nativeMessageId': e.nativeMessageId,
  'nativePartId': e.nativePartId,
  'removeFromSeq': e.removeFromSeq,
  'removeToSeq': e.removeToSeq,
  'replace': e.replace,
  'artifact': e.artifact != null,
};

List<Object?> _entries(List<PlanEntry> l) => [
  for (final p in l) [p.content, p.status, p.priority],
];

/// Every SessionTranscript field, with the nested values each holds.
Map<String, Object?> dumpTranscript(SessionTranscript t) => {
  'sessionId': t.sessionId,
  'items': [for (final i in t.items) i.toJson()],
  'status': t.status,
  'pendingPermissions': {
    for (final MapEntry(:key, :value) in t.pendingPermissions.entries)
      key: dumpEvent(value),
  },
  'pendingQuestions': {
    for (final MapEntry(:key, :value) in t.pendingQuestions.entries)
      key: dumpEvent(value),
  },
  'cancelAnnounced': t.cancelAnnounced,
  'toolIndex': t.toolIndex,
  'commands': [
    for (final c in t.commands) [c.name, c.description, c.hint],
  ],
  'remoteCommands': [
    for (final c in t.remoteCommands)
      [c.name, c.hint, c.description, c.available, c.reason],
  ],
  'plan': _entries(t.plan),
  'identifiedPlans': {
    for (final MapEntry(:key, :value) in t.identifiedPlans.entries)
      key: [
        value.id,
        value.kind,
        _entries(value.entries),
        value.content,
        value.truncated,
      ],
  },
  'planOrder': t.planOrder,
  'subagents': [
    for (final s in t.subagents) [s.id, s.name, s.task, s.status],
  ],
  'usage': t.usage,
  'capabilities': t.capabilities,
  'modes': [for (final m in t.modes) m.toJson()],
  'currentModeId': t.currentModeId,
  'collaborationModes': [for (final m in t.collaborationModes) m.toJson()],
  'currentCollaborationModeId': t.currentCollaborationModeId,
  'goal': t.goal?.toJson(),
  'configOptions': t.configOptions,
  'nextSeq': t.nextSeq,
  'growableItems': t.growableItems,
  'sealedTail': t.sealedTail,
  'diagnosticsChangedSeq': t.diagnosticsChangedSeq,
};

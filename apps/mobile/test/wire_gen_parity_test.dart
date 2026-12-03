// Rows D1, D3 and D4 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md
// (AD65, AD66): the generated parser and its toSessionEvent() against today's
// hand-written SessionEvent.fromJson, frame by frame over the wire corpus.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/models.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';

const corpusDir = '../../testdata/wire-corpus';

/// Every corpus frame, as (case/line, text).
List<(String, String)> corpusFrames() {
  final cases = Directory(corpusDir).listSync().whereType<Directory>().toList()
    ..sort((a, b) => a.path.compareTo(b.path));
  return [
    for (final c in cases)
      for (final (i, line) in File(
        '${c.path}/events.jsonl',
      ).readAsLinesSync().indexed)
        if (line.isNotEmpty)
          ('${c.uri.pathSegments.reversed.skip(1).first}:${i + 1}', line),
  ];
}

/// Every SessionEvent field. A nested object is compared by presence or
/// length here, and by its plain JSON against the frame's subtree below.
Map<String, Object?> dump(SessionEvent e) => {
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

/// Frames for the nested defs no corpus case holds (the branch audit, P4): each
/// is written in Go's key order with every field Go always writes.
const syntheticFrames = <(String, String)>[
  (
    'session_mode with modes',
    '{"type":"session_mode","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
        '"modes":[{"id":"ask","name":"Ask","description":"Asks first","dangerous":true},'
        '{"id":"code","name":"Code"}],"current_mode_id":"ask"}',
  ),
  (
    'tool_call with diffs',
    '{"type":"tool_call","session_id":"s","timestamp":"2026-01-01T00:00:00Z","status":"running",'
        '"tool_id":"t1","tool_name":"edit","tool_kind":"edit",'
        '"diffs":[{"path":"a.go","old_text":"x","new_text":"y"},{"path":"b.go","new_text":""}]}',
  ),
  (
    'tool_call_update with diffs',
    '{"type":"tool_call_update","session_id":"s","timestamp":"2026-01-01T00:00:00Z","status":"completed",'
        '"tool_id":"t1","diffs":[{"path":"a.go","new_text":"y"}]}',
  ),
  (
    'question_request with a typed question',
    '{"type":"question_request","session_id":"s","timestamp":"2026-01-01T00:00:00Z","status":"pending",'
        '"question_id":"q","questions":[{"id":"n","header":"How many","text":"Pick","multiple":true,'
        '"custom":true,"secret":true,"options":[{"option_id":"a","name":"A","description":"first"}],"kind":"number",'
        '"optional":true,"default":["1"],"min":1,"max":9.5,"min_length":1,"max_length":5,'
        '"min_items":1,"max_items":3,"format":"email","pattern":"^a"}],"allow_decline":true}',
  ),
  (
    'error with a usage limit',
    '{"type":"error","session_id":"s","timestamp":"2026-01-01T00:00:00Z","error":"limited",'
        '"error_kind":"usage_limit","retry_at":"2026-01-01T00:05:00Z","limit_scope":"session",'
        '"limit_window_minutes":300,"limit_provider":"codex","limit_code":"x"}',
  ),
  (
    'user_message with attachments',
    '{"type":"user_message","session_id":"s","timestamp":"2026-01-01T00:00:00Z","text":"see",'
        '"attachments":[{"kind":"image","mime_type":"image/png"},{"kind":"file"}]}',
  ),
  (
    'artifact',
    '{"type":"artifact","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
        '"artifact":{"filename":"a.txt","mime":"text/plain","bytes":3,"url":"https://x.invalid/a",'
        '"data":"YWJj","truncated":true}}',
  ),
];

/// D1's comparison of one frame (AD65).
void expectParity(String name, String line) {
  final json = jsonDecode(line) as Map<String, dynamic>;
  final hand = SessionEvent.fromJson(json);
  final gen = WireEvent.decode(line);
  expect(gen, isNot(isA<WireUnknown>()), reason: '[D1] $name: a known type');
  expect(gen.type, json['type'], reason: '[D1] $name: its type');
  expect(
    (gen as dynamic).timestampTime,
    hand.timestamp,
    reason: '[D1] $name: the DateTime getter (AD64)',
  );
  expect(dump(gen.toSessionEvent()), dump(hand), reason: '[D1] $name');
  final wire = gen.toWire();
  for (final MapEntry(:key, :value) in json.entries) {
    if (value is Map || value is List) {
      expect(
        wirePlain(wire[key]),
        value,
        reason: '[D1] $name: nested $key against the frame',
      );
    }
  }
}

void main() {
  final frames = corpusFrames();

  test('[D1] the corpus is there to compare', () {
    expect(frames.length, greaterThan(30), reason: '[D1] read $corpusDir');
  });

  test('[D1] dump compares every SessionEvent constructor parameter', () {
    final src = File('lib/data/protocol/models.dart').readAsStringSync();
    final start = src.indexOf('  SessionEvent({');
    final params = RegExp(r'this\.(\w+)')
        .allMatches(src.substring(start, src.indexOf('});', start)))
        .map((m) => m.group(1))
        .toSet();
    final probe = SessionEvent(type: 't', sessionId: 's');
    expect(
      dump(probe).keys.toSet(),
      params,
      reason: '[D1] a new field must be compared',
    );
  });

  for (final (name, line) in frames) {
    test('[D1] $name: toSessionEvent() equals SessionEvent.fromJson', () {
      expectParity(name, line);
    });
  }

  for (final (name, line) in syntheticFrames) {
    test('[D1] $name: toSessionEvent() equals SessionEvent.fromJson', () {
      expectParity(name, line);
      expect(
        wireEncode(WireEvent.decode(line).toWire()),
        line,
        reason: '[D1] $name: written back as received',
      );
    });
  }

  test('[D3] an unknown enum value is kept as received', () {
    const line =
        '{"type":"identified_plan","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
        '"entries":[{"content":"a","status":"blocked","priority":"urgent"}],'
        '"plan_id":"p","plan_kind":"file"}';
    final ev = WireEvent.decode(line);
    expect(ev, isA<WireIdentifiedPlanEvent>(), reason: '[D3]');
    final plan = ev as WireIdentifiedPlanEvent;
    expect(plan.planKind, 'file', reason: '[D3] plan_kind');
    expect(
      WireIdentifiedPlanPlanKind.all,
      isNot(contains('file')),
      reason: '[D3] outside the list',
    );
    expect(plan.entries!.single.status, 'blocked', reason: '[D3] entry status');
    expect(
      plan.entries!.single.priority,
      'urgent',
      reason: '[D3] entry priority',
    );
    expect(
      ev.toSessionEvent().planKind,
      'file',
      reason: '[D3] carried to SessionEvent',
    );
    expect(
      wireEncode(ev.toWire()),
      line,
      reason: '[D3] written back as received',
    );
  });

  test('[D4] an unknown event type is WireUnknown and ignored as today', () {
    const line =
        '{"type":"future_event","session_id":"s","timestamp":"2026-01-01T00:00:00Z","novel":{"x":[1,2.5]}}';
    final ev = WireEvent.decode(line);
    expect(ev, isA<WireUnknown>(), reason: '[D4]');
    expect(ev.type, 'future_event', reason: '[D4] type kept');
    expect(wireEncode(ev.toWire()), line, reason: '[D4] kept whole');
    final se = ev.toSessionEvent();
    final today = SessionEvent.fromJson(
      jsonDecode(line) as Map<String, dynamic>,
    );
    expect(
      dump(se),
      dump(today),
      reason: '[D4] the same SessionEvent as today',
    );
  });

  test('[D4] a frame that is not an object is an empty WireUnknown', () {
    final ev = WireEvent.decode('[1]');
    expect(ev, isA<WireUnknown>(), reason: '[D4]');
    expect(ev.type, '', reason: '[D4]');
  });
}

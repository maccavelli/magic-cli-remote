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

import 'support/wire_dump.dart';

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
  final decoded = WireEvent.decode(line);
  expect(decoded, isNotNull, reason: '[D1] $name: a known type');
  final gen = decoded!;
  expect(gen.type, json['type'], reason: '[D1] $name: its type');
  expect(
    (gen as dynamic).timestampTime,
    hand.timestamp,
    reason: '[D1] $name: the DateTime getter (AD64)',
  );
  expect(
    dumpEvent(gen.toSessionEvent()),
    dumpEvent(hand),
    reason: '[D1] $name',
  );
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
    final params = constructorParams(
      'lib/data/protocol/models.dart',
      'SessionEvent',
    );
    final probe = SessionEvent(type: 't', sessionId: 's');
    expect(
      dumpEvent(probe).keys.toSet(),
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
        wireEncode(WireEvent.decode(line)!.toWire()),
        line,
        reason: '[D1] $name: written back as received',
      );
    });
  }

  test('[D3] an unknown enum value is kept as received', () {
    const line =
        '{"type":"identified_plan","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
        '"entries":[{"content":"a","status":"blocked","priority":"urgent"}],'
        '"plan_id":"p"}';
    final ev = WireEvent.decode(line);
    expect(ev, isA<WireIdentifiedPlanEvent>(), reason: '[D3]');
    final plan = ev! as WireIdentifiedPlanEvent;
    expect(plan.entries!.single.status, 'blocked', reason: '[D3] entry status');
    expect(
      plan.entries!.single.priority,
      'urgent',
      reason: '[D3] entry priority',
    );
    expect(
      wireEncode(ev.toWire()),
      line,
      reason: '[D3] written back as received',
    );
  });

  test('[CX5] an unknown event type is no event', () {
    const line =
        '{"type":"future_event","session_id":"s","timestamp":"2026-01-01T00:00:00Z","novel":{"x":[1,2.5]}}';
    expect(WireEvent.decode(line), isNull, reason: '[CX5] no catch-all class');
    expect(
      wireValidateEvent(
        wireDecode(line),
        WireDirection.receive,
      ).map((v) => '${v.path} ${v.rule}').toList(),
      ['/type unknown event type'],
      reason: '[CX5] a Receive violation, as on send',
    );
  });

  test('[CX5] a frame that is not an object is no event', () {
    expect(WireEvent.decode('[1]'), isNull, reason: '[CX5]');
  });

  test('[CX5] a plan_kind outside its list is a Receive violation', () {
    const line =
        '{"type":"identified_plan","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
        '"plan_id":"p","plan_kind":"file"}';
    expect(
      wireValidateEvent(
        wireDecode(line),
        WireDirection.receive,
      ).map((v) => '${v.path} ${v.rule}').toList(),
      ['/plan_kind not one of the enum'],
      reason: '[CX5] plan_kind is closed',
    );
    final ev = WireEvent.decode(line);
    expect(
      (ev! as WireIdentifiedPlanEvent).planKind,
      'file',
      reason: '[CX5] the reader keeps what it is given; the check counts it',
    );
  });

  test(
    '[CX5] an agent-relayed enum value outside its list passes on receipt',
    () {
      const line =
          '{"type":"identified_plan","session_id":"s","timestamp":"2026-01-01T00:00:00Z",'
          '"entries":[{"content":"a","status":"blocked"}],"plan_id":"p"}';
      expect(
        wireValidateEvent(wireDecode(line), WireDirection.receive),
        isEmpty,
        reason: '[CX5] status stays open',
      );
    },
  );
}

// Row C1 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md
// (AD7, AD79): the transcript cache's golden fixtures, one transcript per
// ChatItem kind, load and re-save byte-identical. They were written by the
// cache's own writer; with WIRE_UPDATE_FIXTURES=1 the test rewrites them.
@TestOn('vm')
library;

import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/chat/chat_models.dart';
import 'package:magic_cli_remote/data/chat/transcript_cache.dart';
import 'package:magic_cli_remote/data/chat/transcript_reducer.dart';
import 'package:magic_cli_remote/data/protocol/models.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';
import 'package:shared_preferences/shared_preferences.dart';

const fixtureDir = 'test/fixtures/transcript_cache';
const sid = 's';

SessionEvent ev(String type, Map<String, Object?> fields) => WireEvent.decode(
  jsonEncode({
    'type': type,
    'session_id': sid,
    'timestamp': '2026-01-01T00:00:00Z',
    ...fields,
  }),
).toSessionEvent();

/// One transcript per ChatItem kind, plus the control state the cache keeps.
final scenarios = <String, List<SessionEvent>>{
  'user': [
    ev('user_message', {
      'text': 'hello',
      'native_message_id': 'm1',
      'native_part_id': 'p1',
      'attachments': [
        {'kind': 'image', 'mime_type': 'image/png'},
      ],
    }),
  ],
  'assistant': [
    ev('assistant_message_chunk', {'text': 'an answer', 'seq': 3}),
  ],
  'thought': [
    ev('thought_chunk', {'text': 'thinking'}),
  ],
  'tool': [
    ev('tool_call', {
      'status': 'completed',
      'text': 'ls',
      'tool_id': 't1',
      'tool_name': 'bash',
      'tool_kind': 'execute',
      'diffs': [
        {'path': 'a.go', 'old_text': 'x', 'new_text': 'y'},
      ],
    }),
  ],
  'system': [
    ev('error', {
      'error': 'rate limited',
      'error_kind': 'rate_limit',
      'retry_at': '2026-01-01T00:05:00Z',
      'limit_scope': 'session',
      'limit_window_minutes': 300,
    }),
    ev('agent_notice', {
      'notice_severity': 'warning',
      'notice_title': 'Heads up',
      'notice_description': 'detail',
    }),
  ],
  'approvals': [
    ev('approval_summary', {
      'status': 'running',
      'approval_group_id': 'g1',
      'approvals': [
        {
          'tool_name': 'bash',
          'detail': 'go test',
          'time': '2026-01-01T00:00:00Z',
        },
      ],
    }),
  ],
  'artifact': [
    ev('artifact', {
      'artifact': {'filename': 'a.png', 'mime': 'image/png', 'bytes': 3},
      'native_message_id': 'm2',
      'native_part_id': 'p2',
    }),
  ],
  'compaction': [
    ev('compaction', {
      'compaction_id': 'c1',
      'compaction_status': 'completed',
      'compaction_summary': 'summary',
    }),
  ],
  'control': [
    ev('session_mode', {
      'modes': [
        {'id': 'ask', 'name': 'Ask', 'description': 'Asks first'},
      ],
      'current_mode_id': 'ask',
    }),
    ev('collaboration_mode', {
      'collaboration_modes': [
        {'id': 'm1', 'name': 'One'},
      ],
      'current_collaboration_mode_id': 'm1',
    }),
    ev('session_goal', {
      'goal': {'objective': 'Ship it', 'status': 'active', 'token_budget': 10},
    }),
  ],
};

/// What the cache writes for [t].
Future<String> saved(SessionTranscript t) async {
  final tmp = await Directory.systemTemp.createTemp('c1-');
  addTearDown(() => tmp.delete(recursive: true));
  final cache = TranscriptCache(directory: tmp);
  await cache.save(sid, t);
  final files = Directory('${tmp.path}/transcripts')
      .listSync()
      .whereType<File>()
      .where((f) => f.path.endsWith('.json'))
      .toList();
  expect(files, hasLength(1), reason: '[C1] one entry written');
  return files.single.readAsStringSync();
}

void main() {
  final update = Platform.environment['WIRE_UPDATE_FIXTURES'] == '1';

  setUp(() => SharedPreferences.setMockInitialValues({}));

  for (final MapEntry(key: name, value: events) in scenarios.entries) {
    test(
      '[C1] $name: the golden fixture reloads and re-saves byte-identical',
      () async {
        final file = File('$fixtureDir/$name.json');
        if (update) {
          var t = const SessionTranscript(sessionId: sid);
          for (final e in events) {
            t = applySessionEvent(t, e);
          }
          file.parent.createSync(recursive: true);
          file.writeAsStringSync(await saved(t));
        }
        final raw = file.readAsStringSync();
        final t = decodeTranscriptCachePayload((raw, sid));
        expect(t, isNotNull, reason: '[C1] $name loads');
        expect(
          await saved(t!),
          raw,
          reason: '[C1] $name re-saves byte-identical',
        );
      },
    );
  }

  group('[NS1] nextSeq on load', () {
    int? load(String nextSeq) => decodeTranscriptCachePayload((
      '{"sessionId":"s","status":"idle"$nextSeq,"items":[],"modes":[{"id":"a","name":"A"}]}',
      sid,
    ))?.nextSeq;

    test('[NS1] a stored 0 stays 0', () {
      expect(load(',"nextSeq":0'), 0, reason: '[NS1] stored 0');
    });

    test('[NS1] a value not above the highest item seq is rebuilt', () {
      int? withItems(String nextSeq) => decodeTranscriptCachePayload((
        '{"sessionId":"s","status":"idle","nextSeq":$nextSeq,"items":[{"kind":"system","seq":0,"text":"a"},{"kind":"system","seq":2,"text":"b"}]}',
        sid,
      ))?.nextSeq;
      expect(withItems('0'), 3, reason: '[NS1] 0 with items');
      expect(withItems('2'), 3, reason: '[NS1] equal to the highest');
      expect(withItems('7'), 7, reason: '[NS1] above the highest is kept');
    });

    test('[NS1] a missing or negative value is rebuilt from the items', () {
      expect(load(''), 1, reason: '[NS1] missing');
      expect(load(',"nextSeq":-3'), 1, reason: '[NS1] negative');
    });
  });

  test('[C1] the fixtures cover every ChatItem kind', () {
    final kinds = <String>{};
    for (final name in scenarios.keys) {
      final raw = File('$fixtureDir/$name.json').readAsStringSync();
      final t = decodeTranscriptCachePayload((raw, sid))!;
      kinds.addAll(t.items.map((i) => i.kind.name));
    }
    expect(kinds, {
      for (final k in ChatItemKind.values) k.name,
    }, reason: '[C1] one fixture per kind');
  });
}

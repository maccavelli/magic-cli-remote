// Rows S4a and S4b (Dart half) and G5a of
// 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD73, AD74):
// the generated op, key and batch tables against what the phone's reducer
// does. For each swapped keyed-snapshot type the reducer folds two frames, and
// the fold it shows (replace or upsert, keyed or not) must be the generated one.
@TestOn('vm')
library;

import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/chat/chat_models.dart';
import 'package:magic_cli_remote/data/chat/transcript_reducer.dart';
import 'package:magic_cli_remote/data/protocol/models.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';

SessionEvent ev(String type, Map<String, Object?> fields) => WireEvent.decode(
  jsonEncode({
    'type': type,
    'session_id': 's',
    'timestamp': '2026-01-01T00:00:00Z',
    ...fields,
  }),
).toSessionEvent();

SessionTranscript fold(List<SessionEvent> events) {
  var t = const SessionTranscript(sessionId: 's');
  for (final e in events) {
    t = applySessionEvent(t, e);
  }
  return t;
}

/// One swapped type's two frames on one key, and what the reducer keeps of the
/// first after the second: [kept] is true when the first frame's part the
/// second leaves out survives (upsert), false when it is gone (replace).
/// [other] is a frame on another key, and [otherKept] reads it back.
class Scenario {
  const Scenario(
    this.first,
    this.second,
    this.kept, {
    this.other,
    this.otherKept,
  });

  final SessionEvent first;
  final SessionEvent second;
  final bool Function(SessionTranscript) kept;
  final SessionEvent? other;
  final bool Function(SessionTranscript)? otherKept;
}

Map<String, Object?> entry(String content) => {
  'content': content,
  'status': 'pending',
  'priority': 'high',
};

Map<String, Scenario> scenarios() => {
  'plan': Scenario(
    ev('plan', {
      'entries': [entry('a')],
    }),
    ev('plan', {}),
    (t) => t.plan.any((e) => e.content == 'a'),
  ),
  'identified_plan': Scenario(
    ev('identified_plan', {
      'entries': [entry('a')],
      'plan_id': 'p1',
      'plan_kind': 'items',
    }),
    ev('identified_plan', {'plan_id': 'p1', 'plan_kind': 'items'}),
    (t) => t.identifiedPlans['p1']!.entries.any((e) => e.content == 'a'),
    other: ev('identified_plan', {
      'entries': [entry('c')],
      'plan_id': 'p2',
      'plan_kind': 'items',
    }),
    otherKept: (t) => t.identifiedPlans.containsKey('p2'),
  ),
  'session_config': Scenario(
    ev('session_config', {
      'config_options': [
        {'id': 'o1', 'name': 'One', 'kind': 'select', 'current_value': 'v1'},
        {'id': 'o2', 'name': 'Two', 'kind': 'select', 'current_value': 'v2'},
      ],
    }),
    ev('session_config', {
      'config_options': [
        {'id': 'o1', 'name': 'One', 'kind': 'select', 'current_value': 'v3'},
      ],
    }),
    (t) => t.configOptions.any((o) => o.id == 'o2'),
  ),
  'available_commands': Scenario(
    ev('available_commands', {
      'commands': [
        {'name': 'a'},
      ],
    }),
    ev('available_commands', {}),
    (t) => t.commands.any((c) => c.name == 'a'),
  ),
  'remote_commands': Scenario(
    ev('remote_commands', {
      'remote_commands': [
        {'name': 'a', 'available': true},
      ],
    }),
    ev('remote_commands', {}),
    (t) => t.remoteCommands.any((c) => c.name == 'a'),
  ),
  'subagents': Scenario(
    ev('subagents', {
      'subagents': [
        {'id': 'a', 'name': 'A', 'status': 'running'},
      ],
    }),
    ev('subagents', {}),
    (t) => t.subagents.any((s) => s.id == 'a'),
  ),
  'approval_summary': Scenario(
    ev('approval_summary', {
      'status': 'running',
      'approval_group_id': 'g1',
      'approvals': [
        {'tool_name': 'x', 'detail': '', 'time': '2026-01-01T00:00:00Z'},
        {'tool_name': 'y', 'detail': '', 'time': '2026-01-01T00:00:00Z'},
      ],
    }),
    ev('approval_summary', {
      'status': 'running',
      'approval_group_id': 'g1',
      'approvals': [
        {'tool_name': 'z', 'detail': '', 'time': '2026-01-01T00:00:00Z'},
      ],
    }),
    (t) => t.items.any(
      (i) =>
          i.kind == ChatItemKind.approvals &&
          i.toolId == 'g1' &&
          i.approvals.any((a) => a.toolName == 'x'),
    ),
    other: ev('approval_summary', {
      'status': 'running',
      'approval_group_id': 'g2',
      'approvals': [
        {'tool_name': 'w', 'detail': '', 'time': '2026-01-01T00:00:00Z'},
      ],
    }),
    otherKept: (t) => t.items.any(
      (i) => i.kind == ChatItemKind.approvals && i.toolId == 'g2',
    ),
  ),
  'session_mode': Scenario(
    ev('session_mode', {
      'modes': [
        {'id': 'ask', 'name': 'Ask'},
      ],
      'current_mode_id': 'ask',
    }),
    ev('session_mode', {'current_mode_id': 'code'}),
    (t) => t.modes.any((m) => m.id == 'ask'),
  ),
  // S4b: an absent list keeps the old one.
  'collaboration_mode': Scenario(
    ev('collaboration_mode', {
      'collaboration_modes': [
        {'id': 'm1', 'name': 'One'},
      ],
      'current_collaboration_mode_id': 'm1',
    }),
    ev('collaboration_mode', {'current_collaboration_mode_id': 'm2'}),
    (t) => t.collaborationModes.any((m) => m.id == 'm1'),
  ),
};

void main() {
  test('[G5a] the generated batchable set is today\'s nine', () {
    expect(wireBatchable, {
      'assistant_message_chunk',
      'thought_chunk',
      'tool_call',
      'tool_call_update',
      'usage_update',
      'plan',
      'identified_plan',
      'available_commands',
      'remote_commands',
    }, reason: '[G5a] generated from x-mcr-batch, pinned to today');
  });

  test('[S4a] the tables cover every type the parser knows', () {
    for (final t in wireOps.keys) {
      final probe = WireEvent.fromWire({'type': t});
      expect(probe, isNot(isA<WireUnknown>()), reason: '[S4a] $t');
    }
    expect(wireOps, hasLength(38), reason: '[S4a] one op per type');
    expect(wireKeys.keys.every(wireOps.containsKey), isTrue, reason: '[S4a]');
  });

  for (final MapEntry(key: type, value: s) in scenarios().entries) {
    test('[S4a] $type folds as its generated op says', () {
      final t = fold([s.first, s.second]);
      final seen = s.kept(t) ? 'upsert' : 'replace';
      expect(seen, wireOps[type], reason: '[S4a] $type: the reducer ${seen}s');
      if (s.other != null) {
        final k = fold([s.other!, s.first, s.second]);
        expect(s.otherKept!(k), isTrue, reason: '[S4a] $type keeps other keys');
        expect(wireKeys[type], isNotNull, reason: '[S4a] $type is keyed');
      } else if (type == 'session_config') {
        expect(wireKeys[type], 'config_options[].id', reason: '[S4a] DN10');
      } else {
        expect(wireKeys[type], isNull, reason: '[S4a] $type has no key');
      }
    });
  }

  test('[S4b] collaboration_mode with an absent id keeps the old id', () {
    final t = fold([
      ev('collaboration_mode', {
        'collaboration_modes': [
          {'id': 'm1', 'name': 'One'},
        ],
        'current_collaboration_mode_id': 'm1',
      }),
      ev('collaboration_mode', {
        'collaboration_modes': [
          {'id': 'm1', 'name': 'One'},
          {'id': 'm2', 'name': 'Two'},
        ],
      }),
    ]);
    expect(t.currentCollaborationModeId, 'm1', reason: '[S4b] absent id');
    expect(t.collaborationModes, hasLength(2), reason: '[S4b] the new list');
  });

  test('[S4a,DC1] diagnostics_changed takes its seq and draws no row', () {
    expect(
      wireOps['diagnostics_changed'],
      'point',
      reason: '[S4a] op stays point (AD45)',
    );
    final t = fold([
      ev('plan', {
        'entries': [entry('a')],
      }),
    ]);
    final before = t.items.length;
    final next = applySessionEvent(t, ev('diagnostics_changed', {'seq': 9}));
    expect(next.diagnosticsChangedSeq, 9, reason: '[DC1] the seq taken');
    expect(next.items, hasLength(before), reason: '[DC1] no transcript row');
  });

  test(
    '[S4a] every type in wireOps has a scenario here or in sessions_screen_test',
    () {
      const covered = {
        'plan',
        'identified_plan',
        'session_config',
        'available_commands',
        'remote_commands',
        'subagents',
        'approval_summary',
        'session_mode',
        'collaboration_mode',
        'diagnostics_changed',
        'assistant_message_chunk',
        'thought_chunk',
        'tool_call',
        'tool_call_update',
        'codex_model_reroute',
        'codex_model_verification',
        'codex_progress',
        'codex_terminal_interaction',
        'codex_unsupported_item',
        'codex_warning',
        'compaction',
        'session_status',
        'turn_complete',
        'permission_request',
        'permission_resolved',
        'question_request',
        'question_resolved',
        'session_capabilities',
        'session_goal',
        'usage_update',
        'session_title',
        'transcript_remove',
        'user_message',
        'notice',
        'engine_result',
        'agent_notice',
        'error',
        'artifact',
      };
      expect(
        covered,
        wireOps.keys.toSet(),
        reason: '[S4a] a new type needs a scenario',
      );
    },
  );

  // AD76 (0251 Amendment W): every other type, one scenario each, by its op.
  group('[S4a] every other type folds as its generated op says', () {
    void op(String type, String want) =>
        expect(wireOps[type], want, reason: '[S4a] $type is $want');

    List<ChatItem> rows(SessionTranscript t, ChatItemKind kind) => [
      for (final i in t.items)
        if (i.kind == kind) i,
    ];

    for (final (type, kind) in [
      ('assistant_message_chunk', ChatItemKind.assistant),
      ('thought_chunk', ChatItemKind.thought),
    ]) {
      test('[S4a] $type appends: a second chunk joins the row', () {
        op(type, 'append');
        final t = fold([
          ev(type, {
            'text': 'a',
            'native_message_id': 'm',
            'native_part_id': 'p',
          }),
          ev(type, {
            'text': 'b',
            'native_message_id': 'm',
            'native_part_id': 'p',
          }),
        ]);
        expect(rows(t, kind), hasLength(1), reason: '[S4a] $type: one row');
        expect(rows(t, kind).single.text, 'ab', reason: '[S4a] $type: joined');
      });
    }

    for (final type in ['tool_call', 'tool_call_update']) {
      test('[S4a] $type upserts by tool_id', () {
        op(type, 'upsert');
        expect(wireKeys[type], 'tool_id', reason: '[S4a] $type key');
        final t = fold([
          ev(type, {
            'status': 'running',
            'text': 'x',
            'tool_id': 't1',
            'tool_name': 'bash',
          }),
          ev(type, {'status': 'completed', 'tool_id': 't1'}),
          ev(type, {
            'status': 'running',
            'text': 'y',
            'tool_id': 't2',
            'tool_name': 'bash',
          }),
        ]);
        final t1 = rows(t, ChatItemKind.tool).where((i) => i.toolId == 't1');
        expect(t1, hasLength(1), reason: '[S4a] $type: one row for t1');
        expect(
          t1.single.toolStatus,
          'completed',
          reason: '[S4a] $type: updated',
        );
        expect(
          t1.single.text,
          'x',
          reason: '[S4a] $type: an absent field kept',
        );
        expect(
          rows(t, ChatItemKind.tool),
          hasLength(2),
          reason: '[S4a] t2 kept apart',
        );
      });
    }

    for (final type in [
      'codex_model_reroute',
      'codex_model_verification',
      'codex_progress',
      'codex_terminal_interaction',
      'codex_unsupported_item',
      'codex_warning',
    ]) {
      test('[S4a] $type upserts by codex.key', () {
        op(type, 'upsert');
        expect(wireKeys[type], 'codex.key', reason: '[S4a] $type key');
        Map<String, Object?> codex(String key, String text) => {
          'codex': {'key': key, 'kind': 'k', 'title': 'T', 'text': text},
        };
        final t = fold([
          ev(type, codex('k1', 'a')),
          ev(type, codex('k1', 'b')),
          ev(type, codex('k2', 'c')),
        ]);
        final k1 = t.items.where((i) => i.dedupeKey == 'k1');
        expect(k1, hasLength(1), reason: '[S4a] $type: one row for k1');
        expect(k1.single.text, 'T: b', reason: '[S4a] $type: updated');
        expect(
          t.items.where((i) => i.dedupeKey == 'k2'),
          hasLength(1),
          reason: '[S4a] k2 apart',
        );
      });
    }

    test('[S4a] compaction upserts by compaction_id', () {
      op('compaction', 'upsert');
      expect(wireKeys['compaction'], 'compaction_id', reason: '[S4a] key');
      final t = fold([
        ev('compaction', {
          'compaction_id': 'c1',
          'compaction_status': 'running',
        }),
        ev('compaction', {
          'compaction_id': 'c1',
          'compaction_status': 'completed',
          'compaction_summary': 's',
        }),
        ev('compaction', {
          'compaction_id': 'c2',
          'compaction_status': 'running',
        }),
      ]);
      final c1 = rows(
        t,
        ChatItemKind.compaction,
      ).where((i) => i.toolId == 'c1');
      expect(c1, hasLength(1), reason: '[S4a] compaction: one row for c1');
      expect(
        c1.single.toolStatus,
        'completed',
        reason: '[S4a] compaction: updated',
      );
      expect(
        rows(t, ChatItemKind.compaction),
        hasLength(2),
        reason: '[S4a] c2 apart',
      );
    });

    test('[S4a] session_status changes the status in place', () {
      op('session_status', 'status');
      final a = fold([
        ev('session_status', {'status': 'running'}),
      ]);
      final before = a.items.length;
      final b = applySessionEvent(a, ev('session_status', {'status': 'idle'}));
      expect(b.status, 'idle', reason: '[S4a] session_status: changed');
      expect(b.items, hasLength(before), reason: '[S4a] no new row');
    });

    test('[S4a] turn_complete changes the status in place', () {
      op('turn_complete', 'status');
      final a = fold([
        ev('session_status', {'status': 'running'}),
      ]);
      final before = a.items.length;
      final b = applySessionEvent(
        a,
        ev('turn_complete', {'stop_reason': 'end_turn'}),
      );
      expect(b.status, 'idle', reason: '[S4a] turn_complete: changed');
      expect(b.items, hasLength(before), reason: '[S4a] no new row');
    });

    test('[S4a] permission_request re-sent changes its entry in place', () {
      op('permission_request', 'status');
      final a = fold([
        ev('permission_request', {
          'status': 'pending',
          'text': 'ls',
          'tool_name': 'bash',
          'permission_id': 'p1',
        }),
      ]);
      final before = a.items.length;
      final b = applySessionEvent(
        a,
        ev('permission_request', {
          'status': 'pending',
          'text': 'ls -la',
          'tool_name': 'bash',
          'permission_id': 'p1',
        }),
      );
      expect(
        b.pendingPermissions['p1']!.text,
        'ls -la',
        reason: '[S4a] changed',
      );
      expect(b.items, hasLength(before), reason: '[S4a] no new row');
    });

    test('[S4a] permission_resolved changes the request in place', () {
      op('permission_resolved', 'status');
      final a = fold([
        ev('permission_request', {
          'status': 'pending',
          'tool_name': 'bash',
          'permission_id': 'p1',
        }),
      ]);
      final before = a.items.length;
      final b = applySessionEvent(
        a,
        ev('permission_resolved', {
          'status': 'approved',
          'permission_id': 'p1',
        }),
      );
      expect(b.pendingPermissions, isEmpty, reason: '[S4a] resolved');
      expect(b.items, hasLength(before), reason: '[S4a] no new row');
    });

    test('[S4a] question_request re-sent changes its entry in place', () {
      op('question_request', 'status');
      final a = fold([
        ev('question_request', {
          'status': 'pending',
          'text': 'Pick',
          'question_id': 'q1',
        }),
      ]);
      final before = a.items.length;
      final b = applySessionEvent(
        a,
        ev('question_request', {
          'status': 'pending',
          'text': 'Pick one',
          'question_id': 'q1',
        }),
      );
      expect(
        b.pendingQuestions['q1']!.text,
        'Pick one',
        reason: '[S4a] changed',
      );
      expect(b.items, hasLength(before), reason: '[S4a] no new row');
    });

    test('[S4a] question_resolved changes the question in place', () {
      op('question_resolved', 'status');
      final a = fold([
        ev('question_request', {
          'status': 'pending',
          'text': 'Pick',
          'question_id': 'q1',
        }),
      ]);
      final before = a.items.length;
      final b = applySessionEvent(
        a,
        ev('question_resolved', {'status': 'answered', 'question_id': 'q1'}),
      );
      expect(b.pendingQuestions, isEmpty, reason: '[S4a] resolved');
      expect(b.items, hasLength(before), reason: '[S4a] no new row');
    });

    Map<String, Object?> caps(bool image) => {
      'capabilities': {
        'image': image,
        'audio': false,
        'load_session': true,
        'embedded_context': false,
        'list_sessions': false,
        'close_session': false,
        'mcp_http': false,
        'mcp_sse': false,
        'mcp_acp': false,
      },
    };

    test('[S4a] session_capabilities sets: the second replaces the first', () {
      op('session_capabilities', 'set');
      final t = fold([
        ev('session_capabilities', caps(true)),
        ev('session_capabilities', caps(false)),
      ]);
      expect(t.capabilities!.image, isFalse, reason: '[S4a] replaced');
      expect(t.items, isEmpty, reason: '[S4a] no row');
    });

    test('[S4a] session_goal sets: the second replaces the first', () {
      op('session_goal', 'set');
      final t = fold([
        ev('session_goal', {
          'goal': {'objective': 'a', 'status': 'active'},
        }),
        ev('session_goal', {
          'goal': {'objective': 'b', 'status': 'active'},
        }),
      ]);
      expect(t.goal!.objective, 'b', reason: '[S4a] replaced');
      expect(t.items, isEmpty, reason: '[S4a] no row');
    });

    test('[S4a] usage_update sets: the second replaces the first', () {
      op('usage_update', 'set');
      final t = fold([
        ev('usage_update', {
          'usage': {'used': 1, 'size': 10, 'input': 5},
        }),
        ev('usage_update', {
          'usage': {'used': 2, 'size': 10},
        }),
      ]);
      expect(t.usage!.used, 2, reason: '[S4a] replaced');
      expect(t.items, isEmpty, reason: '[S4a] no row');
    });

    test(
      '[S4a] session_title sets, outside the transcript: a cited no-op here',
      () {
        op('session_title', 'set');
        // Its set is folded by the sessions list (sessions_screen.dart, `_onSessionEvent`) and tested in
        // sessions_screen_test.dart; the transcript reducer's default arm ignores it.
        final t = fold([
          ev('plan', {
            'entries': [entry('a')],
          }),
        ]);
        final next = applySessionEvent(
          t,
          ev('session_title', {'title': 'New'}),
        );
        expect(
          identical(next, t),
          isTrue,
          reason: '[S4a] session_title: no-op',
        );
      },
    );

    test('[S4a] transcript_remove deletes the named rows', () {
      op('transcript_remove', 'remove');
      final a = fold([
        ev('user_message', {
          'text': 'hi',
          'native_message_id': 'm1',
          'native_part_id': 'p1',
        }),
      ]);
      final before = a.items.length;
      final b = applySessionEvent(
        a,
        ev('transcript_remove', {
          'native_message_id': 'm1',
          'native_part_id': 'p1',
        }),
      );
      expect(
        b.items.any((i) => i.text == 'hi'),
        isFalse,
        reason: '[S4a] the named row deleted',
      );
      expect(b.items, hasLength(before - 1), reason: '[S4a] only that row');
    });

    for (final (type, fields) in <(String, Map<String, Object?>)>[
      ('user_message', {'text': 'hi'}),
      ('notice', {'text': 'note'}),
      ('engine_result', {'text': '{}', 'result_method': 'm'}),
      ('agent_notice', {'notice_severity': 'info', 'notice_title': 'Heads up'}),
      ('error', {'error': 'boom'}),
      (
        'artifact',
        {
          'artifact': {'filename': 'a.png', 'mime': 'image/png'},
        },
      ),
    ]) {
      test('[S4a] $type is a point: each frame adds one row', () {
        op(type, 'point');
        final one = fold([ev(type, fields)]);
        // The reducer may append in place (growableItems): count first.
        final before = one.items.length;
        final two = applySessionEvent(one, ev(type, fields));
        expect(
          before,
          greaterThan(0),
          reason: '[S4a] $type: the first frame draws',
        );
        expect(
          two.items,
          hasLength(before + 1),
          reason: '[S4a] $type: the second frame adds one row',
        );
      });
    }
  });
}

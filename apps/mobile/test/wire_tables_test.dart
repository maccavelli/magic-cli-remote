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

  test(
    '[S4a] diagnostics_changed leaves the transcript unchanged (DC1, P5)',
    () {
      final t = fold([
        ev('plan', {
          'entries': [entry('a')],
        }),
      ]);
      final next = applySessionEvent(t, ev('diagnostics_changed', {'seq': 9}));
      expect(identical(next, t), isTrue, reason: '[S4a] no transcript change');
    },
  );
}

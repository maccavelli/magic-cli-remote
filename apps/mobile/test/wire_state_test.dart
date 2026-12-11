// Rows K2 and S8 of
// 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (AD2, AD10, AD26,
// AD27): the Dart fold of the keyed state, over the generated tables. The corpus
// half (every case equals the Go fold's state.json) is in wire_corpus_test.dart.
@TestOn('vm')
library;

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';
import 'package:magic_cli_remote/data/protocol/wire_state.dart';

Map<String, Object?> ev(String line) =>
    wireDecode(line)! as Map<String, Object?>;

void main() {
  test('[S8] the generated table marks identified_plan and nothing else', () {
    expect(wireOpWhen, {
      'identified_plan': {'plan_removed': 'remove'},
    }, reason: '[S8] session_config has no conditional op (AD107)');
  });

  test('[S8] plan_removed folds identified_plan as remove', () {
    final s = WireState();
    s.apply(
      1,
      ev(
        '{"type":"identified_plan","session_id":"s","plan_id":"a","plan_kind":"markdown"}',
      ),
    );
    s.apply(
      2,
      ev(
        '{"type":"identified_plan","session_id":"s","plan_id":"b","plan_kind":"markdown"}',
      ),
    );
    expect(
      s.apply(
        3,
        ev(
          '{"type":"identified_plan","session_id":"s","plan_id":"a","plan_removed":true}',
        ),
      ),
      isTrue,
    );
    expect(
      s.apply(
        4,
        ev(
          '{"type":"identified_plan","session_id":"s","plan_id":"zz","plan_removed":true}',
        ),
      ),
      isFalse,
      reason: '[S8] a removal of an unknown plan changes nothing',
    );
    expect([for (final e in s.entries) e.key], ['b'], reason: '[S8]');
    s.apply(
      5,
      ev(
        '{"type":"identified_plan","session_id":"s","plan_id":"a","plan_kind":"markdown","plan_removed":false}',
      ),
    );
    expect(
      [for (final e in s.entries) e.key],
      ['b', 'a'],
      reason: '[S8] plan_removed false is a replace',
    );
  });

  test('[K2] an upsert keeps the list and id an event leaves out', () {
    final s = WireState();
    s.apply(
      1,
      ev(
        '{"type":"session_mode","session_id":"s","modes":[{"id":"a","name":"A"}],"current_mode_id":"a"}',
      ),
    );
    s.apply(
      2,
      ev('{"type":"session_mode","session_id":"s","current_mode_id":"b"}'),
    );
    expect(
      wireCanonical(s.entries.single.event),
      '{"current_mode_id":"b","modes":[{"id":"a","name":"A"}],"session_id":"s","type":"session_mode"}',
    );
  });

  test('[K2] a version never goes down', () {
    final s = WireState();
    s.apply(5, ev('{"type":"plan","session_id":"s","entries":[]}'));
    expect(
      s.apply(
        4,
        ev(
          '{"type":"plan","session_id":"s","entries":[{"content":"c","status":"pending","priority":"low"}]}',
        ),
      ),
      isFalse,
    );
    expect(s.entries.single.seq, 5);
  });

  test('[K2] an empty list, an empty object and a null keep what is held', () {
    final s = WireState();
    s.apply(
      1,
      ev(
        '{"type":"collaboration_mode","session_id":"s","collaboration_modes":[{"id":"a","name":"A"}],"current_collaboration_mode_id":"a"}',
      ),
    );
    s.apply(
      2,
      ev(
        '{"type":"collaboration_mode","session_id":"s","collaboration_modes":[],"current_collaboration_mode_id":null,"meta":{}}',
      ),
    );
    final snap = wireCanonical(s.entries.single.event);
    expect(snap, contains('"collaboration_modes":[{"id":"a","name":"A"}]'));
    expect(snap, contains('"current_collaboration_mode_id":"a"'));
    expect(snap, isNot(contains('"meta"')));
  });

  test('[K2] a frame that is no event, or not keyed, changes nothing', () {
    final s = WireState();
    expect(s.apply(1, ev('{"session_id":"s"}')), isFalse, reason: 'no type');
    expect(
      s.apply(2, ev('{"type":"notice","session_id":"s"}')),
      isFalse,
      reason: 'a point is not keyed',
    );
    expect(s.entries, isEmpty);
    expect(
      wireFoldLines(['[1]', '{"type":"plan","session_id":"s"}']).doc(),
      '{"as_of_seq":2,"entries":[{"event":{"session_id":"s","type":"plan"},"seq":2,"type":"plan"}]}',
      reason: 'a line that is not an object counts for its seq and no more',
    );
  });

  test('[K2] the canonical encoder writes the one escape set', () {
    final v = wireDecode(
      r'{"z":1.50,"a":"<\u2028\"\\\n\u0001\ud800","m":[null,true,{"b":2,"a":1}]}',
    );
    expect(
      wireCanonical(v),
      '{"a":"<\u2028\\"\\\\\\n\\u0001\u{fffd}","m":[null,true,{"a":1,"b":2}],"z":1.50}',
    );
  });
}

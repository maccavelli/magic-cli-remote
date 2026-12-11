// Row CL1 of 0251-MADR-an-optional-schema-standard-for-the-phone-wire.md (the
// phone's half): a /clear empties the keyed state with the history, and the next
// keyed frames, whose seqs continue above every earlier one, fold as keyframes.
@TestOn('vm')
library;

import 'package:flutter_test/flutter_test.dart';
import 'package:magic_cli_remote/data/protocol/wire_gen.dart';
import 'package:magic_cli_remote/data/protocol/wire_state.dart';

Map<String, Object?> plan(String id, String content) =>
    wireDecode(
          '{"type":"identified_plan","session_id":"s","plan_id":"$id","plan_kind":"markdown","plan_content":"$content"}',
        )!
        as Map<String, Object?>;

void main() {
  test(
    '[CL1] a clear empties the state and later frames fold as keyframes',
    () {
      final s = WireState();
      expect(s.apply(5, plan('p1', 'before')), isTrue);
      expect(s.entries, hasLength(1));

      s.clear();
      expect(
        s.entries,
        isEmpty,
        reason: '[CL1] the keyed state must not survive /clear',
      );

      // The daemon's seq continues past the cleared events, so these are above
      // every earlier one and the state takes them with nothing held to refuse.
      expect(s.apply(9, plan('p1', 'after')), isTrue);
      expect(s.entries.single.seq, 9, reason: '[CL1] accepted as a keyframe');
      expect(
        wireCanonical(s.entries.single.event),
        contains('after'),
        reason: '[CL1] the new snapshot, not the cleared one',
      );
      expect(s.asOf, 9);
    },
  );
}

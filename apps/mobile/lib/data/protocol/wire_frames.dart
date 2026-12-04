// How the phone reads a frame and the events in it
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD70 and AD71).
// Hand-written; wire_gen.dart beside it is generated.
import 'dart:convert';

import 'package:flutter/foundation.dart';

import 'models.dart';
import 'wire_gen.dart';

/// The event types read through the generated parser (P5's keyed-snapshot
/// types). P6 swaps the rest; until then they are read by
/// [SessionEvent.fromJson].
const swappedEventTypes = <String>{
  'plan',
  'identified_plan',
  'session_config',
  'available_commands',
  'remote_commands',
  'subagents',
  'approval_summary',
  'session_mode',
  'collaboration_mode',
};

/// One decoded text frame: [map] is the plain form every existing reader
/// takes, and [wire] the exact-text tree ([wireDecode]) the event call sites
/// read, or null when that decoder refused the frame.
final class DecodedFrame {
  const DecodedFrame(this.map, this.wire);

  final Map<String, dynamic> map;
  final Map<String, Object?>? wire;
}

/// Decodes [text] with the exact-text decoder, keeping each number's received
/// text (AD70). When that decoder refuses the frame, it is decoded with
/// `jsonDecode` as before, with no tree (row FB1); text both refuse throws, as
/// it did.
DecodedFrame decodeFrame(
  String text, {
  Object? Function(String) wire = wireDecode,
}) {
  final Object? tree;
  try {
    tree = wire(text);
  } on FormatException catch (e) {
    final map = jsonDecode(text) as Map<String, dynamic>;
    debugPrint(
      'mcremote: exact-text decode refused a ${map['type']} frame (${e.message}); read as plain JSON',
    );
    return DecodedFrame(map, null);
  }
  final map = wirePlain(tree);
  if (map is! Map<String, dynamic> || tree is! Map<String, Object?>) {
    throw const FormatException('a frame is a JSON object');
  }
  return DecodedFrame(map, tree);
}

/// How many events were read from an exact-text tree; a test reads it to see
/// that a call site passes the tree (rows CS1 to CS4).
@visibleForTesting
int wireTreeReads = 0;

/// The event in [wire] (its exact-text tree) or [plain] (its plain form).
/// A swapped type is read by the generated parser, which never throws on
/// receipt: a field of the wrong type reads as null and the rest is kept
/// (AD71, row LN1). Every other type, and a frame with no tree, is read by
/// [SessionEvent.fromJson].
SessionEvent sessionEventFromWire(Object? wire, Map<String, dynamic> plain) {
  if (wire is Map<String, Object?>) {
    wireTreeReads++;
    if (swappedEventTypes.contains(wire['type'])) {
      return WireEvent.fromWire(wire).toSessionEvent();
    }
  }
  return SessionEvent.fromJson(plain);
}

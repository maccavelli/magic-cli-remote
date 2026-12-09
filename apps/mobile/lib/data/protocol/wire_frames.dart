// How the phone reads a frame and the events in it
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD70 and AD71).
// Hand-written; wire_gen.dart beside it is generated.
import 'dart:convert';

import 'package:flutter/foundation.dart';

import 'models.dart';
import 'wire_gen.dart';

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
/// Every type the schema knows ([wireOps]) is read by the generated parser,
/// which never throws on receipt: a field of the wrong type reads as null and
/// the rest is kept (AD71, AD75; rows LN1 and SW1). A frame with no tree (the
/// exact-text decoder refused it, row FB1) is read by [SessionEvent.fromJson],
/// which a later record retires (RT1). A type the build does not know is no
/// event: null, so the caller drops the frame before the reducer. The schema
/// check has counted it already, in debug and profile builds (AD111, row CX5).
SessionEvent? sessionEventFromWire(Object? wire, Map<String, dynamic> plain) {
  if (wire is Map<String, Object?>) {
    wireTreeReads++;
    if (!wireOps.containsKey(wire['type'])) return null;
    return WireEvent.fromWire(wire)?.toSessionEvent();
  }
  if (!wireOps.containsKey(plain['type'])) return null;
  return SessionEvent.fromJson(plain);
}

// The phone's check of what it receives
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD6 and AD83;
// rows V4 and PC1). Hand-written; the checkers are generated into
// wire_gen.dart (AD82).
import 'package:flutter/foundation.dart';

import 'wire_frames.dart';
import 'wire_gen.dart';

/// A violation's type and path: the event's type for an event, the envelope
/// type for any other payload.
@immutable
final class WireViolationKey {
  const WireViolationKey(this.type, this.path);

  final String type;
  final String path;

  @override
  bool operator ==(Object other) =>
      other is WireViolationKey && other.type == type && other.path == path;

  @override
  int get hashCode => Object.hash(type, path);

  @override
  String toString() => '$type $path';
}

/// What [WireValidation] records the first time a type and path is seen. Its
/// text names the type, the path and the rule, never the value received.
final class WireViolationError extends Error {
  WireViolationError(this.key, this.rule);

  final WireViolationKey key;
  final String rule;

  @override
  String toString() => 'wire violation in ${key.type} at ${key.path}: $rule';
}

/// Checks each received event and payload, in debug and profile builds only
/// (AD6: a release build does not validate), and counts the violations per type
/// and path. Never throws: a violation changes nothing the app does with the
/// frame. Notifies its listeners when a frame adds to the count, so Recent
/// errors' line follows it (AD92, row PC3).
final class WireValidation extends ChangeNotifier {
  WireValidation({bool? enabled, this.recordFirst})
    : enabled = enabled ?? buildChecks();

  /// Whether this build checks: debug and profile do, release does not.
  static bool buildChecks({
    bool debug = kDebugMode,
    bool profile = kProfileMode,
  }) => debug || profile;

  final bool enabled;

  /// Where the first violation of each type and path goes: the app passes the
  /// failure diary (ErrorRecorder); null records nothing.
  final void Function(Object error)? recordFirst;
  final _counts = <WireViolationKey, int>{};
  var _total = 0;

  /// The count for each type and path seen.
  Map<WireViolationKey, int> get counts => Map.unmodifiable(_counts);

  /// Every violation counted.
  int get total => _total;

  /// The line Recent errors shows, or null when nothing was counted: the total,
  /// and the most frequent type and path (the first in type and path order on a
  /// tie).
  String? get summary {
    if (_counts.isEmpty) return null;
    final top = _counts.entries.reduce((a, b) {
      if (a.value != b.value) return a.value > b.value ? a : b;
      return a.key.toString().compareTo(b.key.toString()) <= 0 ? a : b;
    });
    final n = total;
    return '$n wire violation${n == 1 ? '' : 's'}; '
        'most often ${top.key} (${top.value})';
  }

  /// Checks one received frame. An `event` frame's event is checked against
  /// the event union, and any other key beside it against `EventPayload`; any
  /// other type in [wireResponseDefs] has its payload checked against its def.
  /// An absent or null payload, and a type the map lacks, are not checked.
  void observe(DecodedFrame frame) {
    if (!enabled) return;
    final before = _total;
    try {
      _check(frame);
    } catch (e) {
      // The check must never cost the frame (AD6): say so, and move on.
      debugPrint('mcremote: wire check failed: $e');
    }
    if (_total != before) notifyListeners();
  }

  void _check(DecodedFrame frame) {
    final tree = frame.wire;
    if (tree == null) return;
    final type = tree['type'];
    if (type is! String) return;
    final payload = tree['payload'];
    if (payload == null) return;
    if (type == 'event' && payload is Map<String, Object?>) {
      final event = payload['event'];
      final eventType = switch (event) {
        {'type': final String t} => t,
        _ => type,
      };
      _count(eventType, wireValidateEvent(event, WireDirection.receive));
      final rest = {...payload}..remove('event');
      _count(
        type,
        wireValidate('protocol.EventPayload', rest, WireDirection.receive),
      );
      return;
    }
    final def = wireResponseDefs[type];
    if (def == null) return;
    _count(type, wireValidate(def, payload, WireDirection.receive));
  }

  void _count(String type, List<WireViolation>? found) {
    for (final v in found ?? const <WireViolation>[]) {
      final key = WireViolationKey(type, v.path);
      final seen = _counts[key] ?? 0;
      _counts[key] = seen + 1;
      _total++;
      if (seen == 0) _recordFirst(WireViolationError(key, v.rule));
    }
  }

  /// A recorder that throws costs only this record, never the rest of the
  /// frame's count (AD92, row PC2).
  void _recordFirst(WireViolationError error) {
    try {
      recordFirst?.call(error);
    } catch (e) {
      debugPrint('mcremote: wire violation not recorded: $e');
    }
  }
}

// The keyed state, as the phone folds it
// (0251-MADR-an-optional-schema-standard-for-the-phone-wire.md, AD2, AD10,
// AD26, AD27; rows K2, S8 and CL1). It is the Dart half of the daemon's
// `internal/wire/state.go`: the container, over the fold the generator emits into
// `wire_gen.dart` (`wireKeyed`, `wireFoldKey`, `wireFoldOp`, `wireFoldMerge`),
// and the same canonical JSON, so a corpus case and a shared vector fold to the
// same bytes in both languages (`testdata/wire-fold-vectors.json`).
//
// Plain Dart over the exact-text tree [wireDecode] returns: an object is a
// `Map<String, Object?>`, a number a [WireNumber].

import 'wire_gen.dart';

/// One key's entry in the keyed state: the current snapshot (the whole event)
/// and the `seq` that is its version (AD26).
final class WireStateEntry {
  const WireStateEntry(this.type, this.key, this.seq, this.event);

  final String type;
  final String key;
  final int seq;
  final Map<String, Object?> event;
}

/// A session's keyed state: every keyed type's current snapshot, in the order
/// each key first appeared (AD10). Folding is the generated ops: `replace` and
/// `set` keep the whole event, `upsert` without a key merges what the event
/// carries into the held snapshot, and `remove` drops the key.
final class WireState {
  final Map<String, WireStateEntry> _slots = {};
  int _asOf = 0;

  /// The highest `seq` the state has seen.
  int get asOf => _asOf;

  /// The entries, in first-appearance order.
  List<WireStateEntry> get entries => List.unmodifiable(_slots.values);

  /// Folds one event, [seq] being its version. Reports whether the state
  /// changed. An event of a type that is not keyed, or at or below the version
  /// its key holds, changes nothing: a held version never goes down (AD11).
  bool apply(int seq, Map<String, Object?> event) {
    final type = event['type'];
    if (type is! String || !wireKeyed(type)) return false;
    note(seq);
    final op = wireFoldOp(type, event);
    final key = wireFoldKey(type, event);
    final id = '$type\u0000$key';
    final held = _slots[id];
    if (held != null && seq <= held.seq) return false;
    switch (op) {
      case 'remove':
        if (held == null) return false;
        _slots.remove(id);
        return true;
      case 'replace' || 'set':
        _slots[id] = WireStateEntry(type, key, seq, event);
        return true;
      case 'upsert':
        _slots[id] = WireStateEntry(
          type,
          key,
          seq,
          wireFoldMerge(held?.event, event),
        );
        return true;
    }
    return false;
  }

  /// Records that the session reached [seq], keyed or not (`as_of_seq`).
  void note(int seq) {
    if (seq > _asOf) _asOf = seq;
  }

  /// A `/clear`: the state empties with the history, and the `seq` lineage
  /// stays, so the next keyed events, whose `seq`s are above every earlier
  /// one, fold as keyframes (row CL1).
  void clear() => _slots.clear();

  /// The state document, canonical JSON: what a corpus case's `state.json`
  /// holds and the daemon saves in `history.json` (row K2).
  String doc() {
    final b = StringBuffer('{"as_of_seq":$_asOf,"entries":[');
    var first = true;
    for (final e in _slots.values) {
      if (!first) b.write(',');
      first = false;
      b.write('{"event":${wireCanonical(e.event)}');
      if (e.key.isNotEmpty) b.write(',"key":${wireCanonical(e.key)}');
      b.write(',"seq":${e.seq},"type":${wireCanonical(e.type)}}');
    }
    b.write(']}');
    return b.toString();
  }
}

/// Folds the events of one corpus case: line `i` is `seq` `i + 1`, since a
/// corpus line carries none (row K2).
WireState wireFoldLines(Iterable<String> lines) {
  final s = WireState();
  var n = 0;
  for (final line in lines) {
    n++;
    final v = wireDecode(line);
    if (v is Map<String, Object?>) s.apply(n, v);
    s.note(n);
  }
  return s;
}

/// [v] as the one canonical JSON both languages produce for hashing and for
/// state documents: keys sorted by code point, no insignificant whitespace,
/// numbers as their text, and in a string only `"`, `\` and U+0000 to U+001F
/// escaped (U+2028, U+2029 and the HTML characters raw), a lone surrogate
/// becoming U+FFFD (AD13). Not [wireEncode], which is Go's wire form.
String wireCanonical(Object? v) {
  final b = StringBuffer();
  _canon(b, v);
  return b.toString();
}

void _canon(StringBuffer b, Object? v) {
  switch (v) {
    case null:
      b.write('null');
    case bool():
      b.write(v ? 'true' : 'false');
    case int():
      b.write(v);
    case WireNumber():
      b.write(v.text);
    case String():
      _canonString(b, v);
    case List<Object?>():
      b.write('[');
      for (var n = 0; n < v.length; n++) {
        if (n > 0) b.write(',');
        _canon(b, v[n]);
      }
      b.write(']');
    case Map<String, Object?>():
      final keys = v.keys.toList()..sort(_byCodePoint);
      b.write('{');
      for (var n = 0; n < keys.length; n++) {
        if (n > 0) b.write(',');
        _canonString(b, keys[n]);
        b.write(':');
        _canon(b, v[keys[n]]);
      }
      b.write('}');
    default:
      throw ArgumentError.value(v, 'v', 'not a wire JSON value');
  }
}

int _byCodePoint(String a, String b) {
  final x = a.runes.iterator;
  final y = b.runes.iterator;
  while (true) {
    final hasX = x.moveNext();
    final hasY = y.moveNext();
    if (!hasX || !hasY) return hasX ? 1 : (hasY ? -1 : 0);
    if (x.current != y.current) return x.current - y.current;
  }
}

const _hexDigits = '0123456789abcdef';

void _canonString(StringBuffer b, String s) {
  b.write('"');
  for (var n = 0; n < s.length; n++) {
    final c = s.codeUnitAt(n);
    if (c >= 0xd800 && c <= 0xdbff && n + 1 < s.length) {
      final d = s.codeUnitAt(n + 1);
      if (d >= 0xdc00 && d <= 0xdfff) {
        b.writeCharCode(c);
        b.writeCharCode(d);
        n++;
        continue;
      }
    }
    switch (c) {
      case >= 0xd800 && <= 0xdfff:
        b.write('\u{fffd}');
      case 0x22:
        b.write(r'\"');
      case 0x5c:
        b.write(r'\\');
      case 0x08:
        b.write(r'\b');
      case 0x0c:
        b.write(r'\f');
      case 0x0a:
        b.write(r'\n');
      case 0x0d:
        b.write(r'\r');
      case 0x09:
        b.write(r'\t');
      case < 0x20:
        b.write(r'\u00');
        b.write(_hexDigits[c >> 4]);
        b.write(_hexDigits[c & 15]);
      default:
        b.writeCharCode(c);
    }
  }
  b.write('"');
}

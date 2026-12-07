// A v2 `caps` block as the daemon sends it, with every always-sent field present (0251 P9, rows CR1 and
// VM10), for tests that need a caps the phone accepts.

/// The full caps map; [overrides] replace entries and a null value removes one.
Map<String, Object?> fullCaps({
  int rev = 1,
  String? hash,
  Map<String, Object?> overrides = const {},
}) {
  final caps = <String, Object?>{
    'protocol': 2,
    'read_deadline_ms': 60000,
    'ping_interval_ms': 10000,
    'ws_ping_resets_deadline': false,
    'history_ring': 800,
    'max_frame_bytes': 1 << 20,
    'tls_resumed': false,
    'wire': {'rev': rev, 'schema_sha256': hash ?? ('0f' * 32)},
  };
  overrides.forEach((k, v) {
    if (v == null) {
      caps.remove(k);
    } else {
      caps[k] = v;
    }
  });
  return caps;
}

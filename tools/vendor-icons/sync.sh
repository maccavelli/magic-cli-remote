#!/usr/bin/env bash
# Regenerate the bundled vendor brand icons (MADR 0082 D5).
#
# Inputs, both committed next to this script:
#   ids.txt   — one upstream id per line: the union of a live opencode/kilo
#               catalog dump and the agent ids. Grows by hand when a
#               catalog gains vendors worth a real logo; anything missing
#               renders as a monogram, so staleness is cosmetic.
#   map.json  — id → Lobe Icons slug overrides for names that differ.
#   gobble-LICENSE, gobble-NOTICE
#             — Gobble's reviewed upstream LICENSE and NOTICE (Apache-2.0),
#               copied into the bundle on every run and never re-fetched.
#
# Output:
#   apps/mobile/assets/vendor_icons/<slug>.svg      (monochrome, deduplicated)
#   apps/mobile/assets/vendor_icons/gobble.svg, gobble-LICENSE, gobble-NOTICE,
#                                    gobble-SOURCE.txt
#   apps/mobile/lib/features/widgets/vendor_icon_manifest.g.dart
#
# The manifest is a const Dart map so lookup is compile-time — no runtime IO,
# no AssetManifest probing. Icons come from @lobehub/icons-static-svg (MIT),
# pinned below; monochrome variants only, so they tint with the theme.
# `gobble` is the exception: its turkey is Gobble's own artwork (Apache-2.0),
# identified only by the SHA-256 below (MADR 0179 A12). The URL is transport,
# not identity; a download whose digest differs fails the run before any
# output is touched. Review changed artwork, then update the digest by hand.
set -euo pipefail

LOBE_ICONS_VERSION=1.94.0
GOBBLE_ICON_SHA256=5c7e6c823f2d6ce65cb3d318d85c74378c40485b5fac6b7a6d81124103154685
GOBBLE_ICON_URL=https://raw.githubusercontent.com/maccavelli/gobble-cli/main/assets/gobble.svg

HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/../.." && pwd)"
ASSETS="$REPO/apps/mobile/assets/vendor_icons"
MANIFEST="$REPO/apps/mobile/lib/features/widgets/vendor_icon_manifest.g.dart"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "fetching @lobehub/icons-static-svg@${LOBE_ICONS_VERSION}…"
curl -fsSL -o "$TMP/pkg.tgz" \
  "https://registry.npmjs.org/@lobehub/icons-static-svg/-/icons-static-svg-${LOBE_ICONS_VERSION}.tgz"
tar -xzf "$TMP/pkg.tgz" -C "$TMP"

# Gobble's icon: validate everything before anything under $ASSETS or the
# manifest is touched. hashlib, not shasum/sha256sum, so macOS, Linux and Git
# Bash behave the same.
echo "fetching Gobble's icon…"
if ! curl -fsSL -o "$TMP/gobble.svg" "$GOBBLE_ICON_URL"; then
  echo "error: could not download Gobble's icon from $GOBBLE_ICON_URL" >&2
  exit 1
fi
for f in gobble-LICENSE gobble-NOTICE; do
  if [ ! -f "$HERE/$f" ]; then
    echo "error: $HERE/$f is missing (committed Gobble license input)" >&2
    exit 1
  fi
done
python3 - "$TMP/gobble.svg" "$GOBBLE_ICON_SHA256" <<'PY'
import hashlib, sys

path, want = sys.argv[1:3]
with open(path, 'rb') as f:
    got = hashlib.sha256(f.read()).hexdigest()
if got != want:
    sys.stderr.write(f"error: Gobble's icon has SHA-256 {got}, not the approved {want}\n")
    sys.exit(1)
PY

rm -rf "$ASSETS"
mkdir -p "$ASSETS"

python3 - "$HERE" "$TMP/package/icons" "$ASSETS" "$MANIFEST" "$LOBE_ICONS_VERSION" \
  "$TMP/gobble.svg" "$GOBBLE_ICON_SHA256" "$GOBBLE_ICON_URL" <<'PY'
import json, os, shutil, sys

here, icons, assets, manifest, version, gobble_svg, gobble_sha, gobble_url = sys.argv[1:9]

# Monochrome base variants only: `<slug>.svg`, skipping -color/-text/-brand.
def is_base(f):
    if not f.endswith('.svg'):
        return False
    slug = f[:-4]
    return not any(slug.endswith(s) for s in ('-color', '-text', '-brand', '-brand-color'))

available = {f[:-4] for f in os.listdir(icons) if is_base(f)}
# `gobble` never resolves through Lobe: the Gobble-sourced bytes own that name
# even if a later Lobe package ships a `gobble` slug (MADR 0179 A12, row I8).
available.discard('gobble')

ids = [l.strip() for l in open(os.path.join(here, 'ids.txt')) if l.strip()]
overrides = {
    k: v for k, v in json.load(open(os.path.join(here, 'map.json'))).items()
    if not k.startswith('_')
}

def resolve(i):
    if i in overrides:
        return overrides[i] if overrides[i] in available else None
    for c in (i, i.replace('_', '').replace('-', ''), i.replace('_', '-')):
        if c in available:
            return c
    return None

mapping, unmatched = {}, []
for i in sorted(set(ids)):
    if i == 'gobble':
        continue
    slug = resolve(i)
    if slug is None:
        unmatched.append(i)
    else:
        mapping[i] = slug

for slug in sorted(set(mapping.values())):
    shutil.copyfile(os.path.join(icons, slug + '.svg'),
                    os.path.join(assets, slug + '.svg'))

# Gobble's own artwork, after the Lobe copies. Its digest was checked above.
mapping['gobble'] = 'gobble'
shutil.copyfile(gobble_svg, os.path.join(assets, 'gobble.svg'))
for name in ('gobble-LICENSE', 'gobble-NOTICE'):
    shutil.copyfile(os.path.join(here, name), os.path.join(assets, name))
with open(os.path.join(assets, 'gobble-SOURCE.txt'), 'w', newline='\n') as f:
    f.write('gobble.svg: the Gobble turkey, Gobble\'s own artwork.\n')
    f.write(f'Source URL: {gobble_url}\n')
    f.write(f'SHA-256: {gobble_sha}\n')
    f.write('License: Apache-2.0, copyright the gobble authors.\n')
    f.write('gobble-LICENSE is the upstream LICENSE file and gobble-NOTICE is the upstream NOTICE file.\n')
    f.write('Only the SHA-256 identifies the artwork; the URL is where it is downloaded from.\n')
    f.write('Generated by tools/vendor-icons/sync.sh.\n')

with open(manifest, 'w') as f:
    f.write('// GENERATED by tools/vendor-icons/sync.sh — do not edit.\n')
    f.write(f'// Source: @lobehub/icons-static-svg {version} (MIT).\n')
    f.write(f'// Source: {gobble_url} sha256 {gobble_sha} (Apache-2.0), gobble only.\n')
    f.write(f'// {len(mapping)} of {len(set(ids))} known upstream ids have a brand icon;\n')
    f.write('// the rest render as monograms (MADR 0082 D5).\n\n')
    f.write('const Map<String, String> kVendorIconAssets = {\n')
    for i in sorted(mapping):
        f.write(f"  '{i}': 'assets/vendor_icons/{mapping[i]}.svg',\n")
    f.write('};\n')

print(f"matched {len(mapping)} ids -> {len(set(mapping.values()))} icons; "
      f"{len(unmatched)} ids fall back to monograms")
PY

if command -v dart >/dev/null 2>&1; then
  dart format "$MANIFEST" >/dev/null
fi

size_kb="$(du -sk "$ASSETS" | cut -f1)"
echo "vendor icons: ${size_kb} KB in $ASSETS"
if [ "$size_kb" -gt 400 ]; then
  echo "error: asset set exceeds the 400 KB budget (MADR 0082)" >&2
  exit 1
fi

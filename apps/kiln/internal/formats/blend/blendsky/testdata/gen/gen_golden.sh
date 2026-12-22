#!/bin/sh
# Regenerates blendsky/testdata/blender_sky.json: renders a few skies with Blender's Cycles at 16x8 through an equirectangular camera and keeps each pixel's ray direction and colour.
# Usage: gen_golden.sh /path/to/apps/kiln/internal/formats/blend/blendsky [blender]
set -e
here=$(cd "$(dirname "$0")" && pwd)
pkg=$1
blender=${2:-/Applications/Blender.app/Contents/MacOS/Blender}
tmp=$(mktemp -d)
python3 -I -c "
import json, sys
keep = ('preetham_t3', 'hosek_t45_a06', 'multi_low_custom', 'multi_below', 'multi_wrap', 'single_low_custom', 'single_below')
cases = [c for c in json.load(open(sys.argv[1])) if c['name'] in keep]
json.dump(cases, open(sys.argv[2], 'w'))" "$here/cases.json" "$tmp/cases.json"
timeout 600 "$blender" -b --factory-startup --python "$here/render.py" -- "$tmp/cases.json" "$tmp/out" 16 8 > "$tmp/render.log" 2>&1
python3 -I "$here/compact_golden.py" "$tmp/out/renders.json" "$pkg/testdata/blender_sky.json"
rm -rf "$tmp"

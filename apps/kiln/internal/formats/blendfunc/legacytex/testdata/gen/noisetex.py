"""Samples of the Noise texture, which draws from Blender's per-thread random generator on every call: the histogram of the values Texture.evaluate returns, to check their set and distribution. The depth (Tex.noisedepth, 2 by default) has no RNA property."""

import json
import os
from collections import Counter

import bpy

out = {"blender": bpy.app.version_string, "cases": []}
for depth in (2,):
    tex = bpy.data.textures.new("n", "NOISE")
    draws = 20000
    hist = Counter()
    color = set()
    for i in range(draws):
        r = tex.evaluate((0.1 * i, 0.2, 0.3))
        hist[round(r[3] * 3 ** (depth + 1))] += 1
        color.add(tuple(r[:3]))
    out["cases"].append({"depth": depth, "draws": draws, "hist": {str(k): v for k, v in sorted(hist.items())}, "rgb": sorted(color)[:4]})
path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "noisetex.json")
with open(path, "w") as f:
    json.dump(out, f, separators=(",", ":"))
    f.write("\n")
print("wrote", path)

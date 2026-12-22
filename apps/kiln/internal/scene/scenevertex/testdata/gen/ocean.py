"""Angular frequencies of the waves in Blender's Ocean modifier, measured from how fast each Fourier mode of the generated surface turns its phase.

With alignment and damping at 1 each wavenumber carries a single travelling wave, so its phase advances at that wave's angular frequency. The surface is sampled three times, 0.05 s apart, and a mode is kept only when its coefficient turns at constant magnitude and rate, which drops modes that still mix two directions.

Only modes whose x and y frequencies share a sign are kept: in the other two quadrants Blender's waves turn at the frequency of the wavenumber one step nearer the y axis, an indexing quirk of its grid that kiln does not copy.

Run from this directory: blender --background --factory-startup --python ocean.py -- ../ocean_blender.json
"""

import json
import math
import sys

import bpy
import numpy as np

SPATIAL = 50
RES = 8
DELTA = 0.05


def heights(depth, t):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.ops.mesh.primitive_plane_add()
    ob = bpy.context.object
    m = ob.modifiers.new("ocean", 'OCEAN')
    m.geometry_mode = 'GENERATE'
    m.resolution = RES
    m.viewport_resolution = RES
    m.spatial_size = SPATIAL
    m.choppiness = 0
    m.wave_alignment = 1
    m.damping = 1
    m.depth = depth
    m.random_seed = 1
    m.time = t
    me = ob.evaluated_get(bpy.context.evaluated_depsgraph_get()).to_mesh()
    n = int(round(math.sqrt(len(me.vertices))))
    z = np.array([v.co.z for v in me.vertices]).reshape(n, n)
    # The generated grid repeats its first row and column on the far edges.
    return z[:-1, :-1]


out = {"blender": bpy.app.version_string, "spatialSize": SPATIAL, "cases": []}
for depth in (200.0, 3.0):
    H = [np.fft.fft2(heights(depth, 1.0 + k * DELTA)) for k in range(3)]
    n = H[0].shape[0]
    power = np.abs(H[0]) ** 2
    modes = []
    for j in range(n):
        for i in range(n):
            if (i == 0 and j == 0) or power[j, i] < 1e-6 * power.max():
                continue
            h0, h1, h2 = H[0][j, i], H[1][j, i], H[2][j, i]
            # A single travelling wave is a pure rotation: equal magnitudes and h1^2 = h0 * h2.
            if abs(h1 * h1 - h0 * h2) > 1e-4 * abs(h1) ** 2 or abs(abs(h1) - abs(h0)) > 1e-4 * abs(h0):
                continue
            w1 = abs(np.angle(h1 / h0)) / DELTA
            w2 = abs(np.angle(h2 / h1)) / DELTA
            mx = i if i < n // 2 else i - n
            my = j if j < n // 2 else j - n
            if mx * my <= 0:
                continue
            modes.append([mx, my, round(0.5 * (w1 + w2), 7)])
    # A spread of wavenumbers is enough; keep every fourth mode.
    out["cases"].append({"depth": depth, "resolution": n, "modes": modes[::4]})
path = sys.argv[sys.argv.index("--") + 1]
with open(path, "w") as f:
    json.dump(out, f, separators=(",", ":"))

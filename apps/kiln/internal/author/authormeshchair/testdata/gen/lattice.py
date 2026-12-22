"""Golden displacements of the Lattice modifier for every interpolation type, read back from Blender's evaluated mesh.

The lattice object sits at the origin; Blender spaces its points one unit apart, so an axis of n points spans [-(n-1)/2, (n-1)/2]. Positions below are given as fractions of that span, in [-0.5, 0.5]. "axis" cases lift one point of a 5x1x1 lattice by 1 in y and record how far vertices along x move; "grid" cases displace a few points of a 4x3x3 lattice and record the moved positions of scattered vertices.

Run: Blender --background --factory-startup --python lattice.py (writes ../lattice.json)."""

import json
import os

import bpy

TYPES = ['KEY_LINEAR', 'KEY_CARDINAL', 'KEY_CATMULL_ROM', 'KEY_BSPLINE']
XS = [-0.5 + i / 40 for i in range(41)]
GRID_POINTS = [(-0.45, -0.3, 0.2), (0.0, 0.0, 0.0), (0.31, 0.12, -0.4), (-0.12, 0.44, 0.05), (0.5, -0.5, 0.5), (0.2, -0.21, -0.07), (-0.38, 0.27, -0.33)]
GRID_MOVES = {(1, 1, 1): (0.1, 0.2, -0.05), (2, 0, 2): (-0.15, 0.05, 0.1), (3, 2, 0): (0.0, -0.2, 0.12), (0, 1, 2): (0.07, 0.0, 0.0)}


def clear():
    for ob in list(bpy.data.objects):
        bpy.data.objects.remove(ob)


def deform(points, res, interp, moves):
    clear()
    lat = bpy.data.lattices.new("lat")
    lat.points_u, lat.points_v, lat.points_w = res
    lat.interpolation_type_u = lat.interpolation_type_v = lat.interpolation_type_w = interp
    lob = bpy.data.objects.new("lat", lat)
    bpy.context.scene.collection.objects.link(lob)
    for (i, j, k), d in moves.items():
        p = lat.points[(k * res[1] + j) * res[0] + i]
        p.co_deform = [a + b * (s if s else 1) for a, b, s in zip(p.co, d, [n - 1 for n in res])]
    span = [n - 1 for n in res]
    me = bpy.data.meshes.new("m")
    me.from_pydata([[c * s for c, s in zip(p, span)] for p in points], [], [])
    ob = bpy.data.objects.new("m", me)
    bpy.context.scene.collection.objects.link(ob)
    md = ob.modifiers.new("l", 'LATTICE')
    md.object = lob
    bpy.context.view_layer.update()
    ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get())
    return [[round(c / s if s else c, 7) for c, s in zip(v.co, span)] for v in ev.data.vertices]


out = {"xs": XS, "axis": {}, "gridPoints": GRID_POINTS, "gridMoves": [[list(k), list(v)] for k, v in GRID_MOVES.items()], "grid": {}}
for t in TYPES:
    name = t[4:].lower().replace("_", "-")
    rows = []
    for k in range(5):
        got = deform([(x, 0.0, 0.0) for x in XS], (5, 1, 1), t, {(k, 0, 0): (0.0, 1.0, 0.0)})
        rows.append([g[1] for g in got])
    out["axis"][name] = rows
    out["grid"][name] = deform(GRID_POINTS, (4, 3, 3), t, GRID_MOVES)

path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "lattice.json")
with open(path, "w") as fh:
    json.dump(out, fh, separators=(",", ":"))
    fh.write("\n")
print("wrote", path)

# Builds testdata/subsurfuv_<suffix>.blend, meshes with faces of no area in their UV maps run through the Subdivision Surface modifier, and subsurfuv_<suffix>.json.gz, each such mesh's vertices, edges and faces counted and its UV maps' values as Blender evaluates them, so blendgen can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_subsurf_uv.py -- <blendgen testdata dir> <suffix>
import bpy
import gzip
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def obj(name, verts, faces, uvs):
    """An object on a mesh of verts and faces whose UV map holds uvs, one per corner."""
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    layer = me.uv_layers.new(name="UVMap")
    for i, uv in enumerate(uvs):
        layer.data[i].uv = uv
    ob = bpy.data.objects.new(name, me)
    scene.collection.objects.link(ob)
    return ob


def grid(name, n, angle=0.0):
    """A plane of n by n quads, its UV map the unit square turned by angle, so that with one the UVs of a rim's faces lie on slanted lines."""
    c, s = math.cos(angle), math.sin(angle)
    verts = [(2 * i / n - 1, 2 * j / n - 1, 0) for j in range(n + 1) for i in range(n + 1)]
    faces = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    uvs = []
    for f in faces:
        for v in f:
            x, y = (verts[v][0] + 1) / 2, (verts[v][1] + 1) / 2
            uvs.append((c * x - s * y, s * x + c * y))
    return obj(name, verts, faces, uvs)


def strip(name, first, third):
    """Three quads folded along two edges, the middle one without area in the UV map and the outer ones' corners at first and third there."""
    verts = [(-1, 0, 0), (0, 0, 0), (0, 1, 0), (-1, 1, 0), (0, 0, -1), (0, 1, -1), (-1, 0, -1), (-1, 1, -1)]
    return obj(name, verts, [(0, 1, 2, 3), (1, 4, 5, 2), (4, 6, 7, 5)], first + [(1, 0), (1, 0), (1, 1), (1, 1)] + third)


# Solidify gives its rim faces no UV area, between the front, wound positively in the UV map, and the back, wound negatively.
solid = [grid("Solidified", 2), grid("SolidifiedTurned", 3, 0.7)]
for ob in solid:
    ob.modifiers.new("Solidify", "SOLIDIFY").thickness = 0.1
positive, negative = [(0, 0), (1, 0), (1, 1), (0, 1)], [(2, 0), (1, 0), (1, 1), (2, 1)]
onward, back = [(1, 0), (2, 0), (2, 1), (1, 1)], [(1, 0), (0, 0), (0, 1), (1, 1)]
strip("PositiveZeroPositive", positive, onward)
strip("PositiveZeroNegative", positive, back)
strip("NegativeZeroNegative", negative, back)
strip("NegativeZeroPositive", negative, onward)
for ob in scene.objects:
    ob.modifiers.new("Subdivision", "SUBSURF").levels = 1

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "subsurfuv_%s.blend" % SUFFIX), compress=True)
out = {}
dg = bpy.context.evaluated_depsgraph_get()
for ob in scene.objects:
    ev = ob.evaluated_get(dg)
    me = ev.to_mesh()
    out[ob.name] = {
        "vertices": len(me.vertices), "edges": len(me.edges), "faces": len(me.polygons),
        "polygons": [list(p.vertices) for p in me.polygons],
        "attributes": {"UVMap": {"domain": "CORNER", "type": "FLOAT2", "values": [[round(x, 5) + 0.0 for x in d.uv] for d in me.uv_layers["UVMap"].data]}},
    }
    ev.to_mesh_clear()
with gzip.open(os.path.join(OUT, "subsurfuv_%s.json.gz" % SUFFIX), "wt", compresslevel=9) as f:
    json.dump(out, f, separators=(",", ":"))

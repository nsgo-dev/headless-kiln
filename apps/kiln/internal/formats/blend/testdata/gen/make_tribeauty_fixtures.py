# Builds testdata/deform/tribeauty_<suffix>.blend, objects whose Triangulate modifiers cut random quads, some of them concave and all off their plane, and random n-gons by each quad method and by the Beauty and Clip n-gon methods; and tribeauty_<suffix>.json, the triangles Blender makes of each, as vertex triples, and its edges, in Blender's order.
#
#   timeout 120 Blender -b --factory-startup --python make_tribeauty_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import json
import math
import os
import random
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
rng = random.Random(16)


def quads(n, concave):
    """n quads around the unit square, jittered off it and off its plane; concave ones have a corner pulled in past the middle."""
    verts, faces = [], []
    for k in range(n):
        q = [(x + rng.uniform(-0.3, 0.3), y + rng.uniform(-0.3, 0.3), rng.uniform(-0.3, 0.3)) for x, y in ((0, 0), (1, 0), (1, 1), (0, 1))]
        if concave:
            j = rng.randrange(4)
            q[j] = (0.5 + (q[j][0] - 0.5) * rng.uniform(-0.6, 0.3), 0.5 + (q[j][1] - 0.5) * rng.uniform(-0.6, 0.3), q[j][2])
        faces.append(tuple(range(len(verts), len(verts) + 4)))
        verts += [(x + 2 * (k % 15), y + 2 * (k // 15), z) for x, y, z in q]
    return verts, faces


def ngons(n):
    """n star-like polygons of 5 to 10 corners, some concave, slightly off their plane."""
    verts, faces = [], []
    for k in range(n):
        c = rng.randrange(5, 11)
        pts = []
        for i in range(c):
            a = 2 * math.pi * i / c + rng.uniform(-0.2, 0.2)
            r = rng.uniform(0.5, 1.5)
            pts.append((r * math.cos(a) + 4 * (k % 10), r * math.sin(a) + 4 * (k // 10), rng.uniform(-0.1, 0.1)))
        faces.append(tuple(range(len(verts), len(verts) + c)))
        verts += pts
    return verts, faces


golden, edges = {}, {}
for name, (verts, faces), quad, ngon in (
    ("QuadsBeauty", quads(150, False), "BEAUTY", "BEAUTY"),
    ("ConcaveBeauty", quads(150, True), "BEAUTY", "BEAUTY"),
    ("NgonsBeauty", ngons(40), "BEAUTY", "BEAUTY"),
    ("QuadsFixed", quads(40, False), "FIXED", "CLIP"),
    ("QuadsAlternate", quads(40, True), "FIXED_ALTERNATE", "CLIP"),
    ("QuadsShortest", quads(40, False), "SHORTEST_DIAGONAL", "CLIP"),
    ("QuadsLongest", quads(40, True), "LONGEST_DIAGONAL", "CLIP"),
    ("NgonsClip", ngons(30), "BEAUTY", "CLIP"),
):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    ob = bpy.data.objects.new(name, me)
    scene.collection.objects.link(ob)
    m = ob.modifiers.new("Triangulate", "TRIANGULATE")
    m.quad_method, m.ngon_method = quad, ngon
bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()
for ob in scene.objects:
    ev = ob.evaluated_get(dg).data
    golden[ob.name] = [list(p.vertices) for p in ev.polygons]
    edges[ob.name] = [list(e.vertices) for e in ev.edges]
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "tribeauty_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "tribeauty_%s.json" % SUFFIX), "w") as f:
    json.dump({"triangles": golden, "edges": edges}, f, separators=(",", ":"))

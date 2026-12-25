# Builds testdata/marks_<suffix>.blend, meshes with creases, bevel weights, seams and sharp edges run through the Mirror, Array and Weld modifiers, some then through a Subdivision Surface or a Bevel by weight, and marks_<suffix>.json.gz, each such mesh as Blender evaluates it: its counts, and each vertex's position, crease and bevel weight and each edge's ends, crease, bevel weight, seam and sharp mark, so kiln can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_marks.py -- <blendgen testdata dir> <suffix>
import bpy
import gzip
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
OUT, SUFFIX = os.path.abspath(args[0]), args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
cases = []


def obj(name, verts, faces, marked=True):
    """An object on a mesh of verts and faces, each of whose edges and vertices has, when marked, a crease and a bevel weight of its own and each edge a seam and a sharp mark or not."""
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    ob = bpy.data.objects.new(name, me)
    scene.collection.objects.link(ob)
    if marked:
        rnd = random.Random(name)
        for attr, domain in (("crease_edge", "EDGE"), ("bevel_weight_edge", "EDGE"), ("crease_vert", "POINT"), ("bevel_weight_vert", "POINT")):
            for d in me.attributes.new(attr, "FLOAT", domain).data:
                d.value = rnd.random()
        for e in me.edges:
            e.use_seam, e.use_edge_sharp = rnd.random() < 0.5, rnd.random() < 0.5
    return ob


def modifier(ob, kind, **settings):
    """Adds a modifier of the settings given to ob."""
    md = ob.modifiers.new(kind.title(), kind)
    for k, v in settings.items():
        if k == "axes":
            md.use_axis = [a in v for a in "XYZ"]
        elif k == "bisect":
            md.use_bisect_axis = [a in v for a in "XYZ"]
        else:
            setattr(md, k, v)
    if ob not in cases:
        cases.append(ob)
    return md


def box(x0, x1, open_faces=()):
    """The vertices and faces of the box from x0 to x1 and 1 m either way in y and z, without the faces named."""
    v = [(x, y, z) for x in (x0, x1) for y in (-1, 1) for z in (-1, 1)]
    f = {"left": (0, 1, 3, 2), "back": (2, 3, 7, 6), "right": (6, 7, 5, 4), "front": (4, 5, 1, 0), "bottom": (2, 6, 4, 0), "top": (7, 3, 1, 5)}
    return v, [f[k] for k in f if k not in open_faces]


def set_marks(ob, attr, edges, value=1.0):
    """Gives the edges of ob's mesh between the vertex pairs given the value of attr and the others none."""
    data = ob.data.attributes.new(attr, "FLOAT", "EDGE").data
    for e in ob.data.edges:
        data[e.index].value = value if sorted(e.vertices) in [sorted(x) for x in edges] else 0.0


half = ("left",)
panel = [(0, 0, 0), (1, 0, 0), (1, 1, 0), (0, 1, 0)], [(0, 1, 2, 3)]
modifier(obj("Mirror", *box(0, 1, half)), "MIRROR")
modifier(obj("MirrorApart", *box(0, 1, half)), "MIRROR", use_mirror_merge=False)
modifier(obj("MirrorBisect", *box(-0.4, 1)), "MIRROR", axes="XY", bisect="XY")
modifier(obj("Array", *panel), "ARRAY", count=3, use_merge_vertices=True)
modifier(obj("ArrayApart", *panel), "ARRAY", count=2)
cap, plain = obj("Cap", *panel), obj("PlainCap", *panel, marked=False)
modifier(obj("ArrayCaps", *panel), "ARRAY", count=2, start_cap=cap, end_cap=plain, use_merge_vertices=True)
modifier(obj("PlainArrayCaps", *panel, marked=False), "ARRAY", count=2, start_cap=cap, end_cap=cap)
pivot = bpy.data.objects.new("Pivot", None)
pivot.rotation_euler = (0, 0, math.pi / 2)
scene.collection.objects.link(pivot)
modifier(obj("ArrayRing", [(1, 0, 0), (1, 0, 1), (0, 1, 1), (0, 1, 0)], [(0, 1, 2, 3)]), "ARRAY", count=4, use_relative_offset=False, use_object_offset=True, offset_object=pivot, use_merge_vertices=True, use_merge_vertices_cap=True)
modifier(obj("Weld", [(0, 0, 0), (1, 0, 0), (1, 1, 0), (0, 1, 0), (1, 0, 0), (2, 0, 0), (2, 1, 0), (1, 1, 0)], [(0, 1, 2, 3), (4, 5, 6, 7)]), "WELD")
# Half a box, its top edges creased or weighted, mirrored; and a box beside its copy.
top = [(1, 3), (3, 7), (7, 5), (5, 1)]
ob = obj("MirrorSubsurf", *box(0, 1, half), marked=False)
set_marks(ob, "crease_edge", top[1:], 0.8)
ob.data.attributes.new("crease_vert", "FLOAT", "POINT").data[4].value = 0.6
modifier(ob, "MIRROR")
modifier(ob, "SUBSURF", levels=2)
ob = obj("ArraySubsurf", *box(0, 1, ("left", "right")), marked=False)
set_marks(ob, "crease_edge", top, 0.8)
modifier(ob, "ARRAY", count=3, use_merge_vertices=True)
modifier(ob, "SUBSURF", levels=2)
ob = obj("MirrorBevel", *box(0, 1, half), marked=False)
set_marks(ob, "bevel_weight_edge", top[1:])
modifier(ob, "MIRROR")
modifier(ob, "BEVEL", limit_method="WEIGHT", width=0.2, segments=2)
ob = obj("ArrayBevel", *box(0, 1), marked=False)
set_marks(ob, "bevel_weight_edge", top)
modifier(ob, "ARRAY", count=2, relative_offset_displace=(1.5, 0, 0))
modifier(ob, "BEVEL", limit_method="WEIGHT", width=0.2, segments=2)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "marks_%s.blend" % SUFFIX), compress=True)
r = lambda x: round(x, 6) + 0.0
out = {}
dg = bpy.context.evaluated_depsgraph_get()
for ob in cases:
    ev = ob.evaluated_get(dg)
    me = ev.to_mesh()
    values = lambda name, n: [d.value for d in me.attributes[name].data] if name in me.attributes else [0.0] * n
    vc, vb = values("crease_vert", len(me.vertices)), values("bevel_weight_vert", len(me.vertices))
    ec, eb = values("crease_edge", len(me.edges)), values("bevel_weight_edge", len(me.edges))
    co = [[r(x) for x in v.co] for v in me.vertices]
    out[ob.name] = {
        "Faces": len(me.polygons),
        "Marked": [n in me.attributes for n in ("crease_edge", "bevel_weight_edge", "crease_vert", "bevel_weight_vert")],
        "Verts": [co[i] + [r(vc[i]), r(vb[i])] for i in range(len(co))],
        "Edges": [co[e.vertices[0]] + co[e.vertices[1]] + [r(ec[e.index]), r(eb[e.index]), int(e.use_seam), int(e.use_edge_sharp)] for e in me.edges],
    }
    ev.to_mesh_clear()
with gzip.open(os.path.join(OUT, "marks_%s.json.gz" % SUFFIX), "wt", compresslevel=9) as f:
    json.dump(out, f, separators=(",", ":"))

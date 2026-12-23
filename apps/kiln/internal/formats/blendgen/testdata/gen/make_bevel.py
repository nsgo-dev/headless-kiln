# Builds testdata/bevel_b52.blend, meshes run through the Bevel modifier, and bevel_b52.json.gz, each such mesh as Blender evaluates it: its vertex, edge and face counts, positions, faces and each face's material slot and smooth shading, so blendgen can be held to Blender's; and the objects whose settings kiln does not evaluate.
#
#   timeout 300 Blender -b --factory-startup --python make_bevel.py -- <blendgen testdata dir>
import bmesh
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

OUT = os.path.abspath(sys.argv[sys.argv.index("--") + 1])
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
row = [0]
golden = {"unsupported": []}


def obj(name, me, unsupported=False, **settings):
    """An object on mesh me with a Bevel modifier of the settings given, the width 0.2 unless they say otherwise."""
    ob = bpy.data.objects.new(name, me)
    ob.location = (row[0] * 4, 0, 0)
    row[0] += 1
    bpy.context.scene.collection.objects.link(ob)
    md = ob.modifiers.new("Bevel", "BEVEL")
    md.width = 0.2
    for k, v in settings.items():
        setattr(md, k, v)
    if unsupported:
        golden["unsupported"].append(name)
    return ob


def cube(name, weights=None, smooth=False):
    """A 2 m cube, its edges given bevel weights by edge index, smooth shaded or flat, with its second face in material slot 1."""
    me = bpy.data.meshes.new(name)
    v = [(x, y, z) for x in (-1, 1) for y in (-1, 1) for z in (-1, 1)]
    me.from_pydata(v, [], [(0, 1, 3, 2), (2, 3, 7, 6), (6, 7, 5, 4), (4, 5, 1, 0), (2, 6, 4, 0), (7, 3, 1, 5)])
    me.update()
    if weights:
        bw = me.attributes.new("bevel_weight_edge", "FLOAT", "EDGE")
        for i, w in weights.items():
            bw.data[i].value = w
    for p in me.polygons:
        p.use_smooth = smooth
    me.polygons[1].material_index = 1
    return me


def cylinder(name, n=16):
    """A closed cylinder of radius 1 and height 2 with n sides."""
    me = bpy.data.meshes.new(name)
    v = [(math.cos(2 * math.pi * i / n), math.sin(2 * math.pi * i / n), z) for z in (-1, 1) for i in range(n)]
    faces = [(i, (i + 1) % n, n + (i + 1) % n, n + i) for i in range(n)]
    faces += [tuple(range(n - 1, -1, -1)), tuple(range(n, 2 * n))]
    me.from_pydata(v, [], faces)
    me.update()
    return me


def prism(name):
    """A triangular prism whose long edges meet at 60 degrees, so its bevels are not square."""
    me = bpy.data.meshes.new(name)
    tri = [(0, 0), (1.5, 0), (0.75, 1.3)]
    v = [(x, y, z) for z in (-1, 1) for x, y in tri]
    me.from_pydata(v, [], [(2, 1, 0), (3, 4, 5), (0, 1, 4, 3), (1, 2, 5, 4), (2, 0, 3, 5)])
    me.update()
    return me


for seg in (1, 2, 3, 4, 5):
    obj("CubeSeg%d" % seg, cube("CubeSeg%d" % seg), limit_method="NONE", segments=seg)
obj("CubeAngle", cube("CubeAngle"), segments=2)
obj("CubeSmooth", cube("CubeSmooth", smooth=True), limit_method="NONE", segments=2)
for shape in (0.3, 0.8):
    obj("CubeShape%d" % (shape * 10), cube("CubeShape%d" % (shape * 10)), limit_method="NONE", segments=2, profile=shape)
# One edge, so each end slides along the edges it meets; two edges meeting at a corner; and edges of different weights.
for seg in (1, 2, 3):
    obj("CubeOneEdge%d" % seg, cube("CubeOneEdge%d" % seg, {0: 1.0}), limit_method="WEIGHT", segments=seg)
    obj("CubeTwoEdges%d" % seg, cube("CubeTwoEdges%d" % seg, {0: 1.0, 1: 1.0}), limit_method="WEIGHT", segments=seg)
obj("CubeWeights", cube("CubeWeights", {0: 1.0, 3: 0.5}), limit_method="WEIGHT", segments=2)
for seg in (1, 2, 4):
    obj("CylinderSeg%d" % seg, cylinder("CylinderSeg%d" % seg), segments=seg)
obj("PrismSeg1", prism("PrismSeg1"), limit_method="NONE", segments=1)
obj("PrismOneEdge2", prism("PrismOneEdge2"), limit_method="WEIGHT", segments=2)
prism_me = bpy.data.objects["PrismOneEdge2"].data
bw = prism_me.attributes.new("bevel_weight_edge", "FLOAT", "EDGE")
for i, e in enumerate(prism_me.edges):
    bw.data[i].value = 1.0 if sorted(e.vertices) == [1, 4] else 0.0
# A cube cut into 2x2 quads on each side, so each bevelled edge passes through vertices of four faces between its two halves.
for seg in (1, 2):
    me = cube("GridCube%d" % seg)
    bm = bmesh.new()
    bm.from_mesh(me)
    bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=1, use_grid_fill=True)
    bm.to_mesh(me)
    bm.free()
    obj("GridCube%d" % seg, me, segments=seg)
# The same cube subdivided once by Catmull-Clark, with the modifier's defaults: its quads are not flat, and every edge is bevelled, through vertices of three and four faces.
src = bpy.data.objects.new("SubsurfSource", cube("SubsurfSource"))
bpy.context.scene.collection.objects.link(src)
src.modifiers.new("Subdivision", "SUBSURF").levels = 1
smooth = bpy.data.meshes.new_from_object(src.evaluated_get(bpy.context.evaluated_depsgraph_get()))
bpy.data.objects.remove(src)
smooth.name = "SubsurfDefaults"
ob = obj("SubsurfDefaults", smooth)
ob.modifiers["Bevel"].width = 0.1
# The Width and Depth width types, on the box's square edges and the prism's sharper ones.
for kind in ("WIDTH", "DEPTH"):
    obj("Cube%s" % kind.title(), cube("Cube%s" % kind.title()), limit_method="NONE", segments=2, offset_type=kind)
    obj("Prism%s" % kind.title(), prism("Prism%s" % kind.title()), limit_method="NONE", segments=1, offset_type=kind)
# Widths the clamp narrows, all by one factor: the box's, and a box three times as long, where its short edges set the factor for its long ones; one edge alone is not narrowed while its vertices stay on their edges.
obj("CubeClamped", cube("CubeClamped"), limit_method="NONE", width=1.5)
for name, w, weights in (("LongClamped", 1.2, None), ("LongOneEdge", 1.5, {3: 1.0})):
    me = cube(name, weights)
    for vert in me.vertices:
        vert.co.x *= 3
    obj(name, me, limit_method="WEIGHT" if weights else "NONE", width=w)
# Profiles of other shapes and odd numbers of segments along one edge, whose points lie equal chords apart.
obj("CubeOneEdge5Shape", cube("CubeOneEdge5Shape", {0: 1.0}), limit_method="WEIGHT", segments=5, profile=0.7)
obj("CubeOneEdge3Shape", cube("CubeOneEdge3Shape", {0: 1.0}), limit_method="WEIGHT", segments=3, profile=0.3)
# Settings kiln reports: affecting vertices and the Percent width type.
obj("CubeVertices", cube("CubeVertices"), True, limit_method="NONE", affect="VERTICES")
obj("CubePercent", cube("CubePercent"), True, limit_method="NONE", offset_type="PERCENT")


dg = bpy.context.evaluated_depsgraph_get()
for ob in bpy.data.objects:
    if ob.name in golden["unsupported"]:
        continue
    me = ob.evaluated_get(dg).to_mesh()
    golden[ob.name] = {
        "Vertices": len(me.vertices),
        "Edges": len(me.edges),
        "Faces": len(me.polygons),
        "Positions": [[round(x, 6) for x in v.co] for v in me.vertices],
        "Polygons": [list(p.vertices) for p in me.polygons],
        "Materials": [p.material_index for p in me.polygons],
        "Smooth": [p.use_smooth for p in me.polygons],
    }
    ob.evaluated_get(dg).to_mesh_clear()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "bevel_b52.blend"), compress=True)
with gzip.open(os.path.join(OUT, "bevel_b52.json.gz"), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)

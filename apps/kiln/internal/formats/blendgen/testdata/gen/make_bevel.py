# Builds testdata/bevel_b52.blend, meshes run through the Bevel modifier, and bevel_b52.json.gz, each such mesh as Blender evaluates it: its vertex, edge and face counts, positions, faces and each face's material slot and smooth shading, and the attributes it carries, so blendgen can be held to Blender's; and the objects whose settings kiln does not evaluate.
#
#   timeout 300 Blender -b --factory-startup --python make_bevel.py -- <blendgen testdata dir>
import bmesh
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
    decorate(ob)
    md = ob.modifiers.new("Bevel", "BEVEL")
    md.width = 0.2
    for k, v in settings.items():
        setattr(md, k, v)
    if unsupported:
        golden["unsupported"].append(name)
    return ob


def decorate(ob):
    """Gives object ob's mesh attributes of values that tell its elements apart: a UV map and a byte colour on the corners, a float, an integer and a boolean on the vertices and a vertex group holding every other vertex, a float, a seam and a sharp mark on the edges and a float on the faces. The UV map and colour are the same at every corner of a vertex, since where they differ across a bevelled edge Blender picks the face of the middle of an odd number of segments by another rule, which kiln does not reproduce."""
    me = ob.data
    rnd = random.Random(ob.name)
    uvs = [(rnd.random(), rnd.random()) for _ in me.vertices]
    cols = [(rnd.random(), rnd.random(), rnd.random(), 1) for _ in me.vertices]
    uv, col = me.uv_layers.new(name="UVMap"), me.color_attributes.new("Col", "BYTE_COLOR", "CORNER")
    for loop in me.loops:
        uv.data[loop.index].uv, col.data[loop.index].color = uvs[loop.vertex_index], cols[loop.vertex_index]
    for name, kind, value in (("pf", "FLOAT", rnd.random), ("pi", "INT", lambda: rnd.randrange(1000)), ("pb", "BOOLEAN", lambda: rnd.random() < 0.3)):
        for d in me.attributes.new(name, kind, "POINT").data:
            d.value = value()
    for d in me.attributes.new("ef", "FLOAT", "EDGE").data:
        d.value = rnd.random()
    for d in me.attributes.new("ff", "FLOAT", "FACE").data:
        d.value = rnd.random()
    for e in me.edges:
        e.use_seam, e.use_edge_sharp = rnd.random() < 0.5, rnd.random() < 0.5
    group = ob.vertex_groups.new(name="Group")
    for v in range(0, len(me.vertices), 2):
        group.add([v], rnd.random(), "REPLACE")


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


def block(name, base, weights=None):
    """A prism 1.4 m tall on the quad base, its edges given bevel weights by edge index."""
    me = bpy.data.meshes.new(name)
    v = [(x, y, z) for z in (-0.7, 0.7) for x, y in base]
    me.from_pydata(v, [], [(3, 2, 1, 0), (4, 5, 6, 7), (0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7)])
    me.update()
    if weights:
        bw = me.attributes.new("bevel_weight_edge", "FLOAT", "EDGE")
        for i, w in weights.items():
            bw.data[i].value = w
    return me


def pyramid(name):
    """A square pyramid whose apex, vertex 0, joins four faces."""
    me = bpy.data.meshes.new(name)
    v = [(0, 0, 1), (1, 0, 0), (0, 1, 0), (-1, 0, 0), (0, -1, 0)]
    me.from_pydata(v, [], [(0, 1, 2), (0, 2, 3), (0, 3, 4), (0, 4, 1), (4, 3, 2, 1)])
    me.update()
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
# The Percent and Absolute width types measure along each face's other edge at each end: on parallelogram faces, whose corners agree at both ends of every edge, clamped and on weighted edges, on a long box, whose two-segment corners kiln reports, and on one edge of a box with a slanted side, whose two ends differ.
para = [(0, 0), (2, 0), (2.8, 1.5), (0.8, 1.5)]
skew = [(-1, -1), (1, -1), (1.6, 1), (-1, 1)]
obj("ParaPercent", block("ParaPercent", para), limit_method="NONE", segments=1, offset_type="PERCENT", width_pct=10)
obj("ParaAbsolute", block("ParaAbsolute", para), limit_method="NONE", segments=1, offset_type="ABSOLUTE")
obj("ParaPercentClamped", block("ParaPercentClamped", para), limit_method="NONE", segments=1, offset_type="PERCENT", width_pct=70)
obj("ParaClamped", block("ParaClamped", para), limit_method="NONE", segments=1, width=0.9)
obj("ParaPercentWeights", block("ParaPercentWeights", para, {3: 0.5, 1: 1.0}), limit_method="WEIGHT", segments=2, offset_type="PERCENT", width_pct=10)
long_me = cube("LongPercent")
for vert in long_me.vertices:
    vert.co.x *= 3
obj("LongPercent", long_me, limit_method="NONE", segments=1, offset_type="PERCENT", width_pct=10)
long_me = cube("LongPercent2")
for vert in long_me.vertices:
    vert.co.x *= 3
obj("LongPercent2", long_me, limit_method="NONE", segments=2, offset_type="PERCENT", width_pct=10)
obj("SkewAbsoluteEdge", block("SkewAbsoluteEdge", skew, {3: 1.0}), limit_method="WEIGHT", segments=2, offset_type="ABSOLUTE")
obj("SkewPercentEdge", block("SkewPercentEdge", skew, {3: 1.0}), limit_method="WEIGHT", segments=3, offset_type="PERCENT", width_pct=10)
obj("SkewAbsolute", block("SkewAbsolute", skew), limit_method="NONE", segments=1, offset_type="ABSOLUTE")
# The vertex group limit bevels the edges whose two vertices weigh at least half, or at most half inverted, a vertex outside the group weighing 0.
for name, invert in (("CubeGroup", False), ("CubeGroupInvert", True)):
    ob = obj(name, cube(name), limit_method="VGROUP", segments=2, invert_vertex_group=invert)
    limit = ob.vertex_groups.new(name="Limit")
    for v, w in ((0, 1.0), (1, 1.0), (2, 0.5), (3, 0.4)):
        limit.add([v], w, "REPLACE")
    ob.modifiers["Bevel"].vertex_group = "Limit"
# Mark Seam and Mark Sharp carry the marks of two or more of a corner's edges onto the profiles of the others, on a box's corners and the four-edged apex of a pyramid.
def marks(ob, field, edges):
    """Sets the mark field on exactly the edges of ob's mesh between the vertex pairs given."""
    for e in ob.data.edges:
        setattr(e, field, sorted(e.vertices) in [sorted(x) for x in edges])


marks(obj("CubeMarkSeam", cube("CubeMarkSeam"), limit_method="NONE", segments=2, mark_seam=True), "use_seam", [(0, 2), (0, 1), (6, 7), (3, 7), (5, 7)])
marks(obj("CubeMarkSharp", cube("CubeMarkSharp"), limit_method="NONE", segments=1, mark_sharp=True), "use_edge_sharp", [(0, 2), (0, 1), (6, 7), (3, 7)])
ob = obj("PyramidMarkSeam", pyramid("PyramidMarkSeam"), limit_method="NONE", segments=1, mark_seam=True, mark_sharp=True)
marks(ob, "use_seam", [(0, 1), (0, 2)])
marks(ob, "use_edge_sharp", [(0, 1), (0, 3), (1, 2)])
# Harden Normals keeps the original faces' shading and shades the bevels smoothly into them, on flat and smooth faces; kiln reports two bevels meeting among smooth faces.
obj("CubeHarden", cube("CubeHarden"), limit_method="NONE", segments=2, harden_normals=True)
obj("CubeHardenSmooth", cube("CubeHardenSmooth", {0: 1.0, 1: 1.0}, smooth=True), limit_method="WEIGHT", segments=3, profile=0.3, harden_normals=True)
obj("CubeOneEdgeHarden", cube("CubeOneEdgeHarden", {0: 1.0}), limit_method="WEIGHT", segments=4, profile=0.3, harden_normals=True)
obj("CubeOneEdgeHardenSmooth", cube("CubeOneEdgeHardenSmooth", {0: 1.0}, smooth=True), limit_method="WEIGHT", segments=3, harden_normals=True)
obj("CubeHardenSmooth2", cube("CubeHardenSmooth2", smooth=True), limit_method="NONE", segments=2, harden_normals=True)
obj("PrismHarden", prism("PrismHarden"), limit_method="NONE", segments=1, harden_normals=True)
# Affecting vertices, in one segment: every width type, on a box with a slanted side, a pyramid's apex and a prism's 60 degree corners, by bevel weight, by vertex group and clamped.
obj("CubeVertices", cube("CubeVertices"), limit_method="NONE", affect="VERTICES")
for kind in ("OFFSET", "WIDTH", "DEPTH", "PERCENT", "ABSOLUTE"):
    name = "SkewVertices" + kind.title()
    obj(name, block(name, skew), limit_method="NONE", affect="VERTICES", offset_type=kind, width=10 if kind == "PERCENT" else 0.2)
obj("PyramidVertices", pyramid("PyramidVertices"), limit_method="NONE", affect="VERTICES", offset_type="WIDTH")
obj("PrismVertices", prism("PrismVertices"), limit_method="NONE", affect="VERTICES", offset_type="DEPTH")
me = cube("CubeVerticesWeight")
bw = me.attributes.new("bevel_weight_vert", "FLOAT", "POINT")
for i, w in ((0, 1.0), (3, 0.5), (6, 0.25)):
    bw.data[i].value = w
obj("CubeVerticesWeight", me, limit_method="WEIGHT", affect="VERTICES")
ob = obj("CubeVerticesGroup", cube("CubeVerticesGroup"), limit_method="VGROUP", affect="VERTICES")
limit = ob.vertex_groups.new(name="Limit")
for v, w in ((0, 1.0), (2, 0.5), (5, 0.4), (7, 0.9)):
    limit.add([v], w, "REPLACE")
ob.modifiers["Bevel"].vertex_group = "Limit"
obj("CubeVerticesClamped", cube("CubeVerticesClamped"), limit_method="NONE", affect="VERTICES", width=1.5)
# Corner patches of more segments: box corners of every shape, the square profile from 0.95 up, a box with a moved corner and a prism, whose corners take the box corner's patch mapped onto them, a pyramid's apex of four edges, and Harden Normals and Mark Seam across them.
for seg in (6, 7, 8):
    obj("CubeSeg%d" % seg, cube("CubeSeg%d" % seg), limit_method="NONE", segments=seg)
for seg, shape in ((3, 0.3), (4, 0.8), (5, 0.25), (3, 0.97), (4, 1.0)):
    name = "CubeSeg%dShape%d" % (seg, round(shape * 100))
    obj(name, cube(name), limit_method="NONE", segments=seg, profile=shape)


def moved(name):
    """The 2 m cube with its vertex 7 moved off the box, so its corners there are skewed."""
    me = cube(name)
    me.vertices[7].co = (1.3, 1.2, 1.1)
    return me


for seg in (2, 3, 4, 5):
    obj("MovedSeg%d" % seg, moved("MovedSeg%d" % seg), limit_method="NONE", segments=seg, width=0.15)
obj("PrismSeg3", prism("PrismSeg3"), limit_method="NONE", segments=3, width=0.15)
for seg in (2, 4):
    obj("PyramidSeg%d" % seg, pyramid("PyramidSeg%d" % seg), limit_method="NONE", segments=seg, width=0.15)
obj("CubeHarden3", cube("CubeHarden3"), limit_method="NONE", segments=3, harden_normals=True)
marks(obj("CubeMarkSeam4", cube("CubeMarkSeam4"), limit_method="NONE", segments=4, mark_seam=True), "use_seam", [(0, 2), (0, 1), (6, 7), (3, 7), (5, 7)])
# Vertex bevels of more segments, which close each vertex with a patch of the pyramid apex's kind.
for seg in (2, 4):
    obj("CubeVertices%d" % seg, cube("CubeVertices%d" % seg), limit_method="NONE", affect="VERTICES", segments=seg)
obj("PyramidVertices4", pyramid("PyramidVertices4"), limit_method="NONE", affect="VERTICES", segments=4, profile=0.3)
# Patches kiln reports: a pyramid's apex and a vertex bevel of a number of segments other than a power of two, whose points Blender places by a rule not reproduced.
obj("PyramidSeg3", pyramid("PyramidSeg3"), limit_method="NONE", segments=3, width=0.15)
obj("CubeVertices3", cube("CubeVertices3"), limit_method="NONE", affect="VERTICES", segments=3)



def weigh(me, pairs, weight=1.0, rest=0.0):
    """Gives mesh me's edges between the vertex pairs given the bevel weight weight and every other edge rest."""
    bw = me.attributes.get("bevel_weight_edge") or me.attributes.new("bevel_weight_edge", "FLOAT", "EDGE")
    want = [sorted(x) for x in pairs]
    for e in me.edges:
        bw.data[e.index].value = weight if sorted(e.vertices) in want else rest
    return me


def lprism(name, diagonal=False):
    """An L-shaped prism 1.5 m tall, whose top and bottom have a reflex corner at vertices 3 and 9; with diagonal its top is split by an edge from that corner to the opposite one, vertex 6."""
    L = [(0, 0), (2, 0), (2, 1), (1, 1), (1, 2), (0, 2)]
    me = bpy.data.meshes.new(name)
    v = [(x, y, z) for z in (0, 1.5) for x, y in L]
    faces = [(5, 4, 3, 2, 1, 0)] + [(i, (i + 1) % 6, 6 + (i + 1) % 6, 6 + i) for i in range(6)]
    faces += [(6, 7, 8, 9), (9, 10, 11, 6)] if diagonal else [(6, 7, 8, 9, 10, 11)]
    me.from_pydata(v, [], faces)
    me.update()
    return me


# Miters: Inner Arc on a box's corners (a hexagon patch in one segment) and on two edges meeting at a corner, whose face beside the vertical edge takes the arc; Outer Patch and Arc at the L's reflex corners; and the patches of two and four segments they bound, which Blender fills as any corner of more edges.
obj("CubeMiterInner1", cube("CubeMiterInner1"), limit_method="NONE", segments=1, miter_inner="MITER_ARC", spread=0.05)
obj("CubeTwoEdgesMiter1", cube("CubeTwoEdgesMiter1", {0: 1.0, 1: 1.0}), limit_method="WEIGHT", segments=1, miter_inner="MITER_ARC", spread=0.1)
for seg, outer, inner, shape in ((1, "PATCH", "ARC", 0.5), (1, "ARC", "SHARP", 0.5), (2, "PATCH", "ARC", 0.5), (2, "ARC", "ARC", 0.5), (4, "ARC", "SHARP", 0.3), (4, "PATCH", "ARC", 0.8)):
    name = "LMiter%s%s%d" % (outer.title(), inner.title(), seg)
    obj(name, lprism(name), limit_method="NONE", segments=seg, width=0.15, profile=shape, miter_outer="MITER_" + outer, miter_inner="MITER_" + inner, spread=0.05)
obj("CubeMiterInner2", cube("CubeMiterInner2"), limit_method="NONE", segments=2, miter_inner="MITER_ARC", spread=0.05)


def star(name):
    """A prism 1.5 m tall on a five-pointed star, whose tips are sharp and whose inner corners are reflex."""
    pts = [((2.5 if i % 2 == 0 else 1.1) * math.cos(math.pi * i / 5), (2.5 if i % 2 == 0 else 1.1) * math.sin(math.pi * i / 5)) for i in range(10)]
    me = bpy.data.meshes.new(name)
    v = [(x, y, z) for z in (0, 1.5) for x, y in pts]
    me.from_pydata(v, [], [tuple(range(9, -1, -1)), tuple(range(10, 20))] + [(i, (i + 1) % 10, 10 + (i + 1) % 10, 10 + i) for i in range(10)])
    me.update()
    return me


obj("StarMiter1", star("StarMiter1"), limit_method="NONE", segments=1, width=0.15, miter_outer="MITER_ARC", miter_inner="MITER_ARC", spread=0.05)
obj("StarMiter2", star("StarMiter2"), limit_method="NONE", segments=2, width=0.15, miter_outer="MITER_PATCH", miter_inner="MITER_ARC", spread=0.05)
obj("CubeTwoEdgesMiter4", cube("CubeTwoEdgesMiter4", {0: 1.0, 1: 1.0}), limit_method="WEIGHT", segments=4, profile=0.3, miter_inner="MITER_ARC", spread=0.1)
# Miters kiln reports: a patch of three segments, an outer Arc of two segments whose arms differ (the L's top edge from its reflex corner narrower), an inner Arc on a diagonal that slides at both ends with Sharp outer miters, where Blender moves the offsets, and a patch of the square profile.
obj("LMiterSeg3", lprism("LMiterSeg3"), unsupported=True, limit_method="NONE", segments=3, width=0.15, miter_outer="MITER_PATCH", miter_inner="MITER_ARC")
me = lprism("LMiterArcWeights2")
weigh(me, [(8, 9)], 0.6, 1.0)
obj("LMiterArcWeights2", me, unsupported=True, limit_method="WEIGHT", segments=2, width=0.15, miter_outer="MITER_ARC")
me = lprism("LDiagMiter", diagonal=True)
weigh(me, [(6, 9)], 0.0, 1.0)
obj("LDiagMiter", me, unsupported=True, limit_method="WEIGHT", segments=1, width=0.15, miter_inner="MITER_ARC")
obj("CubeMiterSquare", cube("CubeMiterSquare"), unsupported=True, limit_method="NONE", segments=2, profile=1.0, miter_inner="MITER_ARC")


def custom(ob, pts, types, straight=False, even=False):
    """Gives ob's Bevel the custom profile through the inner points pts, its points' handles of the types given, both handles of a point alike."""
    md = ob.modifiers["Bevel"]
    md.profile_type = "CUSTOM"
    cp = md.custom_profile
    for x, y in pts:
        cp.points.add(x, y)
    for i, t in enumerate(types):
        for p in cp.points:
            p.select = False
        cp.points[i].select = True
        cp.points[i].handle_type_1 = t
        cp.points[i].select = False
    cp.use_sample_straight_edges, cp.use_sample_even_lengths = straight, even
    cp.update()
    return ob


# The custom profile along one edge, oriented from its lower offset point, on a box and a rotated box; through a vertex of two bevelled edges and round the box's top, whose chains share one orientation; round a cylinder's rims; and in one segment at a box's corners. Kiln reports its corner patches of more segments.
custom(obj("CubeOneEdgeCustom4", cube("CubeOneEdgeCustom4", {0: 1.0}), limit_method="WEIGHT", segments=4), [(0.8, 0.8)], ["AUTO"] * 3)
me = cube("RotatedOneEdgeCustom3", {0: 1.0})
rot = (0.3, -0.7, 1.1)
for vert in me.vertices:
    x, y, z = vert.co
    for axis, a in enumerate(rot):
        c, s = math.cos(a), math.sin(a)
        if axis == 0:
            y, z = c * y - s * z, s * y + c * z
        elif axis == 1:
            x, z = c * x + s * z, -s * x + c * z
        else:
            x, y = c * x - s * y, s * x + c * y
    vert.co = (x, y, z)
custom(obj("RotatedOneEdgeCustom3", me, limit_method="WEIGHT", segments=3), [(0.9, 0.3)], ["VECTOR"] * 3)
custom(obj("CubeTwoEdgesCustom3", cube("CubeTwoEdgesCustom3", {0: 1.0, 1: 1.0}), limit_method="WEIGHT", segments=3), [(0.8, 0.4), (0.5, 0.45), (0.2, 0.9)], ["AUTO", "VECTOR", "AUTO", "VECTOR", "AUTO"])
me = weigh(cube("CubeTopCustom5"), [(1, 3), (3, 7), (7, 5), (5, 1)])
custom(obj("CubeTopCustom5", me, limit_method="WEIGHT", segments=5), [(0.75, 0.15), (0.6, 0.6), (0.15, 0.75)], ["AUTO"] * 5, even=True)
custom(obj("CylinderCustom3", cylinder("CylinderCustom3"), segments=3, width=0.15), [(0.8, 0.4), (0.3, 0.7)], ["VECTOR", "AUTO", "AUTO", "VECTOR"], straight=True)
custom(obj("CubeCustom1", cube("CubeCustom1"), limit_method="NONE", segments=1), [(0.8, 0.8)], ["AUTO"] * 3)
custom(obj("CubeCustom2", cube("CubeCustom2"), unsupported=True, limit_method="NONE", segments=2), [(0.8, 0.8)], ["AUTO"] * 3)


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
        "UV": [[[round(x, 6) for x in me.uv_layers["UVMap"].data[i].uv] for i in p.loop_indices] for p in me.polygons],
        "Col": [[[round(x, 6) for x in me.attributes["Col"].data[i].color] for i in p.loop_indices] for p in me.polygons],
        "PF": [round(d.value, 6) for d in me.attributes["pf"].data],
        "PI": [d.value for d in me.attributes["pi"].data],
        "PB": [d.value for d in me.attributes["pb"].data],
        "Group": [next((round(g.weight, 6) for g in v.groups if ob.vertex_groups[g.group].name == "Group"), -1) for v in me.vertices],
        "EdgeVerts": [list(e.vertices) for e in me.edges],
        "EF": [round(d.value, 6) for d in me.attributes["ef"].data],
        "Seam": [e.use_seam for e in me.edges],
        "Sharp": [e.use_edge_sharp for e in me.edges],
        "FF": [round(d.value, 6) for d in me.attributes["ff"].data],
    }
    if ob.modifiers["Bevel"].harden_normals:
        golden[ob.name]["CN"] = [[[round(x, 6) for x in me.corner_normals[i].vector] for i in p.loop_indices] for p in me.polygons]
    ob.evaluated_get(dg).to_mesh_clear()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "bevel_b52.blend"), compress=True)
with gzip.open(os.path.join(OUT, "bevel_b52.json.gz"), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)

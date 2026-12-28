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

from mathutils import Matrix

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
for seg in (2, 3, 4):
    obj("CubeVertices%d" % seg, cube("CubeVertices%d" % seg), limit_method="NONE", affect="VERTICES", segments=seg)
obj("PyramidVertices4", pyramid("PyramidVertices4"), limit_method="NONE", affect="VERTICES", segments=4, profile=0.3)
# A pyramid's apex in three segments.
obj("PyramidSeg3", pyramid("PyramidSeg3"), limit_method="NONE", segments=3, width=0.15)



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



def built(name, build, move=0.0, weights=None):
    """The mesh the bmesh operations of build make, each vertex moved by up to move, its edges given random bevel weights from the lowest to the highest of weights when it is set, a third of them 0."""
    me, bm, rnd = bpy.data.meshes.new(name), bmesh.new(), random.Random(name)
    build(bm)
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    for vert in bm.verts:
        for a in range(3):
            vert.co[a] += rnd.uniform(-move, move)
    bm.to_mesh(me)
    bm.free()
    if weights:
        bw = me.attributes.new("bevel_weight_edge", "FLOAT", "EDGE")
        for d in bw.data:
            d.value = 0 if rnd.random() < 1 / 3 else rnd.uniform(*weights)
    return me


def tricube(bm):
    bmesh.ops.create_cube(bm, size=2)
    bmesh.ops.triangulate(bm, faces=bm.faces)


def turned(bm):
    tricube(bm)
    bmesh.ops.rotate(bm, verts=bm.verts, matrix=Matrix.Rotation(0.4, 3, (1, 2, 3)))


def inset(bm):
    bmesh.ops.create_cube(bm, size=2)
    bmesh.ops.inset_individual(bm, faces=bm.faces[4:], thickness=0.5, depth=-0.3)


def ico(bm):
    bmesh.ops.create_icosphere(bm, subdivisions=1, radius=1.2)


def pierced(name, inner, outer=((-1, -1), (1, -1), (1, 1), (-1, 1))):
    """A slab 0.8 m thick with a hole through the points inner, its front and back joined to the hole by n-gons between the outer corners and by edges from each to the hole's nearest point."""
    me = bpy.data.meshes.new(name)
    n, k = len(inner), len(outer)
    ring = [(x * 1.5, y * 1.5) for x, y in outer] + list(inner)
    v = [(x, y, z) for z in (-0.4, 0.4) for x, y in ring]
    m = n + k
    near = [min(range(n), key=lambda i: (inner[i][0] - x) ** 2 + (inner[i][1] - y) ** 2) for x, y in outer]
    faces = []
    for i in range(k):
        j = (i + 1) % k
        hole = [k + (near[i] + s) % n for s in range((near[j] - near[i]) % n + 1)]
        face = [i, j] + hole[::-1]
        faces += [face[::-1], [x + m for x in face], [i, j, j + m, i + m][::1]]
    faces += [[k + (i + 1) % n, k + i, k + i + m, k + (i + 1) % n + m] for i in range(n)]
    me.from_pydata(v, [], faces)
    me.update()
    return me


def layout(ob, islands):
    """Gives ob's UV map seams: each face of islands (lists of faces) laid out apart from the other lists' faces, the corners of the faces of one list agreeing at each vertex."""
    rnd = random.Random(ob.name + "UV")
    me = ob.data
    for faces in islands:
        at = {}
        for f in faces:
            for i in me.polygons[f].loop_indices:
                v = me.loops[i].vertex_index
                at.setdefault(v, (rnd.random(), rnd.random()))
                me.uv_layers["UVMap"].data[i].uv = at[v]
    return ob


# Concave edges and corners, faces that several edges that are not bevelled split, as a triangulated or modelled mesh has them, and corners of three to five edges.
for seg in (1, 2, 3):
    obj("LBevel%d" % seg, lprism("LBevel%d" % seg), limit_method="NONE", segments=seg, width=0.15)
    obj("TriCube%d" % seg, built("TriCube%d" % seg, turned), segments=seg)
    obj("Ico%d" % seg, built("Ico%d" % seg, ico, 0.1), limit_method="NONE", segments=seg, width=0.08)
for seg in (1, 4):
    obj("InsetBevel%d" % seg, built("InsetBevel%d" % seg, inset), limit_method="NONE", segments=seg, width=0.08)
for seg in (1, 2, 3):
    hole = [(0.7 * math.cos(math.pi * (2 * i + 1) / 8), 0.7 * math.sin(math.pi * (2 * i + 1) / 8)) for i in range(8)]
    obj("Drilled%d" % seg, pierced("Drilled%d" % seg, hole), segments=seg, width=0.08)
    obj("Window%d" % seg, pierced("Window%d" % seg, [(-0.6, -0.5), (0.7, -0.5), (0.7, 0.8), (-0.6, 0.8)]), segments=seg, width=0.1, limit_method="NONE" if seg % 2 else "ANGLE")
# Edges of different widths, which slide the points between them along the edges they share and change the widths along each other's chains.
for seg in (1, 2, 3):
    obj("CubeUneven%d" % seg, built("CubeUneven%d" % seg, lambda bm: bmesh.ops.create_cube(bm, size=2), 0.1, (0.4, 1)), limit_method="WEIGHT", segments=seg)
obj("IcoUneven", built("IcoUneven", ico, 0.1, (0.4, 1)), limit_method="WEIGHT", width=0.08)
# The end of one bevelled edge at vertices of two, four and five edges.
for seg in (1, 2, 3):
    me = built("GridEnd%d" % seg, lambda bm: (bmesh.ops.create_cube(bm, size=2), bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=2, use_grid_fill=True)), 0.05)
    weigh(me, [me.edges[5].vertices])
    obj("GridEnd%d" % seg, me, limit_method="WEIGHT", segments=seg, width=0.1)
    me = built("IcoEnd%d" % seg, ico)
    obj("IcoEnd%d" % seg, weigh(me, [me.edges[7].vertices]), limit_method="WEIGHT", segments=seg, width=0.15)
    me = built("HalfEdge%d" % seg, lambda bm: (bmesh.ops.create_cube(bm, size=2), bmesh.ops.subdivide_edges(bm, edges=bm.edges[:1], cuts=1)))
    new = [e for e in me.edges if 8 in e.vertices]
    obj("HalfEdge%d" % seg, weigh(me, [new[0].vertices]), limit_method="WEIGHT", segments=seg)
# An open grid, whose bevels run out at its border.
for seg in (1, 2):
    obj("OpenGrid%d" % seg, built("OpenGrid%d" % seg, lambda bm: bmesh.ops.create_grid(bm, x_segments=3, y_segments=3, size=1.5), 0, (1, 1)), limit_method="WEIGHT", segments=seg, width=0.1)
# UV seams: a cube unfolded into one island, a cube of six islands and an icosphere in two halves.
for seg in (1, 2, 3):
    ob = obj("CubeUnfolded%d" % seg, cube("CubeUnfolded%d" % seg), limit_method="NONE", segments=seg)
    side = {0: (0, 1), 1: (1, 1), 2: (2, 1), 3: (3, 1), 4: (1, 0), 5: (1, 2)}
    for p in ob.data.polygons:
        for k, i in enumerate(p.loop_indices):
            x, y = side[p.index]
            ob.data.uv_layers["UVMap"].data[i].uv = ((x + (k in (1, 2))) / 4, (y + (k in (2, 3))) / 3)
    layout(obj("CubeIslands%d" % seg, cube("CubeIslands%d" % seg), limit_method="NONE", segments=seg), [[f] for f in range(6)])
    if seg == 3:
        continue
    layout(obj("IcoSeams%d" % seg, built("IcoSeams%d" % seg, ico, 0.1), limit_method="NONE", segments=seg, width=0.08), [range(0, 9), range(9, 20)])
# Clamp Overlap on triangles and on the L, whose narrowest place is not along a bevelled edge's own length, and Harden Normals and the marks across the new corners.
obj("TriCubeClamped", built("TriCubeClamped", tricube, 0.2), limit_method="NONE", segments=2, width=3)
obj("LClamped", lprism("LClamped"), limit_method="NONE", width=3)
for seg in (1, 3):
    obj("LHarden%d" % seg, lprism("LHarden%d" % seg), limit_method="NONE", segments=seg, width=0.15, harden_normals=True)
obj("TriCubeMarks1", built("TriCubeMarks1", tricube), segments=1, mark_seam=True, mark_sharp=True)


def shuffled(name, build, density, move):
    """A mesh built gives, its vertices, edges and faces renumbered at random and its faces started at any corner, since much of what Blender picks follows its numbering, with bevel weights on the share density of its edges."""
    rnd = random.Random(name + "Shuffled")
    old = built(name + "Old", build, move)
    place = list(range(len(old.vertices)))
    rnd.shuffle(place)
    verts = [None] * len(place)
    for v in old.vertices:
        verts[place[v.index]] = tuple(v.co)
    faces = []
    for p in old.polygons:
        f = [place[v] for v in p.vertices]
        k = rnd.randrange(len(f))
        faces.append(f[k:] + f[:k])
    edges = [tuple(place[v] for v in e.vertices) for e in old.edges]
    rnd.shuffle(faces)
    rnd.shuffle(edges)
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, edges, faces)
    me.update()
    bw = me.attributes.new("bevel_weight_edge", "FLOAT", "EDGE")
    for d in bw.data:
        d.value = rnd.random() < density
    return me


def lshape(bm):
    bm.from_mesh(lprism("LShape"))


def opened(bm):
    bmesh.ops.create_cube(bm, size=2)
    bmesh.ops.triangulate(bm, faces=bm.faces)
    bmesh.ops.delete(bm, geom=bm.faces[:][3:4], context="FACES_ONLY")


for seg, name, build, density, move in (
    (1, "ShuffledIco", ico, 0.6, 0.1),
    (3, "ShuffledIco", ico, 1, 0.1),
    (1, "ShuffledTri", tricube, 0.5, 0.15),
    (2, "ShuffledTri", tricube, 1, 0.15),
    (1, "ShuffledL", lshape, 0.8, 0.05),
    (2, "ShuffledL", lshape, 0.6, 0),
    (3, "ShuffledInset", inset, 0.5, 0.05),
    (1, "ShuffledOpen", opened, 0.45, 0.1),
    (2, "ShuffledOpen", opened, 0.3, 0.1),
):
    obj("%s%d" % (name, seg), shuffled("%s%d" % (name, seg), build, density, move), limit_method="WEIGHT", segments=seg, width=0.05, use_clamp_overlap=False)
# A profile that curves inwards and a custom one, whose bevels end further out on the edges between the faces beside them.
obj("ShuffledConcave3", shuffled("ShuffledConcave3", ico, 0.3, 0.1), limit_method="WEIGHT", segments=3, width=0.05, profile=0.15, use_clamp_overlap=False)
custom(obj("ShuffledCustom1", shuffled("ShuffledCustom1", ico, 0.5, 0.1), limit_method="WEIGHT", width=0.05, use_clamp_overlap=False), [(0.8, 0.8)], ["AUTO"] * 3)
# Without Loop Slide, faces folded along several edges between two bevelled ones are reported.
obj("TriCubeNoSlide", built("TriCubeNoSlide", tricube, 0.1, (0.4, 1)), unsupported=True, limit_method="WEIGHT", loop_slide=False)
# Meshes of a random set of 896 that were bevelled into the wrong place with no report: their vertices, faces and bevelled edges, a third number being an edge's weight.
for name, seg, width, clamp, verts, faces, edges in (
    ("CornerFlat", 4, 0.05, False,
     [(-1.471, -1.113, 1.007), (-1.651, 1.057, -1.3), (-1.283, 0.866, 1.085), (1.661, -1.319, 1.356), (-1.56, -1.45, -1.635), (-0.952, 1.471, 1.288), (1.291, 1.608, 1.589), (1.481, 1.34, -1.467), (-1.261, 1.726, -0.968), (-1.683, -1.707, 1.615), (1.318, -1.123, 1.276), (1.544, -1.354, -1.356), (1.737, -1.006, -1.104), (0.881, 1.336, -0.984), (-1.706, -1.168, -1.304), (0.915, 1.502, 0.914), (-1.485, 1.6, -1.705), (1.46, 1.294, -1.01), (-1.438, 1.35, 1.611), (1.321, 1.134, 1.016)],
     [(16, 1, 2, 18), (19, 6, 3, 10), (3, 9, 4, 11), (5, 15, 13, 8), (19, 17, 7, 6), (10, 3, 11, 12), (16, 8, 13, 7), (0, 14, 4, 9), (16, 18, 5, 8), (14, 1, 16, 4), (19, 10, 12, 17), (14, 0, 2, 1), (2, 0, 9, 18), (18, 6, 15, 5), (6, 18, 9, 3), (11, 4, 16, 7), (7, 13, 15, 6), (12, 11, 7, 17)],
     [(16, 18), (1, 16), (1, 2), (2, 18), (10, 19), (6, 19), (3, 6), (3, 10), (3, 11), (3, 9), (4, 9), (4, 11), (5, 8), (5, 15), (13, 15), (8, 13), (17, 19), (7, 17), (6, 7), (10, 12), (11, 12), (7, 16), (8, 16), (7, 13), (0, 9), (0, 14), (4, 14), (5, 18), (1, 14), (4, 16), (12, 17), (0, 2), (9, 18), (6, 18), (6, 15), (7, 11)]),
    ("CornerOpen", 2, 0.05, False,
     [(1.138, 2.149, -0.069), (0.165, 0.151, 1.586), (1.137, 1.044, -0.111), (0.031, 2.177, 1.545), (1.881, 0.83, 0.051), (-0.09, 2.07, 0.189), (2.055, 0.995, 1.382), (1.891, 0.045, 1.471), (0.932, 2.187, 1.347), (-0.082, 0.164, -0.006), (1.835, 0.1, -0.17), (1.159, 0.814, 1.437)],
     [(6, 7, 10, 4), (2, 0, 8, 11), (7, 1, 9, 10), (4, 10, 9, 5, 0, 2), (0, 5, 3, 8), (11, 6, 4, 2), (5, 9, 1, 3)],
     [(4, 6), (7, 10), (4, 10), (2, 11), (0, 2), (0, 8), (1, 9), (9, 10), (2, 4), (5, 9), (0, 5), (3, 5)]),
    ("CornerRunOn", 2, 0.05, False,
     [(0.932, 2.187, 1.347), (1.137, 1.044, -0.111), (1.171, 1.458, 1.475), (2.055, 0.995, 1.382), (1.138, 2.149, -0.069), (1.159, 0.814, 1.437), (1.891, 0.045, 1.471), (0.165, 0.151, 1.586), (1.881, 0.83, 0.051), (1.835, 0.1, -0.17), (-0.082, 0.164, -0.006), (0.031, 2.177, 1.545), (-0.09, 2.07, 0.189)],
     [(5, 3, 8, 1), (5, 1, 4, 0, 2), (10, 9, 6, 7), (6, 3, 5, 2, 0, 11, 7), (10, 7, 11, 12), (6, 9, 8, 3), (10, 12, 4, 1, 8, 9), (0, 4, 12, 11)],
     [(1, 5), (3, 5), (3, 8), (1, 8), (2, 5), (1, 4), (0, 4), (0, 2), (7, 10), (9, 10), (6, 9), (6, 7), (3, 6), (0, 11), (7, 11), (10, 12), (11, 12), (8, 9), (4, 12)]),
    ("CornerSlide", 3, 0.05, False,
     [(-1.313, -1.429, -1.539), (1.478, 1.262, 1.056), (-1.432, 1.171, 1.101), (0.989, 1.629, -1.135), (1.361, 1.224, -0.933), (1.526, -0.877, 0.957), (-1.374, 1.239, -0.963), (-1.309, -1.015, -0.969), (1.438, -0.96, -1.252), (1.092, 1.466, 1.165), (1.579, 1.557, -1.546), (1.614, 1.63, 1.45), (-1.516, -1.387, 1.476), (-1.067, 1.656, -0.916), (-1.105, 1.515, 0.904), (1.632, -1.38, 1.573), (-1.517, 1.402, -1.625), (-1.481, -1.206, 0.947), (-1.364, 1.62, 1.387), (1.617, -1.545, -1.664)],
     [(16, 6, 2, 18), (13, 14, 9, 3), (17, 12, 18, 2), (15, 19, 8, 5), (9, 14, 18, 11), (17, 2, 6, 7), (14, 13, 16, 18), (12, 0, 19, 15), (16, 10, 19, 0), (15, 11, 18, 12), (0, 7, 6, 16), (16, 13, 3, 10), (8, 19, 10, 4), (15, 5, 1, 11), (9, 11, 10, 3), (17, 7, 0, 12), (1, 4, 10, 11)],
     [(2, 6), (9, 14), (3, 9), (12, 17), (15, 19), (8, 19), (0, 12), (0, 16), (10, 16), (0, 7), (3, 10)]),
    ("CornerFour", 4, 0.05, False,
     [(0.589, 1.984, -0.046), (2.001, 1.971, 0.036), (-0.718, 2.015, 0.039), (0.674, -2, 0.039), (1.985, -0.657, 0.06), (1.939, -1.998, -0.067), (0.633, -0.689, -0.063), (-2.009, -0.745, 0.063), (-2.036, 0.731, 0.029), (-1.953, -1.984, -0.014), (-0.633, -1.978, 0.03), (0.615, 0.623, -0.067), (-2.048, 2.046, -0.036), (1.973, 0.627, -0.031), (-0.595, -0.62, -0.043), (-0.726, 0.628, -0.004)],
     [(6, 14, 10, 3), (12, 8, 15, 2), (15, 11, 0, 2), (14, 6, 11, 15), (7, 14, 15, 8), (6, 3, 5, 4), (10, 14, 7, 9), (4, 13, 11, 6), (11, 13, 1, 0)],
     [(3, 6, 0.73), (6, 14, 0.89), (10, 14, 0.67), (8, 15, 0.92), (2, 15, 0.8), (11, 15, 0.54), (0, 11, 0.84), (14, 15, 0.77), (6, 11, 0.46), (7, 14), (4, 6, 0.98), (11, 13, 0.89)]),
    ("CornerFoldEdge", 4, 0.05, False,
     [(-1.5, -1.5, 1.5), (1.5, 1.5, 1.5), (-1.5, 1.5, -1.5), (-1.5, -1.5, -1.5), (1.5, -1.5, -1.5), (1.5, 1.5, -1.5), (1.5, -1.5, 1.5), (-1.5, 0, -1.5), (-1.5, 1.5, 1.5)],
     [(4, 1, 6), (5, 8, 1), (1, 8, 6), (6, 3, 4), (0, 8, 2), (4, 3, 5), (2, 8, 5), (6, 8, 0), (7, 2, 5, 3), (6, 0, 3), (0, 2, 7, 3), (5, 1, 4)],
     [(4, 6), (1, 4), (1, 6), (1, 5), (5, 8), (1, 8), (6, 8), (3, 6), (3, 4), (0, 2), (2, 8), (4, 5), (3, 5), (2, 5), (3, 7), (2, 7), (0, 3)]),
    ("CornerCoplanar", 4, 0.05, False,
     [(1.5, 1.5, 1.5), (1.5, 1.076, -1.076), (-1.5, 1.5, -1.5), (-1.5, -1.076, 1.076), (1.076, 1.5, -1.076), (-1.5, 1.5, 1.5), (-1.5, 1.076, -1.076), (1.5, -1.076, 1.076), (1.5, 1.5, -1.5), (-1.076, 1.5, 1.076), (1.5, -1.5, 1.5), (1.5, -1.5, -1.5), (-1.076, 1.5, -1.076), (-1.5, -1.076, -1.076), (-1.5, -1.5, -1.5), (1.5, 1.076, 1.076), (1.5, -1.076, -1.076), (-1.5, -1.5, 1.5), (-1.5, 1.076, 1.076), (1.076, 1.5, 1.076)],
     [(19, 9, 5, 0), (1, 15, 7, 16), (15, 1, 8, 0), (18, 3, 17, 5), (10, 7, 15, 0), (1, 16, 11, 8), (14, 11, 10, 17), (10, 0, 5, 17), (5, 9, 12, 2), (12, 4, 8, 2), (4, 19, 0, 8), (13, 14, 17, 3), (10, 11, 16, 7), (2, 6, 18, 5), (13, 3, 18, 6), (8, 11, 14, 2), (12, 9, 19, 4)],
     [(9, 19), (0, 5), (1, 15), (7, 15), (7, 16), (3, 17), (5, 17), (2, 5), (4, 12), (3, 13)]),
    ("CornerAcrossGap", 3, 0.05, False,
     [(-0.667, 2, -0.8), (0.667, -0.667, -0.8), (2, -0.667, -0.8), (-2, 0.667, 0), (-0.667, 2, 0), (-2, -2, -0.8), (0.667, 2, 0), (0.667, -0.667, 0), (0.667, 0.667, -0.8), (0.667, -2, 0), (2, -2, -0.8), (2, 0.667, 0), (2, -0.667, 0), (-2, -0.667, 0), (2, -2, 0), (-0.667, 0.667, -0.8), (0.667, 0.667, 0), (-2, -2, 0), (-2, -0.667, -0.8), (-0.667, -2, 0), (-2, 2, 0), (2, 2, 0), (2, 2, -0.8), (-0.667, -0.667, -0.8), (-0.667, 0.667, 0), (0.667, 2, -0.8), (-2, 2, -0.8), (-2, 0.667, -0.8), (0.667, -2, -0.8), (2, 0.667, -0.8), (-0.667, -0.667, 0), (-0.667, -2, -0.8)],
     [(29, 11, 12, 2), (15, 23, 27), (18, 31, 5), (25, 29, 8), (12, 16, 7), (23, 1, 28), (0, 25, 8), (1, 23, 15), (27, 23, 18), (10, 28, 1), (14, 9, 28, 10), (22, 21, 11, 29), (8, 29, 2), (14, 7, 9), (16, 6, 4), (19, 31, 28, 9), (24, 20, 3), (25, 22, 29), (17, 19, 13), (2, 12, 14, 10), (15, 27, 26), (4, 6, 25, 0), (31, 18, 23), (7, 16, 24), (0, 26, 20, 4), (25, 6, 21, 22), (3, 20, 26, 27), (6, 16, 11), (13, 3, 27, 18), (14, 12, 7), (19, 9, 30), (31, 19, 17, 5), (7, 30, 9), (24, 3, 30), (13, 30, 3), (0, 15, 26), (8, 2, 1), (11, 21, 6), (12, 11, 16), (7, 24, 30), (4, 24, 16), (24, 4, 20), (31, 23, 28), (8, 1, 15), (13, 18, 5, 17), (15, 0, 8), (2, 10, 1)],
     [(2, 29), (11, 29), (11, 12), (2, 12), (15, 27), (15, 23), (23, 27), (5, 18), (18, 31), (5, 31), (8, 25), (25, 29), (8, 29), (7, 12), (12, 16), (7, 16), (23, 28), (1, 23), (1, 28), (0, 8), (0, 25), (1, 15), (18, 27), (18, 23), (1, 10), (10, 28), (10, 14), (9, 14), (9, 28), (22, 29), (21, 22), (11, 21), (2, 8), (7, 14), (7, 9), (4, 16), (6, 16), (4, 6), (9, 19), (19, 31), (28, 31), (3, 24), (20, 24), (3, 20), (22, 25), (13, 17), (17, 19), (2, 10), (12, 14), (15, 26), (26, 27), (0, 4), (6, 25), (23, 31), (7, 24), (16, 24), (0, 26), (20, 26), (4, 20), (6, 21), (3, 27), (6, 11), (11, 16), (13, 18), (3, 13), (9, 30), (5, 17), (7, 30), (24, 30), (3, 30), (0, 15), (1, 8), (1, 2), (4, 24), (8, 15)]),
    ("CornerBlunt", 3, 0.05, False,
     [(0.164, -0.001, -0.09), (0.804, 1.889, 0.245), (2.228, 0.968, 1.436), (0.217, 2.012, -0.246), (1.839, 1.183, 0.027), (0.927, 2.059, 1.497), (-0.02, -0.108, 1.736), (2.02, 0.206, 1.33), (1.018, 1.034, 1.502), (0.767, 0.943, -0.065), (2.053, 0.063, -0.087), (0.127, 2.2, 1.714)],
     [(5, 11, 6, 7, 2, 8), (7, 10, 4, 2), (9, 1, 5, 8), (4, 10, 0, 3, 1, 9), (9, 8, 2, 4), (6, 11, 3, 0), (5, 1, 3, 11), (6, 0, 10, 7)],
     [(5, 8), (5, 11), (6, 11), (6, 7), (2, 7), (2, 8), (7, 10), (4, 10), (2, 4), (8, 9), (1, 9), (1, 5), (4, 9), (0, 10), (0, 3), (1, 3), (0, 6), (3, 11)]),
    ("CornerReflexSlide", 1, 0.05, False,
     [(0.239, -0.098, 1.624), (0.757, 1.161, -0.085), (1.851, 0.124, 1.605), (0.002, -0.05, 0.21), (1.203, 0.845, 1.327), (2.204, 0.856, -0.035), (-0.065, 1.895, -0.109), (1.926, 0.195, -0.004), (0.979, 2.104, 1.725), (1.892, 0.978, 1.617), (0.864, 1.966, 0.214), (-0.053, 1.893, 1.261)],
     [(9, 5, 1, 4), (6, 11, 8, 10), (9, 2, 7, 5), (8, 11, 0, 2, 9, 4), (3, 7, 2, 0), (1, 10, 8, 4), (11, 6, 3, 0), (6, 10, 1, 5, 7, 3)],
     [(1, 4), (4, 8)]),
    ("ClampFlat", 1, 1.971, True,
     [(1.093, 2.01, -0.118), (0.155, -0.063, 1.382), (0.813, 0.824, -0.108), (-0.012, 0.106, -0.144), (2.085, 0.856, 0.193), (-0.049, 1.834, 1.512), (0.824, 0.821, 1.372), (2.09, 0.967, 1.565), (0.037, 1.847, 0.108), (0.854, 1.859, 1.618), (1.817, 0.18, 0.014), (1.957, 0.039, 1.399)],
     [(0, 2, 4, 10, 3, 8), (9, 6, 2, 0), (4, 7, 11, 10), (7, 4, 2, 6), (8, 3, 1, 5), (11, 1, 3, 10), (5, 9, 0, 8), (7, 6, 9, 5, 1, 11)],
     [(0, 2), (10, 11), (1, 11)]),
    ("ClampFlat", 3, 1.492, True,
     [(0.638, -1.866, 0.184), (-0.86, -2.001, 0.181), (-0.552, 0.606, 0.018), (1.808, -2.195, -0.026), (0.724, -0.803, -0.147), (-0.555, 1.988, 0.178), (2.024, 2.091, -0.158), (-1.816, -0.685, 0.119), (-2.089, 0.497, -0.05), (2.067, -0.747, 0.076), (1.816, 0.647, -0.103), (-2.15, -2.088, -0.028), (-0.598, -0.849, -0.014), (-2.132, 2.16, -0.134), (0.821, 1.807, 0.181), (0.776, 0.577, 0.147)],
     [(7, 12, 2, 8), (4, 0, 3, 9), (15, 14, 5, 2), (2, 5, 13, 8), (10, 6, 14, 15), (9, 10, 15, 4), (12, 1, 0, 4), (1, 12, 7, 11), (2, 12, 4, 15)],
     [(7, 12), (10, 15), (4, 15)]),
):
    me = bpy.data.meshes.new(name + str(seg))
    me.from_pydata(verts, [], faces)
    me.update()
    weigh(me, [])
    for a, b, *w in edges:
        me.attributes["bevel_weight_edge"].data[me.edges[me.edge_keys.index((min(a, b), max(a, b)))].index].value = w[0] if w else 1
    obj(name + str(seg), me, limit_method="WEIGHT", segments=seg, width=width, use_clamp_overlap=clamp)


def spun(turn, length=1.0, mirror=1):
    """A corner of three edges, one along x, one of a length turned from it by an angle in degrees in the top face, and one below."""
    a = math.radians(turn)
    far = 1.02 if turn < 5 else 1.6
    v = [(0, 0, 0), (1, 0, 0), (length * math.cos(a), length * math.sin(a), 0), (far * math.cos(a / 2), far * math.sin(a / 2), 0), (0.5, -0.2, -0.9)]
    f = [(1, 3, 2, 0), (0, 4, 1), (1, 4, 3), (2, 4, 0), (3, 4, 2)]
    return [(x, y * mirror, z) for x, y, z in v], [q[::mirror] for q in f]


def cross(turn, drop=0.0):
    """A square cut in four by two lines that cross at vertex 0, the end of one arm turned by an angle in degrees, over a point; drop lowers the far side of the other line."""
    a = math.radians(turn)
    v = [(0, 0, 0), (1, 0, 0), (1, 1, -drop), (0, 1, -drop), (-1, 1, -drop), (-math.cos(a), math.sin(a), 0), (-1, -1, 0), (0, -1, 0), (1, -1, 0), (0, 0, -1.5)]
    return v, [(0, 1, 2, 3), (0, 3, 4, 5), (0, 5, 6, 7), (0, 7, 8, 1)] + [(9, i % 8 + 1, i) for i in range(1, 9)]


# The ends of bevels beside an edge that runs on nearly in line, runs along the bevelled one or is shorter than the bevel is wide, two bevelled edges in line that Blender takes for one through a corner patch, folded or in one plane, and four in one plane of which two are not quite in line, where its rounding places the points of many such corners.
for name, seg, width, (verts, faces), edges, unsupported in (
    ("EndStraight", 3, 0.03, spun(179, 1.7), [(0, 1)], False),
    ("EndInLine", 1, 0.03, spun(180, 1.7), [(0, 1)], False),
    ("EndAlong", 1, 0.03, spun(1), [(0, 1)], False),
    ("EndAlongLast", 1, 0.03, spun(1, mirror=-1), [(0, 1)], False),
    ("EndShort", 2, 0.12, spun(80, 0.1), [(0, 1)], False),
    ("CornerInLine", 3, 0.05, cross(0, 0.5), [(0, 1), (0, 3), (0, 5)], False),
    ("CornerNearLine", 4, 0.05, cross(1.2), [(0, 1), (0, 3), (0, 5), (0, 7)], True),
    ("CornerFlatTee", 3, 0.05, cross(0), [(0, 1), (0, 3), (0, 5)], False),
):
    me = bpy.data.meshes.new(name + str(seg))
    me.from_pydata(verts, [], faces)
    me.update()
    obj(name + str(seg), weigh(me, edges), unsupported=unsupported, limit_method="WEIGHT", segments=seg, width=width, use_clamp_overlap=False)
def torn(ob, whole):
    """Gives ob's UV map seams at random: the corners of two faces agree across the share whole of the edges."""
    rnd, me = random.Random(ob.name + "UV"), ob.data
    piece = {(v, p.index): {(v, p.index)} for p in me.polygons for v in p.vertices}
    for e in me.edge_keys:
        faces = [p.index for p in me.polygons if e in p.edge_keys]
        if len(faces) == 2 and rnd.random() < whole:
            for v in e:
                a, b = piece[(v, faces[0])], piece[(v, faces[1])]
                if a is not b:
                    a |= b
                    piece.update({c: a for c in b})
    at = {}
    for p in me.polygons:
        for i in p.loop_indices:
            key = id(piece[(me.loops[i].vertex_index, p.index)])
            at.setdefault(key, (rnd.random(), rnd.random()))
            me.uv_layers["UVMap"].data[i].uv = at[key]
    return ob


# A bevelled edge that meets another in the middle of a straight edge of a box, the rest of which is not bevelled and folds the faces between the two, on either side; in more than one segment kiln reports it.
for seg in (1, 3):
    for name, side in (("RunOn", -1), ("RunOnLast", 1)):
        me = built("%s%d" % (name, seg), lambda bm: (bmesh.ops.create_cube(bm, size=2), bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=1, use_grid_fill=True)))
        at = {tuple(round(x) for x in v.co): v.index for v in me.vertices}
        obj("%s%d" % (name, seg), weigh(me, [(at[(1, 0, 1)], at[(1, side, 1)]), (at[(1, 0, 1)], at[(0, 0, 1)])]), unsupported=seg > 1, limit_method="WEIGHT", segments=seg, width=0.1)
# Values where faces have an equal claim to them: the points of patches, which follow the last face made, bevels that end at an open border or where a UV seam does, and vertices of two faces, whose UVs only one segment averages.
for seg, name, build, density in ((4, "ValuesTri", tricube, 0.6), (4, "ValuesOpen", opened, 0.5), (5, "ValuesOpen", opened, 0.5), (1, "ValuesL", lshape, 0.5)):
    obj("%s%d" % (name, seg), shuffled("%s%d" % (name, seg), build, density, 0.1), limit_method="WEIGHT", segments=seg, width=0.05, use_clamp_overlap=False)
for name, seg in (("ValuesSeamsC3", 3), ("ValuesSeamsE3", 3), ("ValuesSeamsF4", 4)):
    torn(obj(name, shuffled(name, tricube, 0.4, 0.1), limit_method="WEIGHT", segments=seg, width=0.05, use_clamp_overlap=False), 0.7)


def fan(turn, lift):
    """A corner of three edges, two in the top face at an angle in degrees, whose far vertex is lifted by lift."""
    a = math.radians(turn)
    v = [(0, 0, 0), (1.5, 0, 0), (1.5 * math.cos(a), 1.5 * math.sin(a), 0), (2 * math.cos(a / 2), 2 * math.sin(a / 2), lift), (0.6 * math.cos(a / 2), 0.6 * math.sin(a / 2), -1.5)]
    return v, [(0, 1, 3, 2), (1, 0, 4), (0, 2, 4), (3, 1, 4), (2, 3, 4)]


# Miters at corners that are not square, on faces that are not flat, and at angles that count as a straight line or nearly do.
for outer, inner in (("ARC", "SHARP"), ("PATCH", "SHARP"), ("SHARP", "ARC")):
    name = "MiterSkew%s%s1" % (outer.title(), inner.title())
    obj(name, shuffled(name, lshape, 1, 0.12), limit_method="WEIGHT", width=0.05, miter_outer="MITER_" + outer, miter_inner="MITER_" + inner, spread=0.05, use_clamp_overlap=False)
for turn in (179, 181, 186, 200):
    name = "MiterTurn%d" % turn
    me = bpy.data.meshes.new(name)
    verts, faces = fan(turn, 0.4)
    me.from_pydata(verts, [], faces)
    me.update()
    obj(name, weigh(me, [(0, 1), (0, 2), (0, 4)]), limit_method="WEIGHT", width=0.05, miter_outer="MITER_ARC", miter_inner="MITER_ARC", spread=0.05, use_clamp_overlap=False)
# Marks across corners where some of the marked edges are not bevelled.
for seg in (1, 2, 3):
    if seg > 1:
        obj("TriCubeMarks%d" % seg, built("TriCubeMarks%d" % seg, tricube), segments=seg, mark_seam=True, mark_sharp=True)
    obj("TurnedMarks%d" % seg, built("TurnedMarks%d" % seg, turned), segments=seg, mark_seam=True, mark_sharp=True)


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

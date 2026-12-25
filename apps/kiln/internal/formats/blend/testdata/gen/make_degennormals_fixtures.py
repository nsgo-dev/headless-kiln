# Builds testdata/attrs/degennormals_<suffix>.blend, a smooth mesh with custom normals whose fans hold zero-area faces: Degen, a fan of triangles about a raised centre with a zero-area triangle inside it, between a ring vertex and a copy of it in the same place; a zero-area triangle on the open boundary of the band around it, between an outer vertex and a copy of it; and, on an island beside them, a zero-area triangle of three distinct points in a line. Every corner's custom normal leans away from a point below the mesh. degennormals_<suffix>.json holds Blender's corner_normals of it, which kiln's are compared with.
#
# It also builds testdata/attrs/fannormals_<suffix>.blend, one mesh object for each way a fan of corners can keep its custom normal: Once, three triangles about a vertex where a single sharp edge ends; Mixed, a closed fan whose corners store different pairs, left by clearing the sharp edges that split it; Sliver, a triangle whose edges are less than a degree apart; Gap, a fan that turns all but half a degree about its vertex; Uniform and Random, grids cut by random sharp edges and flat faces, with one random pair to a fan and one to a corner; Pole, a fan whose first edge lies along its normal, and Cancel, a face and its reverse, which Blender shades with zero or short normals. fannormals_<suffix>.json holds each object's stored pairs and corner_normals.
#
#   timeout 120 Blender -b --factory-startup --python make_degennormals_fixtures.py -- <testdata dir>/attrs <suffix>
import bmesh
import bpy
import json
import math
import os
import random
import sys

from mathutils import Vector

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import blendscrub  # noqa: E402

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene

me = bpy.data.meshes.new("Degen")
bm = bmesh.new()
centre = bm.verts.new((0, 0, 0.4))
ring, outer = [], []
for i in range(8):
    a = 2 * math.pi * i / 8
    ring.append(bm.verts.new((math.cos(a), math.sin(a), 0.1 * math.cos(2 * a))))
for i in range(8):
    a = 2 * math.pi * (i + 0.5) / 8
    outer.append(bm.verts.new((1.8 * math.cos(a), 1.8 * math.sin(a), -0.2)))
# twin sits where ring vertex 2 does, so the triangle centre, ring 2, twin has no area.
twin = bm.verts.new(ring[2].co)
for i in range(8):
    j = (i + 1) % 8
    if i == 2:
        bm.faces.new((centre, ring[2], twin))
        bm.faces.new((centre, twin, ring[3]))
    else:
        bm.faces.new((centre, ring[i], ring[j]))
for i in range(8):
    j = (i + 1) % 8
    bm.faces.new((twin if i == 2 else ring[i], outer[i], ring[j]))
    if i < 7:
        bm.faces.new((outer[i], outer[i + 1], ring[j]))
# On the open boundary, a copy of outer vertex 7 makes a zero-area triangle with it and ring 0.
edge_twin = bm.verts.new(outer[7].co)
bm.faces.new((outer[7], edge_twin, ring[0]))
# Beside the band, an island of two triangles with a point M halfway between A and B, all on the X axis so that the triangle A, B, M has exactly no area and its edges point exactly along the axis.
a, b, m, c = (bm.verts.new(p) for p in ((2.5, 0, 0), (3.5, 0, 0), (3, 0, 0), (3, 1, 0.5)))
bm.faces.new((a, m, c))
bm.faces.new((m, b, c))
bm.faces.new((a, b, m))
bm.to_mesh(me)
bm.free()
obj = bpy.data.objects.new("Degen", me)
scene.collection.objects.link(obj)
for p in me.polygons:
    p.use_smooth = True
below = Vector((0, 0, -1.5))
me.normals_split_custom_set([tuple((Vector(me.vertices[l.vertex_index].co) - below).normalized()) for l in me.loops])

os.makedirs(OUT, exist_ok=True)
golden = {"zeroAreaFaces": [p.index for p in me.polygons if p.area < 1e-9], "cornerNormals": [[round(x, 6) for x in n.vector] for n in me.corner_normals]}
with open(os.path.join(OUT, "degennormals_%s.json" % SUFFIX), "w") as f:
    json.dump(golden, f, indent=1)
bpy.data.libraries.write(os.path.join(OUT, "degennormals_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)

bpy.ops.wm.read_factory_settings(use_empty=True)
scene = bpy.context.scene
rng = random.Random(3293)
fans = {}


def edge(a, b):
    return min(a, b), max(a, b)


def build(name, verts, faces, sharp=(), flat=()):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    for p in me.polygons:
        p.use_smooth = p.index not in flat
    sharp = {edge(*e) for e in sharp}
    for e in me.edges:
        e.use_edge_sharp = edge(*e.vertices) in sharp
    scene.collection.objects.link(bpy.data.objects.new(name, me))
    return me


def ask(me, normal):
    """Has Blender store the normals normal(loop) returns, marking sharp edges between corners of a fan asked for different ones."""
    me.normals_split_custom_set([tuple(Vector(normal(l)).normalized()) for l in me.loops])


def store(me, pair):
    """Stores the pairs pair(loop) returns as they are."""
    a = me.attributes.new("custom_normal", "INT16_2D", "CORNER")
    for l in me.loops:
        a.data[l.index].value = pair(l)


def record(me):
    me.update()
    fans[me.name] = {
        "pairs": [list(d.value) for d in me.attributes["custom_normal"].data],
        "cornerNormals": [[round(x, 7) for x in n.vector] for n in me.corner_normals],
    }


me = build("Once", [(0, 0, 0), (1, 0, 2), (0, 1, 0), (-1, -1, 0)], [(0, 1, 2), (0, 2, 3), (0, 3, 1)], sharp=[(0, 1)])
base = [n.vector.copy() for n in me.corner_normals]
ask(me, lambda l: base[0] + Vector((0, 0.9, 0.2)) if l.vertex_index == 0 else base[l.index])
record(me)

ring = [(math.cos(2 * math.pi * i / 3), math.sin(2 * math.pi * i / 3), -0.5) for i in range(3)]
me = build("Mixed", [(0, 0, 0)] + ring, [(0, 1, 2), (0, 2, 3), (0, 3, 1)], sharp=[(0, 1), (0, 2), (0, 3)])
ask(me, lambda l: ((0.6, 0.2, 1), (-0.5, 0.3, 1), (0, -0.6, 1))[l.index // 3])
for e in me.edges:
    e.use_edge_sharp = False
record(me)

me = build("Sliver", [(0, 0, 0), (1, 0, -0.5), (math.cos(0.012), math.sin(0.012), -0.5)], [(0, 1, 2)])
ask(me, lambda l: (0.3, 0.8, 1) if l.vertex_index == 0 else (0, 0, 1))
record(me)

turn = 2 * math.pi - 0.009
rim = [(math.cos(turn * i / 5), math.sin(turn * i / 5), 0.3 * (i % 2) - 0.4) for i in range(6)]
rim[5] = (rim[5][0], rim[5][1], rim[0][2])
me = build("Gap", [(0, 0, 0)] + rim, [(0, i, i + 1) for i in range(1, 6)])
store(me, lambda l: (15000, -21000) if l.vertex_index == 0 else (9000, 12000))
record(me)

N = 9


def grid(name, uniform):
    verts = [(x + rng.gauss(0, 0.25), y + rng.gauss(0, 0.25), rng.gauss(0, 0.5)) for y in range(N) for x in range(N)]
    faces = [(y * N + x, y * N + x + 1, y * N + x + N + 1, y * N + x + N) for y in range(N - 1) for x in range(N - 1)]
    sides = sorted({edge(a, b) for f in faces for a, b in zip(f, f[1:] + f[:1])})
    sharp = {e for e in sides if rng.random() < 0.2}
    flat = {i for i in range(len(faces)) if rng.random() < 0.1}
    me = build(name, verts, faces, sharp, flat)
    # Corners of a vertex share a fan when their faces meet at an edge of it that does not split shading.
    root = list(range(len(me.loops)))

    def find(c):
        while root[c] != c:
            c = root[c]
        return c

    at = {}
    for p in me.polygons:
        ls = list(p.loop_indices)
        for i, l in enumerate(ls):
            v = me.loops[l].vertex_index
            for o in (ls[i - 1], ls[(i + 1) % len(ls)]):
                e = edge(v, me.loops[o].vertex_index)
                if e not in sharp and p.index not in flat:
                    at.setdefault((v, e), []).append(l)
    for ls in at.values():
        for l in ls[1:]:
            root[max(find(ls[0]), find(l))] = min(find(ls[0]), find(l))
    pairs = [(rng.randint(-32767, 32767), rng.randint(-32767, 32767)) for _ in me.loops]
    store(me, lambda l: pairs[find(l.index)] if uniform else pairs[l.index])
    record(me)


grid("Uniform", True)
grid("Random", False)

# The first edge of the fan about vertex 0 is turned towards the fan's normal until it lies along it.
verts = [Vector(p) for p in ((0, 0, 0), (0.3, 0.1, 1), (-1, 0.8, 0.2), (-0.6, -1, 0.1), (1, -0.5, 0.4))]
faces = [(0, 1, 2), (0, 2, 3), (0, 3, 4), (0, 4, 1)]
for _ in range(400):
    probe = bpy.data.meshes.new("Probe")
    probe.from_pydata(verts, [], faces)
    probe.shade_smooth()
    verts[1] = (verts[1].normalized() + probe.corner_normals[0].vector).normalized()
    bpy.data.meshes.remove(probe)
me = build("Pole", verts, faces)
store(me, lambda l: (8000, 9000))
record(me)

me = build("Cancel", [(0, 0, 0), (1, 0, 0), (0, 1, 0)], [(0, 1, 2), (2, 1, 0)])
store(me, lambda l: (16000, 3000))
record(me)

with open(os.path.join(OUT, "fannormals_%s.json" % SUFFIX), "w") as f:
    json.dump(fans, f, separators=(",", ":"))
path = os.path.join(OUT, "fannormals_%s.blend" % SUFFIX)
bpy.data.libraries.write(path, {scene}, path_remap="NONE", compress=True)
blendscrub.scrub_file(path)

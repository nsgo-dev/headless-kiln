# Builds testdata/attrs/degennormals_<suffix>.blend, a smooth mesh with custom normals whose fans hold zero-area faces: Degen, a fan of triangles about a raised centre with a zero-area triangle inside it, between a ring vertex and a copy of it in the same place; a zero-area triangle on the open boundary of the band around it, between an outer vertex and a copy of it; and, on an island beside them, a zero-area triangle of three distinct points in a line. Every corner's custom normal leans away from a point below the mesh. degennormals_<suffix>.json holds Blender's corner_normals of it, which kiln's are compared with.
#
#   timeout 120 Blender -b --factory-startup --python make_degennormals_fixtures.py -- <testdata dir>/attrs <suffix>
import bmesh
import bpy
import json
import math
import os
import sys

from mathutils import Vector

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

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

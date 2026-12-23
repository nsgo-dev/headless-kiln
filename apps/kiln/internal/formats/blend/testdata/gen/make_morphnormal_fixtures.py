# Builds testdata/deform/morphnormal_<suffix>.blend, a curved grid Sheet with smooth faces, a line of sharp edges, a strip of flat faces and custom normals on its right side, and shape keys that bend it: Bump, RightLift, Masked (through a vertex group) and OnBump (relative to Bump); morphnormal_<suffix>.glb, Blender's glTF export of it, whose morph targets' NORMAL deltas kiln's are compared with; and morphnormal_<suffix>.json, each vertex's rest position and how far each key moves it in Blender's viewport with only that key at 1, which kiln's POSITION deltas are compared with, since the exporter leaves the vertex group and relative key out.
#
#   timeout 120 Blender -b --factory-startup --python make_morphnormal_fixtures.py -- <testdata dir>/deform <suffix>
import bmesh
import bpy
import json
import math
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene

bm = bmesh.new()
bmesh.ops.create_grid(bm, x_segments=6, y_segments=6, size=1, calc_uvs=True)
me = bpy.data.meshes.new("Sheet")
bm.to_mesh(me)
bm.free()
o = bpy.data.objects.new("Sheet", me)
scene.collection.objects.link(o)
for p in me.polygons:
    p.use_smooth = p.center.y > -0.6
for e in me.edges:
    a, b = me.vertices[e.vertices[0]].co, me.vertices[e.vertices[1]].co
    if abs(a.x) < 1e-4 and abs(b.x) < 1e-4:
        e.use_edge_sharp = True
for v in me.vertices:
    v.co.z = 0.2 * math.sin(v.co.x * 2) * math.cos(v.co.y)
me.normals_split_custom_set([(0.3, 0.0, 1.0) if me.vertices[l.vertex_index].co.x > 0.4 else (0, 0, 0) for l in me.loops])

o.shape_key_add(name="Basis")
bump = o.shape_key_add(name="Bump")
for i, v in enumerate(me.vertices):
    bump.data[i].co.z += 0.5 * math.exp(-4 * (v.co.x ** 2 + v.co.y ** 2))
lift = o.shape_key_add(name="RightLift")
for i, v in enumerate(me.vertices):
    if v.co.x > 0:
        lift.data[i].co.z += 0.4 * v.co.x
half = o.vertex_groups.new(name="Half")
half.add([v.index for v in me.vertices if v.co.y > 0], 0.5, "REPLACE")
masked = o.shape_key_add(name="Masked")
masked.vertex_group = "Half"
for i, v in enumerate(me.vertices):
    masked.data[i].co.z += 0.3 * v.co.y
on = o.shape_key_add(name="OnBump")
on.relative_key = bump
for i, v in enumerate(me.vertices):
    on.data[i].co = bump.data[i].co.copy()
    on.data[i].co.y += 0.2 * v.co.x

keys = me.shape_keys.key_blocks


def evaluated():
    ev = o.evaluated_get(bpy.context.evaluated_depsgraph_get())
    m = ev.to_mesh()
    co = [tuple(v.co) for v in m.vertices]
    ev.to_mesh_clear()
    return co


values = [k.value for k in keys]
for k in keys:
    k.value = 0
rest = evaluated()
moved = {}
for k in keys[1:]:
    k.value = 1
    moved[k.name] = [[round(b - a, 6) for a, b in zip(r, c)] for r, c in zip(rest, evaluated())]
    k.value = 0
for k, v in zip(keys, values):
    k.value = v

os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "morphnormal_%s.json" % SUFFIX), "w") as f:
    json.dump({"rest": [[round(c, 6) for c in r] for r in rest], "keys": moved}, f, separators=(",", ":"))
    f.write("\n")
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "morphnormal_%s.glb" % SUFFIX), export_format="GLB")
bpy.data.libraries.write(os.path.join(OUT, "morphnormal_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)

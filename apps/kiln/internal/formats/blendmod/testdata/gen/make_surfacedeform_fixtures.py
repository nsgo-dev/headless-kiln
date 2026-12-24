# Builds testdata/surfacedeform_b52.blend, cubes under Surface Deform modifiers bound to UV spheres far from them, as the second .blend gap census binds one, and surfacedeform_b52.json, where Blender moves every vertex of each cube, in the cube's own space and vertex order, under "deformed". Far is bound 85 units from the target Body, which is left as it was bound; Turned is bound to Body with both objects turned and scaled; Away is bound 60 units from Body2, which is then jittered and stretched, so the modifier follows a deformed target (package blend's deform3 fixture binds sheets next to their target). A vertex bound that far sits on weights in the hundreds and on a normal scaled by the distance, so Blender's float32 rounding shows in where it goes.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_surfacedeform_fixtures.py -- <testdata dir>
import json
import os
import random
import sys

import bmesh
import bpy

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def mesh_object(name, kind, loc, rot=(0, 0, 0), scale=(1, 1, 1)):
    """A cube cut once along each edge, or a 16 by 8 UV sphere, named name, placed at loc, turned by rot and scaled by scale."""
    me = bpy.data.meshes.new(name)
    bm = bmesh.new()
    if kind == "cube":
        bmesh.ops.create_cube(bm, size=1.0)
        bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=1, use_grid_fill=True)
    else:
        bmesh.ops.create_uvsphere(bm, u_segments=16, v_segments=8, radius=0.5)
    bm.to_mesh(me)
    bm.free()
    o = bpy.data.objects.new(name, me)
    o.location, o.rotation_euler, o.scale = loc, rot, scale
    scene.collection.objects.link(o)
    return o


def bind(o, target):
    """Binds a Surface Deform modifier on o to target."""
    bpy.context.view_layer.update()
    m = o.modifiers.new("SurfaceDeform", "SURFACE_DEFORM")
    m.target = target
    with bpy.context.temp_override(object=o, active_object=o):
        bpy.ops.object.surfacedeform_bind(modifier=m.name)


body = mesh_object("Body", "sphere", (100, 3, 0))
body2 = mesh_object("Body2", "sphere", (0, -20, 0), (0.2, 0.1, -0.3))
bind(mesh_object("Far", "cube", (15, 9, 0)), body)
bind(mesh_object("Turned", "cube", (60, -35, 9), (-0.4, 0.2, 2.5), (0.9, 1.2, 1.0)), body)
bind(mesh_object("Away", "cube", (-45, 20, 3), (0.3, 0, 0.6)), body2)

# Body2 is reshaped after the binds: every vertex jittered and the sphere stretched along z.
rng = random.Random(3196)
for v in body2.data.vertices:
    v.co.x += rng.uniform(-0.03, 0.03)
    v.co.y += rng.uniform(-0.03, 0.03)
    v.co.z = v.co.z * 1.2 + rng.uniform(-0.03, 0.03)
body2.data.update()

dg = bpy.context.evaluated_depsgraph_get()
deformed = {}
for name in ("Far", "Turned", "Away"):
    e = bpy.data.objects[name].evaluated_get(dg)
    m = e.to_mesh()
    deformed[name] = [list(v.co) for v in m.vertices]
    e.to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "surfacedeform_b52.blend"), compress=True, relative_remap=False)
with open(os.path.join(OUT, "surfacedeform_b52.json"), "w") as fp:
    json.dump({"deformed": deformed}, fp)

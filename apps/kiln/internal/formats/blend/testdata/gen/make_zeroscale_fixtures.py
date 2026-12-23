# Builds testdata/deform/zeroscale_<suffix>.blend, cubes scaled to nothing on some axes: FlatX, rotated and with no X scale; FlatXY, with no X or Y scale; Squash, whose X scale is keyed from 1 to 0 and back; and the armature Rig, whose bone Pinch has its Z scale keyed from 1 to 0. zeroscale_<suffix>.glb is Blender's glTF export of it, whose scales, joints and channels kiln's are compared with, and zeroscale_<suffix>.json each object's world matrix as Blender's viewport places it, column-major in glTF's frame, which kiln's are compared with, since the exporter writes an object flattened along one axis with a rotation that does not rebuild it.
#
#   timeout 120 Blender -b --factory-startup --python make_zeroscale_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import json
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 9


def cube(name, x):
    bpy.ops.mesh.primitive_cube_add(size=0.5, location=(x, 0, 0))
    o = bpy.context.active_object
    o.name = o.data.name = name
    return o


flat_x = cube("FlatX", 0)
flat_x.rotation_euler, flat_x.scale = (0.3, 0.2, 0.1), (0, 1, 2)
flat_xy = cube("FlatXY", 1)
flat_xy.rotation_euler, flat_xy.scale = (0.1, 0.4, 0.2), (0, 0, 2)
squash = cube("Squash", 2)
squash.rotation_euler = (0, 0.5, 0)
for f, s in ((1, 1), (5, 0), (9, 1)):
    squash.scale.x = s
    squash.keyframe_insert("scale", frame=f)

arm = bpy.data.armatures.new("RigData")
rig = bpy.data.objects.new("Rig", arm)
scene.collection.objects.link(rig)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
b = arm.edit_bones.new("Pinch")
b.head, b.tail = (0, 2, 0), (0, 2, 1)
bpy.ops.object.mode_set(mode="OBJECT")
pb = rig.pose.bones["Pinch"]
pb.rotation_mode = "XYZ"
pb.rotation_euler = (0.2, 0, 0)
for f, s in ((1, 1), (5, 0), (9, 1)):
    pb.scale.z = s
    pb.keyframe_insert("scale", frame=f)
    pb.keyframe_insert("rotation_euler", frame=f)

os.makedirs(OUT, exist_ok=True)
scene.frame_set(1)
# Blender's Z up is glTF's Y up: x, y, z become x, z, -y.
gl = ((1, 0, 0), (0, 0, 1), (0, -1, 0))


def to_gl(m):
    k = [[gl[r][c] for c in range(3)] for r in range(3)]
    a = [[sum(k[r][i] * m[i][c] for i in range(3)) for c in range(3)] for r in range(3)]
    a = [[sum(a[r][i] * k[c][i] for i in range(3)) for c in range(3)] for r in range(3)]
    t = [sum(k[r][i] * m[i][3] for i in range(3)) for r in range(3)]
    return [round(v, 6) for c in range(4) for v in ([a[r][c] for r in range(3)] + [0] if c < 3 else t + [1])]


with open(os.path.join(OUT, "zeroscale_%s.json" % SUFFIX), "w") as f:
    json.dump({o.name: to_gl(o.matrix_world) for o in scene.objects}, f, indent=1, sort_keys=True)
    f.write("\n")
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "zeroscale_%s.glb" % SUFFIX), export_format="GLB")
bpy.data.libraries.write(os.path.join(OUT, "zeroscale_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)

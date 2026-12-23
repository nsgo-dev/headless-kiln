# Builds testdata/deform/optimize_<suffix>.blend, whose objects, bones and shape keys hold, nearly hold or move over their actions, so that Blender's glTF exporter, with Optimize Animation Size on as it is by default, thins their channels: Hold, whose location moves, whose rotation is keyed to one value and whose scale is not keyed; Near, whose location moves by less than 1e-4; Short, keyed CONSTANT on frames 1 and 2 only; Delta, whose delta location is keyed to one value; Single, keyed on one frame; the armature Rig, whose bone C0's rotation is keyed to one value, C1's location moves by less than 1e-4, C2 is not keyed and C3's scale moves; and the meshes KeysHold, KeysNear and KeysMove, whose shape key values hold, nearly hold and move. optimize_<suffix>.glb is Blender's glTF export of it, whose channels' key counts, interpolations and values kiln's are compared with.
#
#   timeout 120 Blender -b --factory-startup --python make_optimize_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import blendscrub  # noqa: E402

blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 9


def curves(action):
    out = []
    for layer in action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                out += list(bag.fcurves)
    return out


def tri(name, x):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


def keyed(o, path, index, keys, interp="LINEAR"):
    if o.animation_data is None:
        o.animation_data_create()
        o.animation_data.action = bpy.data.actions.new(o.name + "Action")
    for f, v in keys:
        getattr(o, path)[index] = v
        o.keyframe_insert(path, index=index, frame=f)
    for c in curves(o.animation_data.action):
        if c.data_path == path and c.array_index == index:
            for k in c.keyframe_points:
                k.interpolation = interp


hold = tri("Hold", 0)
keyed(hold, "location", 2, [(1, 0), (7, 1)])
for i in range(3):
    keyed(hold, "rotation_euler", i, [(1, 0.3), (7, 0.3)], "BEZIER")
keyed(tri("Near", 2), "location", 2, [(1, 1), (7, 1.00005)])
keyed(tri("Short", 4), "location", 2, [(1, 0), (2, 1)], "CONSTANT")
keyed(tri("Delta", 6), "delta_location", 1, [(1, 0.5), (7, 0.5)])
keyed(tri("Single", 8), "location", 2, [(3, 2)])

arm = bpy.data.armatures.new("Rig")
rig = bpy.data.objects.new("Rig", arm)
rig.location.x = 12
scene.collection.objects.link(rig)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
for i, n in enumerate(["C0", "C1", "C2", "C3"]):
    b = arm.edit_bones.new(n)
    b.head, b.tail = (i, 0, 0), (i, 0, 1)
bpy.ops.object.mode_set(mode="POSE")
rig.animation_data_create()
rig.animation_data.action = bpy.data.actions.new("RigAction")
pb = rig.pose.bones
for f, near, s in [(1, 0, 1), (4, 0.00003, 1.5), (7, 0.00005, 1)]:
    pb["C0"].rotation_quaternion = (0.9, 0.1, 0.2, 0.3)
    pb["C0"].keyframe_insert("rotation_quaternion", frame=f)
    pb["C1"].location = (0, near, 0)
    pb["C1"].keyframe_insert("location", frame=f)
    pb["C3"].scale = (s, 1, 1)
    pb["C3"].keyframe_insert("scale", frame=f)
bpy.ops.object.mode_set(mode="OBJECT")

for name, x, values in [("KeysHold", 14, [0.5, 0.5]), ("KeysNear", 16, [0.5, 0.50005]), ("KeysMove", 18, [0, 1])]:
    o = tri(name, x)
    o.shape_key_add(name="Basis")
    for kname, dz in [("Up", 1), ("Down", -1)]:
        k = o.shape_key_add(name=kname, from_mix=False)
        k.data[0].co.z += dz
    keys = o.data.shape_keys
    for f, v in zip([1, 7], values):
        keys.key_blocks["Up"].value = v
        keys.key_blocks["Up"].keyframe_insert("value", frame=f)
        keys.key_blocks["Down"].value = 0.25
        keys.key_blocks["Down"].keyframe_insert("value", frame=f)
    keys.animation_data.action.name = name + "Keys"

os.makedirs(OUT, exist_ok=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "optimize_%s.glb" % SUFFIX), export_format="GLB")
bpy.data.libraries.write(os.path.join(OUT, "optimize_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)

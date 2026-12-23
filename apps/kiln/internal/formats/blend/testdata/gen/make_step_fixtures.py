# Builds testdata/deform/step_<suffix>.blend, objects and bones keyed with CONSTANT interpolation and others: AllConst, whose location keys are all CONSTANT; Mixed, whose location mixes LINEAR and CONSTANT keys; PartConst, whose X location is LINEAR and Z CONSTANT; ScaleConst, whose X scale keys are all CONSTANT; LastLin, CONSTANT but for its last key; ModConst, all CONSTANT under a Cycles modifier; Flat, whose LINEAR and BEZIER location keys all hold one value; and the armature Rig, whose bone B0's rotation is all CONSTANT, B1's location LINEAR and B2 not keyed. step_<suffix>.glb is Blender's glTF export of it, whose channel interpolations and values kiln's are compared with.
#
#   timeout 120 Blender -b --factory-startup --python make_step_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import os
import sys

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


def keyed(name, x, path, index, keys, interps):
    o = tri(name, x)
    o.animation_data_create()
    o.animation_data.action = bpy.data.actions.new(name + "Action")
    for f, v in keys:
        getattr(o, path)[index] = v
        o.keyframe_insert(path, index=index, frame=f)
    setinterp(o.animation_data.action, path, index, interps)
    return o


def setinterp(action, path, index, interps):
    fc = [c for c in curves(action) if c.data_path == path and c.array_index == index][0]
    for k, ip in zip(fc.keyframe_points, interps):
        k.interpolation = ip


keyed("AllConst", 0, "location", 2, [(1, 0), (4, 1), (7, 0)], ["CONSTANT"] * 3)
keyed("Mixed", 2, "location", 2, [(1, 0), (4, 1), (7, 0), (9, 2)], ["LINEAR", "CONSTANT", "LINEAR", "LINEAR"])
part = keyed("PartConst", 4, "location", 0, [(1, 4), (5, 5)], ["LINEAR", "LINEAR"])
for f, v in [(1, 0), (5, 1)]:
    part.location[2] = v
    part.keyframe_insert("location", index=2, frame=f)
setinterp(part.animation_data.action, "location", 2, ["CONSTANT", "CONSTANT"])
keyed("ScaleConst", 6, "scale", 0, [(1, 1), (3, 0.25), (6, 1)], ["CONSTANT"] * 3)
keyed("LastLin", 8, "location", 2, [(1, 0), (4, 1), (7, 0)], ["CONSTANT", "CONSTANT", "LINEAR"])
keyed("Flat", 14, "location", 1, [(1, 2), (4, 2), (7, 2)], ["LINEAR", "BEZIER", "LINEAR"])
mod = keyed("ModConst", 10, "location", 2, [(1, 0), (4, 1), (7, 0)], ["CONSTANT"] * 3)
for c in curves(mod.animation_data.action):
    c.modifiers.new("CYCLES")

arm = bpy.data.armatures.new("Rig")
rig = bpy.data.objects.new("Rig", arm)
rig.location.x = 12
scene.collection.objects.link(rig)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
for i, n in enumerate(["B0", "B1", "B2"]):
    b = arm.edit_bones.new(n)
    b.head, b.tail = (i, 0, 0), (i, 0, 1)
bpy.ops.object.mode_set(mode="POSE")
rig.animation_data_create()
rig.animation_data.action = bpy.data.actions.new("RigAction")
for f, v in [(1, 0), (4, 0.5), (7, 0)]:
    rig.pose.bones["B0"].rotation_quaternion = (1, v, 0, 0)
    rig.pose.bones["B0"].keyframe_insert("rotation_quaternion", frame=f)
    rig.pose.bones["B1"].location = (0, v, 0)
    rig.pose.bones["B1"].keyframe_insert("location", frame=f)
bpy.ops.object.mode_set(mode="OBJECT")
for c in curves(rig.animation_data.action):
    if '"B0"' in c.data_path:
        for k in c.keyframe_points:
            k.interpolation = "CONSTANT"

os.makedirs(OUT, exist_ok=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "step_%s.glb" % SUFFIX), export_format="GLB")
bpy.data.libraries.write(os.path.join(OUT, "step_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)

# Builds boneaction_<suffix>.blend, objects that hang from bones and have actions of their own, over frames 1 to 9 and saved on frame 5: the armature Rig, turned and scaled, whose bone hand waves below its bone arm; Gun, a mesh hanging from hand with a parent inverse, which recoils and turns, with Muzzle, an empty, below it; Lamp, a light hanging from hand that moves; and Charm, a mesh that hangs from arm by relative parenting and moves. boneaction_<suffix>.glb is Blender's glTF export of it.
#
# It also builds emptyclip_<suffix>.blend, whose Pin has an action but hangs from Peg, which Plate instances on its vertices, so that kiln imports no Peg and the action makes no clip, beside Box, whose action does.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_boneaction_fixtures.py -- <blend testdata dir>/deform/actions <suffix>
import os
import sys

import bpy
from mathutils import Euler, Matrix

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

OUT, SUFFIX = sys.argv[sys.argv.index("--") + 1:][:2]


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.preferences.filepaths.save_version = 0
    bpy.context.preferences.edit.keyframe_new_interpolation_type = "LINEAR"
    sc = bpy.context.scene
    sc.render.fps = 24
    sc.frame_start, sc.frame_end = 1, 9


def link(name, data, parent=None, bone=""):
    ob = bpy.data.objects.new(name, data)
    bpy.context.scene.collection.objects.link(ob)
    ob.parent = parent
    if bone:
        ob.parent_type, ob.parent_bone = "BONE", bone
    return ob


def tri(name):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (0.3, 0, 0), (0, 0.5, 0.1)], [], [(0, 1, 2)])
    return me


def play(ob, name, path, values, target=None):
    ad = ob.animation_data_create()
    if ad.action is None:
        ad.action = bpy.data.actions.new(name)
    target = target or ob
    for f, v in zip((1, 5, 9), values):
        setattr(target, path, v)
        target.keyframe_insert(path, frame=f)


def save(name):
    bpy.context.scene.frame_set(5)
    path = os.path.join(OUT, "%s_%s" % (name, SUFFIX))
    bpy.ops.wm.save_as_mainfile(filepath=path + ".blend", compress=True)
    return path


reset()
rig = link("Rig", bpy.data.armatures.new("Rig"))
rig.location, rig.rotation_euler, rig.scale = (1, 2, 0.5), (0.2, 0.1, 0.6), (1.5, 1.5, 1.5)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
arm = rig.data.edit_bones.new("arm")
arm.head, arm.tail, arm.roll = (0, 0, 0), (0.1, 0.2, 1), 0.4
hand = rig.data.edit_bones.new("hand")
hand.head, hand.tail, hand.roll, hand.parent = (0.1, 0.2, 1), (0.5, 0.3, 1.4), -0.7, arm
bpy.ops.object.mode_set(mode="OBJECT")
play(rig, "Wave", "rotation_quaternion", [Euler(e).to_quaternion() for e in ((0, 0, 0), (0.9, 0.2, 0), (0.1, 0.4, 0.8))], rig.pose.bones["hand"])
gun = link("Gun", tri("Gun"), rig, "hand")
gun.matrix_parent_inverse = Matrix.Translation((0.1, -0.2, 0.05)) @ Euler((0.3, 0.5, -0.2)).to_matrix().to_4x4()
play(gun, "Recoil", "location", [(0, 0, 0), (0, 0.1, -0.4), (0.2, 0, 0)])
play(gun, "Recoil", "rotation_euler", [(0, 0, 0), (0.5, 0, 0.2), (0, 0.3, 0)])
link("Muzzle", None, gun).location = (0, 0.5, 0.1)
lamp = link("Lamp", bpy.data.lights.new("Lamp", "POINT"), rig, "hand")
play(lamp, "Flicker", "location", [(0, 0.2, 0), (0.1, 0.3, 0.2), (0, 0.2, 0.4)])
bpy.context.view_layer.objects.active = rig
rig.data.bones["arm"].use_relative_parent = True
charm = link("Charm", tri("Charm"), rig, "arm")
charm.location = (0, 0, 1)
play(charm, "Swing", "rotation_euler", [(0, 0, 0), (0, 0.6, 0), (0.4, 0, 0)])
path = save("boneaction")
bpy.ops.export_scene.gltf(filepath=path + ".glb", export_format="GLB", export_lights=True)

reset()
play(link("Box", tri("Box")), "Slide", "location", [(0, 0, 0), (1, 0, 0), (2, 0, 0)])
plate = link("Plate", tri("Plate"))
plate.instance_type = "VERTS"
peg = link("Peg", tri("Peg"), plate)
play(link("Pin", tri("Pin"), peg), "Spin", "rotation_euler", [(0, 0, 0), (0, 0, 1), (0, 0, 2)])
save("emptyclip")

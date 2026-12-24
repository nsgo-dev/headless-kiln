# Builds testdata/armonly_b52.blend, two armatures no mesh deforms, Rig, whose action turns and moves its bones, and Still, turned and scaled with no animation, and armonly_b52.glb, Blender's glTF export of it, which writes each armature's bones as joints with a skin, so kiln's joints, rest transforms, inverse bind matrices and channels can be held to the exporter's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_armonly_fixtures.py -- <testdata dir>
import bpy
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
sc.frame_start, sc.frame_end = 1, 5


def armature(name, bones, loc, rot=(0, 0, 0), scale=(1, 1, 1)):
    """An armature object of bones, each (name, head, tail, parent name or None, connected), placed at loc, rot and scale."""
    arm = bpy.data.armatures.new(name)
    ob = bpy.data.objects.new(name, arm)
    sc.collection.objects.link(ob)
    ob.location, ob.rotation_euler, ob.scale = loc, rot, scale
    bpy.context.view_layer.objects.active = ob
    bpy.ops.object.mode_set(mode="EDIT")
    for bname, head, tail, parent, connect in bones:
        b = arm.edit_bones.new(bname)
        b.head, b.tail = head, tail
        if parent:
            b.parent, b.use_connect = arm.edit_bones[parent], connect
    bpy.ops.object.mode_set(mode="OBJECT")
    return ob


rig = armature("Rig", [("Root", (0, 0, 0), (0, 0, 1), None, False), ("Arm", (0, 0, 1), (0, 0.5, 2), "Root", True), ("Hand", (0.2, 0.5, 2.1), (0.4, 0.5, 2.6), "Arm", False)], (1, 2, 0))
for pb in rig.pose.bones:
    pb.rotation_mode = "XYZ"
arm, hand = rig.pose.bones["Arm"], rig.pose.bones["Hand"]
arm.rotation_euler = (0, 0, 0)
arm.keyframe_insert("rotation_euler", frame=1)
arm.rotation_euler = (0.8, 0, 0.3)
arm.keyframe_insert("rotation_euler", frame=5)
hand.location = (0, 0, 0)
hand.keyframe_insert("location", frame=1)
hand.location = (0, 0.3, 0)
hand.keyframe_insert("location", frame=5)

armature("Still", [("Base", (0, 0, 0), (1, 0, 0), None, False), ("Tip", (1, 0, 0), (1, 1, 0.5), "Base", True)], (-2, 0, 1), (0, 0, math.radians(30)), (1, 1, 1.5))

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "armonly_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "armonly_b52.glb"), export_format="GLB")

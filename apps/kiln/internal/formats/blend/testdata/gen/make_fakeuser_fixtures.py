# Builds testdata/deform/actions/fakeuser_<suffix>.blend, whose actions no object or NLA track plays but a fake user keeps, as a character's move library is stored: the armature Rig, which has animation data but no active action, and the fake-user actions Walk and Wave, which key its bones, Jump, which keys its bones and its own location, Spin, which keys only an object's rotation, and Smile, which keys a shape key; and Box, a mesh with the shape key Smile. fakeuser_<suffix>.glb is Blender's glTF export of it, which writes Walk, Wave and Jump as clips of the file's one armature and leaves out Spin and Smile.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_fakeuser_fixtures.py -- <testdata dir>/deform/actions <suffix>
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

arm = bpy.data.armatures.new("Rig")
rig = bpy.data.objects.new("Rig", arm)
scene.collection.objects.link(rig)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
parent = None
for i, n in enumerate(["B0", "B1", "B2"]):
    b = arm.edit_bones.new(n)
    b.head, b.tail = (0, 0, i), (0, 0, i + 1)
    b.parent = parent
    parent = b
bpy.ops.object.mode_set(mode="POSE")
rig.animation_data_create()


def pose_action(name, keys, move=False):
    """Keys the rig's bones over keys, (frame, value) pairs, in a new action, then unassigns it and gives it a fake user."""
    rig.animation_data.action = bpy.data.actions.new(name)
    for f, v in keys:
        rig.pose.bones["B0"].rotation_quaternion = (1, v, 0, 0)
        rig.pose.bones["B0"].keyframe_insert("rotation_quaternion", frame=f)
        rig.pose.bones["B1"].location = (v, 0, 0)
        rig.pose.bones["B1"].keyframe_insert("location", frame=f)
        rig.pose.bones["B2"].scale = (1 + v, 1, 1)
        rig.pose.bones["B2"].keyframe_insert("scale", frame=f)
        if move:
            rig.location = (0, v, 0)
            rig.keyframe_insert("location", frame=f)
    act = rig.animation_data.action
    rig.animation_data.action = None
    act.use_fake_user = True
    for pb in rig.pose.bones:
        pb.rotation_quaternion, pb.location, pb.scale = (1, 0, 0, 0), (0, 0, 0), (1, 1, 1)
    rig.location = (0, 0, 0)


pose_action("Walk", [(1, 0), (5, 0.5), (9, 0)])
pose_action("Wave", [(2, 0.2), (4, -0.3), (7, 0.4)])
pose_action("Jump", [(1, 0), (3, 1), (6, 0)], move=True)
bpy.ops.object.mode_set(mode="OBJECT")

me = bpy.data.meshes.new("Box")
me.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
box = bpy.data.objects.new("Box", me)
box.location.x = 3
scene.collection.objects.link(box)
box.shape_key_add(name="Basis")
smile = box.shape_key_add(name="Smile")
smile.data[1].co = (1, 0, 1)
key = me.shape_keys
key.animation_data_create()
key.animation_data.action = bpy.data.actions.new("Smile")
for f, v in [(1, 0), (5, 1)]:
    smile.value = v
    smile.keyframe_insert("value", frame=f)
act = key.animation_data.action
key.animation_data.action = None
act.use_fake_user = True
smile.value = 0

box.animation_data_create()
box.animation_data.action = bpy.data.actions.new("Spin")
for f, v in [(1, 0), (5, 1)]:
    box.rotation_euler.z = v
    box.keyframe_insert("rotation_euler", index=2, frame=f)
act = box.animation_data.action
box.animation_data.action = None
act.use_fake_user = True
box.rotation_euler.z = 0

os.makedirs(OUT, exist_ok=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "fakeuser_%s.glb" % SUFFIX), export_format="GLB")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "fakeuser_%s.blend" % SUFFIX), compress=True)

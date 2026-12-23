# Builds testdata/deform/actions/slots_<suffix>.blend, whose actions animate through several slots, and slots_<suffix>.glb, Blender's glTF export of it: Moves, a fake-user action whose slots Rig and Alt both key the bones of Rig, the file's one armature; Bob, which Cube plays in two NLA tracks, through its slot Cube and its slot Other; Faces, which Box's shape keys play actively through the slot Key and in an NLA track through the slot Alt, the exporter sampling each with the track playing under it; and Shared, which Ball and Cone each play through a slot of their own. The exporter writes the first slot each ID plays an action through as the action's clip, Moves, Bob, Faces and Shared, and every further slot of it as a clip of its own named after the action and the slot, Moves-Alt, Bob-Other and Faces-Alt.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_slots_fixtures.py -- <testdata dir>/deform/actions <suffix>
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
for i, n in enumerate(["B0", "B1"]):
    b = arm.edit_bones.new(n)
    b.head, b.tail = (0, 0, i), (0, 0, i + 1)
    b.parent = parent
    parent = b
bpy.ops.object.mode_set(mode="POSE")
rig.animation_data_create()
moves = bpy.data.actions.new("Moves")
rig.animation_data.action = moves
for slot, keys in [(None, [(1, 0), (5, 0.5), (9, 0)]), ("Alt", [(2, 0.3), (6, -0.4)])]:
    if slot:
        rig.animation_data.action_slot = moves.slots.new(id_type="OBJECT", name=slot)
    for f, v in keys:
        rig.pose.bones["B0"].rotation_quaternion = (1, v, 0, 0)
        rig.pose.bones["B0"].keyframe_insert("rotation_quaternion", frame=f)
        rig.pose.bones["B1"].location = (v, 0, 0)
        rig.pose.bones["B1"].keyframe_insert("location", frame=f)
rig.animation_data.action = None
moves.use_fake_user = True
for pb in rig.pose.bones:
    pb.rotation_quaternion, pb.location = (1, 0, 0, 0), (0, 0, 0)
bpy.ops.object.mode_set(mode="OBJECT")


def mesh(name, x):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
    ob = bpy.data.objects.new(name, me)
    ob.location.x = x
    scene.collection.objects.link(ob)
    ob.animation_data_create()
    return ob


cube = mesh("Cube", 3)
bob = bpy.data.actions.new("Bob")
cube.animation_data.action = bob
for f, v in [(1, 0), (5, 1)]:
    cube.location.z = v
    cube.keyframe_insert("location", index=2, frame=f)
own = cube.animation_data.action_slot
other = bob.slots.new(id_type="OBJECT", name="Other")
cube.animation_data.action_slot = other
for f, v in [(1, 0), (7, 0.8)]:
    cube.rotation_euler.z = v
    cube.keyframe_insert("rotation_euler", index=2, frame=f)
cube.animation_data.action = None
for slot in (own, other):
    cube.animation_data.nla_tracks.new().strips.new("Bob", 1, bob).action_slot = slot
cube.location.z, cube.rotation_euler.z = 0, 0

box = mesh("Box", 6)
box.shape_key_add(name="Basis")
smile = box.shape_key_add(name="Smile")
smile.data[1].co = (1, 0, 1)
frown = box.shape_key_add(name="Frown")
frown.data[2].co = (0, 1, -1)
key = box.data.shape_keys
key.animation_data_create()
faces = bpy.data.actions.new("Faces")
key.animation_data.action = faces
for f, v in [(1, 0), (5, 1)]:
    smile.value = v
    smile.keyframe_insert("value", frame=f)
mine = key.animation_data.action_slot
alt = faces.slots.new(id_type="KEY", name="Alt")
key.animation_data.action_slot = alt
for f, v in [(2, 1), (8, 0)]:
    frown.value = v
    frown.keyframe_insert("value", frame=f)
key.animation_data.action_slot = mine
strip = key.animation_data.nla_tracks.new().strips.new("Faces", 1, faces)
strip.action_slot = alt
smile.value, frown.value = 0, 0

shared = bpy.data.actions.new("Shared")
for name, x, keys in [("Ball", 9, [(1, 0), (4, 1)]), ("Cone", 12, [(3, 0), (9, -1)])]:
    ob = mesh(name, x)
    ob.animation_data.action = shared
    for f, v in keys:
        ob.location.y = v
        ob.keyframe_insert("location", index=1, frame=f)
    ob.location.y = 0

os.makedirs(OUT, exist_ok=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "slots_%s.glb" % SUFFIX), export_format="GLB")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "slots_%s.blend" % SUFFIX), compress=True)

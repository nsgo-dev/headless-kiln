# Builds testdata/deform/skinnest_<suffix>.blend, cubes the armature Rig deforms in the ways a skinned mesh sits in a scene, all through an Armature modifier but the last: Parented, a child of Rig; Free, parented to nothing; WithKid, a child of Rig with an empty Kid under it; Keys, a child of Rig with an animated shape key; Animated, a child of Rig whose location is keyed; Boned, parented to Rig's bone B1; and ArmDeform, parented to Rig's deform (the old armature parent) with no Armature modifier. Each cube is moved and scaled away from its parent. skinnest_<suffix>.glb is Blender's glTF export of it, whose node names and parents kiln's are compared with.
#
#   timeout 120 Blender -b --factory-startup --python make_skinnest_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 5

arm = bpy.data.armatures.new("RigData")
rig = bpy.data.objects.new("Rig", arm)
scene.collection.objects.link(rig)
rig.location = (1, 0, 0)
rig.rotation_euler = (0, 0, 0.3)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
b0 = arm.edit_bones.new("B0")
b0.head, b0.tail = (0, 0, 0), (0, 0, 1)
b1 = arm.edit_bones.new("B1")
b1.head, b1.tail = (0, 0, 1), (0, 0, 2)
b1.parent = b0
bpy.ops.object.mode_set(mode="OBJECT")


def cube(name, y, parent=None, bone=None, modifier=True):
    bpy.ops.mesh.primitive_cube_add(size=0.5)
    o = bpy.context.active_object
    o.name, o.data.name = name, name + "Mesh"
    o.location, o.scale = (0, y, 0), (1, 2, 1)
    for g, w in (("B0", 0.3), ("B1", 0.7)):
        o.vertex_groups.new(name=g).add([v.index for v in o.data.vertices], w, "REPLACE")
    if parent is not None:
        o.parent = parent
        if bone is not None:
            o.parent_type, o.parent_bone = "BONE", bone
    if modifier:
        o.modifiers.new("Armature", "ARMATURE").object = rig
    return o


cube("Parented", 0.5, rig)
cube("Free", -1)
with_kid = cube("WithKid", 1, rig)
kid = bpy.data.objects.new("Kid", None)
scene.collection.objects.link(kid)
kid.parent, kid.location = with_kid, (0, 0, 1)
keys = cube("Keys", 2, rig)
keys.shape_key_add(name="Basis")
up = keys.shape_key_add(name="Up")
for p in up.data:
    p.co.z += 0.2
for f, v in ((1, 0), (5, 1)):
    up.value = v
    up.keyframe_insert("value", frame=f)
animated = cube("Animated", 3, rig)
for f, x in ((1, 0), (5, 1)):
    animated.location.x = x
    animated.keyframe_insert("location", frame=f)
cube("Boned", 4, rig, "B1")
cube("ArmDeform", 5, rig, modifier=False).parent_type = "ARMATURE"

pb = rig.pose.bones["B1"]
pb.rotation_mode = "XYZ"
for f, r in ((1, 0), (5, 0.5)):
    pb.rotation_euler = (r, 0, 0)
    pb.keyframe_insert("rotation_euler", frame=f)

os.makedirs(OUT, exist_ok=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "skinnest_%s.glb" % SUFFIX), export_format="GLB")
bpy.data.libraries.write(os.path.join(OUT, "skinnest_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)

# Builds testdata/inst/empties_<suffix>.blend, objects without geometry where a scene keeps them: Root, a rotated and scaled empty, with an empty Attach and the mesh Cube under it and an empty OnCube under Cube; Animated, an empty whose location and rotation are keyed; ImageEmpty, an image empty; HiddenEye and HiddenRender, empties hidden in the viewport's eye and in renders; Socket, an empty parented to the bone Hand of the armature Rig; and the speaker Speaker with an empty UnderSpeaker under it. empties_<suffix>.glb is Blender's glTF export of it, whose node names, parents, transforms and channels kiln's are compared with.
#
#   timeout 120 Blender -b --factory-startup --python make_empties_fixtures.py -- <testdata dir>/inst <suffix>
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


def empty(name, parent=None, loc=(0, 0, 0), kind="PLAIN_AXES"):
    e = bpy.data.objects.new(name, None)
    e.empty_display_type = kind
    scene.collection.objects.link(e)
    e.parent, e.location = parent, loc
    return e


root = empty("Root", loc=(1, 2, 3))
root.rotation_euler, root.scale = (0.2, 0.3, 0.4), (1, 2, 3)
empty("Attach", root, (0, 0, 1), "ARROWS")
bpy.ops.mesh.primitive_cube_add(size=0.5)
cube = bpy.context.active_object
cube.name, cube.parent, cube.location = "Cube", root, (2, 0, 0)
empty("OnCube", cube, (0, 0, 1), "SPHERE")
animated = empty("Animated", None, (0, 5, 0))
for f, x, r in ((1, 0, 0), (5, 2, 1)):
    animated.location.x, animated.rotation_euler.z = x, r
    animated.keyframe_insert("location", frame=f)
    animated.keyframe_insert("rotation_euler", frame=f)
empty("ImageEmpty", loc=(3, 3, 0), kind="IMAGE")
empty("HiddenEye", loc=(0, -4, 0)).hide_set(True)
empty("HiddenRender", loc=(0, -3, 0)).hide_render = True
arm = bpy.data.armatures.new("RigData")
rig = bpy.data.objects.new("Rig", arm)
scene.collection.objects.link(rig)
bpy.context.view_layer.objects.active = rig
bpy.ops.object.mode_set(mode="EDIT")
hand = arm.edit_bones.new("Hand")
hand.head, hand.tail = (0, 0, 0), (0, 0, 1)
bpy.ops.object.mode_set(mode="OBJECT")
socket = empty("Socket", rig, (0, 0, 0.5))
socket.parent_type, socket.parent_bone = "BONE", "Hand"
speaker = bpy.data.objects.new("Speaker", bpy.data.speakers.new("SpeakerData"))
scene.collection.objects.link(speaker)
speaker.location = (5, 0, 0)
empty("UnderSpeaker", speaker, (0, 0, 1))

os.makedirs(OUT, exist_ok=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "empties_%s.glb" % SUFFIX), export_format="GLB")
bpy.data.libraries.write(os.path.join(OUT, "empties_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)

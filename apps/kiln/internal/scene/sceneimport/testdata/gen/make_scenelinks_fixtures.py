# Builds testdata/scenelinks_b52.blend, a scene Main and its linked copy Copy, which hold the same objects: the point light Lamp, whose power LampAction keys, the cube Box, whose material BoxMat has its Principled BSDF's base colour keyed by BoxMatAction, and the point cloud Cloud. The scenes, the lamp object, its light data, the material and LampAction carry custom properties. kiln writes each scene's objects as nodes of its own glTF scene, so each scene's clips and points must land on its own nodes.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_scenelinks_fixtures.py -- <testdata dir>
import bpy
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1:][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
main = bpy.context.scene
main.name = "Main"
main.frame_start, main.frame_end = 1, 12


def linear(act):
    for fc in act.layers[0].strips[0].channelbag(act.slots[0]).fcurves:
        for k in fc.keyframe_points:
            k.interpolation = "LINEAR"


lamp = bpy.data.lights.new("LampData", "POINT")
for frame, energy in ((1, 100), (12, 400)):
    lamp.energy = energy
    lamp.keyframe_insert("energy", frame=frame)
lamp.animation_data.action.name = "LampAction"
linear(lamp.animation_data.action)
lamp["watts"] = 100.0
lamp.animation_data.action["take"] = 3
ob = bpy.data.objects.new("Lamp", lamp)
ob.location = (0, 0, 3)
ob["role"] = "key"
main.collection.objects.link(ob)

bpy.ops.mesh.primitive_cube_add(size=1, location=(2, 0, 0))
box = bpy.context.object
box.name = "Box"
mat = bpy.data.materials.new("BoxMat")
mat.use_nodes = True
mat["finish"] = "matte"
box.data.materials.append(mat)
p = mat.node_tree.nodes["Principled BSDF"]
for frame, colour in ((1, (1, 0.5, 0.2, 1)), (12, (0.1, 0.6, 0.9, 1))):
    p.inputs["Base Color"].default_value = colour
    p.inputs["Base Color"].keyframe_insert("default_value", frame=frame)
mat.node_tree.animation_data.action.name = "BoxMatAction"
linear(mat.node_tree.animation_data.action)

cloud = bpy.data.pointclouds.new("CloudData")
cloud.resize(3)
for i, pt in enumerate(cloud.points):
    pt.co = (i, 0.5 * i, 0)
cob = bpy.data.objects.new("Cloud", cloud)
cob.location = (-3, 0, 0)
main.collection.objects.link(cob)

main["tag"] = "main"
bpy.ops.scene.new(type="LINK_COPY")
copy = bpy.context.scene
copy.name = "Copy"
copy["tag"] = "copy"
bpy.context.window.scene = main

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "scenelinks_b52.blend"), compress=True)

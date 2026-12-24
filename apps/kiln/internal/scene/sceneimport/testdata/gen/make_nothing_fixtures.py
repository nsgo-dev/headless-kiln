# Builds testdata/nothing_b52.blend, a scene that draws nothing: a camera, a light, an empty and a Grease Pencil object whose layer's only key holds no strokes, and nothing_b52.glb, Blender's glTF export of it with cameras and lights, so kiln's nodes can be held to the exporter's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_nothing_fixtures.py -- <testdata dir>
import bpy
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

cam = bpy.data.objects.new("Camera", bpy.data.cameras.new("Camera"))
cam.location, cam.rotation_euler = (0, -6, 2), (1.3, 0, 0)
sc.collection.objects.link(cam)
sc.camera = cam
light = bpy.data.objects.new("Light", bpy.data.lights.new("Light", "POINT"))
light.location = (2, -2, 3)
sc.collection.objects.link(light)
empty = bpy.data.objects.new("Socket", None)
empty.location = (0, 0, 1)
empty.parent = cam
sc.collection.objects.link(empty)
gp = bpy.data.grease_pencils.new("Stroke")
gp.layers.new("Lines").frames.new(1)
gpo = bpy.data.objects.new("Stroke", gp)
sc.collection.objects.link(gpo)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "nothing_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "nothing_b52.glb"), export_format="GLB", export_cameras=True, export_lights=True)

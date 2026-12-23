# Builds testdata/inst/scenes_<suffix>.blend, a file of four scenes saved showing Main, which is not first in bpy.data.scenes' order: Main, holding the mesh Shared with the material SharedMat and the empty MainOnly, with Backdrop as its background set; Alpha, at 30 frames per second, holding Shared too, the camera AlphaCam and the mesh Mover, whose location is keyed; Backdrop, holding the mesh Far; and Empty, holding nothing. scenes_<suffix>.glb is Blender's glTF export of it with its default settings and cameras on, as kiln writes cameras, which writes every scene as a glTF scene of its own, and whose scenes, nodes, shared meshes and channels kiln's are compared with.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_scenes_fixtures.py -- <testdata dir>/inst <suffix>
import bpy
import bmesh
import os
import sys

sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
main = bpy.context.scene
main.name = "Main"
main.render.fps = 24
main.frame_start, main.frame_end = 1, 5
alpha = bpy.data.scenes.new("Alpha")
alpha.render.fps = 30
alpha.frame_start, alpha.frame_end = 1, 6
backdrop = bpy.data.scenes.new("Backdrop")
bpy.data.scenes.new("Empty")
main.background_set = backdrop


def mesh(name, size):
    me = bpy.data.meshes.new(name + "Mesh")
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=size)
    bm.to_mesh(me)
    bm.free()
    return bpy.data.objects.new(name, me)


mat = bpy.data.materials.new("SharedMat")
mat.diffuse_color = (0.8, 0.2, 0.1, 1)
shared = mesh("Shared", 1)
shared.data.materials.append(mat)
shared.location, shared.rotation_euler = (1, 2, 3), (0.3, 0.2, 0.1)
main.collection.objects.link(shared)
alpha.collection.objects.link(shared)
only = bpy.data.objects.new("MainOnly", None)
only.location = (0, -2, 0)
main.collection.objects.link(only)
cam = bpy.data.objects.new("AlphaCam", bpy.data.cameras.new("AlphaCamData"))
cam.location = (0, -6, 2)
alpha.collection.objects.link(cam)
mover = mesh("Mover", 0.5)
alpha.collection.objects.link(mover)
for f, x in ((1, 0), (6, 3)):
    mover.location.x = x
    mover.keyframe_insert("location", index=0, frame=f)
mover.animation_data.action.name = "MoverAction"
far = mesh("Far", 2)
far.location = (0, 20, 0)
backdrop.collection.objects.link(far)

bpy.context.window.scene = main
os.makedirs(OUT, exist_ok=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "scenes_%s.glb" % SUFFIX), export_format="GLB", export_cameras=True)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "scenes_%s.blend" % SUFFIX), compress=True)

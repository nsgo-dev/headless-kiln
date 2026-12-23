# Builds testdata/inst/renderhidden_<suffix>.blend, objects and collections hidden in renders that Blender's glTF exporter still exports by default: Cutter, a bounds-drawn mesh hidden in renders; RParent, hidden in renders, with RChild, which is not; ViewportOff, disabled in viewports only; the collection WGTS, hidden in renders, holding WGT-a, WGT-b, Dual, which the shown collection Shown holds too, and Lone, which the hidden collection Hidden2 holds too, with the collection WGTSub under it, not hidden itself, holding WGT-c; and the collection EX, excluded from the view layer, holding EX1. renderhidden_<suffix>.glb is Blender's glTF export of it with its default settings, and renderhidden_<suffix>.json the objects its export with Renderable Objects on leaves out, which kiln's report is compared with.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_renderhidden_fixtures.py -- <testdata dir>/inst <suffix>
import bpy
import bmesh
import json
import os
import struct
import sys
import tempfile

sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def cube(name, col=None, loc=(0, 0, 0)):
    me = bpy.data.meshes.new(name + "Mesh")
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=1)
    bm.to_mesh(me)
    bm.free()
    ob = bpy.data.objects.new(name, me)
    (col or scene.collection).objects.link(ob)
    ob.location = loc
    return ob


def collection(name, parent=None):
    col = bpy.data.collections.new(name)
    (parent or scene.collection).children.link(col)
    return col


cube("Plain")
cutter = cube("Cutter", loc=(0.5, 0, 0))
cutter.display_type, cutter.hide_render = "BOUNDS", True
rparent = cube("RParent", loc=(3, 0, 0))
rparent.hide_render = True
cube("RChild", loc=(0, 0, 2)).parent = rparent
cube("ViewportOff", loc=(-3, 0, 0)).hide_viewport = True
wgts = collection("WGTS")
wgts.hide_render = True
shown = collection("Shown")
hidden2 = collection("Hidden2")
hidden2.hide_render = True
for i, name in enumerate(("WGT-a", "WGT-b", "Dual", "Lone")):
    cube(name, wgts, (i, 5, 0))
shown.objects.link(bpy.data.objects["Dual"])
hidden2.objects.link(bpy.data.objects["Lone"])
cube("WGT-c", collection("WGTSub", wgts), (5, 5, 0))
cube("EX1", collection("EX"), (0, -5, 0))
bpy.context.view_layer.layer_collection.children["EX"].exclude = True


def node_names(path):
    with open(path, "rb") as f:
        data = f.read()
    n = struct.unpack("<I", data[12:16])[0]
    return {node["name"] for node in json.loads(data[20:20 + n])["nodes"]}


os.makedirs(OUT, exist_ok=True)
glb = os.path.join(OUT, "renderhidden_%s.glb" % SUFFIX)
bpy.ops.export_scene.gltf(filepath=glb, export_format="GLB")
with tempfile.TemporaryDirectory() as tmp:
    renderable = os.path.join(tmp, "renderable.glb")
    bpy.ops.export_scene.gltf(filepath=renderable, export_format="GLB", use_renderable=True)
    left_out = sorted(node_names(glb) - node_names(renderable))
with open(os.path.join(OUT, "renderhidden_%s.json" % SUFFIX), "w") as f:
    json.dump({"blender": bpy.app.version_string, "unrenderable": left_out}, f, indent=1)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "renderhidden_%s.blend" % SUFFIX), compress=True)

# Builds testdata/modbase_b52.blend, meshes whose modifier properties the object's action keys to values other than the saved ones at frame 0, at frame 7 or both, and modbase_b52.json, each mesh's vertices in its object's space as Blender evaluates them at frame 0, where Blender's glTF exporter takes the scene, and at frame 7, where the file is saved. Beveled is a cube whose Bevel width is keyed 0.05 at frame 0, 0.01 at frame 2 and 0.3 at frame 12, keeping its vertex count; Stepped is a cube whose Bevel segments are keyed 1 at frames 0 and 12 and 3 at frames 5 and 9, changing it. Apex is a square pyramid whose Bevel of the square profile has its segments keyed 3 at frames 0 and 12 and 4 at frames 5 and 9, an even number, with which kiln does not evaluate the patch of its four-edged apex, so the frames that have it must be reported.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_modbase_fixtures.py -- <testdata dir>
import bpy
import bmesh
import json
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
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 12


def cube(name, x):
    """A unit cube object named name at x, its mesh also named name."""
    me = bpy.data.meshes.new(name)
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=1)
    bm.to_mesh(me)
    bm.free()
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


def keyed(o, prop, keys):
    """Gives o a Bevel modifier whose property prop is keyed to each (frame, value) of keys, the last value left as its saved one."""
    md = o.modifiers.new("Bevel", "BEVEL")
    for f, v in keys:
        setattr(md, prop, v)
        md.keyframe_insert(prop, frame=f)
    return md


def pyramid(name, x):
    """A square pyramid object named name at x, whose apex joins four faces."""
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 1), (1, 0, 0), (0, 1, 0), (-1, 0, 0), (0, -1, 0)], [], [(0, 1, 2), (0, 2, 3), (0, 3, 4), (0, 4, 1), (4, 3, 2, 1)])
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


objects = [cube("Beveled", 0), cube("Stepped", 3), pyramid("Apex", 6)]
keyed(objects[0], "width", [(0, 0.05), (2, 0.01), (12, 0.3)])
md = keyed(objects[1], "segments", [(0, 1), (5, 3), (9, 3), (12, 1)])
md.width = 0.1
md = keyed(objects[2], "segments", [(0, 3), (5, 4), (9, 4), (12, 3)])
md.width, md.profile = 0.1, 1

out = {}
for f in (0, 7):
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    out[str(f)] = {}
    for o in objects:
        me = o.evaluated_get(dg).to_mesh()
        out[str(f)][o.name] = [[round(c, 7) for c in v.co] for v in me.vertices]
        o.evaluated_get(dg).to_mesh_clear()
assert out["0"]["Beveled"] != out["7"]["Beveled"] and len(out["0"]["Stepped"]) != len(out["7"]["Stepped"]), out
scene.frame_set(7)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "modbase_b52.blend"), compress=True, relative_remap=False)
with open(os.path.join(OUT, "modbase_b52.json"), "w") as fp:
    json.dump(out, fp)

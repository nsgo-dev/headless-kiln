# Builds testdata/deform/visibility_<suffix>.blend, objects whose render visibility is keyed: Blink, hidden from frame 5 to 8 while its location is keyed, with a child Rider; Ghost, whose action keys its render visibility alone, hidden from frame 3, and its viewport visibility; and visibility_<suffix>.json, each frame's render visibility and location as Blender evaluates them, which kiln's clips are compared with.
#
#   timeout 120 Blender -b --factory-startup --python make_visibility_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import json
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.frame_start, scene.frame_end = 1, 12


def cube(name, loc, parent=None):
    bpy.ops.mesh.primitive_cube_add(size=1, location=loc)
    ob = bpy.context.object
    ob.name = name
    if parent:
        ob.parent = parent
    return ob


blink = cube("Blink", (0, 0, 0))
cube("Rider", (0, 0, 1.5), blink)
for frame, hide, x in ((1, False, 0), (5, True, 2), (9, False, 4), (12, False, 6)):
    blink.hide_render = hide
    blink.keyframe_insert("hide_render", frame=frame)
    blink.location.x = x
    blink.keyframe_insert("location", index=0, frame=frame)
ghost = cube("Ghost", (3, 0, 0))
for frame, hide in ((1, False), (3, True), (12, True)):
    ghost.hide_render = hide
    ghost.keyframe_insert("hide_render", frame=frame)
    ghost.hide_viewport = hide
    ghost.keyframe_insert("hide_viewport", frame=frame)
for ob in (blink, ghost):
    ob.animation_data.action.name = ob.name + "Action"

truth = {}
for f in range(1, 13):
    scene.frame_set(f)
    truth[str(f)] = {ob.name: {"hidden": ob.hide_render, "location": list(ob.location)} for ob in (blink, ghost)}
scene.frame_set(1)
blink.hide_render = ghost.hide_render = ghost.hide_viewport = False
os.makedirs(OUT, exist_ok=True)
bpy.data.libraries.write(os.path.join(OUT, "visibility_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)
with open(os.path.join(OUT, "visibility_%s.json" % SUFFIX), "w") as f:
    json.dump({"blender": bpy.app.version_string, "frames": truth}, f, indent=1)

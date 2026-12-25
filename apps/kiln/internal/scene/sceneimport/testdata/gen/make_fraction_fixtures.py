# Builds fraction_<suffix>.blend, whose actions start or end between frames, and fraction_<suffix>.glb, Blender's glTF export of it, which samples the whole frames from the start to the end of an action's range, both truncated toward zero: Late, keyed at 1.5 and 11.4; Early, at 0.6 and 3.5; Hold, CONSTANT keys at 1.5, 6, 11 and 15.5, two of them on whole frames; Before, at -2.5 and 3.5, which the exporter slides to start at zero; Once, one key at 4.5; Manual, whose manual frame range is 2.75 to 6.25; and the light Lamp, its power keyed at 1.5 and 4.4.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_fraction_fixtures.py -- <blend testdata dir>/deform/actions <suffix>
import os
import sys

import bpy

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

OUT, SUFFIX = sys.argv[sys.argv.index("--") + 1:][:2]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 16


def play(idb, name, path, index, keys, id_type="OBJECT", interp="LINEAR"):
    """Gives idb an action of its own keying path at the frames of keys, not rounded to whole ones."""
    act = bpy.data.actions.new(name)
    slot = act.slots.new(id_type, name)
    bag = act.layers.new("Layer").strips.new(type="KEYFRAME").channelbag(slot, ensure=True)
    fc = bag.fcurves.new(path, index=index)
    for f, v in keys:
        fc.keyframe_points.insert(f, v).interpolation = interp
    fc.update()
    ad = idb.animation_data_create()
    ad.action, ad.action_slot = act, slot
    return act


def tri(name, x, keys, **kw):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
    ob = bpy.data.objects.new(name, me)
    ob.location.x = x
    scene.collection.objects.link(ob)
    return play(ob, name, "location", 2, keys, **kw)


tri("Late", 0, [(1.5, 0), (11.4, 3)])
tri("Early", 2, [(0.6, 0), (3.5, 3)])
tri("Hold", 4, [(1.5, 0), (6, 1), (11, 2), (15.5, 3)], interp="CONSTANT")
tri("Before", 6, [(-2.5, 0), (3.5, 3)])
tri("Once", 8, [(4.5, 2)])
manual = tri("Manual", 10, [(1, 0), (9, 4)])
manual.use_frame_range, manual.frame_start, manual.frame_end = True, 2.75, 6.25
lamp = bpy.data.objects.new("Lamp", bpy.data.lights.new("Lamp", "POINT"))
scene.collection.objects.link(lamp)
play(lamp.data, "LampPower", "energy", 0, [(1.5, 100), (4.4, 400)], id_type="LIGHT")

path = os.path.join(OUT, "fraction_" + SUFFIX)
bpy.ops.wm.save_as_mainfile(filepath=path + ".blend", compress=True)
bpy.ops.export_scene.gltf(filepath=path + ".glb", export_format="GLB", export_lights=True, export_pointer_animation=True)

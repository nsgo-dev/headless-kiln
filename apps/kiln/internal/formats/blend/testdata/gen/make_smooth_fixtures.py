# Builds testdata/deform/actions/smooth_<suffix>.blend, an empty whose custom properties are keyed by curves shaped by the Smooth (Gaussian) F-curve modifier: alone with its default settings and others, at partial influence, in a frame range blended in and out, over CONSTANT keys and baked samples, before a generator, a built-in function and a stepped modifier, muted over a stepped one, and after another modifier, where it does nothing, as a Cycles modifier after another does. smooth_<suffix>.json records what Blender evaluates each curve at.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_smooth_fixtures.py -- <testdata dir>/deform/actions <suffix>
import bpy
import json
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

FRAMES = [round(-6 + 0.35 * i, 6) for i in range(81)]
KEYS = ((0, 0), (3, 2.5), (5, 1), (8, 2), (10, -1), (13, 0.5))

ob = bpy.data.objects.new("Smoothed", None)
scene.collection.objects.link(ob)
ob.animation_data_create()
act = bpy.data.actions.new("Smoothed")
ob.animation_data.action = act


def curve(name, mods, keys=KEYS, interp=None, bake=False):
    """Keys custom property name over keys and adds mods, (type, settings) pairs, top first."""
    ob[name] = 0.0
    for f, v in keys:
        ob[name] = v
        ob.keyframe_insert('["%s"]' % name, frame=f)
    bag = act.layers[0].strips[0].channelbags[0]
    fc = bag.fcurves.find('["%s"]' % name)
    if interp:
        for k in fc.keyframe_points:
            k.interpolation = interp
    if bake:
        fc.convert_to_samples(keys[0][0], keys[-1][0])
    for kind, settings in mods:
        m = fc.modifiers.new(kind)
        for attr, value in settings.items():
            if attr == "coefficients":
                for i, c in enumerate(value):
                    m.coefficients[i] = c
            else:
                setattr(m, attr, value)
    return fc


curve("default", [("SMOOTH", {})])
curve("narrow", [("SMOOTH", {"sigma": 1, "filter_width": 1})])
curve("wide", [("SMOOTH", {"sigma": 2, "filter_width": 4})])
curve("sharp", [("SMOOTH", {"sigma": 0.5, "filter_width": 3})])
curve("influence", [("SMOOTH", {"sigma": 1, "filter_width": 2, "use_influence": True, "influence": 0.4})])
curve("range", [("SMOOTH", {"sigma": 1, "filter_width": 2, "use_restricted_range": True, "frame_start": 2, "frame_end": 11, "blend_in": 3, "blend_out": 2})])
curve("constant", [("SMOOTH", {"sigma": 0.6, "filter_width": 3})], interp="CONSTANT")
curve("samples", [("SMOOTH", {"sigma": 0.8, "filter_width": 2})], bake=True)
curve("then_gen", [("SMOOTH", {"sigma": 1, "filter_width": 2}), ("GENERATOR", {"use_additive": True, "poly_order": 1, "coefficients": (0, 0.1)})])
curve("then_fn", [("SMOOTH", {"sigma": 1, "filter_width": 2}), ("FNGENERATOR", {"use_additive": True, "amplitude": 0.3, "phase_multiplier": 0.7})])
curve("then_stepped", [("SMOOTH", {"sigma": 1, "filter_width": 2}), ("STEPPED", {"frame_step": 2.5})])
curve("muted_then_stepped", [("SMOOTH", {"sigma": 1, "filter_width": 2, "mute": True}), ("STEPPED", {"frame_step": 2.5})])
curve("after_gen", [("GENERATOR", {"use_additive": True, "poly_order": 1, "coefficients": (0, 0.1)}), ("SMOOTH", {"sigma": 1, "filter_width": 2})])
curve("after_muted", [("GENERATOR", {"mute": True}), ("SMOOTH", {"sigma": 1, "filter_width": 2})])
curve("cycles_after_fn", [("FNGENERATOR", {"use_additive": True, "amplitude": 0.3}), ("CYCLES", {})])
curve("cycles_after_smooth", [("SMOOTH", {"sigma": 1, "filter_width": 2}), ("CYCLES", {})])

os.makedirs(OUT, exist_ok=True)
bag = act.layers[0].strips[0].channelbags[0]
truth = {
    "blender": bpy.app.version_string,
    "frames": FRAMES,
    "curves": {fc.data_path: [round(fc.evaluate(f), 6) for f in FRAMES] for fc in bag.fcurves},
}
with open(os.path.join(OUT, "smooth_%s.json" % SUFFIX), "w") as f:
    json.dump(truth, f, indent=1, sort_keys=True)
    f.write("\n")
bpy.data.libraries.write(os.path.join(OUT, "smooth_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=True)

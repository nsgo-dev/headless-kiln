# Builds testdata/deform/nlablend_<suffix>.blend, objects, an armature and shape keys animated through NLA strips and active actions that blend at partial influence and by every blend mode (replace, add, subtract, multiply and combine, over locations, scales, Euler, quaternion and axis-angle rotations, delta transforms and custom properties), strips that blend in and out, animate their influence or their time, and leave gaps where nothing plays; saved on frame 9. nlablend_<suffix>.json records, at each of FRAMES, every animated value Blender evaluates, and each object's and pose bone's world matrix, rows first, on the saved frame.
#
#   timeout 120 Blender -b --factory-startup --python make_nlablend_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import json
import math
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
FRAMES = [-4, 0, 2, 5, 7, 9, 12, 14, 17, 21, 26]


def channelbag(act):
    return act.layers[0].strips[0].channelbag(act.slots[0])


def action(name, keys, id_type="OBJECT"):
    # keys maps (data path, index) to the values at frames 0 and 10, keyed linearly; the curves extrapolate constantly.
    act = bpy.data.actions.new(name)
    slot = act.slots.new(id_type, name)
    layer = act.layers.new("Layer")
    strip = layer.strips.new(type="KEYFRAME")
    bag = strip.channelbag(slot, ensure=True)
    for (path, index), (a, b) in keys.items():
        fc = bag.fcurves.new(path, index=index)
        for frame, v in ((0, a), (10, b)):
            kp = fc.keyframe_points.insert(frame, v)
            kp.interpolation = "LINEAR"
        fc.update()
    return act


def strip_influence(st, keys):
    # Influence set by hand: keys lists (frame, influence), a constant one when it has one key.
    st.use_animated_influence = True
    fc = st.fcurves.find("influence")
    for frame, v in keys:
        fc.keyframe_points.insert(frame, v)
    fc.update()


def animated(ob, layers, active=None, rotmode="XYZ"):
    # layers lists (action, blend type, influence or None, strip settings or None, start frame), bottom track first; active is (action, blend type, influence) on top.
    if rotmode:
        ob.rotation_mode = rotmode
    ad = ob.animation_data_create()
    for act, blend, influence, settings, start in layers:
        tr = ad.nla_tracks.new()
        st = tr.strips.new(act.name, start, act)
        st.action_slot = act.slots[0]
        st.blend_type = blend
        for k, v in (settings or {}).items():
            setattr(st, k, v)
        if influence is not None:
            strip_influence(st, [(0, influence)])
    if active:
        act, blend, influence = active
        ad.action = act
        ad.action_slot = act.slots[0]
        ad.action_blend_type, ad.action_influence = blend, influence
    return ob


def empty(name, loc):
    ob = bpy.data.objects.new(name, None)
    scene.collection.objects.link(ob)
    ob["p"] = 0.0
    # The stored transform differs from every channel's default, so the default a channel blends from shows.
    ob.location, ob.scale = loc, (1.5, 1.5, 1.5)
    ob.delta_location = (0.25, 0, 0)
    return ob


def build():
    A = action("A", {("location", 0): (0, 2), ("location", 1): (1, -1), ("scale", 0): (1, 2), ("scale", 2): (2, 0.5), ("rotation_euler", 2): (0, 1), ('["p"]', 0): (1, 3), ("delta_location", 0): (0, 1), ("delta_scale", 1): (1, 2)})
    B = action("B", {("location", 0): (3, 1), ("location", 2): (0, 2), ("scale", 0): (2, 3), ("rotation_euler", 0): (0.2, 0.2), ("rotation_euler", 2): (0.5, -0.5), ('["p"]', 0): (2, 0), ("delta_location", 0): (1, 2), ("delta_scale", 1): (3, 1.5)})
    q = lambda a, axis: (math.cos(a / 2), *[math.sin(a / 2) * c for c in axis])
    Q1 = action("Q1", {("rotation_quaternion", i): (q(0.6, (0, 0, 1))[i], q(1.2, (0, 0.6, 0.8))[i]) for i in range(4)})
    Q2 = action("Q2", {("rotation_quaternion", 0): (q(1.0, (1, 0, 0))[0], q(0.4, (1, 0, 0))[0]), ("rotation_quaternion", 1): (q(1.0, (1, 0, 0))[1], q(0.4, (1, 0, 0))[1])})
    X1 = action("X1", {("rotation_axis_angle", 0): (0.6, 1.4), ("rotation_axis_angle", 3): (1, 1)})
    X2 = action("X2", {("rotation_axis_angle", 0): (1.0, 0.2), ("rotation_axis_angle", 1): (1, 0.5), ("rotation_axis_angle", 3): (0, 0.3)})

    def row(i):
        return (3 * (i % 6), 3 * (i // 6), 0)

    cases = [
        ("Replace", [(A, "REPLACE", 0.5, None, 0)], None, "XYZ"),
        ("Add", [(A, "REPLACE", None, None, 0), (B, "ADD", 0.5, None, 0)], None, "XYZ"),
        ("Subtract", [(A, "REPLACE", None, None, 0), (B, "SUBTRACT", 0.5, None, 0)], None, "XYZ"),
        ("Multiply", [(A, "REPLACE", None, None, 0), (B, "MULTIPLY", 0.5, None, 0)], None, "XYZ"),
        ("Combine", [(A, "REPLACE", None, None, 0), (B, "COMBINE", 0.5, None, 0)], None, "XYZ"),
        ("CombineAlone", [(B, "COMBINE", 0.7, None, 0)], None, "XYZ"),
        ("MultiplyAlone", [(B, "MULTIPLY", 0.5, None, 0)], None, "XYZ"),
        ("QuatReplace", [(Q1, "REPLACE", None, None, 0), (Q2, "REPLACE", 0.4, None, 0)], None, "QUATERNION"),
        ("QuatCombine", [(Q1, "REPLACE", None, None, 0), (Q2, "COMBINE", 0.6, None, 0)], None, "QUATERNION"),
        ("AxisCombine", [(X1, "REPLACE", None, None, 0), (X2, "COMBINE", 0.5, None, 0)], None, "AXIS_ANGLE"),
        ("BlendInOut", [(A, "REPLACE", None, {"blend_in": 3, "blend_out": 2}, 5), (B, "ADD", None, {"blend_in": 2, "extrapolation": "HOLD_FORWARD"}, 8)], None, "XYZ"),
        ("AnimInfluence", [(A, "REPLACE", None, {"blend_in": 4}, 0)], None, "XYZ"),
        ("AnimTime", [(A, "REPLACE", None, None, 0)], None, "XYZ"),
        ("Gap", [(A, "REPLACE", None, {"extrapolation": "NOTHING"}, 0), (B, "REPLACE", None, {"extrapolation": "NOTHING"}, 15)], None, "XYZ"),
        ("ActiveAdd", [(A, "REPLACE", None, None, 0)], (B, "ADD", 0.5), "XYZ"),
        ("ActiveCombine", [(A, "REPLACE", None, None, 0)], (B, "COMBINE", 0.6), "XYZ"),
        ("ActiveReplace", [], (B, "REPLACE", 0.3), "XYZ"),
        ("PropDefault", [(A, "ADD", 0.5, None, 0)], None, "XYZ"),
    ]
    for i, (name, layers, active, rotmode) in enumerate(cases):
        ob = animated(empty(name, row(i)), layers, active, rotmode)
    obs = bpy.data.objects
    # A strip 0 to 10 cut to 0 to 5, so the gap from 5 to 15 has nothing playing.
    obs["Gap"].animation_data.nla_tracks[0].strips[0].frame_end_ui = 5
    strip_influence(obs["AnimInfluence"].animation_data.nla_tracks[0].strips[0], [(0, 0.2), (20, 1.0)])
    st = obs["AnimTime"].animation_data.nla_tracks[0].strips[0]
    st.use_animated_time = True
    fc = st.fcurves.find("strip_time")
    for frame, v in ((0, 2), (20, 12)):
        fc.keyframe_points.insert(frame, v)
    for k in fc.keyframe_points:
        k.interpolation = "LINEAR"
    fc.update()
    pd = obs["PropDefault"]
    pd.id_properties_ui("p").update(default=7.0)

    # An armature whose bones blend: a replace track under a combine track at partial influence.
    arm = bpy.data.armatures.new("RigData")
    rig = bpy.data.objects.new("Rig", arm)
    scene.collection.objects.link(rig)
    rig.location = (0, 9, 0)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    root = arm.edit_bones.new("Root")
    root.head, root.tail = (0, 0, 0), (0, 0, 1)
    tip = arm.edit_bones.new("Tip")
    tip.head, tip.tail, tip.parent = (0, 0, 1), (0, 0.3, 2), root
    bpy.ops.object.mode_set(mode="OBJECT")
    rig.pose.bones["Tip"].location = (0.1, 0, 0)

    def bones(name, keys):
        return action(name, {('pose.bones["%s"].%s' % (b, prop), i): v for (b, prop, i), v in keys.items()})

    BA = bones("BoneA", {**{("Root", "rotation_quaternion", i): (q(0.5, (1, 0, 0))[i], q(1.0, (0, 1, 0))[i]) for i in range(4)}, ("Tip", "location", 1): (0, 0.5), ("Tip", "scale", 0): (1, 2)})
    BB = bones("BoneB", {**{("Root", "rotation_quaternion", i): (q(0.8, (0, 0, 1))[i], q(0.3, (0, 0, 1))[i]) for i in range(4)}, ("Tip", "location", 1): (1, 0), ("Tip", "scale", 0): (3, 1)})
    animated(rig, [(BA, "REPLACE", None, None, 0), (BB, "COMBINE", 0.5, None, 0)], rotmode="XYZ")

    # Shape keys whose values blend: a replace track at partial influence under an adding one.
    me = bpy.data.meshes.new("KeysMesh")
    me.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
    kob = bpy.data.objects.new("Keys", me)
    scene.collection.objects.link(kob)
    kob.location = (6, 9, 0)
    kob.shape_key_add(name="Basis")
    for n in ("K1", "K2"):
        k = kob.shape_key_add(name=n, from_mix=False)
        k.data[2].co.z += 1 if n == "K1" else -0.5
    KA = action("KeysA", {('key_blocks["K1"].value', 0): (0, 1), ('key_blocks["K2"].value', 0): (0.5, 0.2)}, "KEY")
    KB = action("KeysB", {('key_blocks["K1"].value', 0): (0.2, 0.4), ('key_blocks["K2"].value', 0): (0.3, 0.1)}, "KEY")
    animated(me.shape_keys, [(KA, "REPLACE", 0.4, None, 0), (KB, "ADD", 0.5, None, 0)], rotmode=None)


def values(ob):
    out = {"loc": list(ob.location), "scale": list(ob.scale), "dloc": list(ob.delta_location), "dscale": list(ob.delta_scale), "p": ob["p"] if "p" in ob else 0}
    out["rot"] = list(ob.rotation_quaternion if ob.rotation_mode == "QUATERNION" else ob.rotation_axis_angle if ob.rotation_mode == "AXIS_ANGLE" else ob.rotation_euler)
    if ob.type == "ARMATURE":
        out["bones"] = {b.name: {"loc": list(b.location), "quat": list(b.rotation_quaternion), "scale": list(b.scale)} for b in ob.pose.bones}
    if ob.type == "MESH" and ob.data.shape_keys:
        out["keys"] = {k.name: k.value for k in ob.data.shape_keys.key_blocks[1:]}
    return {k: [round(x, 6) + 0.0 for x in v] if isinstance(v, list) else v for k, v in out.items()}


build()
frames = {}
for f in FRAMES:
    scene.frame_set(f)
    frames[str(f)] = {ob.name: values(ob) for ob in scene.objects}
scene.frame_set(9)
bpy.context.view_layer.update()
flat = lambda m: [round(x, 6) + 0.0 for row in m for x in row]
truth = {"blender": bpy.app.version_string, "frame": scene.frame_current, "frames": frames, "world": {ob.name: flat(ob.matrix_world) for ob in scene.objects}, "bones": {b.name: flat(bpy.data.objects["Rig"].matrix_world @ b.matrix) for b in bpy.data.objects["Rig"].pose.bones}}
os.makedirs(OUT, exist_ok=True)
bpy.data.libraries.write(os.path.join(OUT, "nlablend_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)
with open(os.path.join(OUT, "nlablend_%s.json" % SUFFIX), "w") as f:
    json.dump(truth, f, separators=(",", ":"))
    f.write("\n")

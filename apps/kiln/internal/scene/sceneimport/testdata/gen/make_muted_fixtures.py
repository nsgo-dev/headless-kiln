# Builds two fixtures of muted F-curves and drivers, which Blender skips, leaving the property its saved value, or a pose bone's its rest value where the exporter plays an action.
#
# muted_<suffix>.blend and muted_<suffix>.glb, Blender's glTF export of it, over frames 1 to 9: Chan, whose Y location is muted; Whole, whose whole location is muted under a keyed rotation; AllMuted, whose every curve is muted; Mix, whose X scale is CONSTANT beside a muted LINEAR Y scale; Long, whose muted curve is the action's longest; Shaped, one of whose two shape keys is muted; and the armature Rig, whose B0, posed by hand, has one location channel muted and B1 its whole rotation. Rig plays its action from an NLA track, as the exporter resets the pose only when it sets an action, and so not for the active action of an armature with no other.
#
# mutedeval_<suffix>.blend and mutedeval_<suffix>.json, the location, rotation and scale Blender evaluates each object, and pose bone, at in FRAMES: an NLA strip whose muted influence curve or muted time curve leaves the values set by hand, strips and an active action with muted channels, a quaternion one of whose four curves is muted among them, muted drivers of an animated and of a still property beside unmuted ones, and an Action constraint whose action has a muted channel.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_muted_fixtures.py -- <blend testdata dir>/deform/actions <suffix>
import json
import os
import sys

import bpy

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

OUT, SUFFIX = sys.argv[sys.argv.index("--") + 1:][:2]
FRAMES = [0, 1, 3, 5, 8, 12]


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.preferences.filepaths.save_version = 0
    sc = bpy.context.scene
    sc.render.fps = 24
    sc.frame_start, sc.frame_end = 1, 9
    return sc


def link(ob):
    bpy.context.scene.collection.objects.link(ob)
    return ob


def tri(name, x):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
    ob = link(bpy.data.objects.new(name, me))
    ob.location = (x, 0.5, 0.25)
    return ob


def armature(name, bones, x):
    arm = bpy.data.armatures.new(name)
    ob = link(bpy.data.objects.new(name, arm))
    ob.location.x = x
    bpy.context.view_layer.objects.active = ob
    bpy.ops.object.mode_set(mode="EDIT")
    for i, n in enumerate(bones):
        b = arm.edit_bones.new(n)
        b.head, b.tail = (i, 0, 0), (i, 0, 1)
    bpy.ops.object.mode_set(mode="OBJECT")
    return ob


def action(name, curves, id_type="OBJECT"):
    """An action with one slot: curves lists (path, index, keys, muted[, interpolation])."""
    act = bpy.data.actions.new(name)
    slot = act.slots.new(id_type, name)
    bag = act.layers.new("Layer").strips.new(type="KEYFRAME").channelbag(slot, ensure=True)
    for path, index, keys, mute, *interp in curves:
        fc = bag.fcurves.new(path, index=index)
        for f, v in keys:
            fc.keyframe_points.insert(f, v).interpolation = interp[0] if interp else "LINEAR"
        fc.update()
        fc.mute = mute
    return act


def play(idb, act):
    ad = idb.animation_data_create()
    ad.action = act
    ad.action_slot = act.slots[0]


def clips():
    reset()
    ramp = [(1, 0), (9, 2)]
    play(tri("Chan", 0), action("Chan", [("location", 0, ramp, False), ("location", 1, ramp, True), ("location", 2, ramp, False)]))
    play(tri("Whole", 3), action("Whole", [("location", i, ramp, True) for i in range(3)] + [("rotation_euler", 2, ramp, False)]))
    play(tri("AllMuted", 6), action("AllMuted", [("location", 0, ramp, True), ("scale", 1, ramp, True)]))
    play(tri("Mix", 9), action("Mix", [("scale", 0, [(1, 1), (4, 2), (9, 3)], False, "CONSTANT"), ("scale", 1, [(1, 1), (9, 3)], True)]))
    play(tri("Long", 12), action("Long", [("location", 0, [(2, 12), (5, 14)], False), ("location", 1, ramp, True)]))
    shaped = tri("Shaped", 15)
    shaped.shape_key_add(name="Basis")
    for i, n in enumerate(("Up", "Side")):
        k = shaped.shape_key_add(name=n, from_mix=False)
        k.data[i].co.z += 1
    shaped.data.shape_keys.key_blocks["Side"].value = 0.25
    play(shaped.data.shape_keys, action("Shapes", [('key_blocks["Up"].value', 0, [(1, 0), (9, 1)], False), ('key_blocks["Side"].value', 0, [(1, 0), (9, 1)], True)], "KEY"))
    rig = armature("Rig", ["B0", "B1"], 18)
    strip(rig, action("RigMove", [('pose.bones["B0"].location', i, ramp, i == 1) for i in range(3)] + [('pose.bones["B1"].rotation_quaternion', i, [(1, (1, 0, 0, 0)[i]), (9, (0.8, 0.6, 0, 0)[i])], True) for i in range(4)]))
    rig.pose.bones["B0"].location = (0, 0.75, 0)
    path = os.path.join(OUT, "muted_" + SUFFIX)
    bpy.ops.wm.save_as_mainfile(filepath=path + ".blend", compress=True)
    bpy.ops.export_scene.gltf(filepath=path + ".glb", export_format="GLB")


def strip(ob, act, mode="REPLACE", **settings):
    tr = ob.animation_data_create().nla_tracks.new()
    st = tr.strips.new(act.name, 1, act)
    st.action_slot = act.slots[0]
    st.blend_type = mode
    for k, v in settings.items():
        setattr(st, k, v)
    return st


def strip_curve(st, path, keys, mute):
    fc = st.fcurves.find(path)
    for f, v in keys:
        fc.keyframe_points.insert(f, v).interpolation = "LINEAR"
    fc.update()
    fc.mute = mute


def evaluated():
    sc = reset()
    ramp = [(1, 1), (9, 3)]
    full = action("Full", [("location", i, ramp, False) for i in range(3)] + [("scale", 0, ramp, False)])
    part = action("Part", [("location", 0, ramp, False), ("location", 1, ramp, True), ("scale", 0, ramp, True)])
    quat = action("Quat", [("rotation_quaternion", i, [(1, (1, 0, 0, 0)[i]), (9, (0.6, 0.48, 0.64, 0)[i])], i == 2) for i in range(4)])
    for name, mute in (("InfluenceMuted", True), ("InfluenceKeyed", False)):
        st = strip(tri(name, 5), full, use_animated_influence=True)
        st.influence = 0.3
        strip_curve(st, "influence", [(1, 1), (9, 0.5)], mute)
    for name, mute in (("TimeMuted", True), ("TimeKeyed", False)):
        st = strip(tri(name, 5), full, use_animated_time=True)
        st.strip_time = 4
        strip_curve(st, "strip_time", [(1, 1), (9, 5)], mute)
    strip(tri("StripPart", 5), part)
    ob = tri("StripOver", 5)
    strip(ob, full)
    strip(ob, part, "ADD")
    ob = tri("ActiveOver", 5)
    strip(ob, full)
    play(ob, part)
    play(tri("ActivePart", 5), part)
    for name in ("QuatActive", "QuatStrip"):
        ob = tri(name, 5)
        ob.rotation_mode = "QUATERNION"
        ob.rotation_quaternion = (0.8, 0, 0.6, 0)
        if name == "QuatStrip":
            strip(ob, quat)
        else:
            play(ob, quat)
    ob = tri("Driven", 5)
    play(ob, full)
    for path, i, mute in (("location", 0, True), ("location", 1, False), ("scale", 1, True), ("scale", 2, False)):
        fc = ob.driver_add(path, i)
        fc.driver.type = "SCRIPTED"
        fc.driver.expression = "7 + 0"
        fc.mute = mute
    rig = armature("Rig", ["B0", "B1"], 5)
    play(rig, action("Bones", [('pose.bones["B0"].location', i, ramp, i == 1) for i in range(3)]))
    rig.pose.bones["B0"].location = (0, 0.75, 0)
    fc = rig.pose.bones["B1"].driver_add("location", 0)
    fc.driver.type, fc.driver.expression, fc.mute = "SCRIPTED", "7 + 0", True
    con = tri("Constrained", 5).constraints.new("ACTION")
    con.use_eval_time, con.eval_time = True, 0.5
    con.action, con.frame_start, con.frame_end = part, 1, 9
    con.action_slot = part.slots[0]
    con.mix_mode = "REPLACE" if "REPLACE" in con.bl_rna.properties["mix_mode"].enum_items else con.mix_mode
    out = {}
    for f in FRAMES:
        sc.frame_set(f)
        dg = bpy.context.evaluated_depsgraph_get()
        vals = out[str(f)] = {}
        for ob in sc.objects:
            e = ob.evaluated_get(dg)
            rot = e.rotation_quaternion if e.rotation_mode == "QUATERNION" else e.rotation_euler
            vals[ob.name] = {"loc": list(e.location), "rot": list(rot), "scale": list(e.scale), "world": [x for c in e.matrix_world.transposed() for x in c]}
            if ob.type == "ARMATURE":
                vals[ob.name]["bones"] = {b.name: list(b.location) for b in e.pose.bones}
    sc.frame_set(1)
    path = os.path.join(OUT, "mutedeval_" + SUFFIX)
    bpy.ops.wm.save_as_mainfile(filepath=path + ".blend", compress=True)
    with open(path + ".json", "w") as f:
        json.dump(out, f, indent=None, separators=(",", ":"))
        f.write("\n")


clips()
evaluated()

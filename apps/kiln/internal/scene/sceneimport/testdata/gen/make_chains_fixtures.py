# Builds chains_<suffix>.blend, over frames 1 to 6 and saved on frame 4, whose constraints pose bones and objects beside the ones that carry them or that an action animates: Leg, a two-bone leg whose shin carries an IK constraint to a bone of the same armature, with a foot below it that does not inherit scale and a toe that inherits no rotation; PoleLeg, a leg whose IK pole target alone, an empty, is animated; Tail, five bones along a curve by the Spline IK of the last, the armature animated; Car, animated, with Seat its child, Cam, which tracks Seat, Relay, which copies Car, Chained, which copies Relay, and Gimbal, its child, held level in world space; Hand, a child of Car whose IK target is a bone of its own and which so keeps its pose; Spaced, whose Limit Location reads the custom space of Car; Follow, whose Copy Location's influence follows its animated target by a driver; and Unbaked, the same with a target nothing animates, its driver following Car. Car also holds the actions Drive, which it plays, and Park, on an NLA track, whose one place differs from everywhere Drive takes it.
#
# chains_<suffix>.json records, for each play, the clips it plays and each object's world matrix and each bone's, rows first, at each frame, with Car playing Drive or Park.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_chains_fixtures.py -- <blend testdata dir>/deform/actions <suffix>
import json
import os
import sys

import bpy

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

blendscrub.install()

OUT, SUFFIX = sys.argv[sys.argv.index("--") + 1:][:2]
FRAMES = range(1, 7)
SAVED = 4

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
bpy.context.preferences.edit.keyframe_new_interpolation_type = "LINEAR"
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = FRAMES[0], FRAMES[-1]


def link(ob, loc=(0, 0, 0), parent=None):
    scene.collection.objects.link(ob)
    ob.location, ob.parent = loc, parent
    return ob


def empty(name, loc=(0, 0, 0), parent=None):
    return link(bpy.data.objects.new(name, None), loc, parent)


def keys(idb, action, path, values, target=None):
    """Keys path of target, idb itself or a bone of it, over the frames in the action named action."""
    ad = idb.animation_data_create()
    if ad.action is None or ad.action.name != action:
        ad.action = bpy.data.actions.new(action)
    target = target or idb
    for i, v in enumerate(values):
        setattr(target, path, v)
        f = FRAMES[0] + (FRAMES[-1] - FRAMES[0]) * i / (len(values) - 1)
        assert target.keyframe_insert(path, frame=round(f))


def armature(name, bones, loc, parent=None):
    """bones lists (name, head, tail, parent), the names without the armature's, which they start with in the file."""
    arm = bpy.data.armatures.new(name)
    ob = link(bpy.data.objects.new(name, arm), loc, parent)
    bpy.context.view_layer.objects.active = ob
    bpy.ops.object.mode_set(mode="EDIT")
    for n, head, tail, up in bones:
        b = arm.edit_bones.new(name + "_" + n)
        b.head, b.tail = head, tail
        if up:
            b.parent = arm.edit_bones[name + "_" + up]
    bpy.ops.object.mode_set(mode="OBJECT")
    return ob


LEG = [("thigh", (0, 0, 1), (0, -0.05, 0.5), None), ("shin", (0, -0.05, 0.5), (0, 0, 0), "thigh")]


def constrain(owner, typ, **props):
    c = owner.constraints.new(typ)
    for k, v in props.items():
        setattr(c, k, v)
    return c


leg = armature("Leg", LEG + [("foot", (0, 0, 0), (0, -0.2, 0), "shin"), ("toe", (0, -0.2, 0), (0, -0.3, 0), "foot"), ("ik", (0, 0, 0), (0, 0.2, 0), None)], (0, 0, 0))
leg.data.bones["Leg_foot"].inherit_scale = "NONE"
leg.data.bones["Leg_toe"].use_inherit_rotation = False
constrain(leg.pose.bones["Leg_shin"], "IK", target=leg, subtarget="Leg_ik", chain_count=2)
keys(leg, "Step", "location", [(0, 0, 0), (0, 0.3, 0.4), (0, -0.3, 0.1)], leg.pose.bones["Leg_ik"])

pole_leg = armature("PoleLeg", LEG, (2, 0, 0))
goal, pole = empty("Goal", (2, 0.2, 0.3)), empty("Pole", (2, -2, 0.5))
constrain(pole_leg.pose.bones["PoleLeg_shin"], "IK", target=goal, pole_target=pole, chain_count=2)
keys(pole, "Swing", "location", [(2, -2, 0.5), (4, 0, 0.5)])

tail = armature("Tail", [("t%d" % i, (0, i * 0.2, 0), (0, i * 0.2 + 0.2, 0), "t%d" % (i - 1) if i else None) for i in range(5)], (4, 0, 0))
cu = bpy.data.curves.new("Path", "CURVE")
cu.dimensions = "3D"
sp = cu.splines.new("BEZIER")
sp.bezier_points.add(3)
for i, p in enumerate(sp.bezier_points):
    p.co = (4 + 0.1 * i * (-1) ** i, i / 2.5, 0.05 * i)
    p.handle_left_type = p.handle_right_type = "AUTO"
path = link(bpy.data.objects.new("Path", cu))
constrain(tail.pose.bones["Tail_t4"], "SPLINE_IK", target=path, chain_count=5, y_scale_mode="NONE", xz_scale_mode="NONE")
keys(tail, "Wag", "rotation_euler", [(0, 0, 0), (0.3, 0.2, 0.5)])

car = empty("Car")
keys(car, "Park", "location", [(9, 3, 1), (9, 3, 1)])
keys(car, "Park", "rotation_euler", [(0, 0.1, 1), (0, 0.1, 1)])
park, park_slot = car.animation_data.action, car.animation_data.action_slot
keys(car, "Drive", "location", [(0, 0, 0), (4, 2, 0)])
keys(car, "Drive", "rotation_euler", [(0, 0, 0), (0, 0.4, 1.2)])
drive, drive_slot = car.animation_data.action, car.animation_data.action_slot
track = car.animation_data.nla_tracks.new()
strip = track.strips.new("Park", 1, park)
strip.action_slot = park_slot
track.mute = True
seat = empty("Seat", (0, 0.5, 0.5), car)
constrain(empty("Cam", (0, -5, 2)), "TRACK_TO", target=seat, track_axis="TRACK_NEGATIVE_Z", up_axis="UP_Y")
relay = empty("Relay", (1, 0, 1))
constrain(relay, "COPY_LOCATION", target=car)
constrain(empty("Chained", (0, 3, 0)), "COPY_LOCATION", target=relay)
constrain(empty("Gimbal", (0, 0, 1), car), "LIMIT_ROTATION", use_limit_x=True, use_limit_y=True, use_limit_z=True)
constrain(empty("Spaced", (1, 1, 1)), "LIMIT_LOCATION", owner_space="CUSTOM", space_object=car, use_max_x=True, max_x=0.5, use_min_y=True, min_y=0.25)
hand = armature("Hand", LEG + [("ik", (0, 0.2, 0.3), (0, 0.4, 0.3), None)], (0, 1, 0), car)
constrain(hand.pose.bones["Hand_shin"], "IK", target=hand, subtarget="Hand_ik", chain_count=2)

beacon, still = empty("Beacon", (0, 0, 2)), empty("Still", (1, 2, 3))
keys(beacon, "Glow", "location", [(0, 0, 2), (1, 2, 3)])
for name, target, read in (("Follow", beacon, beacon), ("Unbaked", still, car)):
    ob = empty(name, (4, 0, 0))
    d = constrain(ob, "COPY_LOCATION", target=target).driver_add("influence").driver
    d.type = "AVERAGE"
    v = d.variables.new()
    v.type = "TRANSFORMS"
    v.targets[0].id, v.targets[0].transform_type = read, "LOC_X"


def record():
    out = {}
    for f in FRAMES:
        scene.frame_set(f)
        dg = bpy.context.evaluated_depsgraph_get()
        out[str(f)] = {}
        for ob in scene.objects:
            e = ob.evaluated_get(dg)
            rec = out[str(f)][ob.name] = {"world": [round(x, 6) for r in e.matrix_world for x in r]}
            if ob.type == "ARMATURE":
                rec["bones"] = {p.name: [round(x, 6) for r in e.matrix_world @ p.matrix for x in r] for p in e.pose.bones}
    return out


CLIPS = ["Step", "Swing", "Wag", "Glow"]
plays = [{"clips": CLIPS + ["Drive"], "frames": record()}]
car.animation_data.action, car.animation_data.action_slot = park, park_slot
plays.append({"clips": CLIPS + ["Park"], "frames": record()})
car.animation_data.action, car.animation_data.action_slot = drive, drive_slot
scene.frame_set(SAVED)
base = os.path.join(OUT, "chains_" + SUFFIX)
bpy.ops.wm.save_as_mainfile(filepath=base + ".blend", compress=True)
with open(base + ".json", "w") as f:
    json.dump({"saved": SAVED, "plays": plays}, f, separators=(",", ":"))
    f.write("\n")

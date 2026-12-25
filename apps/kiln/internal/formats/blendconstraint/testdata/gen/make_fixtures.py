# Builds testdata/constraints_b52.blend, one case per constraint setup, and testdata/constraints_b52.json, the world matrix Blender gives every object and the pose matrix it gives every pose bone at each frame of the scene, with the Blender that runs it, so they can be made again:
#
#   timeout 600 Blender -b --factory-startup --python make_fixtures.py -- <testdata dir> [constraints_b52|paths_b52|tracking_b52|ik_b52|settings_b52|deformed_paths_b52]
#
# Every case is a few objects named after it: an owner carrying the constraint, or an armature whose bones carry it, and the targets it reads, keyed over the frames so each frame poses them differently. Only Blender's Python API and what it gives back are used, so the fixtures record what Blender does without reference to its source code.
import bpy
import json
import math
import mathutils
import os
import shutil
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

ARGS = sys.argv[sys.argv.index("--") + 1 :]
OUT = os.path.abspath(ARGS[0])
FRAMES = range(1, 7)

# Each fixture is its own list of cases, so adding to one leaves the other's file as it is.
FIXTURES = {"constraints_b52": [], "paths_b52": [], "tracking_b52": [], "ik_b52": [], "settings_b52": [], "deformed_paths_b52": []}
CASES = FIXTURES["constraints_b52"]


def case(fn):
    CASES.append(fn)
    return fn


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    sc = bpy.context.scene
    sc.frame_start, sc.frame_end = FRAMES[0], FRAMES[-1]
    sc.render.fps = 24


def empty(name, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1), parent=None):
    o = bpy.data.objects.new(name, None)
    bpy.context.scene.collection.objects.link(o)
    o.location, o.rotation_euler, o.scale = loc, rot, scale
    if parent is not None:
        o.parent = parent
    return o


def linear(o):
    o = o.id_data
    a = o.animation_data.action if o.animation_data else None
    if a is None:
        return
    for layer in a.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for k in fc.keyframe_points:
                        k.interpolation = "LINEAR"


def wobble(o, base, amp, path="location"):
    """Keys path through six values around base."""
    vals = []
    for i, f in enumerate(FRAMES):
        vals.append(tuple(base[k] + amp[k] * math.sin(1.3 * i + k) for k in range(3)))
    for f, v in zip(FRAMES, vals):
        setattr(o, path, v)
        o.keyframe_insert(path, frame=f)
    linear(o)


def target(name, x):
    t = empty(name, loc=(x + 1, 0.5, 0.3), rot=(0.2, -0.3, 0.4), scale=(1.2, 0.8, 1.1))
    wobble(t, (x + 1, 0.5, 0.3), (0.6, 0.4, 0.5))
    wobble(t, (0.2, -0.3, 0.4), (0.5, 0.4, 0.6), "rotation_euler")
    wobble(t, (1.2, 0.8, 1.1), (0.2, 0.15, 0.25), "scale")
    return t


def owner(name, x):
    o = empty(name, loc=(x, -0.4, 0.2), rot=(0.1, 0.25, -0.3), scale=(0.9, 1.1, 1.3))
    wobble(o, (x, -0.4, 0.2), (0.3, 0.2, 0.25))
    wobble(o, (0.1, 0.25, -0.3), (0.3, 0.2, 0.25), "rotation_euler")
    return o


def armature(name, x):
    """A three-bone chain with rolled, offset bones, its bones posed and keyed over the frames."""
    arm = bpy.data.armatures.new(name)
    ao = bpy.data.objects.new(name, arm)
    bpy.context.scene.collection.objects.link(ao)
    ao.location, ao.rotation_euler, ao.scale = (x, 1.5, 0), (0.1, 0, 0.3), (1, 1.1, 0.9)
    bpy.context.view_layer.objects.active = ao
    bpy.ops.object.mode_set(mode="EDIT")
    a = arm.edit_bones.new("root")
    a.head, a.tail, a.roll = (0, 0, 0), (0.1, 0.2, 1), 0.3
    b = arm.edit_bones.new("mid")
    b.head, b.tail, b.roll, b.parent = (0.2, 0.2, 1.1), (0.3, -0.2, 2), -0.5, a
    c = arm.edit_bones.new("tip")
    c.head, c.tail, c.roll, c.parent = (0.3, -0.2, 2), (0.6, -0.1, 2.7), 0.2, b
    c.use_connect = True
    d = arm.edit_bones.new("ctl")
    d.head, d.tail, d.roll = (1, 0.5, 1.5), (1.2, 0.6, 2.1), 0.1
    bpy.ops.object.mode_set(mode="OBJECT")
    for i, pb in enumerate(ao.pose.bones):
        pb.rotation_mode = "XYZ"
        wobble(pb, (0.05 * i, 0, 0), (0.1, 0.15, 0.1))
        wobble(pb, (0.1 * i, -0.1, 0.2), (0.3, 0.25, 0.2), "rotation_euler")
        wobble(pb, (1, 1, 1), (0.1, 0.05, 0.1), "scale")
    return ao


def add(owner, typ, **props):
    c = owner.constraints.new(typ)
    for k, v in props.items():
        setattr(c, k, v)
    return c


# ---- object owners ----


@case
def obj_copy_location(x):
    t = target("obj_copy_location_t", x)
    o = owner("obj_copy_location", x)
    add(o, "COPY_LOCATION", target=t, use_offset=True, invert_y=True, use_z=False, influence=0.7)


@case
def obj_copy_rotation(x):
    t = target("obj_copy_rotation_t", x)
    o = owner("obj_copy_rotation", x)
    add(o, "COPY_ROTATION", target=t, euler_order="XZY", mix_mode="ADD", invert_x=True)
    o2 = owner("obj_copy_rotation_b", x + 0.5)
    add(o2, "COPY_ROTATION", target=t, mix_mode="BEFORE", use_y=False)
    o3 = owner("obj_copy_rotation_c", x + 1)
    add(o3, "COPY_ROTATION", target=t, mix_mode="AFTER", influence=0.4)


@case
def obj_copy_scale(x):
    t = target("obj_copy_scale_t", x)
    o = owner("obj_copy_scale", x)
    add(o, "COPY_SCALE", target=t, power=0.5, use_offset=True, use_add=True)
    o2 = owner("obj_copy_scale_b", x + 0.5)
    add(o2, "COPY_SCALE", target=t, use_make_uniform=True, use_y=False)


@case
def obj_copy_transforms(x):
    t = target("obj_copy_transforms_t", x)
    for i, mix in enumerate(["REPLACE", "BEFORE_FULL", "BEFORE", "BEFORE_SPLIT", "AFTER_FULL", "AFTER", "AFTER_SPLIT"]):
        o = owner("obj_copy_transforms_%d" % i, x + 0.3 * i)
        add(o, "COPY_TRANSFORMS", target=t, mix_mode=mix, influence=0.8 if i % 2 else 1.0)


@case
def obj_limits(x):
    o = owner("obj_limit_location", x)
    add(o, "LIMIT_LOCATION", use_min_x=True, min_x=x + 0.1, use_max_y=True, max_y=-0.45, use_max_z=True, max_z=0.3)
    o = owner("obj_limit_rotation", x + 0.5)
    add(o, "LIMIT_ROTATION", use_limit_x=True, min_x=0.05, max_x=0.2, use_limit_z=True, min_z=-0.4, max_z=-0.2, euler_order="ZXY")
    o = owner("obj_limit_scale", x + 1)
    add(o, "LIMIT_SCALE", use_min_x=True, min_x=1.0, use_max_z=True, max_z=1.2, influence=0.6)
    t = target("obj_limit_distance_t", x)
    for i, mode in enumerate(["LIMITDIST_INSIDE", "LIMITDIST_OUTSIDE", "LIMITDIST_ONSURFACE"]):
        o = owner("obj_limit_distance_%d" % i, x + 0.4 * i)
        add(o, "LIMIT_DISTANCE", target=t, limit_mode=mode, distance=1.0)


@case
def obj_tracking(x):
    t = target("obj_track_t", x)
    o = owner("obj_track_to", x)
    add(o, "TRACK_TO", target=t, track_axis="TRACK_NEGATIVE_Z", up_axis="UP_Y")
    o = owner("obj_track_to_b", x + 0.4)
    add(o, "TRACK_TO", target=t, track_axis="TRACK_X", up_axis="UP_Z", use_target_z=True)
    o = owner("obj_damped_track", x + 0.8)
    add(o, "DAMPED_TRACK", target=t, track_axis="TRACK_NEGATIVE_X")
    o = owner("obj_locked_track", x + 1.2)
    add(o, "LOCKED_TRACK", target=t, track_axis="TRACK_Y", lock_axis="LOCK_Z")
    o = owner("obj_stretch_to", x + 1.6)
    add(o, "STRETCH_TO", target=t, volume="VOLUME_XZX", keep_axis="PLANE_X")


@case
def obj_child_of(x):
    t = target("obj_child_of_t", x)
    o = owner("obj_child_of", x)
    c = add(o, "CHILD_OF", target=t)
    c.inverse_matrix = t.matrix_world.inverted()
    o = owner("obj_child_of_b", x + 0.5)
    add(o, "CHILD_OF", target=t, use_rotation_y=False, use_scale_x=False, set_inverse_pending=False)


@case
def obj_misc(x):
    t = target("obj_misc_t", x)
    o = owner("obj_floor", x)
    add(o, "FLOOR", target=t, floor_location="FLOOR_Z", offset=0.1)
    o = owner("obj_maintain_volume", x + 0.5)
    o.scale = (1.4, 0.7, 1.2)
    add(o, "MAINTAIN_VOLUME", free_axis="SAMEVOL_Z", volume=1.3)
    o = owner("obj_pivot", x + 1)
    add(o, "PIVOT", target=t, offset=(0.2, 0, 0.1))
    o = owner("obj_transform", x + 1.5)
    add(o, "TRANSFORM", target=t, map_from="ROTATION", map_to="LOCATION", from_min_x_rot=-1, from_max_x_rot=1, to_min_x=-2, to_max_x=2, map_to_y_from="Z", from_min_z_rot=-1, from_max_z_rot=1, to_min_y=0.5, to_max_y=-0.5)
    o = owner("obj_transform_b", x + 2)
    add(o, "TRANSFORM", target=t, map_from="LOCATION", map_to="ROTATION", from_min_x=x, from_max_x=x + 2, to_min_x_rot=0, to_max_x_rot=1.5, mix_mode_rot="AFTER", use_motion_extrapolate=True)


@case
def obj_spaces(x):
    p = empty("obj_spaces_parent", loc=(x, 0, 1), rot=(0.4, 0.1, -0.2), scale=(1, 1.5, 0.8))
    t = target("obj_spaces_t", x)
    o = owner("obj_spaces", x)
    o.parent = p
    add(o, "COPY_LOCATION", target=t, owner_space="LOCAL", target_space="LOCAL")
    o = owner("obj_spaces_b", x + 0.5)
    o.parent = p
    add(o, "COPY_ROTATION", target=t, owner_space="LOCAL", target_space="WORLD")
    add(o, "LIMIT_LOCATION", owner_space="LOCAL", use_max_x=True, max_x=0.2)
    c = empty("obj_spaces_custom", loc=(x, 1, 0), rot=(0, 0.5, 0.2))
    o = owner("obj_spaces_c", x + 1)
    add(o, "COPY_SCALE", target=t, owner_space="CUSTOM", target_space="CUSTOM", space_object=c)


# ---- bone owners ----


@case
def bone_copy(x):
    ao = armature("bone_copy", x)
    pb = ao.pose.bones
    add(pb["tip"], "COPY_LOCATION", target=ao, subtarget="ctl", head_tail=0.5, owner_space="POSE", target_space="POSE")
    add(pb["mid"], "COPY_ROTATION", target=ao, subtarget="ctl", owner_space="LOCAL", target_space="LOCAL", mix_mode="ADD", influence=0.5)
    add(pb["root"], "COPY_SCALE", target=ao, subtarget="ctl", owner_space="LOCAL_WITH_PARENT", target_space="LOCAL_WITH_PARENT")


@case
def bone_track(x):
    ao = armature("bone_track", x)
    t = target("bone_track_t", x)
    pb = ao.pose.bones
    add(pb["mid"], "DAMPED_TRACK", target=t)
    add(pb["tip"], "STRETCH_TO", target=ao, subtarget="ctl", head_tail=1.0)
    add(pb["root"], "TRACK_TO", target=t, track_axis="TRACK_Y", up_axis="UP_Z")


@case
def bone_world(x):
    ao = armature("bone_world", x)
    t = target("bone_world_t", x)
    pb = ao.pose.bones
    add(pb["mid"], "COPY_TRANSFORMS", target=t, mix_mode="AFTER", owner_space="WORLD", target_space="WORLD")
    add(pb["tip"], "LIMIT_ROTATION", owner_space="LOCAL", use_limit_x=True, min_x=-0.1, max_x=0.1)
    add(pb["ctl"], "CHILD_OF", target=ao, subtarget="mid")
    add(pb["ctl"], "COPY_LOCATION", target=ao, subtarget="root", target_space="LOCAL_OWNER_ORIENT", owner_space="LOCAL", use_offset=True, influence=0.5)


@case
def influence(x):
    t = target("influence_t", x)
    o = owner("influence_obj", x)
    ao = armature("influence_rig", x + 0.5)
    for c in (add(o, "COPY_LOCATION", target=t), add(ao.pose.bones["mid"], "COPY_ROTATION", target=t)):
        for f, v in zip(FRAMES, (0, 0.3, 1, 0.6, 0.1, 0.8)):
            c.influence = v
            c.keyframe_insert("influence", frame=f)
    linear(o)
    linear(ao)


# ---- actions, armatures ----


def keep_action(o):
    """Takes the action keyed on o off it, keeps it in the file and removes o, returning the action and its slot."""
    ad = o.id_data.animation_data
    act, slot = ad.action, ad.action_slot
    act.use_fake_user = True
    ad.action = None
    bpy.data.objects.remove(o.id_data)
    return act, slot


def object_action(name):
    d = empty(name)
    wobble(d, (0.2, -0.1, 0.3), (0.5, 0.3, 0.4))
    wobble(d, (0.1, 0.2, -0.1), (0.4, 0.3, 0.5), "rotation_euler")
    wobble(d, (1, 1, 1), (0.2, 0.1, 0.15), "scale")
    return keep_action(d)


def set_action(c, act, slot, **props):
    """Points the Action constraint c at act, played from frame 1 to 6; a rotation channel's min and max are in degrees."""
    c.action = act
    if hasattr(c, "action_slot"):
        c.action_slot = slot
    c.frame_start, c.frame_end = 1, 6
    for k, v in props.items():
        setattr(c, k, v)
    return c


@case
def obj_action(x):
    act, slot = object_action("obj_action_src")
    t = target("obj_action_t", x)
    modes = [
        ("BEFORE_FULL", dict(transform_channel="LOCATION_X", target_space="WORLD", min=x + 0.5, max=x + 1.5)),
        ("AFTER", dict(transform_channel="ROTATION_Z", target_space="LOCAL", min=-10, max=50)),
        ("BEFORE_SPLIT", dict(transform_channel="SCALE_Y", target_space="LOCAL", min=0.7, max=1.0, influence=0.6)),
        ("REPLACE", dict(use_eval_time=True, eval_time=0.35)),
        ("AFTER_SPLIT", dict(transform_channel="LOCATION_Y", target_space="LOCAL", min=0.2, max=0.9)),
        ("AFTER_FULL", dict(transform_channel="ROTATION_X", target_space="WORLD", min=-15, max=35)),
        ("BEFORE", dict(transform_channel="SCALE_Z", target_space="WORLD", min=0.9, max=1.3)),
    ]
    for i, (mode, props) in enumerate(modes):
        o = owner("obj_action_%d" % i, x + 0.1 * i)
        set_action(add(o, "ACTION", target=t, owner_space="LOCAL"), act, slot, mix_mode=mode, **props)


@case
def bone_action(x):
    act, slot = keep_action(armature("bone_action_src", x))
    oact, oslot = object_action("bone_action_osrc")
    ao = armature("bone_action", x)
    t = target("bone_action_t", x)
    pb = ao.pose.bones
    set_action(add(pb["mid"], "ACTION", target=t, transform_channel="LOCATION_Z", target_space="LOCAL", min=-0.1, max=0.8), act, slot)
    set_action(add(pb["tip"], "ACTION", target=ao, subtarget="ctl", transform_channel="ROTATION_Y", target_space="LOCAL", min=-20, max=20, mix_mode="AFTER_FULL"), act, slot)
    set_action(add(pb["ctl"], "ACTION", target=t, transform_channel="LOCATION_X", target_space="WORLD", min=x + 0.6, max=x + 1.4, use_bone_object_action=True), oact, oslot)


@case
def obj_armature(x):
    ao = armature("obj_armature_rig", x)
    # Preserve Volume is matched for bones without shear (root and ctl have no parent to shear them) of an armature object without scale.
    rig = armature("obj_armature_rig2", x + 0.2)
    rig.scale = (1, 1, 1)
    cases = [(ao, False, False, (("root", 0.5), ("mid", 0.3), ("tip", 0.4))), (rig, True, False, (("root", 0.5), ("ctl", 0.4))), (ao, False, True, (("mid", 0.2), ("tip", 0.3)))]
    for i, (a, pv, cur, bones) in enumerate(cases):
        o = owner("obj_armature_%d" % i, x + 0.3 * i)
        c = add(o, "ARMATURE", use_deform_preserve_volume=pv, use_current_location=cur)
        for bone, w in bones:
            t = c.targets.new()
            t.target, t.subtarget, t.weight = a, bone, w


@case
def bone_armature(x):
    rig = armature("bone_armature_rig", x)
    ao = armature("bone_armature", x + 0.5)
    c = add(ao.pose.bones["ctl"], "ARMATURE")
    for bone, w in (("mid", 0.7), ("ctl", 0.3)):
        t = c.targets.new()
        t.target, t.subtarget, t.weight = rig, bone, w


@case
def bone_ik(x):
    t = target("bone_ik_t", x)
    pole = target("bone_ik_pole", x + 2)
    ao = armature("bone_ik", x)
    add(ao.pose.bones["tip"], "IK", target=t, pole_target=pole, pole_angle=0.4, chain_count=2)
    ao2 = armature("bone_ik_free", x + 0.5)
    t2 = target("bone_ik_free_t", x - 1.5)
    add(ao2.pose.bones["tip"], "IK", target=t2, use_tail=False)


def target_mesh(name, x):
    """A low icosphere, turned, scaled and keyed, with a point vector, a face quaternion and a point matrix attribute."""
    bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=1, radius=0.8)
    o = bpy.context.active_object
    o.name = o.data.name = name
    o.location, o.rotation_euler, o.scale = (x + 1, 0.3, 0.2), (0.3, 0.1, -0.2), (1.2, 0.9, 1.1)
    wobble(o, (x + 1, 0.3, 0.2), (0.3, 0.2, 0.25))
    wobble(o, (0.3, 0.1, -0.2), (0.2, 0.3, 0.2), "rotation_euler")
    me = o.data
    a = me.attributes.new("offset", "FLOAT_VECTOR", "POINT")
    for i, d in enumerate(a.data):
        d.vector = (0.1 * i, -0.05 * i, 0.2)
    q = me.attributes.new("turn", "QUATERNION", "FACE")
    for i, d in enumerate(q.data):
        d.value = (math.cos(0.1 * i), math.sin(0.1 * i), 0, 0)
    m = me.attributes.new("frame", "FLOAT4X4", "POINT")
    for i, d in enumerate(m.data):
        d.value = ((1, 0, 0, 0), (0, math.cos(0.2 * i), math.sin(0.2 * i), 0), (0, -math.sin(0.2 * i), math.cos(0.2 * i), 0), (0.1 * i, 0.2, -0.1, 1))
    return o


@case
def shrinkwrap(x):
    t = target_mesh("shrinkwrap_t", x)
    for i, (kind, props) in enumerate([("NEAREST_SURFACE", dict(distance=0.1)), ("NEAREST_VERTEX", dict()), ("PROJECT", dict(project_axis="NEG_Z", project_limit=0)), ("NEAREST_SURFACE", dict(wrap_mode="OUTSIDE", distance=0.05)), ("NEAREST_SURFACE", dict(wrap_mode="INSIDE", distance=0.02)), ("NEAREST_VERTEX", dict(wrap_mode="OUTSIDE_SURFACE", distance=0.08))]):
        o = owner("shrinkwrap_%d" % i, x + 0.2 * i)
        add(o, "SHRINKWRAP", target=t, shrinkwrap_type=kind, **props)


@case
def geometry_attribute(x):
    t = target_mesh("geometry_attribute_t", x)
    for i, props in enumerate([dict(), dict(attribute_name="offset", sample_index=5), dict(attribute_name="turn", data_type="QUATERNION", domain="FACE", sample_index=3), dict(attribute_name="frame", data_type="FLOAT4X4", sample_index=2, mix_mode="AFTER_FULL", apply_target_transform=False), dict(attribute_name="frame", data_type="FLOAT4X4", sample_index=7, mix_mode="BEFORE_SPLIT", mix_rot=False), dict(attribute_name="frame", data_type="FLOAT4X4", sample_index=4, mix_mode="BEFORE_FULL", apply_target_transform=True), dict(attribute_name="frame", data_type="FLOAT4X4", sample_index=9, mix_mode="AFTER_SPLIT", mix_scl=False)]):
        o = owner("geometry_attribute_%d" % i, x + 0.2 * i)
        add(o, "GEOMETRY_ATTRIBUTE", target=t, **props)


# ---- curves, caches, envelopes and projections (paths_b52) ----

CASES = FIXTURES["paths_b52"]


def curve(name, x, kind="BEZIER", cyclic=False, dims="3D"):
    """A curve of one spline, tilted and of varying radius, its object turned, scaled and keyed."""
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = dims
    cu.resolution_u = 6
    pts = [(0, 0, 0), (1.2, 0.4, 0.5), (2, 1.6, -0.3), (1.1, 2.6, 0.2), (0.2, 2.2, 0.6)]
    if dims == "2D":
        pts = [(p[0], p[1], 0) for p in pts]
    sp = cu.splines.new(kind)
    if kind == "BEZIER":
        sp.bezier_points.add(len(pts) - 1)
        for i, (b, p) in enumerate(zip(sp.bezier_points, pts)):
            b.co = p
            b.handle_left_type = b.handle_right_type = "AUTO"
            b.tilt, b.radius = 0.3 * i, 1 + 0.25 * i
    else:
        sp.points.add(len(pts) - 1)
        for i, (b, p) in enumerate(zip(sp.points, pts)):
            b.co = (*p, 1)
            b.tilt, b.radius = 0.3 * i, 1 + 0.25 * i
        if kind == "NURBS":
            sp.order_u, sp.use_endpoint_u = 3, True
    sp.use_cyclic_u = cyclic
    o = bpy.data.objects.new(name, cu)
    bpy.context.scene.collection.objects.link(o)
    o.location, o.rotation_euler, o.scale = (x, 0.2, 0.1), (0.2, -0.1, 0.3), (1.1, 0.9, 1.2)
    wobble(o, (x, 0.2, 0.1), (0.2, 0.15, 0.1))
    wobble(o, (0.2, -0.1, 0.3), (0.1, 0.15, 0.1), "rotation_euler")
    return o


def key_eval_time(cu, values):
    for f, v in zip(FRAMES, values):
        cu.eval_time = v
        cu.keyframe_insert("eval_time", frame=f)
    linear(cu)


@case
def follow_path(x):
    c = curve("follow_path_c", x)
    for i, props in enumerate([dict(use_fixed_location=True, offset_factor=0.3), dict(use_fixed_location=True, offset_factor=0.62, use_curve_follow=True), dict(use_fixed_location=True, offset_factor=0.85, use_curve_follow=True, use_curve_radius=True, forward_axis="TRACK_NEGATIVE_X", up_axis="UP_Y"), dict(use_curve_follow=True, offset=-12, forward_axis="FORWARD_Z", up_axis="UP_X"), dict(use_curve_follow=True, forward_axis="TRACK_NEGATIVE_Y", influence=0.6)]):
        o = owner("follow_path_%d" % i, x + 0.2 * i)
        add(o, "FOLLOW_PATH", target=c, **props)
    key_eval_time(c.data, (-10, 15, 40, 70, 95, 120))
    c.data.path_duration = 80


@case
def follow_path_kinds(x):
    for i, (kind, cyclic, dims) in enumerate([("POLY", False, "3D"), ("NURBS", False, "3D"), ("BEZIER", True, "3D"), ("POLY", True, "2D"), ("BEZIER", False, "2D")]):
        c = curve("follow_path_kinds_c%d" % i, x + i, kind, cyclic, dims)
        key_eval_time(c.data, (-30, 10, 45, 90, 130, 170))
        o = owner("follow_path_kinds_%d" % i, x + i)
        add(o, "FOLLOW_PATH", target=c, use_curve_follow=True, use_curve_radius=i % 2 == 0)


@case
def clamp_to(x):
    for i, (axis, cyclic, kind) in enumerate([("CLAMPTO_AUTO", False, "BEZIER"), ("CLAMPTO_X", False, "POLY"), ("CLAMPTO_Y", True, "BEZIER"), ("CLAMPTO_Z", False, "NURBS")]):
        c = curve("clamp_to_c%d" % i, x + i, kind)
        o = owner("clamp_to_%d" % i, x + i)
        wobble(o, (x + i + 0.5, 1.0, 0.1), (1.5, 1.8, 0.6))
        add(o, "CLAMP_TO", target=c, main_axis=axis, use_cyclic=cyclic)


@case
def spline_ik(x):
    c = curve("spline_ik_c", x)
    for i, props in enumerate([dict(), dict(use_chain_offset=True, use_curve_radius=False), dict(y_scale_mode="NONE", xz_scale_mode="BONE_ORIGINAL"), dict(y_scale_mode="BONE_ORIGINAL", xz_scale_mode="VOLUME_PRESERVE", bulge=0.7, use_bulge_min=True, bulge_min=0.97, use_bulge_max=True, bulge_max=1.01, bulge_smooth=0.3), dict(use_even_divisions=True, xz_scale_mode="INVERSE_PRESERVE"), dict(chain_count=2, y_scale_mode="BONE_ORIGINAL", use_original_scale=False), dict(y_scale_mode="NONE", xz_scale_mode="VOLUME_PRESERVE", use_original_scale=False)]):
        ao = armature("spline_ik_%d" % i, x + 0.3 * i)
        add(ao.pose.bones["tip"], "SPLINE_IK", target=c, chain_count=props.pop("chain_count", 3), **props)


@case
def shrinkwrap_project(x):
    t = target_mesh("shrinkwrap_project_t", x)
    cases = [
        dict(project_axis="NEG_Z", project_axis_space="WORLD"),
        dict(project_axis="NEG_Z", distance=0.1),
        dict(project_axis="POS_Z", use_project_opposite=True, cull_face="BACK", distance=0.05, wrap_mode="INSIDE"),
        dict(project_axis="NEG_Y", project_axis_space="WORLD", use_project_opposite=True, wrap_mode="ABOVE_SURFACE", distance=0.08),
        dict(project_axis="NEG_Z", project_limit=1.2, wrap_mode="OUTSIDE_SURFACE", distance=0.1),
        dict(project_axis="NEG_X", project_axis_space="WORLD", cull_face="FRONT", use_project_opposite=True, use_invert_cull=True, wrap_mode="OUTSIDE", distance=0.3),
        dict(project_axis="NEG_Z", use_track_normal=True, track_axis="TRACK_Z"),
    ]
    for i, props in enumerate(cases):
        o = owner("shrinkwrap_project_%d" % i, x + 1 + 0.15 * i)
        o.location.z += 1.2
        o.keyframe_insert("location", frame=1)
        add(o, "SHRINKWRAP", target=t, shrinkwrap_type="PROJECT", **props)


@case
def shrinkwrap_normal(x):
    t = target_mesh("shrinkwrap_normal_t", x)
    cases = [
        dict(shrinkwrap_type="NEAREST_SURFACE", use_track_normal=True, track_axis="TRACK_NEGATIVE_Y", distance=0.05),
        dict(shrinkwrap_type="NEAREST_VERTEX", use_track_normal=True, track_axis="TRACK_X"),
        dict(shrinkwrap_type="NEAREST_SURFACE", wrap_mode="ABOVE_SURFACE", distance=0.1),
        dict(shrinkwrap_type="NEAREST_VERTEX", wrap_mode="ABOVE_SURFACE", distance=0.1),
    ]
    for i, props in enumerate(cases):
        o = owner("shrinkwrap_normal_%d" % i, x + 0.2 * i)
        add(o, "SHRINKWRAP", target=t, **props)


@case
def armature_envelope(x):
    rig = armature("armature_envelope_rig", x)
    # Preserve Volume is matched under an armature object without scale.
    rig2 = armature("armature_envelope_rig2", x + 0.2)
    rig2.scale = (1, 1, 1)
    for r in (rig, rig2):
        for i, b in enumerate(r.data.bones):
            b.head_radius, b.tail_radius, b.envelope_distance, b.envelope_weight = 0.2 + 0.1 * i, 0.3, 0.6 + 0.2 * i, 1 - 0.15 * i
    for i, (r, bones, pv) in enumerate([(rig, (("root", 1.0), ("mid", 0.8), ("tip", 0.6)), False), (rig2, (("root", 0.7), ("ctl", 1.0)), True)]):
        o = owner("armature_envelope_%d" % i, x + 0.4 + 0.3 * i)
        wobble(o, (x + 0.4 + 0.3 * i, 1.6, 1.2), (0.4, 0.3, 0.5))
        c = add(o, "ARMATURE", use_bone_envelopes=True, use_deform_preserve_volume=pv)
        for bone, w in bones:
            t = c.targets.new()
            t.target, t.subtarget, t.weight = r, bone, w
    ao = armature("armature_envelope_b", x + 0.5)
    c = add(ao.pose.bones["ctl"], "ARMATURE", use_bone_envelopes=True)
    for bone, w in (("mid", 1.0), ("tip", 0.5)):
        t = c.targets.new()
        t.target, t.subtarget, t.weight = rig, bone, w


@case
def transform_cache(x):
    src = empty("transform_cache_src", loc=(x, 0.2, 0.1), scale=(1, 1, 1.2))
    wobble(src, (x, 0.2, 0.1), (0.3, 0.2, 0.25))
    wobble(src, (0.2, -0.1, 0.4), (0.6, 0.4, 0.8), "rotation_euler")
    kid = empty("transform_cache_kid", loc=(0.3, 0.5, 0), scale=(1, 1.4, 1), parent=src)
    wobble(kid, (0.1, 0.3, -0.2), (0.5, 0.7, 0.4), "rotation_euler")
    bpy.ops.object.select_all(action="DESELECT")
    src.select_set(True)
    kid.select_set(True)
    abc = os.path.join(OUT, "transform_cache.abc")
    bpy.ops.wm.alembic_export(filepath=abc, start=FRAMES[0], end=FRAMES[-1], selected=True, flatten=False)
    bpy.ops.cachefile.open(filepath=abc)
    cf = bpy.data.cache_files[-1]
    cf.scale = 1.5
    # Samples sit on whole frames, so an offset of half a frame reads between two.
    off = cf.copy()
    off.scale, off.frame_offset = 1, 0.5
    ovr = cf.copy()
    ovr.override_frame, ovr.frame = True, 2.5
    root, child = "/transform_cache_src", "/transform_cache_src/transform_cache_kid"
    o = owner("transform_cache_0", x + 0.4)
    # The object path goes first: Blender 5.2 reads nothing for a root path set after the cache file.
    add(o, "TRANSFORM_CACHE", object_path=root, cache_file=cf)
    pp = empty("transform_cache_parent", loc=(x + 0.7, 0.5, 0.3), rot=(0.2, 0, 0.6))
    o = owner("transform_cache_1", x + 0.7)
    o.parent = pp
    o.matrix_parent_inverse = mathutils.Matrix.Translation((0.2, -0.3, 0.1))
    add(o, "COPY_LOCATION", target=src)
    add(o, "TRANSFORM_CACHE", object_path=child, cache_file=off, influence=0.6)
    o = owner("transform_cache_2", x + 1.0)
    add(o, "TRANSFORM_CACHE", object_path=child, cache_file=ovr)
    ao = armature("transform_cache_rig", x + 1.3)
    add(ao.pose.bones["mid"], "TRANSFORM_CACHE", object_path=child, cache_file=cf)



# ---- motion tracking ----

CASES = FIXTURES["tracking_b52"]
CLIP_SIZE = (320, 240)
CLIP_FRAMES = 12


def shot_camera(i):
    """Where the camera that shot the clip is at clip frame i."""
    a = i * 0.05
    return mathutils.Matrix.Translation((a * 3, -8 + a, 0.5 + a)) @ mathutils.Euler((1.5708 + 0.1 * a, 0.05 * a, a * 0.5)).to_matrix().to_4x4()


def shot_object(i):
    """Where the tracked object is at clip frame i."""
    a = i * 0.08
    return mathutils.Matrix.Translation((a, 0.5 * a, 0.2)) @ mathutils.Euler((0.3 * a, 0.2, a)).to_matrix().to_4x4()


def add_tracks(clip, tobj, pts, place):
    """Tracks pts, placed at each clip frame by place, as the shot camera sees them, with the clip's own camera."""
    cam = clip.tracking.camera
    f = cam.focal_length / cam.sensor_width
    w, h = CLIP_SIZE
    for j, p in enumerate(pts):
        t = tobj.tracks.new(name="T%d" % j, frame=1)
        for i in range(1, CLIP_FRAMES + 1):
            q = shot_camera(i).inverted() @ place(i, p)
            mk = t.markers.find_frame(i) or t.markers.insert_frame(i)
            mk.co = (0.5 - f * q.x / q.z, 0.5 - f * q.y / q.z * w / h)


def solve(clip, tobj):
    """Solves tobj's motion in a clip editor, which the solver needs."""
    clip.tracking.objects.active = tobj
    tobj.keyframe_a, tobj.keyframe_b = 1, 8
    win = bpy.context.window_manager.windows[0]
    area = win.screen.areas[0]
    area.type = "CLIP_EDITOR"
    sp = area.spaces.active
    sp.clip = clip
    reg = [r for r in area.regions if r.type == "WINDOW"][0]
    with bpy.context.temp_override(window=win, area=area, region=reg, space_data=sp):
        bpy.ops.clip.solve_camera()
    assert tobj.reconstruction.is_valid


def make_clip():
    """A blank image sequence beside the .blend, so the file names it by a relative path, solved from tracks of points the shot camera sees still and points on a moving object. Blender reads the clip's size from its images while the fixture is made and saves it; main deletes them after."""
    import random

    d = os.path.join(OUT, "tracking_clip")
    os.makedirs(d, exist_ok=True)
    w, h = CLIP_SIZE
    for i in range(1, CLIP_FRAMES + 1):
        img = bpy.data.images.new("frame", w, h)
        img.filepath_raw = os.path.join(d, "f%04d.png" % i)
        img.file_format = "PNG"
        img.save()
        bpy.data.images.remove(img)
    clip = bpy.data.movieclips.load(os.path.join(d, "f0001.png"))
    rng = random.Random(1)
    still = [mathutils.Vector((rng.uniform(-2, 2), rng.uniform(-2, 2), rng.uniform(-1, 1))) for _ in range(20)]
    add_tracks(clip, clip.tracking.objects[0], still, lambda i, p: p)
    solve(clip, clip.tracking.objects[0])
    ob = clip.tracking.objects.new("Obj")
    moving = [mathutils.Vector((rng.uniform(-0.5, 0.5), rng.uniform(-0.5, 0.5), rng.uniform(-0.5, 0.5))) for _ in range(12)]
    add_tracks(clip, ob, moving, lambda i, p: shot_object(i) @ p)
    solve(clip, ob)
    return clip


def tracking_camera(name, x, ortho=False):
    cam = bpy.data.cameras.new(name)
    cam.lens, cam.sensor_width, cam.shift_x, cam.shift_y = 40, 36, 0.05, -0.03
    if ortho:
        cam.type, cam.ortho_scale = "ORTHO", 5
    o = bpy.data.objects.new(name, cam)
    bpy.context.scene.collection.objects.link(o)
    o.location, o.rotation_euler, o.scale = (x + 0.5, -6, 1), (1.4, 0, 0.2), (1, 1, 1.2)
    wobble(o, (x + 0.5, -6, 1), (0.3, 0.2, 0.25))
    return o


@case
def tracking(x):
    sc = bpy.context.scene
    # The render's aspect differs from the clip's, so the frame methods place a 2D track differently.
    sc.render.resolution_x, sc.render.resolution_y = 360, 300
    clip = make_clip()
    clip.frame_start = 2
    sc.active_clip = clip
    cam = tracking_camera("tracking_cam", x)
    ortho = tracking_camera("tracking_ortho", x + 0.3, ortho=True)
    sc.camera = cam
    clip.tracking.objects["Obj"].scale = 1.3
    pp = empty("tracking_parent", loc=(x + 0.2, 0.5, 0.3), rot=(0.2, 0, 0.6))
    o = owner("camera_solver_0", x + 0.4)
    o.parent = pp
    add(o, "CAMERA_SOLVER", use_active_clip=False, clip=clip)
    o = owner("camera_solver_1", x + 0.6)
    add(o, "CAMERA_SOLVER", influence=0.7)
    o = owner("object_solver_0", x + 0.8)
    add(o, "OBJECT_SOLVER", use_active_clip=False, clip=clip, object="Obj", camera=cam)
    o = owner("object_solver_1", x + 1.0)
    o.parent = pp
    c = add(o, "OBJECT_SOLVER", object="Obj")
    sc.frame_set(3)
    with bpy.context.temp_override(constraint=c, object=o):
        bpy.ops.constraint.objectsolver_set_inverse(constraint=c.name, owner="OBJECT")
    plane = bpy.data.objects.new("tracking_depth", bpy.data.meshes.new("tracking_depth"))
    sc.collection.objects.link(plane)
    plane.data.from_pydata([(-20, -20, 0), (20, -20, 0), (20, 20, 0), (-20, 20, 0)], [], [(0, 1, 2, 3)])
    plane.location, plane.rotation_euler = (0, 0, -0.5), (0.2, 0, 0)
    follow = [
        dict(track="T3", use_3d_position=True, camera=cam),
        dict(track="T2", object="Obj", use_3d_position=True),
        dict(track="T3", frame_method="STRETCH", camera=cam),
        dict(track="T5", frame_method="FIT"),
        dict(track="T7", frame_method="CROP", camera=cam),
        dict(track="T4", object="Obj", camera=cam),
        dict(track="T3", depth_object=plane, camera=cam),
        dict(track="T6", camera=ortho, frame_method="FIT"),
    ]
    for i, props in enumerate(follow):
        o = owner("follow_track_%d" % i, x + 1.2 + 0.2 * i)
        if i == 2:
            o.parent = pp
        add(o, "FOLLOW_TRACK", use_active_clip=False, clip=clip, **props)


CASES = FIXTURES["ik_b52"]


def ik_rig(name, x, connected=True, bones=None):
    """A three-bone chain for IK, its bones turned and keyed over the frames, its root also scaled evenly; the middle bone left unconnected when connected is False."""
    arm = bpy.data.armatures.new(name)
    ao = bpy.data.objects.new(name, arm)
    bpy.context.scene.collection.objects.link(ao)
    ao.location, ao.rotation_euler, ao.scale = (x, 1.5, 0), (0.1, 0, 0.3), (1, 1.1, 0.9)
    bpy.context.view_layer.objects.active = ao
    bpy.ops.object.mode_set(mode="EDIT")
    a = arm.edit_bones.new("root")
    a.head, a.tail, a.roll = (0, 0, 0), (0.1, 0.2, 1), 0.3
    b = arm.edit_bones.new("mid")
    b.head, b.tail, b.roll, b.parent = (0.1, 0.2, 1), (0.3, -0.2, 2), -0.5, a
    if connected:
        b.use_connect = True
    else:
        b.head = (0.25, 0.3, 1.15)
    c = arm.edit_bones.new("tip")
    c.head, c.tail, c.roll, c.parent = (0.3, -0.2, 2), (0.6, -0.1, 2.7), 0.2, b
    c.use_connect = True
    bpy.ops.object.mode_set(mode="OBJECT")
    for i, pb in enumerate(ao.pose.bones):
        pb.rotation_mode = "XYZ"
        wobble(pb, (0.1 * i, -0.1, 0.2), (0.3, 0.25, 0.2), "rotation_euler")
    s = ao.pose.bones["root"]
    for k, f in enumerate(FRAMES):
        v = 1 + 0.08 * math.sin(1.1 * k)
        s.scale = (v, v, v)
        s.keyframe_insert("scale", frame=f)
    linear(s)
    for bone, props in (bones or {}).items():
        for k, v in props.items():
            setattr(ao.pose.bones[bone], k, v)
    return ao


def ik_target(name, x, reach=1.0):
    """A target wandering around the chain's reach, scaled by reach."""
    t = empty(name, loc=(x + 0.4 * reach, 1.6, 1.6 * reach))
    wobble(t, (x + 0.4 * reach, 1.6, 1.6 * reach), (0.7 * reach, 0.5 * reach, 0.6 * reach))
    return t


def ik_case(name, x, reach=1.0, rig=None, **props):
    ao = rig if rig is not None else ik_rig(name, x)
    t = ik_target(name + "_t", x, reach)
    return add(ao.pose.bones["tip"], "IK", target=t, **props)


@case
def ik_iterations(x):
    for i, n in enumerate([1, 7, 500]):
        ik_case("ik_iterations_%d" % n, x + 1.5 * i, iterations=n)


@case
def ik_chains(x):
    ik_case("ik_chain_2", x, chain_count=2)
    ik_case("ik_no_tail", x + 1.5, use_tail=False)
    ik_case("ik_no_tail_1", x + 3, use_tail=False, chain_count=1)
    ik_case("ik_unconnected", x + 4.5, rig=ik_rig("ik_unconnected", x + 4.5, connected=False))


@case
def ik_poles(x):
    for i, (angle, props) in enumerate([(0.4, dict()), (-1.0, dict(chain_count=2)), (0.7, dict(use_tail=False))]):
        name = "ik_pole_%d" % i
        pole = empty(name + "_pole", loc=(x + 1.5 * i - 1, 2.5, 1))
        wobble(pole, (x + 1.5 * i - 1, 2.5, 1), (0.5, 0.4, 0.3))
        ik_case(name, x + 1.5 * i, pole_target=pole, pole_angle=angle, **props)


@case
def ik_stretching(x):
    bones = [{"root": dict(ik_stretch=0.4), "tip": dict(ik_stretch=1.0)}, {"mid": dict(ik_stretch=0.05)}, {"root": dict(ik_stretch=0.3), "mid": dict(ik_stretch=0.6)}]
    for i, b in enumerate(bones):
        name = "ik_stretch_%d" % i
        ik_case(name, x + 1.5 * i, reach=1.4, rig=ik_rig(name, x + 1.5 * i, bones=b))
    name = "ik_stretch_off"
    ik_case(name, x + 4.5, reach=1.4, rig=ik_rig(name, x + 4.5, bones=bones[0]), use_stretch=False)


@case
def ik_stiffness(x):
    bones = [{"root": dict(ik_stiffness_x=0.5, ik_stiffness_z=0.2), "mid": dict(ik_stiffness_y=0.7)}, {"mid": dict(ik_stiffness_x=0.9, ik_stiffness_z=0.3), "tip": dict(ik_stiffness_z=0.6)}]
    for i, b in enumerate(bones):
        name = "ik_stiff_%d" % i
        ik_case(name, x + 1.5 * i, rig=ik_rig(name, x + 1.5 * i, bones=b))


@case
def ik_locks(x):
    bones = [{"root": dict(lock_ik_x=True), "mid": dict(lock_ik_z=True)}, {"root": dict(lock_ik_y=True), "mid": dict(lock_ik_x=True, lock_ik_z=True)}, {"mid": dict(lock_ik_y=True, ik_stiffness_x=0.4), "root": dict(lock_ik_x=True, lock_ik_y=True, lock_ik_z=True, ik_stretch=0.5)}]
    for i, b in enumerate(bones):
        name = "ik_lock_%d" % i
        ik_case(name, x + 1.5 * i, reach=1.2, rig=ik_rig(name, x + 1.5 * i, bones=b))


@case
def ik_influences(x):
    c = ik_case("ik_influence", x, influence=0.4)
    c = ik_case("ik_influence_keyed", x + 1.5)
    for k, f in enumerate(FRAMES):
        c.influence = 0.2 + 0.15 * k
        c.keyframe_insert("influence", frame=f)
    linear(c)


@case
def ik_limits(x):
    wide = {"root": dict(use_ik_limit_x=True, ik_min_x=-3, ik_max_x=3, use_ik_limit_z=True, ik_min_z=-3, ik_max_z=3), "mid": dict(use_ik_limit_y=True, ik_min_y=-3, ik_max_y=3)}
    ik_case("ik_limit_wide", x, rig=ik_rig("ik_limit_wide", x, bones=wide))
    tight = {"root": dict(use_ik_limit_x=True, ik_min_x=-0.1, ik_max_x=0.1), "mid": dict(use_ik_limit_y=True, ik_min_y=-0.05, ik_max_y=0.05, use_ik_limit_z=True, ik_min_z=-0.2, ik_max_z=0.2)}
    ik_case("ik_limit_tight", x + 1.5, rig=ik_rig("ik_limit_tight", x + 1.5, bones=tight))
    ik_case("ik_rotation", x + 3, use_rotation=True)


@case
def ik_limits_one(x):
    # Each chain reaches one limit at a time: a swing limit on one bone, or a twist limit on one.
    swing = {"root": dict(use_ik_limit_x=True, ik_min_x=-0.1, ik_max_x=0.1, use_ik_limit_z=True, ik_min_z=-0.2, ik_max_z=0.15)}
    ik_case("ik_limit_swing", x, rig=ik_rig("ik_limit_swing", x, bones=swing))
    twist = {"mid": dict(use_ik_limit_y=True, ik_min_y=-0.05, ik_max_y=0.05)}
    ik_case("ik_limit_twist", x + 1.5, rig=ik_rig("ik_limit_twist", x + 1.5, bones=twist))


@case
def ik_rotations(x):
    for i, props in enumerate([dict(), dict(use_location=False), dict(orient_weight=0.3, weight=0.6, use_stretch=True), dict(use_tail=False)]):
        name = "ik_rotation_%d" % i
        rig = ik_rig(name, x + 1.5 * i, bones={"mid": dict(ik_stretch=0.3)} if i == 2 else None)
        c = ik_case(name, x + 1.5 * i, rig=rig, use_rotation=True, **props)
        wobble(c.target, (0.3, -0.2, 0.5), (0.6, 0.5, 0.4), "rotation_euler")


@case
def ik_pole_influences(x):
    for i, props in enumerate([dict(influence=0.5), dict(influence=0.3, use_tail=False, use_rotation=False)]):
        name = "ik_pole_influence_%d" % i
        pole = empty(name + "_pole", loc=(x + 1.5 * i - 1, 2.5, 1))
        wobble(pole, (x + 1.5 * i - 1, 2.5, 1), (0.5, 0.4, 0.3))
        ik_case(name, x + 1.5 * i, pole_target=pole, pole_angle=0.4, **props)


@case
def ik_locks_one(x):
    # Bones free about one axis, posed away from their rest.
    bones = {"root": dict(lock_ik_x=True, lock_ik_y=True), "mid": dict(lock_ik_y=True, lock_ik_z=True)}
    ik_case("ik_lock_one", x, reach=1.2, rig=ik_rig("ik_lock_one", x, bones=bones))


@case
def ik_shared(x):
    # Two IK constraints whose chains share bones: one from the same root, one rooted at the middle bone.
    for i, n in enumerate([0, 1]):
        name = "ik_shared_%d" % i
        ao = ik_case(name, x + 1.5 * i).id_data
        t = ik_target(name + "_t2", x + 1.5 * i - 0.5, 0.8)
        add(ao.pose.bones["mid"], "IK", target=t, chain_count=n)


# ---- settings that change what a constraint does ----
CASES = FIXTURES["settings_b52"]


def turned(name, x, order="XYZ", amp=1.6):
    """An empty turning far enough that its Euler angles' other solution matters, in the given rotation order."""
    o = empty(name, loc=(x, 0.2, 0.1), scale=(0.9, 1.1, 1.3))
    o.rotation_mode = order
    wobble(o, (x, 0.2, 0.1), (0.8, 0.9, 0.7))
    wobble(o, (0.4, 1.1, 1.7), (amp, amp, amp), "rotation_euler")
    return o


@case
def same_axes(x):
    t = target("same_axes_t", x)
    for i, (track, up) in enumerate([("TRACK_X", "UP_X"), ("TRACK_Y", "UP_Y"), ("TRACK_Z", "UP_Z"), ("TRACK_NEGATIVE_X", "UP_X"), ("TRACK_NEGATIVE_Y", "UP_Y"), ("TRACK_NEGATIVE_Z", "UP_Z")]):
        add(owner("same_axes_track_%d" % i, x + 0.3 * i), "TRACK_TO", target=t, track_axis=track, up_axis=up)
    c = curve("same_axes_c", x)
    for i, (track, up, follow) in enumerate([("FORWARD_X", "UP_X", True), ("FORWARD_Y", "UP_Y", True), ("FORWARD_Z", "UP_Z", True), ("TRACK_NEGATIVE_Z", "UP_Z", True), ("FORWARD_X", "UP_X", False)]):
        add(owner("same_axes_path_%d" % i, x + 0.3 * i), "FOLLOW_PATH", target=c, use_fixed_location=True, offset_factor=0.4, use_curve_follow=follow, forward_axis=track, up_axis=up)


CHILD_OF_CHANNELS = [kind + "_" + a for kind in ("location", "rotation", "scale") for a in "xyz"]


@case
def child_of_channels(x):
    t = target("child_of_channels_t", x)
    t.scale = (1.2, 0.8, 1.1)
    inverse = mathutils.Matrix.LocRotScale((0.7, -0.4, 0.5), mathutils.Euler((0.6, -0.5, 0.8)), (0.7, 1.4, 1.2))
    off = [["location_x"], ["location_y", "location_z"], CHILD_OF_CHANNELS[:3], CHILD_OF_CHANNELS[3:], ["rotation_z", "scale_y"], ["location_z", "rotation_x", "rotation_y", "scale_x", "scale_z"]]
    for i, names in enumerate(off):
        for k, inv in enumerate([mathutils.Matrix(), inverse]):
            c = add(owner("child_of_channels_%d_%d" % (i, k), x + 0.3 * i), "CHILD_OF", target=t, set_inverse_pending=False, **{"use_" + n: False for n in names})
            c.inverse_matrix = inv
    for space in ("POSE", "WORLD", "LOCAL"):
        ao = armature("child_of_channels_bone_" + space.lower(), x + 2)
        c = add(ao.pose.bones["mid"], "CHILD_OF", target=t, owner_space=space, set_inverse_pending=False, use_location_x=False, use_rotation_y=False)
        c.inverse_matrix = inverse
    o = owner("child_of_channels_local", x)
    o.parent = empty("child_of_channels_parent", loc=(x, 0, 1), rot=(0.4, 0.1, -0.2), scale=(1.2, 1.2, 1.2))
    c = add(o, "CHILD_OF", target=t, owner_space="LOCAL", set_inverse_pending=False, use_location_x=False, use_rotation_y=False)
    c.inverse_matrix = inverse


@case
def copy_rotation_axes(x):
    t = turned("copy_rotation_axes_t", x)
    axes = [dict(use_x=False, use_y=False), dict(use_z=False), dict(use_y=False, invert_x=True)]
    for mix in ("REPLACE", "ADD", "BEFORE", "AFTER"):
        for i, props in enumerate(axes + ([dict(), dict(invert_y=True)] if mix == "ADD" else [])):
            # The larger turn of the owners copying every axis brings the target's other Euler solution nearer them.
            o = turned("copy_rotation_axes_%s_%d" % (mix.lower(), i), x + 0.3 * i, amp=-2.2 if i < 3 else 4.5)
            add(o, "COPY_ROTATION", target=t, mix_mode=mix, euler_order=("AUTO", "ZYX", "YXZ", "AUTO", "XZY")[i], **props)


@case
def floor_directions(x):
    t = target("floor_directions_t", x)
    i = 0
    for d in ("FLOOR_NEGATIVE_X", "FLOOR_NEGATIVE_Y", "FLOOR_NEGATIVE_Z", "FLOOR_Y"):
        for rot in (False, True):
            for off in (0.4, -0.3):
                add(owner("floor_directions_%d" % i, x + 1), "FLOOR", target=t, floor_location=d, use_rotation=rot, offset=off)
                i += 1


@case
def pivot_ranges(x):
    t = target("pivot_ranges_t", x)
    for i, (order, r) in enumerate([("ZYX", "NX"), ("ZYX", "Z"), ("YXZ", "Y"), ("YXZ", "NZ"), ("XZY", "X"), ("XYZ", "NY")]):
        add(turned("pivot_ranges_%d" % i, x + 0.3 * i, order), "PIVOT", target=t, rotation_range=r, offset=(0.2, 0, 0.1))


# ---- paths of curves whose modifiers move their control points ----
CASES = FIXTURES["deformed_paths_b52"]


def still_curve(name, x, **kw):
    """curve without its own animation, so only what its modifiers read moves its path."""
    c = curve(name, x, **kw)
    c.animation_data_clear()
    c.location, c.rotation_euler = (x, 0.2, 0.1), (0.2, -0.1, 0.3)
    return c


def hook(c, indices, o, bone="", **props):
    """Hooks the control points indices of c to o, or its bone, where it stands at the first frame."""
    m = c.modifiers.new("Hook", "HOOK")
    m.object, m.subtarget = o, bone
    m.vertex_indices_set(indices)
    bpy.context.scene.frame_set(FRAMES[0])
    w = o.matrix_world @ o.pose.bones[bone].matrix if bone else o.matrix_world
    m.matrix_inverse = (c.matrix_world.inverted() @ w).inverted()
    for k, v in props.items():
        setattr(m, k, v)
    return m


def hook_target(name, loc):
    e = empty(name, loc=loc)
    wobble(e, loc, (0.8, 0.9, 1.1))
    wobble(e, (0.1, 0.2, 0.3), (0.5, 0.4, 0.6), "rotation_euler")
    return e


def followers(name, x, c, ik=True):
    """Owners without animation of their own on the path of c: two Follow Path, a Clamp To and the bones of a Spline IK chain."""
    for i, f in enumerate((0.35, 0.8)):
        o = empty("%s_follow_%d" % (name, i), loc=(0.1, 0.2, 0.1), rot=(0.1, 0.25, -0.3), scale=(0.9, 1.1, 1.3))
        add(o, "FOLLOW_PATH", target=c, use_fixed_location=True, offset_factor=f, use_curve_follow=True, use_curve_radius=i == 1)
    o = empty(name + "_clamp", loc=(x + 1.4, 1, 0.1), rot=(0.1, 0.25, -0.3))
    add(o, "CLAMP_TO", target=c)
    if ik:
        ao = armature(name + "_ik", x)
        ao.animation_data_clear()
        add(ao.pose.bones["tip"], "SPLINE_IK", target=c, chain_count=3)


@case
def path_hooks(x):
    # A point's handles hooked to an empty, another point to a bone; the curve's bevel gives the importer a mesh to draw.
    c = still_curve("path_hooks_c", x)
    c.data.bevel_depth, c.data.bevel_resolution = 0.05, 0
    hook(c, [3, 4, 5], hook_target("path_hooks_t", (x + 1, 0.8, 0.6)), strength=0.8)
    rig = armature("path_hooks_rig", x + 1)
    hook(c, [10], rig, "mid", falloff_type="SMOOTH", falloff_radius=3)
    followers("path_hooks", x, c)


@case
def path_own_rig(x):
    # The usual Spline IK rig: the curve hangs from the armature and a control bone of the same armature moves it.
    ao = armature("path_own_rig", x)
    c = still_curve("path_own_rig_c", 0)
    c.parent = ao
    hook(c, [6, 7, 8], ao, "ctl")
    add(ao.pose.bones["tip"], "SPLINE_IK", target=c, chain_count=3)


@case
def path_constrained_hook(x):
    # The hook's own place comes from a constraint, and the curve is keyed as well.
    t = hook_target("path_constrained_hook_t", (x + 1, 1.8, 0.4))
    e = empty("path_constrained_hook_e", loc=(x, 0, 0))
    add(e, "COPY_LOCATION", target=t, use_offset=True)
    c = curve("path_constrained_hook_c", x, kind="NURBS")
    hook(c, [2, 3], e)
    followers("path_constrained_hook", x, c, ik=False)


@case
def path_lattice(x):
    # A lattice on the spline, itself moved by a hook and by an armature's bone envelopes.
    lt = bpy.data.lattices.new("path_lattice_l")
    lt.points_u, lt.points_v, lt.points_w = 3, 3, 2
    lo = bpy.data.objects.new("path_lattice_l", lt)
    bpy.context.scene.collection.objects.link(lo)
    lo.location, lo.scale = (x + 1, 1.5, 0.2), (4, 4, 3)
    hook(lo, [2, 5], hook_target("path_lattice_t", (x + 2.5, 0.5, 0.3)))
    rig = armature("path_lattice_rig", x)
    m = lo.modifiers.new("Armature", "ARMATURE")
    m.object, m.use_bone_envelopes = rig, True
    for b in rig.data.bones:
        b.envelope_distance = 1.5
    c = still_curve("path_lattice_c", x, kind="POLY")
    m = c.modifiers.new("Lattice", "LATTICE")
    m.object, m.use_apply_on_spline = lo, True
    followers("path_lattice", x, c, ik=False)


@case
def path_envelopes(x):
    # An armature on the spline moves its points by its bones' envelopes, as a curve has no vertex groups.
    rig = armature("path_envelopes_rig", x)
    for i, b in enumerate(rig.data.bones):
        b.envelope_distance, b.envelope_weight = 0.9 + 0.3 * i, 1 - 0.2 * i
    c = still_curve("path_envelopes_c", x)
    c.location.y = 1.2
    m = c.modifiers.new("Armature", "ARMATURE")
    m.object, m.use_bone_envelopes, m.use_apply_on_spline = rig, True, True
    followers("path_envelopes", x, c, ik=False)


@case
def path_order(x):
    # Which modifiers reach the path: a hook does after one that makes geometry, and then so do the deform modifiers before that one, but none after it; a hook after a Smooth modifier does not.
    group = bpy.data.node_groups.new("path_order", "GeometryNodeTree")
    group.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    group.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    group.links.new(group.nodes.new("NodeGroupInput").outputs[0], group.nodes.new("NodeGroupOutput").inputs[0])
    for i, stack in enumerate(["array hook", "cast array cast+ hook", "smooth hook", "hook smooth hook", "array cast+", "cast+ cast", "nodes hook", "nodes cast+", "empty cast+", "hidden"]):
        c = still_curve("path_order_c%d" % i, x, kind="POLY", dims="2D" if i == 0 else "3D")
        t = hook_target("path_order_t%d" % i, (x + 2, 1.6, 0.4))
        for kind in stack.split():
            if kind in ("hook", "hidden"):
                hook(c, [2, 3], t).show_viewport = kind == "hook"
            elif kind.startswith("cast"):
                m = c.modifiers.new("Cast", "CAST")
                m.factor, m.use_apply_on_spline = 0.6, kind == "cast+"
            else:
                m = c.modifiers.new(kind, {"array": "ARRAY", "smooth": "SMOOTH", "nodes": "NODES", "empty": "NODES"}[kind])
                if kind == "nodes":
                    m.node_group = group
        o = empty("path_order_%d" % i)
        add(o, "FOLLOW_PATH", target=c, use_fixed_location=True, offset_factor=0.55)


@case
def path_wave(x):
    c = still_curve("path_wave_c", x)
    m = c.modifiers.new("Wave", "WAVE")
    m.use_apply_on_spline, m.height, m.time_offset = True, 0.6, -20
    followers("path_wave", x, c, ik=False)


@case
def path_parents(x):
    # Children moved along the path of a hooked curve parent, some with the same track and up axes.
    c = still_curve("path_parents_c", x)
    c.data.use_path, c.data.use_path_follow, c.data.eval_time = True, True, 45
    hook(c, [3, 4, 5], hook_target("path_parents_t", (x + 1, 0.8, 0.6)))
    for i, (track, up) in enumerate([("POS_Y", "Z"), ("POS_X", "X"), ("NEG_Y", "Y"), ("POS_Z", "Z"), ("NEG_Z", "Z")]):
        o = empty("path_parents_%d" % i, loc=(0.1, 0.2, 0.3), rot=(0.1, 0.25, -0.3))
        o.parent, o.track_axis, o.up_axis = c, track, up


def main():
    name = ARGS[1] if len(ARGS) > 1 else "constraints_b52"
    reset()
    for i, fn in enumerate(FIXTURES[name]):
        fn(i * 6.0)
    if name == "constraints_b52":
        cube()
    save(name)
    shutil.rmtree(os.path.join(OUT, "tracking_clip"), ignore_errors=True)


def cube():
    # A cube hanging from a constrained bone gives the importer a mesh to draw and checks a child of a constrained bone.
    me = bpy.data.meshes.new("cube")
    v = [(x, y, z) for x in (-0.1, 0.1) for y in (-0.1, 0.1) for z in (-0.1, 0.1)]
    me.from_pydata(v, [], [(0, 1, 3, 2), (4, 6, 7, 5), (0, 4, 5, 1), (2, 3, 7, 6), (0, 2, 6, 4), (1, 5, 7, 3)])
    cube = bpy.data.objects.new("cube", me)
    bpy.context.scene.collection.objects.link(cube)
    cube.parent, cube.parent_type, cube.parent_bone = bpy.data.objects["bone_copy"], "BONE", "tip"
    cube.location = (0.2, 0.1, -0.3)


def save(name):
    sc = bpy.context.scene
    sc.frame_set(3)
    bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, name + ".blend"), compress=True)
    if os.path.exists(os.path.join(OUT, name + ".blend1")):
        os.remove(os.path.join(OUT, name + ".blend1"))
    golden = {"blender": bpy.app.version_string, "frames": {}}
    for f in FRAMES:
        sc.frame_set(f)
        objs = {}
        for o in sc.objects:
            e = {"world": [round(v, 6) for col in o.matrix_world.col for v in col]}
            if o.pose is not None:
                e["pose"] = {pb.name: [round(v, 6) for col in pb.matrix.col for v in col] for pb in o.pose.bones}
            objs[o.name] = e
        golden["frames"][str(f)] = objs
    with open(os.path.join(OUT, name + ".json"), "w") as fh:
        json.dump(golden, fh, separators=(",", ":"))


main()

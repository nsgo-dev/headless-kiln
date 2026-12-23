# Builds the armature fixtures of testdata/deform/bones, each a .blend file and a .json of what Blender 5.2 does with it, recorded through bpy alone so the importer can be held to Blender's own deformation:
#
#   bones_<suffix>: one armature per bone inheritance setting (Inherit Rotation on and off with each Inherit Scale mode, and Local Location off), each a chain G > P > C > T whose bone C carries the setting, posed and keyed so its parents turn and scale, and a box the armature deforms along the chain.
#   bbones_<suffix>: B-Bones deforming boxes: a connected chain with Automatic handles, a rest curve and keyed B-Bone values; one with custom Tangent and Absolute handles that use their handles' scale, ease and end roll; one between Relative handles; and one mapping vertices along its curve.
#   multiarm_<suffix>: boxes deformed by two Armature modifiers in turn, each naming its own armature, one of whose bones is a B-Bone: one box whose vertex groups split it between the two armatures' bones, one whose middle both armatures weigh, and one whose two modifiers name the same armature.
#   afterarm_<suffix>: boxes an armature deforms with a deform modifier after its Armature modifier (Corrective Smooth, Displace), which Blender runs on the posed mesh, and one with a Smooth modifier before it.
#   restpos_<suffix>: two keyed chains, each bending a box, for the armature's Pose Position or Rest Position switch (pose_position): RestRig is saved in Rest Position, so Blender poses none of its bones, neither its keyed bone RestLo nor RestHi, posed without a key and turned by a Damped Track constraint, nor moves the box RestChild parented to RestHi; ToggleRig's data action keys the switch to Rest Position at frame 2 and back at frame 3, its bone TogLo keyed with Bezier curves and TogHi with CONSTANT ones.
#   bbrigs_<suffix>: random rigs of B-Bones and plain bones with random B-Bone settings and handles, without meshes; its .json also records every B-Bone's segment matrices at rest and posed (segments).
#
# The .json holds, at each frame of the scene, where Blender puts every vertex of each deformed mesh in the world, in its vertex order, with the frame the file is saved on.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_bones_fixtures.py -- <testdata dir>/deform/bones <suffix> [fixture]
import bmesh
import bpy
import json
import os
import random
import sys

from mathutils import Vector

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]
ONLY = args[2] if len(args) > 2 else None
FRAMES = range(1, 5)
SAVED = 3


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.preferences.filepaths.save_version = 0
    sc = bpy.context.scene
    sc.render.fps = 24
    sc.frame_start, sc.frame_end = FRAMES[0], FRAMES[-1]
    return sc


def link(ob):
    bpy.context.scene.collection.objects.link(ob)
    return ob


def box(name, size, rings, at):
    # A box of the given size, centred at at, cut across its length (Y) into rings loops so it bends along it.
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=1.0)
    for v in bm.verts:
        v.co = Vector((v.co.x * size[0] + at[0], v.co.y * size[1] + at[1], v.co.z * size[2] + at[2]))
    for k in range(1, rings + 1):
        y = at[1] - size[1] / 2 + size[1] * k / (rings + 1)
        geom = bm.verts[:] + bm.edges[:] + bm.faces[:]
        bmesh.ops.bisect_plane(bm, geom=geom, plane_co=(0, y, 0), plane_no=(0, 1, 0))
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    return link(bpy.data.objects.new(name, me))


def tent_groups(ob, names, starts):
    # Weighs each vertex between the bones whose spans along Y start at starts, falling linearly from each bone's middle to its neighbours'.
    mids = [starts[i] + 0.5 * (starts[i + 1] - starts[i]) for i in range(len(names))]
    groups = [ob.vertex_groups.new(name=n) for n in names]
    for v in ob.data.vertices:
        y = v.co.y
        if y <= mids[0]:
            groups[0].add([v.index], 1.0, "REPLACE")
            continue
        if y >= mids[-1]:
            groups[-1].add([v.index], 1.0, "REPLACE")
            continue
        for i in range(len(mids) - 1):
            if mids[i] <= y <= mids[i + 1]:
                t = (y - mids[i]) / (mids[i + 1] - mids[i])
                groups[i].add([v.index], round(1 - t, 4), "REPLACE")
                groups[i + 1].add([v.index], round(t, 4), "REPLACE")
                break


def key_pose(rig, frames):
    # Keys each named pose bone's channels at each frame: frames maps a frame to {bone: (location, euler, scale)}.
    for f, bones in frames.items():
        for name, (loc, rot, scale) in bones.items():
            pb = rig.pose.bones[name]
            pb.rotation_mode = "XYZ"
            pb.location, pb.rotation_euler, pb.scale = loc, rot, scale
            for path in ("location", "rotation_euler", "scale"):
                pb.keyframe_insert(path, frame=f)


# Each inheritance case: its name, Inherit Rotation, Inherit Scale and Local Location of bone C, whether bone G scales unevenly (so P's pose shears), whether C turns from its own pose, and whether C's rest is turned from P's. A case Blender poses with a shear glTF cannot hold is marked so.
INHERIT = [
    ("Full", True, "FULL", True, True, True, True),
    ("FixShear", True, "FIX_SHEAR", True, True, False, True),
    ("Average", True, "AVERAGE", True, True, True, True),
    ("None", True, "NONE", True, True, True, True),
    ("NoneLegacy", True, "NONE_LEGACY", True, False, True, True),
    ("Aligned", True, "ALIGNED", True, True, True, True),
    ("NoRotFull", False, "FULL", True, True, False, False),
    ("NoRotFixShear", False, "FIX_SHEAR", True, True, False, True),
    ("NoRotAverage", False, "AVERAGE", True, True, True, True),
    ("NoRotNone", False, "NONE", True, True, True, True),
    ("NoRotNoneLegacy", False, "NONE_LEGACY", True, True, True, True),
    ("NoRotAligned", False, "ALIGNED", True, True, True, True),
    ("NoLocal", True, "FULL", False, True, True, True),
    ("NoRotNoLocal", False, "NONE", False, True, True, True),
    # Fix Shear under a sheared parent with C turned leaves C sheared in the armature's space too.
    ("ShearFixShear", True, "FIX_SHEAR", True, True, True, True),
]


def build_inherit():
    for i, (name, rot, scale, local, uneven, turns, turned) in enumerate(INHERIT):
        x = 3.0 * i
        arm = bpy.data.armatures.new("Inh%sData" % name)
        rig = link(bpy.data.objects.new("Inh" + name, arm))
        rig.location = (x, 0, 0)
        bpy.context.view_layer.objects.active = rig
        bpy.ops.object.mode_set(mode="EDIT")
        g = arm.edit_bones.new("G")
        g.head, g.tail, g.roll = (0, 0, 0), (0, 1, 0), 0.2
        p = arm.edit_bones.new("P")
        p.head, p.tail, p.roll, p.parent = (0, 1.05, 0), (0, 2, 0), 0.0, g
        c = arm.edit_bones.new("C")
        c.parent = p
        if turned:
            c.head, c.tail, c.roll = (0.1, 2.1, 0), (0.15, 3, 0.25), 0.5
        else:
            c.head, c.tail, c.roll = (0, 2.1, 0), (0, 3, 0), 0.0
        t = arm.edit_bones.new("T")
        t.head, t.tail, t.parent, t.use_connect = c.tail, c.tail + Vector((0.1, 1, -0.2)), c, True
        bpy.ops.object.mode_set(mode="OBJECT")
        b = arm.bones["C"]
        b.use_inherit_rotation, b.inherit_scale, b.use_local_location = rot, scale, local
        frames = {}
        for f in FRAMES:
            k = f - 1
            gs = (1 + 0.15 * k, 1 - 0.1 * k, 1 + 0.25 * k) if uneven else (1 + 0.1 * k,) * 3
            frames[f] = {
                "G": ((0, 0.05 * k, 0), (0.1 * k, 0.2 - 0.05 * k, 0.15 * k), gs),
                "P": ((0.02 * k, 0, -0.03 * k), (0.3 - 0.1 * k, 0.2 * k, 0.4 + 0.05 * k), (1.2 - 0.05 * k, 0.8 + 0.1 * k, 1.1)),
                "C": ((0.1, 0.05 * k, -0.08), (0.2 * k - 0.1, 0.1, 0.3 - 0.1 * k) if turns else (0, 0, 0), (0.9, 1.1 + 0.05 * k, 1.2)),
                "T": ((0, 0, 0), (0.25, -0.1 * k, 0.2), (1, 1, 1)),
            }
        key_pose(rig, frames)
        ob = box("InhMesh" + name, (0.4, 4.1, 0.4), 15, (x, 2.05, 0))
        tent_groups(ob, ["G", "P", "C", "T"], [0, 1.05, 2.1, 3, 4.1])
        m = ob.modifiers.new("Armature", "ARMATURE")
        m.object = rig

def edit_chain(rig, bones):
    # Adds edit bones: each (name, head, tail, roll, parent, connected, edit B-Bone settings).
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    arm = rig.data
    for name, head, tail, roll, parent, connect, settings in bones:
        e = arm.edit_bones.new(name)
        e.head, e.tail, e.roll = head, tail, roll
        if parent:
            e.parent, e.use_connect = arm.edit_bones[parent], connect
        for k, v in settings.items():
            setattr(e, k, v)
    bpy.ops.object.mode_set(mode="OBJECT")


def key_bbone(rig, frames):
    # Keys pose bones' B-Bone values at each frame: frames maps a frame to {bone: {property: value}}.
    for f, bones in frames.items():
        for name, props in bones.items():
            pb = rig.pose.bones[name]
            for k, v in props.items():
                setattr(pb, k, v)
                pb.keyframe_insert(k, frame=f)


def bbone_rig(name, x, bones):
    arm = bpy.data.armatures.new(name + "Data")
    rig = link(bpy.data.objects.new(name, arm))
    rig.location = (x, 0, 0)
    edit_chain(rig, bones)
    return rig


def bbone_mesh(name, rig, x, length, groups, starts):
    ob = box(name, (0.5, length, 0.5), 23, (x, length / 2, 0))
    tent_groups(ob, groups, starts)
    m = ob.modifiers.new("Armature", "ARMATURE")
    m.object = rig
    return ob


def build_bbones():
    # A chain of three connected B-Bones with Automatic handles, a rest curve and keyed B-Bone values.
    rig = bbone_rig("BBAuto", 0, [
        ("A", (0, 0, 0), (0, 1.5, 0), 0.0, None, False, {"bbone_segments": 4}),
        ("B", (0, 1.5, 0), (0.2, 3, 0.1), 0.3, "A", True, {"bbone_segments": 3, "bbone_curveinx": 0.1, "bbone_rollin": 0.2, "bbone_easein": 1.3, "bbone_scalein": (1.1, 1.0, 0.9)}),
        ("C", (0.2, 3, 0.1), (0.1, 4.5, -0.1), -0.2, "B", True, {"bbone_segments": 5}),
    ])
    rig.data.bones["C"].use_scale_easing = True
    rig.data.bones["C"].bbone_scaleout = (1.0, 0.8, 1.0)
    frames = {}
    for f in FRAMES:
        k = f - 1
        frames[f] = {
            "A": ((0, 0, 0), (0.1 * k, 0.05, -0.15 * k), (1, 1, 1)),
            "B": ((0, 0, 0), (0.3 - 0.1 * k, 0.2 * k, 0.25), (1, 1, 1)),
            "C": ((0, 0, 0), (-0.2 * k, 0.1, 0.3 * k), (1.1, 1 - 0.05 * k, 1.1)),
        }
    key_pose(rig, frames)
    key_bbone(rig, {f: {
        "B": {"bbone_curveinx": 0.1 * (f - 2), "bbone_curveoutz": 0.2 - 0.1 * f, "bbone_rollin": 0.3 * (f - 1), "bbone_rollout": -0.2 * f, "bbone_easein": 0.1 * f, "bbone_easeout": -0.1 * (f - 1), "bbone_scalein": (1 + 0.1 * f, 1.2, 1), "bbone_scaleout": (0.9, 1 - 0.05 * f, 1.1)},
        "C": {"bbone_curveinz": 0.15 * f, "bbone_rollout": 0.4},
    } for f in FRAMES})
    bbone_mesh("BBAutoMesh", rig, 0, 4.5, ["A", "B", "C"], [0, 1.5, 3, 4.5])

    # A B-Bone whose custom handles are a plain control bone (Tangent, its scale and ease used) and another B-Bone (Absolute), with the start handle's end roll inherited.
    rig = bbone_rig("BBCustom", 4, [
        ("Root", (0, -1, 0), (0, 0, 0), 0.0, None, False, {}),
        ("In", (0, -0.5, 0.5), (0, 0.5, 0.5), 0.0, "Root", False, {"bbone_rollout": 0.2}),
        ("D", (0, 0, 0), (0, 4, 0), 0.1, "Root", True, {"bbone_segments": 6, "bbone_curveoutx": -0.2}),
        ("Out", (0, 4, 0.5), (0, 5, 0.5), 0.0, "Root", False, {"bbone_segments": 2}),
    ])
    d = rig.data.bones["D"]
    d.bbone_handle_type_start, d.bbone_custom_handle_start = "TANGENT", rig.data.bones["In"]
    d.bbone_handle_type_end, d.bbone_custom_handle_end = "ABSOLUTE", rig.data.bones["Out"]
    d.bbone_handle_use_scale_start, d.bbone_handle_use_ease_start = (True, True, True), True
    d.bbone_handle_use_scale_end, d.bbone_handle_use_ease_end = (False, True, False), True
    d.use_endroll_as_inroll = True
    frames = {}
    for f in FRAMES:
        k = f - 1
        frames[f] = {
            "Root": ((0, 0, 0), (0, 0, 0.1 * k), (1, 1, 1)),
            "In": ((0.1 * k, 0, -0.05 * k), (0.4 * k, 0.2, -0.3 * k), (1 + 0.1 * k,) * 3),
            "Out": ((-0.2 * k, 0.1 * k, 0), (-0.3 * k, 0.1 * k, 0.5 * k), (1 - 0.1 * k,) * 3),
            "D": ((0, 0, 0), (0.05 * k, 0, 0), (1, 1, 1)),
        }
    key_pose(rig, frames)
    key_bbone(rig, {f: {"Out": {"bbone_rollout": 0.1 * f}} for f in FRAMES})
    bbone_mesh("BBCustomMesh", rig, 4, 4.0, ["D"], [0, 4.0])

    # Relative handles on a B-Bone between two moving control bones.
    rig = bbone_rig("BBRelative", 8, [
        ("Lo", (0, -0.3, 0), (0, 0.3, 0), 0.0, None, False, {}),
        ("E", (0, 0, 0), (0, 3, 0), 0.0, None, False, {"bbone_segments": 5}),
        ("Hi", (0, 2.7, 0), (0, 3.3, 0), 0.0, None, False, {}),
    ])
    e = rig.data.bones["E"]
    e.bbone_handle_type_start, e.bbone_custom_handle_start = "RELATIVE", rig.data.bones["Lo"]
    e.bbone_handle_type_end, e.bbone_custom_handle_end = "RELATIVE", rig.data.bones["Hi"]
    frames = {}
    for f in FRAMES:
        k = f - 1
        frames[f] = {
            "Lo": ((0.3 * k, 0, 0.1 * k), (0.2 * k, 0, 0), (1, 1, 1)),
            "Hi": ((-0.2 * k, 0, 0.3 * k), (0, 0.3 * k, 0), (1, 1, 1)),
            "E": ((0, 0, 0), (0, 0.1 * k, 0), (1, 1, 1)),
        }
    key_pose(rig, frames)
    bbone_mesh("BBRelativeMesh", rig, 8, 3.0, ["E"], [0, 3.0])

    # A B-Bone mapping vertices along its curve, which kiln maps along the straight bone.
    rig = bbone_rig("BBCurved", 12, [
        ("F", (0, 0, 0), (0, 3, 0), 0.0, None, False, {"bbone_segments": 4}),
    ])
    rig.data.bones["F"].bbone_mapping_mode = "CURVED"
    key_bbone(rig, {f: {"F": {"bbone_curveinx": 0.3 * f, "bbone_curveoutx": 0.3 * f}} for f in FRAMES})
    bbone_mesh("BBCurvedMesh", rig, 12, 3.0, ["F"], [0, 3.0])


def build_bbrigs():
    # Random rigs of five bones, B-Bones and plain bones, connected or not, with random B-Bone settings, handle types and custom handles, posed with uniform scales; segments() records Blender's segment matrices.
    rnd = random.Random(3)
    R = lambda a: rnd.uniform(-a, a)
    types = ("AUTO", "ABSOLUTE", "RELATIVE", "TANGENT")
    names = ["A", "B", "C", "D", "E"]
    for k in range(24):
        bones = []
        tails = {}
        for i, n in enumerate(names):
            par = None if i == 0 else (names[i - 1] if n != "E" else "B")
            conn = par is not None and rnd.random() < 0.6
            head = tails[par] if conn else Vector((R(1), R(1) + i, R(1)))
            tail = head + Vector((R(0.5), 1 + R(0.5), R(0.5)))
            tails[n] = tail
            seg = rnd.choice([1, 2, 3, 5]) if k % 2 else rnd.choice([2, 3, 5])
            settings = {"bbone_segments": seg, "bbone_curveinx": R(0.2), "bbone_curveinz": R(0.2), "bbone_curveoutx": R(0.2), "bbone_curveoutz": R(0.2), "bbone_rollin": R(0.3), "bbone_rollout": R(0.3), "bbone_easein": 1 + R(0.3), "bbone_easeout": 1 + R(0.3), "bbone_scalein": (1 + R(0.2), 1 + R(0.2), 1 + R(0.2)), "bbone_scaleout": (1 + R(0.2), 1 + R(0.2), 1 + R(0.2))}
            bones.append((n, tuple(head), tuple(tail), R(1), par, conn, settings))
        rig = bbone_rig("Rig%02d" % k, 0, bones)
        for n, head, tail, roll, par, conn, settings in bones:
            b = rig.data.bones[n]
            scale = (rnd.random() < 0.3, rnd.random() < 0.3, rnd.random() < 0.3)
            b.bbone_handle_type_start, b.bbone_handle_type_end = rnd.choice(types), rnd.choice(types)
            b.bbone_handle_use_scale_start, b.bbone_handle_use_scale_end = scale, scale[::-1]
            b.bbone_handle_use_ease_start, b.bbone_handle_use_ease_end = rnd.random() < 0.3, rnd.random() < 0.3
            b.use_endroll_as_inroll, b.use_scale_easing = rnd.random() < 0.3, rnd.random() < 0.3
            if b.bbone_handle_type_start != "AUTO":
                b.bbone_custom_handle_start = rig.data.bones[rnd.choice([x for x in names if x != n])]
            if b.bbone_handle_type_end != "AUTO":
                b.bbone_custom_handle_end = rig.data.bones[rnd.choice([x for x in names if x != n])]
            pb = rig.pose.bones[n]
            pb.rotation_mode = "XYZ"
            u = 1 + R(0.25)
            pb.rotation_euler, pb.scale = (R(0.5), R(0.5), R(0.5)), (u, u, u)
            if not conn:
                pb.location = (R(0.2), R(0.2), R(0.2))
            for prop in ("bbone_curveinx", "bbone_curveinz", "bbone_curveoutx", "bbone_curveoutz"):
                setattr(pb, prop, R(0.2))
            pb.bbone_rollin, pb.bbone_rollout, pb.bbone_easein, pb.bbone_easeout = R(0.3), R(0.3), R(0.3), R(0.3)
            pb.bbone_scalein, pb.bbone_scaleout = (1 + R(0.2), 1 + R(0.2), 1 + R(0.2)), (1 + R(0.2), 1 + R(0.2), 1 + R(0.2))


def build_multiarm():
    # Two keyed armatures, two connected bones each, and boxes along both that two Armature modifiers deform in turn.
    rigs = {}
    for name, y0, settings in (("ArmLow", 0, {}), ("ArmHigh", 2, {"bbone_segments": 3, "bbone_curveinx": 0.2})):
        rig = bbone_rig(name, 0, [
            (name + "A", (0, y0, 0), (0, y0 + 1, 0), 0.0, None, False, {}),
            (name + "B", (0, y0 + 1, 0), (0, y0 + 2, 0), 0.0, name + "A", True, settings),
        ])
        rigs[name] = rig
    key_pose(rigs["ArmLow"], {f: {
        "ArmLowA": ((0, 0, 0), (0.1 * (f - 1), 0, 0.2 * (f - 1)), (1, 1, 1)),
        "ArmLowB": ((0, 0, 0), (0, 0.1 * (f - 1), -0.3 * (f - 1)), (1, 1, 1)),
    } for f in FRAMES})
    key_pose(rigs["ArmHigh"], {f: {
        "ArmHighA": ((0.05 * (f - 1), 0, 0), (-0.2 * (f - 1), 0.1, 0), (1, 1, 1)),
        "ArmHighB": ((0, 0, 0), (0.3 * (f - 1), 0, 0.1 * (f - 1)), (1, 1 + 0.1 * (f - 1), 1)),
    } for f in FRAMES})
    for x, name, arms, overlap in ((2, "MultiSplit", ("ArmLow", "ArmHigh"), False), (4, "MultiOverlap", ("ArmLow", "ArmHigh"), True), (6, "MultiTwice", ("ArmLow", "ArmLow"), False)):
        ob = box(name, (0.5, 4.0, 0.5), 23, (0, 2.0, 0))
        ob.location.x = x
        bones = ["ArmLowA", "ArmLowB", "ArmHighA", "ArmHighB"]
        groups = {n: ob.vertex_groups.new(name=n) for n in bones}
        for v in ob.data.vertices:
            k = min(3, int(v.co.y))
            groups[bones[k]].add([v.index], 1.0, "REPLACE")
            if overlap and 1.5 < v.co.y < 2.5:
                groups["ArmLowB"].add([v.index], 0.5, "REPLACE")
                groups["ArmHighA"].add([v.index], 0.5, "REPLACE")
        for i, arm in enumerate(arms):
            m = ob.modifiers.new("Armature%d" % i, "ARMATURE")
            m.object = rigs[arm]


def build_afterarm():
    # A keyed chain of two bones bending three boxes: two with a deform modifier after the Armature modifier, one with a Smooth modifier before it.
    rig = bbone_rig("AfterRig", 0, [
        ("Lo", (0, 0, 0), (0, 1.5, 0), 0.0, None, False, {}),
        ("Hi", (0, 1.5, 0), (0, 3, 0), 0.0, "Lo", True, {}),
    ])
    key_pose(rig, {f: {
        "Lo": ((0, 0, 0), (0.1 * (f - 1), 0, 0.15 * (f - 1)), (1, 1, 1)),
        "Hi": ((0, 0, 0), (0.3 * (f - 1), 0.1 * (f - 1), -0.4 * (f - 1)), (1, 1, 1)),
    } for f in FRAMES})
    for x, name, kind, after in ((0, "AfterCorrective", "CORRECTIVE_SMOOTH", True), (2, "AfterDisplace", "DISPLACE", True), (4, "BeforeSmooth", "SMOOTH", False)):
        ob = box(name, (0.5, 3.0, 0.5), 15, (x, 1.5, 0))
        tent_groups(ob, ["Lo", "Hi"], [0, 1.5, 3])
        if not after:
            m = ob.modifiers.new("Smooth", kind)
            m.factor, m.iterations = 0.5, 3
        a = ob.modifiers.new("Armature", "ARMATURE")
        a.object = rig
        if after:
            m = ob.modifiers.new(kind.title().replace("_", ""), kind)
            if kind == "DISPLACE":
                m.strength = 0.2
            else:
                m.factor, m.iterations = 0.5, 5


def build_restpos():
    # RestRig and ToggleRig, each a chain Lo > Hi whose Lo is keyed, bending a box.
    for name, rig_name, x in (("Rest", "RestRig", 0), ("Tog", "ToggleRig", 3)):
        rig = bbone_rig(name, x, [
            (name + "Lo", (0, 0, 0), (0, 1.5, 0), 0.0, None, False, {}),
            (name + "Hi", (0, 1.5, 0), (0, 3, 0), 0.0, name + "Lo", True, {}),
        ])
        rig.name = rig_name
        key_pose(rig, {f: {name + "Lo": ((0, 0, 0), (0.1 * (f - 1), 0, 0.2 * (f - 1)), (1, 1, 1))} for f in FRAMES})
        hi = rig.pose.bones[name + "Hi"]
        hi.rotation_mode = "XYZ"
        hi.rotation_euler = (0.4, 0.1, -0.3)
        ob = box(name + "Box", (0.5, 3.0, 0.5), 15, (x, 1.5, 0))
        tent_groups(ob, [name + "Lo", name + "Hi"], [0, 1.5, 3])
        ob.modifiers.new("Armature", "ARMATURE").object = rig
        if name == "Rest":
            aim = link(bpy.data.objects.new("RestAim", None))
            aim.location = (x + 2, 3, 1)
            hi.constraints.new("DAMPED_TRACK").target = aim
            kid = box("RestChild", (0.2, 0.2, 0.2), 0, (0, 0, 0))
            kid.parent, kid.parent_type, kid.parent_bone = rig, "BONE", name + "Hi"
            kid.location = (0.3, 0, 0)
            rig.data.pose_position = "REST"
            continue
        for f, r in ((1, 0.4), (3, -0.5)):
            hi.rotation_euler = (r, 0.1, -0.3)
            hi.keyframe_insert("rotation_euler", frame=f)
        for fc in rig.animation_data.action.layers[0].strips[0].channelbags[0].fcurves:
            if fc.data_path.startswith('pose.bones["TogHi"]'):
                for k in fc.keyframe_points:
                    k.interpolation = "CONSTANT"
        for f, position in ((1, "POSE"), (2, "REST"), (3, "POSE")):
            rig.data.pose_position = position
            rig.data.keyframe_insert("pose_position", frame=f)


def segments():
    # Each B-Bone's segment matrices, at rest and posed, column by column, by armature object and bone.
    bpy.context.view_layer.update()
    out = {}
    for ob in bpy.context.scene.objects:
        if ob.type != "ARMATURE":
            continue
        out[ob.name] = {}
        for pb in ob.pose.bones:
            n = pb.bone.bbone_segments
            if n < 2:
                continue
            flat = lambda m: [round(m[r][c], 6) + 0.0 for c in range(4) for r in range(4)]
            out[ob.name][pb.name] = {"rest": [flat(pb.bbone_segment_matrix(i, rest=True)) for i in range(n + 1)], "pose": [flat(pb.bbone_segment_matrix(i, rest=False)) for i in range(n + 1)]}
    return out


# Each fixture's builder, and what else its .json records beside where the meshes' vertices go.
FIXTURES = {"bones": (build_inherit, None), "bbones": (build_bbones, None), "multiarm": (build_multiarm, None), "afterarm": (build_afterarm, None), "restpos": (build_restpos, None), "bbrigs": (build_bbrigs, segments)}


def world_deformed(ob):
    deps = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    out = [[round(x, 6) + 0.0 for x in ev.matrix_world @ v.co] for v in me.vertices]
    ev.to_mesh_clear()
    return out


def save(name, extra):
    sc = bpy.context.scene
    path = os.path.join(OUT, "%s_%s" % (name, SUFFIX))
    truth = {"blender": bpy.app.version_string, "saved": SAVED, "frames": {}}
    for f in FRAMES:
        sc.frame_set(f)
        truth["frames"][str(f)] = {ob.name: world_deformed(ob) for ob in sc.objects if ob.type == "MESH"}
    sc.frame_set(SAVED)
    if extra:
        truth["segments"] = extra()
    bpy.ops.wm.save_as_mainfile(filepath=path + ".blend", compress=True)
    if os.path.exists(path + ".blend1"):
        os.remove(path + ".blend1")
    with open(path + ".json", "w") as fh:
        json.dump(truth, fh, separators=(",", ":"))
        fh.write("\n")


os.makedirs(OUT, exist_ok=True)
for name, (build, extra) in FIXTURES.items():
    if ONLY and name != ONLY:
        continue
    reset()
    build()
    save(name, extra)

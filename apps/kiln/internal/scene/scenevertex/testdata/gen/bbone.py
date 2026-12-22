"""Golden B-Bone segment frames from Blender's armature evaluation, for kiln's SplitBBones.

Each case builds a small armature, poses it, and records every bone's rest and posed matrix in armature space, the rest and posed matrix of every segment joint of the B-Bones (PoseBone.bbone_segment_matrix, head to tail), and the segment index and blend Blender maps a few rest points to (PoseBone.bbone_segment_index).

Run: Blender --background --factory-startup --python bbone.py (writes ../bbone.json)."""

import json
import math
import os

import bpy

SEGMENTS = 5

# Rest chains in armature space: name, head, tail, roll (radians), parent, connected.
CONNECTED = [
    ("Root", (0.0, 0.0, 0.0), (0.0, 1.0, 0.0), 0.0, None, False),
    ("Bone", (0.0, 1.0, 0.0), (0.25, 2.1, 0.15), 0.3, "Root", True),
    ("Child", (0.25, 2.1, 0.15), (0.1, 2.9, 0.45), -0.4, "Bone", True),
    ("End", (0.1, 2.9, 0.45), (0.0, 3.5, 0.5), 0.0, "Child", True),
]
# The same with Bone detached from Root, which keeps a short tip bone at its own tail.
DETACHED = [
    ("Root", (0.0, 0.0, 0.0), (0.0, 1.0, 0.0), 0.0, None, False),
    ("RootTip", (0.0, 1.0, 0.0), (0.0, 1.2, 0.0), 0.0, "Root", True),
    ("Bone", (0.1, 1.1, 0.05), (0.35, 2.2, 0.2), 0.3, "Root", False),
    ("Child", (0.35, 2.2, 0.2), (0.2, 3.0, 0.5), -0.4, "Bone", True),
    ("End", (0.2, 3.0, 0.5), (0.1, 3.6, 0.55), 0.0, "Child", True),
]
POSE_DEG = {"Root": (10, 0, 5), "Bone": (20, 15, -10), "Child": (-30, 40, 25), "End": (15, 0, 30), "RootTip": (0, 0, 0)}

# kiln options per case: handle mode, ease in/out (total, 1 being the default), roll in/out in degrees and scale in/out, applied by Blender as pose-mode values on top of the rest pose.
CASES = [
    {"name": "auto", "chain": "connected", "bones": ["Bone"], "handle": "auto"},
    {"name": "options", "chain": "connected", "bones": ["Bone"], "handle": "auto", "easeIn": 1.6, "easeOut": 0.4, "rollIn": 20.0, "rollOut": -35.0, "scaleIn": 1.3, "scaleOut": 0.7},
    {"name": "chain", "chain": "connected", "bones": ["Bone", "Child"], "handle": "auto"},
    {"name": "chain-options", "chain": "connected", "bones": ["Bone", "Child"], "handle": "auto", "easeIn": 1.3, "easeOut": 0.8, "rollIn": 20.0, "rollOut": -35.0, "scaleIn": 1.2, "scaleOut": 0.9},
    {"name": "detached-chain-absolute", "chain": "detached", "bones": ["Bone", "Child"], "handle": "absolute"},
    {"name": "chain-tangent", "chain": "connected", "bones": ["Bone", "Child"], "handle": "tangent"},
    {"name": "detached-auto", "chain": "detached", "bones": ["Bone"], "handle": "auto"},
    {"name": "detached-absolute", "chain": "detached", "bones": ["Bone"], "handle": "absolute"},
    {"name": "detached-tangent", "chain": "detached", "bones": ["Bone"], "handle": "tangent"},
]
PROBES = [(0.0, 0.9, 0.0), (0.05, 1.2, 0.02), (0.2, 1.5, -0.1), (0.1, 1.75, 0.3), (0.3, 2.05, 0.1), (0.4, 2.5, 0.2)]


def mat(m):
    return [[round(x, 7) for x in row] for row in m]


def build(chain):
    for ob in list(bpy.data.objects):
        bpy.data.objects.remove(ob)
    arm = bpy.data.armatures.new("rig")
    ob = bpy.data.objects.new("rig", arm)
    bpy.context.scene.collection.objects.link(ob)
    bpy.context.view_layer.objects.active = ob
    bpy.ops.object.mode_set(mode='EDIT')
    for name, head, tail, roll, parent, connect in chain:
        eb = arm.edit_bones.new(name)
        eb.head, eb.tail, eb.roll = head, tail, roll
        if parent:
            eb.parent = arm.edit_bones[parent]
            eb.use_connect = connect
    return ob, arm


def run(case):
    chain = CONNECTED if case["chain"] == "connected" else DETACHED
    ob, arm = build(chain)
    mode = {"auto": 'AUTO', "absolute": 'ABSOLUTE', "tangent": 'TANGENT'}[case["handle"]]
    for b in case["bones"]:
        eb = arm.edit_bones[b]
        eb.bbone_segments = SEGMENTS
        eb.bbone_handle_type_start = mode
        eb.bbone_handle_type_end = mode
        if mode != 'AUTO':
            eb.bbone_custom_handle_start = eb.parent
            eb.bbone_custom_handle_end = arm.edit_bones[[c[0] for c in chain if c[4] == b and c[5]][0]]
    bpy.ops.object.mode_set(mode='POSE')
    for b in case["bones"]:
        pb = ob.pose.bones[b]
        pb.bbone_easein = case.get("easeIn", 1.0) - 1.0
        pb.bbone_easeout = case.get("easeOut", 1.0) - 1.0
        pb.bbone_rollin = math.radians(case.get("rollIn", 0.0))
        pb.bbone_rollout = math.radians(case.get("rollOut", 0.0))
        s_in, s_out = case.get("scaleIn", 1.0), case.get("scaleOut", 1.0)
        pb.bbone_scalein = (s_in, 1.0, s_in)
        pb.bbone_scaleout = (s_out, 1.0, s_out)
    out = dict(case)
    out["segments"] = SEGMENTS
    out["nodes"] = [{"name": c[0], "parent": c[4]} for c in chain]
    bpy.context.view_layer.update()
    out["rest"] = {c[0]: mat(arm.bones[c[0]].matrix_local) for c in chain}
    out["restSegments"] = {b: [mat(arm.bones[b].matrix_local @ ob.pose.bones[b].bbone_segment_matrix(k, rest=True)) for k in range(SEGMENTS + 1)] for b in case["bones"]}
    out["probes"] = {b: [[p, list(ob.pose.bones[b].bbone_segment_index(p))] for p in PROBES] for b in case["bones"]}
    for c in chain:
        pb = ob.pose.bones[c[0]]
        pb.rotation_mode = 'XYZ'
        pb.rotation_euler = [math.radians(a) for a in POSE_DEG[c[0]]]
    bpy.context.view_layer.update()
    out["pose"] = {c[0]: mat(ob.pose.bones[c[0]].matrix) for c in chain}
    out["poseSegments"] = {b: [mat(ob.pose.bones[b].matrix @ ob.pose.bones[b].bbone_segment_matrix(k, rest=False)) for k in range(SEGMENTS + 1)] for b in case["bones"]}
    return out


cases = [run(c) for c in CASES]
path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "bbone.json")
with open(path, "w") as fh:
    json.dump(cases, fh, separators=(",", ":"))
    fh.write("\n")
print("wrote", path)

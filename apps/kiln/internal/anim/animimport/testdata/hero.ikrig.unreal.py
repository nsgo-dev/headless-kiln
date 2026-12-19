"""Build an IK Rig, and an IK Retargeter onto a target IK Rig, from a Kiln IK Rig sidecar.

Run it in the Unreal Editor (5.3 or later) after importing the model as a Skeletal Mesh, from the Output Log's Python console:

    py "<dir>/hero.ikrig.unreal.py" /Game/Characters/Hero

The argument is the folder to find the Skeletal Mesh in (default /Game), searched for the mesh named after the sidecar's skeletal_mesh, or the mesh's own asset path. The sidecar is the .json with this script's stem unless a .json path is given. The IK Rig, named by the sidecar's ik_rig, is made beside the mesh with its retarget root, a retarget chain per sidecar chain, its IK goals and one Full Body IK solver they connect to. With a target_ik_rig, the IK Retargeter named by retargeter is made beside it, from the Kiln rig to the target, its chains mapped by name; when the sidecar's rest pose holds the arms at another angle than the target's (an A-pose against a T-pose), a source retarget pose turns the arms to the target's. Running it again rebuilds both assets in place.

The API is IKRigController and IKRetargeterController (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/IKRigController, https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/IKRetargeterController), as Epic's guides use it (https://dev.epicgames.com/documentation/en-us/unreal-engine/using-python-to-create-and-edit-ik-rigs-in-unreal-engine, https://dev.epicgames.com/documentation/en-us/unreal-engine/using-python-to-create-and-edit-ik-retargeter-assets-in-unreal-engine). Two calls changed in 5.6: add_solver takes the solver struct's path instead of its class, and set_root_bone became set_start_bone; auto_align_bones is used from 5.4, and on 5.3 the arm offsets are computed here.
"""

import json
import math
import os
import re
import sys

import unreal

# An arm whose rest angle is within this many degrees of the target's is left as it is.
ARM_TOLERANCE_DEGREES = 5.0

SOURCE = unreal.RetargetSourceOrTarget.SOURCE
TARGET = unreal.RetargetSourceOrTarget.TARGET


def parse_args(argv):
    sidecar = os.path.splitext(os.path.abspath(__file__))[0] + ".json"
    where = "/Game"
    for arg in argv:
        if arg.lower().endswith(".json"):
            sidecar = arg
        else:
            where = arg.rstrip("/")
    return sidecar, where


def simple(name):
    return re.sub(r"[^a-z0-9]", "", name.lower())


def asset_name(path):
    return path.rsplit("/", 1)[-1].split(".", 1)[0]


def find_mesh(where, stem):
    lib = unreal.EditorAssetLibrary
    if lib.does_asset_exist(where):
        mesh = lib.load_asset(where)
        if isinstance(mesh, unreal.SkeletalMesh):
            return mesh, where.split(".", 1)[0]
        raise RuntimeError("kiln: %s is not a Skeletal Mesh" % where)
    paths = sorted(lib.list_assets(where, recursive=True, include_folder=False))
    want = simple(stem)
    named = [p for p in paths if want and want in simple(asset_name(p))]
    for group in (named, paths):
        meshes = [p for p in group if isinstance(lib.load_asset(p), unreal.SkeletalMesh)]
        exact = [p for p in meshes if simple(asset_name(p)) == want]
        if len(exact) == 1 or len(meshes) == 1:
            path = (exact or meshes)[0].split(".", 1)[0]
            return lib.load_asset(path), path
        if len(meshes) > 1:
            raise RuntimeError("kiln: several Skeletal Meshes under %s match %s (%s); pass the one to rig" % (where, stem, ", ".join(meshes)))
    raise RuntimeError("kiln: no Skeletal Mesh under %s; import %s first or pass the mesh's path" % (where, stem))


def create_or_load(folder, name, asset_class, factory):
    path = folder + "/" + name
    if unreal.EditorAssetLibrary.does_asset_exist(path):
        asset = unreal.EditorAssetLibrary.load_asset(path)
        if isinstance(asset, asset_class):
            return asset
        raise RuntimeError("kiln: %s exists and is not a %s" % (path, asset_class.__name__))
    return unreal.AssetToolsHelpers.get_asset_tools().create_asset(name, folder, asset_class, factory)


def add_full_body_solver(ctrl):
    # Up to 5.5 add_solver takes the solver class; from 5.6 it takes the solver struct's path.
    if hasattr(unreal, "IKRigFBIKSolver"):
        try:
            return ctrl.add_solver(unreal.IKRigFBIKSolver)
        except TypeError:
            pass
    paths = []
    struct = getattr(unreal, "IKRigFullBodyIKSolver", None)
    if struct is not None and hasattr(struct, "static_struct"):
        paths.append(struct.static_struct().get_path_name())
    paths += ["/Script/IKRig.IKRigFullBodyIKSolver", "/Script/IKRig.FullBodyIKSolver"]
    for path in paths:
        index = ctrl.add_solver(path)
        if index >= 0:
            return index
    raise RuntimeError("kiln: cannot add a Full Body IK solver")


def build_ik_rig(doc, mesh, folder):
    rig = create_or_load(folder, doc["ik_rig"], unreal.IKRigDefinition, unreal.IKRigDefinitionFactory())
    ctrl = unreal.IKRigController.get_controller(rig)
    if not ctrl.set_skeletal_mesh(mesh):
        raise RuntimeError("kiln: %s cannot take the skeleton of %s" % (doc["ik_rig"], mesh.get_name()))
    for index in reversed(range(ctrl.get_num_solvers())):
        ctrl.remove_solver(index)
    for goal in list(ctrl.get_all_goals()):
        ctrl.remove_goal(goal.get_editor_property("goal_name"))
    for chain in list(ctrl.get_retarget_chains()):
        ctrl.remove_retarget_chain(chain.get_editor_property("chain_name"))

    ctrl.set_retarget_root(doc["retarget_root"])
    goals = {}
    for goal in doc["goals"]:
        goals[goal["name"]] = str(ctrl.add_new_goal(goal["name"], goal["bone"]))
    solver = doc["solver"]
    index = add_full_body_solver(ctrl)
    set_start = getattr(ctrl, "set_start_bone", None) or ctrl.set_root_bone
    set_start(solver["start"], index)
    for goal in solver["goals"]:
        ctrl.connect_goal_to_solver(goals[goal], index)
    for chain in doc["chains"]:
        made = str(ctrl.add_retarget_chain(chain["name"], chain["start"], chain["end"], goals.get(chain.get("goal", ""), "")))
        if made != chain["name"]:
            unreal.log_warning("kiln: chain %s was added as %s" % (chain["name"], made))
    unreal.EditorAssetLibrary.save_loaded_asset(rig)
    unreal.log("kiln: %s: %d chains, %d goals on a Full Body IK solver from %s" % (rig.get_path_name(), len(doc["chains"]), len(goals), solver["start"]))
    return rig, ctrl


def chain_names(ctrl):
    return {str(c.get_editor_property("chain_name")) for c in ctrl.get_retarget_chains()}


def arm_points(ctrl, start, end):
    a = ctrl.get_ref_pose_transform_of_bone(start).translation
    b = ctrl.get_ref_pose_transform_of_bone(end).translation
    return (b.x - a.x, b.y - a.y, b.z - a.z)


def drop_degrees(d):
    # Unreal is Z up.
    return math.degrees(math.atan2(-d[2], math.hypot(d[0], d[1])))


def normalize(v):
    n = math.sqrt(sum(c * c for c in v))
    return tuple(c / n for c in v) if n > 0 else None


def qmul(a, b):
    ax, ay, az, aw = a
    bx, by, bz, bw = b
    return (aw * bx + ax * bw + ay * bz - az * by, aw * by - ax * bz + ay * bw + az * bx, aw * bz + ax * by - ay * bx + az * bw, aw * bw - ax * bx - ay * by - az * bz)


def arc(u, v):
    # The shortest rotation taking unit vector u onto unit vector v; arms never point straight back on themselves here.
    c = (u[1] * v[2] - u[2] * v[1], u[2] * v[0] - u[0] * v[2], u[0] * v[1] - u[1] * v[0])
    q = (c[0], c[1], c[2], 1.0 + sum(a * b for a, b in zip(u, v)))
    return normalize(q)


def arm_offset(ctrl, start, end, target_drop):
    # A retarget pose stores a bone's rotation as a delta after its reference rotation in its own frame, so the turn D wanted in component space becomes G^-1 * D * G for the bone's global rotation G.
    d = normalize(arm_points(ctrl, start, end))
    flat = normalize((d[0], d[1], 0.0)) if d else None
    if flat is None:
        return None
    t = math.radians(target_drop)
    turn = arc(d, (flat[0] * math.cos(t), flat[1] * math.cos(t), -math.sin(t)))
    r = ctrl.get_ref_pose_transform_of_bone(start).rotation
    g = (r.x, r.y, r.z, r.w)
    off = qmul((-g[0], -g[1], -g[2], g[3]), qmul(turn, g))
    return unreal.Quat(off[0], off[1], off[2], off[3])


def align_arms(doc, rc, src, tgt):
    rest = doc.get("rest_pose")
    if not rest:
        return
    chains = {c["name"]: c for c in doc["chains"]}
    turns = []
    for arm in rest["arms"]:
        name = arm["chain"]
        if name not in chain_names(tgt) or name not in chains:
            continue
        d = arm_points(tgt, tgt.get_retarget_chain_start_bone(name), tgt.get_retarget_chain_end_bone(name))
        if normalize(d) is None:
            continue
        target_drop = drop_degrees(d)
        if abs(float(arm["drop_degrees"]) - target_drop) > ARM_TOLERANCE_DEGREES:
            turns.append((arm, chains[name], target_drop))
    if not turns:
        unreal.log("kiln: the %s rest pose matches the target's arms" % rest["pose"])
        return
    pose_name = "Kiln_" + rest["pose"].replace("-", "_") + "_aligned"
    if pose_name in [str(p) for p in rc.get_retarget_poses(SOURCE)]:
        rc.remove_retarget_pose(pose_name, SOURCE)
    pose = rc.create_retarget_pose(pose_name, SOURCE)
    rc.set_current_retarget_pose(pose, SOURCE)
    if hasattr(rc, "auto_align_bones"):
        bones = [b for arm, _, _ in turns for b in arm["bones"]]
        rc.auto_align_bones(bones, unreal.RetargetAutoAlignMethod.CHAIN_TO_CHAIN, SOURCE)
    else:
        for arm, chain, target_drop in turns:
            offset = arm_offset(src, chain["start"], chain["end"], target_drop)
            if offset is not None:
                rc.set_rotation_offset_for_retarget_pose_bone(chain["start"], offset, SOURCE)
    for arm, _, target_drop in turns:
        unreal.log("kiln: %s turned from %s to %.1f degrees below level in retarget pose %s" % (arm["chain"], arm["drop_degrees"], target_drop, pose))


def build_retargeter(doc, rig, src, folder):
    path = doc.get("target_ik_rig")
    if not path or not doc.get("retargeter"):
        unreal.log("kiln: no target IK Rig, so no IK Retargeter; give one with clip import-settings -ikrig-target")
        return None
    target = unreal.load_asset(path)
    if not isinstance(target, unreal.IKRigDefinition):
        unreal.log_warning("kiln: no IK Rig at %s, so no IK Retargeter; set target_ik_rig in the sidecar" % path)
        return None
    rtg = create_or_load(folder, doc["retargeter"], unreal.IKRetargeter, unreal.IKRetargetFactory())
    rc = unreal.IKRetargeterController.get_controller(rtg)
    rc.set_ik_rig(SOURCE, rig)
    rc.set_ik_rig(TARGET, target)
    # From 5.6 chains are mapped in the retargeter's ops, which a new asset may not have yet.
    if hasattr(rc, "get_num_retarget_ops") and rc.get_num_retarget_ops() == 0:
        rc.add_default_ops()
    rc.auto_map_chains(unreal.AutoMapChainType.FUZZY, True)
    tgt = unreal.IKRigController.get_controller(target)
    theirs = chain_names(tgt)
    ours = [c["name"] for c in doc["chains"]]
    for name in ours:
        if name in theirs:
            rc.set_source_chain(name, name)
    align_arms(doc, rc, src, tgt)
    unreal.EditorAssetLibrary.save_loaded_asset(rtg)
    unmapped = sorted(theirs - set(ours))
    unreal.log("kiln: %s: %d chains mapped onto %s%s" % (rtg.get_path_name(), len([n for n in ours if n in theirs]), path, "; the target's %s keep auto-mapping" % ", ".join(unmapped) if unmapped else ""))
    return rtg


def main(argv):
    sidecar, where = parse_args(argv)
    with open(sidecar, encoding="utf-8") as f:
        doc = json.load(f)
    mesh, mesh_path = find_mesh(where, doc["skeletal_mesh"])
    folder = mesh_path.rsplit("/", 1)[0]
    rig, ctrl = build_ik_rig(doc, mesh, folder)
    build_retargeter(doc, rig, ctrl, folder)


main(sys.argv[1:])

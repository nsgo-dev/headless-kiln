"""Make a Pose Driver setup from the RBF pose drivers Kiln's driver -rbf wrote, after the model is imported with its animations.

Run it in the Unreal Editor from the Output Log's Python console:

    py "<dir>/hero.rbf.py" /Game/Characters/Hero

For each solver, the folder (default /Game) is searched for the AnimSequence of its poses clip, named after the clip or ending in "_<clip>" as Unreal names the takes of a multi-clip import. Frame i of that clip is pose i. A PoseAsset named after the solver is created beside it with PoseAssetFactory, its source_animation set to the sequence and pose_names to Kiln's pose names (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/PoseAssetFactory). Import the clip at 30 frames per second, its rate, so each pose stays one frame.

Python cannot add nodes to an Animation Blueprint's AnimGraph, so finish by hand:

1. Add a Pose Driver node, set its Pose Asset to the new PoseAsset and click Copy All From Pose Asset.
2. Set the node's source bones and RBF parameters to the values this script logs for the solver.

Kiln's Gaussian kernel is exp(-(d/radius)^2) over the distance in radians; compare the node against the clip Kiln baked and tune Radius if Unreal's kernel width differs.
"""

import sys

import unreal

SOLVERS = __SOLVERS__


def find_sequence(folder, name):
    for path in sorted(unreal.EditorAssetLibrary.list_assets(folder, recursive=True, include_folder=False)):
        asset_name = path.rsplit("/", 1)[-1].split(".", 1)[0]
        if asset_name != name and not asset_name.endswith("_" + name):
            continue
        asset = unreal.EditorAssetLibrary.load_asset(path)
        if isinstance(asset, unreal.AnimSequence):
            return asset
    return None


def main(argv):
    folder = (argv[0] if argv else "/Game").rstrip("/")
    for s in SOLVERS:
        u = s["unreal"]
        seq = find_sequence(folder, u["posesClip"])
        if seq is None:
            unreal.log_error("kiln: no AnimSequence {} under {}".format(u["posesClip"], folder))
            continue
        package = seq.get_path_name().rsplit("/", 1)[0]
        path = package + "/" + u["poseAsset"]
        if unreal.EditorAssetLibrary.does_asset_exist(path):
            unreal.EditorAssetLibrary.delete_asset(path)
        factory = unreal.PoseAssetFactory()
        factory.set_editor_property("source_animation", seq)
        factory.set_editor_property("pose_names", s["poses"])
        asset = unreal.AssetToolsHelpers.get_asset_tools().create_asset(u["poseAsset"], package, unreal.PoseAsset, factory)
        if asset is None:
            unreal.log_error("kiln: could not create {}; right-click {} and choose Create > Create PoseAsset".format(path, seq.get_path_name()))
            continue
        unreal.EditorAssetLibrary.save_loaded_asset(asset)
        unreal.log("kiln: {} with poses {}".format(path, ", ".join(s["poses"])))
        unreal.log("kiln: Pose Driver for {}: Source Bones {}, Drive Source {}, Drive Output {}, Solver Type {}, Function {}, Distance Method {}, Twist Axis {}, Radius {}, Normalize Method {}".format(
            s["name"], ", ".join(u["sourceBones"]), u["driveSource"], u["driveOutput"], u["solverType"], u["function"],
            u["distanceMethod"], u["twistAxis"], u["radius"], u["normalizeMethod"]))


main(sys.argv[1:])

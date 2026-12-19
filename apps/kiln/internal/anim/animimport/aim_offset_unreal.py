"""Build an Aim Offset from the aim clips Kiln's clip aimoffset wrote, after the model is imported.

Run it in the Unreal Editor from the Output Log's Python console:

    py "<dir>/hero.aimoffset.py" /Game/Characters/Hero

The folder (default /Game) is searched for AnimSequence assets named after each aim clip and the reference clip, or ending in "_<name>" as Unreal names the takes of a multi-clip import. Each aim sequence becomes a mesh-space rotation offset additive (AdditiveAnimationType.AAT_ROTATION_OFFSET_MESH_SPACE, the only type an Aim Offset accepts) on frame 0 of the reference sequence (AdditiveBasePoseType.ABPT_ANIM_FRAME with ref_pose_seq and ref_frame_index): https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/AnimSequence. An AimOffsetBlendSpace named AO_Aim is then created beside them with AimOffsetBlendSpaceFactoryNew (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/AimOffsetBlendSpaceFactoryNew), its yaw and pitch axes set through blend_parameters and its samples through sample_data (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/BlendSpace).

Unreal does not rebuild a blend space's triangulation when Python sets sample_data, and UBlendSpace::ResampleData is not exposed to Python, so finish by hand:

1. Open AO_Aim; if the grid shows no samples or they do not blend, drag each aim_y<yaw>_p<pitch> sequence onto its yaw and pitch point.
2. Save AO_Aim, and play it in the Animation Blueprint with an Aim Offset node over the reference pose, feeding aim_yaw and aim_pitch in degrees.

Kiln's positive yaw turns the character to its left and positive pitch looks up.
"""

import sys

import unreal

REF = __REF__
SAMPLES = __SAMPLES__
YAW_AXIS = __YAW_AXIS__
PITCH_AXIS = __PITCH_AXIS__


def find_sequence(folder, name):
    for path in sorted(unreal.EditorAssetLibrary.list_assets(folder, recursive=True, include_folder=False)):
        asset_name = path.rsplit("/", 1)[-1].split(".", 1)[0]
        if asset_name != name and not asset_name.endswith("_" + name):
            continue
        asset = unreal.EditorAssetLibrary.load_asset(path)
        if isinstance(asset, unreal.AnimSequence):
            return asset
    return None


def axis(spec):
    name, lo, hi, grid = spec
    p = unreal.BlendParameter()
    p.set_editor_property("display_name", name)
    p.set_editor_property("min", lo)
    p.set_editor_property("max", hi)
    p.set_editor_property("grid_num", grid)
    return p


def main(argv):
    folder = (argv[0] if argv else "/Game").rstrip("/")
    ref = find_sequence(folder, REF)
    if ref is None:
        unreal.log_error("kiln: no AnimSequence {} under {}".format(REF, folder))
        return
    samples = []
    for s in SAMPLES:
        seq = find_sequence(folder, s["clip"])
        if seq is None:
            unreal.log_error("kiln: no AnimSequence {} under {}".format(s["clip"], folder))
            return
        seq.set_editor_property("additive_anim_type", unreal.AdditiveAnimationType.AAT_ROTATION_OFFSET_MESH_SPACE)
        seq.set_editor_property("ref_pose_type", unreal.AdditiveBasePoseType.ABPT_ANIM_FRAME)
        seq.set_editor_property("ref_pose_seq", ref)
        seq.set_editor_property("ref_frame_index", 0)
        unreal.EditorAssetLibrary.save_loaded_asset(seq)
        sample = unreal.BlendSample()
        sample.set_editor_property("animation", seq)
        sample.set_editor_property("sample_value", unreal.Vector(s["yaw"], s["pitch"], 0.0))
        samples.append(sample)

    package = ref.get_path_name().rsplit("/", 1)[0]
    factory = unreal.AimOffsetBlendSpaceFactoryNew()
    factory.set_editor_property("target_skeleton", ref.get_editor_property("skeleton"))
    path = package + "/AO_Aim"
    if unreal.EditorAssetLibrary.does_asset_exist(path):
        unreal.EditorAssetLibrary.delete_asset(path)
    ao = unreal.AssetToolsHelpers.get_asset_tools().create_asset("AO_Aim", package, unreal.AimOffsetBlendSpace, factory)
    ao.set_editor_property("blend_parameters", [axis(YAW_AXIS), axis(PITCH_AXIS), unreal.BlendParameter()])
    ao.set_editor_property("sample_data", samples)
    unreal.EditorAssetLibrary.save_loaded_asset(ao)
    unreal.log("kiln: {} with {} samples; open it to check the grid blends, as the script's docstring says".format(path, len(samples)))


main(sys.argv[1:])

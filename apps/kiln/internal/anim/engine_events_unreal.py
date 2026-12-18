"""Apply a Kiln clip events or import settings sidecar to the animation sequences an import made.

Run it in the Unreal Editor after importing the model, from the Output Log's Python console:

    py "<dir>/hero.events.unreal.py" /Game/Characters/Hero

The folder (default /Game) is searched for AnimSequence assets named after each sequence in the sidecar, or ending in "_<name>" as Unreal names the takes of a multi-clip import. The sidecar is the .json with this script's stem unless a .json path is given. Each notify fires a Blueprint AnimNotify class named after the event, created under <folder>/Notifies when missing. A sequence's loop, enable_root_motion, root_motion_root_lock, force_root_lock and interpolation, when the sidecar gives them, are set as the AnimSequence editor properties of those names (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/AnimSequence). Each sync marker, a foot plant of a locomotion clip, becomes an AnimSequence sync marker on its track, so sequence players in one sync group of the Animation Blueprint blend in phase; the sidecar's sync_group names that group, which is set on the players rather than the asset. Running it again replaces the notifies and sync markers on the sidecar's tracks, its curves and those properties, so it can follow every reimport.
"""

import json
import os
import re
import sys

import unreal

TRACK_COLOR = unreal.LinearColor(1.0, 0.6, 0.1, 1.0)
SYNC_COLOR = unreal.LinearColor(0.2, 0.7, 1.0, 1.0)


def parse_args(argv):
    sidecar = os.path.splitext(os.path.abspath(__file__))[0] + ".json"
    folder = "/Game"
    for arg in argv:
        if arg.lower().endswith(".json"):
            sidecar = arg
        else:
            folder = arg.rstrip("/")
    return sidecar, folder


def find_sequences(folder, name):
    found = []
    for path in sorted(unreal.EditorAssetLibrary.list_assets(folder, recursive=True, include_folder=False)):
        asset_name = path.rsplit("/", 1)[-1].split(".", 1)[0]
        if asset_name != name and not asset_name.endswith("_" + name):
            continue
        asset = unreal.EditorAssetLibrary.load_asset(path)
        if isinstance(asset, unreal.AnimSequence):
            found.append(asset)
    return found


def notify_class(folder, name):
    asset_name = re.sub(r"[^A-Za-z0-9_]", "_", name)
    path = folder + "/Notifies/" + asset_name
    if not unreal.EditorAssetLibrary.does_asset_exist(path):
        factory = unreal.BlueprintFactory()
        factory.set_editor_property("parent_class", unreal.AnimNotify)
        unreal.AssetToolsHelpers.get_asset_tools().create_asset(asset_name, folder + "/Notifies", unreal.Blueprint, factory)
        unreal.EditorAssetLibrary.save_asset(path)
    return unreal.EditorAssetLibrary.load_blueprint_class(path)


SETTINGS = (
    ("loop", bool),
    ("enable_root_motion", bool),
    ("root_motion_root_lock", lambda v: getattr(unreal.RootMotionRootLock, v)),
    ("force_root_lock", bool),
    ("interpolation", lambda v: getattr(unreal.AnimInterpolationType, v)),
)


def apply_settings(seq, entry):
    for name, convert in SETTINGS:
        if name not in entry:
            continue
        try:
            seq.set_editor_property(name, convert(entry[name]))
        except Exception as err:
            # loop is an AnimSequenceBase property only in recent engine versions; set it on the player there.
            unreal.log_warning("kiln: %s: cannot set %s: %s" % (seq.get_path_name(), name, err))


def apply(seq, entry, folder):
    apply_settings(seq, entry)
    lib = unreal.AnimationLibrary
    notifies = entry.get("notifies", [])
    for track in sorted({n["track"] for n in notifies}):
        if lib.is_valid_animation_notify_track_name(seq, track):
            lib.remove_animation_notify_events_by_track(seq, track)
        else:
            lib.add_animation_notify_track(seq, track, TRACK_COLOR)
    for n in notifies:
        lib.add_animation_notify_event(seq, n["track"], float(n["time"]), notify_class(folder, n["name"]))
    markers = entry.get("sync_markers", [])
    for track in sorted({m["track"] for m in markers}):
        if lib.is_valid_animation_notify_track_name(seq, track):
            lib.remove_animation_sync_markers_by_track(seq, track)
        else:
            lib.add_animation_notify_track(seq, track, SYNC_COLOR)
    for m in markers:
        lib.add_animation_sync_marker(seq, m["name"], float(m["time"]), m["track"])
    for curve in entry.get("curves", []):
        name = curve["name"]
        if lib.does_curve_exist(seq, name, unreal.RawCurveTrackTypes.RCT_FLOAT):
            lib.remove_curve(seq, name, False)
        lib.add_curve(seq, name, unreal.RawCurveTrackTypes.RCT_FLOAT, False)
        lib.add_float_curve_keys(seq, name, [float(t) for t in curve["times"]], [float(v) for v in curve["values"]])
    unreal.EditorAssetLibrary.save_loaded_asset(seq)


def main(argv):
    sidecar, folder = parse_args(argv)
    with open(sidecar, encoding="utf-8") as f:
        doc = json.load(f)
    for entry in doc["sequences"]:
        seqs = find_sequences(folder, entry["name"])
        if not seqs:
            unreal.log_warning("kiln: no AnimSequence named %s under %s" % (entry["name"], folder))
        for seq in seqs:
            apply(seq, entry, folder)
            unreal.log("kiln: %s: %d notifies, %d sync markers, %d curves" % (seq.get_path_name(), len(entry.get("notifies", [])), len(entry.get("sync_markers", [])), len(entry.get("curves", []))))
            if entry.get("sync_group"):
                unreal.log("kiln: %s: put its sequence players in sync group %s" % (seq.get_path_name(), entry["sync_group"]))


main(sys.argv[1:])

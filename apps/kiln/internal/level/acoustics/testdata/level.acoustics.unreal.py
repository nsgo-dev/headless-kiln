"""Place the Kiln reverb volumes of level in the open Unreal Engine 5 level.

Run with Tools > Execute Python Script, with this file beside level.acoustics.unreal.json.
Each room becomes a ReverbEffect asset with its decay time, high-frequency ratio and delays, and an AudioVolume box applying it, labelled after the room and filed in one World Outliner folder. Effects of the same names are updated rather than duplicated.
A room with an impulse response from kiln acoustics -ir also gets it imported as a sound wave named IR_<volume>, to make the Impulse Response asset of a Convolution Reverb submix effect from.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
with open(os.path.join(HERE, "level.acoustics.unreal.json"), encoding="utf-8") as f:
    DATA = json.load(f)
ACTORS = unreal.get_editor_subsystem(unreal.EditorActorSubsystem)
TOOLS = unreal.AssetToolsHelpers.get_asset_tools()


def reverb_effect(v):
    name = "Reverb_" + v["name"]
    path = DATA["assets"] + "/" + name
    if unreal.EditorAssetLibrary.does_asset_exist(path):
        effect = unreal.EditorAssetLibrary.load_asset(path)
    else:
        effect = TOOLS.create_asset(name, DATA["assets"], unreal.ReverbEffect, unreal.ReverbEffectFactory())
    effect.set_editor_property("decay_time", v["decayTime"])
    effect.set_editor_property("decay_hf_ratio", v["decayHFRatio"])
    effect.set_editor_property("reflections_delay", v["reflectionsDelay"])
    effect.set_editor_property("late_delay", v["lateDelay"])
    unreal.EditorAssetLibrary.save_asset(path)
    return effect


def import_impulse_response(v):
    task = unreal.AssetImportTask()
    task.set_editor_property("filename", os.path.join(HERE, v["impulseResponse"]))
    task.set_editor_property("destination_path", DATA["assets"])
    task.set_editor_property("destination_name", "IR_" + v["name"])
    task.set_editor_property("automated", True)
    task.set_editor_property("replace_existing", True)
    task.set_editor_property("save", True)
    TOOLS.import_asset_tasks([task])


for v in DATA["volumes"]:
    if v.get("impulseResponse"):
        import_impulse_response(v)
    actor = ACTORS.spawn_actor_from_class(unreal.AudioVolume, unreal.Vector(*v["location"]))
    actor.set_actor_scale3d(unreal.Vector(*[max(e, 1.0) / 100.0 for e in v["extent"]]))
    settings = unreal.ReverbSettings()
    settings.set_editor_property("apply_reverb", True)
    settings.set_editor_property("reverb_effect", reverb_effect(v))
    actor.set_reverb_settings(settings)
    actor.set_actor_label(v["name"])
    actor.set_folder_path(DATA["folder"])
    actor.set_editor_property("tags", [unreal.Name("kiln"), unreal.Name("acoustics")])
unreal.log("Kiln acoustics: placed %d audio volumes" % len(DATA["volumes"]))

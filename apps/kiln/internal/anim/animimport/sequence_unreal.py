"""Build a Level Sequence from a Kiln cutscene sequence description.

Run it in the Unreal Editor (5.x, Python Editor Script Plugin and Sequencer Scripting enabled, as they ship) with the level the model was placed in open, from the Output Log's Python console:

    py "<dir>/shot.sequence.unreal.py" /Game/Cinematics

The Level Sequence is created in the folder given (default /Game/Kiln), named after the sequence, replacing one of that name. The description is the .json with this script's stem unless a .json path is given. Each camera becomes a spawnable CineCameraActor with its filmback, aperture, keyed transform, focal length and manual focus distance; the Camera Cut track switches between them; each actor in the open level labelled after an object a cutscene track drives gets a possessable binding, which the object animation imported with the model or authored in Sequencer can be keyed on; each signal marker becomes a marked frame labelled with its name. The camera keys assume the model was imported with Unreal's default axis conversion and placed at the origin, unrotated and unscaled.
"""

import json
import math
import os
import sys

import unreal


def parse_args(argv):
    sidecar = os.path.splitext(os.path.abspath(__file__))[0] + ".json"
    folder = "/Game/Kiln"
    for arg in argv:
        if arg.lower().endswith(".json"):
            sidecar = arg
        else:
            folder = arg.rstrip("/")
    return sidecar, folder


def channels(section):
    if hasattr(section, "get_all_channels"):
        return section.get_all_channels()
    return section.get_channels()


def add_track(owner, track_class):
    # UE 5.2 renamed a sequence's add_master_track to add_track; bindings always had add_track.
    if isinstance(owner, unreal.MovieSceneSequence) and not hasattr(owner, "add_track"):
        return owner.add_master_track(track_class)
    return owner.add_track(track_class)


def binding_id(sequence, binding):
    if hasattr(sequence, "get_portable_binding_id"):
        return sequence.get_portable_binding_id(sequence, binding)
    return sequence.get_binding_id(binding)


class Keyer:
    def __init__(self, fps):
        self.fps = fps

    def frame(self, seconds):
        f = seconds * self.fps
        whole = math.floor(f + 1e-6)
        return unreal.FrameNumber(int(whole)), max(0.0, f - whole)

    def key(self, channel, seconds, value):
        frame, sub = self.frame(seconds)
        channel.add_key(frame, value, sub_frame=sub, interpolation=unreal.MovieSceneKeyInterpolation.LINEAR)

    def section(self, track, duration):
        section = track.add_section()
        section.set_range(0, int(math.ceil(duration * self.fps - 1e-6)) + 1)
        return section


def float_track(binding, keyer, duration, name, path, keys):
    track = add_track(binding, unreal.MovieSceneFloatTrack)
    track.set_property_name_and_path(name, path)
    channel = channels(keyer.section(track, duration))[0]
    for t, v in keys:
        keyer.key(channel, t, v)


def add_camera(sequence, keyer, duration, cam):
    binding = sequence.add_spawnable_from_class(unreal.CineCameraActor)
    binding.set_display_name(cam["name"])
    actor = binding.get_object_template()
    component = actor.get_cine_camera_component()
    filmback = component.get_editor_property("filmback")
    filmback.set_editor_property("sensor_width", cam["filmback"][0])
    filmback.set_editor_property("sensor_height", cam["filmback"][1])
    component.set_editor_property("filmback", filmback)
    if cam.get("fstop"):
        component.set_editor_property("current_aperture", cam["fstop"])
    focus = component.get_editor_property("focus_settings")
    focus.set_editor_property("focus_method", unreal.CameraFocusMethod.MANUAL if cam["focus"] else unreal.CameraFocusMethod.DISABLE)
    component.set_editor_property("focus_settings", focus)

    transform = add_track(binding, unreal.MovieScene3DTransformTrack)
    chans = channels(keyer.section(transform, duration))
    # Location X, Y, Z, then Rotation X (roll), Y (pitch), Z (yaw), then Scale.
    for k in cam["keys"]:
        pitch, yaw, roll = k["rotation"]
        for channel, value in zip(chans[:6], list(k["location"]) + [roll, pitch, yaw]):
            keyer.key(channel, k["time"], value)

    component_binding = sequence.add_possessable(component)
    component_binding.set_parent(binding)
    float_track(component_binding, keyer, duration, "CurrentFocalLength", "CurrentFocalLength", [(k["time"], k["focalLength"]) for k in cam["keys"]])
    if cam["focus"]:
        float_track(component_binding, keyer, duration, "ManualFocusDistance", "FocusSettings.ManualFocusDistance", [(k["time"], k["focusDistance"]) for k in cam["keys"]])
    return binding


def main(argv):
    sidecar, folder = parse_args(argv)
    with open(sidecar, encoding="utf-8") as f:
        data = json.load(f)
    name = data["sequence"] + "_Sequence"
    path = folder + "/" + name
    if unreal.EditorAssetLibrary.does_asset_exist(path):
        unreal.EditorAssetLibrary.delete_asset(path)
    sequence = unreal.AssetToolsHelpers.get_asset_tools().create_asset(name, folder, unreal.LevelSequence, unreal.LevelSequenceFactoryNew())
    fps = data["fps"]
    duration = data["duration"]
    keyer = Keyer(fps)
    sequence.set_display_rate(unreal.FrameRate(fps, 1))
    sequence.set_playback_start_seconds(0.0)
    sequence.set_playback_end_seconds(duration)

    cameras = {cam["name"]: add_camera(sequence, keyer, duration, cam) for cam in data["cameras"]}

    if data["cuts"]:
        cut_track = add_track(sequence, unreal.MovieSceneCameraCutTrack)
        for cut in data["cuts"]:
            section = cut_track.add_section()
            start, _ = keyer.frame(cut["start"])
            end, _ = keyer.frame(cut["end"])
            section.set_range(start.value, max(end.value, start.value + 1))
            section.set_camera_binding_id(binding_id(sequence, cameras[cut["camera"]]))

    actors = {a.get_actor_label(): a for a in unreal.get_editor_subsystem(unreal.EditorActorSubsystem).get_all_level_actors()}
    bound, missing = [], []
    for b in data["bindings"]:
        for obj in b["objects"]:
            if obj in bound or obj in missing:
                continue
            actor = actors.get(obj)
            if actor is None:
                missing.append(obj)
                continue
            sequence.add_possessable(actor)
            bound.append(obj)

    resolution = sequence.get_tick_resolution()
    for e in data["events"]:
        marked = unreal.MovieSceneMarkedFrame()
        ticks = int(round(e["time"] * resolution.numerator / resolution.denominator))
        marked.set_editor_property("frame_number", unreal.FrameNumber(ticks))
        label = e["name"]
        if e.get("payload"):
            label += " " + e["payload"]
        if e.get("args"):
            label += " " + json.dumps(e["args"], sort_keys=True)
        marked.set_editor_property("label", label)
        sequence.add_marked_frame(marked)

    unreal.EditorAssetLibrary.save_loaded_asset(sequence)
    unreal.log("Kiln sequence: %s with %d cameras, %d cuts, %d bound actors, %d marked frames" % (path, len(cameras), len(data["cuts"]), len(bound), len(data["events"])))
    if missing:
        unreal.log_warning("Kiln sequence: no level actor labelled %s; place the model in the level to bind them" % ", ".join(missing))


main(sys.argv[1:])

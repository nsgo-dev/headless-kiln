# Builds testdata/deform/animptr_<suffix>.blend, lights and cameras whose data is keyed: a point light's power and colour, a spot's power, cone and blend, a sun's strength, and a camera's focal length and clip range, each in its own action, with a mesh keyed alongside; and animptr_<suffix>.glb, Blender's glTF export of it with its animation pointers (export_pointer_animation), one clip per object in its scene mode, which kiln's KHR_animation_pointer channels are compared with.
#
#   timeout 120 Blender -b --factory-startup --python make_animptr_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.frame_start, scene.frame_end = 1, 12


def keyed(data, frames):
    # frames maps a frame to the properties set and keyed on it; the keys interpolate linearly.
    for frame, props in frames.items():
        for path, v in props.items():
            setattr(data, path, v)
            data.keyframe_insert(path, frame=frame)
    act = data.animation_data.action
    act.name = data.name + "Action"
    for fc in act.layers[0].strips[0].channelbag(act.slots[0]).fcurves:
        for k in fc.keyframe_points:
            k.interpolation = "LINEAR"


def obj(name, data, loc):
    ob = bpy.data.objects.new(name, data)
    scene.collection.objects.link(ob)
    ob.location = loc
    return ob


def build():
    lamp = bpy.data.lights.new("Lamp", "POINT")
    keyed(lamp, {1: {"energy": 100, "color": (1, 0.5, 0.2)}, 12: {"energy": 400, "color": (0.2, 0.6, 1)}})
    obj("Lamp", lamp, (0, 0, 2))
    spot = bpy.data.lights.new("Spot", "SPOT")
    keyed(spot, {1: {"energy": 50, "spot_size": 0.6, "spot_blend": 0.1}, 12: {"energy": 250, "spot_size": 1.4, "spot_blend": 0.6}})
    obj("Spot", spot, (2, 0, 2))
    sun = bpy.data.lights.new("Sun", "SUN")
    keyed(sun, {1: {"energy": 1}, 12: {"energy": 6}})
    obj("Sun", sun, (4, 0, 2))
    cam = bpy.data.cameras.new("Cam")
    keyed(cam, {1: {"lens": 35, "clip_start": 0.1, "clip_end": 100}, 12: {"lens": 85, "clip_start": 0.5, "clip_end": 40}})
    scene.camera = obj("Cam", cam, (0, -6, 1))
    bpy.ops.mesh.primitive_cube_add(size=1, location=(0, 0, 0))


build()
scene.frame_set(1)
os.makedirs(OUT, exist_ok=True)
bpy.data.libraries.write(os.path.join(OUT, "animptr_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "animptr_%s.glb" % SUFFIX), export_format="GLB", export_cameras=True, export_lights=True, export_animations=True, export_pointer_animation=True, export_animation_mode="SCENE", export_force_sampling=True, export_optimize_animation_size=False)

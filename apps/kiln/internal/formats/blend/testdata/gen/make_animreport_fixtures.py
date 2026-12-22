# Builds testdata/deform/animreport_<suffix>.blend, a scene holding the animation kiln reports rather than imports: a camera's lens, a light's power and a material's node input keyed, a world driven, an NLA strip that blends in and out and one whose influence is animated, and an active action that extrapolates by Nothing, so the reader can be held to reporting each one.
#
#   timeout 120 Blender -b --factory-startup --python make_animreport_fixtures.py -- <testdata dir>/deform <suffix>
import bpy
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def keyed(owner, path, values):
    for frame, value in values:
        setattr(owner, path, value)
        owner.keyframe_insert(path, frame=frame)


cam = link(bpy.data.objects.new("Cam", bpy.data.cameras.new("CamLens")))
keyed(cam.data, "lens", ((1, 35), (20, 80)))
scene.camera = cam

lamp = link(bpy.data.objects.new("Lamp", bpy.data.lights.new("LampPower", "POINT")))
keyed(lamp.data, "energy", ((1, 100), (20, 400)))

me = bpy.data.meshes.new("PlateMesh")
me.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
plate = link(bpy.data.objects.new("Plate", me))
mat = bpy.data.materials.new("Glow")
mat.use_nodes = True
me.materials.append(mat)
bsdf = mat.node_tree.nodes["Principled BSDF"]
bsdf.inputs["Roughness"].default_value = 0.2
bsdf.inputs["Roughness"].keyframe_insert("default_value", frame=1)
bsdf.inputs["Roughness"].default_value = 0.9
bsdf.inputs["Roughness"].keyframe_insert("default_value", frame=20)

world = bpy.data.worlds.new("Sky")
scene.world = world
d = world.driver_add("mist_settings.intensity").driver
d.type, d.expression = "SCRIPTED", "frame / 100"

# One object whose NLA strips blend in and out and animate their influence, and whose active action extrapolates by Nothing.
mover = link(bpy.data.objects.new("Mover", None))
for name, frames in (("Slide", ((1, 0.0), (10, 2.0))), ("Lift", ((1, 0.0), (10, 1.0))), ("Spin", ((1, 0.0), (10, 3.0)))):
    keyed(mover, "location", [(f, (v, 0, 0)) for f, v in frames])
    mover.animation_data.action.name = name
    if name != "Spin":
        track = mover.animation_data.nla_tracks.new()
        strip = track.strips.new(name, 1, mover.animation_data.action)
        mover.animation_data.action = None
        if name == "Slide":
            strip.blend_in, strip.blend_out = 2.0, 3.0
        else:
            strip.use_animated_influence = True
            strip.influence = 0.3
            strip.keyframe_insert("influence", frame=1)
            strip.influence = 0.8
            strip.keyframe_insert("influence", frame=10)
mover.animation_data.action_extrapolation = "NOTHING"

scene.frame_set(1)
os.makedirs(OUT, exist_ok=True)
bpy.data.libraries.write(os.path.join(OUT, "animreport_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)

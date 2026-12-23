# Builds testdata/deform/time/timemod4_<suffix>.blend, meshes whose modifier stacks change over the scene's frames 1 to 12 through modifier properties their actions key that are none of timemod2's: Twisted, a grid under a Simple Deform twisting it by an angle its action keys; Cast, a grid under a Cast modifier whose factor its action keys; Thick, a grid under a Solidify whose thickness its action keys; Smoothed, a grid under a Smooth modifier whose factor its action keys; and Foamy, a plane under an Ocean modifier whose time and foam coverage its action keys, the foam off so that the coverage changes nothing. timemod4_<suffix>.json records each mesh's vertices, in its own space, as Blender evaluates them at every frame of the range.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_timemod4_fixtures.py -- <testdata dir>/deform/time <suffix>
import bpy
import json
import os
import random
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import blendscrub  # noqa: E402

blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
scene.frame_start, scene.frame_end = 1, 12
rng = random.Random(7)


def grid(name, x, n=5):
    """A flat n by n grid of quads, one unit wide, at x."""
    me = bpy.data.meshes.new(name)
    vs = [(i / n, j / n, 0) for j in range(n + 1) for i in range(n + 1)]
    fs = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    me.from_pydata(vs, [], fs)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


def key(o, path, frames):
    """Keys the property at path, relative to o, at each (frame, value) of frames."""
    for f, v in frames:
        o.path_resolve(path.rsplit(".", 1)[0]).__setattr__(path.rsplit(".", 1)[1], v)
        o.keyframe_insert(path, frame=f)


twisted = grid("Twisted", 0)
sd = twisted.modifiers.new("SimpleDeform", "SIMPLE_DEFORM")
sd.deform_method, sd.deform_axis = "TWIST", "X"
key(twisted, 'modifiers["SimpleDeform"].angle', [(1, 0.0), (12, 1.2)])

cast = grid("Cast", 2)
for v in cast.data.vertices:
    v.co.z = rng.uniform(-0.2, 0.2)
c = cast.modifiers.new("Cast", "CAST")
key(cast, 'modifiers["Cast"].factor', [(1, 0.0), (12, 0.9)])

thick = grid("Thick", 4)
so = thick.modifiers.new("Solidify", "SOLIDIFY")
key(thick, 'modifiers["Solidify"].thickness', [(1, 0.05), (12, 0.5)])

smoothed = grid("Smoothed", 6)
for v in smoothed.data.vertices:
    v.co.z = rng.uniform(-0.2, 0.2)
sm = smoothed.modifiers.new("Smooth", "SMOOTH")
sm.iterations = 3
key(smoothed, 'modifiers["Smooth"].factor', [(1, 0.0), (12, 1.0)])

bpy.ops.mesh.primitive_plane_add(size=2, location=(9, 0, 0))
foamy = bpy.context.active_object
foamy.name = "Foamy"
oc = foamy.modifiers.new("Ocean", "OCEAN")
oc.viewport_resolution, oc.spatial_size, oc.wave_scale = 3, 20, 1.0
key(foamy, 'modifiers["Ocean"].time', [(1, 1.0), (12, 3.0)])
key(foamy, 'modifiers["Ocean"].foam_coverage', [(1, 0.0), (12, 0.5)])

objects = (twisted, cast, thick, smoothed, foamy)
for o in objects:
    for layer in o.animation_data.action.layers if o.animation_data else ():
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"

truth = {}
for f in range(scene.frame_start, scene.frame_end + 1):
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in objects:
        ev = o.evaluated_get(dg)
        me = ev.to_mesh()
        frame[o.name] = [[round(c, 6) for c in v.co] for v in me.vertices]
        ev.to_mesh_clear()
    truth[str(f)] = frame

scene.frame_set(1)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "timemod4_%s.json" % SUFFIX), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "timemod4_%s.blend" % SUFFIX), compress=True, relative_remap=False)

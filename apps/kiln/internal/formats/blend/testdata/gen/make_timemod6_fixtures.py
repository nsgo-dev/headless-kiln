# Builds testdata/deform/time/timemod6_<suffix>.blend, meshes whose modifier stacks change over the scene's frames 1 to 12 through boolean and enum modifier properties that their actions key or their drivers set, and through a modifier their actions turn on and off: Mirrored, a grid under a Mirror whose Y axis its action turns on at frame 6, so its vertex count changes; Directed, a bumpy grid under a Displace whose direction its action keys from X to Z to Normal; Bent, a grid under a Simple Deform whose method its action keys from Twist to Bend and whose axis from X to Z; Toggled, a bumpy grid under a Smooth whose X axis its action turns off at frame 3 and which its action turns off in the viewport from frame 5 to 8; Cast, a bumpy grid under a Cast whose shape its action keys from Sphere to Cuboid and whose Z axis a driver turns off from frame 7 by setting it to 0.6; and Stepped, a bumpy grid under a Smooth whose iterations a driver sets to the frame over 4, which Blender truncates. timemod6_<suffix>.json records each mesh's vertices, in its own space, as Blender evaluates them at every frame of the range.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_timemod6_fixtures.py -- <testdata dir>/deform/time <suffix>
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
rng = random.Random(11)


def grid(name, x, n=4, bumpy=False):
    """A flat n by n grid of quads, one unit wide, at x, its vertices moved up and down at random when bumpy."""
    me = bpy.data.meshes.new(name)
    vs = [(i / n + 0.2, j / n + 0.3, rng.uniform(-0.2, 0.2) if bumpy else 0) for j in range(n + 1) for i in range(n + 1)]
    fs = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    me.from_pydata(vs, [], fs)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


def key(o, path, frames, index=-1):
    """Keys the property at path, relative to o, at each (frame, value) of frames, element index of an array."""
    owner, prop = path.rsplit(".", 1)
    for f, v in frames:
        target = o.path_resolve(owner)
        if index >= 0:
            arr = list(getattr(target, prop))
            arr[index] = v
            setattr(target, prop, arr)
        else:
            setattr(target, prop, v)
        o.keyframe_insert(path, index=index, frame=f)


mirrored = grid("Mirrored", 0)
mi = mirrored.modifiers.new("Mirror", "MIRROR")
mi.use_mirror_merge = False
key(mirrored, 'modifiers["Mirror"].use_axis', [(1, False), (6, True)], index=1)

directed = grid("Directed", 3, bumpy=True)
di = directed.modifiers.new("Displace", "DISPLACE")
di.strength, di.mid_level = 0.3, 0.0
key(directed, 'modifiers["Displace"].direction', [(1, "X"), (5, "Z"), (9, "NORMAL")])

bent = grid("Bent", 6)
sd = bent.modifiers.new("SimpleDeform", "SIMPLE_DEFORM")
sd.angle = 0.8
key(bent, 'modifiers["SimpleDeform"].deform_method', [(1, "TWIST"), (7, "BEND")])
key(bent, 'modifiers["SimpleDeform"].deform_axis', [(1, "X"), (4, "Z")])

toggled = grid("Toggled", 9, bumpy=True)
sm = toggled.modifiers.new("Smooth", "SMOOTH")
sm.factor, sm.iterations = 0.8, 2
key(toggled, 'modifiers["Smooth"].use_x', [(1, True), (3, False)])
key(toggled, 'modifiers["Smooth"].show_viewport', [(1, True), (5, False), (9, True)])

cast = grid("Cast", 12, bumpy=True)
ca = cast.modifiers.new("Cast", "CAST")
ca.factor = 0.7
key(cast, 'modifiers["Cast"].cast_type', [(1, "SPHERE"), (6, "CUBOID")])
dr = cast.driver_add('modifiers["Cast"].use_z').driver
# 2.1 before frame 7 and 0.6 from it: Blender turns a boolean on from 1 up.
dr.type, dr.expression = "SCRIPTED", "(frame < 7) * 1.5 + 0.6"

stepped = grid("Stepped", 15, bumpy=True)
st = stepped.modifiers.new("Smooth", "SMOOTH")
st.factor = 0.8
# frame / 4, which Blender truncates: no iterations to frame 3, one to frame 7, two to frame 11 and three at 12.
ds = stepped.driver_add('modifiers["Smooth"].iterations').driver
ds.type, ds.expression = "SCRIPTED", "frame / 4"

objects = (mirrored, directed, bent, toggled, cast, stepped)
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
with open(os.path.join(OUT, "timemod6_%s.json" % SUFFIX), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "timemod6_%s.blend" % SUFFIX), compress=True, relative_remap=False)

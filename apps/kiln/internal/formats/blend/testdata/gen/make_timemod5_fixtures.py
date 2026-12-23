# Builds testdata/deform/time/timemod5_<suffix>.blend, meshes whose Curve and Warp modifiers read objects that move over the scene's frames 1 to 12: Bent, a strip of quads under a Curve modifier along the curve Path, which its action moves and turns, with the Curve modifier's deform axis X; Bent2, a strip under a Curve modifier along Path2, a still curve, while Bent2 itself moves along it by its action, with deform axis -Y; and Warped, a grid under a Warp modifier from the still empty From to the empty To, which its action moves and turns, with a smooth falloff. timemod5_<suffix>.json records each mesh's vertices, in its own space, as Blender evaluates them at every frame of the range.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_timemod5_fixtures.py -- <testdata dir>/deform/time <suffix>
import bpy
import json
import os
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


def grid(name, x, n=5):
    """A flat n by n grid of quads, one unit wide, at x, with the vertex group All holding every vertex."""
    me = bpy.data.meshes.new(name)
    vs = [(i / n, j / n, 0) for j in range(n + 1) for i in range(n + 1)]
    fs = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    me.from_pydata(vs, [], fs)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    o.vertex_groups.new(name="All").add(list(range(len(vs))), 1.0, "REPLACE")
    return o


def empty(name, loc):
    o = bpy.data.objects.new(name, None)
    o.location = loc
    scene.collection.objects.link(o)
    return o


def key(o, path, index, frames):
    """Keys element index of o's property at path at each (frame, value) of frames, linearly."""
    for f, v in frames:
        getattr(o, path)[index] = v
        o.keyframe_insert(path, index=index, frame=f)


def strip(name, x, along="x"):
    """A strip of 8 quads, 2 units long along x (or y) and 0.25 wide, at x."""
    me = bpy.data.meshes.new(name)
    vs = []
    for i in range(9):
        for j in range(2):
            a, b = i / 4 - 1, j * 0.25 - 0.125
            vs.append((a, b, 0) if along == "x" else (b, a, 0))
    fs = [(2 * i, 2 * i + 2, 2 * i + 3, 2 * i + 1) for i in range(8)]
    me.from_pydata(vs, [], fs)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


def path(name, x):
    """A Bezier curve bending up through three points, at x."""
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = "3D"
    sp = cu.splines.new("BEZIER")
    sp.bezier_points.add(2)
    for p, co in zip(sp.bezier_points, [(-1.5, 0, 0), (0, 0, 0.6), (1.5, 0, 0)]):
        p.co = co
        p.handle_left_type = p.handle_right_type = "AUTO"
    o = bpy.data.objects.new(name, cu)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


bent = strip("Bent", 0)
curve = path("Path", 0)
cm = bent.modifiers.new("Curve", "CURVE")
cm.object, cm.deform_axis = curve, "POS_X"
key(curve, "location", 2, [(1, 0.0), (12, 0.5)])
key(curve, "rotation_euler", 2, [(1, 0.0), (12, 0.4)])

bent2 = strip("Bent2", 4, along="y")
curve2 = path("Path2", 4)
curve2.rotation_euler.z = 1.5707963
cm2 = bent2.modifiers.new("Curve", "CURVE")
cm2.object, cm2.deform_axis = curve2, "NEG_Y"
key(bent2, "location", 1, [(1, 0.0), (12, -0.6)])

warped = grid("Warped", 8)
src_ = empty("From", (8.5, 0.5, 0))
dst = empty("To", (8.5, 0.5, 0))
key(dst, "location", 2, [(1, 0.0), (12, 0.6)])
key(dst, "rotation_euler", 0, [(1, 0.0), (12, 0.5)])
wm = warped.modifiers.new("Warp", "WARP")
wm.object_from, wm.object_to = src_, dst
wm.falloff_type, wm.falloff_radius = "SMOOTH", 0.7

for o in (curve, bent2, dst):
    for layer in o.animation_data.action.layers:
        for strip_ in layer.strips:
            for bag in strip_.channelbags:
                for c in bag.fcurves:
                    for kp in c.keyframe_points:
                        kp.interpolation = "LINEAR"

objects = (bent, bent2, warped)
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
with open(os.path.join(OUT, "timemod5_%s.json" % SUFFIX), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "timemod5_%s.blend" % SUFFIX), compress=True, relative_remap=False)

# Builds testdata/deform/time/timemod8_<suffix>.blend, meshes whose own data the actions and drivers of their meshes animate over the scene's frames 1 to 12, as AnimAll keys it: Moved, a grid with no modifiers, two of whose vertices are keyed as vertices[i].co and one as attributes["position"].data[i].vector, whose first vertex a driver raises with the frame, and whose UV map's first corner is keyed too; and Creased, a cube under a Subdivision Surface modifier whose crease_edge attribute keys four edges from 0 to 1 and one of whose vertices is keyed as it moves, so the keyed data flows through the modifier. The file is saved at frame 5. timemod8_<suffix>.json records each mesh's vertices, in its own space, as Blender evaluates them at every frame of the range and at frame 0, where Blender's glTF exporter poses the scene.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_timemod8_fixtures.py -- <testdata dir>/deform/time <suffix>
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
rng = random.Random(8)


def mesh_object(name, x, vs, fs):
    """An object named name at x whose mesh, also named name, has vertices vs and faces fs."""
    me = bpy.data.meshes.new(name)
    me.from_pydata(vs, [], fs)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o, me


def linear(me):
    """Makes every key of the action of mesh me linear."""
    for layer in me.animation_data.action.layers:
        for strip in layer.strips:
            for bag in strip.channelbags:
                for fc in bag.fcurves:
                    for kp in fc.keyframe_points:
                        kp.interpolation = "LINEAR"


n = 3
vs = [(i / n, j / n, rng.uniform(-0.1, 0.1)) for j in range(n + 1) for i in range(n + 1)]
fs = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
moved, me = mesh_object("Moved", 0, vs, fs)
me.uv_layers.new(name="UVMap")
for f, dz in [(1, 0.0), (12, 0.6)]:
    for i in (5, 10):
        v = me.vertices[i]
        v.co = (vs[i][0], vs[i][1], vs[i][2] + dz * (i / 5))
        v.keyframe_insert("co", frame=f)
    p = me.attributes["position"].data[15]
    p.vector = (vs[15][0] + dz / 2, vs[15][1], vs[15][2] - dz)
    me.keyframe_insert('attributes["position"].data[15].vector', frame=f)
    uv = me.attributes["UVMap"].data[0]
    uv.vector = (dz, 0.0)
    me.keyframe_insert('attributes["UVMap"].data[0].vector', frame=f)
linear(me)
dr = me.driver_add("vertices[0].co", 2).driver
dr.type, dr.expression = "SCRIPTED", "frame / 20 - 0.1"

cube = [(x, y, z) for z in (-0.5, 0.5) for y in (-0.5, 0.5) for x in (-0.5, 0.5)]
faces = [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6, 2), (1, 3, 7, 5)]
creased, me = mesh_object("Creased", 3, cube, faces)
md = creased.modifiers.new("Subdivision", "SUBSURF")
md.levels = md.render_levels = 2
crease = me.attributes.new("crease_edge", "FLOAT", "EDGE")
top = [e.index for e in me.edges if all(cube[k][2] > 0 for k in e.vertices)]
for f, w in [(1, 0.0), (12, 1.0)]:
    for e in top:
        crease.data[e].value = w
        me.keyframe_insert('attributes["crease_edge"].data[%d].value' % e, frame=f)
    v = me.vertices[7]
    v.co = (0.5 + w * 0.3, 0.5, 0.5 + w * 0.4)
    v.keyframe_insert("co", frame=f)
linear(me)

objects = (moved, creased)
truth = {}
for f in [0, *range(scene.frame_start, scene.frame_end + 1)]:
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    frame = {}
    for o in objects:
        ev = o.evaluated_get(dg)
        m = ev.to_mesh()
        frame[o.name] = [[round(c, 6) for c in v.co] for v in m.vertices]
        ev.to_mesh_clear()
    truth[str(f)] = frame

scene.frame_set(5)
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "timemod8_%s.json" % SUFFIX), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "timemod8_%s.blend" % SUFFIX), compress=True, relative_remap=False)

# Builds testdata/deform/time/timemod2_<suffix>.blend, meshes whose modifier stacks change over the scene's frames 1 to 12 through animated modifier properties or a changing vertex count: Pulsed, a grid under a Wave modifier of speed 0 whose height its action keys; Pushed, a grid under a Displace modifier whose strength its action keys; Pulled, a grid under a Hook to the still empty Grip whose strength its action keys; Played, a grid under a Mesh Cache modifier in Custom play mode whose evaluation frame its action keys, reading the point cache timemod_<suffix>.pc2 the timemod fixture writes; Sea, a plane under an Ocean modifier whose time its action keys; and Built, a grid under a Build modifier, whose faces appear one after another. timemod2_<suffix>.json records each mesh's vertices, in its own space, and its face count, as Blender evaluates them at every frame of the range.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_timemod2_fixtures.py -- <testdata dir>/deform/time <suffix>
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


pulsed = grid("Pulsed", 0)
w = pulsed.modifiers.new("Wave", "WAVE")
w.width, w.narrowness, w.speed = 0.6, 1.5, 0
w.start_position_x, w.start_position_y = 0.5, 0.5
key(pulsed, 'modifiers["Wave"].height', [(1, 0.0), (6, 0.5), (12, 0.1)])

pushed = grid("Pushed", 2)
d = pushed.modifiers.new("Displace", "DISPLACE")
d.direction = "Z"
key(pushed, 'modifiers["Displace"].strength', [(1, 0.0), (12, 0.8)])

pulled = grid("Pulled", 4)
grip = bpy.data.objects.new("Grip", None)
grip.location = (4.5, 0.5, 1)
scene.collection.objects.link(grip)
pg = pulled.vertex_groups.new(name="All")
pg.add([v.index for v in pulled.data.vertices], 1.0, "REPLACE")
h = pulled.modifiers.new("Hook", "HOOK")
h.object, h.vertex_group = grip, "All"
h.matrix_inverse = (pulled.matrix_world.inverted() @ grip.matrix_world).inverted()
h.center = (0.5, 0.5, 0)
grip.location.z = 1.5
h.falloff_type, h.falloff_radius = "SMOOTH", 0.8
key(pulled, 'modifiers["Hook"].strength', [(1, 0.0), (12, 1.0)])

played = grid("Played", 6)
mc = played.modifiers.new("MeshCache", "MESH_CACHE")
mc.cache_format, mc.filepath, mc.play_mode = "PC2", os.path.join(OUT, "timemod_%s.pc2" % SUFFIX), "CUSTOM"
key(played, 'modifiers["MeshCache"].eval_frame', [(1, 0.0), (12, 11.0)])

bpy.ops.mesh.primitive_plane_add(size=2, location=(9, 0, 0))
sea = bpy.context.active_object
sea.name = "Sea"
oc = sea.modifiers.new("Ocean", "OCEAN")
oc.viewport_resolution, oc.spatial_size, oc.wave_scale = 3, 20, 1.0
key(sea, 'modifiers["Ocean"].time', [(1, 1.0), (12, 3.0)])

built = grid("Built", 12, n=4)
b = built.modifiers.new("Build", "BUILD")
b.frame_start, b.frame_duration = 1, 10

objects = (pulsed, pushed, pulled, played, sea, built)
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
        frame[o.name + ".faces"] = len(me.polygons)
        ev.to_mesh_clear()
    truth[str(f)] = frame

scene.frame_set(1)
# The cache is named relative to the saved file, once Blender has read it.
mc.filepath = "//timemod_%s.pc2" % SUFFIX
os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "timemod2_%s.json" % SUFFIX), "w") as fp:
    json.dump(truth, fp, separators=(",", ":"), sort_keys=True)
    fp.write("\n")
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "timemod2_%s.blend" % SUFFIX), compress=True, relative_remap=False)

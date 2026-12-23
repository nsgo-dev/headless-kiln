# Builds testdata/deform/abskeys_<suffix>.blend, meshes whose shape keys are absolute: the mesh takes the shape the keys' evaluation time picks along them, between neighbouring keys by each key's interpolation (linear, cardinal, Catmull-Rom or B-spline); one has its evaluation time keyed and one driven. Saved on frame 4. abskeys_<suffix>.json records where Blender puts every vertex of each mesh in the world on that frame, and of the keyed one on each of FRAMES.
#
#   timeout 120 Blender -b --factory-startup --python make_abskeys_fixtures.py -- <testdata dir>/deform <suffix>
import bmesh
import bpy
import json
import math
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
FRAMES = list(range(1, 12))


def grid(name, loc, interps, eval_time):
    # A grid with a basis and a key per entry of interps, each key lifting the grid in its own wave; the keys are absolute.
    bm = bmesh.new()
    bmesh.ops.create_grid(bm, x_segments=6, y_segments=4, size=1.0)
    me = bpy.data.meshes.new(name + "Mesh")
    bm.to_mesh(me)
    bm.free()
    ob = bpy.data.objects.new(name, me)
    scene.collection.objects.link(ob)
    ob.location, ob.rotation_euler = loc, (0.2, 0.1, 0.3)
    basis = ob.shape_key_add(name="Basis")
    keys = [basis]
    for i, interp in enumerate(interps):
        k = ob.shape_key_add(name="K%d" % (i + 1), from_mix=False)
        for j, p in enumerate(k.data):
            x, y = me.vertices[j].co.x, me.vertices[j].co.y
            p.co.z += 0.4 * math.sin((i + 1) * x + 0.7 * i * y)
            p.co.y += 0.1 * (i - 1) * x
        keys.append(k)
    basis.interpolation = interps[0]
    for k, interp in zip(keys[1:], interps):
        k.interpolation = interp
    me.shape_keys.use_relative = False
    me.shape_keys.eval_time = eval_time
    return ob


def build():
    grid("AbsLinear", (0, 0, 0), ["KEY_LINEAR"] * 3, 15)
    grid("AbsCardinal", (3, 0, 0), ["KEY_CARDINAL"] * 4, 23)
    grid("AbsMixed", (6, 0, 0), ["KEY_CATMULL_ROM", "KEY_BSPLINE", "KEY_LINEAR", "KEY_CARDINAL"], 27.5)
    grid("AbsEnds", (9, 0, 0), ["KEY_BSPLINE"] * 3, 2)
    ob = grid("AbsKeyed", (0, 3, 0), ["KEY_CATMULL_ROM", "KEY_BSPLINE", "KEY_CARDINAL"], 0)
    key = ob.data.shape_keys
    for frame, t in ((1, 0), (11, 34)):
        key.eval_time = t
        key.keyframe_insert("eval_time", frame=frame)
    ob = grid("AbsDriven", (3, 3, 0), ["KEY_CARDINAL", "KEY_LINEAR", "KEY_BSPLINE"], 0)
    d = ob.data.shape_keys.driver_add("eval_time").driver
    d.type, d.expression = "SCRIPTED", "frame * 3 + 1"


def world(ob):
    ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get())
    me = ev.to_mesh()
    out = [[round(x, 6) + 0.0 for x in ev.matrix_world @ v.co] for v in me.vertices]
    ev.to_mesh_clear()
    return out


build()
keyed = {}
for f in FRAMES:
    scene.frame_set(f)
    keyed[str(f)] = world(bpy.data.objects["AbsKeyed"])
scene.frame_set(4)
bpy.context.view_layer.update()
enum = {e.identifier: e.value for e in bpy.types.ShapeKey.bl_rna.properties["interpolation"].enum_items}
truth = {"blender": bpy.app.version_string, "frame": scene.frame_current, "interpolation": enum, "world": {ob.name: world(ob) for ob in scene.objects}, "keyed": keyed}
os.makedirs(OUT, exist_ok=True)
bpy.data.libraries.write(os.path.join(OUT, "abskeys_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)
with open(os.path.join(OUT, "abskeys_%s.json" % SUFFIX), "w") as f:
    json.dump(truth, f, separators=(",", ":"))
    f.write("\n")

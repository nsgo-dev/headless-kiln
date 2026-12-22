# Builds testdata/deform/keys_<suffix>.blend, meshes whose shape keys are masked by vertex groups, relative to other keys, and keyed or driven past their slider ranges, saved on frame 4; and keys_<suffix>.json, where Blender puts every vertex of each mesh in the world on that frame, so the importer's morph targets and weights can be held to Blender's.
#
#   timeout 120 Blender -b --factory-startup --python make_keys_fixtures.py -- <testdata dir>/deform <suffix>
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


def grid(name, loc):
    bm = bmesh.new()
    bmesh.ops.create_grid(bm, x_segments=6, y_segments=4, size=1.0)
    me = bpy.data.meshes.new(name + "Mesh")
    bm.to_mesh(me)
    bm.free()
    ob = bpy.data.objects.new(name, me)
    scene.collection.objects.link(ob)
    ob.location, ob.rotation_euler = loc, (0.2, 0.1, 0.3)
    g = ob.vertex_groups.new(name="Ramp")
    for v in me.vertices:
        g.add([v.index], round(min(max(0.5 + v.co.x / 2, 0.0), 1.0), 3), "REPLACE")
    ob.shape_key_add(name="Basis")
    return ob


def key(ob, name, lift, relative=None):
    k = ob.shape_key_add(name=name, from_mix=False)
    for i, p in enumerate(k.data):
        x, y = ob.data.vertices[i].co.x, ob.data.vertices[i].co.y
        p.co.z += lift * (1 + 0.3 * math.sin(2 * x + y))
        p.co.x += 0.1 * lift * y
    if relative is not None:
        k.relative_key = relative
        for i, p in enumerate(k.data):
            p.co += relative.data[i].co - ob.data.vertices[i].co
    return k


def build():
    ob = grid("KeyMasked", (0, 0, 0))
    k = key(ob, "Lift", 0.6)
    k.vertex_group, k.value = "Ramp", 0.8

    ob = grid("KeyChain", (3, 0, 0))
    a = key(ob, "Base", 0.4)
    b = key(ob, "OnBase", -0.5, relative=a)
    a.value, b.value, b.vertex_group = 0.3, 0.7, "Ramp"

    ob = grid("KeySlider", (6, 0, 0))
    up, down = key(ob, "Up", 0.5), key(ob, "Down", -0.4)
    up.slider_min, up.slider_max = -0.5, 1.8
    down.slider_min, down.slider_max = -0.5, 1.0
    for kb in (up, down):
        for frame in (1, 4):
            kb.keyframe_insert("value", frame=frame)
    # Setting a key's value clamps it to the slider, so the curves are given values past it directly.
    action = ob.data.shape_keys.animation_data.action
    for c in action.layers[0].strips[0].channelbags[0].fcurves:
        y = 2.5 if '"Up"' in c.data_path else -1.2
        p = c.keyframe_points[1]
        p.co.y, p.handle_left.y, p.handle_right.y = y, y, y
        c.update()

    ob = grid("KeyDriven", (9, 0, 0))
    k = key(ob, "Pushed", 0.3)
    k.slider_max = 1.2
    d = k.driver_add("value").driver
    d.type, d.expression = "SCRIPTED", "frame - 1"


build()
scene.frame_set(4)
bpy.context.view_layer.update()


def world(ob):
    ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get())
    me = ev.to_mesh()
    out = [[round(x, 6) + 0.0 for x in ev.matrix_world @ v.co] for v in me.vertices]
    ev.to_mesh_clear()
    return out


truth = {"blender": bpy.app.version_string, "frame": scene.frame_current, "world": {ob.name: world(ob) for ob in scene.objects if ob.type == "MESH"}}
os.makedirs(OUT, exist_ok=True)
bpy.data.libraries.write(os.path.join(OUT, "keys_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)
with open(os.path.join(OUT, "keys_%s.json" % SUFFIX), "w") as f:
    json.dump(truth, f, separators=(",", ":"))
    f.write("\n")

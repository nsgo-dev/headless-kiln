"""Records Blender's Warp modifier as goldens for warp_blender_test.go, which checks sceneclothproxy.Warp against them.

Each case warps a 4x4x4 lattice of loose vertices with a Warp modifier between two empties and stores the evaluated positions in ../warp_blender.json. A point case's from empty is only translated, matching WarpSpec.From, and its to empty carries the rotation and scale WarpSpec.Rotate and Scale add; a node case gives both empties full transforms, and the turned case parents the to empty under a transformed empty so its local rotation and scale are what WarpSpec adds on top of ToNode.

Run from apps/kiln/internal/cli/clitests12:

    timeout 300 /Applications/Blender.app/Contents/MacOS/Blender -b --factory-startup --python testdata/gen/warp_blender.py
"""

import json
import math
import os

import bpy

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "warp_blender.json")


def lattice():
    return [(-1.2 + 0.8 * i, -1.2 + 0.8 * j, -1.2 + 0.8 * k) for i in range(4) for j in range(4) for k in range(4)]


def frame(loc, rot=(0, 0, 0), scale=(1, 1, 1)):
    return {"loc": list(loc), "rot": list(rot), "scale": list(scale)}


def empty(name, f, parent=None):
    e = bpy.data.objects.new(name, None)
    bpy.context.scene.collection.objects.link(e)
    e.parent = parent
    e.location = f["loc"]
    e.rotation_mode = "XYZ"
    e.rotation_euler = [math.radians(a) for a in f["rot"]]
    e.scale = f["scale"]
    return e


def run(c):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    me = bpy.data.meshes.new("m")
    me.from_pydata(lattice(), [], [])
    me.update()
    ob = bpy.data.objects.new("m", me)
    bpy.context.scene.collection.objects.link(ob)
    fr = empty("From", c["from"])
    to = empty("To", c["to"])
    if c.get("turn"):
        to = empty("Turn", c["turn"], parent=to)
    bpy.context.view_layer.update()
    for key, ob_ in (("from", fr), ("to", to.parent or to)):
        q = ob_.matrix_world.to_quaternion()
        c[key]["quat"] = [q.w, q.x, q.y, q.z]
    md = ob.modifiers.new("w", "WARP")
    md.object_from, md.object_to = fr, to
    md.strength = c["strength"]
    md.use_volume_preserve = c["mode"] == "transform"
    md.falloff_type = c["falloff"].upper().replace("-", "_")
    md.falloff_radius = c.get("radius", 1)
    dg = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(dg)
    m = ev.to_mesh()
    out = [[round(x, 6) for x in v.co] for v in m.vertices]
    ev.to_mesh_clear()
    return out


cases = []
for mode in ("offset", "transform"):
    cases += [
        {"name": "points_" + mode, "nodes": False, "from": frame((1, 0, 1)), "to": frame((2, 3, -1), (0, 90, 0), (2, 2, 2)), "strength": 1, "mode": mode, "falloff": "none"},
        {"name": "points_turned_" + mode, "nodes": False, "from": frame((0.2, -0.1, 0.4)), "to": frame((0.5, 0.3, -0.2), (10, 20, 30), (1.2, 0.9, 1.1)), "strength": 0.8, "mode": mode, "falloff": "none"},
        {"name": "nodes_smooth_" + mode, "nodes": True, "from": frame((0.3, 0.2, -0.4), (10, 20, 30)), "to": frame((1, 0.5, 0.2), (-15, 40, 5), (1.2, 0.8, 1)), "strength": 0.6, "mode": mode, "falloff": "smooth", "radius": 2.5},
        {"name": "nodes_negative_" + mode, "nodes": True, "from": frame((0.3, 0.2, -0.4), (10, 20, 30)), "to": frame((1, 0.5, 0.2), (-15, 40, 5), (1.2, 0.8, 1)), "strength": -0.7, "mode": mode, "falloff": "none"},
        {"name": "nodes_negative_full_" + mode, "nodes": True, "from": frame((0, 0, 0)), "to": frame((0.5, -0.25, 1), (0, 0, 60), (1.5, 1.5, 1.5)), "strength": -1, "mode": mode, "falloff": "none"},
        {"name": "nodes_negative_sphere_" + mode, "nodes": True, "from": frame((0.1, 0, 0.2), (0, 0, 20)), "to": frame((0.6, 0.2, 0.1), (30, 0, 0), (0.7, 1.3, 1)), "strength": -1.4, "mode": mode, "falloff": "sphere", "radius": 2.2},
        {"name": "scaled_from_" + mode, "nodes": True, "from": frame((-0.2, 0.1, 0.3), (0, 30, 0), (1.5, 1, 0.5)), "to": frame((0.4, -0.6, 0.5), (25, 0, -35)), "strength": 1.3, "mode": mode, "falloff": "sphere", "radius": 3},
        {"name": "to_turned_" + mode, "nodes": True, "from": frame((0, 0.3, 0)), "to": frame((0.2, 0.4, -0.3), (0, 45, 0), (1.1, 1.1, 1.1)), "turn": frame((0, 0, 0), (20, -10, 35), (0.8, 1.2, 1)), "strength": 0.9, "mode": mode, "falloff": "linear", "radius": 2.8},
    ]
for f in ("linear", "root", "sharp", "inverse-square", "constant", "sphere", "smooth"):
    cases.append({"name": "falloff_" + f, "nodes": False, "from": frame((0.1, -0.3, 0.2)), "to": frame((0.6, 0.4, -0.1), (0, 0, 45)), "strength": 1, "mode": "offset", "falloff": f, "radius": 1.7})

for c in cases:
    c["positions"] = run(c)
with open(OUT, "w") as fh:
    json.dump({"blender": bpy.app.version_string, "rest": [list(p) for p in lattice()], "cases": cases}, fh, separators=(",", ":"))
    fh.write("\n")

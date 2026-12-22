"""Golden weights of the Vertex Weight Edit, Mix and Proximity modifiers, read back from Blender's evaluated mesh.

Run: Blender --background --factory-startup --python vertex_weight.py (writes ../vertex_weight.json)."""

import json
import os

import bpy

XS = [0.0, 0.1, 0.25, 0.3, 0.49, 0.5, 0.51, 0.75, 0.9, 1.0]
PAIRS = [(0.6, 0.2), (0.2, 0.6), (0.5, 0.0), (0.0, 0.0), (0.9, 0.7), (0.3, 0.3), (1.0, 0.25), (0.05, 0.8)]
DISTS = [0.0, 0.25, 0.5, 0.9, 1.0, 1.1, 1.5, 2.0, 3.0]
RANGES = [(0.0, 2.0), (2.0, 0.0), (0.5, 1.5), (1.0, 1.0)]


def line_object(name, n, groups):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(float(i), 0.0, 0.0) for i in range(n)], [], [])
    ob = bpy.data.objects.new(name, me)
    bpy.context.scene.collection.objects.link(ob)
    for g, ws in groups.items():
        vg = ob.vertex_groups.new(name=g)
        for i, w in enumerate(ws):
            vg.add([i], w, 'REPLACE')
    return ob


def evaluated_weights(ob, group):
    bpy.context.view_layer.update()
    dg = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(dg)
    gi = ev.vertex_groups[group].index
    out = []
    for v in ev.data.vertices:
        w = None
        for g in v.groups:
            if g.group == gi:
                w = g.weight
        out.append(w)
    return out


def clear():
    for ob in list(bpy.data.objects):
        bpy.data.objects.remove(ob)


out = {"x": XS, "falloff": {}, "pairs": PAIRS, "mix": {}, "dists": DISTS, "ranges": RANGES, "proximity": []}

for f in ('LINEAR', 'SHARP', 'SMOOTH', 'ROOT', 'ICON_SPHERECURVE', 'STEP'):
    for inv in (False, True):
        clear()
        ob = line_object("edit", len(XS), {"A": XS})
        md = ob.modifiers.new("e", 'VERTEX_WEIGHT_EDIT')
        md.vertex_group = "A"
        md.falloff_type = f
        md.invert_falloff = inv
        out["falloff"][f.lower().replace("icon_spherecurve", "sphere") + ("/invert" if inv else "")] = evaluated_weights(ob, "A")

for mode in ('SET', 'ADD', 'SUB', 'MUL', 'DIV', 'DIF', 'AVG', 'MIN', 'MAX'):
    clear()
    ob = line_object("mix", len(PAIRS), {"A": [p[0] for p in PAIRS], "B": [p[1] for p in PAIRS]})
    md = ob.modifiers.new("m", 'VERTEX_WEIGHT_MIX')
    md.vertex_group_a = "A"
    md.vertex_group_b = "B"
    md.mix_mode = mode
    md.mix_set = 'ALL'
    out["mix"][mode.lower()] = evaluated_weights(ob, "A")

# Object mode weighs every vertex by the distance between the two objects' origins, so each distance is its own run.
for lo, hi in RANGES:
    row = []
    for d in DISTS:
        clear()
        target = bpy.data.objects.new("target", None)
        target.location = (d, 0.0, 0.0)
        bpy.context.scene.collection.objects.link(target)
        ob = line_object("prox", 1, {"A": [0.5]})
        md = ob.modifiers.new("p", 'VERTEX_WEIGHT_PROXIMITY')
        md.vertex_group = "A"
        md.target = target
        md.proximity_mode = 'OBJECT'
        md.min_dist = lo
        md.max_dist = hi
        md.falloff_type = 'LINEAR'
        row.append(evaluated_weights(ob, "A")[0])
    out["proximity"].append(row)

path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "vertex_weight.json")
with open(path, "w") as fh:
    json.dump(out, fh, indent=1)
    fh.write("\n")
print("wrote", path)

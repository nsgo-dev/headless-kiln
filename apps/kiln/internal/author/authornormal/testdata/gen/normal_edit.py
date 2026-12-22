"""Golden normals of the Normal Edit modifier, read back from Blender's evaluated corner normals: its mix step (mix mode, factor and max angle) and its radial mode with and without a target.

Run: Blender --background --factory-startup --python normal_edit.py (writes ../normal_edit.json)."""

import json
import math
import os

import bpy
from mathutils import Matrix, Vector

# Each mix case is a flat quad whose face normal is the old normal, edited in parallel directional mode so every corner gets the same new normal.
OLDS = [(0.0, 0.0, 1.0), (1.0, 2.0, 3.0), (-0.3, 0.8, 0.5)]
NEWS = [(1.0, 0.0, 0.0), (3.0, 2.0, 1.0), (0.2, -0.4, 0.9), (0.0, 0.6, -0.8)]
MIXES = ['COPY', 'ADD', 'SUB', 'MUL']
FACTORS = [1.0, 0.5, 0.8]
LIMITS_DEG = [180.0, 30.0, 75.0]


def r6(v):
    return [round(x, 6) for x in v]


def clear():
    for ob in list(bpy.data.objects):
        bpy.data.objects.remove(ob)


def quad(normal):
    n = Vector(normal).normalized()
    a = n.orthogonal().normalized()
    b = n.cross(a)
    vs = [tuple(s * a + t * b) for s, t in ((-1, -1), (1, -1), (1, 1), (-1, 1))]
    me = bpy.data.meshes.new("q")
    me.from_pydata(vs, [], [(0, 1, 2, 3)])
    ob = bpy.data.objects.new("q", me)
    bpy.context.scene.collection.objects.link(ob)
    return ob


def evaluated(ob):
    bpy.context.view_layer.update()
    return ob.evaluated_get(bpy.context.evaluated_depsgraph_get()).data


def mixed(mode, old, new):
    if mode == 'ADD':
        return old + new
    if mode == 'SUB':
        return new - old
    if mode == 'MUL':
        return Vector([a * b for a, b in zip(old, new)])
    return new


out = {"mix": []}
for old in OLDS:
    o = Vector(old).normalized()
    for new in NEWS:
        nn = Vector(new).normalized()
        for mix in MIXES:
            m = mixed(mix, o, nn)
            # A zero or exactly opposite mixed normal leaves the turn's direction undefined; skip it.
            if m.length < 1e-6 or o.cross(m.normalized()).length < 1e-6:
                continue
            for fac in FACTORS:
                for lim in LIMITS_DEG:
                    clear()
                    ob = quad(old)
                    target = bpy.data.objects.new("t", None)
                    target.location = new
                    bpy.context.scene.collection.objects.link(target)
                    md = ob.modifiers.new("n", 'NORMAL_EDIT')
                    md.mode = 'DIRECTIONAL'
                    md.use_direction_parallel = True
                    md.target = target
                    md.mix_mode = mix
                    md.mix_factor = fac
                    md.mix_limit = math.radians(lim)
                    md.no_polynors_fix = True
                    got = evaluated(ob).corner_normals[0].vector
                    out["mix"].append({"old": r6(o), "new": r6(nn), "mix": mix.lower(), "factor": fac, "limitDeg": lim, "got": r6(got)})

# Radial mode on an uneven box, without a target and with one inside it.
out["radial"] = []
for target_loc in (None, (0.3, -0.2, 0.1)):
    clear()
    bpy.ops.mesh.primitive_cube_add(size=1)
    ob = bpy.context.active_object
    ob.data.transform(Matrix.Diagonal((2.0, 1.0, 0.5, 1.0)))
    for v in ob.data.vertices:
        v.co.x += 0.1 * v.index
    md = ob.modifiers.new("n", 'NORMAL_EDIT')
    md.mode = 'RADIAL'
    md.no_polynors_fix = True
    if target_loc is not None:
        t = bpy.data.objects.new("t", None)
        t.location = target_loc
        bpy.context.scene.collection.objects.link(t)
        md.target = t
    me = evaluated(ob)
    normals = [None] * len(me.vertices)
    for li, loop in enumerate(me.loops):
        if normals[loop.vertex_index] is None:
            normals[loop.vertex_index] = r6(me.corner_normals[li].vector)
    out["radial"].append({
        "target": target_loc,
        "positions": [r6(v.co) for v in ob.data.vertices],
        "faces": [list(p.vertices) for p in ob.data.polygons],
        "normals": normals,
    })

path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "normal_edit.json")
with open(path, "w") as fh:
    json.dump(out, fh, separators=(",", ":"))
    fh.write("\n")
print("wrote", path, len(out["mix"]))

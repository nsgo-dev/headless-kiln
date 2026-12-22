"""Quads that Blender's Face > Triangles to Quads makes from small triangle meshes, with Topology Influence off.

Each mesh is triangles only; each case records the vertex sets of the quads the operator leaves.

Run from this directory: blender --background --factory-startup --python quadify.py -- ../quadify_blender.json
"""

import json
import math
import random
import sys

import bmesh
import bpy


def jittered_grid(n, seed, jitter, height):
    rnd = random.Random(seed)
    verts = []
    for j in range(n + 1):
        for i in range(n + 1):
            dx = rnd.uniform(-jitter, jitter) if 0 < i < n else 0
            dz = rnd.uniform(-jitter, jitter) if 0 < j < n else 0
            verts.append((round(i + dx, 4), round(rnd.uniform(-height, height), 4), round(j + dz, 4)))
    tris = []
    for j in range(n):
        for i in range(n):
            a = j * (n + 1) + i
            b, c, d = a + 1, a + n + 1, a + n + 2
            if rnd.random() < 0.5:
                tris += [(a, c, d), (a, d, b)]
            else:
                tris += [(a, c, b), (b, c, d)]
    return verts, tris


def sphere(seg, rings, seed):
    # Jittered slightly so no two joins tie on quality, which would leave the choice to iteration order.
    rnd = random.Random(seed)
    j = lambda v: round(v + rnd.uniform(-0.02, 0.02), 5)
    verts = [(0.0, 1.0, 0.0)]
    for r in range(1, rings):
        phi = math.pi * r / rings
        for s in range(seg):
            th = 2 * math.pi * s / seg
            verts.append((j(math.sin(phi) * math.cos(th)), j(math.cos(phi)), j(math.sin(phi) * math.sin(th))))
    verts.append((0.0, -1.0, 0.0))
    tris = []
    for s in range(seg):
        tris.append((0, 1 + (s + 1) % seg, 1 + s))
    for r in range(rings - 2):
        for s in range(seg):
            a = 1 + r * seg + s
            b = 1 + r * seg + (s + 1) % seg
            c, d = a + seg, b + seg
            tris += [(a, b, d), (a, d, c)]
    last = len(verts) - 1
    for s in range(seg):
        a = 1 + (rings - 2) * seg + s
        tris.append((last, a, 1 + (rings - 2) * seg + (s + 1) % seg))
    return verts, tris


MESHES = {
    "grid": jittered_grid(6, 1, 0.3, 0.0),
    "bumpy": jittered_grid(6, 2, 0.25, 0.3),
    "wild": jittered_grid(5, 3, 0.45, 0.15),
    "rough": jittered_grid(6, 5, 0.35, 0.5),
    "steep": jittered_grid(5, 6, 0.3, 0.9),
    "sphere": sphere(10, 6, 4),
}
CASES = {"default": (40, 40), "open": (180, 180), "tight": (20, 20), "face-only": (60, 180)}

out = {"blender": bpy.app.version_string, "meshes": []}
for name, (verts, tris) in MESHES.items():
    rec = {"name": name, "positions": verts, "triangles": tris, "cases": []}
    for cname, (face, shape) in CASES.items():
        bpy.ops.wm.read_factory_settings(use_empty=True)
        me = bpy.data.meshes.new(name)
        me.from_pydata(verts, [], tris)
        me.update()
        ob = bpy.data.objects.new(name, me)
        bpy.context.scene.collection.objects.link(ob)
        bpy.context.view_layer.objects.active = ob
        ob.select_set(True)
        bpy.ops.object.mode_set(mode='EDIT')
        bpy.ops.mesh.select_all(action='SELECT')
        bpy.ops.mesh.tris_convert_to_quads(face_threshold=math.radians(face), shape_threshold=math.radians(shape), topology_influence=0)
        bpy.ops.object.mode_set(mode='OBJECT')
        quads = sorted(sorted(p.vertices) for p in me.polygons if len(p.vertices) == 4)
        rec["cases"].append({"name": cname, "faceAngle": face, "shapeAngle": shape, "quads": quads, "faces": len(me.polygons)})
    out["meshes"].append(rec)
path = sys.argv[sys.argv.index("--") + 1]
with open(path, "w") as f:
    json.dump(out, f, separators=(",", ":"))

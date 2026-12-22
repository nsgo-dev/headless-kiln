"""Reference tones of Blender's Paint > Dirty Vertex Colors operator on three small triangulated meshes and a spread of options.

Run from this directory: blender --background --factory-startup --python dirtyvc.py -- ../dirtyvc_blender.json
"""
import bpy, json, math, sys

def make(name, verts, tris):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], tris)
    me.update()
    ob = bpy.data.objects.new(name, me)
    bpy.context.scene.collection.objects.link(ob)
    return ob

def dirt(ob, **kw):
    for o in bpy.context.scene.objects:
        o.select_set(False)
    bpy.context.view_layer.objects.active = ob
    ob.select_set(True)
    me = ob.data
    for a in list(me.color_attributes):
        me.color_attributes.remove(a)
    # Point-domain attributes come out scaled per face corner, so read the corner domain and check every corner of a vertex agrees.
    ca = me.color_attributes.new("dirt", "FLOAT_COLOR", "CORNER")
    me.color_attributes.active_color = ca
    bpy.ops.object.mode_set(mode='VERTEX_PAINT')
    assert bpy.ops.paint.vertex_color_dirt(**kw) == {'FINISHED'}
    bpy.ops.object.mode_set(mode='OBJECT')
    tone = [None] * len(me.vertices)
    for loop, d in zip(me.loops, me.color_attributes["dirt"].data):
        v = d.color[0]
        if tone[loop.vertex_index] is not None:
            assert abs(tone[loop.vertex_index] - v) < 1e-6, (loop.vertex_index, tone[loop.vertex_index], v)
        tone[loop.vertex_index] = v
    return [round(v, 7) for v in tone]

def grid(n, hfun):
    v = [(x - n / 2, hfun(x, z), z - n / 2) for z in range(n + 1) for x in range(n + 1)]
    t = []
    for z in range(n):
        for x in range(n):
            a = z * (n + 1) + x
            b, c, d = a + 1, a + n + 1, a + n + 2
            t += [(a, c, d), (a, d, b)]
    return v, t

def stair():
    # Floor, riser and top of one step, welded along the two edges, extruded along z; y is up.
    prof = [(-2, 0), (-1.5, 0), (-1, 0), (-0.5, 0), (0, 0), (0, 0.5), (0, 1), (0.5, 1), (1, 1), (1.5, 1), (2, 1)]
    nz = 3
    v = [(x, y, z * 0.75) for z in range(nz + 1) for (x, y) in prof]
    m = len(prof)
    t = []
    for z in range(nz):
        for i in range(m - 1):
            a = z * m + i
            b, c, d = a + 1, a + m, a + m + 1
            t += [(a, c, d), (a, d, b)]
    return v, t

def cube():
    v = [(x, y, z) for x in (-1, 1) for y in (-1, 1) for z in (-1, 1)]
    q = [(0, 1, 3, 2), (4, 6, 7, 5), (0, 4, 5, 1), (2, 3, 7, 6), (0, 2, 6, 4), (1, 5, 7, 3)]
    t = []
    for a, b, c, d in q:
        t += [(a, b, c), (a, c, d)]
    return v, t

def bumps(x, z):
    return round(0.6 * math.sin(1.3 * x) * math.cos(0.9 * z) + 0.15 * x, 4)

meshes = {"bumps": grid(6, bumps), "stair": stair(), "cube": cube()}
cases = {
    "default": {},
    "raw": {"blur_iterations": 0, "normalize": False},
    "raw-normalized": {"blur_iterations": 0},
    "dirt-only": {"blur_iterations": 0, "dirt_only": True, "normalize": False},
    "angles": {"blur_iterations": 0, "clean_angle": math.radians(120), "dirt_angle": math.radians(60), "normalize": False},
    "blur": {"blur_iterations": 3, "blur_strength": 0.5, "normalize": False},
    "blur-normalized": {"blur_iterations": 2, "blur_strength": 0.8},
}
bpy.ops.wm.read_factory_settings(use_empty=True)
out = {"blender": bpy.app.version_string, "meshes": []}
for name, (v, t) in meshes.items():
    ob = make(name, v, t)
    rec = {"name": name, "positions": [list(p) for p in v], "triangles": [list(x) for x in t], "cases": []}
    for cname, kw in cases.items():
        rec["cases"].append({"name": cname, "options": kw, "tones": dirt(ob, **kw)})
    out["meshes"].append(rec)
path = sys.argv[sys.argv.index("--") + 1]
with open(path, "w") as f:
    json.dump(out, f, separators=(",", ":"))

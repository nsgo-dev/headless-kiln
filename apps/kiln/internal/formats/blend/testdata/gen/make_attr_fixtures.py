# Builds testdata/attrs/attrs_<suffix>.blend, meshes carrying edge and vertex creases, bevel weights, sharp edges and UV seams, a cube creased for subdivision, and generic attributes of every type on every domain with face sets and a sculpt mask; attrs_<suffix>.json, what Blender's Python API reads of them and the bounds its Subdivision Surface modifier gives the creased cube; and attrs_<suffix>.glb, Blender's glTF export with its Attributes option on, so the reader and the importer can be held to Blender's.
#
#   timeout 120 Blender -b --factory-startup --python make_attr_fixtures.py -- <testdata dir>/attrs <suffix>
import bmesh
import bpy
import json
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def cube(name, loc, size=2):
    me = bpy.data.meshes.new(name)
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=size)
    bm.to_mesh(me)
    bm.free()
    ob = bpy.data.objects.new(name, me)
    ob.location = loc
    scene.collection.objects.link(ob)
    return ob


def grid(name, loc):
    # A 3x3 grid of vertices: 4 quads, 12 edges, 16 corners.
    me = bpy.data.meshes.new(name)
    bm = bmesh.new()
    bmesh.ops.create_grid(bm, x_segments=2, y_segments=2, size=1)
    bm.to_mesh(me)
    bm.free()
    ob = bpy.data.objects.new(name, me)
    ob.location = loc
    scene.collection.objects.link(ob)
    return ob


# Marks: every kind of edge and vertex mark on some edges and vertices, moved and turned so the marks' world positions are checked.
marks = cube("Marks", (0, 0, 0))
marks.rotation_euler = (0.3, 0.2, 0.1)
marks.scale = (1, 2, 1)
me = marks.data
crease = me.attributes.new("crease_edge", "FLOAT", "EDGE")
bevel = me.attributes.new("bevel_weight_edge", "FLOAT", "EDGE")
for i, (c, b) in enumerate([(1, 0), (0.5, 0.25), (0, 1), (0.75, 0)]):
    crease.data[i].value, bevel.data[i].value = c, b
me.edges[4].use_edge_sharp = True
me.edges[5].use_seam = True
me.edges[6].use_seam = True
me.edges[6].use_edge_sharp = True
vcrease = me.attributes.new("crease_vert", "FLOAT", "POINT")
vbevel = me.attributes.new("bevel_weight_vert", "FLOAT", "POINT")
vcrease.data[0].value, vbevel.data[1].value = 0.5, 0.75

# Creased: the four edges around the top face fully creased, which kiln subdiv must keep flat as Blender's Subdivision Surface modifier does.
creased = cube("Creased", (5, 0, 0))
cme = creased.data
cr = cme.attributes.new("crease_edge", "FLOAT", "EDGE")
top = {i for i, v in enumerate(cme.vertices) if v.co.z > 0}
for e in cme.edges:
    if set(e.vertices) <= top:
        cr.data[e.index].value = 1

# Attrs: an underscore attribute of every type on every domain, which Blender's exporter writes as glTF attributes named in upper case but for edges, strings and the 2D integers; one without the underscore, which it leaves out; face sets and a sculpt mask.
attrs = grid("Attrs", (0, 5, 0))
attrs.rotation_euler = (0, 0, 0.5)
ame = attrs.data
TYPES = ["FLOAT", "INT", "INT8", "BOOLEAN", "FLOAT2", "FLOAT_VECTOR", "FLOAT_COLOR", "BYTE_COLOR", "QUATERNION", "FLOAT4X4", "INT32_2D", "INT16_2D", "STRING"]
WIDTH = {"FLOAT": 1, "INT": 1, "INT8": 1, "BOOLEAN": 1, "FLOAT2": 2, "FLOAT_VECTOR": 3, "FLOAT_COLOR": 4, "BYTE_COLOR": 4, "QUATERNION": 4, "FLOAT4X4": 16, "INT32_2D": 2, "INT16_2D": 2}
PROP = {"FLOAT": "value", "INT": "value", "INT8": "value", "BOOLEAN": "value", "FLOAT2": "vector", "FLOAT_VECTOR": "vector", "FLOAT_COLOR": "color", "BYTE_COLOR": "color", "QUATERNION": "value", "FLOAT4X4": "value", "INT32_2D": "value", "INT16_2D": "value"}
DOMAINS = ["POINT", "EDGE", "FACE", "CORNER"]


def fill(a, t, seed):
    n = len(a.data)
    if t == "STRING":
        for i in range(n):
            a.data[i].value = b"s%d" % i
        return
    w = WIDTH[t]
    vals = []
    for i in range(n):
        for c in range(w):
            k = seed + i * 7 + c * 3
            if t == "BOOLEAN":
                vals.append(float((i + seed) % 2))
            elif t in ("INT", "INT32_2D"):
                vals.append(float(k * 1000 - 50000))
            elif t in ("INT8", "INT16_2D"):
                vals.append(float((k % 200) - 100))
            elif t in ("FLOAT_COLOR", "BYTE_COLOR"):
                vals.append(((k * 37) % 100) / 100)
            else:
                vals.append(k * 0.125 - 3)
    if t == "BOOLEAN":
        for i in range(n):
            a.data[i].value = bool(vals[i])
        return
    if t in ("INT", "INT8"):
        a.data.foreach_set(PROP[t], [int(v) for v in vals])
        return
    if t in ("INT32_2D", "INT16_2D"):
        a.data.foreach_set(PROP[t], [int(v) for v in vals])
        return
    a.data.foreach_set(PROP[t], vals)


seed = 0
for d in DOMAINS:
    for t in TYPES:
        a = ame.attributes.new("_%s_%s" % (t.lower(), d.lower()), t, d)
        fill(a, t, seed)
        seed += 5
fill(ame.attributes.new("plain", "FLOAT", "POINT"), "FLOAT", 99)
fs = ame.attributes.new(".sculpt_face_set", "INT", "FACE")
fs.data.foreach_set("value", [1, 2, 2, 3])
mask = ame.attributes.new(".sculpt_mask", "FLOAT", "POINT")
mask.data.foreach_set("value", [0, 0.25, 0.5, 0.75, 1, 1, 0, 0, 1])

bpy.context.view_layer.update()
out = {"blender": bpy.app.version_string, "objects": {}}


def world_edges(ob):
    m = ob.matrix_world
    return [[[round(c, 6) for c in m @ ob.data.vertices[v].co] for v in e.vertices] for e in ob.data.edges]


for ob in (marks, creased, attrs):
    me = ob.data
    rec = {"edges": [list(e.vertices) for e in me.edges], "world_edges": world_edges(ob), "attributes": {}}
    for a in me.attributes:
        if a.name in ("position", ".edge_verts", ".corner_vert", ".corner_edge"):
            continue
        entry = {"domain": a.domain, "type": a.data_type}
        if a.data_type == "STRING":
            entry["values"] = [x.value.decode() for x in a.data]
        elif a.data_type == "BOOLEAN":
            entry["values"] = [1.0 if x.value else 0.0 for x in a.data]
        else:
            vals = [0.0] * (len(a.data) * WIDTH[a.data_type])
            a.data.foreach_get(PROP[a.data_type], vals)
            entry["values"] = [round(v, 6) for v in vals]
        rec["attributes"][a.name] = entry
    rec["seams"] = [1.0 if e.use_seam else 0.0 for e in me.edges]
    rec["sharp"] = [1.0 if e.use_edge_sharp else 0.0 for e in me.edges]
    out["objects"][ob.name] = rec

# The creased cube's bounds after two levels of Catmull-Clark, at the subdivided vertices rather than on the limit surface, as kiln subdiv places them; in glTF's Y-up frame.
mod = creased.modifiers.new("Subdivision", "SUBSURF")
mod.levels = 2
mod.use_limit_surface = False
bpy.context.view_layer.update()
ev = creased.evaluated_get(bpy.context.evaluated_depsgraph_get())
pts = [creased.matrix_world @ v.co for v in ev.data.vertices]
lo = [min(p[i] for p in pts) for i in range(3)]
hi = [max(p[i] for p in pts) for i in range(3)]
out["subdivided"] = {"Creased": {"lo": [round(lo[0], 6), round(lo[2], 6), round(-hi[1], 6)], "hi": [round(hi[0], 6), round(hi[2], 6), round(-lo[1], 6)], "vertices": len(ev.data.vertices)}}
creased.modifiers.remove(mod)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "attrs_%s.blend" % SUFFIX), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "attrs_%s.glb" % SUFFIX), export_format="GLB", export_apply=False, export_attributes=True)
with open(os.path.join(OUT, "attrs_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))

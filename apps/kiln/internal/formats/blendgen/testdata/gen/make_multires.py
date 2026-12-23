# Builds testdata/multires_<suffix>.blend, meshes run through the Multiresolution modifier with sculpted displacement at different levels and settings, and multires_<suffix>.json.gz, every such mesh as Blender evaluates it (its vertex, edge and face counts, positions, faces, edges, UV maps, colours, vertex group weights and corner normals in element order), so blendgen can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_multires.py -- <blendgen testdata dir> <suffix>
import bpy
import gzip
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def wobble(i, k):
    """A deterministic offset in [-1, 1] for element i, component k."""
    return math.sin(12.9898 * i + 78.233 * k) * 0.5 + math.cos(4.1414 * i * (k + 1)) * 0.5


def sheet(name):
    """A 3x2 grid of quads with a triangle and a pentagon on its edges and a loose edge chain, one crease and one vertex crease, a UV map with two islands, a corner colour and a vertex group."""
    W, H = 3, 2
    verts = [(i + 0.15 * wobble(j * 5 + i, 0), j + 0.15 * wobble(j * 5 + i, 1), 0.3 * wobble(j * 5 + i, 2)) for j in range(H + 1) for i in range(W + 1)]
    faces = [(j * (W + 1) + i, j * (W + 1) + i + 1, (j + 1) * (W + 1) + i + 1, (j + 1) * (W + 1) + i) for j in range(H) for i in range(W)]
    n = len(verts)
    verts += [(1.5, -0.9, 0.2)]
    faces.append((1, n, 2))
    verts += [(4.8, 0.4, 0.1), (5.1, 1.2, -0.2), (4.7, 2.2, 0.3)]
    faces.append((3, n + 1, n + 2, n + 3, 7))
    loose = len(verts)
    verts += [(6.5, 0.0, 0.0), (7.4, 0.3, 0.2), (8.0, 1.2, -0.1)]
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [(loose, loose + 1), (loose + 1, loose + 2)], faces)
    me.update()
    ce = me.attributes.new("crease_edge", "FLOAT", "EDGE")
    for i, e in enumerate(me.edges):
        if tuple(sorted(e.vertices)) == (5, 6):
            ce.data[i].value = 0.5
    cv = me.attributes.new("crease_vert", "FLOAT", "POINT")
    cv.data[9].value = 0.6
    decorate(me, lambda p: 0 if p.index % 3 == 0 else 1)
    return me


def box(name):
    """A cube with its top face split in two, so its vertices meet three, four and five faces, with the same attributes as sheet."""
    verts = [(x, y, z) for z in (-1, 1) for y in (-1, 1) for x in (-1, 1)]
    verts += [(0.1, -1, 1), (-0.1, 1, 1)]
    faces = [(0, 2, 3, 1), (0, 1, 5, 4), (1, 3, 7, 5), (3, 2, 6, 7), (2, 0, 4, 6), (4, 8, 9, 6), (8, 5, 7, 9)]
    verts = [(x + 0.1 * wobble(i, 0), y + 0.1 * wobble(i, 1), z + 0.1 * wobble(i, 2)) for i, (x, y, z) in enumerate(verts)]
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    me.update()
    decorate(me, lambda p: p.index % 2)
    return me


def decorate(me, island):
    uv = me.uv_layers.new(name="UVMap")
    for p in me.polygons:
        isl = island(p)
        for li in p.loop_indices:
            v = me.loops[li].vertex_index
            co = me.vertices[v].co
            uv.data[li].uv = (0.1 * co.x + 0.6 * isl + 0.1 * co.z, 0.1 * co.y + 0.01 * wobble(v, 5))
    cc = me.color_attributes.new("CCol", "FLOAT_COLOR", "CORNER")
    for i in range(len(me.loops)):
        cc.data[i].color = (0.5 + 0.5 * wobble(i, 12), 0.5 + 0.5 * wobble(i, 13), 0.5, 1.0)


def multires(name, row, make, total, mode="CATMULL_CLARK", reshape=0.08, **kw):
    """An object of make's mesh with a Multiresolution modifier subdivided total times in mode, sculpted by reshaping it to its own top level moved by reshape at most, then set to kw."""
    ob = bpy.data.objects.new(name, make(name))
    ob.location = (0, 6 * row, 0)
    scene.collection.objects.link(ob)
    g = ob.vertex_groups.new(name="G")
    for i in range(len(ob.data.vertices)):
        g.add([i], 0.5 + 0.5 * wobble(i, 20), "REPLACE")
    m = ob.modifiers.new("Multires", "MULTIRES")
    bpy.context.view_layer.objects.active = ob
    with bpy.context.temp_override(object=ob, active_object=ob):
        for _ in range(total):
            bpy.ops.object.multires_subdivide(modifier="Multires", mode=mode)
    if reshape:
        dg = bpy.context.evaluated_depsgraph_get()
        target = ob.evaluated_get(dg).to_mesh().copy()
        ob.evaluated_get(dg).to_mesh_clear()
        for v in target.vertices:
            v.co.x += reshape * wobble(v.index, 30)
            v.co.y += reshape * wobble(v.index, 31)
            v.co.z += reshape * wobble(v.index, 32)
        t = bpy.data.objects.new(name + "Target", target)
        scene.collection.objects.link(t)
        with bpy.context.temp_override(object=ob, active_object=ob, selected_objects=[ob, t], selected_editable_objects=[ob, t]):
            bpy.ops.object.multires_reshape(modifier="Multires")
        bpy.data.objects.remove(t)
        bpy.data.meshes.remove(target)
    for a, v in kw.items():
        setattr(m, a, v)
    return ob


cases = [
    ("Sheet", sheet, 2, {}),
    ("Box", box, 2, {}),
    ("SheetLevel3", sheet, 3, {}),
    ("BoxLevel1", box, 3, {"levels": 1}),
    ("SheetLevel2Of3", sheet, 3, {"levels": 2}),
    ("Quality3", box, 2, {"quality": 3}),
    ("Corners", sheet, 2, {"boundary_smooth": "PRESERVE_CORNERS"}),
    ("NoCreases", sheet, 2, {"use_creases": False}),
    ("UVSmooth", sheet, 2, {"uv_smooth": "SMOOTH_ALL"}),
    ("UVCorners", sheet, 2, {"uv_smooth": "PRESERVE_CORNERS"}),
    ("Levels0", box, 2, {"levels": 0}),
]
for row, (name, make, total, kw) in enumerate(cases):
    multires(name, row, make, total, **kw)
# Displacement Blender stores itself: a simple subdivision kept flat, and a linear one.
multires("Simple", len(cases), box, 2, mode="SIMPLE", reshape=0)
multires("Linear", len(cases) + 1, sheet, 2, mode="LINEAR", reshape=0)
ob = multires("CustomNormals", len(cases) + 2, box, 1, use_custom_normals=True)
ob.data.normals_split_custom_set([(wobble(i, 22) * 0.3, wobble(i, 23) * 0.3, 1.0) for i in range(len(ob.data.loops))])

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "multires_%s.blend" % SUFFIX))

r = lambda v: [round(x, 5) + 0.0 for x in v]
out = {}
dg = bpy.context.evaluated_depsgraph_get()
for ob in scene.objects:
    ev = ob.evaluated_get(dg)
    me = ev.to_mesh()
    attrs = {}
    for a in me.attributes:
        if a.name in ("UVMap", "CCol"):
            vals = [r(d.color) if a.data_type == "FLOAT_COLOR" else r(d.vector) for d in a.data]
            attrs[a.name] = {"domain": a.domain, "type": a.data_type, "values": vals}
    groups = [g.name for g in ob.vertex_groups]
    out[ob.name] = {
        "vertices": len(me.vertices), "edges": len(me.edges), "faces": len(me.polygons),
        "positions": [r(v.co) for v in me.vertices],
        "polygons": [list(p.vertices) for p in me.polygons],
        "edgelist": [list(e.vertices) for e in me.edges],
        "attributes": attrs,
        "weights": [{groups[g.group]: round(g.weight, 5) for g in v.groups} for v in me.vertices],
        "normals": [r(n.vector) for n in me.corner_normals],
    }
    ev.to_mesh_clear()
with gzip.open(os.path.join(OUT, "multires_%s.json.gz" % SUFFIX), "wt", compresslevel=9) as f:
    json.dump(out, f, separators=(",", ":"))

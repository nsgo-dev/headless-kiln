# Builds testdata/subsurf_<suffix>.blend, one mesh run through the Subdivision Surface modifier with different settings, and subsurf_<suffix>.json.gz, every such mesh as Blender evaluates it (its vertex, edge and face counts, positions, faces, edges, UV maps, colour attributes, vertex group weights, generic attributes, edge flags, flat faces, material slots and corner normals in element order), so blendgen can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_subsurf.py -- <blendgen testdata dir> <suffix>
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
mats = [bpy.data.materials.new("M%d" % i) for i in range(3)]


def wobble(i, k):
    """A deterministic offset in [-1, 1] for element i, component k."""
    return math.sin(12.9898 * i + 78.233 * k) * 0.5 + math.cos(4.1414 * i * (k + 1)) * 0.5


def mesh(name, loc):
    """A 4x3 grid of quads with a triangle and a pentagon on its edges, a loose edge chain and a loose vertex, carrying creases, UV maps with islands, colours, vertex groups and attributes of every domain."""
    W, H = 4, 3
    verts = [(i + 0.15 * wobble(j * 5 + i, 0), j + 0.15 * wobble(j * 5 + i, 1), 0.3 * wobble(j * 5 + i, 2)) for j in range(H + 1) for i in range(W + 1)]
    faces = [(j * (W + 1) + i, j * (W + 1) + i + 1, (j + 1) * (W + 1) + i + 1, (j + 1) * (W + 1) + i) for j in range(H) for i in range(W)]
    n = len(verts)
    verts += [(2.0, -0.9, 0.2)]
    faces.append((1, n, 2))
    verts += [(5.8, 0.6, 0.1), (6.1, 1.6, -0.2), (5.7, 2.5, 0.3)]
    faces.append((4, n + 1, n + 2, n + 3, 9))
    loose = len(verts)
    verts += [(7.5, 0.0, 0.0), (8.4, 0.3, 0.2), (9.0, 1.2, -0.1), (8.0, 3.0, 1.0)]
    edges = [(loose, loose + 1), (loose + 1, loose + 2)]
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, edges, faces)
    me.update()
    for m in mats:
        me.materials.append(m)
    ce = me.attributes.new("crease_edge", "FLOAT", "EDGE")
    bw = me.attributes.new("bevel_weight_edge", "FLOAT", "EDGE")
    sh = me.attributes.new("sharp_edge", "BOOLEAN", "EDGE")
    sm = me.attributes.new("seam", "BOOLEAN", "EDGE") if "seam" not in me.attributes else me.attributes["seam"]
    ef = me.attributes.new("ef", "FLOAT", "EDGE")
    creases = {(6, 7): 0.4, (7, 8): 0.7, (12, 17): 1.0, (11, 12): 0.25}
    for i, e in enumerate(me.edges):
        key = tuple(sorted(e.vertices))
        ce.data[i].value = creases.get(key, 0.0)
        bw.data[i].value = 0.1 * (i % 4)
        sh.data[i].value = i % 5 == 1
        sm.data[i].value = i % 6 == 2
        ef.data[i].value = 0.5 + 0.4 * wobble(i, 3)
    cv = me.attributes.new("crease_vert", "FLOAT", "POINT")
    cv.data[13].value = 0.6
    sf = me.attributes["sharp_face"] if "sharp_face" in me.attributes else me.attributes.new("sharp_face", "BOOLEAN", "FACE")
    mi = me.attributes.new("material_index", "INT", "FACE")
    fi = me.attributes.new("fi", "INT", "FACE")
    for p in me.polygons:
        sf.data[p.index].value = p.index % 4 == 1
        mi.data[p.index].value = p.index % 3
        fi.data[p.index].value = 7 * p.index

    def island(f):
        # Three UV islands: an L-shaped one, the rest of the grid's lower rows and the top row with the extra faces.
        i, j = f % W, f // W
        if f >= W * H or j == 2:
            return 2
        if i == 0 or j == 0 and i < 3:
            return 0
        return 1

    uv = me.uv_layers.new(name="UVMap")
    second = me.uv_layers.new(name="Second")
    for p in me.polygons:
        isl = island(p.index)
        for li in p.loop_indices:
            v = me.loops[li].vertex_index
            co = me.vertices[v].co
            uv.data[li].uv = (0.1 * co.x + 0.6 * isl + 0.01 * wobble(v * 3 + isl, 4), 0.1 * co.y + 0.01 * wobble(v * 3 + isl, 5))
            second.data[li].uv = (0.05 * co.x + 0.02 * wobble(li, 6), 0.07 * co.y)
    pc = me.color_attributes.new("PCol", "FLOAT_COLOR", "POINT")
    pb = me.color_attributes.new("PByte", "BYTE_COLOR", "POINT")
    cc = me.color_attributes.new("CCol", "BYTE_COLOR", "CORNER")
    for i in range(len(me.vertices)):
        pc.data[i].color = (0.5 + 0.5 * wobble(i, 7), 0.5 + 0.5 * wobble(i, 8), 0.5 + 0.5 * wobble(i, 9), 1.0)
        pb.data[i].color = (0.5 + 0.5 * wobble(i, 10), 0.5 + 0.5 * wobble(i, 11), 0.2, 1.0)
    for i in range(len(me.loops)):
        cc.data[i].color = (0.5 + 0.5 * wobble(i, 12), 0.5 + 0.5 * wobble(i, 13), 0.5 + 0.5 * wobble(i, 14), 1.0)
    pf = me.attributes.new("pf", "FLOAT", "POINT")
    pv = me.attributes.new("pv", "FLOAT_VECTOR", "POINT")
    cf = me.attributes.new("cf", "FLOAT", "CORNER")
    pi = me.attributes.new("pi", "INT", "POINT")
    pbool = me.attributes.new("pbool", "BOOLEAN", "POINT")
    ci = me.attributes.new("ci", "INT", "CORNER")
    for i in range(len(me.vertices)):
        pf.data[i].value = wobble(i, 15)
        pv.data[i].vector = (wobble(i, 16), wobble(i, 17), wobble(i, 18))
        pi.data[i].value = 3 * i - 20
        pbool.data[i].value = i % 3 == 0
    for i in range(len(me.loops)):
        cf.data[i].value = wobble(i, 19)
        ci.data[i].value = 5 * i - 30
    ob = bpy.data.objects.new(name, me)
    ob.location = loc
    scene.collection.objects.link(ob)
    g0, g1 = ob.vertex_groups.new(name="G0"), ob.vertex_groups.new(name="G1")
    for i in range(len(me.vertices)):
        g0.add([i], 0.5 + 0.5 * wobble(i, 20), "REPLACE")
        if i % 3 == 0:
            g1.add([i], 0.5 + 0.5 * wobble(i, 21), "REPLACE")
    return ob


def subsurf(name, row, **kw):
    ob = mesh(name, (0, 5 * row, 0))
    m = ob.modifiers.new("Subdivision", "SUBSURF")
    for a, v in kw.items():
        setattr(m, a, v)
    return ob


cases = [
    ("Default", {}),
    ("Level2", {"levels": 2}),
    ("Level3", {"levels": 3}),
    ("Refined", {"levels": 2, "use_limit_surface": False}),
    ("RefinedSmoothUV", {"levels": 2, "use_limit_surface": False, "uv_smooth": "SMOOTH_ALL"}),
    ("Quality2", {"levels": 2, "quality": 2}),
    ("Corners", {"levels": 2, "boundary_smooth": "PRESERVE_CORNERS"}),
    ("NoCreases", {"levels": 2, "use_creases": False}),
    ("UVLinear", {"levels": 2, "uv_smooth": "NONE"}),
    ("UVCorners", {"levels": 2, "uv_smooth": "PRESERVE_CORNERS"}),
    ("UVJunctions", {"levels": 2, "uv_smooth": "PRESERVE_CORNERS_AND_JUNCTIONS"}),
    ("UVConcave", {"levels": 2, "uv_smooth": "PRESERVE_CORNERS_JUNCTIONS_AND_CONCAVE"}),
    ("UVSmooth", {"levels": 2, "uv_smooth": "SMOOTH_ALL"}),
    ("Simple", {"levels": 2, "subdivision_type": "SIMPLE", "use_limit_surface": False}),
    ("Levels0", {"levels": 0}),
]
for row, (name, kw) in enumerate(cases):
    subsurf(name, row, **kw)

# Custom normals, carried along when the modifier is asked to.
for row, flag in ((len(cases), True), (len(cases) + 1, False)):
    ob = subsurf("CustomNormals" if flag else "CustomNormalsOff", row, levels=1, use_custom_normals=flag)
    me = ob.data
    me.normals_split_custom_set([(wobble(i, 22) * 0.3, wobble(i, 23) * 0.3, 1.0) for i in range(len(me.loops))])

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "subsurf_%s.blend" % SUFFIX))

# What each object records beyond its counts: Default and CustomNormals everything, the others what their settings change.
keep = {
    "Default": None, "CustomNormals": None,
    "Level2": {"positions", "polygons", "edgelist", "UVMap", "Second"},
    "Level3": {"positions", "polygons", "edgelist"},
    "CustomNormalsOff": {"normals"},
    "Levels0": {"positions"},
}
for name in ("Refined", "Quality2", "Corners", "NoCreases", "Simple"):
    keep[name] = {"positions", "UVMap"}
for name in ("RefinedSmoothUV", "UVLinear", "UVCorners", "UVJunctions", "UVConcave", "UVSmooth"):
    keep[name] = {"UVMap"}

r = lambda v: [round(x, 5) + 0.0 for x in v]
out = {}
dg = bpy.context.evaluated_depsgraph_get()
for ob in scene.objects:
    ev = ob.evaluated_get(dg)
    me = ev.to_mesh()
    attrs = {}
    for a in me.attributes:
        if a.name.startswith(".") or a.name == "position":
            continue
        if a.data_type in ("FLOAT_COLOR", "BYTE_COLOR"):
            vals = [r(d.color) for d in a.data]
        elif a.data_type in ("FLOAT2", "FLOAT_VECTOR"):
            vals = [r(d.vector) for d in a.data]
        elif a.data_type == "FLOAT":
            vals = [round(d.value, 5) + 0.0 for d in a.data]
        elif a.data_type in ("INT16_2D", "INT32_2D"):
            vals = [list(d.value) for d in a.data]
        else:
            vals = [int(d.value) for d in a.data]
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
    k = keep[ob.name]
    if k is not None:
        rec = out[ob.name]
        for field in ("positions", "polygons", "edgelist", "weights", "normals"):
            if field not in k:
                del rec[field]
        rec["attributes"] = {n: a for n, a in rec["attributes"].items() if n in k}
    ev.to_mesh_clear()
with gzip.open(os.path.join(OUT, "subsurf_%s.json.gz" % SUFFIX), "wt", compresslevel=9) as f:
    json.dump(out, f, separators=(",", ":"))

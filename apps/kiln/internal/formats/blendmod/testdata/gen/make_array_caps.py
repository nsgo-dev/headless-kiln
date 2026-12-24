# Builds testdata/arraycaps_b52.blend, meshes run through Array modifiers with start and end caps or fitted to a curve, and arraycaps_b52.json.gz, each such mesh as Blender evaluates it: its positions, faces, each face's material slot and shading, its UV map, colour attribute and vertex group weights and its sharp edges, so kiln's Array modifier can be held to Blender's.
#
# The caps are placed one step before the first copy and one step after the last whatever the cap object's own transform, merged into those copies, and the copies' first into their last with First Last; the curves are measured along their first spline, times the curve object's scale. Each curve has two objects, Short and Long, whose offsets lie 1e-5 either side of the one at which Blender drops a copy, found by bisection, so that kiln's count only agrees with both when it measures the curve within that fraction of its length.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_array_caps.py -- <blendmod testdata dir>
import bpy
import gzip
import json
import math
import os
import sys

from mathutils import Vector

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = os.path.abspath(sys.argv[sys.argv.index("--") + 1])
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
ARRAYS = []
placed = [0]


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def mat(name):
    return bpy.data.materials.get(name) or bpy.data.materials.new(name)


def box(name, half=0.5):
    """A cube of the half size given, with a UV map, a point colour, a vertex group G1 on two of its vertices, two material slots, its second face in the second, its first face flat among smooth ones and its edge along X between vertices 0 and 4 sharp, an edge that merging copies along X leaves alone."""
    me = bpy.data.meshes.new(name)
    h = half
    v = [(x * h, y * h, z * h) for x in (-1, 1) for y in (-1, 1) for z in (-1, 1)]
    me.from_pydata(v, [], [(0, 1, 3, 2), (2, 3, 7, 6), (6, 7, 5, 4), (4, 5, 1, 0), (2, 6, 4, 0), (7, 3, 1, 5)])
    me.update()
    for n in ("MatA", "MatB"):
        me.materials.append(mat(n))
    me.polygons[1].material_index = 1
    for p in me.polygons:
        p.use_smooth = p.index != 0
    uv = me.uv_layers.new(name="UVMap")
    for i, d in enumerate(uv.data):
        d.uv = (i * 0.01, 0.5 + i * 0.005)
    col = me.color_attributes.new("Col", "FLOAT_COLOR", "POINT")
    for i, d in enumerate(col.data):
        d.color = (0.1 * i, 0.5, 0.2, 1)
    for e in me.edges:
        e.use_edge_sharp = sorted(e.vertices) == [0, 4]
    return me


def arr(name, me, **settings):
    """An object on mesh me with an Array modifier of the settings given; its vertex group G1 holds vertices 0 and 1."""
    ob = link(bpy.data.objects.new(name, me))
    k = placed[0]
    placed[0] += 1
    ob.location = (6 * (k % 8), 6 * (k // 8), 0)
    g = ob.vertex_groups.new(name="G1")
    g.add([0, 1], 0.7, "REPLACE")
    md = ob.modifiers.new("Array", "ARRAY")
    for key, value in settings.items():
        setattr(md, key, value)
    ARRAYS.append(ob)
    return ob


def cap(name, x, jitter=0.0, uv=True, groups=True, smooth=False, sharp=False):
    """A cap object: a quad in the plane at x with a fin, its two faces in material slots 0 and 2 of three, a UV map UVMap after another, Other, a vertex group G2 and then G1, and a transform the Array modifier does not use. jitter moves two corners of the quad off the plane's square."""
    me = bpy.data.meshes.new(name)
    me.from_pydata([(x, -0.5, -0.5), (x, 0.5 + jitter, -0.5), (x, 0.5, 0.5), (x + jitter, -0.5, 0.5), (x + 0.4, 0, 0)], [], [(0, 1, 2, 3), (0, 1, 4)])
    me.update()
    for n in ("MatB", "MatC", "MatA"):
        me.materials.append(mat(n))
    me.polygons[1].material_index = 2
    for p in me.polygons:
        p.use_smooth = smooth
    if sharp:
        me.edges[1].use_edge_sharp = True
    if uv:
        other = me.uv_layers.new(name="Other")
        for d in other.data:
            d.uv = (0.2, 0.2)
        main = me.uv_layers.new(name="UVMap")
        for i, d in enumerate(main.data):
            d.uv = (0.9, i * 0.1)
    ob = link(bpy.data.objects.new(name, me))
    ob.location = (-10, 20, 30)
    ob.rotation_euler = (0.2, 0, math.radians(90))
    ob.scale = (2, 2, 2)
    if groups:
        g2, g1 = ob.vertex_groups.new(name="G2"), ob.vertex_groups.new(name="G1")
        g1.add([0, 4], 0.3, "REPLACE")
        g2.add([1], 0.4, "REPLACE")
    return ob


def empty(name, loc, rot=(0, 0, 0), scale=(1, 1, 1)):
    e = link(bpy.data.objects.new(name, None))
    e.location, e.rotation_euler, e.scale = loc, rot, scale
    return e


def ring(name):
    """A quarter of a ring's wall between radii 1 and 2, its ends on the X and Y axes, so four copies turned 90 degrees close it."""
    me = bpy.data.meshes.new(name)
    me.from_pydata([(1, 0, 0), (2, 0, 0), (2, 0, 0.5), (1, 0, 0.5), (0, 1, 0), (0, 2, 0), (0, 2, 0.5), (0, 1, 0.5)], [], [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7)])
    me.update()
    uv = me.uv_layers.new(name="UVMap")
    for i, d in enumerate(uv.data):
        d.uv = (i * 0.02, 0.1)
    return me


def turned(ob):
    """Gives ob's Array modifier an offset object turned, scaled and moved a little from ob."""
    e = empty(ob.name + "Turn", ob.location + Vector((0.5, 1, 0.2)), (0, 0.1, math.radians(30)), (1.1, 1.1, 1.1))
    ob.modifiers["Array"].use_object_offset, ob.modifiers["Array"].offset_object = True, e
    return ob


# Caps one step before the first copy and one after the last, by relative offset, UV offset and a turned object; one copy; by an offset object and constant offset; a start cap alone; a cap with its own Array modifier, which Blender evaluates first; and caps with fit to length.
capA, capB = cap("CapA", 3.0), cap("CapB", -2.0, uv=False, groups=False, smooth=True, sharp=True)
ob = arr("CapsRelative", box("CapsRelative"), count=3, relative_offset_displace=(1, 0.2, 0), offset_u=0.25, offset_v=0.1, start_cap=capA, end_cap=capB)
ob.rotation_euler = (0.3, 0, 0.4)
arr("CapsOne", box("CapsOne"), count=1, start_cap=capA, end_cap=capB)
turned(arr("CapsObjectOffset", box("CapsObjectOffset"), count=3, use_relative_offset=False, use_constant_offset=True, constant_offset_displace=(1, 0, 0), start_cap=capB, end_cap=capA))
arr("CapsStartOnly", box("CapsStartOnly"), count=2, relative_offset_displace=(0, 0, 1.5), start_cap=capA)
evalcap = cap("CapEvaluated", 1.0)
evalcap.modifiers.new("Array", "ARRAY").relative_offset_displace = (0, 0, 1.2)
arr("CapEvaluatedArray", box("CapEvaluatedArray"), count=2, end_cap=evalcap)
arr("CapsFitLength", box("CapsFitLength"), fit_type="FIT_LENGTH", fit_length=2.5, start_cap=capA, end_cap=capB)
# A mesh without a sharp_face or sharp_edge attribute takes neither from its caps.
me = box("CapsNoSharp")
for p in me.polygons:
    p.use_smooth = True
for e in me.edges:
    e.use_edge_sharp = False
for a in ("sharp_face", "sharp_edge"):
    if a in me.attributes:
        me.attributes.remove(me.attributes[a])
arr("CapsNoSharp", me, count=2, start_cap=capB, end_cap=capA)

# Caps merged into the first and last copies within the merge distance, the copies keeping their own vertices; the start cap's jittered corners fall outside the smaller distance.
mstart, mend = cap("MergeStart", 0.5, jitter=0.003), cap("MergeEnd", -0.5)
arr("CapsMerge", box("CapsMerge"), count=3, relative_offset_displace=(1, 0, 0), use_merge_vertices=True, merge_threshold=0.01, start_cap=mstart, end_cap=mend)
arr("CapsMergeTight", box("CapsMergeTight"), count=2, relative_offset_displace=(1, 0, 0), use_merge_vertices=True, merge_threshold=0.001, start_cap=mstart, end_cap=mend)
# First Last only merges with Merge on.
arr("CapsFirstLastOnly", box("CapsFirstLastOnly"), count=2, relative_offset_displace=(1, 0, 0), use_merge_vertices_cap=True, merge_threshold=0.01, start_cap=mstart, end_cap=mend)

# A ring closed by First Last: the first copy's vertices go into the last's, which keep their own positions, here a little off as the turn is not quite 90 degrees; the caps sit at the ring's ends, the end cap merging into the last copy.
ringcap = bpy.data.meshes.new("RingCap")
ringcap.from_pydata([(1, 0, 0), (2, 0, 0), (2, 0, 0.5), (1, 0, 0.5), (1.5, -0.3, 0.25)], [], [(0, 1, 2, 3), (0, 1, 4)])
ringcap = link(bpy.data.objects.new("RingCap", ringcap))
quarter = empty("Quarter", (0, 0, 0), (0, 0, math.radians(90.005)))
for name, settings in (
    ("RingFirstLast", dict(use_merge_vertices=True, use_merge_vertices_cap=True)),
    ("RingFirstLastOnly", dict(use_merge_vertices_cap=True)),
    ("RingCaps", dict(use_merge_vertices=True, use_merge_vertices_cap=True, start_cap=ringcap, end_cap=ringcap)),
):
    ob = arr(name, ring(name), count=4, use_relative_offset=False, use_object_offset=True, offset_object=quarter, merge_threshold=0.001, **settings)
    ob.location = (0, 0, 0)


# Fit Curve: the copies span the length of the curve's first spline, as Blender's curve path measures it: its evaluated points joined by straight lines, closed round a cyclic spline, whether it is 2D or not, times the curve object's scale, here not uniform and rotated, whatever the array object's scale.
def curve(name, kind, pts, cyclic=False, res=12, dims="3D", order=4, endpoint=False, extra=None):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = dims
    for spline_pts in [pts] + ([extra] if extra else []):
        if kind == "BEZIER":
            s = cu.splines.new("BEZIER")
            s.bezier_points.add(len(spline_pts) - 1)
            for bp, p in zip(s.bezier_points, spline_pts):
                bp.co = p
                bp.handle_left_type = bp.handle_right_type = "AUTO"
        else:
            s = cu.splines.new(kind)
            s.points.add(len(spline_pts) - 1)
            for sp, p in zip(s.points, spline_pts):
                sp.co = (*p, 1)
            if kind == "NURBS":
                s.order_u = order
                s.use_endpoint_u = endpoint
        s.use_cyclic_u = cyclic
        s.resolution_u = res
    ob = link(bpy.data.objects.new(name, cu))
    ob.location = (-8, 0, 0)
    return ob


PTS = [(0, 0, 0), (3, 0, 0), (3, 4, 0.5), (0, 5, 1), (-1, 2, 0)]
CURVES = [
    curve("Poly", "POLY", PTS),
    curve("PolyCyclic", "POLY", PTS, cyclic=True),
    curve("Bezier", "BEZIER", PTS),
    curve("BezierCyclic", "BEZIER", PTS, cyclic=True, res=3),
    curve("Bezier2D", "BEZIER", PTS, dims="2D", res=5),
    curve("Nurbs", "NURBS", PTS),
    curve("NurbsEndpoint", "NURBS", PTS, endpoint=True, order=3),
    curve("NurbsCyclic", "NURBS", PTS, cyclic=True, res=7),
    curve("TwoSplines", "POLY", PTS[:3], extra=PTS),
]
scaled = curve("Scaled", "BEZIER", PTS)
scaled.scale, scaled.rotation_euler = (2, 0.5, 1), (0.3, 0, 0.2)
parented = curve("Parented", "POLY", PTS, cyclic=True)
parented.parent = empty("CurveParent", (0, -8, 0), (0, 0, 0.5), (1.5, 1, 1))
CURVES += [scaled, parented]


def evaluated_count(ob):
    dg = bpy.context.evaluated_depsgraph_get()
    n = len(ob.evaluated_get(dg).to_mesh().vertices)
    ob.evaluated_get(dg).to_mesh_clear()
    return n


def transition(cob, n):
    """The offset at which a single vertex arrayed along curve object cob drops from n+1 copies to n."""
    me = bpy.data.meshes.new("Probe")
    me.from_pydata([(0, 0, 0)], [], [])
    probe = link(bpy.data.objects.new("Probe", me))
    md = probe.modifiers.new("Array", "ARRAY")
    md.fit_type, md.curve, md.use_relative_offset, md.use_constant_offset = "FIT_CURVE", cob, False, True
    lo, hi = 1e-3, 100.0
    for _ in range(60):
        mid = (lo + hi) / 2
        md.constant_offset_displace = (mid, 0, 0)
        if evaluated_count(probe) > n:
            lo = mid
        else:
            hi = mid
    bpy.data.objects.remove(probe)
    bpy.data.meshes.remove(me)
    return hi


DELTA = 1e-5
for cob in CURVES:
    d = transition(cob, 8)
    for suffix, step in (("Short", d * (1 + DELTA)), ("Long", d * (1 - DELTA))):
        name = "Fit" + cob.name + suffix
        ob = arr(name, box(name, 0.05), fit_type="FIT_CURVE", curve=cob, use_relative_offset=False, use_constant_offset=True, constant_offset_displace=(step * 0.6, step * 0.8, 0))
        if cob.name == "Scaled":
            ob.scale = (0.5, 0.5, 0.5)
arr("FitNoCurve", box("FitNoCurve"), fit_type="FIT_CURVE", count=3)
turned(arr("FitCurveCaps", box("FitCurveCaps"), fit_type="FIT_CURVE", curve=CURVES[2], start_cap=capA, end_cap=capB))

# The goldens come from the file as saved, read again and evaluated twice. Blender does not make Fit Curve wait for the curve object's transform, so an evaluation that reaches the Array modifier first, as the first after opening a file may with several threads, takes the curve as unscaled; every later one, and a single thread's, scales it.
names = [ob.name for ob in ARRAYS]
path = os.path.join(OUT, "arraycaps_b52.blend")
bpy.ops.wm.save_as_mainfile(filepath=path, compress=True)
bpy.ops.wm.open_mainfile(filepath=path)
bpy.context.evaluated_depsgraph_get()
for n in names:
    bpy.data.objects[n].update_tag()
golden = {}
dg = bpy.context.evaluated_depsgraph_get()
dg.update()
for ob in (bpy.data.objects[n] for n in names):
    me = ob.evaluated_get(dg).to_mesh()
    uv = me.uv_layers.get("UVMap")
    col = me.attributes.get("Col")
    groups = {g.index: g.name for g in ob.vertex_groups}
    golden[ob.name] = {
        "Positions": [[round(x, 6) for x in v.co] for v in me.vertices],
        "Polygons": [list(p.vertices) for p in me.polygons],
        "Materials": [p.material_index for p in me.polygons],
        "Smooth": [p.use_smooth for p in me.polygons],
        "UV": [[round(x, 6) for x in uv.data[i].uv] for p in me.polygons for i in p.loop_indices] if uv else [],
        "Col": [[round(x, 6) for x in d.color] for d in col.data] if col else [],
        "G1": [next((round(g.weight, 6) for g in v.groups if groups.get(g.group) == "G1"), -1) for v in me.vertices],
        "Sharp": sorted(sorted(e.vertices) for e in me.edges if e.use_edge_sharp),
        "Edges": len(me.edges),
    }
    ob.evaluated_get(dg).to_mesh_clear()

with gzip.open(os.path.join(OUT, "arraycaps_b52.json.gz"), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)

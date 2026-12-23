# Builds testdata/curves_<suffix>.blend, curve and surface objects covering each spline type, fill, fill solver and fill rule, bevel, extrude, taper and twist option, and shape keys, relative and absolute, of Bézier and NURBS curves, and curves_<suffix>.json, the mesh Blender evaluates for each object, so blendcurve's output can be held to Blender's:
#
#   timeout 120 Blender -b --factory-startup --python make_curve_fixtures.py -- <testdata dir> <suffix>
import bpy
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
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
scene = bpy.context.scene
mats = []
for name, col in (("Red", (0.8, 0.1, 0.1, 1)), ("Blue", (0.1, 0.1, 0.8, 1))):
    m = bpy.data.materials.new(name)
    m.diffuse_color = col
    mats.append(m)


def curve(name, dims="3D", materials=(), **props):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = dims
    for m in materials:
        cu.materials.append(m)
    for k, v in props.items():
        setattr(cu, k, v)
    return cu


def bezier(cu, pts, cyclic=False, handles="AUTO", **props):
    sp = cu.splines.new("BEZIER")
    sp.bezier_points.add(len(pts) - 1)
    for i, (bp, p) in enumerate(zip(sp.bezier_points, pts)):
        co, extra = (p[0], p[1]) if isinstance(p[0], tuple) else (p, {})
        bp.co = co
        h = handles[i] if isinstance(handles, list) else handles
        bp.handle_left_type = bp.handle_right_type = h
        for k, v in extra.items():
            setattr(bp, k, v)
    sp.use_cyclic_u = cyclic
    for k, v in props.items():
        setattr(sp, k, v)
    return sp


def points(cu, kind, pts, cyclic=False, **props):
    sp = cu.splines.new(kind)
    sp.points.add(len(pts) - 1)
    for bp, p in zip(sp.points, pts):
        bp.co = (p[0], p[1], p[2], p[3] if len(p) > 3 else 1.0)
        if len(p) > 4:
            bp.tilt, bp.radius = p[4], p[5]
    sp.use_cyclic_u = cyclic
    for k, v in props.items():
        setattr(sp, k, v)
    return sp


def obj(name, data, loc=(0, 0, 0)):
    ob = bpy.data.objects.new(name, data)
    ob.location = loc
    scene.collection.objects.link(ob)
    return ob


WAVE = [(0, 0, 0), (1, 0, 0.5), (2, 1, 0), (2.5, 2, -0.5)]
CASES = []

# Bezier: auto, vector, aligned and free handles, tilt and radius on points, no bevel (only edges).
cu = curve("bezier_open", resolution_u=4)
sp = bezier(cu, [(WAVE[0], {}), (WAVE[1], {"tilt": 0.6, "radius": 1.5}), (WAVE[2], {"radius": 0.5}), (WAVE[3], {})], handles=["AUTO", "VECTOR", "ALIGNED", "FREE"])
sp.bezier_points[3].handle_left = (2.5, 1.5, 0.2)
CASES.append(obj("bezier_open", cu))

# Bezier round bevel with caps, minimum twist, tilt and radius.
cu = curve("bezier_bevel", materials=mats, resolution_u=5, bevel_depth=0.1, bevel_resolution=2, use_fill_caps=True)
bezier(cu, [(WAVE[0], {}), (WAVE[1], {"tilt": 0.6, "radius": 1.5}), (WAVE[2], {"radius": 0.5}), (WAVE[3], {"tilt": -0.3})])
bezier(cu, [(0, 0, 1), (0, 1, 1)], material_index=1)
CASES.append(obj("bezier_bevel", cu, (0, 4, 0)))

# Vector handles make straight segments of one point each; the curve starts straight up.
cu = curve("bezier_vector", resolution_u=6, bevel_depth=0.05, bevel_resolution=0)
bezier(cu, [(0, 0, 0), (0, 0, 1), (1, 0, 1), (1, 1, 1.5)], handles="VECTOR")
CASES.append(obj("bezier_vector", cu, (0, 8, 0)))

# Tilt and radius interpolation modes.
for tilt, radius in (("EASE", "CARDINAL"), ("CARDINAL", "BSPLINE"), ("BSPLINE", "EASE")):
    name = "interp_" + tilt.lower()
    cu = curve(name, resolution_u=4, bevel_depth=0.1, bevel_resolution=0)
    bezier(cu, [((0, 0, 0), {"radius": 0.5}), ((1, 0, 0.5), {"tilt": 1.0, "radius": 2.0}), ((2, 1, 0), {"tilt": -0.5, "radius": 1.0}), ((3, 1, 0), {"tilt": 0.3, "radius": 0.2}), ((4, 0, 0), {})], tilt_interpolation=tilt, radius_interpolation=radius)
    points(cu, "NURBS", [(0, 0, 1, 1, 0.5, 2.0), (1, 0, 1.5, 1, -0.5, 0.5), (2, 1, 1, 1, 1.0, 1.0), (3, 1, 1, 1, 0, 1.5)], order_u=3, resolution_u=2, tilt_interpolation=tilt, radius_interpolation=radius)
    CASES.append(obj(name, cu, (0, 12, 0)))

# Cyclic bezier with extrude, bevel and offset, flat shaded, two splines with materials.
cu = curve("bezier_cyclic", materials=mats, resolution_u=3, extrude=0.2, bevel_depth=0.05, bevel_resolution=1, offset=0.9)
bezier(cu, [(1, 0, 0), (0, 1, 0.3), (-1, 0, 0), (0, -1, -0.3)], cyclic=True, use_smooth=False)
bezier(cu, [(0, 0, 1), (1, 1, 1.5), (2, 0, 1)], material_index=1)
CASES.append(obj("bezier_cyclic", cu, (5, 0, 0)))

# Poly with Z-up and minimum twist, and a vertical run.
for mode in ("Z_UP", "MINIMUM"):
    cu = curve("poly_" + mode.lower(), twist_mode=mode, bevel_depth=0.1, bevel_resolution=0)
    points(cu, "POLY", [(0, 0, 0), (1, 0, 0), (1, 0, 1), (1, 1, 2), (0, 2, 2)])
    CASES.append(obj("poly_" + mode.lower(), cu, (-5, 0, 0)))

# A closed poly whose minimum twist does not meet itself, so the difference is spread along it.
cu = curve("poly_cyclic", bevel_depth=0.1, bevel_resolution=0)
points(cu, "POLY", [(1, 0, 0), (0.3, 1, 0.8), (-1, 0.2, 0), (0, -1, 0.6), (0.6, -0.6, -0.3)], cyclic=True)
CASES.append(obj("poly_cyclic", cu, (-5, 4, 0)))

# NURBS: endpoint order 4, cyclic order 3 with weights, Bezier knots order 4.
cu = curve("nurbs_endpoint", resolution_u=3, bevel_depth=0.05)
points(cu, "NURBS", [(0, 0, 0), (1, 0, 0.5), (2, 1, 0), (2.5, 2, -0.5), (3, 2, 0)], order_u=4, use_endpoint_u=True)
CASES.append(obj("nurbs_endpoint", cu, (0, -4, 0)))
cu = curve("nurbs_cyclic", resolution_u=4, extrude=0.1)
points(cu, "NURBS", [(1, 0, 0, 1), (0, 1, 0, 2), (-1, 0, 0.5, 0.5), (0, -1, 0, 1)], cyclic=True, order_u=3)
CASES.append(obj("nurbs_cyclic", cu, (4, -4, 0)))
cu = curve("nurbs_bezier", resolution_u=2)
points(cu, "NURBS", [(0, 0, 0), (1, 0, 0.5), (2, 1, 0), (2.5, 2, -0.5), (3, 2, 0), (4, 1, 0), (5, 0, 0)], order_u=4, use_bezier_u=True)
points(cu, "NURBS", [(0, 0, 1), (1, 0, 1.5), (2, 1, 1), (2.5, 2, 0.5)], order_u=3)
CASES.append(obj("nurbs_bezier", cu, (8, -4, 0)))
cu = curve("nurbs_wire", resolution_u=3)
points(cu, "NURBS", [(0, 0, 0), (1, 0, 0.5), (2, 1, 0), (2.5, 2, -0.5), (3, 2, 0)], order_u=3, use_endpoint_u=True)
points(cu, "NURBS", [(1, 0, 0, 1), (0, 1, 0, 2), (-1, 0, 0.5, 0.5), (0, -1, 0, 1)], cyclic=True, order_u=4)
points(cu, "POLY", [(0, 0, 2), (1, 0, 2), (1, 1, 2)], cyclic=True)
CASES.append(obj("nurbs_wire", cu, (12, -4, 0)))

# Taper and bevel objects.
taper = curve("taper_shape", resolution_u=4)
bezier(taper, [(0, 0.5, 0), (0.5, 1.5, 0), (1, 0.2, 0)])
taper_ob = obj("taper_shape", taper, (0, -8, 0))
profile = curve("bevel_shape", dims="2D")
points(profile, "POLY", [(-0.1, -0.05, 0), (0.1, -0.05, 0), (0, 0.1, 0)], cyclic=True)
profile_ob = obj("bevel_shape", profile, (2, -8, 0))
for mode in ("OVERRIDE", "MULTIPLY", "ADD"):
    cu = curve("taper_" + mode.lower(), resolution_u=6, bevel_depth=0.1, bevel_resolution=1, taper_object=taper_ob, taper_radius_mode=mode, use_fill_caps=True)
    bezier(cu, [(WAVE[0], {}), (WAVE[1], {"radius": 2.0}), (WAVE[2], {})])
    CASES.append(obj("taper_" + mode.lower(), cu, (0, -12, 0)))
cu = curve("bevel_object", resolution_u=4, bevel_mode="OBJECT", bevel_object=profile_ob, use_fill_caps=True)
bezier(cu, [WAVE[0], WAVE[1], WAVE[2]])
CASES.append(obj("bevel_object", cu, (4, -12, 0)))

# 3D fill modes on a beveled bezier.
for mode in ("BACK", "FRONT", "HALF"):
    cu = curve("fill3d_" + mode.lower(), resolution_u=4, bevel_depth=0.1, bevel_resolution=1, extrude=0.05, fill_mode=mode)
    bezier(cu, [WAVE[0], WAVE[1], WAVE[2]])
    CASES.append(obj("fill3d_" + mode.lower(), cu, (0, -16, 0)))

# 2D shapes: filled flat, filled with extrude and bevel on both sides, front only, none.
def shape(cu, cyclic=True):
    bezier(cu, [(1, 0, 0), (0, 1, 0), (-1, 0, 0), (0, -0.6, 0)], cyclic=cyclic)
    points(cu, "POLY", [(0.3, 0, 0), (0, 0.3, 0), (-0.3, 0, 0), (0, -0.2, 0)], cyclic=True)


for name, props in (("fill2d_flat", {"fill_mode": "BOTH"}), ("fill2d_both", {"fill_mode": "BOTH", "extrude": 0.2, "bevel_depth": 0.05, "bevel_resolution": 1}), ("fill2d_front", {"extrude": 0.1, "fill_mode": "FRONT"}), ("fill2d_back", {"bevel_depth": 0.05, "fill_mode": "BACK"}), ("fill2d_none", {"extrude": 0.1, "fill_mode": "NONE"})):
    cu = curve(name, dims="2D", resolution_u=3, **props)
    shape(cu)
    CASES.append(obj(name, cu, (0, -20, 0)))
cu = curve("fill2d_open", dims="2D", resolution_u=3, extrude=0.1)
shape(cu, cyclic=False)
CASES.append(obj("fill2d_open", cu, (4, -20, 0)))

# The CDT fill solver by each fill rule: overlapping squares, nested squares wound the same and the other way round, a figure eight that crosses itself, and the Bézier shape with its hole.
def square(cu, x, y, size, ccw=True):
    pts = [(x, y, 0), (x + size, y, 0), (x + size, y + size, 0), (x, y + size, 0)]
    points(cu, "POLY", pts if ccw else pts[::-1], cyclic=True)


for rule in ("EVEN_ODD", "NONZERO"):
    tag = rule.lower().replace("_", "")
    cu = curve("cdt_overlap_" + tag, dims="2D", fill_solver="CDT", fill_rule=rule, fill_mode="BOTH")
    square(cu, 0, 0, 1)
    square(cu, 0.5, 0.5, 1)
    CASES.append(obj("cdt_overlap_" + tag, cu, (8, -20, 0)))
    for same in (True, False):
        name = "cdt_nested_%s_%s" % ("same" if same else "opposite", tag)
        cu = curve(name, dims="2D", fill_solver="CDT", fill_rule=rule, fill_mode="BOTH", extrude=0.1)
        square(cu, 0, 0, 4)
        square(cu, 1, 1, 2, ccw=same)
        CASES.append(obj(name, cu, (12, -20, 0)))
    cu = curve("cdt_eight_" + tag, dims="2D", fill_solver="CDT", fill_rule=rule, fill_mode="BOTH")
    points(cu, "POLY", [(0, 0, 0), (2, 2, 0), (2, 0, 0), (0, 2, 0)], cyclic=True)
    CASES.append(obj("cdt_eight_" + tag, cu, (16, -20, 0)))
    cu = curve("cdt_shape_" + tag, dims="2D", resolution_u=3, fill_solver="CDT", fill_rule=rule, fill_mode="BOTH")
    shape(cu)
    CASES.append(obj("cdt_shape_" + tag, cu, (20, -20, 0)))


# Shape keys: a beveled Bézier curve of two relative keys, one moving its points, handles, tilt and radius at 0.6 and one beyond 1 within its slider range; a NURBS curve of one relative key; and a Bézier curve of absolute keys at an evaluation time between two keys.
def keyed(ob, keys):
    ob.shape_key_add(name="Basis")
    for name, value, fn in keys:
        kb = ob.shape_key_add(name=name, from_mix=False)
        fn(kb)
        kb.value = value
    return ob.data.shape_keys


cu = curve("keys_bezier", resolution_u=4, bevel_depth=0.1, bevel_resolution=1)
bezier(cu, [WAVE[0], WAVE[1], WAVE[2], WAVE[3]], handles="FREE")
ob = obj("keys_bezier", cu, (0, -28, 0))


def lift(kb):
    for i, d in enumerate(kb.data):
        d.co = (d.co[0], d.co[1], d.co[2] + 0.5 * i)
        d.handle_left = (d.handle_left[0] - 0.2, d.handle_left[1], d.handle_left[2] + 0.5 * i)
        d.handle_right = (d.handle_right[0] + 0.1, d.handle_right[1], d.handle_right[2] + 0.5 * i)
        d.tilt, d.radius = 0.4 * i, 1 + 0.5 * i


def spread(kb):
    kb.slider_min, kb.slider_max = -1, 2
    for d in kb.data:
        d.co = (d.co[0] * 1.5, d.co[1], d.co[2])
        d.handle_left = (d.handle_left[0] * 1.5, d.handle_left[1], d.handle_left[2])
        d.handle_right = (d.handle_right[0] * 1.5, d.handle_right[1], d.handle_right[2])


keyed(ob, [("Lift", 0.6, lift), ("Spread", 1.4, spread)])
CASES.append(ob)

cu = curve("keys_nurbs", resolution_u=3, bevel_depth=0.05)
points(cu, "NURBS", [(0, 0, 0), (1, 0, 0.5), (2, 1, 0), (2.5, 2, -0.5), (3, 2, 0)], order_u=4, use_endpoint_u=True)
ob = obj("keys_nurbs", cu, (4, -28, 0))


def bend(kb):
    for i, d in enumerate(kb.data):
        d.co = (d.co[0], d.co[1] + 0.3 * i * i, d.co[2])
        d.tilt, d.radius = 0.2 * i, 0.5 + 0.25 * i


keyed(ob, [("Bend", 0.75, bend)])
CASES.append(ob)

cu = curve("keys_absolute", resolution_u=3, bevel_depth=0.05)
bezier(cu, [WAVE[0], WAVE[1], WAVE[2]])
ob = obj("keys_absolute", cu, (8, -28, 0))


def far(kb):
    for d in kb.data:
        d.co = (d.co[0], d.co[1] + 2, d.co[2])
        d.handle_left = (d.handle_left[0], d.handle_left[1] + 2, d.handle_left[2])
        d.handle_right = (d.handle_right[0], d.handle_right[1] + 2, d.handle_right[2])


sk = keyed(ob, [("Far", 0, far)])
sk.use_relative = False
sk.eval_time = 5
CASES.append(ob)

# NURBS surfaces: an open 4x4 patch with endpoint U, uneven orders and a weight, and a tube cyclic in U, flat shaded.
def surface(op, name, loc):
    op(location=loc)
    ob = bpy.context.object
    bpy.ops.object.mode_set(mode="OBJECT")
    ob.name = ob.data.name = name
    return ob


ob = surface(bpy.ops.surface.primitive_nurbs_surface_surface_add, "surface_patch", (0, -24, 0))
sp = ob.data.splines[0]
for k, p in enumerate(sp.points):
    i, j = k % 4, k // 4
    p.co = (i, j, math.sin(i + j) * 0.5, 2.0 if (i, j) == (1, 1) else 1.0)
sp.order_u, sp.order_v = 3, 4
sp.use_endpoint_u = True
sp.resolution_u, sp.resolution_v = 3, 2
CASES.append(ob)
ob = surface(bpy.ops.surface.primitive_nurbs_surface_cylinder_add, "surface_tube", (4, -24, 0))
sp = ob.data.splines[0]
sp.resolution_u, sp.resolution_v = 2, 3
sp.use_smooth = False
CASES.append(ob)

bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()
out = {"blender": bpy.app.version_string, "objects": {}}
for ob in CASES:
    me = ob.evaluated_get(dg).to_mesh()
    rec = {
        "vertices": [[round(c, 6) for c in v.co] for v in me.vertices],
        "edges": len(me.edges),
        "faces": [list(p.vertices) for p in me.polygons],
        "materialIndex": [p.material_index for p in me.polygons],
        "smooth": [p.use_smooth for p in me.polygons],
    }
    if me.uv_layers:
        rec["uv"] = [[round(c, 5) for c in l.uv] for l in me.uv_layers[0].data]
    out["objects"][ob.name] = rec
    ob.evaluated_get(dg).to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "curves_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "curves_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))

# Builds testdata/bevels_<suffix>.blend, beveled curve objects covering open NURBS splines of order 4 and above without Endpoint, a bevel object combined with a taper object in each taper radius mode, a round half bevel with caps, and custom bevel profiles (each fill mode, with and without extrusion, auto, vector, free and aligned handles, straight edges sampled or not, fewer segments than edges, even lengths, a taper, a 2D curve), and bevels_<suffix>.json, the mesh Blender evaluates for each object, so blendcurve's output can be held to Blender's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_bevel_fixtures.py -- <testdata dir> <suffix>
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
scene = bpy.context.scene


def curve(name, dims="3D", **props):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = dims
    for k, v in props.items():
        setattr(cu, k, v)
    return cu


def bezier(cu, pts, cyclic=False, radius=None):
    sp = cu.splines.new("BEZIER")
    sp.bezier_points.add(len(pts) - 1)
    for i, (bp, p) in enumerate(zip(sp.bezier_points, pts)):
        bp.co = p
        bp.handle_left_type = bp.handle_right_type = "AUTO"
        if radius:
            bp.radius = radius[i]
    sp.use_cyclic_u = cyclic
    return sp


def points(cu, kind, pts, **props):
    sp = cu.splines.new(kind)
    sp.points.add(len(pts) - 1)
    for bp, p in zip(sp.points, pts):
        bp.co = (p[0], p[1], p[2], p[3] if len(p) > 3 else 1.0)
    for k, v in props.items():
        setattr(sp, k, v)
    return sp


def obj(name, data, loc=(0, 0, 0)):
    ob = bpy.data.objects.new(name, data)
    ob.location = loc
    scene.collection.objects.link(ob)
    return ob


def profile(cu, pts, handles=None, straight=False, even=False):
    # A custom profile starts as a line from (1, 0) to (0, 1); points.add puts each point where it falls along it. A handle type set on any point applies to the selected ones, so each point is selected alone first.
    cu.bevel_mode = "PROFILE"
    pr = cu.bevel_profile
    pr.use_sample_straight_edges = straight
    pr.use_sample_even_lengths = even
    for x, y in pts:
        pr.points.add(x, y)
    for (x, y), kind in (handles or {}).items():
        for q in pr.points:
            q.select = abs(q.location[0] - x) + abs(q.location[1] - y) < 1e-6
        for q in pr.points:
            if q.select:
                q.handle_type_1 = q.handle_type_2 = kind
    for q in pr.points:
        q.select = False
    pr.update()


WAVE = [(0, 0, 0), (1, 0, 0.5), (2, 1, 0), (2.5, 2, -0.5)]
CTRL = [(0, 0, 0), (1, 0, 0.5), (2, 1, 0), (2.5, 2, -0.5), (3, 2, 0), (4, 1, 1), (5, 0, 0.3)]
CASES = []

# Open NURBS splines without Endpoint, whose bevel starts and ends along the first and last legs of control points.
for name, order, w in (("nurbs_order4", 4, 1), ("nurbs_order5", 5, 1), ("nurbs_order4_weighted", 4, 3)):
    cu = curve(name, resolution_u=3, bevel_depth=0.1, bevel_resolution=1, twist_mode="MINIMUM")
    points(cu, "NURBS", [(*p, w if i == 1 else 1) for i, p in enumerate(CTRL)], order_u=order)
    CASES.append(obj(name, cu, (0, 0, 0)))

# A bevel object, scaled, and a taper object, in each taper radius mode, on a Bézier curve whose radius varies.
taper = curve("taper_shape", resolution_u=4)
bezier(taper, [(0, 0.5, 0), (0.5, 1.5, 0), (1, 0.2, 0)])
taper_ob = obj("taper_shape", taper, (0, -8, 0))
shape = curve("bevel_shape", dims="2D")
points(shape, "POLY", [(-0.1, -0.05, 0), (0.1, -0.05, 0), (0, 0.1, 0)], use_cyclic_u=True)
shape_ob = obj("bevel_shape", shape, (2, -8, 0))
shape_ob.scale = (1.5, 0.8, 1)
for mode in ("OVERRIDE", "MULTIPLY", "ADD"):
    name = "bevel_taper_" + mode.lower()
    cu = curve(name, resolution_u=6, bevel_mode="OBJECT", bevel_object=shape_ob, taper_object=taper_ob, taper_radius_mode=mode, use_fill_caps=True)
    bezier(cu, WAVE, radius=[1, 2, 0.5, 1])
    CASES.append(obj(name, cu, (0, -4, 0)))

# A round half bevel with its caps, closed by a straight side.
cu = curve("round_half_caps", resolution_u=4, bevel_depth=0.1, bevel_resolution=2, fill_mode="HALF", use_fill_caps=True)
bezier(cu, WAVE)
CASES.append(obj("round_half_caps", cu, (0, -6, 0)))

# Custom bevel profiles.
ASYM = [(0.9, 0.2), (0.6, 0.7), (0.15, 0.9)]
for fill, ext in (("FULL", 0), ("FULL", 0.05), ("HALF", 0), ("FRONT", 0.05), ("BACK", 0)):
    name = "profile_%s_%s" % (fill.lower(), "ext" if ext else "flat")
    cu = curve(name, resolution_u=4, bevel_depth=0.1, bevel_resolution=4, extrude=ext, fill_mode=fill, use_fill_caps=True)
    profile(cu, ASYM)
    bezier(cu, WAVE)
    CASES.append(obj(name, cu, (0, -8, 0)))
STEP = [(0.9, 0.5), (0.3, 0.6)]
VEC = {(0.9, 0.5): "VECTOR", (0.3, 0.6): "VECTOR"}
for name, kw in (
    ("profile_straight_skipped", {"handles": VEC}),
    ("profile_straight_sampled", {"handles": VEC, "straight": True}),
    ("profile_even", {"handles": VEC, "even": True}),
    ("profile_free_aligned", {"handles": {(0.9, 0.5): "FREE", (0.3, 0.6): "ALIGN"}}),
):
    cu = curve(name, resolution_u=4, bevel_depth=0.1, bevel_resolution=6)
    profile(cu, STEP, **kw)
    bezier(cu, WAVE)
    CASES.append(obj(name, cu, (0, -12, 0)))
# Steps of vector handles only, which share the segments out although none is sampled; and fewer segments than edges.
cu = curve("profile_steps", resolution_u=4, bevel_depth=0.1, bevel_resolution=7)
steps = [(1, 0.25), (0.75, 0.25), (0.75, 0.5), (0.5, 0.5), (0.5, 0.75), (0.25, 0.75), (0.25, 1)]
profile(cu, steps, handles={p: "VECTOR" for p in steps + [(1, 0), (0, 1)]})
bezier(cu, WAVE)
CASES.append(obj("profile_steps", cu, (0, -16, 0)))
cu = curve("profile_few_segments", resolution_u=4, bevel_depth=0.1, bevel_resolution=1)
profile(cu, ASYM)
bezier(cu, WAVE)
CASES.append(obj("profile_few_segments", cu, (0, -16, 0)))
# A custom profile with a taper, and on a 2D curve filled on both sides.
cu = curve("profile_taper", resolution_u=6, bevel_depth=0.1, bevel_resolution=3, taper_object=taper_ob, taper_radius_mode="MULTIPLY")
profile(cu, ASYM)
bezier(cu, WAVE, radius=[1, 2, 0.5, 1])
CASES.append(obj("profile_taper", cu, (0, -20, 0)))
cu = curve("profile_2d", dims="2D", resolution_u=3, bevel_depth=0.05, bevel_resolution=3, extrude=0.1, fill_mode="BOTH")
profile(cu, ASYM)
bezier(cu, [(1, 0, 0), (0, 1, 0), (-1, 0, 0), (0, -0.6, 0)], cyclic=True)
CASES.append(obj("profile_2d", cu, (0, -24, 0)))

bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()
out = {"blender": bpy.app.version_string, "objects": {}}
for ob in CASES:
    me = ob.evaluated_get(dg).to_mesh()
    rec = {
        "vertices": [[round(c, 6) for c in v.co] for v in me.vertices],
        "faces": [list(p.vertices) for p in me.polygons],
    }
    if me.uv_layers:
        rec["uv"] = [[round(c, 5) for c in l.uv] for l in me.uv_layers[0].data]
    out["objects"][ob.name] = rec
    ob.evaluated_get(dg).to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "bevels_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "bevels_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))

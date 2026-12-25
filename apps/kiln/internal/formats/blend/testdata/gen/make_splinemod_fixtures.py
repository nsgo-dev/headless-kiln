# Builds testdata/deform/splinemod_<suffix>.blend, curve and surface objects whose hooks, and deform modifiers set to Apply on Spline or placed before a hook, move their control points before Blender tessellates them: Bezier splines with free, automatic, vector and aligned handles, open and cyclic, NURBS and poly splines, a filled 2D shape and a NURBS surface, with Smooth before a hook, which moves the mesh, and Array before one, which does not keep it from the points; and splinemod_<suffix>.json, where Blender moves every vertex of each object's evaluated mesh, in the object's own space and vertex order.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_splinemod_fixtures.py -- <testdata dir>/deform <suffix>
import bmesh
import bpy
import json
import os
import random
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
rng = random.Random(31)
CASES = []
placed = [0]


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def place(ob):
    k = placed[0]
    placed[0] += 1
    ob.location = (5 * (k % 6), 5 * (k // 6), 0)
    ob.rotation_euler = (0.1, 0.2, -0.15)
    return ob


def empty(name, loc, rot=(0, 0, 0), scale=(1, 1, 1)):
    e = link(bpy.data.objects.new(name, None))
    e.location, e.rotation_euler, e.scale = loc, rot, scale
    return e


def curve(name, dims="3D", **props):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = dims
    cu.resolution_u = 5
    cu.bevel_depth, cu.bevel_resolution = 0.12, 1
    for k, v in props.items():
        setattr(cu, k, v)
    return cu


WAVE = [(0, 0, 0), (1, 0.4, 0.5), (2, 1, 0), (3, 0.6, -0.4), (3.6, -0.3, 0.2)]


def bezier(cu, pts, handles="FREE", cyclic=False):
    sp = cu.splines.new("BEZIER")
    sp.bezier_points.add(len(pts) - 1)
    for bp, p in zip(sp.bezier_points, pts):
        bp.handle_left_type = bp.handle_right_type = handles
        bp.co = p
        if handles == "FREE":
            bp.handle_left = (p[0] - 0.35, p[1] + 0.2, p[2] - 0.1)
            bp.handle_right = (p[0] + 0.3, p[1] - 0.25, p[2] + 0.15)
    sp.use_cyclic_u = cyclic
    return sp


def points(cu, kind, pts, cyclic=False, order=4):
    sp = cu.splines.new(kind)
    sp.points.add(len(pts) - 1)
    for bp, p in zip(sp.points, pts):
        bp.co = (p[0], p[1], p[2], 1.0)
    sp.use_cyclic_u = cyclic
    if kind == "NURBS":
        sp.order_u, sp.use_endpoint_u = order, True
    return sp


def obj(name, cu):
    ob = place(link(bpy.data.objects.new(name, cu)))
    CASES.append(ob)
    return ob


def hook(ob, indices, target, **props):
    m = ob.modifiers.new("Hook", "HOOK")
    m.object = target
    m.vertex_indices_set(indices)
    # Hooked where the target stands now, so moving it afterwards moves the points.
    bpy.context.view_layer.update()
    m.matrix_inverse = (ob.matrix_world.inverted() @ target.matrix_world).inverted()
    m.center = (ob.matrix_world.inverted() @ target.matrix_world).translation
    for k, v in props.items():
        setattr(m, k, v)
    return m


def modifier(ob, kind, on_spline=True, **props):
    m = ob.modifiers.new(kind.title(), kind)
    m.use_apply_on_spline = on_spline
    for k, v in props.items():
        setattr(m, k, v)
    return m


movers = []


def mover(name, at, by, rot=(0, 0, 0)):
    """An empty at the object-space point at of the last case, which is moved by by and turned by rot once every hook is set."""
    ob = CASES[-1]
    bpy.context.view_layer.update()
    e = empty(name, ob.matrix_world @ __import__("mathutils").Vector(at))
    movers.append((e, by, rot))
    return e


def build_hooks():
    ob = obj("HookBezierFree", curve("HookBezierFree"))
    bezier(ob.data, WAVE[:4])
    hook(ob, [3, 4, 5], mover("HookFree", WAVE[1], (0.2, -0.3, 0.8), (0.3, 0.2, 0.4)))

    ob = obj("HookBezierAuto", curve("HookBezierAuto"))
    bezier(ob.data, WAVE, "AUTO")
    hook(ob, [7], mover("HookAuto", WAVE[2], (0.1, 0.4, 0.9)))

    # Points far apart on one side and near on the other, so an automatic handle is cut to five times its partner.
    ob = obj("HookBezierAutoUneven", curve("HookBezierAutoUneven"))
    bezier(ob.data, [(0, 0, 0), (0.3, 0.1, 0.1), (3.5, 0.5, 0.2), (3.8, 1.5, 0)], "AUTO")
    hook(ob, [4], mover("HookUneven", (0.3, 0.1, 0.1), (0.0, -0.4, 0.5)))

    ob = obj("HookBezierVector", curve("HookBezierVector"))
    bezier(ob.data, WAVE[:4], "VECTOR")
    hook(ob, [4, 7], mover("HookVector", WAVE[1], (0.2, 0.2, 0.6)))

    ob = obj("HookBezierAligned", curve("HookBezierAligned"))
    sp = bezier(ob.data, WAVE[:4], "FREE")
    for bp in sp.bezier_points:
        bp.handle_left_type = bp.handle_right_type = "ALIGNED"
    hook(ob, [3, 4, 5], mover("HookAligned", WAVE[1], (0.1, -0.2, 0.7), (0.4, 0.0, 0.2)))

    ob = obj("HookBezierCyclic", curve("HookBezierCyclic"))
    bezier(ob.data, [(1, 0, 0), (0, 1, 0.3), (-1, 0, 0), (0, -1, -0.3)], "AUTO", cyclic=True)
    hook(ob, [1], mover("HookCyclic", (1, 0, 0), (0.6, 0.2, 0.4)), falloff_type="SMOOTH", falloff_radius=1.5, strength=0.8)

    ob = obj("HookNurbs", curve("HookNurbs"))
    points(ob.data, "NURBS", WAVE + [(4.2, -1, 0)])
    hook(ob, [2, 3], mover("HookNurbsTarget", WAVE[2], (0.0, 0.5, 0.8)), falloff_type="LINEAR", falloff_radius=2.0)

    ob = obj("HookPoly", curve("HookPoly"))
    points(ob.data, "POLY", WAVE)
    points(ob.data, "POLY", [(0, 2, 0), (1, 2.5, 0), (2, 2, 0.4)])
    hook(ob, [1, 6], mover("HookPolyTarget", WAVE[1], (0.3, 0.3, 0.5), (0.0, 0.5, 0.0)), strength=0.6)

    ob = obj("Hook2DFill", curve("Hook2DFill", dims="2D", bevel_depth=0.0, extrude=0.1, fill_mode="BOTH"))
    bezier(ob.data, [(1, 0, 0), (0, 1, 0), (-1, 0, 0), (0, -0.6, 0)], "AUTO", cyclic=True)
    hook(ob, [1], mover("Hook2D", (1, 0, 0), (0.5, 0.3, 0.0)))

    ob = obj("TwoHooks", curve("TwoHooks"))
    bezier(ob.data, WAVE[:4], "AUTO")
    hook(ob, [1], mover("TwoHooksA", WAVE[0], (0.0, 0.0, 0.6)))
    hook(ob, [10], mover("TwoHooksB", WAVE[3], (0.0, -0.5, 0.0), (0.0, 0.0, 0.5)))

    # A NURBS surface patch.
    bpy.ops.surface.primitive_nurbs_surface_surface_add(location=(0, 0, 0))
    ob = bpy.context.object
    bpy.ops.object.mode_set(mode="OBJECT")
    ob.name = ob.data.name = "HookSurface"
    place(ob)
    CASES.append(ob)
    sp = ob.data.splines[0]
    sp.resolution_u, sp.resolution_v = 3, 3
    p = sp.points[5].co
    hook(ob, [5, 6], mover("HookSurfaceTarget", (p[0], p[1], p[2]), (0.0, 0.0, 0.9)))


def build_on_spline():
    lat = link(bpy.data.objects.new("SplineLattice", bpy.data.lattices.new("SplineLattice")))
    path = bpy.data.curves.new("SplinePath", "CURVE")
    path.dimensions = "3D"
    points(path, "POLY", [(-1, 0, 0), (2, 1, 0.5), (5, 0, 1.0)])
    path_ob = link(bpy.data.objects.new("SplinePath", path))
    me = bpy.data.meshes.new("SplineTarget")
    bm = bmesh.new()
    bmesh.ops.create_icosphere(bm, subdivisions=3, radius=1.2)
    bm.to_mesh(me)
    bm.free()
    target = link(bpy.data.objects.new("SplineTarget", me))

    ob = obj("CastOnSpline", curve("CastOnSpline"))
    bezier(ob.data, WAVE[:4])
    modifier(ob, "CAST", factor=0.7)
    ob = obj("CastOffSpline", curve("CastOffSpline"))
    bezier(ob.data, WAVE[:4])
    modifier(ob, "CAST", on_spline=False, factor=0.7)
    ob = obj("CastBeforeHook", curve("CastBeforeHook"))
    bezier(ob.data, WAVE[:4], "AUTO")
    modifier(ob, "CAST", on_spline=False, factor=0.5, cast_type="CYLINDER")
    hook(ob, [4], mover("CastHook", WAVE[1], (0.0, 0.3, 0.6)))
    ob = obj("SmoothBeforeHook", curve("SmoothBeforeHook"))
    bezier(ob.data, WAVE[:4], "AUTO")
    modifier(ob, "SMOOTH", on_spline=False, factor=0.6, iterations=2)
    hook(ob, [4], mover("SmoothHook", WAVE[1], (0.0, 0.3, 0.6)))
    ob = obj("HookThenCast", curve("HookThenCast"))
    bezier(ob.data, WAVE[:4], "AUTO")
    hook(ob, [4], mover("HookCast", WAVE[1], (0.0, 0.3, 0.6)))
    modifier(ob, "CAST", on_spline=False, factor=0.4)
    ob = obj("SimpleDeformOnSpline", curve("SimpleDeformOnSpline"))
    points(ob.data, "NURBS", WAVE)
    modifier(ob, "SIMPLE_DEFORM", deform_method="TWIST", angle=1.2, deform_axis="X")
    ob = obj("WaveOnSpline", curve("WaveOnSpline"))
    bezier(ob.data, WAVE, "AUTO")
    modifier(ob, "WAVE", height=0.4, width=1.5, speed=0.0, use_y=False)
    ob = obj("LatticeOnSpline", curve("LatticeOnSpline"))
    bezier(ob.data, WAVE[:4])
    bpy.context.view_layer.update()
    lat.location, lat.scale = ob.matrix_world @ __import__("mathutils").Vector((1.5, 0.4, 0.0)), (4.0, 2.0, 1.5)
    lat.data.points[0].co_deform = (-0.8, -0.7, -0.4)
    lat.data.points[7].co_deform = (0.7, 0.9, 0.6)
    modifier(ob, "LATTICE", object=lat)
    ob = obj("CurveOnSpline", curve("CurveOnSpline"))
    bezier(ob.data, [(0, 0, 0), (0.5, 0.3, 0.2), (1.2, -0.2, 0.1)])
    path_ob.location = ob.location
    modifier(ob, "CURVE", object=path_ob, deform_axis="POS_X")
    ob = obj("ShrinkwrapOnSpline", curve("ShrinkwrapOnSpline"))
    bezier(ob.data, [(-1, 0, 0.4), (0, 0.5, 0.9), (1, -0.4, 0.6)])
    target.location = ob.location
    modifier(ob, "SHRINKWRAP", target=target, wrap_method="NEAREST_SURFACEPOINT")
    ob = obj("WarpOnSpline", curve("WarpOnSpline"))
    bezier(ob.data, WAVE[:4], "AUTO")
    src = mover("WarpFrom", WAVE[1], (0, 0, 0))
    dst = mover("WarpTo", WAVE[1], (0.3, 0.2, 0.7))
    modifier(ob, "WARP", object_from=src, object_to=dst, falloff_radius=2.0)
    # A hook after a modifier that makes geometry still moves the points, with the deform modifiers before that one; a deform modifier after it moves the mesh.
    ob = obj("HookAfterArray", curve("HookAfterArray"))
    bezier(ob.data, WAVE[:3])
    modifier(ob, "CAST", on_spline=False, factor=0.4)
    m = ob.modifiers.new("Array", "ARRAY")
    m.count, m.relative_offset_displace = 2, (0, 1.2, 0)
    modifier(ob, "CAST", factor=0.3)
    hook(ob, [3, 4, 5], mover("HookArray", WAVE[1], (0.2, -0.3, 0.8), (0.3, 0.2, 0.4)))


build_hooks()
build_on_spline()
bpy.context.view_layer.update()
for e, by, rot in movers:
    e.location = (e.location[0] + by[0], e.location[1] + by[1], e.location[2] + by[2])
    e.rotation_euler = rot
bpy.context.view_layer.update()
dg = bpy.context.evaluated_depsgraph_get()
truth = {"blender": bpy.app.version_string, "deformed": {}}
for ob in CASES:
    me = ob.evaluated_get(dg).to_mesh()
    truth["deformed"][ob.name] = [[round(c, 6) + 0.0 for c in v.co] for v in me.vertices]
    ob.evaluated_get(dg).to_mesh_clear()
os.makedirs(OUT, exist_ok=True)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "splinemod_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "splinemod_%s.json" % SUFFIX), "w") as f:
    json.dump(truth, f, separators=(",", ":"))
    f.write("\n")

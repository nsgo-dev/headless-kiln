# Builds testdata/curvefollow_<suffix>.blend, objects whose meshes follow, are as long as or are made with a curve or lattice whose own modifiers move its points: strips along curves moved by keyed and bone hooks, by a hook after an Array or a Cast, by modifiers set to Apply on Spline (a keyed Cast, a Wave, a Curve along another hooked curve, a hooked Lattice), a counter-clockwise 2D curve hooked out of its plane, a curve whose Array moves nothing, an Array fitted to a hooked curve, a text along one, curves with a hooked bevel and a hooked taper object, a lattice that bends along one, a hooked lattice and an Array whose cap object is hooked; and curvefollow_<suffix>.json, the vertices Blender evaluates for each at some frames, in the object's own space.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_curvefollow_fixtures.py -- <testdata dir> <suffix> <directory of Go-Mono.ttf>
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

OUT, SUFFIX, FONTS = sys.argv[sys.argv.index("--") + 1:]
FRAMES = (1, 3, 5)

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.frame_start, scene.frame_end = 1, 5
CASES = []
placed = [0]


def link(name, data, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1)):
    ob = bpy.data.objects.new(name, data)
    scene.collection.objects.link(ob)
    ob.location, ob.rotation_euler, ob.scale = loc, rot, scale
    return ob


def spot():
    k = placed[0]
    placed[0] += 1
    return (8 * (k % 5), 5 * (k // 5), 0)


def key(ob, path, first, last):
    for f, v in ((1, first), (5, last)):
        setattr(ob, path, v)
        ob.keyframe_insert(path, frame=f)


BENT = [(0, 0, 0), (1.5, 0.6, 0.2), (3, 0.4, 0.5), (4.5, -0.3, 0.1)]


def curve(name, at, pts=BENT, dims="3D", cyclic=False):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions, cu.resolution_u = dims, 5
    sp = cu.splines.new("BEZIER")
    sp.bezier_points.add(len(pts) - 1)
    for bp, p in zip(sp.bezier_points, pts):
        bp.handle_left_type = bp.handle_right_type = "AUTO"
        bp.co = p
    sp.use_cyclic_u = cyclic
    return link(name, cu, (at[0] + 0.2, at[1] - 0.1, 0.1), (0.1, -0.05, 0.2))


def hook(ob, indices, point, by, bone=None):
    """Hooks the points indices of ob to an empty at its object-space point, keyed to move by by, or to bone of the armature bone."""
    bpy.context.view_layer.update()
    m = ob.modifiers.new("Hook", "HOOK")
    if bone:
        m.object, m.subtarget = bone, "tip"
        at = bone.matrix_world @ bone.pose.bones["tip"].matrix
    else:
        at = ob.matrix_world @ __import__("mathutils").Vector(point)
        e = link(ob.name + "_h", None, at)
        bpy.context.view_layer.update()
        m.object, at = e, e.matrix_world.copy()
        key(e, "location", e.location.copy(), [e.location[k] + by[k] for k in range(3)])
    m.vertex_indices_set(indices)
    m.matrix_inverse = (ob.matrix_world.inverted() @ at).inverted()
    return m


LAST = [9, 10, 11]


def modifier(ob, kind, name=None, **props):
    m = ob.modifiers.new(name or kind.title(), kind)
    for k, v in props.items():
        setattr(m, k, v)
    return m


def strip(name, at, target=None, **props):
    me = bpy.data.meshes.new(name)
    vs = [(0.55 * i, y, 0.1 * (i % 2)) for i in range(9) for y in (-0.2, 0.25)]
    me.from_pydata(vs, [], [(2 * i, 2 * i + 2, 2 * i + 3, 2 * i + 1) for i in range(8)])
    ob = link(name, me, (at[0], at[1] + 0.15, 0))
    if target:
        modifier(ob, "CURVE", object=target, deform_axis=props.pop("deform_axis", "POS_X"))
    CASES.append(ob)
    return ob


def along(name, build, **kw):
    at = spot()
    c = curve(name + "_c", at, **kw)
    build(c, at)
    return strip(name, at, c)


along("hooked", lambda c, at: hook(c, LAST, BENT[3], (0.2, 1.6, 0.9)))
along("array_only", lambda c, at: modifier(c, "ARRAY", count=2))


def cast_array_hook(c, at):
    modifier(c, "CAST", factor=0.4)
    modifier(c, "ARRAY", count=2)
    hook(c, LAST, BENT[3], (0.2, 1.2, 0.9))


along("cast_array_hook", cast_array_hook)


def keyed_cast(c, at):
    m = modifier(c, "CAST", use_apply_on_spline=True)
    key(m, "factor", 0.0, 0.7)


along("keyed_cast", keyed_cast)
along("waved", lambda c, at: modifier(c, "WAVE", use_apply_on_spline=True, height=0.6, width=1.2, speed=0.4, use_y=False))

ring = along("ring2d", lambda c, at: hook(c, [0, 1, 2], (1.4, 0, 0), (0.7, 0.5, 0.6)), pts=[(1.4, 0, 0), (0, 1, 0), (-1, 0, 0), (0, -0.8, 0)], dims="2D", cyclic=True)
ring.modifiers[0].deform_axis = "NEG_Y"
ring.data.transform(__import__("mathutils").Matrix.Rotation(math.pi / 2, 4, "Z"))


def on_curve(c, at):
    d = curve("chain_d", at, pts=[(0, 0, 0), (2, 0, 0), (4, 0.5, 0), (6, 0, 0)])
    hook(d, LAST, (6, 0, 0), (-0.5, 2, 1))
    modifier(c, "CURVE", use_apply_on_spline=True, object=d)


along("chain", on_curve)


def lattice(name, at, n=2):
    lt = bpy.data.lattices.new(name)
    lt.points_u = n
    return link(name, lt, (at[0] + 2.4, at[1], 0.1), scale=(5.5, 2.5, 2))


def on_lattice(c, at):
    lo = lattice("latticed_l", at)
    hook(lo, [1, 3, 5, 7], (0.5, 0, 0), (0.3, 1.1, 0.7))
    modifier(c, "LATTICE", use_apply_on_spline=True, object=lo)


along("latticed", on_lattice)


def on_bone(c, at):
    arm = bpy.data.armatures.new("rig")
    ao = link("rig", arm, (at[0] + 3, at[1], 0))
    bpy.context.view_layer.objects.active = ao
    bpy.ops.object.mode_set(mode="EDIT")
    a = arm.edit_bones.new("root")
    a.head, a.tail = (0, 0, 0), (0, 0.8, 0)
    b = arm.edit_bones.new("tip")
    b.head, b.tail, b.parent = (0, 0.8, 0), (0.6, 1.2, 0.3), a
    bpy.ops.object.mode_set(mode="OBJECT")
    pb = ao.pose.bones["root"]
    pb.rotation_mode = "XYZ"
    hook(c, LAST, None, None, ao)
    key(pb, "rotation_euler", (0, 0, 0), (0.6, 0.2, 0.8))


along("boned", on_bone)


def tri(name, at):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (0.4, 0, 0), (0, 0.4, 0.1)], [], [(0, 1, 2)])
    return link(name, me, at)


at = spot()
c = curve("fitted_c", at)
hook(c, LAST, BENT[3], (3, 0, 0))
CASES.append(tri("fitted", at))
modifier(CASES[-1], "ARRAY", fit_type="FIT_CURVE", curve=c, use_relative_offset=False, use_constant_offset=True, constant_offset_displace=(0.5, 0, 0))

at = spot()
c = curve("text_c", at)
hook(c, [0, 1, 2], BENT[0], (0, 1.5, 0.4))
cu = bpy.data.curves.new("text", "FONT")
cu.body, cu.follow_curve, cu.resolution_u, cu.size = "lil", c, 2, 1.6
cu.font = bpy.data.fonts.load(os.path.join(FONTS, "Go-Mono.ttf"))
cu.font.pack()
cu.font.filepath = "//Go-Mono.ttf"
CASES.append(link("text", cu, at))

at = spot()
c = curve("bevelled_b", at, pts=[(0, 0, 0), (0.4, 0, 0), (0.3, 0.4, 0)], cyclic=True)
hook(c, [6, 7, 8], (0.3, 0.4, 0), (0.1, 0.8, 0))
CASES.append(curve("bevelled", at))
CASES[-1].data.bevel_mode, CASES[-1].data.bevel_object = "OBJECT", c

at = spot()
c = curve("tapered_t", at, pts=[(0, 0.4, 0), (1, 1, 0), (2, 0.6, 0)])
hook(c, [6, 7, 8], (2, 0.6, 0), (0, 1.5, 0))
CASES.append(curve("tapered", at))
CASES[-1].data.bevel_depth, CASES[-1].data.bevel_resolution, CASES[-1].data.taper_object = 0.2, 0, c

at = spot()
c = curve("bent_lattice_c", at)
hook(c, LAST, BENT[3], (0.2, 1.6, 0.9))
lo = lattice("bent_lattice_l", at, 5)
modifier(lo, "CURVE", object=c, deform_axis="POS_X")
modifier(strip("bent_lattice", at), "LATTICE", object=lo)

at = spot()
lo = lattice("hooked_lattice_l", at)
hook(lo, [1, 3, 5, 7], (0.5, 0, 0), (0.3, 1.1, 0.7))
modifier(strip("hooked_lattice", at), "LATTICE", object=lo)

at = spot()
cap = tri("capped_cap", (at[0], at[1] - 1, 0))
hook(cap, [2], (0, 0.4, 0.1), (0, 0.5, 0.6))
CASES.append(tri("capped", at))
modifier(CASES[-1], "ARRAY", count=2, end_cap=cap)

truth = {"blender": bpy.app.version_string, "frames": {}}
for f in FRAMES:
    scene.frame_set(f)
    dg = bpy.context.evaluated_depsgraph_get()
    verts = truth["frames"][str(f)] = {}
    for ob in CASES:
        ev = ob.evaluated_get(dg)
        verts[ob.name] = [[round(x, 6) + 0.0 for x in v.co] for v in ev.to_mesh().vertices]
        ev.to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "curvefollow_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "curvefollow_%s.json" % SUFFIX), "w") as fh:
    json.dump(truth, fh, separators=(",", ":"))
    fh.write("\n")
for ob in CASES:
    a, b = (truth["frames"][str(f)][ob.name] for f in (1, 5))
    print("CASE", ob.name, len(a), len(b), round(max((math.dist(p, q) for p, q in zip(a, b)), default=0), 3))

# Generates constraints_golden.json: Blender's own results for constraints that kiln's clip constrain mirrors, observed through bpy on parentless empties.
# Run: blender --background --factory-startup --python constraints_golden.py -- <out.json>
import bpy, json, math, sys
from mathutils import Quaternion, Vector, Matrix

scene = bpy.context.scene
scene.frame_start, scene.frame_end = 1, 2
cases = []


def reset():
    for o in list(bpy.data.objects):
        bpy.data.objects.remove(o)
    for m in list(bpy.data.meshes):
        bpy.data.meshes.remove(m)
    for c in list(bpy.data.curves):
        bpy.data.curves.remove(c)


def quat(axis, deg):
    return Quaternion(Vector(axis).normalized(), math.radians(deg))


def keyed(name, poses):
    """An empty keyed at frames 1 and 2 with (loc, quat, scale) poses, linear and constant past the keys."""
    o = bpy.data.objects.new(name, None)
    scene.collection.objects.link(o)
    o.rotation_mode = 'QUATERNION'
    for f, (loc, q, s) in enumerate(poses, start=1):
        o.location, o.rotation_quaternion, o.scale = loc, q, s
        for path in ("location", "rotation_quaternion", "scale"):
            o.keyframe_insert(path, frame=f)
    return o


def plane(name, y):
    """A 10 x 10 quad in the XZ plane at height y, wound so its normal is +Y."""
    me = bpy.data.meshes.new(name)
    me.from_pydata([(-5, 0, -5), (5, 0, -5), (5, 0, 5), (-5, 0, 5)], [], [(0, 2, 1), (0, 3, 2)])
    o = bpy.data.objects.new(name, me)
    scene.collection.objects.link(o)
    o.location = (0, y, 0)
    return o


def poly(name, pts, cyclic=False):
    cu = bpy.data.curves.new(name, 'CURVE')
    cu.dimensions = '3D'
    sp = cu.splines.new('POLY')
    sp.points.add(len(pts) - 1)
    for p, c in zip(sp.points, pts):
        p.co = (c[0], c[1], c[2], 1)
        p.radius = 0  # Blender's bounds include point radii, which kiln's paths do not have.
    sp.use_cyclic_u = cyclic
    o = bpy.data.objects.new(name, cu)
    scene.collection.objects.link(o)
    return o


def pose(poses):
    return [{"loc": list(l), "quat": [q.w, q.x, q.y, q.z], "scale": list(s)} for l, q, s in poses]


def record(name, kiln, own_poses, tgt_poses, owner, extra=None):
    out = []
    for f in (1, 2):
        scene.frame_set(f)
        bpy.context.view_layer.update()
        loc, rot, scl = owner.matrix_world.decompose()
        out.append({"loc": list(loc), "quat": [rot.w, rot.x, rot.y, rot.z], "scale": list(scl)})
    c = {"name": name, "constraint": kiln, "owner": pose(own_poses), "result": out}
    if tgt_poses:
        c["target"] = pose(tgt_poses)
    if extra:
        c.update(extra)
    cases.append(c)


I = Quaternion()
OWN = [((0.5, 0.5, 0.5), quat((1, 2, 3), 30), (1, 1, 1)), ((0.2, 0.9, -0.4), quat((-1, 0.5, 2), 75), (1, 1, 1))]
OWN_S = [((0.5, 0.5, 0.5), quat((1, 2, 3), 30), (1.2, 0.8, 1.5)), ((0.2, 0.9, -0.4), quat((-1, 0.5, 2), 75), (0.7, 1.3, 1.1))]
TGT = [((1, 2, 0.5), quat((0, 1, 0), 40), (1, 1, 1)), ((-0.5, 1.5, 1.5), quat((1, 1, 0), 120), (1, 1, 1))]
TGT_U = [((1, 2, 0.5), quat((0, 1, 0), 40), (1.5, 1.5, 1.5)), ((-0.5, 1.5, 1.5), quat((1, 1, 0), 120), (0.8, 0.8, 0.8))]
TGT_NEAR = [((0.6, 0.7, 0.5), I, (1, 1, 1)), ((0.3, 1.0, -0.35), I, (1, 1, 1))]
TGT_S = [((1, 2, 0.5), quat((0, 1, 0), 40), (1.5, 0.5, 2)), ((-0.5, 1.5, 1.5), quat((1, 1, 0), 120), (0.8, 1.6, 1.2))]


def run(name, kiln, own_poses, tgt_poses, ctype, setup, extra=None):
    reset()
    own = keyed("Owner", own_poses)
    tgt = keyed("Target", tgt_poses) if tgt_poses else None
    c = own.constraints.new(ctype)
    if tgt is not None and hasattr(c, "target"):
        c.target = tgt
    setup(own, tgt, c)
    record(name, kiln, own_poses, tgt_poses, own, extra)


def setattrs(**kw):
    def f(own, tgt, c):
        for k, v in kw.items():
            setattr(c, k, v)
    return f


# copy_transforms: replace takes the target's shear-free transform; before and after multiply full matrices, so their targets scale uniformly.
run("copy_transforms replace", {"type": "copy_transforms", "target": "Target"}, OWN_S, TGT_S, 'COPY_TRANSFORMS', setattrs(mix_mode='REPLACE'))
run("copy_transforms before", {"type": "copy_transforms", "target": "Target", "mix": "before"}, OWN, TGT_U, 'COPY_TRANSFORMS', setattrs(mix_mode='BEFORE_FULL'))
run("copy_transforms after", {"type": "copy_transforms", "target": "Target", "mix": "after"}, OWN, TGT_U, 'COPY_TRANSFORMS', setattrs(mix_mode='AFTER_FULL'))
run("copy_transforms half", {"type": "copy_transforms", "target": "Target", "influence": 0.5}, OWN, TGT, 'COPY_TRANSFORMS', setattrs(influence=0.5))

# limit_location and limit_scale in world space.
run("limit_location", {"type": "limit_location", "min": [0.3, -1e9, -0.2], "max": [1e9, 0.7, 0.1], "axes": "xyz"}, OWN, None, 'LIMIT_LOCATION',
    setattrs(use_min_x=True, min_x=0.3, use_max_y=True, max_y=0.7, use_min_z=True, min_z=-0.2, use_max_z=True, max_z=0.1, use_transform_limit=True))
run("limit_scale", {"type": "limit_scale", "min": [1.0, 0.9, 0.0], "max": [1.1, 10, 1.2]}, OWN_S, None, 'LIMIT_SCALE',
    setattrs(use_min_x=True, min_x=1.0, use_max_x=True, max_x=1.1, use_min_y=True, min_y=0.9, use_max_y=True, max_y=10, use_max_z=True, max_z=1.2, use_transform_limit=True))

# limit_distance.
for mode, bmode, d in (("inside", 'LIMITDIST_INSIDE', 1.0), ("outside", 'LIMITDIST_OUTSIDE', 2.5), ("surface", 'LIMITDIST_ONSURFACE', 1.7)):
    run("limit_distance " + mode, {"type": "limit_distance", "target": "Target", "mode": mode, "distance": d}, OWN, TGT, 'LIMIT_DISTANCE', setattrs(limit_mode=bmode, distance=d))

# maintain_volume.
for mode, bmode in (("strict", 'STRICT'), ("uniform", 'UNIFORM'), ("single_axis", 'SINGLE_AXIS')):
    for axis in ("x", "y", "z"):
        run("maintain_volume %s %s" % (mode, axis), {"type": "maintain_volume", "mode": mode, "freeAxis": axis, "volume": 1.5}, OWN_S, None, 'MAINTAIN_VOLUME',
            setattrs(mode=bmode, free_axis='SAMEVOL_' + axis.upper(), volume=1.5))

# locked_track.
for aim, lock in (("+z", "+y"), ("+y", "+x"), ("-x", "+z")):
    ta = {"+x": 'TRACK_X', "+y": 'TRACK_Y', "+z": 'TRACK_Z', "-x": 'TRACK_NEGATIVE_X'}[aim]
    run("locked_track %s %s" % (aim, lock), {"type": "locked_track", "target": "Target", "aimAxis": aim, "lockAxis": lock}, OWN, TGT, 'LOCKED_TRACK',
        setattrs(track_axis=ta, lock_axis='LOCK_' + lock[1].upper()))

# stretch_to along +y, swinging to the target.
for name, kw, kiln in (
    ("xz", {}, {}),
    ("x", {"volume": 'VOLUME_X'}, {"mode": "x"}),
    ("z", {"volume": 'VOLUME_Z'}, {"mode": "z"}),
    ("none", {"volume": 'NO_VOLUME'}, {"mode": "none"}),
    ("bulge", {"bulge": 0.6}, {"bulge": 0.6}),
    ("limits", {"use_bulge_min": True, "bulge_min": 0.7, "use_bulge_max": True, "bulge_max": 1.3}, {"bulgeMin": 0.7, "bulgeMax": 1.3}),
    ("smooth", {"use_bulge_min": True, "bulge_min": 0.7, "use_bulge_max": True, "bulge_max": 1.3, "bulge_smooth": 0.6}, {"bulgeMin": 0.7, "bulgeMax": 1.3, "bulgeSmooth": 0.6}),
):
    k = {"type": "stretch_to", "target": "Target", "restLength": 0.8}
    k.update(kiln)
    run("stretch_to " + name, k, OWN_S, TGT, 'STRETCH_TO', setattrs(rest_length=0.8, keep_axis='SWING_Y', **kw))
    if "bulgeMax" in kiln:  # a near target squashes the owner, so the bulge meets its maximum
        run("stretch_to near " + name, k, OWN_S, TGT_NEAR, 'STRETCH_TO', setattrs(rest_length=0.8, keep_axis='SWING_Y', **kw))


# child_of: the inverse is taken at frame 1 (kiln's frame 0) by Blender's own Set Inverse.
def child_of(loc, rot, scl, inverse):
    def f(own, tgt, c):
        c.use_location_x, c.use_location_y, c.use_location_z = loc
        c.use_rotation_x, c.use_rotation_y, c.use_rotation_z = rot
        c.use_scale_x, c.use_scale_y, c.use_scale_z = scl
        if inverse:
            scene.frame_set(1)
            with bpy.context.temp_override(object=own, active_object=own):
                bpy.ops.constraint.childof_set_inverse(constraint=c.name, owner='OBJECT')
        else:
            c.inverse_matrix = Matrix()
    return f


def axes(m):
    s = "".join(a for a, on in zip("xyz", m) if on)
    return s if s else "none"


for loc, rot, scl, inv in (
    ((1, 1, 1), (1, 1, 1), (1, 1, 1), False),
    ((1, 1, 1), (1, 1, 1), (1, 1, 1), True),
    ((1, 0, 1), (0, 0, 0), (0, 0, 0), True),
    ((1, 1, 1), (0, 1, 0), (1, 1, 1), False),
):
    k = {"type": "child_of", "target": "Target", "useLocation": axes(loc), "useRotation": axes(rot), "useScale": axes(scl)}
    if inv:
        k["setInverse"] = True
    run("child_of %s %s %s inverse=%s" % (axes(loc), axes(rot), axes(scl), inv), k, OWN, TGT_U, 'CHILD_OF', child_of(loc, rot, scl, inv))


# transformation.
def transformation(mfrom, mto, fmin, fmax, tmin, tmax, src, mix, extrap):
    def f(own, tgt, c):
        c.map_from, c.map_to = mfrom.upper(), mto.upper()
        conv_f = math.radians if mfrom == "rotation" else (lambda v: v)
        conv_t = math.radians if mto == "rotation" else (lambda v: v)
        sfx = {"location": "", "rotation": "_rot", "scale": "_scale"}
        for i, a in enumerate("xyz"):
            setattr(c, "from_min_%s%s" % (a, sfx[mfrom]), conv_f(fmin[i]))
            setattr(c, "from_max_%s%s" % (a, sfx[mfrom]), conv_f(fmax[i]))
            setattr(c, "to_min_%s%s" % (a, sfx[mto]), conv_t(tmin[i]))
            setattr(c, "to_max_%s%s" % (a, sfx[mto]), conv_t(tmax[i]))
            setattr(c, "map_to_%s_from" % a, src[i].upper())
        c.use_motion_extrapolate = extrap
        mixattr = {"location": "mix_mode", "rotation": "mix_mode_rot", "scale": "mix_mode_scale"}[mto]
        bm = {"replace": 'REPLACE', "add": 'ADD', "before": 'BEFORE', "after": 'AFTER', "multiply": 'MULTIPLY'}[mix]
        setattr(c, mixattr, bm)
    return f


for mfrom, mto, fmin, fmax, tmin, tmax, src, mix, extrap in (
    ("location", "location", [0, 1, -1], [2, 2, 1], [0.5, -1, 0], [1.5, 1, 2], "xyz", "replace", False),
    ("location", "location", [0, 1, -1], [1, 1.8, 1], [0.5, -1, 0], [1.5, 1, 2], "zxy", "add", True),
    ("location", "rotation", [-1, 0, 0], [1, 2, 2], [-30, 0, 10], [60, 90, -45], "xyz", "replace", False),
    ("location", "rotation", [-1, 0, 0], [1, 2, 2], [-30, 0, 10], [60, 90, -45], "yzx", "add", False),
    ("location", "rotation", [-1, 0, 0], [1, 2, 2], [-30, 0, 10], [60, 90, -45], "xyz", "before", False),
    ("location", "rotation", [-1, 0, 0], [1, 2, 2], [-30, 0, 10], [60, 90, -45], "xyz", "after", False),
    ("rotation", "location", [-90, -90, -90], [90, 90, 90], [0, 0, 0], [1, 2, 3], "xyz", "replace", False),
    ("location", "scale", [0, 0, 0], [2, 2, 2], [0.5, 0.5, 0.5], [1.5, 2, 1], "xyz", "replace", False),
    ("location", "scale", [0, 0, 0], [2, 2, 2], [0.5, 0.5, 0.5], [1.5, 2, 1], "xyz", "multiply", False),
    ("scale", "location", [0.5, 0.5, 0.5], [2, 2, 2], [0, 0, 0], [1, 1, 1], "xyz", "replace", False),
):
    k = {"type": "transformation", "target": "Target", "mapFrom": mfrom, "mapTo": mto, "fromMin": fmin, "fromMax": fmax, "toMin": tmin, "toMax": tmax, "fromAxes": src, "mix": mix, "extrapolate": extrap}
    run("transformation %s>%s %s %s extrapolate=%s" % (mfrom, mto, src, mix, extrap), k, OWN_S, TGT_S, 'TRANSFORM', transformation(mfrom, mto, fmin, fmax, tmin, tmax, src, mix, extrap))

# pivot about a target, always and over a rotation range.
PIV_OWN = [((0.5, 0.5, 0.5), quat((1, 0.2, 0), 50), (1, 1, 1)), ((0.2, 0.9, -0.4), quat((1, -0.3, 0.1), -60), (1, 1, 1))]
for rng in ("always", "+x", "-x"):
    def f(own, tgt, c, rng=rng):
        c.use_relative_location = False
        c.offset = (0, 0, 0)
        c.rotation_range = {"always": 'ALWAYS_ACTIVE', "+x": 'X', "-x": 'NX'}[rng]
    run("pivot " + rng, {"type": "pivot", "target": "Target", "rotationRange": rng}, PIV_OWN, TGT, 'PIVOT', f)


# shrinkwrap onto a plane at y = 0.1.
def shrink(**kw):
    def f(own, tgt, c):
        c.target = plane("Ground", 0.1)
        for k, v in kw.items():
            setattr(c, k, v)
    return f


SW_OWN = [((0.5, 0.5, 0.5), quat((1, 2, 3), 30), (1, 1, 1)), ((-1.5, 1.9, 2.0), quat((-1, 0.5, 2), 75), (1, 1, 1))]
run("shrinkwrap nearest_surface", {"type": "shrinkwrap", "target": "Ground", "distance": 0.05}, SW_OWN, None, 'SHRINKWRAP', shrink(shrinkwrap_type='NEAREST_SURFACE', distance=0.05), {"ground": 0.1})
run("shrinkwrap align", {"type": "shrinkwrap", "target": "Ground", "distance": 0.05, "aimAxis": "+x"}, SW_OWN, None, 'SHRINKWRAP', shrink(shrinkwrap_type='NEAREST_SURFACE', distance=0.05, use_track_normal=True, track_axis='TRACK_X'), {"ground": 0.1})
run("shrinkwrap project local", {"type": "shrinkwrap", "target": "Ground", "mode": "project", "distance": 0.02, "projectAxis": "-y", "space": "local"}, SW_OWN, None, 'SHRINKWRAP',
    shrink(shrinkwrap_type='PROJECT', distance=0.02, project_axis='NEG_Y', project_axis_space='LOCAL'), {"ground": 0.1})
run("shrinkwrap project world", {"type": "shrinkwrap", "target": "Ground", "mode": "project", "distance": 0.02, "projectAxis": "-y"}, SW_OWN, None, 'SHRINKWRAP',
    shrink(shrinkwrap_type='PROJECT', distance=0.02, project_axis='NEG_Y', project_axis_space='WORLD'), {"ground": 0.1})
run("shrinkwrap nearest_vertex", {"type": "shrinkwrap", "target": "Ground", "mode": "nearest_vertex"}, SW_OWN, None, 'SHRINKWRAP', shrink(shrinkwrap_type='NEAREST_VERTEX'), {"ground": 0.1})


# clamp_to on a straight poly line, whose Catmull-Rom path in kiln is the same line.
def clamp(cyclic):
    def f(own, tgt, c):
        c.target = poly("Path", [(-1, 0.5, 0), (3, 1.5, 0.5)], cyclic)
        c.main_axis = 'CLAMPTO_X'
        c.use_cyclic = cyclic
    return f


CL_OWN = [((0.5, 0.5, 0.5), I, (1, 1, 1)), ((4.5, 0.9, -0.4), I, (1, 1, 1))]
run("clamp_to x", {"type": "clamp_to", "path": [[-1, 0.5, 0], [3, 1.5, 0.5]], "mainAxis": "x"}, CL_OWN, None, 'CLAMP_TO', clamp(False))
CL_OWN = [((0.5, 0.5, 0.5), I, (1, 1, 1)), ((-3.2, 0.9, -0.4), I, (1, 1, 1))]
run("clamp_to closed", {"type": "clamp_to", "path": [[-1, 0.5, 0], [3, 1.5, 0.5]], "mainAxis": "x", "closed": True}, CL_OWN, None, 'CLAMP_TO', clamp(True))

# follow_path at a fixed fraction of a straight poly line, the owner at the origin so Blender's use of its location as an offset adds nothing.
def follow(curve_follow):
    def f(own, tgt, c):
        c.target = poly("Path", [(-1, 0.5, 0), (3, 1.5, 0.5)])
        c.use_fixed_location, c.offset_factor = True, 0.3
        c.use_curve_follow, c.forward_axis, c.up_axis = curve_follow, 'FORWARD_Y', 'UP_Z'
    return f


FP_OWN = [((0, 0, 0), I, (1, 1, 1)), ((0, 0, 0), I, (1, 1, 1))]
run("follow_path fixed", {"type": "follow_path", "path": [[-1, 0.5, 0], [3, 1.5, 0.5]], "pathOffset": 0.3}, FP_OWN, None, 'FOLLOW_PATH', follow(False))
run("follow_path follow", {"type": "follow_path", "path": [[-1, 0.5, 0], [3, 1.5, 0.5]], "pathOffset": 0.3, "followCurve": True, "aimAxis": "+y", "upAxis": "+z", "worldUp": [0, 0, 1]}, FP_OWN, None, 'FOLLOW_PATH', follow(True))


def rounded(v):
    if isinstance(v, float):
        return float("%.7g" % v)
    if isinstance(v, list):
        return [rounded(x) for x in v]
    if isinstance(v, dict):
        return {k: rounded(x) for k, x in v.items()}
    return v


with open(sys.argv[sys.argv.index("--") + 1], "w") as f:
    f.write("[\n" + ",\n".join(json.dumps(rounded(c)) for c in cases) + "\n]\n")
print("wrote", len(cases), "cases")

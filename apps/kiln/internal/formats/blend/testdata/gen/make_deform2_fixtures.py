# Builds testdata/deform/deform2_<suffix>.blend, objects running the deform modifiers of the second deform set (Wave, hooks and warps aimed at bones, custom falloff curves, Corrective and Laplacian Smooth, Curve, Shrinkwrap, the armature modifier's envelopes and settings, and the rest as they are added); deform2_<suffix>.json, where Blender moves every vertex of each mesh object, in the object's own space and vertex order, and of each shape-keyed one with a key at full value; and deform2_<suffix>.glb, Blender's glTF export with modifiers applied, so the evaluators and the importer can be held to Blender's.
#
#   timeout 120 Blender -b --factory-startup --python make_deform2_fixtures.py -- <testdata dir>/deform <suffix>
import bmesh
import bpy
import json
import math
import os
import sys

from mathutils import Matrix, Vector

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def grid_mesh(name, n=8, size=2.0, z=None):
    verts, faces = [], []
    for j in range(n + 1):
        for i in range(n + 1):
            x, y = size * i / n - size / 2, size * j / n - size / 2
            verts.append((x, y, z(x, y) if z else 0.0))
    for j in range(n):
        for i in range(n):
            a = j * (n + 1) + i
            faces.append((a, a + 1, a + n + 2, a + n + 1))
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    return me


def cube_mesh(name, size=(1, 1, 1), cuts=4):
    # A box of the given size whose faces are cut into a grid, so a deform modifier has vertices to move.
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=1.0)
    bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=cuts, use_grid_fill=True)
    for v in bm.verts:
        v.co = Vector((v.co.x * size[0], v.co.y * size[1], v.co.z * size[2]))
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    return me


def ramp_group(ob, name, axis, lo, hi):
    # A vertex group weighing each vertex by where it lies between lo and hi along axis.
    g = ob.vertex_groups.new(name=name)
    for v in ob.data.vertices:
        w = min(max((v.co[axis] - lo) / (hi - lo), 0.0), 1.0)
        if w > 0:
            g.add([v.index], round(w, 3), "REPLACE")
    return g


def empty(name, loc, rot=(0, 0, 0), scale=(1, 1, 1)):
    e = link(bpy.data.objects.new(name, None))
    e.location, e.rotation_euler, e.scale = loc, rot, scale
    return e


def falloff_curve(m, points):
    # Sets the modifier's custom falloff curve to the given points.
    cm = m.falloff_curve if hasattr(m, "falloff_curve") else m.map_curve
    cv = cm.curves[0]
    while len(cv.points) > 2:
        cv.points.remove(cv.points[1])
    cv.points[0].location, cv.points[-1].location = points[0], points[-1]
    for p in points[1:-1]:
        cv.points.new(*p)
    cm.update()


def build_wave():
    ob = link(bpy.data.objects.new("WaveRadial", grid_mesh("WaveRadialMesh", 16, 6.0)))
    ob.modifiers.new("Wave", "WAVE")

    ob = link(bpy.data.objects.new("WaveLine", grid_mesh("WaveLineMesh", 16, 6.0)))
    ob.location = (8, 0, 0)
    m = ob.modifiers.new("Wave", "WAVE")
    m.use_y, m.use_cyclic, m.speed, m.width, m.narrowness, m.height = False, False, -0.3, 1.2, 1.1, 0.4
    m.start_position_x, m.start_position_y, m.falloff_radius = 1.0, -0.5, 2.5
    m.time_offset, m.lifetime, m.damping_time = 2, 4, 8

    ob = link(bpy.data.objects.new("WaveNormal", grid_mesh("WaveNormalMesh", 12, 6.0, lambda x, y: 0.2 * math.sin(x) * y)))
    ob.location, ob.rotation_euler = (0, 8, 0.3), (0.2, 0.1, 0.4)
    for p in ob.data.polygons:
        p.use_smooth = True
    ramp_group(ob, "Fade", 0, -3, 3)
    m = ob.modifiers.new("Wave", "WAVE")
    m.use_normal, m.use_normal_z = True, False
    m.start_position_object = empty("WaveStart", (2, 9.5, 0))
    m.vertex_group, m.invert_vertex_group = "Fade", True

    ob = link(bpy.data.objects.new("WaveTexture", grid_mesh("WaveTextureMesh", 4, 2.0)))
    ob.location = (8, 8, 0)
    m = ob.modifiers.new("Wave", "WAVE")
    m.texture = bpy.data.textures.new("WaveNoise", "CLOUDS")


def build_bones():
    arm = bpy.data.armatures.new("RigData")
    rig = link(bpy.data.objects.new("Rig", arm))
    rig.location = (0.5, -8.3, 0.2)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    b = arm.edit_bones.new("Root")
    b.head, b.tail = (0, 0, 0), (0, 0, 1)
    c = arm.edit_bones.new("Tip")
    c.head, c.tail, c.parent = (0, 0, 1), (0.5, 0, 1.5), b
    bpy.ops.object.mode_set(mode="OBJECT")
    pb = rig.pose.bones["Root"]
    pb.rotation_mode, pb.rotation_euler = "XYZ", (0.3, 0, 0.2)
    pc = rig.pose.bones["Tip"]
    pc.location, pc.rotation_quaternion = (0.1, 0.2, 0), (0.9, 0.2, 0.1, 0.3)

    ob = link(bpy.data.objects.new("HookBone", grid_mesh("HookBoneMesh", 8, 2.0)))
    ob.location = (0.2, -8, 0.5)
    m = ob.modifiers.new("Hook", "HOOK")
    m.object, m.subtarget = rig, "Tip"
    m.vertex_indices_set(list(range(0, 81, 2)))
    m.matrix_inverse = Matrix.Translation((0.3, -0.2, 0.1)) @ Matrix.Rotation(0.4, 4, "X")

    ob = link(bpy.data.objects.new("HookCurve", grid_mesh("HookCurveMesh", 8, 2.0)))
    ob.location = (3, -8, 0)
    ramp_group(ob, "Grip", 0, -2, 1)
    m = ob.modifiers.new("Hook", "HOOK")
    m.object, m.vertex_group = empty("HookCurveTarget", (3.3, -7.8, 0.6), (0.2, 0.1, -0.3)), "Grip"
    m.falloff_type, m.falloff_radius, m.center = "CURVE", 1.6, (0.2, 0.1, 0)
    falloff_curve(m, [(0, 0.1), (0.3, 0.8), (1, 0.6)])

    ob = link(bpy.data.objects.new("WarpBones", grid_mesh("WarpBonesMesh", 8, 2.0)))
    ob.location = (0, -11, 0)
    m = ob.modifiers.new("Warp", "WARP")
    m.object_from, m.bone_from, m.object_to, m.bone_to = rig, "Root", rig, "Tip"
    m.falloff_type, m.falloff_radius, m.strength = "SMOOTH", 3.0, 0.7

    ob = link(bpy.data.objects.new("WarpCurve", grid_mesh("WarpCurveMesh", 8, 3.0)))
    ob.location = (3, -11, 0)
    m = ob.modifiers.new("Warp", "WARP")
    m.object_from, m.object_to = empty("WarpCurveFrom", (3.2, -11, 0.1)), empty("WarpCurveTo", (3.5, -10.6, 0.8), (0.3, 0, 0.4))
    m.falloff_type, m.falloff_radius = "CURVE", 1.4
    falloff_curve(m, [(0, 0), (0.5, 0.9), (1, 1)])

    # A falloff curve that extends its end slopes, its points short of 0 and 1 so the extension moves the vertices.
    ob = link(bpy.data.objects.new("HookCurveExtend", grid_mesh("HookCurveExtendMesh", 8, 2.0)))
    ob.location = (6, -8, 0)
    m = ob.modifiers.new("Hook", "HOOK")
    m.object = empty("HookCurveExtendTarget", (6.3, -7.8, 0.6), (0.2, 0.1, -0.3))
    m.vertex_indices_set(list(range(81)))
    m.falloff_type, m.falloff_radius = "CURVE", 1.6
    m.falloff_curve.extend = "EXTRAPOLATED"
    falloff_curve(m, [(0.2, 0.1), (0.7, 0.9)])


def bumpy(i, x, y):
    # A deterministic bump field with per-vertex jitter, so smoothing has something to remove.
    return 0.25 * math.sin(2 * x) * math.cos(1.5 * y) + 0.06 * math.sin(i * 12.9898)


def mixed_mesh(name, n=6, size=3.0):
    # A grid of quads with two cells split into triangles and two merged into a hexagon, every vertex jittered.
    verts, faces = [], []
    for j in range(n + 1):
        for i in range(n + 1):
            x, y = size * i / n - size / 2, size * j / n - size / 2
            k = j * (n + 1) + i
            inner = 0 < i < n and 0 < j < n
            verts.append((x + inner * 0.08 * math.sin(k * 3.1), y + inner * 0.08 * math.cos(k * 1.7), bumpy(k, x, y)))
    for j in range(n):
        for i in range(n):
            a = j * (n + 1) + i
            b, c, d = a + 1, a + n + 2, a + n + 1
            if (i, j) in ((1, 1), (4, 2)):
                faces += [(a, b, c), (a, c, d)]
            elif (i, j) == (2, 3):
                faces.append((a, b, b + 1, c + 1, c, d))
            elif (i, j) != (3, 3):
                faces.append((a, b, c, d))
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    return me


def build_smoothing():
    ob = link(bpy.data.objects.new("CorrectiveOrco", grid_mesh("CorrectiveOrcoMesh", 10, 3.0)))
    ob.location = (0, -16, 0)
    for v in ob.data.vertices:
        v.co.z = bumpy(v.index, v.co.x, v.co.y)
    ob.shape_key_add(name="Basis")
    k = ob.shape_key_add(name="Lift")
    k.value = 0.0
    for i, p in enumerate(k.data):
        p.co.z += 0.3 * math.cos(p.co.x * 2)
    ramp_group(ob, "Soft", 1, -1.5, 1.5)
    m = ob.modifiers.new("Bend", "SIMPLE_DEFORM")
    m.deform_method, m.deform_axis, m.angle = "BEND", "Z", 1.1
    m = ob.modifiers.new("Corrective", "CORRECTIVE_SMOOTH")
    m.iterations, m.factor, m.scale, m.vertex_group = 4, 0.5, 0.9, "Soft"

    ob = link(bpy.data.objects.new("CorrectiveBind", grid_mesh("CorrectiveBindMesh", 10, 3.0)))
    ob.location = (4, -16, 0)
    for v in ob.data.vertices:
        v.co.z = bumpy(v.index + 7, v.co.x, v.co.y)
    tw = ob.modifiers.new("Twist", "SIMPLE_DEFORM")
    tw.deform_method, tw.deform_axis, tw.angle = "TWIST", "X", 0.6
    m = ob.modifiers.new("Corrective", "CORRECTIVE_SMOOTH")
    m.rest_source, m.smooth_type, m.use_pin_boundary, m.iterations, m.factor = "BIND", "LENGTH_WEIGHTED", True, 6, 0.45
    with bpy.context.temp_override(object=ob, active_object=ob):
        bpy.ops.object.correctivesmooth_bind(modifier="Corrective")
    tw.angle = 1.3

    ob = link(bpy.data.objects.new("CorrectiveOnly", mixed_mesh("CorrectiveOnlyMesh")))
    ob.location = (8, -16, 0)
    m = ob.modifiers.new("Corrective", "CORRECTIVE_SMOOTH")
    m.use_only_smooth, m.iterations, m.factor = True, 3, 0.6

    ob = link(bpy.data.objects.new("LaplacianClosed", cube_mesh("LaplacianClosedMesh", (1.4, 1, 0.8), 3)))
    ob.location = (0, -20, 0)
    for v in ob.data.vertices:
        v.co *= 1 + 0.08 * math.sin(v.index * 12.9898)
    ramp_group(ob, "Keep", 0, -0.7, 0.7)
    m = ob.modifiers.new("Laplacian", "LAPLACIANSMOOTH")
    m.iterations, m.lambda_factor, m.use_y, m.vertex_group, m.invert_vertex_group = 3, 0.4, False, "Keep", True

    ob = link(bpy.data.objects.new("LaplacianOpen", mixed_mesh("LaplacianOpenMesh")))
    ob.location = (4, -20, 0)
    m = ob.modifiers.new("Laplacian", "LAPLACIANSMOOTH")
    m.iterations, m.lambda_factor, m.lambda_border, m.use_normalized, m.use_volume_preserve = 2, 0.05, 0.3, False, False


def bezier_curve(name, pts, cyclic=False, dims="3D", kind="BEZIER", tilts=(), radii=()):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions, cu.resolution_u = dims, 6
    sp = cu.splines.new(kind)
    if kind == "BEZIER":
        sp.bezier_points.add(len(pts) - 1)
        ps = sp.bezier_points
        for bp, p in zip(ps, pts):
            bp.co, bp.handle_left_type, bp.handle_right_type = p, "AUTO", "AUTO"
    else:
        sp.points.add(len(pts) - 1)
        ps = sp.points
        for bp, p in zip(ps, pts):
            bp.co = (*p, 1)
    for bp, t in zip(ps, tilts):
        bp.tilt = t
    for bp, r in zip(ps, radii):
        bp.radius = r
    sp.use_cyclic_u = cyclic
    return link(bpy.data.objects.new(name, cu))


def curve_mod(ob, curve, axis):
    m = ob.modifiers.new("Curve", "CURVE")
    m.object, m.deform_axis = curve, axis
    return m


def build_curves():
    c = bezier_curve("PathTilted", [(0, 0, 0), (2, 1, 0.5), (4, 0, 1)], tilts=(0, 0.8, -0.3), radii=(1, 1.6, 0.5))
    c.location = (0, -26, 0)
    ob = link(bpy.data.objects.new("CurveTilted", cube_mesh("CurveTiltedMesh", (5.4, 0.5, 0.4), 6)))
    ob.location = (2.2, -26, 0)
    ramp_group(ob, "Bend", 0, -2.7, -1.5)
    m = curve_mod(ob, c, "POS_X")
    m.vertex_group = "Bend"

    c = bezier_curve("PathLoop", [(0, 0, 0), (2, 1, 0.5), (3, -1, 1), (0.5, -2, 0.2)], cyclic=True)
    c.location, c.rotation_euler, c.scale = (6.3, -26.2, 0.5), (0.3, 0.2, 0.7), (1.2, 1.2, 1.2)
    ob = link(bpy.data.objects.new("CurveLoop", cube_mesh("CurveLoopMesh", (0.4, 14, 0.3), 7)))
    ob.location, ob.rotation_euler, ob.scale = (7, -24, 0.5), (0.1, -0.4, 0.3), (0.8, 1.1, 1)
    # Smooth shading, as the importer may split the twisted quads along the other diagonal.
    for p in ob.data.polygons:
        p.use_smooth = True
    curve_mod(ob, c, "NEG_Y")

    c = bezier_curve("PathPoly", [(0, 0, 0), (1, 0.5, 0.2), (2, 0, 0.8), (3, -0.5, 0.4)], kind="POLY")
    c.location = (0, -30, 0)
    c.data.use_stretch, c.data.use_deform_bounds, c.data.use_radius = True, True, False
    ob = link(bpy.data.objects.new("CurveStretch", cube_mesh("CurveStretchMesh", (0.3, 0.3, 1.5), 6)))
    ob.location = (0, -30, 2)
    curve_mod(ob, c, "POS_Z")

    c = bezier_curve("PathFlat", [(0, 0, 0), (1.5, 1, 0), (3, -0.5, 0)], dims="2D", tilts=(0, 0.5, 0))
    c.location = (5, -30, 0)
    c.data.use_deform_bounds = True
    ob = link(bpy.data.objects.new("CurveBounds", cube_mesh("CurveBoundsMesh", (2.5, 0.4, 0.3), 6)))
    ob.location = (6, -29, 0)
    curve_mod(ob, c, "NEG_X")

    c = bezier_curve("PathStretch", [(0, 0, 0), (1, 1, 0.3), (2.5, 0.5, -0.2)])
    c.location = (10, -30, 0)
    c.data.use_stretch = True
    ob = link(bpy.data.objects.new("CurveStretchOnly", cube_mesh("CurveStretchOnlyMesh", (0.3, 1.2, 0.3), 6)))
    ob.location = (10, -29.5, 0)
    curve_mod(ob, c, "POS_Y")


def shrink(ob, target, method, mode="ON_SURFACE", offset=0.0):
    m = ob.modifiers.new("Shrinkwrap", "SHRINKWRAP")
    m.target, m.wrap_method, m.wrap_mode, m.offset = target, method, mode, offset
    return m


def build_shrinkwrap():
    ground = link(bpy.data.objects.new("WrapGround", grid_mesh("WrapGroundMesh", 10, 6.0, lambda x, y: 0.4 * math.sin(1.3 * x) * math.cos(0.9 * y) + 0.1 * x)))
    ground.location, ground.rotation_euler = (0, -36, 0), (0.1, -0.05, 0.3)
    bm = bmesh.new()
    bmesh.ops.create_uvsphere(bm, u_segments=16, v_segments=10, radius=1.0)
    for v in bm.verts:
        v.co = Vector((v.co.x * 1.3, v.co.y, v.co.z * (0.8 + 0.1 * math.sin(3 * v.co.x))))
    me = bpy.data.meshes.new("WrapBallMesh")
    bm.to_mesh(me)
    bm.free()
    ball = link(bpy.data.objects.new("WrapBall", me))
    ball.location, ball.scale = (8, -36, 0), (1.2, 1.2, 1.2)
    aux = link(bpy.data.objects.new("WrapRoof", grid_mesh("WrapRoofMesh", 3, 2.0)))
    aux.location = (0.5, -36, 1.2)

    ob = link(bpy.data.objects.new("ShrinkNearest", cube_mesh("ShrinkNearestMesh", (2, 2, 1), 4)))
    ob.location = (0.3, -35.8, 0.6)
    ramp_group(ob, "Stick", 0, -1, 1)
    m = shrink(ob, ground, "NEAREST_SURFACEPOINT", offset=0.1)
    m.vertex_group = "Stick"

    ob = link(bpy.data.objects.new("ShrinkInside", grid_mesh("ShrinkInsideMesh", 8, 3.2, lambda x, y: 0.3 * x)))
    ob.location = (8.2, -36.1, 0.2)
    shrink(ob, ball, "NEAREST_SURFACEPOINT", "INSIDE", 0.15)

    ob = link(bpy.data.objects.new("ShrinkOutsideSurface", grid_mesh("ShrinkOutsideSurfaceMesh", 8, 3.2, lambda x, y: -0.2 * y)))
    ob.location = (7.9, -35.8, -0.1)
    shrink(ob, ball, "NEAREST_SURFACEPOINT", "OUTSIDE_SURFACE", 0.1)

    ob = link(bpy.data.objects.new("ShrinkOutside", grid_mesh("ShrinkOutsideMesh", 8, 3.2, lambda x, y: 0.2 * x * y)))
    ob.location = (8.0, -36.2, 0.3)
    shrink(ob, ball, "NEAREST_SURFACEPOINT", "OUTSIDE", 0.2)

    ob = link(bpy.data.objects.new("ShrinkAbove", grid_mesh("ShrinkAboveMesh", 8, 3.0)))
    ob.location = (-1.2, -36.5, 0.8)
    shrink(ob, ground, "NEAREST_SURFACEPOINT", "ABOVE_SURFACE", 0.25)

    ob = link(bpy.data.objects.new("ShrinkVertex", cube_mesh("ShrinkVertexMesh", (1.5, 1.5, 1.5), 3)))
    ob.location = (1.5, -37, 0.5)
    shrink(ob, ground, "NEAREST_VERTEX", offset=0.05)

    ob = link(bpy.data.objects.new("ShrinkProject", grid_mesh("ShrinkProjectMesh", 8, 4.0, lambda x, y: 0.5 * math.sin(2 * x))))
    ob.location, ob.rotation_euler = (0.4, -35.5, 0.1), (0.2, 0, 0.3)
    m = shrink(ob, ground, "PROJECT", offset=0.1)
    m.use_project_z, m.use_project_x, m.use_negative_direction = True, True, True
    m.cull_face, m.use_invert_cull, m.project_limit = "BACK", True, 1.5

    ob = link(bpy.data.objects.new("ShrinkNormal", grid_mesh("ShrinkNormalMesh", 6, 2.4, lambda x, y: 0.6 + 0.2 * x * y - 0.1 * x * x)))
    ob.location = (0.2, -36.1, 0.3)
    m = shrink(ob, ground, "PROJECT", "OUTSIDE", 0.1)
    m.use_negative_direction, m.auxiliary_target = True, aux

    ob = link(bpy.data.objects.new("ShrinkTargetNormal", grid_mesh("ShrinkTargetNormalMesh", 4, 2.0)))
    ob.location = (-2, -38, 1)
    shrink(ob, ground, "TARGET_PROJECT")


def build_armature_options():
    # An armature whose bones carry envelopes, posed, and meshes its modifier deforms by envelopes, vertex groups or both, and with the settings a glTF skin cannot hold.
    arm = bpy.data.armatures.new("EnvRigData")
    rig = link(bpy.data.objects.new("EnvRig", arm))
    rig.location = (0, -44, 0)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    specs = [("Root", (0, -1.5, 0), (0, -0.4, 0), None, 0.3, 0.15, 0.5, 1.0), ("Mid", (0, -0.4, 0), (0.2, 0.6, 0.1), "Root", 0.3, 0.12, 0.4, 0.8), ("Tip", (0.3, 0.8, 0), (0.1, 1.6, 0.2), "Mid", 0.1, 0.2, 0.3, 0.6)]
    for name, head, tail, parent, rh, rt, dist, weight in specs:
        b = arm.edit_bones.new(name)
        b.head, b.tail = head, tail
        if parent:
            b.parent = arm.edit_bones[parent]
            b.use_connect = name == "Mid"
        b.head_radius, b.tail_radius, b.envelope_distance, b.envelope_weight = rh, rt, dist, weight
    bpy.ops.object.mode_set(mode="OBJECT")
    arm.bones["Tip"].use_envelope_multiply = True
    for name, rot in (("Root", (0.2, 0, 0.1)), ("Mid", (0.4, 0.1, -0.3)), ("Tip", (-0.3, 0.2, 0.5))):
        pb = rig.pose.bones[name]
        pb.rotation_mode, pb.rotation_euler = "XYZ", rot

    def armed(name, groups, envelopes):
        ob = link(bpy.data.objects.new(name, cube_mesh(name + "Mesh", (1.2, 3.4, 0.8), 6)))
        ob.location = rig.location
        for b in ("Root", "Mid", "Tip"):
            ob.vertex_groups.new(name=b)
        m = ob.modifiers.new("Armature", "ARMATURE")
        m.object, m.use_vertex_groups, m.use_bone_envelopes = rig, groups, envelopes
        return ob, m

    armed("ArmEnvelope", False, True)
    ob, m = armed("ArmMixed", True, True)
    for v in ob.data.vertices:
        if v.co.y < -0.6:
            ob.vertex_groups["Root"].add([v.index], 0.9, "REPLACE")
        elif v.co.y > 0.9:
            ob.vertex_groups["Tip"].add([v.index], 0.7, "REPLACE")
            ob.vertex_groups["Mid"].add([v.index], 0.3, "REPLACE")
    armed("ArmNoDeform", False, False)
    ob, m = armed("ArmVolume", True, False)
    for v in ob.data.vertices:
        ob.vertex_groups["Mid"].add([v.index], 1.0, "REPLACE")
    m.use_deform_preserve_volume = True
    ob, m = armed("ArmMulti", True, False)
    for v in ob.data.vertices:
        ob.vertex_groups["Root"].add([v.index], 1.0, "REPLACE")
    m.use_multi_modifier = True
    ob, m = armed("ArmLimited", True, False)
    for v in ob.data.vertices:
        ob.vertex_groups["Tip"].add([v.index], 1.0, "REPLACE")
    m.vertex_group = "Root"


def world_deformed(ob):
    deps = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    out = [[round(x, 6) + 0.0 for x in ev.matrix_world @ v.co] for v in me.vertices]
    ev.to_mesh_clear()
    return out


def deformed(ob):
    deps = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    out = [[round(x, 6) + 0.0 for x in v.co] for v in me.vertices]
    ev.to_mesh_clear()
    return out


def keyed():
    # Where Blender moves each vertex of each shape-keyed mesh with one key at full value, by object/key name.
    out = {}
    for ob in scene.objects:
        if ob.type != "MESH" or not ob.data.shape_keys:
            continue
        for kb in ob.data.shape_keys.key_blocks[1:]:
            was, kb.value = kb.value, 1.0
            bpy.context.view_layer.update()
            out[ob.name + "/" + kb.name] = deformed(ob)
            kb.value = was
    bpy.context.view_layer.update()
    return out


build_wave()
build_bones()
build_smoothing()
build_curves()
build_shrinkwrap()
build_armature_options()
# The wave modifiers run at the frame the file is saved on.
scene.frame_set(9)
bpy.context.view_layer.update()
truth = {"blender": bpy.app.version_string, "deformed": {ob.name: deformed(ob) for ob in scene.objects if ob.type == "MESH"}, "keyed": keyed(), "posed": {ob.name: world_deformed(ob) for ob in scene.objects if ob.name.startswith("Arm")}}
os.makedirs(OUT, exist_ok=True)
bpy.data.libraries.write(os.path.join(OUT, "deform2_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "deform2_%s.glb" % SUFFIX), export_format="GLB", export_apply=True)
with open(os.path.join(OUT, "deform2_%s.json" % SUFFIX), "w") as f:
    json.dump(truth, f, separators=(",", ":"))
    f.write("\n")

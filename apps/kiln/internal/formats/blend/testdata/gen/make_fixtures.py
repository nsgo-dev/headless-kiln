# Builds the .blend fixtures under testdata/ and their golden.json with the Blender that runs it, so they can be made again:
#
#   timeout 120 Blender -b --factory-startup --python make_fixtures.py -- <testdata dir> <suffix> [glb] [only=<scene>,...]
#
# <suffix> names the Blender the files come from (b293, b42, b52); "glb" also writes Blender's own glTF export of each file beside it, for the cross-check test, and only= remakes just the scenes it names (basic, rigged, modifier, normals, scene, pose, modstack, deform). Every file is written uncompressed, and the basic scene also with the compression that Blender version writes (gzip before 3.0, zstd after).
import bmesh
import bpy
import json
import math
import os
import struct
import sys
import tempfile
import zlib

from mathutils import Matrix, Vector

V = bpy.app.version
args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]
WRITE_GLB = "glb" in args[2:]
ONLY = [a[5:].split(",") for a in args[2:] if a.startswith("only=")]


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)


def link(ob):
    bpy.context.scene.collection.objects.link(ob)
    return ob


def yup(v):
    return [round(v[0], 6), round(v[2], 6), round(-v[1], 6)]


def principled(mat):
    if V < (5, 0, 0):
        mat.use_nodes = True
    for n in mat.node_tree.nodes:
        if n.bl_idname == "ShaderNodeBsdfPrincipled":
            return n
    raise RuntimeError("no Principled BSDF")


def emission_input(p):
    return p.inputs["Emission Color"] if "Emission Color" in p.inputs else p.inputs["Emission"]


def png_bytes(w, h, rgba):
    def chunk(tag, data):
        c = struct.pack(">I", len(data)) + tag + data
        return c + struct.pack(">I", zlib.crc32(tag + data) & 0xFFFFFFFF)
    rows = b""
    for y in range(h):
        rows += b"\x00"
        for x in range(w):
            rows += bytes(rgba[(x + y) % 2])
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(rows)) + chunk(b"IEND", b"")


def packed_image(name):
    fd, path = tempfile.mkstemp(suffix=".png")
    os.close(fd)
    with open(path, "wb") as f:
        f.write(png_bytes(4, 4, [(255, 255, 255, 255), (40, 40, 200, 255)]))
    img = bpy.data.images.load(path)
    img.name = name
    img.pack()
    img.filepath = "//" + name + ".png"
    os.remove(path)
    return img


def jpeg_image(name):
    # A packed JPEG, which glTF keeps as it is.
    fd, path = tempfile.mkstemp(suffix=".jpg")
    os.close(fd)
    src = bpy.data.images.new(name + "_src", 8, 8)
    src.pixels = [c for y in range(8) for x in range(8) for c in ((0.9, 0.6, 0.1, 1) if (x // 2 + y // 2) % 2 else (0.1, 0.3, 0.8, 1))]
    src.filepath_raw = path
    src.file_format = "JPEG"
    src.save()
    bpy.data.images.remove(src)
    img = bpy.data.images.load(path)
    img.name = name
    img.pack()
    img.filepath = "//" + name + ".jpg"
    os.remove(path)
    return img


def box_mesh(name, size=(1, 1, 1)):
    sx, sy, sz = size[0] / 2, size[1] / 2, size[2] / 2
    verts = [(-sx, -sy, -sz), (sx, -sy, -sz), (sx, sy, -sz), (-sx, sy, -sz), (-sx, -sy, sz), (sx, -sy, sz), (sx, sy, sz), (-sx, sy, sz)]
    faces = [(0, 3, 2, 1), (4, 5, 6, 7), (0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7)]
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    me.update()
    return me


def add_uvs(me):
    uv = me.uv_layers.new(name="UVMap")
    corners = [(0, 0), (1, 0), (1, 1), (0, 1)]
    for poly in me.polygons:
        for k, li in enumerate(poly.loop_indices):
            u, v = corners[k % 4]
            uv.data[li].uv = (u * 0.5 + 0.25 * (poly.index % 2), v)


def add_colors(me):
    if V >= (3, 2, 0):
        col = me.color_attributes.new("Col", "BYTE_COLOR", "CORNER")
    else:
        col = me.vertex_colors.new(name="Col")
    for i, d in enumerate(col.data):
        d.color = (1.0, (i % 4) / 3.0, 0.0, 1.0)


def material_basic(name, base, metallic, roughness, emission, strength, alpha):
    mat = bpy.data.materials.new(name)
    p = principled(mat)
    p.inputs["Base Color"].default_value = base
    p.inputs["Metallic"].default_value = metallic
    p.inputs["Roughness"].default_value = roughness
    p.inputs["Alpha"].default_value = alpha
    emission_input(p).default_value = emission
    if "Emission Strength" in p.inputs:
        p.inputs["Emission Strength"].default_value = strength
    return mat


def material_textured(name, img):
    mat = bpy.data.materials.new(name)
    p = principled(mat)
    tex = mat.node_tree.nodes.new("ShaderNodeTexImage")
    tex.image = img
    mat.node_tree.links.new(tex.outputs["Color"], p.inputs["Base Color"])
    p.inputs["Roughness"].default_value = 0.7
    return mat


def material_viewport(name, color):
    mat = bpy.data.materials.new(name)
    mat.diffuse_color = color
    mat.metallic = 0.1
    mat.roughness = 0.9
    if V >= (5, 0, 0):
        mat.node_tree.nodes.clear()
    else:
        mat.use_nodes = False
    return mat


def build_basic():
    root = link(bpy.data.objects.new("Root", None))
    root.location = (1, 0, 0.5)
    root.rotation_euler = (0, 0, math.radians(30))
    me = box_mesh("BoxMesh")
    add_uvs(me)
    add_colors(me)
    red = material_basic("Red", (0.8, 0.1, 0.1, 1), 0.25, 0.4, (0, 0.5, 0, 1), 2.0, 1.0)
    # Culling back faces makes a material single-sided in glTF.
    red.use_backface_culling = True
    me.materials.append(red)
    me.materials.append(material_basic("Glass", (0.6, 0.8, 1.0, 1), 0.0, 0.05, (0, 0, 0, 1), 1.0, 0.5))
    for poly in me.polygons:
        poly.material_index = 0 if poly.index < 3 else 1
        poly.use_smooth = False
    box = link(bpy.data.objects.new("Box", me))
    box.parent = root
    box.location = (0, 0, 1)
    box.scale = (1, 2, 1)
    img = packed_image("checker")
    plane = bpy.data.meshes.new("PlaneMesh")
    plane.from_pydata([(-1, -1, 0), (1, -1, 0), (1, 1, 0), (-1, 1, 0), (0, 0, 0.5)], [], [(0, 1, 4), (1, 2, 4), (2, 3, 4), (3, 0, 4)])
    add_uvs(plane)
    plane.materials.append(material_textured("Textured", img))
    for poly in plane.polygons:
        poly.use_smooth = True
    pl = link(bpy.data.objects.new("Plane", plane))
    pl.location = (-2, 1, 0)
    pl.rotation_mode = "QUATERNION"
    pl.rotation_quaternion = (math.cos(0.3), math.sin(0.3), 0, 0)
    tri = bpy.data.meshes.new("TriMesh")
    tri.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
    tri.materials.append(material_viewport("Viewport", (0.2, 0.3, 0.9, 1)))
    t = link(bpy.data.objects.new("Tri", tri))
    t.location = (0, -3, 0)
    t.rotation_mode = "YXZ"
    t.rotation_euler = (0.2, 0.4, 0.6)
    photo = bpy.data.meshes.new("PhotoMesh")
    photo.from_pydata([(0, 0, 0), (1, 0, 0), (1, 0, 1), (0, 0, 1)], [], [(0, 1, 2, 3)])
    add_uvs(photo)
    photo.materials.append(material_textured("Photo", jpeg_image("photo")))
    ph = link(bpy.data.objects.new("Photo", photo))
    ph.location = (3, 2, 0)


def build_rigged():
    arm = bpy.data.armatures.new("RigData")
    rig = link(bpy.data.objects.new("Rig", arm))
    rig.location = (0, 0, 0.25)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    root = arm.edit_bones.new("root")
    root.head, root.tail = (0, 0, 0), (0, 0, 1)
    spine = arm.edit_bones.new("spine")
    spine.head, spine.tail = (0, 0, 1), (0, 0, 2)
    spine.parent = root
    hand = arm.edit_bones.new("arm.L")
    hand.head, hand.tail = (0, 0, 1.5), (1, 0, 1.5)
    hand.parent = spine
    bpy.ops.object.mode_set(mode="OBJECT")
    verts, faces = [], []
    rings, seg = 5, 6
    for r in range(rings):
        z = r * 0.5
        for s in range(seg):
            a = 2 * math.pi * s / seg
            verts.append((0.3 * math.cos(a), 0.3 * math.sin(a), z))
    for r in range(rings - 1):
        for s in range(seg):
            a, b = r * seg + s, r * seg + (s + 1) % seg
            faces.append((a, b, b + seg, a + seg))
    me = bpy.data.meshes.new("BodyMesh")
    me.from_pydata(verts, [], faces)
    me.materials.append(material_basic("Skin", (0.9, 0.7, 0.6, 1), 0.0, 0.6, (0, 0, 0, 1), 1.0, 1.0))
    for poly in me.polygons:
        poly.use_smooth = True
    body = link(bpy.data.objects.new("Body", me))
    body.parent = rig
    groups = {n: body.vertex_groups.new(name=n) for n in ("root", "spine", "arm.L")}
    for i, v in enumerate(verts):
        z = v[2]
        w = min(1.0, max(0.0, z / 2.0))
        groups["root"].add([i], round(1 - w, 4), "REPLACE")
        groups["spine"].add([i], round(w, 4), "REPLACE")
        if z >= 1.5 and v[0] > 0:
            groups["arm.L"].add([i], 0.5, "REPLACE")
    mod = body.modifiers.new("Armature", "ARMATURE")
    mod.object = rig
    body.shape_key_add(name="Basis")
    bulge = body.shape_key_add(name="Bulge", from_mix=False)
    for i, v in enumerate(verts):
        if v[2] >= 1.0:
            bulge.data[i].co = (v[0] * 1.5, v[1] * 1.5, v[2])
    lift = body.shape_key_add(name="Lift", from_mix=False)
    for i, v in enumerate(verts):
        lift.data[i].co = (v[0], v[1], v[2] + 0.2)
    lift.value = 0.3
    # A second mesh the armature deforms, placed apart from it, shares its skin.
    belt = link(bpy.data.objects.new("Belt", box_mesh("BeltMesh", (0.8, 0.8, 0.2))))
    belt.parent = rig
    belt.location = (0.1, 0, 1.2)
    belt.rotation_euler = (0, 0, math.radians(20))
    belt.data.materials.append(bpy.data.materials["Skin"])
    belt.vertex_groups.new(name="spine").add(list(range(8)), 1.0, "REPLACE")
    belt.modifiers.new("Armature", "ARMATURE").object = rig


def build_modifier():
    me = box_mesh("SmoothMesh")
    ob = link(bpy.data.objects.new("Smooth", me))
    ob.modifiers.new("Subdivision", "SUBSURF").levels = 1
    ob.modifiers.new("Bevel", "BEVEL")
    gme = box_mesh("GNMesh")
    gn = link(bpy.data.objects.new("GN", gme))
    gn.location = (3, 0, 0)
    mod = gn.modifiers.new("GeometryNodes", "NODES")
    mod.node_group = bpy.data.node_groups.new("Nodes", "GeometryNodeTree")
    cu = bpy.data.curves.new("PathCurve", "CURVE")
    sp = cu.splines.new("POLY")
    sp.points.add(2)
    link(bpy.data.objects.new("Path", cu))
    txt = bpy.data.curves.new("LabelText", "FONT")
    txt.body = "Hi"
    link(bpy.data.objects.new("Label", txt))
    mb = bpy.data.metaballs.new("BlobBall")
    mb.elements.new()
    link(bpy.data.objects.new("Blob", mb))


def grid_mesh(name, n=4, size=2.0, z=None):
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
    add_uvs(me)
    return me


def build_modstack():
    # Each object runs modifiers kiln evaluates; truth() records the mesh Blender evaluates for it.
    half = bpy.data.meshes.new("HalfMesh")
    half.from_pydata([(0, -0.5, 0), (0.8, -0.5, 0), (0.8, 0.5, 0), (0, 0.5, 0), (0, -0.5, 1), (0.6, -0.5, 1), (0.6, 0.5, 1), (0, 0.5, 1)], [], [(0, 1, 2, 3), (4, 7, 6, 5), (0, 4, 5, 1), (1, 5, 6, 2), (2, 6, 7, 3)])
    add_uvs(half)
    for p in half.polygons:
        p.use_smooth = True
    ob = link(bpy.data.objects.new("MirrorX", half))
    gl, gr = ob.vertex_groups.new(name="Arm.L"), ob.vertex_groups.new(name="Arm.R")
    gl.add([1, 2, 5, 6], 1.0, "REPLACE")
    gl.add([0, 3, 4, 7], 0.5, "REPLACE")
    gr.add([0, 4], 0.25, "REPLACE")
    m = ob.modifiers.new("Mirror", "MIRROR")
    m.use_mirror_merge = True
    m.merge_threshold = 0.001
    m.use_mirror_u = True
    m.use_mirror_vertex_groups = True

    pivot = link(bpy.data.objects.new("Pivot", None))
    pivot.location = (3, 1, 0.5)
    pivot.rotation_euler = (0.3, 0.2, 0.5)
    ob = link(bpy.data.objects.new("MirrorYZ", box_mesh("MirrorYZMesh", (0.6, 0.4, 0.3))))
    ob.location = (4, 2, 1)
    add_uvs(ob.data)
    m = ob.modifiers.new("Mirror", "MIRROR")
    m.use_axis = (False, True, True)
    m.mirror_object = pivot
    m.use_mirror_merge = False
    m.offset_u = 0.25

    ob = link(bpy.data.objects.new("ArrayRel", box_mesh("ArrayRelMesh", (1, 0.5, 0.5))))
    ob.location = (0, 3, 0)
    add_uvs(ob.data)
    m = ob.modifiers.new("Array", "ARRAY")
    m.count = 4
    m.relative_offset_displace = (1, 0, 0)
    m.use_merge_vertices = True
    m.merge_threshold = 0.01
    m.offset_u = 0.1

    turn = link(bpy.data.objects.new("Turn", None))
    turn.location = (0, -3, 0.2)
    turn.rotation_euler = (0, 0, math.radians(15))
    turn.scale = (1.05, 1.05, 1.05)
    ob = link(bpy.data.objects.new("ArrayFit", box_mesh("ArrayFitMesh", (0.5, 0.5, 0.5))))
    ob.location = (0, -3, 0)
    m = ob.modifiers.new("Array", "ARRAY")
    m.fit_type = "FIT_LENGTH"
    m.fit_length = 3
    m.use_constant_offset = True
    m.constant_offset_displace = (0.6, 0, 0)
    m.use_relative_offset = False
    m.use_object_offset = True
    m.offset_object = turn

    seg = bpy.data.meshes.new("RingMesh")
    seg.from_pydata([(1, 0, 0), (2, 0, 0), (2, 0, 0.5), (1, 0, 0.5), (0, 1, 0), (0, 2, 0), (0, 2, 0.5), (0, 1, 0.5)], [], [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7)])
    ring_pivot = link(bpy.data.objects.new("RingTurn", None))
    ring_pivot.location = (6, 0, 0)
    ring_pivot.rotation_euler = (0, 0, math.radians(90))
    ob = link(bpy.data.objects.new("ArrayRing", seg))
    ob.location = (6, 0, 0)
    m = ob.modifiers.new("Array", "ARRAY")
    m.count = 4
    m.use_relative_offset = False
    m.use_object_offset = True
    m.offset_object = ring_pivot
    m.use_merge_vertices = True
    m.use_merge_vertices_cap = True
    m.merge_threshold = 0.001

    a = grid_mesh("WeldMesh", 3)
    verts = [v.co.copy() for v in a.vertices]
    faces = [tuple(p.vertices) for p in a.polygons]
    n = len(verts)
    verts += [(v.x + 0.003, v.y - 0.002, v.z + 0.5 * (v.x > 0.4)) for v in verts]
    faces += [tuple(i + n for i in f) for f in faces]
    wm = bpy.data.meshes.new("WeldPairMesh")
    wm.from_pydata(verts, [], faces)
    add_uvs(wm)
    ob = link(bpy.data.objects.new("Weld", wm))
    ob.location = (-4, 0, 0)
    m = ob.modifiers.new("Weld", "WELD")
    m.merge_threshold = 0.01

    ob = link(bpy.data.objects.new("Split", cylinder_mesh("SplitMesh", 12)))
    ob.location = (-4, 4, 0)
    for p in ob.data.polygons:
        p.use_smooth = True
    mark_sharp(ob.data, [(0, 1)])
    m = ob.modifiers.new("EdgeSplit", "EDGE_SPLIT")
    m.split_angle = math.radians(40)
    m.use_edge_sharp = True

    ob = link(bpy.data.objects.new("Bump", grid_mesh("BumpMesh", 4, 2.0, lambda x, y: 0.2 * x * y)))
    ob.location = (-4, -4, 0)
    g = ob.vertex_groups.new(name="Lift")
    for v in ob.data.vertices:
        g.add([v.index], round(0.25 + 0.5 * (v.co.x + 1) / 2, 3), "REPLACE")
    m = ob.modifiers.new("Displace", "DISPLACE")
    m.strength = 0.3
    m.mid_level = 0.2
    m.vertex_group = "Lift"

    ob = link(bpy.data.objects.new("Shift", grid_mesh("ShiftMesh", 2)))
    ob.location = (-8, 0, 0)
    ob.rotation_euler = (0.4, 0, 0.6)
    m = ob.modifiers.new("Displace", "DISPLACE")
    m.strength = 0.5
    m.mid_level = 0.0
    m.direction = "Z"
    m.space = "GLOBAL"

    ob = link(bpy.data.objects.new("Stack", half.copy()))
    ob.location = (8, 4, 0)
    ob.modifiers.new("Mirror", "MIRROR").use_mirror_merge = True
    m = ob.modifiers.new("Array", "ARRAY")
    m.count = 2
    m.relative_offset_displace = (0, 1, 0)
    m.use_merge_vertices = True
    m = ob.modifiers.new("EdgeSplit", "EDGE_SPLIT")
    m.split_angle = math.radians(30)


def cube_mesh(name, size=(1, 1, 1), cuts=4):
    # A box of the given size whose faces are cut into a grid, so a deform modifier has vertices to bend.
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=1.0)
    bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=cuts, use_grid_fill=True)
    for v in bm.verts:
        v.co = Vector((v.co.x * size[0], v.co.y * size[1], v.co.z * size[2]))
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    add_uvs(me)
    return me


def ramp_group(ob, name, axis, lo, hi):
    # A vertex group weighing each vertex by where it lies between lo and hi along axis, so a modifier fades across the mesh.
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


def build_deform():
    # Each object runs deform modifiers kiln evaluates (and a few settings it reports); deformed_truth() records where Blender moves every vertex.
    ob = link(bpy.data.objects.new("Twist", cube_mesh("TwistMesh", (0.6, 0.6, 3), 6)))
    m = ob.modifiers.new("Twist", "SIMPLE_DEFORM")
    m.deform_method, m.deform_axis, m.angle, m.limits = "TWIST", "Z", 1.4, (0.1, 0.85)

    pivot = empty("BendPivot", (0.4, 0.3, 0.2), (0.2, -0.1, 0.5))
    ob = link(bpy.data.objects.new("Bend", cube_mesh("BendMesh", (3, 0.4, 0.4), 6)))
    ob.location = (0, 3, 0)
    ramp_group(ob, "Tip", 0, -1.5, 0.5)
    m = ob.modifiers.new("Bend", "SIMPLE_DEFORM")
    m.deform_method, m.deform_axis, m.angle, m.origin, m.vertex_group = "BEND", "Z", -1.9, pivot, "Tip"

    ob = link(bpy.data.objects.new("Taper", cube_mesh("TaperMesh", (0.8, 2.4, 0.5), 5)))
    ob.location = (3, 0, 0)
    ramp_group(ob, "Fade", 2, -0.25, 0.25)
    m = ob.modifiers.new("Taper", "SIMPLE_DEFORM")
    m.deform_method, m.deform_axis, m.factor, m.lock_x, m.vertex_group, m.invert_vertex_group = "TAPER", "Y", 0.8, True, "Fade", True

    ob = link(bpy.data.objects.new("Stretch", cube_mesh("StretchMesh", (2.5, 0.5, 0.5), 5)))
    ob.location = (3, 3, 0)
    m = ob.modifiers.new("Stretch", "SIMPLE_DEFORM")
    m.deform_method, m.deform_axis, m.factor, m.limits = "STRETCH", "X", -0.3, (0.2, 0.9)

    ob = link(bpy.data.objects.new("CastSphere", cube_mesh("CastSphereMesh", (1.2, 1, 0.8), 4)))
    ob.location = (-3, 0, 0)
    m = ob.modifiers.new("Cast", "CAST")
    m.cast_type, m.factor = "SPHERE", 0.9

    ob = link(bpy.data.objects.new("CastCylinder", cube_mesh("CastCylinderMesh", (1.6, 1, 1.4), 4)))
    ob.location = (-3, 3, 0)
    m = ob.modifiers.new("Cast", "CAST")
    m.cast_type, m.factor, m.radius, m.size, m.use_radius_as_size = "CYLINDER", 0.8, 0.85, 0.6, False

    ctl = empty("CastControl", (-2.8, -2.7, 0.3), (0.3, 0.2, 0.4), (1.2, 0.9, 1.1))
    bm = bmesh.new()
    bmesh.ops.create_icosphere(bm, subdivisions=2, radius=0.7)
    me = bpy.data.meshes.new("CastCuboidMesh")
    bm.to_mesh(me)
    bm.free()
    ob = link(bpy.data.objects.new("CastCuboid", me))
    ob.location, ob.rotation_euler = (-3, -3, 0), (0, 0, 0.3)
    m = ob.modifiers.new("Cast", "CAST")
    m.cast_type, m.factor, m.object, m.use_transform, m.use_z = "CUBOID", 0.7, ctl, True, False

    ob = link(bpy.data.objects.new("CastControlled", cube_mesh("CastControlledMesh", (1, 1, 1), 3)))
    ob.location = (-3, -6, 0)
    ramp_group(ob, "Half", 0, -0.5, 0.5)
    m = ob.modifiers.new("Cast", "CAST")
    m.cast_type, m.factor, m.object, m.vertex_group = "SPHERE", 1.2, empty("CastCentre", (-2.8, -5.9, 0.2)), "Half"

    bumpy = grid_mesh("SmoothMesh", 8, 2.0, lambda x, y: 0.15 * math.sin(7 * x + 3 * y) * math.cos(5 * y))
    ob = link(bpy.data.objects.new("Smooth", bumpy))
    ob.location = (0, -3, 0)
    ramp_group(ob, "Left", 0, 1, -1)
    m = ob.modifiers.new("Smooth", "SMOOTH")
    m.factor, m.iterations, m.vertex_group = 0.8, 5, "Left"
    ob = link(bpy.data.objects.new("SmoothFlat", bumpy.copy()))
    ob.location = (0, -6, 0)
    m = ob.modifiers.new("Smooth", "SMOOTH")
    m.factor, m.iterations, m.use_z = 1.4, 3, False

    hook = empty("HookTarget", (6.3, 0.2, 0.5), (0.2, 0.1, -0.3))
    ob = link(bpy.data.objects.new("Hook", grid_mesh("HookMesh", 8, 2.0)))
    ob.location = (6, 0, 0)
    m = ob.modifiers.new("Hook", "HOOK")
    m.object, m.falloff_type, m.falloff_radius, m.center = hook, "SMOOTH", 1.5, (0.3, 0.2, 0)
    m.vertex_indices_set([i for i in range(81) if i % 3 != 0])
    m.matrix_inverse = Matrix.Translation((-6.2, 0, -0.3))

    ob = link(bpy.data.objects.new("HookGroup", grid_mesh("HookGroupMesh", 8, 2.0)))
    ob.location, ob.scale = (6, 3, 0), (1.3, 0.8, 1)
    ramp_group(ob, "Grip", 1, -1, 1)
    m = ob.modifiers.new("Hook", "HOOK")
    m.object, m.vertex_group, m.falloff_type, m.falloff_radius, m.strength, m.use_falloff_uniform = empty("HookGroupTarget", (6.2, 3.4, 0.6), (0, 0.4, 0)), "Grip", "LINEAR", 2.0, 0.7, True

    ob = link(bpy.data.objects.new("HookPlain", grid_mesh("HookPlainMesh", 4, 2.0)))
    ob.location = (6, -3, 0)
    m = ob.modifiers.new("Hook", "HOOK")
    m.object = empty("HookPlainTarget", (0.2, 0, 0.5), (0, 0, 0.2))
    m.vertex_indices_set([0, 1, 2, 5, 6, 7])

    for name, interp, n, loc, moves, strength in (
            ("LatticeBSpline", "KEY_BSPLINE", (3, 4, 3), (9, 0, 0), {0: (0.2, 0.1, 0), 5: (0, 0.3, -0.2), 17: (0.25, 0, 0.3), 30: (-0.2, -0.1, 0.25), 35: (0, 0, -0.4)}, 0.8),
            ("LatticeLinear", "KEY_LINEAR", (2, 2, 2), (9, 3, 0), {1: (0.3, 0, 0.1), 6: (-0.2, 0.2, 0.3)}, 1.0),
            ("LatticeCardinal", "KEY_CARDINAL", (4, 3, 2), (9, -3, 0), {2: (0, 0.3, 0.2), 9: (0.2, -0.2, 0), 20: (-0.3, 0.1, 0.2)}, 1.0),
            ("LatticeCatmullRom", "KEY_CATMULL_ROM", (3, 3, 4), (9, -6, 0), {4: (0.2, 0.2, 0), 13: (0, 0.3, 0.3), 26: (-0.25, 0, 0.1)}, 1.0)):
        lt = bpy.data.lattices.new(name + "Data")
        lt.points_u, lt.points_v, lt.points_w = n
        lt.interpolation_type_u = lt.interpolation_type_v = lt.interpolation_type_w = interp
        for i, d in moves.items():
            p = lt.points[i]
            p.co_deform = Vector(p.co_deform) + Vector(d)
        cage = link(bpy.data.objects.new(name + "Cage", lt))
        cage.location, cage.rotation_euler, cage.scale = (loc[0] + 0.1, loc[1] - 0.1, 0.1), (0.1, 0.2, 0.3), (1.4, 1.2, 1.3)
        ob = link(bpy.data.objects.new(name, cube_mesh(name + "Mesh", (1.2, 1, 1.4) if name != "LatticeCardinal" else (2.4, 1, 1), 4)))
        ob.location = loc
        m = ob.modifiers.new("Lattice", "LATTICE")
        m.object, m.strength = cage, strength
        if name == "LatticeLinear":
            ramp_group(ob, "Top", 2, -0.7, 0.7)
            m.vertex_group = "Top"

    src, dst = empty("WarpFrom", (12, 0.3, 0.2)), empty("WarpTo", (12.4, -0.2, 0.9), (0.3, 0, 0.4), (1.2, 1, 0.8))
    ob = link(bpy.data.objects.new("Warp", grid_mesh("WarpMesh", 8, 3.0)))
    ob.location = (12, 0, 0)
    m = ob.modifiers.new("Warp", "WARP")
    m.object_from, m.object_to, m.falloff_type, m.falloff_radius, m.strength = src, dst, "SPHERE", 1.4, 0.8

    # A stack of deforms, each on the mesh the one before it moved.
    ob = link(bpy.data.objects.new("Stack", cube_mesh("StackMesh", (0.8, 0.8, 2), 5)))
    ob.location = (12, 3, 0)
    m = ob.modifiers.new("Taper", "SIMPLE_DEFORM")
    m.deform_method, m.deform_axis, m.factor = "TAPER", "Z", 0.6
    m = ob.modifiers.new("Cast", "CAST")
    m.cast_type, m.factor = "CYLINDER", 0.5
    m = ob.modifiers.new("Smooth", "SMOOTH")
    m.factor, m.iterations = 0.5, 2
    m = ob.modifiers.new("Bend", "SIMPLE_DEFORM")
    m.deform_method, m.deform_axis, m.angle = "BEND", "X", 0.9

    # Shape keys move with the mesh, each deformed as Blender shows it at full value.
    ob = link(bpy.data.objects.new("Keyed", cube_mesh("KeyedMesh", (2, 0.5, 0.5), 4)))
    ob.location = (12, -3, 0)
    ob.shape_key_add(name="Basis")
    k = ob.shape_key_add(name="Swell")
    for p in k.data:
        p.co = Vector(p.co) * 1.2 + Vector((0, 0, 0.1 * p.co.x))
    # At value 0 Blender evaluates the basis alone, which deformed_truth() records; keyed_truth() records the key at full value.
    k.value = 0.0
    m = ob.modifiers.new("Bend", "SIMPLE_DEFORM")
    m.deform_method, m.deform_axis, m.angle = "BEND", "Z", 1.0

    # Settings kiln reports rather than evaluates.
    ob = link(bpy.data.objects.new("Wavy", grid_mesh("WavyMesh", 4, 2.0)))
    ob.location = (15, 0, 0)
    ob.modifiers.new("Wave", "WAVE")
    ob = link(bpy.data.objects.new("WarpVolume", grid_mesh("WarpVolumeMesh", 4, 2.0)))
    ob.location = (15, 3, 0)
    m = ob.modifiers.new("Warp", "WARP")
    m.object_from, m.object_to, m.use_volume_preserve = empty("WarpVolumeFrom", (15, 3, 0)), empty("WarpVolumeTo", (15.3, 3, 0.4)), True


def keyed_truth():
    # Where Blender moves each vertex of each shape-keyed mesh with one key at full value, by object and key name.
    out = {}
    for ob in bpy.context.scene.objects:
        if ob.type != "MESH" or not ob.data.shape_keys:
            continue
        for kb in ob.data.shape_keys.key_blocks[1:]:
            was, kb.value = kb.value, 1.0
            bpy.context.view_layer.update()
            out[ob.name + "/" + kb.name] = deformed_truth(ob)
            kb.value = was
    bpy.context.view_layer.update()
    return out


def deformed_truth(ob):
    # Where Blender moves each vertex of ob, in the object's own space and vertex order.
    deps = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    out = [[round(x, 6) + 0.0 for x in v.co] for v in me.vertices]
    ev.to_mesh_clear()
    return out


def evaluated_truth(ob):
    # The mesh Blender evaluates for ob, in the object's own space: its counts, every corner as position, normal and first UV, and every weighted vertex as position and weights.
    deps = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    ns = corner_normals(me)
    uv = me.uv_layers[0].data if me.uv_layers else None
    r = lambda v: [round(x, 5) + 0.0 for x in v]
    corners = []
    for li, loop in enumerate(me.loops):
        c = r(me.vertices[loop.vertex_index].co) + ns[li]
        if uv:
            c += r(uv[li].uv)
        corners.append(c)
    weights = []
    for v in me.vertices:
        if v.groups:
            weights.append({"co": r(v.co), "weights": {ob.vertex_groups[g.group].name: round(g.weight, 5) for g in v.groups}})
    out = {"vertices": len(me.vertices), "faces": len(me.polygons), "corners": sorted(corners), "weights": weights}
    ev.to_mesh_clear()
    return out


def keyed_action(ob, name, keys, data_path, index=-1):
    # keys maps frames to values of ob's data_path; the action ob plays afterwards is named name.
    for frame, value in keys:
        setattr(ob, data_path, value) if index < 0 else getattr(ob, data_path).__setitem__(index, value)
        ob.keyframe_insert(data_path, index=index, frame=frame)
    act = ob.id_data.animation_data.action
    act.name = name
    return act


def build_scene():
    sc = bpy.context.scene
    sc.render.fps = 30
    sc.frame_start, sc.frame_end = 1, 40
    sc.render.resolution_x, sc.render.resolution_y = 1280, 720

    cam = link(bpy.data.objects.new("Cam", bpy.data.cameras.new("CamData")))
    cam.data.lens = 35
    cam.data.clip_start, cam.data.clip_end = 0.2, 80
    cam.location = (6, -6, 4)
    cam.rotation_euler = (math.radians(65), 0, math.radians(45))
    sc.camera = cam
    top = link(bpy.data.objects.new("Top", bpy.data.cameras.new("TopData")))
    top.data.type = "ORTHO"
    top.data.ortho_scale = 6
    top.data.sensor_fit = "VERTICAL"
    top.location = (0, 0, 10)
    marker = link(bpy.data.objects.new("Marker", None))
    marker.parent = top
    marker.location = (0, 0, -1)

    lights = (("Sun", "SUN", 3.0, (1, 0.9, 0.8)), ("Lamp", "POINT", 200.0, (1, 0.5, 0.25)), ("Spot", "SPOT", 80.0, (1, 1, 1)), ("Panel", "AREA", 50.0, (1, 1, 1)))
    for i, (name, kind, energy, color) in enumerate(lights):
        data = bpy.data.lights.new(name + "Data", kind)
        data.energy = energy
        data.color = color
        if kind == "SPOT":
            data.spot_size = math.radians(50)
            data.spot_blend = 0.3
            if hasattr(data, "exposure"):
                data.exposure = 1.0
        ob = link(bpy.data.objects.new(name, data))
        ob.location = (-4 + 2 * i, -3, 5)
        ob.rotation_euler = (math.radians(20 * i), math.radians(10), 0)

    mover = link(bpy.data.objects.new("Mover", box_mesh("MoverMesh", (0.5, 0.5, 0.5))))
    hop = keyed_action(mover, "Hop", ((1, (0, 0, 0)), (10, (0, 0, 1.5)), (20, (0, 0, 0))), "location")
    mover.animation_data.action = None
    move = keyed_action(mover, "Move", ((1, (0, 0, 0)), (20, (2, 1, 0))), "location")
    keyed_action(mover, "Move", ((1, 0.0), (40, math.pi)), "rotation_euler", 2)
    for fc in (move.fcurves if V < (4, 4, 0) else move.layers[0].strips[0].channelbag(move.slots[0]).fcurves):
        if fc.data_path == "rotation_euler":
            for k in fc.keyframe_points:
                k.interpolation = "LINEAR"
    track = mover.animation_data.nla_tracks.new()
    strip = track.strips.new("Hop", 1, hop)
    if hasattr(strip, "action_slot") and hop.slots:
        strip.action_slot = hop.slots[0]

    arm = bpy.data.armatures.new("RigData")
    rig = link(bpy.data.objects.new("Rig", arm))
    rig.location = (-2, 2, 0)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    root = arm.edit_bones.new("root")
    root.head, root.tail = (0, 0, 0), (0, 0, 1)
    tip = arm.edit_bones.new("tip")
    tip.head, tip.tail = (0, 0, 1), (0.5, 0, 1.8)
    tip.parent = root
    bpy.ops.object.mode_set(mode="OBJECT")
    me = box_mesh("StalkMesh", (0.4, 0.4, 2))
    for v in me.vertices:
        v.co.z += 1
    body = link(bpy.data.objects.new("Stalk", me))
    body.parent = rig
    gr, gt = body.vertex_groups.new(name="root"), body.vertex_groups.new(name="tip")
    for v in me.vertices:
        (gt if v.co.z > 1 else gr).add([v.index], 1.0, "REPLACE")
    body.modifiers.new("Armature", "ARMATURE").object = rig
    body.shape_key_add(name="Basis")
    swell = body.shape_key_add(name="Swell", from_mix=False)
    for i, v in enumerate(me.vertices):
        swell.data[i].co = (v.co.x * 1.6, v.co.y * 1.6, v.co.z)
    hat = link(bpy.data.objects.new("Hat", box_mesh("HatMesh", (0.3, 0.3, 0.3))))
    hat.parent = rig
    hat.parent_type = "BONE"
    hat.parent_bone = "tip"
    hat.location = (0, 0.2, 0)
    pb = rig.pose.bones["tip"]
    pb.rotation_mode = "QUATERNION"
    for frame, angle in ((1, 0.0), (12, 0.8), (24, 0.0)):
        pb.rotation_quaternion = (math.cos(angle / 2), math.sin(angle / 2), 0, 0)
        pb.keyframe_insert("rotation_quaternion", frame=frame)
    rig.pose.bones["root"].location = (0, 0, 0)
    rig.pose.bones["root"].keyframe_insert("location", frame=1)
    rig.pose.bones["root"].location = (0, 0.5, 0)
    rig.pose.bones["root"].keyframe_insert("location", frame=24)
    wave = rig.animation_data.action
    wave.name = "Wave"
    key = me.shape_keys
    key.animation_data_create()
    if V >= (4, 4, 0):
        # One action keys the bones and, through a second slot, the shape keys.
        key.animation_data.action = wave
    for frame, value in ((1, 0.0), (12, 1.0), (24, 0.0)):
        swell.value = value
        swell.keyframe_insert("value", frame=frame)
    if V < (4, 4, 0):
        key.animation_data.action.name = "WaveKeys"

    kit = bpy.data.collections.new("Kit")
    sc.collection.children.link(kit)
    crate = bpy.data.objects.new("Crate", box_mesh("CrateMesh", (1, 1, 1)))
    lid = bpy.data.objects.new("Lid", box_mesh("LidMesh", (1, 1, 0.1)))
    lid.parent = crate
    lid.location = (0, 0, 0.6)
    kit.objects.link(crate)
    kit.objects.link(lid)
    kit.instance_offset = (0, 0, -0.5)
    shelf = bpy.data.collections.new("Shelf")
    sc.collection.children.link(shelf)
    board = bpy.data.objects.new("Board", box_mesh("BoardMesh", (3, 1, 0.1)))
    shelf.objects.link(board)
    nested = bpy.data.objects.new("ShelfKit", None)
    nested.instance_type = "COLLECTION"
    nested.instance_collection = kit
    nested.location = (1, 0, 0.05)
    shelf.objects.link(nested)
    for name, coll, loc, rot in (("KitA", kit, (4, 0, 0), 0.0), ("KitB", kit, (4, 3, 0), 0.7), ("ShelfA", shelf, (0, 5, 1), 0.3)):
        e = link(bpy.data.objects.new(name, None))
        e.instance_type = "COLLECTION"
        e.instance_collection = coll
        e.location = loc
        e.rotation_euler = (0, 0, rot)
    for name in ("Kit", "Shelf"):
        bpy.context.view_layer.layer_collection.children[name].exclude = True

    ghost = link(bpy.data.objects.new("Ghost", box_mesh("GhostMesh", (0.3, 0.3, 0.3))))
    ghost.location = (0, -2, 0)
    ghost.hide_set(True)
    off = link(bpy.data.objects.new("Off", box_mesh("OffMesh", (0.3, 0.3, 0.3))))
    off.hide_viewport = True
    disabled = bpy.data.collections.new("Disabled")
    sc.collection.children.link(disabled)
    disabled.objects.link(bpy.data.objects.new("Unseen", box_mesh("UnseenMesh", (0.3, 0.3, 0.3))))
    disabled.hide_viewport = True
    sc.frame_set(1)


def nla_strip(ob, name, start, act, muted=False):
    # A track of its own holding act from frame start; tracks stack in the order they are made.
    track = ob.animation_data.nla_tracks.new()
    track.mute = muted
    strip = track.strips.new(name, start, act)
    if hasattr(strip, "action_slot") and act.slots:
        strip.action_slot = act.slots[0]
    return strip


def build_pose():
    # Objects, bones and shape keys keyed by an active action over NLA tracks, some muted, saved at a frame between keys.
    sc = bpy.context.scene
    sc.render.fps = 24
    sc.frame_start, sc.frame_end = 1, 30

    arm = bpy.data.armatures.new("RigData")
    rig = link(bpy.data.objects.new("Rig", arm))
    rig.location = (1, 0, 0)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    root = arm.edit_bones.new("root")
    root.head, root.tail = (0, 0, 0), (0, 0, 1)
    tip = arm.edit_bones.new("tip")
    tip.head, tip.tail = (0, 0, 1), (0.5, 0, 1.8)
    tip.parent = root
    bpy.ops.object.mode_set(mode="OBJECT")
    me = box_mesh("StalkMesh", (0.4, 0.4, 2))
    for v in me.vertices:
        v.co.z += 1
    body = link(bpy.data.objects.new("Stalk", me))
    body.parent = rig
    gr, gt = body.vertex_groups.new(name="root"), body.vertex_groups.new(name="tip")
    for v in me.vertices:
        (gt if v.co.z > 1 else gr).add([v.index], 1.0, "REPLACE")
    body.modifiers.new("Armature", "ARMATURE").object = rig
    body.shape_key_add(name="Basis")
    swell = body.shape_key_add(name="Swell", from_mix=False)
    for i, v in enumerate(me.vertices):
        swell.data[i].co = (v.co.x * 1.6, v.co.y * 1.6, v.co.z)
    hat = link(bpy.data.objects.new("Hat", box_mesh("HatMesh", (0.3, 0.3, 0.3))))
    hat.parent = rig
    hat.parent_type = "BONE"
    hat.parent_bone = "tip"
    hat.location = (0, 0.2, 0)

    pr, pt = rig.pose.bones["root"], rig.pose.bones["tip"]
    pt.rotation_mode = pr.rotation_mode = "QUATERNION"
    # Lean, on an NLA track from frame 3, turns the root; Bend, the active action, moves the root and bends the tip over it.
    for frame, angle in ((1, 0.0), (11, 0.6)):
        pr.rotation_quaternion = (math.cos(angle / 2), 0, math.sin(angle / 2), 0)
        pr.keyframe_insert("rotation_quaternion", frame=frame)
    lean = rig.animation_data.action
    lean.name = "Lean"
    rig.animation_data.action = None
    nla_strip(rig, "Lean", 3, lean)
    pr.rotation_quaternion = (1, 0, 0, 0)
    for frame, angle in ((1, 0.0), (13, 0.9)):
        pt.rotation_quaternion = (math.cos(angle / 2), math.sin(angle / 2), 0, 0)
        pt.keyframe_insert("rotation_quaternion", frame=frame)
    for frame, y in ((1, 0.0), (13, 0.6)):
        pr.location = (0, y, 0)
        pr.keyframe_insert("location", frame=frame)
    rig.animation_data.action.name = "Bend"
    # Spin, on a muted track above, would turn the whole rig.
    spin = bpy.data.actions.new("Spin")
    rig.animation_data_create()
    held = rig.animation_data.action
    rig.animation_data.action = spin
    for frame, angle in ((1, 0.0), (20, 2.0)):
        rig.rotation_euler = (0, 0, angle)
        rig.keyframe_insert("rotation_euler", frame=frame)
    rig.animation_data.action = held
    rig.rotation_euler = (0, 0, 0)
    nla_strip(rig, "Spin", 1, spin, muted=True)

    key = me.shape_keys
    key.animation_data_create()
    for frame, value in ((1, 0.0), (13, 1.0)):
        swell.value = value
        swell.keyframe_insert("value", frame=frame)
    key.animation_data.action.name = "Puff"

    # Spinner has no active action: an NLA track turns it and a muted one above would move it.
    spinner = link(bpy.data.objects.new("Spinner", box_mesh("SpinnerMesh", (0.5, 0.5, 0.5))))
    spinner.location = (-2, 0, 0)
    turn = keyed_action(spinner, "Turn", ((1, 0.0), (21, 3.0)), "rotation_euler", 2)
    spinner.animation_data.action = None
    nla_strip(spinner, "Turn", 1, turn)
    shift = keyed_action(spinner, "Shift", ((1, (-2, 0, 0)), (21, (-2, 0, 4))), "location")
    spinner.animation_data.action = None
    nla_strip(spinner, "Shift", 1, shift, muted=True)
    spinner.location = (-2, 0, 0)
    spinner.rotation_euler = (0, 0, 0)
    # Bite is scaled to nothing until its action Pop grows it after the saved frame.
    bite = link(bpy.data.objects.new("Bite", box_mesh("BiteMesh", (0.2, 0.2, 0.2))))
    bite.location = (0, -2, 0)
    keyed_action(bite, "Pop", ((1, (0, 0, 0)), (8, (0, 0, 0)), (12, (1, 1, 1))), "scale")
    sc.frame_set(7)


def cylinder_mesh(name, seg=8):
    # An 8-sided cylinder with a top n-gon and a bottom fan of triangles, so its normals take quads, triangles and an n-gon.
    verts = [(math.cos(2 * math.pi * s / seg), math.sin(2 * math.pi * s / seg), z) for z in (0, 1) for s in range(seg)]
    verts.append((0, 0, 0))
    faces = [(s, (s + 1) % seg, (s + 1) % seg + seg, s + seg) for s in range(seg)]
    faces.append(tuple(range(seg, 2 * seg)))
    faces += [((s + 1) % seg, s, 2 * seg) for s in range(seg)]
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    me.update()
    for poly in me.polygons:
        poly.use_smooth = True
    return me


def mark_sharp(me, pairs):
    sharp = [tuple(sorted(e.vertices)) in pairs for e in me.edges]
    if V >= (3, 5, 0):
        attr = me.attributes.get("sharp_edge") or me.attributes.new("sharp_edge", "BOOLEAN", "EDGE")
        attr.data.foreach_set("value", sharp)
    else:
        for e, s in zip(me.edges, sharp):
            e.use_edge_sharp = s


def build_normals():
    # Sharp: one sharp side edge and the top face flat.
    me = cylinder_mesh("SharpMesh")
    mark_sharp(me, {(0, 8)})
    me.polygons[8].use_smooth = False
    if V < (4, 1, 0):
        me.use_auto_smooth = True
    link(bpy.data.objects.new("Sharp", me))
    # Angle: the caps' edges split by angle, as auto smooth splits them before 4.1 and Set Sharpness by Angle marks them after.
    me = cylinder_mesh("AngleMesh")
    if V < (4, 1, 0):
        me.use_auto_smooth = True
        me.auto_smooth_angle = math.radians(50)
    else:
        me.set_sharp_from_angle(angle=math.radians(50))
    link(bpy.data.objects.new("Angle", me)).location = (3, 0, 0)
    # Custom: custom normals leaning outward from each corner's vertex.
    me = cylinder_mesh("CustomMesh")
    if V < (4, 1, 0):
        me.use_auto_smooth = True
        me.auto_smooth_angle = math.pi
    nrm = []
    for loop in me.loops:
        co = me.vertices[loop.vertex_index].co
        nrm.append(tuple(Vector((co.x, co.y, co.z * 2 - 1 + 0.3)).normalized()))
    me.normals_split_custom_set(nrm)
    link(bpy.data.objects.new("Custom", me)).location = (6, 0, 0)


def corner_normals(me):
    if V >= (4, 1, 0):
        ns = [n.vector for n in me.corner_normals]
    else:
        me.calc_normals_split()
        ns = [l.normal for l in me.loops]
    return [[round(x, 4) for x in n] for n in ns]


def material_truth(mat):
    out = {"name": mat.name, "viewport": [round(c, 6) for c in mat.diffuse_color]}
    tree = mat.node_tree if (V >= (5, 0, 0) or mat.use_nodes) else None
    if tree is None:
        return out
    for n in tree.nodes:
        if n.bl_idname != "ShaderNodeBsdfPrincipled":
            continue
        e = emission_input(n)
        out["principled"] = {
            "baseColor": [round(c, 6) for c in n.inputs["Base Color"].default_value],
            "metallic": round(n.inputs["Metallic"].default_value, 6),
            "roughness": round(n.inputs["Roughness"].default_value, 6),
            "alpha": round(n.inputs["Alpha"].default_value, 6),
            "emission": [round(c, 6) for c in e.default_value][:3],
            "emissionStrength": round(n.inputs["Emission Strength"].default_value, 6) if "Emission Strength" in n.inputs else 1.0,
        }
        for link_ in tree.links:
            if link_.to_node == n and link_.to_socket.name == "Base Color" and link_.from_node.bl_idname == "ShaderNodeTexImage":
                img = link_.from_node.image
                out["principled"]["baseColorImage"] = {"name": img.name, "packed": img.packed_file is not None, "size": list(img.size)}
    return out


def truth():
    sc = bpy.context.scene
    # Parenting from a script leaves matrix_world stale until the view layer is evaluated.
    bpy.context.view_layer.update()
    objs = []
    for ob in sorted(sc.objects, key=lambda o: o.name):
        o = {"name": ob.name, "type": ob.type, "parent": ob.parent.name if ob.parent else "", "modifiers": [{"name": m.name, "type": m.type} for m in ob.modifiers]}
        mw = ob.matrix_world
        o["world"] = [round(x, 6) for row in mw.transposed() for x in row]
        if ob.type == "MESH":
            me = ob.data
            o["mesh"] = me.name
            o["vertices"] = len(me.vertices)
            o["faces"] = len(me.polygons)
            o["corners"] = len(me.loops)
            o["triangles"] = sum(len(p.vertices) - 2 for p in me.polygons)
            pts = [yup(mw @ v.co) for v in me.vertices]
            o["boundsMin"] = [min(p[i] for p in pts) for i in range(3)]
            o["boundsMax"] = [max(p[i] for p in pts) for i in range(3)]
            o["uvMaps"] = [u.name for u in me.uv_layers]
            if V >= (3, 2, 0):
                o["colors"] = [c.name for c in me.color_attributes]
            else:
                o["colors"] = [c.name for c in me.vertex_colors]
            o["materials"] = [m.name if m else "" for m in me.materials]
            o["materialIndex"] = [p.material_index for p in me.polygons]
            o["smooth"] = [p.use_smooth for p in me.polygons]
            o["cornerNormals"] = corner_normals(me)
            if ob.vertex_groups:
                o["vertexGroups"] = [g.name for g in ob.vertex_groups]
                o["weights"] = {str(i): {ob.vertex_groups[g.group].name: round(g.weight, 6) for g in me.vertices[i].groups} for i in (0, 9, 20, 27) if i < len(me.vertices)}
            if me.shape_keys:
                basis = me.shape_keys.reference_key
                keys = []
                for kb in me.shape_keys.key_blocks:
                    d = max((Vector(a.co) - Vector(b.co)).length for a, b in zip(kb.data, basis.data))
                    keys.append({"name": kb.name, "value": round(kb.value, 6), "maxDelta": round(d, 6), "relativeKey": kb.relative_key.name})
                o["shapeKeys"] = keys
        if ob.type == "ARMATURE":
            o["bones"] = [{"name": b.name, "parent": b.parent.name if b.parent else "", "head": yup(mw @ b.head_local), "tail": yup(mw @ b.tail_local)} for b in ob.data.bones]
        objs.append(o)
    mats = [material_truth(m) for m in sorted(bpy.data.materials, key=lambda m: m.name)]
    return {"blender": bpy.app.version_string, "objects": objs, "materials": mats}


def save(name, compress=False):
    # No .blend1 backup when a fixture is remade.
    bpy.context.preferences.filepaths.save_version = 0
    # A compressed file is saved whole, as Blender saves any file, with its window manager, screens and workspaces; an uncompressed one holds only the scene and what it uses, which keeps it small.
    path = os.path.join(OUT, name + ".blend")
    if compress:
        bpy.ops.wm.save_as_mainfile(filepath=path, compress=True, copy=True)
    else:
        bpy.data.libraries.write(path, {bpy.context.scene}, path_remap="NONE", compress=False)
    return path


golden_path = os.path.join(OUT, "golden.json")
golden = {}
if os.path.exists(golden_path):
    with open(golden_path) as f:
        golden = json.load(f)
for kind, build in (("basic", build_basic), ("rigged", build_rigged), ("modifier", build_modifier), ("normals", build_normals), ("scene", build_scene), ("pose", build_pose), ("modstack", build_modstack), ("deform", build_deform)):
    if ONLY and kind not in ONLY[0]:
        continue
    reset()
    build()
    name = kind + "_" + SUFFIX
    save(name)
    if kind == "basic":
        save(name + "_compressed", compress=True)
    if kind == "scene":
        # The scene fixture is checked against Blender's glTF export alone.
        if WRITE_GLB:
            bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, name + ".glb"), export_format="GLB", export_apply=False, export_cameras=True, export_lights=True, export_animation_mode="ACTIONS")
        continue
    if kind == "pose":
        # The pose fixture is checked against Blender's glTF export of the current frame, its joints posed.
        if WRITE_GLB:
            bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, name + ".glb"), export_format="GLB", export_apply=False, export_animations=False, export_current_frame=True, export_rest_position_armature=False)
            # Its clips are checked against the exporter's Actions mode, which puts the bones an action does not key back in rest pose.
            bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, name + "_clips.glb"), export_format="GLB", export_apply=False, export_animation_mode="ACTIONS")
        continue
    if kind == "modstack":
        # The modifier stack fixture is checked against the meshes Blender evaluates and against its glTF export with modifiers applied.
        bpy.context.view_layer.update()
        golden[name] = {"blender": bpy.app.version_string, "evaluated": {ob.name: evaluated_truth(ob) for ob in bpy.context.scene.objects if ob.type == "MESH"}}
        if WRITE_GLB:
            bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, name + ".glb"), export_format="GLB", export_apply=True)
        continue
    if kind == "deform":
        # The deform fixture is checked against where Blender moves each vertex and against its glTF export with modifiers applied.
        bpy.context.view_layer.update()
        golden[name] = {"blender": bpy.app.version_string, "deformed": {ob.name: deformed_truth(ob) for ob in bpy.context.scene.objects if ob.type == "MESH"}, "keyed": keyed_truth()}
        if WRITE_GLB:
            bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, name + ".glb"), export_format="GLB", export_apply=True)
        continue
    golden[name] = truth()
    if WRITE_GLB and kind in ("basic", "rigged"):
        bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, name + ".glb"), export_format="GLB", export_apply=False)
with open(golden_path, "w") as f:
    json.dump(golden, f, indent=1, sort_keys=True)
    f.write("\n")

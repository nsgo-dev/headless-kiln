# Builds the .blend fixtures under testdata/ and their golden.json with the Blender that runs it, so they can be made again:
#
#   timeout 120 Blender -b --factory-startup --python make_fixtures.py -- <testdata dir> <suffix> [glb] [only=<scene>,...]
#
# <suffix> names the Blender the files come from (b293, b42, b52); "glb" also writes Blender's own glTF export of each file beside it, for the cross-check test, and only= remakes just the scenes it names (basic, rigged, modifier, normals, scene, pose, modstack, deform, attrmod, fcurve, nla, fmod, driver). Every file is written uncompressed, and the basic scene also with the compression that Blender version writes (gzip before 3.0, zstd after).
import bmesh
import bpy
import json
import math
import os
import random
import struct
import sys
import tempfile
import zlib

from mathutils import Matrix, Vector

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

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
    m.cast_type, m.factor, m.object, m.vertex_group = "SPHERE", 1.215, empty("CastCentre", (-2.8, -5.9, 0.2)), "Half"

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
    # A warp preserving volume, once reported and now evaluated; blendmod/testdata/gen/make_warpvolume.py covers it further.
    ob = link(bpy.data.objects.new("WarpVolume", grid_mesh("WarpVolumeMesh", 4, 2.0)))
    ob.location = (15, 3, 0)
    m = ob.modifiers.new("Warp", "WARP")
    m.object_from, m.object_to, m.use_volume_preserve = empty("WarpVolumeFrom", (15, 3, 0)), empty("WarpVolumeTo", (15.3, 3, 0.4)), True


def bumpy_grid(name, n=4, size=2.0, seed=1, amp=0.3):
    # A grid whose vertices are jittered off the plane, so its quads are not flat and their diagonals matter.
    rnd = random.Random(seed)
    me = grid_mesh(name, n, size, lambda x, y: round(rnd.uniform(-amp, amp), 4))
    for p in me.polygons:
        p.use_smooth = True
    return me


def smooth_by_angle(ob, angle, ignore=False, pin=True):
    # The Smooth by Angle node group from Blender's essentials, as Object > Shade Auto Smooth adds it.
    for o in bpy.context.scene.objects:
        o.select_set(o == ob)
    bpy.context.view_layer.objects.active = ob
    bpy.ops.object.shade_auto_smooth(angle=angle)
    m = ob.modifiers[-1]
    m.properties.inputs.Socket_1.value = ignore
    m.use_pin_to_last = pin
    # Setting an input does not re-evaluate the object by itself.
    m.show_viewport = False
    m.show_viewport = True
    return m


def build_attrmod():
    # Each object runs attribute, normal or UV modifiers kiln evaluates; attr_truth() records the mesh Blender evaluates for it.
    rnd = random.Random(4)
    me = cylinder_mesh("SbaCylinderMesh", 12)
    ob = link(bpy.data.objects.new("SbaCylinder", me))
    smooth_by_angle(ob, math.radians(40))

    for name, ignore in (("SbaKeep", False), ("SbaIgnore", True)):
        me = bumpy_grid(name + "Mesh", 5, 2.0, 7, 0.25)
        mark_sharp(me, {(7, 8), (13, 19), (20, 21)})
        for i in (3, 11, 17):
            me.polygons[i].use_smooth = False
        ob = link(bpy.data.objects.new(name, me))
        ob.location = (3, 3 * (name == "SbaIgnore"), 0)
        smooth_by_angle(ob, math.radians(25), ignore)

    me = bumpy_grid("SbaStackMesh", 3, 1.0, 9, 0.2)
    ob = link(bpy.data.objects.new("SbaStack", me))
    ob.location = (0, 3, 0)
    smooth_by_angle(ob, math.radians(20), pin=False)
    m = ob.modifiers.new("Mirror", "MIRROR")
    m.use_mirror_merge = False

    for k, (name, method) in enumerate((("TriBeauty", "BEAUTY"), ("TriFixed", "FIXED"), ("TriAlternate", "FIXED_ALTERNATE"), ("TriShortest", "SHORTEST_DIAGONAL"), ("TriLongest", "LONGEST_DIAGONAL"))):
        ob = link(bpy.data.objects.new(name, bumpy_grid(name + "Mesh", 4, 2.0, 20 + k, 0.35)))
        ob.location = (6, 3 * k, 0)
        m = ob.modifiers.new("Triangulate", "TRIANGULATE")
        m.quad_method = method
    # N-gons, a concave one among them, cut by ear clipping above the minimum vertex count; the quads stay.
    ng = bpy.data.meshes.new("TriNgonMesh")
    ng.from_pydata([(0, 0, 0), (1, 0, 0), (1.5, 0.8, 0), (1, 1.6, 0), (0, 1.6, 0), (-0.5, 0.8, 0), (2.5, 0, 0), (3.5, 0, 0), (3.5, 1.6, 0), (3, 0.6, 0), (2.5, 1.6, 0), (1, -1, 0), (0, -1, 0)], [], [(0, 1, 2, 3, 4, 5), (6, 7, 8, 9, 10), (12, 11, 1, 0)])
    add_uvs(ng)
    ob = link(bpy.data.objects.new("TriNgon", ng))
    ob.location = (9, 0, 0)
    m = ob.modifiers.new("Triangulate", "TRIANGULATE")
    m.ngon_method, m.min_vertices = "CLIP", 5
    me = cylinder_mesh("TriKeepMesh", 8)
    me.normals_split_custom_set([tuple((Vector(me.vertices[l.vertex_index].co) - Vector((0, 0, 0.3))).normalized()) for l in me.loops])
    ob = link(bpy.data.objects.new("TriKeep", me))
    ob.location = (9, 3, 0)
    m = ob.modifiers.new("Triangulate", "TRIANGULATE")
    m.keep_custom_normals = True

    bm = bmesh.new()
    bmesh.ops.create_uvsphere(bm, u_segments=10, v_segments=6, radius=1)
    for v in bm.verts:
        v.co = Vector((v.co.x * 1.6 + 0.2, v.co.y + 0.1, v.co.z * 0.6 - 0.1))
    sphere = bpy.data.meshes.new("NormalSphere")
    bm.to_mesh(sphere)
    bm.free()
    for p in sphere.polygons:
        p.use_smooth = True
    add_uvs(sphere)
    ob = link(bpy.data.objects.new("NormalRadial", sphere))
    ob.location = (12, 0, 0)
    m = ob.modifiers.new("NormalEdit", "NORMAL_EDIT")
    m.mode, m.offset = "RADIAL", (0.3, -0.2, 0.1)
    tgt = empty("NormalAim", (13.5, 4, 1.5))
    ob = link(bpy.data.objects.new("NormalTarget", sphere.copy()))
    ob.location, ob.rotation_euler = (12, 3, 0), (0.2, 0.1, 0.4)
    m = ob.modifiers.new("NormalEdit", "NORMAL_EDIT")
    m.mode, m.target = "RADIAL", tgt
    ob = link(bpy.data.objects.new("NormalDirectional", sphere.copy()))
    ob.location = (12, 6, 0)
    ramp_group(ob, "Fade", 0, -1.4, 1.8)
    m = ob.modifiers.new("NormalEdit", "NORMAL_EDIT")
    m.mode, m.target, m.mix_mode, m.mix_factor, m.vertex_group, m.no_polynors_fix = "DIRECTIONAL", tgt, "ADD", 0.6, "Fade", False
    ob = link(bpy.data.objects.new("NormalParallel", sphere.copy()))
    ob.location = (12, 9, 0)
    m = ob.modifiers.new("NormalEdit", "NORMAL_EDIT")
    m.mode, m.target, m.use_direction_parallel, m.mix_limit, m.no_polynors_fix = "DIRECTIONAL", tgt, True, math.radians(50), True

    for k, (name, mode, weight) in enumerate((("WeightedArea", "FACE_AREA", 70), ("WeightedAngle", "CORNER_ANGLE", 30), ("WeightedFace", "FACE_AREA_WITH_ANGLE", 50))):
        me = bumpy_grid(name + "Mesh", 5, 2.0, 40 + k, 0.3)
        rk = random.Random(50 + k)
        for v in me.vertices:
            v.co.x += round(rk.uniform(-0.12, 0.12), 4)
            v.co.y += round(rk.uniform(-0.12, 0.12), 4)
        ob = link(bpy.data.objects.new(name, me))
        ob.location = (15, 3 * k, 0)
        m = ob.modifiers.new("WeightedNormal", "WEIGHTED_NORMAL")
        m.mode, m.weight = mode, weight
        if name == "WeightedAngle":
            mark_sharp(me, {(7, 8), (8, 14), (14, 15)})
            m.keep_sharp = True
            ramp_group(ob, "Part", 1, -0.2, 0.2)
            m.vertex_group = "Part"
        if name == "WeightedFace":
            # Weak, medium and strong, as Set Face Strength stores them.
            strength = me.attributes.new("__mod_weightednormals_faceweight", "INT", "FACE")
            strength.data.foreach_set("value", [((i % 3) - 1) * 16384 for i in range(len(me.polygons))])
            m.use_face_influence = True

    strip = bpy.data.meshes.new("WeightStrip")
    n = 10
    strip.from_pydata([(i * 0.3, y, 0) for y in (0, 0.5) for i in range(n + 1)], [], [(i, i + 1, n + 2 + i, n + 1 + i) for i in range(n)])
    def weighted(name, loc):
        ob = link(bpy.data.objects.new(name, strip.copy()))
        ob.location = loc
        a, b, mk = ob.vertex_groups.new(name="A"), ob.vertex_groups.new(name="B"), ob.vertex_groups.new(name="Mask")
        for i in range(2 * n + 2):
            if i % 4 != 3:
                a.add([i], round(0.15 + 0.7 * ((i * 3) % 11) / 10, 3), "REPLACE")
            if i % 3 == 0:
                b.add([i], round(0.1 + 0.8 * ((i * 7) % 11) / 10, 3), "REPLACE")
            mk.add([i], round(0.2 + 0.6 * (i % 5) / 4, 3), "REPLACE")
        return ob
    ob = weighted("VWEditCurve", (18, 0, 0))
    m = ob.modifiers.new("VWEdit", "VERTEX_WEIGHT_EDIT")
    m.vertex_group, m.falloff_type, m.default_weight = "A", "CURVE", 0.45
    cm = m.map_curve
    c = cm.curves[0]
    c.points[0].location, c.points[1].location = (0, 0.1), (1, 0.9)
    c.points.new(0.4, 0.7)
    cm.update()
    m.use_add, m.add_threshold, m.use_remove, m.remove_threshold = True, 0.05, True, 0.33
    m.mask_vertex_group = "Mask"
    ob = weighted("VWEditSmooth", (18, 1, 0))
    m = ob.modifiers.new("VWEdit", "VERTEX_WEIGHT_EDIT")
    m.vertex_group, m.falloff_type, m.invert_falloff, m.mask_constant, m.normalize = "A", "SMOOTH", True, 0.7, True
    ob = weighted("VWEditSphere", (18, 2, 0))
    m = ob.modifiers.new("VWEdit", "VERTEX_WEIGHT_EDIT")
    m.vertex_group, m.falloff_type, m.default_weight, m.use_add, m.normalize = "B", "ICON_SPHERECURVE", 0.3, True, True
    ob = weighted("VWMix", (18, 3, 0))
    m = ob.modifiers.new("VWMix", "VERTEX_WEIGHT_MIX")
    m.vertex_group_a, m.vertex_group_b, m.mix_set, m.mix_mode, m.default_weight_b, m.mask_constant = "A", "B", "OR", "SUB", 0.2, 0.8
    ob = weighted("VWMixAll", (18, 4, 0))
    m = ob.modifiers.new("VWMix", "VERTEX_WEIGHT_MIX")
    m.vertex_group_a, m.vertex_group_b, m.mix_set, m.mix_mode, m.default_weight_a, m.normalize, m.invert_mask_vertex_group, m.mask_vertex_group = "B", "A", "ALL", "AVG", 0.35, True, True, "Mask"
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=0.8)
    probe = bpy.data.meshes.new("ProbeMesh")
    bm.to_mesh(probe)
    bm.free()
    near = link(bpy.data.objects.new("Probe", probe))
    near.location, near.rotation_euler = (19.2, 6.3, 0.4), (0.3, 0.2, 0.1)
    ob = weighted("VWProxGeom", (18, 6, 0))
    m = ob.modifiers.new("VWProx", "VERTEX_WEIGHT_PROXIMITY")
    m.vertex_group, m.target, m.proximity_mode, m.proximity_geometry, m.min_dist, m.max_dist, m.falloff_type = "A", near, "GEOMETRY", {"EDGE", "FACE"}, 0.2, 1.6, "ICON_SPHERECURVE"
    ob = weighted("VWProxVerts", (18, 7, 0))
    m = ob.modifiers.new("VWProx", "VERTEX_WEIGHT_PROXIMITY")
    m.vertex_group, m.target, m.proximity_mode, m.proximity_geometry, m.min_dist, m.max_dist, m.falloff_type, m.mask_constant = "B", near, "GEOMETRY", {"VERTEX"}, 2.0, 0.3, "SHARP", 0.6
    ob = weighted("VWProxObject", (18, 8, 0))
    m = ob.modifiers.new("VWProx", "VERTEX_WEIGHT_PROXIMITY")
    m.vertex_group, m.target, m.proximity_mode, m.min_dist, m.max_dist = "A", empty("ProxCentre", (19, 9.5, 0.5)), "OBJECT", 0.5, 3.0

    ob = weighted("MaskGroup", (21, 0, 0))
    m = ob.modifiers.new("Mask", "MASK")
    m.vertex_group, m.threshold = "A", 0.3
    ob = weighted("MaskInvert", (21, 1, 0))
    m = ob.modifiers.new("Mask", "MASK")
    m.vertex_group, m.threshold, m.invert_vertex_group = "B", 0.2, True
    arm = bpy.data.armatures.new("MaskRigData")
    rig = link(bpy.data.objects.new("MaskRig", arm))
    rig.location = (21, 2, 0)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    for bn, x in (("A", 0), ("B", 1.5)):
        eb = arm.edit_bones.new(bn)
        eb.head, eb.tail = (x, 0, 0), (x + 1, 0, 0)
    bpy.ops.object.mode_set(mode="OBJECT")
    for pb in rig.pose.bones:
        pb.select = pb.name == "B"
    ob = weighted("MaskArmature", (21, 2, 0))
    m = ob.modifiers.new("Mask", "MASK")
    m.mode, m.armature, m.threshold = "ARMATURE", rig, 0.25

    # Data transfer from a coarser source mesh beside each target.
    src = bumpy_grid("TransferSourceMesh", 3, 2.0, 60, 0.1)
    src_ob = link(bpy.data.objects.new("TransferSource", src))
    src_ob.location = (24.05, 0.03, -0.1)
    heat = src_ob.vertex_groups.new(name="Heat")
    for v in src.vertices:
        heat.add([v.index], round((v.co.x + 1) / 2 * 0.9 + 0.05, 3), "REPLACE")
    mark_sharp(src, {(0, 1), (1, 5), (5, 6), (9, 10), (10, 14)})
    ob = link(bpy.data.objects.new("TransferWeights", bumpy_grid("TransferWeightsMesh", 5, 2.0, 61, 0.05)))
    ob.location = (24, 0, 0)
    dh = ob.vertex_groups.new(name="Heat")
    for v in ob.data.vertices:
        if v.index % 3:
            dh.add([v.index], round(0.2 + 0.6 * ((v.index * 5) % 7) / 6, 3), "REPLACE")
    m = ob.modifiers.new("DataTransfer", "DATA_TRANSFER")
    m.object, m.use_vert_data, m.data_types_verts, m.vert_mapping, m.mix_mode, m.mix_factor = src_ob, True, {"VGROUP_WEIGHTS"}, "NEAREST", "ADD", 0.5
    me = bumpy_grid("TransferSharpMesh", 5, 2.0, 62, 0.05)
    me.attributes.new("sharp_edge", "BOOLEAN", "EDGE")
    ob = link(bpy.data.objects.new("TransferSharp", me))
    ob.location = (24, 0, 0.2)
    m = ob.modifiers.new("DataTransfer", "DATA_TRANSFER")
    m.object, m.use_edge_data, m.data_types_edges, m.edge_mapping = src_ob, True, {"SHARP_EDGE"}, "NEAREST"
    twin_src = bumpy_grid("TransferTwinMesh", 3, 2.0, 63, 0.2)
    add_colors(twin_src)
    for p in twin_src.polygons:
        p.use_smooth = p.index % 2 == 0
    uv = twin_src.uv_layers[0]
    for d in uv.data:
        d.uv = (d.uv[0] * 0.5 + 0.1, d.uv[1] * 0.25 + 0.3)
    twin = link(bpy.data.objects.new("TransferTwin", twin_src))
    twin.location = (24, 3, 0)
    me = bumpy_grid("TransferTopologyMesh", 3, 2.0, 63, 0.2)
    add_colors(me)
    ob = link(bpy.data.objects.new("TransferTopology", me))
    ob.location = (24, 6, 0)
    m = ob.modifiers.new("DataTransfer", "DATA_TRANSFER")
    m.object, m.use_poly_data, m.data_types_polys, m.poly_mapping = twin, True, {"SMOOTH"}, "TOPOLOGY"
    m.use_loop_data, m.data_types_loops, m.loop_mapping = True, {"UV", "COLOR_CORNER"}, "TOPOLOGY"

    proj = bumpy_grid("ProjectMesh", 4, 2.0, 70, 0.2)
    for name, loc in (("UVProjectEmpty", (27, 0, 0)), ("UVProjectCamera", (27, 3, 0)), ("UVProjectOrtho", (27, 6, 0)), ("UVProjectMulti", (27, 9, 0))):
        ob = link(bpy.data.objects.new(name, proj.copy()))
        ob.location, ob.rotation_euler = loc, (0.1, 0, 0.2)
        m = ob.modifiers.new("UVProject", "UV_PROJECT")
        m.uv_layer = "UVMap"
        if name == "UVProjectEmpty":
            m.projectors[0].object = empty("ProjectorEmpty", (27.3, -0.2, 2), (0.2, 0.1, 0.4), (1.5, 1, 1))
        elif name in ("UVProjectCamera", "UVProjectOrtho"):
            cam = bpy.data.cameras.new(name + "Lens")
            if name == "UVProjectOrtho":
                cam.type, cam.ortho_scale = "ORTHO", 2.5
            else:
                cam.lens = 35
            co = link(bpy.data.objects.new(name + "Projector", cam))
            co.location, co.rotation_euler = (loc[0] + 0.5, loc[1] - 0.3, 3), (0.15, 0.1, 0.3)
            m.projectors[0].object = co
            m.aspect_x, m.aspect_y, m.scale_x, m.scale_y = 1.6, 1, 1.25, 0.8
        else:
            m.projector_count = 2
            m.projectors[0].object = empty("ProjectorTop", (27, 9, 3), (0.1, 0, 0))
            m.projectors[1].object = empty("ProjectorSide", (30, 9, 0.5), (0, math.radians(80), 0))

    # Cameras fitted to the image's height or width, with their lenses shifted.
    for name, loc, kind, fit, aspect in (("UVProjectShift", (27, 12, 0), "PERSP", "VERTICAL", (1, 1.6)), ("UVProjectOrthoFit", (27, 15, 0), "ORTHO", "HORIZONTAL", (1, 1.4))):
        ob = link(bpy.data.objects.new(name, proj.copy()))
        ob.location, ob.rotation_euler = loc, (0.1, 0, 0.2)
        m = ob.modifiers.new("UVProject", "UV_PROJECT")
        m.uv_layer = "UVMap"
        cam = bpy.data.cameras.new(name + "Lens")
        cam.type, cam.sensor_fit, cam.lens, cam.ortho_scale = kind, fit, 40, 2.8
        cam.shift_x, cam.shift_y = 0.1, -0.07
        co = link(bpy.data.objects.new(name + "Projector", cam))
        co.location, co.rotation_euler = (loc[0] + 0.4, loc[1] - 0.2, 3), (0.1, -0.05, 0.2)
        m.projectors[0].object = co
        m.aspect_x, m.aspect_y, m.scale_x, m.scale_y = aspect[0], aspect[1], 1.2, 0.9

    wm = bumpy_grid("WarpMesh", 3, 2.0, 80, 0.1)
    ob = link(bpy.data.objects.new("UVWarpBasic", wm))
    ob.location = (30, 0, 0)
    ramp_group(ob, "Side", 0, -1, 1)
    m = ob.modifiers.new("UVWarp", "UV_WARP")
    m.center, m.offset, m.scale, m.rotation, m.vertex_group = (0.3, 0.4), (0.1, -0.2), (1.5, 0.7), 0.5, "Side"
    ob = link(bpy.data.objects.new("UVWarpObjects", wm.copy()))
    ob.location = (30, 3, 0)
    m = ob.modifiers.new("UVWarp", "UV_WARP")
    m.object_from = empty("WarpUVFrom", (30.5, 3.2, 0.3), (0.1, 0.2, 0.3), (1.2, 0.9, 1.1))
    m.object_to = empty("WarpUVTo", (30.1, 2.7, 0.6), (0.3, -0.1, 0.5), (0.8, 1.3, 1))
    m.center, m.offset, m.scale, m.rotation, m.axis_u, m.axis_v = (0.6, 0.2), (0.05, 0.1), (1.1, 0.9), 0.3, "Y", "Z"
    arm = bpy.data.armatures.new("WarpRigData")
    rig = link(bpy.data.objects.new("WarpRig", arm))
    rig.location = (30, 6, 0)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    eb = arm.edit_bones.new("Handle")
    eb.head, eb.tail = (0, 0, 0), (0, 0, 1)
    bpy.ops.object.mode_set(mode="OBJECT")
    pb = rig.pose.bones["Handle"]
    pb.location, pb.rotation_mode, pb.rotation_euler = (0.2, 0.1, 0), "XYZ", (0.3, 0.1, 0.5)
    ob = link(bpy.data.objects.new("UVWarpBone", wm.copy()))
    ob.location = (30, 6, 0)
    m = ob.modifiers.new("UVWarp", "UV_WARP")
    m.object_from, m.bone_from, m.object_to = rig, "Handle", empty("WarpBoneTo", (30.2, 6.1, 0.4))

    # Quads Blender splits on either diagonal when it draws them: convex and bent ones on 0-2, those folded at corner 1 or 3 on 1-3.
    qs = bpy.data.meshes.new("QuadSplitMesh")
    qs.from_pydata([(0, 0, 0), (1, 0, 0.3), (1, 1, 0), (0, 1, 0.2), (2, 0, 0), (2.6, 0.4, 0), (3, 0, 0), (3, 1, 0), (4, 0, 0), (5, 0, 0), (5, 1, 0), (4.7, 0.3, 0), (6.7, 0.6, 0), (7, 0, 0), (7, 1, 0), (6, 1, 0), (8, 0, 0), (9, 0, 0), (8.3, 0.3, 0), (8, 1, 0)], [], [(0, 1, 2, 3), (4, 5, 6, 7), (8, 9, 10, 11), (12, 13, 14, 15), (16, 17, 18, 19)])
    add_colors(qs)
    link(bpy.data.objects.new("QuadSplit", qs)).location = (33, 0, 0)

    # A weight curve that extends its end slopes, its points short of 0 and 1 so the extension moves the weights.
    ob = weighted("VWEditCurveExtend", (18, 5, 0))
    m = ob.modifiers.new("VWEdit", "VERTEX_WEIGHT_EDIT")
    m.vertex_group, m.falloff_type = "A", "CURVE"
    cm = m.map_curve
    cm.extend = "EXTRAPOLATED"
    cm.curves[0].points[0].location, cm.curves[0].points[1].location = (0.2, 0.1), (0.7, 0.9)
    cm.update()


def attr_truth(ob):
    # The mesh Blender evaluates for ob, as evaluated_truth records it, and every corner's position with its first colour attribute's colour.
    out = evaluated_truth(ob)
    deps = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    cols = [a for a in me.color_attributes]
    if cols:
        a = cols[0]
        r = lambda v: [round(x, 4) + 0.0 for x in v]
        rows = []
        for li, loop in enumerate(me.loops):
            c = a.data[li].color if a.domain == "CORNER" else a.data[loop.vertex_index].color
            rows.append(r(me.vertices[loop.vertex_index].co) + r(c))
        out["colors"] = sorted(rows)
    ev.to_mesh_clear()
    return out


def quad_split_truth(ob):
    # The corners of the triangles Blender draws each face of ob's own mesh with.
    me = ob.data
    me.calc_loop_triangles()
    return [list(t.loops) for t in me.loop_triangles]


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


# The frames every F-curve of the fcurve fixture is evaluated at: before, between and after its keys, on and off whole frames.
FCURVE_FRAMES = [round(-3 + 0.2 * i, 6) for i in range(81)]
EASINGS = ("SINE", "QUAD", "CUBIC", "QUART", "QUINT", "EXPO", "CIRC", "BACK", "BOUNCE", "ELASTIC")
EASE_MODES = ("AUTO", "EASE_IN", "EASE_OUT", "EASE_IN_OUT")


def fcurve_new(ob, path):
    # An F-curve of ob's action animating path; a layered action (4.4 and later) keeps it in the channel bag of ob's slot.
    act = ob.animation_data.action
    if V >= (4, 4, 0):
        from bpy_extras import anim_utils
        return anim_utils.action_ensure_channelbag_for_slot(act, ob.animation_data.action_slot).fcurves.new(path)
    return act.fcurves.new(path)


def keyed_curve(ob, name, keys, extrapolation="CONSTANT", handles="AUTO_CLAMPED"):
    # A curve on ob's custom property name through keys, each (frame, value) or (frame, value, settings): interpolation ip, easing, back, amplitude, period, and free handles hl and hr as points.
    ob[name] = 0.0
    fc = fcurve_new(ob, '["%s"]' % name)
    for k in keys:
        kp = fc.keyframe_points.insert(k[0], k[1])
        kp.handle_left_type = kp.handle_right_type = handles
        o = k[2] if len(k) > 2 else {}
        kp.interpolation = o.get("ip", "BEZIER")
        kp.easing = o.get("ease", "AUTO")
        for attr in ("back", "amplitude", "period"):
            if attr in o:
                setattr(kp, attr, o[attr])
    fc.extrapolation = extrapolation
    fc.update()
    # Free handles are placed after the curve is sorted and its automatic handles worked out, exactly where the case puts them.
    for kp, k in zip(fc.keyframe_points, keys):
        o = k[2] if len(k) > 2 else {}
        if "hl" in o or "hr" in o:
            kp.handle_left_type = kp.handle_right_type = "FREE"
            if "hl" in o:
                kp.handle_left = o["hl"]
            if "hr" in o:
                kp.handle_right = o["hr"]
    return fc


def build_fcurve():
    # One empty whose custom properties are keyed through every interpolation, easing, extrapolation and handle shape, and a few curves baked to samples or holding discrete values; golden.json records what Blender evaluates each at.
    ob = link(bpy.data.objects.new("Curves", None))
    ob.animation_data_create()
    act = bpy.data.actions.new("Curves")
    ob.animation_data.action = act
    if V >= (4, 4, 0) and ob.animation_data.action_slot is None:
        ob.animation_data.action_slot = act.slots.new("OBJECT", "Curves")
    # Every easing and mode over a rise, a fall and a flat stretch.
    for ip in EASINGS:
        for ease in EASE_MODES:
            o = {"ip": ip, "ease": ease}
            keyed_curve(ob, "ease_%s_%s" % (ip, ease), ((0, 1, o), (5, 4, o), (8, -2, o), (10, -2, o)))
    # Back's overshoot, and Elastic's amplitude below and above the change and its period.
    for back in (0.0, 0.5, 3.0):
        for ease in EASE_MODES[1:]:
            o = {"ip": "BACK", "ease": ease, "back": back}
            keyed_curve(ob, "back_%g_%s" % (back, ease), ((0, 1, o), (6, 4, o), (10, 0, o)))
    for amp in (0.0, 1.0, 6.0):
        for period in (0.0, 1.5, 4.1, 9.0):
            for ease in EASE_MODES[1:]:
                o = {"ip": "ELASTIC", "ease": ease, "amplitude": amp, "period": period}
                keyed_curve(ob, "elastic_%g_%g_%s" % (amp, period, ease), ((0, 1, o), (6, 4, o), (10, 0, o)))
    # Bezier segments: automatic handles of each kind, and free handles that reach past the next key, point back in time, stand upright or nearly step.
    pts = ((0, 0), (2, 3), (3.5, 1), (6, 1.5), (7, -2), (10, 2))
    for handles in ("AUTO_CLAMPED", "AUTO", "VECTOR", "ALIGNED"):
        keyed_curve(ob, "bezier_%s" % handles, pts, handles=handles)
    free = {
        "overlong_right": ({"hr": (12, 5)}, {"hl": (6, 4)}),
        "overlong_left": ({"hr": (2, 0)}, {"hl": (-4, -3)}),
        "overlong_both": ({"hr": (10, 6)}, {"hl": (-2, -3)}),
        "crossing": ({"hr": (6, 5)}, {"hl": (2, -1)}),
        "backward": ({"hr": (-2, 3)}, {"hl": (10, 1)}),
        "upright": ({"hr": (0, 4)}, {"hl": (8, -2)}),
        "step": ({"hr": (7.5, 0)}, {"hl": (0.5, 4)}),
        "backward_long": ({"hr": (-12, 3)}, {"hl": (20, 1)}),
        "flat": ({"hr": (0, 0)}, {"hl": (8, 4)}),
    }
    for name, (a, b) in free.items():
        keyed_curve(ob, "free_%s" % name, ((0, 0, a), (8, 4, b)))
    keyed_curve(ob, "close_keys", ((0, 0), (0.05, 3), (0.1, 1), (10, 2)))
    # Two keys on one frame, which inserting would merge: the second is keyed a frame later and moved back.
    fc = keyed_curve(ob, "same_frame", ((2, 0, {"ip": "LINEAR"}), (5, 3, {"ip": "LINEAR"}), (6, 7, {"ip": "LINEAR"}), (9, 1, {"ip": "LINEAR"})))
    fc.keyframe_points[2].co.x = 5
    # Extrapolation past each end, for each pairing of the end segments' interpolations, with free end handles that slope.
    ends = ("CONSTANT", "LINEAR", "BEZIER", "SINE")
    for a in ends:
        for b in ends:
            for c in ends:
                # The end handles, the end segments and the handles on the far side of each end key all slope differently.
                keys = ((1, 2, {"ip": a, "hl": (0, 0.5), "hr": (2, 3)}), (5, 7, {"ip": b}), (9, 3, {"ip": c, "hl": (8, 4.5), "hr": (10, 1)}))
                keyed_curve(ob, "extend_%s_%s_%s" % (a, b, c), keys, extrapolation="LINEAR")
        keyed_curve(ob, "hold_%s" % a, ((1, 2, {"ip": a, "hl": (0, 1), "hr": (2, 3.5)}), (9, 3, {"ip": a, "hl": (8, 4.5), "hr": (10, 1)})))
    for ip in ("CONSTANT", "LINEAR", "BEZIER"):
        keyed_curve(ob, "single_%s" % ip, ((4, 2, {"ip": ip, "hl": (3, 1), "hr": (5, 4)}),), extrapolation="LINEAR")
    keyed_curve(ob, "single_auto", ((4, 2),), extrapolation="LINEAR")
    keyed_curve(ob, "extend_upright", ((1, 2, {"hl": (1, 0), "hr": (1, 3)}), (9, 3, {"hl": (9, 4), "hr": (9, 1)})), extrapolation="LINEAR")
    keyed_curve(ob, "extend_auto", pts, extrapolation="LINEAR")
    keyed_curve(ob, "extend_auto_linear", tuple((f, v, {"ip": "LINEAR"}) for f, v in pts), extrapolation="LINEAR")
    # Curves baked to one sample a frame.
    for extrapolation in ("CONSTANT", "LINEAR"):
        fc = keyed_curve(ob, "sampled_%s" % extrapolation, pts, extrapolation=extrapolation)
        fc.convert_to_samples(0, 10)
    fc = keyed_curve(ob, "sampled_part", pts, extrapolation="LINEAR")
    fc.convert_to_samples(2, 7)
    # Properties that hold only whole values: a boolean, an enum and an integer.
    for frame, hide in ((0, False), (4, True), (8, False)):
        ob.hide_render = hide
        ob.keyframe_insert("hide_render", frame=frame)
    for frame, mode in ((0, "XYZ"), (3, "ZXY"), (7, "QUATERNION")):
        ob.rotation_mode = mode
        ob.keyframe_insert("rotation_mode", frame=frame)
    for frame, count in ((0, 0), (6, 10), (9, 3)):
        ob["count"] = count
        ob.keyframe_insert('["count"]', frame=frame)
    ob.hide_render = False
    ob.rotation_mode = "XYZ"


def fcurve_truth():
    ob = bpy.data.objects["Curves"]
    act = ob.animation_data.action
    if V >= (4, 4, 0):
        from bpy_extras import anim_utils
        fcurves = anim_utils.action_get_channelbag_for_slot(act, ob.animation_data.action_slot).fcurves
    else:
        fcurves = act.fcurves
    K = bpy.types.Keyframe.bl_rna.properties
    return {
        "blender": bpy.app.version_string,
        "interpolation": {e.identifier: e.value for e in K["interpolation"].enum_items},
        "easing": {e.identifier: e.value for e in K["easing"].enum_items},
        "frames": FCURVE_FRAMES,
        "curves": {fc.data_path: [round(fc.evaluate(f), 6) for f in FCURVE_FRAMES] for fc in fcurves},
    }


# The frames the fmod fixture is evaluated at, far enough past the keys for cycles to repeat twice each way.
FMOD_FRAMES = [round(-12 + 0.4 * i, 6) for i in range(81)]


def build_fmod():
    # One empty whose custom properties are keyed by one curve and shaped by F-curve modifiers: each kind with its settings, their frame range, blending and influence, muted ones and short stacks; golden.json records what Blender evaluates each curve at.
    ob = link(bpy.data.objects.new("Modded", None))
    ob.animation_data_create()
    act = bpy.data.actions.new("Modded")
    ob.animation_data.action = act
    if V >= (4, 4, 0) and ob.animation_data.action_slot is None:
        ob.animation_data.action_slot = act.slots.new("OBJECT", "Modded")
    base = ((0, 0), (3, 2.5), (5, 1), (8, 2))

    def curve(name, mods, keys=base):
        # mods lists (type, settings) pairs, applied in order; envelope settings may hold points as (frame, min, max).
        fc = keyed_curve(ob, name, keys)
        for kind, settings in mods:
            m = fc.modifiers.new(kind)
            for attr, value in settings.items():
                if attr == "points":
                    for frame, lo, hi in value:
                        pt = m.control_points.add(frame)
                        pt.min, pt.max = lo, hi
                elif attr == "coefficients":
                    for i, c in enumerate(value):
                        m.coefficients[i] = c
                else:
                    setattr(m, attr, value)
        return fc

    curve("gen_expanded", [("GENERATOR", {"poly_order": 2, "coefficients": (1, 0.5, -0.1)})])
    curve("gen_expanded_add", [("GENERATOR", {"use_additive": True, "poly_order": 3, "coefficients": (0, 0.2, 0, 0.01)})])
    curve("gen_factorised", [("GENERATOR", {"mode": "POLYNOMIAL_FACTORISED", "poly_order": 2, "coefficients": (1, 2, 0.5, -1)})])
    curve("gen_factorised_add", [("GENERATOR", {"mode": "POLYNOMIAL_FACTORISED", "use_additive": True, "poly_order": 1, "coefficients": (0.3, -0.5)})])
    curve("gen_alone", [("GENERATOR", {"poly_order": 1, "coefficients": (2, -0.25)})], keys=())
    for fn in ("SIN", "COS", "TAN", "SQRT", "LN", "SINC"):
        # The tangent is kept clear of its poles, where single precision decides the value.
        curve("fn_" + fn, [("FNGENERATOR", {"function_type": fn, "amplitude": 1.5, "phase_multiplier": 0.05 if fn == "TAN" else 0.7, "phase_offset": 0.3, "value_offset": 0.2})])
    curve("fn_SIN_add", [("FNGENERATOR", {"function_type": "SIN", "use_additive": True, "amplitude": 0.5, "phase_multiplier": 2, "phase_offset": -1})])
    curve("env_points", [("ENVELOPE", {"reference_value": 1, "default_min": -1, "default_max": 1, "points": ((0, -2, 2), (6, -0.5, 3))})])
    curve("env_one_point", [("ENVELOPE", {"reference_value": 0.5, "default_min": 0, "default_max": 2, "points": ((4, -1, 1),)})])
    curve("env_none", [("ENVELOPE", {"reference_value": 1, "default_min": -1, "default_max": 1})])
    for before, after, nb, na in (("REPEAT", "REPEAT", 0, 0), ("REPEAT_OFFSET", "REPEAT_OFFSET", 0, 0), ("MIRROR", "MIRROR", 0, 0), ("NONE", "REPEAT", 0, 0), ("REPEAT_OFFSET", "NONE", 0, 0), ("REPEAT_OFFSET", "MIRROR", 1, 2), ("MIRROR", "REPEAT", 2, 1)):
        curve("cycles_%s_%s_%d_%d" % (before, after, nb, na), [("CYCLES", {"mode_before": before, "mode_after": after, "cycles_before": nb, "cycles_after": na})])
    curve("limits_x", [("LIMITS", {"use_min_x": True, "min_x": 2, "use_max_x": True, "max_x": 6})])
    curve("limits_y", [("LIMITS", {"use_min_y": True, "min_y": 0.5, "use_max_y": True, "max_y": 1.5})])
    curve("limits_min", [("LIMITS", {"use_min_x": True, "min_x": 4, "use_min_y": True, "min_y": 1.2})])
    curve("stepped", [("STEPPED", {"frame_step": 2})])
    curve("stepped_offset", [("STEPPED", {"frame_step": 1.5, "frame_offset": 0.5})])
    curve("stepped_range", [("STEPPED", {"frame_step": 2, "use_frame_start": True, "frame_start": 2, "use_frame_end": True, "frame_end": 6})])
    # Settings every modifier shares: a frame range blended in and out, influence and muting.
    gen = {"use_additive": True, "poly_order": 0, "coefficients": (3,)}
    curve("range", [("GENERATOR", dict(gen, use_restricted_range=True, frame_start=2, frame_end=6))])
    curve("range_blend", [("GENERATOR", dict(gen, use_restricted_range=True, frame_start=1, frame_end=7, blend_in=2, blend_out=1.5))])
    curve("influence", [("GENERATOR", dict(gen, use_influence=True, influence=0.4))])
    curve("influence_range", [("FNGENERATOR", {"function_type": "SIN", "use_influence": True, "influence": 0.5, "use_restricted_range": True, "frame_start": 0, "frame_end": 8, "blend_in": 3})])
    curve("muted", [("GENERATOR", dict(gen, mute=True))])
    curve("cycles_range", [("CYCLES", {"use_restricted_range": True, "frame_start": -4, "frame_end": 12})])
    curve("stepped_influence", [("STEPPED", {"frame_step": 2, "use_influence": True, "influence": 0.5})])
    curve("limits_influence", [("LIMITS", {"use_max_y": True, "max_y": 1, "use_influence": True, "influence": 0.5})])
    # Stacks, applied top first: cycles then an offset, a generator clamped, stepped cycles and a function over an envelope.
    curve("stack_cycles_gen", [("CYCLES", {}), ("GENERATOR", {"use_additive": True, "poly_order": 1, "coefficients": (0, 0.1)})])
    curve("stack_gen_limits", [("GENERATOR", {"use_additive": True, "poly_order": 1, "coefficients": (0, 0.3)}), ("LIMITS", {"use_max_y": True, "max_y": 3})])
    curve("stack_cycles_stepped", [("CYCLES", {}), ("STEPPED", {"frame_step": 1.5})])
    curve("stack_stepped_limits", [("STEPPED", {"frame_step": 2}), ("LIMITS", {"use_min_x": True, "min_x": 3})])
    curve("stack_env_fn", [("ENVELOPE", {"reference_value": 1, "default_min": -1, "default_max": 1, "points": ((2, -0.5, 0.5),)}), ("FNGENERATOR", {"function_type": "COS", "use_additive": True, "amplitude": 0.3})])
    # Noise in each blend mode, over the current noise (Perlin fBM with lacunarity and roughness) and the legacy one, alone, ranged and after a stepped modifier.
    if V >= (4, 2, 0):
        curve("noise_default", [("NOISE", {})])
        curve("noise_fbm", [("NOISE", {"scale": 3, "strength": 0.8, "phase": 4.3, "offset": -2, "depth": 3, "lacunarity": 2.7, "roughness": 0.35})])
        curve("noise_add", [("NOISE", {"blend_type": "ADD", "scale": 0.6, "strength": 0.5, "phase": 0.3})])
        curve("noise_subtract", [("NOISE", {"blend_type": "SUBTRACT", "scale": 1.7, "strength": 1.2, "depth": 1})])
        curve("noise_multiply", [("NOISE", {"blend_type": "MULTIPLY", "scale": 2.2, "strength": 1.5, "offset": 3.5})])
        curve("noise_range", [("NOISE", {"strength": 2, "use_restricted_range": True, "frame_start": -2, "frame_end": 9, "blend_in": 2, "blend_out": 3, "use_influence": True, "influence": 0.6})])
        curve("noise_legacy", [("NOISE", {"use_legacy_noise": True, "scale": 2.5, "strength": 1.5, "phase": 2.2, "offset": 1.5, "depth": 2})])
        curve("noise_legacy_add", [("NOISE", {"use_legacy_noise": True, "blend_type": "ADD", "scale": 0.7, "depth": 1})])
        curve("noise_legacy_subtract", [("NOISE", {"use_legacy_noise": True, "blend_type": "SUBTRACT", "strength": 0.6})])
        curve("noise_legacy_multiply", [("NOISE", {"use_legacy_noise": True, "blend_type": "MULTIPLY", "scale": 1.3, "phase": 3})])
        curve("stack_stepped_noise", [("STEPPED", {"frame_step": 2}), ("NOISE", {"scale": 1.5})])


def fmod_truth():
    ob = bpy.data.objects["Modded"]
    act = ob.animation_data.action
    if V >= (4, 4, 0):
        from bpy_extras import anim_utils
        fcurves = anim_utils.action_get_channelbag_for_slot(act, ob.animation_data.action_slot).fcurves
    else:
        fcurves = act.fcurves

    def enum(struct, prop):
        return {e.identifier: e.value for e in getattr(bpy.types, struct).bl_rna.properties[prop].enum_items}

    return {
        "blender": bpy.app.version_string,
        "enums": {"type": enum("FModifier", "type"), "generator": enum("FModifierGenerator", "mode"), "function": enum("FModifierFunctionGenerator", "function_type"), "cycles": enum("FModifierCycles", "mode_before"), **({"noise": enum("FModifierNoise", "blend_type")} if V >= (4, 2, 0) else {})},
        "frames": FMOD_FRAMES,
        "curves": {fc.data_path: [round(fc.evaluate(f), 6) for f in FMOD_FRAMES] for fc in fcurves},
    }


# The frames the driver fixture is evaluated at.
DRIVER_FRAMES = (1, 3.5, 6, 8.25, 11, 14)


def build_driver():
    # Objects, bones, a camera and shape keys that keyed actions move, and an empty Driven whose custom properties drivers set from them: each driver type, the simple expressions Blender evaluates without Python and one it cannot, and every variable type in each space; golden.json records the values Blender drives at a few frames.
    sc = bpy.context.scene
    sc.frame_start, sc.frame_end = 1, 14
    sc["level"] = 0.75
    src = link(bpy.data.objects.new("Src", None))
    src.rotation_mode = "XZY"
    src["amount"] = 0.0
    for frame, loc, rot, scl, amount in ((1, (0, 1, 0), (0, 0, 0), (1, 1, 1), 0.5), (11, (4, -1, 2), (0.6, 0.3, 1.4), (2, 0.5, 1.5), 3.0)):
        src.location, src.rotation_euler, src.scale, src["amount"] = loc, rot, scl, amount
        for path in ("location", "rotation_euler", "scale", '["amount"]'):
            src.keyframe_insert(path, frame=frame)
    holder = link(bpy.data.objects.new("Holder", None))
    holder.location = (1, 2, 0)
    holder.rotation_euler = (0, 0, 0.5)
    holder.scale = (2, 2, 2)
    child = link(bpy.data.objects.new("Child", None))
    child.parent = holder
    child.matrix_parent_inverse = Matrix.Translation((0.5, 0, 0))
    for frame, x in ((1, 0.0), (11, 3.0)):
        child.location = (x, 1, 0.5)
        child.keyframe_insert("location", frame=frame)
    child.rotation_euler = (0.3, 0, 0)
    arm = bpy.data.armatures.new("RigData")
    rig = link(bpy.data.objects.new("Rig", arm))
    rig.location = (0, 0, 1)
    bpy.context.view_layer.objects.active = rig
    bpy.ops.object.mode_set(mode="EDIT")
    root = arm.edit_bones.new("root")
    root.head, root.tail = (0, 0, 0), (0, 0, 1)
    limb = arm.edit_bones.new("limb")
    limb.head, limb.tail, limb.roll = (0, 0, 1), (0.6, 0, 1.6), 0.3
    limb.parent = root
    bpy.ops.object.mode_set(mode="OBJECT")
    pr, pl = rig.pose.bones["root"], rig.pose.bones["limb"]
    pl.rotation_mode = "XYZ"
    for frame, a in ((1, 0.0), (11, 1.0)):
        pr.rotation_quaternion = (math.cos(a / 2), 0, 0, math.sin(a / 2))
        pr.location = (0, a * 0.5, 0)
        pl.rotation_euler = (a * 0.8, 0, -a * 0.4)
        pl.scale = (1 + a, 1, 1)
        pr.keyframe_insert("rotation_quaternion", frame=frame)
        pr.keyframe_insert("location", frame=frame)
        pl.keyframe_insert("rotation_euler", frame=frame)
        pl.keyframe_insert("scale", frame=frame)
    cam = link(bpy.data.objects.new("Cam", bpy.data.cameras.new("CamData")))
    sc.camera = cam
    for frame, x in ((1, -2.0), (11, 2.0)):
        cam.location = (x, -5, 1)
        cam.keyframe_insert("location", frame=frame)
    cam.data.lens = 40
    blob = link(bpy.data.objects.new("Blob", box_mesh("BlobMesh")))
    blob.shape_key_add(name="Basis")
    smile = blob.shape_key_add(name="Smile", from_mix=False)
    for frame, v in ((1, 0.1), (11, 0.9)):
        smile.value = v
        smile.keyframe_insert("value", frame=frame)

    driven = link(bpy.data.objects.new("Driven", None))
    targets = {"Src": src, "Child": child, "Holder": holder, "Rig": rig, "Cam": cam, "CamData": cam.data, "Key": blob.data.shape_keys, "Scene": sc}

    def drive(name, kind, variables, expression=""):
        # variables lists (name, type, targets), each target a dict of DriverTarget settings with id naming one of targets.
        driven[name] = 0.0
        d = driven.driver_add('["%s"]' % name).driver
        d.type = kind
        if kind == "SCRIPTED":
            d.expression = expression
        for vname, vtype, tgts in variables:
            v = d.variables.new()
            v.name, v.type = vname, vtype
            for t, settings in zip(v.targets, tgts):
                for attr, value in settings.items():
                    if attr == "id":
                        if vtype == "SINGLE_PROP":
                            t.id_type = {"Key": "KEY", "Scene": "SCENE", "CamData": "CAMERA"}.get(value, "OBJECT")
                        t.id = targets[value]
                    else:
                        setattr(t, attr, value)
        return d

    a = ("a", "SINGLE_PROP", ({"id": "Src", "data_path": "location.x"},))
    b = ("b", "SINGLE_PROP", ({"id": "Src", "data_path": '["amount"]'},))
    for kind in ("AVERAGE", "SUM", "MIN", "MAX"):
        drive("type_" + kind, kind, (a, b))
    expressions = {
        "arith": "a + b * 2 - 1 / (b + 1)",
        "frame": "frame / 10",
        "trig": "sin(frame) * a + cos(b) - tan(0.3)",
        "ternary": "a if a > b else b",
        "minmax": "max(a, b, 0.5) - min(a, b)",
        "clamp": "clamp(a, 0, 1) + clamp(b)",
        "lerp": "lerp(a, b, 0.25) + smoothstep(0, 10, frame)",
        "consts": "pi * 2 - radians(90) + degrees(0.1) + True - False",
        "rounding": "floor(a * 3) + ceil(b) + trunc(-1.5) + round(a) + int(b) + abs(-a) + fabs(-b)",
        "logic": "(a > 1 and b < 2) + (not a > 1 or b > 2) * 2",
        "compare": "(a == b) + (a != b) * 2 + (a <= b) * 4 + (a >= b) * 8 + (a < b) * 16",
        "inverse": "atan2(a, b) + asin(0.5) + acos(b / 4) + atan(a)",
        "powers": "exp(0.1 * a) + log(b + 1) + sqrt(abs(a)) + pow(2, a) + fmod(frame, 3) + log(8, 2)",
        "nested": "-(a - b) * -2 + (a + (b * (frame - 1))) / 3",
        "python": "a ** 2",
    }
    for name, e in expressions.items():
        drive("expr_" + name, "SCRIPTED", (a, b), e)
    singles = {
        "rot": ("Src", "rotation_euler[2]"),
        "scale": ("Src", "scale.x"),
        "bone": ("Rig", 'pose.bones["root"].rotation_quaternion[3]'),
        "bone_loc": ("Rig", 'pose.bones["root"].location[1]'),
        "key": ("Key", 'key_blocks["Smile"].value'),
        "lens": ("CamData", "lens"),
        "scene": ("Scene", "frame_current"),
        "scene_prop": ("Scene", '["level"]'),
    }
    for name, (target, path) in singles.items():
        drive("single_" + name, "SUM", (("v", "SINGLE_PROP", ({"id": target, "data_path": path},)),))
    drive("single_fallback", "SUM", (("v", "SINGLE_PROP", ({"id": "Src", "data_path": '["missing"]', "use_fallback_value": True, "fallback_value": 2.5},)),))
    channels = ("LOC_X", "LOC_Y", "LOC_Z", "ROT_X", "ROT_Y", "ROT_Z", "ROT_W", "SCALE_X", "SCALE_Z", "SCALE_AVG")
    for space in ("WORLD_SPACE", "TRANSFORM_SPACE", "LOCAL_SPACE"):
        for ch in channels:
            for target, bone in (("Src", ""), ("Child", ""), ("Rig", "limb")):
                drive("tf_%s_%s_%s" % (target + (bone and "_" + bone), space, ch), "SUM", (("v", "TRANSFORMS", ({"id": target, "bone_target": bone, "transform_type": ch, "transform_space": space},)),))
    for mode in ("XYZ", "ZXY", "QUATERNION", "SWING_TWIST_Y"):
        for ch in ("ROT_X", "ROT_Y", "ROT_W"):
            drive("rotmode_%s_%s" % (mode, ch), "SUM", (("v", "TRANSFORMS", ({"id": "Src", "transform_type": ch, "rotation_mode": mode},)),))
    drive("rotdiff", "SUM", (("v", "ROTATION_DIFF", ({"id": "Src"}, {"id": "Child"})),))
    drive("rotdiff_bones", "SUM", (("v", "ROTATION_DIFF", ({"id": "Rig", "bone_target": "root"}, {"id": "Rig", "bone_target": "limb"})),))
    for space in ("WORLD_SPACE", "TRANSFORM_SPACE", "LOCAL_SPACE"):
        drive("distance_" + space, "SUM", (("v", "LOC_DIFF", ({"id": "Src", "transform_space": space}, {"id": "Child", "transform_space": space})),))
        drive("distance_bones_" + space, "SUM", (("v", "LOC_DIFF", ({"id": "Rig", "bone_target": "limb", "transform_space": space}, {"id": "Cam", "transform_space": space})),))
    drive("context_camera", "SUM", (("v", "CONTEXT_PROP", ({"context_property": "ACTIVE_SCENE", "data_path": "camera.location.x"},)),))
    drive("context_scene", "SUM", (("v", "CONTEXT_PROP", ({"context_property": "ACTIVE_SCENE", "data_path": '["level"]'},)),))
    drive("context_fallback", "SUM", (("v", "CONTEXT_PROP", ({"context_property": "ACTIVE_VIEW_LAYER", "data_path": '["nothing"]', "use_fallback_value": True, "fallback_value": -1.5},)),))
    # The active view layer is the scene's first in a file saved without windows, as this one is; the driver_<suffix>_window file shows Back.
    sc.view_layers[0]["depth"] = 1.5
    sc.view_layers.new("Back")["depth"] = 4.0
    drive("context_view_layer", "SUM", (("v", "CONTEXT_PROP", ({"context_property": "ACTIVE_VIEW_LAYER", "data_path": '["depth"]'},)),))
    # A driver's own curve maps its value: keys, and a generator.
    driven["mapped_keys"] = 0.0
    fc = driven.driver_add('["mapped_keys"]')
    fc.driver.type = "SCRIPTED"
    fc.driver.expression = "frame"
    for m in list(fc.modifiers):
        fc.modifiers.remove(m)
    for f, v in ((0, 0), (5, 10), (12, 4)):
        fc.keyframe_points.insert(f, v).interpolation = "LINEAR"
    driven["mapped_gen"] = 0.0
    fc = driven.driver_add('["mapped_gen"]')
    fc.driver.type = "SCRIPTED"
    fc.driver.expression = "frame"
    for m in list(fc.modifiers):
        fc.modifiers.remove(m)
    gen = fc.modifiers.new("GENERATOR")
    gen.poly_order, gen.coefficients[0], gen.coefficients[1] = 1, 1, 0.5
    # Drivers on what the importer shows: an object's place and a shape key's value.
    drv = link(bpy.data.objects.new("Follower", None))
    d = drv.driver_add("location", 0).driver
    d.type = "SCRIPTED"
    d.expression = "a * 2"
    v = d.variables.new()
    v.name, v.type = "a", "TRANSFORMS"
    v.targets[0].id, v.targets[0].transform_type = src, "LOC_Y"
    kb = blob.data.shape_keys.key_blocks["Smile"]
    frown = blob.shape_key_add(name="Frown", from_mix=False)
    d = frown.driver_add("value").driver
    d.type = "SCRIPTED"
    d.expression = "1 - s"
    v = d.variables.new()
    v.name, v.type = "s", "SINGLE_PROP"
    v.targets[0].id_type, v.targets[0].id, v.targets[0].data_path = "KEY", blob.data.shape_keys, 'key_blocks["Smile"].value'
    sc.frame_set(6)


def driver_truth():
    sc = bpy.context.scene
    driven, follower, key = bpy.data.objects["Driven"], bpy.data.objects["Follower"], bpy.data.objects["Blob"].data.shape_keys
    names = sorted(k for k in driven.keys() if not k.startswith("_"))
    values = {n: [] for n in names}
    values["Follower.location[0]"], values["Frown.value"] = [], []
    for f in DRIVER_FRAMES:
        whole = math.floor(f)
        sc.frame_set(whole, subframe=f - whole)
        for n in names:
            values[n].append(round(driven[n], 6))
        values["Follower.location[0]"].append(round(follower.location[0], 6))
        values["Frown.value"].append(round(key.key_blocks["Frown"].value, 6))
    sc.frame_set(6)

    def enum(struct, prop):
        return {e.identifier: e.value for e in getattr(bpy.types, struct).bl_rna.properties[prop].enum_items}

    drivers = {fc.data_path: fc.driver for fc in driven.animation_data.drivers}
    return {
        "blender": bpy.app.version_string,
        "enums": {"driver": enum("Driver", "type"), "variable": enum("DriverVariable", "type"), "channel": enum("DriverTarget", "transform_type"), "rotation": enum("DriverTarget", "rotation_mode"), "space": enum("DriverTarget", "transform_space"), "context": enum("DriverTarget", "context_property")},
        "frames": list(DRIVER_FRAMES),
        "values": values,
        "simple": {p.strip('["]'): d.is_simple_expression for p, d in drivers.items() if d.type == "SCRIPTED"},
    }


# The frames the nla fixture is evaluated at.
NLA_FRAMES = [i * 0.5 for i in range(-4, 81)]


def build_nla():
    # Objects whose custom property v is played only through NLA strips of Ramp, an action whose value is the action frame, so what Blender evaluates names the strip that plays and the frame it plays: strips with gaps between them in each extend mode, tracks that overlap, muted and solo tracks and strips, and a strip that repeats, scales and reverses.
    ramp = bpy.data.actions.new("Ramp")
    holder = link(bpy.data.objects.new("RampHolder", None))
    holder["v"] = 0.0
    holder.animation_data_create()
    holder.animation_data.action = ramp
    if V >= (4, 4, 0) and holder.animation_data.action_slot is None:
        holder.animation_data.action_slot = ramp.slots.new("OBJECT", "Ramp")
    keyed = fcurve_new(holder, '["v"]')
    for f in (1, 41):
        keyed.keyframe_points.insert(f, f).interpolation = "LINEAR"
    keyed.extrapolation = "LINEAR"
    holder.animation_data.action = None
    bpy.data.objects.remove(holder)

    def nla_object(name, tracks, solo=None, use_nla=True):
        # tracks lists each track bottom first as (muted, strips), each strip (start, action start, action end, extend, settings).
        ob = link(bpy.data.objects.new("N_" + name, None))
        ob["v"] = 0.0
        ob.animation_data_create()
        made = []
        for muted, strips in tracks:
            track = ob.animation_data.nla_tracks.new()
            for i, (start, a0, a1, extend, *rest) in enumerate(strips):
                strip = track.strips.new("%s_%d" % (name, i), start, ramp)
                if hasattr(strip, "action_slot") and ramp.slots:
                    strip.action_slot = ramp.slots[0]
                strip.action_frame_start, strip.action_frame_end = a0, a1
                strip.frame_end = start + (a1 - a0)
                for attr, value in (rest[0] if rest else {}).items():
                    setattr(strip, attr, value)
                strip.extrapolation = extend
            track.mute = muted
            made.append(track)
        if solo is not None:
            made[solo].is_solo = True
        ob.animation_data.use_nla = use_nla
        return ob

    for a in ("HOLD", "HOLD_FORWARD", "NOTHING"):
        nla_object("one_" + a, [(False, [(10, 1, 11, a)])])
        for b in ("HOLD", "HOLD_FORWARD", "NOTHING"):
            nla_object("gap_%s_%s" % (a, b), [(False, [(4, 1, 6, a), (15, 11, 16, b)])])
    nla_object("three", [(False, [(2, 1, 4, "HOLD"), (8, 5, 8, "NOTHING"), (14, 9, 12, "HOLD_FORWARD"), (24, 13, 16, "NOTHING")])])
    nla_object("touching", [(False, [(2, 1, 6, "HOLD"), (7, 11, 16, "HOLD_FORWARD")])])
    nla_object("overlap", [(False, [(1, 1, 11, "HOLD")]), (False, [(6, 21, 31, "HOLD_FORWARD")])])
    nla_object("overlap_nothing", [(False, [(1, 1, 11, "HOLD")]), (False, [(6, 21, 31, "NOTHING")])])
    nla_object("muted_track", [(False, [(1, 1, 11, "HOLD")]), (True, [(6, 21, 31, "HOLD")])])
    nla_object("muted_strip", [(False, [(2, 1, 6, "HOLD"), (8, 11, 14, "HOLD_FORWARD", {"mute": True}), (16, 21, 26, "NOTHING")])])
    nla_object("solo", [(False, [(1, 1, 11, "HOLD")]), (False, [(6, 21, 31, "HOLD")]), (False, [(10, 31, 36, "NOTHING")])], solo=1)
    nla_object("nla_off", [(False, [(1, 1, 11, "HOLD")])], use_nla=False)
    nla_object("repeat", [(False, [(3, 1, 6, "HOLD", {"repeat": 2.5})])])
    nla_object("repeat_whole", [(False, [(3, 1, 6, "HOLD", {"repeat": 2.0})])])
    nla_object("repeat_scale_reverse", [(False, [(3, 1, 6, "HOLD", {"scale": 1.5, "repeat": 2.0, "use_reverse": True})])])
    nla_object("scale", [(False, [(3, 1, 6, "HOLD", {"scale": 2.0})])])
    nla_object("reverse", [(False, [(3, 1, 11, "HOLD", {"use_reverse": True})])])


def nla_truth():
    sc = bpy.context.scene
    obs = sorted((ob for ob in sc.objects if ob.name.startswith("N_")), key=lambda o: o.name)
    out = {ob.name: [] for ob in obs}
    for f in NLA_FRAMES:
        # A value no strip plays shows up as the sentinel written before the frame is evaluated.
        for ob in obs:
            ob["v"] = -100.0
        whole = math.floor(f)
        sc.frame_set(whole, subframe=f - whole)
        for ob in obs:
            out[ob.name].append(round(ob["v"], 6))
    S = bpy.types.NlaStrip.bl_rna.properties
    return {"blender": bpy.app.version_string, "extend": {e.identifier: e.value for e in S["extrapolation"].enum_items}, "frames": NLA_FRAMES, "values": out}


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
for kind, build in (("basic", build_basic), ("rigged", build_rigged), ("modifier", build_modifier), ("normals", build_normals), ("scene", build_scene), ("pose", build_pose), ("modstack", build_modstack), ("deform", build_deform), ("attrmod", build_attrmod), ("fcurve", build_fcurve), ("nla", build_nla), ("fmod", build_fmod), ("driver", build_driver)):
    if ONLY and kind not in ONLY[0]:
        continue
    reset()
    build()
    name = kind + "_" + SUFFIX
    # The deform fixture lives in testdata/deform beside make_deform2_fixtures.py's, keeping testdata's own listing short.
    path = ("deform/" if kind == "deform" else "") + name
    save(path)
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
            bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, path + ".glb"), export_format="GLB", export_apply=True)
        continue
    if kind == "attrmod":
        # The attribute modifier fixture is checked against the meshes Blender evaluates, the triangles it draws quads with, and its glTF export with modifiers applied.
        bpy.context.view_layer.update()
        golden[name] = {"blender": bpy.app.version_string, "evaluated": {ob.name: attr_truth(ob) for ob in bpy.context.scene.objects if ob.type == "MESH"}, "quadSplit": quad_split_truth(bpy.data.objects["QuadSplit"])}
        if WRITE_GLB:
            bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, name + ".glb"), export_format="GLB", export_apply=True)
        continue
    if kind == "fcurve":
        # The fcurve fixture is checked against what Blender evaluates each curve at.
        golden[name] = fcurve_truth()
        continue
    if kind == "nla":
        # The nla fixture is checked against what Blender evaluates each object's NLA to.
        golden[name] = nla_truth()
        continue
    if kind == "driver":
        # The driver fixture is checked against the values Blender's drivers set.
        golden[name] = driver_truth()
        # Saved whole with its window showing the Back view layer, whose properties the context drivers then read, as Blender evaluates the file it loads; in deform/, which keeps testdata's own listing within 50 entries.
        bpy.context.window_manager.windows[0].view_layer = bpy.context.scene.view_layers["Back"]
        window = save("deform/" + name + "_window", compress=True)
        bpy.ops.wm.open_mainfile(filepath=window)
        deps = bpy.context.evaluated_depsgraph_get()
        golden[name]["window"] = {"viewLayer": bpy.context.view_layer.name, "context_view_layer": round(bpy.data.objects["Driven"].evaluated_get(deps)["context_view_layer"], 6)}
        continue
    if kind == "fmod":
        # The fmod fixture is checked against what Blender evaluates each modified curve at.
        golden[name] = fmod_truth()
        continue
    golden[name] = truth()
    if WRITE_GLB and kind in ("basic", "rigged"):
        bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, name + ".glb"), export_format="GLB", export_apply=False)
with open(golden_path, "w") as f:
    json.dump(golden, f, indent=1, sort_keys=True)
    f.write("\n")

# Builds the .blend fixtures under testdata/ and their golden.json with the Blender that runs it, so they can be made again:
#
#   timeout 120 Blender -b --factory-startup --python make_fixtures.py -- <testdata dir> <suffix> [glb] [only=<scene>,...]
#
# <suffix> names the Blender the files come from (b293, b42, b52); "glb" also writes Blender's own glTF export of each file beside it, for the cross-check test, and only= remakes just the scenes it names (basic, rigged, modifier, normals). Every file is written uncompressed, and the basic scene also with the compression that Blender version writes (gzip before 3.0, zstd after).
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
for kind, build in (("basic", build_basic), ("rigged", build_rigged), ("modifier", build_modifier), ("normals", build_normals)):
    if ONLY and kind not in ONLY[0]:
        continue
    reset()
    build()
    name = kind + "_" + SUFFIX
    save(name)
    if kind == "basic":
        save(name + "_compressed", compress=True)
    golden[name] = truth()
    if WRITE_GLB and kind in ("basic", "rigged"):
        bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, name + ".glb"), export_format="GLB", export_apply=False)
with open(golden_path, "w") as f:
    json.dump(golden, f, indent=1, sort_keys=True)
    f.write("\n")

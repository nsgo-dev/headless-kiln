"""Helpers for modelling with headless Blender 5.x: build, check, preview, skin, animate, bake and export. Import it from a script run by `blender -P script.py`; every function works without a window. Blender axes: Z up, a model faces -Y, 1 unit is 1 m."""

import math
import os
import shutil
import subprocess
import tempfile

import bmesh
import bpy
import numpy as np
from mathutils import Matrix, Quaternion, Vector
from mathutils.bvhtree import BVHTree
from mathutils.kdtree import KDTree

# ---- scene, objects, materials ----


def reset():
    """Empty the file: no default cube, camera, light or leftover data."""
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.scene.render.fps = 24


def rgb(c):
    """'#rrggbb' in sRGB, or a linear (r, g, b), as the linear RGBA that sockets take."""
    if isinstance(c, str):
        v = [int(c.lstrip("#")[i : i + 2], 16) / 255 for i in (0, 2, 4)]
        c = [x / 12.92 if x <= 0.04045 else ((x + 0.055) / 1.055) ** 2.4 for x in v]
    return (*c[:3], 1.0)


def mat(name, color="#808080", metallic=0.0, roughness=0.6, emission=None, strength=1.0, alpha=1.0, transmission=0.0, ior=1.5, double_sided=False):
    """A Principled material that glTF carries as it is."""
    m = bpy.data.materials.new(name)
    m.use_backface_culling = not double_sided
    b = m.node_tree.nodes["Principled BSDF"].inputs
    b["Base Color"].default_value = rgb(color)
    b["Metallic"].default_value = metallic
    b["Roughness"].default_value = roughness
    b["IOR"].default_value = ior
    b["Alpha"].default_value = alpha
    b["Transmission Weight"].default_value = transmission
    if emission:
        b["Emission Color"].default_value = rgb(emission)
        b["Emission Strength"].default_value = strength
    m.diffuse_color = (*rgb(color)[:3], alpha)
    if alpha < 1:
        m.surface_render_method = "BLENDED"
    return m


def vertex_mat(name, roughness=0.7, metallic=0.0):
    """A material coloured by the mesh's vertex colours, which vertex_colors writes and glTF carries: moss, dirt, gradients and patches without UVs or textures."""
    m = mat(name, roughness=roughness, metallic=metallic)
    node = m.node_tree.nodes.new("ShaderNodeVertexColor")
    node.layer_name = "Color"
    m.node_tree.links.new(node.outputs["Color"], m.node_tree.nodes["Principled BSDF"].inputs["Base Color"])
    return m


def vertex_colors(ob, color):
    """Colour every vertex by color(position, normal), which returns '#rrggbb' or a linear (r, g, b)."""
    apply_all(ob)
    me = ob.data
    layer = me.color_attributes.get("Color") or me.color_attributes.new("Color", "FLOAT_COLOR", "POINT")
    layer.data.foreach_set("color", [x for v in me.vertices for x in rgb(color(v.co, v.normal))])
    me.color_attributes.active_color = layer
    return ob


def obj(name, bm_or_mesh, material=None, loc=(0, 0, 0), rot=(0, 0, 0), bevel=0.0, segments=2, smooth=35):
    """Link a mesh (a bmesh is freed) as an object; rot in degrees, bevel in metres, smooth the angle in degrees under which edges shade smooth (None for flat). The transform is baked into the mesh."""
    me = bm_or_mesh
    if isinstance(me, bmesh.types.BMesh):
        me = bpy.data.meshes.new(name)
        bm_or_mesh.to_mesh(me)
        bm_or_mesh.free()
    me.transform(Matrix.Translation(loc) @ Matrix.Rotation(math.radians(rot[2]), 4, "Z") @ Matrix.Rotation(math.radians(rot[1]), 4, "Y") @ Matrix.Rotation(math.radians(rot[0]), 4, "X"))
    ob = bpy.data.objects.new(name, me)
    bpy.context.scene.collection.objects.link(ob)
    if not me.uv_layers:
        box_uv(ob)
    if material:
        me.materials.append(material)
    if bevel:
        mod = ob.modifiers.new("bevel", "BEVEL")
        mod.width, mod.segments, mod.limit_method, mod.angle_limit = bevel, segments, "ANGLE", math.radians(40)
        mod.harden_normals = True
    if smooth is not None:
        me.polygons.foreach_set("use_smooth", [True] * len(me.polygons))
        me.set_sharp_from_angle(angle=math.radians(smooth))
    return ob


def box_uv(ob, metres=1.0):
    """Box-projected UVs, one texture tile per given metres: right for tileable textures; use unwrap for baking."""
    me = ob.data
    uv = me.uv_layers.active or me.uv_layers.new(name="UVMap")
    for p in me.polygons:
        a = max(range(3), key=lambda i: abs(p.normal[i]))
        for li in p.loop_indices:
            c = me.vertices[me.loops[li].vertex_index].co
            uv.data[li].uv = (c[1 if a == 0 else 0] / metres, c[1 if a == 2 else 2] / metres)


def box(name, size, material=None, **kw):
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=1.0, matrix=Matrix.Diagonal((*size, 1)))
    return obj(name, bm, material, **kw)


def cyl(name, r, h, material=None, r2=None, seg=48, **kw):
    """A cylinder, cone or frustum along Z, centred on its origin."""
    bm = bmesh.new()
    bmesh.ops.create_cone(bm, cap_ends=True, segments=seg, radius1=r, radius2=r if r2 is None else r2, depth=h)
    return obj(name, bm, material, **kw)


def ball(name, r, material=None, scale=(1, 1, 1), seg=32, **kw):
    bm = bmesh.new()
    bmesh.ops.create_uvsphere(bm, u_segments=seg, v_segments=seg // 2, radius=r, matrix=Matrix.Diagonal((*scale, 1)))
    return obj(name, bm, material, **kw)


def lathe(name, profile, material=None, seg=64, **kw):
    """Revolve [(radius, z), ...] around Z. Start and end at radius 0, or repeat the first point last for a ring, to get a closed solid."""
    ring = profile[0] == profile[-1]
    pts = profile[:-1] if ring else profile
    bm = bmesh.new()
    rows = []
    for r, z in pts:
        rows.append([bm.verts.new((0, 0, z))] if r < 1e-7 else [bm.verts.new((r * math.cos(2 * math.pi * i / seg), r * math.sin(2 * math.pi * i / seg), z)) for i in range(seg)])
    for a, b in zip(rows, rows[1:] + ([rows[0]] if ring else [])):
        for i in range(seg):
            j = (i + 1) % seg
            quad = dict.fromkeys([a[i % len(a)], a[j % len(a)], b[j % len(b)], b[i % len(b)]])
            if len(quad) > 2:
                bm.faces.new(quad)
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    return obj(name, bm, material, **kw)


def prism(name, outline, depth, material=None, holes=(), **kw):
    """Extrude a 2D outline [(x, y), ...], with round holes [(x, y, r), ...], by depth along +Z into a watertight solid. The boolean-free way to plates, brackets and gears."""
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions, cu.fill_mode, cu.extrude = "2D", "BOTH", depth / 2
    loops = [outline] + [[(x + r * math.cos(2 * math.pi * i / 48), y + r * math.sin(2 * math.pi * i / 48)) for i in range(48)] for x, y, r in holes]
    for loop in loops:
        sp = cu.splines.new("POLY")
        sp.points.add(len(loop) - 1)
        for p, (x, y) in zip(sp.points, loop):
            p.co = (x, y, 0, 1)
        sp.use_cyclic_u = True
    tmp = bpy.data.objects.new(name, cu)
    bpy.context.scene.collection.objects.link(tmp)
    bpy.context.view_layer.update()
    bm = bmesh.new()
    bm.from_mesh(tmp.to_mesh())
    bpy.data.objects.remove(tmp)
    bpy.data.curves.remove(cu)
    bmesh.ops.translate(bm, vec=(0, 0, depth / 2), verts=bm.verts)
    bmesh.ops.remove_doubles(bm, verts=bm.verts, dist=1e-6)
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    return obj(name, bm, material, **kw)


def tube(name, points, r, material=None, seg=12, closed=False, smooth_path=True, **kw):
    """A capped tube through 3D points; r is a radius, or one radius per point for limbs, horns and tails."""
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions, cu.bevel_depth, cu.bevel_resolution, cu.use_fill_caps = "3D", 1.0, max(1, seg // 4 - 1), True
    cu.resolution_u = 8
    sp = cu.splines.new("NURBS" if smooth_path else "POLY")
    sp.points.add(len(points) - 1)
    radii = r if isinstance(r, (list, tuple)) else [r] * len(points)
    for p, co, rad in zip(sp.points, points, radii):
        p.co, p.radius = (*co, 1), rad
    sp.use_cyclic_u, sp.use_endpoint_u, sp.order_u = closed, True, min(4, len(points))
    tmp = bpy.data.objects.new(name, cu)
    bpy.context.scene.collection.objects.link(tmp)
    bpy.context.view_layer.update()
    bm = bmesh.new()
    bm.from_mesh(tmp.to_mesh())
    bpy.data.objects.remove(tmp)
    bpy.data.curves.remove(cu)
    bmesh.ops.remove_doubles(bm, verts=bm.verts, dist=1e-6)
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    return obj(name, bm, material, **kw)


def apply_all(ob):
    """Bake an object's modifiers and transform into its mesh; an armature modifier stays."""
    keep = [(m.object, m.name) for m in ob.modifiers if m.type == "ARMATURE"]
    for m in list(ob.modifiers):
        if m.type == "ARMATURE":
            ob.modifiers.remove(m)
    bpy.context.view_layer.update()
    me = bpy.data.meshes.new_from_object(ob.evaluated_get(bpy.context.evaluated_depsgraph_get()), preserve_all_data_layers=True, depsgraph=bpy.context.evaluated_depsgraph_get())
    ob.modifiers.clear()
    me.transform(ob.matrix_world)
    old, ob.data = ob.data, me
    me.name = old.name
    ob.matrix_world = Matrix()
    for arm, name in keep:
        ob.modifiers.new(name, "ARMATURE").object = arm
    return ob


def join(name, objs):
    """Apply every object and join them into one mesh, keeping materials and vertex groups."""
    for o in objs:
        apply_all(o)
    with bpy.context.temp_override(active_object=objs[0], object=objs[0], selected_editable_objects=objs, selected_objects=objs):
        bpy.ops.object.join()
    objs[0].name = objs[0].data.name = name
    return objs[0]


def boolean(ob, cutters, op="DIFFERENCE", solver="EXACT"):
    """Cut (or UNION, INTERSECT) with other closed objects, which are deleted, and weld the result."""
    for c in cutters if isinstance(cutters, (list, tuple)) else [cutters]:
        m = ob.modifiers.new("bool", "BOOLEAN")
        m.object, m.operation, m.solver = c, op, solver
        apply_all(ob)
        bpy.data.objects.remove(c)
    bm = bmesh.new()
    bm.from_mesh(ob.data)
    bmesh.ops.remove_doubles(bm, verts=bm.verts, dist=1e-6)
    bmesh.ops.dissolve_degenerate(bm, edges=bm.edges, dist=1e-6)
    bm.to_mesh(ob.data)
    bm.free()
    ob.data.set_sharp_from_angle(angle=math.radians(35))
    return ob


def remesh(ob, voxel, smooth=4, tris=None):
    """Fuse overlapping closed shells into one organic watertight skin, then optionally decimate it to tris. Material slots are carried over from the nearest original face."""
    apply_all(ob)
    src = BVHTree.FromPolygons([v.co.copy() for v in ob.data.vertices], [tuple(p.vertices) for p in ob.data.polygons])
    slots = [p.material_index for p in ob.data.polygons]
    mats = list(ob.data.materials)
    ob.modifiers.new("remesh", "REMESH").voxel_size = voxel
    if smooth:
        m = ob.modifiers.new("smooth", "SMOOTH")
        m.factor, m.iterations = 0.5, smooth
    apply_all(ob)
    if tris and triangles(ob) > tris:
        ob.modifiers.new("decimate", "DECIMATE").ratio = tris / triangles(ob)
        apply_all(ob)
    ob.data.materials.clear()
    for m in mats:
        ob.data.materials.append(m)
    for p in ob.data.polygons:
        p.use_smooth = True
        p.material_index = slots[src.find_nearest(p.center)[2]]
    box_uv(ob)
    return ob


def decimate(ob, tris):
    """Reduce to at most tris triangles. Welding first closes the seams that a glTF import splits, which would otherwise crack open."""
    repair(ob, holes=False, debris=False)
    for _ in range(3):
        have = triangles(ob)
        if have <= tris:
            break
        ob.modifiers.new("decimate", "DECIMATE").ratio = tris / have * 0.995
        apply_all(ob)
    return ob


def repair(ob, weld=1e-4, holes=True, debris=True):
    """Weld vertices closer than weld metres, drop degenerate faces and loose bits, keep only the largest shell (debris), fill holes and turn every face outward. For a rough scan raise weld to about a third of its edge length; if check still finds open edges, remesh rebuilds the surface."""
    apply_all(ob)
    bm = bmesh.new()
    bm.from_mesh(ob.data)
    bmesh.ops.remove_doubles(bm, verts=bm.verts, dist=weld)
    bmesh.ops.dissolve_degenerate(bm, edges=bm.edges, dist=weld / 10)
    bmesh.ops.delete(bm, geom=[v for v in bm.verts if not v.link_faces], context="VERTS")
    if debris:
        left, shells = set(bm.verts), []
        while left:
            stack, shell = [left.pop()], []
            while stack:
                v = stack.pop()
                shell.append(v)
                for e in v.link_edges:
                    o = e.other_vert(v)
                    if o in left:
                        left.remove(o)
                        stack.append(o)
            shells.append(shell)
        shells.sort(key=len, reverse=True)
        bmesh.ops.delete(bm, geom=[v for sh in shells[1:] for v in sh], context="VERTS")
    for _ in range(4 if holes else 0):
        crowded = {f for e in bm.edges if len(e.link_faces) > 2 for f in e.link_faces}
        bmesh.ops.delete(bm, geom=list(crowded), context="FACES")
        bmesh.ops.delete(bm, geom=[v for v in bm.verts if not v.link_faces], context="VERTS")
        bmesh.ops.holes_fill(bm, edges=[e for e in bm.edges if e.is_boundary], sides=0)
        bmesh.ops.triangulate(bm, faces=[f for f in bm.faces if len(f.verts) > 4])
        if all(e.is_manifold for e in bm.edges):
            break
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    bm.to_mesh(ob.data)
    bm.free()
    return ob


# ---- check ----


def meshes():
    return [o for o in bpy.context.scene.objects if o.type == "MESH" and not o.hide_render]


def triangles(ob):
    ev = ob.evaluated_get(bpy.context.evaluated_depsgraph_get())
    return sum(len(p.vertices) - 2 for p in ev.data.polygons)


def bounds(objs=None):
    bpy.context.view_layer.update()
    dg = bpy.context.evaluated_depsgraph_get()
    lo, hi = np.full(3, np.inf), np.full(3, -np.inf)
    for o in objs or meshes():
        ev = o.evaluated_get(dg)
        co = np.empty(len(ev.data.vertices) * 3, np.float32)
        ev.data.vertices.foreach_get("co", co)
        if len(co):
            w = np.array(ev.matrix_world)
            p = co.reshape(-1, 3) @ w[:3, :3].T + w[:3, 3]
            lo, hi = np.minimum(lo, p.min(0)), np.maximum(hi, p.max(0))
    return lo, hi


def check(objs=None):
    """Print size, triangles and every problem that an engine would show; returns the list of problems."""
    objs, bad, total = objs or meshes(), [], 0
    dg = bpy.context.evaluated_depsgraph_get()
    for o in objs:
        ev = o.evaluated_get(dg)
        bm = bmesh.new()
        bm.from_mesh(ev.data)
        bmesh.ops.remove_doubles(bm, verts=bm.verts, dist=1e-6)
        tris = sum(len(f.verts) - 2 for f in bm.faces)
        total += tris
        open_edges = sum(e.is_boundary or not e.is_manifold for e in bm.edges)
        notes = []
        if open_edges:
            notes.append("%d open or non-manifold edges" % open_edges)
        elif bm.calc_volume(signed=True) < 0:
            notes.append("inside out")
        flipped = sum(e.is_manifold and not e.is_contiguous for e in bm.edges)
        if flipped:
            notes.append("%d edges with inconsistent normals" % flipped)
        zero = sum(f.calc_area() < 1e-12 for f in bm.faces)
        if zero:
            notes.append("%d zero-area faces" % zero)
        loose = sum(not v.link_faces for v in bm.verts)
        if loose:
            notes.append("%d loose vertices" % loose)
        if not o.data.materials or None in list(o.data.materials):
            notes.append("no material")
        if (o.matrix_world.to_scale() - Vector((1, 1, 1))).length > 1e-4:
            notes.append("unapplied scale")
        arm = next((m.object for m in o.modifiers if m.type == "ARMATURE"), None)
        if arm:
            names = {b.name for b in arm.data.bones if b.use_deform}
            idx = {g.index for g in o.vertex_groups if g.name in names}
            weak = sum(not 0.99 < sum(g.weight for g in v.groups if g.group in idx) < 1.01 for v in o.data.vertices)
            if weak:
                notes.append("%d vertices whose bone weights do not sum to 1" % weak)
        bm.free()
        print("  %-24s %6d tris  %s" % (o.name, tris, "; ".join(notes) or "ok"))
        bad += ["%s: %s" % (o.name, n) for n in notes]
    lo, hi = bounds(objs)
    print("CHECK size x=%.3f y=%.3f z=%.3f m, lowest z=%.3f, %d objects, %d tris, %d materials, %d problems" % (*(hi - lo), lo[2], len(objs), total, len({m for o in objs for m in o.data.materials}), len(bad)))
    return bad


# ---- look ----

VIEWS = {"front": (0, -1, 0), "right": (1, 0, 0), "back": (0, 1, 0), "left": (-1, 0, 0), "top": (0, -0.001, 1), "iso": (-0.75, -1, 0.6), "iso_back": (0.75, 1, 0.6), "low": (-0.5, -1, -0.5)}


def studio(engine="BLENDER_EEVEE", samples=16):
    """Neutral lights, a bright sky for metals to reflect, and true colours instead of AgX."""
    sc = bpy.context.scene
    sc.render.engine = engine
    sc.view_settings.view_transform = "Standard"
    sc.render.image_settings.file_format = "PNG"
    if engine == "BLENDER_EEVEE":
        sc.eevee.taa_render_samples = samples
    elif engine == "CYCLES":
        sc.cycles.samples, sc.cycles.use_denoising = samples, True
    elif engine == "BLENDER_WORKBENCH":
        sh = sc.display.shading
        sh.light, sh.color_type, sh.show_cavity, sh.show_shadows = "STUDIO", "MATERIAL", True, False
    if "bk_key" in bpy.data.objects:
        return
    w = sc.world or bpy.data.worlds.new("bk_world")
    sc.world = w
    nt = w.node_tree
    nt.nodes.clear()
    out, bg, ramp, sep, geo = (nt.nodes.new(t) for t in ("ShaderNodeOutputWorld", "ShaderNodeBackground", "ShaderNodeValToRGB", "ShaderNodeSeparateXYZ", "ShaderNodeTexCoord"))
    ramp.color_ramp.elements[0].color, ramp.color_ramp.elements[1].color = (0.22, 0.22, 0.23, 1), (1, 1, 1, 1)
    ramp.color_ramp.elements[0].position, ramp.color_ramp.elements[1].position = 0.4, 0.75
    half = nt.nodes.new("ShaderNodeMapRange")
    half.inputs["From Min"].default_value = -1
    nt.links.new(geo.outputs["Generated"], sep.inputs[0])
    nt.links.new(sep.outputs["Z"], half.inputs["Value"])
    nt.links.new(half.outputs[0], ramp.inputs[0])
    nt.links.new(ramp.outputs[0], bg.inputs[0])
    plain, mix, path = nt.nodes.new("ShaderNodeBackground"), nt.nodes.new("ShaderNodeMixShader"), nt.nodes.new("ShaderNodeLightPath")
    plain.inputs["Color"].default_value = (0.32, 0.33, 0.35, 1)
    for a, b in ((path.outputs["Is Camera Ray"], mix.inputs[0]), (bg.outputs[0], mix.inputs[1]), (plain.outputs[0], mix.inputs[2]), (mix.outputs[0], out.inputs[0])):
        nt.links.new(a, b)
    for name, direction, energy in (("bk_key", (-0.6, -0.8, 1), 2.5), ("bk_rim", (0.7, 0.9, 0.7), 1.5)):
        li = bpy.data.lights.new(name, "SUN")
        li.energy, li.angle = energy, 0.15
        ob = bpy.data.objects.new(name, li)
        ob.rotation_mode = "QUATERNION"
        ob.rotation_quaternion = Vector(direction).to_track_quat("Z", "Y")
        sc.collection.objects.link(ob)


def camera(view="iso", objs=None, box=None, ortho=True, margin=1.08):
    """Aim the scene camera from a named view or a direction so the objects (or a (lo, hi) box) fill the frame."""
    sc = bpy.context.scene
    lo, hi = box or bounds(objs)
    cam = bpy.data.objects.get("bk_cam")
    if not cam:
        cam = bpy.data.objects.new("bk_cam", bpy.data.cameras.new("bk_cam"))
        sc.collection.objects.link(cam)
    d = Vector(VIEWS.get(view, view)).normalized()
    q = d.to_track_quat("Z", "Y")
    c = Vector((lo + hi) / 2)
    corners = [q.inverted() @ (Vector((x, y, z)) - c) for x in (lo[0], hi[0]) for y in (lo[1], hi[1]) for z in (lo[2], hi[2])]
    aspect = sc.render.resolution_x / sc.render.resolution_y
    half_h = max(max(abs(p.y) for p in corners), max(abs(p.x) for p in corners) / aspect) * margin
    size = float(np.linalg.norm(hi - lo)) or 1.0
    cam.data.type = "ORTHO" if ortho else "PERSP"
    cam.data.sensor_fit = "VERTICAL"
    cam.data.ortho_scale = 2 * half_h
    cam.data.angle_y = math.radians(30)
    dist = 2 * size if ortho else half_h / math.tan(math.radians(15)) + max(p.z for p in corners)
    cam.data.clip_start, cam.data.clip_end = size / 1000, dist + 4 * size
    cam.rotation_mode, cam.rotation_quaternion, cam.location = "QUATERNION", q, c + d * dist
    sc.camera = cam
    return cam


def pixels(path):
    """An image file as a float array [height][width][4], top row first, in its stored (sRGB) values."""
    im = bpy.data.images.load(os.path.abspath(path))
    im.colorspace_settings.name = "Non-Color"
    a = np.empty(im.size[0] * im.size[1] * 4, np.float32)
    im.pixels.foreach_get(a)
    a = a.reshape(im.size[1], im.size[0], 4)[::-1]
    bpy.data.images.remove(im)
    return a


def save_image(path, a):
    """Write a float array [h][w] or [h][w][3|4], top row first, 0..1 as stored, to a PNG."""
    a = np.asarray(a, np.float32)
    if a.ndim == 2:
        a = np.repeat(a[..., None], 3, 2)
    if a.shape[2] == 3:
        a = np.concatenate([a, np.ones_like(a[..., :1])], 2)
    im = bpy.data.images.new("bk_out", a.shape[1], a.shape[0], alpha=True)
    im.colorspace_settings.name = "Non-Color"
    im.pixels.foreach_set(np.clip(a[::-1], 0, 1).ravel())
    im.filepath_raw, im.file_format = os.path.abspath(path), "PNG"
    os.makedirs(os.path.dirname(os.path.abspath(path)), exist_ok=True)
    im.save()
    bpy.data.images.remove(im)


def sheet(path, shots, size=(400, 400), cols=3, transparent=False):
    """Render shots [(setup function, label), ...] and tile them, left to right then down, into one PNG."""
    sc = bpy.context.scene
    sc.render.resolution_x, sc.render.resolution_y, sc.render.resolution_percentage = *size, 100
    sc.render.film_transparent = transparent
    tmp, tiles = tempfile.mkdtemp(), []
    for i, (setup, _label) in enumerate(shots):
        setup()
        sc.render.filepath = os.path.join(tmp, "%d.png" % i)
        bpy.ops.render.render(write_still=True)
        tiles.append(pixels(sc.render.filepath))
    shutil.rmtree(tmp)
    cols = min(cols, len(tiles))
    while len(tiles) % cols:
        tiles.append(np.zeros_like(tiles[0]))
    save_image(path, np.concatenate([np.concatenate(tiles[i : i + cols], 1) for i in range(0, len(tiles), cols)], 0))
    print("SHEET", path, " | ".join(str(s[1]) for s in shots))


def preview(path="preview.png", views=("front", "right", "back", "iso", "iso_back", "top"), objs=None, size=(400, 400), engine="BLENDER_EEVEE", samples=16, cols=3):
    """One PNG with the model from several sides. objs frames on part of it; engine BLENDER_WORKBENCH is the fastest and shows form, not materials."""
    studio(engine, samples)
    box = bounds(objs)
    sheet(path, [(lambda v=v: camera(v, box=box), v) for v in views], size, cols)


def turntable(path, frames=24, size=(256, 256), fps=12, elevation=20, objs=None, engine="BLENDER_EEVEE", samples=16, transparent=False):
    """Orbit the camera once around the model into a looping GIF (needs ffmpeg on PATH)."""
    studio(engine, samples)
    sc, box, tmp = bpy.context.scene, bounds(objs), tempfile.mkdtemp()
    c, r = (box[0] + box[1]) / 2, np.hypot(*(box[1] - box[0])[:2]) / 2
    round_box = (np.array([c[0] - r, c[1] - r, box[0][2]]), np.array([c[0] + r, c[1] + r, box[1][2]]))
    sc.render.resolution_x, sc.render.resolution_y, sc.render.film_transparent = *size, transparent
    for i in range(frames):
        a = 2 * math.pi * i / frames
        camera((math.sin(a), -math.cos(a), math.tan(math.radians(elevation))), box=round_box)
        sc.render.filepath = os.path.join(tmp, "%04d.png" % i)
        bpy.ops.render.render(write_still=True)
    subprocess.run(["ffmpeg", "-y", "-loglevel", "error", "-framerate", str(fps), "-i", os.path.join(tmp, "%04d.png"), "-vf", "split[a][b];[a]palettegen[p];[b][p]paletteuse", "-loop", "0", path], check=True)
    shutil.rmtree(tmp)
    print("GIF", path, frames, "frames")


def preview_clip(path, clip, view="iso", frames=8, size=(320, 320), arm=None, engine="BLENDER_WORKBENCH", cols=4):
    """One PNG with evenly spaced frames of an action, on a fixed camera, to see motion, foot contact and tearing."""
    arm = arm or next(o for o in bpy.context.scene.objects if o.type == "ARMATURE")
    use_action(arm, clip)
    a, b = bpy.data.actions[clip].frame_range
    at = [round(a + (b - a) * i / (frames - 1)) for i in range(frames)]
    sc = bpy.context.scene
    boxes = []
    for f in at:
        sc.frame_set(f)
        boxes.append(bounds())
    box = (np.min([x[0] for x in boxes], 0), np.max([x[1] for x in boxes], 0))
    studio(engine)
    sheet(path, [(lambda f=f: (sc.frame_set(f), camera(view, box=box)), "frame %d" % f) for f in at], size, cols)
    rest_pose(arm)


# ---- rig, skin, animate ----


def armature(name, bones):
    """Build a skeleton from {bone: (head, tail, parent or None)} in world metres."""
    arm = bpy.data.objects.new(name, bpy.data.armatures.new(name))
    bpy.context.scene.collection.objects.link(arm)
    bpy.context.view_layer.objects.active = arm
    bpy.ops.object.mode_set(mode="EDIT")
    for b, (head, tail, parent) in bones.items():
        e = arm.data.edit_bones.new(b)
        e.head, e.tail = head, tail
        if parent:
            e.parent = arm.data.edit_bones[parent]
    bpy.ops.object.mode_set(mode="OBJECT")
    for p in arm.pose.bones:
        p.rotation_mode = "QUATERNION"
    return arm


def bind(ob, arm, weights):
    """Bind a mesh to an armature: weights is a list of {bone: weight} per vertex, cut to 4 bones and normalised."""
    apply_all(ob)
    ob.vertex_groups.clear()
    groups = {b.name: ob.vertex_groups.new(name=b.name) for b in arm.data.bones}
    for i, w in enumerate(weights):
        top = sorted(w.items(), key=lambda kv: -kv[1])[:4]
        total = sum(v for _, v in top)
        for b, v in top:
            if v / total > 1e-3:
                groups[b].add([i], v / total, "REPLACE")
    ob.parent = arm
    for m in [m for m in ob.modifiers if m.type == "ARMATURE"]:
        ob.modifiers.remove(m)
    ob.modifiers.new("Armature", "ARMATURE").object = arm


def skin_rigid(ob, arm, bone):
    """Weight a whole object to one bone: armour, eyes, a helmet, a sword in the hand."""
    bind(ob, arm, [{bone: 1.0}] * len(apply_all(ob).data.vertices))


def skin_auto(ob, arm, voxel=None):
    """Smooth automatic weights that also work on meshes of many overlapping or open parts, where Blender's own heat weighting fails: weight a fused voxel copy, then carry the weights to the nearest vertex."""
    apply_all(ob)
    lo, hi = bounds([ob])
    proxy = ob.copy()
    proxy.data = ob.data.copy()
    proxy.modifiers.clear()
    proxy.vertex_groups.clear()
    bpy.context.scene.collection.objects.link(proxy)
    proxy.modifiers.new("r", "REMESH").voxel_size = voxel or float(max(hi - lo)) / 90
    apply_all(proxy)
    with bpy.context.temp_override(active_object=arm, object=arm, selected_editable_objects=[proxy, arm], selected_objects=[proxy, arm]):
        bpy.ops.object.parent_set(type="ARMATURE_AUTO")
    names = {g.index: g.name for g in proxy.vertex_groups}
    table = [{names[g.group]: g.weight for g in v.groups if g.weight > 1e-4} for v in proxy.data.vertices]
    tree = KDTree(len(table))
    n = 0
    for v, w in zip(proxy.data.vertices, table):
        if w:
            tree.insert(v.co, v.index)
            n += 1
    if not n:
        raise RuntimeError("no automatic weights: are the bones inside the mesh?")
    tree.balance()
    out = []
    for v in ob.data.vertices:
        acc = {}
        for _co, i, d in tree.find_n(v.co, 4):
            for b, w in table[i].items():
                acc[b] = acc.get(b, 0) + w / (d + 1e-5)
        out.append(acc)
    bpy.data.objects.remove(proxy)
    bind(ob, arm, out)


def rest_pose(arm):
    """Stop every action and clear the pose, as before making or exporting clips."""
    ad = arm.animation_data_create()
    ad.action = None
    for t in ad.nla_tracks:
        t.mute = True
    for p in arm.pose.bones:
        p.matrix_basis = Matrix()


def use_action(arm, name):
    """Play one action on an armature: scene.frame_set then poses it."""
    rest_pose(arm)
    ad = arm.animation_data
    act = bpy.data.actions[name]
    ad.action = act
    ad.action_slot = act.slots[0]
    bpy.context.view_layer.update()


def clip(arm, name, keys, loc=None, fps=24):
    """Add an action from {time in seconds: {bone: (rx, ry, rz) degrees}}, plus loc {time: {bone: (x, y, z) metres}}. Angles and offsets are about the armature's own axes at rest, whatever the bone's roll, and add to the parent's motion. For a character facing -Y: X is its left, -X degrees swing a hanging arm or thigh forward and bend an elbow, +X degrees swing it back and bend a knee or lean the torso forward. Every bone that a clip uses gets a key at each time it is named; repeat the first pose at the end for a loop."""
    rest_pose(arm)
    ad = arm.animation_data
    act = bpy.data.actions.new(name)
    act.use_fake_user = True
    ad.action = act
    last = {}
    for t in sorted(keys):
        for b, r in keys[t].items():
            p = arm.pose.bones[b]
            rest = p.bone.matrix_local.to_quaternion()
            turn = Quaternion((0, 0, 1), math.radians(r[2])) @ Quaternion((0, 1, 0), math.radians(r[1])) @ Quaternion((1, 0, 0), math.radians(r[0]))
            q = rest.inverted() @ turn @ rest
            if b in last:
                q.make_compatible(last[b])
            last[b] = q
            p.rotation_quaternion = q
            p.keyframe_insert("rotation_quaternion", frame=t * fps, group=b)
    for t in sorted(loc or {}):
        for b, v in loc[t].items():
            p = arm.pose.bones[b]
            p.location = p.bone.matrix_local.to_quaternion().inverted() @ Vector(v)
            p.keyframe_insert("location", frame=t * fps, group=b)
    track = ad.nla_tracks.new()
    track.name = name
    track.strips.new(name, 0, act)
    rest_pose(arm)
    return act


def shape_clip(ob, name, keys, fps=24):
    """Animate shape keys from {time in seconds: {key name: 0..1}}. Under the name of an armature's clip it becomes part of that clip."""
    owner = ob.data.shape_keys
    ad = owner.animation_data_create()
    ad.action = act = bpy.data.actions.new(name + "_shapes")
    for t in sorted(keys):
        for k, v in keys[t].items():
            owner.key_blocks[k].value = v
            owner.key_blocks[k].keyframe_insert("value", frame=t * fps)
    ad.action = None
    track = ad.nla_tracks.new()
    track.name = name
    # Not muted: the glTF exporter writes a muted shape key track as zeros.
    track.strips.new(name, 0, act)
    for k in owner.key_blocks:
        k.value = 0
    return act


# ---- textures ----


def tile_noise(n, freq, octaves=5, seed=0, gain=0.5):
    """Tileable fractal value noise as an n x n array in 0..1."""
    rng, out, amp, total = np.random.default_rng(seed), np.zeros((n, n)), 1.0, 0.0
    for o in range(octaves):
        f = min(freq * 2**o, n)
        g = rng.random((f, f))
        x = np.arange(n) * f / n
        i, t = x.astype(int), x % 1
        t = t * t * t * (t * (6 * t - 15) + 10)
        a, b = g[i][:, i], g[i][:, (i + 1) % f]
        c, d = g[(i + 1) % f][:, i], g[(i + 1) % f][:, (i + 1) % f]
        out += amp * ((a * (1 - t) + b * t) * (1 - t[:, None]) + (c * (1 - t) + d * t) * t[:, None])
        total += amp
        amp *= gain
    return out / total


def tile_cells(n, count, seed=0, jitter=0.8):
    """Tileable Voronoi stones on a count x count grid: (distance to the border in cells, cell id 0..count^2-1), n x n arrays."""
    rng = np.random.default_rng(seed)
    pts = (np.stack(np.meshgrid(np.arange(count), np.arange(count), indexing="ij"), -1) + 0.5 + jitter * (rng.random((count, count, 2)) - 0.5))
    y, x = np.meshgrid((np.arange(n) + 0.5) * count / n, (np.arange(n) + 0.5) * count / n, indexing="ij")
    f1, f2, cid = np.full((n, n), 9.0), np.full((n, n), 9.0), np.zeros((n, n), int)
    for dy in range(-2, 3):
        for dx in range(-2, 3):
            i, j = np.floor(y).astype(int) + dy, np.floor(x).astype(int) + dx
            p = pts[i % count, j % count]
            d = np.hypot(p[..., 0] + (i - i % count) - y, p[..., 1] + (j - j % count) - x)
            near = d < f1
            f2 = np.where(near, f1, np.minimum(f2, d))
            cid = np.where(near, (i % count) * count + j % count, cid)
            f1 = np.where(near, d, f1)
    return (f2 - f1) / 2, cid


def normal_map(height, strength=4.0):
    """An OpenGL (+Y up, as glTF wants) tangent normal map from a tileable height array."""
    n = height.shape[0]
    dx = (np.roll(height, -1, 1) - np.roll(height, 1, 1)) * n / 512 * strength
    dy = (np.roll(height, -1, 0) - np.roll(height, 1, 0)) * n / 512 * strength
    v = np.stack([-dx, dy, np.ones_like(dx)], -1)
    return v / np.linalg.norm(v, axis=-1, keepdims=True) * 0.5 + 0.5


def unwrap(ob, angle=66, margin=0.01):
    """Smart-project UVs of an applied mesh."""
    apply_all(ob)
    for o in bpy.context.view_layer.objects:
        o.select_set(o == ob)
    bpy.context.view_layer.objects.active = ob
    bpy.ops.object.mode_set(mode="EDIT")
    bpy.ops.mesh.select_all(action="SELECT")
    bpy.ops.uv.smart_project(angle_limit=math.radians(angle), island_margin=margin)
    bpy.ops.object.mode_set(mode="OBJECT")


def image_mat(name, albedo=None, rough=None, normal=None, metallic=0.0, emission=None, roughness=0.6):
    """A Principled material from PNG files, wired the way the glTF exporter reads."""
    m = mat(name, roughness=roughness, metallic=metallic)
    nt, b = m.node_tree, m.node_tree.nodes["Principled BSDF"]

    def tex(path, data):
        t = nt.nodes.new("ShaderNodeTexImage")
        t.image = bpy.data.images.load(os.path.abspath(path), check_existing=True)
        t.image.colorspace_settings.name = "Non-Color" if data else "sRGB"
        return t.outputs["Color"]

    if albedo:
        nt.links.new(tex(albedo, False), b.inputs["Base Color"])
    if rough:
        nt.links.new(tex(rough, True), b.inputs["Roughness"])
    if emission:
        nt.links.new(tex(emission, False), b.inputs["Emission Color"])
        b.inputs["Emission Strength"].default_value = 1
    if normal:
        nm = nt.nodes.new("ShaderNodeNormalMap")
        nt.links.new(tex(normal, True), nm.inputs["Color"])
        nt.links.new(nm.outputs[0], b.inputs["Normal"])
    return m


def bake(ob, prefix, size=1024, maps=("DIFFUSE", "ROUGHNESS", "NORMAL"), source=None, samples=8, margin=8):
    """Bake an unwrapped object's procedural materials (glTF drops node noise) to PNGs and give it one image material. With source, a high-poly object's detail lands on ob. METALLIC is not a Cycles bake: keep metal parts a separate object."""
    sc = bpy.context.scene
    sc.render.engine, sc.cycles.samples = "CYCLES", samples
    sc.render.bake.use_pass_direct = sc.render.bake.use_pass_indirect = False
    sc.render.bake.use_pass_color = True
    mats = [s.material for s in ob.material_slots if s.material] or [mat("bake")]
    if not ob.material_slots:
        ob.data.materials.append(mats[0])
    for o in bpy.context.view_layer.objects:
        o.select_set(o in (ob, source))
    bpy.context.view_layer.objects.active = ob
    lo, hi = bounds([ob])
    files = {}
    for kind in maps:
        im = bpy.data.images.new("bake_" + kind, size, size)
        im.colorspace_settings.name = "sRGB" if kind in ("DIFFUSE", "EMIT") else "Non-Color"
        nodes = []
        for m in set(mats):
            n = m.node_tree.nodes.new("ShaderNodeTexImage")
            n.image = im
            m.node_tree.nodes.active = n
            nodes.append((m, n))
        bpy.ops.object.bake(type=kind, margin=margin, use_selected_to_active=bool(source), cage_extrusion=float(max(hi - lo)) * 0.02 if source else 0.0)
        for m, n in nodes:
            m.node_tree.nodes.remove(n)
        files[kind] = "%s_%s.png" % (prefix, kind.lower())
        im.filepath_raw, im.file_format = os.path.abspath(files[kind]), "PNG"
        im.save()
    ob.data.materials.clear()
    ob.data.materials.append(image_mat(prefix, files.get("DIFFUSE"), files.get("ROUGHNESS"), files.get("NORMAL"), emission=files.get("EMIT")))
    for p in ob.data.polygons:
        p.material_index = 0
    return files


# ---- export ----


def export_glb(path, objs=None):
    """Write a .glb: metres, Y up, facing +Z, modifiers applied, each clip a named animation, without preview lights and cameras."""
    # Objects linked since the last update are not in view_layer.objects yet, and would be left out.
    bpy.context.view_layer.update()
    keep = set(objs or [o for o in bpy.context.scene.objects if o.type in ("MESH", "ARMATURE", "EMPTY")])
    for o in list(keep):
        if o.parent:
            keep.add(o.parent)
    for o in bpy.context.view_layer.objects:
        o.select_set(o in keep)
    for o in keep:
        if o.type == "ARMATURE" and o.animation_data and o.animation_data.nla_tracks:
            rest_pose(o)
    bpy.context.scene.frame_set(0)
    bpy.ops.export_scene.gltf(filepath=os.path.abspath(path), export_format="GLB", use_selection=True, export_apply=True, export_yup=True, export_animations=True, export_animation_mode="NLA_TRACKS", export_anim_slide_to_zero=True, export_optimize_animation_size=False, export_extras=False)
    print("GLB", path, os.path.getsize(path), "bytes")


def freeze_scene():
    """Replace everything visible in an artist's scene by plain meshes as evaluated on the current frame: modifiers, geometry nodes with their instances, curves, text, metaballs, constraints and drivers. Prints what has no geometry."""
    dg = bpy.context.evaluated_depsgraph_get()
    made, seen = [], set()
    for inst in dg.object_instances:
        src = inst.object
        if src.type == "META" and src.name in seen:
            continue
        try:
            me = bpy.data.meshes.new_from_object(src, preserve_all_data_layers=True, depsgraph=dg)
        except RuntimeError:
            continue
        if not me or not me.polygons:
            continue
        me.transform(inst.matrix_world)
        if inst.matrix_world.determinant() < 0:
            me.flip_normals()
        seen.add(src.name)
        made.append((src.name, me))
    for o in list(bpy.context.scene.objects):
        if o.type not in ("LIGHT", "CAMERA") and o.name not in seen:
            print("  no geometry, kept as a node:", o.name, o.type, [m.type for m in o.modifiers])
            m = o.matrix_world.copy()
            o.parent = None
            o.constraints.clear()
            o.matrix_world = m
            continue
        bpy.data.objects.remove(o)
    out = []
    for name, me in made:
        o = bpy.data.objects.new(name, me)
        bpy.context.scene.collection.objects.link(o)
        out.append(o)
    return out


def export_step(path, ob):
    """Write one closed mesh as a STEP AP214 solid of planar faces in millimetres; Blender has no STEP exporter. Curved walls stay faceted, so give holes 48 or more sides."""
    apply_all(ob)
    bm = bmesh.new()
    bm.from_mesh(ob.data)
    bmesh.ops.remove_doubles(bm, verts=bm.verts, dist=1e-6)
    bmesh.ops.triangulate(bm, faces=[f for f in bm.faces if len(f.verts) > 4])
    assert all(e.is_contiguous for e in bm.edges), "STEP needs a watertight mesh"
    rows = []

    def add(text):
        rows.append("#%d=%s;" % (len(rows) + 1, text))
        return "#%d" % len(rows)

    def triple(kind, v):
        return add("%s('',(%s))" % (kind, ",".join("%.7f" % x if x else "0." for x in v)))

    app = add("APPLICATION_CONTEXT('automotive design')")
    add("APPLICATION_PROTOCOL_DEFINITION('international standard','automotive_design',2000,%s)" % app)
    prod = add("PRODUCT('%s','%s','',(%s))" % (ob.name, ob.name, add("PRODUCT_CONTEXT('',%s,'mechanical')" % app)))
    form = add("PRODUCT_DEFINITION_FORMATION('','',%s)" % prod)
    shape = add("PRODUCT_DEFINITION_SHAPE('','',%s)" % add("PRODUCT_DEFINITION('design','',%s,%s)" % (form, add("PRODUCT_DEFINITION_CONTEXT('part definition',%s,'design')" % app))))
    mm, rad, sr = add("(LENGTH_UNIT()NAMED_UNIT(*)SI_UNIT(.MILLI.,.METRE.))"), add("(NAMED_UNIT(*)PLANE_ANGLE_UNIT()SI_UNIT($,.RADIAN.))"), add("(NAMED_UNIT(*)SI_UNIT($,.STERADIAN.)SOLID_ANGLE_UNIT())")
    tol = add("UNCERTAINTY_MEASURE_WITH_UNIT(LENGTH_MEASURE(1.E-4),%s,'distance_accuracy_value','')" % mm)
    ctx = add("(GEOMETRIC_REPRESENTATION_CONTEXT(3)GLOBAL_UNCERTAINTY_ASSIGNED_CONTEXT((%s))GLOBAL_UNIT_ASSIGNED_CONTEXT((%s,%s,%s))REPRESENTATION_CONTEXT('',''))" % (tol, mm, rad, sr))
    pts = {v: triple("CARTESIAN_POINT", v.co * 1000) for v in bm.verts}
    vert = {v: add("VERTEX_POINT('',%s)" % p) for v, p in pts.items()}
    edge = {}
    for e in bm.edges:
        a, b = e.verts
        vec = add("VECTOR('',%s,1.)" % triple("DIRECTION", (b.co - a.co).normalized()))
        edge[e] = add("EDGE_CURVE('',%s,%s,%s,.T.)" % (vert[a], vert[b], add("LINE('',%s,%s)" % (pts[a], vec))))
    faces = []
    for f in bm.faces:
        loop = [add("ORIENTED_EDGE('',*,*,%s,%s)" % (edge[lo.edge], ".T." if lo.edge.verts[0] == lo.vert else ".F.")) for lo in f.loops]
        bound = add("FACE_OUTER_BOUND('',%s,.T.)" % add("EDGE_LOOP('',(%s))" % ",".join(loop)))
        axis = add("AXIS2_PLACEMENT_3D('',%s,%s,%s)" % (pts[f.verts[0]], triple("DIRECTION", f.normal), triple("DIRECTION", (f.verts[1].co - f.verts[0].co).normalized())))
        faces.append(add("ADVANCED_FACE('',(%s),%s,.T.)" % (bound, add("PLANE('',%s)" % axis))))
    solid = add("MANIFOLD_SOLID_BREP('%s',%s)" % (ob.name, add("CLOSED_SHELL('',(%s))" % ",".join(faces))))
    origin = add("AXIS2_PLACEMENT_3D('',%s,%s,%s)" % (triple("CARTESIAN_POINT", (0, 0, 0)), triple("DIRECTION", (0, 0, 1)), triple("DIRECTION", (1, 0, 0))))
    add("SHAPE_DEFINITION_REPRESENTATION(%s,%s)" % (shape, add("ADVANCED_BREP_SHAPE_REPRESENTATION('',(%s,%s),%s)" % (origin, solid, ctx))))
    bm.free()
    head = "ISO-10303-21;\nHEADER;\nFILE_DESCRIPTION((''),'2;1');\nFILE_NAME('%s','2026-01-01T00:00:00',(''),(''),'','','');\nFILE_SCHEMA(('AUTOMOTIVE_DESIGN { 1 0 10303 214 1 1 1 1 }'));\nENDSEC;\nDATA;\n" % os.path.basename(path)
    with open(path, "w") as f:
        f.write(head + "\n".join(rows) + "\nENDSEC;\nEND-ISO-10303-21;\n")
    print("STEP", path, len(faces), "faces")


def load(path):
    """Import a model file by its extension and return the new objects. An armature is put back into its rest pose, with each clip on an NLA track: the importers leave it posed by one of the clips, which changes every measurement."""
    before, acts = set(bpy.data.objects), set(bpy.data.actions)
    path = os.path.abspath(path)
    ext = os.path.splitext(path)[1].lower()
    if ext in (".glb", ".gltf"):
        bpy.ops.import_scene.gltf(filepath=path, disable_bone_shape=True)
    elif ext == ".blend":
        bpy.ops.wm.open_mainfile(filepath=path, load_ui=False)
        bpy.context.view_layer.update()
        return list(bpy.context.scene.objects)
    else:
        # wm.fbx_import loses the metalness of a file that Blender did not write.
        {".obj": bpy.ops.wm.obj_import, ".stl": bpy.ops.wm.stl_import, ".ply": bpy.ops.wm.ply_import, ".fbx": bpy.ops.import_scene.fbx, ".usdz": bpy.ops.wm.usd_import, ".usda": bpy.ops.wm.usd_import}[ext](filepath=path)
    new = [o for o in bpy.data.objects if o not in before]
    arms = [o for o in new if o.type == "ARMATURE" and o.animation_data]
    for a in arms:
        if not a.animation_data.nla_tracks and len(arms) == 1:
            for act in set(bpy.data.actions) - acts:
                act.use_fake_user = True
                track = a.animation_data.nla_tracks.new()
                # "rig|walk|BaseLayer" in an FBX is the clip "walk".
                track.name = [w for w in act.name.split("|") if w != "BaseLayer"][-1]
                track.strips.new(track.name, int(act.frame_range[0]), act)
        rest_pose(a)
    bpy.context.view_layer.update()
    return new

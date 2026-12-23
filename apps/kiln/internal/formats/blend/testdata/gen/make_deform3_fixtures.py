# Builds testdata/deform/deform3_<suffix>.blend, objects running the deform modifiers that keep bind data (Mesh Deform, Surface Deform and Laplacian Deform), each bound, then with its cage or target moved and reshaped, or left unbound; deform3_<suffix>.json, where Blender moves every vertex of each mesh object, in the object's own space and vertex order; and deform3_<suffix>.glb, Blender's glTF export with modifiers applied, so the evaluators and the importer can be held to Blender's.
#
#   timeout 120 Blender -b --factory-startup --python make_deform3_fixtures.py -- <testdata dir>/deform <suffix>
import bmesh
import bpy
import json
import math
import os
import random
import sys

from mathutils import Vector

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = args[0], args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
rng = random.Random(7)


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def bmesh_object(name, build):
    bm = bmesh.new()
    build(bm)
    me = bpy.data.meshes.new(name + "Mesh")
    bm.to_mesh(me)
    bm.free()
    return link(bpy.data.objects.new(name, me))


def ramp_group(ob, name, axis, lo, hi):
    # A vertex group weighing each vertex by where it lies between lo and hi along axis.
    g = ob.vertex_groups.new(name=name)
    for v in ob.data.vertices:
        w = min(max((v.co[axis] - lo) / (hi - lo), 0.0), 1.0)
        if w > 0:
            g.add([v.index], round(w, 3), "REPLACE")
    return g


def jitter(ob, amount):
    # Moves every vertex of ob's mesh by up to amount on each axis, as editing the cage or target after binding does.
    for v in ob.data.vertices:
        v.co += Vector((rng.uniform(-amount, amount), rng.uniform(-amount, amount), rng.uniform(-amount, amount)))
    ob.data.update()


def bind(ob, m, op):
    bpy.context.view_layer.update()
    for o in scene.objects:
        o.select_set(o == ob)
    bpy.context.view_layer.objects.active = ob
    with bpy.context.temp_override(object=ob, active_object=ob):
        op(modifier=m.name)
    bpy.context.view_layer.update()


def ball(name, loc, rot=(0, 0, 0), scale=(1, 1, 1)):
    ob = bmesh_object(name, lambda bm: bmesh.ops.create_uvsphere(bm, u_segments=12, v_segments=8, radius=1.0))
    ob.location, ob.rotation_euler, ob.scale = loc, rot, scale
    return ob


def build_mesh_deform():
    def cage(name, loc):
        def build(bm):
            bmesh.ops.create_cube(bm, size=3.0)
            bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=1, use_grid_fill=True)
        ob = bmesh_object(name, build)
        ob.location, ob.rotation_euler, ob.scale = loc, (0.3, 0.1, 0.2), (1.1, 0.9, 1.2)
        return ob

    def deformed_by(name, c, loc, dynamic=False):
        ob = ball(name, loc, (0, 0.4, -0.3), (1.2, 1.0, 0.8))
        m = ob.modifiers.new("MeshDeform", "MESH_DEFORM")
        # A dynamic bind keeps a grid of weights, the larger the finer, so these bind coarser to keep the fixture small.
        m.object, m.precision, m.use_dynamic_bind = c, 2 if dynamic else 4, dynamic
        return ob, m

    c = cage("MDCage", (0.5, 0.3, -0.2))
    ob, m = deformed_by("MeshDeformBound", c, (0.1, 0.2, 0))
    bind(ob, m, bpy.ops.object.meshdeform_bind)
    ob, m = deformed_by("MeshDeformGroup", c, (0.2, 0.1, 0.1))
    ramp_group(ob, "Hold", 2, -1, 1)
    bind(ob, m, bpy.ops.object.meshdeform_bind)
    m.vertex_group, m.invert_vertex_group = "Hold", True
    deformed_by("MeshDeformUnbound", c, (0, 0.3, 0.1))
    ob, m = deformed_by("MeshDeformDynamic", c, (0.1, 0, 0), dynamic=True)
    bind(ob, m, bpy.ops.object.meshdeform_bind)
    # A dynamic bind follows the modifiers before it: a displace that grows after binding pushes the ball out, some vertices past the grid's first cell centres and beyond it.
    ob = ball("MeshDeformDynamicPushed", (0.1, 0.1, 0), (0, 0.4, -0.3), (1.2, 1.0, 0.8))
    push = ob.modifiers.new("Push", "DISPLACE")
    push.strength = 0.0
    m = ob.modifiers.new("MeshDeform", "MESH_DEFORM")
    m.object, m.precision, m.use_dynamic_bind = c, 3, True
    bind(ob, m, bpy.ops.object.meshdeform_bind)
    push.strength = 3.5
    # A rod running out of the cage, whose vertices outside it at binding stay put, held by an inverted vertex group.
    def rod(bm):
        bmesh.ops.create_cone(bm, cap_ends=True, segments=8, radius1=0.5, radius2=0.5, depth=8)
        bmesh.ops.subdivide_edges(bm, edges=[e for e in bm.edges if (e.verts[0].co - e.verts[1].co).length > 4], cuts=15)
    ob = bmesh_object("MeshDeformDynamicRod", rod)
    ob.location, ob.rotation_euler = (0.2, 0.1, 0.1), (0.5, 0.2, 0.1)
    ramp_group(ob, "Hold", 2, -2, 2)
    push = ob.modifiers.new("Push", "DISPLACE")
    push.strength = 0.0
    m = ob.modifiers.new("MeshDeform", "MESH_DEFORM")
    m.object, m.precision, m.use_dynamic_bind = c, 3, True
    bind(ob, m, bpy.ops.object.meshdeform_bind)
    m.vertex_group, m.invert_vertex_group = "Hold", True
    push.strength = 0.3
    # The cage is reshaped and turned after binding; turning the cage object turns the moves its reshaping makes.
    jitter(c, 0.3)
    c.location, c.rotation_euler = (0.6, 0.2, -0.1), (0.35, 0.1, 0.25)


def surface_target(name, loc):
    # A 5x5 grid of quads with one triangulated, and the four quads around an inner vertex merged into a convex octagon.
    def build(bm):
        bmesh.ops.create_grid(bm, x_segments=5, y_segments=5, size=2.0)
        bm.faces.ensure_lookup_table()
        bmesh.ops.triangulate(bm, faces=[bm.faces[3]])
        c = min(bm.verts, key=lambda v: (v.co - Vector((0.4, 0.4, 0))).length)
        ring = [e.other_vert(c) for e in c.link_edges]
        at = c.co.copy()
        bmesh.ops.dissolve_verts(bm, verts=[c])
        for v in ring:
            v.co += (v.co - at).normalized() * 0.08
    ob = bmesh_object(name, build)
    ob.location, ob.rotation_euler = loc, (0.2, 0.1, 0)
    return ob


def build_surface_deform():
    target = surface_target("SDTarget", (0.1, -6, 0.2))

    def sheet(name, loc):
        def build(bm):
            bmesh.ops.create_grid(bm, x_segments=7, y_segments=7, size=1.5)
            for v in bm.verts:
                v.co.z += 0.2 * math.sin(2 * v.co.x)
        ob = bmesh_object(name, build)
        ob.location, ob.rotation_euler = loc, (0.1, -0.1, 0.3)
        m = ob.modifiers.new("SurfaceDeform", "SURFACE_DEFORM")
        m.target = target
        return ob, m

    ob, m = sheet("SurfaceDeformBound", (0.05, -5.9, 0.6))
    bind(ob, m, bpy.ops.object.surfacedeform_bind)
    ob, m = sheet("SurfaceDeformStrength", (-0.1, -6.1, 0.9))
    m.falloff, m.strength = 2.5, 0.6
    ramp_group(ob, "Hold", 0, -1.5, 1.5)
    bind(ob, m, bpy.ops.object.surfacedeform_bind)
    m.vertex_group, m.invert_vertex_group = "Hold", True
    ob, m = sheet("SurfaceDeformSparse", (0.2, -6, 0.4))
    ramp_group(ob, "Hold", 1, -0.5, 1.5)
    m.vertex_group, m.use_sparse_bind = "Hold", True
    bind(ob, m, bpy.ops.object.surfacedeform_bind)
    sheet("SurfaceDeformUnbound", (0, -6, 1.2))
    # The target is reshaped and moved after binding.
    jitter(target, 0.2)
    target.location = (0.2, -5.9, 0.1)


def build_laplacian_deform():
    # Closed meshes jittered off every symmetry, so that each vertex has one edge lying nearest its tangent plane: a quad bar, the same cut into triangles, and a cylinder with seven-sided caps, each held at both ends with a hook moving and turning one end.
    def bar(bm, tris):
        bmesh.ops.create_cube(bm, size=1.0)
        bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=3, use_grid_fill=True)
        for v in bm.verts:
            v.co.x *= 4
            v.co += Vector((rng.uniform(-0.04, 0.04), rng.uniform(-0.04, 0.04), rng.uniform(-0.04, 0.04)))
        if tris:
            bmesh.ops.triangulate(bm, faces=bm.faces[:])

    def cylinder(bm):
        bmesh.ops.create_cone(bm, cap_ends=True, cap_tris=False, segments=7, radius1=0.6, radius2=0.6, depth=4)
        bmesh.ops.subdivide_edges(bm, edges=[e for e in bm.edges if abs(e.verts[0].co.z - e.verts[1].co.z) > 1], cuts=6)
        for v in bm.verts:
            v.co = Vector((v.co.z, v.co.x, v.co.y))
            v.co += Vector((rng.uniform(-0.04, 0.04), rng.uniform(-0.04, 0.04), rng.uniform(-0.04, 0.04)))

    def held(name, loc, build, repeat, bound=True, invert=False):
        ob = bmesh_object(name, build)
        ob.location = loc
        g = ob.vertex_groups.new(name="Anchor")
        h = ob.vertex_groups.new(name="Handle")
        for v in ob.data.vertices:
            if (abs(v.co.x) <= 1.5) if invert else (abs(v.co.x) > 1.5):
                g.add([v.index], 1.0 if abs(v.co.x) > 1.7 or invert else 0.5, "REPLACE")
            if v.co.x > 1.5:
                h.add([v.index], 1.0, "REPLACE")
        handle = link(bpy.data.objects.new(name + "Handle", None))
        handle.location = loc
        hook = ob.modifiers.new("Hook", "HOOK")
        hook.object, hook.vertex_group = handle, "Handle"
        m = ob.modifiers.new("LaplacianDeform", "LAPLACIANDEFORM")
        m.vertex_group, m.iterations, m.invert_vertex_group = "Anchor", repeat, invert
        if bound:
            bind(ob, m, bpy.ops.object.laplaciandeform_bind)
        handle.location = (loc[0] + 0.4, loc[1] + 0.5, loc[2] + 0.6)
        handle.rotation_euler = (0.3, 0.1, 0.4)

    held("LaplacianBound", (0, -12, 0), lambda bm: bar(bm, False), 2)
    held("LaplacianOnce", (0, -14, 0), lambda bm: bar(bm, False), 0)
    held("LaplacianRepeat", (0, -16, 0), lambda bm: bar(bm, False), 6)
    held("LaplacianInvert", (0, -18, 0), lambda bm: bar(bm, False), 3, invert=True)
    held("LaplacianTris", (0, -20, 0), lambda bm: bar(bm, True), 3)
    held("LaplacianNgon", (0, -22, 0), cylinder, 3)
    held("LaplacianUnbound", (0, -24, 0), lambda bm: bar(bm, False), 2, bound=False)


def deformed(ob):
    deps = bpy.context.evaluated_depsgraph_get()
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    out = [[round(x, 6) + 0.0 for x in v.co] for v in me.vertices]
    ev.to_mesh_clear()
    return out


build_mesh_deform()
build_surface_deform()
build_laplacian_deform()
bpy.context.view_layer.update()
truth = {"blender": bpy.app.version_string, "deformed": {ob.name: deformed(ob) for ob in scene.objects if ob.type == "MESH"}}
os.makedirs(OUT, exist_ok=True)
bpy.data.libraries.write(os.path.join(OUT, "deform3_%s.blend" % SUFFIX), {scene}, path_remap="NONE", compress=False)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "deform3_%s.glb" % SUFFIX), export_format="GLB", export_apply=True)
with open(os.path.join(OUT, "deform3_%s.json" % SUFFIX), "w") as f:
    json.dump(truth, f, separators=(",", ":"))
    f.write("\n")

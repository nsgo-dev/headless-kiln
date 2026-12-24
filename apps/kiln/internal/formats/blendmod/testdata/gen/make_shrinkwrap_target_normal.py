# Builds testdata/shrinkwrap_target_normal_b52.blend, meshes running the Shrinkwrap modifier's Target Normal Project method in every wrap mode, with offsets and vertex groups, onto smooth and flat-shaded closed targets of a few shapes, moved, turned and scaled, and onto an open one; and shrinkwrap_target_normal_b52.json.gz, where Blender moves every vertex of each such mesh, in the object's own space and vertex order, and the objects whose vertices kiln must report instead.
#
#   timeout 300 Blender -b --factory-startup --python make_shrinkwrap_target_normal.py -- <blendmod testdata dir>
import bmesh
import bpy
import gzip
import json
import math
import os
import sys

from mathutils import Vector

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = os.path.abspath(sys.argv[sys.argv.index("--") + 1])
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
golden = {"deformed": {}, "reported": {}}


def link(name, me, location=(0, 0, 0), rotation=(0, 0, 0), scale=(1, 1, 1)):
    ob = bpy.data.objects.new(name, me)
    ob.location, ob.rotation_euler, ob.scale = location, rotation, scale
    scene.collection.objects.link(ob)
    return ob


def from_bmesh(name, bm, smooth=True):
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    for p in me.polygons:
        p.use_smooth = smooth
    return me


def egg(name, smooth=True):
    # A UV sphere stretched into an egg, its rings uneven, so its vertex normals vary across each face.
    bm = bmesh.new()
    bmesh.ops.create_uvsphere(bm, u_segments=14, v_segments=9, radius=1.0)
    for v in bm.verts:
        v.co = Vector((v.co.x * 1.3, v.co.y, v.co.z * (0.9 + 0.15 * v.co.z) + 0.05 * math.sin(3 * v.co.y)))
    return from_bmesh(name, bm, smooth)


def blob(name):
    # A lumpy icosphere.
    bm = bmesh.new()
    bmesh.ops.create_icosphere(bm, subdivisions=2, radius=1.0)
    for v in bm.verts:
        v.co *= 1 + 0.12 * math.sin(2.5 * v.co.x + 1) * math.cos(1.7 * v.co.y)
    return from_bmesh(name, bm)


def box(name):
    # A box of quads, flat shaded, its vertex normals pointing out of its corners.
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=2.0)
    bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=1, use_grid_fill=True)
    for v in bm.verts:
        v.co = Vector((v.co.x * 1.2, v.co.y * 0.8, v.co.z))
    return from_bmesh(name, bm, smooth=False)


def dome_mesh(name):
    # The top of a UV sphere, open at its rim.
    bm = bmesh.new()
    bmesh.ops.create_uvsphere(bm, u_segments=12, v_segments=8, radius=1.0)
    bmesh.ops.delete(bm, geom=[v for v in bm.verts if v.co.z < -0.1], context="VERTS")
    return from_bmesh(name, bm)


def grid(name, n, size, z=None):
    verts = [(size * i / n - size / 2, size * j / n - size / 2, 0.0) for j in range(n + 1) for i in range(n + 1)]
    if z:
        verts = [(x, y, z(x, y)) for x, y, _ in verts]
    faces = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(n) for i in range(n)]
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    for p in me.polygons:
        p.use_smooth = True
    return me


def cage(name, size, cuts):
    # A box cut into a grid, around or through a target.
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=1.0)
    bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=cuts, use_grid_fill=True)
    for v in bm.verts:
        v.co = Vector((v.co.x * size[0], v.co.y * size[1], v.co.z * size[2]))
    return from_bmesh(name, bm)


def ramp_group(ob, name, axis, lo, hi):
    # A vertex group weighing each vertex by where it lies between lo and hi along axis.
    g = ob.vertex_groups.new(name=name)
    for v in ob.data.vertices:
        w = min(max((v.co[axis] - lo) / (hi - lo), 0.0), 1.0)
        if w > 0:
            g.add([v.index], round(w, 3), "REPLACE")


def wrap(ob, target, mode="ON_SURFACE", offset=0.0, group=None, invert=False, reported=None):
    m = ob.modifiers.new("Shrinkwrap", "SHRINKWRAP")
    m.target, m.wrap_method, m.wrap_mode, m.offset = target, "TARGET_PROJECT", mode, offset
    if group:
        m.vertex_group, m.invert_vertex_group = group, invert
    if reported:
        golden["reported"][ob.name] = reported


egg_t = link("Egg", egg("EggMesh"), (0, 0, 0), (0.2, -0.3, 0.4))
egg_flat = link("EggFlat", egg("EggFlatMesh", smooth=False), (6, 0, 0), (0.1, 0.5, -0.2), (1, 1, 1.3))
box_t = link("Box", box("BoxMesh"), (0, 6, 0), (0.3, 0.2, 0.1))
blob_t = link("Blob", blob("BlobMesh"), (6, 6, 0), (-0.4, 0.1, 0.7), (1.3, 0.8, 1.1))
dome = link("Dome", dome_mesh("DomeMesh"), (0, -14, 0), (0.1, 0, 0.2))
ground = link("Ground", grid("GroundMesh", 10, 6.0, lambda x, y: 0.4 * math.sin(1.1 * x) * math.cos(0.8 * y)), (0, -8, 0), (0.1, -0.05, 0.3))

# Vertices outside and inside a smooth egg, wrapped onto it.
link("NormalOnSurface", cage("NormalOnSurfaceMesh", (2.9, 1.7, 1.5), 4), (0.1, 0.05, -0.07), (0.3, 0.1, -0.2))
wrap(scene.objects["NormalOnSurface"], egg_t)

# The flat-shaded egg, scaled, with an offset and a vertex group.
ob = link("NormalFlatOffset", cage("NormalFlatOffsetMesh", (2.4, 2.6, 2.0), 3), (6.05, -0.1, 0.1), (0, 0, 0.6))
ramp_group(ob, "Stick", 0, -1, 1)
wrap(ob, egg_flat, offset=0.1, group="Stick")

# A grid through a flat box, kept inside it.
ob = link("NormalInside", grid("NormalInsideMesh", 9, 3.0, lambda x, y: 0.3 * x * y), (0.1, 6.1, 0.2), (0.4, 0.2, 0))
wrap(ob, box_t, "INSIDE", 0.15)

# A grid through the lumpy, unevenly scaled blob, kept outside it, and a cage half in and half out put the offset outside its surface.
ob = link("NormalOutside", grid("NormalOutsideMesh", 9, 3.4, lambda x, y: 0.2 * x), (6.1, 5.9, 0.1), (0.2, -0.3, 0.1))
wrap(ob, blob_t, "OUTSIDE", 0.2)
ob = link("NormalOutsideSurface", cage("NormalOutsideSurfaceMesh", (1.6, 1.2, 2.4), 3), (6.3, 6.1, 0.2), (0.1, 0.2, 0.3))
wrap(ob, blob_t, "OUTSIDE_SURFACE", 0.1)

# A cage around the smooth egg lifted along the normals of the faces it lands on, with an inverted vertex group.
ob = link("NormalAbove", cage("NormalAboveMesh", (2.2, 2.0, 1.8), 3), (-0.05, 0.1, 0.05), (0.5, 0, 0.2))
ramp_group(ob, "Keep", 2, -0.9, 0.9)
wrap(ob, egg_t, "ABOVE_SURFACE", 0.25, group="Keep", invert=True)

# A cage around the flat-shaded egg, lifted along its interpolated vertex normals, where on a target with smooth faces Blender lifts along the faces' normals.
ob = link("NormalAboveFlat", cage("NormalAboveFlatMesh", (2.0, 2.2, 2.6), 3), (5.9, 0.15, -0.1), (0.1, 0.3, 0))
wrap(ob, egg_flat, "ABOVE_SURFACE", 0.2)

# A grid hovering over the middle of an open, curved ground, its vertices nearer the ground's faces than its edges.
ob = link("NormalOpen", grid("NormalOpenMesh", 6, 2.4, lambda x, y: 0.2 * x), (0.2, -7.9, 0.9), (0.1, 0.2, -0.3))
wrap(ob, ground, offset=0.05)

# A grid reaching past the ground's edge, where no target normal passes through its first vertex, and loose vertices under the dome, nearer its rim than the points across the dome its normals pass through: Blender lands both on the open edges by a rule kiln does not know.
ob = link("NormalPastEdge", grid("NormalPastEdgeMesh", 4, 3.0), (-2.8, -10.5, 0.8))
wrap(ob, ground, reported="no target normal")
me = bpy.data.meshes.new("NormalUnderDomeMesh")
me.from_pydata([(0.7, 0.1, -0.3), (0.0, 0.6, -0.35), (-0.5, -0.4, -0.25)], [], [])
ob = link("NormalUnderDome", me, (0, -14, 0), (0.1, 0, 0.2))
wrap(ob, dome, reported="open edges")

deps = bpy.context.evaluated_depsgraph_get()
for ob in scene.objects:
    if not ob.modifiers or ob.name in golden["reported"]:
        continue
    ev = ob.evaluated_get(deps)
    me = ev.to_mesh()
    golden["deformed"][ob.name] = [[round(c, 6) for c in v.co] for v in me.vertices]
    ev.to_mesh_clear()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "shrinkwrap_target_normal_b52.blend"), compress=True)
with gzip.open(os.path.join(OUT, "shrinkwrap_target_normal_b52.json.gz"), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)

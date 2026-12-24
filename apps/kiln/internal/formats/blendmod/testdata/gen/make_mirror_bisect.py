# Builds testdata/mirrorbisect_b52.blend, meshes run through Mirror modifiers that bisect, and mirrorbisect_b52.json.gz, each such mesh as Blender evaluates it: its vertex, edge and face counts, positions, faces and edges, each face's material slot and smooth shading, each edge's sharp mark, the UV map and colours of each face's corners, each vertex's colour and vertex group weights, so the Mirror modifier's bisect can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_mirror_bisect.py -- <blendmod testdata dir>
import bmesh
import bpy
import gzip
import json
import math
import os
import random
import sys

from mathutils import Matrix, Vector

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = os.path.abspath(sys.argv[sys.argv.index("--") + 1])
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
row = [0]
golden = {}


def obj(name, me, **settings):
    """An object on mesh me with a Mirror modifier of the settings given, bisecting along X and merging nothing unless they say otherwise."""
    ob = bpy.data.objects.new(name, me)
    ob.location = (row[0] * 5, 0, 0)
    row[0] += 1
    bpy.context.scene.collection.objects.link(ob)
    decorate(ob)
    md = ob.modifiers.new("Mirror", "MIRROR")
    md.use_bisect_axis = (True, False, False)
    for k, v in settings.items():
        setattr(md, k, v)
    return ob


def decorate(ob):
    """Gives object ob's mesh values that tell its elements apart: a UV map, a float colour and a byte colour on the corners, differing between the corners of a vertex, a float colour on the vertices, vertex groups Side.L and Side.R holding most vertices, material slots and smooth shading on the faces and sharp marks on the edges."""
    me = ob.data
    rnd = random.Random(ob.name)
    uv = me.uv_layers.new(name="UVMap")
    col = me.color_attributes.new("Col", "FLOAT_COLOR", "CORNER")
    bcol = me.color_attributes.new("BCol", "BYTE_COLOR", "CORNER")
    for loop in me.loops:
        uv.data[loop.index].uv = (rnd.random(), rnd.random())
        col.data[loop.index].color = (rnd.random(), rnd.random(), rnd.random(), rnd.random())
        bcol.data[loop.index].color = (rnd.random(), rnd.random(), rnd.random(), rnd.random())
    pcol = me.color_attributes.new("PCol", "FLOAT_COLOR", "POINT")
    for d in pcol.data:
        d.color = (rnd.random(), rnd.random(), rnd.random(), 1)
    for p in me.polygons:
        p.material_index = rnd.randrange(3)
        p.use_smooth = rnd.random() < 0.5
    for e in me.edges:
        e.use_edge_sharp = rnd.random() < 0.4
    left, right = ob.vertex_groups.new(name="Side.L"), ob.vertex_groups.new(name="Side.R")
    for v in me.vertices:
        if rnd.random() < 0.8:
            left.add([v.index], rnd.random(), "REPLACE")
        if rnd.random() < 0.5:
            right.add([v.index], rnd.random(), "REPLACE")


def mesh(name, verts, faces, edges=()):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, list(edges), faces)
    me.update()
    return me


def slab(name):
    """A 5 by 4 grid of quads, sheared and gently curved, from x = -1.3 to about 2.3, so the X plane cuts faces of three, four and five corners from it."""
    n, m = 5, 4
    verts = [(-1.3 + i * 0.7 + j * 0.15, j * 0.6 - 0.9, 0.2 * math.sin(i + j)) for j in range(m + 1) for i in range(n + 1)]
    faces = [(j * (n + 1) + i, j * (n + 1) + i + 1, (j + 1) * (n + 1) + i + 1, (j + 1) * (n + 1) + i) for j in range(m) for i in range(n)]
    return mesh(name, verts, faces)


def box(name):
    """A box cut into 3 by 3 quads on each side, some split into triangles and two joined into an n-gon, turned and moved so each axis plane cuts through it off centre."""
    bm = bmesh.new()
    bmesh.ops.create_cube(bm, size=2.0)
    bmesh.ops.subdivide_edges(bm, edges=bm.edges[:], cuts=2, use_grid_fill=True)
    bm.faces.ensure_lookup_table()
    bmesh.ops.triangulate(bm, faces=bm.faces[:][::7])
    bm.faces.ensure_lookup_table()
    f = bm.faces[3]
    e = next(e for e in f.edges if len(e.link_faces) == 2 and all(len(g.verts) == 4 for g in e.link_faces))
    bmesh.ops.dissolve_edges(bm, edges=[e])
    bmesh.ops.rotate(bm, verts=bm.verts, cent=(0, 0, 0), matrix=Matrix.Rotation(0.4, 3, Vector((1, 2, 3)).normalized()))
    bmesh.ops.translate(bm, verts=bm.verts, vec=(0.35, -0.25, 0.3))
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    return me


# A U-shaped n-gon whose arms cross the X plane: kept on the positive side it stays one face with two sides on the plane, flipped it becomes two.
U = [(1, 0, 0), (1, 2, 0), (-1, 2, 0), (-1, 1.5, 0), (0.5, 1.5, 0), (0.5, 0.5, 0), (-1, 0.5, 0), (-1, 0, 0)]

for name, kw in (("SlabX", {}), ("SlabXFlip", {"use_bisect_flip_axis": (True, False, False)}), ("SlabXNoMerge", {"use_mirror_merge": False})):
    obj(name, slab(name), **kw)
# The UV flips and offsets and the vertex group swap apply to the copy of the bisected mesh.
obj("SlabUV", slab("SlabUV"), use_mirror_u=True, use_mirror_v=True, mirror_offset_u=0.1, offset_u=0.25, offset_v=-0.5, use_mirror_vertex_groups=True)
obj("BoxXYZ", box("BoxXYZ"), use_axis=(True, True, True), use_bisect_axis=(True, True, True))
obj("BoxXYFlipY", box("BoxXYFlipY"), use_axis=(True, True, False), use_bisect_axis=(True, True, False), use_bisect_flip_axis=(False, True, False), use_mirror_merge=False)
obj("BoxZBisectX", box("BoxZBisectX"), use_axis=(True, False, True), use_bisect_axis=(True, False, False), use_bisect_flip_axis=(True, True, True))
# A bisect flag on an axis that does not mirror changes nothing.
obj("BoxBisectYOnly", box("BoxBisectYOnly"), use_bisect_axis=(False, True, False))
# The planes of a mirror object turned, scaled unevenly and moved, the object itself turned and scaled unevenly.
pivot = bpy.data.objects.new("Pivot", None)
bpy.context.scene.collection.objects.link(pivot)
pivot.location = (row[0] * 5 + 0.2, 0.3, -0.1)
pivot.rotation_euler = (0.3, -0.2, 0.6)
pivot.scale = (3, 0.5, 1.5)
ob = obj("BoxMirrorObject", box("BoxMirrorObject"), use_axis=(True, False, True), use_bisect_axis=(True, False, True), use_bisect_flip_axis=(True, False, False), mirror_object=pivot, bisect_threshold=0.05)
ob.rotation_euler = (0.1, 0.2, -0.3)
ob.scale = (1.2, 0.8, 1.0)
# The same with a threshold that moves vertices onto both planes: the object's uneven scale shears the mirror's frame, and the distance held to the threshold is the world-space distance from the plane times the mirror object's scale along the axis, over the square of the object's largest scale.
pivot = bpy.data.objects.new("NearPivot", None)
bpy.context.scene.collection.objects.link(pivot)
pivot.location = (row[0] * 5 + 0.2, 0.3, -0.1)
pivot.rotation_euler = (0.3, -0.2, 0.6)
pivot.scale = (3, 0.5, 1.5)
ob = obj("BoxMirrorNear", box("BoxMirrorNear"), use_axis=(True, True, False), use_bisect_axis=(True, True, False), use_bisect_flip_axis=(False, True, False), mirror_object=pivot, bisect_threshold=0.12, merge_threshold=0.01)
ob.rotation_euler = (0.1, 0.2, -0.3)
ob.scale = (1.2, 0.8, 1.0)
# Vertices moved onto the X and Y planes, merging with their images, ahead of the cuts each plane makes.
obj("BoxXYNear", box("BoxXYNear"), use_axis=(True, True, False), use_bisect_axis=(True, True, False), bisect_threshold=0.15)
obj("UShape", mesh("UShape", U, [tuple(range(8))]))
obj("UShapeFlip", mesh("UShapeFlip", U, [tuple(range(8))]), use_bisect_flip_axis=(True, False, False))
# Vertices nearer the plane than the threshold move onto it, from either side, and merge with their images; a quad whose diagonal comes to lie on the plane keeps the triangle on the kept side. With a mirror object scaled along X the threshold shrinks by that scale.
near = [(-1, 0, 0), (-0.03, 0, 0), (0.04, 0, 0), (1, 0, 0), (-1, 1, 0), (0.02, 1, 0), (-0.04, 1, 0), (1, 1, 0), (0.03, 2, 0), (0.8, 2.5, 0), (-0.02, 3, 0), (-0.7, 2.5, 0)]
obj("NearPlane", mesh("NearPlane", near, [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (8, 9, 10, 11), (5, 6, 8)]), bisect_threshold=0.05)
pivot = bpy.data.objects.new("ScaledPivot", None)
bpy.context.scene.collection.objects.link(pivot)
pivot.location = (row[0] * 5, 0, 0)
pivot.scale = (4, 1, 1)
obj("NearScaledMirror", mesh("NearScaledMirror", near, [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (8, 9, 10, 11), (5, 6, 8)]), bisect_threshold=0.035, mirror_object=pivot)
# Loose edges are cut too and loose vertices on the far side go.
obj("Loose", mesh("Loose", [(-1, 0, 0), (1, 0.2, 0), (-1, 1, 0), (-2, 2, 0), (2, 3, 0.5), (0.5, -1, 0), (1.5, -1, 0), (1, -2, 0), (-0.5, -2, 0)], [(5, 6, 7, 8)], edges=[(0, 1), (3, 4)]), use_mirror_merge=False)


dg = bpy.context.evaluated_depsgraph_get()
for ob in bpy.data.objects:
    if ob.type != "MESH":
        continue
    me = ob.evaluated_get(dg).to_mesh()
    groups = {g.index: g.name for g in ob.vertex_groups}
    golden[ob.name] = {
        "Vertices": len(me.vertices),
        "Edges": len(me.edges),
        "Faces": len(me.polygons),
        "Positions": [[round(x, 6) for x in v.co] for v in me.vertices],
        "Polygons": [list(p.vertices) for p in me.polygons],
        "EdgeVerts": [list(e.vertices) for e in me.edges],
        "Sharp": [e.use_edge_sharp for e in me.edges],
        "Materials": [p.material_index for p in me.polygons],
        "Smooth": [p.use_smooth for p in me.polygons],
        "UV": [[[round(x, 6) for x in me.uv_layers["UVMap"].data[i].uv] for i in p.loop_indices] for p in me.polygons],
        "Col": [[[round(x, 6) for x in me.attributes["Col"].data[i].color] for i in p.loop_indices] for p in me.polygons],
        "BCol": [[[round(x, 6) for x in me.attributes["BCol"].data[i].color] for i in p.loop_indices] for p in me.polygons],
        "PCol": [[round(x, 6) for x in d.color] for d in me.attributes["PCol"].data],
        "Weights": [{groups[g.group]: round(g.weight, 6) for g in v.groups} for v in me.vertices],
    }
    ob.evaluated_get(dg).to_mesh_clear()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "mirrorbisect_b52.blend"), compress=True)
with gzip.open(os.path.join(OUT, "mirrorbisect_b52.json.gz"), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)

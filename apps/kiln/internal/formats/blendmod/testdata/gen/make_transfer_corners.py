# Builds testdata/transfercorners_b52.blend, meshes that take face corner data (UV maps, corner colours and custom normals) from a source mesh through the Data Transfer modifier: across the UV islands that seams and loose parts cut a source into, by every corner mapping, and by Nearest Corner and Best Matching Face Normal from smooth, flat and placed sources; and transfercorners_b52.json.gz, the corner data Blender 5.2 gives each of them in corner order, so kiln's corner mappings can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_transfer_corners.py -- <blendmod testdata dir>
import bpy
import gzip
import json
import math
import os
import random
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


def grid(name, loc, sub, size, sub_y=None):
    bpy.ops.mesh.primitive_grid_add(x_subdivisions=sub, y_subdivisions=sub_y or sub, size=size, location=loc, calc_uvs=True)
    ob = bpy.context.active_object
    ob.name = ob.data.name = name
    return ob


def wave(x, y):
    return 0.3 * math.sin(1.7 * x + 0.4) * math.cos(1.3 * y + 0.2)


def wavy(name, loc, sub=6):
    ob = grid(name, loc, sub, 2)
    for v in ob.data.vertices:
        v.co.z = wave(v.co.x, v.co.y)
    return ob


def islands(me):
    # Each face's UV island: the faces joined across edges that are not seams.
    parent = list(range(len(me.polygons)))

    def root(f):
        while parent[f] != f:
            f = parent[f]
        return f

    faces = {}
    seams = {e.key for e in me.edges if e.use_seam}
    for p in me.polygons:
        for k in p.edge_keys:
            if k not in seams:
                if k in faces:
                    parent[root(p.index)] = root(faces[k])
                faces[k] = p.index
    return [root(f) for f in range(len(me.polygons))]


def decorate(ob, seed, by_island=False, normals=True):
    # Two UV maps and a corner colour, and custom normals, varying from corner to corner, or only from vertex to vertex within each UV island, as real UV maps do: corners of one vertex in one island that a mapping finds equally near then give the same data, so the data shows only the island chosen. Called once the faces are shaded, so each smooth fan takes one custom normal.
    me = ob.data
    keys = list(range(len(me.loops)))
    if by_island:
        isl = islands(me)
        for p in me.polygons:
            for li in p.loop_indices:
                keys[li] = 7 * me.loops[li].vertex_index + 3 * isl[p.index]
    uv = me.uv_layers[0]
    uv.name = "UVMap"
    for i, l in enumerate(uv.data):
        k = keys[i]
        l.uv = (l.uv[0] + 0.05 * math.sin(k * seed), l.uv[1] + 0.05 * math.cos(k * 1.3 * seed))
    me.uv_layers.new(name="Second")
    for i, l in enumerate(me.uv_layers["Second"].data):
        l.uv = ((keys[i] * 0.37 * seed) % 1, (keys[i] * 0.61) % 1)
    for i, d in enumerate(me.color_attributes.new("Col", "FLOAT_COLOR", "CORNER").data):
        d.color = ((keys[i] * 0.13 * seed) % 1, (keys[i] * 0.29) % 1, (keys[i] * 0.07) % 1, 1)
    if normals:
        me.normals_split_custom_set([Vector((math.sin(keys[l.index] * 0.7 * seed) * 0.4, math.cos(keys[l.index] * 0.3) * 0.4, 1)).normalized() for l in me.loops])


# A wavy grid cut by seams into several UV islands, some faces smooth and some flat.
seams = wavy("SeamSource", (0, 30, 0))
rnd = random.Random(3)
for e in seams.data.edges:
    e.use_seam = rnd.random() < 0.35
for p in seams.data.polygons:
    p.use_smooth = p.index % 3 != 0
decorate(seams, 1, by_island=True)

# The same wavy grid in two loose parts, split along x = 0.2 and with no seams.
ref = wavy("PartsRef", (0, 0, 0))
verts = [v.co.copy() for v in ref.data.vertices]
faces = []
dup = {}
for p in ref.data.polygons:
    right = p.center.x > 0.2
    f = []
    for v in p.vertices:
        if right and abs(verts[v].x - 0.2) < 1e-4:
            if v not in dup:
                dup[v] = len(verts)
                verts.append(verts[v].copy())
            v = dup[v]
        f.append(v)
    faces.append(f)
bpy.data.objects.remove(ref)
me = bpy.data.meshes.new("PartsSource")
me.from_pydata(verts, [], faces)
me.update()
parts = bpy.data.objects.new("PartsSource", me)
parts.location = (5, 30, 0)
scene.collection.objects.link(parts)
me.uv_layers.new(name="UVMap")
for l in me.loops:
    co = me.vertices[l.vertex_index].co
    me.uv_layers[0].data[l.index].uv = (0.5 + 0.5 * co.x, 0.5 + 0.5 * co.y)
decorate(parts, 1.3, by_island=True)

# A smooth wavy grid with no seams, and flat ones at z = 0 whose vertices are moved in the plane, one with custom normals.
smooth = wavy("SmoothSource", (10, 30, 0))
for p in smooth.data.polygons:
    p.use_smooth = True
decorate(smooth, 1.7)
flat = grid("FlatSource", (15, 30, 0), 6, 2)
jitter = random.Random(5)
for v in flat.data.vertices:
    v.co.x += jitter.uniform(-0.08, 0.08)
    v.co.y += jitter.uniform(-0.08, 0.08)
decorate(flat, 2.1)
plain = grid("PlainSource", (20, 35, 0), 6, 2)
for v in plain.data.vertices:
    v.co.x += jitter.uniform(-0.08, 0.08)
    v.co.y += jitter.uniform(-0.08, 0.08)
decorate(plain, 2.3, normals=False)

# Two quads either side of a seam along x = 0, a UV island each.
me = bpy.data.meshes.new("PairSource")
me.from_pydata([(-1, -1, 0), (0, -1, 0), (1, -1, 0), (-1, 1, 0), (0, 1, 0), (1, 1, 0)], [], [(0, 1, 4, 3), (1, 2, 5, 4)])
me.update()
pair = bpy.data.objects.new("PairSource", me)
pair.location = (20, 30, 0)
scene.collection.objects.link(pair)
me.uv_layers.new(name="UVMap")
for e in me.edges:
    e.use_seam = set(e.vertices) == {1, 4}
decorate(pair, 0.9)

placed = []
golden = {"objects": {}}


def transfer(name, source, shifted=False, faces=None, size=1.9, **kw):
    # A finer, tilted grid than the source, a copy of the source's grid moved a little, or the faces given, with empty UV maps and colours.
    loc = (4 * (len(placed) % 8), 4 * (len(placed) // 8) + 40, 0)
    placed.append(name)
    if faces:
        me = bpy.data.meshes.new(name)
        verts = [p for f in faces for p in f]
        at = [0]
        for f in faces:
            at.append(at[-1] + len(f))
        me.from_pydata(verts, [], [list(range(at[i], at[i + 1])) for i in range(len(faces))])
        me.update()
        ob = bpy.data.objects.new(name, me)
        ob.location = loc
        scene.collection.objects.link(ob)
        me.uv_layers.new(name="UVMap")
    elif shifted:
        ob = wavy(name, loc)
        for v in ob.data.vertices:
            v.co += Vector((0.003, -0.002, 0.004))
    else:
        ob = grid(name, loc, 8, size, 7)
        for v in ob.data.vertices:
            v.co.x += 0.021
            v.co.y += 0.037
            v.co.z = 0.25 * math.cos(1.1 * v.co.x) * math.sin(1.9 * v.co.y + 0.3) + 0.05
        ob.rotation_euler = (0.1, -0.05, 0.2)
    me = ob.data
    me.uv_layers[0].name = "UVMap"
    me.uv_layers.new(name="Second")
    me.color_attributes.new("Col", "FLOAT_COLOR", "CORNER")
    for p in me.polygons:
        p.use_smooth = p.index % 4 != 1
    m = ob.modifiers.new("DataTransfer", "DATA_TRANSFER")
    m.object, m.use_object_transform = source, False
    m.use_loop_data = True
    m.data_types_loops = {"UV", "COLOR_CORNER"}
    for k, v in kw.items():
        setattr(m, k, v)
    return ob


COINCIDENT = [
    [(0, -1, 0), (1, -1, 0), (1, 1, 0), (0, 1, 0)],
    [(0, -1, 0), (0.3, -1, 0), (0.3, 1, 0), (0, 1, 0)],
    [(0, -1, 0), (1, -1, 0), (0, 1, 0)],
    [(0, -1, 0), (0.001, -1, 0), (0, 1, 0)],
    [(0, -1, 0), (0, -0.5, 0), (-0.001, 0.1, 0)],
    [(0, -1, 0), (0.3, -0.5, 0.1), (0.3, 0.5, 0.1), (0, 1, 0)],
    [(0, -1, 0), (0.3, -0.5, 0.1), (0.3, 0.5, 0.1), (0, 1, 0.0001)],
    [(-0.42, -0.2, 0.1), (0.18, -0.2, 0.1), (0.18, 0.2, 0.1), (-0.02, 0.2, 0.1)],
]
MAPPINGS = ("NEAREST_NORMAL", "NEAREST_POLYNOR", "NEAREST_POLY", "POLYINTERP_NEAREST", "POLYINTERP_LNORPROJ")


def title(s):
    return s.title().replace("_", "")


# UV maps take each destination face from one island; colours mapped with them follow.
for mapping in MAPPINGS:
    transfer("Islands" + title(mapping), seams, loop_mapping=mapping)
for mapping in ("NEAREST_NORMAL", "NEAREST_POLY", "POLYINTERP_NEAREST"):
    transfer("Parts" + title(mapping), parts, loop_mapping=mapping)
    # A copy of the source's grid lies just off it, so its corners lie near both sides of a seam.
    transfer("Shifted" + title(mapping), seams, shifted=True, loop_mapping=mapping)
    # Faces with corners on the seam or on a source corner, which weigh an island most.
    transfer("Coincident" + title(mapping), pair, faces=COINCIDENT, loop_mapping=mapping)
transfer("IslandsUV", seams, loop_mapping="POLYINTERP_NEAREST", data_types_loops={"UV"})
transfer("IslandsNear", seams, loop_mapping="NEAREST_POLY", use_max_distance=True, max_distance=0.2)
transfer("IslandsMix", seams, loop_mapping="NEAREST_NORMAL", mix_mode="MIX", mix_factor=0.4)
# Colours alone, or UV maps with custom normals, are mapped as though the source had no seams.
transfer("SeamsColours", seams, loop_mapping="NEAREST_POLY", data_types_loops={"COLOR_CORNER"})
transfer("SeamsWithNormals", seams, loop_mapping="NEAREST_POLY", data_types_loops={"UV", "CUSTOM_NORMAL"})
transfer("SeamsAll", seams, loop_mapping="POLYINTERP_NEAREST", data_types_loops={"UV", "COLOR_CORNER", "CUSTOM_NORMAL"})
# A grid reaching past the source, whose corners' rays meet nothing or meet it beyond Max Distance.
transfer("ProjectedPast", smooth, size=2.8, loop_mapping="POLYINTERP_LNORPROJ", data_types_loops={"COLOR_CORNER"})
transfer("ProjectedNear", smooth, size=2.8, loop_mapping="POLYINTERP_LNORPROJ", use_max_distance=True, max_distance=0.25)
# Nearest Corner and Best Matching Face Normal.
transfer("FaceNormalSmooth", smooth, loop_mapping="NEAREST_POLYNOR")
# Around a smooth vertex the corner normals are alike, so the face centres choose.
transfer("NormalSmooth", smooth, loop_mapping="NEAREST_NORMAL")
transfer("FaceNormalNormals", smooth, loop_mapping="NEAREST_POLYNOR", data_types_loops={"CUSTOM_NORMAL"})
transfer("FaceNormalFlat", flat, loop_mapping="NEAREST_POLYNOR")
# Without custom normals the faces of a flat mesh all face +Z, so the face centres choose.
transfer("FaceNormalPlain", plain, loop_mapping="NEAREST_POLYNOR")
ob = transfer("FaceNormalPlaced", smooth, loop_mapping="NEAREST_POLYNOR", use_object_transform=True)
ob.location = smooth.location + Vector((0.1, -0.05, 0.1))
ob.scale = (1.2, 1.2, 1.2)
smooth.rotation_euler = (0.2, 0.1, -0.3)

bpy.context.view_layer.update()
deps = bpy.context.evaluated_depsgraph_get()
r6 = lambda v: [round(x, 6) + 0.0 for x in v]
for name in placed:
    ob = scene.objects[name]
    me = ob.evaluated_get(deps).to_mesh()
    rec = {"uvs": {l.name: [r6(d.uv) for d in l.data] for l in me.uv_layers}, "colors": [r6(d.color) for d in me.color_attributes["Col"].data]}
    if "CUSTOM_NORMAL" in ob.modifiers[0].data_types_loops:
        rec["normals"] = [r6(n.vector) for n in me.corner_normals]
    golden["objects"][name] = rec
    ob.evaluated_get(deps).to_mesh_clear()

os.makedirs(OUT, exist_ok=True)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "transfercorners_b52.blend"), compress=True)
with gzip.open(os.path.join(OUT, "transfercorners_b52.json.gz"), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)

# Builds testdata/gen_<suffix>.blend, meshes run through the Build, Mesh Cache, Mesh Sequence Cache and Ocean modifiers at frame 4.5, with the PC2, MDD and Alembic caches they read beside it; and gen_<suffix>.json, every such mesh as Blender evaluates it (its vertex, edge and face counts, positions, faces and first UV map in element order), so blendgen can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_fixtures.py -- <blendgen testdata dir> <suffix>
import bpy
import json
import math
import os
import struct
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
scene = bpy.context.scene
scene.render.fps = 24
blend_path = os.path.join(OUT, "gen_%s.blend" % SUFFIX)
# Saved first, so the caches can be named relative to it.
bpy.ops.wm.save_as_mainfile(filepath=blend_path)


def link(ob):
    scene.collection.objects.link(ob)
    return ob


def grid(name, loc, n=6, size=2):
    bpy.ops.mesh.primitive_grid_add(x_subdivisions=n, y_subdivisions=n, size=size, location=loc, calc_uvs=True)
    ob = bpy.context.active_object
    ob.name = ob.data.name = name
    return ob


# ---- Build ----

for k, (name, start, length, kw) in enumerate((("BuildGrow", 1, 10, {}), ("BuildShrink", 1, 10, {"use_reverse": True}), ("BuildNone", 20, 10, {}), ("BuildDone", -20, 5, {}), ("BuildRandom", 1, 10, {"use_random_order": True, "seed": 3}))):
    ob = grid(name, (0, 3 * k, 0))
    m = ob.modifiers.new("Build", "BUILD")
    m.frame_start, m.frame_duration = start, length
    for a, v in kw.items():
        setattr(m, a, v)
pts = [(i * 0.5, (i % 3) * 0.4, 0) for i in range(10)][::-1]
for k, (name, edges, faces) in enumerate((("BuildVerts", [], []), ("BuildEdges", [(i, i + 1) for i in range(9)], []), ("BuildFewFaces", [(0, 9)], [(0, 1, 2), (3, 4, 5, 6), (6, 7, 8)]))):
    me = bpy.data.meshes.new(name)
    me.from_pydata(pts, edges, faces)
    ob = link(bpy.data.objects.new(name, me))
    ob.location = (4, 3 * k, 0)
    m = ob.modifiers.new("Build", "BUILD")
    m.frame_start, m.frame_duration = 1, 20 if name == "BuildFewFaces" else 10

# ---- Mesh Cache ----

bpy.ops.mesh.primitive_cube_add(size=2)
cube = bpy.context.active_object
cube.name = "CacheSource"
n = len(cube.data.vertices)


def cached(f, i):
    v = cube.data.vertices[i].co
    return (v.x * (1 + 0.1 * f) + 0.01 * i, v.y + 0.2 * f, v.z - 0.05 * f * i)


with open(os.path.join(OUT, "cache.pc2"), "wb") as fh:
    fh.write(b"POINTCACHE2\0" + struct.pack("<iiffi", 1, n, -1.0, 2.0, 5))
    for f in range(5):
        for i in range(n):
            fh.write(struct.pack("<3f", *cached(f, i)))
with open(os.path.join(OUT, "cache.mdd"), "wb") as fh:
    fh.write(struct.pack(">ii", 5, n))
    fh.write(struct.pack(">5f", *[f / 24 for f in range(5)]))
    for f in range(5):
        for i in range(n):
            fh.write(struct.pack(">3f", *cached(f, i)))
g = cube.vertex_groups.new(name="Part")
for i in range(n):
    g.add([i], i / 7, "REPLACE")
cases = [
    ("CachePC2", {}),
    ("CacheMDD", {"mdd": True}),
    ("CacheNearest", {"interpolation": "NONE", "frame_scale": 0.7}),
    ("CacheMapped", {"frame_start": 1.5, "frame_scale": 0.5}),
    ("CacheCustom", {"play_mode": "CUSTOM", "eval_frame": 2.25}),
    ("CacheCustomNearest", {"play_mode": "CUSTOM", "eval_frame": 2.6, "interpolation": "NONE"}),
    ("CacheTimeMDD", {"mdd": True, "time_mode": "TIME", "frame_scale": 2, "frame_start": 0.1}),
    ("CacheTimePC2", {"play_mode": "CUSTOM", "time_mode": "TIME", "eval_time": 1.0}),
    ("CacheFactor", {"time_mode": "FACTOR", "frame_scale": 2}),
    ("CacheFactorCustom", {"play_mode": "CUSTOM", "time_mode": "FACTOR", "eval_factor": 0.5}),
    ("CacheAxes", {"forward_axis": "NEG_Z", "up_axis": "POS_X", "flip_axis": (False, True, False)}),
    ("CacheBlend", {"factor": 0.4, "vertex_group": "Part", "invert_vertex_group": True}),
    ("CacheIntegrate", {"deform_mode": "INTEGRATE"}),
]
for k, (name, kw) in enumerate(cases):
    ob = link(bpy.data.objects.new(name, cube.data))
    ob.location = (8 + 3 * (k % 5), 3 * (k // 5), 0)
    ob.vertex_groups.new(name="Part")
    m = ob.modifiers.new("MeshCache", "MESH_CACHE")
    mdd = kw.pop("mdd", False)
    m.cache_format, m.filepath = ("MDD", "//cache.mdd") if mdd else ("PC2", "//cache.pc2")
    for a, v in kw.items():
        setattr(m, a, v)
for i in range(n):
    bpy.data.objects["CacheBlend"].vertex_groups["Part"].add([i], i / 7, "REPLACE")

# ---- Mesh Sequence Cache ----

bpy.ops.mesh.primitive_cylinder_add(vertices=6, location=(0, 0, 0))
cy = bpy.context.active_object
cy.name = "Swell"
cy.shape_key_add(name="Basis")
key = cy.shape_key_add(name="Wide")
for v in key.data:
    v.co.x, v.co.y = v.co.x * 1.5 + 0.2, v.co.y * 0.8
for f, value in ((1, 0.0), (6, 1.0)):
    key.value = value
    key.keyframe_insert("value", frame=f)
for fc in cy.data.shape_keys.animation_data.action.fcurves if hasattr(cy.data.shape_keys.animation_data.action, "fcurves") else []:
    for kp in fc.keyframe_points:
        kp.interpolation = "LINEAR"
for layer in getattr(cy.data.shape_keys.animation_data.action, "layers", []):
    for strip in layer.strips:
        for bag in strip.channelbags:
            for fc in bag.fcurves:
                for kp in fc.keyframe_points:
                    kp.interpolation = "LINEAR"
abc = os.path.join(OUT, "cache.abc")
bpy.ops.object.select_all(action="DESELECT")
cy.select_set(True)
bpy.ops.wm.alembic_export(filepath=abc, start=1, end=6, selected=True)
bpy.data.objects.remove(cy)
before = set(bpy.data.objects)
bpy.ops.wm.alembic_import(filepath=abc)
imported = [o for o in bpy.data.objects if o not in before and o.type == "MESH"][0]
imported.name = "SeqCache"
imported.constraints.clear()
imported.location = (0, 30, 0)
imported.modifiers[0].cache_file.filepath = "//cache.abc"
verts = link(bpy.data.objects.new("SeqCacheVerts", imported.data.copy()))
verts.location = (3, 30, 0)
mv = verts.modifiers.new("MeshSequenceCache", "MESH_SEQUENCE_CACHE")
mv.cache_file, mv.object_path, mv.read_data = imported.modifiers[0].cache_file, imported.modifiers[0].object_path, {"VERT"}

# ---- Ocean ----

bpy.ops.mesh.primitive_plane_add(size=2)
plane = bpy.context.active_object
plane.name = "OceanBase"
for name, kw in (("OceanGrid", {"viewport_resolution": 3, "spatial_size": 20, "size": 1.5}), ("OceanTiles", {"viewport_resolution": 2, "repeat_x": 2, "repeat_y": 3, "spatial_size": 10}), ("OceanFlat", {"geometry_mode": "DISPLACE"}), ("OceanWaves", {"viewport_resolution": 4, "wave_scale": 1.0})):
    ob = link(bpy.data.objects.new(name, plane.data))
    ob.location = (0, 40, 0)
    m = ob.modifiers.new("Ocean", "OCEAN")
    m.wave_scale = 0
    for a, v in kw.items():
        setattr(m, a, v)
for name in ("OceanBase", "CacheSource"):
    bpy.data.objects.remove(bpy.data.objects[name])

scene.frame_set(4, subframe=0.5)
deps = bpy.context.evaluated_depsgraph_get()
r = lambda v: [round(x, 5) + 0.0 for x in v]
out = {}
for ob in scene.objects:
    if ob.type != "MESH" or not ob.modifiers:
        continue
    me = ob.evaluated_get(deps).to_mesh()
    out[ob.name] = {
        "vertices": len(me.vertices), "edges": len(me.edges), "faces": len(me.polygons),
        "positions": [r(v.co) for v in me.vertices],
        "polygons": [list(p.vertices) for p in me.polygons],
        "uv": [r(d.uv) for d in me.uv_layers[0].data] if me.uv_layers else None,
    }
    ob.evaluated_get(deps).to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=blend_path, compress=True)
with open(os.path.join(OUT, "gen_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))

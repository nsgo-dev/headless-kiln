# Builds testdata/decimate_<suffix>.blend, meshes run through the Decimate modifier in its Collapse, Un-Subdivide and Planar modes, and decimate_<suffix>.json.gz, every such mesh as Blender evaluates it (its positions and faces), so blendgen can be held to Blender's. Each object's "match" says how: "exact" objects must come out with the same vertices and faces up to their order, "close" ones within the distance and face count the test allows. Objects named Unsupported* use settings kiln does not evaluate and are left out of the .json.gz.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_decimate.py -- <blendgen testdata dir> <suffix>
import bpy
import gzip
import json
import math
import os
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
MATCH = {}
slot = [0]


def place(ob):
    ob.location = ((slot[0] % 8) * 6, (slot[0] // 8) * 6, 0)
    slot[0] += 1


def from_data(name, verts, faces):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    me.update()
    ob = bpy.data.objects.new(name, me)
    scene.collection.objects.link(ob)
    place(ob)
    return ob


def grid(name, nx, ny, kink=None):
    verts = [[x * 0.5, y * 0.5, 0.0] for y in range(ny + 1) for x in range(nx + 1)]
    for (i, d) in kink or []:
        verts[i][1] += d
    faces = [(y * (nx + 1) + x, y * (nx + 1) + x + 1, (y + 1) * (nx + 1) + x + 1, (y + 1) * (nx + 1) + x) for y in range(ny) for x in range(nx)]
    return from_data(name, [tuple(v) for v in verts], faces)


def strip(name, bends):
    # Quads along x, each bent up from the last by the next angle, so no two edges tie.
    pts, x, z, a = [(0.0, 0.0)], 0.0, 0.0, 0.0
    for b in bends:
        x, z = x + math.cos(a), z + math.sin(a)
        pts.append((x, z))
        a += math.radians(b)
    x, z = x + math.cos(a), z + math.sin(a)
    pts.append((x, z))
    n = len(pts)
    verts = [(px, 0.0, pz) for px, pz in pts] + [(px, 1.0, pz) for px, pz in pts]
    return from_data(name, verts, [(i, i + 1, n + i + 1, n + i) for i in range(n - 1)])


def primitive(name, op, subdivide=0, subsurf=0, **kw):
    op(**kw)
    ob = bpy.context.object
    ob.name = ob.data.name = name
    if subdivide:
        bpy.ops.object.mode_set(mode="EDIT")
        bpy.ops.mesh.select_all(action="SELECT")
        bpy.ops.mesh.subdivide(number_cuts=subdivide)
        bpy.ops.object.mode_set(mode="OBJECT")
    if subsurf:
        ob.modifiers.new("S", "SUBSURF").levels = subsurf
        bpy.ops.object.modifier_apply(modifier="S")
    place(ob)
    return ob


def decimate(ob, match, **kw):
    md = ob.modifiers.new("Decimate", "DECIMATE")
    for k, v in kw.items():
        setattr(md, k, v)
    MATCH[ob.name] = match
    return md


R = math.radians

# Planar: flat regions, delimits and edges whose angles do not tie.
decimate(grid("PlanarGrid", 4, 4), "exact", decimate_type="DISSOLVE", angle_limit=R(1))
decimate(grid("PlanarKinks", 4, 3, kink=[(2, -0.02), (17, 0.05), (8, 0.3)]), "exact", decimate_type="DISSOLVE", angle_limit=R(8))
decimate(strip("PlanarStrip", [2.0, 2.6, 1.3, 3.1, 0.7, 4.4, 1.9]), "exact", decimate_type="DISSOLVE", angle_limit=R(5))
decimate(primitive("PlanarCube", bpy.ops.mesh.primitive_cube_add, subdivide=2), "exact", decimate_type="DISSOLVE", angle_limit=R(5))
decimate(primitive("PlanarSphere", bpy.ops.mesh.primitive_uv_sphere_add, segments=12, ring_count=6), "exact", decimate_type="DISSOLVE", angle_limit=R(5))
decimate(primitive("PlanarCylinder", bpy.ops.mesh.primitive_cylinder_add, vertices=16), "exact", decimate_type="DISSOLVE", angle_limit=R(5))
ob = grid("PlanarMaterial", 4, 2)
for m in ("A", "B"):
    ob.data.materials.append(bpy.data.materials.new(m))
for p in ob.data.polygons:
    p.material_index = int(p.index % 4 >= 2)
decimate(ob, "exact", decimate_type="DISSOLVE", angle_limit=R(1), delimit={"MATERIAL"})
ob = grid("PlanarSeam", 4, 2)
for e in ob.data.edges:
    a, b = (ob.data.vertices[i].co for i in e.vertices)
    e.use_seam = abs(a.x - 1.0) < 1e-6 and abs(b.x - 1.0) < 1e-6
decimate(ob, "exact", decimate_type="DISSOLVE", angle_limit=R(1), delimit={"SEAM"})
ob = grid("PlanarSharp", 4, 2)
for e in ob.data.edges:
    a, b = (ob.data.vertices[i].co for i in e.vertices)
    e.use_edge_sharp = abs(a.y - 0.5) < 1e-6 and abs(b.y - 0.5) < 1e-6
decimate(ob, "exact", decimate_type="DISSOLVE", angle_limit=R(1), delimit={"SHARP"})
ob = grid("PlanarUV", 4, 2)
uv = ob.data.uv_layers.new(name="UVMap")
for p in ob.data.polygons:
    for li in p.loop_indices:
        co = ob.data.vertices[ob.data.loops[li].vertex_index].co
        uv.data[li].uv = (co.x * 0.25 + (0.5 if p.index % 4 >= 2 else 0), co.y * 0.5)
decimate(ob, "exact", decimate_type="DISSOLVE", angle_limit=R(1), delimit={"UV"})
decimate(primitive("PlanarMonkey", bpy.ops.mesh.primitive_monkey_add), "exact", decimate_type="DISSOLVE", angle_limit=R(15))
decimate(primitive("PlanarAllBoundaries", bpy.ops.mesh.primitive_monkey_add), "exact", decimate_type="DISSOLVE", angle_limit=R(15), use_dissolve_boundaries=True)
# Two bent sides of a ridge whose three inner vertices lie off it: each vertex's angle is its bend scaled by the sides' angle, and the sides' normals are taken again after each one.
for name, sides, ridge, limit in (("PlanarRidge", (0.261, 0.375), [(1.057, -0.055, -0.042), (1.919, 0.193, -0.015), (2.942, -0.176, -0.089)], 9.24), ("PlanarRidgeSteep", (0.525, 1.685), [(0.926, 0.009, 0.071), (1.961, -0.084, -0.058), (2.911, 0.033, 0.012)], 10.99)):
    verts = [(x, y, -(sides[0] if y < 0 else sides[1]) * abs(y)) for y in (-1, 0, 1) for x in range(5)]
    verts[6:9] = ridge
    decimate(from_data(name, verts, [(y * 5 + x, y * 5 + x + 1, (y + 1) * 5 + x + 1, (y + 1) * 5 + x) for y in range(2) for x in range(4)]), "exact", decimate_type="DISSOLVE", angle_limit=R(limit))
# A vertex between two faces that stays, as dissolving it would turn its neighbour's corner from convex to reflex.
for name, delta in (("PlanarCornerKept", -0.05), ("PlanarCornerGone", 0.05)):
    up = (0, math.cos(R(140)), math.sin(R(140)))
    verts = [(0, 0, 0), (1, math.tan(R(10)), 0), (2, 0, 0), (2, 1, 0), (-1, 1, 0), (-1, delta, 0), (0, up[1], up[2]), (2, up[1], up[2]), (5, 0, 0), (6, 0, 0), (6, 1, 0), (5, 1, 0), (7, 0, 0), (7, 1, 0)]
    decimate(from_data(name, verts, [(0, 1, 2, 3, 4, 5), (2, 1, 0, 6, 7), (8, 9, 10, 11), (9, 12, 13, 10)]), "exact", decimate_type="DISSOLVE", angle_limit=R(15))
decimate(primitive("PlanarSphereTies", bpy.ops.mesh.primitive_uv_sphere_add, segments=12, ring_count=6), "close", decimate_type="DISSOLVE", angle_limit=R(20))

# Un-Subdivide: grids of quads, subdivided cubes, spheres, tori, icospheres and cylinders.
for it in (1, 2, 3):
    decimate(grid("UnsubGrid%d" % it, 8, 8), "exact", decimate_type="UNSUBDIV", iterations=it)
    decimate(primitive("UnsubCube%d" % it, bpy.ops.mesh.primitive_cube_add, subdivide=3), "exact", decimate_type="UNSUBDIV", iterations=it)
decimate(primitive("UnsubSphere", bpy.ops.mesh.primitive_uv_sphere_add, segments=16, ring_count=8), "exact", decimate_type="UNSUBDIV", iterations=2)
decimate(primitive("UnsubTorus", bpy.ops.mesh.primitive_torus_add), "exact", decimate_type="UNSUBDIV", iterations=2)
decimate(primitive("UnsubMonkeySmooth", bpy.ops.mesh.primitive_monkey_add, subsurf=1), "exact", decimate_type="UNSUBDIV", iterations=1)
decimate(primitive("UnsubIco", bpy.ops.mesh.primitive_ico_sphere_add, subsurf=1, subdivisions=1), "exact", decimate_type="UNSUBDIV", iterations=1)
decimate(primitive("UnsubCylinder", bpy.ops.mesh.primitive_cylinder_add, subdivide=1, vertices=12), "exact", decimate_type="UNSUBDIV", iterations=1)
decimate(primitive("UnsubPrism", bpy.ops.mesh.primitive_cylinder_add, subdivide=3, vertices=5), "exact", decimate_type="UNSUBDIV", iterations=1)
decimate(primitive("UnsubCylinderFan", bpy.ops.mesh.primitive_cylinder_add, subdivide=1, vertices=8, end_fill_type="TRIFAN"), "exact", decimate_type="UNSUBDIV", iterations=1)
decimate(primitive("UnsubMonkey", bpy.ops.mesh.primitive_monkey_add), "close", decimate_type="UNSUBDIV", iterations=1)

# Collapse: meshes of triangles whose errors never tie collapse as Blender's do; quads and the ties of symmetric meshes are held to Blender's within a distance.
jitter = __import__("random").Random(11)
ob = primitive("CollapseIco", bpy.ops.mesh.primitive_ico_sphere_add, subdivisions=2)
for v in ob.data.vertices:
    v.co *= 1 + jitter.uniform(-0.08, 0.08)
decimate(ob, "exact", ratio=0.5, use_collapse_triangulate=True)
verts = [(x + jitter.uniform(-0.2, 0.2), y + jitter.uniform(-0.2, 0.2), jitter.uniform(-0.3, 0.3)) for y in range(5) for x in range(5)]
faces = [t for y in range(4) for x in range(4) for t in ((y * 5 + x, y * 5 + x + 1, (y + 1) * 5 + x + 1), (y * 5 + x, (y + 1) * 5 + x + 1, (y + 1) * 5 + x))]
decimate(from_data("CollapseOpen", verts, faces), "exact", ratio=0.4, use_collapse_triangulate=True)
decimate(primitive("CollapseSphere", bpy.ops.mesh.primitive_uv_sphere_add, segments=16, ring_count=8), "close", ratio=0.5, use_collapse_triangulate=True)
decimate(primitive("CollapseMonkey", bpy.ops.mesh.primitive_monkey_add), "close", ratio=0.3, use_collapse_triangulate=True)
decimate(primitive("CollapseQuads", bpy.ops.mesh.primitive_torus_add), "close", ratio=0.5)
decimate(primitive("CollapseSymmetry", bpy.ops.mesh.primitive_monkey_add), "close", ratio=0.4, use_symmetry=True, symmetry_axis="X", use_collapse_triangulate=True)
ob = primitive("CollapseGroup", bpy.ops.mesh.primitive_uv_sphere_add, segments=16, ring_count=8)
g = ob.vertex_groups.new(name="Keep")
g.add([v.index for v in ob.data.vertices if v.co.z > 0.3], 1.0, "REPLACE")
decimate(ob, "close", ratio=0.4, vertex_group="Keep", vertex_group_factor=10, use_collapse_triangulate=True)
decimate(from_data("Small", [(0, 0, 0), (1, 0, 0), (2, 0, 0), (3, 0, 0), (0, 1, 0), (1, 1, 0), (2, 1, 0), (3, 1, 0)], [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6)]), "exact", ratio=0.1)

decimate(grid("UnsupportedAllBoundaries", 4, 4), "unsupported", decimate_type="DISSOLVE", use_dissolve_boundaries=True)

deps = bpy.context.evaluated_depsgraph_get()
r = lambda v: [round(x, 6) + 0.0 for x in v]
out = {}
for ob in scene.objects:
    if ob.type != "MESH" or not ob.modifiers or ob.name.startswith("Unsupported"):
        continue
    me = ob.evaluated_get(deps).to_mesh()
    out[ob.name] = {"match": MATCH[ob.name], "positions": [r(v.co) for v in me.vertices], "polygons": [list(p.vertices) for p in me.polygons]}
    ob.evaluated_get(deps).to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "decimate_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "decimate_%s.json.gz" % SUFFIX), "wb") as f:
    f.write(gzip.compress(json.dumps(out, separators=(",", ":")).encode(), mtime=0))

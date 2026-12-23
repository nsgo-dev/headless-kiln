# Builds testdata/solid_<suffix>.blend, meshes run through the Solidify modifier in its Simple and Complex modes with each of their settings, and solid_<suffix>.json.gz, every such mesh as Blender evaluates it (its vertex, edge and face counts, positions, faces, edges, first UV map, flat faces, material slots, edge creases and the weights of the vertex groups named Shell and Rim, in element order), so blendgen can be held to Blender's. The objects named Unsupported* use settings kiln does not evaluate (Angle Clamp in Complex mode, the Round boundary of Complex mode and an edge of three faces) and are left out of the .json.gz.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_solidify.py -- <blendgen testdata dir> <suffix>
import bpy
import gzip
import json
import math
import os
import random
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
mats = [bpy.data.materials.new("M%d" % i) for i in range(4)]
rng = random.Random(3)


def bumpy_grid(nx, ny, amp):
    verts = [(x + rng.uniform(-0.2, 0.2), y + rng.uniform(-0.2, 0.2), rng.uniform(-amp, amp)) for y in range(ny) for x in range(nx)]
    faces = [(y * nx + x, y * nx + x + 1, (y + 1) * nx + x + 1, (y + 1) * nx + x) for y in range(ny - 1) for x in range(nx - 1)]
    return verts, faces


GRID = bumpy_grid(4, 4, 0.4)
FAN = ([(0, 0, 0)] + [(math.cos(a) * (1 + 0.3 * math.sin(3 * a)), math.sin(a), 0.3 * math.cos(2 * a)) for a in [i * 2 * math.pi / 7 for i in range(7)]], [(0, 1 + i, 1 + (i + 1) % 7) for i in range(7)])
TENT = ([(0, 0, 0), (1, 0, 0.2), (1, 1, 0), (0, 1, 0.3), (2, 0, 0), (1, 0.5, 0.6), (4, 4, 4), (5, 5, 5), (6, 5, 5)], [(0, 1, 5, 3), (1, 2, 5), (2, 3, 5), (1, 4, 2)], [(7, 8)])


STEEP = bumpy_grid(5, 5, 1.2)
TEE = ([(0, 0, 0), (1, 0, 0), (1, 1, 0), (0, 1, 0), (1, 0, 1), (1, 1, 1), (2, 0, 0), (2, 1, 0)], [(0, 1, 2, 3), (1, 4, 5, 2), (1, 6, 7, 2)])


def mesh(name, loc, data, slots=0, crease=True, **kw):
    verts, faces = data[0], data[1]
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, list(data[2]) if len(data) > 2 else [], faces)
    me.update()
    layer = me.uv_layers.new(name="UVMap")
    for i, d in enumerate(layer.data):
        d.uv = (0.1 * (i % 7), 0.05 * (i % 5))
    for m in mats[:slots]:
        me.materials.append(m)
    for p in me.polygons:
        p.material_index = p.index % max(slots, 1)
        p.use_smooth = p.index % 3 == 1
    if crease:
        layer = me.attributes.new("crease_edge", "FLOAT", "EDGE")
        for e in me.edges:
            layer.data[e.index].value = 0.5 if e.index % 3 == 0 else 0
    ob = bpy.data.objects.new(name, me)
    ob.location = loc
    scene.collection.objects.link(ob)
    w = ob.vertex_groups.new(name="Thick")
    for i in range(0, len(verts), 2):
        w.add([i], rng.random(), "REPLACE")
    ob.vertex_groups.new(name="Shell").add([1], 0.25, "REPLACE")
    ob.vertex_groups.new(name="Rim")
    m = ob.modifiers.new("Solidify", "SOLIDIFY")
    for a, v in kw.items():
        setattr(m, a, v)
    return ob


mesh("SolidGrid", (0, 0, 0), GRID, slots=3, thickness=0.3)
mesh("SolidOffset", (5, 0, 0), GRID, thickness=0.3, offset=0, use_even_offset=True)
mesh("SolidQuality", (10, 0, 0), GRID, thickness=0.3, offset=0.4, use_quality_normals=True, use_even_offset=True)
mesh("SolidFlip", (15, 0, 0), GRID, slots=4, thickness=0.2, offset=0.2, use_flip_normals=True, material_offset=1, material_offset_rim=2, edge_crease_inner=0.3, edge_crease_outer=0.7, edge_crease_rim=0.9)
mesh("SolidNegative", (20, 0, 0), TENT, slots=2, thickness=-0.25, shell_vertex_group="Shell", rim_vertex_group="Rim", material_offset=-1, material_offset_rim=1)
mesh("SolidGroup", (0, 5, 0), GRID, thickness=0.3, vertex_group="Thick", thickness_vertex_group=0.3)
mesh("SolidGroupInvert", (5, 5, 0), GRID, thickness=0.3, vertex_group="Thick", thickness_vertex_group=0.3, invert_vertex_group=True, use_even_offset=True)
mesh("SolidClamp", (10, 5, 0), GRID, thickness=0.6, thickness_clamp=1.5, use_even_offset=True, vertex_group="Thick", thickness_vertex_group=0.2)
mesh("SolidNoRim", (15, 5, 0), TENT, thickness=0.2, use_rim=False, use_rim_only=True, shell_vertex_group="Shell", rim_vertex_group="Rim")
mesh("SolidRimOnly", (20, 5, 0), TENT, thickness=0.2, offset=0, use_rim_only=True, shell_vertex_group="Shell", rim_vertex_group="Rim", edge_crease_inner=0.3)
mesh("SolidFan", (0, 10, 0), FAN, thickness=0.3, use_quality_normals=True, use_even_offset=True)
mesh("SolidTent", (5, 10, 0), TENT, slots=3, thickness=0.2, use_even_offset=True, material_offset=1, edge_crease_rim=0.4)
bpy.ops.mesh.primitive_monkey_add(location=(10, 10, 0))
monkey = bpy.context.active_object
monkey.name = monkey.data.name = "SolidMonkey"
monkey.modifiers.new("Solidify", "SOLIDIFY").thickness = 0.05
monkey.modifiers["Solidify"].use_even_offset = True
monkey.modifiers["Solidify"].use_quality_normals = True
bpy.ops.mesh.primitive_cube_add(location=(15, 10, 0))
cube = bpy.context.active_object
cube.name = cube.data.name = "SolidCube"
cube.modifiers.new("Solidify", "SOLIDIFY").thickness = 0.2
mesh("SolidAngleClamp", (20, 10, 0), GRID, thickness=0.6, thickness_clamp=1.5, use_thickness_angle_clamp=True)
mesh("SolidAngleClampEven", (25, 10, 0), STEEP, thickness=0.5, thickness_clamp=1.2, use_thickness_angle_clamp=True, use_even_offset=True, vertex_group="Thick", thickness_vertex_group=0.4)
mesh("SolidAngleClampTent", (25, 5, 0), TENT, thickness=-0.8, thickness_clamp=2, use_thickness_angle_clamp=True)

# Complex mode, its rim edges' creases left out: Blender gives them values that follow no rule found.
COMPLEX = dict(crease=False, solidify_mode="NON_MANIFOLD")
mesh("ComplexGrid", (0, 20, 0), GRID, slots=3, thickness=0.3, material_offset=1, material_offset_rim=2, shell_vertex_group="Shell", rim_vertex_group="Rim", **COMPLEX)
mesh("ComplexFixed", (5, 20, 0), GRID, thickness=0.3, offset=0.3, nonmanifold_thickness_mode="FIXED", **COMPLEX)
mesh("ComplexEven", (10, 20, 0), GRID, slots=2, thickness=-0.3, offset=-0.5, material_offset=1, nonmanifold_thickness_mode="EVEN", **COMPLEX)
mesh("ComplexSteep", (15, 20, 0), STEEP, thickness=0.2, **COMPLEX)
mesh("ComplexFlip", (20, 20, 0), TENT, slots=2, thickness=0.2, use_flip_normals=True, material_offset=1, shell_vertex_group="Shell", rim_vertex_group="Rim", **COMPLEX)
mesh("ComplexNoRim", (25, 20, 0), FAN, thickness=0.3, use_rim=False, nonmanifold_thickness_mode="EVEN", **COMPLEX)
mesh("ComplexRimOnly", (0, 25, 0), GRID, thickness=0.3, use_rim_only=True, rim_vertex_group="Rim", **COMPLEX)
mesh("ComplexGroup", (5, 25, 0), GRID, thickness=0.3, vertex_group="Thick", thickness_vertex_group=0.2, nonmanifold_thickness_mode="FIXED", **COMPLEX)
mesh("ComplexClamp", (10, 25, 0), GRID, thickness=0.6, thickness_clamp=2, **COMPLEX)
for name, loc, add in (("ComplexCube", (15, 25, 0), bpy.ops.mesh.primitive_cube_add), ("ComplexSphere", (20, 25, 0), lambda location: bpy.ops.mesh.primitive_uv_sphere_add(segments=12, ring_count=7, location=location)), ("ComplexMonkey", (25, 25, 0), bpy.ops.mesh.primitive_monkey_add)):
    add(location=loc)
    ob = bpy.context.active_object
    ob.name = ob.data.name = name
    m = ob.modifiers.new("Solidify", "SOLIDIFY")
    m.solidify_mode = "NON_MANIFOLD"
    m.thickness = 0.1

mesh("UnsupportedAngleClampComplex", (0, 15, 0), GRID, thickness=0.6, thickness_clamp=1.5, use_thickness_angle_clamp=True, **COMPLEX)
mesh("UnsupportedComplexRound", (5, 15, 0), GRID, thickness=0.3, nonmanifold_boundary_mode="ROUND", **COMPLEX)
mesh("UnsupportedComplexTee", (10, 15, 0), TEE, thickness=0.3, **COMPLEX)

deps = bpy.context.evaluated_depsgraph_get()
r = lambda v: [round(x, 5) + 0.0 for x in v]
out = {}
for ob in scene.objects:
    if ob.type != "MESH" or not ob.modifiers or ob.name.startswith("Unsupported"):
        continue
    me = ob.evaluated_get(deps).to_mesh()
    crease = me.attributes.get("crease_edge")
    groups = {}
    for name in ("Shell", "Rim"):
        g = ob.vertex_groups.get(name)
        if g is not None:
            groups[name] = [round(next((x.weight for x in v.groups if x.group == g.index), 0), 5) for v in me.vertices]
    out[ob.name] = {
        "vertices": len(me.vertices), "edges": len(me.edges), "faces": len(me.polygons),
        "positions": [r(v.co) for v in me.vertices],
        "polygons": [list(p.vertices) for p in me.polygons],
        "edgelist": [list(e.vertices) for e in me.edges],
        "uv": [r(d.uv) for d in me.uv_layers[0].data] if me.uv_layers else None,
        "flat": [not p.use_smooth for p in me.polygons],
        "material": [p.material_index for p in me.polygons],
        "crease": [round(d.value, 5) for d in crease.data] if crease else None,
        "groups": groups,
    }
    ob.evaluated_get(deps).to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "solid_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "solid_%s.json.gz" % SUFFIX), "wb") as f:
    f.write(gzip.compress(json.dumps(out, separators=(",", ":")).encode(), mtime=0))

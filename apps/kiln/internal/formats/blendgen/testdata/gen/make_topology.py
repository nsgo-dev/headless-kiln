# Builds testdata/topo_<suffix>.blend, meshes run through the Screw and Wireframe modifiers, and topo_<suffix>.json, every such mesh as Blender evaluates it (its vertex, edge and face counts, positions, faces, edges, first UV map, flat faces, material slots and edge creases in element order), so blendgen can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --python make_topology.py -- <blendgen testdata dir> <suffix>
import bpy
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
mats = [bpy.data.materials.new("M%d" % i) for i in range(3)]


def mesh(name, loc, verts, edges=(), faces=(), uv=False, slots=0):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, list(edges), list(faces))
    me.update()
    if uv:
        layer = me.uv_layers.new(name="UVMap")
        for i, d in enumerate(layer.data):
            d.uv = (0.1 * (i % 7), 0.05 * (i % 5))
    for m in mats[:slots]:
        me.materials.append(m)
    ob = bpy.data.objects.new(name, me)
    ob.location = loc
    scene.collection.objects.link(ob)
    return ob


def screw(ob, **kw):
    m = ob.modifiers.new("Screw", "SCREW")
    for a, v in kw.items():
        setattr(m, a, v)
    return m


def wire(ob, **kw):
    m = ob.modifiers.new("Wireframe", "WIREFRAME")
    for a, v in kw.items():
        setattr(m, a, v)
    return m


# ---- Screw ----

profile = [(1, 0, 0), (1.5, 0, 0.5), (1.2, 0, 1.2), (0.8, 0, 2)]
chain = [(0, 1), (1, 2), (2, 3)]
screw(mesh("ScrewLathe", (0, 0, 0), profile, chain, uv=True), steps=8, use_stretch_u=True, use_stretch_v=True)
screw(mesh("ScrewOpen", (5, 0, 0), profile, chain, uv=True), steps=6, angle=math.radians(270), screw_offset=1, iterations=2, use_normal_flip=True, use_smooth_shade=False)
screw(mesh("ScrewHelix", (10, 0, 0), profile, chain), steps=5, screw_offset=0.6, iterations=3, axis="X")
screw(mesh("ScrewSteps2", (15, 0, 0), profile, chain), steps=2)
screw(mesh("ScrewNegative", (20, 0, 0), profile, chain), steps=5, angle=-2 * math.pi, use_normal_flip=True)
screw(mesh("ScrewHalfTwice", (25, 0, 0), profile, chain, uv=True), steps=4, angle=math.pi, iterations=2)
screw(mesh("ScrewMerge", (0, 5, 0), [(0, 0, 0), (1, 0, 0.3), (0.005, 0, 1), (0, 0, 1.6), (0, 0, 2.2)], [(0, 1), (1, 2), (2, 3), (3, 4)], uv=True), steps=6, use_merge_vertices=True)
screw(mesh("ScrewMergeOpen", (5, 5, 0), [(0, 0, 0), (1, 0, 0.3), (0.005, 0, 1)], [(0, 1), (1, 2)], uv=True), steps=6, angle=math.radians(120), use_merge_vertices=True, use_normal_flip=True)
quads = mesh("ScrewFaces", (10, 5, 0), [(1, 0, 0), (2, 0, 0), (2, 0, 1), (1, 0, 1), (3, 0, 0), (3, 0, 1), (4, 0, 2)], [(5, 6)], [(0, 1, 2, 3), (1, 4, 5, 2)], uv=True, slots=3)
quads.data.polygons[1].use_smooth = True
quads.data.polygons[1].material_index = 2
screw(quads, steps=5, angle=math.radians(150), axis="Y", use_smooth_shade=False)
screw(mesh("ScrewLoose", (15, 5, 0), [(1, 0, 0), (2, 0, 0), (3, 0, 0.5)], [(0, 1)]), steps=7, angle=math.radians(200))
axis = bpy.data.objects.new("ScrewAxis", None)
scene.collection.objects.link(axis)
axis.location, axis.rotation_euler, axis.scale = (20.3, 4.6, 1.0), (0.4, -0.2, 0.7), (1, 2, 1)
held = mesh("ScrewAxisObject", (20, 5, 0), profile, chain, uv=True)
held.rotation_euler = (0.1, 0.2, 0.3)
screw(held, steps=6, object=axis, use_object_screw_offset=True)
held2 = mesh("ScrewAxisObjectX", (20, 5, 0), profile, chain, uv=True)
screw(held2, steps=4, object=axis, axis="X", angle=math.radians(90), screw_offset=0.4, use_stretch_v=True)
screw(mesh("ScrewCalcChain", (0, 10, 0), [(1, 0, 0), (1.5, 0, 1), (1, 0, 2), (2, 0, 3)], [(1, 0), (1, 2), (3, 2)]), steps=4, use_normal_calculate=True)
screw(mesh("ScrewCalcLoop", (5, 10, 0), [(1, 0, 0), (2, 0, 0), (2, 0, 1), (1, 0, 1)], [(0, 1), (1, 2), (2, 3), (3, 0)]), steps=6, use_normal_calculate=True)

# ---- Wireframe ----

bpy.ops.mesh.primitive_cube_add(size=2, location=(0, -6, 0))
cube = bpy.context.active_object
cube.name = cube.data.name = "WireCube"
wire(cube, thickness=0.1)
bpy.ops.mesh.primitive_grid_add(x_subdivisions=3, y_subdivisions=3, size=2, location=(5, -6, 0), calc_uvs=True)
g = bpy.context.active_object
g.name = g.data.name = "WireGridBoundary"
wire(g, thickness=0.08, use_boundary=True, offset=0.3, use_even_offset=False)
bpy.ops.mesh.primitive_cylinder_add(vertices=8, radius=1, depth=2, end_fill_type="NOTHING", location=(10, -6, 0))
c = bpy.context.active_object
c.name = c.data.name = "WireTube"
wire(c, thickness=0.12, use_boundary=True, offset=-0.5, use_crease=True, crease_weight=0.6)
bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=1, radius=1, location=(15, -6, 0))
s = bpy.context.active_object
s.name = s.data.name = "WireKeep"
for m in mats:
    s.data.materials.append(m)
for p in s.data.polygons:
    p.material_index = p.index % 2
    p.use_smooth = p.index % 3 == 0
wire(s, thickness=0.05, use_replace=False, material_offset=1, use_relative_offset=True)
tri = mesh("WireGroup", (20, -6, 0), [(0, 0, 0), (2, 0, 0), (0.5, 1, 0.3), (2.5, 1.5, 0.2), (5, 5, 5)], [(3, 4)], [(0, 1, 2), (1, 3, 2)], uv=True, slots=2)
tri.data.polygons[1].material_index = 1
vg = tri.vertex_groups.new(name="Thick")
vg.add([0], 1.0, "REPLACE")
vg.add([1], 0.5, "REPLACE")
wire(tri, thickness=0.2, vertex_group="Thick", thickness_vertex_group=0.2, invert_vertex_group=True, material_offset=4)
tri2 = mesh("WireGroupPlain", (25, -6, 0), [(0, 0, 0), (2, 0, 0), (0.5, 1, 0.3), (2.5, 1.5, 0.2)], [], [(0, 1, 2), (1, 3, 2)], slots=2)
vg = tri2.vertex_groups.new(name="Thick")
vg.add([0, 3], 0.75, "REPLACE")
wire(tri2, thickness=0.2, vertex_group="Thick", use_boundary=True, use_crease=True)

deps = bpy.context.evaluated_depsgraph_get()
r = lambda v: [round(x, 5) + 0.0 for x in v]
out = {}
for ob in scene.objects:
    if ob.type != "MESH" or not ob.modifiers:
        continue
    me = ob.evaluated_get(deps).to_mesh()
    crease = me.attributes.get("crease_edge")
    out[ob.name] = {
        "vertices": len(me.vertices), "edges": len(me.edges), "faces": len(me.polygons),
        "positions": [r(v.co) for v in me.vertices],
        "polygons": [list(p.vertices) for p in me.polygons],
        "edgelist": [list(e.vertices) for e in me.edges],
        "uv": [r(d.uv) for d in me.uv_layers[0].data] if me.uv_layers else None,
        "flat": [not p.use_smooth for p in me.polygons],
        "material": [p.material_index for p in me.polygons],
        "crease": [round(d.value, 5) for d in crease.data] if crease else None,
    }
    ob.evaluated_get(deps).to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "topo_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "topo_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))

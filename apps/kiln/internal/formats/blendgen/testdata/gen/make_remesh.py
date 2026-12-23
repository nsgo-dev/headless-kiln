# Builds testdata/remesh_<suffix>.blend, meshes run through the Remesh modifier in Voxel mode with different voxel sizes, and remesh_<suffix>.json.gz, each such mesh as Blender evaluates it: its vertex, edge and face counts, positions and faces, enclosed volume and whether it is smooth, so blendgen can be held to Blender's; and the objects whose settings kiln does not evaluate.
#
#   timeout 300 Blender -b --factory-startup --python make_remesh.py -- <blendgen testdata dir> <suffix>
import bpy
import bmesh
import gzip
import json
import math
import os
import sys

args = sys.argv[sys.argv.index("--") + 1:]
OUT, SUFFIX = os.path.abspath(args[0]), args[1]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
cases, unsupported = [], []


def case(name, add, voxel, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1), shift=(0, 0, 0), golden=True, **kw):
    add()
    o = bpy.context.active_object
    o.name = o.data.name = name
    o.location, o.rotation_euler, o.scale = loc, rot, scale
    for v in o.data.vertices:
        v.co.x += shift[0]
        v.co.y += shift[1]
        v.co.z += shift[2]
    m = o.modifiers.new("Remesh", "REMESH")
    m.mode = kw.get("mode", "VOXEL")
    m.voxel_size = voxel
    m.adaptivity = kw.get("adaptivity", 0)
    m.use_smooth_shade = kw.get("smooth", False)
    (cases if golden else unsupported).append(o)


def two_boxes():
    bpy.ops.mesh.primitive_cube_add(size=0.8, location=(-0.6, 0, 0))
    a = bpy.context.active_object
    bpy.ops.mesh.primitive_cube_add(size=0.6, location=(0.7, 0.2, 0.1), rotation=(0.3, 0.5, 0.2))
    bpy.ops.object.select_all(action="DESELECT")
    a.select_set(True)
    bpy.context.active_object.select_set(True)
    bpy.ops.object.join()


case("CubeOnCentres", lambda: bpy.ops.mesh.primitive_cube_add(size=2), 0.5)
case("CubeShifted", lambda: bpy.ops.mesh.primitive_cube_add(size=1.3), 0.2, loc=(3, 0, 0), scale=(2, 1, 1), shift=(0.11, -0.07, 0.03))
case("CubeTurned", lambda: bpy.ops.mesh.primitive_cube_add(size=1.5, rotation=(0.4, 0.3, 0.2)), 0.15, smooth=True)
case("Sphere", lambda: bpy.ops.mesh.primitive_uv_sphere_add(radius=1, segments=24, ring_count=12), 0.12)
case("Torus", lambda: bpy.ops.mesh.primitive_torus_add(major_radius=1, minor_radius=0.3), 0.07)
case("Monkey", lambda: bpy.ops.mesh.primitive_monkey_add(), 0.05)
case("TwoBoxes", two_boxes, 0.1)
case("Blocks", lambda: bpy.ops.mesh.primitive_cube_add(), 0.1, golden=False, mode="BLOCKS")
case("Adaptive", lambda: bpy.ops.mesh.primitive_cube_add(), 0.1, golden=False, adaptivity=0.5)

dg = bpy.context.evaluated_depsgraph_get()
golden = {"unsupported": [o.name for o in unsupported]}
for o in cases:
    me = o.evaluated_get(dg).to_mesh()
    bm = bmesh.new()
    bm.from_mesh(me)
    volume = bm.calc_volume(signed=True)
    bm.free()
    golden[o.name] = {
        "Vertices": len(me.vertices), "Edges": len(me.edges), "Faces": len(me.polygons),
        "Volume": volume,
        "Smooth": any(p.use_smooth for p in me.polygons),
        "Positions": [[round(x, 6) for x in v.co] for v in me.vertices],
        "Polygons": [list(p.vertices) for p in me.polygons],
    }
    o.evaluated_get(dg).to_mesh_clear()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "remesh_%s.blend" % SUFFIX), compress=True)
with gzip.open(os.path.join(OUT, "remesh_%s.json.gz" % SUFFIX), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)
print("wrote", len(cases), "cases")

# Builds testdata/remesh_<suffix>.blend, meshes run through the Remesh modifier in Voxel mode with different voxel sizes and adaptivities and in Blocks, Smooth and Sharp modes with different octree depths, scales and Remove Disconnected thresholds, and remesh_<suffix>.json.gz, each such mesh as Blender evaluates it: its vertex, edge and face counts, positions and faces, enclosed volume and whether it is smooth, so blendgen can be held to Blender's; and the objects whose settings kiln does not evaluate.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_remesh.py -- <blendgen testdata dir> <suffix>
import bpy
import bmesh
import gzip
import json
import math
import mathutils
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
cases, unsupported = [], []


def case(name, add, voxel, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1), shift=(0, 0, 0), golden=True, **kw):
    add()
    o = bpy.context.active_object
    o.name = o.data.name = name
    o.location, o.rotation_euler, o.scale = loc, rot, scale
    turn = mathutils.Euler(kw.get("turn", (0, 0, 0))).to_matrix()
    stretch = kw.get("stretch", (1, 1, 1))
    for v in o.data.vertices:
        v.co = turn @ mathutils.Vector([v.co[a] * stretch[a] for a in range(3)])
        v.co.x += shift[0]
        v.co.y += shift[1]
        v.co.z += shift[2]
    m = o.modifiers.new("Remesh", "REMESH")
    m.mode = kw.get("mode", "VOXEL")
    m.voxel_size = voxel
    m.adaptivity = kw.get("adaptivity", 0)
    m.octree_depth = kw.get("depth", 4)
    m.scale = kw.get("octree_scale", 0.9)
    m.use_remove_disconnected = "threshold" in kw
    m.threshold = kw.get("threshold", 1)
    m.sharpness = kw.get("sharpness", 1)
    m.use_smooth_shade = kw.get("smooth", False)
    (cases if golden else unsupported).append(o)


def pieces():
    bpy.ops.mesh.primitive_cube_add(size=2)
    parts = [bpy.context.active_object]
    for size, loc in ((1.3, (2.6, 0, 0)), (0.9, (0, 2.5, 0)), (0.6, (2.5, 2.5, 0.3))):
        bpy.ops.mesh.primitive_cube_add(size=size, location=loc, rotation=(0.2, 0.1, 0.3))
        parts.append(bpy.context.active_object)
    bpy.ops.object.select_all(action="DESELECT")
    for o in parts:
        o.select_set(True)
    bpy.context.view_layer.objects.active = parts[0]
    bpy.ops.object.join()


def slab():
    bpy.ops.mesh.primitive_cube_add(size=2)
    o = bpy.context.active_object
    for v in o.data.vertices:
        v.co = mathutils.Vector((v.co.x * 1.5, v.co.y * 1.5, v.co.z * 0.15))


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
sphere = lambda: bpy.ops.mesh.primitive_uv_sphere_add(segments=16, ring_count=8)
case("BlocksCube", bpy.ops.mesh.primitive_cube_add, 0.1, mode="BLOCKS", turn=(0.3, 0.2, 0.1), shift=(0.0123, 0.0456, -0.0789))
case("BlocksPieces", pieces, 0.1, mode="BLOCKS", depth=5, threshold=0.3)
case("SmoothSphere", sphere, 0.1, mode="SMOOTH", turn=(0.37, 0.21, 0.13), shift=(0.0123, 0.0456, -0.0789), smooth=True)
case("SmoothBox", bpy.ops.mesh.primitive_cube_add, 0.1, mode="SMOOTH", turn=(0.3, 0.2, 0.1), stretch=(1.5, 0.7, 1), depth=3, octree_scale=0.6)
case("SharpBox", bpy.ops.mesh.primitive_cube_add, 0.1, mode="SHARP", turn=(0.3, 0.2, 0.1), stretch=(1.5, 0.7, 1), shift=(0.4, -0.3, 0.2))
case("SharpSphere", sphere, 0.1, mode="SHARP", turn=(0.37, 0.21, 0.13), shift=(0.0123, 0.0456, -0.0789))
case("SharpTorus", lambda: bpy.ops.mesh.primitive_torus_add(major_radius=1, minor_radius=0.3), 0.1, mode="SHARP", turn=(0.5, 0.2, 0.1), octree_scale=0.99, threshold=1)
case("SharpPieces", pieces, 0.1, mode="SHARP", depth=4, threshold=0.05)
case("SharpCentred", lambda: bpy.ops.mesh.primitive_uv_sphere_add(segments=16, ring_count=8), 0.1, mode="SHARP")
case("SharpCylinder", lambda: bpy.ops.mesh.primitive_cylinder_add(vertices=12), 0.1, mode="SHARP", depth=5)
case("SmoothCentred", lambda: bpy.ops.mesh.primitive_uv_sphere_add(segments=24, ring_count=12), 0.1, mode="SMOOTH")
case("SharpCentredBox", lambda: bpy.ops.mesh.primitive_cube_add(size=2), 0.1, mode="SHARP", octree_scale=0.5)
case("SharpBoxLow", bpy.ops.mesh.primitive_cube_add, 0.1, mode="SHARP", turn=(0.3, 0.2, 0.1), stretch=(1.5, 0.7, 1), shift=(0.4, -0.3, 0.2), sharpness=0.1)
case("SharpTorusLow", lambda: bpy.ops.mesh.primitive_torus_add(major_radius=1, minor_radius=0.3), 0.1, mode="SHARP", turn=(0.5, 0.2, 0.1), octree_scale=0.99, sharpness=0.05)
case("SmoothMonkey", lambda: bpy.ops.mesh.primitive_monkey_add(), 0.1, mode="SMOOTH")
for a in (0.1, 0.5, 1.0):
    tag = str(a).replace(".", "")
    case("AdaptiveSphere" + tag, lambda: bpy.ops.mesh.primitive_uv_sphere_add(radius=1, segments=24, ring_count=12), 0.12, adaptivity=a, shift=(0.013, -0.021, 0.008))
    case("AdaptiveBox" + tag, lambda: bpy.ops.mesh.primitive_cube_add(size=1.5, rotation=(0.4, 0.3, 0.2)), 0.07, adaptivity=a)
    case("AdaptivePlane" + tag, slab, 0.06, adaptivity=a, turn=(0.35, 0.2, 0.1))
case("AdaptiveCube", lambda: bpy.ops.mesh.primitive_cube_add(size=1.3), 0.06, adaptivity=0.3, scale=(2, 1, 1), shift=(0.11, -0.07, 0.03))
case("AdaptiveTorus", lambda: bpy.ops.mesh.primitive_torus_add(major_radius=1, minor_radius=0.3), 0.05, adaptivity=0.25, smooth=True)
case("AdaptiveTwoBoxes", two_boxes, 0.03, adaptivity=0.5)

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

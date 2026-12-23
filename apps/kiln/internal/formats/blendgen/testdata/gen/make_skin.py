# Builds testdata/skin_<suffix>.blend, edge meshes run through the Skin modifier, and skin_<suffix>.json.gz, each such mesh as Blender evaluates it: its vertex, edge and face counts, positions and faces, enclosed volume and whether it is smooth, so blendgen can be held to Blender's; the objects whose vertices but not faces kiln matches (branches), those it only approximates (smoothed branches) and those it does not evaluate.
#
#   timeout 300 Blender -b --factory-startup --python make_skin.py -- <blendgen testdata dir> <suffix>
import bpy
import bmesh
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
exact, near, approx, unsupported = [], [], [], []


def case(name, verts, edges, radii=(0.1, 0.04), root=0, kind=exact, smooth=False, loc=(0, 0, 0), branch=0, symmetry=(True, False, False)):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, edges, [])
    me.update()
    o = bpy.data.objects.new(name, me)
    o.location = loc
    scene.collection.objects.link(o)
    m = o.modifiers.new("Skin", "SKIN")
    m.use_smooth_shade = smooth
    m.branch_smoothing = branch
    m.use_x_symmetry, m.use_y_symmetry, m.use_z_symmetry = symmetry
    for i, d in enumerate(me.skin_vertices[0].data):
        d.radius = radii[i] if isinstance(radii[0], (tuple, list)) else radii
        d.use_root = i == root
    kind.append(o)


case("Chain", [(0, 0, 0), (1, 0, 0), (2, 0, 0.5)], [(0, 1), (1, 2)], radii=(0.25, 0.25))
case("Twist", [(0, 0, 0), (0.15, 0, 0), (0.15, 0, 0.15), (0.15, 0.15, 0.15)], [(0, 1), (1, 2), (2, 3)], radii=(0.1, 0.03))
case("Spiral", [(math.cos(t * 0.7) * (1 + 0.1 * t), math.sin(t * 0.7) * (1 + 0.1 * t), 0.3 * t) for t in range(8)], [(i, i + 1) for i in range(7)], radii=[(0.1 + 0.02 * i, 0.06 + 0.01 * (i % 3)) for i in range(8)], smooth=True)
case("Tapered", [(0, 0, 0), (2, 0.3, -0.2)], [(0, 1)], radii=[(0.1, 0.12), (0.6, 0.5)])
case("Reversed", [(0, 0, 0), (2, 0.1, 0.4), (2.5, 1, 0.2)], [(1, 0), (2, 1)], radii=[(0.1, 0.1), (0.6, 0.4), (0.2, 0.3)])
case("RootLast", [(0, 0, 0), (0.7, 0.2, 0), (1, 1, 0.4)], [(0, 1), (1, 2)], root=2)
case("AlongZ", [(0, 0, 0), (0, 0, -1), (0.3, 0, -1.4)], [(0, 1), (1, 2)])
case("Loop", [(0, 0, 0), (0.6, 0, 0), (0.6, 0.6, 0), (0, 0.6, 0)], [(0, 1), (1, 2), (2, 3), (3, 0)], radii=(0.1, 0.1))
case("BentLoop", [(math.cos(t * math.pi / 3), math.sin(t * math.pi / 3), 0.3 * (t % 2)) for t in range(6)], [(i, (i + 1) % 6) for i in range(6)], radii=(0.12, 0.12))
case("Loose", [(0, 0, 0), (1, 0.5, 0)], [], radii=[(0.1, 0.2), (0.3, 0.1)], root=-1)
case("MiddleRoot", [(-0.6, 0, 0), (0, 0, 0), (0.5, 0, 0)], [(0, 1), (1, 2)], root=1)
case("CornerRoot", [(0.6, 0, 0), (0, 0, 0), (0, 0.4, 0.1)], [(1, 0), (1, 2)], root=1)
branch = [(0, 0, 0), (0.6, 0, 0), (-0.4, 0.5, 0), (-0.4, -0.5, 0.1)], [(0, 1), (0, 2), (0, 3)]
case("Branch", *branch, radii=(0.1, 0.1), root=1, kind=near)
case("BranchAsymmetric", *branch, radii=(0.1, 0.1), root=1, symmetry=(False, False, False), kind=near)
case("BranchSmoothed", *branch, radii=(0.1, 0.1), root=1, branch=0.6, kind=approx)
case("BranchFromHub", *branch, radii=(0.1, 0.1), root=0, symmetry=(False, True, True), kind=near)
case("ShortBranch", [(0, 0, 0), (0.15, 0, 0), (-0.1, 0.12, 0), (-0.1, -0.12, 0.02)], [(0, 1), (0, 2), (0, 3)], radii=(0.1, 0.1), root=1, kind=near)
case("Cross", [(0.05, 0.02, 0), (0.7, 0.1, 0.05), (-0.6, 0.05, 0.1), (0.1, 0.6, -0.05), (0, -0.5, 0.15)], [(0, 1), (0, 2), (0, 3), (0, 4)], radii=[(0.12, 0.09), (0.08, 0.08), (0.1, 0.06), (0.07, 0.09), (0.09, 0.05)], root=1, symmetry=(False, False, False), kind=near)
case("CrossMirrored", [(0, 0, 0), (0.7, 0, 0.1), (-0.7, 0, 0.1), (0, 0.6, 0), (0, -0.6, 0)], [(0, 1), (0, 2), (0, 3), (0, 4)], radii=(0.1, 0.1), root=3, symmetry=(True, True, False), kind=near)
cross = [(0, 0, 0), (0.7, 0, 0), (0, 0.7, 0), (-0.7, 0, 0), (0, -0.7, 0)], [(0, 1), (0, 2), (0, 3), (0, 4)]
case("CrossFlat", *cross, radii=(0.1, 0.03), root=1, symmetry=(False, False, False), kind=near)
skew = [(0, 0, 0), (0.7, 0, 0), (0.7 * math.cos(1.466), 0.7 * math.sin(1.466), 0), (-0.7, 0, 0), (-0.7 * math.cos(1.466), -0.7 * math.sin(1.466), 0)], [(0, 1), (0, 2), (0, 3), (0, 4)]
case("CrossThin", *skew, radii=(0.05, 0.05), root=1, symmetry=(False, False, False), kind=near)
case("CrossSkewed", *skew, radii=(0.1, 0.05), root=1, symmetry=(False, False, False), kind=near)
case("NoRoot", [(0, 0, 0), (1, 0, 0)], [(0, 1)], root=-1, kind=unsupported)

dg = bpy.context.evaluated_depsgraph_get()
golden = {"near": [o.name for o in near], "approx": [o.name for o in approx], "unsupported": [o.name for o in unsupported]}
for o in exact + near + approx:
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

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "skin_%s.blend" % SUFFIX), compress=True)
with gzip.open(os.path.join(OUT, "skin_%s.json.gz" % SUFFIX), "wt", compresslevel=9) as fh:
    json.dump(golden, fh, separators=(",", ":"), sort_keys=True)
print("wrote", len(exact) + len(near) + len(approx), "cases")

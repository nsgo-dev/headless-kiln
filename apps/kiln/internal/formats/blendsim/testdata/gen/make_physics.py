# Builds testdata/physics_<suffix>.blend, meshes carrying the Collision and Surface modifiers, which make physics read a mesh and leave it as it is, alone and between other modifiers, and physics_<suffix>.json, each such mesh as Blender evaluates it (its vertex, edge and face counts, positions and faces in element order), so blendsim can be held to Blender's.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_physics.py -- <blendsim testdata dir> <suffix>
import bpy
import json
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


def grid(name, loc):
    bpy.ops.mesh.primitive_grid_add(x_subdivisions=3, y_subdivisions=2, size=2, location=loc)
    ob = bpy.context.active_object
    ob.name = ob.data.name = name
    ob.data.vertices[4].co.z = 0.3
    return ob


# A Collision modifier alone, with its settings away from their defaults.
ob = grid("Collider", (0, 0, 0))
ob.modifiers.new("Collision", "COLLISION")
ob.collision.thickness_outer, ob.collision.damping, ob.collision.use_culling = 0.2, 0.5, True
# A force field shaped by its surface adds a Surface modifier.
ob = grid("Surfaced", (3, 0, 0))
ob.modifiers.new("Surface", "SURFACE")
# Both, between modifiers that change the mesh, which pass through them unchanged.
ob = grid("Between", (6, 0, 0))
ob.modifiers.new("Mirror", "MIRROR")
ob.modifiers.new("Collision", "COLLISION")
ob.modifiers.new("Surface", "SURFACE")
ob.modifiers.new("Array", "ARRAY").count = 2

deps = bpy.context.evaluated_depsgraph_get()
r = lambda v: [round(x, 5) + 0.0 for x in v]
out = {}
for ob in scene.objects:
    me = ob.evaluated_get(deps).to_mesh()
    out[ob.name] = {
        "modifiers": [m.type for m in ob.modifiers],
        "vertices": len(me.vertices), "edges": len(me.edges), "faces": len(me.polygons),
        "positions": [r(v.co) for v in me.vertices],
        "polygons": [list(p.vertices) for p in me.polygons],
    }
    ob.evaluated_get(deps).to_mesh_clear()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "physics_%s.blend" % SUFFIX), compress=True)
with open(os.path.join(OUT, "physics_%s.json" % SUFFIX), "w") as f:
    json.dump(out, f, separators=(",", ":"))

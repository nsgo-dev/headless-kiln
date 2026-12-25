# Builds testdata/weldnormals_b52.blend, two jittered grids on a gentle slope whose vertices Blender's glTF exporter splits or keeps whole by a rounding step, and weldnormals_b52.glb, Blender's export of it, so the vertices kiln welds can be held to the exporter's one for one. The exporter welds the corners of a vertex whose normals agree to four decimals. A third of the edges are sharp, so most vertices have several fans, and the grids are so nearly flat that their fans' normals differ by about 1e-4: whether they round together depends on every bit of the fans' normals, which Blender computes in single precision. Tris is a triangulated grid with a few flat faces, Quads a quad grid with some pairs of quads merged into hexagons; both sit away from the origin, where single precision rounds their small edges coarsely. The script prints how many vertices the export has against the mesh's.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_weldnormals_fixtures.py -- <testdata dir>
import bmesh
import bpy
import mathutils
import os
import random
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene
rng = random.Random(3293)
# Heights off the plane, small enough that neighbouring faces differ by about 1e-4 radians.
JITTER_Z = 3e-7


def grid(segments, size, offset, jitter):
    """A bmesh grid of segments by segments smooth quads, size across, on a plane sloping 0.6 along x and 0.3 along y, its vertices moved by up to jitter in x and y and by up to JITTER_Z in height, then by offset."""
    bm = bmesh.new()
    bmesh.ops.create_grid(bm, x_segments=segments, y_segments=segments, size=size / 2)
    for v in bm.verts:
        v.co.x += rng.uniform(-jitter, jitter)
        v.co.y += rng.uniform(-jitter, jitter)
        v.co.z = 0.6 * v.co.x + 0.3 * v.co.y + rng.uniform(-JITTER_Z, JITTER_Z)
        v.co += mathutils.Vector(offset)
    for f in bm.faces:
        f.smooth = True
    return bm


def finish(name, bm):
    """Makes the mesh and marks a third of its edges sharp."""
    for e in bm.edges:
        e.smooth = rng.random() >= 1 / 3
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    ob = bpy.data.objects.new(name, me)
    sc.collection.objects.link(ob)


bm = grid(24, 0.12, (8, -6, 3), 0.0015)
bmesh.ops.triangulate(bm, faces=bm.faces[:])
for f in list(bm.faces)[::97]:
    f.smooth = False
finish("Tris", bm)

bm = grid(20, 0.1, (-5, 4, 7), 0.0012)
# Merges the two quads on each side of every 23rd interior edge into a hexagon.
inner = [e for e in bm.edges if len(e.link_faces) == 2]
bmesh.ops.dissolve_edges(bm, edges=inner[::23])
finish("Quads", bm)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "weldnormals_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "weldnormals_b52.glb"), export_format="GLB")
for ob in sc.objects:
    print("weldnormals: %s has %d vertices" % (ob.name, len(ob.data.vertices)))
bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.ops.import_scene.gltf(filepath=os.path.join(OUT, "weldnormals_b52.glb"), merge_vertices=False)
for ob in bpy.context.scene.objects:
    if ob.type == "MESH":
        print("weldnormals: %s exports %d vertices" % (ob.name, len(ob.data.vertices)))

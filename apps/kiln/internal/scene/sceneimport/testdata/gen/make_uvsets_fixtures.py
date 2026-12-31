# Builds testdata/uv/uvsets_b52.blend, meshes with several UV maps, one with seams only in its second and third maps and one whose render map is not its first, and uvsets_b52.glb, Blender's glTF export of it, so kiln's TEXCOORD sets and the vertices they split can be held to the exporter's:
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_uvsets_fixtures.py -- <testdata/uv dir>
import bmesh
import bpy
import os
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

mat = bpy.data.materials.new("plain")
mat.use_nodes = True


def obj(name, me, loc):
    me.materials.append(mat)
    ob = bpy.data.objects.new(name, me)
    ob.location = loc
    sc.collection.objects.link(ob)
    return ob


# A 3x3 grid: its first map continuous, the second (a lightmap) with every face its own island, so the vertices split on it alone, and the third one island per row.
me = bpy.data.meshes.new("grid")
bm = bmesh.new()
bmesh.ops.create_grid(bm, x_segments=3, y_segments=3, size=1.5)
bm.to_mesh(me)
bm.free()
for name in ("UVMap", "Lightmap", "Rows"):
    me.uv_layers.new(name=name)
uv0, uv1, uv2 = (me.uv_layers[n].data for n in ("UVMap", "Lightmap", "Rows"))
for f in me.polygons:
    cx, cy = f.center.x, f.center.y
    for k, li in enumerate(f.loop_indices):
        co = me.vertices[me.loops[li].vertex_index].co
        uv0[li].uv = ((co.x + 1.5) / 3, (co.y + 1.5) / 3)
        i = f.index
        uv1[li].uv = ((i % 3) / 3 + 0.02 + 0.28 * (co.x > cx), (i // 3) / 3 + 0.02 + 0.28 * (co.y > cy))
        uv2[li].uv = ((co.x + 1.5) / 3, (round(cy * 10) / 10 + 1.5) / 3 + 0.1 * (co.y > cy))
me.uv_layers.active = me.uv_layers["Lightmap"]
me.uv_layers["UVMap"].active_render = True
obj("grid", me, (0, 0, 0))

# A quad whose render map is its second map of two.
me = bpy.data.meshes.new("render_second")
me.from_pydata([(0, 0, 0), (1, 0, 0), (1, 1, 0), (0, 1, 0)], [], [(0, 1, 2, 3)])
a, b = me.uv_layers.new(name="A"), me.uv_layers.new(name="B")
a.data.foreach_set("uv", [0, 0, 1, 0, 1, 1, 0, 1])
b.data.foreach_set("uv", [0.5, 0.5, 0.75, 0.5, 0.75, 0.75, 0.5, 0.75])
me.uv_layers["B"].active_render = True
obj("render_second", me, (3, 0, 0))

# A quad with one UV map, which writes TEXCOORD_0 alone.
me = bpy.data.meshes.new("single")
me.from_pydata([(0, 0, 0), (1, 0, 0), (1, 1, 0), (0, 1, 0)], [], [(0, 1, 2, 3)])
me.uv_layers.new(name="UVMap").data.foreach_set("uv", [0, 0, 1, 0, 1, 1, 0, 1])
obj("single", me, (5, 0, 0))

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "uvsets_b52.blend"), compress=True)
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "uvsets_b52.glb"), export_format="GLB")

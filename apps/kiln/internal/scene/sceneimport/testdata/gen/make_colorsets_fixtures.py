# Builds testdata/colorsets_b52.blend, cubes with two colour attributes each, and colorsets_b52.json, the attributes as Blender's Python gives them, linear: per vertex, with its world position, for a point attribute, per face, from its normal, for a corner one, whose corners on a face share one colour. Unread has a material that reads neither of its attributes, Mask (float, point, the render one) and Grime (byte, corner); Read has a material whose base colour is Paint (byte, corner), while its render attribute is Wear (float, point); Bare has no material, and Tint (float, point) and Dust (float, point, the render one); Loose has 30 vertices without a face before its cube's, more than the cube has corners, and Chalk (float, corner, the render one) and Moss (byte, corner), which its material does not read.
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_colorsets_fixtures.py -- <testdata dir>
import bpy
import bmesh
import json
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
scene = bpy.context.scene


def cube(name, x, attrs, render, reads=None, material=True, loose=0):
    """A cube object named name at x with colour attributes attrs, each (name, type, domain), the one named render the render one, and a material whose base colour is the attribute named reads, or none, when material is set. loose vertices without a face come before the cube's."""
    me = bpy.data.meshes.new(name)
    bm = bmesh.new()
    for i in range(loose):
        bm.verts.new((0.1 * i, 2, 0))
    bmesh.ops.create_cube(bm, size=1)
    bm.to_mesh(me)
    bm.free()
    for n, kind, domain in attrs:
        me.color_attributes.new(n, kind, domain)
    for k, (n, kind, domain) in enumerate(attrs):
        a = me.color_attributes[n]
        for i, e in enumerate(a.data):
            if domain == "POINT":
                co = me.vertices[i].co
                e.color = (co.x + 0.5, co.y + 0.5, 0.25 * (k + 1), 1.0)
            else:
                p = next(p for p in me.polygons if i in p.loop_indices)
                e.color = (0.1 * p.index, 0.5 + 0.05 * k, 0.9 - 0.1 * p.index, 0.5)
    me.color_attributes.render_color_index = [a[0] for a in attrs].index(render)
    me.color_attributes.active_color_index = me.color_attributes.render_color_index
    if material:
        mat = bpy.data.materials.new(name)
        mat.use_nodes = True
        if reads:
            nt = mat.node_tree
            col = nt.nodes.new("ShaderNodeVertexColor")
            col.layer_name = reads
            nt.links.new(col.outputs["Color"], nt.nodes["Principled BSDF"].inputs["Base Color"])
        me.materials.append(mat)
    o = bpy.data.objects.new(name, me)
    o.location.x = x
    scene.collection.objects.link(o)
    return o


objects = [
    cube("Unread", 0, [("Mask", "FLOAT_COLOR", "POINT"), ("Grime", "BYTE_COLOR", "CORNER")], "Mask"),
    cube("Read", 3, [("Wear", "FLOAT_COLOR", "POINT"), ("Paint", "BYTE_COLOR", "CORNER")], "Wear", reads="Paint"),
    cube("Bare", 6, [("Tint", "FLOAT_COLOR", "POINT"), ("Dust", "FLOAT_COLOR", "POINT")], "Dust", material=False),
    cube("Loose", 9, [("Chalk", "FLOAT_COLOR", "CORNER"), ("Moss", "BYTE_COLOR", "CORNER")], "Chalk", loose=30),
]

bpy.context.view_layer.update()
out = {}
for o in objects:
    me = o.data
    attrs = {}
    for a in me.color_attributes:
        if a.domain == "POINT":
            attrs[a.name] = {"point": [{"co": list(o.matrix_world @ me.vertices[i].co), "color": list(e.color)} for i, e in enumerate(a.data)]}
        else:
            attrs[a.name] = {"face": [{"normal": list(p.normal), "color": list(a.data[p.loop_indices[0]].color)} for p in me.polygons]}
    out[o.name] = attrs
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "colorsets_b52.blend"), compress=True, relative_remap=False)
with open(os.path.join(OUT, "colorsets_b52.json"), "w") as fp:
    json.dump(out, fp)

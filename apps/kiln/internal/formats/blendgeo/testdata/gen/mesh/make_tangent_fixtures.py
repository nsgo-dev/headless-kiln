# Builds testdata/mesh/tangent_b52.blend, objects whose Geometry Nodes modifiers store UV Tangent's tangents of a UV map or of a UV field, by each method, on flat and smooth meshes, and Pack UV Islands' packing of a UV map; and tangent_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_tangent_fixtures.py -- <testdata dir>/mesh
import os
import random
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
rnd = random.Random(29)
row = [0]


def with_uv(me):
    """Mesh me with a UV map of each vertex's position across the plane, moved a little at each corner."""
    uv = me.uv_layers.new(name="UVMap")
    for l in me.loops:
        p = me.vertices[l.vertex_index].co
        uv.data[l.index].uv = (gnlib.f32(p.x * 0.3 + rnd.uniform(-0.03, 0.03)), gnlib.f32(p.y * 0.3 + rnd.uniform(-0.03, 0.03)))
    return me


def case(name, me, method, uv=None, smooth=False):
    """An object on mesh me storing, on its corners as t, UV Tangent's tangent by method of uv(tree), or of the UV map."""
    if smooth:
        for p in me.polygons:
            p.use_smooth = True
    ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
    row[0] += 1
    t = gnlib.Tree(name)
    n = t.node("GeometryNodeUVTangent")
    n.inputs["Method"].default_value = method
    if uv:
        t.link(uv(t), n.inputs["UV"])
    else:
        a = t.node("GeometryNodeInputNamedAttribute", data_type="FLOAT_VECTOR")
        a.inputs["Name"].default_value = "UVMap"
        t.link(a.outputs[0], n.inputs["UV"])
    t.output("t", n.outputs[0], "NodeSocketVector", "CORNER")
    t.attach(ob)


def mirrored(t):
    """A UV field mirrored across x = 0: (|x|, y) of each position."""
    sep = t.node("ShaderNodeSeparateXYZ")
    t.link(t.node("GeometryNodeInputPosition").outputs[0], sep.inputs[0])
    ab = t.node("ShaderNodeMath", operation="ABSOLUTE")
    t.link(sep.outputs[0], ab.inputs[0])
    xyz = t.node("ShaderNodeCombineXYZ")
    t.link(ab.outputs[0], xyz.inputs[0])
    t.link(sep.outputs[1], xyz.inputs[1])
    return xyz.outputs[0]


def cases():
    for method in ("Exact", "Fast"):
        case("Tan" + method, with_uv(gnlib.test_mesh("Tan" + method)), method)
        case("Tan%sSmooth" % method, with_uv(gnlib.test_mesh("Tan%sSmooth" % method)), method, smooth=True)
    # A UV field of positions, on a smooth grid: Blender's Exact tangents on its flat faces, far from flat, and its Fast ones there or of a field that varies only by vertex are its own.
    case("TanExactGrid", gnlib.grid_mesh("TanExactGrid", 5), "Exact", uv=lambda t: t.node("GeometryNodeInputPosition").outputs[0], smooth=True)
    case("TanExactMirror", gnlib.grid_mesh("TanExactMirror", 5), "Exact", uv=mirrored, smooth=True)


def pack_case():
    """Pack UV Islands of a UV map of islands of distinct sizes, one of them two quads joined at an edge, with a margin and without rotation: a layout without ties, whose places Blender's packing and kiln's agree on."""
    verts, faces = [], []
    for x, w, h in ((0, 1, 3), (3, 1, 1), (6, 0.5, 0.7), (9, 1.2, 1.1)):
        b = len(verts)
        verts += [(x, 0, 0), (x + w, 0, 0), (x + w, h, 0), (x, h, 0)]
        faces.append((b, b + 1, b + 2, b + 3))
    b = len(verts)
    verts += [(12, 0, 0), (13, 0, 0), (14, 0, 0), (14, 1, 0), (13, 1, 0), (12, 1, 0)]
    faces += [(b, b + 1, b + 4, b + 5), (b + 1, b + 2, b + 3, b + 4)]
    me = bpy.data.meshes.new("PackIslands")
    me.from_pydata(verts, [], faces)
    me.update()
    uv = me.uv_layers.new(name="UVMap")
    for l in me.loops:
        p = me.vertices[l.vertex_index].co
        uv.data[l.index].uv = (p.x, p.y)
    ob = gnlib.add_object("PackIslands", me, (row[0] * 6, 0, 0))
    row[0] += 1
    t = gnlib.Tree("PackIslands")
    a = t.node("GeometryNodeInputNamedAttribute", data_type="FLOAT_VECTOR")
    a.inputs["Name"].default_value = "UVMap"
    n = t.node("GeometryNodeUVPackIslands")
    n.inputs["Margin"].default_value = 0.02
    n.inputs["Rotate"].default_value = False
    t.link(a.outputs[0], n.inputs["UV"])
    t.output("p", n.outputs[0], "NodeSocketVector", "CORNER")
    t.attach(ob)


cases()
pack_case()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "tangent_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "tangent_b52.json"))

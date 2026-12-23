# Builds testdata/mesh/boolean_b52.blend, objects whose Geometry Nodes modifiers cut, join and intersect a box with cubes by Mesh Boolean; and boolean_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_boolean_fixtures.py -- <testdata dir>/mesh
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(83)
row = [0]
MATS = {n: bpy.data.materials.new(n) for n in "ABC"}
OPS = {"Intersect": "INTERSECT", "Union": "UNION", "Difference": "DIFFERENCE"}


def box_mesh(name):
    """A box of quads with point attribute f, face attribute k and corner attribute c."""
    me = bpy.data.meshes.new(name)
    verts = [(x * 2 - 1, y * 1.6 - 0.8, z * 1.2 - 0.6) for z in (0, 1) for y in (0, 1) for x in (0, 1)]
    faces = [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6, 2), (1, 3, 7, 5)]
    me.from_pydata(verts, [], faces)
    me.update()
    gnlib.set_attribute(me, "f", "FLOAT", "POINT", [vals.one("FLOAT") for _ in me.vertices])
    gnlib.set_attribute(me, "k", "INT", "FACE", [vals.one("INT") for _ in me.polygons])
    gnlib.set_attribute(me, "c", "FLOAT_VECTOR", "CORNER", [vals.one("FLOAT_VECTOR") for _ in me.loops])
    return me


def cube(t, size, at):
    """A cube primitive of size, moved to at."""
    c = t.node("GeometryNodeMeshCube")
    c.inputs["Size"].default_value = size
    tr = t.node("GeometryNodeTransform")
    t.link(c.outputs[0], tr.inputs[0])
    tr.inputs["Translation"].default_value = at
    return tr.outputs[0]


def case(name, op, operands, solver="EXACT", materials=False):
    """An object on a box whose tree evaluates Mesh Boolean by op with solver: the box as Mesh 1 cut by operands in Difference, else the box and operands all in Mesh 2, its Intersecting Edges, which Float lacks, stored as edge attribute ie. With materials the box's faces alternate between slots A and C and the first operand's faces take material B, A where it is the second."""
    me = box_mesh(name)
    if materials:
        for m in (MATS["A"], MATS["C"]):
            me.materials.append(m)
        for i, p in enumerate(me.polygons):
            p.material_index = i % 2
    ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
    row[0] += 1
    t = gnlib.Tree(name)
    b = t.node("GeometryNodeMeshBoolean", operation=OPS[op], solver=solver)
    socks = [cube(t, *o) for o in operands]
    if materials:
        for k, mat in enumerate(("B", "A")[: len(socks)]):
            sm = t.node("GeometryNodeSetMaterial")
            sm.inputs["Material"].default_value = MATS[mat]
            t.link(socks[k], sm.inputs["Geometry"])
            socks[k] = sm.outputs[0]
    if op == "Difference":
        t.link(t.gin.outputs[0], b.inputs["Mesh 1"])
    else:
        socks = [t.gin.outputs[0]] + socks
    for s in reversed(socks):
        t.link(s, b.inputs["Mesh 2"])
    t.link(b.outputs["Mesh"], t.gout.inputs[0])
    if solver != "FLOAT":
        t.output("ie", b.outputs["Intersecting Edges"], "NodeSocketBool", "EDGE")
    t.attach(ob)


def cases():
    one = [((1.0, 1.0, 1.0), (0.75, 0.5, 0.25))]
    for op in OPS:
        case("Bool" + op, op, one)
    case("BoolDifferenceTwo", "Difference", one + [((0.5, 0.6, 2.0), (-0.9, -0.1, 0.0))])
    case("BoolUnionTwo", "Union", one + [((0.5, 0.6, 2.0), (-0.9, -0.1, 0.0))])
    case("BoolDifferenceMaterials", "Difference", one + [((0.5, 0.6, 2.0), (-0.9, -0.1, 0.0))], materials=True)
    case("BoolUnionMaterials", "Union", one, materials=True)
    case("BoolDifferenceManifold", "Difference", one, solver="MANIFOLD")
    case("BoolDifferenceFloat", "Difference", one, solver="FLOAT")
    case("BoolUnionFloat", "Union", one, solver="FLOAT")


cases()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "boolean_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "boolean_b52.json"))

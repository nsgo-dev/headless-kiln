# Builds testdata/curve/hairmod_b52.blend, Curves objects whose Geometry Nodes modifiers change their curves: passed through, moved, resampled, subdivided and given a radius in two modifiers, trimmed as poly curves, made into a mesh, points or instances, joined with a curve and a mesh, and made from no curves; and hairmod_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_hairmod_fixtures.py -- <testdata dir>/curve
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
from curvelib import index, math, node, store  # noqa: E402

sc = bpy.context.scene
COUNTS = [5, 4, 3, 6]
row = [0]


def put(c, name, kind, domain, values):
    a = c.attributes.get(name) or c.attributes.new(name, kind, domain)
    key = {"FLOAT_COLOR": "color", "FLOAT_VECTOR": "vector", "FLOAT2": "vector"}.get(kind, "value")
    a.data.foreach_set(key, [x for v in values for x in (v if isinstance(v, (tuple, list)) else (v,))])


def hair(name, counts=COUNTS):
    """A Curves object of curves of counts points growing up from a unit square, with a radius, a point float, a curve integer and surface UVs."""
    c = bpy.data.hair_curves.new(name)
    if counts:
        c.add_curves(counts)
    n = 0
    for k, m in enumerate(counts):
        x, y = 0.3 * k, 0.2 * (k % 2)
        for i in range(m):
            c.points[n].position = (x + 0.05 * i * i, y - 0.03 * i, 0.25 * i)
            n += 1
    if counts:
        put(c, "radius", "FLOAT", "POINT", [0.01 + 0.002 * i for i in range(n)])
        put(c, "w", "FLOAT", "POINT", [0.5 * i - 1 for i in range(n)])
        put(c, "c", "INT", "CURVE", [3 * k + 1 for k in range(len(counts))])
        put(c, "surface_uv_coordinate", "FLOAT2", "CURVE", [(0.2 * k, 0.1 + 0.15 * k) for k in range(len(counts))])
    ob = bpy.data.objects.new(name, c)
    ob.location = (row[0] * 4, 0, 0)
    ob.rotation_euler = (0.2, 0, 0.4 * row[0])
    row[0] += 1
    sc.collection.objects.link(ob)
    return ob, c


def modifier(ob, name, build):
    t = gnlib.Tree(name)
    t.link(build(t, t.gin.outputs[0]), t.gout.inputs[0])
    t.attach(ob)


def spline_param(t):
    return t.node("GeometryNodeSplineParameter").outputs["Factor"]


def offset(t, g):
    v = t.node("ShaderNodeVectorMath", operation="SCALE")
    v.inputs[0].default_value = (0.1, -0.2, 0.3)
    t.link(spline_param(t), v.inputs["Scale"])
    g = node(t, g, "GeometryNodeSetPosition", links={"Offset": v.outputs[0]})
    return store(t, g, "len", t.node("GeometryNodeSplineLength").outputs["Length"], "FLOAT", "CURVE")


def resample(t, g):
    return node(t, g, "GeometryNodeResampleCurve", inputs={"Count": 4})


def to_mesh(t, g):
    prof = t.node("GeometryNodeCurvePrimitiveCircle")
    prof.inputs["Resolution"].default_value = 4
    prof.inputs["Radius"].default_value = 0.05
    return node(t, g, "GeometryNodeCurveToMesh", links={"Profile Curve": prof.outputs["Curve"]})


def to_points(t, g):
    return node(t, g, "GeometryNodeCurveToPoints", inputs={"Count": 3})


def trim(t, g):
    n = t.node("GeometryNodeTrimCurve", mode="FACTOR")
    n.inputs["Start"].default_value = 0.2
    n.inputs["End"].default_value = 0.8
    t.link(g, n.inputs["Curve"])
    return n.outputs[0]


def join(t, g):
    line = t.node("GeometryNodeCurvePrimitiveLine")
    line.inputs["End"].default_value = (0, 0, 2)
    cube = t.node("GeometryNodeMeshCube")
    cube.inputs["Size"].default_value = (0.2, 0.2, 0.2)
    j = t.node("GeometryNodeJoinGeometry")
    for s in (g, line.outputs[0], cube.outputs["Mesh"]):
        t.link(s, j.inputs[0])
    return j.outputs[0]


def instances(t, g):
    cube = t.node("GeometryNodeMeshCube")
    cube.inputs["Size"].default_value = (0.05, 0.05, 0.05)
    n = t.node("GeometryNodeInstanceOnPoints")
    t.link(g, n.inputs["Points"])
    t.link(cube.outputs["Mesh"], n.inputs["Instance"])
    return n.outputs[0]


def from_nothing(t, g):
    line = t.node("GeometryNodeCurvePrimitiveLine")
    line.inputs["Start"].default_value = (0, 0, 0)
    line.inputs["End"].default_value = (0.5, 0.5, 1)
    j = t.node("GeometryNodeJoinGeometry")
    t.link(g, j.inputs[0])
    t.link(line.outputs[0], j.inputs[0])
    return j.outputs[0]


for name, build in {"Pass": lambda t, g: g, "Offset": offset, "Resample": resample, "ToMesh": to_mesh, "ToPoints": to_points, "Join": join, "Instances": instances}.items():
    ob, _ = hair(name)
    modifier(ob, name, build)

ob, _ = hair("Stack")
modifier(ob, "StackSubdivide", lambda t, g: node(t, g, "GeometryNodeSubdivideCurve", inputs={"Cuts": 1}))
modifier(ob, "StackRadius", lambda t, g: store(t, node(t, g, "GeometryNodeSetCurveRadius", inputs={"Radius": 0.02}), "r", index(t), "FLOAT"))

ob, c = hair("Poly")
c.set_types(type="POLY")
put(c, "cyclic", "BOOLEAN", "CURVE", [False, True, False, False])
modifier(ob, "Poly", trim)

ob, _ = hair("Empty", [])
modifier(ob, "Empty", from_nothing)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "hairmod_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "hairmod_b52.json"), types=("CURVES",))

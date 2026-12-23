# Helpers the curve fixture scripts share: objects whose node trees build curves, and the source curves they start from.
import gnlib

row = [0]


def obj(name, build):
    """An object whose tree outputs what build(tree) returns."""
    me = gnlib.test_mesh(name)
    ob = gnlib.add_object(name, me, (row[0] * 8, 0, 0))
    row[0] += 1
    t = gnlib.Tree(name)
    t.link(build(t), t.gout.inputs[0])
    t.attach(ob)


def node(t, g, idname, props=None, inputs=None, links=None):
    """Adds node idname after geometry g with props and inputs set and links linked to its inputs, and returns its geometry output."""
    n = t.node(idname, **(props or {}))
    for k, v in (inputs or {}).items():
        n.inputs[k].default_value = v
    for k, s in (links or {}).items():
        t.link(s, n.inputs[k])
    t.link(g, n.inputs[0])
    return n.outputs[0]


def store(t, g, name, socket, dtype, domain="POINT"):
    return node(t, g, "GeometryNodeStoreNamedAttribute", {"data_type": dtype, "domain": domain}, {"Name": name}, {"Value": socket})


def math(t, op, a, b):
    n = t.node("ShaderNodeMath", operation=op)
    t.link(a, n.inputs[0]) if not isinstance(a, (int, float)) else setattr(n.inputs[0], "default_value", a)
    t.link(b, n.inputs[1]) if not isinstance(b, (int, float)) else setattr(n.inputs[1], "default_value", b)
    return n.outputs[0]


def index(t):
    return t.node("GeometryNodeInputIndex").outputs[0]


# Sources: an open poly spiral of six points, a closed poly quadrilateral out of plane, a two-point Bezier segment and a three-point spiral, each with its point index stored as f.
def spiral(t, res=4, rot=1.25):
    n = t.node("GeometryNodeCurveSpiral")
    n.inputs["Resolution"].default_value = res
    n.inputs["Rotations"].default_value = rot
    n.inputs["End Radius"].default_value = 3
    return store(t, n.outputs[0], "f", index(t), "FLOAT")


def quad(t):
    n = t.node("GeometryNodeCurvePrimitiveQuadrilateral", mode="POINTS")
    for k, v in (("Point 1", (0, 0, 0)), ("Point 2", (3, 0, 0)), ("Point 3", (4, 2, 1)), ("Point 4", (0.5, 1, 0))):
        n.inputs[k].default_value = v
    return store(t, n.outputs[0], "f", index(t), "FLOAT")


def bez(t):
    n = t.node("GeometryNodeCurvePrimitiveBezierSegment")
    n.inputs["Resolution"].default_value = 3
    for k, v in (("Start", (-1, 0, 0)), ("Start Handle", (-0.5, 1, 0.5)), ("End Handle", (0.5, -1, 0)), ("End", (1, 0.2, 0.3))):
        n.inputs[k].default_value = v
    return store(t, n.outputs[0], "f", index(t), "FLOAT")


def spiral3(t):
    return spiral(t, 2, 1)


SOURCES = {"Spiral": spiral, "Quad": quad, "Bez": bez, "Spiral3": spiral3}
TYPES = {"Poly": "POLY", "Bezier": "BEZIER", "NURBS": "NURBS", "CR": "CATMULL_ROM"}


def to(t, g, ty, sel=None):
    return node(t, g, "GeometryNodeCurveSplineType", {"spline_type": TYPES[ty]}, links={"Selection": sel} if sel is not None else None)


def handles(t, g, ty, sides=("LEFT", "RIGHT"), sel=None):
    return node(t, g, "GeometryNodeCurveSetHandles", {"handle_type": ty, "mode": set(sides)}, links={"Selection": sel} if sel is not None else None)


def joined(t):
    """A Bezier spiral with automatic handles of resolution 2, the closed poly quadrilateral, a poly spiral, a NURBS spiral and a Catmull-Rom spiral, joined."""
    j = t.node("GeometryNodeJoinGeometry")
    parts = [node(t, handles(t, to(t, spiral(t), "Bezier"), "AUTO"), "GeometryNodeSetSplineResolution", inputs={"Resolution": 2}), quad(t), spiral(t, 3, 0.8), to(t, spiral(t, 5, 1.1), "NURBS"), to(t, spiral(t, 3, 0.9), "CR")]
    for p in reversed(parts):
        t.link(p, j.inputs[0])
    return j.outputs[0]

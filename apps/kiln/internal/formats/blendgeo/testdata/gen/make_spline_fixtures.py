# Builds testdata/spline_b52.blend, objects whose Geometry Nodes modifiers read and set the curves of GN-3: Set Spline Type between every pair of types, Set Handle Type and Set Handle Positions, the curve inputs (Spline Parameter, Spline Length, Curve Length, Tangent, Endpoint and Handle Type Selection, Spline Resolution and Cyclic, Curve Tilt and Handle Positions) and the spline setters (Set Curve Radius and Tilt, Set Spline Cyclic and Resolution, Set NURBS Order and Weight); and spline_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_spline_fixtures.py -- <testdata dir>
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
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


def conversions():
    for sn in ("Spiral", "Quad", "Bez"):
        for tn in TYPES:
            obj("Type%s%s" % (sn, tn), lambda t, sn=sn, tn=tn: to(t, SOURCES[sn](t), tn))
    for sn in ("Spiral", "Quad", "Bez", "Spiral3"):
        obj("Type%sNURBSBezier" % sn, lambda t, sn=sn: to(t, to(t, SOURCES[sn](t), "NURBS"), "Bezier"))
        obj("Type%sCRBezier" % sn, lambda t, sn=sn: to(t, to(t, SOURCES[sn](t), "CR"), "Bezier"))
        obj("Type%sCRNURBS" % sn, lambda t, sn=sn: to(t, to(t, SOURCES[sn](t), "CR"), "NURBS"))
    # An open NURBS curve with normal knots: the closed quadrilateral's, opened.
    obj("TypeQuadOpenNURBSBezier", lambda t: to(t, node(t, to(t, quad(t), "NURBS"), "GeometryNodeSetSplineCyclic", inputs={"Cyclic": False}), "Bezier"))
    obj("TypeSpiralBezierAutoNURBS", lambda t: to(t, handles(t, to(t, spiral(t), "Bezier"), "AUTO"), "NURBS"))
    # Only some curves of several: in place, and changing point counts.
    obj("TypeJoinedSelectPoly", lambda t: to(t, joined(t), "Poly", math(t, "LESS_THAN", index(t), 1)))
    obj("TypeJoinedSelectNURBS", lambda t: to(t, joined(t), "NURBS", math(t, "GREATER_THAN", index(t), 1.5)))


def joined(t):
    """A Bezier spiral with automatic handles of resolution 2, the closed poly quadrilateral, a poly spiral, a NURBS spiral and a Catmull-Rom spiral, joined."""
    j = t.node("GeometryNodeJoinGeometry")
    parts = [node(t, handles(t, to(t, spiral(t), "Bezier"), "AUTO"), "GeometryNodeSetSplineResolution", inputs={"Resolution": 2}), quad(t), spiral(t, 3, 0.8), to(t, spiral(t, 5, 1.1), "NURBS"), to(t, spiral(t, 3, 0.9), "CR")]
    for p in reversed(parts):
        t.link(p, j.inputs[0])
    return j.outputs[0]


def handle_cases():
    for sn in ("Spiral", "Quad"):
        obj("Handles%sAuto" % sn, lambda t, sn=sn: handles(t, to(t, SOURCES[sn](t), "Bezier"), "AUTO"))
    obj("HandlesSpiralAutoLeft", lambda t: handles(t, to(t, spiral(t), "Bezier"), "AUTO", ("LEFT",)))
    obj("HandlesSpiralAlign", lambda t: handles(t, to(t, spiral(t), "Bezier"), "ALIGN"))
    obj("HandlesSpiralAutoVector", lambda t: handles(t, handles(t, to(t, spiral(t), "Bezier"), "AUTO"), "VECTOR"))
    obj("HandlesSpiralAutoOdd", lambda t: handles(t, to(t, spiral(t), "Bezier"), "AUTO", sel=math(t, "MODULO", index(t), 2)))
    obj("HandlesBezAutoLeft", lambda t: handles(t, bez(t), "AUTO", ("LEFT",)))
    obj("HandlesBezVectorRight", lambda t: handles(t, bez(t), "VECTOR", ("RIGHT",)))
    sp = "GeometryNodeSetCurveHandlePositions"
    obj("HandlePosBezOffsetLeft", lambda t: node(t, bez(t), sp, {"mode": "LEFT"}, {"Offset": (0, 0, 1)}))
    obj("HandlePosSpiralAutoRight", lambda t: node(t, handles(t, to(t, spiral(t), "Bezier"), "AUTO"), sp, {"mode": "RIGHT"}, {"Offset": (0, 0, 1)}))
    obj("HandlePosSpiralVectorRight", lambda t: node(t, to(t, spiral(t), "Bezier"), sp, {"mode": "RIGHT"}, {"Offset": (0, 0, 1)}))
    obj("HandlePosSpiralFreeRight", lambda t: node(t, handles(t, to(t, spiral(t), "Bezier"), "FREE"), sp, {"mode": "RIGHT"}, {"Offset": (0, 0, 1)}))

    def linked(t):
        g = handles(t, to(t, spiral(t), "Bezier"), "ALIGN")
        pos = t.node("GeometryNodeInputPosition").outputs[0]
        up = t.node("ShaderNodeVectorMath", operation="ADD")
        t.link(pos, up.inputs[0])
        up.inputs[1].default_value = (0.3, 0, 0.5)
        return node(t, g, sp, {"mode": "LEFT"}, links={"Position": up.outputs[0], "Selection": math(t, "LESS_THAN", index(t), 3)})
    obj("HandlePosSpiralAlignLinked", linked)


def inputs():
    def build(t):
        g = joined(t)
        sp = t.node("GeometryNodeSplineParameter")
        g = store(t, g, "factor", sp.outputs["Factor"], "FLOAT")
        g = store(t, g, "length", sp.outputs["Length"], "FLOAT")
        g = store(t, g, "index", sp.outputs["Index"], "INT")
        sp = t.node("GeometryNodeSplineParameter")
        g = store(t, g, "curve_factor", sp.outputs["Factor"], "FLOAT", "CURVE")
        g = store(t, g, "curve_length", sp.outputs["Length"], "FLOAT", "CURVE")
        g = store(t, g, "tangent", t.node("GeometryNodeInputTangent").outputs[0], "FLOAT_VECTOR")
        sl = t.node("GeometryNodeSplineLength")
        g = store(t, g, "spline_length", sl.outputs["Length"], "FLOAT", "CURVE")
        g = store(t, g, "point_count", sl.outputs["Point Count"], "INT", "CURVE")
        g = store(t, g, "point_spline_length", sl.outputs["Length"], "FLOAT")
        cl = t.node("GeometryNodeCurveLength")
        t.link(joined(t), cl.inputs[0])
        g = store(t, g, "total", cl.outputs[0], "FLOAT", "CURVE")
        es = t.node("GeometryNodeCurveEndpointSelection")
        es.inputs["Start Size"].default_value = 2
        t.link(index(t), es.inputs["End Size"])
        g = store(t, g, "ends", es.outputs[0], "BOOLEAN")
        for ty, sides in (("AUTO", {"LEFT"}), ("FREE", {"LEFT", "RIGHT"}), ("VECTOR", {"RIGHT"})):
            hs = t.node("GeometryNodeCurveHandleTypeSelection", handle_type=ty, mode=sides)
            g = store(t, g, "select_" + ty.lower(), hs.outputs[0], "BOOLEAN")
        g = store(t, g, "resolution_in", t.node("GeometryNodeInputSplineResolution").outputs[0], "INT", "CURVE")
        g = store(t, g, "cyclic_in", t.node("GeometryNodeInputSplineCyclic").outputs[0], "BOOLEAN")
        g = store(t, g, "tilt_in", t.node("GeometryNodeInputCurveTilt").outputs[0], "FLOAT")
        for rel in (False, True):
            hp = t.node("GeometryNodeInputCurveHandlePositions")
            hp.inputs["Relative"].default_value = rel
            g = store(t, g, "left_%d" % rel, hp.outputs["Left"], "FLOAT_VECTOR")
            g = store(t, g, "right_%d" % rel, hp.outputs["Right"], "FLOAT_VECTOR")
        return g
    obj("Inputs", build)


def setters():
    def build(t):
        g = joined(t)
        odd = math(t, "MODULO", index(t), 2)
        g = node(t, g, "GeometryNodeSetCurveRadius", links={"Selection": odd, "Radius": math(t, "MULTIPLY", index(t), 0.5)})
        g = node(t, g, "GeometryNodeSetCurveTilt", links={"Selection": odd, "Tilt": index(t)})
        g = node(t, g, "GeometryNodeSetSplineCyclic", links={"Selection": odd, "Cyclic": odd})
        g = node(t, g, "GeometryNodeSetSplineResolution", links={"Selection": odd, "Resolution": math(t, "SUBTRACT", index(t), 2)})
        g = node(t, g, "GeometryNodeSetNURBSOrder", links={"Selection": odd, "Order": math(t, "MULTIPLY", index(t), 2)})
        g = node(t, g, "GeometryNodeSetNURBSWeight", links={"Selection": odd, "Weight": math(t, "SUBTRACT", index(t), 3)})
        return g
    obj("Setters", build)


conversions()
handle_cases()
inputs()
setters()
bpy.context.view_layer.update()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "spline_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "spline_b52.json"))

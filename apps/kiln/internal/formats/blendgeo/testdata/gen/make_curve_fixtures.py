# Builds testdata/curve/curve_b52.blend, objects whose Geometry Nodes modifiers make the curve primitives of GN-3 (Curve Line, Circle, Arc, Bezier Segment, Quadrilateral, Quadratic Bezier, Spiral and Star) in each of their modes, and Curve to Mesh of them; and curve_b52.json, the whole geometry set Blender evaluates for each, the primitives' other outputs stored as point attributes.
#
#   timeout 300 Blender -b --factory-startup --python make_curve_fixtures.py -- <testdata dir>/curve
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
row = [0]

OUTPUT_TYPES = {"Center": "NodeSocketVector", "Normal": "NodeSocketVector", "Radius": "NodeSocketFloat", "Outer Points": "NodeSocketBool"}


def primitive(name, idname, props=None, inputs=None, mesh=False):
    """An object whose tree outputs a curve primitive, or with mesh set Curve to Mesh of it, its other outputs stored on the points."""
    me = gnlib.test_mesh(name)
    ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
    row[0] += 1
    t = gnlib.Tree(name)
    n = t.node(idname, **(props or {}))
    for k, v in (inputs or {}).items():
        n.inputs[k].default_value = v
    geo = n.outputs[0]
    if mesh:
        c2m = t.node("GeometryNodeCurveToMesh")
        t.link(geo, c2m.inputs["Curve"])
        geo = c2m.outputs[0]
    t.link(geo, t.gout.inputs[0])
    for out in n.outputs[1:]:
        if out.enabled and out.name in OUTPUT_TYPES:
            t.output(out.name.lower().replace(" ", "_"), out, OUTPUT_TYPES[out.name])
    t.attach(ob)


def lines():
    primitive("LinePoints", "GeometryNodeCurvePrimitiveLine", {"mode": "POINTS"}, {"Start": (0.5, -1, 0.25), "End": (2, 1, 1.5)})
    primitive("LineDirection", "GeometryNodeCurvePrimitiveLine", {"mode": "DIRECTION"}, {"Start": (0.5, -1, 0.25), "Direction": (1, 2, -0.5), "Length": 2.5})
    primitive("LineDirectionZero", "GeometryNodeCurvePrimitiveLine", {"mode": "DIRECTION"}, {"Start": (1, 1, 1), "Direction": (0, 0, 0), "Length": 2})


def circles():
    primitive("CircleRadius", "GeometryNodeCurvePrimitiveCircle", {"mode": "RADIUS"}, {"Resolution": 7, "Radius": 1.5})
    primitive("CircleThree", "GeometryNodeCurvePrimitiveCircle", {"mode": "RADIUS"}, {"Resolution": 2, "Radius": 1})
    primitive("CirclePoints", "GeometryNodeCurvePrimitiveCircle", {"mode": "POINTS"}, {"Resolution": 9, "Point 1": (-1, 0.2, 0), "Point 2": (0.3, 1.5, 0.5), "Point 3": (1.2, -0.4, 0.2)})
    primitive("CirclePointsLine", "GeometryNodeCurvePrimitiveCircle", {"mode": "POINTS"}, {"Resolution": 5, "Point 1": (0, 0, 0), "Point 2": (1, 1, 1), "Point 3": (2, 2, 2)})


def arcs():
    primitive("ArcRadius", "GeometryNodeCurveArc", {"mode": "RADIUS"}, {"Resolution": 6, "Radius": 1.5, "Start Angle": 0.4, "Sweep Angle": 2.5})
    primitive("ArcRadiusCenter", "GeometryNodeCurveArc", {"mode": "RADIUS"}, {"Resolution": 5, "Radius": 1, "Start Angle": -0.5, "Sweep Angle": 4, "Connect Center": True})
    primitive("ArcRadiusNegative", "GeometryNodeCurveArc", {"mode": "RADIUS"}, {"Resolution": 4, "Radius": 2, "Start Angle": 1, "Sweep Angle": -2})
    primitive("ArcRadiusFull", "GeometryNodeCurveArc", {"mode": "RADIUS"}, {"Resolution": 8, "Radius": 1, "Sweep Angle": 7})
    primitive("ArcPoints", "GeometryNodeCurveArc", {"mode": "POINTS"}, {"Resolution": 7, "Start": (-1, 0, 0.2), "Middle": (0.2, 1.5, 0), "End": (1.3, 0.1, -0.3)})
    primitive("ArcPointsInvert", "GeometryNodeCurveArc", {"mode": "POINTS"}, {"Resolution": 6, "Start": (-1, 0, 0), "Middle": (0, 1, 0), "End": (1, 0, 0), "Invert Arc": True, "Offset Angle": 0.3})
    primitive("ArcPointsCenter", "GeometryNodeCurveArc", {"mode": "POINTS"}, {"Resolution": 4, "Start": (-1, 0, 0), "Middle": (0, 2, 0), "End": (1, 0, 0), "Connect Center": True})
    primitive("ArcPointsLine", "GeometryNodeCurveArc", {"mode": "POINTS"}, {"Resolution": 4, "Start": (0, 0, 0), "Middle": (1, 1, 0), "End": (2, 2, 0)})
    primitive("ArcRadiusInvert", "GeometryNodeCurveArc", {"mode": "RADIUS"}, {"Resolution": 5, "Radius": 1, "Start Angle": 0.4, "Sweep Angle": 2, "Invert Arc": True})
    primitive("ArcRadiusInvertNegative", "GeometryNodeCurveArc", {"mode": "RADIUS"}, {"Resolution": 5, "Radius": 1.5, "Start Angle": 0.4, "Sweep Angle": -1.5, "Invert Arc": True})
    primitive("ArcPointsOffset", "GeometryNodeCurveArc", {"mode": "POINTS"}, {"Resolution": 5, "Start": (-1, 0, 0.3), "Middle": (0, 1.2, 0), "End": (1, 0.2, 0), "Offset Angle": 0.3})
    primitive("ArcPointsLineOff", "GeometryNodeCurveArc", {"mode": "POINTS"}, {"Resolution": 5, "Start": (0, 0, 0), "Middle": (0.5, 0.5, 0), "End": (2, 2, 0)})
    primitive("ArcPointsLineOutside", "GeometryNodeCurveArc", {"mode": "POINTS"}, {"Resolution": 5, "Start": (0, 0, 0), "Middle": (3, 0, 0), "End": (2, 0, 0)})
    primitive("ArcPointsLineBehind", "GeometryNodeCurveArc", {"mode": "POINTS"}, {"Resolution": 4, "Start": (0, 0, 0), "Middle": (-1, -1, 0), "End": (2, 2, 0)})


def beziers():
    primitive("BezierPosition", "GeometryNodeCurvePrimitiveBezierSegment", {"mode": "POSITION"}, {"Resolution": 5, "Start": (-1, 0, 0), "Start Handle": (-0.5, 1, 0.5), "End Handle": (0.5, -1, 0), "End": (1, 0.2, 0.3)})
    primitive("BezierOffset", "GeometryNodeCurvePrimitiveBezierSegment", {"mode": "OFFSET"}, {"Resolution": 3, "Start": (-1, 0, 0), "Start Handle": (0.5, 1, 0.5), "End Handle": (0.5, -1, 0), "End": (1, 0.2, 0.3)})
    primitive("Quadratic", "GeometryNodeCurveQuadraticBezier", None, {"Resolution": 6, "Start": (-1, 0, 0.5), "Middle": (0.2, 2, 0), "End": (1.5, -0.3, 0.2)})


def quads():
    primitive("QuadRectangle", "GeometryNodeCurvePrimitiveQuadrilateral", {"mode": "RECTANGLE"}, {"Width": 2.5, "Height": 1.5})
    primitive("QuadParallelogram", "GeometryNodeCurvePrimitiveQuadrilateral", {"mode": "PARALLELOGRAM"}, {"Width": 2, "Height": 1.2, "Offset": 0.7})
    primitive("QuadTrapezoid", "GeometryNodeCurvePrimitiveQuadrilateral", {"mode": "TRAPEZOID"}, {"Bottom Width": 3, "Top Width": 1.5, "Height": 1.2, "Offset": 0.4})
    primitive("QuadKite", "GeometryNodeCurvePrimitiveQuadrilateral", {"mode": "KITE"}, {"Width": 2, "Bottom Height": 2.5, "Top Height": 0.8})
    primitive("QuadPoints", "GeometryNodeCurvePrimitiveQuadrilateral", {"mode": "POINTS"}, {"Point 1": (-1, -1, 0.2), "Point 2": (1.5, -0.8, 0), "Point 3": (1, 1, 0.4), "Point 4": (-0.7, 1.2, 0)})


def others():
    primitive("Spiral", "GeometryNodeCurveSpiral", None, {"Resolution": 7, "Rotations": 1.7, "Start Radius": 0.5, "End Radius": 1.5, "Height": 2})
    primitive("SpiralReverse", "GeometryNodeCurveSpiral", None, {"Resolution": 5, "Rotations": 2.3, "Start Radius": 1.2, "End Radius": 0.3, "Height": -1, "Reverse": True})
    primitive("Star", "GeometryNodeCurveStar", None, {"Points": 5, "Inner Radius": 0.6, "Outer Radius": 1.4, "Twist": 0.3})


def meshes():
    # Curve to Mesh without a profile: a wire through the evaluated points, closed for a cyclic curve.
    primitive("MeshLine", "GeometryNodeCurvePrimitiveLine", {"mode": "POINTS"}, {"Start": (0.5, -1, 0.25), "End": (2, 1, 1.5)}, mesh=True)
    primitive("MeshCircle", "GeometryNodeCurvePrimitiveCircle", {"mode": "RADIUS"}, {"Resolution": 7, "Radius": 1.5}, mesh=True)
    primitive("MeshBezier", "GeometryNodeCurvePrimitiveBezierSegment", {"mode": "POSITION"}, {"Resolution": 5, "Start": (-1, 0, 0), "Start Handle": (-0.5, 1, 0.5), "End Handle": (0.5, -1, 0), "End": (1, 0.2, 0.3)}, mesh=True)
    primitive("MeshStar", "GeometryNodeCurveStar", None, {"Points": 4}, mesh=True)


def stored(name, idname, props, inputs):
    """Curve to Mesh of a primitive carrying point and curve attributes of each type, to show how they reach the wire."""
    me = gnlib.test_mesh(name)
    ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
    row[0] += 1
    t = gnlib.Tree(name)
    n = t.node(idname, **props)
    for k, v in inputs.items():
        n.inputs[k].default_value = v
    geo = n.outputs[0]
    idx = t.node("GeometryNodeInputIndex").outputs[0]
    pos = t.node("GeometryNodeInputPosition").outputs[0]
    for dt, dom, attr, v in (("FLOAT", "POINT", "pf", idx), ("INT", "POINT", "pi", idx), ("BOOLEAN", "POINT", "pb", idx), ("FLOAT_VECTOR", "POINT", "pv", pos), ("QUATERNION", "POINT", "pq", None), ("FLOAT", "CURVE", "cf", 2.5), ("INT", "CURVE", "ci", 7), ("FLOAT", "POINT", "radius", idx), ("FLOAT", "POINT", "tilt", idx)):
        st = t.node("GeometryNodeStoreNamedAttribute", data_type=dt, domain=dom)
        st.inputs["Name"].default_value = attr
        t.link(geo, st.inputs[0])
        if isinstance(v, bpy.types.NodeSocket):
            t.link(v, st.inputs["Value"])
        elif v is not None:
            st.inputs["Value"].default_value = v
        geo = st.outputs[0]
    c2m = t.node("GeometryNodeCurveToMesh")
    t.link(geo, c2m.inputs["Curve"])
    t.link(c2m.outputs[0], t.gout.inputs[0])
    t.attach(ob)


def stored_meshes():
    stored("StoredBezier", "GeometryNodeCurvePrimitiveBezierSegment", {"mode": "POSITION"}, {"Resolution": 4, "Start": (-1, 0, 0), "Start Handle": (-0.5, 1, 0.5), "End Handle": (0.5, -1, 0), "End": (1, 0.2, 0.3)})
    stored("StoredStar", "GeometryNodeCurveStar", {}, {"Points": 3})


lines()
circles()
arcs()
beziers()
quads()
others()
meshes()
stored_meshes()
bpy.context.view_layer.update()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "curve_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "curve_b52.json"))

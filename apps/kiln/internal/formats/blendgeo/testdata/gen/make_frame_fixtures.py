# Builds testdata/curve/frame_b52.blend, objects whose Geometry Nodes modifiers read the frames of curves: the Normal input on curves of each type, tilted, in each normal mode and set by Set Curve Normal, Curve to Points in each of its modes with its Tangent, Normal and Rotation, Curve to Mesh with profile curves, caps and Scale, and Sample Curve by factor and length, on one curve or all; and frame_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_frame_fixtures.py -- <testdata dir>/curve
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
from curvelib import bez, handles, index, joined, math, node, obj, quad, spiral, store, to  # noqa: E402


def tilt(t, g):
    return node(t, g, "GeometryNodeSetCurveTilt", links={"Tilt": math(t, "MULTIPLY", index(t), 0.3)})


def normal_mode(t, g, mode, sel=None):
    n = t.node("GeometryNodeSetCurveNormal")
    t.link(g, n.inputs[0])
    n.inputs["Mode"].default_value = mode
    n.inputs["Normal"].default_value = (0, 0.6, 0.8)
    if sel is not None:
        t.link(sel, n.inputs["Selection"])
    return n.outputs[0]


def vertical(t):
    n = t.node("GeometryNodeCurvePrimitiveLine")
    n.inputs["End"].default_value = (0, 0, 2)
    return n.outputs[0]


def normals():
    def with_normal(src):
        return lambda t: store(t, src(t), "n", t.node("GeometryNodeInputNormal").outputs[0], "FLOAT_VECTOR")
    obj("NormalSpiral", with_normal(spiral))
    obj("NormalQuad", with_normal(quad))
    obj("NormalBezier", with_normal(lambda t: handles(t, to(t, spiral(t), "Bezier"), "AUTO")))
    obj("NormalBezierCyclic", with_normal(lambda t: handles(t, to(t, quad(t), "Bezier"), "AUTO")))
    obj("NormalNURBS", with_normal(lambda t: to(t, spiral(t), "NURBS")))
    obj("NormalCR", with_normal(lambda t: to(t, quad(t), "CR")))
    obj("NormalTilt", with_normal(lambda t: tilt(t, spiral(t))))
    obj("NormalTiltCyclic", with_normal(lambda t: tilt(t, handles(t, to(t, quad(t), "Bezier"), "AUTO"))))
    obj("NormalZUp", with_normal(lambda t: normal_mode(t, spiral(t), "Z Up")))
    obj("NormalFreeTilt", with_normal(lambda t: tilt(t, normal_mode(t, spiral(t), "Free"))))
    obj("NormalVertical", with_normal(vertical))
    obj("NormalJoinedModes", with_normal(lambda t: normal_mode(t, normal_mode(t, joined(t), "Free", math(t, "LESS_THAN", index(t), 2)), "Z Up", math(t, "GREATER_THAN", index(t), 3.5))))


def to_points():
    def points(src, mode, count=None, length=None):
        def build(t):
            n = t.node("GeometryNodeCurveToPoints", mode=mode)
            t.link(src(t), n.inputs[0])
            if count is not None:
                n.inputs["Count"].default_value = count
            if length is not None:
                n.inputs["Length"].default_value = length
            g = store(t, n.outputs[0], "rotation", n.outputs["Rotation"], "QUATERNION")
            g = store(t, g, "normal", n.outputs["Normal"], "FLOAT_VECTOR")
            return store(t, g, "tangent", n.outputs["Tangent"], "FLOAT_VECTOR")
        return build
    radius = lambda t: node(t, handles(t, to(t, spiral(t), "Bezier"), "AUTO"), "GeometryNodeSetCurveRadius", links={"Radius": math(t, "ADD", index(t), 0.5)})
    obj("PointsEvaluatedSpiral", points(spiral, "EVALUATED"))
    obj("PointsEvaluatedBezier", points(radius, "EVALUATED"))
    obj("PointsCountSpiral", points(spiral, "COUNT", 7))
    obj("PointsCountOne", points(spiral, "COUNT", 1))
    obj("PointsCountZero", points(spiral, "COUNT", 0))
    obj("PointsCountQuad", points(quad, "COUNT", 5))
    obj("PointsCountBezier", points(radius, "COUNT", 9))
    obj("PointsLengthSpiral", points(spiral, "LENGTH", length=2.0))
    obj("PointsLengthQuad", points(quad, "LENGTH", length=3.0))
    obj("PointsLengthJoined", points(joined, "LENGTH", length=1.3))


def profile_circle(t, res=4, r=0.5):
    n = t.node("GeometryNodeCurvePrimitiveCircle", mode="RADIUS")
    n.inputs["Resolution"].default_value = res
    n.inputs["Radius"].default_value = r
    return store(t, n.outputs[0], "q", index(t), "FLOAT")


def profile_line(t, a=(0, 0, 0), b=(0, 0.5, 0.2)):
    n = t.node("GeometryNodeCurvePrimitiveLine")
    n.inputs["Start"].default_value = a
    n.inputs["End"].default_value = b
    return n.outputs[0]


def bent(t):
    n = t.node("GeometryNodeCurvePrimitiveQuadrilateral", mode="POINTS")
    for k, v in (("Point 1", (0, 0, 0)), ("Point 2", (2, 0, 0)), ("Point 3", (3, 1, 0.5)), ("Point 4", (3, 3, 0))):
        n.inputs[k].default_value = v
    g = node(t, n.outputs[0], "GeometryNodeSetSplineCyclic", inputs={"Cyclic": False})
    g = store(t, g, "m", index(t), "FLOAT")
    return store(t, g, "c", index(t), "INT", "CURVE")


def to_mesh():
    def swept(main, profile, caps=False, scale=None):
        def build(t):
            n = t.node("GeometryNodeCurveToMesh")
            t.link(main(t), n.inputs[0])
            t.link(profile(t), n.inputs["Profile Curve"])
            n.inputs["Fill Caps"].default_value = caps
            if scale is not None:
                t.link(scale(t), n.inputs["Scale"])
            return n.outputs[0]
        return build

    def two(a, b):
        def build(t):
            j = t.node("GeometryNodeJoinGeometry")
            t.link(b(t), j.inputs[0])
            t.link(a(t), j.inputs[0])
            return j.outputs[0]
        return build
    obj("MeshBentCircle", swept(bent, profile_circle))
    obj("MeshBentCircleCaps", swept(bent, lambda t: profile_circle(t, 3), True))
    obj("MeshQuadLine", swept(quad, profile_line, True))
    obj("MeshBentScale", swept(bent, profile_circle, scale=lambda t: math(t, "ADD", index(t), 0.5)))
    obj("MeshBezierTilt", swept(lambda t: tilt(t, handles(t, to(t, spiral(t), "Bezier"), "AUTO")), lambda t: profile_circle(t, 5, 0.3)))
    obj("MeshBezierProfile", swept(bent, lambda t: bez(t)))
    obj("MeshCyclicCaps", swept(quad, lambda t: profile_circle(t, 3), True))
    obj("MeshMulti", swept(two(bent, lambda t: profile_line(t, (5, 0, 0), (5, 2, 0))), two(profile_circle, profile_line), True))


def sampling():
    def sampled(mode, all_curves, where, curve_index, data_type="FLOAT"):
        def build(t):
            line = t.node("GeometryNodeMeshLine")
            line.inputs["Count"].default_value = 9
            sc = t.node("GeometryNodeSampleCurve", mode=mode, use_all_curves=all_curves, data_type=data_type)
            t.link(joined(t), sc.inputs[0])
            value = index(t) if data_type == "FLOAT" else t.node("GeometryNodeInputPosition").outputs[0]
            t.link(value, sc.inputs["Value"])
            t.link(where(t), sc.inputs["Factor" if mode == "FACTOR" else "Length"])
            if curve_index is not None:
                t.link(curve_index(t), sc.inputs["Curve Index"])
            g = line.outputs[0]
            for name, dt in (("Value", "FLOAT" if data_type == "FLOAT" else "FLOAT_VECTOR"), ("Position", "FLOAT_VECTOR"), ("Tangent", "FLOAT_VECTOR"), ("Normal", "FLOAT_VECTOR")):
                g = store(t, g, "sample_" + name.lower(), sc.outputs[name], dt)
            return g
        return build
    factor = lambda t: math(t, "SUBTRACT", math(t, "MULTIPLY", index(t), 0.17), 0.2)
    length = lambda t: math(t, "SUBTRACT", math(t, "MULTIPLY", index(t), 2.3), 1)
    obj("SampleFactor", sampled("FACTOR", False, factor, lambda t: math(t, "MODULO", index(t), 5)))
    obj("SampleLength", sampled("LENGTH", False, length, lambda t: math(t, "SUBTRACT", index(t), 2), "FLOAT_VECTOR"))
    obj("SampleAllFactor", sampled("FACTOR", True, factor, None))
    obj("SampleAllLength", sampled("LENGTH", True, lambda t: math(t, "MULTIPLY", index(t), 4.1), None))


normals()
to_points()
sampling()
to_mesh()
bpy.context.view_layer.update()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "frame_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "frame_b52.json"))

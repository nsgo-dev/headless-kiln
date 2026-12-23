# Builds testdata/edit_b52.blend, objects whose Geometry Nodes modifiers edit curves: Reverse Curve, Resample Curve in each mode, Subdivide Curve and Trim Curve by factor and length, on curves of each type with handles of each type, selected in part; and edit_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_edit_fixtures.py -- <testdata dir>
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
from curvelib import handles, index, joined, math, node, obj, quad, spiral, to  # noqa: E402


def equal(t, i):
    n = t.node("FunctionNodeCompare", data_type="INT", operation="EQUAL")
    t.link(index(t), n.inputs[0])
    n.inputs[1].default_value = i
    return n.outputs[0]


def typed(pattern):
    """A Bezier curve whose points have the left and right handle types of pattern, made from a source."""
    def build(t, src=spiral):
        g = to(t, src(t), "Bezier")
        for i, (left, right) in enumerate(pattern):
            g = handles(t, g, left, ("LEFT",), sel=equal(t, i))
            g = handles(t, g, right, ("RIGHT",), sel=equal(t, i))
        return node(t, g, "GeometryNodeSetCurveTilt", links={"Tilt": math(t, "MULTIPLY", index(t), 0.4)})
    return build


mixed = typed([("FREE", "AUTO"), ("AUTO", "VECTOR"), ("VECTOR", "ALIGN"), ("ALIGN", "FREE"), ("AUTO", "AUTO"), ("VECTOR", "VECTOR")])
mixed2 = typed([("ALIGN", "VECTOR"), ("VECTOR", "AUTO"), ("FREE", "ALIGN"), ("AUTO", "FREE"), ("AUTO", "VECTOR"), ("ALIGN", "AUTO")])


def auto(src):
    return lambda t: handles(t, to(t, src(t), "Bezier"), "AUTO")


def weighted(t):
    return node(t, joined(t), "GeometryNodeSetNURBSWeight", links={"Weight": math(t, "ADD", index(t), 0.5)})


def two(t):
    """A mixed Bezier curve, an automatic Bezier quadrilateral, a weighted NURBS spiral and a NURBS spiral, joined."""
    j = t.node("GeometryNodeJoinGeometry")
    w = node(t, to(t, spiral(t, 3, 0.8), "NURBS"), "GeometryNodeSetNURBSWeight", links={"Weight": math(t, "ADD", index(t), 0.5)})
    for p in reversed([mixed(t), auto(quad)(t), w, to(t, spiral(t), "NURBS")]):
        t.link(p, j.inputs[0])
    return j.outputs[0]


def short(t):
    n = t.node("GeometryNodeCurvePrimitiveLine")
    n.inputs["End"].default_value = (1, 0, 0)
    return n.outputs[0]


def curve_index(t, op, v):
    return math(t, op, index(t), v)


def sources():
    obj("SourceMixed2", mixed2)
    obj("SourceMixedQuad", lambda t: mixed(t, quad))
    obj("SourceMixed2Quad", lambda t: mixed2(t, quad))


def reverse():
    def rev(src, sel=None):
        return lambda t: node(t, src(t), "GeometryNodeReverseCurve", links={"Selection": sel(t)} if sel else None)
    obj("ReverseMixed", rev(mixed))
    obj("ReverseQuad", rev(quad))
    obj("ReverseJoined", rev(joined, lambda t: curve_index(t, "GREATER_THAN", 1.5)))
    obj("ReverseWeighted", rev(weighted))


def resample():
    def res(src, mode, count=None, length=None, keep=None, sel=None):
        def build(t):
            n = t.node("GeometryNodeResampleCurve")
            if keep is not None:
                n.keep_last_segment = keep
            t.link(src(t), n.inputs[0])
            n.inputs["Mode"].default_value = mode
            for key, v in (("Count", count), ("Length", length)):
                if callable(v):
                    t.link(v(t), n.inputs[key])
                elif v is not None:
                    n.inputs[key].default_value = v
            if sel:
                t.link(sel(t), n.inputs["Selection"])
            return n.outputs[0]
        return build
    obj("ResampleEvaluatedBezier", res(mixed, "Evaluated"))
    obj("ResampleEvaluatedWeighted", res(weighted, "Evaluated"))
    obj("ResampleCountSpiral", res(spiral, "Count", count=4))
    obj("ResampleCountQuad", res(quad, "Count", count=5))
    obj("ResampleCountOne", res(spiral, "Count", count=1))
    obj("ResampleCountZero", res(spiral, "Count", count=0))
    obj("ResampleCountField", res(joined, "Count", count=lambda t: math(t, "ADD", index(t), 2)))
    obj("ResampleLengthSpiral", res(spiral, "Length", length=2.0))
    obj("ResampleLengthQuad", res(quad, "Length", length=3.0))
    obj("ResampleLengthField", res(joined, "Length", length=lambda t: math(t, "ADD", index(t), 0.7)))
    obj("ResampleShortKeep", res(short, "Length", length=2.0))
    obj("ResampleShortNoKeep", res(short, "Length", length=2.0, keep=False))
    obj("ResampleJoinedSelected", res(joined, "Count", count=3, sel=lambda t: curve_index(t, "GREATER_THAN", 1.5)))
    obj("ResampleTwoSelected", res(two, "Count", count=3, sel=lambda t: curve_index(t, "LESS_THAN", 2.5)))


def subdivide():
    def sub(src, cuts):
        def build(t):
            n = t.node("GeometryNodeSubdivideCurve")
            t.link(src(t), n.inputs[0])
            if callable(cuts):
                t.link(cuts(t), n.inputs["Cuts"])
            else:
                n.inputs["Cuts"].default_value = cuts
            return n.outputs[0]
        return build
    obj("SubdivideSpiral", sub(spiral, 2))
    obj("SubdivideQuadField", sub(quad, index))
    obj("SubdivideNegative", sub(spiral, -2))
    obj("SubdivideMixed", sub(mixed, 1))
    obj("SubdivideMixed2", sub(mixed2, 2))
    obj("SubdivideMixedAlternate", sub(mixed, lambda t: math(t, "MODULO", index(t), 2)))
    obj("SubdivideMixedNone", sub(mixed, 0))
    obj("SubdivideAutoQuad", sub(auto(quad), 2))
    obj("SubdivideAutoOne", sub(auto(spiral), lambda t: math(t, "COMPARE", index(t), 2)))
    obj("SubdivideNURBS", sub(lambda t: to(t, spiral(t), "NURBS"), 1))
    obj("SubdivideCR", sub(lambda t: to(t, spiral(t), "CR"), 2))
    obj("SubdivideWeighted", sub(weighted, lambda t: math(t, "MODULO", index(t), 3)))


def trim():
    def tr(src, mode, start, end, sel=None):
        def build(t):
            n = t.node("GeometryNodeTrimCurve", mode=mode)
            t.link(src(t), n.inputs[0])
            off = 2 if mode == "FACTOR" else 4
            for i, v in ((off, start), (off + 1, end)):
                if callable(v):
                    t.link(v(t), n.inputs[i])
                else:
                    n.inputs[i].default_value = v
            if sel:
                t.link(sel(t), n.inputs["Selection"])
            return n.outputs[0]
        return build
    obj("TrimSpiral", tr(spiral, "FACTOR", 0.2, 0.7))
    obj("TrimSpiralLength", tr(spiral, "LENGTH", 1.0, 5.0))
    obj("TrimBackwards", tr(spiral, "FACTOR", 0.7, 0.2))
    obj("TrimPoint", tr(spiral, "FACTOR", 0.5, 0.5))
    obj("TrimBeyond", tr(spiral, "LENGTH", -1.0, 100.0))
    obj("TrimQuad", tr(quad, "FACTOR", 0.2, 0.7))
    obj("TrimQuadWrap", tr(quad, "FACTOR", 0.7, 0.2))
    obj("TrimQuadWhole", tr(quad, "FACTOR", 0.0, 1.0))
    obj("TrimMixed", tr(mixed, "FACTOR", 0.25, 0.8))
    obj("TrimMixedStart", tr(mixed, "FACTOR", 0.05, 0.45))
    obj("TrimMixedSegment", tr(mixed, "FACTOR", 0.21, 0.24))
    obj("TrimMixedWhole", tr(mixed, "FACTOR", 0.0, 1.0))
    obj("TrimMixedPoint", tr(mixed, "FACTOR", 0.3, 0.3))
    obj("TrimMixed2End", tr(mixed2, "FACTOR", 0.25, 1.0))
    obj("TrimMixed2Start", tr(mixed2, "FACTOR", 0.0, 0.62))
    obj("TrimMixed2Middle", tr(mixed2, "FACTOR", 0.33, 0.62))
    obj("TrimMixedQuad", tr(lambda t: mixed(t, quad), "FACTOR", 0.1, 0.9))
    obj("TrimMixedQuadWrap", tr(lambda t: mixed(t, quad), "FACTOR", 0.8, 0.3))
    obj("TrimMixedQuadWhole", tr(lambda t: mixed2(t, quad), "FACTOR", 0.0, 1.0))
    obj("TrimNURBS", tr(lambda t: to(t, spiral(t), "NURBS"), "FACTOR", 0.2, 0.7))
    obj("TrimCR", tr(lambda t: to(t, spiral(t), "CR"), "FACTOR", 0.2, 0.7))
    obj("TrimCRQuadWrap", tr(lambda t: to(t, quad(t), "CR"), "FACTOR", 0.6, 0.15))
    obj("TrimJoinedSelected", tr(joined, "FACTOR", 0.1, 0.6, sel=lambda t: curve_index(t, "GREATER_THAN", 1.5)))
    obj("TrimJoined", tr(weighted, "LENGTH", lambda t: math(t, "MULTIPLY", index(t), 0.6), lambda t: math(t, "ADD", index(t), 3.1)))
    obj("TrimTwo", tr(two, "FACTOR", 0.15, 0.85, sel=lambda t: curve_index(t, "GREATER_THAN", 1.5)))


sources()
reverse()
resample()
subdivide()
trim()
bpy.context.view_layer.update()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "edit_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "edit_b52.json"))

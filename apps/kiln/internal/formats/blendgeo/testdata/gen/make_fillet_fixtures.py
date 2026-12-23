# Builds testdata/curve/fillet_b52.blend, objects whose Geometry Nodes modifiers round and delete curves: Fillet Curve in Bezier and Poly modes on curves of each type, with radii and counts per point and Limit Radius, and Delete and Separate Geometry on curve points and curves; and fillet_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_fillet_fixtures.py -- <testdata dir>/curve
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
from curvelib import auto, index, joined, math, mixed, mixed2, node, obj, quad, spiral, store, to, weighted  # noqa: E402


def line3(t):
    """A straight poly line of three points."""
    n = t.node("GeometryNodeCurvePrimitiveLine")
    n.inputs["End"].default_value = (2, 0, 0)
    r = t.node("GeometryNodeResampleCurve")
    t.link(n.outputs[0], r.inputs[0])
    r.inputs["Count"].default_value = 3
    return store(t, r.outputs[0], "f", index(t), "FLOAT")


def fillet():
    def fil(src, mode, radius=0.5, limit=True, count=None):
        def build(t):
            n = t.node("GeometryNodeFilletCurve")
            t.link(src(t), n.inputs[0])
            n.inputs["Mode"].default_value = mode
            n.inputs["Limit Radius"].default_value = limit
            for key, v in (("Radius", radius), ("Count", count)):
                if callable(v):
                    t.link(v(t), n.inputs[key])
                elif v is not None:
                    n.inputs[key].default_value = v
            return n.outputs[0]
        return build
    bez, poly = "Bézier", "Poly"
    obj("FilletQuad", fil(quad, bez))
    obj("FilletSpiral", fil(spiral, bez, 0.3))
    obj("FilletPolyQuad", fil(quad, poly, 0.5, count=2))
    obj("FilletUnlimited", fil(quad, bez, 5.0, limit=False))
    obj("FilletLimited", fil(quad, bez, 5.0))
    obj("FilletLimitedOpen", fil(spiral, poly, 5.0, count=1))
    obj("FilletRadiusField", fil(quad, bez, lambda t: math(t, "MULTIPLY", index(t), 0.3)))
    obj("FilletCountField", fil(spiral, poly, lambda t: math(t, "MULTIPLY", index(t), 0.2), count=lambda t: math(t, "SUBTRACT", index(t), 1)))
    obj("FilletCountZero", fil(quad, poly, 0.5, count=0))
    obj("FilletMixed", fil(mixed, bez, 0.4))
    obj("FilletMixed2", fil(mixed2, bez, 0.4))
    obj("FilletMixedPoly", fil(mixed, poly, 0.4, count=3))
    obj("FilletAutoQuad", fil(auto(quad), bez, 0.5))
    obj("FilletAutoQuadPoly", fil(auto(quad), poly, 0.5, count=4))
    obj("FilletNURBS", fil(lambda t: to(t, spiral(t), "NURBS"), bez, 0.4))
    obj("FilletCR", fil(lambda t: to(t, spiral(t), "CR"), poly, 0.4, count=2))
    obj("FilletLine", fil(line3, bez, 0.5))
    obj("FilletLinePoly", fil(line3, poly, 0.5, count=3))
    obj("FilletJoined", fil(weighted, poly, 0.3, count=2))


def delete():
    def delete_from(src, domain, sel):
        return lambda t: node(t, src(t), "GeometryNodeDeleteGeometry", {"domain": domain}, links={"Selection": sel(t)})
    every_third = lambda t: math(t, "LESS_THAN", math(t, "MODULO", index(t), 3), 0.5)
    obj("DeletePoints", delete_from(weighted, "POINT", every_third))
    obj("DeleteCurves", delete_from(weighted, "CURVE", lambda t: math(t, "MODULO", index(t), 2)))
    obj("DeleteAllPoints", delete_from(joined, "POINT", lambda t: math(t, "GREATER_THAN", index(t), -1)))
    obj("DeleteMixedPoints", delete_from(mixed, "POINT", lambda t: math(t, "COMPARE", index(t), 2)))

    def separate(src, domain, sel, out):
        def build(t):
            n = t.node("GeometryNodeSeparateGeometry", domain=domain)
            t.link(src(t), n.inputs[0])
            t.link(sel(t), n.inputs["Selection"])
            return n.outputs[out]
        return build
    obj("SeparatePoints", separate(weighted, "POINT", every_third, "Selection"))
    obj("SeparateCurvesInverted", separate(weighted, "CURVE", lambda t: math(t, "LESS_THAN", index(t), 1.5), "Inverted"))


fillet()
delete()
bpy.context.view_layer.update()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "fillet_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "fillet_b52.json"))

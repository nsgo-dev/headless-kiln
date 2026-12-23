# Builds testdata/curve/topology_b52.blend, objects whose Geometry Nodes modifiers read and make curve topology: Curve of Point, Points of Curve and Offset Point in Curve, in range and out, and the curves Points to Curves, Mesh to Curve and Edge Paths to Curves make; and topology_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_topology_fixtures.py -- <testdata dir>/curve
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
from curvelib import index, joined, math, obj, store  # noqa: E402


def lookups():
    def topo(idname, outs, domain="POINT", links=None, inputs=None):
        def build(t):
            g = joined(t)
            n = t.node(idname)
            for k, v in (inputs or {}).items():
                n.inputs[k].default_value = v
            for k, s in (links or {}).items():
                t.link(s(t), n.inputs[k])
            for o in outs:
                g = store(t, g, o.replace(" ", "_").lower(), n.outputs[o], "BOOLEAN" if o.startswith("Is") else "INT", domain)
            return g
        return build
    spread = lambda t: math(t, "SUBTRACT", math(t, "MULTIPLY", index(t), 2), 3)
    obj("CurveOfPoint", topo("GeometryNodeCurveOfPoint", ["Curve Index", "Index in Curve"]))
    obj("CurveOfPointRange", topo("GeometryNodeCurveOfPoint", ["Curve Index", "Index in Curve"], links={"Point Index": spread}))
    obj("CurveOfPointOnCurves", topo("GeometryNodeCurveOfPoint", ["Curve Index", "Index in Curve"], "CURVE"))
    obj("PointsOfCurve", topo("GeometryNodePointsOfCurve", ["Point Index", "Total"], "CURVE", inputs={"Sort Index": 1}))
    obj("PointsOfCurveWeights", topo("GeometryNodePointsOfCurve", ["Point Index", "Total"], links={"Weights": lambda t: math(t, "MULTIPLY", index(t), -1.0), "Curve Index": lambda t: math(t, "MODULO", index(t), 7), "Sort Index": lambda t: math(t, "SUBTRACT", index(t), 4)}))
    obj("OffsetPoint", topo("GeometryNodeOffsetPointInCurve", ["Is Valid Offset", "Point Index"], inputs={"Offset": 2}))
    obj("OffsetPointBack", topo("GeometryNodeOffsetPointInCurve", ["Is Valid Offset", "Point Index"], links={"Offset": lambda t: math(t, "SUBTRACT", 1, index(t))}))
    obj("OffsetPointRange", topo("GeometryNodeOffsetPointInCurve", ["Is Valid Offset", "Point Index"], links={"Point Index": spread}, inputs={"Offset": 1}))


def grid(t):
    """A 3 by 3 grid with its vertex, edge, face and corner indices stored."""
    n = t.node("GeometryNodeMeshGrid")
    n.inputs["Vertices X"].default_value = 3
    n.inputs["Vertices Y"].default_value = 3
    g = store(t, n.outputs[0], "f", index(t), "FLOAT")
    g = store(t, g, "e", index(t), "FLOAT", "EDGE")
    g = store(t, g, "q", index(t), "FLOAT", "FACE")
    return store(t, g, "c", index(t), "FLOAT", "CORNER")


def grid_and_ring(t):
    """The grid, joined after a ring of six vertices."""
    c = t.node("GeometryNodeMeshCircle")
    c.inputs["Vertices"].default_value = 6
    c.inputs["Radius"].default_value = 3
    j = t.node("GeometryNodeJoinGeometry")
    t.link(grid(t), j.inputs[0])
    t.link(store(t, c.outputs[0], "f", math(t, "ADD", index(t), 10), "FLOAT"), j.inputs[0])
    return j.outputs[0]


def points(t):
    n = t.node("GeometryNodeMeshLine")
    n.inputs["Count"].default_value = 9
    p = t.node("GeometryNodeMeshToPoints")
    t.link(n.outputs[0], p.inputs[0])
    return store(t, p.outputs[0], "f", index(t), "FLOAT")


def builders():
    def to_curves(group=None, weight=None, src=points):
        def build(t):
            n = t.node("GeometryNodePointsToCurves")
            t.link(src(t), n.inputs[0])
            if group:
                t.link(group(t), n.inputs["Curve Group ID"])
            if weight:
                t.link(weight(t), n.inputs["Weight"])
            return n.outputs[0]
        return build
    obj("PointsToCurves", to_curves())
    obj("PointsToCurvesGroups", to_curves(lambda t: math(t, "MODULO", index(t), 3)))
    obj("PointsToCurvesGroupsWeights", to_curves(lambda t: math(t, "SUBTRACT", 2, math(t, "MODULO", index(t), 4)), lambda t: math(t, "MULTIPLY", index(t), -1)))
    obj("PointsToCurvesWeights", to_curves(None, lambda t: math(t, "MODULO", index(t), 4)))
    obj("PointsToCurvesMesh", to_curves(src=grid))

    def mesh_to_curve(src, sel=None, mode=None):
        def build(t):
            n = t.node("GeometryNodeMeshToCurve", **({"mode": mode} if mode else {}))
            t.link(src(t), n.inputs[0])
            if sel:
                t.link(sel(t), n.inputs["Selection"])
            return n.outputs[0]
        return build
    obj("MeshToCurve", mesh_to_curve(grid))
    obj("MeshToCurveSelected", mesh_to_curve(grid, lambda t: math(t, "LESS_THAN", math(t, "MODULO", index(t), 3), 1.5)))
    obj("MeshToCurveRing", mesh_to_curve(grid_and_ring))
    obj("MeshToCurveFaces", mesh_to_curve(grid, None, "FACES"))
    obj("MeshToCurveFacesSelected", mesh_to_curve(grid, lambda t: math(t, "GREATER_THAN", index(t), 1.5), "FACES"))

    def edge_paths(start, nxt, src=grid):
        def build(t):
            n = t.node("GeometryNodeEdgePathsToCurves")
            t.link(src(t), n.inputs[0])
            t.link(start(t), n.inputs["Start Vertices"])
            t.link(nxt(t), n.inputs["Next Vertex Index"])
            return n.outputs[0]
        return build
    obj("EdgePaths", edge_paths(lambda t: math(t, "LESS_THAN", index(t), 2.5), lambda t: math(t, "ADD", index(t), 3)))
    obj("EdgePathsLoop", edge_paths(lambda t: math(t, "COMPARE", index(t), 0), lambda t: math(t, "MODULO", math(t, "ADD", index(t), 1), 4)))
    obj("EdgePathsStay", edge_paths(lambda t: math(t, "COMPARE", index(t), 4), lambda t: math(t, "MULTIPLY", index(t), 0)))
    obj("EdgePathsMerging", edge_paths(lambda t: math(t, "LESS_THAN", index(t), 4.5), lambda t: math(t, "SUBTRACT", 8, math(t, "MULTIPLY", index(t), 2))))
    obj("EdgePathsSingle", edge_paths(lambda t: math(t, "GREATER_THAN", index(t), 6.5), lambda t: math(t, "MULTIPLY", index(t), -1)))


lookups()
builders()
bpy.context.view_layer.update()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "topology_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "topology_b52.json"))

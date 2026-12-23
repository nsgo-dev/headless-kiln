# Builds testdata/curve/interp_b52.blend, objects whose Geometry Nodes modifiers grow curves from points with Interpolate Curves: Catmull-Rom guides of 2 to 5 points with point and curve attributes, read through Mesh to Curve, and points with an attribute of their own, at 1, 2, 4 and 10 neighbours, with up vectors turning the guides, opposite and zero, with group IDs, with poly and cyclic guides, with mesh vertices as points and without guides, and Deform Curves on Surface, which a mesh object's modifier leaves alone; and interp_b52.json, the whole geometry set Blender evaluates for each, with each curve's closest guide and its weight stored.
#
#   timeout 300 Blender -b --factory-startup --python make_interp_fixtures.py -- <testdata dir>/curve
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
from curvelib import index, math, node, obj, store  # noqa: E402

GUIDES = [
    [(0, 0, 0), (0, 0, 1)],
    [(2, 0, 0), (2, 0.2, 0.5), (2.5, 0, 2)],
    [(0, 2, 0), (0.3, 2, 0.3), (0.3, 2, 1), (0, 2, 1.2)],
    [(2, 2, 0), (2, 2, 0.5)],
    [(1, 3, 0), (1.2, 3, 0.2), (1, 3, 0.4), (1.4, 3, 0.9), (1, 3, 1)],
]
POINTS = [(0.5, 0.5, 0), (1.1, 0.9, 0), (0, 0, 0), (1.8, 1.5, 0.2), (1, 2.5, 0), (2.6, 0.4, 0.1)]


def mesh_object(name, verts, edges):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, edges, [])
    me.update()
    return gnlib.add_object(name, me, (0, -20, 0))


verts, edges = [], []
for g in GUIDES:
    edges += [(len(verts) + i, len(verts) + i + 1) for i in range(len(g) - 1)]
    verts += g
guide_mesh = mesh_object("Guides", verts, edges)
gnlib.set_attribute(guide_mesh.data, "gp", "FLOAT", "POINT", [i * 1.5 for i in range(len(verts))])
gnlib.set_attribute(guide_mesh.data, "gv", "FLOAT_VECTOR", "POINT", [(i, -i, 0.5 * i) for i in range(len(verts))])
point_mesh = mesh_object("Points", POINTS, [])
gnlib.set_attribute(point_mesh.data, "pp", "FLOAT", "POINT", [100 + i for i in range(len(POINTS))])


def info(t, ob):
    n = t.node("GeometryNodeObjectInfo")
    n.inputs["Object"].default_value = ob
    return n.outputs["Geometry"]


def guides(t, kind="CATMULL_ROM", cyclic=False):
    """The guide curves: the guide mesh's edge chains as curves of kind, with a curve float, integer and vector, and a point radius."""
    g = node(t, info(t, guide_mesh), "GeometryNodeMeshToCurve")
    g = node(t, g, "GeometryNodeCurveSplineType", props={"spline_type": kind})
    if cyclic:
        g = node(t, g, "GeometryNodeSetSplineCyclic", links={"Selection": math(t, "LESS_THAN", index(t), 1.5)}, inputs={"Cyclic": True})
    g = store(t, g, "gc", math(t, "ADD", index(t), 10), "FLOAT", "CURVE")
    g = store(t, g, "gi", math(t, "MODULO", index(t), 2), "INT", "CURVE")
    g = node(t, g, "GeometryNodeSetCurveRadius", links={"Radius": math(t, "ADD", math(t, "MULTIPLY", index(t), 0.05), 0.1)})
    return g


def points(t, mesh=False):
    g = info(t, point_mesh)
    return g if mesh else node(t, g, "GeometryNodeMeshToPoints")


def interp(k=4, gup=None, pup=None, groups=False, src=guides, mesh=False):
    def build(t):
        n = t.node("GeometryNodeInterpolateCurves")
        n.inputs["Max Neighbors"].default_value = k
        if gup is not None:
            n.inputs["Guide Up"].default_value = gup
        if pup is not None:
            n.inputs["Point Up"].default_value = pup
        if groups:
            a = t.node("GeometryNodeInputNamedAttribute", data_type="INT")
            a.inputs["Name"].default_value = "gi"
            t.link(a.outputs["Attribute"], n.inputs["Guide Group ID"])
            t.link(math(t, "MODULO", index(t), 2), n.inputs["Point Group ID"])
        t.link(src(t), n.inputs["Guide Curves"])
        t.link(points(t, mesh), n.inputs["Points"])
        g = store(t, n.outputs["Curves"], "closest", n.outputs["Closest Index"], "INT", "CURVE")
        return store(t, g, "weight", n.outputs["Closest Weight"], "FLOAT", "CURVE")
    return build


cases = {
    "Interp": interp(),
    "InterpOne": interp(k=1),
    "InterpTwo": interp(k=2),
    "InterpAll": interp(k=10),
    "InterpUp": interp(gup=(1, 1, 0), pup=(0, 1, 1)),
    "InterpUpOpposite": interp(gup=(1, 2, 3), pup=(-1, -2, -3)),
    "InterpUpZeroPoint": interp(gup=(0, 1, 0)),
    "InterpUpZeroGuide": interp(pup=(1, 2, 3)),
    "InterpGroups": interp(groups=True),
    "InterpPoly": interp(src=lambda t: guides(t, "POLY", True)),
    "InterpBezier": interp(k=2, src=lambda t: guides(t, "BEZIER")),
    "InterpMeshPoints": interp(mesh=True),
    "DeformOnMesh": lambda t: node(t, guides(t), "GeometryNodeDeformCurvesOnSurface"),
    "InterpNoGuides": interp(src=lambda t: node(t, guides(t), "GeometryNodeDeleteGeometry", props={"domain": "CURVE"})),
}
for name, build in cases.items():
    obj(name, build)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "interp_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "interp_b52.json"))

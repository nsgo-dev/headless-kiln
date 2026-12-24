# Builds testdata/curve/passthrough_b52.blend, objects whose Geometry Nodes modifiers give Curve to Mesh and Merge Points geometry with components they do not work on: Curve to Mesh on a mesh, a point cloud and curves, with an empty profile and inside instances, and Merge Points with its Merge ID unlinked on a mesh and on a point cloud with an id attribute; and passthrough_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_passthrough_fixtures.py -- <testdata dir>/curve
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
from curvelib import index, math, node, obj, spiral, store  # noqa: E402


def join(t, *gs):
    j = t.node("GeometryNodeJoinGeometry")
    for g in reversed(gs):
        t.link(g, j.inputs[0])
    return j.outputs[0]


def points(t):
    return node(t, t.gin.outputs[0], "GeometryNodeMeshToPoints")


def circle(t):
    n = t.node("GeometryNodeCurvePrimitiveCircle")
    n.inputs["Resolution"].default_value = 5
    n.inputs["Radius"].default_value = 0.4
    return n.outputs[0]


def no_curves(t):
    """A curves component whose curves are all deleted."""
    return node(t, circle(t), "GeometryNodeDeleteGeometry", {"domain": "CURVE"})


def instanced(t, g):
    """Two instances of g, on the points of a line."""
    p = t.node("GeometryNodePoints")
    p.inputs["Count"].default_value = 2
    t.link(index(t), p.inputs["Position"])
    n = t.node("GeometryNodeInstanceOnPoints")
    t.link(p.outputs[0], n.inputs["Points"])
    t.link(g, n.inputs["Instance"])
    return n.outputs[0]


def to_mesh(g, profile=None):
    return lambda t: node(t, g(t), "GeometryNodeCurveToMesh", links={"Profile Curve": profile(t)} if profile else None)


mesh = lambda t: t.gin.outputs[0]
obj("MeshOnly", to_mesh(mesh))
obj("MeshAndPoints", to_mesh(lambda t: join(t, mesh(t), points(t))))
obj("PointsOnly", to_mesh(points))
obj("CurvesMeshPoints", to_mesh(lambda t: join(t, spiral(t), mesh(t), points(t))))
obj("CurvesMeshProfile", to_mesh(lambda t: join(t, spiral(t), mesh(t)), circle))
obj("EmptyCurvesMesh", to_mesh(lambda t: join(t, no_curves(t), mesh(t))))
obj("ProfileWithoutCurves", to_mesh(spiral, points))
obj("ProfileOfNoCurves", to_mesh(spiral, no_curves))
obj("Instances", to_mesh(lambda t: join(t, mesh(t), instanced(t, join(t, spiral(t), points(t))), instanced(t, mesh(t)))))


def merge(g):
    return lambda t: node(t, g(t), "GeometryNodeMergePoints")


# The id attribute would merge runs of three points if Merge ID read it.
obj("MergeMeshDefault", merge(mesh))
obj("MergeCloudDefault", merge(lambda t: store(t, points(t), "id", math(t, "FLOOR", math(t, "DIVIDE", index(t), 3), 0), "INT")))
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "passthrough_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "passthrough_b52.json"))

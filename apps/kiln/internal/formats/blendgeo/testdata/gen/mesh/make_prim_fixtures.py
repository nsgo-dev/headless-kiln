# Builds testdata/mesh/prim_b52.blend, objects whose Geometry Nodes modifiers make the mesh primitives of GN-1 (Mesh Line, Grid, Circle, Cube, Cylinder, Cone, UV Sphere and Ico Sphere) with a range of settings, and Bounding Box on meshes and point clouds; and prim_b52.json, the whole geometry set Blender evaluates for each, its UV map and cap and side selections stored as attributes.
#
#   timeout 300 Blender -b --factory-startup --python make_prim_fixtures.py -- <testdata dir>/mesh
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
row = [0]


def primitive(name, idname, props=None, inputs=None):
    """An object whose tree outputs a primitive, with its UV map on the corners and its Top, Side and Bottom selections on the faces."""
    me = gnlib.test_mesh(name)
    ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
    row[0] += 1
    t = gnlib.Tree(name)
    n = t.node(idname, **(props or {}))
    for k, v in (inputs or {}).items():
        n.inputs[k].default_value = v
    t.link(n.outputs[0], t.gout.inputs[0])
    if "UV Map" in n.outputs:
        t.output("uv", n.outputs["UV Map"], "NodeSocketVector", "CORNER")
    for sel in ("Top", "Side", "Bottom"):
        if sel in n.outputs:
            t.output(sel.lower(), n.outputs[sel], "NodeSocketBool", "FACE")
    t.attach(ob)


def lines():
    primitive("LineOffset", "GeometryNodeMeshLine", {"mode": "OFFSET"}, {"Count": 4, "Start Location": (0, 0, 1), "Offset": (1, 0.5, -0.25)})
    primitive("LineOffsetOne", "GeometryNodeMeshLine", {"mode": "OFFSET"}, {"Count": 1, "Start Location": (1, 2, 3)})
    primitive("LineOffsetNone", "GeometryNodeMeshLine", {"mode": "OFFSET"}, {"Count": 0})
    primitive("LineEnds", "GeometryNodeMeshLine", {"mode": "END_POINTS", "count_mode": "TOTAL"}, {"Count": 5, "Start Location": (0, 0, 1), "Offset": (2, 1, 0)})
    primitive("LineEndsOne", "GeometryNodeMeshLine", {"mode": "END_POINTS", "count_mode": "TOTAL"}, {"Count": 1, "Start Location": (0, 0, 1), "Offset": (2, 1, 0)})
    primitive("LineResolution", "GeometryNodeMeshLine", {"mode": "END_POINTS", "count_mode": "RESOLUTION"}, {"Resolution": 0.3, "Start Location": (0, 0, 1), "Offset": (2, 1, 0)})


def grids():
    primitive("Grid", "GeometryNodeMeshGrid", None, {"Size X": 2.5, "Size Y": 1.5, "Vertices X": 4, "Vertices Y": 3})
    primitive("GridRow", "GeometryNodeMeshGrid", None, {"Size X": 2, "Size Y": 1, "Vertices X": 3, "Vertices Y": 1})
    primitive("GridColumn", "GeometryNodeMeshGrid", None, {"Size X": 2, "Size Y": 1, "Vertices X": 1, "Vertices Y": 3})
    primitive("GridPoint", "GeometryNodeMeshGrid", None, {"Vertices X": 1, "Vertices Y": 1})


def circles():
    for fill in ("NONE", "NGON", "TRIANGLE_FAN"):
        primitive("Circle" + fill.title().replace("_", ""), "GeometryNodeMeshCircle", {"fill_type": fill}, {"Vertices": 5, "Radius": 1.5})
    primitive("CircleTwo", "GeometryNodeMeshCircle", {"fill_type": "NGON"}, {"Vertices": 2})


def cubes():
    primitive("Cube", "GeometryNodeMeshCube")
    for v in ((3, 3, 3), (3, 2, 4), (4, 3, 2), (1, 2, 2), (2, 1, 3), (3, 2, 1), (3, 1, 1), (1, 1, 3), (1, 1, 1)):
        primitive("Cube%d%d%d" % v, "GeometryNodeMeshCube", None, {"Size": (2, 1, 3), "Vertices X": v[0], "Vertices Y": v[1], "Vertices Z": v[2]})


def cones():
    for fill in ("NONE", "NGON", "TRIANGLE_FAN"):
        name = fill.title().replace("_", "")
        ins = {"Vertices": 5, "Side Segments": 3, "Radius": 0.8, "Depth": 1.5}
        if fill != "NONE":
            ins["Fill Segments"] = 2
        primitive("Cylinder" + name, "GeometryNodeMeshCylinder", {"fill_type": fill}, ins)
        ins = {"Vertices": 4, "Side Segments": 2, "Radius Top": 0.5, "Radius Bottom": 1.2, "Depth": 2}
        if fill != "NONE":
            ins["Fill Segments"] = 3
        primitive("Cone" + name, "GeometryNodeMeshCone", {"fill_type": fill}, ins)
        ins = {"Vertices": 6, "Side Segments": 2, "Radius Top": 0, "Radius Bottom": 1, "Depth": 2}
        if fill != "NONE":
            ins["Fill Segments"] = 2
        primitive("ConeTip" + name, "GeometryNodeMeshCone", {"fill_type": fill}, ins)
        ins = {"Vertices": 3, "Side Segments": 1, "Radius Top": 0.7, "Radius Bottom": 0, "Depth": 1}
        if fill != "NONE":
            ins["Fill Segments"] = 1
        primitive("ConeBottomTip" + name, "GeometryNodeMeshCone", {"fill_type": fill}, ins)
    primitive("ConeLine", "GeometryNodeMeshCone", {"fill_type": "NGON"}, {"Vertices": 4, "Side Segments": 3, "Radius Top": 0, "Radius Bottom": 0, "Depth": 2})
    primitive("CylinderOneSide", "GeometryNodeMeshCylinder", {"fill_type": "TRIANGLE_FAN"}, {"Vertices": 3, "Side Segments": 1, "Fill Segments": 1, "Radius": 1, "Depth": 2})


def spheres():
    primitive("UVSphere", "GeometryNodeMeshUVSphere", None, {"Segments": 4, "Rings": 3, "Radius": 1})
    primitive("UVSphereFine", "GeometryNodeMeshUVSphere", None, {"Segments": 7, "Rings": 5, "Radius": 1.3})
    primitive("UVSphereFlat", "GeometryNodeMeshUVSphere", None, {"Segments": 5, "Rings": 2, "Radius": 1})
    for s in (1, 2, 3):
        primitive("IcoSphere%d" % s, "GeometryNodeMeshIcoSphere", None, {"Subdivisions": s, "Radius": 1.1})


def bound_boxes():
    for k, radius in enumerate((False, True)):
        name = "BoundBox" + ("Radius" if radius else "")
        me = gnlib.test_mesh(name)
        ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
        row[0] += 1
        t = gnlib.Tree(name)
        pts = t.node("GeometryNodePoints")
        pts.inputs["Count"].default_value = 4
        t.link(t.node("GeometryNodeInputIndex").outputs[0], pts.inputs["Position"])
        pts.inputs["Radius"].default_value = 0.6
        j = t.node("GeometryNodeJoinGeometry")
        t.link(pts.outputs[0], j.inputs[0])
        t.link(t.gin.outputs[0], j.inputs[0])
        bb = t.node("GeometryNodeBoundBox")
        t.link(j.outputs[0], bb.inputs[0])
        bb.inputs["Use Radius"].default_value = radius
        t.link(bb.outputs[0], t.gout.inputs[0])
        t.output("min", bb.outputs["Min"], "NodeSocketVector")
        t.output("max", bb.outputs["Max"], "NodeSocketVector")
        t.attach(ob)
    name = "BoundBoxEmpty"
    me = gnlib.test_mesh(name)
    ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
    t = gnlib.Tree(name)
    sep = t.node("GeometryNodeSeparateComponents")
    t.link(t.gin.outputs[0], sep.inputs[0])
    bb = t.node("GeometryNodeBoundBox")
    t.link(sep.outputs["Point Cloud"], bb.inputs[0])
    j = t.node("GeometryNodeJoinGeometry")
    t.link(bb.outputs[0], j.inputs[0])
    t.link(t.gin.outputs[0], j.inputs[0])
    t.link(j.outputs[0], t.gout.inputs[0])
    t.output("min", bb.outputs["Min"], "NodeSocketVector")
    t.output("max", bb.outputs["Max"], "NodeSocketVector")
    t.attach(ob)


lines()
grids()
circles()
cubes()
cones()
spheres()
bound_boxes()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "prim_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "prim_b52.json"))

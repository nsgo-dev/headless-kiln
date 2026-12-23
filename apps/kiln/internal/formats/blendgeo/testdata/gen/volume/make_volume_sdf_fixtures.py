# Builds testdata/grid/volsdf_b52.blend, objects whose Geometry Nodes modifiers make SDF and fog grids: Mesh to SDF Grid, Points to SDF Grid, Points to Volume and SDF Grid Boolean. Each object's geometry is the points Grid to Points makes of the grid a case ends in, or points that sample it; testdata/grid/volsdf_b52.json holds what Blender evaluates, written by gnlib.record_geometry. Sizes and positions stay off the voxel lattice, so no voxel lies exactly a band's width from a surface.
#
#   timeout 300 Blender -b --factory-startup --python make_volume_sdf_fixtures.py -- <testdata dir>/grid
import os
import sys

sys.dont_write_bytecode = True
# gnlib is in the directory above, volumelib beside the script.
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.dirname(os.path.dirname(os.path.abspath(__file__)))]
import gnlib  # noqa: E402
import bpy  # noqa: E402
from volumelib import Case  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()

# A lattice of sample points, 0.25 apart over the box from -1.75 to 1.75.
LATTICE = [(x * 0.25, y * 0.25, z * 0.25) for x in range(-7, 8) for y in range(-7, 8) for z in range(-7, 8)]
POINTS = [(0.031, 0.017, 0.009), (0.713, 0.329, 0.121), (1.407, 0.611, 0.236)]
RADII = [0.61, 0.43, 0.29]


def cube(c, size=2.1, at=(0, 0, 0), rot=(0, 0, 0)):
    m = c.n("GeometryNodeMeshCube", {"Size": (size, size, size)}).outputs[0]
    return c.n("GeometryNodeTransform", {"Geometry": m, "Translation": at, "Rotation": rot}).outputs[0]


def sphere(c, r=0.93, at=(0.81, 0.47, 0.33)):
    m = c.n("GeometryNodeMeshUVSphere", {"Segments": 12, "Rings": 6, "Radius": r}).outputs[0]
    return c.n("GeometryNodeTransform", {"Geometry": m, "Translation": at, "Rotation": (0.3, 0.2, 0.1)}).outputs[0]


def sdf(c, mesh, vs=0.25, band=3):
    return c.n("GeometryNodeMeshToSDFGrid", {"Mesh": mesh, "Voxel Size": vs, "Band Width": band}).outputs[0]


def radii(c):
    """Each point's radius from RADII by its index."""
    sw = c.n("GeometryNodeIndexSwitch", data_type="FLOAT")
    while len(sw.index_switch_items) < len(RADII):
        sw.index_switch_items.new()
    c.t.link(c.n("GeometryNodeInputIndex").outputs[0], sw.inputs[0])
    for i, r in enumerate(RADII):
        sw.inputs[i + 1].default_value = r
    return sw.outputs[0]


def sample(c, g):
    s = c.n("GeometryNodeSampleGrid", {"Grid": g, "Interpolation": "Nearest Neighbor"}, data_type="FLOAT")
    c.store("s", s.outputs[0], "FLOAT")


def mesh_sdf():
    for name, build in (
        ("Cube", lambda c: sdf(c, cube(c), 0.33, 3)),
        ("Sphere", lambda c: sdf(c, sphere(c), 0.2, 2)),
        ("Rotated", lambda c: sdf(c, cube(c, 1.7, (0.13, -0.07, 0.05), (0.4, 0.3, 0.2)), 0.3, 3)),
        ("Open", lambda c: sdf(c, c.n("GeometryNodeMeshGrid", {"Size X": 2.1, "Size Y": 1.7, "Vertices X": 3, "Vertices Y": 4}).outputs[0], 0.3, 2)),
        ("Band0", lambda c: sdf(c, cube(c), 0.33, 0)),
        ("Mirrored", lambda c: sdf(c, cube(c, 1.7, (0.13, -0.07, 0.05)), -0.25, 2)),
    ):
        c = Case("MeshSDF" + name)
        c.points(build(c))
        c.done()
    c = Case("MeshSDFSampled", LATTICE)
    sample(c, sdf(c, cube(c, 3.1), 0.25, 2))
    c.done()


def points_sdf():
    c = Case("PointsSDF", POINTS)
    c.points(c.n("GeometryNodePointsToSDFGrid", {"Points": c.geo, "Radius": radii(c), "Voxel Size": 0.2}).outputs[0])
    c.done()
    c = Case("PointsSDFMesh")
    line = c.n("GeometryNodeMeshLine", {"Count": 3, "Start Location": (0.03, 0.02, 0.01), "Offset": (0.61, 0.27, 0.11)}).outputs[0]
    c.points(c.n("GeometryNodePointsToSDFGrid", {"Points": line, "Radius": 0.37, "Voxel Size": 0.15}).outputs[0])
    c.done()
    c = Case("PointsSDFSampled", LATTICE)
    pts = c.n("GeometryNodePoints", {"Count": 1, "Position": (0.07, 0.03, 0.02)}).outputs[0]
    sample(c, c.n("GeometryNodePointsToSDFGrid", {"Points": pts, "Radius": 1.13, "Voxel Size": 0.25}).outputs[0])
    c.done()


def points_volume():
    for name, mode in (("Size", "Size"), ("Amount", "Amount")):
        c = Case("PointsVolume" + name, POINTS)
        pv = c.n("GeometryNodePointsToVolume", {"Points": c.geo, "Density": 0.8, "Resolution Mode": mode, "Voxel Size": 0.21, "Voxel Amount": 17.0, "Radius": radii(c)})
        c.points(c.n("GeometryNodeGetNamedGrid", {"Volume": pv.outputs[0], "Name": "density"}).outputs["Grid"])
        c.done()


def booleans():
    for op in ("UNION", "INTERSECT", "DIFFERENCE"):
        c = Case("SDFBoolean" + op.title())
        n = c.n("GeometryNodeSDFGridBoolean", operation=op)
        a, b = sdf(c, cube(c), 0.33, 2), sdf(c, sphere(c), 0.33, 2)
        if op == "DIFFERENCE":
            c.t.link(a, n.inputs["Grid 1"])
        else:
            c.t.link(a, n.inputs["Grid 2"])
        c.t.link(b, n.inputs["Grid 2"])
        c.points(n.outputs[0])
        c.done()
    c = Case("SDFBooleanUnion3")
    n = c.n("GeometryNodeSDFGridBoolean", operation="UNION")
    for g in (sdf(c, cube(c), 0.33, 2), sdf(c, sphere(c), 0.33, 2), sdf(c, sphere(c, 0.57, (-0.9, -0.6, 0.7)), 0.33, 2)):
        c.t.link(g, n.inputs["Grid 2"])
    c.points(n.outputs[0])
    c.done()
    c = Case("SDFBooleanSampled", LATTICE)
    n = c.n("GeometryNodeSDFGridBoolean", operation="DIFFERENCE")
    c.t.link(sdf(c, cube(c, 3.1), 0.25, 2), n.inputs["Grid 1"])
    c.t.link(sdf(c, sphere(c, 1.13, (0.3, 0.2, 0.1)), 0.25, 2), n.inputs["Grid 2"])
    sample(c, n.outputs[0])
    c.done()


mesh_sdf()
points_sdf()
points_volume()
booleans()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "volsdf_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "volsdf_b52.json"))

# Writes the level set OpenVDB files testdata/grid/vdb/ball.vdb, pair.vdb and block.vdb with Blender's bundled openvdb module (a sphere, two overlapping spheres with a crease where they meet, and a box), and builds testdata/grid/volsdffilter_b52.blend, objects whose Geometry Nodes modifiers filter SDF grids: SDF Grid Offset, Mean, Median, Laplacian, Mean Curvature and Fillet, of the imported level sets, of Points to SDF Grid and of SDF Grid Boolean. Each object's geometry is the points Grid to Points makes of the grid a case ends in, or points that sample it; testdata/grid/volsdffilter_b52.json holds what Blender evaluates, written by gnlib.record_geometry. Two more objects end in errors kiln reports: an offset of a grid that is not a level set, and grid math wired into a geometry node's field input, which reads no grid.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_volume_sdffilter_fixtures.py -- <testdata dir>/grid
import math
import os
import sys

sys.dont_write_bytecode = True
# gnlib is in the directory above, volumelib beside the script.
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.dirname(os.path.dirname(os.path.abspath(__file__)))]
import gnlib  # noqa: E402
import bpy  # noqa: E402
import openvdb as vdb  # noqa: E402
from volumelib import Case  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
DIR = os.path.join(OUT, "vdb")
os.makedirs(DIR, exist_ok=True)
gnlib.reset()

VOXEL, BAND = 0.1, 0.3
CENTRE = (0.031, -0.017, 0.023)


def sphere(p, r, c):
    return math.dist(p, c) - r


def ball(p):
    return sphere(p, 0.41, CENTRE)


def pair(p):
    return min(sphere(p, 0.33, (-0.21, 0.02, 0.01)), sphere(p, 0.36, (0.24, -0.03, 0.04)))


def block(p):
    q = [abs(p[a] - CENTRE[a]) - h for a, h in enumerate((0.37, 0.3, 0.33))]
    return math.sqrt(sum(max(v, 0) ** 2 for v in q)) + min(max(q), 0)


def write_level_set(name, f, ext):
    """A level set grid of the distance f gives at each voxel's centre, active where it is under the band's width, and the band's width negated at the voxels inside, within the box of ext voxels on each side; the background, the band's width, holds outside."""
    g = vdb.FloatGrid(BAND)
    g.transform = vdb.createLinearTransform(voxelSize=VOXEL)
    g.gridClass = vdb.GridClass.LEVEL_SET
    g.name = "sdf"
    acc = g.getAccessor()
    for i in range(-ext[0], ext[0] + 1):
        for j in range(-ext[1], ext[1] + 1):
            for k in range(-ext[2], ext[2] + 1):
                v = f((i * VOXEL, j * VOXEL, k * VOXEL))
                if abs(v) < BAND:
                    acc.setValueOn((i, j, k), v)
                elif v < 0:
                    acc.setValueOff((i, j, k), -BAND)
    vdb.write(os.path.join(DIR, name + ".vdb"), grids=[g])


write_level_set("ball", ball, (8, 8, 8))
write_level_set("pair", pair, (9, 7, 7))
write_level_set("block", block, (8, 7, 7))


def imported(c, name):
    v = c.n("GeometryNodeImportVDB", {"Path": "//vdb/%s.vdb" % name}).outputs[0]
    return c.n("GeometryNodeGetNamedGrid", {"Volume": v, "Name": "sdf"}).outputs["Grid"]


def points_sdf(c):
    pts = c.n("GeometryNodePoints", {"Count": 3, "Radius": 0.0}).outputs[0]
    idx = c.n("GeometryNodeInputIndex").outputs[0]
    pos = c.n("ShaderNodeVectorMath", {1: (0.27, 0.11, -0.05), 2: (-0.21, 0.03, 0.017)}, operation="MULTIPLY_ADD")
    c.t.link(c.n("ShaderNodeCombineXYZ", {0: idx, 1: idx, 2: idx}).outputs[0], pos.inputs[0])
    pts = c.n("GeometryNodeSetPosition", {"Geometry": pts, "Position": pos.outputs[0]}).outputs[0]
    return c.n("GeometryNodePointsToSDFGrid", {"Points": pts, "Radius": 0.29, "Voxel Size": 0.1}).outputs[0]


def filtered(name, src, node, info=False, **inputs):
    c = Case(name)
    g = src(c)
    c.points(c.n("GeometryNodeSDFGrid" + node, dict({"Grid": g}, **inputs)).outputs[0], info=info)
    c.done()


def cases():
    # One step, steps of half a voxel with what is left over, inwards, and a distance too small to move.
    filtered("OffsetBall", lambda c: imported(c, "ball"), "Offset", info=True, Distance=0.023)
    filtered("OffsetBallInwards", lambda c: imported(c, "ball"), "Offset", Distance=-0.17)
    filtered("OffsetPair", lambda c: imported(c, "pair"), "Offset", Distance=0.12)
    for node in ("Mean", "Median"):
        filtered(node + "Pair", lambda c: imported(c, "pair"), node, Width=1, Iterations=1)
        filtered(node + "BlockWide", lambda c: imported(c, "block"), node, Width=2, Iterations=1)
    for node in ("Laplacian", "MeanCurvature", "Fillet"):
        filtered(node + "Pair", lambda c: imported(c, "pair"), node, Iterations=1)
        filtered(node + "BlockTwice", lambda c: imported(c, "block"), node, Iterations=2)
    filtered("MeanBallTwice", lambda c: imported(c, "ball"), "Mean", Width=1, Iterations=2)
    filtered("MeanCurvatureBall", lambda c: imported(c, "ball"), "MeanCurvature", Iterations=1)
    filtered("FilletBall", lambda c: imported(c, "ball"), "Fillet", Iterations=1)
    # Points to SDF Grid measures in voxels, with a background of 1. A distance under a thousandth of half a voxel, a width of 0 and no iterations leave the grid as it is.
    filtered("PointsOffset", points_sdf, "Offset", info=True, Distance=0.07)
    filtered("PointsFillet", points_sdf, "Fillet", Iterations=1)
    filtered("PointsOffsetTiny", points_sdf, "Offset", Distance=0.00004)
    filtered("PointsMeanWidth0", points_sdf, "Mean", Width=0, Iterations=1)
    filtered("PointsLaplacian0", points_sdf, "Laplacian", Iterations=0)

    def union(c):
        n = c.n("GeometryNodeSDFGridBoolean", operation="UNION")
        c.t.link(imported(c, "ball"), n.inputs["Grid 2"])
        c.t.link(imported(c, "block"), n.inputs["Grid 2"])
        return n.outputs[0]

    filtered("BooleanMean", union, "Mean", Width=1, Iterations=1)
    # The inactive voxels an offset leaves, inside and out, read back at points.
    pts = [(x * 0.1 + 0.03, y * 0.1, 0.02) for x in range(-8, 9) for y in (-3, 0, 2)]
    c = Case("OffsetSampled", pts)
    g = c.n("GeometryNodeSDFGridOffset", {"Grid": imported(c, "ball"), "Distance": -0.17}).outputs[0]
    s = c.n("GeometryNodeSampleGrid", {"Grid": g, "Interpolation": "Nearest Neighbor"}, data_type="FLOAT")
    c.store("s", s.outputs[0], "FLOAT")
    c.done()


def errors():
    # Field to Grid makes a grid that is not a level set, which the SDF Grid nodes stop on.
    c = Case("ErrorNotLevelSet")
    g = imported(c, "ball")
    ftg = c.n("GeometryNodeFieldToGrid", data_type="FLOAT")
    c.t.link(g, ftg.inputs["Topology"])
    ftg.grid_items.new("FLOAT", "G")
    ftg.inputs["G"].default_value = 0.1
    c.points(c.n("GeometryNodeSDFGridOffset", {"Grid": ftg.outputs["G"], "Distance": 0.05}).outputs[0], info=False)
    c.done()
    # Grid math wired into Store Named Attribute's field input, which reads no grid.
    c = Case("ErrorGridAsField")
    g = imported(c, "ball")
    c.store("s", c.n("ShaderNodeMath", {0: g, 1: 2.0}, operation="MULTIPLY").outputs[0], "FLOAT")
    c.done()


# Paths relative to the .blend resolve only once it is saved.
BLEND = os.path.join(OUT, "volsdffilter_b52.blend")
bpy.ops.wm.save_as_mainfile(filepath=BLEND, compress=True)
cases()
errors()
bpy.ops.wm.save_as_mainfile(filepath=BLEND, compress=True)
gnlib.record_geometry(os.path.join(OUT, "volsdffilter_b52.json"))

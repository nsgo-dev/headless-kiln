# Writes the OpenVDB files in testdata/grid/vdb with Blender's bundled openvdb module (a fog grid among float, half float, vector, integer and boolean grids, a double grid, active tiles, a level set sphere and a turned, unevenly scaled transform) and builds testdata/grid/volimport_b52.blend, whose objects' Geometry Nodes modifiers read them with Import VDB, a missing file and an empty path among them; and grid/volimport_b52.json, the whole geometry Blender evaluates for each: the imported volume's grids, which Blender orders by name, with the points of one grid, their values, indices, transform and background, or one grid sampled at fixed points.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_volume_import_fixtures.py -- <testdata dir>/grid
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


def moved(g, size, offset):
    g.transform = vdb.createLinearTransform(voxelSize=size)
    g.transform.postTranslate(offset)
    return g


def ball(i, j, k):
    """A density falling off from voxel (1, 0, -1), 0 beyond a radius of 3.5 voxels."""
    return max(0.0, 1 - math.sqrt((i - 1) ** 2 + j * j + (k + 1) ** 2) / 3.5)


def write_grids():
    # A fog grid with two inactive voxels that hold values inside the box of its active ones, a second float grid stored as half floats under a name that sorts first, and a grid of each other type kiln reads, all sharing one transform.
    density = moved(vdb.FloatGrid(), 0.25, (0.1, -0.2, 0.3))
    density.name = "density"
    acc = density.getAccessor()
    for i in range(-3, 6):
        for j in range(-4, 5):
            for k in range(-5, 4):
                v = ball(i, j, k)
                if v > 0:
                    acc.setValueOn((i, j, k), round(v, 3))
    for c, v in (((-2, 3, 2), 0.5), ((4, -3, -4), 0.25)):
        acc.setValueOff(c, v)
    temperature = moved(vdb.FloatGrid(background=-1.0), 0.25, (0.1, -0.2, 0.3))
    temperature.name = "Fuel"
    temperature.saveFloatAsHalf = True
    acc = temperature.getAccessor()
    for i in range(3):
        for j in range(2):
            acc.setValueOn((i, j, 10 + i), 20.0 + i + 0.5 * j)
    velocity = moved(vdb.Vec3SGrid(), 0.25, (0.1, -0.2, 0.3))
    velocity.name = "velocity"
    acc = velocity.getAccessor()
    for i in range(3):
        for k in range(2):
            acc.setValueOn((i, -1, k), (0.5 * i, -1.0 + k, 0.25 * (i + k)))
    ids = moved(vdb.Int32Grid(background=-7), 0.25, (0.1, -0.2, 0.3))
    ids.name = "id"
    acc = ids.getAccessor()
    for i in range(4):
        acc.setValueOn((i, 2 * i, -i), 100 * i - 3)
    flags = moved(vdb.BoolGrid(), 0.25, (0.1, -0.2, 0.3))
    flags.name = "flag"
    acc = flags.getAccessor()
    for i in range(5):
        acc.setValueOn((i, 0, 1), i % 2 == 0)
    vdb.write(os.path.join(DIR, "grids.vdb"), grids=[density, temperature, velocity, ids, flags])

    # A double grid, which Blender keeps as a type of its own that no float grid node reads.
    heat = moved(vdb.DoubleGrid(background=0.5), 0.5, (-1.0, 0.0, 2.0))
    heat.name = "heat"
    acc = heat.getAccessor()
    for i in range(3):
        acc.setValueOn((i, 1, 1), 1.0 / (i + 3))
    vdb.write(os.path.join(DIR, "double.vdb"), grids=[heat])

    # An active tile of 8 voxels a side, a voxel beside it and a value written over a corner of a second tile.
    tile = moved(vdb.FloatGrid(), 0.5, (0.0, 0.0, 0.0))
    tile.name = "density"
    tile.fill((0, 0, 0), (7, 7, 7), 0.75, True)
    tile.fill((8, 0, 0), (15, 7, 7), 0.25, True)
    acc = tile.getAccessor()
    acc.setValueOn((8, 0, 0), 1.0)
    acc.setValueOn((-1, 3, 3), 0.5)
    vdb.write(os.path.join(DIR, "tile.vdb"), grids=[tile])

    # A level set sphere, whose inside is inactive tiles and voxels of minus the background.
    sphere = vdb.createLevelSetSphere(radius=1.0, center=(0.2, 0.0, -0.1), voxelSize=0.2, halfWidth=2.0)
    sphere.name = "surface"
    vdb.write(os.path.join(DIR, "sphere.vdb"), grids=[sphere])

    # A transform that turns, scales unevenly and moves.
    turned = vdb.FloatGrid()
    turned.name = "density"
    t = vdb.createLinearTransform(voxelSize=0.3)
    t.preScale((1.0, 1.5, 0.5))
    t.postRotate(0.4, vdb.Axis.Z)
    t.postRotate(-0.3, vdb.Axis.X)
    t.postTranslate((0.5, 1.0, -0.25))
    turned.transform = t
    acc = turned.getAccessor()
    for i in range(3):
        for j in range(2):
            acc.setValueOn((i - 1, j, 2), 0.1 * (i + 1) + 0.05 * j)
    vdb.write(os.path.join(DIR, "turned.vdb"), grids=[turned])


def imported(c, path):
    return c.n("GeometryNodeImportVDB", {"Path": path}).outputs["Volume"]


def grid_points(name, path, grid, dt, join=True):
    """The points of grid, joined with the imported volume so its grids are recorded."""
    c = Case(name)
    vol = imported(c, path)
    g = c.n("GeometryNodeGetNamedGrid", {"Volume": vol, "Name": grid}, data_type=dt).outputs["Grid"]
    c.points(g, dt)
    if join:
        j = c.n("GeometryNodeJoinGeometry")
        c.t.link(c.geo, j.inputs[0])
        c.t.link(vol, j.inputs[0])
        c.geo = j.outputs[0]
    c.done()


def volume(name, path):
    """The imported volume alone."""
    c = Case(name)
    c.geo = imported(c, path)
    c.done()


def sampled(name, path, grid, pts):
    """The grid sampled trilinearly at each of pts."""
    c = Case(name, pts)
    vol = imported(c, path)
    g = c.n("GeometryNodeGetNamedGrid", {"Volume": vol, "Name": grid}).outputs["Grid"]
    s = c.n("GeometryNodeSampleGrid", {"Grid": g}, data_type="FLOAT")
    c.store("value", s.outputs[0], "FLOAT")
    c.done()


write_grids()
# Paths relative to the .blend resolve only once it is saved.
BLEND = os.path.join(OUT, "volimport_b52.blend")
bpy.ops.wm.save_as_mainfile(filepath=BLEND, compress=True)
grid_points("ImportDensity", "//vdb/grids.vdb", "density", "FLOAT")
grid_points("ImportHalf", "//vdb/grids.vdb", "Fuel", "FLOAT")
grid_points("ImportVelocity", "//vdb/grids.vdb", "velocity", "VECTOR")
grid_points("ImportInt", "//vdb/grids.vdb", "id", "INT")
grid_points("ImportBool", "//vdb/grids.vdb", "flag", "BOOLEAN")
grid_points("ImportDouble", "//vdb/double.vdb", "heat", "FLOAT", join=False)
grid_points("ImportTurned", "//vdb/turned.vdb", "density", "FLOAT")
grid_points("ImportMissingGrid", "//vdb/grids.vdb", "smoke", "FLOAT", join=False)
volume("ImportMissing", "//vdb/missing.vdb")
volume("ImportEmptyPath", "")
line = [(0.3 * i - 0.6, 0.2 * i - 0.1, 0.15 * i + 0.4) for i in range(12)] + [(6.0, 0.5, 0.5)]
sampled("ImportTileSample", "//vdb/tile.vdb", "density", line)
sampled("ImportSphereSample", "//vdb/sphere.vdb", "surface", [(0.2 + 0.15 * i, 0.05 * i, -0.1) for i in range(14)] + [(3.0, 3.0, 3.0)])
# The last two points are the inactive voxels that hold values.
sampled("ImportDensitySample", "//vdb/grids.vdb", "density", [(0.1 + 0.07 * i, -0.2 + 0.03 * i, 0.3 - 0.06 * i) for i in range(10)] + [(-0.4, 0.55, 0.8), (1.1, -0.95, -0.7)])
# Blender lists each active tile as one point, which kiln cannot tell from a leaf of voxels alike (TestVolumeImport skips it).
grid_points("ImportTilePoints", "//vdb/tile.vdb", "density", "FLOAT")
bpy.ops.wm.save_as_mainfile(filepath=BLEND, compress=True)
gnlib.record_geometry(os.path.join(OUT, "volimport_b52.json"))

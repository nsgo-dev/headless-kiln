# Builds testdata/grid/voldist_b52.blend, objects whose Geometry Nodes modifiers scatter points in volume grids with Distribute Points in Grid and Distribute Points in Volume in Grid and Random mode; testdata/grid/voldist_b52.json holds what Blender evaluates, written by gnlib.record_geometry. The spacings keep lattice points off the boundaries between voxels.
#
#   timeout 300 Blender -b --factory-startup --python make_volume_distribute_fixtures.py -- <testdata dir>/grid
import os
import sys

sys.dont_write_bytecode = True
# gnlib is in the directory above, volumelib beside the script.
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.dirname(os.path.dirname(os.path.abspath(__file__)))]
import gnlib  # noqa: E402
import bpy  # noqa: E402
from volumelib import Case, cube, field, to_grid  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()

LO, HI, RES = (-0.93, -1.07, -0.81), (1.11, 1.23, 0.77), (5, 6, 4)


def lattice(name, grid, spacing=(0.31, 0.27, 0.35), threshold=0.1):
    c = Case("Grid" + name)
    g = grid(c)
    d = c.n("GeometryNodeDistributePointsInGrid", mode="DENSITY_GRID")
    c.t.link(g, d.inputs["Grid"])
    d.inputs["Spacing"].default_value = spacing
    d.inputs["Threshold"].default_value = threshold
    c.geo = d.outputs[0]
    c.done()


def scatter(name, grid, density, seed):
    c = Case("Random" + name)
    g = grid(c)
    d = c.n("GeometryNodeDistributePointsInGrid", mode="DENSITY_RANDOM")
    c.t.link(g, d.inputs["Grid"])
    d.inputs["Density"].default_value = density
    d.inputs["Seed"].default_value = seed
    c.geo = d.outputs[0]
    c.done()


def volume(c):
    """A volume of a varying density grid, a second float grid, a vector grid and an integer grid, in that order."""
    vc, g = cube(c, RES, LO, HI, density=field(c))
    v = vc.outputs[0]
    _, g2 = cube(c, (3, 3, 3), (0, 0, 0), (1, 1, 1), density=0.6)
    for name, dt, grid in (("temp", "FLOAT", g2), ("vel", "VECTOR_FLOAT", to_grid(c, g, [("W", "VECTOR", (1.0, 2.0, 3.0))])["W"]), ("count", "INT", to_grid(c, g, [("I", "INT", 4)])["I"])):
        s = c.n("GeometryNodeStoreNamedGrid", {"Volume": v, "Name": name}, data_type=dt)
        c.t.link(grid, s.inputs["Grid"])
        v = s.outputs[0]
    return v


def in_volume(name, mode, **inputs):
    c = Case("Volume" + name)
    d = c.n("GeometryNodeDistributePointsInVolume", dict({"Volume": volume(c), "Mode": mode}, **inputs))
    c.geo = d.outputs[0]
    c.done()


def varying(c):
    return cube(c, RES, LO, HI, density=field(c))[1]


def dilated(c):
    return c.n("GeometryNodeGridDilateAndErode", {"Grid": varying(c), "Steps": 1}, data_type="FLOAT").outputs[0]


def transformed(c):
    vc, _ = cube(c, RES, LO, HI, density=field(c))
    vol = c.n("GeometryNodeTransform", {"Geometry": vc.outputs[0], "Translation": (0.2, -0.1, 0.3), "Rotation": (0.3, 0.2, 0.5), "Scale": (0.8, 1.3, 0.6)}).outputs[0]
    return c.n("GeometryNodeGetNamedGrid", {"Volume": vol, "Name": "density"}).outputs["Grid"]


def whole(c):
    return cube(c, (2, 2, 2), (0, 0, 0), (1, 1, 1), density=0.5)[1]


def tiled(c):
    return cube(c, (20, 18, 17), (-1, -1, -1), (1, 0.8, 0.6), density=0.7)[1]


lattice("Varying", varying)
lattice("Threshold", varying, threshold=0.6)
lattice("Dilated", dilated, threshold=-1.0)
lattice("Transformed", transformed, threshold=-1.0)
lattice("Tiled", tiled, (0.23, 0.29, 0.31))
lattice("Negative", varying, (-0.31, 0.27, 0.35))
lattice("Zero", varying, (0.31, 0.0, 0.35))
scatter("Varying", varying, 7.0, 3)
scatter("Seed", varying, 7.0, -7)
scatter("Transformed", transformed, 10.0, 2)
scatter("Tiled", tiled, 3.0, 5)
scatter("Whole", whole, 2.0, 0)
in_volume("Random", "Random", Density=7.0, Seed=3)
in_volume("Grid", "Grid", Spacing=(0.31, 0.27, 0.35), Threshold=0.1)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "voldist_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "voldist_b52.json"))

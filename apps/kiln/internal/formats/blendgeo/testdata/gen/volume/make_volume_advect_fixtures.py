# Builds testdata/grid/voladvect_b52.blend, objects whose Geometry Nodes modifiers move volume grids along velocity grids with Grid Advect, by each integration scheme and limiter. Each object's geometry is the points Grid to Points makes of the advected grid; testdata/grid/voladvect_b52.json holds what Blender evaluates, written by gnlib.record_geometry. The grids' voxels are cubes of 0.5 unless a case says otherwise, and no velocity moves a whole number of voxels in its time step.
#
#   timeout 300 Blender -b --factory-startup --python make_volume_advect_fixtures.py -- <testdata dir>/grid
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

LO, HI, RES = (-1, -1, -1), (1, 1.5, 0.5), (5, 6, 4)


def math(c, op, a, b, d=None):
    ins = {0: a, 1: b}
    if d is not None:
        ins[2] = d
    return c.n("ShaderNodeMath", ins, operation=op).outputs[0]


def swirl(k=1.0, off=(0.0, 0.0, 0.1)):
    """A velocity that varies over space: k (0.4y, -0.3x, 0.25z) + off."""
    def f(c):
        sep = c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputPosition").outputs[0]})
        return c.n("ShaderNodeCombineXYZ", {0: math(c, "MULTIPLY_ADD", sep.outputs[1], 0.4 * k, off[0]), 1: math(c, "MULTIPLY_ADD", sep.outputs[0], -0.3 * k, off[1]), 2: math(c, "MULTIPLY_ADD", sep.outputs[2], 0.25 * k, off[2])}).outputs[0]
    return f


def ramp(c):
    """A velocity of 10 max(0, -1.1 - x) along X: still over the grid, but fast in the velocity grid's background, which Field to Grid takes at the corner of its first voxel."""
    sep = c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputPosition").outputs[0]})
    m = math(c, "MULTIPLY", math(c, "MAXIMUM", math(c, "SUBTRACT", -1.1, sep.outputs[0]), 0.0), 10.0)
    return c.n("ShaderNodeCombineXYZ", {0: m, 1: 0.0, 2: 0.0}).outputs[0]


def density(c):
    return cube(c, RES, LO, HI, density=field(c))[1]


def transformed(translation=(0, 0, 0), rotation=(0, 0, 0), scale=(1, 1, 1)):
    def f(c):
        vc, _ = cube(c, RES, LO, HI, density=field(c))
        vol = c.n("GeometryNodeTransform", {"Geometry": vc.outputs[0], "Translation": translation, "Rotation": rotation, "Scale": scale}).outputs[0]
        return c.n("GeometryNodeGetNamedGrid", {"Volume": vol, "Name": "density"}).outputs["Grid"]
    return f


def background(c):
    return c.n("GeometryNodeSetGridBackground", {"Grid": density(c), "Background": 0.3}, data_type="FLOAT").outputs[0]


def tiled(c):
    return cube(c, (9, 9, 9), (-1, -1, -1), (1, 1, 1), density=0.7)[1]


def vectors(c):
    _, g = cube(c, RES, LO, HI, density=1.0)
    return to_grid(c, g, [("W", "VECTOR", swirl(-1.0, (0.3, 0.1, -0.2))(c))])["W"]


def advect(name, velocity=swirl(), dt=0.8, scheme="Semi-Lagrangian", limiter="None", grid=density, topology=None, data_type="FLOAT"):
    """A case advecting grid along a vector grid of velocity over topology, the grid's own by default; a velocity of None leaves Velocity unconnected."""
    c = Case("Advect" + name)
    g = grid(c)
    a = c.n("GeometryNodeGridAdvect", {"Time Step": dt, "Integration Scheme": scheme, "Limiter": limiter}, data_type=data_type)
    c.t.link(g, a.inputs["Grid"])
    if velocity is not None:
        c.t.link(to_grid(c, (topology or grid)(c), [("V", "VECTOR", velocity(c))])["V"], a.inputs["Velocity"])
    c.points(a.outputs[0], dt=data_type)
    c.done()


for s in ("Semi-Lagrangian", "Midpoint", "Runge-Kutta 3", "Runge-Kutta 4"):
    advect(s.replace("-", "").replace(" ", ""), scheme=s)
for s in ("MacCormack", "BFECC"):
    for lim in ("None", "Clamp", "Revert"):
        advect(s + lim, scheme=s, limiter=lim)
advect("Fast", swirl(3.0), scheme="Runge-Kutta 4")
advect("Backwards", swirl(), dt=-0.6)
advect("Background", grid=background, topology=density)
advect("VelocityGrid", topology=lambda c: cube(c, (7, 5, 6), (-1.3, -0.9, -1.2), (1.1, 1.6, 0.7), density=1.0)[1])
advect("VelocityBackground", ramp)
advect("Tiles", swirl(0.3), grid=tiled)
advect("Vector", scheme="MacCormack", limiter="Clamp", grid=vectors, topology=density, data_type="VECTOR")
advect("Mirrored", grid=transformed((0.2, -0.1, 0.3), scale=(-0.8, 0.8, 0.8)))
advect("Rotated", grid=transformed(rotation=(0.3, 0.2, 0.5)))
advect("Stretched", grid=transformed(scale=(1, 1.00001, 1)))
advect("Unconnected", None)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "voladvect_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "voladvect_b52.json"))

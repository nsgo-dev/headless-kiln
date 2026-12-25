# Builds testdata/grid/volmath_b52.blend, objects whose Geometry Nodes modifiers wire grids into function nodes: Math, Map Range, Vector Math, Compare, Integer Math and Float to Integer, of the level set testdata/grid/vdb/ball.vdb (written by make_volume_sdffilter_fixtures.py), of density grids, of a vector grid, and of two grids together, the same topology or not, with fields such as Position beside them. Each object's geometry is the points Grid to Points makes of the grid a case ends in, with its transform and background, or points that sample it, inactive voxels among them; testdata/grid/volmath_b52.json holds what Blender evaluates, written by gnlib.record_geometry. Two more objects end in errors kiln reports: an SDF filter of grid math, which is no level set, and math on grids of different transforms, which Blender leaves without a grid.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_volume_math_fixtures.py -- <testdata dir>/grid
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

# Points through the ball, its inactive voxels inside it among them, and far outside, where the background holds.
BALL_PTS = [(i * 0.1, j * 0.1, 0.0) for i in range(-6, 7) for j in (-2, 0)] + [(0.0, 0.0, 0.7), (5.0, 5.0, 5.0)]
DT = {"FLOAT": "FLOAT", "INT": "INT", "BOOLEAN": "BOOLEAN", "VECTOR": "FLOAT_VECTOR"}


def ball(c):
    v = c.n("GeometryNodeImportVDB", {"Path": "//vdb/ball.vdb"}).outputs[0]
    return c.n("GeometryNodeGetNamedGrid", {"Volume": v, "Name": "sdf"}).outputs["Grid"]


def density(c):
    """A density grid of 5x4x3 voxels holding a field that varies over it, with a background of 0.1."""
    _, g = cube(c, (5, 4, 3), background=0.1)
    return to_grid(c, g, [("D", "FLOAT", field(c))])["D"]


def tiled(c):
    """A density grid of 9 voxels a side: a tile of 8 and voxels beside it."""
    return cube(c, (9, 9, 9), density=0.7)[1]


def vectors(c):
    """A vector grid of each voxel's position over the density grid's topology."""
    return to_grid(c, density(c), [("V", "VECTOR", c.n("GeometryNodeInputPosition").outputs[0])])["V"]


def pos_x(c):
    return c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputPosition").outputs[0]}).outputs[0]


def dilated(c):
    return c.n("GeometryNodeGridDilateAndErode", {"Grid": ball(c), "Steps": 1}).outputs[0]


def node(idname, out=0, **props):
    """A function node of the inputs build gives, each a source of the case or a value, and its output out."""

    def make(*ins):
        def build(c):
            vals = {k: (v(c) if callable(v) else v) for k, v in enumerate(ins)}
            return c.n(idname, vals, **props).outputs[out]

        return build

    return make


def math(op, *ins):
    return node("ShaderNodeMath", operation=op)(*ins)


def case(name, build, dt="FLOAT", pts=None):
    c = Case(name)
    c.points(build(c), dt=dt)
    c.done()
    if pts is not None:
        c = Case(name + "Sampled", pts)
        s = c.n("GeometryNodeSampleGrid", {"Grid": build(c), "Interpolation": "Nearest Neighbor"}, data_type=dt)
        c.store("s", s.outputs[0], DT[dt])
        c.done()


def cases():
    # An SDF grid with a constant: its inactive voxels inside the ball take the new background.
    case("AddBall", math("ADD", ball, 0.05), pts=BALL_PTS)
    case("MultiplyBall", math("MULTIPLY", ball, 2.0), pts=BALL_PTS)
    case("PowerBall", math("POWER", ball, 2.0), pts=BALL_PTS)
    case("MultiplyAddBall", math("MULTIPLY_ADD", 3.0, ball, -0.1))
    # Fields beside a grid evaluate at each voxel, the background at index -1/2.
    case("AddBallPosition", math("ADD", ball, pos_x), pts=BALL_PTS)
    case("AddBallVoxelIndex", math("ADD", ball, lambda c: c.n("GeometryNodeInputVoxelIndex").outputs["X"]))
    case("MapRangeDensity", node("ShaderNodeMapRange")(density, -0.5, 1.0, 2.0, 5.0))
    case("MapRangeSteppedDensity", node("ShaderNodeMapRange", interpolation_type="STEPPED")(density, -0.5, 1.0, 2.0, 5.0, 4.0))
    case("MapRangeTiled", node("ShaderNodeMapRange")(tiled, 0.0, 1.0, -1.0, 1.0))
    case("TiledPosition", math("ADD", tiled, pos_x))
    case("VectorAdd", node("ShaderNodeVectorMath", operation="ADD")(vectors, (1.0, 2.0, 3.0)), dt="VECTOR")
    case("VectorCross", node("ShaderNodeVectorMath", operation="CROSS_PRODUCT")(vectors, (0.3, -0.2, 0.5)), dt="VECTOR")
    case("VectorLength", node("ShaderNodeVectorMath", "Value", operation="LENGTH")(vectors))
    case("CompareBall", node("FunctionNodeCompare", operation="LESS_THAN", data_type="FLOAT")(ball, 0.0), dt="BOOLEAN", pts=BALL_PTS)
    case("CompareVectors", node("FunctionNodeCompare", operation="GREATER_THAN", data_type="VECTOR", mode="LENGTH")(vectors, (0.5, 0.0, 0.0)), dt="BOOLEAN")
    # Two grids of one topology, the same grid twice, and grids whose active voxels differ, which take their union: a grid reads its background where it is inactive.
    density_too = lambda c: to_grid(c, ball(c), [("F", "FLOAT", pos_x(c))])["F"]  # noqa: E731
    case("BallPlusGrid", math("ADD", ball, density_too), pts=BALL_PTS)
    case("BallTimesBall", math("MULTIPLY", ball, ball))
    case("BallPlusDilated", math("ADD", ball, dilated), pts=BALL_PTS)
    case("DilatedMinusBall", math("SUBTRACT", dilated, ball), pts=BALL_PTS)
    voxels = lambda c: to_grid(c, c.n("GeometryNodeGridVoxelize", {"Grid": tiled(c)}).outputs[0], [("F", "FLOAT", pos_x(c))])["F"]  # noqa: E731
    case("TiledPlusVoxels", math("ADD", tiled, voxels), pts=[(0.0, 0.0, 0.0), (-0.9, -0.9, -0.9), (0.9, 0.9, 0.9), (5.0, 5.0, 5.0)])
    # Grids of other types, and math that chains.
    int_grid = lambda c: to_grid(c, ball(c), [("I", "INT", 3)])["I"]  # noqa: E731
    case("IntegerMultiply", node("FunctionNodeIntegerMath", operation="MULTIPLY")(int_grid, 2), dt="INT")
    case("IntegerPlusHalf", math("ADD", int_grid, 0.5))
    case("FloatToInteger", node("FunctionNodeFloatToInt", rounding_mode="FLOOR")(math("MULTIPLY", ball, 10.0)), dt="INT")
    case("Chained", math("ABSOLUTE", math("SUBTRACT", ball, 0.1)))


def errors():
    c = Case("ErrorMathNotLevelSet")
    c.points(c.n("GeometryNodeSDFGridMean", {"Grid": math("ADD", ball, 0.05)(c), "Width": 1, "Iterations": 1}).outputs[0], info=False)
    c.done()
    c = Case("ErrorDifferentTransforms")
    c.points(math("ADD", ball, density)(c), info=False)
    c.done()


# Paths relative to the .blend resolve only once it is saved.
BLEND = os.path.join(OUT, "volmath_b52.blend")
bpy.ops.wm.save_as_mainfile(filepath=BLEND, compress=True)
cases()
errors()
bpy.ops.wm.save_as_mainfile(filepath=BLEND, compress=True)
gnlib.record_geometry(os.path.join(OUT, "volmath_b52.json"))

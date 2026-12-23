# Builds testdata/grid/volfilter_b52.blend, objects whose Geometry Nodes modifiers filter volume grids: Prune Grid, Dilate and Erode Grid, Grid Mean and Grid Median, and Set Grid Background read back by Sample Grid Index. Each object's geometry is the points Grid to Points makes of the grid a case ends in, or points that sample it; testdata/grid/volfilter_b52.json holds what Blender evaluates, written by gnlib.record_geometry.
#
#   timeout 300 Blender -b --factory-startup --python make_volume_filter_fixtures.py -- <testdata dir>/grid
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


def math(c, op, a, b, d=None):
    ins = {0: a, 1: b}
    if d is not None:
        ins[2] = d
    return c.n("ShaderNodeMath", ins, operation=op).outputs[0]


def mix(c, f, a, b):
    return c.n("ShaderNodeMix", {"Factor": f, "A": a, "B": b}, data_type="FLOAT").outputs["Result"]


def voxels(c, res, fn, dt="FLOAT"):
    """A grid of res voxels from index 0, none of them a tile, holding fn(c, X, Y, Z) of each voxel's index."""
    _, g = cube(c, res)
    g = c.n("GeometryNodeGridVoxelize", {"Grid": g}, data_type="FLOAT").outputs[0]
    vi = c.n("GeometryNodeInputVoxelIndex")
    return to_grid(c, g, [("G", dt, fn(c, vi.outputs["X"], vi.outputs["Y"], vi.outputs["Z"]))])["G"]


def near_constant(c, x, y, z):
    """Leaf 0 holds 1 + 0.0001 ((X + 4) % 8), which spans 0.0007 around its first voxel; leaf 1 holds 2."""
    r = math(c, "FLOORED_MODULO", math(c, "ADD", x, 4), 8)
    return mix(c, math(c, "GREATER_THAN", x, 7.5), math(c, "MULTIPLY_ADD", r, 0.0001, 1.0), 2.0)


def near_constant_vector(c, x, y, z):
    """Leaf 0 holds (1 + 0.0001 ((X + 4) % 8), 0.0001 (Y % 8), 0), whose median taken channel by channel is no voxel's."""
    return c.n("ShaderNodeCombineXYZ", {0: near_constant(c, x, y, z), 1: math(c, "MULTIPLY", math(c, "FLOORED_MODULO", y, 8), 0.0001)}).outputs[0]


def l_shape(c, values=None):
    """Values, 1 by default, where x or y is at least 0, and the background 0 elsewhere."""
    sep = c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputPosition").outputs[0]})
    inside = math(c, "MAXIMUM", math(c, "GREATER_THAN", sep.outputs[0], -0.01), math(c, "GREATER_THAN", sep.outputs[1], -0.01))
    return inside if values is None else math(c, "MULTIPLY", inside, values)


def prune():
    for mode, th in (("Inactive", 0.01), ("SDF", 0.01), ("Threshold", 0.00065), ("Threshold", 0.00075)):
        c = Case("Prune%s%d" % (mode, th * 1e5))
        g = voxels(c, (16, 8, 8), near_constant)
        c.points(c.n("GeometryNodeGridPrune", {"Grid": g, "Mode": mode, "Threshold": th}, data_type="FLOAT").outputs[0], info=False)
        c.done()
    c = Case("PruneVector")
    g = voxels(c, (16, 8, 8), near_constant_vector, "VECTOR")
    c.points(c.n("GeometryNodeGridPrune", {"Grid": g, "Mode": "Threshold", "Threshold": (0.00075, 0.00075, 0.00075)}, data_type="VECTOR").outputs[0], "VECTOR", info=False)
    c.done()


def dilate_erode():
    for connect in ("Face", "Edge", "Vertex"):
        for steps in (2, -1):
            c = Case("Morph%s%s" % (connect, "Dilate" if steps > 0 else "Erode"))
            _, g = cube(c, (7, 7, 5), density=l_shape(c))
            c.points(c.n("GeometryNodeGridDilateAndErode", {"Grid": g, "Connectivity": connect, "Steps": steps}, data_type="FLOAT").outputs[0], info=False)
            c.done()
    # A tile of 8 voxels a side with voxels beside it, and with Preserve, a tile inside others that erosion leaves whole.
    for tiles in ("Ignore", "Expand", "Preserve"):
        for steps in (1, -1):
            c = Case("Tiles%s%s" % (tiles, "Dilate" if steps > 0 else "Erode"))
            _, g = cube(c, (9, 10, 9))
            c.points(c.n("GeometryNodeGridDilateAndErode", {"Grid": g, "Tiles": tiles, "Steps": steps}, data_type="FLOAT").outputs[0], info=False)
            c.done()
    c = Case("TilesPreserveInner")
    _, g = cube(c, (17, 17, 17))
    c.points(c.n("GeometryNodeGridDilateAndErode", {"Grid": g, "Tiles": "Preserve", "Steps": -1}, data_type="FLOAT").outputs[0], info=False)
    c.done()


def mean_median():
    for node in ("Mean", "Median"):
        for w, it in ((1, 1), (2, 1), (1, 2)):
            c = Case("%s%d_%d" % (node, w, it))
            _, g = cube(c, (9, 9, 7), density=l_shape(c, math(c, "ADD", field(c), 1.0)))
            c.points(c.n("GeometryNodeGrid" + node, {"Grid": g, "Width": w, "Iterations": it}, data_type="FLOAT").outputs[0], info=False)
            c.done()
        # Erosion leaves inactive voxels that keep their values, which the filters read, and drops the leaves it leaves empty.
        c = Case(node + "Eroded")
        _, g = cube(c, (9, 10, 11), density=field(c), background=0.1)
        g = c.n("GeometryNodeGridDilateAndErode", {"Grid": g, "Steps": -2}, data_type="FLOAT").outputs[0]
        c.points(c.n("GeometryNodeGrid" + node, {"Grid": g, "Width": 2, "Iterations": 2}, data_type="FLOAT").outputs[0], info=False)
        c.done()
        for w in (1, 0):
            c = Case("%sTiled%d" % (node, w))
            _, g = cube(c, (9, 10, 9))
            vi = c.n("GeometryNodeInputVoxelIndex")
            g = to_grid(c, g, [("G", "FLOAT", mix(c, vi.outputs["Is Tile"], field(c), 1.0))])["G"]
            c.points(c.n("GeometryNodeGrid" + node, {"Grid": g, "Width": w, "Iterations": 1}, data_type="FLOAT").outputs[0], info=False)
            c.done()
        for dt in ("INT", "VECTOR"):
            c = Case(node + dt.title())
            _, g = cube(c, (5, 6, 7), density=field(c), background=0.1)
            src = math(c, "MULTIPLY", field(c), 10) if dt == "INT" else c.n("GeometryNodeInputPosition").outputs[0]
            g = to_grid(c, g, [("G", dt, src)])["G"]
            c.points(c.n("GeometryNodeGrid" + node, {"Grid": g, "Width": 1, "Iterations": 1}, data_type=dt).outputs[0], dt, info=False)
            c.done()


def regions(c):
    """-0.3, the background, where x is under 0; 0.2 up to x = 0.35 and 0.4 beyond."""
    x = c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputPosition").outputs[0]}).outputs[0]
    return mix(c, math(c, "GREATER_THAN", x, 0.35), mix(c, math(c, "GREATER_THAN", x, 0.0), -0.3, 0.2), 0.4)


def background():
    pts = [(x, y, 3) for x in (0, 5, 8, 10, 13, 18, 30) for y in (1, 3, 12)]
    for src in ("Cube", "Eroded"):
        for update in (False, True):
            c = Case("Background%s%s" % (src, "Update" if update else "Keep"), pts)
            _, g = cube(c, (24, 8, 8), density=regions(c) if src == "Cube" else field(c), background=-0.3)
            if src == "Eroded":
                g = c.n("GeometryNodeGridDilateAndErode", {"Grid": g, "Steps": -2}, data_type="FLOAT").outputs[0]
            g = c.n("GeometryNodeSetGridBackground", {"Grid": g, "Background": 0.5, "Update Inactive": update}, data_type="FLOAT").outputs[0]
            sep = c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputPosition").outputs[0]})
            s = c.n("GeometryNodeSampleGridIndex", {"Grid": g, "X": sep.outputs[0], "Y": sep.outputs[1], "Z": sep.outputs[2]}, data_type="FLOAT")
            c.store("s", s.outputs[0], "FLOAT")
            c.done()


prune()
dilate_erode()
mean_median()
background()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "volfilter_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "volfilter_b52.json"))

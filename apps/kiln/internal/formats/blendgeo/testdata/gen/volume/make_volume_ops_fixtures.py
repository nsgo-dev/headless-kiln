# Builds testdata/grid/volops_b52.blend, objects whose Geometry Nodes modifiers change volume grids: Field to Grid with the Voxel Index input, Grid Gradient, Divergence, Curl and Laplacian, Voxelize Grid, Clip Grid and Cube Grid Topology. Each object's geometry is the points Grid to Points makes of the grid a case ends in; testdata/grid/volops_b52.json holds what Blender evaluates, written by gnlib.record_geometry.
#
#   timeout 300 Blender -b --factory-startup --python make_volume_ops_fixtures.py -- <testdata dir>/grid
import os
import sys

sys.dont_write_bytecode = True
# gnlib is in the directory above, volumelib beside the script.
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.dirname(os.path.dirname(os.path.abspath(__file__)))]
import gnlib  # noqa: E402
import bpy  # noqa: E402
from volumelib import Case, cube, field, steps, to_grid  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()


def vector_field(c):
    """A vector field that varies over the cube: (xy + z, yz - x, zx + 2y)."""
    sep = c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputPosition").outputs[0]})
    x, y, z = sep.outputs[0], sep.outputs[1], sep.outputs[2]

    def mul(a, b):
        return c.n("ShaderNodeMath", {0: a, 1: b}, operation="MULTIPLY").outputs[0]

    def mad(a, b, d):
        return c.n("ShaderNodeMath", {0: a, 1: b, 2: d}, operation="MULTIPLY_ADD").outputs[0]

    vx = c.n("ShaderNodeMath", {0: mul(x, y), 1: z}, operation="ADD").outputs[0]
    vy = c.n("ShaderNodeMath", {0: mul(y, z), 1: x}, operation="SUBTRACT").outputs[0]
    vz = mad(y, 2.0, mul(z, x))
    return c.n("ShaderNodeCombineXYZ", {0: vx, 1: vy, 2: vz}).outputs[0]


def dyadic(c):
    """A density field exact in single precision at voxel centres a power of two apart: x^2 + xy + x/4 - y/2 + z/2."""
    sep = c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputPosition").outputs[0]})
    x, y, z = sep.outputs[0], sep.outputs[1], sep.outputs[2]
    xx = c.n("ShaderNodeMath", {0: x, 1: x}, operation="MULTIPLY").outputs[0]
    xy = c.n("ShaderNodeMath", {0: x, 1: y}, operation="MULTIPLY").outputs[0]
    lin = c.n("ShaderNodeVectorMath", {0: c.n("GeometryNodeInputPosition").outputs[0], 1: (0.25, -0.5, 0.5)}, operation="DOT_PRODUCT").outputs["Value"]
    s = c.n("ShaderNodeMath", {0: xx, 1: xy}, operation="ADD").outputs[0]
    return c.n("ShaderNodeMath", {0: s, 1: lin}, operation="ADD").outputs[0]


def field_to_grid():
    for name, res, density, bg in (("Tiled", (9, 10, 9), 0.7, 0.0), ("Sparse", (17, 3, 3), "steps", 0.25)):
        for dt in ("FLOAT", "VECTOR", "BOOLEAN"):
            c = Case("FieldToGrid%s%s" % (name, dt.title()))
            _, g = cube(c, res, density=steps(c) if density == "steps" else density, background=bg)
            vi = c.n("GeometryNodeInputVoxelIndex")
            src = {"FLOAT": field(c), "VECTOR": c.n("GeometryNodeInputPosition").outputs[0], "BOOLEAN": vi.outputs["Is Tile"]}[dt]
            c.points(to_grid(c, g, [("G", dt, src)])["G"], dt)
            c.done()
    # Each output of Voxel Index on its own integer grid, over a grid with a tile.
    for out in ("X", "Y", "Z", "Extent X", "Extent Y", "Extent Z"):
        c = Case("VoxelIndex" + out.replace(" ", ""))
        _, g = cube(c, (9, 10, 9))
        vi = c.n("GeometryNodeInputVoxelIndex")
        c.points(to_grid(c, g, [("G", "INT", vi.outputs[out])])["G"], "INT")
        c.done()


def derivatives():
    c = Case("Gradient")
    _, g = cube(c, (9, 10, 11), density=field(c), background=0.1)
    gr = c.n("GeometryNodeGridGradient", {"Grid": g})
    c.points(gr.outputs[0], "VECTOR")
    c.done()
    # The Laplacian amplifies rounding by the inverse square of the voxel size, so this case keeps every value exact in single precision: voxel sizes and coefficients that are powers of two, and a field whose Laplacian is 2 inside.
    c = Case("Laplacian")
    _, g = cube(c, (9, 5, 17), density=dyadic(c), background=0.125)
    lp = c.n("GeometryNodeGridLaplacian", {"Grid": g})
    c.points(lp.outputs[0])
    c.done()
    # Over a constant tile and the voxels around it.
    for node, out_dt in (("GeometryNodeGridGradient", "VECTOR"), ("GeometryNodeGridLaplacian", "FLOAT")):
        c = Case(node[len("GeometryNodeGrid"):] + "Tiled")
        _, g = cube(c, (9, 10, 9))
        c.points(c.n(node, {"Grid": g}).outputs[0], out_dt)
        c.done()
    for node, out_dt in (("GeometryNodeGridDivergence", "FLOAT"), ("GeometryNodeGridCurl", "VECTOR")):
        c = Case(node[len("GeometryNodeGrid"):])
        _, g = cube(c, (7, 8, 9), lo=(-1, -0.5, 0), hi=(1, 1.5, 0.8))
        v = to_grid(c, g, [("V", "VECTOR", vector_field(c))])["V"]
        d = c.n(node, {"Grid": v})
        c.points(d.outputs[0], out_dt)
        c.done()


def topology():
    c = Case("Voxelize")
    _, g = cube(c, (20, 20, 20))
    c.points(c.n("GeometryNodeGridVoxelize", {"Grid": g}, data_type="FLOAT").outputs[0])
    c.done()
    c = Case("Clip")
    _, g = cube(c, (20, 20, 20))
    cl = c.n("GeometryNodeGridClip", {"Grid": g, "Min X": 2, "Min Y": -3, "Min Z": 5, "Max X": 13, "Max Y": 9, "Max Z": 30}, data_type="FLOAT")
    c.points(cl.outputs[0])
    c.done()
    # Cube Grid Topology over even and odd resolutions, offset index ranges and tiled extents, as it is and as Field to Grid fills it.
    for name, lo, hi, res, mn in (("Cube", (-1, -1, -1), (1, 1, 1), (4, 3, 5), (0, 0, 0)), ("CubeOffset", (-0.5, 0.25, -2), (1.5, 1.0, 0.5), (7, 2, 3), (2, -3, 5)), ("CubeTiled", (0, 0, 0), (2, 2, 2), (19, 17, 9), (-4, 0, 3))):
        c = Case("Topology" + name)
        ct = c.n("GeometryNodeCubeGridTopology", {"Bounds Min": lo, "Bounds Max": hi, "Resolution X": res[0], "Resolution Y": res[1], "Resolution Z": res[2], "Min X": mn[0], "Min Y": mn[1], "Min Z": mn[2]})
        c.points(ct.outputs[0], "BOOLEAN")
        c.done()
    c = Case("TopologyFilled")
    ct = c.n("GeometryNodeCubeGridTopology", {"Bounds Min": (-1, 0, 0), "Bounds Max": (1, 1, 2), "Resolution X": 5, "Resolution Y": 3, "Resolution Z": 4, "Min X": 1})
    c.points(to_grid(c, ct.outputs[0], [("G", "FLOAT", field(c))], dt_topology="BOOLEAN")["G"])
    c.done()


field_to_grid()
derivatives()
topology()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "volops_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "volops_b52.json"))

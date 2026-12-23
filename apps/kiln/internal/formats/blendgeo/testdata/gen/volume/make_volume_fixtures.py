# Builds testdata/grid/volume_b52.blend, objects whose Geometry Nodes modifiers make volume grids and read them back: Volume Cube, Get and Store Named Grid, Grid Info, Grid to Points, Sample Grid, Sample Grid Index, Set Grid Background and Set Grid Transform. Each object's geometry is the points Grid to Points makes of a grid, with what the other nodes give stored on them, or its own vertices with what Sample Grid gives there; testdata/grid/volume_b52.json holds what Blender evaluates, written by gnlib.record_geometry.
#
#   timeout 300 Blender -b --factory-startup --python make_volume_fixtures.py -- <testdata dir>/grid
import os
import random
import sys

sys.dont_write_bytecode = True
# gnlib is in the directory above, volumelib beside the script.
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.dirname(os.path.dirname(os.path.abspath(__file__)))]
import gnlib  # noqa: E402
import bpy  # noqa: E402
from volumelib import Case, cube, field, steps  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
rng = random.Random(61)


def cubes():
    for res, lo, hi in (((3, 3, 3), (-1, -1, -1), (1, 1, 1)), ((4, 5, 6), (-1, -0.5, 0), (1, 2, 0.3)), ((8, 8, 8), (-1, -1, -1), (1, 1, 1)), ((20, 20, 20), (-1, -1, -1), (1, 1, 1)), ((1, 2, 3), (0.5, 0.5, 0.5), (1, 1, 1)), ((2, 2, 2), (1, 1, 1), (1, 1, 1))):
        c = Case("Cube%d_%d_%d" % res)
        _, g = cube(c, res, lo, hi)
        c.points(g)
        c.done()
    c = Case("CubeField")
    _, g = cube(c, (9, 10, 11), density=field(c), background=0.1)
    c.points(g)
    c.done()
    c = Case("CubeSteps")
    _, g = cube(c, (17, 3, 3), density=steps(c), background=0.25)
    c.points(g)
    c.done()
    c = Case("CubeZero")
    _, g = cube(c, (4, 4, 4), density=0.0)
    c.points(g)
    c.done()


def sample_points():
    pts = [(rng.uniform(-1.3, 1.3), rng.uniform(-1.3, 1.3), rng.uniform(-1.3, 1.3)) for _ in range(40)]
    return pts + [(-1, -1, -1), (1, 1, 1), (0, 0, 0), (0.25, -0.25, 0.75), (2, 0, 0)]


def sampling():
    c = Case("Sample", sample_points())
    _, g = cube(c, (6, 7, 8), density=field(c), background=-0.5)
    pos = c.n("GeometryNodeInputPosition").outputs[0]
    for interp in ("Nearest Neighbor", "Trilinear", "Triquadratic"):
        s = c.n("GeometryNodeSampleGrid", {"Grid": g, "Position": pos, "Interpolation": interp}, data_type="FLOAT")
        c.store("s_" + interp.split()[0].lower(), s.outputs[0], "FLOAT")
    s = c.n("GeometryNodeSampleGrid", {"Grid": g}, data_type="FLOAT")
    c.store("s_unlinked", s.outputs[0], "FLOAT")
    idx = c.n("GeometryNodeInputIndex").outputs[0]
    ijk = []
    for k, (mul, add) in enumerate(((3, 1), (5, 2), (7, 3))):
        m = c.n("ShaderNodeMath", {0: idx, 1: mul, 2: add}, operation="MULTIPLY_ADD").outputs[0]
        ijk.append(c.n("ShaderNodeMath", {0: m, 1: 11}, operation="FLOORED_MODULO").outputs[0])
    off = [c.n("ShaderNodeMath", {0: s, 1: -2}, operation="ADD").outputs[0] for s in ijk]
    si = c.n("GeometryNodeSampleGridIndex", {"Grid": g, "X": off[0], "Y": off[1], "Z": off[2]}, data_type="FLOAT")
    c.store("s_index", si.outputs[0], "FLOAT")
    c.done()


def background():
    for update in (False, True):
        c = Case("Background" + ("Update" if update else "Keep"))
        _, g = cube(c, (17, 3, 3), density=steps(c), background=0.25)
        b = c.n("GeometryNodeSetGridBackground", {"Grid": g, "Background": 0.4, "Update Inactive": update}, data_type="FLOAT")
        c.points(b.outputs[0])
        c.done()
    c = Case("BackgroundSample", sample_points())
    _, g = cube(c, (17, 3, 3), density=steps(c), background=0.25)
    b = c.n("GeometryNodeSetGridBackground", {"Grid": g, "Background": 0.4, "Update Inactive": True}, data_type="FLOAT")
    s = c.n("GeometryNodeSampleGrid", {"Grid": b.outputs[0], "Position": c.n("GeometryNodeInputPosition").outputs[0], "Interpolation": "Trilinear"}, data_type="FLOAT")
    c.store("s", s.outputs[0], "FLOAT")
    c.done()


def transforms():
    for name, loc, rot, scale in (("TransformValid", (0.5, -1, 2), (0.3, 0.2, -0.4), (0.2, 0.3, 0.25)), ("TransformFlat", (0, 0, 0), (0, 0, 0), (0.2, 0.0, 0.2))):
        c = Case(name)
        _, g = cube(c, (3, 4, 5), density=field(c))
        m = c.n("FunctionNodeCombineTransform", {"Translation": loc, "Rotation": rot, "Scale": scale})
        st = c.n("GeometryNodeSetGridTransform", {"Grid": g, "Transform": m.outputs[0]}, data_type="FLOAT")
        c.points(st.outputs["Grid"])
        c.store("valid", st.outputs["Is Valid"], "BOOLEAN")
        c.done()


def moved():
    # Transform Geometry moves a volume's grids by their transforms.
    c = Case("TransformGeometry")
    vc, _ = cube(c, (3, 4, 5), density=field(c))
    tg = c.n("GeometryNodeTransform", {"Geometry": vc.outputs[0], "Translation": (0.3, -0.7, 1.1), "Rotation": (0.5, -0.2, 0.9), "Scale": (1.5, 0.5, 2.0)})
    g = c.n("GeometryNodeGetNamedGrid", {"Volume": tg.outputs[0], "Name": "density"})
    c.points(g.outputs["Grid"])
    c.done()


def joined():
    # Joining two volumes keeps the grids of both.
    c = Case("JoinVolumes")
    a, _ = cube(c, (2, 2, 2))
    b, g = cube(c, (3, 2, 2), density=0.2)
    st = c.n("GeometryNodeStoreNamedGrid", {"Volume": b.outputs[0], "Name": "other", "Grid": g}, data_type="FLOAT")
    j = c.n("GeometryNodeJoinGeometry")
    for s in (a.outputs[0], st.outputs[0], c.t.gin.outputs[0]):
        c.t.link(s, j.inputs[0])
    c.geo = j.outputs[0]
    c.done()


def named():
    # Store a copy of the density grid as "copy", take density out again with Remove, and read the copy back; the volume left keeps "copy" alone.
    c = Case("NamedRemove")
    vc, _ = cube(c, (3, 3, 3), density=field(c))
    keep = c.n("GeometryNodeGetNamedGrid", {"Volume": vc.outputs[0], "Name": "density", "Remove": False})
    st = c.n("GeometryNodeStoreNamedGrid", {"Volume": keep.outputs["Volume"], "Name": "copy", "Grid": keep.outputs["Grid"]}, data_type="FLOAT")
    rm = c.n("GeometryNodeGetNamedGrid", {"Volume": st.outputs[0], "Name": "density", "Remove": True})
    cp = c.n("GeometryNodeGetNamedGrid", {"Volume": rm.outputs["Volume"], "Name": "copy", "Remove": False})
    c.points(cp.outputs["Grid"])
    j = c.n("GeometryNodeJoinGeometry")
    for s in (c.geo, rm.outputs["Volume"], c.t.gin.outputs[0]):
        c.t.link(s, j.inputs[0])
    c.geo = j.outputs[0]
    c.done()
    # A name no grid has gives no grid, whose points are none.
    c = Case("NamedMissing")
    vc, _ = cube(c, (3, 3, 3))
    g = c.n("GeometryNodeGetNamedGrid", {"Volume": vc.outputs[0], "Name": "nothing"})
    c.points(g.outputs["Grid"], info=False)
    c.done()
    # Storing a grid under a name a grid already has replaces it in place.
    c = Case("NamedReplace")
    vc, g = cube(c, (2, 2, 2))
    a = c.n("GeometryNodeStoreNamedGrid", {"Volume": vc.outputs[0], "Name": "a", "Grid": g}, data_type="FLOAT")
    _, g2 = cube(c, (3, 2, 2), density=0.2)
    b = c.n("GeometryNodeStoreNamedGrid", {"Volume": a.outputs[0], "Name": "density", "Grid": g2}, data_type="FLOAT")
    j = c.n("GeometryNodeJoinGeometry")
    c.t.link(b.outputs[0], j.inputs[0])
    c.t.link(c.t.gin.outputs[0], j.inputs[0])
    c.geo = j.outputs[0]
    c.done()


cubes()
sampling()
background()
transforms()
moved()
joined()
named()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "volume_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "volume_b52.json"))

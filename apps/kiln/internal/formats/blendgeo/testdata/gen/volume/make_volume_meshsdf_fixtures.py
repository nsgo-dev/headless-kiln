# Builds testdata/grid/volmeshsdf_b52.blend, objects whose Geometry Nodes modifiers make SDF grids of meshes: Mesh to SDF Grid of a cube, a sphere, a rotated and scaled box and a wall thinner than a voxel at band widths 1 to 5, the same grids through each SDF Grid filter, and meshes that take the band's edge cases (triangles many voxels long, faces on the voxel lattice, an open box, solids that overlap or hold one another, a solid far from the origin). Each object's geometry is the points Grid to Points makes of the grid, with its values and voxel indices.
#
# testdata/grid/volmeshsdf_b52.json holds the active voxels Blender evaluates, by object: "coords", the voxels' X, Y and Z as signed 16-bit integers, and "values", their values as 32-bit floats, both little endian in base64.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_volume_meshsdf_fixtures.py -- <testdata dir>/grid
import base64
import json
import os
import sys

sys.dont_write_bytecode = True
# gnlib is in the directory above, volumelib beside the script.
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.dirname(os.path.dirname(os.path.abspath(__file__)))]
import gnlib  # noqa: E402
import bpy  # noqa: E402
import numpy as np  # noqa: E402
from volumelib import Case  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()


def moved(c, m, at=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1)):
    return c.n("GeometryNodeTransform", {"Geometry": m, "Translation": at, "Rotation": rot, "Scale": scale}).outputs[0]


def box(c, size, **move):
    return moved(c, c.n("GeometryNodeMeshCube", {"Size": size}).outputs[0], **move)


def ball(c, r, segments=12, rings=6, **move):
    return moved(c, c.n("GeometryNodeMeshUVSphere", {"Segments": segments, "Rings": rings, "Radius": r}).outputs[0], **move)


def joined(c, *parts):
    j = c.n("GeometryNodeJoinGeometry")
    for p in parts:
        c.t.link(p, j.inputs[0])
    return j.outputs[0]


def open_box(c):
    """A box without its top face."""
    m = c.n("GeometryNodeMeshCube", {"Size": (1.9, 1.7, 1.5)}).outputs[0]
    top = c.n("FunctionNodeCompare", {0: c.n("ShaderNodeSeparateXYZ", {0: c.n("GeometryNodeInputNormal").outputs[0]}).outputs[2], 1: 0.5}, data_type="FLOAT", operation="GREATER_THAN")
    m = c.n("GeometryNodeDeleteGeometry", {"Geometry": m, "Selection": top.outputs[0]}, domain="FACE").outputs[0]
    return moved(c, m, (0.11, -0.07, 0.05), (0.3, 0.2, 0.1))


# The four shapes of the band widths and the filters, with their voxel sizes.
SHAPES = {
    "Cube": (lambda c: box(c, (2.1, 2.1, 2.1)), 0.33),
    "Sphere": (lambda c: ball(c, 0.93, at=(0.81, 0.47, 0.33), rot=(0.3, 0.2, 0.1)), 0.2),
    "Rotated": (lambda c: box(c, (1.7, 1.7, 1.7), at=(0.13, -0.07, 0.05), rot=(0.4, 0.3, 0.2), scale=(1.2, 0.7, 0.9)), 0.23),
    "Wall": (lambda c: box(c, (2.3, 0.07, 1.6), at=(0.04, 0.03, -0.02), rot=(0.1, 0.05, 0.2)), 0.2),
}
# The harder meshes, with their voxel sizes and band widths.
HARD = {
    # Triangles 19 voxels long and more.
    "Long": (lambda c: box(c, (3.61, 0.47, 0.71), at=(0.03, 0.05, -0.02), rot=(0.2, 0.1, 0.3)), 0.1, 4),
    # Faces on the voxels' centres.
    "Lattice": (lambda c: box(c, (2, 2, 2)), 0.25, 3),
    "Open": (open_box, 0.2, 4),
    "Overlap": (lambda c: joined(c, box(c, (1.3, 1.1, 1.2), at=(0.02, 0.01, 0.03)), ball(c, 0.71, at=(0.63, 0.41, 0.37))), 0.17, 3),
    # A box inside another has no surface of its own in the grid.
    "Nested": (lambda c: joined(c, box(c, (2.1, 2.3, 1.9), at=(0.02, 0.01, 0.03)), box(c, (0.7, 0.8, 0.6), rot=(0.2, 0.1, 0))), 0.21, 2),
    "Far": (lambda c: box(c, (0.93, 0.71, 0.83), at=(11.3, -7.9, 5.2), rot=(0.4, 0.2, 0.1)), 0.13, 4),
    "Mirrored": (lambda c: box(c, (1.7, 1.7, 1.7), at=(0.13, -0.07, 0.05), rot=(0.1, 0.2, 0.3)), -0.25, 4),
}
FILTERS = {
    "Offset": {"Distance": 0.07},
    "Mean": {"Width": 1, "Iterations": 1},
    "Median": {"Width": 1, "Iterations": 1},
    "Laplacian": {"Iterations": 1},
    "MeanCurvature": {"Iterations": 1},
    "Fillet": {"Iterations": 1},
}


def sdf(c, mesh, vs, band):
    return c.n("GeometryNodeMeshToSDFGrid", {"Mesh": mesh, "Voxel Size": vs, "Band Width": band}).outputs[0]


def voxels(c, grid):
    """Ends c in the points of grid, with their values and voxel indices."""
    gp = c.n("GeometryNodeGridToPoints", {"Grid": grid}, data_type="FLOAT")
    c.geo = gp.outputs["Points"]
    for out, dt in (("Value", "FLOAT"), ("X", "INT"), ("Y", "INT"), ("Z", "INT")):
        c.store(out.lower(), gp.outputs[out], dt)
    c.done()


for name, (build, vs) in SHAPES.items():
    for band in range(1, 6):
        c = Case("%s%d" % (name, band))
        voxels(c, sdf(c, build(c), vs, band))
    for node, inputs in FILTERS.items():
        c = Case(name + node)
        voxels(c, c.n("GeometryNodeSDFGrid" + node, dict({"Grid": sdf(c, build(c), vs, 3)}, **inputs)).outputs[0])
for name, (build, vs, band) in HARD.items():
    c = Case(name)
    voxels(c, sdf(c, build(c), vs, band))

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "volmeshsdf_b52.blend"), compress=True)
dg = bpy.context.evaluated_depsgraph_get()
golden = {}
for ob in bpy.context.scene.objects:
    # The attributes live only as long as the geometry set.
    geometry = ob.evaluated_get(dg).evaluated_geometry()
    attrs = geometry.pointcloud.attributes
    columns = {}
    for name, dt in (("x", np.int32), ("y", np.int32), ("z", np.int32), ("value", np.float32)):
        columns[name] = np.zeros(len(attrs[name].data), dt)
        attrs[name].data.foreach_get("value", columns[name])
    coords = np.stack([columns["x"], columns["y"], columns["z"]], -1)
    golden[ob.name] = {
        "coords": base64.b64encode(coords.astype("<i2").tobytes()).decode(),
        "values": base64.b64encode(columns["value"].astype("<f4").tobytes()).decode(),
    }
    print(ob.name, len(coords))
with open(os.path.join(OUT, "volmeshsdf_b52.json"), "w") as f:
    json.dump(golden, f, indent=0, sort_keys=True)

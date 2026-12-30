# Builds testdata/grid/volsdfmesh_b52.blend, objects whose Geometry Nodes modifiers mesh SDF grids with Grid to Mesh and Volume to Mesh: the grid of a sphere, two spheres joined, cut and offset, one of points, one over a threshold, one mirrored by a negative voxel size and one that grid math has made a plain grid. Each object's mesh is measured into testdata/grid/volsdfmesh_b52.json as make_volume_mesh_fixtures.py measures its own.
#
#   timeout 300 Blender -b --factory-startup --disable-autoexec --python make_volume_sdfmesh_fixtures.py -- <testdata dir>/grid
import json
import os
import sys

sys.dont_write_bytecode = True
# gnlib is in the directory above, volumelib beside the script.
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.dirname(os.path.dirname(os.path.abspath(__file__)))]
import gnlib  # noqa: E402
import bmesh  # noqa: E402
import bpy  # noqa: E402
from volumelib import Case  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()


def ball(c, at=(0, 0, 0), vs=0.11):
    m = c.n("GeometryNodeMeshIcoSphere", {"Radius": 0.8, "Subdivisions": 3}).outputs["Mesh"]
    m = c.n("GeometryNodeTransform", {"Geometry": m, "Translation": at}).outputs[0]
    return c.n("GeometryNodeMeshToSDFGrid", {"Mesh": m, "Voxel Size": vs, "Band Width": 3}).outputs[0]


def two(c, op):
    a, b = ball(c), ball(c, (0.7, 0.2, 0.1))
    nd = c.n("GeometryNodeSDFGridBoolean", operation=op)
    if op == "DIFFERENCE":
        c.t.link(a, nd.inputs["Grid 1"])
    else:
        c.t.link(a, nd.inputs["Grid 2"])
    c.t.link(b, nd.inputs["Grid 2"])
    return nd.outputs[0]


def points(c):
    m = c.n("GeometryNodeMeshIcoSphere", {"Radius": 0.8, "Subdivisions": 1}).outputs["Mesh"]
    p = c.n("GeometryNodeMeshToPoints", {"Mesh": m, "Radius": 0.5}).outputs[0]
    return c.n("GeometryNodePointsToSDFGrid", {"Points": p, "Voxel Size": 0.11, "Radius": 0.5}).outputs[0]


GRIDS = {
    "Sphere": (ball, 0.0),
    "Threshold": (ball, 0.1),
    "Mirrored": (lambda c: ball(c, vs=-0.11), 0.0),
    "Union": (lambda c: two(c, "UNION"), 0.0),
    "Intersect": (lambda c: two(c, "INTERSECT"), 0.0),
    "Difference": (lambda c: two(c, "DIFFERENCE"), 0.0),
    "Offset": (lambda c: c.n("GeometryNodeSDFGridOffset", {"Grid": ball(c), "Distance": 0.1}).outputs[0], 0.0),
    "Points": (points, 0.0),
    # Grid math makes a grid that is no SDF grid, whose higher values are inside.
    "Math": (lambda c: c.n("ShaderNodeMath", {0: ball(c), 1: 1.0}, operation="MULTIPLY").outputs[0], 0.0),
}
for name, (build, th) in GRIDS.items():
    c = Case("Grid" + name)
    c.geo = c.n("GeometryNodeGridToMesh", {"Grid": build(c), "Threshold": th}).outputs[0]
    c.done()
for mode, extra in (("Grid", {}), ("Amount", {"Voxel Amount": 14}), ("Size", {"Voxel Size": 0.15})):
    c = Case("Volume" + mode)
    s = c.n("GeometryNodeStoreNamedGrid", {"Name": "sdf", "Grid": ball(c)}, data_type="FLOAT")
    c.geo = c.n("GeometryNodeVolumeToMesh", dict({"Volume": s.outputs[0], "Resolution Mode": mode, "Threshold": 0.0}, **extra)).outputs[0]
    c.done()

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "volsdfmesh_b52.blend"), compress=True)
dg = bpy.context.evaluated_depsgraph_get()
out = {}
for ob in bpy.context.scene.objects:
    me = ob.evaluated_get(dg).to_mesh()
    bm = bmesh.new()
    bm.from_mesh(me)
    ps = [v.co for v in me.vertices]
    out[ob.name] = {
        "vertices": len(me.vertices),
        "faces": len(me.polygons),
        "volume": bm.calc_volume(signed=True),
        "area": sum(f.calc_area() for f in bm.faces),
        "min": [min((p[a] for p in ps), default=0) for a in range(3)],
        "max": [max((p[a] for p in ps), default=0) for a in range(3)],
        "smooth": any(p.use_smooth for p in me.polygons),
    }
    print(ob.name, out[ob.name]["vertices"], out[ob.name]["faces"], out[ob.name]["volume"])
    bm.free()
    ob.evaluated_get(dg).to_mesh_clear()
with open(os.path.join(OUT, "volsdfmesh_b52.json"), "w") as f:
    json.dump(out, f, indent=1, sort_keys=True)
    f.write("\n")

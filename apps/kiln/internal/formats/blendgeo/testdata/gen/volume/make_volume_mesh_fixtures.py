# Builds testdata/grid/volmesh_b52.blend, objects whose Geometry Nodes modifiers mesh volume grids with Grid to Mesh and Volume to Mesh, and make them from meshes with Mesh to Volume and Mesh to Density Grid. Each object's mesh is measured into testdata/grid/volmesh_b52.json: its vertex and face counts, enclosed volume, area and bounds.
#
#   timeout 300 Blender -b --factory-startup --python make_volume_mesh_fixtures.py -- <testdata dir>/grid
import json
import os
import sys

sys.dont_write_bytecode = True
# gnlib is in the directory above, volumelib beside the script.
sys.path[:0] = [os.path.dirname(os.path.abspath(__file__)), os.path.dirname(os.path.dirname(os.path.abspath(__file__)))]
import gnlib  # noqa: E402
import bmesh  # noqa: E402
import bpy  # noqa: E402
from volumelib import Case, cube, to_grid  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()


def ball(c, sdf):
    """|p| - 0.6, a signed distance, or the density 1 - |p|."""
    pos = c.n("GeometryNodeInputPosition").outputs[0]
    r = c.n("ShaderNodeVectorMath", {0: pos}, operation="LENGTH").outputs["Value"]
    if sdf:
        return c.n("ShaderNodeMath", {0: r, 1: 0.6}, operation="SUBTRACT").outputs[0]
    return c.n("ShaderNodeMath", {0: r, 1: -1.0, 2: 1.0}, operation="MULTIPLY_ADD").outputs[0]


def grid_to_mesh():
    # A background above the threshold meshes where the grid's own values meet it too.
    for name, sdf, th, bg in (("Density", False, 0.3, 0.0), ("DensityBackground", False, 0.3, 0.5), ("SDF", True, 0.0, 0.0), ("SDFThreshold", True, 0.1, 0.0)):
        c = Case("GridToMesh" + name)
        _, g = cube(c, (12, 12, 12), density=ball(c, sdf), background=bg)
        c.geo = c.n("GeometryNodeGridToMesh", {"Grid": g, "Threshold": th}).outputs[0]
        c.done()
    c = Case("GridToMeshMoved")
    vc, _ = cube(c, (9, 12, 10), lo=(-0.4, -1, 0.2), hi=(1.2, 0.5, 1.5), density=ball(c, False))
    tr = c.n("GeometryNodeTransform", {"Geometry": vc.outputs[0], "Translation": (0.3, 0, -0.2), "Rotation": (0.2, 0.4, -0.3), "Scale": (1.5, 1.2, 1.4)})
    g = c.n("GeometryNodeGetNamedGrid", {"Volume": tr.outputs[0], "Name": "density"}).outputs["Grid"]
    c.geo = c.n("GeometryNodeGridToMesh", {"Grid": g, "Threshold": 0.3}).outputs[0]
    c.done()


def volume_to_mesh():
    for mode, extra in (("Grid", {}), ("Amount", {"Voxel Amount": 7}), ("Size", {"Voxel Size": 0.27})):
        c = Case("VolumeToMesh" + mode)
        vc, _ = cube(c, (12, 12, 12), density=ball(c, False))
        ins = {"Volume": vc.outputs[0], "Resolution Mode": mode, "Threshold": 0.3}
        ins.update(extra)
        c.geo = c.n("GeometryNodeVolumeToMesh", ins).outputs[0]
        c.done()
    # Two float grids and a vector grid, which is not meshed.
    c = Case("VolumeToMeshGrids")
    vc, g = cube(c, (12, 12, 12), density=ball(c, False))
    v = to_grid(c, g, [("V", "VECTOR", c.n("GeometryNodeInputPosition").outputs[0])])["V"]
    s = c.n("GeometryNodeStoreNamedGrid", {"Volume": vc.outputs[0], "Name": "b", "Grid": g}, data_type="FLOAT")
    s = c.n("GeometryNodeStoreNamedGrid", {"Volume": s.outputs[0], "Name": "v", "Grid": v}, data_type="VECTOR_FLOAT")
    c.geo = c.n("GeometryNodeVolumeToMesh", {"Volume": s.outputs[0], "Threshold": 0.3}).outputs[0]
    c.done()


def sphere(c):
    return c.n("GeometryNodeMeshIcoSphere", {"Radius": 0.8, "Subdivisions": 2}).outputs["Mesh"]


def from_mesh():
    for mode, extra in (("Size", {"Voxel Size": 0.1}), ("Amount", {"Voxel Amount": 24})):
        c = Case("MeshToVolume" + mode)
        ins = {"Mesh": sphere(c), "Density": 2.0, "Resolution Mode": mode, "Interior Band Width": 0.2}
        ins.update(extra)
        mv = c.n("GeometryNodeMeshToVolume", ins)
        c.geo = c.n("GeometryNodeVolumeToMesh", {"Volume": mv.outputs[0], "Threshold": 0.5}).outputs[0]
        c.done()
    c = Case("MeshToDensityGrid")
    d = c.n("GeometryNodeMeshToDensityGrid", {"Mesh": sphere(c), "Density": 1.5, "Voxel Size": 0.08, "Gradient Width": 0.3})
    c.geo = c.n("GeometryNodeGridToMesh", {"Grid": d.outputs[0], "Threshold": 0.4}).outputs[0]
    c.done()


grid_to_mesh()
volume_to_mesh()
from_mesh()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "volmesh_b52.blend"), compress=True)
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
    bm.free()
    ob.evaluated_get(dg).to_mesh_clear()
with open(os.path.join(OUT, "volmesh_b52.json"), "w") as f:
    json.dump(out, f, indent=1, sort_keys=True)
    f.write("\n")

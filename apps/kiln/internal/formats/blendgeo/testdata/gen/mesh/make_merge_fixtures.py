# Builds testdata/mesh/merge_b52.blend, objects whose Geometry Nodes modifiers merge mesh vertices by Merge by Distance, in All and Connected mode, and mesh vertices and point cloud points by Merge Points, with and without a selection, on meshes and point clouds with attributes of each type on each domain; and merge_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_merge_fixtures.py -- <testdata dir>/mesh
import os
import random
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(83)
rng = random.Random(83)
row = [0]
TYPES = ("FLOAT", "INT", "BOOLEAN", "FLOAT_VECTOR", "FLOAT_COLOR", "QUATERNION", "FLOAT4X4")


def attributed(me):
    """Gives mesh me a point attribute of each type, and edge, face and corner attributes of a few."""
    for i, dt in enumerate(TYPES):
        gnlib.set_attribute(me, "p%d" % i, dt, "POINT", [vals.one(dt) for _ in me.vertices])
    if len(me.edges):
        for n, dt in (("ei", "INT"), ("ef", "FLOAT"), ("eb", "BOOLEAN")):
            gnlib.set_attribute(me, n, dt, "EDGE", [vals.one(dt) for _ in me.edges])
    if len(me.polygons):
        for n, dt in (("ki", "INT"), ("kf", "FLOAT"), ("kb", "BOOLEAN")):
            gnlib.set_attribute(me, n, dt, "FACE", [vals.one(dt) for _ in me.polygons])
        for n, dt in (("cv", "FLOAT_VECTOR"), ("ci", "INT"), ("cb", "BOOLEAN")):
            gnlib.set_attribute(me, n, dt, "CORNER", [vals.one(dt) for _ in me.loops])
    return me


def loose(name, n=40):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(rng.random(), rng.random(), 0.2 * rng.random()) for _ in range(n)], [], [])
    me.update()
    return me


def line(name, xs):
    """Loose vertices along x, some just within the merge distance of each other; Blender merges vertices exactly the distance apart or not by arithmetic of its own."""
    me = bpy.data.meshes.new(name)
    me.from_pydata([(x, 0, 0) for x in xs], [], [])
    me.update()
    return me


def doubled(name):
    """The test mesh with a copy of it moved by less than the merge distance, so each vertex has a double."""
    base = gnlib.test_mesh(name + "_a")
    me = bpy.data.meshes.new(name)
    v = [tuple(x.co) for x in base.vertices]
    off = len(v)
    verts = v + [(x + 0.01, y - 0.005, z + 0.007) for x, y, z in v]
    faces = [tuple(p.vertices) for p in base.polygons]
    faces += [tuple(i + off for i in f) for f in faces]
    edges = [(14, 15), (14 + off, 15 + off)]
    me.from_pydata(verts, edges, faces)
    me.update()
    return me


def case(name, me, dist, mode="All", select=None, cloud=False, merge_id=None):
    attributed(me)
    ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
    row[0] += 1
    t = gnlib.Tree(name)
    src = t.gin.outputs[0]
    if cloud:
        mp = t.node("GeometryNodeMeshToPoints")
        t.link(src, mp.inputs[0])
        src = mp.outputs[0]
    if merge_id is None:
        m = t.node("GeometryNodeMergeByDistance")
        m.inputs["Mode"].default_value = mode
        m.inputs["Distance"].default_value = dist
    else:
        # Merge Points with the merge ID of each element its index divided by merge_id, rounded down, so runs of merge_id elements merge.
        m = t.node("GeometryNodeMergePoints")
        idx = t.node("GeometryNodeInputIndex")
        div = t.node("ShaderNodeMath", operation="DIVIDE")
        t.link(idx.outputs[0], div.inputs[0])
        div.inputs[1].default_value = merge_id
        fl = t.node("ShaderNodeMath", operation="FLOOR")
        t.link(div.outputs[0], fl.inputs[0])
        t.link(fl.outputs[0], m.inputs["Merge ID"])
    t.link(src, m.inputs[0])
    if select is not None:
        # Selects the elements whose index modulo select is not zero.
        idx = t.node("GeometryNodeInputIndex")
        mod = t.node("ShaderNodeMath", operation="FLOORED_MODULO")
        t.link(idx.outputs[0], mod.inputs[0])
        mod.inputs[1].default_value = select
        t.link(mod.outputs[0], m.inputs["Selection"])
    t.link(m.outputs[0], t.gout.inputs[0])
    t.attach(ob)


case("MergeLoose", loose("MergeLoose"), 0.2)
case("MergeLooseSelect", loose("MergeLooseSelect"), 0.2, select=3)
case("MergeNear", line("MergeNear", [0, 0.49, 1, 3, 3.45, 3.7, 3.94, 5, 5.26, 7]), 0.5)
case("MergeLooseConnected", loose("MergeLooseConnected"), 0.2, mode="Connected")
case("MergeDoubled", doubled("MergeDoubled"), 0.05)
case("MergeDoubledConnected", doubled("MergeDoubledConnected"), 0.05, mode="Connected")
case("MergeCollapse", gnlib.test_mesh("MergeCollapse"), 0.55)
case("MergeCollapseConnected", gnlib.test_mesh("MergeCollapseConnected"), 0.55, mode="Connected")
case("MergeCollapseSelect", gnlib.test_mesh("MergeCollapseSelect"), 0.55, select=2)
case("MergeGrid", gnlib.grid_mesh("MergeGrid"), 0.42)
case("MergePointsCloud", loose("MergePointsCloud", 12), 0, cloud=True, merge_id=3)
case("MergePointsCloudSelect", loose("MergePointsCloudSelect", 12), 0, select=4, cloud=True, merge_id=3)
case("MergePointsMesh", gnlib.test_mesh("MergePointsMesh"), 0, merge_id=2)
case("MergePointsMeshSelect", gnlib.test_mesh("MergePointsMeshSelect"), 0, select=3, merge_id=2)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "merge_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "merge_b52.json"))

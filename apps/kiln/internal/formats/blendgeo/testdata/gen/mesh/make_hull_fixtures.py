# Builds testdata/mesh/hull_b52.blend, objects whose Geometry Nodes modifiers make the convex hull of a box, of loose points in and on a box, on a plane, on a line and alone, and of meshes joined with point clouds, curves and instances; and hull_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_hull_fixtures.py -- <testdata dir>/mesh
import math
import os
import random
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(71)
row = [0]


def box_mesh(name):
    """A box sheared so that its faces stay exactly flat, with one side split into two triangles: the test mesh's points come within float rounding of its hull's faces and edges, where Blender keeps or leaves them out by its own arithmetic."""
    me = bpy.data.meshes.new(name)
    verts = [(x + 0.25 * y, y, z + 0.5 * x) for z in (0, 1) for y in (0, 1) for x in (0, 1)]
    faces = [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6), (0, 6, 2), (1, 3, 7, 5)]
    me.from_pydata(verts, [], faces)
    me.update()
    return me


def points_mesh(name, verts):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], [])
    me.update()
    return me


class Case:
    """An object on a box, or on mesh me, with point attribute f, edge attribute e, face attribute k and corner attribute c, whose tree's geometry output is the convex hull of what geo makes of its input."""

    def __init__(self, name, me=None, geo=None):
        me = me or box_mesh(name)
        # Attributes go only on domains with elements: a .blend file keeps no layer for an empty one.
        for n, dt, d, els in (("f", "FLOAT", "POINT", me.vertices), ("e", "INT", "EDGE", me.edges), ("k", "INT", "FACE", me.polygons), ("c", "FLOAT_VECTOR", "CORNER", me.loops)):
            if len(els):
                gnlib.set_attribute(me, n, dt, d, [vals.one(dt) for _ in els])
        self.me = me
        self.ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
        row[0] += 1
        self.t = gnlib.Tree(name)
        src = self.t.gin.outputs[0]
        if geo:
            src = geo(self, src)
        h = self.t.node("GeometryNodeConvexHull")
        self.t.link(src, h.inputs[0])
        self.t.link(h.outputs[0], self.t.gout.inputs[0])
        self.t.attach(self.ob)

    def n(self, idname, **props):
        return self.t.node(idname, **props)


def joined(c, src, *socks):
    j = c.n("GeometryNodeJoinGeometry")
    for s in (*socks, src):
        c.t.link(s, j.inputs[0])
    return j.outputs[0]


def with_points(c, src):
    """The input joined with a point cloud of two points, one above and one below it."""
    p = c.n("GeometryNodePoints")
    p.inputs["Count"].default_value = 2
    idx = c.n("GeometryNodeInputIndex")
    m = c.n("ShaderNodeMath", operation="MULTIPLY_ADD")
    c.t.link(idx.outputs[0], m.inputs[0])
    m.inputs[1].default_value = -4
    m.inputs[2].default_value = 2
    xyz = c.n("ShaderNodeCombineXYZ")
    xyz.inputs[0].default_value = 0.3
    c.t.link(m.outputs[0], xyz.inputs[2])
    c.t.link(xyz.outputs[0], p.inputs["Position"])
    return joined(c, src, p.outputs[0])


def with_curve(c, src):
    """The input joined with a Bézier segment, whose evaluated points, not its handles, bound the hull."""
    b = c.n("GeometryNodeCurvePrimitiveBezierSegment")
    b.inputs["Resolution"].default_value = 5
    b.inputs["Start"].default_value = (3, 0, 0)
    b.inputs["Start Handle"].default_value = (5, 5, 1)
    b.inputs["End Handle"].default_value = (5, 5, -1)
    b.inputs["End"].default_value = (0, 3, 0)
    return joined(c, src, b.outputs[0])


def with_instances(c, src):
    """The input joined with instances of a cube on a grid's corners and of a three-point line, each of which takes a hull of its own."""
    g = c.n("GeometryNodeMeshGrid")
    g.inputs["Vertices X"].default_value = 2
    g.inputs["Vertices Y"].default_value = 2
    g.inputs["Size X"].default_value = 4
    g.inputs["Size Y"].default_value = 4
    cube = c.n("GeometryNodeMeshCube")
    cube.inputs["Size"].default_value = (0.5, 0.5, 0.5)
    inst = c.n("GeometryNodeInstanceOnPoints")
    c.t.link(g.outputs[0], inst.inputs["Points"])
    c.t.link(cube.outputs[0], inst.inputs["Instance"])
    gi = c.n("GeometryNodeGeometryToInstance")
    line = c.n("GeometryNodeMeshLine")
    line.inputs["Count"].default_value = 3
    c.t.link(line.outputs[0], gi.inputs[0])
    return joined(c, src, inst.outputs[0], gi.outputs[0])


def cases():
    rnd = random.Random(5)
    Case("HullMesh")
    Case("HullPoints", points_mesh("HullPoints", [tuple(rnd.uniform(-1, 1) for _ in range(3)) for _ in range(24)]))
    box = [(x, y, z) for z in (0, 1) for y in (0, 1) for x in (0, 1)]
    inside = [(0.5, 0.5, 1), (0.5, 0, 0.5), (1, 0.5, 0), (0.25, 0.5, 0.75), (0.5, 0.5, 0.5), (0, 0, 0.5)]
    Case("HullBox", points_mesh("HullBox", box + inside))
    hexagon = [(math.cos(a * math.pi / 3), math.sin(a * math.pi / 3), 0.2) for a in range(6)]
    Case("HullFlat", points_mesh("HullFlat", hexagon + [(0, 0, 0.2), (0.5, 0, 0.2)]))
    Case("HullTilted", points_mesh("HullTilted", [(0, 0, 0), (2, 0, 1), (2, 1, 1.25), (0, 1, 0.25)]))
    Case("HullLine", points_mesh("HullLine", [(0.5, 0.5, 0.5), (0, 0, 0), (2, 2, 2), (1, 1, 1)]))
    Case("HullTwo", points_mesh("HullTwo", [(0, 0, 0), (1, 2, 3)]))
    Case("HullOne", points_mesh("HullOne", [(0.5, 0.25, 0.125)]))
    Case("HullEmpty", points_mesh("HullEmpty", []))
    Case("HullWithPoints", geo=with_points)
    Case("HullWithCurve", geo=with_curve)
    Case("HullInstances", geo=with_instances)


cases()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "hull_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "hull_b52.json"))

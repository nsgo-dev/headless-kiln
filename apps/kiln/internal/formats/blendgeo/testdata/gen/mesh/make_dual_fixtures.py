# Builds testdata/mesh/dual_b52.blend, objects whose Geometry Nodes modifiers make the dual mesh of the test mesh, of a closed mesh and of other geometry, with and without its boundaries; and dual_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_dual_fixtures.py -- <testdata dir>/mesh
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
vals = gnlib.Values(67)
row = [0]
SOCK = {"VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VECTOR": "NodeSocketVector"}


def raw_mesh(name, verts, edges, faces):
    """A mesh with exactly vertices verts, edges edges, in their order and orientation, and faces faces, each of whose sides is one of edges."""
    me = bpy.data.meshes.new(name)
    me.vertices.add(len(verts))
    me.vertices.foreach_set("co", [c for v in verts for c in v])
    me.edges.add(len(edges))
    me.edges.foreach_set("vertices", [c for e in edges for c in e])
    index = {tuple(sorted(e)): i for i, e in enumerate(edges)}
    me.loops.add(sum(len(f) for f in faces))
    me.polygons.add(len(faces))
    lv, le, starts = [], [], []
    for f in faces:
        starts.append(len(lv))
        for i, v in enumerate(f):
            lv.append(v)
            le.append(index[tuple(sorted((v, f[(i + 1) % len(f)])))])
    me.loops.foreach_set("vertex_index", lv)
    me.loops.foreach_set("edge_index", le)
    me.polygons.foreach_set("loop_start", starts)
    me.update()
    me.validate()
    return me


class Case:
    """An object on the test mesh, or on mesh me, with point attribute f, edge attribute e, face attribute k and corner attribute c, whose tree's geometry output is what the nodes added make of it."""

    def __init__(self, name, me=None):
        me = me or gnlib.test_mesh(name)
        gnlib.set_attribute(me, "f", "FLOAT", "POINT", [vals.one("FLOAT") for _ in me.vertices])
        gnlib.set_attribute(me, "e", "INT", "EDGE", [vals.one("INT") for _ in me.edges])
        gnlib.set_attribute(me, "k", "INT", "FACE", [vals.one("INT") for _ in me.polygons])
        gnlib.set_attribute(me, "c", "FLOAT_VECTOR", "CORNER", [vals.one("FLOAT_VECTOR") for _ in me.loops])
        self.me = me
        self.ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
        row[0] += 1
        self.t = gnlib.Tree(name)
        self.geo = self.t.gin.outputs[0]

    def n(self, idname, inputs=None, **props):
        nd = self.t.node(idname, **props)
        for k, v in (inputs or {}).items():
            self.put(nd.inputs[k], v)
        return nd

    def link(self, a, b):
        return self.t.link(a, b)

    def put(self, sock, v):
        if isinstance(v, bpy.types.NodeSocket):
            self.link(v, sock)
        elif v is not None:
            sock.default_value = v

    def idx(self):
        return self.n("GeometryNodeInputIndex").outputs[0]

    def imath(self, op, a, b):
        m = self.n("FunctionNodeIntegerMath", operation=op)
        self.put(m.inputs[0], a)
        self.put(m.inputs[1], b)
        return m.outputs[0]

    def pick(self, mod, below):
        """A selection of the elements whose index times 7 modulo mod is below below."""
        cmp = self.n("FunctionNodeCompare", data_type="INT", operation="LESS_THAN")
        self.put(cmp.inputs[0], self.imath("MODULO", self.imath("MULTIPLY", self.idx(), 7), mod))
        cmp.inputs[1].default_value = below
        return cmp.outputs[0]

    def picked(self, domain, which):
        """A selection read from boolean attribute s, set on domain to whether each element passes which."""
        n = len(self.me.edges) if domain == "EDGE" else len(self.me.polygons)
        gnlib.set_attribute(self.me, "s", "BOOLEAN", domain, [which(i) for i in range(n)])
        a = self.n("GeometryNodeInputNamedAttribute", data_type="BOOLEAN")
        a.inputs["Name"].default_value = "s"
        return a.outputs[0]

    def vec(self, x, y, z):
        xyz = self.n("ShaderNodeCombineXYZ")
        for s, v in zip(xyz.inputs, (x, y, z)):
            self.put(s, v)
        return xyz.outputs[0]

    def mixed(self):
        """The input mesh joined with a point cloud of its vertices and an instance of a three-point line, to show what an operation does to each component and inside instances."""
        mtp = self.n("GeometryNodeMeshToPoints")
        self.link(self.geo, mtp.inputs[0])
        gi = self.n("GeometryNodeGeometryToInstance")
        self.link(self.n("GeometryNodeMeshLine", {"Count": 3}).outputs[0], gi.inputs[0])
        j = self.n("GeometryNodeJoinGeometry")
        for s in (gi.outputs[0], mtp.outputs[0], self.geo):
            self.link(s, j.inputs[0])
        return j.outputs[0]

    def op(self, idname, inputs=None, geo=None, **props):
        """Adds node idname on geo, or the input geometry, and makes it the output."""
        nd = self.n(idname, inputs, **props)
        self.link(geo or self.geo, nd.inputs[0])
        self.link(nd.outputs[0], self.t.gout.inputs[0])
        return nd

    def out(self, name, sock, domain):
        self.t.output(name, sock, SOCK.get(sock.type, "NodeSocketInt"), domain)

    def done(self):
        self.t.attach(self.ob)


def attrs(c):
    me = c.me
    gnlib.set_attribute(me, "bp", "BOOLEAN", "POINT", [i % 3 == 0 for i in range(len(me.vertices))])
    gnlib.set_attribute(me, "bc", "BOOLEAN", "CORNER", [i % 2 == 0 for i in range(len(me.loops))])
    gnlib.set_attribute(me, "ic", "INT", "CORNER", [i * 3 % 7 for i in range(len(me.loops))])
    gnlib.set_attribute(me, "be", "BOOLEAN", "EDGE", [i % 2 == 0 for i in range(len(me.edges))])
    gnlib.set_attribute(me, "bf", "BOOLEAN", "FACE", [i % 3 == 1 for i in range(len(me.polygons))])


def closed_mesh(name):
    """A closed mesh of quads and triangles: a cube with one face split into two triangles."""
    me = bpy.data.meshes.new(name)
    verts = [(x, y, z) for z in (0, 1) for y in (0, 1) for x in (0, 1)]
    faces = [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6), (0, 6, 2), (1, 3, 7, 5)]
    me.from_pydata([(x + 0.1 * y, y, z + 0.05 * x) for x, y, z in verts], [], faces)
    me.update()
    return me


def dual(name, keep, me=None, geo=None, builtins=False):
    c = Case(name, me)
    attrs(c)
    if builtins:
        me = c.me
        for n in ("material_index", "sharp_face", "id", "sharp_edge"):
            if n in me.attributes:
                me.attributes.remove(me.attributes[n])
        gnlib.set_attribute(me, "material_index", "INT", "FACE", [i % 3 for i in range(len(me.polygons))])
        gnlib.set_attribute(me, "sharp_face", "BOOLEAN", "FACE", [i % 2 == 0 for i in range(len(me.polygons))])
        gnlib.set_attribute(me, "id", "INT", "POINT", [i * 5 % 11 for i in range(len(me.vertices))])
        gnlib.set_attribute(me, "sharp_edge", "BOOLEAN", "EDGE", [i % 3 == 0 for i in range(len(me.edges))])
    c.op("GeometryNodeDualMesh", {"Keep Boundaries": keep}, geo=geo(c) if geo else None)
    c.done()


def cases():
    for keep in (False, True):
        dual("Dual%d" % keep, keep)
        dual("DualClosed%d" % keep, keep, closed_mesh("DualClosed%d" % keep))
    dual("DualGrid", False, gnlib.grid_mesh("DualGrid", 4))
    dual("DualGridKeep", True, gnlib.grid_mesh("DualGridKeep", 4))
    dual("DualMixed", False, geo=lambda c: c.mixed())
    # Blender drops material_index and makes every face sharp, but keeps id, moved to the faces, and sharp_edge.
    dual("DualBuiltins", True, gnlib.grid_mesh("DualBuiltins", 4), builtins=True)


cases()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "dual_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "dual_b52.json"))

# Builds testdata/mesh/extrude_b52.blend, objects whose Geometry Nodes modifiers extrude the test mesh's vertices, edges and faces, alone and joined with other geometry, and store the Top and Side selections; and extrude_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_extrude_fixtures.py -- <testdata dir>/mesh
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
vals = gnlib.Values(61)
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
    """Booleans and integers on every domain, a byte colour and a UV map, to show how each is carried."""
    me = c.me
    bcol = me.attributes.new("bcol", "BYTE_COLOR", "POINT")
    bcol.data.foreach_set("color", [vals.rng.randint(0, 255) / 255 for _ in range(4 * len(me.vertices))])
    gnlib.set_attribute(me, "bp", "BOOLEAN", "POINT", [i % 3 == 0 for i in range(len(me.vertices))])
    gnlib.set_attribute(me, "bc", "BOOLEAN", "CORNER", [i % 2 == 0 for i in range(len(me.loops))])
    gnlib.set_attribute(me, "ic", "INT", "CORNER", [i * 3 % 7 for i in range(len(me.loops))])
    gnlib.set_attribute(me, "be", "BOOLEAN", "EDGE", [i % 2 == 0 for i in range(len(me.edges))])
    gnlib.set_attribute(me, "bf", "BOOLEAN", "FACE", [i % 3 == 1 for i in range(len(me.polygons))])
    uv = me.uv_layers.new(name="UVMap")
    for li, l in enumerate(me.loops):
        co = me.vertices[l.vertex_index].co
        uv.data[li].uv = (co.x * 0.5 + 0.01 * li, co.y * 0.5)


def extrude(name, mode, inputs=None, sel=None, geo=None):
    c = Case(name)
    attrs(c)
    ins = {k: (v(c) if callable(v) else v) for k, v in (inputs or {}).items()}
    if sel is not None:
        ins["Selection"] = c.pick(*sel)
    nd = c.op("GeometryNodeExtrudeMesh", ins, geo=geo(c) if geo else None, mode=mode)
    domain = {"VERTICES": "POINT", "EDGES": "EDGE", "FACES": "FACE"}[mode]
    c.out("top", nd.outputs["Top"], domain)
    c.out("side", nd.outputs["Side"], "FACE")
    c.done()


def cases():
    for mode in ("VERTICES", "EDGES", "FACES"):
        m = mode[0] + mode[1:].lower()
        extrude("Extrude%s" % m, mode)
        extrude("Extrude%sSel" % m, mode, {"Offset Scale": 0.7}, sel=(5, 2))
        # A linked offset, since the socket's own value is hidden, and a scale that varies.
        extrude("Extrude%sOffset" % m, mode, {"Offset": lambda c: c.vec(0.1, -0.2, 0.3), "Offset Scale": lambda c: c.imath("MODULO", c.idx(), 3)}, sel=(4, 3))
    for ind in (False, True):
        extrude("ExtrudeFacesGroup%d" % ind, "FACES", {"Individual": ind, "Offset Scale": 0.4}, sel=(3, 2))
        extrude("ExtrudeFacesAll%d" % ind, "FACES", {"Individual": ind})
    extrude("ExtrudeFacesGroupScale", "FACES", {"Individual": False, "Offset Scale": lambda c: c.imath("MODULO", c.idx(), 3)}, sel=(3, 2))
    extrude("ExtrudeFacesMixed", "FACES", {"Individual": False}, sel=(3, 2), geo=lambda c: c.mixed())


cases()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "extrude_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "extrude_b52.json"))

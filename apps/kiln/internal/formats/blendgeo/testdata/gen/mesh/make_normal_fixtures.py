# Builds testdata/mesh/normal_b52.blend, objects whose Geometry Nodes modifiers set the sharpness, free and tangent space custom normals of the test mesh, alone and joined with other geometry; and normal_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_normal_fixtures.py -- <testdata dir>/mesh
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
vals = gnlib.Values(58)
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


def attr(c, name, dtype, domain, values):
    """A Named Attribute node reading attribute name, set on domain of c's mesh to values."""
    gnlib.set_attribute(c.me, name, dtype, domain, values)
    a = c.n("GeometryNodeInputNamedAttribute", data_type=dtype)
    a.inputs["Name"].default_value = name
    return a.outputs[0]


def normals():
    for mode, domains in (("SHARPNESS", (None,)), ("FREE", ("POINT", "FACE", "CORNER"))):
        for domain in domains:
            c = Case("Normal%s%s" % (mode.title(), (domain or "").title()))
            nd = c.n("GeometryNodeSetMeshNormal", mode=mode)
            if domain:
                nd.domain = domain
                xyz = c.vec(c.imath("MODULO", c.idx(), 3), 2.0, -1.5)
                c.link(xyz, nd.inputs["Custom Normal"])
            else:
                c.link(c.pick(3, 1), nd.inputs["Edge Sharpness"])
                c.link(c.pick(2, 1), nd.inputs["Face Sharpness"])
            c.link(c.mixed(), nd.inputs[0])
            c.link(nd.outputs[0], c.t.gout.inputs[0])
            c.done()
    # Sharpness that is false everywhere leaves its attribute out, and Remove Custom drops the free normals set before.
    for remove in (True, False):
        c = Case("NormalRemove%s" % remove)
        a = c.n("GeometryNodeSetMeshNormal", mode="FREE")
        a.domain = "FACE"
        c.link(c.geo, a.inputs[0])
        b = c.n("GeometryNodeSetMeshNormal", {"Remove Custom": remove, "Edge Sharpness": True}, mode="SHARPNESS")
        c.link(a.outputs[0], b.inputs[0])
        c.link(b.outputs[0], c.t.gout.inputs[0])
        c.done()


def tangents():
    """Tangent Space custom normals: on the flat test mesh joined with other geometry, with the domain left at Point to show the corners are read whatever it is; then on the mesh shaded smooth, from positions (zero at the origin vertex), from its normals tilted by each face's index modulo 3 so some fans split and some do not, the same over sharp edges, and read back as normals."""
    c = Case("NormalTangentFlat")
    nd = c.n("GeometryNodeSetMeshNormal", mode="TANGENT_SPACE")
    nd.domain = "POINT"
    c.link(c.vec(c.imath("MODULO", c.idx(), 3), 2.0, -1.5), nd.inputs["Custom Normal"])
    c.link(c.mixed(), nd.inputs[0])
    c.link(nd.outputs[0], c.t.gout.inputs[0])
    c.done()
    for name in ("Position", "Faces", "Sharp", "Read"):
        c = Case("NormalTangent" + name)
        smooth = c.n("GeometryNodeSetShadeSmooth", {"Shade Smooth": True})
        c.link(c.geo, smooth.inputs[0])
        geo = smooth.outputs[0]
        if name == "Sharp":
            sh = c.n("GeometryNodeSetMeshNormal", mode="SHARPNESS")
            c.link(c.pick(3, 1), sh.inputs["Edge Sharpness"])
            c.link(geo, sh.inputs[0])
            geo = sh.outputs[0]
        nd = c.n("GeometryNodeSetMeshNormal", mode="TANGENT_SPACE")
        nd.domain = "CORNER"
        if name == "Position":
            c.link(c.n("GeometryNodeInputPosition").outputs[0], nd.inputs["Custom Normal"])
        else:
            fi = c.n("GeometryNodeFieldOnDomain", data_type="INT", domain="FACE")
            c.link(c.imath("MODULO", c.idx(), 3), fi.inputs[0])
            tilt = c.n("ShaderNodeVectorMath", operation="MULTIPLY_ADD")
            c.link(c.vec(fi.outputs[0], 0.0, 0.0), tilt.inputs[0])
            tilt.inputs[1].default_value = (0.01, 0.01, 0.01)
            c.link(c.n("GeometryNodeInputNormal").outputs[0], tilt.inputs[2])
            c.link(tilt.outputs[0], nd.inputs["Custom Normal"])
        c.link(geo, nd.inputs[0])
        out = nd.outputs[0]
        if name == "Read":
            st = c.n("GeometryNodeStoreNamedAttribute", {"Name": "n"}, data_type="FLOAT_VECTOR", domain="CORNER")
            c.link(out, st.inputs[0])
            c.link(c.n("GeometryNodeInputNormal").outputs[0], st.inputs["Value"])
            out = st.outputs[0]
        c.link(out, c.t.gout.inputs[0])
        c.done()


normals()
tangents()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "normal_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "normal_b52.json"))

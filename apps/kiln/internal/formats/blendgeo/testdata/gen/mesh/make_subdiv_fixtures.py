# Builds testdata/mesh/subdiv_b52.blend, objects whose Geometry Nodes modifiers subdivide the test mesh, alone and joined with other geometry, with Subdivide Mesh and with Subdivision Surface at its creases, UV and boundary smoothing and limit surface settings; and subdiv_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_subdiv_fixtures.py -- <testdata dir>/mesh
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
vals = gnlib.Values(59)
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


def subdivide():
    for level in (0, 1):
        c = Case("Subdivide%d" % level)
        # Booleans and integers on points and corners show how their values mix.
        gnlib.set_attribute(c.me, "bp", "BOOLEAN", "POINT", [i % 3 == 0 for i in range(len(c.me.vertices))])
        gnlib.set_attribute(c.me, "bc", "BOOLEAN", "CORNER", [i % 2 == 0 for i in range(len(c.me.loops))])
        gnlib.set_attribute(c.me, "ic", "INT", "CORNER", [i * 3 % 7 for i in range(len(c.me.loops))])
        gnlib.set_attribute(c.me, "be", "BOOLEAN", "EDGE", [i % 2 == 0 for i in range(len(c.me.edges))])
        c.op("GeometryNodeSubdivideMesh", {"Level": level})
        c.done()
    c = Case("SubdivideMixed")
    c.op("GeometryNodeSubdivideMesh", {"Level": 1}, geo=c.mixed())
    c.done()


def uv_case(name, me=None):
    """A case whose mesh has a UV map in two islands, the triangle and the pentagon apart from the quads, a 2D vector corner attribute, a byte colour and booleans and integers on points and corners, to show how each is carried."""
    c = Case(name, me)
    me = c.me
    uv = me.uv_layers.new(name="UVMap")
    for p in me.polygons:
        off = 5.0 if p.index in (6, 7) else 0.0
        for li in p.loop_indices:
            co = me.vertices[me.loops[li].vertex_index].co
            uv.data[li].uv = (co.x * 0.5 + off, co.y * 0.5)
    fl2 = me.attributes.new("fl2", "FLOAT2", "CORNER")
    fl2.data.foreach_set("vector", [gnlib.f32(vals.rng.uniform(-2, 2)) for _ in range(2 * len(me.loops))])
    bcol = me.attributes.new("bcol", "BYTE_COLOR", "POINT")
    bcol.data.foreach_set("color", [vals.rng.randint(0, 255) / 255 for _ in range(4 * len(me.vertices))])
    gnlib.set_attribute(me, "bp", "BOOLEAN", "POINT", [i % 3 == 0 for i in range(len(me.vertices))])
    gnlib.set_attribute(me, "bc", "BOOLEAN", "CORNER", [i % 2 == 0 for i in range(len(me.loops))])
    gnlib.set_attribute(me, "ic", "INT", "CORNER", [i * 3 % 7 for i in range(len(me.loops))])
    gnlib.set_attribute(me, "ip", "INT", "POINT", [i * 5 % 11 for i in range(len(me.vertices))])
    return c


def named(c, name):
    a = c.n("GeometryNodeInputNamedAttribute", data_type="FLOAT")
    a.inputs["Name"].default_value = name
    return a.outputs[0]


def subdivide_levels():
    for level in (2, 3):
        c = uv_case("Subdivide%d" % level)
        c.op("GeometryNodeSubdivideMesh", {"Level": level})
        c.done()


def subsurf():
    c = uv_case("SubsurfDefault")
    c.op("GeometryNodeSubdivisionSurface")
    c.done()
    # Creases from attributes, partial and full, on edges and vertices.
    for level in (1, 2):
        c = uv_case("SubsurfCrease%d" % level)
        gnlib.set_attribute(c.me, "ecr", "FLOAT", "EDGE", [(0.0, 0.5, 1.0, 0.25)[i % 4] for i in range(len(c.me.edges))])
        gnlib.set_attribute(c.me, "vcr", "FLOAT", "POINT", [(0.0, 0.0, 0.7, 1.0, 1.5)[i % 5] for i in range(len(c.me.vertices))])
        c.op("GeometryNodeSubdivisionSurface", {"Level": level, "Edge Crease": named(c, "ecr"), "Vertex Crease": named(c, "vcr")})
        c.done()
    for i, mode in enumerate(("None", "Keep Corners", "Keep Corners, Junctions", "Keep Corners, Junctions, Concave", "Keep Boundaries", "All")):
        c = uv_case("SubsurfUV%d" % i)
        c.op("GeometryNodeSubdivisionSurface", {"Level": 2, "UV Smooth": mode})
        c.done()
    c = uv_case("SubsurfCorners")
    c.op("GeometryNodeSubdivisionSurface", {"Level": 2, "Boundary Smooth": "Keep Corners"})
    c.done()
    c = uv_case("SubsurfNoLimit")
    c.op("GeometryNodeSubdivisionSurface", {"Level": 2, "Limit Surface": False})
    c.done()
    c = uv_case("SubsurfQuality")
    c.op("GeometryNodeSubdivisionSurface", {"Level": 1, "Quality": 1})
    c.done()
    c = uv_case("SubsurfLevel0")
    c.op("GeometryNodeSubdivisionSurface", {"Level": 0})
    c.done()
    c = Case("SubsurfMixed")
    c.op("GeometryNodeSubdivisionSurface", {"Level": 1}, geo=c.mixed())
    c.done()
    # UV Smooth All on a grid of quads, whose vertices are all manifold.
    c = uv_case("SubsurfUVAllGrid", gnlib.grid_mesh("SubsurfUVAllGrid", 5))
    c.op("GeometryNodeSubdivisionSurface", {"Level": 2, "UV Smooth": "All"})
    c.done()


subdivide()
subdivide_levels()
subsurf()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "subdiv_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "subdiv_b52.json"))

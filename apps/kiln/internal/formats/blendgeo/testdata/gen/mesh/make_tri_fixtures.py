# Builds testdata/mesh/tri_b52.blend, objects whose Geometry Nodes modifiers triangulate the test mesh, random and concave quads, a grid and random polygons with each quad and n-gon method; and tri_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_tri_fixtures.py -- <testdata dir>/mesh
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
vals = gnlib.Values(55)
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


QUADS = ("Beauty", "Fixed", "Fixed Alternate", "Shortest Diagonal", "Longest Diagonal")


def faces_mesh(name, verts, faces):
    """A mesh of faces with an edge for each of their sides, in order."""
    edges = []
    for f in faces:
        edges += [(f[i], f[(i + 1) % len(f)]) for i in range(len(f))]
    return raw_mesh(name, verts, edges, faces)


def random_quads(seed):
    """Non-planar quads, some pulled in at a corner until they are concave, apart in a row."""
    rng = random.Random(seed)
    verts, faces = [], []
    for k in range(40):
        q = [(x + rng.uniform(-0.3, 0.3), y + rng.uniform(-0.3, 0.3), rng.uniform(-0.3, 0.3)) for x, y in ((0, 0), (1, 0), (1, 1), (0, 1))]
        if k % 3 == 0:
            j = rng.randrange(4)
            q[j] = (0.5 + (q[j][0] - 0.5) * rng.uniform(-0.5, 0.3), 0.5 + (q[j][1] - 0.5) * rng.uniform(-0.5, 0.3), q[j][2])
        faces.append(tuple(range(len(verts), len(verts) + 4)))
        verts += [(x + 2 * k, y, z) for x, y, z in q]
    return verts, faces


def polygons(seed, keep=None):
    """Star-like polygons of 5 to 10 corners, some concave, slightly off their plane, apart in a row."""
    rng = random.Random(seed)
    verts, faces = [], []
    for k, n in enumerate((5, 5, 6, 6, 7, 8, 9, 10)):
        pts = []
        for i in range(n):
            a = 2 * math.pi * i / n + rng.uniform(-0.2, 0.2)
            r = rng.uniform(0.5, 1.5)
            pts.append((r * math.cos(a) + 4 * k, r * math.sin(a), rng.uniform(-0.1, 0.1)))
        if keep is None or k in keep:
            faces.append(tuple(range(len(verts), len(verts) + n)))
            verts += pts
    return verts, faces


def quads():
    for qm in QUADS:
        c = Case("Quad" + qm.replace(" ", ""))
        c.op("GeometryNodeTriangulate", {"Quad Method": qm, "N-gon Method": "Clip"})
        c.done()
        c = Case("Random" + qm.replace(" ", ""), faces_mesh("Random" + qm, *random_quads(7)))
        c.op("GeometryNodeTriangulate", {"Quad Method": qm})
        c.done()
    # A grid's square faces, whose diagonals are equally long and whose angles are equal, go along corners 1 and 3 with every method that compares them.
    for qm in ("Beauty", "Shortest Diagonal", "Longest Diagonal"):
        c = Case("Grid" + qm.replace(" ", ""))
        grid = c.n("GeometryNodeMeshGrid", {"Vertices X": 3, "Vertices Y": 3})
        c.op("GeometryNodeTriangulate", {"Quad Method": qm}, geo=grid.outputs[0])
        c.done()


def ngons():
    c = Case("Clip", faces_mesh("Clip", *polygons(1)))
    c.op("GeometryNodeTriangulate", {"N-gon Method": "Clip"})
    c.done()
    # Beauty gives Blender's triangles for every polygon, but in Blender's order only where the flips of their diagonals do not chain, as in these.
    c = Case("Beauty", faces_mesh("Beauty", *polygons(1, (0, 1, 4, 5, 6))))
    c.op("GeometryNodeTriangulate")
    c.done()
    c = Case("Selected")
    c.op("GeometryNodeTriangulate", {"Selection": c.pick(3, 2), "N-gon Method": "Clip"})
    c.done()
    c = Case("Mixed")
    c.op("GeometryNodeTriangulate", {"N-gon Method": "Clip"}, geo=c.mixed())
    c.done()


quads()
ngons()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "tri_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "tri_b52.json"))

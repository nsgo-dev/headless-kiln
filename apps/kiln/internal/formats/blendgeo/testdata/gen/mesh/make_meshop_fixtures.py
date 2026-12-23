# Builds testdata/mesh/meshop_b52.blend, objects whose Geometry Nodes modifiers flip faces, split edges, scale faces and edges, turn meshes into points and back, duplicate elements, split geometry into instances and cluster points by connection and by distance; and meshop_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_meshop_fixtures.py -- <testdata dir>/mesh
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(53)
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


# A 2x2 grid of quads whose edges run in both directions and out of order, with two loose edges at its middle vertex last.
GRID_V = [(x, y, 0) for y in range(3) for x in range(3)] + [(5, 5, 0), (6, 6, 0)]
GRID_F = [(0, 1, 4, 3), (1, 2, 5, 4), (3, 4, 7, 6), (4, 5, 8, 7)]
GRID_E = [(4, 1), (1, 0), (0, 3), (3, 4), (2, 1), (5, 2), (4, 5), (7, 4), (6, 3), (7, 6), (8, 7), (5, 8), (4, 9), (10, 4)]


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


def flip():
    c = Case("Flip")
    c.op("GeometryNodeFlipFaces", {"Selection": c.pick(3, 2)})
    c.done()
    c = Case("FlipMixed")
    c.op("GeometryNodeFlipFaces", geo=c.mixed())
    c.done()


def split_edges():
    c = Case("SplitEdges")
    c.op("GeometryNodeSplitEdges", {"Selection": c.pick(4, 1)})
    c.done()
    for name, pairs in (("SplitFans", {(4, 1), (7, 4), (4, 9)}), ("SplitAll", {(4, 9), (10, 4), (3, 4), (4, 5), (4, 1), (7, 4)}), ("SplitTwo", {(5, 2), (4, 5)}), ("SplitBoundary", {(5, 2)})):
        me = raw_mesh(name, GRID_V, GRID_E, GRID_F)
        c = Case(name, me)
        c.op("GeometryNodeSplitEdges", {"Selection": c.picked("EDGE", lambda i: GRID_E[i] in pairs)})
        c.done()
    # A triangle off to the side, as kiln's .blend reader leaves a mesh without faces without its face and corner attributes.
    me = raw_mesh("SplitLine", [(i, 0, 0) for i in range(4)] + [(1, 1, 0), (0, 3, 0), (1, 3, 0), (0, 4, 0)], [(0, 1), (1, 2), (2, 3), (4, 1), (5, 6), (6, 7), (7, 5)], [(5, 6, 7)])
    c = Case("SplitLine", me)
    c.op("GeometryNodeSplitEdges", {"Selection": c.picked("EDGE", lambda i: i < 2)})
    c.done()
    c = Case("SplitMixed")
    c.op("GeometryNodeSplitEdges", geo=c.mixed())
    c.done()
    # Random edges of an ico sphere, and of a grid with random faces deleted and a joined line, so fans, boundaries and loose edges meet in every way.
    c = Case("SplitRandom")
    ico = c.n("GeometryNodeMeshIcoSphere", {"Subdivisions": 2})
    rnd = c.n("FunctionNodeRandomValue", {"Probability": 0.3, "Seed": 7}, data_type="BOOLEAN")
    c.op("GeometryNodeSplitEdges", {"Selection": rnd.outputs[0]}, geo=ico.outputs[0])
    c.done()
    c = Case("SplitRandomGrid")
    grid = c.n("GeometryNodeMeshGrid", {"Vertices X": 7, "Vertices Y": 7})
    holes = c.n("FunctionNodeRandomValue", {"Probability": 0.25, "Seed": 2}, data_type="BOOLEAN")
    dg = c.n("GeometryNodeDeleteGeometry", {"Selection": holes.outputs[0]}, domain="FACE", mode="ONLY_FACE")
    c.link(grid.outputs[0], dg.inputs[0])
    j = c.n("GeometryNodeJoinGeometry")
    c.link(c.n("GeometryNodeMeshLine", {"Count": 4}).outputs[0], j.inputs[0])
    c.link(dg.outputs[0], j.inputs[0])
    rnd = c.n("FunctionNodeRandomValue", {"Probability": 0.4, "Seed": 9}, data_type="BOOLEAN")
    c.op("GeometryNodeSplitEdges", {"Selection": rnd.outputs[0]}, geo=j.outputs[0])
    c.done()


def scale():
    def factor(c):
        m = c.n("ShaderNodeMath", operation="MULTIPLY_ADD")
        c.put(m.inputs[0], c.idx())
        m.inputs[1].default_value = 0.25
        m.inputs[2].default_value = 1.0
        return m.outputs[0]

    for name, domain, chosen, mode, center in (
        ("ScaleFaces", "FACE", {0, 2, 4, 7}, "Uniform", False),
        ("ScaleFacesAt", "FACE", {0, 2, 4, 7}, "Uniform", True),
        ("ScaleFacesAxis", "FACE", {0, 1, 6}, "Single Axis", False),
        ("ScaleEdges", "EDGE", {0, 2, 5, 13, 20}, "Uniform", False),
        ("ScaleEdgesAxis", "EDGE", {0, 2, 5, 13, 20}, "Single Axis", True),
    ):
        c = Case(name)
        ins = {"Selection": c.picked(domain, lambda i: i in chosen), "Scale": factor(c), "Scale Mode": mode}
        if center:
            ins["Center"] = c.vec(c.idx(), 0.5, 0)
        if mode == "Single Axis":
            ins["Axis"] = c.vec(1, c.idx(), 0)
        c.op("GeometryNodeScaleElements", ins, domain=domain)
        c.done()
    c = Case("ScaleMixed")
    c.op("GeometryNodeScaleElements", {"Scale": 2.0}, geo=c.mixed(), domain="EDGE")
    c.done()


def points():
    for mode in ("VERTICES", "EDGES", "FACES", "CORNERS"):
        c = Case("ToPoints" + mode.title())
        c.op("GeometryNodeMeshToPoints", {"Selection": c.pick(3, 2)}, mode=mode)
        c.done()
    c = Case("ToPointsAt")
    radius = c.n("ShaderNodeMath", operation="MULTIPLY")
    c.put(radius.inputs[0], c.idx())
    radius.inputs[1].default_value = 0.1
    c.op("GeometryNodeMeshToPoints", {"Position": c.vec(c.idx(), 1, 2), "Radius": radius.outputs[0]}, mode="FACES")
    c.done()
    c = Case("ToVertices")
    mtp = c.n("GeometryNodeMeshToPoints", {"Selection": c.pick(3, 2)})
    c.link(c.geo, mtp.inputs[0])
    c.op("GeometryNodePointsToVertices", {"Selection": c.pick(4, 3)}, geo=mtp.outputs[0])
    c.done()
    for name, idname in (("ToPointsMixed", "GeometryNodeMeshToPoints"), ("ToVerticesMixed", "GeometryNodePointsToVertices")):
        c = Case(name)
        c.op(idname, geo=c.mixed())
        c.done()


def duplicate():
    for domain in ("POINT", "EDGE", "FACE"):
        c = Case("Dup" + domain.title())
        nd = c.op("GeometryNodeDuplicateElements", {"Selection": c.pick(3, 1), "Amount": c.imath("MODULO", c.idx(), 4)}, domain=domain)
        c.out("dup", nd.outputs[1], domain)
        c.done()
    c = Case("DupPoints")
    mtp = c.n("GeometryNodeMeshToPoints")
    c.link(c.geo, mtp.inputs[0])
    nd = c.op("GeometryNodeDuplicateElements", {"Selection": c.pick(3, 1), "Amount": c.imath("MODULO", c.idx(), 4)}, geo=mtp.outputs[0], domain="POINT")
    c.out("dup", nd.outputs[1], "POINT")
    c.done()
    for domain in ("POINT", "EDGE", "FACE", "INSTANCE"):
        c = Case("DupMixed" + domain.title())
        c.op("GeometryNodeDuplicateElements", {"Amount": 2}, geo=c.mixed(), domain=domain)
        c.done()


def split_instances():
    for domain in ("POINT", "EDGE", "FACE"):
        c = Case("Split" + domain.title())
        group = c.imath("SUBTRACT", 7, c.imath("MODULO", c.imath("MULTIPLY", c.idx(), 5), 3))
        nd = c.op("GeometryNodeSplitToInstances", {"Selection": c.pick(5, 4), "Group ID": group}, domain=domain)
        c.out("group", nd.outputs[1], "INSTANCE")
        c.done()
    for domain in ("POINT", "INSTANCE"):
        c = Case("SplitMixed" + domain.title())
        c.op("GeometryNodeSplitToInstances", geo=c.mixed(), domain=domain)
        c.done()


def clusters():
    c = Case("Clusters")
    for name, idname, ins in (
        ("connected", "GeometryNodeClusterByConnected", {"Distance": 0.6}),
        ("connected_sel", "GeometryNodeClusterByConnected", {"Distance": 0.6, "Selection": c.pick(5, 4)}),
        ("near", "GeometryNodeClusterByDistance", {"Distance": 0.6, "Group ID": c.imath("MODULO", c.idx(), 2)}),
        ("near_sel", "GeometryNodeClusterByDistance", {"Distance": 0.6, "Selection": c.pick(5, 4)}),
    ):
        c.out(name, c.n(idname, ins).outputs[0], "POINT")
    c.out("near_face", c.n("GeometryNodeClusterByDistance", {"Distance": 0.8}).outputs[0], "FACE")
    c.out("connected_face", c.n("GeometryNodeClusterByConnected", {"Distance": 0.6}).outputs[0], "FACE")
    c.done()
    c = Case("ClusterGrid")
    grid = c.n("GeometryNodeMeshGrid", {"Size X": 3, "Size Y": 3, "Vertices X": 9, "Vertices Y": 9})
    jitter = c.n("FunctionNodeRandomValue", {"Min": (-0.2, -0.2, 0), "Max": (0.2, 0.2, 0.3), "Seed": 5}, data_type="FLOAT_VECTOR")
    c.op("GeometryNodeSetPosition", {"Offset": jitter.outputs[0]}, geo=grid.outputs[0])
    for name, d in (("connected", 1.5), ("connected_small", 0.7)):
        c.out(name, c.n("GeometryNodeClusterByConnected", {"Distance": d}).outputs[0], "POINT")
    c.out("near", c.n("GeometryNodeClusterByDistance", {"Distance": 0.9}).outputs[0], "POINT")
    c.done()


flip()
split_edges()
scale()
points()
duplicate()
split_instances()
clusters()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "meshop_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "meshop_b52.json"))

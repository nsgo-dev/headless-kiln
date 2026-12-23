# Builds testdata/mesh/topo_b52.blend, objects whose Geometry Nodes modifiers read the test mesh's topology: the corners, edges, faces and vertices of each element, sorted by weights, edge angles and neighbours, edge vertices, face areas and planarity, and mesh islands; and topo_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_topo_fixtures.py -- <testdata dir>/mesh
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(52)
row = [0]
SOCK = {"VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VECTOR": "NodeSocketVector"}


class Case:
    """An object on the test mesh, with float attributes wp, we, wf and wc on its points, edges, faces and corners to sort by, whose tree's outputs are stored as attributes."""

    def __init__(self, name):
        me = gnlib.test_mesh(name)
        for a, d, n in (("wp", "POINT", len(me.vertices)), ("we", "EDGE", len(me.edges)), ("wf", "FACE", len(me.polygons)), ("wc", "CORNER", len(me.loops))):
            # Whole halves so that equal weights tie and the ties' order shows.
            gnlib.set_attribute(me, a, "FLOAT", d, [float(int(vals.one("FLOAT") * 2)) / 2 for _ in range(n)])
        self.ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
        row[0] += 1
        self.t = gnlib.Tree(name)

    def n(self, idname, **props):
        return self.t.node(idname, **props)

    def link(self, a, b):
        return self.t.link(a, b)

    def put(self, sock, v):
        if isinstance(v, bpy.types.NodeSocket):
            self.link(v, sock)
        elif v is not None:
            sock.default_value = v

    def idx(self):
        return self.n("GeometryNodeInputIndex").outputs[0]

    def attr(self, name, dtype="FLOAT"):
        a = self.n("GeometryNodeInputNamedAttribute", data_type=dtype)
        a.inputs["Name"].default_value = name
        return a.outputs[0]

    def imath(self, op, a, b):
        m = self.n("FunctionNodeIntegerMath", operation=op)
        self.put(m.inputs[0], a)
        self.put(m.inputs[1], b)
        return m.outputs[0]

    def node(self, idname, inputs=None, **props):
        nd = self.n(idname, **props)
        for k, v in (inputs or {}).items():
            self.put(nd.inputs[k], v)
        return nd

    def out(self, name, sock, domain):
        self.t.output(name, sock, SOCK[sock.type], domain)

    def done(self):
        self.t.attach(self.ob)


def sorted_lookups():
    for name, idname, key, weights, domain, other in (
        ("CornersOfVertex", "GeometryNodeCornersOfVertex", "Vertex Index", "wc", "POINT", "FACE"),
        ("CornersOfFace", "GeometryNodeCornersOfFace", "Face Index", "wc", "FACE", "POINT"),
        ("CornersOfEdge", "GeometryNodeCornersOfEdge", "Edge Index", "wc", "EDGE", "FACE"),
        ("EdgesOfVertex", "GeometryNodeEdgesOfVertex", "Vertex Index", "we", "POINT", "CORNER"),
    ):
        c = Case(name)
        for sort in (0, 1, 2, -1, 7):
            nd = c.node(idname, {"Weights": c.attr(weights), "Sort Index": sort})
            c.out("s%d" % sort if sort >= 0 else "sneg", nd.outputs[0], domain)
            if sort == 0:
                c.out("total", nd.outputs["Total"], domain)
        nd = c.node(idname, {"Sort Index": 1})
        c.out("unweighted", nd.outputs[0], domain)
        nd = c.node(idname, {key: c.imath("MULTIPLY", c.idx(), 3), "Weights": c.attr(weights), "Sort Index": c.idx()})
        c.out("other", nd.outputs[0], other)
        c.out("other_total", nd.outputs["Total"], other)
        c.done()


def corner_lookups():
    c = Case("CornerLookups")
    nd = c.node("GeometryNodeEdgesOfCorner")
    c.out("next_edge", nd.outputs[0], "CORNER")
    c.out("prev_edge", nd.outputs[1], "CORNER")
    nd = c.node("GeometryNodeFaceOfCorner")
    c.out("face", nd.outputs[0], "CORNER")
    c.out("in_face", nd.outputs[1], "CORNER")
    nd = c.node("GeometryNodeVertexOfCorner")
    c.out("vert", nd.outputs[0], "CORNER")
    for off in (1, -1, 5):
        nd = c.node("GeometryNodeOffsetCornerInFace", {"Offset": off})
        c.out("offset%d" % off if off >= 0 else "offsetneg", nd.outputs[0], "CORNER")
    nd = c.node("GeometryNodeFaceOfCorner", {"Corner Index": c.imath("MULTIPLY", c.idx(), 2)})
    c.out("face_of_2i", nd.outputs[0], "POINT")
    c.out("in_face_of_2i", nd.outputs[1], "POINT")
    nd = c.node("GeometryNodeVertexOfCorner", {"Corner Index": c.idx()})
    c.out("vert_of_i", nd.outputs[0], "EDGE")
    nd = c.node("GeometryNodeEdgesOfCorner", {"Corner Index": c.idx()})
    c.out("next_edge_of_i", nd.outputs[0], "FACE")
    nd = c.node("GeometryNodeOffsetCornerInFace", {"Corner Index": c.idx(), "Offset": 2})
    c.out("offset_of_i", nd.outputs[0], "POINT")
    c.done()


def measures():
    c = Case("EdgeMeasures")
    nd = c.node("GeometryNodeInputMeshEdgeAngle")
    c.out("unsigned", nd.outputs[0], "EDGE")
    c.out("signed", nd.outputs[1], "EDGE")
    c.out("signed_point", nd.outputs[1], "POINT")
    nd = c.node("GeometryNodeInputMeshEdgeNeighbors")
    c.out("faces", nd.outputs[0], "EDGE")
    c.out("faces_corner", nd.outputs[0], "CORNER")
    nd = c.node("GeometryNodeInputMeshEdgeVertices")
    for k, name in enumerate(("v1", "v2", "p1", "p2")):
        c.out(name, nd.outputs[k], "EDGE")
    c.out("p1_face", nd.outputs[2], "FACE")
    c.done()

    c = Case("FaceMeasures")
    c.out("area", c.node("GeometryNodeInputMeshFaceArea").outputs[0], "FACE")
    c.out("area_point", c.node("GeometryNodeInputMeshFaceArea").outputs[0], "POINT")
    for t in (0.01, 0.1, 0.0, 0.0866, 0.0893):
        c.out("planar%g" % t, c.node("GeometryNodeInputMeshFaceIsPlanar", {"Threshold": t}).outputs[0], "FACE")
    nd = c.node("GeometryNodeInputMeshFaceNeighbors")
    c.out("verts", nd.outputs[0], "FACE")
    c.out("faces", nd.outputs[1], "FACE")
    c.out("faces_edge", nd.outputs[1], "EDGE")
    c.done()

    c = Case("Neighbours")
    nd = c.node("GeometryNodeInputMeshVertexNeighbors")
    c.out("verts", nd.outputs[0], "POINT")
    c.out("faces", nd.outputs[1], "POINT")
    c.out("faces_face", nd.outputs[1], "FACE")
    nd = c.node("GeometryNodeInputMeshIsland")
    c.out("island", nd.outputs[0], "POINT")
    c.out("islands", nd.outputs[1], "POINT")
    c.out("island_face", nd.outputs[0], "FACE")
    c.out("island_edge", nd.outputs[0], "EDGE")
    c.done()

    # Mesh Line's vertices, a moved copy of the test mesh and the test mesh joined, three islands of more than one element and the loose vertices.
    c = Case("Islands")
    tr = c.node("GeometryNodeTransform", {"Translation": (0, 0, 2)})
    c.link(c.t.gin.outputs[0], tr.inputs[0])
    line = c.node("GeometryNodeMeshLine", {"Count": 3})
    j = c.n("GeometryNodeJoinGeometry")
    c.link(line.outputs[0], j.inputs[0])
    c.link(tr.outputs[0], j.inputs[0])
    c.link(c.t.gin.outputs[0], j.inputs[0])
    c.link(j.outputs[0], c.t.gout.inputs[0])
    nd = c.node("GeometryNodeInputMeshIsland")
    c.out("island", nd.outputs[0], "POINT")
    c.out("islands", nd.outputs[1], "POINT")
    c.out("island_face", nd.outputs[0], "FACE")
    c.out("island_edge", nd.outputs[0], "EDGE")
    c.out("islands_face", nd.outputs[1], "FACE")
    nd = c.node("GeometryNodeInputMeshVertexNeighbors")
    c.out("vn_face", nd.outputs[0], "FACE")
    c.out("vn_edge", nd.outputs[1], "EDGE")
    c.done()


sorted_lookups()
corner_lookups()
measures()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "topo_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "topo_b52.json"))

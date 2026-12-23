# Builds testdata/func/field_b52.blend, objects whose Geometry Nodes modifiers evaluate fields across the test mesh's elements: accumulating, averaging, min and max, variance, attribute statistics, evaluating at an index and on a domain, sampling by index, blurring, face groups and their boundaries, the nearest point and shortest edge paths; and field_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_field_fixtures.py -- <testdata dir>/func
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(52)
row = [0]
SOCK = {"VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VECTOR": "NodeSocketVector", "MATRIX": "NodeSocketMatrix"}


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

    def math(self, op, a, b):
        m = self.n("ShaderNodeMath", operation=op)
        self.put(m.inputs[0], a)
        self.put(m.inputs[1], b)
        return m.outputs[0]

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


def vec(c, x, y, z):
    xyz = c.n("ShaderNodeCombineXYZ")
    for s, v in zip(xyz.inputs, (x, y, z)):
        c.put(s, v)
    return xyz.outputs[0]


def mod(c, a, b):
    return c.imath("MODULO", a, b)


def compare(c, op, a, b):
    cmp = c.n("FunctionNodeCompare", data_type="INT", operation=op)
    c.put(cmp.inputs[0], a)
    c.put(cmp.inputs[1], b)
    return cmp.outputs[0]


def accumulate():
    c = Case("Accumulate")
    for name, dt, dom, value, group, at in (
        ("pf", "FLOAT", "POINT", c.attr("wp"), mod(c, c.idx(), 3), "POINT"),
        ("fi", "INT", "FACE", c.attr("wf", "INT"), None, "FACE"),
        ("ev", "FLOAT_VECTOR", "EDGE", c.attr("we", "FLOAT_VECTOR"), mod(c, c.idx(), 2), "EDGE"),
        ("fc", "FLOAT", "FACE", c.attr("wf"), None, "CORNER"),
    ):
        nd = c.node("GeometryNodeAccumulateField", {"Value": value, "Group Index": group}, data_type=dt, domain=dom)
        for k, out in enumerate(("lead", "trail", "total")):
            c.out("%s_%s" % (name, out), nd.outputs[k], at)
    ct = c.n("FunctionNodeCombineTransform")
    c.link(vec(c, c.attr("wp"), 0, 1), ct.inputs["Translation"])
    c.link(vec(c, 1, c.math("ADD", c.attr("wp"), 2), 1), ct.inputs["Scale"])
    nd = c.node("GeometryNodeAccumulateField", {"Value": ct.outputs[0]}, data_type="TRANSFORM", domain="POINT")
    c.out("m_lead", nd.outputs[0], "POINT")
    c.out("m_total", nd.outputs[2], "POINT")
    c.done()


def statistics():
    c = Case("FieldStats")
    for name, dt, dom, value, group in (("pf", "FLOAT", "POINT", c.attr("wp"), mod(c, c.idx(), 2)), ("fv", "FLOAT_VECTOR", "FACE", c.n("GeometryNodeInputPosition").outputs[0], None), ("ef", "FLOAT", "EDGE", c.attr("we"), mod(c, c.idx(), 5))):
        nd = c.node("GeometryNodeFieldAverage", {"Value": value, "Group Index": group}, data_type=dt, domain=dom)
        c.out(name + "_mean", nd.outputs[0], dom)
        c.out(name + "_median", nd.outputs[1], dom)
        nd = c.node("GeometryNodeFieldVariance", {"Value": value, "Group Index": group}, data_type=dt, domain=dom)
        c.out(name + "_std", nd.outputs[0], dom)
        c.out(name + "_var", nd.outputs[1], dom)
        nd = c.node("GeometryNodeFieldMinAndMax", {"Value": value, "Group Index": group}, data_type=dt, domain=dom)
        c.out(name + "_min", nd.outputs[0], dom)
        c.out(name + "_max", nd.outputs[1], dom)
    nd = c.node("GeometryNodeFieldMinAndMax", {"Value": c.attr("wc", "INT"), "Group Index": mod(c, c.idx(), 4)}, data_type="INT", domain="CORNER")
    c.out("ci_min", nd.outputs[0], "CORNER")
    c.out("ci_max", nd.outputs[1], "POINT")
    c.done()

    c = Case("AttributeStatistic")
    for name, dt, dom, value, sel in (("ff", "FLOAT", "FACE", c.attr("wf"), compare(c, "NOT_EQUAL", mod(c, c.idx(), 3), 1)), ("pv", "FLOAT_VECTOR", "POINT", c.n("GeometryNodeInputPosition").outputs[0], None), ("ce", "FLOAT", "CORNER", c.attr("wc"), compare(c, "LESS_THAN", c.idx(), 0))):
        nd = c.node("GeometryNodeAttributeStatistic", {"Attribute": value, "Selection": sel}, data_type=dt, domain=dom)
        c.link(c.t.gin.outputs[0], nd.inputs["Geometry"])
        for out in nd.outputs:
            c.out("%s_%s" % (name, out.name.lower().replace(" ", "_")), out, "POINT")
    c.done()


def lookups():
    c = Case("EvaluateAt")
    for name, dt, dom, value, index, at in (
        ("ff", "FLOAT", "FACE", c.attr("wf"), c.imath("MULTIPLY", c.idx(), 3), "POINT"),
        ("pv", "FLOAT_VECTOR", "POINT", c.n("GeometryNodeInputPosition").outputs[0], c.imath("ADD", c.idx(), 1), "POINT"),
        ("eb", "BOOLEAN", "EDGE", compare(c, "GREATER_THAN", c.attr("we", "INT"), 0), c.imath("SUBTRACT", c.idx(), 2), "FACE"),
        ("ci", "INT", "CORNER", c.attr("wc", "INT"), c.imath("MULTIPLY", c.idx(), 5), "CORNER"),
    ):
        nd = c.node("GeometryNodeFieldAtIndex", {"Value": value, "Index": index}, data_type=dt, domain=dom)
        c.out("at_" + name, nd.outputs[0], at)
    for name, dt, dom, value, at in (("pf", "FLOAT", "FACE", c.attr("wp"), "POINT"), ("ei", "INT", "EDGE", c.attr("wc", "INT"), "CORNER"), ("fb", "BOOLEAN", "POINT", compare(c, "GREATER_THAN", c.attr("wf", "INT"), 0), "FACE")):
        nd = c.node("GeometryNodeFieldOnDomain", {"Value": value}, data_type=dt, domain=dom)
        c.out("on_" + name, nd.outputs[0], at)
    for name, dt, dom, value, index, clamp in (("ff", "FLOAT", "FACE", c.attr("wf"), c.imath("MULTIPLY", c.idx(), 2), False), ("ffc", "FLOAT", "FACE", c.attr("wf"), c.imath("MULTIPLY", c.idx(), 2), True), ("pv", "FLOAT_VECTOR", "POINT", c.n("GeometryNodeInputPosition").outputs[0], c.imath("SUBTRACT", 16, c.idx()), False), ("ei", "INT", "EDGE", c.attr("we", "INT"), c.imath("SUBTRACT", c.idx(), 3), True)):
        nd = c.node("GeometryNodeSampleIndex", {"Value": value, "Index": index}, data_type=dt, domain=dom, clamp=clamp)
        c.link(c.t.gin.outputs[0], nd.inputs["Geometry"])
        c.out("sample_" + name, nd.outputs[0], "POINT")
    c.done()


def blur():
    c = Case("Blur")
    for name, dt, value, it, w, at in (("pf", "FLOAT", c.attr("wp"), 1, 1.0, "POINT"), ("pf3", "FLOAT", c.attr("wp"), 3, c.attr("wc"), "POINT"), ("pw1", "FLOAT", c.attr("wp"), 1, c.attr("wp"), "POINT"), ("fv", "FLOAT_VECTOR", c.n("GeometryNodeInputPosition").outputs[0], 2, 0.5, "FACE"), ("ef", "FLOAT", c.attr("we"), 2, 1.0, "EDGE"), ("cf", "FLOAT", c.attr("wc"), 1, 1.0, "CORNER"), ("pi", "INT", c.attr("wp", "INT"), 2, 1.0, "POINT"), ("p0", "FLOAT", c.attr("wp"), 0, 1.0, "POINT")):
        nd = c.node("GeometryNodeBlurAttribute", {"Value": value, "Iterations": it, "Weight": w}, data_type=dt)
        c.out("blur_" + name, nd.outputs[0], at)
    c.done()


def groups():
    c = Case("FaceGroups")
    nd = c.node("GeometryNodeMeshFaceSetBoundaries", {"Face Set": c.imath("DIVIDE_FLOOR", c.idx(), 3)})
    c.out("boundary", nd.outputs[0], "EDGE")
    c.out("boundary_point", nd.outputs[0], "POINT")
    sel = compare(c, "EQUAL", mod(c, c.idx(), 4), 0)
    nd = c.node("GeometryNodeEdgesToFaceGroups", {"Boundary Edges": sel})
    c.out("group", nd.outputs[0], "FACE")
    c.out("group_point", nd.outputs[0], "POINT")
    nd = c.node("GeometryNodeEdgesToFaceGroups")
    c.out("group_all", nd.outputs[0], "FACE")
    c.done()

    # Random points, so that no two are equally near a third: Blender's choice between equally near points is not documented.
    c = Case("Nearest")
    pts = c.node("GeometryNodePoints", {"Count": 30})
    rnd = c.node("FunctionNodeRandomValue", {"Min": (-2, -2, -2), "Max": (2, 2, 2), "Seed": 3}, data_type="FLOAT_VECTOR")
    c.link(rnd.outputs[0], pts.inputs["Position"])
    c.link(pts.outputs[0], c.t.gout.inputs[0])
    pos = c.n("GeometryNodeInputPosition").outputs[0]
    for name, group in (("all", None), ("odd", mod(c, c.idx(), 2)), ("sevens", c.imath("DIVIDE_FLOOR", c.idx(), 7)), ("lonely", compare(c, "EQUAL", c.idx(), 4))):
        nd = c.node("GeometryNodeIndexOfNearest", {"Position": pos, "Group ID": group})
        c.out("nearest_" + name, nd.outputs[0], "POINT")
        c.out("has_" + name, nd.outputs[1], "POINT")
    c.done()

    c = Case("Paths")
    ends = compare(c, "EQUAL", c.idx(), 0)
    nd = c.node("GeometryNodeInputShortestEdgePaths", {"End Vertex": ends, "Edge Cost": c.math("ADD", c.attr("we"), 2)})
    c.out("next", nd.outputs[0], "POINT")
    c.out("cost", nd.outputs[1], "POINT")
    nd2 = c.node("GeometryNodeInputShortestEdgePaths", {"End Vertex": compare(c, "EQUAL", mod(c, c.idx(), 5), 3)})
    c.out("next_unit", nd2.outputs[0], "POINT")
    c.out("cost_unit", nd2.outputs[1], "POINT")
    c.out("cost_face", nd2.outputs[1], "FACE")
    sel = c.node("GeometryNodeEdgePathsToSelection", {"Start Vertices": compare(c, "EQUAL", c.idx(), 10), "Next Vertex Index": nd.outputs[0]})
    c.out("path", sel.outputs[0], "EDGE")
    sel = c.node("GeometryNodeEdgePathsToSelection", {"Start Vertices": compare(c, "GREATER_THAN", c.idx(), 12), "Next Vertex Index": nd2.outputs[0]})
    c.out("paths", sel.outputs[0], "EDGE")
    c.out("paths_point", sel.outputs[0], "POINT")
    c.done()


accumulate()
statistics()
lookups()
blur()
groups()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "field_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "field_b52.json"))

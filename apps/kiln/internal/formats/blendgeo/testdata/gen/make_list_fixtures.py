# Builds testdata/lists/list_b52.blend, grids whose Geometry Nodes modifiers make lists with Field to List and Closure to List, read them with List Length and Get List Item, filter and sort them, and run function nodes on them, lists of geometry among them; and list_b52.json, the attributes Blender evaluates. Each list is read back on the grid's points by Get List Item at the point's index; strings are stored as their Hash Value and their length.
#
#   timeout 300 Blender -b --factory-startup --python make_list_fixtures.py -- <testdata dir>/lists
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
OUTPUTS = {"VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VECTOR": "NodeSocketVector"}


class Case:
    """A grid object whose tree stores the sockets it is given on the points."""

    def __init__(self, name):
        self.me = gnlib.grid_mesh(name)
        self.ob = gnlib.add_object(name, self.me)
        self.t = gnlib.Tree(name)

    def n(self, idname, ins=None, **props):
        nd = self.t.node(idname, **props)
        for k, v in (ins or {}).items():
            self.put(nd.inputs[k], v)
        return nd

    def put(self, sock, v):
        if isinstance(v, bpy.types.NodeSocket):
            self.t.link(v, sock)
        elif v is not None:
            sock.default_value = v

    def idx(self):
        return self.n("GeometryNodeInputIndex").outputs[0]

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

    def compare(self, dtype, op, a, b):
        m = self.n("FunctionNodeCompare", data_type=dtype, operation=op)
        self.put(m.inputs[0], a)
        self.put(m.inputs[1], b)
        return m.outputs[0]

    def to_list(self, count, *items):
        """Field to List of Count items, one list per (socket type, field) item."""
        nd = self.n("GeometryNodeFieldToList", {"Count": count})
        for k, (st, v) in enumerate(items):
            nd.list_items.new(st, "Item%d" % k)
            self.put(nd.inputs[k + 1], v)
        return [nd.outputs[k] for k in range(len(items))]

    def get(self, lst, st, index=None):
        g = self.n("GeometryNodeListGetItem", {"List": lst, "Index": index if index is not None else self.idx()}, socket_type=st)
        return g.outputs[0]

    def length(self, lst, st):
        return self.n("GeometryNodeListLength", {"List": lst}, data_type=st).outputs[0]

    def out(self, name, sock):
        """Stores sock on the points under name; a string as its hash and its length."""
        if sock.type == "STRING":
            h = self.n("FunctionNodeHashValue", {"Value": sock}, data_type="STRING")
            self.t.output(name + "_hash", h.outputs[0], "NodeSocketInt")
            self.t.output(name + "_len", self.n("FunctionNodeStringLength", {"String": sock}).outputs[0], "NodeSocketInt")
            return
        self.t.output(name, sock, OUTPUTS[sock.type])

    def read(self, name, lst, st):
        """Stores list lst read at each point's index, and its length."""
        self.out(name, self.get(lst, st))
        self.out(name + "_n", self.length(lst, st))

    def string(self, s):
        nd = self.n("FunctionNodeInputString")
        nd.string = s
        return nd.outputs[0]

    def closure(self, ins, outs, body):
        ci = self.n("NodeClosureInput")
        co = self.n("NodeClosureOutput")
        ci.pair_with_output(co)
        for st, nm in ins:
            co.input_items.new(st, nm)
        for st, nm in outs:
            co.output_items.new(st, nm)
        body(ci, co)
        return co.outputs[0]

    def closure_list(self, count, closure, *items):
        nd = self.n("GeometryNodeClosureToList", {"Count": count, "Closure": closure})
        for st, nm in items:
            nd.list_items.new(st, nm)
        return [nd.outputs[k] for k in range(len(items))]

    def done(self):
        self.t.attach(self.ob)


def field_to_list():
    c = Case("FieldToList")
    (l5,) = c.to_list(5, ("FLOAT", c.math("MULTIPLY", c.idx(), 10)))
    c.read("f5", l5, "FLOAT")
    (lp,) = c.to_list(3, ("VECTOR", c.n("GeometryNodeInputPosition").outputs[0]))
    c.read("pos", lp, "VECTOR")
    a, b, s = c.to_list(4, ("FLOAT", c.math("MULTIPLY", c.idx(), 2.5)), ("INT", c.imath("MULTIPLY", c.idx(), -3)), ("BOOLEAN", c.compare("INT", "GREATER_THAN", c.idx(), 1)))
    c.read("two_a", a, "FLOAT")
    c.read("two_b", b, "INT")
    c.read("two_s", s, "BOOLEAN")
    (neg,) = c.to_list(-3, ("FLOAT", 7.0))
    c.read("neg", neg, "FLOAT")
    (const,) = c.to_list(6, ("INT", 42))
    c.read("const", const, "INT")
    v2s = c.n("FunctionNodeValueToString", {"Value": c.idx(), "Base": 2}, data_type="INT").outputs[0]
    (strs,) = c.to_list(6, ("STRING", v2s))
    c.read("str", strs, "STRING")
    for k in (2, -1, 5, 99):
        c.out("at%d" % k if k >= 0 else "atm%d" % -k, c.get(l5, "FLOAT", k))
    val = c.n("ShaderNodeValue")
    val.outputs[0].default_value = 5
    c.out("len_single", c.length(val.outputs[0], "FLOAT"))
    c.out("get_single", c.get(val.outputs[0], "FLOAT"))
    c.out("len_field", c.length(c.idx(), "INT"))
    c.done()


def list_math():
    c = Case("ListMath")
    (l5,) = c.to_list(5, ("FLOAT", c.math("MULTIPLY", c.idx(), 10)))
    (l3,) = c.to_list(3, ("FLOAT", c.math("MULTIPLY", c.idx(), 100)))
    (l0,) = c.to_list(0, ("FLOAT", 7.0))
    c.read("l5l3", c.math("ADD", l5, l3), "FLOAT")
    c.read("l3l5", c.math("SUBTRACT", l3, l5), "FLOAT")
    c.read("l0l5", c.math("ADD", l0, l5), "FLOAT")
    c.read("l5idx", c.math("ADD", l5, c.idx()), "FLOAT")
    sx = c.n("ShaderNodeSeparateXYZ", {"Vector": c.n("GeometryNodeInputPosition").outputs[0]})
    c.read("l5pos", c.math("ADD", l5, sx.outputs[0]), "FLOAT")
    c.read("l5int", c.imath("ADD", l5, 1), "INT")
    c.read("l5const", c.math("MULTIPLY", l5, 0.5), "FLOAT")
    cx = c.n("ShaderNodeCombineXYZ", {"X": l5, "Y": l3, "Z": c.idx()})
    c.read("vec", cx.outputs[0], "VECTOR")
    c.read("cmp", c.compare("FLOAT", "GREATER_THAN", l5, 15.0), "BOOLEAN")
    sp = c.n("FunctionNodeSplitString", {"String": c.string("alpha,b,,gamma,de"), "Separator": ","})
    parts = sp.outputs[0]
    c.read("parts", parts, "STRING")
    c.read("plen", c.n("FunctionNodeStringLength", {"String": parts}).outputs[0], "INT")
    c.read("pstr", c.n("FunctionNodeValueToString", {"Value": l5, "Decimals": 1}).outputs[0], "STRING")
    c.done()


def filter_sort():
    c = Case("FilterSort")
    (l5,) = c.to_list(5, ("FLOAT", c.math("MULTIPLY", c.idx(), 10)))
    fl = c.n("GeometryNodeFilterList", {"List": l5, "Selection": c.compare("INT", "GREATER_THAN", c.idx(), 1)}, socket_type="FLOAT")
    c.read("sel", fl.outputs["Selection"], "FLOAT")
    c.read("inv", fl.outputs["Inverted"], "FLOAT")
    none = c.n("GeometryNodeFilterList", {"List": l5, "Selection": False}, socket_type="FLOAT")
    c.read("none", none.outputs["Selection"], "FLOAT")
    c.read("all", none.outputs["Inverted"], "FLOAT")
    # A selection read from a list of its own.
    (mask,) = c.to_list(5, ("BOOLEAN", c.compare("INT", "EQUAL", c.imath("MODULO", c.idx(), 2), 0)))
    byl = c.n("GeometryNodeFilterList", {"List": l5, "Selection": mask}, socket_type="FLOAT")
    c.read("bylist", byl.outputs["Selection"], "FLOAT")
    so = c.n("GeometryNodeSortList", {"List": l5, "Sort Weight": c.math("MULTIPLY", c.idx(), -1), "Group ID": c.imath("MODULO", c.idx(), 2)}, socket_type="FLOAT")
    c.read("sort", so.outputs[0], "FLOAT")
    (l8,) = c.to_list(8, ("INT", c.idx()))
    s8 = c.n("GeometryNodeSortList", {"List": l8, "Selection": c.compare("INT", "NOT_EQUAL", c.idx(), 3), "Group ID": c.imath("SUBTRACT", 0, c.imath("MODULO", c.idx(), 3)), "Sort Weight": c.imath("DIVIDE_FLOOR", c.idx(), 4)}, socket_type="INT")
    c.read("sort8", s8.outputs[0], "INT")
    sc = c.n("GeometryNodeSortList", {"List": l5, "Sort Weight": 1.0}, socket_type="FLOAT")
    c.read("sortc", sc.outputs[0], "FLOAT")
    sp = c.n("FunctionNodeSplitString", {"String": c.string("pear apple fig banana kiwi"), "Separator": " "})
    long = c.n("GeometryNodeFilterList", {"List": sp.outputs[0], "Selection": c.compare("INT", "GREATER_THAN", c.n("FunctionNodeStringLength", {"String": sp.outputs[0]}).outputs[0], 3)}, socket_type="STRING")
    c.read("words", long.outputs["Selection"], "STRING")
    ws = c.n("GeometryNodeSortList", {"List": sp.outputs[0], "Sort Weight": c.n("FunctionNodeStringLength", {"String": sp.outputs[0]}).outputs[0]}, socket_type="STRING")
    c.read("wsort", ws.outputs[0], "STRING")
    c.done()


def closure_to_list():
    c = Case("ClosureToList")

    def times(k):
        def body(ci, co):
            c.t.link(c.math("MULTIPLY", ci.outputs[0], k), co.inputs[0])
        return body

    (a,) = c.closure_list(4, c.closure([("INT", "Index")], [("FLOAT", "V")], times(3)), ("FLOAT", "V"))
    c.read("index", a, "FLOAT")
    (b,) = c.closure_list(4, c.closure([("INT", "Foo")], [("FLOAT", "V")], times(3)), ("FLOAT", "V"))
    c.read("noinput", b, "FLOAT")
    (d,) = c.closure_list(4, c.closure([("FLOAT", "Index")], [("INT", "V")], times(2.6)), ("FLOAT", "V"))
    c.read("convert", d, "FLOAT")
    (e,) = c.closure_list(3, c.closure([("INT", "Index")], [("FLOAT", "W")], times(3)), ("FLOAT", "V"))
    c.read("noname", e, "FLOAT")

    def field(ci, co):
        c.t.link(c.math("ADD", c.idx(), 4), co.inputs[0])

    (f,) = c.closure_list(3, c.closure([], [("FLOAT", "V")], field), ("FLOAT", "V"))
    c.read("field", f, "FLOAT")
    c.out("unlinked_n", c.length(c.closure_list(5, None, ("FLOAT", "V"))[0], "FLOAT"))

    def mesh(ci, co):
        ml = c.n("GeometryNodeMeshLine", {"Count": c.imath("ADD", ci.outputs[0], 1)})
        c.t.link(ml.outputs[0], co.inputs[0])
        c.t.link(c.imath("MULTIPLY", ci.outputs[0], 10), co.inputs[1])

    g, w = c.closure_list(4, c.closure([("INT", "Index")], [("GEOMETRY", "G"), ("INT", "W")], mesh), ("GEOMETRY", "G"), ("INT", "W"))
    c.out("geo_n", c.length(g, "GEOMETRY"))
    c.read("geo_w", w, "INT")

    def points(geo, name):
        ds = c.n("GeometryNodeAttributeDomainSize", {"Geometry": geo}, component="MESH")
        c.out(name, ds.outputs["Point Count"])

    for k in (0, 2, 3, 4):
        points(c.get(g, "GEOMETRY", k), "geo%d" % k)
    gf = c.n("GeometryNodeFilterList", {"List": g, "Selection": c.compare("INT", "NOT_EQUAL", c.idx(), 1)}, socket_type="GEOMETRY")
    c.out("gsel_n", c.length(gf.outputs["Selection"], "GEOMETRY"))
    points(c.get(gf.outputs["Selection"], "GEOMETRY", 1), "gsel1")
    points(c.get(gf.outputs["Inverted"], "GEOMETRY", 0), "ginv0")
    gs = c.n("GeometryNodeSortList", {"List": g, "Sort Weight": c.math("MULTIPLY", c.idx(), -1)}, socket_type="GEOMETRY")
    points(c.get(gs.outputs[0], "GEOMETRY", 0), "gsort0")
    points(c.get(gs.outputs[0], "GEOMETRY", 3), "gsort3")
    c.done()


field_to_list()
list_math()
filter_sort()
closure_to_list()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "list_b52.blend"), compress=True)
gnlib.record(os.path.join(OUT, "list_b52.json"))

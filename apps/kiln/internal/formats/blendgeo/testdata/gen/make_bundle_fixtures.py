# Builds testdata/func/bundle_b52.blend, grids whose Geometry Nodes modifiers run the Enable Output node, closures and the bundle nodes, with the lists Get Nested Bundle Paths makes read by List Length and Get List Item and its menus set by Menu input nodes, on point attributes; and bundle_b52.json, the attributes Blender evaluates. Strings are stored as their Hash Value.
#
#   timeout 300 Blender -b --factory-startup --python make_bundle_fixtures.py -- <testdata dir>/func
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(23)
N = 64
OUTPUTS = {"VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VECTOR": "NodeSocketVector", "RGBA": "NodeSocketColor", "ROTATION": "NodeSocketRotation", "MATRIX": "NodeSocketMatrix"}


class Case:
    """A grid object with point attributes f0, i0 and v0, whose tree stores the sockets it is given on the points."""

    def __init__(self, name):
        self.me = gnlib.grid_mesh(name)
        gnlib.set_attribute(self.me, "f0", "FLOAT", "POINT", [vals.one("FLOAT") for _ in range(N)])
        gnlib.set_attribute(self.me, "i0", "INT", "POINT", [vals.one("INT") for _ in range(N)])
        gnlib.set_attribute(self.me, "v0", "FLOAT_VECTOR", "POINT", [vals.one("FLOAT_VECTOR") for _ in range(N)])
        self.ob = gnlib.add_object(name, self.me)
        self.t = gnlib.Tree(name)
        self.f0 = self.read("f0", "FLOAT")
        self.i0 = self.read("i0", "INT")
        self.v0 = self.read("v0", "FLOAT_VECTOR")

    def read(self, name, dtype):
        na = self.n("GeometryNodeInputNamedAttribute", data_type=dtype)
        na.inputs["Name"].default_value = name
        return na.outputs["Attribute"]

    def n(self, idname, **props):
        return self.t.node(idname, **props)

    def link(self, a, b):
        return self.t.link(a, b)

    def put(self, sock, v):
        if isinstance(v, bpy.types.NodeSocket):
            self.link(v, sock)
        elif v is not None:
            sock.default_value = v

    def out(self, name, sock):
        """Stores sock on the points under name; a string is stored as its hash."""
        if sock.type == "STRING":
            h = self.n("FunctionNodeHashValue", data_type="STRING")
            self.link(sock, h.inputs[0])
            sock = h.outputs[0]
        self.t.output(name, sock, OUTPUTS[sock.type])

    def string(self, s):
        n = self.n("FunctionNodeInputString")
        n.string = s
        return n.outputs[0]

    def combine(self, items):
        """A Combine Bundle node of items (name, socket type, value or socket)."""
        c = self.n("NodeCombineBundle")
        for name, st, v in items:
            c.bundle_items.new(st, name)
            self.put(c.inputs[len(c.bundle_items) - 1], v)
        return c.outputs[0]

    def get(self, bundle, path, st="FLOAT", remove=False):
        g = self.n("NodeGetBundleItem")
        g.socket_type = st
        self.link(bundle, g.inputs["Bundle"])
        g.inputs["Path"].default_value = path
        g.inputs["Remove"].default_value = remove
        return g

    def store(self, bundle, path, v, st="FLOAT"):
        s = self.n("NodeStoreBundleItem")
        s.socket_type = st
        self.link(bundle, s.inputs["Bundle"])
        s.inputs["Path"].default_value = path
        self.put(s.inputs["Item"], v)
        return s.outputs["Bundle"]

    def closure(self, ins, outs, body, tree=None):
        """A closure zone with inputs and outputs (name, socket type), whose body(input node, output node) links them."""
        ci = self.n("NodeClosureInput")
        co = self.n("NodeClosureOutput")
        ci.pair_with_output(co)
        for name, st in ins:
            co.input_items.new(st, name)
        for name, st in outs:
            co.output_items.new(st, name)
        body(ci, co)
        return co.outputs[0]

    def evaluate(self, closure, ins, outs):
        """An Evaluate Closure node of closure with inputs (name, socket type, value or socket) and outputs (name, socket type)."""
        e = self.n("NodeEvaluateClosure")
        if closure is not None:
            self.link(closure, e.inputs[0])
        for name, st, v in ins:
            e.input_items.new(st, name)
            self.put(e.inputs[len(e.input_items)], v)
        for name, st in outs:
            e.output_items.new(st, name)
        return e

    def math(self, op, a, b, c=None):
        m = self.n("ShaderNodeMath", operation=op)
        for s, v in zip(m.inputs, (a, b, c)):
            self.put(s, v)
        return m.outputs[0]

    def done(self):
        self.t.attach(self.ob)


def enable_output():
    c = Case("Enable")
    for on in (True, False):
        for dt, v in (("FLOAT", c.f0), ("INT", c.i0), ("VECTOR", c.v0), ("BOOLEAN", None), ("RGBA", (0.2, 0.4, 0.6, 1.0))):
            e = c.n("NodeEnableOutput", data_type=dt)
            e.inputs["Enable"].default_value = on
            c.put(e.inputs["Value"], v)
            if dt == "BOOLEAN":
                e.inputs["Value"].default_value = True
            c.out("enable_%s_%s" % (dt.lower(), on), e.outputs[0])
    c.done()


def closures():
    c = Case("Closure")
    pos = c.n("GeometryNodeInputPosition").outputs[0]
    sep = c.n("ShaderNodeSeparateXYZ")
    c.link(pos, sep.inputs[0])

    # r = a * 2 + b, s = a, captured: a + position x + f0, read outside the zone.
    def body(ci, co):
        c.link(c.math("MULTIPLY_ADD", ci.outputs["a"], 2.0, ci.outputs["b"]), co.inputs["r"])
        c.link(ci.outputs["a"], co.inputs["s"])
        outside = c.math("ADD", sep.outputs[0], c.f0)
        c.link(c.math("ADD", ci.outputs["a"], outside), co.inputs["captured"])

    clo = c.closure([("a", "FLOAT"), ("b", "INT")], [("r", "FLOAT"), ("s", "VECTOR"), ("captured", "FLOAT")], body)
    e = c.evaluate(clo, [("a", "FLOAT", c.f0), ("b", "INT", c.i0)], [("r", "FLOAT"), ("s", "VECTOR"), ("captured", "FLOAT")])
    for k in ("r", "s", "captured"):
        c.out("call_" + k, e.outputs[k])
    # The same closure called again with other inputs, in another order and of other types.
    e = c.evaluate(clo, [("b", "FLOAT", c.f0), ("a", "VECTOR", c.v0)], [("s", "FLOAT"), ("missing", "FLOAT"), ("r", "INT"), ("captured", "VECTOR")])
    for k in ("s", "missing", "r", "captured"):
        c.out("conv_" + k, e.outputs[k])
    e = c.evaluate(clo, [("a", "FLOAT", 1.5)], [("r", "FLOAT")])
    c.out("missing_input", e.outputs["r"])
    e = c.evaluate(clo, [("a", "STRING", "x"), ("b", "INT", 3)], [("r", "FLOAT"), ("s", "STRING")])
    c.out("unconverted_input", e.outputs["r"])
    e = c.evaluate(None, [("a", "FLOAT", 1.5)], [("r", "FLOAT")])
    c.out("no_closure", e.outputs["r"])
    idx = c.n("GeometryNodeInputIndex").outputs[0]
    e = c.evaluate(clo, [("a", "INT", idx), ("b", "INT", 4)], [("r", "FLOAT")])
    c.out("index_input", e.outputs["r"])

    # A closure that returns a closure of the outer input: k -> (x -> x * k + position z).
    def outer(ci, co):
        def inner(ci2, co2):
            c.link(c.math("MULTIPLY_ADD", ci2.outputs["x"], ci.outputs["k"], sep.outputs[2]), co2.inputs["y"])

        c.link(c.closure([("x", "FLOAT")], [("y", "FLOAT")], inner), co.inputs["f"])

    mk = c.closure([("k", "FLOAT")], [("f", "CLOSURE")], outer)
    for k in (2.0, -3.0):
        made = c.evaluate(mk, [("k", "FLOAT", k)], [("f", "CLOSURE")])
        e = c.evaluate(made.outputs["f"], [("x", "FLOAT", c.f0)], [("y", "FLOAT")])
        c.out("nested_%g" % k, e.outputs["y"])

    # A closure carried in a bundle, and one made inside a node group and called outside it, whose body runs a group.
    b = c.combine([("fn", "CLOSURE", clo), ("w", "FLOAT", 1.0)])
    e = c.evaluate(c.get(b, "fn", "CLOSURE").outputs["Item"], [("a", "FLOAT", 0.5), ("b", "INT", c.i0)], [("r", "FLOAT")])
    c.out("from_bundle", e.outputs["r"])
    g = bpy.data.node_groups.new("MakeClosure", "GeometryNodeTree")
    g.interface.new_socket("Offset", in_out="INPUT", socket_type="NodeSocketFloat")
    g.interface.new_socket("Closure", in_out="OUTPUT", socket_type="NodeSocketClosure")
    sq = bpy.data.node_groups.new("Square", "GeometryNodeTree")
    sq.interface.new_socket("V", in_out="INPUT", socket_type="NodeSocketFloat")
    sq.interface.new_socket("V", in_out="OUTPUT", socket_type="NodeSocketFloat")
    si, so = sq.nodes.new("NodeGroupInput"), sq.nodes.new("NodeGroupOutput")
    m = sq.nodes.new("ShaderNodeMath")
    m.operation = "MULTIPLY"
    sq.links.new(si.outputs[0], m.inputs[0])
    sq.links.new(si.outputs[0], m.inputs[1])
    sq.links.new(m.outputs[0], so.inputs[0])
    gi, go = g.nodes.new("NodeGroupInput"), g.nodes.new("NodeGroupOutput")
    ci, co = g.nodes.new("NodeClosureInput"), g.nodes.new("NodeClosureOutput")
    ci.pair_with_output(co)
    co.input_items.new("FLOAT", "v")
    co.output_items.new("FLOAT", "w")
    gn_ = g.nodes.new("GeometryNodeGroup")
    gn_.node_tree = sq
    g.links.new(ci.outputs["v"], gn_.inputs[0])
    add = g.nodes.new("ShaderNodeMath")
    g.links.new(gn_.outputs[0], add.inputs[0])
    g.links.new(gi.outputs[0], add.inputs[1])
    g.links.new(add.outputs[0], co.inputs["w"])
    g.links.new(co.outputs[0], go.inputs[0])
    grp = c.n("GeometryNodeGroup")
    grp.node_tree = g
    grp.inputs[0].default_value = 0.25
    e = c.evaluate(grp.outputs[0], [("v", "FLOAT", c.f0)], [("w", "FLOAT")])
    c.out("from_group", e.outputs["w"])
    c.done()


def bundles():
    c = Case("Bundle")
    inner = c.combine([("x", "FLOAT", c.f0), ("y", "VECTOR", c.v0)])
    b = c.combine([("a", "FLOAT", 1.5), ("b", "INT", c.i0), ("inner", "BUNDLE", inner), ("a b", "FLOAT", 4.0)])
    s = c.n("NodeSeparateBundle")
    p = c.link(b, s.inputs[0])
    for name, st in (("a", "FLOAT"), ("b", "FLOAT"), ("missing", "FLOAT"), ("inner", "BUNDLE"), ("a", "INT"), ("inner", "FLOAT"), ("a b", "VECTOR")):
        s.bundle_items.new(st, name)
    for o in s.outputs:
        if o.type in OUTPUTS:
            c.out("sep_%s_%s" % (o.name.replace(" ", "_"), o.type.lower()), o)
    s2 = c.n("NodeSeparateBundle")
    c.link(s.outputs["inner"], s2.inputs[0])
    s2.bundle_items.new("FLOAT", "x")
    s2.bundle_items.new("VECTOR", "y")
    c.out("sep_inner_x", s2.outputs["x"])
    c.out("sep_inner_y", s2.outputs["y"])
    for i, (path, st) in enumerate((("inner/x", "FLOAT"), ("inner/y", "FLOAT"), ("inner/y", "VECTOR"), ("inner/x/", "FLOAT"), ("a/", "FLOAT"), ("/a", "FLOAT"), ("inner//x", "FLOAT"), ("a//", "FLOAT"), ("", "FLOAT"), ("zz", "FLOAT"), ("inner", "FLOAT"), ("b", "INT"), ("a", "BOOLEAN"), ("a", "ROTATION"), ("a", "MATRIX"), ("a b", "FLOAT"), ("A", "FLOAT"))):
        g = c.get(b, path, st)
        c.out("get%d_item" % i, g.outputs["Item"])
        c.out("get%d_exists" % i, g.outputs["Exists"])
    for i, (path, st) in enumerate((("inner/x", "FLOAT"), ("a", "BUNDLE"), ("zz", "FLOAT"), ("inner", "BUNDLE"))):
        r = c.get(b, path, st, remove=True)
        for k, q in enumerate(("inner/x", "inner/y", "a", "inner", "b")):
            c.out("rm%d_%d" % (i, k), c.get(r.outputs["Bundle"], q).outputs["Exists"])
    for i, (path, st, v) in enumerate((("new/deep/z", "FLOAT", c.f0), ("a/q", "FLOAT", 8.0), ("a", "INT", c.i0), ("inner", "FLOAT", 4.0), ("inner/x", "VECTOR", c.v0), ("", "FLOAT", 4.0), ("a//", "FLOAT", 4.0), ("z/", "FLOAT", 6.0))):
        st_ = c.store(b, path, v, st)
        for k, (q, qt) in enumerate(((path.strip("/"), "FLOAT"), (path.strip("/"), "VECTOR"), ("a", "FLOAT"), ("inner/x", "FLOAT"), ("inner/y", "VECTOR"), ("new/deep", "BUNDLE"))):
            g = c.get(st_, q, qt)
            if qt != "BUNDLE":
                c.out("st%d_%d_item" % (i, k), g.outputs["Item"])
            c.out("st%d_%d_exists" % (i, k), g.outputs["Exists"])
    parts = [c.combine([("a", "FLOAT", 1.0), ("b", "FLOAT", c.f0), ("n", "BUNDLE", c.combine([("x", "FLOAT", 1.0)]))]), c.combine([("a", "FLOAT", 2.0), ("b", "FLOAT", 2.0), ("c", "INT", c.i0), ("n", "BUNDLE", c.combine([("y", "FLOAT", 1.0)]))]), c.combine([("a", "FLOAT", 3.0)])]
    j = c.n("NodeJoinBundle")
    for part in parts:
        c.link(part, j.inputs[0])
    for k, (q, qt) in enumerate((("a", "FLOAT"), ("b", "FLOAT"), ("c", "INT"), ("n/x", "FLOAT"), ("n/y", "FLOAT"))):
        g = c.get(j.outputs[0], q, qt)
        c.out("join_%d_item" % k, g.outputs["Item"])
        c.out("join_%d_exists" % k, g.outputs["Exists"])
    j1 = c.n("NodeJoinBundle")
    c.link(b, j1.inputs[0])
    c.out("join_one", c.get(j1.outputs[0], "inner/x").outputs["Item"])
    j0 = c.n("NodeJoinBundle")
    c.out("join_none", c.get(j0.outputs[0], "a").outputs["Exists"])
    c.out("unlinked", c.get(c.n("NodeCombineBundle").outputs[0], "a").outputs["Exists"])
    c.done()


def paths():
    c = Case("Paths")
    typed = c.combine([("Type", "STRING", "Foo"), ("x", "FLOAT", 1.0), ("sub", "BUNDLE", c.combine([("Type", "STRING", "Bar"), ("y", "FLOAT", 1.0)]))])
    lower = c.combine([("Type", "STRING", "foo"), ("x", "FLOAT", 1.0)])
    int_type = c.combine([("Type", "INT", 5), ("x", "FLOAT", c.f0), ("q", "VECTOR", c.v0)])
    no_type = c.combine([("Type", "STRING", ""), ("x", "FLOAT", 1.0)])
    deep = c.combine([("w", "BUNDLE", c.combine([("Type", "STRING", "Fab"), ("k", "INT", 1)])), ("a9", "FLOAT", 1.0), ("a10", "FLOAT", 1.0), ("e", "BUNDLE", c.combine([]))])
    b = c.combine([("t1", "BUNDLE", typed), ("t2", "BUNDLE", lower), ("t3", "BUNDLE", int_type), ("t4", "BUNDLE", no_type), ("u", "BUNDLE", deep), ("Type", "STRING", "Top"), ("a z", "FLOAT", 1.0), ("a", "BUNDLE", c.combine([("z", "INT", 1)])), ("A", "BOOLEAN", True), ("_", "ROTATION", None), ("1", "MATRIX", None), ("s", "STRING", "s")])
    idx = c.n("GeometryNodeInputIndex").outputs[0]
    queries = [("all", "All", "Exact", "", "Float")]
    for dt in ("Float", "Integer", "Boolean", "Vector", "Rotation", "Matrix", "String", "Bundle", "Closure"):
        queries.append(("dt_" + dt, "Data Type", "Exact", "", dt))
    for i, (pm, pat) in enumerate((("Exact", "Foo"), ("Exact", "foo"), ("Exact", ""), ("Exact", "*"), ("Exact", "Bar"), ("Wildcard", "*"), ("Wildcard", "F*"), ("Wildcard", "Fo?"), ("Wildcard", "*o"), ("Wildcard", "*a*"), ("Wildcard", "F*b"), ("Wildcard", "**"), ("Wildcard", "Foo*o"), ("Wildcard", ""), ("Wildcard", "Fab"))):
        queries.append(("bt%d" % i, "Bundle Type", pm, pat, "Float"))
    for tag, mode, pm, pat, dt in queries:
        n = c.n("NodeGetNestedBundlePaths")
        c.link(b, n.inputs["Bundle"])
        n.inputs["Mode"].default_value = mode
        n.inputs["Pattern Mode"].default_value = pm
        n.inputs["Bundle Type"].default_value = pat
        n.inputs["Data Type"].default_value = dt
        ln = c.n("GeometryNodeListLength", data_type="STRING")
        c.link(n.outputs[0], ln.inputs[0])
        c.out("paths_%s_len" % tag, ln.outputs[0])
        g = c.n("GeometryNodeListGetItem", socket_type="STRING")
        c.link(n.outputs[0], g.inputs[0])
        c.link(c.math("SUBTRACT", idx, 1.0), g.inputs[1])
        c.out("paths_%s_item" % tag, g.outputs[0])
    # The Menu input node, whose items are those of the menu it is linked to.
    for i, (mode, dt) in enumerate((("Data Type", "Integer"), ("Data Type", "String"), ("All", "Float"))):
        n = c.n("NodeGetNestedBundlePaths")
        c.link(b, n.inputs["Bundle"])
        for sock, v in (("Mode", mode), ("Data Type", dt)):
            m = c.n("FunctionNodeInputMenu")
            c.link(m.outputs[0], n.inputs[sock])
            m.value = v
        ln = c.n("GeometryNodeListLength", data_type="STRING")
        c.link(n.outputs[0], ln.inputs[0])
        c.out("menu%d_len" % i, ln.outputs[0])
    c.out("list_unlinked", c.n("GeometryNodeListLength", data_type="STRING").outputs[0])
    c.done()


enable_output()
closures()
bundles()
paths()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "bundle_b52.blend"), compress=True)
gnlib.record(os.path.join(OUT, "bundle_b52.json"))

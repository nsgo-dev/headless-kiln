# Builds testdata/strings/string_b52.blend, grids whose Geometry Nodes modifiers run the string nodes (Value to String, String to Value, Format String, Join Strings, String Length, Slice, Reverse, Find, Match, Replace, Trim, Split, Set Case, Special Characters, String and Tag Filter) on strings that vary per point, made from point attributes f0 and i0, and on constant strings; and string_b52.json, the attributes Blender evaluates. Strings are stored as their Hash Value and their length.
#
#   timeout 300 Blender -b --factory-startup --python make_string_fixtures.py -- <testdata dir>/strings
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(31)
N = 64
OUTPUTS = {"VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool"}
TEXT = "héllo Wörld ✓ ABC, x;ÄßÖ"


class Case:
    """A grid object with point attributes f0 and i0, whose tree stores the sockets it is given on the points: strings by their hash and length."""

    def __init__(self, name):
        self.me = gnlib.grid_mesh(name)
        gnlib.set_attribute(self.me, "f0", "FLOAT", "POINT", [vals.one("FLOAT") for _ in range(N)])
        gnlib.set_attribute(self.me, "i0", "INT", "POINT", [vals.one("INT") for _ in range(N)])
        self.ob = gnlib.add_object(name, self.me)
        self.t = gnlib.Tree(name)
        self.f0 = self.read("f0", "FLOAT")
        self.i0 = self.read("i0", "INT")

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

    def node(self, idname, ins, **props):
        nd = self.n(idname, **props)
        for k, v in ins.items():
            self.put(nd.inputs[k], v)
        return nd

    def out(self, name, sock):
        """Stores sock on the points under name; a string as its hash and its length."""
        if sock.type == "STRING":
            h = self.n("FunctionNodeHashValue", data_type="STRING")
            self.link(sock, h.inputs[0])
            self.t.output(name + "_hash", h.outputs[0], "NodeSocketInt")
            ln = self.n("FunctionNodeStringLength")
            self.link(sock, ln.inputs[0])
            self.t.output(name + "_len", ln.outputs[0], "NodeSocketInt")
            return
        self.t.output(name, sock, OUTPUTS[sock.type])

    def string(self, s):
        nd = self.n("FunctionNodeInputString")
        nd.string = s
        return nd.outputs[0]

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

    def v2s(self, v, dec=2):
        return self.node("FunctionNodeValueToString", {"Value": v, "Decimals": dec}).outputs[0]

    def i2s(self, v, base=10, pad=0):
        return self.node("FunctionNodeValueToString", {"Value": v, "Base": base, "Padding": pad}, data_type="INT").outputs[0]

    def done(self):
        self.t.attach(self.ob)


def value_to_string():
    c = Case("ValueToString")
    big = c.math("MULTIPLY", c.f0, 1234.567)
    for dec in (-1, 0, 1, 2, 3, 7, 30):
        c.out("f_d%d" % dec, c.v2s(c.f0, dec))
        c.out("big_d%d" % dec, c.v2s(big, dec))
    for v, dec in ((2.5, 0), (3.5, 0), (-1.25, 1), (0.125, 2), (-0.0049, 2), (float("inf"), 1), (float("-inf"), 0), (float("nan"), 2), (1e10, 3)):
        c.out("c_%s_d%d" % (str(v).replace(".", "p").replace("-", "m"), dec), c.v2s(v, dec))
    for base in (0, 1, 2, 8, 10, 16, 36, 37):
        c.out("i_b%d" % base, c.i2s(c.i0, base))
    for pad in (-2, 0, 3, 6):
        c.out("i_p%d" % pad, c.i2s(c.i0, 10, pad))
        c.out("i_hex_p%d" % pad, c.i2s(c.i0, 16, pad))
    c.out("i_min", c.i2s(-2147483648, 10, 0))
    c.done()


def string_to_value():
    c = Case("StringToValue")
    texts = ["12.5abc", "  -7e2", "0x1F", "ff", "+3.", "3.", ".5", "-.5", "1e", "1e40", "1e-40", "1e-50", "INF", "Infinity", "infinit", "-nan", "nan(123)", "0.1e+2", "1.e3", "00012", "1_000", "1,5", "-", ".", "", "-12.75", "101.1", "3.4028236e38"]
    for i, s in enumerate(texts):
        sv = c.node("FunctionNodeStringToValue", {"String": c.string(s)})
        c.out("f%d_v" % i, sv.outputs["Value"])
        c.out("f%d_n" % i, sv.outputs["Length"])
    for i, (s, base) in enumerate((("12.5abc", 10), ("-0x1F", 16), ("zz", 36), ("ZZ", 36), ("99999999999", 10), ("-2147483648", 10), ("2147483648", 10), ("-3.9", 10), ("+5", 10), (" 5", 10), ("0010", 2), ("12", 1), ("12", 37), ("FF", 16), ("-", 10))):
        sv = c.node("FunctionNodeStringToValue", {"String": c.string(s), "Base": base}, data_type="INT")
        c.out("i%d_v" % i, sv.outputs["Value"])
        c.out("i%d_n" % i, sv.outputs["Length"])
    # Round trips of the per-point values.
    for dec in (0, 3):
        sv = c.node("FunctionNodeStringToValue", {"String": c.v2s(c.f0, dec)})
        c.out("rt_d%d_v" % dec, sv.outputs["Value"])
        c.out("rt_d%d_n" % dec, sv.outputs["Length"])
    for base in (2, 16, 36):
        sv = c.node("FunctionNodeStringToValue", {"String": c.i2s(c.i0, base), "Base": base}, data_type="INT")
        c.out("rti_b%d_v" % base, sv.outputs["Value"])
        c.out("rti_b%d_n" % base, sv.outputs["Length"])
    c.done()


def format_string():
    c = Case("FormatString")
    big = c.math("MULTIPLY", c.f0, 98765.4)
    tiny = c.math("MULTIPLY", c.f0, 0.0000321)
    cases = [
        ("{x} and {y}", [("FLOAT", "x", c.f0), ("INT", "y", c.i0)]),
        ("{x:.2f}|{x:8.3f}|{y:04}|{y:x}|{y:X}|{y:b}|{y:o}", [("FLOAT", "x", c.f0), ("INT", "y", c.i0)]),
        ("{x:e}|{x:.3E}|{x:g}|{x:.3g}|{x:G}", [("FLOAT", "x", big)]),
        ("{x}|{y}|{z}", [("FLOAT", "x", big), ("FLOAT", "y", tiny), ("FLOAT", "z", c.math("MULTIPLY", c.f0, 1e9))]),
        ("{{lit}} {} {}", [("INT", "a", c.i0), ("FLOAT", "b", c.f0)]),
        ("[{s}] [{s:>12}] [{s:<12}] [{s:^12}] [{s:*^9.3}]", [("STRING", "s", c.v2s(c.f0, 3))]),
        ("{y:+d}|{y:>6}|{y:<6}|{y:^7}|{y: d}|{y:+06}|{y:#x}|{y:#b}", [("INT", "y", c.i0)]),
        ("{x:+.1f}|{x:010.2f}|{x:<10.1f}|{x:^10.1f}|{x:.0f}|{x:%}", [("FLOAT", "x", c.f0)]),
        ("{missing}", [("INT", "a", c.i0)]),
        ("{a", [("INT", "a", c.i0)]),
        ("b}", [("INT", "a", c.i0)]),
        ("{0}{1}{0}", [("INT", "a", c.i0), ("INT", "b", 7)]),
        ("{y:+d}|{y:>6}|{y:<6}|{y:^7}|{y: d}|{y:+06}|{y:x}|{y:o}|{y:_>5}|{y:e}", [("INT", "y", c.i0)]),
        ("{x:+.1f}|{x:010.2f}|{x:<10.1f}|{x:^10.1f}|{x:.0f}|{x:.3}|{x:F}|{x: }|{x:+}|{x:9}", [("FLOAT", "x", big)]),
        ("{} {b} {}", [("INT", "a", c.i0), ("INT", "b", 7)]),
        ("{s:.2}|{s:s}|{s:d}", [("STRING", "s", c.v2s(c.f0, 3))]),
    ]
    for i, (fmt, items) in enumerate(cases):
        f = c.n("FunctionNodeFormatString")
        f.inputs["Format"].default_value = fmt
        for st, nm, v in items:
            f.format_items.new(st, nm)
            c.put(f.inputs[len(f.format_items)], v)
        c.out("fmt%d" % i, f.outputs[0])
    for i, v in enumerate((0.1, 1e6, 1234567.0, 1e7, 123456789.0, 1e15, 1e16, 1e-5, 0.0001, -0.0, float("nan"), float("inf"), 100.0, 3.0, 1.5e-7)):
        f = c.n("FunctionNodeFormatString")
        f.inputs["Format"].default_value = "{x}"
        f.format_items.new("FLOAT", "x")
        f.inputs[1].default_value = v
        c.out("fx%d" % i, f.outputs[0])
    c.done()


def string_ops():
    c = Case("StringOps")
    text = c.string(TEXT)
    pos = c.imath("SUBTRACT", c.imath("MODULO", c.i0, 30), 3)
    ln = c.imath("SUBTRACT", c.imath("MODULO", c.imath("ABSOLUTE", c.i0, None), 9), 1)
    num = c.v2s(c.math("MULTIPLY", c.f0, 1000.0), 2)
    c.out("len_text", c.node("FunctionNodeStringLength", {"String": text}).outputs[0])
    c.out("len_num", c.node("FunctionNodeStringLength", {"String": num}).outputs[0])
    c.out("slice", c.node("FunctionNodeSliceString", {"String": text, "Position": pos, "Length": ln}).outputs[0])
    c.out("slice_num", c.node("FunctionNodeSliceString", {"String": num, "Position": 1, "Length": 3}).outputs[0])
    c.out("reverse", c.node("FunctionNodeReverseString", {"String": text}).outputs[0])
    c.out("reverse_num", c.node("FunctionNodeReverseString", {"String": num}).outputs[0])
    for case in ("Uppercase", "Lowercase"):
        c.out("case_" + case, c.node("FunctionNodeSetStringCase", {"String": text, "Case": case}).outputs[0])
    for i, (src, sr) in enumerate(((num, c.string("1")), (num, c.string("-")), (text, c.string("l")), (c.string("abcabcab"), c.string("ab")), (c.string("aaaa"), c.string("aa")), (text, c.string("")), (c.string(""), c.string("a")), (text, c.string("zz")))):
        for mode in ("From Start", "From End"):
            f = c.node("FunctionNodeFindInString", {"String": src, "Search": sr, "Mode": mode})
            tag = "find%d_%s" % (i, mode[5:].lower())
            c.out(tag + "_first", f.outputs["First Found"])
            c.out(tag + "_count", f.outputs["Count"])
    for i, (src, key) in enumerate(((num, c.string("-")), (num, c.string("0")), (c.string("hello"), c.string("he")), (c.string("hello"), c.string("lo")), (c.string("hello"), c.string("")), (c.string("Hello"), c.string("he")), (text, c.string("✓")))):
        for op in ("Starts With", "Ends With", "Contains"):
            c.out("match%d_%s" % (i, op[:3].lower()), c.node("FunctionNodeMatchString", {"String": src, "Operation": op, "Key": key}).outputs[0])
    for i, (src, find, rep) in enumerate(((num, "0", "zero"), (c.string("aaaa"), "aa", "b"), (text, "", "-"), (text, "l", "LL"), (c.string("abcabc"), "bc", ""))):
        c.out("replace%d" % i, c.node("FunctionNodeReplaceString", {"String": src, "Find": c.string(find), "Replace": c.string(rep)}).outputs[0])
    for i, (src, chars, ws, st, en) in enumerate((("  xyhix \t\n", "", True, True, True), ("xxhixyx", "xy", False, True, True), ("xxhixyx", "xy", False, True, False), (" x hi x ", "x", True, False, True), ("  hi  ", "", False, True, True), (" \r\v\fa\u00a0", "", True, True, True), ("\u3000b\u2003", "", True, True, True), ("ééhéé", "é", False, True, True))):
        c.out("trim%d" % i, c.node("FunctionNodeTrimString", {"String": c.string(src), "Characters": c.string(chars), "Whitespace": ws, "Start": st, "End": en}).outputs[0])
    c.out("trim_num", c.node("FunctionNodeTrimString", {"String": num, "Characters": c.string("-0"), "Whitespace": False}).outputs[0])
    sc = c.n("FunctionNodeInputSpecialCharacters")
    c.out("line_break", sc.outputs[0])
    c.out("tab", sc.outputs[1])
    c.done()


def split_join():
    c = Case("SplitJoin")
    num = c.v2s(c.math("MULTIPLY", c.f0, 1000.0), 3)
    idx = c.imath("MODULO", c.imath("ABSOLUTE", c.i0, None), 6)
    for i, (src, sep) in enumerate((("a,b,,c,", ","), ("abc", ""), ("a--b--c", "--"), ("", ","), ("héllo", "l"), (TEXT, " "))):
        sp = c.node("FunctionNodeSplitString", {"String": c.string(src), "Separator": c.string(sep)})
        ll = c.n("GeometryNodeListLength", data_type="STRING")
        c.link(sp.outputs[0], ll.inputs[0])
        c.out("split%d_len" % i, ll.outputs[0])
        g = c.n("GeometryNodeListGetItem", socket_type="STRING")
        c.link(sp.outputs[0], g.inputs[0])
        c.link(idx, g.inputs[1])
        c.out("split%d_item" % i, g.outputs[0])
    j = c.n("GeometryNodeStringJoin")
    j.inputs["Delimiter"].default_value = ", "
    for v in (c.string("a"), num, c.string("ü")):
        c.link(v, j.inputs["Strings"])
    c.out("join", j.outputs[0])
    j2 = c.n("GeometryNodeStringJoin")
    c.link(c.v2s(c.f0, 1), j2.inputs["Delimiter"])
    for v in ("x", "y"):
        c.link(c.string(v), j2.inputs["Strings"])
    c.out("join_field_delim", j2.outputs[0])
    c.out("join_empty", c.n("GeometryNodeStringJoin").outputs[0])
    for i, (flt, tags) in enumerate((("a", "a"), ("a", "b,a"), ("a", "b"), ("a, b", "b"), (" a ,b", "x,a"), ("a", "A"), ("a,,b", "x,"), ("", "x"), ("x", ""), (",", "y,"), ("a b", "a b"), ("a b", "a,b"), ("a", " a"))):
        sp = c.node("FunctionNodeSplitString", {"String": c.string(tags), "Separator": c.string(",")})
        c.out("tag%d" % i, c.node("GeometryNodeTagFilter", {"Tag Filter": c.string(flt), "Tags": sp.outputs[0]}).outputs[0])
    c.out("tag_single", c.node("GeometryNodeTagFilter", {"Tag Filter": c.string("a"), "Tags": c.string("a")}).outputs[0])
    c.out("tag_single_empty", c.node("GeometryNodeTagFilter", {"Tag Filter": c.string(""), "Tags": c.string("a")}).outputs[0])
    c.done()


value_to_string()
string_to_value()
format_string()
string_ops()
split_join()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "string_b52.blend"), compress=True)
gnlib.record(os.path.join(OUT, "string_b52.json"))

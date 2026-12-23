# Builds testdata/geom/sel_b52.blend, objects whose Geometry Nodes modifiers delete and separate parts of the test mesh and of point clouds, and set, replace and select its materials; and sel_b52.json, the whole geometry set Blender evaluates for each, with the mesh's material slots.
#
#   timeout 300 Blender -b --factory-startup --python make_sel_fixtures.py -- <testdata dir>/geom
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(47)
MATS = {n: bpy.data.materials.new(n) for n in ("A", "B", "C")}
row = [0]


class Case:
    """An object on the test mesh, with point attribute f, edge attribute e, face attribute k and corner attribute c, material slots mats and material indices 0, 1, 2 in turn, whose tree's geometry output is what the nodes added make of it."""

    def __init__(self, name, mats=("A", "B")):
        me = gnlib.test_mesh(name)
        gnlib.set_attribute(me, "f", "FLOAT", "POINT", [vals.one("FLOAT") for _ in me.vertices])
        gnlib.set_attribute(me, "e", "INT", "EDGE", [vals.one("INT") for _ in me.edges])
        gnlib.set_attribute(me, "k", "INT", "FACE", [vals.one("INT") for _ in me.polygons])
        gnlib.set_attribute(me, "c", "FLOAT_VECTOR", "CORNER", [vals.one("FLOAT_VECTOR") for _ in me.loops])
        gnlib.set_attribute(me, "material_index", "INT", "FACE", [i % 3 for i in range(len(me.polygons))])
        for m in mats:
            me.materials.append(MATS[m] if m else None)
        self.ob = gnlib.add_object(name, me, (row[0] * 6, 0, 0))
        row[0] += 1
        self.t = gnlib.Tree(name)
        self.geo = self.t.gin.outputs[0]

    def n(self, idname, **props):
        return self.t.node(idname, **props)

    def link(self, a, b):
        return self.t.link(a, b)

    def put(self, sock, v):
        if isinstance(v, bpy.types.NodeSocket):
            self.link(v, sock)
        elif v is not None:
            sock.default_value = v

    def pick(self, mod, below):
        """A selection of the elements whose index times 7 modulo mod is below below."""
        mul = self.n("FunctionNodeIntegerMath", operation="MULTIPLY")
        self.link(self.n("GeometryNodeInputIndex").outputs[0], mul.inputs[0])
        mul.inputs[1].default_value = 7
        m = self.n("FunctionNodeIntegerMath", operation="MODULO")
        self.link(mul.outputs[0], m.inputs[0])
        m.inputs[1].default_value = mod
        cmp = self.n("FunctionNodeCompare", data_type="INT", operation="LESS_THAN")
        self.link(m.outputs[0], cmp.inputs[0])
        cmp.inputs[1].default_value = below
        return cmp.outputs[0]

    def geometry(self, idname, inputs=None, **props):
        nd = self.n(idname, **props)
        self.link(self.geo, nd.inputs[0])
        for k, v in (inputs or {}).items():
            self.put(nd.inputs[k], v)
        self.geo = nd.outputs[0]
        return nd

    def out(self, name, sock, domain):
        self.t.output(name, sock, "NodeSocketBool", domain)

    def done(self):
        self.link(self.geo, self.t.gout.inputs[0])
        self.t.attach(self.ob)


def points(c, count=6):
    pts = c.n("GeometryNodePoints")
    pts.inputs["Count"].default_value = count
    c.link(c.n("GeometryNodeInputIndex").outputs[0], pts.inputs["Position"])
    st = c.n("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="POINT")
    c.link(pts.outputs[0], st.inputs[0])
    st.inputs["Name"].default_value = "f"
    c.link(c.n("GeometryNodeInputIndex").outputs[0], st.inputs["Value"])
    return st.outputs[0]


def deletes():
    for domain, mode in (("POINT", "ALL"), ("EDGE", "ALL"), ("FACE", "ALL"), ("POINT", "EDGE_FACE"), ("EDGE", "EDGE_FACE"), ("FACE", "EDGE_FACE"), ("POINT", "ONLY_FACE"), ("EDGE", "ONLY_FACE"), ("FACE", "ONLY_FACE")):
        c = Case("Delete%s%s" % (domain.title(), "" if mode == "ALL" else mode.title().replace("_", "")))
        j = c.n("GeometryNodeJoinGeometry")
        c.link(c.geo, j.inputs[0])
        c.link(points(c), j.inputs[0])
        c.geo = j.outputs[0]
        c.geometry("GeometryNodeDeleteGeometry", {"Selection": c.pick(5, 2)}, domain=domain, mode=mode)
        c.done()
    c = Case("DeleteAll")
    c.geometry("GeometryNodeDeleteGeometry", {"Selection": True}, domain="FACE")
    c.done()
    c = Case("DeleteNone")
    c.geometry("GeometryNodeDeleteGeometry", {"Selection": False}, domain="POINT")
    c.done()
    for domain in ("POINT", "FACE"):
        c = Case("Separate" + domain.title())
        j = c.n("GeometryNodeJoinGeometry")
        c.link(c.geo, j.inputs[0])
        c.link(points(c), j.inputs[0])
        sep = c.n("GeometryNodeSeparateGeometry", domain=domain)
        c.link(j.outputs[0], sep.inputs[0])
        c.link(c.pick(3, 1), sep.inputs["Selection"])
        tr = c.n("GeometryNodeTransform")
        c.link(sep.outputs["Inverted"], tr.inputs[0])
        tr.inputs["Translation"].default_value = (0, 0, 2)
        out = c.n("GeometryNodeJoinGeometry")
        c.link(sep.outputs["Selection"], out.inputs[0])
        c.link(tr.outputs[0], out.inputs[0])
        c.geo = out.outputs[0]
        c.done()


def materials():
    c = Case("SetMaterial")
    c.geometry("GeometryNodeSetMaterial", {"Selection": c.pick(4, 2), "Material": MATS["C"]})
    c.geometry("GeometryNodeSetMaterial", {"Selection": c.pick(8, 1), "Material": MATS["B"]})
    c.geometry("GeometryNodeSetMaterial", {"Selection": c.pick(8, 1)}).inputs["Material"].default_value = None
    sel = c.n("GeometryNodeMaterialSelection")
    sel.inputs["Material"].default_value = MATS["C"]
    c.out("is_c", sel.outputs[0], "FACE")
    c.done()

    c = Case("SetMaterialEmpty", ())
    c.geometry("GeometryNodeSetMaterial", {"Selection": c.pick(3, 1), "Material": MATS["A"]})
    c.done()

    c = Case("SetMaterialAll", ())
    c.geometry("GeometryNodeSetMaterial", {"Material": MATS["B"]})
    c.done()

    c = Case("SetMaterialAllSlots")
    c.geometry("GeometryNodeSetMaterial", {"Material": MATS["C"]})
    c.done()

    c = Case("SetMaterialAllField")
    c.geometry("GeometryNodeSetMaterial", {"Selection": c.pick(1, 1), "Material": MATS["C"]})
    c.done()

    c = Case("ReplaceMaterial", ("A", None, "B", "A"))
    c.geometry("GeometryNodeReplaceMaterial", {"Old": MATS["A"], "New": MATS["C"]})
    c.geometry("GeometryNodeReplaceMaterial", {"New": MATS["B"]})
    c.done()

    c = Case("MaterialSelection", ("A", "B", None))
    im = c.n("GeometryNodeInputMaterial")
    im.material = MATS["B"]
    for name, m, domain in (("sel_a", MATS["A"], "FACE"), ("sel_b", im.outputs[0], "POINT"), ("sel_b_edge", im.outputs[0], "EDGE"), ("sel_none", None, "FACE"), ("sel_c", MATS["C"], "CORNER")):
        sel = c.n("GeometryNodeMaterialSelection")
        c.put(sel.inputs["Material"], m)
        c.out(name, sel.outputs[0], domain)
    c.done()

    c = Case("MaterialSelectionShort")
    for name, m in (("sel_a", MATS["A"]), ("sel_none", None)):
        sel = c.n("GeometryNodeMaterialSelection")
        c.put(sel.inputs["Material"], m)
        c.out(name, sel.outputs[0], "FACE")
    c.done()


deletes()
materials()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "sel_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "sel_b52.json"))

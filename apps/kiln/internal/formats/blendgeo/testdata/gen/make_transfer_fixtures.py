# Builds testdata/geom/transfer_b52.blend, objects whose Geometry Nodes modifiers copy attributes from one geometry to another by Transfer Attributes, by exact and wildcard names, excluded names and ID fields, onto meshes, point clouds, curves and instances; and transfer_b52.json, the whole geometry set Blender evaluates for each, each joined with a point cloud of one point whose attribute names holds bit k for each name NAMES[k] transferred and count the number transferred, since Blender's order of the names is not that of their attributes.
#
#   timeout 300 Blender -b --factory-startup --python make_transfer_fixtures.py -- <testdata dir>/geom
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(41)
row = [0]
NAMES = ["position", "sharp_face", "pa", "ea", "fk", "cc", "id", "radius", "pc", "tilt", "ia"]


def source_mesh(name):
    """The test mesh with point attribute pa, edge attribute ea, face attribute fk and corner attribute cc."""
    me = gnlib.test_mesh(name)
    gnlib.set_attribute(me, "pa", "FLOAT", "POINT", [vals.one("FLOAT") for _ in me.vertices])
    gnlib.set_attribute(me, "ea", "FLOAT", "EDGE", [vals.one("FLOAT") for _ in me.edges])
    gnlib.set_attribute(me, "fk", "INT", "FACE", [vals.one("INT") for _ in me.polygons])
    gnlib.set_attribute(me, "cc", "FLOAT_VECTOR", "CORNER", [vals.one("FLOAT_VECTOR") for _ in me.loops])
    return me


class Case:
    """An object on the test mesh, the target, whose tree transfers attributes onto it from the attributed test mesh, moved, read through Object Info."""

    def __init__(self, name):
        self.ob = gnlib.add_object(name, gnlib.test_mesh(name + "Target"), (row[0] * 6, 0, 0))
        src = gnlib.add_object(name + "Source", source_mesh(name + "Source"), (row[0] * 6, 10, 0))
        row[0] += 1
        self.t = gnlib.Tree(name)
        self.target = self.t.gin.outputs[0]
        oi = self.n("GeometryNodeObjectInfo")
        oi.inputs["Object"].default_value = src
        sp = self.n("GeometryNodeSetPosition")
        self.link(oi.outputs["Geometry"], sp.inputs["Geometry"])
        sp.inputs["Offset"].default_value = (0, 0, 0.5)
        self.source = sp.outputs[0]

    def n(self, idname, **props):
        return self.t.node(idname, **props)

    def link(self, a, b):
        return self.t.link(a, b)

    def idx(self):
        return self.n("GeometryNodeInputIndex").outputs[0]

    def imath(self, op, a, b):
        m = self.n("FunctionNodeIntegerMath", operation=op)
        for s, v in zip(m.inputs, (a, b)):
            if isinstance(v, bpy.types.NodeSocket):
                self.link(v, s)
            else:
                s.default_value = v
        return m.outputs[0]

    def store(self, geo, name, dt, domain, value):
        s = self.n("GeometryNodeStoreNamedAttribute", data_type=dt, domain=domain)
        s.inputs["Name"].default_value = name
        self.link(geo, s.inputs[0])
        if isinstance(value, bpy.types.NodeSocket):
            self.link(value, s.inputs["Value"])
        else:
            s.inputs["Value"].default_value = value
        return s.outputs[0]

    def transfer(self, names, mode="Exact", exclude=False, ids=None):
        """Transfer Attributes from the source onto the target by names, joined by commas, with ids, (input, socket) pairs; the result joined with a point that holds the names it transferred as bits and their count."""
        tr = self.n("GeometryNodeTransferAttributes")
        self.link(self.target, tr.inputs["Target"])
        self.link(self.source, tr.inputs["Source"])
        tr.inputs["Pattern Mode"].default_value = mode
        tr.inputs["Exclude Names"].default_value = exclude
        sp = self.n("FunctionNodeSplitString")
        sp.inputs["String"].default_value = ",".join(names)
        sp.inputs["Separator"].default_value = ","
        self.link(sp.outputs[0], tr.inputs["Attribute Names"])
        for k, s in ids or ():
            self.link(s, tr.inputs[k])
        mask = None
        for k in range(8):
            gi = self.n("GeometryNodeListGetItem", socket_type="STRING")
            self.link(tr.outputs["Transferred Names"], gi.inputs[0])
            gi.inputs["Index"].default_value = k
            for j, nm in enumerate(NAMES):
                eq = self.n("FunctionNodeCompare", data_type="STRING", operation="EQUAL")
                self.link(gi.outputs[0], eq.inputs["A"])
                eq.inputs["B"].default_value = nm
                sw = self.n("GeometryNodeSwitch", input_type="INT")
                self.link(eq.outputs[0], sw.inputs["Switch"])
                sw.inputs["False"].default_value = 0
                sw.inputs["True"].default_value = 1 << j
                mask = sw.outputs[0] if mask is None else self.imath("ADD", mask, sw.outputs[0])
        ll = self.n("GeometryNodeListLength", data_type="STRING")
        self.link(tr.outputs["Transferred Names"], ll.inputs[0])
        pt = self.n("GeometryNodePoints")
        pt.inputs["Count"].default_value = 1
        info = self.store(self.store(pt.outputs[0], "names", "INT", "POINT", mask), "count", "INT", "POINT", ll.outputs[0])
        j = self.n("GeometryNodeJoinGeometry")
        self.link(info, j.inputs[0])
        self.link(tr.outputs["Target"], j.inputs[0])
        geo = j.outputs[0]
        self.target = geo

    def done(self):
        self.link(self.target, self.t.gout.inputs[0])
        self.t.attach(self.ob)


def cases():
    c = Case("TransferExact")
    c.transfer(["pa", "fk", "nope", "pa"])
    c.done()

    c = Case("TransferWildcard")
    c.transfer(["p*", "*c", "*a*"], mode="Wildcard")
    c.done()

    c = Case("TransferExclude")
    c.transfer(["fk"], exclude=True)
    c.done()

    c = Case("TransferExactStar")
    c.transfer(["p*"], mode="Exact")
    c.done()

    # Source points shifted by one, duplicate source edge IDs, and target faces in reverse order.
    c = Case("TransferIDs")
    ids = [("Source Point ID", c.imath("ADD", c.idx(), 1)), ("Source Edge ID", c.imath("DIVIDE_FLOOR", c.idx(), 2)), ("Target Face ID", c.imath("SUBTRACT", 7, c.idx())), ("Source Corner ID", c.imath("MULTIPLY", c.idx(), 2))]
    c.transfer(["pa", "ea", "fk", "cc"], ids=ids)
    c.done()

    # The target's own pa, an integer on faces, kept where no source point matches.
    c = Case("TransferExisting")
    c.target = c.store(c.target, "pa", "INT", "FACE", 7)
    c.transfer(["pa"], ids=[("Source Point ID", c.imath("ADD", c.idx(), 3))])
    c.done()

    # A mesh and a point cloud onto a mesh, a point cloud and curves, which the source lacks.
    c = Case("TransferMixed")
    pts = c.n("GeometryNodePoints")
    pts.inputs["Count"].default_value = 4
    cloud = c.store(pts.outputs[0], "pc", "FLOAT", "POINT", c.imath("MULTIPLY", c.idx(), 3))
    cloud = c.store(cloud, "radius", "FLOAT", "POINT", 0.25)
    js = c.n("GeometryNodeJoinGeometry")
    c.link(cloud, js.inputs[0])
    c.link(c.source, js.inputs[0])
    c.source = js.outputs[0]
    tp = c.n("GeometryNodePoints")
    tp.inputs["Count"].default_value = 6
    line = c.n("GeometryNodeCurvePrimitiveLine")
    jt = c.n("GeometryNodeJoinGeometry")
    c.link(line.outputs[0], jt.inputs[0])
    c.link(tp.outputs[0], jt.inputs[0])
    c.link(c.target, jt.inputs[0])
    c.target = jt.outputs[0]
    c.transfer(["pa", "pc", "radius"])
    c.done()

    # Curves and instances onto curves and instances made from the target.
    c = Case("TransferCurvesInstances")
    def parts(geo, k):
        mc = c.n("GeometryNodeMeshToCurve")
        c.link(geo, mc.inputs[0])
        cv = c.store(mc.outputs[0], "tilt", "FLOAT", "POINT", c.imath("MULTIPLY", c.idx(), k))
        iop = c.n("GeometryNodeInstanceOnPoints")
        c.link(geo, iop.inputs["Points"])
        c.link(c.n("GeometryNodeMeshCone").outputs[0], iop.inputs["Instance"])
        ins = c.store(iop.outputs[0], "ia", "INT", "INSTANCE", c.imath("MULTIPLY", c.idx(), k))
        j = c.n("GeometryNodeJoinGeometry")
        c.link(ins, j.inputs[0])
        c.link(cv, j.inputs[0])
        return j.outputs[0]
    c.source = parts(c.source, 5)
    c.target = parts(c.target, 0)
    c.transfer(["tilt", "ia", "pa"], ids=[("Target Instance ID", c.imath("SUBTRACT", 16, c.idx()))])
    c.done()


cases()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "transfer_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "transfer_b52.json"))

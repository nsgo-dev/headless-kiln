# Builds testdata/geom/rep_b52.blend, objects whose Geometry Nodes modifiers run repeat zones, nested, with fields, groups, unlinked items and no iterations, and read the Instance Reference input; and rep_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_rep_fixtures.py -- <testdata dir>/geom
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
row = [0]
SOCK = {"VECTOR": "NodeSocketVector", "VALUE": "NodeSocketFloat", "INT": "NodeSocketInt"}


class Case:
    """An object on the test mesh, whose tree's geometry output is what the nodes added make of it."""

    def __init__(self, name):
        me = gnlib.test_mesh(name)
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

    def idx(self):
        return self.n("GeometryNodeInputIndex").outputs[0]

    def math(self, op, a, b):
        m = self.n("ShaderNodeMath", operation=op)
        self.put(m.inputs[0], a)
        self.put(m.inputs[1], b)
        return m.outputs[0]

    def vec(self, x, y, z):
        xyz = self.n("ShaderNodeCombineXYZ")
        for s, v in zip(xyz.inputs, (x, y, z)):
            self.put(s, v)
        return xyz.outputs[0]

    def zone(self, iterations, items=()):
        """A repeat zone with the Geometry item and items, (type, name) pairs, run iterations times; returns its input and output nodes."""
        ri, ro = self.n("GeometryNodeRepeatInput"), self.n("GeometryNodeRepeatOutput")
        ri.pair_with_output(ro)
        for t, name in items:
            ro.repeat_items.new(t, name)
        self.put(ri.inputs["Iterations"], iterations)
        return ri, ro

    def out(self, name, sock, domain="POINT"):
        self.t.output(name, sock, SOCK[sock.type], domain)

    def done(self):
        self.link(self.geo, self.t.gout.inputs[0])
        self.t.attach(self.ob)


def offset(c, geo, sel, by):
    sp = c.n("GeometryNodeSetPosition")
    c.link(geo, sp.inputs["Geometry"])
    c.put(sp.inputs["Selection"], sel)
    c.put(sp.inputs["Offset"], by)
    return sp.outputs[0]


def every(c, it, mod):
    """A selection of the elements whose index modulo mod is the iteration it modulo mod."""
    a = c.n("FunctionNodeIntegerMath", operation="MODULO")
    c.link(c.idx(), a.inputs[0])
    a.inputs[1].default_value = mod
    b = c.n("FunctionNodeIntegerMath", operation="MODULO")
    c.link(it, b.inputs[0])
    b.inputs[1].default_value = mod
    eq = c.n("FunctionNodeCompare", data_type="INT", operation="EQUAL")
    c.link(a.outputs[0], eq.inputs[0])
    c.link(b.outputs[0], eq.inputs[1])
    return eq.outputs[0]


def repeats():
    c = Case("RepeatMove")
    ri, ro = c.zone(4, [("FLOAT", "acc")])
    c.link(c.geo, ri.inputs["Geometry"])
    ri.inputs["acc"].default_value = 0.5
    it = ri.outputs["Iteration"]
    step = c.math("MULTIPLY", c.math("ADD", it, 1), 0.1)
    c.link(offset(c, ri.outputs["Geometry"], every(c, it, 3), c.vec(0, step, step)), ro.inputs["Geometry"])
    c.link(c.math("ADD", ri.outputs["acc"], c.math("MULTIPLY", it, it)), ro.inputs["acc"])
    c.geo = ro.outputs["Geometry"]
    c.out("acc", ro.outputs["acc"])
    c.done()

    c = Case("RepeatField")
    ri, ro = c.zone(3, [("FLOAT", "v"), ("VECTOR", "p")])
    c.link(c.geo, ri.inputs["Geometry"])
    sep = c.n("ShaderNodeSeparateXYZ")
    c.link(c.n("GeometryNodeInputPosition").outputs[0], sep.inputs[0])
    c.link(sep.outputs[0], ri.inputs["v"])
    c.link(c.n("GeometryNodeInputNormal").outputs[0], ri.inputs["p"])
    c.link(ri.outputs["Geometry"], ro.inputs["Geometry"])
    c.link(c.math("ADD", c.math("MULTIPLY", ri.outputs["v"], 1.5), c.idx()), ro.inputs["v"])
    vm = c.n("ShaderNodeVectorMath", operation="ADD")
    c.link(ri.outputs["p"], vm.inputs[0])
    c.link(c.vec(ri.outputs["Iteration"], 0, 1), vm.inputs[1])
    c.link(vm.outputs[0], ro.inputs["p"])
    c.geo = ro.outputs["Geometry"]
    c.out("v", ro.outputs["v"])
    c.out("p", ro.outputs["p"], "FACE")
    c.done()

    for name, n in (("RepeatZero", 0), ("RepeatNegative", -2)):
        c = Case(name)
        ri, ro = c.zone(n, [("INT", "k")])
        c.link(c.geo, ri.inputs["Geometry"])
        ri.inputs["k"].default_value = 7
        c.link(offset(c, ri.outputs["Geometry"], True, (0, 0, 1)), ro.inputs["Geometry"])
        c.link(c.math("ADD", ri.outputs["k"], 1), ro.inputs["k"])
        c.geo = ro.outputs["Geometry"]
        c.out("k", ro.outputs["k"])
        c.done()

    c = Case("RepeatUnlinked")
    ri, ro = c.zone(2, [("FLOAT", "u"), ("INT", "k")])
    c.link(c.geo, ri.inputs["Geometry"])
    ri.inputs["u"].default_value = 7
    ro.inputs["u"].default_value = 2.5
    c.link(ri.outputs["Geometry"], ro.inputs["Geometry"])
    c.link(ri.outputs["Iteration"], ro.inputs["k"])
    c.geo = ro.outputs["Geometry"]
    c.out("u", ro.outputs["u"])
    c.out("k", ro.outputs["k"])
    c.done()

    c = Case("RepeatNested")
    ri, ro = c.zone(3, [("INT", "count")])
    c.link(c.geo, ri.inputs["Geometry"])
    ii, io = c.zone(2, [("INT", "count")])
    c.link(ri.outputs["Geometry"], ii.inputs["Geometry"])
    c.link(ri.outputs["count"], ii.inputs["count"])
    outer, inner = ri.outputs["Iteration"], ii.outputs["Iteration"]
    by = c.vec(c.math("MULTIPLY", outer, 0.1), c.math("MULTIPLY", inner, 0.2), 0.05)
    c.link(offset(c, ii.outputs["Geometry"], every(c, c.math("ADD", outer, inner), 2), by), io.inputs["Geometry"])
    c.link(c.math("ADD", ii.outputs["count"], c.math("ADD", c.math("MULTIPLY", outer, 10), inner)), io.inputs["count"])
    c.link(io.outputs["Geometry"], ro.inputs["Geometry"])
    c.link(io.outputs["count"], ro.inputs["count"])
    c.geo = ro.outputs["Geometry"]
    c.out("count", ro.outputs["count"])
    c.done()

    c = Case("RepeatGroup")
    g = bpy.data.node_groups.new("RepeatStep", "GeometryNodeTree")
    g.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
    g.interface.new_socket("Step", in_out="INPUT", socket_type="NodeSocketInt")
    g.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
    gi, go = g.nodes.new("NodeGroupInput"), g.nodes.new("NodeGroupOutput")
    tr = g.nodes.new("GeometryNodeTransform")
    g.links.new(gi.outputs["Geometry"], tr.inputs["Geometry"])
    xyz = g.nodes.new("ShaderNodeCombineXYZ")
    g.links.new(gi.outputs["Step"], xyz.inputs[2])
    g.links.new(xyz.outputs[0], tr.inputs["Translation"])
    tr.inputs["Scale"].default_value = (0.5, 0.5, 0.5)
    j = g.nodes.new("GeometryNodeJoinGeometry")
    g.links.new(tr.outputs[0], j.inputs[0])
    g.links.new(gi.outputs["Geometry"], j.inputs[0])
    g.links.new(j.outputs[0], go.inputs["Geometry"])
    ri, ro = c.zone(2)
    c.link(c.geo, ri.inputs["Geometry"])
    gn = c.n("GeometryNodeGroup")
    gn.node_tree = g
    c.link(ri.outputs["Geometry"], gn.inputs["Geometry"])
    c.link(c.math("ADD", ri.outputs["Iteration"], 1), gn.inputs["Step"])
    c.link(gn.outputs["Geometry"], ro.inputs["Geometry"])
    c.geo = ro.outputs["Geometry"]
    c.done()


def references():
    c = Case("InstanceReference")
    grid = c.n("GeometryNodeMeshGrid")
    grid.inputs["Vertices X"].default_value, grid.inputs["Vertices Y"].default_value = 3, 2
    g2i = c.n("GeometryNodeGeometryToInstance")
    c.link(c.n("GeometryNodeMeshCone").outputs[0], g2i.inputs[0])
    c.link(c.n("GeometryNodeMeshCube").outputs[0], g2i.inputs[0])
    c.link(c.n("GeometryNodeMeshLine").outputs[0], g2i.inputs[0])
    iop = c.n("GeometryNodeInstanceOnPoints")
    c.link(grid.outputs[0], iop.inputs["Points"])
    c.link(g2i.outputs[0], iop.inputs["Instance"])
    iop.inputs["Pick Instance"].default_value = True
    m = c.n("FunctionNodeIntegerMath", operation="MULTIPLY")
    c.link(c.idx(), m.inputs[0])
    m.inputs[1].default_value = 2
    c.link(m.outputs[0], iop.inputs["Instance Index"])
    j = c.n("GeometryNodeJoinGeometry")
    c.link(c.geo, j.inputs[0])
    c.link(iop.outputs[0], j.inputs[0])
    c.geo = j.outputs[0]
    ref = c.n("GeometryNodeInputInstanceReference").outputs[0]
    c.out("ref", ref, "INSTANCE")
    c.out("ref_point", ref, "POINT")
    c.done()


repeats()
references()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "rep_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "rep_b52.json"))

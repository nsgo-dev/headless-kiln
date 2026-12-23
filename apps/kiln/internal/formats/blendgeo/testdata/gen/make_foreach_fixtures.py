# Builds testdata/geom/foreach_b52.blend, objects whose Geometry Nodes modifiers run For Each Geometry Element zones over each domain of meshes, point clouds, curves and instances, with selections, input, main and generated items and the attributes the generated geometry takes from its element; and foreach_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_foreach_fixtures.py -- <testdata dir>/geom
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
vals = gnlib.Values(29)
row = [0]
SOCK = {"VECTOR": "NodeSocketVector", "VALUE": "NodeSocketFloat", "INT": "NodeSocketInt"}


def mesh(name):
    """The test mesh with point attribute pa, edge attribute ea, face attribute fk and corner attribute cc."""
    me = gnlib.test_mesh(name)
    gnlib.set_attribute(me, "pa", "FLOAT", "POINT", [vals.one("FLOAT") for _ in me.vertices])
    gnlib.set_attribute(me, "ea", "FLOAT", "EDGE", [vals.one("FLOAT") for _ in me.edges])
    gnlib.set_attribute(me, "fk", "INT", "FACE", [vals.one("INT") for _ in me.polygons])
    gnlib.set_attribute(me, "cc", "FLOAT_VECTOR", "CORNER", [vals.one("FLOAT_VECTOR") for _ in me.loops])
    return me


class Case:
    """An object on the attributed test mesh, whose tree's geometry output is what the nodes added make of it."""

    def __init__(self, name):
        self.ob = gnlib.add_object(name, mesh(name), (row[0] * 6, 0, 0))
        row[0] += 1
        self.t = gnlib.Tree(name)
        self.geo = self.t.gin.outputs[0]

    def n(self, idname, **props):
        return self.t.node(idname, **props)

    def link(self, a, b):
        return self.t.link(a, b)

    def math(self, op, a, b):
        m = self.n("ShaderNodeMath", operation=op)
        for s, v in zip(m.inputs, (a, b)):
            if isinstance(v, bpy.types.NodeSocket):
                self.link(v, s)
            else:
                s.default_value = v
        return m.outputs[0]

    def zone(self, domain, inputs=(), mains=(), gens=()):
        """A For Each Geometry Element zone over domain with input, main and generated items, (type, name) pairs or (type, name, domain) for generated ones; returns its input and output nodes."""
        fi, fo = self.n("GeometryNodeForeachGeometryElementInput"), self.n("GeometryNodeForeachGeometryElementOutput")
        fi.pair_with_output(fo)
        fo.domain = domain
        for t, name in inputs:
            fo.input_items.new(t, name)
        for t, name in mains:
            fo.main_items.new(t, name)
        for g in gens:
            item = fo.generation_items.new(g[0], g[1])
            if len(g) > 2:
                item.domain = g[2]
        self.link(self.geo, fi.inputs["Geometry"])
        return fi, fo

    def x(self):
        sep = self.n("ShaderNodeSeparateXYZ")
        self.link(self.n("GeometryNodeInputPosition").outputs[0], sep.inputs[0])
        return sep.outputs[0]

    def lift(self, geo, by):
        """geo moved up by by."""
        tr = self.n("GeometryNodeTransform")
        self.link(geo, tr.inputs[0])
        xyz = self.n("ShaderNodeCombineXYZ")
        self.link(by, xyz.inputs[2])
        self.link(xyz.outputs[0], tr.inputs["Translation"])
        return tr.outputs[0]

    def out(self, name, sock, domain="POINT"):
        self.t.output(name, sock, SOCK[sock.type], domain)

    def done(self):
        self.link(self.geo, self.t.gout.inputs[0])
        self.t.attach(self.ob)


def main_case(name, domain, prep=None, sel=None):
    """Main items over domain: Main is ten times the input item, the element's x position, plus the index; the main geometry is the output, with Main stored as m on domain."""
    c = Case(name)
    if prep:
        c.geo = prep(c)
    fi, fo = c.zone(domain, inputs=[("FLOAT", "Val")], mains=[("FLOAT", "Main")])
    c.link(c.x(), fi.inputs["Val"])
    if sel is not None:
        c.link(sel(c), fi.inputs["Selection"])
    c.link(c.math("ADD", c.math("MULTIPLY", fi.outputs["Val"], 10), fi.outputs["Index"]), fo.inputs["Main"])
    c.geo = fo.outputs["Geometry"]
    c.out("m", fo.outputs["Main"], domain)
    c.done()


def gen_case(name, domain, prep=None, sel=None, fresh=False, realize=False):
    """Generated items over domain: each element, or with fresh a two-point line, moved up by its index, with Gen, a hundred times the index, on its points and a second geometry, a cube, with Side, the index plus a half, on its faces; the joined generated geometry, realized with realize, and cubes are the output."""
    c = Case(name)
    if prep:
        c.geo = prep(c)
    fi, fo = c.zone(domain, gens=[("FLOAT", "Gen"), ("GEOMETRY", "Cubes"), ("FLOAT", "Side", "FACE")])
    if sel is not None:
        c.link(sel(c), fi.inputs["Selection"])
    if fresh:
        line = c.n("GeometryNodeMeshLine")
        line.inputs["Count"].default_value = 2
        src = line.outputs[0]
    else:
        src = fi.outputs["Element"]
    c.link(c.lift(src, fi.outputs["Index"]), fo.inputs["Generation_0"])
    c.link(c.math("MULTIPLY", fi.outputs["Index"], 100), fo.inputs["Gen"])
    cube = c.n("GeometryNodeMeshCube")
    cube.inputs["Size"].default_value = (0.2, 0.2, 0.2)
    c.link(c.lift(cube.outputs[0], c.math("MULTIPLY", fi.outputs["Index"], -1)), fo.inputs["Cubes"])
    c.link(c.math("ADD", fi.outputs["Index"], 0.5), fo.inputs["Side"])
    gen = fo.outputs["Generation_0"]
    if realize:
        ri = c.n("GeometryNodeRealizeInstances")
        c.link(gen, ri.inputs[0])
        gen = ri.outputs[0]
    st = c.n("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="POINT")
    st.inputs["Name"].default_value = "g"
    c.link(gen, st.inputs[0])
    c.link(fo.outputs["Gen"], st.inputs["Value"])
    sd = c.n("GeometryNodeStoreNamedAttribute", data_type="FLOAT", domain="FACE")
    sd.inputs["Name"].default_value = "side"
    c.link(fo.outputs["Cubes"], sd.inputs[0])
    c.link(fo.outputs["Side"], sd.inputs["Value"])
    j = c.n("GeometryNodeJoinGeometry")
    c.link(sd.outputs[0], j.inputs[0])
    c.link(st.outputs[0], j.inputs[0])
    c.geo = j.outputs[0]
    c.done()


def odd(c):
    """The elements of odd index."""
    m = c.n("FunctionNodeIntegerMath", operation="MODULO")
    c.link(c.n("GeometryNodeInputIndex").outputs[0], m.inputs[0])
    m.inputs[1].default_value = 2
    return m.outputs[0]


def points(c):
    """The mesh's vertices as a point cloud."""
    mp = c.n("GeometryNodeMeshToPoints")
    c.link(c.geo, mp.inputs[0])
    return mp.outputs[0]


def curves(c):
    """The mesh's edges as curves."""
    mc = c.n("GeometryNodeMeshToCurve")
    c.link(c.geo, mc.inputs[0])
    return mc.outputs[0]


def instances(c):
    """A cone instanced on each of the first five vertices of the mesh."""
    iop = c.n("GeometryNodeInstanceOnPoints")
    c.link(c.geo, iop.inputs["Points"])
    lt = c.n("FunctionNodeCompare", data_type="INT", operation="LESS_THAN")
    c.link(c.n("GeometryNodeInputIndex").outputs[0], lt.inputs[0])
    lt.inputs[1].default_value = 5
    c.link(lt.outputs[0], iop.inputs["Selection"])
    cone = c.n("GeometryNodeMeshCone")
    cone.inputs["Vertices"].default_value = 4
    c.link(cone.outputs[0], iop.inputs["Instance"])
    return iop.outputs[0]


def mixed(c):
    """The mesh joined with its vertices as a point cloud."""
    j = c.n("GeometryNodeJoinGeometry")
    c.link(points(c), j.inputs[0])
    c.link(c.geo, j.inputs[0])
    return j.outputs[0]


def cases():
    for d in ("POINT", "EDGE", "FACE", "CORNER"):
        main_case("Main" + d.title(), d)
    main_case("MainOdd", "FACE", sel=odd)
    main_case("MainCloud", "POINT", prep=points)
    main_case("MainCurve", "CURVE", prep=curves)
    main_case("MainInstance", "INSTANCE", prep=instances)
    main_case("MainMixed", "POINT", prep=mixed)
    for d in ("POINT", "EDGE", "FACE"):
        gen_case("Gen" + d.title(), d)
        gen_case("Fresh" + d.title(), d, fresh=True)
    gen_case("FreshCorner", "CORNER", fresh=True)
    gen_case("GenOdd", "FACE", sel=odd)
    gen_case("GenCloud", "POINT", prep=points)
    gen_case("GenCurve", "CURVE", prep=curves)
    gen_case("GenCurvePoint", "POINT", prep=curves)
    gen_case("GenInstance", "INSTANCE", prep=instances, realize=True)
    gen_case("GenMixed", "POINT", prep=mixed)


cases()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "foreach_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "foreach_b52.json"))

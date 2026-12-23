# Builds testdata/mesh/sample_b52.blend, objects whose Geometry Nodes modifiers sample the test mesh of object Target from their own vertices: Geometry Proximity, Sample Nearest, Sample Nearest Surface, Raycast and Sample UV Surface; and sample_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_sample_fixtures.py -- <testdata dir>/mesh
import os
import random
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
rng = random.Random(54)
row = [0]
SOCK = {"VALUE": "NodeSocketFloat", "INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VECTOR": "NodeSocketVector"}


def target():
    """The test mesh with float attributes on its points (pf), corners (cf) and faces (ff), a vector on its points (pv) and UV map uv, its positions' x and y quartered."""
    me = gnlib.test_mesh("Target")
    gnlib.set_attribute(me, "pf", "FLOAT", "POINT", [float(i * i % 7) for i in range(len(me.vertices))])
    gnlib.set_attribute(me, "cf", "FLOAT", "CORNER", [float(i % 5) for i in range(len(me.loops))])
    gnlib.set_attribute(me, "ff", "FLOAT", "FACE", [float(i * 3 % 8) for i in range(len(me.polygons))])
    gnlib.set_attribute(me, "pv", "FLOAT_VECTOR", "POINT", [(i, -i, i * 0.5) for i in range(len(me.vertices))])
    uv = me.uv_layers.new(name="uv")
    for lp in me.loops:
        co = me.vertices[lp.vertex_index].co
        uv.data[lp.index].uv = (co.x * 0.25, co.y * 0.25)
    return gnlib.add_object("Target", me, (0, 0, 0))


TARGET = target()


def samples(name, pts):
    """A mesh of loose vertices at pts."""
    me = bpy.data.meshes.new(name)
    me.from_pydata(pts, [], [])
    me.update()
    return me


def jittered(z):
    """Points over the grid of quads, one near the middle of each cell of a finer grid, at height z above the surface."""
    out = []
    for j in range(4):
        for i in range(6):
            x, y = 0.125 + 0.25 * i + rng.uniform(-0.07, 0.07), 0.125 + 0.25 * j + rng.uniform(-0.07, 0.07)
            out.append((x, y, 0.4 * x * y + z + rng.uniform(-0.05, 0.05)))
    return out


# Points above the quads, below them, and a few off to the side and over the other faces.
POINTS = jittered(0.3) + jittered(-0.25) + [(-0.4, 0.3, 0.2), (2.2, 0.9, 0.6), (1.7, 0.2, 0.5), (2.6, 2.0, 0.4), (3.3, 3.4, 1.2), (0.7, -0.5, -0.1)]


class Case:
    """An object of loose vertices at POINTS whose tree samples Target, read through an Object Info node, and stores what it samples on them."""

    def __init__(self, name):
        self.ob = gnlib.add_object(name, samples(name, POINTS), (0, 0, 0))
        row[0] += 1
        self.t = gnlib.Tree(name)
        oi = self.n("GeometryNodeObjectInfo")
        oi.inputs["Object"].default_value = TARGET
        self.target = oi.outputs["Geometry"]

    def n(self, idname, inputs=None, **props):
        nd = self.t.node(idname, **props)
        for k, v in (inputs or {}).items():
            if isinstance(v, bpy.types.NodeSocket):
                self.t.link(v, nd.inputs[k])
            elif v is not None:
                nd.inputs[k].default_value = v
        return nd

    def attr(self, name, dtype="FLOAT"):
        a = self.n("GeometryNodeInputNamedAttribute", data_type=dtype)
        a.inputs["Name"].default_value = name
        return a.outputs[0]

    def mod(self, m):
        idx = self.n("GeometryNodeInputIndex").outputs[0]
        return self.n("FunctionNodeIntegerMath", {0: idx, 1: m}, operation="MODULO").outputs[0]

    def sample(self, idname, inputs=None, **props):
        nd = self.n(idname, inputs, **props)
        self.t.link(self.target, nd.inputs[0])
        return nd

    def out(self, name, sock):
        self.t.output(name, sock, SOCK[sock.type], "POINT")

    def done(self):
        self.t.attach(self.ob)


def proximity():
    c = Case("Proximity")
    for te in ("POINTS", "EDGES", "FACES"):
        nd = c.sample("GeometryNodeProximity", target_element=te)
        c.out("%s_pos" % te.lower(), nd.outputs[0])
        c.out("%s_dist" % te.lower(), nd.outputs[1])
        nd = c.sample("GeometryNodeProximity", {"Group ID": c.mod(3), "Sample Group ID": c.mod(4)}, target_element=te)
        c.out("%s_group_pos" % te.lower(), nd.outputs[0])
        c.out("%s_group_dist" % te.lower(), nd.outputs[1])
        c.out("%s_group_valid" % te.lower(), nd.outputs[2])
    c.done()


def nearest():
    c = Case("Nearest")
    # Blender picks among equally near elements in no documented order, so the edges are sampled a little off the points, one of which is otherwise nearest to the corner of the grid of quads and so to four edges at once.
    pos = c.n("GeometryNodeInputPosition").outputs[0]
    off = c.n("ShaderNodeVectorMath", {0: pos, 1: (-0.04, -0.04, 0)}, operation="ADD").outputs[0]
    for d in ("POINT", "EDGE", "FACE", "CORNER"):
        c.out(d.lower(), c.sample("GeometryNodeSampleNearest", {"Sample Position": off} if d == "EDGE" else None, domain=d).outputs[0])
    c.done()


def nearest_surface():
    c = Case("NearestSurface")
    for name, dt, sock in (("pf", "FLOAT", "FLOAT"), ("cf", "FLOAT", "FLOAT"), ("ff", "FLOAT", "FLOAT"), ("pv", "FLOAT_VECTOR", "FLOAT_VECTOR")):
        nd = c.sample("GeometryNodeSampleNearestSurface", {"Value": c.attr(name, dt)}, data_type=sock)
        c.out(name, nd.outputs[0])
    nd = c.sample("GeometryNodeSampleNearestSurface", {"Value": c.attr("pf"), "Group ID": c.mod(3), "Sample Group ID": c.mod(4)}, data_type="FLOAT")
    c.out("pf_group", nd.outputs[0])
    c.out("pf_group_valid", nd.outputs[1])
    c.done()


def raycast():
    c = Case("Raycast")
    for interp in ("Interpolated", "Nearest"):
        for name, dt in (("pf", "FLOAT"), ("cf", "FLOAT"), ("ff", "FLOAT"), ("pv", "FLOAT_VECTOR")):
            nd = c.sample("GeometryNodeRaycast", {"Attribute": c.attr(name, dt), "Interpolation": interp}, data_type=dt)
            c.out("%s_%s" % (name, interp[0].lower()), nd.outputs[4])
    nd = c.sample("GeometryNodeRaycast", {"Attribute": c.attr("pf"), "Ray Direction": (0.3, -0.2, -1.0), "Ray Length": 0.6})
    for k, o in enumerate(("hit", "position", "normal", "distance", "pf_tilted")):
        c.out(o, nd.outputs[k])
    c.done()


def uv_surface():
    c = Case("UVSurface")
    pos = c.n("GeometryNodeInputPosition").outputs[0]
    uv = c.n("ShaderNodeVectorMath", {0: pos, 1: (0.25, 0.25, 0)}, operation="MULTIPLY").outputs[0]
    for name, dt in (("pf", "FLOAT"), ("cf", "FLOAT"), ("ff", "FLOAT"), ("pv", "FLOAT_VECTOR")):
        nd = c.sample("GeometryNodeSampleUVSurface", {"Value": c.attr(name, dt), "Source UV Map": c.attr("uv", "FLOAT_VECTOR"), "Sample UV": uv}, data_type=dt)
        c.out(name, nd.outputs[0])
        c.out(name + "_valid", nd.outputs[1])
    c.done()


proximity()
nearest()
nearest_surface()
raycast()
uv_surface()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "sample_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "sample_b52.json"))

# Builds testdata/nonfinite_b52.blend, objects whose Geometry Nodes modifiers make infinite and not-a-number values, nonfinite_b52.json, what they evaluate to as Blender's Python gives it, null for such a value, and nonfinite_b52.glb, Blender's glTF export of Stored with Attributes on, which writes 0 for them there; for a mesh with modifiers it writes them as they are, which is not valid glTF:
#
#   Points  five points, one at an infinite place, with such values in their radius, heat and tint
#   Curves  three curves of three points, a point of the second at an infinite place, with one in heat
#   Mesh    a plane with such values in _heat, its UV map and its colour attribute
#   Stored  a plane without modifiers whose own _heat attribute holds them
#
#   timeout 120 Blender -b --factory-startup --disable-autoexec --python make_nonfinite_fixtures.py -- <testdata dir>
import bpy
import json
import math
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

OUT = sys.argv[sys.argv.index("--") + 1 :][0]

bpy.ops.wm.read_factory_settings(use_empty=True)
bpy.context.preferences.filepaths.save_version = 0
sc = bpy.context.scene


class Tree:
    """A Geometry Nodes modifier on object o, its geometry passed from node to node by then."""

    def __init__(self, o):
        nt = bpy.data.node_groups.new(o.name, "GeometryNodeTree")
        for io in ("INPUT", "OUTPUT"):
            nt.interface.new_socket("Geometry", in_out=io, socket_type="NodeSocketGeometry")
        self.nt = nt
        self.geo = nt.nodes.new("NodeGroupInput").outputs[0]
        self.index = nt.nodes.new("GeometryNodeInputIndex").outputs[0]
        self.inf = self.math("EXPONENT", 1000.0)
        self.nan = self.math("SUBTRACT", self.inf, self.inf)
        o.modifiers.new("Nodes", "NODES").node_group = nt

    def put(self, socket, v):
        if isinstance(v, bpy.types.NodeSocket):
            self.nt.links.new(v, socket)
        else:
            socket.default_value = v

    def math(self, op, *args):
        n = self.nt.nodes.new("ShaderNodeMath")
        n.operation = op
        for i, a in enumerate(args):
            self.put(n.inputs[i], a)
        return n.outputs[0]

    def at(self, i):
        """Whether the element's index is i."""
        n = self.nt.nodes.new("FunctionNodeCompare")
        n.data_type, n.operation = "INT", "EQUAL"
        self.put(next(s for s in n.inputs if s.enabled and s.name == "A"), self.index)
        self.put(next(s for s in n.inputs if s.enabled and s.name == "B"), i)
        return n.outputs[0]

    def value(self, step, bad):
        """step times the index, or bad's value at the indices it names."""
        v = self.math("MULTIPLY", self.index, step)
        for i, x in bad.items():
            n = self.nt.nodes.new("GeometryNodeSwitch")
            n.input_type = "FLOAT"
            self.put(n.inputs["Switch"], self.at(i))
            self.put(n.inputs["False"], v)
            self.put(n.inputs["True"], x)
            v = n.outputs[0]
        return v

    def xyz(self, x, y=0.0, z=0.0):
        n = self.nt.nodes.new("ShaderNodeCombineXYZ")
        for i, a in enumerate((x, y, z)):
            self.put(n.inputs[i], a)
        return n.outputs[0]

    def color(self, r, g=0.5, b=0.25):
        n = self.nt.nodes.new("FunctionNodeCombineColor")
        for i, a in enumerate((r, g, b)):
            self.put(n.inputs[i], a)
        return n.outputs[0]

    def then(self, kind, **inputs):
        n = self.nt.nodes.new(kind)
        self.nt.links.new(self.geo, n.inputs[0])
        for k, v in inputs.items():
            self.put(n.inputs[k], v)
        self.geo = n.outputs[0]
        return n

    def store(self, name, kind, value, domain="POINT"):
        n = self.nt.nodes.new("GeometryNodeStoreNamedAttribute")
        n.data_type, n.domain = kind, domain
        self.nt.links.new(self.geo, n.inputs["Geometry"])
        n.inputs["Name"].default_value = name
        self.put(next(s for s in n.inputs if s.enabled and s.name == "Value"), value)
        self.geo = n.outputs[0]

    def done(self):
        self.nt.links.new(self.geo, self.nt.nodes.new("NodeGroupOutput").inputs[0])


def place(name, data, x):
    o = bpy.data.objects.new(name, data)
    o.location.x = x
    sc.collection.objects.link(o)
    return o


me = bpy.data.meshes.new("Points")
me.from_pydata([(i, 0.5 * i, 0) for i in range(5)], [], [])
t = Tree(place("Points", me, 0))
t.then("GeometryNodeMeshToPoints", Radius=t.value(0.1, {3: t.nan}))
t.then("GeometryNodeSetPosition", Selection=t.at(1), Offset=t.xyz(0.0, 0.0, t.inf))
t.store("heat", "FLOAT", t.value(0.5, {2: t.inf, 4: t.math("MULTIPLY", t.inf, -1.0)}))
t.store("tint", "FLOAT_COLOR", t.color(t.value(0.2, {0: t.nan})))
t.done()

cu = bpy.data.hair_curves.new("Curves")
cu.add_curves([3, 3, 3])
cu.attributes["position"].data.foreach_set("vector", [c for i in range(9) for c in (i % 3, i // 3, 0.1 * i)])
cu.set_types(type="POLY")
t = Tree(place("Curves", cu, 6))
t.then("GeometryNodeSetPosition", Selection=t.at(4), Offset=t.xyz(t.nan))
t.store("heat", "FLOAT", t.value(0.5, {7: t.inf}))
t.done()


def plane(name):
    me = bpy.data.meshes.new(name)
    me.from_pydata([(0, 0, 0), (1, 0, 0), (1, 1, 0), (0, 1, 0)], [], [(0, 1, 2, 3)])
    return me


me = plane("Stored")
me.attributes.new("_heat", "FLOAT", "POINT").data.foreach_set("value", [1, 2, math.inf, math.nan])
place("Stored", me, 18)

me = plane("Mesh")
me.uv_layers.new(name="UVMap")
me.color_attributes.new("Paint", "FLOAT_COLOR", "CORNER")
t = Tree(place("Mesh", me, 12))
t.store("_heat", "FLOAT", t.value(0.5, {2: t.inf, 3: t.nan}))
t.store("UVMap", "FLOAT2", t.xyz(t.value(0.25, {1: t.nan}), 0.5), "CORNER")
t.store("Paint", "FLOAT_COLOR", t.color(t.value(0.2, {2: t.inf})), "CORNER")
t.done()


def rows(a, key):
    """The values of attribute a, each a list, null for one that is not finite."""
    out = []
    for d in a.data:
        v = getattr(d, key)
        out.append([x if math.isfinite(x) else None for x in (v if hasattr(v, "__len__") else [v])])
    return out


dg = bpy.context.evaluated_depsgraph_get()
rec = {}
for name, part in (("Points", "pointcloud"), ("Curves", "curves"), ("Mesh", "mesh")):
    # The set owns the geometry, so it is kept while the geometry is read.
    geometry = bpy.data.objects[name].evaluated_get(dg).evaluated_geometry()
    g = getattr(geometry, part)
    rec[name] = {}
    for a, key in (("position", "vector"), ("radius", "value"), ("heat", "value"), ("tint", "color"), ("_heat", "value"), ("UVMap", "vector"), ("Paint", "color")):
        if a in g.attributes:
            rec[name][a] = rows(g.attributes[a], key)

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "nonfinite_b52.blend"), compress=True)
with open(os.path.join(OUT, "nonfinite_b52.json"), "w") as fp:
    json.dump(rec, fp)
for name in rec:
    bpy.data.objects.remove(bpy.data.objects[name])
bpy.ops.export_scene.gltf(filepath=os.path.join(OUT, "nonfinite_b52.glb"), export_format="GLB", export_attributes=True)

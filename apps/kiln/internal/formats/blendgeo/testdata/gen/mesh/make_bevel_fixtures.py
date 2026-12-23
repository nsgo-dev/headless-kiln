# Builds testdata/mesh/bevel_b52.blend, objects whose Geometry Nodes modifiers bevel a box's edges with Mesh Bevel, all of them or one, with one or more segments, other shapes, a width per edge and per side, storing its four selection outputs; and bevel_b52.json, the whole geometry set Blender evaluates for each, but for the objects named Unsupported, which kiln reports.
#
#   timeout 300 Blender -b --factory-startup --python make_bevel_fixtures.py -- <testdata dir>/mesh
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
gnlib.reset()
row = [0]


def box_mesh(name):
    """A box from -1 to 1 without attributes, so that only the bevel's own outputs are compared."""
    me = bpy.data.meshes.new(name)
    verts = [(x, y, z) for z in (-1, 1) for y in (-1, 1) for x in (-1, 1)]
    faces = [(0, 2, 3, 1), (4, 5, 7, 6), (0, 1, 5, 4), (2, 6, 7, 3), (0, 4, 6, 2), (1, 3, 7, 5)]
    me.from_pydata(verts, [], faces)
    me.update()
    return me


class Case:
    """An object on the box whose tree bevels it with Mesh Bevel, its inputs set from inputs (a socket links, a value sets), and stores the node's selection outputs as attributes."""

    def __init__(self, name, inputs=None, edge=None):
        me = box_mesh(name)
        self.ob = gnlib.add_object(name, me, (row[0] * 4, 0, 0))
        row[0] += 1
        self.t = gnlib.Tree(name)
        b = self.t.node("GeometryNodeMeshBevel")
        self.t.link(self.t.gin.outputs[0], b.inputs["Mesh"])
        if edge is not None:
            idx = self.t.node("GeometryNodeInputIndex")
            eq = self.t.node("FunctionNodeCompare", data_type="INT", operation="EQUAL")
            self.t.link(idx.outputs[0], eq.inputs[0])
            eq.inputs[1].default_value = edge
            self.t.link(eq.outputs[0], b.inputs["Selection"])
        for k, v in (inputs or {}).items():
            if callable(v):
                self.t.link(v(self), b.inputs[k])
            else:
                b.inputs[k].default_value = v
        self.t.link(b.outputs["Mesh"], self.t.gout.inputs[0])
        for out, dom in (("Vertex Face", "FACE"), ("Edge Face", "FACE"), ("Outer Edge", "EDGE"), ("Mid Edge", "EDGE")):
            self.t.output(out.replace(" ", "_"), b.outputs[out], "NodeSocketBool", dom)
        self.t.attach(self.ob)


def per_edge(c):
    """0.05 plus 0.01 for each edge index, a different width for each edge."""
    idx = c.t.node("GeometryNodeInputIndex")
    m = c.t.node("ShaderNodeMath", operation="MULTIPLY_ADD")
    c.t.link(idx.outputs[0], m.inputs[0])
    m.inputs[1].default_value = 0.01
    m.inputs[2].default_value = 0.05
    return m.outputs[0]


SIDES = {"Start Left Offset": 0.1, "Start Right Offset": 0.2, "End Left Offset": 0.3, "End Right Offset": 0.4}


def cases():
    Case("BevelAll1")
    Case("BevelAll2", {"Segments": 2, "Start Left Offset": 0.15, "Start Right Offset": 0.15, "End Left Offset": 0.15, "End Right Offset": 0.15})
    Case("BevelOne3", {"Segments": 3}, edge=0)
    Case("BevelOne4", {"Segments": 4, "Shape": 0.7}, edge=5)
    Case("BevelSides1", SIDES, edge=0)
    Case("BevelSides2", {"Segments": 2, **SIDES}, edge=3)
    Case("BevelPerEdge", {k: per_edge for k in SIDES})
    Case("BevelShape2", {"Segments": 2, "Shape": 0.8})
    Case("UnsupportedVertices", {"Affect Kind": "Vertices"})
    Case("UnsupportedMiter", {"Miter": True})


cases()
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "bevel_b52.blend"), compress=True)
path = os.path.join(OUT, "bevel_b52.json")
gnlib.record_geometry(path)
import json  # noqa: E402

with open(path) as f:
    data = json.load(f)
data["objects"] = {k: v for k, v in data["objects"].items() if not k.startswith("Unsupported")}
with open(path, "w") as f:
    json.dump(data, f, indent=0, sort_keys=True)

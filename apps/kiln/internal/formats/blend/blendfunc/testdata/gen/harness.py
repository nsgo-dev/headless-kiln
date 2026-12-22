"""Shared harness for the blendfunc golden generators.

Each suite script evaluates Blender nodes through geometry nodes on a point cloud whose positions and named point attributes hold the inputs, stores every output as a named point attribute and writes ../<suite>.json: base64 little-endian float32 arrays, so values round-trip exactly.

Run a suite from apps/kiln/internal/formats/blend/blendfunc:

    timeout 300 /Applications/Blender.app/Contents/MacOS/Blender -b --factory-startup --python testdata/gen/<suite>.py
"""

import base64
import json
import os
import random
import struct

import bpy

N = 256

# Store Named Attribute data types and how many floats each holds.
TYPES = {
    "float": ("FLOAT", 1, "value"),
    "vec3": ("FLOAT_VECTOR", 3, "vector"),
    "color": ("FLOAT_COLOR", 4, "color"),
    "int": ("INT", 1, "value"),
}


def f32(x):
    return struct.unpack("<f", struct.pack("<f", x))[0]


def b64(vals):
    return base64.b64encode(struct.pack("<%df" % len(vals), *vals)).decode()


class Harness:
    def __init__(self, suite, seed=1):
        self.suite = suite
        self.rng = random.Random(seed)
        self.inputs = {}
        self.cases = []
        for ob in list(bpy.data.objects):
            bpy.data.objects.remove(ob)
        me = bpy.data.meshes.new("pts")
        me.vertices.add(N)
        self.ob = bpy.data.objects.new("pts", me)
        bpy.context.scene.collection.objects.link(self.ob)
        self.tree = bpy.data.node_groups.new("eval", "GeometryNodeTree")
        self.tree.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
        self.tree.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
        mod = self.ob.modifiers.new("eval", "NODES")
        mod.node_group = self.tree

    # ---- inputs ----

    def uniform(self, lo, hi, count=N):
        return [f32(self.rng.uniform(lo, hi)) for _ in range(count)]

    def set_input(self, name, kind, values):
        """Sets a point attribute (or the positions for name "position") to a flat list of floats."""
        values = [f32(v) for v in values]
        self.inputs[name] = {"type": kind, "data": b64(values)}
        me = self.ob.data
        if name == "position":
            me.vertices.foreach_set("co", values)
            me.update()
            return
        dtype, width, field = TYPES[kind]
        if name in me.attributes:
            me.attributes.remove(me.attributes[name])
        attr = me.attributes.new(name, dtype, "POINT")
        if kind == "int":
            attr.data.foreach_set(field, [int(v) for v in values])
        else:
            attr.data.foreach_set(field, values)
        me.update()

    # ---- evaluation ----

    def evaluate(self, idname, props=None, inputs=None, outputs=None, setup=None):
        """Builds input attributes -> node -> stored outputs and returns {output name: flat float list}.

        inputs maps a socket identifier to an attribute name ("@name"), "@position" or a constant.
        outputs maps a socket identifier to (stored name, kind).
        setup(node) runs after props are set, for ramps and curves.
        """
        nodes, links = self.tree.nodes, self.tree.links
        nodes.clear()
        gin = nodes.new("NodeGroupInput")
        gout = nodes.new("NodeGroupOutput")
        node = nodes.new(idname)
        for k, v in (props or {}).items():
            setattr(node, k, v)
        if setup:
            setup(node)
        sockets_in = {s.identifier: s for s in node.inputs}
        for ident, src in (inputs or {}).items():
            sock = sockets_in[ident]
            if isinstance(src, str) and src.startswith("@"):
                name = src[1:]
                if name == "position":
                    attr = nodes.new("GeometryNodeInputPosition")
                    links.new(attr.outputs[0], sock)
                    continue
                kind = self.inputs[name]["type"]
                attr = nodes.new("GeometryNodeInputNamedAttribute")
                attr.data_type = TYPES[kind][0]
                attr.inputs["Name"].default_value = name
                links.new(attr.outputs["Attribute"], sock)
            else:
                sock.default_value = src
        geo = gin.outputs[0]
        sockets_out = {s.identifier: s for s in node.outputs}
        for ident, (name, kind) in (outputs or {}).items():
            store = nodes.new("GeometryNodeStoreNamedAttribute")
            store.data_type = TYPES[kind][0]
            store.domain = "POINT"
            store.inputs["Name"].default_value = name
            links.new(geo, store.inputs["Geometry"])
            value_in = [s for s in store.inputs if s.name == "Value" and s.enabled][0]
            links.new(sockets_out[ident], value_in)
            geo = store.outputs["Geometry"]
        links.new(geo, gout.inputs[0])
        self.ob.update_tag()
        dg = bpy.context.evaluated_depsgraph_get()
        dg.update()
        me = self.ob.evaluated_get(dg).data
        result = {}
        for ident, (name, kind) in (outputs or {}).items():
            dtype, width, field = TYPES[kind]
            vals = [0.0] * (N * width)
            me.attributes[name].data.foreach_get(field, vals)
            result[name] = vals
        return result

    def case(self, name, params, out):
        """Records a case: params is any JSON object, out maps output names to flat float lists."""
        self.cases.append({"name": name, "params": params, "out": {k: b64(v) for k, v in out.items()}})

    def write(self):
        path = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), self.suite + ".json")
        doc = {"blender": bpy.app.version_string, "n": N, "inputs": self.inputs, "cases": self.cases}
        with open(path, "w") as f:
            json.dump(doc, f, separators=(",", ":"))
            f.write("\n")
        print("wrote", path, len(self.cases), "cases")

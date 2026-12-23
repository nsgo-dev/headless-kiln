"""Shared helpers for the geometry node fixture generators.

Each generator builds objects whose Geometry Nodes modifier evaluates a small node tree on a test mesh and stores the results as the modifier's output attributes, saves the .blend file, and writes what Blender evaluates for every object as JSON: each output attribute's domain, data type and values, base64 little-endian float32 for float types, int32 for integer types and uint8 for booleans, so values round-trip exactly.
"""

import base64
import json
import os
import random
import struct
import sys

import bmesh
import bpy

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.join(os.path.abspath(__file__).rsplit("/internal/", 1)[0], "internal/formats/blend/testdata/gen"))
import blendscrub  # noqa: E402

# Rewrites the local paths Blender stores in every file saved from here on.
blendscrub.install()

# The socket idname of each field type, and the attribute data type Blender stores it as.
SOCKETS = {
    "FLOAT": "NodeSocketFloat",
    "INT": "NodeSocketInt",
    "BOOLEAN": "NodeSocketBool",
    "FLOAT_VECTOR": "NodeSocketVector",
    "FLOAT_COLOR": "NodeSocketColor",
    "QUATERNION": "NodeSocketRotation",
    "FLOAT4X4": "NodeSocketMatrix",
}
DOMAINS = ["POINT", "EDGE", "FACE", "CORNER"]


def reset():
    bpy.ops.wm.read_factory_settings(use_empty=True)
    bpy.context.preferences.filepaths.save_version = 0


def test_mesh(name):
    """A mesh of quads, a triangle, a pentagon, a loose edge and a loose vertex, so every domain interpolation has an irregular case."""
    me = bpy.data.meshes.new(name)
    verts = [(x * 0.5, y * 0.5, 0.1 * x * y) for y in range(3) for x in range(4)]
    verts += [(2.0, 0.5, 0.2), (2.5, 1.5, 0.0), (3.0, 3.0, 0.0), (3.5, 3.0, 0.3), (4.0, 4.0, 1.0)]
    faces = [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (4, 5, 9, 8), (5, 6, 10, 9), (6, 7, 11, 10), (3, 12, 7), (7, 12, 13, 11, 14)]
    edges = [(14, 15)]
    me.from_pydata(verts, edges, faces)
    me.update()
    return me


def add_object(name, me, loc=(0, 0, 0)):
    ob = bpy.data.objects.new(name, me)
    ob.location = loc
    bpy.context.scene.collection.objects.link(ob)
    return ob


def f32(x):
    return struct.unpack("<f", struct.pack("<f", x))[0]


class Values:
    """Seeded random attribute values of every type."""

    def __init__(self, seed):
        self.rng = random.Random(seed)

    def one(self, dtype):
        r = self.rng
        if dtype == "FLOAT":
            return f32(r.uniform(-2, 2))
        if dtype == "INT":
            return r.randint(-50, 50)
        if dtype == "BOOLEAN":
            return r.random() < 0.5
        if dtype == "FLOAT_VECTOR":
            return tuple(f32(r.uniform(-2, 2)) for _ in range(3))
        if dtype == "FLOAT_COLOR":
            return tuple(f32(r.uniform(0, 1)) for _ in range(4))
        if dtype == "QUATERNION":
            q = [r.gauss(0, 1) for _ in range(4)]
            n = sum(x * x for x in q) ** 0.5
            return tuple(f32(x / n) for x in q)
        if dtype == "FLOAT4X4":
            import mathutils
            m = mathutils.Matrix.LocRotScale(
                mathutils.Vector([r.uniform(-2, 2) for _ in range(3)]),
                mathutils.Euler([r.uniform(-3, 3) for _ in range(3)]),
                mathutils.Vector([r.uniform(0.5, 2) for _ in range(3)]),
            )
            return tuple(f32(m[row][col]) for col in range(4) for row in range(4))
        raise ValueError(dtype)


def grid_mesh(name, n=8):
    """An n by n grid of points, each with its own height, to evaluate fields on."""
    me = bpy.data.meshes.new(name)
    verts = [(x * 0.37 - 1.3, y * 0.41 - 1.4, 0.13 * ((x * 7 + y * 3) % 5) - 0.3) for y in range(n) for x in range(n)]
    faces = [(y * n + x, y * n + x + 1, (y + 1) * n + x + 1, (y + 1) * n + x) for y in range(n - 1) for x in range(n - 1)]
    me.from_pydata(verts, [], faces)
    me.update()
    return me


def set_attribute(me, name, dtype, domain, values):
    a = me.attributes.new(name, dtype, domain)
    field = {"FLOAT": "value", "INT": "value", "BOOLEAN": "value", "FLOAT_VECTOR": "vector", "FLOAT_COLOR": "color", "QUATERNION": "value", "FLOAT4X4": "value"}[dtype]
    flat = []
    for v in values:
        if isinstance(v, tuple):
            flat.extend(v)
        else:
            flat.append(v)
    a.data.foreach_set(field, flat)
    return a


class Tree:
    """A geometry node tree with a Geometry input and output, whose other outputs the modifier stores as attributes."""

    def __init__(self, name):
        self.t = bpy.data.node_groups.new(name, "GeometryNodeTree")
        self.t.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
        self.t.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
        self.gin = self.node("NodeGroupInput")
        self.gout = self.node("NodeGroupOutput")
        self.link(self.gin.outputs[0], self.gout.inputs[0])
        self.outputs = []

    def node(self, idname, **props):
        n = self.t.nodes.new(idname)
        for k, v in props.items():
            setattr(n, k, v)
        return n

    def link(self, a, b):
        return self.t.links.new(a, b)

    def output(self, name, socket, sock_type, domain="POINT"):
        """Adds a group output of sock_type, stored on domain under attribute name, fed by socket."""
        s = self.t.interface.new_socket(name, in_out="OUTPUT", socket_type=sock_type)
        s.attribute_domain = domain
        self.outputs.append((s.identifier, name))
        self.gout = [n for n in self.t.nodes if n.bl_idname == "NodeGroupOutput"][0]
        if socket is not None:
            self.link(socket, self.gout.inputs[s.identifier])
        return s

    def attach(self, ob):
        md = ob.modifiers.new("GeometryNodes", "NODES")
        md.node_group = self.t
        for ident, name in self.outputs:
            getattr(md.properties.outputs, ident).attribute_name = name
        return md


def b64(fmt, vals):
    return base64.b64encode(struct.pack("<%d%s" % (len(vals), fmt), *vals)).decode()


def read_attribute(a):
    n = len(a.data)
    dt = a.data_type
    if dt in ("FLOAT", "INT", "BOOLEAN", "INT8"):
        field = "value"
        width = 1
    elif dt in ("FLOAT_VECTOR",):
        field, width = "vector", 3
    elif dt in ("FLOAT_COLOR", "BYTE_COLOR"):
        field, width = "color", 4
    elif dt == "QUATERNION":
        field, width = "value", 4
    elif dt == "FLOAT4X4":
        field, width = "value", 16
    elif dt == "FLOAT2":
        field, width = "vector", 2
    elif dt in ("INT32_2D", "INT16_2D"):
        field, width = "value", 2
    else:
        return None
    if dt in ("INT", "INT8", "INT32_2D", "INT16_2D"):
        vals = [0] * (n * width)
        a.data.foreach_get(field, vals)
        data = b64("i", vals)
    elif dt == "BOOLEAN":
        vals = [False] * n
        a.data.foreach_get(field, vals)
        data = b64("B", [1 if v else 0 for v in vals])
    else:
        vals = [0.0] * (n * width)
        a.data.foreach_get(field, vals)
        data = b64("f", vals)
    return {"domain": a.domain, "type": dt, "data": data}


def record(path, names=None):
    """Writes what Blender evaluates for each object with a modifier: its output attributes and its element counts."""
    dg = bpy.context.evaluated_depsgraph_get()
    out = {"version": bpy.app.version_string, "objects": {}}
    for ob in bpy.context.scene.objects:
        if not ob.modifiers or ob.type != "MESH":
            continue
        ev = ob.evaluated_get(dg).data
        rec = {"counts": [len(ev.vertices), len(ev.edges), len(ev.polygons), len(ev.loops)], "attributes": {}}
        for md in ob.modifiers:
            if md.type != "NODES" or not md.node_group:
                continue
            for s in md.node_group.interface.items_tree:
                if getattr(s, "in_out", None) != "OUTPUT" or s.socket_type == "NodeSocketGeometry":
                    continue
                name = getattr(md.properties.outputs, s.identifier).attribute_name
                a = ev.attributes.get(name)
                if a is not None:
                    rec["attributes"][name] = read_attribute(a)
        out["objects"][ob.name] = rec
    with open(path, "w") as f:
        json.dump(out, f, indent=0, sort_keys=True)


def geometry_truth(gs, depth=0):
    """Every component of geometry set gs: a mesh's face offsets, material slots and every attribute, its topology among them, but the selection and UV selection layers; a point cloud's and curves' attributes, with the curves' offsets; and instances' attributes with what each reference places, recorded in turn."""
    out = {"name": gs.name}
    me = gs.mesh
    if me is not None:
        offs = [p.loop_start for p in me.polygons] + [len(me.loops)]
        out["mesh"] = {"counts": [len(me.vertices), len(me.edges), len(me.polygons), len(me.loops)], "face_offsets": b64("i", offs), "attributes": component_attributes(me.attributes), "materials": [m.name if m else None for m in me.materials]}
    if gs.pointcloud is not None:
        out["pointcloud"] = {"attributes": component_attributes(gs.pointcloud.attributes)}
    if gs.curves is not None:
        cv = gs.curves
        offs = [c.first_point_index for c in cv.curves] + [len(cv.points)]
        out["curves"] = {"curve_offsets": b64("i", offs), "attributes": component_attributes(cv.attributes)}
    if gs.volume is not None:
        out["volume"] = {"grids": [{"name": g.name, "type": g.data_type} for g in gs.volume.grids]}
    ip = gs.instances_pointcloud()
    if ip is not None:
        refs = []
        for r in gs.instance_references():
            if isinstance(r, bpy.types.Object):
                refs.append({"object": r.name})
            elif isinstance(r, bpy.types.Collection):
                refs.append({"collection": r.name})
            elif r is None:
                # An empty reference, as String to Curves gives the characters without an outline.
                refs.append({})
            elif depth < 4:
                refs.append({"geometry": geometry_truth(r, depth + 1)})
        out["instances"] = {"attributes": component_attributes(ip.attributes), "references": refs}
    gp = gs.grease_pencil
    if gp is not None:
        out["grease_pencil"] = grease_truth(gp)
    return out


def grease_truth(gp):
    """A Grease Pencil's depth order, materials and layer attributes, and each layer's name, opacity, transform (column by column) and the drawing it shows: its curve offsets and every attribute."""
    layers = []
    for layer in gp.layers:
        rec = {"name": layer.name, "opacity": layer.opacity, "matrix": b64("f", [x for col in layer.matrix_local.col for x in col])}
        frame = layer.current_frame()
        if frame is not None:
            d = frame.drawing
            offs = [o.value for o in d.curve_offsets if o is not None] or [0]
            rec["drawing"] = {"curve_offsets": b64("i", offs), "attributes": component_attributes(d.attributes)}
        layers.append(rec)
    return {"depth_3d": gp.stroke_depth_order == "3D", "materials": [m.name if m else None for m in gp.materials], "attributes": component_attributes(gp.attributes), "layers": layers}


def component_attributes(attrs):
    out = {}
    for a in attrs:
        if a.name.startswith((".select", ".uv_select")):
            continue
        rec = read_attribute(a)
        if rec is not None:
            out[a.name] = rec
    return out


def record_geometry(path, types=("MESH",)):
    """Writes the whole geometry set each object of one of types with a modifier evaluates to: every component with all its attributes."""
    dg = bpy.context.evaluated_depsgraph_get()
    out = {"version": bpy.app.version_string, "objects": {}}
    for ob in bpy.context.scene.objects:
        if not ob.modifiers or ob.type not in types:
            continue
        out["objects"][ob.name] = geometry_truth(ob.evaluated_get(dg).evaluated_geometry())
    with open(path, "w") as f:
        json.dump(out, f, indent=0, sort_keys=True)

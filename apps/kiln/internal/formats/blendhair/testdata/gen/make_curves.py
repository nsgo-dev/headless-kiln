# Builds testdata/curves_b52.blend, Curves objects of every curve type with point and curve attributes, Bézier curves of free, vector and automatic handles and NURBS curves of each order, weight and knot mode but custom, and curves_b52.json, the points Blender evaluates them to as geometry nodes' Curve to Mesh gives them, with the curves' attributes there, so kiln can be held to Blender's:
#
#   timeout 120 Blender -b --factory-startup --python make_curves.py -- <testdata dir>
import bpy
import json
import mathutils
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


def hair(name, counts, positions, loc=(0, 0, 0), rot=(0, 0, 0)):
    c = bpy.data.hair_curves.new(name)
    c.add_curves(counts)
    for p, v in zip(c.points, positions):
        p.position = v
    ob = bpy.data.objects.new(name, c)
    ob.location, ob.rotation_euler = loc, rot
    sc.collection.objects.link(ob)
    return ob, c


def put(c, name, kind, domain, values):
    a = c.attributes.get(name) or c.attributes.new(name, kind, domain)
    key = {"FLOAT_COLOR": "color", "BYTE_COLOR": "color", "FLOAT_VECTOR": "vector", "FLOAT2": "vector"}.get(kind, "value")
    a.data.foreach_set(key, [x for v in values for x in (v if isinstance(v, (tuple, list)) else (v,))])


# Catmull-Rom curves: open ones of four, two, one and five points, a cyclic one, each resolution, and attributes of each kind.
ob, c = hair("Hair", [4, 3, 2, 1, 5], [(0, 0, 0), (0, 0, 1), (0.5, 0, 2), (1, 0, 2.5), (2, 0, 0), (2, 1, 1), (2, 2, 1), (5, 0, 0), (5, 1, 0.3), (7, 7, 7), (-1, 0, 0), (-1.5, 0.5, 0.4), (-2, 0.2, 1.1), (-2.2, -0.4, 1.5), (-3, 0, 2)], loc=(0.5, -1, 0.25), rot=(0.3, 0, 0.6))
N = 15
put(c, "radius", "FLOAT", "POINT", [0.01 * (i + 1) for i in range(N)])
put(c, "resolution", "INT", "CURVE", [4, 12, 3, 7, 5])
put(c, "cyclic", "BOOLEAN", "CURVE", [False, True, False, False, False])
put(c, "w", "FLOAT", "POINT", [0.3 * i * i for i in range(N)])
put(c, "k", "INT", "POINT", [7 * i - 20 for i in range(N)])
put(c, "b", "BOOLEAN", "POINT", [i % 3 == 0 for i in range(N)])
put(c, "col", "FLOAT_COLOR", "POINT", [(i / N, 1 - i / N, 0.5, 1) for i in range(N)])
put(c, "uv", "FLOAT2", "POINT", [(0.1 * i, 1 - 0.05 * i) for i in range(N)])
put(c, "tint", "FLOAT_COLOR", "CURVE", [(0.1, 0.2, 0.3, 1), (0.4, 0.5, 0.6, 1), (0.7, 0.8, 0.9, 1), (0.2, 0.2, 0.2, 1), (1, 0, 0, 1)])
put(c, "id", "INT", "CURVE", [10, 20, 30, 40, 50])
c.materials.append(bpy.data.materials.new("HairMat"))

# Poly curves, one cyclic.
ob, c = hair("Poly", [3, 4], [(0, 0, 0), (1, 0, 0), (1, 1, 0), (0, 2, 0), (1, 2, 0), (1, 3, 1), (0, 3, 1)], loc=(0, 4, 0))
c.set_types(type="POLY")
put(c, "cyclic", "BOOLEAN", "CURVE", [False, True])
put(c, "radius", "FLOAT", "POINT", [0.02] * 7)

# A Catmull-Rom curve between a Bézier and a NURBS one, of the NURBS settings set_types gives.
ob, c = hair("Mixed", [3, 4, 4], [(0, 0, 0), (0, 1, 1), (0, 2, 0), (1, 0, 0), (1, 1, 1), (1, 2, 0), (1, 3, 1), (2, 0, 0), (2, 1, 1), (2, 2, 0), (2, 3, 1)], loc=(0, -4, 0))
c.set_types(type="BEZIER", indices=[0])
c.set_types(type="NURBS", indices=[2])
# set_types stores no handles, and Blender draws a Bézier curve without them at the origin, so the curve is given free ones.
put(c, "handle_left", "FLOAT_VECTOR", "POINT", [tuple(p.position - mathutils.Vector((0, 0.3, 0.1))) for p in c.points])
put(c, "handle_right", "FLOAT_VECTOR", "POINT", [tuple(p.position + mathutils.Vector((0, 0.3, 0.1))) for p in c.points])

# Bézier curves: an open one of free handles with a straight segment between two vector handles, and a cyclic one; NURBS curves: an open one of order 3 and clamped ends with uneven weights, one of order 4 and Bézier knots, a cyclic one of order 2 and one of fewer points than its order.
ob, c = hair("Splines", [4, 3, 5, 7, 4, 2], [(0, 0, 0), (1, 0, 1), (2, 0, 1), (3, 0, 0), (0, 2, 0), (1, 3, 0), (2, 2, 0.5), (0, 5, 0), (1, 6, 1), (2, 5, 0), (3, 6, 1), (4, 5, 0), (0, 8, 0), (1, 9, 0), (2, 8, 1), (3, 9, 0), (4, 8, 1), (5, 9, 0), (6, 8, 1), (0, 11, 0), (1, 12, 0), (2, 11, 1), (1, 10, 0.5), (0, 14, 0), (1, 14, 1)], loc=(8, 0, 0), rot=(0, 0.2, 0))
c.set_types(type="BEZIER", indices=[0, 1])
c.set_types(type="NURBS", indices=[2, 3, 4, 5])
put(c, "radius", "FLOAT", "POINT", [0.02 + 0.01 * i for i in range(25)])
put(c, "resolution", "INT", "CURVE", [5, 3, 4, 3, 6, 4])
put(c, "cyclic", "BOOLEAN", "CURVE", [False, True, False, False, True, False])
put(c, "handle_type_left", "INT8", "POINT", [0, 0, 2, 0] + [1] * 3 + [0] * 18)
put(c, "handle_type_right", "INT8", "POINT", [0, 2, 0, 0] + [1] * 3 + [0] * 18)
put(c, "handle_left", "FLOAT_VECTOR", "POINT", [(-0.5, 0, -0.5), (0.5, 0.5, 1), (1.7, 0, 1), (2.5, -0.5, 0.5)] + [tuple(p.position - mathutils.Vector((0.3, 0.1, 0))) for p in c.points[4:]])
put(c, "handle_right", "FLOAT_VECTOR", "POINT", [(0.4, 0.2, 0.3), (1.3, 0, 1), (2.5, 0.5, 1.2), (3.5, 0, -0.5)] + [tuple(p.position + mathutils.Vector((0.3, 0.1, 0))) for p in c.points[4:]])
put(c, "nurbs_order", "INT8", "CURVE", [4, 4, 3, 4, 2, 4])
put(c, "knots_mode", "INT8", "CURVE", [0, 0, 1, 2, 0, 0])
put(c, "nurbs_weight", "FLOAT", "POINT", [1] * 7 + [1, 2.5, 0.5, 1.5, 1] + [1] * 13)
put(c, "w", "FLOAT", "POINT", [0.1 * i for i in range(25)])

# Curves that store no radius.
hair("Bare", [3], [(0, 0, 0), (0.2, 0.3, 1), (0.1, 0.1, 2)], loc=(4, 4, 0))

# Curves under a geometry nodes modifier, which kiln reads without it.
ob, c = hair("Modified", [2], [(0, 0, 0), (0, 0, 1)], loc=(-4, 4, 0))
ng = bpy.data.node_groups.new("Pass", "GeometryNodeTree")
ng.interface.new_socket("Geometry", in_out="INPUT", socket_type="NodeSocketGeometry")
ng.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
gi, go = ng.nodes.new("NodeGroupInput"), ng.nodes.new("NodeGroupOutput")
ng.links.new(gi.outputs[0], go.inputs[0])
ob.modifiers.new("Pass", "NODES").node_group = ng

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "curves_b52.blend"))

# Read each object's evaluated curves through Curve to Mesh on a mesh object, in the object's own space, with the radius and the curve index stored as attributes first.
probe = bpy.data.objects.new("Probe", bpy.data.meshes.new("Probe"))
sc.collection.objects.link(probe)
ng = bpy.data.node_groups.new("Probe", "GeometryNodeTree")
ng.interface.new_socket("Geometry", in_out="OUTPUT", socket_type="NodeSocketGeometry")
info = ng.nodes.new("GeometryNodeObjectInfo")
rad = ng.nodes.new("GeometryNodeStoreNamedAttribute")
rad.data_type, rad.domain = "FLOAT", "POINT"
rad.inputs["Name"].default_value = "probe_radius"
ng.links.new(info.outputs["Geometry"], rad.inputs["Geometry"])
ng.links.new(ng.nodes.new("GeometryNodeInputRadius").outputs[0], rad.inputs["Value"])
idx = ng.nodes.new("GeometryNodeStoreNamedAttribute")
idx.data_type, idx.domain = "INT", "CURVE"
idx.inputs["Name"].default_value = "probe_curve"
ng.links.new(rad.outputs[0], idx.inputs["Geometry"])
ng.links.new(ng.nodes.new("GeometryNodeInputIndex").outputs[0], idx.inputs["Value"])
tomesh = ng.nodes.new("GeometryNodeCurveToMesh")
ng.links.new(idx.outputs[0], tomesh.inputs["Curve"])
ng.links.new(tomesh.outputs["Mesh"], ng.nodes.new("NodeGroupOutput").inputs[0])
probe.modifiers.new("Probe", "NODES").node_group = ng


def values(a):
    if a.data_type in ("FLOAT_COLOR", "BYTE_COLOR"):
        return [round(x, 6) for d in a.data for x in d.color]
    if a.data_type in ("FLOAT_VECTOR", "FLOAT2"):
        return [round(x, 6) for d in a.data for x in d.vector]
    if a.data_type == "BOOLEAN":
        return [1 if d.value else 0 for d in a.data]
    return [round(d.value, 6) for d in a.data]


rec = {}
for name in ("Hair", "Poly", "Mixed", "Splines", "Bare", "Modified"):
    info.inputs["Object"].default_value = bpy.data.objects[name]
    probe.data.update()
    dg = bpy.context.evaluated_depsgraph_get()
    m = probe.evaluated_get(dg).to_mesh()
    rec[name] = {
        "positions": [round(x, 6) for v in m.vertices for x in v.co],
        "edges": [list(e.vertices) for e in m.edges],
        "attributes": {a.name: values(a) for a in m.attributes if not a.name.startswith(".") and a.name != "position"},
    }
    probe.evaluated_get(dg).to_mesh_clear()

with open(os.path.join(OUT, "curves_b52.json"), "w") as f:
    json.dump(rec, f, separators=(",", ":"))

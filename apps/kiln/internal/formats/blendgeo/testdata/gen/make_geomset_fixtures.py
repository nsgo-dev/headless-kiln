# Builds testdata/context/geomset_b52.blend, a grid whose Geometry Nodes modifier reads what a geometry set holds: Get Geometry Component of each type, removed or kept, from a set of a mesh, a point cloud, curves and instances; Get Attribute Names, filtered or not by data type and domain; and Set and Get Geometry Bundle, through Join Geometry, Transform Geometry and Realize Instances; and geomset_b52.json, the attributes Blender evaluates. A list of names is stored as its length and the hash and length of each name.
#
#   timeout 300 Blender -b --factory-startup --python make_geomset_fixtures.py -- <testdata dir>/context
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT = sys.argv[sys.argv.index("--") + 1]
os.makedirs(OUT, exist_ok=True)
gnlib.reset()

me = gnlib.grid_mesh("Sets")
gnlib.set_attribute(me, "f_face", "FLOAT", "FACE", [0.5 * i for i in range(49)])
gnlib.set_attribute(me, "v_point", "FLOAT_VECTOR", "POINT", [(i, 0, 0) for i in range(64)])
gnlib.set_attribute(me, "i_edge", "INT", "EDGE", list(range(112)))
gnlib.set_attribute(me, "c_corner", "FLOAT_COLOR", "CORNER", [(0, 0, 0, 1)] * 196)
gnlib.set_attribute(me, "b_point", "BOOLEAN", "POINT", [i % 2 == 0 for i in range(64)])
ob = gnlib.add_object("Sets", me)
t = gnlib.Tree("Sets")
SOCKETS = {"INT": "NodeSocketInt", "BOOLEAN": "NodeSocketBool", "VALUE": "NodeSocketFloat", "VECTOR": "NodeSocketVector"}


def n(idname, ins=None, **props):
    nd = t.node(idname, **props)
    for k, v in (ins or {}).items():
        if isinstance(v, bpy.types.NodeSocket):
            t.link(v, nd.inputs[k])
        else:
            nd.inputs[k].default_value = v
    return nd


def out(name, sock):
    t.output(name, sock, SOCKETS[sock.type])


def sizes(name, geo):
    """Stores how many elements each component of geo has."""
    for comp, domains in (("MESH", ("Point Count", "Face Count")), ("POINTCLOUD", ("Point Count",)), ("CURVE", ("Point Count", "Spline Count")), ("INSTANCES", ("Instance Count",))):
        ds = n("GeometryNodeAttributeDomainSize", {"Geometry": geo}, component=comp)
        for d in domains:
            out("%s_%s_%s" % (name, comp.lower(), d.split()[0].lower()), ds.outputs[d])


grid = t.gin.outputs[0]
points = n("GeometryNodePoints", {"Count": 5}).outputs[0]
line = n("GeometryNodeCurvePrimitiveLine").outputs[0]
inst = n("GeometryNodeInstanceOnPoints", {"Points": n("GeometryNodePoints", {"Count": 3}).outputs[0], "Instance": line}).outputs[0]
join = n("GeometryNodeJoinGeometry")
for g in (grid, points, line, inst):
    t.link(g, join.inputs[0])
whole = join.outputs[0]

for kind in ("Mesh", "Point Cloud", "Curve", "Instances", "Volume", "Grease Pencil"):
    for remove in (False, True):
        g = n("GeometryNodeGetGeometryComponent", {"Geometry": whole, "Type": kind, "Remove": remove})
        tag = "%s_%s" % (kind.replace(" ", "").lower(), "remove" if remove else "keep")
        sizes(tag + "_component", g.outputs["Component"])
        sizes(tag + "_rest", g.outputs["Geometry"])
        out(tag + "_exists", g.outputs["Exists"])


def names(tag, geo, data_type=None, domain=None):
    a = n("GeometryNodeGetAttributeNames", {"Geometry": geo})
    if data_type:
        a.inputs["Filter Data Type"].default_value = True
        a.inputs["Data Type"].default_value = data_type
    if domain:
        a.inputs["Filter Domain"].default_value = True
        a.inputs["Domain"].default_value = domain
    ln = n("GeometryNodeListLength", {"List": a.outputs[0]}, data_type="STRING")
    out(tag + "_count", ln.outputs[0])
    for i in range(12):
        item = n("GeometryNodeListGetItem", {"List": a.outputs[0], "Index": i}, socket_type="STRING")
        h = n("FunctionNodeHashValue", {"Value": item.outputs[0]}, data_type="STRING")
        out("%s_%d_hash" % (tag, i), h.outputs[0])
        sl = n("FunctionNodeStringLength", {"String": item.outputs[0]})
        out("%s_%d_len" % (tag, i), sl.outputs[0])


names("names_all", grid)
names("names_float", grid, data_type="Float")
names("names_point", grid, domain="Point")
names("names_vector_point", grid, data_type="Vector", domain="Point")
names("names_whole", whole)
names("names_instance", whole, domain="Instance")

bundle = n("NodeCombineBundle")
bundle.bundle_items.new("FLOAT", "a")
bundle.inputs[0].default_value = 2.5
withb = n("GeometryNodeSetGeometryBundle", {"Geometry": grid, "Bundle": bundle.outputs[0]}).outputs[0]


def read_bundle(tag, geo, remove=False):
    g = n("GeometryNodeGetGeometryBundle", {"Geometry": geo, "Remove": remove})
    item = n("NodeGetBundleItem", {"Bundle": g.outputs["Bundle"], "Path": "a"}, socket_type="FLOAT")
    out(tag + "_a", item.outputs["Item"])
    out(tag + "_exists", item.outputs["Exists"])
    return g.outputs["Geometry"]


rest = read_bundle("bundle_set", withb)
read_bundle("bundle_none", grid)
read_bundle("bundle_after_get", rest)
read_bundle("bundle_after_remove", read_bundle("bundle_remove", withb, remove=True))
j = n("GeometryNodeJoinGeometry")
t.link(points, j.inputs[0])
t.link(withb, j.inputs[0])
read_bundle("bundle_join", j.outputs[0])
read_bundle("bundle_transform", n("GeometryNodeTransform", {"Geometry": withb, "Translation": (1, 2, 3)}).outputs[0])
# Two bundles joined: the second gives a and b, a with another value.
second = n("NodeCombineBundle")
second.bundle_items.new("FLOAT", "a")
second.bundle_items.new("FLOAT", "b")
second.inputs[0].default_value = 7
second.inputs[1].default_value = 9
withb2 = n("GeometryNodeSetGeometryBundle", {"Geometry": points, "Bundle": second.outputs[0]}).outputs[0]
j2 = n("GeometryNodeJoinGeometry")
t.link(withb2, j2.inputs[0])
t.link(withb, j2.inputs[0])
j2b = n("GeometryNodeGetGeometryBundle", {"Geometry": j2.outputs[0]}).outputs["Bundle"]
for path in ("a", "b"):
    item = n("NodeGetBundleItem", {"Bundle": j2b, "Path": path}, socket_type="FLOAT")
    out("bundle_join2_" + path, item.outputs["Item"])
    out("bundle_join2_%s_exists" % path, item.outputs["Exists"])
gi = n("GeometryNodeGeometryToInstance", {"Geometry": withb}).outputs[0]
read_bundle("bundle_instance", gi)
read_bundle("bundle_realize", n("GeometryNodeRealizeInstances", {"Geometry": gi}).outputs[0])
read_bundle("bundle_component", n("GeometryNodeGetGeometryComponent", {"Geometry": withb, "Type": "Mesh"}).outputs["Component"])
t.attach(ob)
bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "geomset_b52.blend"), compress=True)
gnlib.record(os.path.join(OUT, "geomset_b52.json"))

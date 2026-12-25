# Builds testdata/curve/objinfo_b52.blend, a mesh object per kind of object whose Geometry Nodes modifier reads that object with Object Info: curve objects of every spline type that Blender gives as curves and as a mesh, text, surface, metaball, Curves, point cloud and mesh objects, without modifiers and with ones that move their control points, change the curves or make a mesh of them, and objects without geometry; each read in its own space and, _rel, Relative as an instance that is realized. Others read an object as an instance, read a collection of them or themselves, or run Curve to Mesh, Resample Curve and Curve to Points on what Object Info gives. It writes objinfo_b52.json, the whole geometry set Blender evaluates for each.
#
#   timeout 300 Blender -b --factory-startup --python make_objinfo_fixtures.py -- <testdata dir>/curve <directory of the Go .ttf files>
import os
import sys

sys.dont_write_bytecode = True
sys.path.insert(0, os.path.dirname(__file__))
import gnlib  # noqa: E402
import bpy  # noqa: E402

OUT, FONTS = sys.argv[sys.argv.index("--") + 1 :][:2]
gnlib.reset()
D = bpy.data
POINTS = [(0, 0, 0), (1, 0.5, 0.2), (2, -0.5, 0), (2.5, 1, 0.1)]
refs = []


def link(name, data, coll=None):
    ob = D.objects.new(name, data)
    (coll or bpy.context.scene.collection).objects.link(ob)
    return ob


def ref(name, data):
    """An object the probes read, at a transform of its own."""
    ob = link(name, data)
    ob.location, ob.rotation_euler, ob.scale = (len(refs), 2, -1), (0.3, 0.1 * len(refs), -0.2), (1, 1.5, 0.75)
    refs.append(ob)
    return ob


def spline(cu, kind, cyclic=False, **props):
    s = cu.splines.new(kind)
    flat = cu.dimensions == "2D"
    if kind == "BEZIER":
        s.bezier_points.add(len(POINTS) - 1)
        for i, (p, q) in enumerate(zip(s.bezier_points, POINTS)):
            q = (q[0], q[1], 0 if flat else q[2])
            p.co = q
            p.handle_left_type, p.handle_right_type = [("AUTO", "AUTO"), ("VECTOR", "FREE"), ("ALIGNED", "ALIGNED"), ("FREE", "VECTOR")][i]
            if i > 1:
                p.handle_left, p.handle_right = (q[0] - 0.3, q[1] - 0.1, q[2]), (q[0] + 0.4, q[1] + 0.2, q[2])
            p.radius, p.tilt = 1 + i * 0.25, 0.1 * i
    else:
        s.points.add(len(POINTS) - 1)
        for i, (p, q) in enumerate(zip(s.points, POINTS)):
            p.co = (q[0], q[1] + 2, 0 if flat else q[2], 1 + 0.5 * (i == 1))
            p.radius, p.tilt = 1 + i * 0.25, 0.1 * i
    s.use_cyclic_u = cyclic
    s.resolution_u = 5
    for k, v in props.items():
        setattr(s, k, v)
    return s


def curve(name, kinds=("BEZIER",), dim="3D", cyclic=False, **props):
    cu = D.curves.new(name, "CURVE")
    cu.dimensions = dim
    for k in kinds:
        spline(cu, k, cyclic)
    for k, v in props.items():
        setattr(cu, k, v)
    return ref(name, cu)


def modifier(ob, kind, **props):
    md = ob.modifiers.new(kind.title(), kind)
    for k, v in props.items():
        setattr(md, k, v)
    return md


def group(name, build):
    """A node group whose geometry output is what build makes of its geometry input."""
    t = gnlib.Tree(name)
    t.link(build(t, t.gin.outputs[0]), t.gout.inputs[0])
    return t.t


def node(t, g, idname, inputs=None, **props):
    n = t.node(idname, **props)
    t.link(g, n.inputs[0])
    for k, v in (inputs or {}).items():
        n.inputs[k].default_value = v
    return n.outputs[0]


def join(t, *geos):
    j = t.node("GeometryNodeJoinGeometry")
    for g in reversed(geos):
        t.link(g, j.inputs[0])
    return j.outputs[0]


def to_mesh(t, g):
    return node(t, g, "GeometryNodeCurveToMesh")


def object_info(t, ob, relative=False, instance=False, realize=False):
    n = t.node("GeometryNodeObjectInfo", transform_space="RELATIVE" if relative else "ORIGINAL")
    n.inputs["Object"].default_value = ob
    n.inputs["As Instance"].default_value = instance
    g = n.outputs["Geometry"]
    return node(t, g, "GeometryNodeRealizeInstances") if realize else g


def probe(name, build):
    """A mesh object whose modifier outputs the geometry build makes."""
    ob = link(name, D.meshes.new(name))
    ob.data.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
    ob.location, ob.rotation_euler = (1, -2, 0.5), (0, 0.2, 0.4)
    modifier(ob, "NODES", node_group=group(name, lambda t, g: build(t)))


moved = group("Moved", lambda t, g: node(t, g, "GeometryNodeSetPosition", {"Offset": (0, 0, 1)}))
meshed = group("Meshed", to_mesh)
both = group("Both", lambda t, g: join(t, g, to_mesh(t, g)))
untouched = group("Untouched", lambda t, g: g)


def all_kinds(t, g):
    cube = t.node("GeometryNodeMeshCube").outputs[0]
    pts = t.node("GeometryNodePoints").outputs[0]
    return join(t, g, t.node("GeometryNodeCurvePrimitiveLine").outputs[0], pts, node(t, cube, "GeometryNodeGeometryToInstance"))


# Curves and text without modifiers.
mixed = curve("mixed", ("BEZIER", "POLY", "NURBS"))
for k, (endpoint, bezier, order) in enumerate([(True, False, 3), (False, True, 4), (True, True, 4)]):
    spline(mixed.data, "NURBS", use_endpoint_u=endpoint, use_bezier_u=bezier, order_u=order, resolution_u=2 + k)
mixed.data.materials.append(D.materials.new("First"))
mixed.data.materials.append(D.materials.new("Second"))
mixed.data.splines[1].material_index = 1
curve("bezier", cyclic=True, twist_mode="Z_UP", resolution_u=9, render_resolution_u=2)
curve("poly", ("POLY",), twist_mode="TANGENT")
curve("nurbs", ("NURBS",), cyclic=True)
curve("flat", dim="2D", cyclic=True, fill_mode="NONE")
filled = curve("filled", ("POLY", "POLY"), dim="2D", fill_mode="BOTH")
for p, q in zip(filled.data.splines[0].points, [(0, 0), (2, 0), (1.5, 1), (0, 1.25)]):
    p.co = (*q, 0, 1)
filled.data.splines[0].use_cyclic_u = True
curve("filled_open", dim="2D", fill_mode="FRONT")
curve("half_3d", fill_mode="HALF", use_fill_caps=True, offset=0.1)
curve("bevel", ("POLY",), bevel_depth=0.1, bevel_resolution=0)
curve("extrude", ("POLY",), extrude=0.1)
curve("bevel_object", ("POLY",), bevel_mode="OBJECT", bevel_object=refs[2])
curve("bevel_none", bevel_mode="OBJECT")
curve("profile", bevel_mode="PROFILE")
curve("empty_curve", ())
keyed = curve("keys")
keyed.shape_key_add(name="Basis")
key = keyed.shape_key_add(name="Key")
key.data[1].co, key.data[1].radius, key.data[2].tilt, key.value = (1, 1, 1), 3, 2, 0.5
font = D.fonts.load(os.path.join(FONTS, "Go-Regular.ttf"))
font.pack()
for name, fill in (("text", "BOTH"), ("text_outline", "NONE")):
    cu = D.curves.new(name, "FONT")
    cu.body, cu.font, cu.fill_mode, cu.resolution_u = "iR", font, fill, 3
    cu.body_format[1].use_underline = True
    ref(name, cu)

# The other kinds.
bpy.ops.surface.primitive_nurbs_surface_surface_add()
patch = bpy.context.object
cu = patch.data
cu.name = "surface"
cu.splines[0].resolution_u = cu.splines[0].resolution_v = 3
D.objects.remove(patch)
ref("surface", cu)
hair = D.hair_curves.new("hair")
hair.add_curves([3, 4])
for i, p in enumerate(hair.position_data):
    p.vector = (i, i * i * 0.1, 0.5 * (i % 2))
a = hair.attributes.new("w", "FLOAT", "POINT")
a.data.foreach_set("value", [0.5 * i for i in range(7)])
ref("hair", hair)
cloud = D.pointclouds.new("cloud")
cloud.resize(3)
cloud.attributes["position"].data.foreach_set("vector", [0, 0, 0, 1, 2, 3, -1, 0.5, 0])
a = cloud.attributes.new("w", "FLOAT", "POINT")
a.data.foreach_set("value", [1, 2, 3])
ref("cloud", cloud)
sized = cloud.copy()
sized.attributes.new("radius", "FLOAT", "POINT").data.foreach_set("value", [0.1, 0.2, 0.3])
ref("cloud_sized", sized)
tri = D.meshes.new("tri")
tri.from_pydata([(0, 0, 0), (1, 0, 0), (0, 1, 0)], [], [(0, 1, 2)])
ref("mesh", tri)
ref("empty", None)
ref("light", D.lights.new("light", "POINT"))
ref("lattice", D.lattices.new("lattice"))

# Objects with modifiers.
hook = link("hook", None)
hook.location = (0.5, 0, 2)
for name, extra in (("hooked", False), ("hooked_nodes", True)):
    ob = curve(name, ("BEZIER", "POLY"))
    if extra:
        modifier(ob, "NODES", node_group=moved)
    md = modifier(ob, "HOOK", object=hook)
    md.vertex_indices_set([0, 1, 2, 13])
modifier(curve("cast_spline", ("POLY",)), "CAST", factor=0.5, use_apply_on_spline=True)
modifier(curve("cast_mesh", ("POLY",)), "CAST", factor=0.5)
modifier(curve("array", ("POLY",)), "ARRAY")
modifier(curve("array_off", ("POLY",)), "ARRAY", show_viewport=False)
for name, tree in (("nodes", moved), ("nodes_mesh", meshed), ("nodes_both", both)):
    ob = curve(name)
    ob.data.materials.append(D.materials.new(name))
    modifier(ob, "NODES", node_group=tree)
    ob = curve(name + "_array")
    modifier(ob, "NODES", node_group=tree)
    modifier(ob, "ARRAY")
ob = curve("array_nodes", ("POLY",))
modifier(ob, "ARRAY")
modifier(ob, "NODES", node_group=moved)
ob = curve("no_group_array", ("POLY",))
modifier(ob, "NODES")
modifier(ob, "ARRAY")
ob = curve("nodes_twice", ("BEZIER", "NURBS"))
modifier(ob, "NODES", node_group=untouched)
modifier(ob, "NODES", node_group=moved)
modifier(curve("bevel_nodes", ("POLY",), bevel_depth=0.1, bevel_resolution=0), "NODES", node_group=moved)
for name in ("text", "text_outline", "hair", "cloud", "mesh"):
    ob = ref(name + "_nodes", D.objects[name].data)
    modifier(ob, "NODES", node_group=group("AllKinds", all_kinds) if name == "mesh" else moved)
modifier(ref("surface_array", cu), "ARRAY")
# Text along a curve whose hook moves it.
cu = D.objects["text_outline"].data.copy()
cu.name, cu.follow_curve = "text_along", D.objects["hooked"]
ref("text_along", cu)

for ob in refs:
    probe("P_" + ob.name, lambda t: object_info(t, ob))
    probe("P_" + ob.name + "_rel", lambda t: object_info(t, ob, relative=True, instance=True, realize=True))
probe("relative", lambda t: object_info(t, mixed, relative=True))
probe("instance", lambda t: object_info(t, mixed, relative=True, instance=True))
for name in ("mixed", "bezier", "poly", "flat", "filled_open", "text_outline", "nodes_twice", "hooked"):
    ob = D.objects[name]
    probe("mesh_" + name, lambda t: to_mesh(t, object_info(t, ob)))
    probe("resample_" + name, lambda t: node(t, object_info(t, ob), "GeometryNodeResampleCurve", {"Count": 6}))
    probe("points_" + name, lambda t: node(t, object_info(t, ob), "GeometryNodeCurveToPoints", {"Count": 4}))


def itself(instance):
    def build(t):
        n = t.node("GeometryNodeObjectInfo")
        n.inputs["As Instance"].default_value = instance
        t.link(t.node("GeometryNodeSelfObject").outputs[0], n.inputs["Object"])
        return n.outputs["Geometry"]
    return build


def bent(name, ob):
    """Reads ob and moves each point up by its index squared, so handles placed from their neighbours turn."""
    def build(t):
        g = object_info(t, ob)
        n = t.node("GeometryNodeSetPosition")
        t.link(g, n.inputs[0])
        up = t.node("ShaderNodeCombineXYZ")
        m = t.node("ShaderNodeMath", operation="POWER")
        t.link(t.node("GeometryNodeInputIndex").outputs[0], m.inputs[0])
        m.inputs[1].default_value = 2
        t.link(m.outputs[0], up.inputs[2])
        t.link(up.outputs[0], n.inputs["Offset"])
        return n.outputs[0]
    probe(name, build)


bent("bent_mixed", mixed)
bent("bent_text", D.objects["text_outline"])
probe("joined", lambda t: join(t, object_info(t, mixed), object_info(t, D.objects["nodes"])))
probe("joined_mesh", lambda t: to_mesh(t, join(t, object_info(t, D.objects["nodes"]), object_info(t, mixed))))
probe("self", itself(False))
probe("self_instance", itself(True))
coll = D.collections.new("Read")
bpy.context.scene.collection.children.link(coll)
for name in ("bezier", "cloud", "hair", "text_outline", "nodes_both"):
    coll.objects.link(D.objects[name])
coll.instance_offset = (0, 0, 0.5)
for name, offset in (("inner10", (0, 1, 0)), ("Inner2", (2, 0, 0))):
    inner = D.collections.new(name)
    inner.instance_offset = offset
    inner.objects.link(D.objects["poly" if name == "Inner2" else "nurbs"])
    coll.children.link(inner)
# An object two of its collections hold, and a collection further down.
D.collections["inner10"].objects.link(D.objects["poly"])
deep = D.collections.new("deep")
deep.instance_offset = (0, 0, 3)
deep.objects.link(D.objects["bezier"])
D.collections["Inner2"].children.link(deep)


def collection(separate, reset=False, relative=True):
    def build(t):
        n = t.node("GeometryNodeCollectionInfo", transform_space="RELATIVE" if relative else "ORIGINAL")
        n.inputs["Collection"].default_value = coll
        n.inputs["Separate Children"].default_value = separate
        n.inputs["Reset Children"].default_value = reset
        return node(t, n.outputs[0], "GeometryNodeRealizeInstances")
    return build


probe("collection", collection(False))
probe("collection_separate", collection(True))
probe("collection_original", collection(True, relative=False))
probe("collection_reset", collection(True, reset=True))
# Names that differ in case, numbers, leading zeros and punctuation, whose order the instances of a separated collection show.
order = D.collections.new("Order")
bpy.context.scene.collection.children.link(order)
for i, name in enumerate(("b", "a10", "A2", "a2", "a02", "a.001", "a 1", "a-1", "a_1", "a2.5", "a2b", "_", "10", "2", "01", "1", "Z")):
    ob = link(name, None, order)
    ob.location.x = i


def ordered(t):
    n = t.node("GeometryNodeCollectionInfo")
    n.inputs["Collection"].default_value = order
    n.inputs["Separate Children"].default_value = True
    return node(t, n.outputs[0], "GeometryNodeInstancesToPoints")


probe("collection_order", ordered)
# Volume grids are not read there; the importer names the object.
probe("P_volume", lambda t: object_info(t, link("volume", D.volumes.new("volume"))))

bpy.ops.wm.save_as_mainfile(filepath=os.path.join(OUT, "objinfo_b52.blend"), compress=True)
gnlib.record_geometry(os.path.join(OUT, "objinfo_b52.json"))
